// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package excel renders scan results as an Excel workbook.
package excel

import (
	"errors"
	"fmt"
	_ "image/png" // registers the PNG decoder for embedded images
	"strconv"
	"strings"

	"github.com/Azure/azqr/internal/embedded"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/rs/zerolog/log"
	"github.com/xuri/excelize/v2"
)

// logoBytes is read once from the embedded FS and reused across all sheets.
var logoBytes = embedded.GetTemplates("azqr.png")

// StyleCache holds pre-created style IDs for reuse across all sheets
type StyleCache struct {
	Header int
	Blue   int
	White  int
}

// Hyperlink column positions (1-based) for sheets that embed a URL column.
// These match the column index produced by each table's header row in report_data.go.
const (
	// hyperlinkColRecommendations is col 11 — "Read More" in RecommendationsTable
	hyperlinkColRecommendations = 11
	// hyperlinkColImpacted is col 18 — "Learn" in ImpactedTable
	hyperlinkColImpacted = 18
	// hyperlinkColResources is col 12 — beyond the 10-column ResourcesTable (no-op, preserved for parity)
	hyperlinkColResources = 12
	// hyperlinkColDefenderRecommendations is col 11 — "AzPortal Link" in DefenderRecommendationsTable
	hyperlinkColDefenderRecommendations = 11
)

// sheetConfig defines the configuration for rendering a generic data sheet.
type sheetConfig struct {
	stageName    string
	sheetName    string
	tableFunc    func() [][]string
	hyperlinkCol int  // 1-based column index for hyperlinks; 0 means none
	isFirstSheet bool // rename "Sheet1" instead of creating a new sheet
}

// renderSheet renders a data sheet using the provided configuration.
// It handles stage gating, sheet creation, and delegates all row writing
// and formatting to streamSheet.
func renderSheet(f *excelize.File, data *renderers.ReportData, cfg sheetConfig, styles *StyleCache) error {
	if !data.Stages.IsStageEnabled(cfg.stageName) {
		log.Debug().Msgf("Skipping %s. Feature is disabled", cfg.sheetName)
		return nil
	}

	if cfg.isFirstSheet {
		if err := f.SetSheetName("Sheet1", cfg.sheetName); err != nil {
			return fmt.Errorf("failed to create %s sheet: %w", cfg.sheetName, err)
		}
	} else {
		if _, err := f.NewSheet(cfg.sheetName); err != nil {
			return fmt.Errorf("failed to create %s sheet: %w", cfg.sheetName, err)
		}
	}

	records := cfg.tableFunc()
	if len(records) <= 1 {
		log.Info().Msgf("Skipping %s. No data to render", cfg.sheetName)
	}

	return streamSheet(f, cfg.sheetName, records, cfg.hyperlinkCol, styles)
}

// streamSheet writes all rows for a sheet using excelize StreamWriter, which streams
// directly to the zip buffer instead of keeping every cell in an in-memory map.
// Column widths, alternating row styles, HYPERLINK formulas, AutoFilter, and the
// logo are all applied before Flush so they are serialised into the worksheet XML.
func streamSheet(f *excelize.File, sheetName string, records [][]string, hyperlinkCol int, styles *StyleCache) error {
	if len(records) == 0 {
		return nil
	}
	headers := records[0]

	sw, err := f.NewStreamWriter(sheetName)
	if err != nil {
		return fmt.Errorf("failed to create stream writer for %s: %w", sheetName, err)
	}

	setColumnWidths(sw, sheetName, computeWidthsFromRecords(records, 1000))

	// Header row at row 4 (rows 1–3 are reserved for the logo).
	headerCells := make([]interface{}, len(headers))
	for i, h := range headers {
		headerCells[i] = excelize.Cell{Value: h, StyleID: styles.Header}
	}
	if err := sw.SetRow("A4", headerCells, excelize.RowOpts{StyleID: styles.Header}); err != nil {
		return fmt.Errorf("failed to write header row: %w", err)
	}

	if len(records) > 1 {
		lastRow, err := writeDataRows(sw, records[1:], len(headers), hyperlinkCol, styles)
		if err != nil {
			return err
		}
		// AutoFilter and logo must be set before Flush — both modify sw.worksheet,
		// which bulkAppendFields serialises as part of the worksheet XML on Flush.
		if err := addFilterAndLogo(f, sheetName, len(headers), lastRow); err != nil {
			return err
		}
	}

	if err := sw.Flush(); err != nil {
		return fmt.Errorf("failed to flush stream writer for %s: %w", sheetName, err)
	}
	return nil
}

