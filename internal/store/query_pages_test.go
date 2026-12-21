// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
)

// seedResourcesAndGraphResults writes n resources and n graph results for a new session,
// returning the session ID. IDs are zero-padded so lexical (resource_id) ordering matches
// numeric ordering, which LoadResourcesPage/LoadGraphResultsPage rely on.
func seedResourcesAndGraphResults(t *testing.T, s *Store, n int) string {
	t.Helper()

	params := NewSessionParams(&models.ScanParams{Stages: models.NewStageConfigsWithDefaults()})
	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, params, "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	rec := NewRecorder(s, sess.ID, "test")

	resources := make([]*models.Resource, 0, n)
	graph := make([]*models.GraphResult, 0, n)
	for i := range n {
		resourceID := fmt.Sprintf("/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm%02d", i)
		resources = append(resources, &models.Resource{
			ID: resourceID, SubscriptionID: "sub1", ResourceGroup: "rg1",
			Type: "microsoft.compute/virtualmachines", Name: fmt.Sprintf("vm%02d", i),
		})
		graph = append(graph, &models.GraphResult{
			RecommendationID: fmt.Sprintf("rec-%02d", i), ResourceType: "microsoft.compute/virtualmachines",
			Recommendation: "Do the thing", ResourceID: resourceID, SubscriptionID: "sub1",
			SubscriptionName: "Sub One", ResourceGroup: "rg1", Name: fmt.Sprintf("vm%02d", i),
			Category: models.CategorySecurity, Impact: models.ImpactHigh, Source: "APRL",
		})
	}

	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Resources: resources}},
		"Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: graph}},
		"Graph Scan", 2, pipeline.StageStatusExecuted, time.Millisecond, nil)

	return sess.ID
}

func TestLoadResourcesPagePaginatesDeterministically(t *testing.T) {
	s := openTestStore(t)
	sessionID := seedResourcesAndGraphResults(t, s, 5)

	page1, hasMore, err := s.LoadResourcesPage(context.Background(), sessionID, 2, 0)
	if err != nil {
		t.Fatalf("LoadResourcesPage(context.Background()) error = %v", err)
	}
	if !hasMore {
		t.Errorf("LoadResourcesPage(context.Background()) hasMore = false, want true (5 rows, page size 2)")
	}
	if len(page1) != 2 || page1[0].Name != "vm00" || page1[1].Name != "vm01" {
		t.Errorf("LoadResourcesPage(context.Background()) page1 = %+v, want [vm00, vm01]", page1)
	}

	page3, hasMore, err := s.LoadResourcesPage(context.Background(), sessionID, 2, 4)
	if err != nil {
		t.Fatalf("LoadResourcesPage(context.Background()) error = %v", err)
	}
	if hasMore {
		t.Errorf("LoadResourcesPage(context.Background()) hasMore = true, want false (last page)")
	}
	if len(page3) != 1 || page3[0].Name != "vm04" {
		t.Errorf("LoadResourcesPage(context.Background()) page3 = %+v, want [vm04]", page3)
	}
}

func TestLoadResourcesPageClampsNonPositiveAndOversizedLimit(t *testing.T) {
	s := openTestStore(t)
	sessionID := seedResourcesAndGraphResults(t, s, 3)

	page, _, err := s.LoadResourcesPage(context.Background(), sessionID, 0, 0)
	if err != nil {
		t.Fatalf("LoadResourcesPage(context.Background()) error = %v", err)
	}
	if len(page) != 3 {
		t.Errorf("LoadResourcesPage(context.Background(), limit=0) returned %d rows, want 3 (DefaultResultPageSize applied)", len(page))
	}

	page, _, err = s.LoadResourcesPage(context.Background(), sessionID, MaxResultPageSize+500, 0)
	if err != nil {
		t.Fatalf("LoadResourcesPage(context.Background()) error = %v", err)
	}
	if len(page) != 3 {
		t.Errorf("LoadResourcesPage(context.Background(), limit=MaxResultPageSize+500) returned %d rows, want 3", len(page))
	}
}

