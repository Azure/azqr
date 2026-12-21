// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

// seedSourceSession records one row set per additional result source and returns the session ID.
func seedSourceSession(t *testing.T, s *Store) string {
	t.Helper()
	sess, err := s.CreateSession(context.Background(), SessionKindFull, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	rec := NewRecorder(s, sess.ID, "test")
	stage := func(name string, rd *renderers.ReportData) {
		rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, name, 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	}
	vm1 := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"
	vm2 := "/subscriptions/sub2/resourceGroups/rg2/providers/Microsoft.Compute/virtualMachines/vm2"

	stage("Advisor Scan", &renderers.ReportData{Advisor: []*models.AdvisorResult{
		{RecommendationID: "a1", ResourceID: vm1, SubscriptionID: "sub1", SubscriptionName: "Sub One", Type: "vm", Name: "vm1", Category: "Cost", Impact: "Low", Description: "Resize"},
		{RecommendationID: "a2", ResourceID: vm2, SubscriptionID: "sub2", SubscriptionName: "Sub Two", Type: "vm", Name: "vm2", Category: "Security", Impact: "High", Description: "Patch"},
		{RecommendationID: "a3", ResourceID: vm1, SubscriptionID: "sub1", SubscriptionName: "Sub One", Type: "vm", Name: "vm1", Category: "Reliability", Impact: "Medium", Description: "Backup"},
	}})
	stage("Defender Status Scan", &renderers.ReportData{Defender: []*models.DefenderResult{
		{SubscriptionID: "sub1", SubscriptionName: "Sub One", Name: "VirtualMachines", Tier: "Standard"},
		{SubscriptionID: "sub1", SubscriptionName: "Sub One", Name: "Containers", Tier: "Free"},
		{SubscriptionID: "sub2", SubscriptionName: "Sub Two", Name: "VirtualMachines", Tier: "Free"},
	}})
	stage("Defender Recommendations Scan", &renderers.ReportData{DefenderRecommendations: []*models.DefenderRecommendation{
		{ResourceID: vm1, RecommendationName: "Enable MFA", SubscriptionID: "sub1", ResourceGroupName: "rg1", ResourceType: "vm", ResourceName: "vm1", Category: "Identity", RecommendationSeverity: "Low"},
		{ResourceID: vm2, RecommendationName: "Close ports", SubscriptionID: "sub2", ResourceGroupName: "rg2", ResourceType: "vm", ResourceName: "vm2", Category: "Network", RecommendationSeverity: "High"},
	}})
	stage("Azure Policy Scan", &renderers.ReportData{AzurePolicy: []*models.AzurePolicyResult{
		{ResourceID: vm1, PolicyAssignmentID: "pa1", SubscriptionID: "sub1", PolicyDisplayName: "Require tags", ComplianceState: "NonCompliant", Type: "vm", Name: "vm1"},
		{ResourceID: vm2, PolicyAssignmentID: "pa1", SubscriptionID: "sub2", PolicyDisplayName: "Require tags", ComplianceState: "Compliant", Type: "vm", Name: "vm2"},
		{ResourceID: vm2, PolicyAssignmentID: "pa2", SubscriptionID: "sub2", PolicyDisplayName: "Allowed regions", ComplianceState: "NonCompliant", Type: "vm", Name: "vm2"},
	}})
	stage("Arc-enabled SQL Server Scan", &renderers.ReportData{ArcSQL: []*models.ArcSQLResult{
		{AzureArcServer: "srv1", SQLInstance: "MSSQLSERVER", SubscriptionID: "sub1", Status: "Connected", Edition: "Enterprise", Version: "2019"},
		{AzureArcServer: "srv2", SQLInstance: "MSSQLSERVER", SubscriptionID: "sub2", Status: "Disconnected", Edition: "Standard", Version: "2022"},
	}})
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 30, 23, 59, 59, 0, time.UTC)
	stage("Cost Analysis Scan", &renderers.ReportData{Cost: []*models.CostResult{
		{SubscriptionID: "sub1", SubscriptionName: "Sub One", ServiceName: "Storage", Value: "9.5", Currency: "USD", From: from, To: to},
		{SubscriptionID: "sub1", SubscriptionName: "Sub One", ServiceName: "Virtual Machines", Value: "100", Currency: "USD", From: from, To: to},
		{SubscriptionID: "sub2", SubscriptionName: "Sub Two", ServiceName: "Storage", Value: "20.25", Currency: "USD", From: from, To: to},
		{SubscriptionID: "sub2", SubscriptionName: "Sub Two", ServiceName: "Support", Value: "5", Currency: "EUR", From: from, To: to},
	}})
	return sess.ID
}

