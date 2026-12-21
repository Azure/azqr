// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/mcp"
)

// Findings sources accepted by azqr_query_session.
const (
	sourceRecommendations         = "recommendations"
	sourceAdvisor                 = "advisor"
	sourceDefenderPlans           = "defender_plans"
	sourceDefenderRecommendations = "defender_recommendations"
	sourcePolicy                  = "policy"
	sourceArcSQL                  = "arc_sql"
	sourceCost                    = "cost"
	sourceResources               = "resources"
)

// sourceFilters lists the filters each source accepts. Paging and sorting are always accepted.
var sourceFilters = map[string][]string{
	sourceRecommendations:         {"impact", "category", "resourceType", "subscriptionId", "resourceGroup", "recommendationId", "resourceId", "search"},
	sourceAdvisor:                 {"subscriptionId", "category", "impact", "resourceType", "search"},
	sourceDefenderPlans:           {"subscriptionId", "tier", "search"},
	sourceDefenderRecommendations: {"subscriptionId", "severity", "category", "resourceType", "search"},
	sourcePolicy:                  {"subscriptionId", "complianceState", "policy", "resourceType", "search"},
	sourceArcSQL:                  {"subscriptionId", "status", "edition", "search"},
	sourceCost:                    {"subscriptionId", "service", "search"},
	sourceResources:               {"resourceType", "subscriptionId", "resourceGroup", "location", "outOfScope", "search"},
}

type findFindingsArgs struct {
	SessionID string `json:"sessionId,omitempty" jsonschema:"Session id; empty means the latest completed session"`
	Source    string `json:"source" jsonschema:"What to query: recommendations (Well-Architected findings), advisor, defender_plans, defender_recommendations, policy, arc_sql, cost or resources"`
	Filters   bool   `json:"listFilters,omitempty" jsonschema:"Set true to return the values the filters accept for this session instead of findings"`

	Impact           string `json:"impact,omitempty" jsonschema:"recommendations, advisor: High, Medium or Low"`
	Category         string `json:"category,omitempty" jsonschema:"recommendations, advisor, defender_recommendations: category name"`
	Severity         string `json:"severity,omitempty" jsonschema:"defender_recommendations: severity"`
	Tier             string `json:"tier,omitempty" jsonschema:"defender_plans: pricing tier, for example Standard or Free"`
	ComplianceState  string `json:"complianceState,omitempty" jsonschema:"policy: compliance state, for example NonCompliant"`
	Policy           string `json:"policy,omitempty" jsonschema:"policy: policy assignment name"`
	Status           string `json:"status,omitempty" jsonschema:"arc_sql: instance status"`
	Edition          string `json:"edition,omitempty" jsonschema:"arc_sql: SQL Server edition"`
	Service          string `json:"service,omitempty" jsonschema:"cost: Azure service name"`
	ResourceType     string `json:"resourceType,omitempty" jsonschema:"Azure resource type, for example microsoft.storage/storageaccounts (not for defender_plans, arc_sql, cost)"`
	SubscriptionID   string `json:"subscriptionId,omitempty" jsonschema:"Subscription id exactly as returned by earlier results"`
	ResourceGroup    string `json:"resourceGroup,omitempty" jsonschema:"recommendations, resources: resource group name"`
	Location         string `json:"location,omitempty" jsonschema:"resources: Azure region"`
	OutOfScope       bool   `json:"outOfScope,omitempty" jsonschema:"resources: true returns the resources excluded from the scan by the scope filters instead of the scanned ones"`
	RecommendationID string `json:"recommendationId,omitempty" jsonschema:"recommendations: recommendation id, for example st-001"`
	ResourceID       string `json:"resourceId,omitempty" jsonschema:"recommendations: full resource id"`
	Search           string `json:"search,omitempty" jsonschema:"Free-text search"`
	SortBy           string `json:"sortBy,omitempty" jsonschema:"Column to sort by; an invalid value returns the accepted columns"`
	SortDesc         bool   `json:"sortDesc,omitempty" jsonschema:"Sort descending"`
	Limit            int    `json:"limit,omitempty" jsonschema:"Page size; the server applies its own maximum"`
	Offset           int    `json:"offset,omitempty" jsonschema:"Number of rows to skip"`
}

// FindingsResult is one page of findings of a source, or the filter values for a session.
type FindingsResult struct {
	SessionID   string               `json:"sessionId"`
	Source      string               `json:"source"`
	Page        any                  `json:"page,omitempty"`
	CostSummary *service.CostSummary `json:"costSummary,omitempty"`
	Filters     any                  `json:"filters,omitempty"`
}

func (a *api) registerFindingTools() {
	addTool(a.srv, "azqr_query_session",
		`Query the findings stored for a scan session, filtered and paged. Choose a source: recommendations (Well-Architected findings per resource), advisor, defender_plans, defender_recommendations, policy, arc_sql, cost or resources. Each source accepts only some filters; an unsupported filter returns the valid ones. Set listFilters to see the accepted values. Prefer filters (impact, resourceType, subscriptionId) over paging through everything.`,
		readOnlyTool("Query session data"), a.findFindings)
}

