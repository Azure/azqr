// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func registerPrompts(s *server.MCPServer) {
	scanPrompt := mcp.NewPrompt(
		"scan_subscription",
		mcp.WithPromptDescription("Comprehensive azqr scan of one Azure subscription, or of every accessible subscription"),
		mcp.WithArgument("subscription_id", mcp.ArgumentDescription("Subscription id to scan; leave empty to scan every accessible subscription")),
	)
	s.AddPrompt(scanPrompt, handleScanPrompt())

	carbonEmissionsPrompt := mcp.NewPrompt(
		"analyze_carbon_emissions",
		mcp.WithPromptDescription("Analyze carbon emissions by Azure resource type across subscriptions"),
	)
	s.AddPrompt(carbonEmissionsPrompt, handleCarbonEmissionsPrompt())

	prompt := mcp.NewPrompt(
		"check_ai_gov",
		mcp.WithPromptDescription("Check AI/Cognitive Services accounts for 429 throttling errors"),
	)
	s.AddPrompt(prompt, handleAIGovPrompt())

	zoneMappingPrompt := mcp.NewPrompt(
		"get_zone_mappings",
		mcp.WithPromptDescription("Retrieve logical-to-physical availability zone mappings for all Azure regions"),
	)
	s.AddPrompt(zoneMappingPrompt, handleZoneMappingPrompt())

	sqlESUPrompt := mcp.NewPrompt(
		"analyze_sql_eol",
		mcp.WithPromptDescription("Analyze SQL Server End-of-Life and Extended Security Update status with cost analysis"),
	)
	s.AddPrompt(sqlESUPrompt, handleSQLESUPrompt())

	serviceHealthPrompt := mcp.NewPrompt(
		"analyze_service_health",
		mcp.WithPromptDescription("Analyze Azure service health availability over the last 90 days by subscription, region, and resource type"),
	)
	s.AddPrompt(serviceHealthPrompt, handleServiceHealthPrompt())

	regionSelectionPrompt := mcp.NewPrompt(
		"analyze_region_selection",
		mcp.WithPromptDescription("Analyze optimal Azure region selection based on service availability, latency, and cost"),
		mcp.WithArgument("target_regions", mcp.RequiredArgument(), mcp.ArgumentDescription("One or more target Azure regions to analyze, comma-separated (e.g. eastus,westeurope)")),
	)
	s.AddPrompt(regionSelectionPrompt, handleRegionSelectionPrompt())
}
