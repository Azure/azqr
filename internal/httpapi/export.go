// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/renderers/csv"
	"github.com/Azure/azqr/internal/renderers/excel"
	"github.com/Azure/azqr/internal/renderers/json"
	"github.com/Azure/azqr/internal/renderers/sarif"
	"github.com/rs/zerolog/log"
)

// exportTimeout bounds how long rendering and sending one export may take.
const exportTimeout = 10 * time.Minute

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// handleExport renders a stored session through the CLI exporters into a private temporary
// directory, streams the result, and removes the directory. Masking follows the service.
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	format := r.URL.Query().Get("format")
	switch format {
	case "xlsx", "csv", "json", "sarif":
	default:
		badRequest(w, "format must be one of xlsx, csv, json, sarif")
		return
	}

	sess, err := s.cfg.Service.GetSession(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	dir, err := os.MkdirTemp("", "azqr-export-")
	if err != nil {
		writeServiceError(w, err)
		return
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			log.Warn().Err(err).Msg("httpapi: removing export directory failed")
		}
	}()

	base := filepath.Join(dir, "report")
	rd, err := s.cfg.Service.ReportData(r.Context(), id, base)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	var (
		renderErr   error
		file        string
		contentType string
		ext         = format
	)
	switch format {
	case "xlsx":
		renderErr = excel.WriteExcelReport(rd)
		file = base + ".xlsx"
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "json":
		renderErr = json.WriteJSONReport(rd)
		file = base + ".json"
		contentType = "application/json"
	case "sarif":
		renderErr = sarif.CreateReport(rd, sess.AzqrVersion)
		file = base + ".sarif"
		contentType = "application/sarif+json"
	case "csv":
		renderErr = csv.WriteCsvReport(rd)
		file = base + ".zip"
		contentType = "application/zip"
		ext = "zip"
		if renderErr == nil {
			renderErr = zipCSVFiles(dir, file)
		}
	}
	if renderErr == nil && !s.cfg.Unmask && (format == "json" || format == "sarif") {
		// These renderers write stored values as they are, so mask the file afterwards.
		renderErr = maskSubscriptionsInFile(file, subscriptionIDs(rd))
	}
	if renderErr != nil {
		writeServiceError(w, fmt.Errorf("render %s export: %w", format, renderErr))
		return
	}

	f, err := os.Open(file) // #nosec G304 -- path is inside a directory this handler created
	if err != nil {
		writeServiceError(w, err)
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		writeServiceError(w, err)
		return
	}

	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(exportTimeout))
	name := unsafeFileChars.ReplaceAllString("azqr-"+id, "_") + "." + ext
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	http.ServeContent(w, r, name, info.ModTime(), f)
}

func subscriptionIDs(rd *renderers.ReportData) []string {
	seen := map[string]bool{}
	add := func(id string) {
		if len(id) >= 36 {
			seen[id] = true
		}
	}
	for _, r := range rd.Resources {
		add(r.SubscriptionID)
	}
	for _, r := range rd.Graph {
		add(r.SubscriptionID)
	}
	for _, r := range rd.Defender {
		add(r.SubscriptionID)
	}
	for _, r := range rd.DefenderRecommendations {
		add(r.SubscriptionID)
	}
	for _, r := range rd.Advisor {
		add(r.SubscriptionID)
	}
	for _, r := range rd.AzurePolicy {
		add(r.SubscriptionID)
	}
	for _, r := range rd.ArcSQL {
		add(r.SubscriptionID)
	}
	for _, r := range rd.Cost {
		add(r.SubscriptionID)
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	return ids
}

// MaskReportFile masks the subscription IDs of rd in a rendered report file. Use it for
// renderers that write stored values as they are (JSON, SARIF) when IDs must stay masked.
func MaskReportFile(file string, rd *renderers.ReportData) error {
	return maskSubscriptionsInFile(file, subscriptionIDs(rd))
}

// maskSubscriptionsInFile replaces every occurrence of the given subscription IDs, in any
// letter case, with the masked form the other exports use.
func maskSubscriptionsInFile(file string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	data, err := os.ReadFile(file) // #nosec G304 -- path is inside a directory this handler created
	if err != nil {
		return err
	}
	for _, id := range ids {
		re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(id))
		data = re.ReplaceAll(data, []byte(renderers.MaskSubscriptionID(id, true)))
	}
	return os.WriteFile(file, data, 0600) //nolint:gosec // G703: file is inside a directory this handler created
}

// zipCSVFiles packs the CSV files the exporter wrote into dir into one archive.
func zipCSVFiles(dir, dest string) error {
	files, err := filepath.Glob(filepath.Join(dir, "report.*.csv"))
	if err != nil {
		return err
	}
	out, err := os.Create(dest) // #nosec G304 -- path is inside a directory this handler created
	if err != nil {
		return err
	}
	zw := zip.NewWriter(out)
	for _, path := range files {
		if err := addToZip(zw, path); err != nil {
			_ = zw.Close()
			_ = out.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func addToZip(zw *zip.Writer, path string) error {
	in, err := os.Open(path) // #nosec G304 -- path comes from a glob over the handler's own directory
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	name := strings.TrimPrefix(filepath.Base(path), "report.")
	entry, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, in)
	return err
}
