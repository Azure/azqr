// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"

	"github.com/Azure/azqr/internal/renderers/csv"
	"github.com/Azure/azqr/internal/renderers/excel"
	"github.com/Azure/azqr/internal/renderers/json"
	"github.com/Azure/azqr/internal/renderers/sarif"
	"github.com/rs/zerolog/log"
)

// ReportRenderingStage generates the final output reports.
type ReportRenderingStage struct {
	*BaseStage
}

// NewReportRenderingStage creates the report rendering stage.
func NewReportRenderingStage() *ReportRenderingStage {
	return &ReportRenderingStage{
		BaseStage: NewBaseStage("Report Rendering", true),
	}
}

// Execute runs the report rendering stage.
func (s *ReportRenderingStage) Execute(ctx context.Context, sc *ScanContext) error {
	log.Info().Msg("Starting report rendering")

	// Log data summary before rendering
	log.Debug().
		Int("recommendation_types", len(sc.ReportData.Recommendations)).
		Int("aprl_impacted_resources", len(sc.ReportData.Graph)).
		Int("resources", len(sc.ReportData.Resources)).
		Int("advisor_results", len(sc.ReportData.Advisor)).
		Int("defender_results", len(sc.ReportData.Defender)).
		Msg("Report data summary")

	// Generate Excel report
	if sc.Params.Xlsx {
		log.Info().Msg("Generating Excel report")
		if err := excel.WriteExcelReport(sc.ReportData); err != nil {
			return err
		}
	}

	// Generate JSON report
	if sc.Params.JSON {
		log.Info().Msg("Generating JSON report")
		if err := json.WriteJSONReport(sc.ReportData); err != nil {
			return err
		}
	}

	// Generate CSV report
	if sc.Params.Csv {
		log.Info().Msg("Generating CSV report")
		if err := csv.WriteCsvReport(sc.ReportData); err != nil {
			return err
		}
	}

	if sc.Params.Sarif {
		log.Info().Msg("Generating SARIF report")
		if err := sarif.CreateReport(sc.ReportData, sc.Params.Version); err != nil {
			return err
		}
	}

	log.Info().
		Bool("xlsx", sc.Params.Xlsx).
		Bool("json", sc.Params.JSON).
		Bool("csv", sc.Params.Csv).
		Bool("sarif", sc.Params.Sarif).
		Msg("Report rendering completed")

	return nil
}
