// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/service"
	"github.com/Azure/azqr/internal/store"
	"github.com/Azure/azqr/internal/webui"
	"gopkg.in/yaml.v3"
)

const (
	testToken    = "0123456789abcdef0123456789abcdef"
	testSub      = "12345678-1234-1234-1234-123456789abc"
	testResource = "/subscriptions/" + testSub + "/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm"
)

func seedSession(t *testing.T, st *store.Store) string {
	t.Helper()
	params := store.NewSessionParams(&models.ScanParams{Stages: models.NewStageConfigsWithDefaults()})
	params.Subscriptions = []string{testSub}
	sess, err := st.CreateSession(context.Background(), store.SessionKindFull, store.SessionTriggerCLI, params, "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	rec := store.NewRecorder(st, sess.ID, "test")
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Resources: []*models.Resource{{
		ID: testResource, SubscriptionID: testSub, ResourceGroup: "rg1",
		Type: "microsoft.compute/virtualmachines", Location: "westeurope", Name: "vm",
	}}}}, "Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: []*models.GraphResult{{
		RecommendationID: "rec-1", ResourceType: "microsoft.compute/virtualmachines", Recommendation: "Do it",
		ResourceID: testResource, SubscriptionID: testSub, ResourceGroup: "rg1", Name: "vm",
		Category: models.CategorySecurity, Impact: models.ImpactHigh, Source: "APRL",
	}}}}, "Graph Scan", 2, pipeline.StageStatusExecuted, time.Millisecond, nil)
	if err := st.FinalizeSession(context.Background(), sess.ID, store.SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession() error = %v", err)
	}
	return sess.ID
}

// fakeJobs is a Jobs whose scan state tests control.
type fakeJobs struct {
	events []service.JobEvent
	job    service.ScanJob
	// hold keeps the event channel open until closed.
	hold chan struct{}
}

func (f *fakeJobs) StartScan(req service.ScanRequest) (*service.ScanJob, error) {
	if len(req.Subscriptions) == 0 {
		return nil, service.ErrInvalidArgument
	}
	j := f.job
	return &j, nil
}
func (f *fakeJobs) ListScans() []service.ScanJob { return nil }
func (f *fakeJobs) GetScan(id string) (*service.ScanJob, error) {
	if id != f.job.ID {
		return nil, service.ErrNotFound
	}
	j := f.job
	return &j, nil
}
func (f *fakeJobs) CancelScan(string) error { return service.ErrConflict }
func (f *fakeJobs) SubscribeScan(id string) (<-chan service.JobEvent, func(), error) {
	if id != f.job.ID {
		return nil, nil, service.ErrNotFound
	}
	ch := make(chan service.JobEvent, len(f.events))
	for _, e := range f.events {
		ch <- e
	}
	if f.hold == nil {
		close(ch)
	}
	return ch, func() {}, nil
}
func (f *fakeJobs) ListScopes(context.Context) (*service.ScopeList, error) {
	return &service.ScopeList{}, nil
}
func (f *fakeJobs) Close() {}

type env struct {
	srv       *Server
	ts        *httptest.Server
	sessionID string
	jobs      *fakeJobs
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, nil)
}

// newEnvWith is newEnv with an optional hook to add data to the seeded session.
func newEnvWith(t *testing.T, seed func(*store.Store, string)) *env {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "azqr.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	id := seedSession(t, st)
	if seed != nil {
		seed(st, id)
	}

	jobs := &fakeJobs{job: service.ScanJob{ID: "job1", Kind: "full", Status: service.JobCompleted}}
	jobs.events = []service.JobEvent{
		{Seq: 1, Type: service.EventJobStarted, Job: jobs.job},
		{Seq: 2, Type: service.EventStage, Job: jobs.job},
		{Seq: 3, Type: service.EventJobFinished, Job: jobs.job},
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(Config{
		Service: service.New(st, service.Options{}), Jobs: jobs, Token: testToken, Version: "test",
		Static: webui.FS(),
	}, ln)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(srv.Handler())
	_ = ts.Listener.Close()
	ts.Listener = ln
	ts.Start()
	t.Cleanup(ts.Close)
	return &env{srv: srv, ts: ts, sessionID: id, jobs: jobs}
}

func (e *env) do(t *testing.T, method, path string, mutate func(*http.Request)) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, e.ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	if mutate != nil {
		mutate(req)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode body: %v", err)
	}
}

