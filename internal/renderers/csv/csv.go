// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package csv renders scan results as CSV files.
package csv

import (
	"encoding/csv"
	"fmt"
	"os"
	"regexp"

	"github.com/rs/zerolog/log"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/renderers"
)

// WriteCsvReport writes one CSV file per enabled report section and returns the first failure.
func WriteCsvReport(data *renderers.ReportData) error {
	type csvSection struct {
		stage, label, name string
		table              func() [][]string
	}
	sections := []csvSection{
		{models.StageNameGraph, "AZQR", "recommendations", data.RecommendationsTable},
		{models.StageNameGraph, "AZQR", "impacted", data.ImpactedTable},
		{models.StageNameGraph, "AZQR", "resourceType", data.ResourceTypesTable},
		{models.StageNameGraph, "AZQR", "inventory", data.ResourcesTable},
		{models.StageNameGraph, "AZQR", "outofscope", data.ExcludedResourcesTable},
		{models.StageNameDefender, "Defender", "defender", data.DefenderTable},
		{models.StageNameDefenderRecommendations, "Defender Recommendations", "defenderRecommendations", data.DefenderRecommendationsTable},
		{models.StageNamePolicy, "Azure Policy", "azurePolicy", data.AzurePolicyTable},
		{models.StageNameArc, "Arc SQL", "arcSQL", data.ArcSQLTable},
		{models.StageNameAdvisor, "Advisor", "advisor", data.AdvisorTable},
		{models.StageNameCost, "Cost", "costs", data.CostTable},
	}

	skipped := map[string]bool{}
	for _, sec := range sections {
		if !data.Stages.IsStageEnabled(sec.stage) {
			if !skipped[sec.stage] {
				skipped[sec.stage] = true
				log.Debug().Msgf("Skipping %s CSV files. Feature is disabled", sec.label)
			}
			continue
		}
		if err := writeData(sec.table(), data.OutputFileName, sec.name); err != nil {
			return err
		}
	}

	// Each plugin sheet gets its own CSV file so plugins returning several sheets
	// (e.g. region-selection) do not overwrite each other.
	if partial := data.PartialPluginResultsTable(); partial != nil {
		if err := writeData(partial, data.OutputFileName, "plugin_partial_results"); err != nil {
			return err
		}
	}
	for _, result := range data.PluginResults {
		if len(result.Table) > 0 {
			if err := writeData(result.Table, data.OutputFileName, "plugin_"+result.SheetName); err != nil {
				return err
			}
		}
	}
	return nil
}

// CreateCsvReport writes the CSV reports and exits the process if it cannot. Long-running
// callers should use WriteCsvReport.
func CreateCsvReport(data *renderers.ReportData) {
	if err := WriteCsvReport(data); err != nil {
		log.Fatal().Err(err).Msg("error writing csv:")
	}
}

func writeData(data [][]string, fileName, extension string) error {
	filename := fmt.Sprintf("%s.%s.csv", fileName, extension)
	log.Info().Msgf("Generating Report: %s", filename)

	f, err := os.Create(filename) //nolint:gosec // filename is generated from user's output-name flag
	if err != nil {
		return fmt.Errorf("error creating csv: %w", err)
	}

	w := csv.NewWriter(f)
	for _, row := range data {
		if err = w.Write(safeRow(row)); err != nil {
			break
		}
	}
	if err == nil {
		w.Flush()
		err = w.Error()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("error writing csv: %w", err)
	}
	return nil
}

// numericCell matches plain decimal numbers, which are written unchanged even when signed.
var numericCell = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// safeCell neutralizes spreadsheet formula injection (OWASP CSV injection) by prefixing
// text cells that start with a formula trigger character with a single quote.
func safeCell(v string) string {
	if v == "" {
		return v
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		if numericCell.MatchString(v) {
			return v
		}
		return "'" + v
	}
	return v
}

// safeRow returns a neutralized copy of row without modifying the input slice.
func safeRow(row []string) []string {
	out := make([]string, len(row))
	for i, v := range row {
		out[i] = safeCell(v)
	}
	return out
}
