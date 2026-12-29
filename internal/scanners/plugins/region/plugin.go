// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package region

import (
	"github.com/Azure/azqr/internal/az"
	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/scanners/plugins/region/sku"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/spf13/cobra"
)

// Scanner is an internal plugin that analyzes optimal Azure region selection
type Scanner struct {
	skuCache          *sku.Cache             // Cache for SKU availability queries
	targetRegions     []string               // Optional: specific regions to analyze (if empty, analyze all)
	httpClient        *az.HTTPClient         // Reusable HTTP client with connection pooling and token caching
	cred              azcore.TokenCredential // Azure credential for typed ARM SDK clients
	clientOpts        *arm.ClientOptions     // ARM client options shared by all typed SDK clients
	costHistoryMonths int                    // Number of full calendar months to include in Cost Management query (default: 1)
}

// NewScanner creates a new region selector scanner
func NewScanner() *Scanner {
	return &Scanner{
		skuCache:          sku.NewCache(),
		targetRegions:     []string{}, // Empty means analyze all regions
		costHistoryMonths: 1,
	}
}

// GetMetadata returns plugin metadata
func (s *Scanner) GetMetadata() plugins.PluginMetadata {
	return plugins.PluginMetadata{
		Name:        "region-selection",
		Version:     "0.2.2",
		Description: "Analyzes optimal Azure region selection based on service availability, network latency, and cost comparison",
		Author:      "Azure Quick Review Team",
		License:     "MIT",
		Type:        plugins.PluginTypeInternal,
		ColumnMetadata: []plugins.ColumnMetadata{
			{Name: "Subscription", FilterType: plugins.FilterTypeDropdown},
			{Name: "Source Region", FilterType: plugins.FilterTypeDropdown},
			{Name: "Target Region", FilterType: plugins.FilterTypeDropdown},
			{Name: "Source Resource Type Count", FilterType: plugins.FilterTypeNone},
			{Name: "Available Resource Types", FilterType: plugins.FilterTypeNone},
			{Name: "Unavailable Resource Types", FilterType: plugins.FilterTypeNone},
			{Name: "Availability %", FilterType: plugins.FilterTypeNone},
			{Name: "Total SKUs Checked", FilterType: plugins.FilterTypeNone},
			{Name: "Available SKUs", FilterType: plugins.FilterTypeNone},
			{Name: "Unavailable SKUs", FilterType: plugins.FilterTypeNone},
			{Name: "Restricted SKUs", FilterType: plugins.FilterTypeNone},
			{Name: "Zone-Restricted SKUs", FilterType: plugins.FilterTypeNone},
			{Name: "Unknown SKUs", FilterType: plugins.FilterTypeNone},
			{Name: "SKU Availability %", FilterType: plugins.FilterTypeNone},
			{Name: "Availability Zones", FilterType: plugins.FilterTypeNone},
			{Name: "Target AZ Mapping", FilterType: plugins.FilterTypeNone},
			{Name: "Avg Latency (ms)", FilterType: plugins.FilterTypeNone},
			{Name: "Avg Cost Difference %", FilterType: plugins.FilterTypeNone},
			{Name: "Recommendation Score", FilterType: plugins.FilterTypeNone},
			{Name: "Score Quality", FilterType: plugins.FilterTypeNone},
			{Name: "Recommendation", FilterType: plugins.FilterTypeNone},
			{Name: "Missing Resource Types", FilterType: plugins.FilterTypeNone},
			{Name: "Unavailable SKUs (detail)", FilterType: plugins.FilterTypeNone},
			{Name: "Restricted SKUs (detail)", FilterType: plugins.FilterTypeNone},
			{Name: "Zone-Restricted SKUs (detail)", FilterType: plugins.FilterTypeNone},
		},
	}
}

// RegisterFlags registers plugin-specific flags (implements FlagProvider interface)
func (s *Scanner) RegisterFlags(cmd *cobra.Command) {
	cmd.Flags().StringSlice("target-regions", []string{}, "Target regions to analyze (comma-separated, e.g., eastus,westeurope)")
	cmd.Flags().Int("cost-history-months", 1, "Number of full calendar months of Cost Management history to use for pricing weights (1–12, default: 1)")
}

// init registers the plugin automatically
func init() {
	plugins.RegisterInternalPlugin("region-selection", NewScanner())
}
