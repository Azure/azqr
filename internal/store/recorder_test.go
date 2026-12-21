// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

func newTestSession(t *testing.T, s *Store) *Session {
	t.Helper()
	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	return sess
}

func TestRecorderStageCompletedRecordsStageRun(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rec.StageCompleted(context.Background(), nil, "Initialization", 1, pipeline.StageStatusExecuted, 5*time.Millisecond, nil)

	var status string
	var position int
	err := s.db.QueryRow(
		`SELECT status, position FROM session_stage_runs WHERE session_id = ? AND stage_name = ?`,
		sess.ID, "Initialization",
	).Scan(&status, &position)
	if err != nil {
		t.Fatalf("query session_stage_runs: %v", err)
	}
	if status != string(pipeline.StageStatusExecuted) || position != 1 {
		t.Errorf("status/position = %q/%d, want executed/1", status, position)
	}
}

func TestRecorderStageCompletedRecordsFailure(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rec.StageCompleted(context.Background(), nil, "Graph Scan", 2, pipeline.StageStatusFailed, time.Millisecond, errors.New("boom"))

	var status, errMsg string
	err := s.db.QueryRow(
		`SELECT status, error_message FROM session_stage_runs WHERE session_id = ? AND stage_name = ?`,
		sess.ID, "Graph Scan",
	).Scan(&status, &errMsg)
	if err != nil {
		t.Fatalf("query session_stage_runs: %v", err)
	}
	if status != string(pipeline.StageStatusFailed) || errMsg != "boom" {
		t.Errorf("status/error_message = %q/%q, want failed/boom", status, errMsg)
	}
}

func TestRecorderWritesResources(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rd := &renderers.ReportData{
		Resources: []*models.Resource{
			{
				ID:             "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1",
				SubscriptionID: "sub1",
				ResourceGroup:  "rg1",
				Type:           "microsoft.compute/virtualmachines",
				Name:           "vm1",
				Tags:           map[string]string{"env": "prod"},
			},
		},
	}
	ctx := &pipeline.ScanContext{ReportData: rd}

	rec.StageCompleted(context.Background(), ctx, "Resource Discovery", 3, pipeline.StageStatusExecuted, time.Millisecond, nil)

	var name, tagsJSON string
	err := s.db.QueryRow(
		`SELECT name, tags_json FROM resources WHERE session_id = ? AND resource_id = ?`,
		sess.ID, rd.Resources[0].ID,
	).Scan(&name, &tagsJSON)
	if err != nil {
		t.Fatalf("query resources: %v", err)
	}
	if name != "vm1" {
		t.Errorf("name = %q, want vm1", name)
	}
	var tags map[string]string
	if err := json.Unmarshal([]byte(tagsJSON), &tags); err != nil {
		t.Fatalf("unmarshal tags_json: %v", err)
	}
	if tags["env"] != "prod" {
		t.Errorf("tags[env] = %q, want prod", tags["env"])
	}
}

func TestRecorderWritesResourcesReplacesOnRewrite(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	first := &pipeline.ScanContext{ReportData: &renderers.ReportData{
		Resources: []*models.Resource{{ID: "res-1", Name: "one"}, {ID: "res-2", Name: "two"}},
	}}
	rec.StageCompleted(context.Background(), first, "Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)

	second := &pipeline.ScanContext{ReportData: &renderers.ReportData{
		Resources: []*models.Resource{{ID: "res-1", Name: "one-renamed"}},
	}}
	rec.StageCompleted(context.Background(), second, "Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM resources WHERE session_id = ?`, sess.ID).Scan(&count); err != nil {
		t.Fatalf("count resources: %v", err)
	}
	if count != 1 {
		t.Errorf("resource count after rewrite = %d, want 1 (stage replaces wholesale)", count)
	}
}

func TestRecorderWritesGraphResultsAndCatalog(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rd := &renderers.ReportData{
		Graph: []*models.GraphResult{
			{
				RecommendationID: "rec-1",
				ResourceID:       "res-1",
				SubscriptionID:   "sub1",
				Recommendation:   "Do the thing",
				Category:         models.CategoryHighAvailability,
				Impact:           models.ImpactHigh,
				Source:           "APRL",
			},
		},
	}
	ctx := &pipeline.ScanContext{ReportData: rd}
	rec.StageCompleted(context.Background(), ctx, "Graph Scan", 4, pipeline.StageStatusExecuted, time.Millisecond, nil)

	var catalogCount, resultCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM recommendation_catalog WHERE recommendation_id = ?`, "rec-1").Scan(&catalogCount); err != nil {
		t.Fatalf("count catalog: %v", err)
	}
	if catalogCount != 1 {
		t.Errorf("catalog count = %d, want 1", catalogCount)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM recommendation_results WHERE session_id = ?`, sess.ID).Scan(&resultCount); err != nil {
		t.Fatalf("count results: %v", err)
	}
	if resultCount != 1 {
		t.Errorf("result count = %d, want 1", resultCount)
	}
}

