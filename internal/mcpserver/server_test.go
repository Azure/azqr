// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/auth"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
	_ "github.com/Azure/azqr/internal/scanners/plugins/zone"
	"github.com/Azure/azqr/internal/service"
	"github.com/Azure/azqr/internal/store"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const (
	testSub      = "12345678-1234-1234-1234-123456789abc"
	testResource = "/subscriptions/" + testSub + "/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm"
)

func newTestServer(t *testing.T, cfg Config) (*server.MCPServer, string) {
	t.Helper()
	return newTestServerJobs(t, cfg, service.JobOptions{})
}

func newTestServerJobs(t *testing.T, cfg Config, jo service.JobOptions) (*server.MCPServer, string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "azqr.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	params := store.NewSessionParams(&models.ScanParams{Stages: models.NewStageConfigsWithDefaults()})
	params.Subscriptions = []string{testSub}
	sess, err := st.CreateSession(context.Background(), store.SessionKindScan, store.SessionTriggerCLI, params, "test")
	if err != nil {
		t.Fatal(err)
	}
	rec := store.NewRecorder(st, sess.ID, "test")
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: []*models.GraphResult{{
		RecommendationID: "rec-1", ResourceType: "microsoft.compute/virtualmachines", Recommendation: "Do it",
		ResourceID: testResource, SubscriptionID: testSub, ResourceGroup: "rg1", Name: "vm",
		Category: models.CategorySecurity, Impact: models.ImpactHigh, Source: "APRL",
	}}}}, "Graph Scan", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{
		ExludedResources: []*models.Resource{{ID: "/subscriptions/" + testSub + "/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/skipped", SubscriptionID: testSub, Type: "microsoft.compute/virtualmachines", Name: "skipped"}},
	}}, "Resource Discovery", 3, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{PluginResults: []*renderers.PluginResult{
		{PluginName: "demo", SheetName: "Findings", Table: [][]string{{"Name", "Subscription"}, {"a", testSub}, {"b", testSub}, {"c", testSub}}},
	}}}, "Plugin Execution", 2, pipeline.StageStatusExecuted, time.Millisecond, nil)
	if err := st.FinalizeSession(context.Background(), sess.ID, store.SessionStatusCompleted, ""); err != nil {
		t.Fatal(err)
	}

	cfg.Service = service.New(st, service.Options{Unmask: cfg.Unmask})
	jo.Unmask, jo.Version = cfg.Unmask, "test"
	jobs := service.NewJobs(st, jo)
	t.Cleanup(jobs.Close)
	cfg.Jobs = jobs
	return New(cfg), sess.ID
}

