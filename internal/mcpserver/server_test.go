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
	sess, err := st.CreateSession(context.Background(), store.SessionKindFull, store.SessionTriggerCLI, params, "test")
	if err != nil {
		t.Fatal(err)
	}
	rec := store.NewRecorder(st, sess.ID, "test")
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: []*models.GraphResult{{
		RecommendationID: "rec-1", ResourceType: "microsoft.compute/virtualmachines", Recommendation: "Do it",
		ResourceID: testResource, SubscriptionID: testSub, ResourceGroup: "rg1", Name: "vm",
		Category: models.CategorySecurity, Impact: models.ImpactHigh, Source: "APRL",
	}}}}, "Graph Scan", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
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

func TestToolSurfaceFollowsFlags(t *testing.T) {
	s, _ := newTestServer(t, Config{})
	got := toolNames(t, s)
	for _, n := range []string{"azqr_list_sessions", "azqr_get_session", "azqr_find_findings", "azqr_compare_sessions",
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
	r := call(t, s, "azqr_find_findings", map[string]any{"source": "recommendations"})
	if r.Result.IsError {
		t.Fatalf("unexpected error: %+v", r.Result.Content)
	}
	body := string(r.Result.StructuredContent)
	if !strings.Contains(body, "rec-1") || strings.Contains(body, testSub) {
		t.Errorf("want masked findings, got %s", body)
	}

	s, _ = newTestServer(t, Config{Unmask: true})
	r = call(t, s, "azqr_find_findings", map[string]any{"source": "recommendations"})
	if !strings.Contains(string(r.Result.StructuredContent), testSub) {
		t.Errorf("--unmask should show subscription ids: %s", r.Result.StructuredContent)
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
		{"invalid filter for source", "azqr_find_findings", map[string]any{"source": "resources", "impact": "High"}, "filter"},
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

var _ = mcp.LATEST_PROTOCOL_VERSION
