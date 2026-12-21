// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

func TestLoadResourceFindings(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	sess, err := s.CreateSession(ctx, SessionKindFull, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	rec := NewRecorder(s, sess.ID, "test")
	stage := func(name string, rd *renderers.ReportData) {
		rec.StageCompleted(ctx, &pipeline.ScanContext{ReportData: rd}, name, 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	}
	vm := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"
	lower := strings.ToLower(vm)
	other := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm2"
	orphan := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Network/publicIPAddresses/ip1"

	stage("Resource Discovery", &renderers.ReportData{Resources: []*models.Resource{
		{ID: vm, SubscriptionID: "sub1", ResourceGroup: "rg1", Type: "microsoft.compute/virtualmachines", Name: "vm1"},
		{ID: other, SubscriptionID: "sub1", ResourceGroup: "rg1", Type: "microsoft.compute/virtualmachines", Name: "vm2"},
	}})
	stage("Graph Scan", &renderers.ReportData{Graph: []*models.GraphResult{
		{RecommendationID: "r-low", ResourceID: vm, Impact: models.ImpactLow, Category: models.CategorySecurity, Source: "APRL"},
		{RecommendationID: "r-high", ResourceID: lower, Impact: models.ImpactHigh, Category: models.CategorySecurity, Source: "APRL"},
		{RecommendationID: "r-other", ResourceID: other, Impact: models.ImpactHigh, Category: models.CategorySecurity, Source: "APRL"},
	}})
	stage("Advisor Scan", &renderers.ReportData{Advisor: []*models.AdvisorResult{
		{RecommendationID: "a2", ResourceID: lower, SubscriptionID: "sub1", Impact: "High"},
		{RecommendationID: "a1", ResourceID: vm, SubscriptionID: "sub1", Impact: "Low"},
		{RecommendationID: "a3", ResourceID: other, SubscriptionID: "sub1", Impact: "Low"},
		{RecommendationID: "a4", ResourceID: orphan, SubscriptionID: "sub1", Impact: "Low"},
	}})
	stage("Azure Policy Scan", &renderers.ReportData{AzurePolicy: []*models.AzurePolicyResult{
		{ResourceID: lower, PolicyAssignmentID: "pa1", SubscriptionID: "sub1", PolicyDisplayName: "Require tags"},
	}})

	tests := []struct {
		name                                            string
		resourceID                                      string
		wantResource                                    bool
		wantRecs, wantAdvisor, wantDefender, wantPolicy []string
	}{
		{
			name: "every source, case-insensitive", resourceID: strings.ToUpper(vm), wantResource: true,
			wantRecs: []string{"r-high", "r-low"}, wantAdvisor: []string{"a1", "a2"}, wantPolicy: []string{"pa1"},
		},
		{name: "findings only", resourceID: orphan, wantAdvisor: []string{"a4"}},
		{name: "unknown", resourceID: "/subscriptions/sub1/nothing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.LoadResourceFindings(ctx, sess.ID, tt.resourceID)
			if err != nil {
				t.Fatalf("LoadResourceFindings() error = %v", err)
			}
			if (got.Resource != nil) != tt.wantResource {
				t.Fatalf("Resource = %+v, want present %v", got.Resource, tt.wantResource)
			}
			if tt.wantResource && got.Resource.ID != vm {
				t.Errorf("Resource.ID = %q, want %q", got.Resource.ID, vm)
			}
			assertIDs(t, "recommendations", got.Recommendations, func(r *models.GraphResult) string { return r.RecommendationID }, tt.wantRecs)
			assertIDs(t, "advisor", got.Advisor, func(r *models.AdvisorResult) string { return r.RecommendationID }, tt.wantAdvisor)
			assertIDs(t, "defender", got.Defender, func(r *models.DefenderRecommendation) string { return r.RecommendationName }, tt.wantDefender)
			assertIDs(t, "policy", got.Policy, func(r *models.AzurePolicyResult) string { return r.PolicyAssignmentID }, tt.wantPolicy)
			if wantEmpty := !tt.wantResource && len(tt.wantAdvisor) == 0; got.Empty() != wantEmpty {
				t.Errorf("Empty() = %v, want %v", got.Empty(), wantEmpty)
			}
		})
	}

	ids, err := s.FindSourceResourceIDs(ctx, sess.ID, "publicIPAddresses/IP1")
	if err != nil || len(ids) != 1 || ids[0] != orphan {
		t.Errorf("FindSourceResourceIDs() = %v, %v; want [%s]", ids, err, orphan)
	}
}

func assertIDs[T any](t *testing.T, what string, items []T, key func(T) string, want []string) {
	t.Helper()
	got := make([]string, 0, len(items))
	for _, it := range items {
		got = append(got, key(it))
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}