func TestAccessControl(t *testing.T) {
	e := newEnv(t)
	tests := []struct {
		name   string
		method string
		path   string
		mutate func(*http.Request)
		want   int
	}{
		{"no token", "GET", "/api/v1/info", func(r *http.Request) { r.Header.Del("Authorization") }, 401},
		{"wrong token", "GET", "/api/v1/info", func(r *http.Request) { r.Header.Set("Authorization", "Bearer nope") }, 401},
		{"bearer token", "GET", "/api/v1/info", nil, 200},
		{"header token", "GET", "/api/v1/info", func(r *http.Request) {
			r.Header.Del("Authorization")
			r.Header.Set(TokenHeader, testToken)
		}, 200},
		{"cookie token", "GET", "/api/v1/info", func(r *http.Request) {
			r.Header.Del("Authorization")
			r.AddCookie(&http.Cookie{Name: TokenCookie, Value: testToken})
		}, 200},
		{"foreign host", "GET", "/api/v1/info", func(r *http.Request) { r.Host = "evil.example:80" }, 403},
		{"foreign origin", "GET", "/api/v1/info", func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") }, 403},
		{"own origin", "GET", "/api/v1/info", func(r *http.Request) { r.Header.Set("Origin", "http://"+r.Host) }, 200},
		{"cookie POST without origin", "POST", "/api/v1/scans", func(r *http.Request) {
			r.Header.Del("Authorization")
			r.AddCookie(&http.Cookie{Name: TokenCookie, Value: testToken})
			r.Header.Set("Content-Type", "application/json")
		}, 403},
		{"static needs no token", "GET", "/", func(r *http.Request) { r.Header.Del("Authorization") }, 200},
		{"unknown api route", "GET", "/api/v1/nope", nil, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := e.do(t, tt.method, tt.path, tt.mutate).StatusCode; got != tt.want {
				t.Errorf("status = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTokenExchange(t *testing.T) {
	e := newEnv(t)
	resp := e.do(t, "GET", "/sessions?token="+testToken+"&x=1", func(r *http.Request) { r.Header.Del("Authorization") })
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/sessions?x=1" {
		t.Fatalf("exchange = %d %q, want 303 to /sessions?x=1", resp.StatusCode, resp.Header.Get("Location"))
	}
	var c *http.Cookie
	for _, k := range resp.Cookies() {
		if k.Name == TokenCookie {
			c = k
		}
	}
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Value != testToken {
		t.Fatalf("cookie = %+v, want HttpOnly SameSite=Strict token cookie", c)
	}
	// A wrong token on the entry URL must not set a cookie.
	bad := e.do(t, "GET", "/?token=wrong", func(r *http.Request) { r.Header.Del("Authorization") })
	if len(bad.Cookies()) != 0 {
		t.Errorf("wrong token set a cookie")
	}
}

func TestReadEndpoints(t *testing.T) {
	e := newEnv(t)
	id := e.sessionID
	wantMasked := renderers.MaskSubscriptionID(testSub, true)

	var info InfoResponse
	decode(t, e.do(t, "GET", "/api/v1/info", nil), &info)
	if info.Version != "test" {
		t.Errorf("info = %+v", info)
	}

	var sessions service.SessionPage
	decode(t, e.do(t, "GET", "/api/v1/sessions?limit=5", nil), &sessions)
	if len(sessions.Items) != 1 || sessions.Items[0].ID != id {
		t.Errorf("sessions = %+v", sessions)
	}
	decode(t, e.do(t, "GET", "/api/v1/sessions?sortBy=impacted_resources&sortDesc=true", nil), &sessions)
	if len(sessions.Items) != 1 {
		t.Errorf("sorted sessions = %+v", sessions)
	}

	var ov service.Overview
	decode(t, e.do(t, "GET", "/api/v1/sessions/"+id+"/overview", nil), &ov)
	if ov.Aggregates.Resources != 1 || len(ov.Stages) != 2 {
		t.Errorf("overview = %+v", ov)
	}

	var res service.ResourcePage
	decode(t, e.do(t, "GET", "/api/v1/sessions/"+id+"/resources", nil), &res)
	if len(res.Items) != 1 || res.Items[0].SubscriptionID != wantMasked {
		t.Errorf("resources = %+v, want masked subscription %q", res.Items, wantMasked)
	}

	var recs service.RecommendationPage
	decode(t, e.do(t, "GET", "/api/v1/sessions/"+id+"/recommendations?impact=High", nil), &recs)
	if len(recs.Items) != 1 {
		t.Errorf("recommendations = %+v", recs)
	}
	for query, want := range map[string]int{"impact=Low": 0, "impact=Low&impact=High": 1, "impact=Low&impact=&impact=High&subscriptionId=" + wantMasked: 1} {
		var multi service.RecommendationPage
		decode(t, e.do(t, "GET", "/api/v1/sessions/"+id+"/recommendations?"+query, nil), &multi)
		if multi.Total != want {
			t.Errorf("recommendations?%s total = %d, want %d", query, multi.Total, want)
		}
	}

	var perResource []service.Recommendation
	decode(t, e.do(t, "GET", "/api/v1/sessions/"+id+"/resource-recommendations?resourceId="+recs.Items[0].ResourceID, nil), &perResource)
	if len(perResource) != 1 {
		t.Errorf("resource-recommendations = %+v", perResource)
	}

	var opts service.FilterOptions
	decode(t, e.do(t, "GET", "/api/v1/sessions/"+id+"/filters", nil), &opts)
	if len(opts.Impacts) == 0 || len(opts.Facets.Recommendations.Impact) == 0 || len(opts.Facets.Resources.Type) == 0 {
		t.Errorf("filters = %+v", opts)
	}

	var cmp service.Comparison
	decode(t, e.do(t, "GET", "/api/v1/compare?source="+id+"&target="+id, nil), &cmp)
	if cmp.SourceSessionID != id {
		t.Errorf("compare = %+v", cmp)
	}

	var groups service.RecommendationGroupPage
	decode(t, e.do(t, "GET", "/api/v1/sessions/"+id+"/recommendations/grouped?impact=High&impact=Low&subscriptionId="+wantMasked, nil), &groups)
	if groups.Total != 1 || len(groups.Items) != 1 || groups.Items[0].RecommendationID != "rec-1" || groups.Items[0].ImpactedResources != 1 {
		t.Errorf("recommendations/grouped = %+v", groups)
	}

	var findingsDiff service.FindingComparison
	decode(t, e.do(t, "GET", "/api/v1/compare/findings?change=unchanged&source="+id+"&target="+id, nil), &findingsDiff)
	if findingsDiff.Summary.Unchanged != 1 || findingsDiff.Total != 1 || len(findingsDiff.Items) != 1 ||
		findingsDiff.Items[0].Change != "unchanged" || findingsDiff.Items[0].ResourceID != recs.Items[0].ResourceID ||
		findingsDiff.Items[0].ResourceID == testResource {
		t.Errorf("compare/findings = %+v, want one unchanged finding with a masked resource ID", findingsDiff)
	}

	var trend []service.TrendPoint
	decode(t, e.do(t, "GET", "/api/v1/trends?scope="+ov.Session.ScopeID, nil), &trend)
	if trend == nil {
		t.Errorf("trends must be an array")
	}
}

func TestErrorMapping(t *testing.T) {
	e := newEnv(t)
	id := e.sessionID
	tests := []struct {
		name, method, path string
		want               int
		code               string
	}{
		{"missing session", "GET", "/api/v1/sessions/nope", 404, "not_found"},
		{"bad limit", "GET", "/api/v1/sessions?limit=-1", 400, "invalid_argument"},
		{"bad time", "GET", "/api/v1/sessions?since=yesterday", 400, "invalid_argument"},
		{"bad sort", "GET", "/api/v1/sessions/" + id + "/resources?sortBy=bogus", 400, "invalid_argument"},
		{"bad session sort", "GET", "/api/v1/sessions?sortBy=id", 400, "invalid_argument"},
		{"too many filter values", "GET", "/api/v1/sessions/" + id + "/recommendations?" + strings.Repeat("impact=High&", 51), 400, "invalid_argument"},
		{"too many resource filter values", "GET", "/api/v1/sessions/" + id + "/resources?" + strings.Repeat("location=x&", 51), 400, "invalid_argument"},
		{"compare needs ids", "GET", "/api/v1/compare", 400, "invalid_argument"},
		{"bad grouped sort", "GET", "/api/v1/sessions/" + id + "/recommendations/grouped?sortBy=resource_id", 400, "invalid_argument"},
		{"compare findings needs ids", "GET", "/api/v1/compare/findings?source=" + id, 400, "invalid_argument"},
		{"bad finding change", "GET", "/api/v1/compare/findings?change=added&source=" + id + "&target=" + id, 400, "invalid_argument"},
		{"compare findings unknown session", "GET", "/api/v1/compare/findings?source=" + id + "&target=nope", 404, "not_found"},
		{"trend needs scope", "GET", "/api/v1/trends", 400, "invalid_argument"},
		{"delete needs confirm", "DELETE", "/api/v1/sessions/" + id, 400, "invalid_argument"},
		{"bad export format", "GET", "/api/v1/sessions/" + id + "/export?format=pdf", 400, "invalid_argument"},
		{"wrong method", "PUT", "/api/v1/sessions", 404, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := e.do(t, tt.method, tt.path, nil)
			var body ErrorBody
			decode(t, resp, &body)
			if resp.StatusCode != tt.want || body.Error.Code != tt.code {
				t.Errorf("got %d %q, want %d %q", resp.StatusCode, body.Error.Code, tt.want, tt.code)
			}
		})
	}
}

func TestScanEndpoints(t *testing.T) {
	e := newEnv(t)
	post := func(body, ct string) *http.Response {
		return e.do(t, "POST", "/api/v1/scans", func(r *http.Request) {
			r.Body = http.NoBody
			r.Body = nopCloser{strings.NewReader(body)}
			r.ContentLength = int64(len(body))
			if ct != "" {
				r.Header.Set("Content-Type", ct)
			}
		})
	}
	if got := post(`{"subscriptions":["s"]}`, "application/json"); got.StatusCode != http.StatusCreated || got.Header.Get("Location") != "/api/v1/scans/job1" {
		t.Errorf("start = %d %q", got.StatusCode, got.Header.Get("Location"))
	}
	for name, tc := range map[string]struct {
		body, ct string
		want     int
	}{
		"not json":      {`{}`, "text/plain", 415},
		"unknown field": {`{"bogus":1}`, "application/json", 400},
		"service error": {`{}`, "application/json", 400},
		"too large":     {`{"subscriptions":["` + strings.Repeat("a", 2<<20) + `"]}`, "application/json", 413},
	} {
		if got := post(tc.body, tc.ct).StatusCode; got != tc.want {
			t.Errorf("%s: status = %d, want %d", name, got, tc.want)
		}
	}
	if got := e.do(t, "POST", "/api/v1/scans/job1/cancel", nil).StatusCode; got != 409 {
		t.Errorf("cancel finished = %d, want 409", got)
	}
	if got := e.do(t, "GET", "/api/v1/scans/other", nil).StatusCode; got != 404 {
		t.Errorf("get unknown scan = %d, want 404", got)
	}
}

type nopCloser struct{ *strings.Reader }

func (nopCloser) Close() error { return nil }

func TestScanEventsStream(t *testing.T) {
	e := newEnv(t)
	read := func(lastID string) (ids, types []string, header http.Header) {
		resp := e.do(t, "GET", "/api/v1/scans/job1/events", func(r *http.Request) {
			if lastID != "" {
				r.Header.Set("Last-Event-ID", lastID)
			}
		})
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "id: "):
				ids = append(ids, strings.TrimPrefix(line, "id: "))
			case strings.HasPrefix(line, "event: "):
				types = append(types, strings.TrimPrefix(line, "event: "))
			}
		}
		return ids, types, resp.Header
	}

	ids, types, h := read("")
	if !reflect.DeepEqual(ids, []string{"1", "2", "3"}) || !reflect.DeepEqual(types, []string{"started", "stage", "finished"}) {
		t.Errorf("events = %v %v", ids, types)
	}
	if h.Get("Content-Type") != "text/event-stream" || h.Get("X-Accel-Buffering") != "no" {
		t.Errorf("headers = %v", h)
	}
	ids, _, _ = read("2")
	if !reflect.DeepEqual(ids, []string{"3"}) {
		t.Errorf("resumed ids = %v, want [3]", ids)
	}
	if got := e.do(t, "GET", "/api/v1/scans/missing/events", nil).StatusCode; got != 404 {
		t.Errorf("unknown scan events = %d, want 404", got)
	}
}

