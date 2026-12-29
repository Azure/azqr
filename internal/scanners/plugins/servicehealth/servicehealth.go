// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package servicehealth implements the service health plugin.
package servicehealth

import (
	"context"
	_ "embed"
	"fmt"
	"sort"
	"strconv"

	"github.com/Azure/azqr/internal/graph"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/rs/zerolog/log"
)

// Scanner is an internal plugin that analyzes service health events
type Scanner struct{}

// NewServiceHealthScanner creates a new service health scanner
func NewServiceHealthScanner() *Scanner {
	return &Scanner{}
}

// GetMetadata returns plugin metadata
func (s *Scanner) GetMetadata() plugins.PluginMetadata {
	return plugins.PluginMetadata{
		Name:        "service-health",
		Version:     "0.1.0",
		Description: "Estimates the percentage of time resources were unaffected by resolved Azure service issues over the last 90 days, by resource type (from the impacted resources Azure lists) and by impacted service and region. Overlapping events are counted independently.",
		Author:      "Azure Quick Review Team",
		License:     "MIT",
		Type:        plugins.PluginTypeInternal,
		ColumnMetadata: []plugins.ColumnMetadata{
			{Name: "Subscription ID", FilterType: plugins.FilterTypeSearch},
			{Name: "Target Region", FilterType: plugins.FilterTypeDropdown},
			{Name: "Target Resource Type", FilterType: plugins.FilterTypeDropdown},
			{Name: "Estimated Event-Free %", FilterType: plugins.FilterTypeNone},
			{Name: "Events Count", FilterType: plugins.FilterTypeNone},
			{Name: "Affected Resources", FilterType: plugins.FilterTypeNone},
		},
	}
}

//go:embed kql/service_health.kql
var serviceHealthQuery string

//go:embed kql/service_health_by_service.kql
var serviceHealthByServiceQuery string

const (
	byResourceTypeDescription = "Estimated Azure service health event-free time by subscription, region, and resource type over the last 90 days, based on the impacted resources Azure lists for resolved service issues. Overlapping events are counted independently."
	byServiceDescription      = "Azure service health event-free time by subscription, impacted service, and region over the last 90 days, as reported by resolved service issues. Only regions where the subscription has resources are included. Overlapping events are counted independently."
)

// eventFreeTimeRow is a row of the event-free time by resource type query.
type eventFreeTimeRow struct {
	SubscriptionID                string  `json:"subscriptionId"`
	TargetRegion                  string  `json:"targetRegion"`
	TargetResourceType            string  `json:"targetResourceType"`
	PercentageOfTimeWithoutEvents float64 `json:"percentageOfTimeWithoutEvents"`
	Events                        int64   `json:"events"`
	AffectedResources             int64   `json:"affectedResources"`
}

// serviceEventFreeTimeRow is a row of the event-free time by impacted service query.
type serviceEventFreeTimeRow struct {
	SubscriptionID                string  `json:"subscriptionId"`
	ImpactedService               string  `json:"impactedService"`
	Region                        string  `json:"region"`
	PercentageOfTimeWithoutEvents float64 `json:"percentageOfTimeWithoutEvents"`
	Events                        int64   `json:"events"`
	TotalHours                    float64 `json:"totalHours"`
}

// Scan executes the plugin and returns table data
func (s *Scanner) Scan(ctx context.Context, cred azcore.TokenCredential, subscriptions map[string]string, params *models.ScanParams) ([]plugins.ExternalPluginOutput, error) {
	log.Info().Msg("Scanning service health event-free time across subscriptions")

	graphClient := graph.NewGraphQuery(cred)
	result, err := graphClient.Query(ctx, serviceHealthQuery, subscriptions)
	if err != nil {
		return nil, fmt.Errorf("failed to query service health by resource type: %w", err)
	}
	byServiceResult, err := graphClient.Query(ctx, serviceHealthByServiceQuery, subscriptions)
	if err != nil {
		return nil, fmt.Errorf("failed to query service health by impacted service: %w", err)
	}

	table := [][]string{s.GetMetadata().HeaderRow()}
	outputs := []plugins.ExternalPluginOutput{
		{Metadata: s.GetMetadata(), SheetName: "Service Issues", Description: byResourceTypeDescription},
		{SheetName: "Service Issues by Service", Description: byServiceDescription, Table: buildByServiceTable(byServiceResult)},
	}

	if result == nil || result.Data == nil {
		log.Warn().Msg("No service health data returned from query")
		outputs[0].Table = table
		return outputs, nil
	}

	var filters *models.Filters
	if params != nil {
		filters = params.Filters
	}

	rows := make([]eventFreeTimeRow, 0, len(result.Data))
	for _, row := range graph.UnmarshalRows[eventFreeTimeRow](result.Data, "service health event-free time") {
		if filters != nil && filters.Azqr.IsResourceTypeExcluded(row.TargetResourceType) {
			continue
		}
		rows = append(rows, row)
	}

	// Sort results by percentage ascending (worst first), then by subscription, region, and type
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].PercentageOfTimeWithoutEvents != rows[j].PercentageOfTimeWithoutEvents {
			return rows[i].PercentageOfTimeWithoutEvents < rows[j].PercentageOfTimeWithoutEvents
		}
		if rows[i].SubscriptionID != rows[j].SubscriptionID {
			return rows[i].SubscriptionID < rows[j].SubscriptionID
		}
		if rows[i].TargetRegion != rows[j].TargetRegion {
			return rows[i].TargetRegion < rows[j].TargetRegion
		}
		return rows[i].TargetResourceType < rows[j].TargetResourceType
	})

	for _, row := range rows {
		table = append(table, []string{
			row.SubscriptionID,
			row.TargetRegion,
			row.TargetResourceType,
			fmt.Sprintf("%.2f%%", row.PercentageOfTimeWithoutEvents),
			strconv.FormatInt(row.Events, 10),
			strconv.FormatInt(row.AffectedResources, 10),
		})
	}

	log.Info().Msgf("Service health event-free time scan completed with %d results", len(rows))

	outputs[0].Table = table
	return outputs, nil
}

// buildByServiceTable converts the by-service query result into a table with headers.
func buildByServiceTable(result *graph.Result) [][]string {
	table := [][]string{{"Subscription ID", "Impacted Service", "Region", "Event-Free %", "Events Count", "Impact Hours"}}
	if result == nil || result.Data == nil {
		return table
	}
	for _, row := range graph.UnmarshalRows[serviceEventFreeTimeRow](result.Data, "service health event-free time by service") {
		table = append(table, []string{
			row.SubscriptionID,
			row.ImpactedService,
			row.Region,
			fmt.Sprintf("%.2f%%", row.PercentageOfTimeWithoutEvents),
			strconv.FormatInt(row.Events, 10),
			strconv.FormatFloat(row.TotalHours, 'f', 2, 64),
		})
	}
	return table
}

// init registers the plugin automatically
func init() {
	plugins.RegisterInternalPlugin("service-health", NewServiceHealthScanner())
}
