// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import "time"

// SourceCounts are the row counts of a session's additional result sources.
type SourceCounts struct {
	Advisor                 int `json:"advisor"`
	DefenderPlans           int `json:"defenderPlans"`
	DefenderRecommendations int `json:"defenderRecommendations"`
	Policy                  int `json:"policy"`
	ArcSQL                  int `json:"arcSql"`
	Cost                    int `json:"cost"`
	Plugins                 int `json:"plugins"`
}

// AdvisorQuery filters, sorts, and pages Azure Advisor results. SortBy is one of
// recommendation_id, resource_id, name, type, category, impact, subscription_id.
type AdvisorQuery struct {
	SubscriptionID string `json:"subscriptionId,omitempty"`
	Category       string `json:"category,omitempty"`
	Impact         string `json:"impact,omitempty"`
	Type           string `json:"type,omitempty"`
	Search         string `json:"search,omitempty"`
	SortBy         string `json:"sortBy,omitempty"`
	SortDesc       bool   `json:"sortDesc,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
}

// AdvisorRecommendation is one Azure Advisor recommendation for one resource.
type AdvisorRecommendation struct {
	RecommendationID string `json:"recommendationId"`
	ResourceID       string `json:"resourceId"`
	SubscriptionID   string `json:"subscriptionId"`
	SubscriptionName string `json:"subscriptionName,omitempty"`
	Type             string `json:"type"`
	Name             string `json:"name"`
	Category         string `json:"category"`
	Impact           string `json:"impact"`
	Description      string `json:"description"`
}

// AdvisorPage is one page of Advisor recommendations.
type AdvisorPage struct {
	Items []AdvisorRecommendation `json:"items"`
	PageMeta
}

// DefenderPlanQuery filters, sorts, and pages Defender for Cloud plan statuses. SortBy is one
// of name, tier, subscription_id, subscription_name.
type DefenderPlanQuery struct {
	SubscriptionID string `json:"subscriptionId,omitempty"`
	Tier           string `json:"tier,omitempty"`
	Search         string `json:"search,omitempty"`
	SortBy         string `json:"sortBy,omitempty"`
	SortDesc       bool   `json:"sortDesc,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
}

// DefenderPlan is the pricing tier of one Defender for Cloud plan in one subscription.
type DefenderPlan struct {
	SubscriptionID   string `json:"subscriptionId"`
	SubscriptionName string `json:"subscriptionName,omitempty"`
	Name             string `json:"name"`
	Tier             string `json:"tier"`
}

// DefenderPlanPage is one page of Defender plan statuses.
type DefenderPlanPage struct {
	Items []DefenderPlan `json:"items"`
	PageMeta
}

// DefenderRecommendationQuery filters, sorts, and pages Defender for Cloud recommendations.
// SortBy is one of recommendation_name, resource_name, resource_type, category, severity,
// subscription_id, resource_group.
type DefenderRecommendationQuery struct {
	SubscriptionID string `json:"subscriptionId,omitempty"`
	Severity       string `json:"severity,omitempty"`
	Category       string `json:"category,omitempty"`
	ResourceType   string `json:"resourceType,omitempty"`
	Search         string `json:"search,omitempty"`
	SortBy         string `json:"sortBy,omitempty"`
	SortDesc       bool   `json:"sortDesc,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
}

// DefenderRecommendation is one Defender for Cloud recommendation for one resource.
type DefenderRecommendation struct {
	RecommendationName     string `json:"recommendationName"`
	ResourceID             string `json:"resourceId"`
	SubscriptionID         string `json:"subscriptionId"`
	SubscriptionName       string `json:"subscriptionName,omitempty"`
	ResourceGroup          string `json:"resourceGroup"`
	ResourceType           string `json:"resourceType"`
	ResourceName           string `json:"resourceName"`
	Category               string `json:"category"`
	Severity               string `json:"severity"`
	ActionDescription      string `json:"actionDescription,omitempty"`
	RemediationDescription string `json:"remediationDescription,omitempty"`
	PortalLink             string `json:"portalLink,omitempty"`
}

// DefenderRecommendationPage is one page of Defender recommendations.
type DefenderRecommendationPage struct {
	Items []DefenderRecommendation `json:"items"`
	PageMeta
}

// PolicyQuery filters, sorts, and pages Azure Policy compliance results. Policy matches the
// policy display name. SortBy is one of resource_id, name, type, policy_name,
// compliance_state, subscription_id, resource_group, time_stamp.
type PolicyQuery struct {
	SubscriptionID  string `json:"subscriptionId,omitempty"`
	ComplianceState string `json:"complianceState,omitempty"`
	Policy          string `json:"policy,omitempty"`
	Type            string `json:"type,omitempty"`
	Search          string `json:"search,omitempty"`
	SortBy          string `json:"sortBy,omitempty"`
	SortDesc        bool   `json:"sortDesc,omitempty"`
	Limit           int    `json:"limit,omitempty"`
	Offset          int    `json:"offset,omitempty"`
}

// PolicyResult is the compliance of one resource against one policy assignment.
type PolicyResult struct {
	ResourceID           string `json:"resourceId"`
	SubscriptionID       string `json:"subscriptionId"`
	SubscriptionName     string `json:"subscriptionName,omitempty"`
	ResourceGroup        string `json:"resourceGroup"`
	Type                 string `json:"type"`
	Name                 string `json:"name"`
	PolicyDisplayName    string `json:"policyDisplayName"`
	PolicyDescription    string `json:"policyDescription,omitempty"`
	ComplianceState      string `json:"complianceState"`
	TimeStamp            string `json:"timeStamp,omitempty"`
	PolicyDefinitionName string `json:"policyDefinitionName,omitempty"`
	PolicyDefinitionID   string `json:"policyDefinitionId,omitempty"`
	PolicyAssignmentName string `json:"policyAssignmentName,omitempty"`
	PolicyAssignmentID   string `json:"policyAssignmentId"`
}

// PolicyPage is one page of Azure Policy results.
type PolicyPage struct {
	Items []PolicyResult `json:"items"`
	PageMeta
}

// ArcSQLQuery filters, sorts, and pages Arc-enabled SQL Server results. SortBy is one of
// server, instance, status, version, edition, license, subscription_id, resource_group.
type ArcSQLQuery struct {
	SubscriptionID string `json:"subscriptionId,omitempty"`
	Status         string `json:"status,omitempty"`
	Edition        string `json:"edition,omitempty"`
	Search         string `json:"search,omitempty"`
	SortBy         string `json:"sortBy,omitempty"`
	SortDesc       bool   `json:"sortDesc,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
}