func TestQuerySourcesFilterSortAndCount(t *testing.T) {
	s := openTestStore(t)
	id := seedSourceSession(t, s)

	adv, err := s.QueryAdvisor(context.Background(), id, AdvisorQuery{SubscriptionID: "SUB1", SortBy: "impact", Limit: 1})
	if err != nil || adv.Total != 2 || !adv.HasMore || adv.Items[0].Impact != "Medium" {
		t.Errorf("QueryAdvisor() = %+v err = %v, want total 2, hasMore, Medium first", adv, err)
	}
	adv, err = s.QueryAdvisor(context.Background(), id, AdvisorQuery{Impact: "high", Search: "PATCH"})
	if err != nil || adv.Total != 1 || adv.Items[0].RecommendationID != "a2" {
		t.Errorf("QueryAdvisor() filter = %+v err = %v, want a2 only", adv, err)
	}

	dp, err := s.QueryDefenderPlans(context.Background(), id, DefenderPlanQuery{Tier: "free", SortBy: "subscription_id", SortDesc: true})
	if err != nil || dp.Total != 2 || dp.Items[0].SubscriptionID != "sub2" {
		t.Errorf("QueryDefenderPlans() = %+v err = %v, want 2 free plans, sub2 first", dp, err)
	}

	dr, err := s.QueryDefenderRecommendations(context.Background(), id, DefenderRecommendationQuery{SortBy: "severity"})
	if err != nil || dr.Total != 2 || dr.Items[0].RecommendationSeverity != "High" {
		t.Errorf("QueryDefenderRecommendations() = %+v err = %v, want High first", dr, err)
	}

	pp, err := s.QueryPolicy(context.Background(), id, PolicyQuery{ComplianceState: "NonCompliant", Policy: "require tags"})
	if err != nil || pp.Total != 1 || pp.Items[0].SubscriptionID != "sub1" {
		t.Errorf("QueryPolicy() = %+v err = %v, want one sub1 row", pp, err)
	}

	as, err := s.QueryArcSQL(context.Background(), id, ArcSQLQuery{Status: "Connected"})
	if err != nil || as.Total != 1 || as.Items[0].AzureArcServer != "srv1" {
		t.Errorf("QueryArcSQL() = %+v err = %v, want srv1 only", as, err)
	}

	cp, err := s.QueryCosts(context.Background(), id, CostQuery{Service: "storage", SortBy: "value", SortDesc: true})
	if err != nil || cp.Total != 2 || cp.Items[0].Value != "20.25" || cp.Items[0].From.IsZero() {
		t.Errorf("QueryCosts() = %+v err = %v, want numeric desc sort with dates", cp, err)
	}
	cp, err = s.QueryCosts(context.Background(), id, CostQuery{SortBy: "value", Limit: 2, Offset: 3})
	if err != nil || cp.Total != 4 || len(cp.Items) != 1 || cp.HasMore || cp.Offset != 3 {
		t.Errorf("QueryCosts() paging = %+v err = %v, want last of 4 rows", cp, err)
	}
}

func TestQuerySourcesRejectInvalidSort(t *testing.T) {
	s := openTestStore(t)
	id := seedSourceSession(t, s)
	bad := "name; DROP TABLE sessions"
	checks := map[string]error{}
	_, checks["advisor"] = s.QueryAdvisor(context.Background(), id, AdvisorQuery{SortBy: bad})
	_, checks["defender plans"] = s.QueryDefenderPlans(context.Background(), id, DefenderPlanQuery{SortBy: bad})
	_, checks["defender recommendations"] = s.QueryDefenderRecommendations(context.Background(), id, DefenderRecommendationQuery{SortBy: bad})
	_, checks["policy"] = s.QueryPolicy(context.Background(), id, PolicyQuery{SortBy: bad})
	_, checks["arc sql"] = s.QueryArcSQL(context.Background(), id, ArcSQLQuery{SortBy: bad})
	_, checks["costs"] = s.QueryCosts(context.Background(), id, CostQuery{SortBy: bad})
	for name, err := range checks {
		if !errors.Is(err, ErrInvalidSort) {
			t.Errorf("%s: invalid sort error = %v, want ErrInvalidSort", name, err)
		}
	}
}

func TestSourceCountsOptionsAndCostSummary(t *testing.T) {
	s := openTestStore(t)
	id := seedSourceSession(t, s)

	c, err := s.LoadSourceCounts(context.Background(), id)
	if err != nil || *c != (SourceCounts{Advisor: 3, DefenderPlans: 3, DefenderRecommendations: 2, Policy: 3, ArcSQL: 2, Cost: 4}) {
		t.Errorf("LoadSourceCounts(context.Background()) = %+v err = %v", c, err)
	}

	opts, err := s.LoadSourceOptions(context.Background(), id)
	if err != nil {
		t.Fatalf("LoadSourceOptions(context.Background()) error = %v", err)
	}
	if len(opts.Subscriptions) != 2 || opts.Subscriptions[1].Name != "Sub Two" || len(opts.PolicyNames) != 2 ||
		len(opts.AdvisorImpacts) != 3 || len(opts.CostServices) != 3 || len(opts.ArcEditions) != 2 {
		t.Errorf("LoadSourceOptions(context.Background()) = %+v", opts)
	}

	sums, err := s.LoadCostSummary(context.Background(), id, CostQuery{})
	if err != nil || len(sums) != 2 {
		t.Fatalf("LoadCostSummary(context.Background()) = %+v err = %v, want 2 currencies", sums, err)
	}
	usd := sums[0]
	if usd.Currency != "USD" || usd.Total != 129.75 || len(usd.BySubscription) != 2 || usd.BySubscription[0].Key != "sub1" ||
		usd.BySubscription[0].Name != "Sub One" || usd.ByService[0].Key != "Virtual Machines" || usd.ByService[1].Total != 29.75 {
		t.Errorf("USD summary = %+v", usd)
	}
	filtered, err := s.LoadCostSummary(context.Background(), id, CostQuery{SubscriptionID: "sub2", Service: "support"})
	if err != nil || len(filtered) != 1 || filtered[0].Currency != "EUR" || filtered[0].Total != 5 {
		t.Errorf("LoadCostSummary(context.Background()) filtered = %+v err = %v, want EUR 5", filtered, err)
	}
}