func TestExportFormats(t *testing.T) {
	e := newEnv(t)
	for format, wantType := range map[string]string{
		"xlsx":  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"json":  "application/json",
		"csv":   "application/zip",
		"sarif": "application/sarif+json",
	} {
		t.Run(format, func(t *testing.T) {
			resp := e.do(t, "GET", "/api/v1/sessions/"+e.sessionID+"/export?format="+format, nil)
			var body bytes.Buffer
			_, _ = body.ReadFrom(resp.Body)
			if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != wantType || body.Len() == 0 {
				t.Fatalf("export = %d %q (%d bytes), want 200 %q", resp.StatusCode, resp.Header.Get("Content-Type"), body.Len(), wantType)
			}
			if !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
				t.Errorf("Content-Disposition = %q", resp.Header.Get("Content-Disposition"))
			}
			if format == "csv" {
				zr, err := zip.NewReader(bytes.NewReader(body.Bytes()), int64(body.Len()))
				if err != nil || len(zr.File) == 0 {
					t.Errorf("csv zip = %v, %d files", err, len(zr.File))
				}
			}
			if format == "json" && strings.Contains(body.String(), testSub) {
				t.Errorf("json export leaks the unmasked subscription id")
			}
		})
	}
	// The handler removes its directory after the response is written, so allow it a moment.
	var leftovers []string
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		leftovers, _ = filepath.Glob(filepath.Join(os.TempDir(), "azqr-export-*"))
		if len(leftovers) == 0 {
			break
		}
	}
	if len(leftovers) != 0 {
		t.Errorf("export directories left behind: %v", leftovers)
	}
}