// TestLoadResourcesPageAndGraphResultsPageClampNegativeOffset confirms a negative offset behaves
// identically to offset 0 (first page) rather than erroring or producing a driver-dependent
// result, per the review follow-up (RV-002) hardening the paginated loaders for every backend.
func TestLoadResourcesPageAndGraphResultsPageClampNegativeOffset(t *testing.T) {
	s := openTestStore(t)
	sessionID := seedResourcesAndGraphResults(t, s, 5)

	resourcesAtNegative, hasMoreNeg, err := s.LoadResourcesPage(context.Background(), sessionID, 2, -10)
	if err != nil {
		t.Fatalf("LoadResourcesPage(context.Background(), offset=-10) error = %v", err)
	}
	resourcesAtZero, hasMoreZero, err := s.LoadResourcesPage(context.Background(), sessionID, 2, 0)
	if err != nil {
		t.Fatalf("LoadResourcesPage(context.Background(), offset=0) error = %v", err)
	}
	if len(resourcesAtNegative) != len(resourcesAtZero) || hasMoreNeg != hasMoreZero {
		t.Fatalf("LoadResourcesPage(context.Background(), offset=-10) = (%+v, %t), want same as offset=0 (%+v, %t)",
			resourcesAtNegative, hasMoreNeg, resourcesAtZero, hasMoreZero)
	}
	for i := range resourcesAtNegative {
		if resourcesAtNegative[i].Name != resourcesAtZero[i].Name {
			t.Errorf("LoadResourcesPage(context.Background(), offset=-10)[%d].Name = %q, want %q (same as offset=0)",
				i, resourcesAtNegative[i].Name, resourcesAtZero[i].Name)
		}
	}

	graphAtNegative, _, err := s.LoadGraphResultsPage(context.Background(), sessionID, 2, -10)
	if err != nil {
		t.Fatalf("LoadGraphResultsPage(context.Background(), offset=-10) error = %v", err)
	}
	graphAtZero, _, err := s.LoadGraphResultsPage(context.Background(), sessionID, 2, 0)
	if err != nil {
		t.Fatalf("LoadGraphResultsPage(context.Background(), offset=0) error = %v", err)
	}
	if len(graphAtNegative) != 2 || graphAtNegative[0].RecommendationID != graphAtZero[0].RecommendationID {
		t.Errorf("LoadGraphResultsPage(context.Background(), offset=-10) = %+v, want same as offset=0 %+v", graphAtNegative, graphAtZero)
	}
}

func TestClampOffsetClampsNegativeToZero(t *testing.T) {
	if got := clampOffset(-5); got != 0 {
		t.Errorf("clampOffset(-5) = %d, want 0", got)
	}
	if got := clampOffset(0); got != 0 {
		t.Errorf("clampOffset(0) = %d, want 0", got)
	}
	if got := clampOffset(42); got != 42 {
		t.Errorf("clampOffset(42) = %d, want 42 (unchanged)", got)
	}
}

func TestLoadGraphResultsPagePaginatesDeterministically(t *testing.T) {
	s := openTestStore(t)
	sessionID := seedResourcesAndGraphResults(t, s, 5)

	page1, hasMore, err := s.LoadGraphResultsPage(context.Background(), sessionID, 2, 0)
	if err != nil {
		t.Fatalf("LoadGraphResultsPage(context.Background()) error = %v", err)
	}
	if !hasMore {
		t.Errorf("LoadGraphResultsPage(context.Background()) hasMore = false, want true (5 rows, page size 2)")
	}
	if len(page1) != 2 || page1[0].RecommendationID != "rec-00" || page1[1].RecommendationID != "rec-01" {
		t.Errorf("LoadGraphResultsPage(context.Background()) page1 = %+v, want [rec-00, rec-01]", page1)
	}

	page3, hasMore, err := s.LoadGraphResultsPage(context.Background(), sessionID, 2, 4)
	if err != nil {
		t.Fatalf("LoadGraphResultsPage(context.Background()) error = %v", err)
	}
	if hasMore {
		t.Errorf("LoadGraphResultsPage(context.Background()) hasMore = true, want false (last page)")
	}
	if len(page3) != 1 || page3[0].RecommendationID != "rec-04" {
		t.Errorf("LoadGraphResultsPage(context.Background()) page3 = %+v, want [rec-04]", page3)
	}
}

