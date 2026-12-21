// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"strings"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/mcp"
)

type compareArgs struct {
	SourceSessionID string `json:"sourceSessionId" jsonschema:"The older session id (baseline)"`
	TargetSessionID string `json:"targetSessionId" jsonschema:"The newer session id to compare against the baseline"`
	Section         string `json:"section,omitempty" jsonschema:"resources, recommendations, or empty for both"`
	ChangeType      string `json:"changeType,omitempty" jsonschema:"added, removed or changed"`
	ResourceType    string `json:"resourceType,omitempty" jsonschema:"Only changes of this resource type"`
	Impact          string `json:"impact,omitempty" jsonschema:"Only recommendations of this impact"`
	Category        string `json:"category,omitempty" jsonschema:"Only recommendations of this category"`
	Search          string `json:"search,omitempty" jsonschema:"Free-text search"`
	Limit           int    `json:"limit,omitempty" jsonschema:"Page size for each change list"`
	Offset          int    `json:"offset,omitempty" jsonschema:"Number of changes to skip in each list"`
}

type listServicesArgs struct {
	Search string `json:"search,omitempty" jsonschema:"Only entries whose abbreviation or resource type contains this text"`
}

// ServiceType maps a scan service abbreviation to an Azure resource type.
type ServiceType struct {
	Abbreviation string `json:"abbreviation"`
	ResourceType string `json:"resourceType"`
}

// ServiceList lists the services azqr can scan.
type ServiceList struct {
	Services []ServiceType `json:"services"`
}

type catalogArgs struct {
	ResourceType string `json:"resourceType,omitempty" jsonschema:"Only recommendations for this resource type"`
	Impact       string `json:"impact,omitempty" jsonschema:"High, Medium or Low"`
	Category     string `json:"category,omitempty" jsonschema:"Category name"`
	Search       string `json:"search,omitempty" jsonschema:"Free-text search over id and text"`
	Limit        int    `json:"limit,omitempty" jsonschema:"Page size, default 50, maximum 200"`
	Offset       int    `json:"offset,omitempty" jsonschema:"Number of recommendations to skip"`
}

// RecommendationCatalog is one page of the recommendations azqr can check.
type RecommendationCatalog struct {
	Items      []renderers.RecommendationInfo `json:"items"`
	Total      int                            `json:"total"`
	Limit      int                            `json:"limit"`
	Offset     int                            `json:"offset"`
	HasMore    bool                           `json:"hasMore"`
	NextOffset *int                           `json:"nextOffset,omitempty"`
}

const (
	catalogDefaultLimit = 50
	catalogMaxLimit     = 200
)

func (a *api) registerReferenceTools() {
	addTool(a.srv, "azqr_compare_sessions",
		`Compare two stored scan sessions: resources added or removed and recommendations whose number of impacted resources changed. Use it to see drift or confirm that fixes worked. Returns summary counts plus a page of each change list.`,
		readOnlyTool("Compare scan sessions"), a.compareSessions)
	addTool(a.srv, "azqr_list_services",
		`List the Azure services azqr can scan, as abbreviations with their resource types. Use the abbreviations in azqr_start_scan services. Does not scan anything.`,
		readOnlyTool("List supported services"), listServices)
	addTool(a.srv, "azqr_get_recommendations",
		`List the recommendations azqr can check (the catalog), filtered and paged. Does not scan anything and needs no stored session; use azqr_find_findings for what a scan actually found.`,
		readOnlyTool("Get the recommendations catalog"), getCatalog)
}

func (a *api) compareSessions(ctx context.Context, _ mcp.CallToolRequest, args compareArgs) (*service.Comparison, error) {
	if args.SourceSessionID == "" || args.TargetSessionID == "" {
		return nil, invalidf("sourceSessionId and targetSessionId are required; list sessions with azqr_list_sessions")
	}
	return a.cfg.Service.Compare(ctx, args.SourceSessionID, args.TargetSessionID, service.CompareQuery{
		Section: args.Section, ChangeType: args.ChangeType, ResourceType: args.ResourceType, Impact: args.Impact,
		Category: args.Category, Search: args.Search, Limit: args.Limit, Offset: args.Offset,
	})
}

func listServices(_ context.Context, _ mcp.CallToolRequest, args listServicesArgs) (*ServiceList, error) {
	needle := strings.ToLower(args.Search)
	out := &ServiceList{Services: []ServiceType{}}
	for _, k := range models.ScannerKeys() {
		list, _ := models.ScannersFor(k)
		for _, s := range list {
			for _, rt := range s.ResourceTypes() {
				if needle == "" || strings.Contains(strings.ToLower(k), needle) || strings.Contains(strings.ToLower(rt), needle) {
					out.Services = append(out.Services, ServiceType{Abbreviation: k, ResourceType: rt})
				}
			}
		}
	}
	return out, nil
}

func getCatalog(_ context.Context, _ mcp.CallToolRequest, args catalogArgs) (*RecommendationCatalog, error) {
	limit := args.Limit
	if limit <= 0 {
		limit = catalogDefaultLimit
	}
	if limit > catalogMaxLimit {
		limit = catalogMaxLimit
	}
	offset := max(args.Offset, 0)

	var matched []renderers.RecommendationInfo
	for _, r := range renderers.GetRecommendationCatalog() {
		if args.ResourceType != "" && !strings.EqualFold(r.ResourceType, args.ResourceType) {
			continue
		}
		if args.Impact != "" && !strings.EqualFold(r.Impact, args.Impact) {
			continue
		}
		if args.Category != "" && !strings.EqualFold(r.Category, args.Category) {
			continue
		}
		if args.Search != "" && !strings.Contains(strings.ToLower(r.RecommendationID+" "+r.Recommendation), strings.ToLower(args.Search)) {
			continue
		}
		matched = append(matched, r)
	}
	res := &RecommendationCatalog{Items: []renderers.RecommendationInfo{}, Total: len(matched), Limit: limit, Offset: offset}
	if offset < len(matched) {
		end := min(offset+limit, len(matched))
		res.Items = matched[offset:end]
		if end < len(matched) {
			res.HasMore = true
			next := end
			res.NextOffset = &next
		}
	}
	return res, nil
}
