// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/service"
	"github.com/Azure/azqr/internal/store"
)

// seedSources adds one row per additional result source to an existing session.
func seedSources(st *store.Store, sessionID string) {
	rec := store.NewRecorder(st, sessionID, "test")
	stage := func(name string, rd *renderers.ReportData) {
		rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd}, name, 3, pipeline.StageStatusExecuted, time.Millisecond, nil)
	}
	assignment := "/subscriptions/" + testSub + "/providers/Microsoft.Authorization/policyAssignments/pa"
	stage("Advisor Scan", &renderers.ReportData{Advisor: []*models.AdvisorResult{
		{RecommendationID: "a1", ResourceID: testResource, SubscriptionID: testSub, Type: "vm", Name: "vm", Category: "Cost", Impact: "High"},
		{RecommendationID: "a2", ResourceID: testResource, SubscriptionID: testSub, Type: "vm", Name: "vm", Category: "Security", Impact: "Low"},
	}})
	stage("Defender Status Scan", &renderers.ReportData{Defender: []*models.DefenderResult{
		{SubscriptionID: testSub, Name: "VirtualMachines", Tier: "Standard"}}})
	stage("Defender Recommendations Scan", &renderers.ReportData{DefenderRecommendations: []*models.DefenderRecommendation{{
		ResourceID: testResource, RecommendationName: "Enable MFA", SubscriptionID: testSub, RecommendationSeverity: "High",
		AzPortalLink: "https://portal.azure.com/#@/resource" + testResource}}})
	stage("Azure Policy Scan", &renderers.ReportData{AzurePolicy: []*models.AzurePolicyResult{{
		ResourceID: testResource, PolicyAssignmentID: assignment, SubscriptionID: testSub,
		PolicyDisplayName: "Require tags", ComplianceState: "NonCompliant"}}})
	stage("Arc-enabled SQL Server Scan", &renderers.ReportData{ArcSQL: []*models.ArcSQLResult{{
		AzureArcServer: "srv", SQLInstance: "MSSQLSERVER", SubscriptionID: testSub, Status: "Connected"}}})
	stage("Cost Analysis Scan", &renderers.ReportData{Cost: []*models.CostResult{
		{SubscriptionID: testSub, ServiceName: "Storage", Value: "10", Currency: "USD"},
		{SubscriptionID: testSub, ServiceName: "Compute", Value: "5.5", Currency: "USD"},
	}})
}