func TestLoadResourcesPageMissingSessionReturnsEmpty(t *testing.T) {
	s := openTestStore(t)

	page, hasMore, err := s.LoadResourcesPage(context.Background(), "does-not-exist", 10, 0)
	if err != nil {
		t.Fatalf("LoadResourcesPage(context.Background()) error = %v, want nil (no rows, not a failure)", err)
	}
	if hasMore {
		t.Errorf("LoadResourcesPage(context.Background()) hasMore = true, want false")
	}
	if len(page) != 0 {
		t.Errorf("LoadResourcesPage(context.Background()) = %+v, want empty", page)
	}
}

// seedMixedSession records a session with varied types, subscriptions, locations, impacts and
// an SLA finding plus a case-only duplicate finding, and returns its ID.
func seedMixedSession(t *testing.T, s *Store) string {
	t.Helper()
	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	rec := NewRecorder(s, sess.ID, "test")

	vm1 := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"
	vm2 := "/subscriptions/sub2/resourceGroups/rg2/providers/Microsoft.Compute/virtualMachines/vm2"
	st1 := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Storage/storageAccounts/st1"
	const vmType, stType = "microsoft.compute/virtualmachines", "microsoft.storage/storageaccounts"
	resources := []*models.Resource{
		{ID: vm1, SubscriptionID: "sub1", ResourceGroup: "rg1", Type: vmType, Location: "eastus", Name: "vm1"},
		{ID: vm2, SubscriptionID: "sub2", ResourceGroup: "rg2", Type: vmType, Location: "westus", Name: "vm2"},
		{ID: st1, SubscriptionID: "sub1", ResourceGroup: "rg1", Type: stType, Location: "eastus", Name: "st1"},
	}
	g := func(rid, resID, sub, rg, name, rtype string, cat models.RecommendationCategory, imp models.RecommendationImpact) *models.GraphResult {
		return &models.GraphResult{RecommendationID: rid, ResourceType: rtype, Recommendation: "Rec " + rid,
			ResourceID: resID, SubscriptionID: sub, SubscriptionName: "Sub " + sub, ResourceGroup: rg, Name: name,
			Category: cat, Impact: imp, Source: "APRL"}
	}
	graph := []*models.GraphResult{
		g("rec-a", vm1, "sub1", "rg1", "vm1", vmType, models.CategorySecurity, models.ImpactHigh),
		g("rec-a", vm2, "sub2", "rg2", "vm2", vmType, models.CategorySecurity, models.ImpactHigh),
		g("rec-b", vm1, "sub1", "rg1", "vm1", vmType, models.CategoryGovernance, models.ImpactLow),
		g("rec-c", st1, "sub1", "rg1", "st1", stType, models.CategoryHighAvailability, models.ImpactMedium),
		g("rec-sla", vm1, "sub1", "rg1", "vm1", vmType, models.CategorySLA, models.ImpactHigh),
	}
	excluded := []*models.Resource{{ID: "/subscriptions/sub3/resourceGroups/rg3/providers/Microsoft.Compute/virtualMachines/skipped", SubscriptionID: "sub3", ResourceGroup: "rg3", Type: vmType, Location: "eastus", Name: "skipped"}}
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Resources: resources, ExludedResources: excluded}},
		"Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: graph}},
		"Graph Scan", 2, pipeline.StageStatusExecuted, time.Millisecond, nil)
	return sess.ID
}

