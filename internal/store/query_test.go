// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

func TestListSessionsFiltersAndOrdersNewestFirst(t *testing.T) {
	s := openTestStore(t)

	sessFull, err := s.CreateSession(context.Background(), SessionKindFull, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	if err := s.FinalizeSession(context.Background(), sessFull.ID, SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}

	time.Sleep(2 * time.Millisecond) // ensure a distinct started_at ordering
	sessPlugin, err := s.CreateSession(context.Background(), SessionKindPluginOnly, SessionTriggerMCP, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	if err := s.FinalizeSession(context.Background(), sessPlugin.ID, SessionStatusFailed, "boom"); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}

	all, err := s.ListSessions(context.Background(), SessionFilter{})
	if err != nil {
		t.Fatalf("ListSessions(context.Background()) error = %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("len(all) = %d, want 2", len(all))
	}
	if all[0].ID != sessPlugin.ID || all[1].ID != sessFull.ID {
		t.Errorf("ListSessions(context.Background()) order = [%s, %s], want newest first [%s, %s]", all[0].ID, all[1].ID, sessPlugin.ID, sessFull.ID)
	}

	byStatus, err := s.ListSessions(context.Background(), SessionFilter{Status: SessionStatusFailed})
	if err != nil {
		t.Fatalf("ListSessions(context.Background(), Status=failed) error = %v", err)
	}
	if len(byStatus) != 1 || byStatus[0].ID != sessPlugin.ID {
		t.Errorf("ListSessions(context.Background(), Status=failed) = %+v, want only %s", byStatus, sessPlugin.ID)
	}

	byKind, err := s.ListSessions(context.Background(), SessionFilter{Kind: SessionKindFull})
	if err != nil {
		t.Fatalf("ListSessions(context.Background(), Kind=full) error = %v", err)
	}
	if len(byKind) != 1 || byKind[0].ID != sessFull.ID {
		t.Errorf("ListSessions(context.Background(), Kind=full) = %+v, want only %s", byKind, sessFull.ID)
	}

	limited, err := s.ListSessions(context.Background(), SessionFilter{Limit: 1})
	if err != nil {
		t.Fatalf("ListSessions(context.Background(), Limit=1) error = %v", err)
	}
	if len(limited) != 1 || limited[0].ID != sessPlugin.ID {
		t.Errorf("ListSessions(context.Background(), Limit=1) = %+v, want only newest %s", limited, sessPlugin.ID)
	}

	offset, err := s.ListSessions(context.Background(), SessionFilter{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("ListSessions(context.Background(), Limit=1,Offset=1) error = %v", err)
	}
	if len(offset) != 1 || offset[0].ID != sessFull.ID {
		t.Errorf("ListSessions(context.Background(), Limit=1,Offset=1) = %+v, want only %s", offset, sessFull.ID)
	}
}

func TestGetSessionReturnsErrorWhenMissing(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.GetSession(context.Background(), "does-not-exist"); err == nil {
		t.Error("GetSession(context.Background()) error = nil, want not-found error")
	}
}

func TestGetSessionRoundTripsFields(t *testing.T) {
	s := openTestStore(t)
	params := NewSessionParams(&models.ScanParams{
		Subscriptions: []string{"sub1"},
		ScannerKeys:   []string{"vm"},
		Mask:          true,
	})
	sess, err := s.CreateSession(context.Background(), SessionKindFull, SessionTriggerCLI, params, "1.2.3")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	if err := s.FinalizeSession(context.Background(), sess.ID, SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}

	got, err := s.GetSession(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("GetSession(context.Background()) error = %v", err)
	}
	if got.Kind != SessionKindFull || got.Trigger != SessionTriggerCLI || got.Status != SessionStatusCompleted {
		t.Errorf("GetSession(context.Background()) = %+v, want kind/trigger/status full/cli/completed", got)
	}
	if got.AzqrVersion != "1.2.3" {
		t.Errorf("GetSession(context.Background()).AzqrVersion = %q, want 1.2.3", got.AzqrVersion)
	}
	if len(got.Params.Subscriptions) != 1 || got.Params.Subscriptions[0] != "sub1" {
		t.Errorf("GetSession(context.Background()).Params.Subscriptions = %v, want [sub1]", got.Params.Subscriptions)
	}
	if got.FinishedAt == nil || got.DurationMs == nil {
		t.Error("GetSession(context.Background()) FinishedAt/DurationMs = nil, want populated after finalize")
	}
}

func TestListStageRunsOrdersByPosition(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rec.StageCompleted(context.Background(), nil, "Initialization", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), nil, "Graph Scan", 2, pipeline.StageStatusFailed, 2*time.Millisecond, errFake)

	runs, err := s.ListStageRuns(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("ListStageRuns(context.Background()) error = %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("len(runs) = %d, want 2", len(runs))
	}
	if runs[0].StageName != "Initialization" || runs[1].StageName != "Graph Scan" {
		t.Errorf("ListStageRuns(context.Background()) order = [%s, %s], want [Initialization, Graph Scan]", runs[0].StageName, runs[1].StageName)
	}
	if runs[1].ErrorMessage != errFake.Error() {
		t.Errorf("runs[1].ErrorMessage = %q, want %q", runs[1].ErrorMessage, errFake.Error())
	}
}

func TestDeleteSessionCascades(t *testing.T) {
	s := openTestStore(t)
	sess := newTestSession(t, s)
	rec := NewRecorder(s, sess.ID, "test")

	rd := &renderers.ReportData{
		Resources: []*models.Resource{{ID: "res1", SubscriptionID: "sub1", Type: "microsoft.compute/virtualmachines", Name: "vm1"}},
	}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, "Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)

	if err := s.DeleteSession(context.Background(), sess.ID); err != nil {
		t.Fatalf("DeleteSession(context.Background()) error = %v", err)
	}

	if _, err := s.GetSession(context.Background(), sess.ID); err == nil {
		t.Error("GetSession(context.Background()) after delete = nil error, want not-found")
	}

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM resources WHERE session_id = ?`, sess.ID).Scan(&count); err != nil {
		t.Fatalf("count resources: %v", err)
	}
	if count != 0 {
		t.Errorf("resources remaining after DeleteSession(context.Background()) = %d, want 0", count)
	}

	var stageCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM session_stage_runs WHERE session_id = ?`, sess.ID).Scan(&stageCount); err != nil {
		t.Fatalf("count session_stage_runs: %v", err)
	}
	if stageCount != 0 {
		t.Errorf("session_stage_runs remaining after DeleteSession(context.Background()) = %d, want 0", stageCount)
	}
}

func TestDeleteSessionMissingReturnsError(t *testing.T) {
	s := openTestStore(t)
	if err := s.DeleteSession(context.Background(), "does-not-exist"); err == nil {
		t.Error("DeleteSession(context.Background()) error = nil, want not-found error")
	}
}

func TestLoadReportDataRoundTripsAllDomains(t *testing.T) {
	s := openTestStore(t)
	params := NewSessionParams(&models.ScanParams{Stages: models.NewStageConfigsWithDefaults()})
	sess, err := s.CreateSession(context.Background(), SessionKindFull, SessionTriggerCLI, params, "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	rec := NewRecorder(s, sess.ID, "test")

	resourceID := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"
	rd := &renderers.ReportData{
		Resources: []*models.Resource{
			{ID: resourceID, SubscriptionID: "sub1", ResourceGroup: "rg1", Type: "microsoft.compute/virtualmachines", Name: "vm1", Tags: map[string]string{"env": "prod"}},
		},
	}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, "Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)

	graphRD := &renderers.ReportData{
		Graph: []*models.GraphResult{
			{
				RecommendationID: "rec-1", ResourceType: "microsoft.compute/virtualmachines",
				Recommendation: "Do the thing", LongDescription: "Long", PotentialBenefits: "Benefits",
				ResourceID: resourceID, SubscriptionID: "sub1", SubscriptionName: "Sub One",
				ResourceGroup: "rg1", Name: "vm1", Category: models.CategorySecurity, Impact: models.ImpactHigh,
				Learn: "https://example.test", Source: "APRL",
			},
		},
	}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: graphRD}, "Graph Scan", 2, pipeline.StageStatusExecuted, time.Millisecond, nil)

	advisorRD := &renderers.ReportData{
		Advisor: []*models.AdvisorResult{{RecommendationID: "adv-1", ResourceID: resourceID, SubscriptionID: "sub1", SubscriptionName: "Sub One", Type: "microsoft.compute/virtualmachines", Name: "vm1", Category: "Cost", Impact: "High", Description: "desc"}},
	}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: advisorRD}, "Advisor Scan", 3, pipeline.StageStatusExecuted, time.Millisecond, nil)

	defenderRD := &renderers.ReportData{
		Defender: []*models.DefenderResult{{SubscriptionID: "sub1", SubscriptionName: "Sub One", Name: "VirtualMachines", Tier: "Standard"}},
	}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: defenderRD}, "Defender Status Scan", 4, pipeline.StageStatusExecuted, time.Millisecond, nil)

	pluginRD := &renderers.ReportData{
		PluginResults: []*renderers.PluginResult{
			{PluginName: "region-selection", SheetName: "Regions", Table: [][]string{{"Region", "Score"}, {"eastus", "10"}}},
		},
	}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: pluginRD}, "Plugin Execution", 5, pipeline.StageStatusExecuted, time.Millisecond, nil)

	loaded, err := s.LoadReportData(context.Background(), sess.ID, "out", true)
	if err != nil {
		t.Fatalf("LoadReportData(context.Background()) error = %v", err)
	}

	if len(loaded.Resources) != 1 || loaded.Resources[0].ID != resourceID {
		t.Errorf("loaded.Resources = %+v, want one resource %s", loaded.Resources, resourceID)
	}
	if loaded.Resources[0].Tags["env"] != "prod" {
		t.Errorf("loaded.Resources[0].Tags = %v, want env=prod", loaded.Resources[0].Tags)
	}
	if len(loaded.Graph) != 1 || loaded.Graph[0].RecommendationID != "rec-1" {
		t.Errorf("loaded.Graph = %+v, want one result rec-1", loaded.Graph)
	}
	if len(loaded.Advisor) != 1 || loaded.Advisor[0].RecommendationID != "adv-1" {
		t.Errorf("loaded.Advisor = %+v, want one result adv-1", loaded.Advisor)
	}
	if len(loaded.Defender) != 1 || loaded.Defender[0].Name != "VirtualMachines" {
		t.Errorf("loaded.Defender = %+v, want one result VirtualMachines", loaded.Defender)
	}
	if len(loaded.PluginResults) != 1 || loaded.PluginResults[0].PluginName != "region-selection" {
		t.Errorf("loaded.PluginResults = %+v, want one result region-selection", loaded.PluginResults)
	}
	if len(loaded.PluginResults[0].Table) != 2 || len(loaded.PluginResults[0].Table[0]) != 2 {
		t.Errorf("loaded.PluginResults[0].Table = %+v, want 2 rows x 2 cols", loaded.PluginResults[0].Table)
	}
	if loaded.Summary == nil || len(loaded.Summary.Recommendations) != 1 {
		t.Errorf("loaded.Summary = %+v, want one recommendation built from catalog", loaded.Summary)
	}
	if loaded.Stages == nil {
		t.Fatal("loaded.Stages = nil, want a non-nil StageConfigs (exporters dereference it unconditionally)")
	}
	if !loaded.Stages.IsStageEnabled(models.StageNameGraph) {
		t.Error("loaded.Stages.IsStageEnabled(graph) = false, want true (graph is always enabled)")
	}
	if len(loaded.ResourceTypeCount) != 1 || loaded.ResourceTypeCount[0].Count != 1 {
		t.Errorf("loaded.ResourceTypeCount = %+v, want one entry with count 1", loaded.ResourceTypeCount)
	}
}