func TestDeleteSession(t *testing.T) {
	e := newEnv(t)
	path := "/api/v1/sessions/" + e.sessionID
	if got := e.do(t, "DELETE", path+"?confirm="+e.sessionID, nil).StatusCode; got != 204 {
		t.Fatalf("delete = %d, want 204", got)
	}
	if got := e.do(t, "GET", path, nil).StatusCode; got != 404 {
		t.Errorf("get after delete = %d, want 404", got)
	}
}

func TestSPAFallback(t *testing.T) {
	e := newEnv(t)
	noAuth := func(r *http.Request) { r.Header.Del("Authorization") }
	for _, p := range []string{"/", "/sessions/abc", "/compare"} {
		resp := e.do(t, "GET", p, noAuth)
		var b bytes.Buffer
		_, _ = b.ReadFrom(resp.Body)
		if resp.StatusCode != http.StatusOK || !strings.Contains(b.String(), "<html") {
			t.Errorf("%s = %d, want index.html", p, resp.StatusCode)
		}
		if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s missing CSP", p)
		}
	}
	if got := e.do(t, "GET", "/missing.js", noAuth).StatusCode; got != 404 {
		t.Errorf("missing asset = %d, want 404", got)
	}
}

func TestSPAAssetDelivery(t *testing.T) {
	root := fstest.MapFS{
		"index.html":            {Data: []byte("<html>")},
		"assets/app-1a2b.js":    {Data: []byte("identity")},
		"assets/app-1a2b.js.br": {Data: []byte("brotli")},
		"assets/app-1a2b.js.gz": {Data: []byte("gzip")},
	}
	h := spaHandler(root)
	tests := []struct {
		name, path, accept, wantBody, wantEncoding, wantCache string
	}{
		{"identity", "/assets/app-1a2b.js", "", "identity", "", "public, max-age=31536000, immutable"},
		{"brotli preferred", "/assets/app-1a2b.js", "gzip, br", "brotli", "br", "public, max-age=31536000, immutable"},
		{"gzip only", "/assets/app-1a2b.js", "gzip", "gzip", "gzip", "public, max-age=31536000, immutable"},
		{"brotli refused", "/assets/app-1a2b.js", "br;q=0, gzip", "gzip", "gzip", "public, max-age=31536000, immutable"},
		{"index", "/", "br", "<html>", "", "no-cache"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			if tt.accept != "" {
				req.Header.Set("Accept-Encoding", tt.accept)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
			if got := rec.Header().Get("Content-Encoding"); got != tt.wantEncoding {
				t.Errorf("Content-Encoding = %q, want %q", got, tt.wantEncoding)
			}
			if got := rec.Header().Get("Cache-Control"); got != tt.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tt.wantCache)
			}
			if strings.HasPrefix(tt.path, "/assets/") {
				if got := rec.Header().Get("Vary"); got != "Accept-Encoding" {
					t.Errorf("Vary = %q", got)
				}
				if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
					t.Errorf("Content-Type = %q", got)
				}
			}
		})
	}
}