// setColumnWidths must run before any SetRow call.
func setColumnWidths(sw *excelize.StreamWriter, sheetName string, widths []int) {
	for i, w := range widths {
		if err := sw.SetColWidth(i+1, i+1, float64(max(w, 8))); err != nil {
			log.Warn().Err(err).Msgf("Failed to set column %d width for %s", i+1, sheetName)
		}
	}
}

// writeDataRows writes rows starting at row 5 and returns the last row written. Every row
// gets its own cell slice sized to the header so short rows never inherit cells from the
// previous row and values beyond the header width are dropped.
func writeDataRows(sw *excelize.StreamWriter, rows [][]string, width, hyperlinkCol int, styles *StyleCache) (int, error) {
	lastRow := 4
	for i, row := range rows {
		lastRow = i + 5
		styleID := styles.White
		if lastRow%2 == 0 {
			styleID = styles.Blue
		}

		cells := make([]interface{}, width)
		for j := range cells {
			val := ""
			if j < len(row) {
				val = row[j]
			}
			cells[j] = dataCell(val, styleID, hyperlinkCol > 0 && j == hyperlinkCol-1)
		}
		if err := sw.SetRow("A"+strconv.Itoa(lastRow), cells, excelize.RowOpts{StyleID: styleID}); err != nil {
			return 0, fmt.Errorf("failed to write data row: %w", err)
		}
	}
	return lastRow, nil
}

// dataCell returns a HYPERLINK formula cell for http(s) URLs in the hyperlink column and a
// plain value cell otherwise, so cell content is never interpreted as a formula.
func dataCell(val string, styleID int, hyperlink bool) excelize.Cell {
	if hyperlink && (strings.HasPrefix(val, "https://") || strings.HasPrefix(val, "http://")) {
		quoted := strings.ReplaceAll(val, `"`, `""`)
		return excelize.Cell{Formula: `HYPERLINK("` + quoted + `","` + quoted + `")`, StyleID: styleID}
	}
	return excelize.Cell{Value: val, StyleID: styleID}
}

func addFilterAndLogo(f *excelize.File, sheetName string, columns, lastRow int) error {
	if lastCell, err := excelize.CoordinatesToCellName(columns, lastRow); err == nil {
		if err := f.AutoFilter(sheetName, "A4:"+lastCell, nil); err != nil {
			log.Warn().Err(err).Msgf("Failed to set autofilter for %s", sheetName)
		}
	}

	if err := f.AddPictureFromBytes(sheetName, "A1", &excelize.Picture{
		Extension: ".png",
		File:      logoBytes,
		Format: &excelize.GraphicOptions{
			ScaleX:      1,
			ScaleY:      1,
			Positioning: "absolute",
			AltText:     "azqr logo",
		},
	}); err != nil {
		return fmt.Errorf("failed to add logo: %w", err)
	}
	return nil
}