func TestQueryResourcesAndResultsFilterSortAndCount(t *testing.T) {
	s := openTestStore(t)
	id := seedMixedSession(t, s)

	rp, err := s.QueryResources(context.Background(), id, ResourceQuery{SubscriptionID: []string{"SUB1"}, SortBy: "name", SortDesc: true, Limit: 1})
	if err != nil {
		t.Fatalf("QueryResources(context.Background()) error = %v", err)
	}
	if rp.Total != 2 || len(rp.Items) != 1 || !rp.HasMore || rp.Items[0].Name != "vm1" {
		t.Errorf("QueryResources page = total %d items %d hasMore %v first %v, want total 2, 1 item, hasMore, vm1", rp.Total, len(rp.Items), rp.HasMore, rp.Items)
	}
	rp, err = s.QueryResources(context.Background(), id, ResourceQuery{OutOfScope: true})
	if err != nil || rp.Total != 1 || rp.Items[0].Name != "skipped" {
		t.Errorf("QueryResources out of scope = %+v err = %v, want only the excluded resource", rp, err)
	}
	rp, err = s.QueryResources(context.Background(), id, ResourceQuery{Search: "st_", Location: []string{"eastus"}})
	if err != nil || rp.Total != 0 {
		t.Errorf("QueryResources search with escaped underscore total = %v err = %v, want 0", rp, err)
	}

	pp, err := s.QueryResults(context.Background(), id, ResultQuery{Impact: []string{"High"}, SortBy: "resource_id", SortDesc: true})
	if err != nil {
		t.Fatalf("QueryResults(context.Background()) error = %v", err)
	}
	if pp.Total != 2 || !strings.Contains(pp.Items[0].ResourceID, "vm2") {
		t.Errorf("QueryResults High total = %d first = %s, want 2 starting with vm2", pp.Total, pp.Items[0].ResourceID)
	}
	pp, err = s.QueryResults(context.Background(), id, ResultQuery{SortBy: "impact", Search: "REC-"})
	if err != nil || pp.Items[len(pp.Items)-1].Impact != models.ImpactLow {
		t.Errorf("QueryResults impact sort last = %v err = %v, want Low last", pp.Items, err)
	}

	if _, err := s.QueryResults(context.Background(), id, ResultQuery{SortBy: "name; DROP TABLE sessions"}); !errors.Is(err, ErrInvalidSort) {
		t.Errorf("QueryResults invalid sort error = %v, want ErrInvalidSort", err)
	}
	if _, err := s.QueryResources(context.Background(), id, ResourceQuery{SortBy: "bogus"}); !errors.Is(err, ErrInvalidSort) {
		t.Errorf("QueryResources invalid sort error = %v, want ErrInvalidSort", err)
	}

	forVM1, err := s.ListResultsForResource(context.Background(), id, strings.ToUpper("/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"))
	if err != nil || len(forVM1) != 3 {
		t.Errorf("ListResultsForResource(context.Background()) = %d results err = %v, want 3", len(forVM1), err)
	}

	opts, err := s.LoadFilterOptions(context.Background(), id)
	if err != nil {
		t.Fatalf("LoadFilterOptions(context.Background()) error = %v", err)
	}
	if len(opts.Subscriptions) != 2 || opts.Subscriptions[0].Name != "Sub sub1" || len(opts.Locations) != 2 || len(opts.ResourceTypes) != 2 {
		t.Errorf("LoadFilterOptions(context.Background()) = %+v, want 2 subscriptions (named), 2 locations, 2 types", opts)
	}
}

func TestQueryMultiValueFilters(t *testing.T) {
	s := openTestStore(t)
	id := seedMixedSession(t, s)

	results := []struct {
		name string
		q    ResultQuery
		want int
	}{
		{"two impacts are OR-ed", ResultQuery{Impact: []string{"High", "Low"}}, 3},
		{"impact and category are AND-ed", ResultQuery{Impact: []string{"High", "Medium"}, Category: []string{string(models.CategorySecurity)}}, 2},
		{"empty values are ignored", ResultQuery{Impact: []string{"", "Medium"}, Source: []string{""}}, 1},
		{"resource types match case-insensitively", ResultQuery{ResourceType: []string{"Microsoft.Storage/storageAccounts", "MICROSOFT.COMPUTE/VIRTUALMACHINES"}}, 4},
	}
	for _, tc := range results {
		t.Run(tc.name, func(t *testing.T) {
			page, err := s.QueryResults(context.Background(), id, tc.q)
			if err != nil || page.Total != tc.want {
				t.Errorf("QueryResults(%+v) total = %v, err = %v, want %d", tc.q, page, err, tc.want)
			}
		})
	}

	resources := []struct {
		name string
		q    ResourceQuery
		want int
	}{
		{"two locations are OR-ed", ResourceQuery{Location: []string{"EastUS", "westus"}}, 3},
		{"type and subscription are AND-ed", ResourceQuery{Type: []string{"Microsoft.Compute/virtualMachines"}, SubscriptionID: []string{"sub2", "sub3"}}, 1},
	}
	for _, tc := range resources {
		t.Run(tc.name, func(t *testing.T) {
			page, err := s.QueryResources(context.Background(), id, tc.q)
			if err != nil || page.Total != tc.want {
				t.Errorf("QueryResources(%+v) total = %v, err = %v, want %d", tc.q, page, err, tc.want)
			}
		})
	}
}