func rpc(t *testing.T, s *server.MCPServer, method string, params any) json.RawMessage {
	t.Helper()
	req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	out, err := json.Marshal(s.HandleMessage(context.Background(), req))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

type callResult struct {
	Result struct {
		IsError           bool            `json:"isError"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		Content           []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
}

func call(t *testing.T, s *server.MCPServer, tool string, args map[string]any) callResult {
	t.Helper()
	var r callResult
	if err := json.Unmarshal(rpc(t, s, "tools/call", map[string]any{"name": tool, "arguments": args}), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func toolNames(t *testing.T, s *server.MCPServer) map[string]bool {
	t.Helper()
	var r struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rpc(t, s, "tools/list", map[string]any{}), &r); err != nil {
		t.Fatal(err)
	}
	m := map[string]bool{}
	for _, tl := range r.Result.Tools {
		m[tl.Name] = true
	}
	return m
}

func TestScanPromptSubscriptionIsOptional(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	body := string(rpc(t, s, "prompts/get", map[string]any{"name": "scan_subscription", "arguments": map[string]any{}}))
	if !strings.Contains(body, "every Azure subscription") || strings.Contains(body, `"error"`) {
		t.Errorf("want a prompt that scans all subscriptions, got %s", body)
	}
	body = string(rpc(t, s, "prompts/get", map[string]any{"name": "scan_subscription", "arguments": map[string]any{"subscription_id": testSub}}))
	if !strings.Contains(body, testSub) {
		t.Errorf("want the subscription in the prompt, got %s", body)
	}
}

func TestToolSchemasArePortable(t *testing.T) {
	s, _ := newTestServer(t, Config{AllowDestructive: true, AllowExport: true})
	var r struct {
		Result struct {
			Tools []map[string]any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rpc(t, s, "tools/list", map[string]any{}), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Result.Tools) == 0 {
		t.Fatal("no tools listed")
	}
	for _, tl := range r.Result.Tools {
		if in, _ := tl["inputSchema"].(map[string]any); in["type"] != "object" {
			t.Errorf("%v: inputSchema.type = %v, want object", tl["name"], in["type"])
		}
	}
	var walk func(path string, n any)
	walk = func(path string, n any) {
		switch v := n.(type) {
		case []any:
			for i, c := range v {
				walk(path, c)
				_ = i
			}
		case map[string]any:
			if _, ok := v["type"].([]any); ok {
				t.Errorf("%s: type is an array; use anyOf with single-type branches", path)
			}
			for k, c := range v {
				if b, ok := c.(bool); ok && b && path != "" && (strings.HasSuffix(path, ".properties") || strings.HasSuffix(path, ".$defs")) {
					t.Errorf("%s.%s: bare true schema", path, k)
				}
				walk(path+"."+k, c)
			}
		}
	}
	for _, tl := range r.Result.Tools {
		walk(tl["name"].(string), tl["inputSchema"])
		walk(tl["name"].(string)+".out", tl["outputSchema"])
	}
}

func TestToolSurfaceFollowsFlags(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	got := toolNames(t, s)
	for _, n := range []string{"azqr_list_sessions", "azqr_get_session", "azqr_query_session", "azqr_compare_sessions",
		"azqr_list_services", "azqr_get_recommendations", "azqr_list_scopes", "azqr_start_scan", "azqr_run_plugin",
		"azqr_get_scan", "azqr_cancel_scan"} {
		if !got[n] {
			t.Errorf("missing tool %s", n)
		}
	}
	if got["azqr_delete_session"] || got["azqr_export_session"] {
		t.Errorf("destructive/export tools must be absent by default: %v", got)
	}

	s, _ = newTestServer(t, Config{AllowDestructive: true, AllowExport: true})
	got = toolNames(t, s)
	if !got["azqr_delete_session"] || !got["azqr_export_session"] {
		t.Errorf("flags should register delete and export: %v", got)
	}
}

func TestFindFindingsMasksByDefault(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	r := call(t, s, "azqr_query_session", map[string]any{"source": "recommendations"})
	if r.Result.IsError {
		t.Fatalf("unexpected error: %+v", r.Result.Content)
	}
	body := string(r.Result.StructuredContent)
	if !strings.Contains(body, "rec-1") || strings.Contains(body, testSub) {
		t.Errorf("want masked findings, got %s", body)
	}

	s, _ = newTestServer(t, Config{Unmask: true})
	r = call(t, s, "azqr_query_session", map[string]any{"source": "recommendations"})
	if !strings.Contains(string(r.Result.StructuredContent), testSub) {
		t.Errorf("--unmask should show subscription ids: %s", r.Result.StructuredContent)
	}
}

func TestQuerySessionOutOfScopeResources(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	r := call(t, s, "azqr_query_session", map[string]any{"source": "resources", "outOfScope": true})
	body := string(r.Result.StructuredContent)
	if r.Result.IsError || !strings.Contains(body, "skipped") {
		t.Errorf("want the out-of-scope resource, got %s", body)
	}
	r = call(t, s, "azqr_query_session", map[string]any{"source": "advisor", "outOfScope": true})
	if !r.Result.IsError || !strings.Contains(r.Result.Content[0].Text, "outOfScope") {
		t.Errorf("want outOfScope rejected for advisor, got %+v", r.Result)
	}
}

func TestGetPluginResults(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	r := call(t, s, "azqr_get_plugin_results", map[string]any{})
	if r.Result.IsError || !strings.Contains(string(r.Result.StructuredContent), `"demo"`) {
		t.Fatalf("want demo run listed, got %s", r.Result.StructuredContent)
	}

	r = call(t, s, "azqr_get_plugin_results", map[string]any{"plugin": "demo", "limit": 2, "offset": 1})
	body := string(r.Result.StructuredContent)
	if r.Result.IsError || !strings.Contains(body, `"total":3`) || !strings.Contains(body, `"limit":2`) || strings.Contains(body, testSub) {
		t.Errorf("want a masked page of 2 rows out of 3, got %s", body)
	}

	r = call(t, s, "azqr_get_plugin_results", map[string]any{"plugin": "nope"})
	if !r.Result.IsError || !strings.Contains(r.Result.Content[0].Text, "azqr_get_plugin_results") {
		t.Errorf("want an actionable error for an unknown plugin, got %+v", r.Result)
	}
}

func TestToolErrorsAreActionable(t *testing.T) {
	s, _ := newTestServer(t, Config{AllowDestructive: true})
	tests := []struct {
		name string
		tool string
		args map[string]any
		want string
	}{
		{"unknown session", "azqr_get_session", map[string]any{"sessionId": "does-not-exist"}, "azqr_list_sessions"},
		{"invalid filter for source", "azqr_query_session", map[string]any{"source": "resources", "impact": "High"}, "filter"},
		{"bad time", "azqr_list_sessions", map[string]any{"since": "yesterday"}, "RFC 3339"},
		{"unknown plugin", "azqr_run_plugin", map[string]any{"plugin": "nope"}, "azqr_run_plugin"},
		{"no scan yet", "azqr_get_scan", map[string]any{}, "azqr_start_scan"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := call(t, s, tc.tool, tc.args)
			if !r.Result.IsError || len(r.Result.Content) == 0 {
				t.Fatalf("expected isError result, got %+v", r)
			}
			if !strings.Contains(r.Result.Content[0].Text, tc.want) {
				t.Errorf("error %q should mention %q", r.Result.Content[0].Text, tc.want)
			}
		})
	}
}

func TestDeleteSessionWithConfirm(t *testing.T) {
	s, id := newTestServer(t, Config{AllowDestructive: true})
	r := call(t, s, "azqr_delete_session", map[string]any{"sessionId": id})
	if !r.Result.IsError || !strings.Contains(r.Result.Content[0].Text, "confirm=true") {
		t.Fatalf("delete without confirmation must be refused: %+v", r)
	}
	r = call(t, s, "azqr_delete_session", map[string]any{"sessionId": id, "confirm": true})
	if r.Result.IsError {
		t.Fatalf("unexpected error: %+v", r.Result.Content)
	}
	if r := call(t, s, "azqr_get_session", map[string]any{"sessionId": id}); !r.Result.IsError {
		t.Error("session should be gone")
	}
}

func TestResourcesAndTemplates(t *testing.T) {
	s, id := newTestServer(t, Config{})
	out := string(rpc(t, s, "resources/read", map[string]any{"uri": "azqr://sessions/" + id + "/summary"}))
	if strings.Contains(out, `"error"`) || !strings.Contains(out, id) {
		t.Errorf("summary resource failed: %s", out)
	}
	out = string(rpc(t, s, "resources/read", map[string]any{"uri": "azqr://sessions//summary"}))
	if !strings.Contains(out, `"error"`) {
		t.Errorf("malformed uri should error: %s", out)
	}
}

func TestHTTPGuards(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	const token = "0123456789abcdef0123"
	srv, err := NewHTTPServer(s, HTTPOptions{Addr: "127.0.0.1:8080", Token: token, RatePerMinute: 3})
	if err != nil {
		t.Fatal(err)
	}
	do := func(host, origin, auth string) int {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
		req.RemoteAddr = "127.0.0.1:5555"
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		srv.Handler.ServeHTTP(w, req)
		return w.Code
	}
	if c := do("127.0.0.1:8080", "", ""); c != http.StatusUnauthorized {
		t.Errorf("no token = %d", c)
	}
	if c := do("127.0.0.1:8080", "", "Bearer wrong-wrong-wrong-wrong"); c != http.StatusUnauthorized {
		t.Errorf("bad token = %d", c)
	}
	if c := do("127.0.0.1:8080", "https://evil.example", "Bearer "+token); c != http.StatusForbidden {
		t.Errorf("foreign origin = %d", c)
	}
	if c := do("evil.example", "", "Bearer "+token); c != http.StatusForbidden {
		t.Errorf("foreign host = %d", c)
	}
	if c := do("127.0.0.1:8080", "http://localhost:8080", "Bearer "+token); c == http.StatusUnauthorized || c == http.StatusForbidden || c == http.StatusTooManyRequests {
		t.Errorf("valid request rejected = %d", c)
	}
	for range 3 {
		do("127.0.0.1:8080", "", "Bearer "+token)
	}
	if c := do("127.0.0.1:8080", "", "Bearer "+token); c != http.StatusTooManyRequests {
		t.Errorf("rate limit = %d", c)
	}
	if _, err := NewHTTPServer(s, HTTPOptions{Addr: "127.0.0.1:1", Token: "short"}); err == nil {
		t.Error("short token must be rejected")
	}
}

type stubAuth struct{}

func (stubAuth) Authenticate(r *http.Request) (auth.Principal, error) {
	switch r.Header.Get("Authorization") {
	case "Bearer ok":
		return auth.Principal{Key: "sub:agent"}, nil
	case "Bearer norole":
		return auth.Principal{}, auth.ErrForbidden
	}
	return auth.Principal{}, auth.ErrUnauthenticated
}

func TestHTTPAuthenticator(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	srv, err := NewHTTPServer(s, HTTPOptions{Addr: "127.0.0.1:8080", Authenticator: stubAuth{}, RatePerMinute: 2})
	if err != nil {
		t.Fatalf("an authenticator must replace the token requirement: %v", err)
	}
	do := func(authz string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
		req.RemoteAddr = "127.0.0.1:5555"
		req.Host = "127.0.0.1:8080"
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		w := httptest.NewRecorder()
		srv.Handler.ServeHTTP(w, req)
		return w
	}
	if w := do("Bearer bad"); w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("invalid token = %d %v, want 401 with WWW-Authenticate", w.Code, w.Header())
	}
	if w := do("Bearer norole"); w.Code != http.StatusForbidden {
		t.Errorf("missing claim = %d, want 403", w.Code)
	}
	do("Bearer ok")
	do("Bearer ok")
	if w := do("Bearer ok"); w.Code != http.StatusTooManyRequests {
		t.Errorf("rate limit keyed by principal = %d, want 429", w.Code)
	}
}

var _ = mcp.LATEST_PROTOCOL_VERSION