// TestOpenAPIMatchesRoutes keeps openapi.yaml and the registered routes in step.
func TestOpenAPIMatchesRoutes(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(openAPISpec, &spec); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	var documented []string
	for p, item := range spec.Paths {
		for m := range item {
			switch m {
			case "get", "post", "put", "delete", "patch":
				documented = append(documented, strings.ToUpper(m)+" "+p)
			}
		}
	}
	var registered []string
	for _, r := range (&Server{}).Routes() {
		registered = append(registered, r.Method+" "+r.Pattern)
	}
	sort.Strings(documented)
	sort.Strings(registered)
	if !reflect.DeepEqual(documented, registered) {
		t.Errorf("openapi.yaml operations %v\nregistered routes %v", documented, registered)
	}
}

func TestNewRejectsWeakToken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	if _, err := New(Config{Service: nil, Jobs: &fakeJobs{}, Token: "x"}, ln); err == nil {
		t.Error("New() accepted a missing service")
	}
}

func TestHostSet(t *testing.T) {
	loop := newHostSet(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 8765}, nil)
	for host, want := range map[string]bool{
		"127.0.0.1:8765": true, "localhost:8765": true, "[::1]:8765": true,
		"127.0.0.1:1": false, "evil.example:8765": false, "10.0.0.5:8765": false,
	} {
		if got := loop.allows(host); got != want {
			t.Errorf("loopback allows(%q) = %v, want %v", host, got, want)
		}
	}
	remote := newHostSet(&net.TCPAddr{IP: net.ParseIP("0.0.0.0"), Port: 80}, nil)
	if !remote.allows("10.0.0.5:80") || remote.allows("evil.example:80") {
		t.Errorf("non-loopback host set misbehaves")
	}
}