func TestSourceEndpoints(t *testing.T) {
	e := newEnvWith(t, seedSources)
	base := "/api/v1/sessions/" + e.sessionID
	wantMasked := renderers.MaskSubscriptionID(testSub, true)

	var adv service.AdvisorPage
	decode(t, e.do(t, "GET", base+"/advisor?impact=High&sortBy=category&sortDesc=true&limit=5", nil), &adv)
	if adv.Total != 1 || adv.Items[0].SubscriptionID != wantMasked || strings.Contains(adv.Items[0].ResourceID, testSub) {
		t.Errorf("advisor = %+v, want one masked High item", adv)
	}
	var plans service.DefenderPlanPage
	decode(t, e.do(t, "GET", base+"/defender/plans?tier=standard", nil), &plans)
	if plans.Total != 1 || plans.Items[0].SubscriptionID != wantMasked {
		t.Errorf("defender plans = %+v", plans)
	}
	var recs service.DefenderRecommendationPage
	decode(t, e.do(t, "GET", base+"/defender/recommendations?severity=High", nil), &recs)
	if recs.Total != 1 || strings.Contains(recs.Items[0].PortalLink, testSub) {
		t.Errorf("defender recommendations = %+v, want masked portal link", recs)
	}
	var pol service.PolicyPage
	decode(t, e.do(t, "GET", base+"/policy?complianceState=NonCompliant&policy=Require+tags", nil), &pol)
	if pol.Total != 1 || strings.Contains(pol.Items[0].PolicyAssignmentID, testSub) {
		t.Errorf("policy = %+v, want masked assignment id", pol)
	}
	var arc service.ArcSQLPage
	decode(t, e.do(t, "GET", base+"/arc-sql?status=Connected", nil), &arc)
	if arc.Total != 1 || arc.Items[0].AzureArcServer != "srv" {
		t.Errorf("arc sql = %+v", arc)
	}
	var costs service.CostPage
	decode(t, e.do(t, "GET", base+"/costs?sortBy=value&sortDesc=true", nil), &costs)
	if costs.Total != 2 || costs.Items[0].ServiceName != "Storage" {
		t.Errorf("costs = %+v, want Storage first", costs)
	}
	var sum service.CostSummary
	decode(t, e.do(t, "GET", base+"/costs/summary?subscriptionId="+wantMasked, nil), &sum)
	if len(sum.Currencies) != 1 || sum.Currencies[0].Total != 15.5 {
		t.Errorf("cost summary = %+v, want 15.5 USD", sum)
	}
	var opts service.SourceFilterOptions
	decode(t, e.do(t, "GET", base+"/source-filters", nil), &opts)
	if len(opts.Subscriptions) != 1 || opts.Subscriptions[0].ID != wantMasked || len(opts.CostServices) != 2 {
		t.Errorf("source filters = %+v", opts)
	}
	var ov service.Overview
	decode(t, e.do(t, "GET", base+"/overview", nil), &ov)
	if ov.SourceCounts.Advisor != 2 || ov.SourceCounts.Cost != 2 || ov.SourceCounts.Policy != 1 {
		t.Errorf("overview source counts = %+v", ov.SourceCounts)
	}
}

func TestSourceEndpointErrors(t *testing.T) {
	e := newEnvWith(t, seedSources)
	base := "/api/v1/sessions/" + e.sessionID
	for path, want := range map[string]int{
		base + "/advisor?sortBy=bogus":              400,
		base + "/policy?sortDesc=maybe":             400,
		base + "/costs?limit=-1":                    400,
		base + "/defender/plans?sortBy=name%3BDROP": 400,
		base + "/costs/bad":                         404,
	} {
		if got := e.do(t, "GET", path, nil).StatusCode; got != want {
			t.Errorf("GET %s = %d, want %d", path, got, want)
		}
	}
}

func TestResourceDetailEndpoint(t *testing.T) {
	e := newEnvWith(t, seedSources)
	base := "/api/v1/sessions/" + e.sessionID + "/resource?resourceId="
	masked := renderers.MaskSubscriptionIDInResourceID(testResource, true)

	resp := e.do(t, "GET", base+url.QueryEscape(masked), nil)
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("GET resource = %d, %v, want 200", resp.StatusCode, err)
	}
	var raw map[string]json.RawMessage
	var detail service.ResourceDetail
	if err := errors.Join(json.Unmarshal(body, &raw), json.Unmarshal(body, &detail)); err != nil {
		t.Fatalf("decode resource detail: %v", err)
	}
	for _, key := range []string{"resource", "recommendations", "advisor", "defender", "policy"} {
		if v, ok := raw[key]; !ok || string(v) == "null" {
			t.Errorf("resource detail %q = %s, want a value", key, v)
		}
	}
	if detail.Resource == nil || detail.Resource.ID != masked || len(detail.Recommendations) != 1 ||
		len(detail.Advisor) != 2 || len(detail.Defender) != 1 || len(detail.Policy) != 1 {
		t.Errorf("resource detail = %+v", detail)
	}

	for path, want := range map[string]int{
		"/api/v1/sessions/" + e.sessionID + "/resource": 400,
		base + url.QueryEscape("/subscriptions/none"):   404,
		"/api/v1/sessions/nope/resource?resourceId=x":   404,
	} {
		if got := e.do(t, "GET", path, nil).StatusCode; got != want {
			t.Errorf("GET %s = %d, want %d", path, got, want)
		}
	}
}