func TestLoadFacetsMatchQueryTotals(t *testing.T) {
	s := openTestStore(t)
	id := seedMixedSession(t, s)

	f, err := s.LoadFacets(context.Background(), id)
	if err != nil {
		t.Fatalf("LoadFacets() error = %v", err)
	}
	results := map[string]struct {
		counts []FacetCount
		query  func(string) ResultQuery
	}{
		"impact":         {f.Recommendations.Impact, func(v string) ResultQuery { return ResultQuery{Impact: []string{v}} }},
		"category":       {f.Recommendations.Category, func(v string) ResultQuery { return ResultQuery{Category: []string{v}} }},
		"source":         {f.Recommendations.Source, func(v string) ResultQuery { return ResultQuery{Source: []string{v}} }},
		"resourceType":   {f.Recommendations.ResourceType, func(v string) ResultQuery { return ResultQuery{ResourceType: []string{v}} }},
		"subscriptionId": {f.Recommendations.SubscriptionID, func(v string) ResultQuery { return ResultQuery{SubscriptionID: []string{v}} }},
		"resourceGroup":  {f.Recommendations.ResourceGroup, func(v string) ResultQuery { return ResultQuery{ResourceGroup: []string{v}} }},
	}
	for name, tc := range results {
		if len(tc.counts) == 0 {
			t.Errorf("recommendation facet %s is empty", name)
		}
		for _, c := range tc.counts {
			page, err := s.QueryResults(context.Background(), id, tc.query(c.Key))
			if err != nil || page.Total != c.Count {
				t.Errorf("recommendation facet %s %q = %d, QueryResults total = %v (err %v)", name, c.Key, c.Count, page, err)
			}
		}
	}
	resources := map[string]struct {
		counts []FacetCount
		query  func(string) ResourceQuery
	}{
		"type":           {f.Resources.Type, func(v string) ResourceQuery { return ResourceQuery{Type: []string{v}} }},
		"subscriptionId": {f.Resources.SubscriptionID, func(v string) ResourceQuery { return ResourceQuery{SubscriptionID: []string{v}} }},
		"resourceGroup":  {f.Resources.ResourceGroup, func(v string) ResourceQuery { return ResourceQuery{ResourceGroup: []string{v}} }},
		"location":       {f.Resources.Location, func(v string) ResourceQuery { return ResourceQuery{Location: []string{v}} }},
	}
	for name, tc := range resources {
		if len(tc.counts) == 0 {
			t.Errorf("resource facet %s is empty", name)
		}
		for _, c := range tc.counts {
			page, err := s.QueryResources(context.Background(), id, tc.query(c.Key))
			if err != nil || page.Total != c.Count {
				t.Errorf("resource facet %s %q = %d, QueryResources total = %v (err %v)", name, c.Key, c.Count, page, err)
			}
		}
	}
	if got := f.Recommendations.Impact; len(got) != 3 || got[0] != (FacetCount{Key: "High", Count: 2}) {
		t.Errorf("impact facets = %+v, want High 2 first of 3", got)
	}
}

