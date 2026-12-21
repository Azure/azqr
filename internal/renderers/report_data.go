// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package renderers

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/skus"
)

type (
	// ReportData aggregates the results of a scan for rendering.
	ReportData struct {
		OutputFileName          string
		Mask                    bool
		Graph                   []*models.GraphResult                             `json:"graph,omitempty"`
		Defender                []*models.DefenderResult                          `json:"defender,omitempty"`
		DefenderRecommendations []*models.DefenderRecommendation                  `json:"defenderRecommendations,omitempty"`
		Advisor                 []*models.AdvisorResult                           `json:"advisor,omitempty"`
		AzurePolicy             []*models.AzurePolicyResult                       `json:"azurePolicy,omitempty"`
		ArcSQL                  []*models.ArcSQLResult                            `json:"arcSQL,omitempty"`
		Cost                    []*models.CostResult                              `json:"cost,omitempty"`
		Recommendations         map[string]map[string]*models.GraphRecommendation `json:"-"`
		Resources               []*models.Resource                                `json:"resources,omitempty"`
		ExludedResources        []*models.Resource                                `json:"-"`
		ResourceTypeCount       []*models.ResourceTypeCount                       `json:"resourceTypeCount,omitempty"`
		PluginResults           []*PluginResult                                   `json:"pluginResults,omitempty"`
		Stages                  *models.StageConfigs                              `json:"-"`
		Summary                 *findings.Summary                                 `json:"-"`
		// ScopeID is a hash of the discovered subscription IDs, used only to build the SARIF
		// automation ID; it is overwritten with the session ID on export reload and is unrelated
		// to store.Session.ScopeID (the session's declared-scan-scope identity).
		ScopeID string `json:"-"`
		// TenantID is the Azure AD tenant captured from the scan credential's token (the `tid`
		// claim) during pipeline.InitializationStage, persisted to store.Session.TenantID.
		TenantID string `json:"-"`

		// Table caches - populated on first call, reused thereafter. They are not synchronised:
		// a ReportData must be rendered from a single goroutine at a time.
		cachedImpactedTable                [][]string `json:"-"`
		cachedCostTable                    [][]string `json:"-"`
		cachedDefenderTable                [][]string `json:"-"`
		cachedAdvisorTable                 [][]string `json:"-"`
		cachedAzurePolicyTable             [][]string `json:"-"`
		cachedArcSQLTable                  [][]string `json:"-"`
		cachedRecommendationsTable         [][]string `json:"-"`
		cachedResourceTypesTable           [][]string `json:"-"`
		cachedDefenderRecommendationsTable [][]string `json:"-"`
		cachedResourcesTable               [][]string `json:"-"`
		cachedExcludedResourcesTable       [][]string `json:"-"`
	}

	// PluginResult represents data from an external plugin
	PluginResult struct {
		PluginName  string     // Name of the plugin
		SheetName   string     // Name for Excel sheet
		Description string     // Description of the data
		Table       [][]string // Table data (first row is headers)
		// Partial is true when the plugin hit errors and its results are incomplete.
		Partial        bool
		PartialReasons []string
	}

	// ResourceTypeCountResults wraps resource type counts for JSON output.
	ResourceTypeCountResults struct {
		ResourceType []models.ResourceTypeCount `json:"ResourceType"`
	}
)

// PartialResultsSheetName is the name of the sheet or file listing plugins with incomplete results.
const PartialResultsSheetName = "Partial Results"

