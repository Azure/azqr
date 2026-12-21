// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import "time"

// PageMeta describes one page of a larger result set. Limit and Offset are the values actually
// applied after clamping.
type PageMeta struct {
	Total      int  `json:"total"`
	Limit      int  `json:"limit"`
	Offset     int  `json:"offset"`
	HasMore    bool `json:"hasMore"`
	NextOffset *int `json:"nextOffset,omitempty"`
}

func newPageMeta(total, limit, offset int, hasMore bool) PageMeta {
	m := PageMeta{Total: total, Limit: limit, Offset: offset, HasMore: hasMore}
	if hasMore {
		next := offset + limit
		m.NextOffset = &next
	}
	return m
}

// SessionParams is the scan scope recorded for a session.
type SessionParams struct {
	ManagementGroups []string `json:"managementGroups,omitempty"`
	Subscriptions    []string `json:"subscriptions,omitempty"`
	ResourceGroups   []string `json:"resourceGroups,omitempty"`
	ScannerKeys      []string `json:"scannerKeys,omitempty"`
	EnabledStages    []string `json:"enabledStages,omitempty"`
}

// Session describes one scan session.
type Session struct {
	ID           string        `json:"id"`
	Name         string        `json:"name,omitempty"`
	Kind         string        `json:"kind"`
	Trigger      string        `json:"trigger"`
	Status       string        `json:"status"`
	AzqrVersion  string        `json:"azqrVersion"`
	Params       SessionParams `json:"params"`
	StartedAt    time.Time     `json:"startedAt"`
	FinishedAt   *time.Time    `json:"finishedAt,omitempty"`
	DurationMs   *int64        `json:"durationMs,omitempty"`
	ErrorMessage string        `json:"errorMessage,omitempty"`
	ScopeID      string        `json:"scopeId,omitempty"`
	TenantID     string        `json:"tenantId,omitempty"`
	HeartbeatAt  *time.Time    `json:"heartbeatAt,omitempty"`
}

// SessionCounts are a session's headline counts.
type SessionCounts struct {
	Resources         int `json:"resources"`
	ImpactedResources int `json:"impactedResources"`
	ImpactedHigh      int `json:"impactedHigh"`
	ImpactedMedium    int `json:"impactedMedium"`
	ImpactedLow       int `json:"impactedLow"`
}

// SessionListItem is a session with its headline counts; Counts is nil when unknown.
type SessionListItem struct {
	Session
	Counts *SessionCounts `json:"counts,omitempty"`
}