func TestRecorderKeepsRepeatedRecommendationResourcePairs(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	mk := func(rid, res, p string) *models.GraphResult {
		return &models.GraphResult{
			RecommendationID: rid, ResourceID: res, Recommendation: "r", Source: "APRL",
			Category: models.CategoryHighAvailability, Impact: models.ImpactHigh, Param1: p,
		}
	}
	rd := &renderers.ReportData{Graph: []*models.GraphResult{
		mk("rec-1", "res-1", "port 80"), mk("rec-1", "res-1", "port 443"), mk("rec-2", "res-2", ""),
	}}
	ctx := &pipeline.ScanContext{ReportData: rd}
	rec.StageCompleted(context.Background(), ctx, "Graph Scan", 4, pipeline.StageStatusExecuted, time.Millisecond, nil)

	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM recommendation_results WHERE session_id = ?`, sess.ID).Scan(&n); err != nil {
		t.Fatalf("count results: %v", err)
	}
	if n != 3 {
		t.Errorf("result count = %d, want 3 (repeated pair keeps both rows, other findings survive)", n)
	}
	var params int
	if err := s.db.QueryRow(`SELECT COUNT(DISTINCT param1) FROM recommendation_results WHERE session_id = ? AND recommendation_id = 'rec-1'`, sess.ID).Scan(&params); err != nil {
		t.Fatalf("count params: %v", err)
	}
	if params != 2 {
		t.Errorf("distinct param1 for rec-1 = %d, want 2", params)
	}
}

func TestRecommendationMetadataIsRecordedPerSession(t *testing.T) {
	s := openTestStore(t)
	record := func(impact models.RecommendationImpact) *Session {
		sess := newTestSession(t, s)
		rd := &renderers.ReportData{Graph: []*models.GraphResult{{
			RecommendationID: "rec-1", ResourceID: "res-1", Recommendation: "r", Source: "APRL",
			Category: models.CategoryHighAvailability, Impact: impact,
		}}}
		NewRecorder(s, sess.ID, "test").StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd},
			"Graph Scan", 4, pipeline.StageStatusExecuted, time.Millisecond, nil)
		return sess
	}
	older := record(models.ImpactHigh)
	record(models.ImpactLow)

	groups, err := s.QueryResultGroups(context.Background(), older.ID, ResultQuery{})
	if err != nil {
		t.Fatalf("QueryResultGroups error = %v", err)
	}
	if len(groups.Items) != 1 || groups.Items[0].Impact != string(models.ImpactHigh) {
		t.Errorf("older session groups = %+v, want impact High unaffected by the later scan", groups.Items)
	}
}

func TestRecorderWritesPluginResults(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rd := &renderers.ReportData{
		PluginResults: []*renderers.PluginResult{
			{
				PluginName: "my-plugin",
				SheetName:  "Findings",
				Table: [][]string{
					{"ResourceId", "Finding"},
					{"res-1", "issue A"},
					{"res-2", "issue B"},
				},
			},
		},
	}
	ctx := &pipeline.ScanContext{ReportData: rd}
	rec.StageCompleted(context.Background(), ctx, "Plugin Execution", 5, pipeline.StageStatusExecuted, time.Millisecond, nil)

	var execCount int
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM plugin_executions WHERE session_id = ? AND plugin_name = ?`,
		sess.ID, "my-plugin",
	).Scan(&execCount); err != nil {
		t.Fatalf("count plugin_executions: %v", err)
	}
	if execCount != 1 {
		t.Errorf("plugin_executions count = %d, want 1", execCount)
	}

	rows, err := s.db.Query(
		`SELECT row_ordinal, data FROM plugin_result_rows WHERE session_id = ? AND plugin_name = ? ORDER BY row_ordinal`,
		sess.ID, "my-plugin",
	)
	if err != nil {
		t.Fatalf("query plugin_result_rows: %v", err)
	}
	defer func() { _ = rows.Close() }()

	var got []map[string]string
	for rows.Next() {
		var ordinal int
		var data string
		if err := rows.Scan(&ordinal, &data); err != nil {
			t.Fatalf("scan plugin_result_rows: %v", err)
		}
		var doc map[string]string
		if err := json.Unmarshal([]byte(data), &doc); err != nil {
			t.Fatalf("unmarshal data: %v", err)
		}
		got = append(got, doc)
	}
	if len(got) != 2 {
		t.Fatalf("plugin_result_rows count = %d, want 2", len(got))
	}
	if got[0]["ResourceId"] != "res-1" || got[0]["Finding"] != "issue A" {
		t.Errorf("row 0 = %+v, want ResourceId=res-1 Finding='issue A'", got[0])
	}
}