func TestLoadReportDataMissingSessionReturnsError(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.LoadReportData(context.Background(), "does-not-exist", "out", true); err == nil {
		t.Error("LoadReportData(context.Background()) error = nil, want not-found error")
	}
}

var errFake = fakeErr("boom")

type fakeErr string

func (e fakeErr) Error() string { return string(e) }

func TestListSessionsPageAndSessionTrend(t *testing.T) {
	s := openTestStore(t)
	var ids []string
	for i, impacted := range []int{5, 3, 1} {
		id := seedMixedSession(t, s)
		ids = append(ids, id)
		if err := s.SaveSessionSummary(context.Background(), id, &findings.Summary{
			Resources: 10, ImpactedResources: impacted,
			ImpactedByImpact: map[string]int{"High": impacted, "Low": i},
		}); err != nil {
			t.Fatalf("SaveSessionSummary(context.Background()) error = %v", err)
		}
		if err := s.FinalizeSession(context.Background(), id, SessionStatusCompleted, ""); err != nil {
			t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	running, err := s.CreateSession(context.Background(), SessionKindFull, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}

	page, err := s.ListSessionsPage(context.Background(), SessionListFilter{Status: SessionStatusCompleted, Limit: 2})
	if err != nil {
		t.Fatalf("ListSessionsPage(context.Background()) error = %v", err)
	}
	if page.Total != 3 || len(page.Items) != 2 || !page.HasMore || page.Items[0].Session.ID != ids[2] {
		t.Errorf("page = total %d items %d hasMore %v, want 3/2/true newest first", page.Total, len(page.Items), page.HasMore)
	}
	if c := page.Items[0].Counts; c == nil || c.ImpactedResources != 1 || c.ImpactedHigh != 1 {
		t.Errorf("counts = %+v, want impacted 1", c)
	}
	all, _ := s.ListSessionsPage(context.Background(), SessionListFilter{ScopeID: ScopeID(NewSessionParams(nil))})
	if all.Total != 4 {
		t.Errorf("scope filter total = %d, want 4", all.Total)
	}
	for _, it := range all.Items {
		if it.Session.ID == running.ID && it.Counts != nil {
			t.Errorf("running session counts = %+v, want unknown (nil)", it.Counts)
		}
	}

	sorts := []struct {
		name string
		f    SessionListFilter
		want []string
	}{
		{"impacted ascending, unknown last", SessionListFilter{SortBy: "impacted_resources"}, []string{ids[2], ids[1], ids[0], running.ID}},
		{"impacted descending, unknown last", SessionListFilter{SortBy: "impacted_resources", SortDesc: true}, []string{ids[0], ids[1], ids[2], running.ID}},
		{"equal counts tie-break newest first", SessionListFilter{SortBy: "resources_count", Status: SessionStatusCompleted}, []string{ids[2], ids[1], ids[0]}},
	}
	for _, tc := range sorts {
		t.Run(tc.name, func(t *testing.T) {
			page, err := s.ListSessionsPage(context.Background(), tc.f)
			if err != nil {
				t.Fatalf("ListSessionsPage(%+v) error = %v", tc.f, err)
			}
			got := make([]string, 0, len(page.Items))
			for _, it := range page.Items {
				got = append(got, it.Session.ID)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("ListSessionsPage(%+v) order = %v, want %v", tc.f, got, tc.want)
			}
		})
	}
	if _, err := s.ListSessionsPage(context.Background(), SessionListFilter{SortBy: "id; DROP TABLE sessions"}); !errors.Is(err, ErrInvalidSort) {
		t.Errorf("ListSessionsPage invalid sort error = %v, want ErrInvalidSort", err)
	}

	trend, err := s.SessionTrend(context.Background(), ScopeID(NewSessionParams(nil)), 0)
	if err != nil {
		t.Fatalf("SessionTrend(context.Background()) error = %v", err)
	}
	if len(trend) != 3 || trend[0].SessionID != ids[0] || trend[2].Counts.ImpactedResources != 1 || trend[0].ByImpact["High"] != 5 {
		t.Errorf("trend = %+v, want 3 points oldest first with counts", trend)
	}
	if empty, _ := s.SessionTrend(context.Background(), "", 10); len(empty) != 0 {
		t.Errorf("trend for empty scope = %+v, want none", empty)
	}
}