// PartialPluginResultsTable lists every plugin whose results are incomplete, one row per
// reason. It returns nil when all plugins completed fully.
func (rd *ReportData) PartialPluginResultsTable() [][]string {
	var rows [][]string
	seen := map[string]bool{}
	for _, r := range rd.PluginResults {
		if !r.Partial || seen[r.PluginName] {
			continue
		}
		seen[r.PluginName] = true
		reasons := r.PartialReasons
		if len(reasons) == 0 {
			reasons = []string{"unspecified error"}
		}
		for _, reason := range reasons {
			rows = append(rows, []string{r.PluginName, reason})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return append([][]string{{"Plugin", "Reason"}}, rows...)
}

// ResourcesTable returns the discovered resources as table rows, header first.
func (rd *ReportData) ResourcesTable() [][]string {
	if rd.cachedResourcesTable != nil {
		return rd.cachedResourcesTable
	}
	rd.cachedResourcesTable = rd.resourcesTable(rd.Resources)
	return rd.cachedResourcesTable
}

// ExcludedResourcesTable returns the excluded resources as table rows, header first.
func (rd *ReportData) ExcludedResourcesTable() [][]string {
	if rd.cachedExcludedResourcesTable != nil {
		return rd.cachedExcludedResourcesTable
	}
	rd.cachedExcludedResourcesTable = rd.resourcesTable(rd.ExludedResources)
	return rd.cachedExcludedResourcesTable
}

// ImpactedTable returns the impacted resources as table rows, header first.
func (rd *ReportData) ImpactedTable() [][]string {
	if rd.cachedImpactedTable != nil {
		return rd.cachedImpactedTable
	}

	headers := []string{"Validated Using", "Source", "Category", "Impact", "Resource Type", "Recommendation", "Recommendation Id", "Subscription Id", "Subscription Name", "Resource Group", "Resource Name", "Resource Id", "Param1", "Param2", "Param3", "Param4", "Param5", "Learn"}

	// Composite key type for deduplication - avoids string concatenation allocations
	type impactedKey struct {
		resourceID       string
		recommendationID string
	}

	// Pre-allocate with estimated capacity (graph length + 1 for headers)
	// This avoids multiple slice reallocations
	rows := make([][]string, 1, len(rd.Graph)+1)
	rows[0] = headers

	// Use struct{} instead of bool to save memory
	seen := make(map[impactedKey]struct{}, len(rd.Graph))

	for _, r := range rd.Graph {
		// Cache string conversions once to avoid repeated type conversions
		category := string(r.Category)
		if skipCategory(category) {
			continue
		}

		// Create composite key - avoids string concatenation
		key := impactedKey{
			resourceID:       r.ResourceID,
			recommendationID: r.RecommendationID,
		}
		if _, exists := seen[key]; exists {
			continue // Skip duplicate
		}
		seen[key] = struct{}{}

		impact := string(r.Impact)

		row := []string{
			"Azure Resource Graph",
			r.Source,
			category,
			impact,
			r.ResourceType,
			r.Recommendation,
			r.RecommendationID,
			MaskSubscriptionID(r.SubscriptionID, rd.Mask),
			r.SubscriptionName,
			r.ResourceGroup,
			r.Name,
			MaskSubscriptionIDInResourceID(r.ResourceID, rd.Mask),
			r.Param1,
			r.Param2,
			r.Param3,
			r.Param4,
			r.Param5,
			r.Learn,
		}
		rows = append(rows, row)
	}

	rd.cachedImpactedTable = rows
	return rows
}

// CostTable returns the cost results as table rows, header first.
func (rd *ReportData) CostTable() [][]string {
	if rd.cachedCostTable != nil {
		return rd.cachedCostTable
	}

	headers := []string{"From", "To", "Subscription Id", "Subscription Name", "Service Name", "Value", "Currency"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(rd.Cost)+1)
	rows[0] = headers

	for _, r := range rd.Cost {
		row := []string{
			r.From.Format("2006-01-02"),
			r.To.Format("2006-01-02"),
			MaskSubscriptionID(r.SubscriptionID, rd.Mask),
			r.SubscriptionName,
			r.ServiceName,
			r.Value,
			r.Currency,
		}
		rows = append(rows, row)
	}

	rd.cachedCostTable = rows
	return rows
}

// DefenderTable returns the Defender for Cloud plans as table rows, header first.
func (rd *ReportData) DefenderTable() [][]string {
	if rd.cachedDefenderTable != nil {
		return rd.cachedDefenderTable
	}

	headers := []string{"Subscription Id", "Subscription Name", "Name", "Tier"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(rd.Defender)+1)
	rows[0] = headers

	for _, d := range rd.Defender {
		row := []string{
			MaskSubscriptionID(d.SubscriptionID, rd.Mask),
			d.SubscriptionName,
			d.Name,
			d.Tier,
		}
		rows = append(rows, row)
	}

	rd.cachedDefenderTable = rows
	return rows
}

// AdvisorTable returns the Azure Advisor recommendations as table rows, header first.
func (rd *ReportData) AdvisorTable() [][]string {
	if rd.cachedAdvisorTable != nil {
		return rd.cachedAdvisorTable
	}

	headers := []string{"Subscription Id", "Subscription Name", "Resource Type", "Resource Name", "Category", "Impact", "Description", "Resource Id", "Recommendation Id"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(rd.Advisor)+1)
	rows[0] = headers

	for _, d := range rd.Advisor {
		row := []string{
			MaskSubscriptionID(d.SubscriptionID, rd.Mask),
			d.SubscriptionName,
			d.Type,
			d.Name,
			d.Category,
			d.Impact,
			d.Description,
			MaskSubscriptionIDInResourceID(d.ResourceID, rd.Mask),
			d.RecommendationID,
		}
		rows = append(rows, row)
	}

	rd.cachedAdvisorTable = rows
	return rows
}

// AzurePolicyTable returns Azure Policy data formatted as a table with headers and rows for reporting.
func (rd *ReportData) AzurePolicyTable() [][]string {
	if rd.cachedAzurePolicyTable != nil {
		return rd.cachedAzurePolicyTable
	}

	headers := []string{"Subscription Id", "Subscription Name", "Resource Group", "Resource Type", "Resource Name", "Policy Display Name", "Policy Description", "Resource Id", "Time Stamp", "Policy Definition Name", "Policy Definition Id", "Policy Assignment Name", "Policy Assignment Id", "Compliance State"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(rd.AzurePolicy)+1)
	rows[0] = headers

	for _, d := range rd.AzurePolicy {
		row := []string{
			MaskSubscriptionID(d.SubscriptionID, rd.Mask),
			d.SubscriptionName,
			d.ResourceGroupName,
			d.Type,
			d.Name,
			d.PolicyDisplayName,
			d.PolicyDescription,
			MaskSubscriptionIDInResourceID(d.ResourceID, rd.Mask),
			d.TimeStamp,
			d.PolicyDefinitionName,
			d.PolicyDefinitionID,
			d.PolicyAssignmentName,
			d.PolicyAssignmentID,
			d.ComplianceState,
		}
		rows = append(rows, row)
	}

	rd.cachedAzurePolicyTable = rows
	return rows
}

// ArcSQLTable returns Arc-enabled SQL Server data formatted as a table with headers and rows for reporting.
func (rd *ReportData) ArcSQLTable() [][]string {
	if rd.cachedArcSQLTable != nil {
		return rd.cachedArcSQLTable
	}

	headers := []string{"Subscription Id", "Subscription Name", "Azure Arc Server", "SQL Instance", "Resource Group", "Version", "Build", "Patch Level", "Edition", "VCores", "License", "DPS Status", "TEL Status", "Defender Status"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(rd.ArcSQL)+1)
	rows[0] = headers

	for _, d := range rd.ArcSQL {
		row := []string{
			MaskSubscriptionID(d.SubscriptionID, rd.Mask),
			d.SubscriptionName,
			models.GetResourceNameFromResourceID(d.AzureArcServer),
			models.GetResourceNameFromResourceID(d.SQLInstance),
			d.ResourceGroup,
			d.Version,
			d.Build,
			d.PatchLevel,
			d.Edition,
			d.VCores,
			d.License,
			d.DPSStatus,
			d.TELStatus,
			d.DefenderStatus,
		}
		rows = append(rows, row)
	}

	rd.cachedArcSQLTable = rows
	return rows
}

// RecommendationsTable returns the recommendations summary as table rows, header first.
func (rd *ReportData) RecommendationsTable() [][]string {
	if rd.cachedRecommendationsTable != nil {
		return rd.cachedRecommendationsTable
	}

	if rd.Summary == nil {
		// Fallback for callers that build ReportData outside the pipeline (e.g. tests).
		// FindingsSummaryStage populates this during normal scans.
		rd.Summary = findings.Build(rd.Recommendations, rd.Graph, len(rd.Resources))
	}

	headers := []string{"Implemented", "Number of Impacted Resources", "Azure Service / Well-Architected", "Recommendation Source",
		"Azure Service Category / Well-Architected Area", "Azure Service / Well-Architected Topic", "Category", "Recommendation",
		"Impact", "Best Practices Guidance", "Read More", "Recommendation Id"}

	// Estimate capacity based on recommendations count
	estimatedCap := len(rd.Summary.Recommendations) + 1
	rows := make([][]string, 1, estimatedCap)
	rows[0] = headers

	deployedTypes := make(map[string]bool, len(rd.ResourceTypeCount))
	for _, resType := range rd.ResourceTypeCount {
		deployedTypes[strings.ToLower(resType.ResourceType)] = true
	}
	// Always consider Microsoft.Resources as deployed
	deployedTypes["microsoft.resources"] = true

	for _, r := range rd.Summary.Recommendations {
		typeIsDeployed := deployedTypes[strings.ToLower(r.ResourceType)]
		var implemented string
		switch {
		case !typeIsDeployed:
			implemented = "N/A"
		case r.ImpactedResources == 0:
			implemented = "true"
		default:
			implemented = "false"
		}

		typeParts := strings.Split(r.ResourceType, "/")
		categoryPart := typeParts[0]
		servicePart := ""
		if len(typeParts) > 1 {
			servicePart = typeParts[1]
		}

		rows = append(rows, []string{
			implemented,
			strconv.Itoa(r.ImpactedResources),
			"Azure Service",
			r.Source,
			categoryPart,
			servicePart,
			r.Category,
			r.Recommendation,
			r.Impact,
			r.LongDescription,
			r.LearnURL,
			r.ID,
		})
	}

	rd.cachedRecommendationsTable = rows
	return rows
}

// ResourceTypesTable returns the resource type counts as table rows, header first.
func (rd *ReportData) ResourceTypesTable() [][]string {
	if rd.cachedResourceTypesTable != nil {
		return rd.cachedResourceTypesTable
	}

	headers := []string{"Subscription Name", "Resource Type", "Number of Resources"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(rd.ResourceTypeCount)+1)
	rows[0] = headers

	for _, r := range rd.ResourceTypeCount {
		row := []string{
			r.Subscription,
			r.ResourceType,
			fmt.Sprint(r.Count),
		}
		rows = append(rows, row)
	}

	rd.cachedResourceTypesTable = rows
	return rows
}

// DefenderRecommendationsTable returns the Defender for Cloud recommendations as table rows, header first.
func (rd *ReportData) DefenderRecommendationsTable() [][]string {
	if rd.cachedDefenderRecommendationsTable != nil {
		return rd.cachedDefenderRecommendationsTable
	}

	headers := []string{"Subscription Id", "Subscription Name", "Resource Group", "Resource Type", "Resource Name", "Category", "Recommendation Severity", "Recommendation Name", "Action Description", "Remediation Description", "AzPortal Link", "Resource Id"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(rd.DefenderRecommendations)+1)
	rows[0] = headers

	for _, d := range rd.DefenderRecommendations {
		row := []string{
			MaskSubscriptionID(d.SubscriptionID, rd.Mask),
			d.SubscriptionName,
			d.ResourceGroupName,
			d.ResourceType,
			d.ResourceName,
			d.Category,
			d.RecommendationSeverity,
			d.RecommendationName,
			d.ActionDescription,
			d.RemediationDescription,
			d.AzPortalLink,
			MaskSubscriptionIDInResourceID(d.ResourceID, rd.Mask),
		}
		rows = append(rows, row)
	}

	rd.cachedDefenderRecommendationsTable = rows
	return rows
}

// ClearTableCache clears all cached table data, forcing regeneration on next call.
// Useful if underlying data changes after initial table generation.
func (rd *ReportData) ClearTableCache() {
	rd.cachedImpactedTable = nil
	rd.cachedCostTable = nil
	rd.cachedDefenderTable = nil
	rd.cachedAdvisorTable = nil
	rd.cachedAzurePolicyTable = nil
	rd.cachedArcSQLTable = nil
	rd.cachedRecommendationsTable = nil
	rd.cachedResourceTypesTable = nil
	rd.cachedDefenderRecommendationsTable = nil
	rd.cachedResourcesTable = nil
	rd.cachedExcludedResourcesTable = nil
}

// NewReportData returns an empty ReportData for the given output file, masking setting and stage configuration.
func NewReportData(outputFile string, mask bool, stages *models.StageConfigs) ReportData {
	return ReportData{
		OutputFileName:          outputFile,
		Mask:                    mask,
		Recommendations:         map[string]map[string]*models.GraphRecommendation{},
		Graph:                   []*models.GraphResult{},
		Defender:                []*models.DefenderResult{},
		DefenderRecommendations: []*models.DefenderRecommendation{},
		Advisor:                 []*models.AdvisorResult{},
		AzurePolicy:             []*models.AzurePolicyResult{},
		ArcSQL:                  []*models.ArcSQLResult{},
		Cost:                    []*models.CostResult{},
		ResourceTypeCount:       []*models.ResourceTypeCount{},
		Stages:                  stages,
	}
}

// MaskSubscriptionID returns the subscription ID, or only its last 7 characters when mask is true; it returns an empty string for IDs shorter than 36 characters.
func MaskSubscriptionID(subscriptionID string, mask bool) string {
	if len(subscriptionID) < 36 {
		return ""
	}

	if !mask {
		return subscriptionID
	}

	// Show only last 7 chars of the subscription ID
	return "xxxxxxxx-xxxx-xxxx-xxxx-xxxxx" + subscriptionID[29:]
}

// MaskSubscriptionIDInResourceID returns the resource ID with its subscription ID masked when mask is true; it returns an empty string for malformed resource IDs.
func MaskSubscriptionIDInResourceID(resourceID string, mask bool) string {
	// Resource IDs always start with /subscriptions/{36-char UUID}/...
	// UUID occupies bytes [15:51]
	if len(resourceID) < 51 || !strings.HasPrefix(resourceID, "/subscriptions/") {
		return ""
	}

	if !mask {
		return resourceID
	}

	// The subscription ID is 36 chars long. We mask all but the last 7 chars.
	// So we can just concatenate the fixed prefix with the remaining resourceID.
	// Offset 44 is where the last 7 chars of the subscription ID start (15 + 29).
	return "/subscriptions/xxxxxxxx-xxxx-xxxx-xxxx-xxxxx" + resourceID[44:]
}

func (rd *ReportData) resourcesTable(resources []*models.Resource) [][]string {
	headers := []string{"Subscription Id", "Resource Group", "Location", "Resource Type", "Resource Name", "Sku Name", "Sku Tier", "Capacity", "Kind", "SLA", "Resource Id"}

	// Pre-allocate with capacity to avoid reallocations
	rows := make([][]string, 1, len(resources)+1)
	rows[0] = headers

	slaMap := make(map[string]string, len(rd.Graph))
	for _, a := range rd.Graph {
		if strings.EqualFold(string(a.Category), string(models.CategorySLA)) {
			slaMap[strings.ToLower(a.ResourceID)] = a.Param1
		}
	}

	// Pre-build a direct lookup keyed by the original (mixed-case) resource ID so the
	// main loop below does zero ToLower calls. Only resources that actually have an SLA
	// entry are added, keeping this map small.
	slaDirect := make(map[string]string)
	for _, r := range resources {
		if sla, ok := slaMap[strings.ToLower(r.ID)]; ok {
			slaDirect[r.ID] = sla
		}
	}

	for _, r := range resources {
		sla := slaDirect[r.ID]

		capacity := skus.ComputeCapacity(r.SkuName, r.SkuCapacity, strings.EqualFold(r.Type, "microsoft.compute/virtualmachinescalesets"))

		row := []string{
			MaskSubscriptionID(r.SubscriptionID, rd.Mask),
			r.ResourceGroup,
			r.Location,
			r.Type,
			r.Name,
			r.SkuName,
			r.SkuTier,
			capacity,
			r.Kind,
			sla,
			MaskSubscriptionIDInResourceID(r.ID, rd.Mask),
		}
		rows = append(rows, row)
	}

	return rows
}

func skipCategory(category string) bool {
	return strings.EqualFold(category, string(models.CategorySLA))
}
