// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/store"
)

func seedSourceData(t *testing.T, st *store.Store) string {
	t.Helper()
	sess, err := st.CreateSession(context.Background(), store.SessionKindScan, store.SessionTriggerCLI, store.NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	rec := store.NewRecorder(st, sess.ID, "test")
	stage := func(name string, rd *renderers.ReportData) {
		rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, name, 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	}
	assignment := "/subscriptions/" + testSub + "/providers/Microsoft.Authorization/policyAssignments/pa1"
	stage("Advisor Scan", &renderers.ReportData{Advisor: []*models.AdvisorResult{{
		RecommendationID: "a1", ResourceID: testResource, SubscriptionID: testSub, SubscriptionName: "Prod",
		Type: "vm", Name: "vm", Category: "Cost", Impact: "High", Description: "Resize"}}})
	stage("Defender Status Scan", &renderers.ReportData{Defender: []*models.DefenderResult{{
		SubscriptionID: testSub, SubscriptionName: "Prod", Name: "VirtualMachines", Tier: "Standard"}}})
	stage("Defender Recommendations Scan", &renderers.ReportData{DefenderRecommendations: []*models.DefenderRecommendation{{
		ResourceID: testResource, RecommendationName: "Enable MFA", SubscriptionID: testSub, ResourceGroupName: "rg1",
		ResourceType: "vm", ResourceName: "vm", Category: "Identity", RecommendationSeverity: "High",
		AzPortalLink: "https://portal.azure.com/#@/resource" + testResource}}})
	stage("Azure Policy Scan", &renderers.ReportData{AzurePolicy: []*models.AzurePolicyResult{{
		ResourceID: testResource, PolicyAssignmentID: assignment, PolicyDefinitionID: assignment, SubscriptionID: testSub,
		PolicyDisplayName: "Require tags", ComplianceState: "NonCompliant", Type: "vm", Name: "vm"}}})
	stage("Arc-enabled SQL Server Scan", &renderers.ReportData{ArcSQL: []*models.ArcSQLResult{{
		AzureArcServer: "srv", SQLInstance: "MSSQLSERVER", SubscriptionID: testSub, Status: "Connected"}}})
	stage("Cost Analysis Scan", &renderers.ReportData{Cost: []*models.CostResult{{
		SubscriptionID: testSub, SubscriptionName: "Prod", ServiceName: "Storage", Value: "12.5", Currency: "USD",
		From: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)}}})
	return sess.ID
}

func TestSourceQueriesMaskSubscriptionIDs(t *testing.T) {
	st, _ := openStore(t)
	id := seedSourceData(t, st)
	maskedSub := renderers.MaskSubscriptionID(testSub, true)

	svc := New(st, Options{})
	adv, err := svc.QueryAdvisor(context.Background(), id, AdvisorQuery{SubscriptionID: maskedSub})
	if err != nil || len(adv.Items) != 1 {
		t.Fatalf("QueryAdvisor() with masked subscription filter = %+v, %v", adv, err)
	}
	if got := adv.Items[0]; got.SubscriptionID != maskedSub || strings.Contains(got.ResourceID, testSub) {
		t.Errorf("advisor not masked: %+v", got)
	}
	dr, err := svc.QueryDefenderRecommendations(context.Background(), id, DefenderRecommendationQuery{})
	if err != nil || len(dr.Items) != 1 || strings.Contains(dr.Items[0].PortalLink, testSub) || dr.Items[0].PortalLink == "" {
		t.Errorf("defender recommendation portal link not masked: %+v, %v", dr, err)
	}
	pol, err := svc.QueryPolicy(context.Background(), id, PolicyQuery{})
	if err != nil || len(pol.Items) != 1 {
		t.Fatalf("QueryPolicy() = %+v, %v", pol, err)
	}
	if p := pol.Items[0]; strings.Contains(p.PolicyAssignmentID+p.PolicyDefinitionID+p.ResourceID+p.SubscriptionID, testSub) {
		t.Errorf("policy not masked: %+v", p)
	}
	cs, err := svc.CostSummary(context.Background(), id, CostQuery{})
	if err != nil || len(cs.Currencies) != 1 || cs.Currencies[0].BySubscription[0].Key != maskedSub || cs.Currencies[0].Total != 12.5 {
		t.Errorf("CostSummary() = %+v, %v", cs, err)
	}
	opts, err := svc.SourceFilterOptions(context.Background(), id)
	if err != nil || len(opts.Subscriptions) != 1 || opts.Subscriptions[0].ID != maskedSub {
		t.Errorf("SourceFilterOptions() = %+v, %v", opts, err)
	}
	ov, err := svc.Overview(context.Background(), id)
	if err != nil || ov.SourceCounts != (SourceCounts{Advisor: 1, DefenderPlans: 1, DefenderRecommendations: 1, Policy: 1, ArcSQL: 1, Cost: 1}) {
		t.Errorf("Overview().SourceCounts = %+v, %v", ov, err)
	}

	unmasked := New(st, Options{Unmask: true})
	adv, err = unmasked.QueryAdvisor(context.Background(), id, AdvisorQuery{})
	if err != nil || adv.Items[0].SubscriptionID != testSub || adv.Items[0].ResourceID != testResource {
		t.Errorf("unmasked advisor = %+v, %v", adv, err)
	}
}