// ArcSQLInstance is one Arc-enabled SQL Server instance.
type ArcSQLInstance struct {
	AzureArcServer   string `json:"azureArcServer"`
	SQLInstance      string `json:"sqlInstance"`
	SubscriptionID   string `json:"subscriptionId"`
	SubscriptionName string `json:"subscriptionName,omitempty"`
	ResourceGroup    string `json:"resourceGroup"`
	Status           string `json:"status"`
	Version          string `json:"version"`
	Build            string `json:"build,omitempty"`
	PatchLevel       string `json:"patchLevel,omitempty"`
	Edition          string `json:"edition"`
	VCores           string `json:"vCores,omitempty"`
	License          string `json:"license,omitempty"`
	DpsStatus        string `json:"dpsStatus,omitempty"`
	TelStatus        string `json:"telStatus,omitempty"`
	DefenderStatus   string `json:"defenderStatus,omitempty"`
}

// ArcSQLPage is one page of Arc-enabled SQL Server instances.
type ArcSQLPage struct {
	Items []ArcSQLInstance `json:"items"`
	PageMeta
}

// CostQuery filters, sorts, and pages cost rows (one per subscription and service). SortBy is
// one of service, subscription_id, value (numeric).
type CostQuery struct {
	SubscriptionID string `json:"subscriptionId,omitempty"`
	Service        string `json:"service,omitempty"`
	Search         string `json:"search,omitempty"`
	SortBy         string `json:"sortBy,omitempty"`
	SortDesc       bool   `json:"sortDesc,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Offset         int    `json:"offset,omitempty"`
}

// CostItem is the cost of one service in one subscription over the reported period. Value is
// the amount as recorded.
type CostItem struct {
	SubscriptionID   string     `json:"subscriptionId"`
	SubscriptionName string     `json:"subscriptionName,omitempty"`
	ServiceName      string     `json:"serviceName"`
	Value            string     `json:"value"`
	Currency         string     `json:"currency"`
	From             *time.Time `json:"from,omitempty"`
	To               *time.Time `json:"to,omitempty"`
}

// CostPage is one page of cost rows.
type CostPage struct {
	Items []CostItem `json:"items"`
	PageMeta
}

// CostBucket is the total cost of one subscription or service.
type CostBucket struct {
	Key   string  `json:"key"`
	Name  string  `json:"name,omitempty"`
	Total float64 `json:"total"`
}

// CostTotals totals the cost rows of one currency; amounts are never mixed across currencies.
type CostTotals struct {
	Currency       string       `json:"currency"`
	Total          float64      `json:"total"`
	From           *time.Time   `json:"from,omitempty"`
	To             *time.Time   `json:"to,omitempty"`
	BySubscription []CostBucket `json:"bySubscription"`
	ByService      []CostBucket `json:"byService"`
}

// CostSummary is the cost totals of the rows matching a CostQuery's filters, one entry per
// currency.
type CostSummary struct {
	Currencies []CostTotals `json:"currencies"`
}

// SourceFilterOptions are the distinct values a UI can offer for the additional result sources
// of one session.
type SourceFilterOptions struct {
	Subscriptions         []SubscriptionOption `json:"subscriptions"`
	AdvisorCategories     []string             `json:"advisorCategories"`
	AdvisorImpacts        []string             `json:"advisorImpacts"`
	AdvisorTypes          []string             `json:"advisorTypes"`
	DefenderTiers         []string             `json:"defenderTiers"`
	DefenderSeverities    []string             `json:"defenderSeverities"`
	DefenderCategories    []string             `json:"defenderCategories"`
	DefenderResourceTypes []string             `json:"defenderResourceTypes"`
	PolicyStates          []string             `json:"policyStates"`
	PolicyNames           []string             `json:"policyNames"`
	PolicyTypes           []string             `json:"policyTypes"`
	ArcStatuses           []string             `json:"arcStatuses"`
	ArcEditions           []string             `json:"arcEditions"`
	CostServices          []string             `json:"costServices"`
}