// SessionQuery filters and pages the session list (newest first).
type SessionQuery struct {
	ScopeID string     `json:"scopeId,omitempty"`
	Status  string     `json:"status,omitempty"`
	Kind    string     `json:"kind,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	Until   *time.Time `json:"until,omitempty"`
	// SortBy is one of: started_at (default), status, kind, duration_ms, resources_count,
	// impacted_resources.
	SortBy   string `json:"sortBy,omitempty"`
	SortDesc bool   `json:"sortDesc,omitempty"`
	Limit    int    `json:"limit,omitempty"`
	Offset   int    `json:"offset,omitempty"`
}

// SessionPage is one page of sessions.
type SessionPage struct {
	Items []SessionListItem `json:"items"`
	PageMeta
}

// StageRun is one recorded pipeline stage outcome.
type StageRun struct {
	StageName    string `json:"stageName"`
	Position     int    `json:"position"`
	Status       string `json:"status"`
	DurationMs   *int64 `json:"durationMs,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// Count is one bucket of a grouped aggregate.
type Count struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// TopRecommendation is a recommendation with the number of distinct resources it impacts.
type TopRecommendation struct {
	RecommendationID  string `json:"recommendationId"`
	Recommendation    string `json:"recommendation"`
	Impact            string `json:"impact"`
	Category          string `json:"category"`
	ResourceType      string `json:"resourceType"`
	ImpactedResources int    `json:"impactedResources"`
}

// Aggregates are dashboard aggregates whose totals match CLI and MCP summaries.
type Aggregates struct {
	Resources              int                 `json:"resources"`
	ImpactedResources      int                 `json:"impactedResources"`
	RecommendationsFound   int                 `json:"recommendationsFound"`
	ImpactedByImpact       []Count             `json:"impactedByImpact"`
	ImpactedByCategory     []Count             `json:"impactedByCategory"`
	ImpactedBySubscription []Count             `json:"impactedBySubscription"`
	ImpactedByType         []Count             `json:"impactedByType"`
	TopRecommendations     []TopRecommendation `json:"topRecommendations"`
	ResourcesByType        []Count             `json:"resourcesByType"`
	ResourcesByLocation    []Count             `json:"resourcesByLocation"`
}

// Overview is a session with its aggregates, per-source row counts, and stage runs.
type Overview struct {
	Session      Session      `json:"session"`
	Aggregates   Aggregates   `json:"aggregates"`
	SourceCounts SourceCounts `json:"sourceCounts"`
	Stages       []StageRun   `json:"stages"`
	// PreviousSessionID is the most recent earlier completed or partial session of the same
	// scope. It is empty when the scope is empty or there is no earlier session.
	PreviousSessionID string `json:"previousSessionId,omitempty"`
	// Delta is present only when PreviousSessionID is.
	Delta *OverviewDelta `json:"delta,omitempty"`
	// Score is omitted when the session has no discovered resources.
	Score *PostureScore `json:"score,omitempty"`
}

// OverviewDelta is the current value minus the previous session's value for each headline count.
type OverviewDelta struct {
	Resources            int `json:"resources"`
	ImpactedResources    int `json:"impactedResources"`
	RecommendationsFound int `json:"recommendationsFound"`
	ImpactedHigh         int `json:"impactedHigh"`
	ImpactedMedium       int `json:"impactedMedium"`
	ImpactedLow          int `json:"impactedLow"`
}

// PostureScore is the share of discovered, non-excluded resources with no finding (SLA
// excluded), overall and per category, as a percentage rounded to one decimal place.
type PostureScore struct {
	Overall          float64         `json:"overall"`
	HealthyResources int             `json:"healthyResources"`
	TotalResources   int             `json:"totalResources"`
	ByCategory       []CategoryScore `json:"byCategory"`
}

// CategoryScore is the share of resources with no finding in one category.
type CategoryScore struct {
	Category           string  `json:"category"`
	Score              float64 `json:"score"`
	UnhealthyResources int     `json:"unhealthyResources"`
}

// ResourceQuery filters, sorts, and pages a session's resources. Each list filter matches any
// of its values and is AND-ed with the others. SortBy is one of id, name, type, location,
// resource_group, subscription_id.
type ResourceQuery struct {
	Type           []string `json:"type,omitempty"`
	SubscriptionID []string `json:"subscriptionId,omitempty"`
	ResourceGroup  []string `json:"resourceGroup,omitempty"`
	Location       []string `json:"location,omitempty"`
	Search         string   `json:"search,omitempty"`
	OutOfScope     bool     `json:"outOfScope,omitempty"`
	SortBy         string   `json:"sortBy,omitempty"`
	SortDesc       bool     `json:"sortDesc,omitempty"`
	Limit          int      `json:"limit,omitempty"`
	Offset         int      `json:"offset,omitempty"`
}

// Resource is a discovered Azure resource.
type Resource struct {
	ID             string            `json:"id"`
	SubscriptionID string            `json:"subscriptionId"`
	ResourceGroup  string            `json:"resourceGroup"`
	Type           string            `json:"type"`
	Location       string            `json:"location"`
	Name           string            `json:"name"`
	SkuName        string            `json:"skuName,omitempty"`
	SkuTier        string            `json:"skuTier,omitempty"`
	SkuFamily      string            `json:"skuFamily,omitempty"`
	SkuCapacity    int               `json:"skuCapacity,omitempty"`
	Kind           string            `json:"kind,omitempty"`
	Tags           map[string]string `json:"tags,omitempty"`
	SLA            string            `json:"sla,omitempty"`
}

// ResourcePage is one page of resources.
type ResourcePage struct {
	Items []Resource `json:"items"`
	PageMeta
}

// RecommendationQuery filters, sorts, and pages a session's recommendation results. Each list
// filter matches any of its values and is AND-ed with the others. SortBy is one of recommendation_id, resource_id, impact, category, source, resource_type,
// subscription_id, resource_group, name.
type RecommendationQuery struct {
	Impact           []string `json:"impact,omitempty"`
	Category         []string `json:"category,omitempty"`
	Source           []string `json:"source,omitempty"`
	ResourceType     []string `json:"resourceType,omitempty"`
	SubscriptionID   []string `json:"subscriptionId,omitempty"`
	ResourceGroup    []string `json:"resourceGroup,omitempty"`
	RecommendationID string   `json:"recommendationId,omitempty"`
	ResourceID       string   `json:"resourceId,omitempty"`
	Search           string   `json:"search,omitempty"`
	SortBy           string   `json:"sortBy,omitempty"`
	SortDesc         bool     `json:"sortDesc,omitempty"`
	Limit            int      `json:"limit,omitempty"`
	Offset           int      `json:"offset,omitempty"`
}

// Recommendation is one recommendation result for one resource. Params holds the
// recommendation-specific values with trailing empty entries removed.
type Recommendation struct {
	RecommendationID  string   `json:"recommendationId"`
	ResourceType      string   `json:"resourceType"`
	Recommendation    string   `json:"recommendation"`
	LongDescription   string   `json:"longDescription,omitempty"`
	PotentialBenefits string   `json:"potentialBenefits,omitempty"`
	ResourceID        string   `json:"resourceId"`
	SubscriptionID    string   `json:"subscriptionId"`
	SubscriptionName  string   `json:"subscriptionName,omitempty"`
	ResourceGroup     string   `json:"resourceGroup"`
	Name              string   `json:"name"`
	Tags              string   `json:"tags,omitempty"`
	Category          string   `json:"category"`
	Impact            string   `json:"impact"`
	Learn             string   `json:"learn,omitempty"`
	Params            []string `json:"params,omitempty"`
	Source            string   `json:"source"`
}

// RecommendationPage is one page of recommendation results.
type RecommendationPage struct {
	Items []Recommendation `json:"items"`
	PageMeta
}

// RecommendationGroup is one recommendation with the number of distinct resources it impacts
// within the filtered results.
type RecommendationGroup struct {
	RecommendationID  string `json:"recommendationId"`
	Recommendation    string `json:"recommendation"`
	Impact            string `json:"impact"`
	Category          string `json:"category"`
	ResourceType      string `json:"resourceType"`
	Source            string `json:"source"`
	ImpactedResources int    `json:"impactedResources"`
}

// RecommendationGroupPage is one page of recommendation groups; Total counts groups.
type RecommendationGroupPage struct {
	Items []RecommendationGroup `json:"items"`
	PageMeta
}

// ResourceDetail is one resource with its findings from every per-resource source. Resource is
// nil when the ID has findings but is not a discovered resource; the lists are never nil.
type ResourceDetail struct {
	// ResourceID is the ID the findings belong to (masked like the other IDs). It is the parent of
	// the requested ID when the service fell back from an unrecorded child resource.
	ResourceID      string                   `json:"resourceId"`
	Resource        *Resource                `json:"resource"`
	Recommendations []Recommendation         `json:"recommendations"`
	Advisor         []AdvisorRecommendation  `json:"advisor"`
	Defender        []DefenderRecommendation `json:"defender"`
	Policy          []PolicyResult           `json:"policy"`
}

// SubscriptionOption is a subscription offered in a filter dropdown.
type SubscriptionOption struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// FilterOptions are the distinct values a UI can offer for one session.
type FilterOptions struct {
	Impacts        []string             `json:"impacts"`
	Categories     []string             `json:"categories"`
	Sources        []string             `json:"sources"`
	ResourceTypes  []string             `json:"resourceTypes"`
	ResourceGroups []string             `json:"resourceGroups"`
	Locations      []string             `json:"locations"`
	Subscriptions  []SubscriptionOption `json:"subscriptions"`
	// Facets are the unfiltered per-value counts of each list's filters.
	Facets Facets `json:"facets"`
}

// FacetCount is one filter value with the number of matching rows. Subscription keys are
// masked like FilterOptions.Subscriptions.
type FacetCount struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// RecommendationFacets count a session's recommendation results per filter value; each count
// equals the /recommendations total for that single value.
type RecommendationFacets struct {
	Impact         []FacetCount `json:"impact"`
	Category       []FacetCount `json:"category"`
	Source         []FacetCount `json:"source"`
	ResourceType   []FacetCount `json:"resourceType"`
	SubscriptionID []FacetCount `json:"subscriptionId"`
	ResourceGroup  []FacetCount `json:"resourceGroup"`
}

// ResourceFacets count a session's resources per filter value; each count equals the
// /resources total for that single value.
type ResourceFacets struct {
	Type           []FacetCount `json:"type"`
	SubscriptionID []FacetCount `json:"subscriptionId"`
	ResourceGroup  []FacetCount `json:"resourceGroup"`
	Location       []FacetCount `json:"location"`
}

// Facets group the per-value counts by list.
type Facets struct {
	Recommendations RecommendationFacets `json:"recommendations"`
	Resources       ResourceFacets       `json:"resources"`
}

// TrendPoint is one session's headline counts within a scope's history (oldest first).
type TrendPoint struct {
	SessionID string         `json:"sessionId"`
	StartedAt time.Time      `json:"startedAt"`
	Status    string         `json:"status"`
	Counts    SessionCounts  `json:"counts"`
	ByImpact  map[string]int `json:"byImpact,omitempty"`
}

// CompareQuery filters and pages the change lists of a comparison. Section is "resources",
// "recommendations", or empty for both; ChangeType is "added", "removed", or "changed".
type CompareQuery struct {
	Section      string `json:"section,omitempty"`
	ChangeType   string `json:"changeType,omitempty"`
	ResourceType string `json:"resourceType,omitempty"`
	Impact       string `json:"impact,omitempty"`
	Category     string `json:"category,omitempty"`
	Search       string `json:"search,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	Offset       int    `json:"offset,omitempty"`
}

// ResourceChange is a resource added or removed between two sessions.
type ResourceChange struct {
	ResourceID    string `json:"resourceId"`
	Type          string `json:"type"`
	Name          string `json:"name"`
	ResourceGroup string `json:"resourceGroup"`
	ChangeType    string `json:"changeType"`
}

// RecommendationChange is a recommendation whose impact changed between two sessions.
type RecommendationChange struct {
	RecommendationID      string `json:"recommendationId"`
	Recommendation        string `json:"recommendation"`
	Category              string `json:"category"`
	Impact                string `json:"impact"`
	ResourceType          string `json:"resourceType"`
	OldImpactedResources  int    `json:"oldImpactedResources"`
	NewImpactedResources  int    `json:"newImpactedResources"`
	ImpactedResourcesDiff int    `json:"impactedResourcesDiff"`
	ChangeType            string `json:"changeType"`
}

// ComparisonSummary holds the unfiltered change counts of a comparison.
type ComparisonSummary struct {
	ResourcesAdded         int `json:"resourcesAdded"`
	ResourcesRemoved       int `json:"resourcesRemoved"`
	RecommendationsAdded   int `json:"recommendationsAdded"`
	RecommendationsRemoved int `json:"recommendationsRemoved"`
	RecommendationsChanged int `json:"recommendationsChanged"`
}

// FindingCompareQuery filters and pages the per-finding diff of two sessions. Change is "new",
// "resolved", "unchanged", or empty for all three.
type FindingCompareQuery struct {
	Change       string `json:"change,omitempty"`
	Impact       string `json:"impact,omitempty"`
	Category     string `json:"category,omitempty"`
	ResourceType string `json:"resourceType,omitempty"`
	Search       string `json:"search,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	Offset       int    `json:"offset,omitempty"`
}

// FindingChange is one finding that is new, resolved, or unchanged between two sessions. Its
// fields come from the target session, or from the source session for resolved findings.
type FindingChange struct {
	Change           string `json:"change"`
	RecommendationID string `json:"recommendationId"`
	Recommendation   string `json:"recommendation"`
	Impact           string `json:"impact"`
	Category         string `json:"category"`
	ResourceType     string `json:"resourceType"`
	ResourceID       string `json:"resourceId"`
	Name             string `json:"name"`
}

// FindingChangeSummary holds the unfiltered number of findings per change type.
type FindingChangeSummary struct {
	New       int `json:"new"`
	Resolved  int `json:"resolved"`
	Unchanged int `json:"unchanged"`
}

// FindingComparison is the per-finding diff of two sessions with one page of matching items.
type FindingComparison struct {
	SourceSessionID string               `json:"sourceSessionId"`
	TargetSessionID string               `json:"targetSessionId"`
	Summary         FindingChangeSummary `json:"summary"`
	Items           []FindingChange      `json:"items"`
	PageMeta
}

// Comparison is a comparison with summary counts and one page of each requested change list.
type Comparison struct {
	SourceSessionID       string                 `json:"sourceSessionId"`
	TargetSessionID       string                 `json:"targetSessionId"`
	Summary               ComparisonSummary      `json:"summary"`
	ResourceChanges       []ResourceChange       `json:"resourceChanges"`
	ResourceTotal         int                    `json:"resourceTotal"`
	RecommendationChanges []RecommendationChange `json:"recommendationChanges"`
	RecommendationTotal   int                    `json:"recommendationTotal"`
	Limit                 int                    `json:"limit"`
	Offset                int                    `json:"offset"`
}