func TestSourceQueriesInvalidSortIsInvalidArgument(t *testing.T) {
	st, _ := openStore(t)
	id := seedSourceData(t, st)
	svc := New(st, Options{})
	if _, err := svc.QueryPolicy(context.Background(), id, PolicyQuery{SortBy: "bogus"}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("QueryPolicy() invalid sort error = %v, want ErrInvalidArgument", err)
	}
	if _, err := svc.QueryCosts(context.Background(), id, CostQuery{SortBy: "bogus"}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("QueryCosts() invalid sort error = %v, want ErrInvalidArgument", err)
	}
	if _, err := New(nil, Options{}).QueryAdvisor(context.Background(), id, AdvisorQuery{}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("QueryAdvisor() without store error = %v, want ErrUnavailable", err)
	}
}

func TestResourceDetailResolvesMaskedIDs(t *testing.T) {
	st, _ := openStore(t)
	id := seedSession(t, st)
	advisorOnly := "/subscriptions/" + testSub + "/resourceGroups/rg2/providers/Microsoft.Network/publicIPAddresses/ip"
	rec := store.NewRecorder(st, id, "test")
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Advisor: []*models.AdvisorResult{
		{RecommendationID: "a1", ResourceID: testResource, SubscriptionID: testSub, Impact: "High"},
		{RecommendationID: "a2", ResourceID: advisorOnly, SubscriptionID: testSub, Impact: "Low"},
	}}}, "Advisor Scan", 3, pipeline.StageStatusExecuted, time.Millisecond, nil)
	svc := New(st, Options{})
	mask := func(v string) string { return renderers.MaskSubscriptionIDInResourceID(v, true) }

	tests := []struct {
		name         string
		resourceID   string
		wantResource bool
		wantRecs     int
		wantAdvisor  string
		wantID       string
		wantErr      error
	}{
		{name: "discovered resource", resourceID: mask(testResource), wantResource: true, wantRecs: 1, wantAdvisor: "a1"},
		{name: "advisor-only resource", resourceID: mask(advisorOnly), wantAdvisor: "a2"},
		{name: "unknown resource", resourceID: mask(advisorOnly + "x"), wantErr: ErrNotFound},
		{name: "child falls back to parent", resourceID: mask(testResource + "/recordsets/www"), wantResource: true, wantRecs: 1, wantAdvisor: "a1", wantID: mask(testResource)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.ResourceDetail(context.Background(), id, tt.resourceID)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ResourceDetail() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResourceDetail() error = %v", err)
			}
			if (got.Resource != nil) != tt.wantResource || len(got.Recommendations) != tt.wantRecs ||
				len(got.Advisor) != 1 || got.Advisor[0].RecommendationID != tt.wantAdvisor {
				t.Fatalf("ResourceDetail() = %+v", got)
			}
			wantID := tt.wantID
			if wantID == "" {
				wantID = tt.resourceID
			}
			if got.ResourceID != wantID {
				t.Errorf("ResourceDetail() ResourceID = %q, want %q", got.ResourceID, wantID)
			}
			if got.Advisor[0].ResourceID != wantID || got.Defender == nil || got.Policy == nil {
				t.Errorf("ResourceDetail() advisor ID = %q, want masked %q; lists must be non-nil", got.Advisor[0].ResourceID, tt.resourceID)
			}
		})
	}
}