func (a *api) findFindings(ctx context.Context, _ mcp.CallToolRequest, args findFindingsArgs) (*FindingsResult, error) {
	allowed, ok := sourceFilters[args.Source]
	if !ok {
		return nil, invalidf("source %q is not supported; use one of %s", args.Source, strings.Join(sourceNames(), ", "))
	}
	if err := checkFilters(args, allowed); err != nil {
		return nil, err
	}
	svc := a.cfg.Service
	id, err := svc.ResolveSessionID(ctx, args.SessionID)
	if err != nil {
		return nil, err
	}
	res := &FindingsResult{SessionID: id, Source: args.Source}

	if args.Filters {
		res.Filters, err = a.filterValues(ctx, id, args.Source)
		return res, err
	}

	switch args.Source {
	case sourceRecommendations:
		res.Page, err = svc.QueryRecommendations(ctx, id, service.RecommendationQuery{
			Impact: service.NonEmpty(args.Impact), Category: service.NonEmpty(args.Category), ResourceType: service.NonEmpty(args.ResourceType),
			SubscriptionID: service.NonEmpty(args.SubscriptionID), ResourceGroup: service.NonEmpty(args.ResourceGroup), RecommendationID: args.RecommendationID, ResourceID: args.ResourceID, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		})
	case sourceAdvisor:
		res.Page, err = svc.QueryAdvisor(ctx, id, service.AdvisorQuery{
			SubscriptionID: args.SubscriptionID, Category: args.Category, Impact: args.Impact, Type: args.ResourceType, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		})
	case sourceDefenderPlans:
		res.Page, err = svc.QueryDefenderPlans(ctx, id, service.DefenderPlanQuery{
			SubscriptionID: args.SubscriptionID, Tier: args.Tier, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		})
	case sourceDefenderRecommendations:
		res.Page, err = svc.QueryDefenderRecommendations(ctx, id, service.DefenderRecommendationQuery{
			SubscriptionID: args.SubscriptionID, Severity: args.Severity, Category: args.Category, ResourceType: args.ResourceType, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		})
	case sourcePolicy:
		res.Page, err = svc.QueryPolicy(ctx, id, service.PolicyQuery{
			SubscriptionID: args.SubscriptionID, ComplianceState: args.ComplianceState, Policy: args.Policy, Type: args.ResourceType, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		})
	case sourceArcSQL:
		res.Page, err = svc.QueryArcSQL(ctx, id, service.ArcSQLQuery{
			SubscriptionID: args.SubscriptionID, Status: args.Status, Edition: args.Edition, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		})
	case sourceCost:
		q := service.CostQuery{
			SubscriptionID: args.SubscriptionID, Service: args.Service, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		}
		if res.Page, err = svc.QueryCosts(ctx, id, q); err != nil {
			return nil, err
		}
		res.CostSummary, err = svc.CostSummary(ctx, id, q)
	case sourceResources:
		res.Page, err = svc.QueryResources(ctx, id, service.ResourceQuery{
			Type: service.NonEmpty(args.ResourceType), SubscriptionID: service.NonEmpty(args.SubscriptionID),
			ResourceGroup: service.NonEmpty(args.ResourceGroup), Location: service.NonEmpty(args.Location), OutOfScope: args.OutOfScope, Search: args.Search,
			SortBy: args.SortBy, SortDesc: args.SortDesc, Limit: args.Limit, Offset: args.Offset,
		})
	}
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (a *api) filterValues(ctx context.Context, id, source string) (any, error) {
	switch source {
	case sourceRecommendations, sourceResources:
		return a.cfg.Service.FilterOptions(ctx, id)
	default:
		return a.cfg.Service.SourceFilterOptions(ctx, id)
	}
}

func sourceNames() []string {
	names := make([]string, 0, len(sourceFilters))
	for n := range sourceFilters {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// checkFilters rejects filters the source does not support and names the ones it does.
func checkFilters(args findFindingsArgs, allowed []string) error {
	set := map[string]string{
		"impact": args.Impact, "category": args.Category, "severity": args.Severity, "tier": args.Tier,
		"complianceState": args.ComplianceState, "policy": args.Policy, "status": args.Status, "edition": args.Edition,
		"service": args.Service, "resourceType": args.ResourceType, "subscriptionId": args.SubscriptionID,
		"resourceGroup": args.ResourceGroup, "location": args.Location, "recommendationId": args.RecommendationID,
		"resourceId": args.ResourceID, "search": args.Search,
	}
	var bad []string
	for name, v := range set {
		if v != "" && !slices.Contains(allowed, name) {
			bad = append(bad, name)
		}
	}
	if args.OutOfScope && !slices.Contains(allowed, "outOfScope") {
		bad = append(bad, "outOfScope")
	}
	if len(bad) == 0 {
		return nil
	}
	sort.Strings(bad)
	return invalidf("source %q does not support the filter(s) %s; it accepts %s (plus sortBy, sortDesc, limit and offset)",
		args.Source, strings.Join(bad, ", "), strings.Join(allowed, ", "))
}

func parseTime(name, v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, invalidf("%s must be an RFC 3339 time such as 2026-01-31T00:00:00Z", name)
	}
	return &t, nil
}