func TestPluginSheetsKeepOutputOrder(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	tbl := [][]string{{"A"}, {"x"}}
	rd := &renderers.ReportData{PluginResults: []*renderers.PluginResult{
		{PluginName: "p", SheetName: "Zeta", Table: tbl},
		{PluginName: "p", SheetName: "Alpha", Table: tbl},
		{PluginName: "p", SheetName: "Mid", Table: tbl},
	}}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, "Plugin Execution", 5, pipeline.StageStatusExecuted, time.Millisecond, nil)

	execs, err := s.LoadPluginExecutions(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("LoadPluginExecutions: %v", err)
	}
	var names []string
	for _, sh := range execs[0].Sheets {
		names = append(names, sh.Name)
	}
	if got := strings.Join(names, ","); got != "Zeta,Alpha,Mid" {
		t.Errorf("sheet order = %s, want Zeta,Alpha,Mid", got)
	}
}

func TestRunPersistedScanFinalizesCompleted(t *testing.T) {
	s := openTestStore(t)

	wantSummary := &findings.Summary{}
	summary, err := s.RunPersistedScan(
		SessionKindScan, SessionTriggerCLI, &models.ScanParams{}, "test",
		func(_ *pipeline.Scanner) (*findings.Summary, error) {
			return wantSummary, nil
		},
		nil,
	)
	if err != nil {
		t.Fatalf("RunPersistedScan() error = %v", err)
	}
	if summary != wantSummary {
		t.Error("RunPersistedScan() did not return scanFn's summary")
	}

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE status = ?`, string(SessionStatusCompleted)).Scan(&count); err != nil {
		t.Fatalf("count completed sessions: %v", err)
	}
	if count != 1 {
		t.Errorf("completed session count = %d, want 1", count)
	}
}

func TestRunPersistedScanFinalizesFailed(t *testing.T) {
	s := openTestStore(t)

	wantErr := errors.New("scan boom")
	_, err := s.RunPersistedScan(
		SessionKindScan, SessionTriggerCLI, &models.ScanParams{}, "test",
		func(_ *pipeline.Scanner) (*findings.Summary, error) {
			return nil, wantErr
		},
		nil,
	)
	if !errors.Is(err, wantErr) {
		t.Fatalf("RunPersistedScan() error = %v, want %v", err, wantErr)
	}

	var status, errMsg string
	err = s.db.QueryRow(`SELECT status, error_message FROM sessions LIMIT 1`).Scan(&status, &errMsg)
	if err != nil {
		t.Fatalf("query session: %v", err)
	}
	if status != string(SessionStatusFailed) {
		t.Errorf("status = %q, want failed", status)
	}
	if errMsg != "scan boom" {
		t.Errorf("error_message = %q, want %q", errMsg, "scan boom")
	}
}

// TestRunPersistedScanInvokesOnSessionCreated confirms a caller can learn the new session's ID
// (and other metadata) before the scan itself runs, without duplicating any create/finalize
// logic -- the capability the Wails desktop app's StartScan binding relies on.
func TestRunPersistedScanInvokesOnSessionCreated(t *testing.T) {
	s := openTestStore(t)

	var createdID string
	var scanFnRanAfterCreate bool
	_, err := s.RunPersistedScan(
		SessionKindScan, SessionTriggerCLI, &models.ScanParams{}, "test",
		func(_ *pipeline.Scanner) (*findings.Summary, error) {
			scanFnRanAfterCreate = createdID != ""
			return &findings.Summary{}, nil
		},
		func(sess *Session) {
			createdID = sess.ID
		},
	)
	if err != nil {
		t.Fatalf("RunPersistedScan() error = %v", err)
	}
	if createdID == "" {
		t.Fatal("onSessionCreated was not called")
	}
	if !scanFnRanAfterCreate {
		t.Error("scanFn ran before onSessionCreated was invoked, want onSessionCreated first")
	}

	got, err := s.GetSession(context.Background(), createdID)
	if err != nil {
		t.Fatalf("GetSession(context.Background(), %q) error = %v", createdID, err)
	}
	if got.ID != createdID {
		t.Errorf("GetSession(context.Background(), %q).ID = %q, want %q", createdID, got.ID, createdID)
	}
}

// TestRunPersistedScanPersistsSummary confirms the scan's already-computed *findings.Summary is
// written once during finalize, so LoadSessionSummary can retrieve it without reconstructing the
// report from the session's full resource/graph rows.
func TestRunPersistedScanPersistsSummary(t *testing.T) {
	s := openTestStore(t)

	wantSummary := &findings.Summary{Resources: 5, ImpactedResources: 2, RecommendationsFound: 1}
	var createdID string
	_, err := s.RunPersistedScan(
		SessionKindScan, SessionTriggerCLI, &models.ScanParams{}, "test",
		func(_ *pipeline.Scanner) (*findings.Summary, error) {
			return wantSummary, nil
		},
		func(sess *Session) { createdID = sess.ID },
	)
	if err != nil {
		t.Fatalf("RunPersistedScan() error = %v", err)
	}

	loaded, err := s.LoadSessionSummary(context.Background(), createdID)
	if err != nil {
		t.Fatalf("LoadSessionSummary(context.Background()) error = %v", err)
	}
	if loaded == nil {
		t.Fatal("LoadSessionSummary(context.Background()) = nil, want the summary persisted during RunPersistedScan")
	}
	if loaded.Resources != 5 || loaded.ImpactedResources != 2 || loaded.RecommendationsFound != 1 {
		t.Errorf("LoadSessionSummary(context.Background()) = %+v, want matching counts from scanFn's summary", loaded)
	}
}

func TestRunPersistedScanContextMarksCancelled(t *testing.T) {
	s := openTestStore(t)

	ctx, cancel := context.WithCancel(context.Background())
	_, err := s.RunPersistedScanContext(
		ctx, SessionKindScan, SessionTriggerUI, &models.ScanParams{}, "test",
		func(_ *pipeline.Scanner) (*findings.Summary, error) {
			cancel()
			return nil, errors.New("scan failed: stage x")
		},
		nil,
	)
	if err == nil {
		t.Fatal("RunPersistedScanContext() error = nil, want the scan error")
	}

	var status, trigger string
	if err := s.db.QueryRow(`SELECT status, trigger FROM sessions LIMIT 1`).Scan(&status, &trigger); err != nil {
		t.Fatalf("query session: %v", err)
	}
	if status != string(SessionStatusCancelled) || trigger != string(SessionTriggerUI) {
		t.Errorf("status, trigger = %q, %q; want cancelled, ui", status, trigger)
	}
}

func TestRecorderPersistsPartialPluginStatus(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rd := &renderers.ReportData{PluginResults: []*renderers.PluginResult{
		{PluginName: "cost", SheetName: "Cost", Partial: true, PartialReasons: []string{"r1", "r2"}, Table: [][]string{{"A"}, {"1"}}},
		{PluginName: "failed", SheetName: "failed", Partial: true, PartialReasons: []string{"scan failed: x"}},
	}}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, "Plugin Execution", 5, pipeline.StageStatusExecuted, time.Millisecond, nil)

	loaded, err := s.LoadReportData(context.Background(), sess.ID, "out", true)
	if err != nil {
		t.Fatalf("LoadReportData(context.Background()) error = %v", err)
	}
	if len(loaded.PluginResults) != 2 {
		t.Fatalf("PluginResults = %d, want 2", len(loaded.PluginResults))
	}
	for _, pr := range loaded.PluginResults {
		if !pr.Partial || len(pr.PartialReasons) == 0 {
			t.Errorf("plugin %q lost partial state: %+v", pr.PluginName, pr)
		}
	}
}

func TestRecorderToleratesDuplicateDefenderAndPolicyRows(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rd := &renderers.ReportData{
		DefenderRecommendations: []*models.DefenderRecommendation{
			{ResourceID: "/r1", RecommendationName: "Update dpkg"},
			{ResourceID: "/r1", RecommendationName: "Update dpkg"},
			{ResourceID: "/r1", RecommendationName: "Update libc"},
		},
		AzurePolicy: []*models.AzurePolicyResult{
			{ResourceID: "/r1", PolicyAssignmentID: "/a1"},
			{ResourceID: "/r1", PolicyAssignmentID: "/a1"},
		},
	}
	ctx := &pipeline.ScanContext{ReportData: rd}
	rec.StageCompleted(context.Background(), ctx, "Defender Recommendations Scan", 9, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), ctx, "Azure Policy Scan", 10, pipeline.StageStatusExecuted, time.Millisecond, nil)

	for table, want := range map[string]int{"defender_recommendations": 2, "azure_policy_results": 1} {
		var n int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE session_id = ?`, sess.ID).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != want {
			t.Errorf("%s rows = %d, want %d", table, n, want)
		}
	}
}