func TestLoadSessionAggregatesMatchFindingsSummary(t *testing.T) {
	s := openTestStore(t)
	id := seedMixedSession(t, s)

	agg, err := s.LoadSessionAggregates(context.Background(), id, 2)
	if err != nil {
		t.Fatalf("LoadSessionAggregates(context.Background()) error = %v", err)
	}
	rd, err := s.LoadReportData(context.Background(), id, "out", false)
	if err != nil {
		t.Fatalf("LoadReportData(context.Background()) error = %v", err)
	}
	want := findings.Build(rd.Recommendations, rd.Graph, len(rd.Resources))

	if agg.Resources != want.Resources || agg.ImpactedResources != want.ImpactedResources || agg.RecommendationsFound != want.RecommendationsFound {
		t.Errorf("totals = %d/%d/%d, want %d/%d/%d", agg.Resources, agg.ImpactedResources, agg.RecommendationsFound,
			want.Resources, want.ImpactedResources, want.RecommendationsFound)
	}
	toMap := func(cs []Count) map[string]int {
		m := map[string]int{}
		for _, c := range cs {
			m[c.Key] = c.Count
		}
		return m
	}
	if !reflect.DeepEqual(toMap(agg.ImpactedByImpact), want.ImpactedByImpact) {
		t.Errorf("ImpactedByImpact = %v, want %v", toMap(agg.ImpactedByImpact), want.ImpactedByImpact)
	}
	if !reflect.DeepEqual(toMap(agg.ImpactedByCategory), want.ImpactedByCategory) {
		t.Errorf("ImpactedByCategory = %v, want %v", toMap(agg.ImpactedByCategory), want.ImpactedByCategory)
	}
	if len(agg.TopRecommendations) != 2 || agg.TopRecommendations[0].RecommendationID != "rec-a" || agg.TopRecommendations[0].ImpactedResources != 2 {
		t.Errorf("TopRecommendations = %+v, want rec-a (2) first of 2", agg.TopRecommendations)
	}
	if toMap(agg.ImpactedBySubscription)["sub1"] != 3 || toMap(agg.ResourcesByLocation)["eastus"] != 2 || toMap(agg.ResourcesByType)["microsoft.compute/virtualmachines"] != 2 {
		t.Errorf("dimension aggregates unexpected: %+v", agg)
	}
}

func TestQueryResultGroups(t *testing.T) {
	s := openTestStore(t)
	id := seedMixedSession(t, s)
	vm1 := "/subscriptions/sub1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1"
	// A case-only duplicate of vm1 must not count as a second impacted resource.
	if _, err := s.db.Exec(`INSERT INTO recommendation_results (session_id, recommendation_id, resource_id, subscription_id)
		VALUES (?, ?, ?, ?)`, id, "rec-a", strings.ToUpper(vm1), "sub1"); err != nil {
		t.Fatalf("insert case-only duplicate error = %v", err)
	}

	tests := []struct {
		name      string
		q         ResultQuery
		wantTotal int
		wantIDs   []string
		wantFirst int
	}{
		{"default sorts by impacted then impact", ResultQuery{}, 3, []string{"rec-a", "rec-c", "rec-b"}, 2},
		{"SLA results appear only when asked for by category", ResultQuery{Category: []string{"SLA"}}, 1, []string{"rec-sla"}, 1},
		{"subscription filter counts within the filtered rows", ResultQuery{SubscriptionID: []string{"SUB1"}, SortBy: "recommendation_id"}, 3, []string{"rec-a", "rec-b", "rec-c"}, 1},
		{"impact filter and paging", ResultQuery{Impact: []string{"High"}, SortBy: "impacted", SortDesc: true, Limit: 1}, 1, []string{"rec-a"}, 2},
		{"impact sort descending ties break by id", ResultQuery{Impact: []string{"High", "Low"}, SortBy: "impact", SortDesc: true}, 2, []string{"rec-b", "rec-a"}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			page, err := s.QueryResultGroups(context.Background(), id, tc.q)
			if err != nil {
				t.Fatalf("QueryResultGroups(%+v) error = %v", tc.q, err)
			}
			ids := make([]string, 0, len(page.Items))
			for _, g := range page.Items {
				ids = append(ids, g.RecommendationID)
			}
			if page.Total != tc.wantTotal || !reflect.DeepEqual(ids, tc.wantIDs) || page.Items[0].ImpactedResources != tc.wantFirst {
				t.Errorf("QueryResultGroups(%+v) = total %d ids %v first %+v, want total %d ids %v first impacted %d",
					tc.q, page.Total, ids, page.Items[0], tc.wantTotal, tc.wantIDs, tc.wantFirst)
			}
		})
	}
	if _, err := s.QueryResultGroups(context.Background(), id, ResultQuery{SortBy: "resource_id"}); !errors.Is(err, ErrInvalidSort) {
		t.Errorf("QueryResultGroups invalid sort error = %v, want ErrInvalidSort", err)
	}
}
