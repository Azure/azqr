// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

func recordStage(t *testing.T, s *Store, sessionID, stage string, rd *renderers.ReportData) {
	t.Helper()
	NewRecorder(s, sessionID, "test").StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd},
		stage, 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
}

func TestRecorderPersistsDiagnosticsFindings(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")
	stage := func(name string, rd *renderers.ReportData) {
		rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, name, 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	}
	rd := &renderers.ReportData{Graph: []*models.GraphResult{{RecommendationID: "g1", ResourceID: "/r1"}}}
	stage("Graph Scan", rd)
	rd.Graph = append(rd.Graph, &models.GraphResult{RecommendationID: "diag1", ResourceID: "/r1"})
	stage("Diagnostics Settings Scan", rd)

	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM recommendation_results WHERE session_id = ?`, sess.ID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Errorf("recommendation_results = %d, want 2 (graph + diagnostics)", n)
	}
}

func TestRecorderKeepsDistinctPolicyDefinitions(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	recordStage(t, s, sess.ID, "Azure Policy Scan", &renderers.ReportData{AzurePolicy: []*models.AzurePolicyResult{
		{ResourceID: "/r1", PolicyAssignmentID: "/a1", PolicyDefinitionID: "/d1"},
		{ResourceID: "/r1", PolicyAssignmentID: "/a1", PolicyDefinitionID: "/d2"},
		{ResourceID: "/r1", PolicyAssignmentID: "/a1", PolicyDefinitionID: "/d2"},
	}})

	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM azure_policy_results WHERE session_id = ?`, sess.ID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 2 {
		t.Errorf("azure_policy_results = %d, want 2 distinct definitions", n)
	}
}

func TestHeaderOnlyPluginSheetIsStored(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	recordStage(t, s, sess.ID, "Plugin Execution", &renderers.ReportData{PluginResults: []*renderers.PluginResult{
		{PluginName: "p", SheetName: "Empty", Table: [][]string{{"B", "A"}}},
	}})
	ctx := context.Background()

	execs, err := s.LoadPluginExecutions(ctx, sess.ID)
	if err != nil || len(execs) != 1 || len(execs[0].Sheets) != 1 || execs[0].Sheets[0].Name != "Empty" || execs[0].Sheets[0].Rows != 0 {
		t.Fatalf("LoadPluginExecutions() = %+v, %v; want one empty sheet", execs, err)
	}
	table, err := s.LoadPluginSheet(ctx, sess.ID, "p", "Empty")
	if err != nil || len(table) != 1 || table[0][0] != "B" || table[0][1] != "A" {
		t.Errorf("LoadPluginSheet(Empty) = %v, %v; want headers [B A] only", table, err)
	}
	if _, err := s.LoadPluginSheet(ctx, sess.ID, "p", "Nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("LoadPluginSheet(Nope) error = %v, want ErrNotFound", err)
	}
}

func TestLoadReportDataMasksPluginCells(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	const sub = "11111111-2222-3333-4444-555555555555"
	recordStage(t, s, sess.ID, "Plugin Execution", &renderers.ReportData{PluginResults: []*renderers.PluginResult{
		{PluginName: "p", SheetName: "S", Table: [][]string{
			{"Subscription ID", "Link"},
			{sub, "/subscriptions/" + sub + "/resourceGroups/rg"},
		}},
	}})

	for _, tt := range []struct {
		mask bool
		want []string
	}{
		{true, []string{"xxxxxxxx-xxxx-xxxx-xxxx-xxxxx" + sub[29:], "/subscriptions/xxxxxxxx-xxxx-xxxx-xxxx-xxxxx" + sub[29:] + "/resourceGroups/rg"}},
		{false, []string{sub, "/subscriptions/" + sub + "/resourceGroups/rg"}},
	} {
		rd, err := s.LoadReportData(context.Background(), sess.ID, "out", tt.mask)
		if err != nil {
			t.Fatalf("LoadReportData(mask=%v): %v", tt.mask, err)
		}
		row := rd.PluginResults[0].Table[1]
		if row[0] != tt.want[0] || row[1] != tt.want[1] {
			t.Errorf("mask=%v row = %v, want %v", tt.mask, row, tt.want)
		}
	}
}

func TestFindSourceResourceIDsIncludesRecommendations(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	child := "/subscriptions/sub1/resourceGroups/rg/providers/Microsoft.Network/dnszones/z/A/rec1"
	recordStage(t, s, sess.ID, "Graph Scan", &renderers.ReportData{Graph: []*models.GraphResult{{RecommendationID: "g1", ResourceID: child}}})

	got, err := s.FindSourceResourceIDs(context.Background(), sess.ID, "/a/rec1")
	if err != nil || len(got) != 1 || got[0] != child {
		t.Errorf("FindSourceResourceIDs() = %v, %v; want [%s]", got, err, child)
	}
}

func TestRunPersistedScanStopsHeartbeatOnPanic(t *testing.T) {
	s := openTestStore(t)
	before := goroutineCount()
	func() {
		defer func() { _ = recover() }()
		_, _ = s.RunPersistedScan(SessionKindScan, SessionTriggerCLI, &models.ScanParams{}, "test",
			func(*pipeline.Scanner) (*findings.Summary, error) { panic("boom") }, nil)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for goroutineCount() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := goroutineCount(); got > before {
		t.Errorf("goroutines after panic = %d, want <= %d (heartbeat leaked)", got, before)
	}
}

func goroutineCount() int { return runtime.NumGoroutine() }
