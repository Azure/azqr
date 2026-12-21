// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"
	"strings"

	"github.com/Azure/azqr/internal/graph"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/scanners"
	"github.com/rs/zerolog/log"
)

// GraphScanStage executes ARG scanning.
type GraphScanStage struct {
	*BaseStage
}

// NewGraphScanStage creates the Resource Graph scan stage.
func NewGraphScanStage() *GraphScanStage {
	return &GraphScanStage{
		BaseStage: NewBaseStage("Graph Scan", false),
	}
}

// Skip reports whether the Resource Graph scan stage is disabled for this scan.
func (s *GraphScanStage) Skip(_ *ScanContext) bool {
	// Graph stage is mandatory for regular scans
	return false
}

// Execute runs the Resource Graph scan stage.
func (s *GraphScanStage) Execute(ctx context.Context, sc *ScanContext) error {
	serviceScanners := sc.Params.Filters.Azqr.Scanners
	log.Debug().
		Int("service_scanners_count", len(serviceScanners)).
		Int("subscriptions_count", len(sc.Subscriptions)).
		Msg("Graph Stage ENTRY - starting execution")

	// Phase 1: Get initial recommendations with ALL scanners
	scanner := graph.NewScanner(serviceScanners, sc.Params.Filters, sc.Subscriptions)
	s.registerYamlPlugins(&scanner)

	recommendations, rules := scanner.ListRecommendations()
	sc.ReportData.Recommendations = recommendations

	log.Debug().
		Int("recommendations_count", len(recommendations)).
		Int("rules_count", len(rules)).
		Msg("Graph Phase 1: Recommendations listed")

	// Get resource type counts for filtering — fetched once and reused below.
	resourceTypeCount := scanners.CountResourcesByTypeAndSubscription(sc.ReportData.Resources, sc.Subscriptions)
	sc.ReportData.ResourceTypeCount = resourceTypeCount

	log.Debug().
		Int("resource_types_count", len(resourceTypeCount)).
		Msg("Graph Phase 1: Resource types retrieved")

	// Derive per-type totals from the already-fetched per-subscription data.
	// This avoids a second Azure Resource Graph round-trip.
	normalizedResourceTypes := deriveResourceTypeTotals(resourceTypeCount)

	// Filter scanners based on resource types
	filteredScanners := s.filterServiceScanners(serviceScanners, normalizedResourceTypes)

	log.Debug().
		Int("original_scanners", len(serviceScanners)).
		Int("filtered_scanners", len(filteredScanners)).
		Int("normalized_types", len(normalizedResourceTypes)).
		Msg("Graph Phase 1: Scanners filtered")

	if len(filteredScanners) == 0 {
		log.Warn().Msg("Graph: No filtered scanners - returning 0 results")
		return nil
	}

	// Phase 2: Create new ARG scanner with filtered scanners
	log.Debug().Msg("Graph Phase 2: Creating scanner with filtered scanners")
	scanner = graph.NewScanner(filteredScanners, sc.Params.Filters, sc.Subscriptions)
	s.registerYamlPlugins(&scanner)

	// Execute ARG scan
	log.Debug().Msg("Graph Phase 2: Executing scan")
	graphResults, err := scanner.Scan(ctx, sc.Cred)
	if err != nil {
		return err
	}
	sc.ReportData.Graph = graphResults

	log.Debug().
		Int("graph_results", len(sc.ReportData.Graph)).
		Msg("Graph scan completed")

	return nil
}

func (s *GraphScanStage) registerYamlPlugins(aprlScanner *graph.Scanner) {
	yamlPluginRegistry := plugins.GetRegistry()
	for _, plugin := range yamlPluginRegistry.List() {
		if len(plugin.YamlRecommendations) > 0 {
			log.Info().
				Str("plugin", plugin.Metadata.Name).
				Int("queries", len(plugin.YamlRecommendations)).
				Msg("Registering YAML plugin queries with Graph scanner")
			for _, rec := range plugin.YamlRecommendations {
				aprlScanner.RegisterExternalQuery(rec.ResourceType, rec)
			}
		}
	}
}

func (s *GraphScanStage) filterServiceScanners(
	serviceScanners []models.IAzureScanner,
	resourceTypes map[string]float64,
) []models.IAzureScanner {
	var filteredScanners []models.IAzureScanner

	for _, scanner := range serviceScanners {
		for _, resourceType := range scanner.ResourceTypes() {
			resourceType = strings.ToLower(resourceType)

			// Check if the resource type exists across any subscription
			count, exists := resourceTypes[resourceType]
			if !exists || count <= 0 {
				log.Debug().
					Str("resourceType", resourceType).
					Msgf("Skipping scanner")
				continue
			}

			// Found a matching resource type - add scanner and move to next
			filteredScanners = append(filteredScanners, scanner)
			log.Info().
				Str("resourceType", resourceType).
				Msgf("Scanner will be used")
			break
		}
	}

	// Always include the generic resource scanner
	if resourceScanners, _ := models.ScannersFor("resource"); len(resourceScanners) > 0 {
		filteredScanners = append(filteredScanners, resourceScanners[0])
	}

	log.Debug().
		Int("original", len(serviceScanners)).
		Int("filtered", len(filteredScanners)).
		Msg("Filtered service scanners")

	return filteredScanners
}

// deriveResourceTypeTotals aggregates per-subscription ResourceTypeCount rows
// into a lowercase-keyed map of total counts per resource type. This lets the
// graph scan stage filter available scanners without an extra Azure API call.
func deriveResourceTypeTotals(counts []*models.ResourceTypeCount) map[string]float64 {
	totals := make(map[string]float64, len(counts))
	for _, rtc := range counts {
		totals[strings.ToLower(rtc.ResourceType)] += rtc.Count
	}
	return totals
}