// createSharedStyles creates all shared styles once and caches their IDs
func createSharedStyles(f *excelize.File) (*StyleCache, error) {
	header, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{
			Bold: true,
		},
		Fill: excelize.Fill{
			Type:    "pattern",
			Color:   []string{"#CAEDFB"},
			Pattern: 1,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create header style: %w", err)
	}

	blue, err := f.NewStyle(&excelize.Style{
		Fill: excelize.Fill{
			Type:    "pattern",
			Color:   []string{"#CAEDFB"},
			Pattern: 1,
		},
		Alignment: &excelize.Alignment{
			Vertical: "top",
			WrapText: true,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create blue style: %w", err)
	}

	white, err := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{
			Vertical: "top",
			WrapText: true,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create white style: %w", err)
	}

	return &StyleCache{
		Header: header,
		Blue:   blue,
		White:  white,
	}, nil
}

// CreateExcelReport writes the Excel report next to OutputFileName and exits the process if it
// cannot. Long-running callers should use WriteExcelReport.
func CreateExcelReport(data *renderers.ReportData) {
	if err := WriteExcelReport(data); err != nil {
		log.Fatal().Err(err).Msg("Failed to generate Excel report")
	}
}

// WriteExcelReport writes <OutputFileName>.xlsx and returns any failure instead of exiting.
func WriteExcelReport(data *renderers.ReportData) (retErr error) {
	filename := data.OutputFileName + ".xlsx"
	log.Info().Msgf("Generating Report: %s", filename)
	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("failed to close Excel file: %w", err))
		}
	}()

	// Create shared styles once for all sheets
	styles, err := createSharedStyles(f)
	if err != nil {
		return fmt.Errorf("failed to create shared styles: %w", err)
	}

	for _, cfg := range builtinSheets(data) {
		if err := renderSheet(f, data, cfg, styles); err != nil {
			return err
		}
	}
	if err := renderExternalPlugins(f, data, styles); err != nil {
		return err
	}

	// Delete the default "Sheet1" if other sheets were created
	sheets := f.GetSheetList()
	if len(sheets) > 1 {
		if err := f.DeleteSheet("Sheet1"); err != nil {
			log.Warn().Err(err).Msg("Failed to delete default sheet")
		}
	}

	if err := f.SaveAs(filename); err != nil {
		return fmt.Errorf("failed to save Excel file: %w", err)
	}
	return nil
}

// computeWidthsFromRecords calculates per-column max widths by scanning the already-in-memory
// records slice, avoiding any re-read of sheet data. All rows (including the header row) are
// considered; sampling is applied when the row count exceeds maxSampleRows.
func computeWidthsFromRecords(records [][]string, maxSampleRows int) []int {
	if len(records) == 0 {
		return nil
	}
	if maxSampleRows <= 0 {
		maxSampleRows = 1000
	}

	numCols := len(records[0])
	widths := make([]int, numCols)

	sampleSize := len(records)
	if sampleSize > maxSampleRows {
		sampleSize = maxSampleRows
	}

	for ri := range sampleSize {
		row := records[ri]
		for ci := 0; ci < len(row) && ci < numCols; ci++ {
			w := len(row[ci]) + 3
			if w > widths[ci] {
				widths[ci] = w
			}
			if widths[ci] >= 120 {
				widths[ci] = 120
			}
		}
	}

	return widths
}

// renderExternalPlugins creates Excel sheets for external plugin results.
// If a sheet with the same name already exists in the workbook (e.g. "Inventory"
// written by the main scan), that plugin sheet is silently skipped.
func renderExternalPlugins(f *excelize.File, data *renderers.ReportData, styles *StyleCache) error {
	if len(data.PluginResults) == 0 {
		return nil
	}

	if partial := data.PartialPluginResultsTable(); partial != nil {
		if _, err := f.NewSheet(renderers.PartialResultsSheetName); err != nil {
			return fmt.Errorf("failed to create %s sheet: %w", renderers.PartialResultsSheetName, err)
		}
		if err := streamSheet(f, renderers.PartialResultsSheetName, partial, 0, styles); err != nil {
			return err
		}
	}

	for _, result := range data.PluginResults {
		if len(result.Table) == 0 {
			continue
		}

		if idx, _ := f.GetSheetIndex(result.SheetName); idx != -1 {
			log.Debug().Msgf("Skipping plugin sheet %q — already present in workbook", result.SheetName)
			continue
		}

		if _, err := f.NewSheet(result.SheetName); err != nil {
			log.Error().Err(err).Msgf("Failed to create sheet for plugin %s", result.PluginName)
			continue
		}

		if err := streamSheet(f, result.SheetName, result.Table, 0, styles); err != nil {
			return err
		}
	}
	return nil
}
