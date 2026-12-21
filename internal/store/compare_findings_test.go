// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

// seedFindingsSession records a session with the given graph results and returns its ID.
func seedFindingsSession(t *testing.T, s *Store, params SessionParams, graph []*models.GraphResult) string {
	t.Helper()
	sess, err := s.CreateSession(context.Background(), SessionKindFull, SessionTriggerCLI, params, "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	NewRecorder(s, sess.ID, "test").StageCompleted(context.Background(),
		&pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: graph}}, "Graph Scan", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	return sess.ID
}

func TestCompareFindings(t *testing.T) {
	s := openTestStore(t)
	vm1 := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"
	vm2 := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm2"
	disk1 := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/disks/disk1"
	g := func(rid, resID, name string, cat models.RecommendationCategory, imp models.RecommendationImpact) *models.GraphResult {
		return &models.GraphResult{RecommendationID: rid, ResourceType: "microsoft.compute/virtualmachines", Recommendation: "Rec " + rid,
			ResourceID: resID, SubscriptionID: "sub1", ResourceGroup: "rg1", Name: name, Category: cat, Impact: imp, Source: "APRL"}
	}
	source := seedFindingsSession(t, s, SessionParams{}, []*models.GraphResult{
		g("rec-1", vm1, "vm1", models.CategorySecurity, models.ImpactHigh),
		g("rec-1", disk1, "disk1", models.CategorySecurity, models.ImpactHigh),
		g("rec-2", vm1, "vm1", models.CategoryGovernance, models.ImpactLow),
		g("rec-sla", vm1, "vm1", models.CategorySLA, models.ImpactHigh),
	})
	target := seedFindingsSession(t, s, SessionParams{}, []*models.GraphResult{
		g("rec-1", strings.ToUpper(vm1), "vm1", models.CategorySecurity, models.ImpactHigh),
		g("rec-3", vm2, "vm2", models.CategorySecurity, models.ImpactMedium),
		g("rec-sla", vm2, "vm2", models.CategorySLA, models.ImpactHigh),
	})
	other := seedFindingsSession(t, s, SessionParams{Subscriptions: []string{"sub-2"}}, nil)

	type row struct{ change, rec, res string }
	tests := []struct {
		name      string
		src, tgt  string
		q         FindingCompareQuery
		wantErr   error
		wantTotal int
		wantRows  []row
		wantMore  bool
	}{
		{name: "all changes sorted by change then impact", src: source, tgt: target, wantTotal: 4, wantRows: []row{
			{FindingNew, "rec-3", vm2}, {FindingResolved, "rec-1", disk1}, {FindingResolved, "rec-2", vm1},
			{FindingUnchanged, "rec-1", strings.ToUpper(vm1)},
		}},
		{name: "case-only resource ID difference is unchanged", src: source, tgt: target, q: FindingCompareQuery{Change: FindingUnchanged},
			wantTotal: 1, wantRows: []row{{FindingUnchanged, "rec-1", strings.ToUpper(vm1)}}},
		{name: "resolved filtered by impact", src: source, tgt: target, q: FindingCompareQuery{Change: FindingResolved, Impact: "Low"},
			wantTotal: 1, wantRows: []row{{FindingResolved, "rec-2", vm1}}},
		{name: "search matches resource name", src: source, tgt: target, q: FindingCompareQuery{Search: "DISK"},
			wantTotal: 1, wantRows: []row{{FindingResolved, "rec-1", disk1}}},
		{name: "paging", src: source, tgt: target, q: FindingCompareQuery{Limit: 1, Offset: 1},
			wantTotal: 4, wantRows: []row{{FindingResolved, "rec-1", disk1}}, wantMore: true},
		{name: "invalid change", src: source, tgt: target, q: FindingCompareQuery{Change: "added"}, wantErr: ErrInvalidArgument},
		{name: "scope mismatch", src: source, tgt: other, wantErr: ErrInvalidArgument},
		{name: "unknown session", src: source, tgt: "missing", wantErr: ErrNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page, err := s.CompareFindings(context.Background(), tc.src, tc.tgt, tc.q)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("CompareFindings(%+v) error = %v, want %v", tc.q, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("CompareFindings(%+v) error = %v", tc.q, err)
			}
			rows := make([]row, 0, len(page.Items))
			for _, f := range page.Items {
				rows = append(rows, row{f.Change, f.RecommendationID, f.ResourceID})
			}
			if page.Total != tc.wantTotal || page.HasMore != tc.wantMore || !reflect.DeepEqual(rows, tc.wantRows) {
				t.Errorf("CompareFindings(%+v) = total %d hasMore %v rows %v, want total %d hasMore %v rows %v",
					tc.q, page.Total, page.HasMore, rows, tc.wantTotal, tc.wantMore, tc.wantRows)
			}
			if want := (FindingChangeSummary{New: 1, Resolved: 2, Unchanged: 1}); page.Summary != want {
				t.Errorf("CompareFindings(%+v) summary = %+v, want %+v (unfiltered)", tc.q, page.Summary, want)
			}
		})
	}
}
