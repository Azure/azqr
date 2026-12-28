// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/scanners"
	"github.com/rs/zerolog/log"
)

// DiagnosticsScanStage executes diagnostic settings scanning across all resources.
type DiagnosticsScanStage struct {
	*BaseStage
}

// NewDiagnosticsScanStage creates the diagnostic settings scan stage.
func NewDiagnosticsScanStage() *DiagnosticsScanStage {
	return &DiagnosticsScanStage{
		BaseStage: NewBaseStage("Diagnostics Settings Scan", false),
	}
}

// Skip reports whether the diagnostic settings scan stage is disabled for this scan.
func (s *DiagnosticsScanStage) Skip(sc *ScanContext) bool {
	return !sc.Params.Stages.IsStageEnabled(models.StageNameDiagnostics)
}

// Execute runs the diagnostic settings scan stage.
func (s *DiagnosticsScanStage) Execute(ctx context.Context, sc *ScanContext) error {
	log.Debug().
		Int("resources_count", len(sc.ReportData.Resources)).
		Msg("Diagnostics Stage ENTRY - starting execution")

	// Initialize diagnostic settings scanner
	diagnosticsScanner := scanners.DiagnosticSettingsScanner{}
	err := diagnosticsScanner.Init(sc.Cred, sc.Params)
	if err != nil {
		log.Error().Err(err).Msg("Failed to initialize diagnostic settings scanner")
		return err
	}

	// Get diagnostic settings recommendations and add to report
	recommendations := scanners.GetRecommendations()
	recommendationCount := 0
	for resourceType, recs := range recommendations {
		for _, rec := range recs {
			// Add GraphRecommendation to report
			if sc.ReportData.Recommendations[resourceType] == nil {
				sc.ReportData.Recommendations[resourceType] = make(map[string]*models.GraphRecommendation)
			}

			sc.ReportData.Recommendations[resourceType][rec.RecommendationID] = &rec
			recommendationCount++
		}
	}

	log.Debug().
		Int("diagnostic_recommendations_added", recommendationCount).
		Msg("Diagnostics recommendations collected")

	// Execute diagnostic settings scan to find resources without diagnostic settings
	diagResults, err := diagnosticsScanner.Scan(ctx, sc.ReportData.Resources)
	if err != nil {
		return err
	}
	sc.ReportData.Graph = append(sc.ReportData.Graph, diagResults...)

	log.Debug().
		Int("diagnostic_graph_results", len(diagResults)).
		Int("total_graph_results", len(sc.ReportData.Graph)).
		Msg("Diagnostics scan completed")

	return nil
}
