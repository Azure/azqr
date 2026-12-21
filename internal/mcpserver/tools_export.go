// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Azure/azqr/internal/httpapi"
	"github.com/Azure/azqr/internal/renderers/csv"
	"github.com/Azure/azqr/internal/renderers/excel"
	"github.com/Azure/azqr/internal/renderers/json"
	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/mcp"
)

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)

type exportArgs struct {
	SessionID string   `json:"sessionId,omitempty" jsonschema:"Session id; empty means the latest completed session"`
	Formats   []string `json:"formats" jsonschema:"One or more of xlsx, json, csv"`
	OutputDir string   `json:"outputDir" jsonschema:"Absolute path of the directory to write into on the machine running azqr; it is created when missing"`
}

// ExportResult lists the files written.
type ExportResult struct {
	SessionID string   `json:"sessionId"`
	Files     []string `json:"files"`
}

type deleteArgs struct {
	SessionID string `json:"sessionId" jsonschema:"Id of the session to delete"`
	Confirm   bool   `json:"confirm,omitempty" jsonschema:"Set true only after the user explicitly agreed to delete this session; used when the client cannot ask for confirmation"`
}

// DeleteResult reports whether a session was deleted.
type DeleteResult struct {
	SessionID string `json:"sessionId"`
	Deleted   bool   `json:"deleted"`
	Message   string `json:"message,omitempty"`
}

func (a *api) registerExportTool() {
	if !a.cfg.AllowExport {
		return
	}
	addTool(a.srv, "azqr_export_session",
		`Write a stored scan session to report files (xlsx, json, csv) in a directory on the machine running azqr, without rescanning. Returns the file paths. Subscription ids follow the server's masking setting.`,
		toolAnnotations("Export a session to files", false, false, true, false), a.exportSession)
}

func (a *api) exportSession(ctx context.Context, _ mcp.CallToolRequest, args exportArgs) (*ExportResult, error) {
	if len(args.Formats) == 0 {
		return nil, invalidf("formats is required: one or more of xlsx, json, csv")
	}
	for _, f := range args.Formats {
		if f != "xlsx" && f != "json" && f != "csv" {
			return nil, invalidf("format %q is not supported; use xlsx, json or csv", f)
		}
	}
	if args.OutputDir == "" || !filepath.IsAbs(args.OutputDir) {
		return nil, invalidf("outputDir must be an absolute path")
	}
	dir := filepath.Clean(args.OutputDir)

	id, err := a.cfg.Service.ResolveSessionID(ctx, args.SessionID)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("%w: cannot create %s: %w", service.ErrUnavailable, dir, err)
	}
	base := filepath.Join(dir, unsafeFileChars.ReplaceAllString("azqr-"+id, "_"))
	rd, err := a.cfg.Service.ReportData(ctx, id, base)
	if err != nil {
		return nil, err
	}

	var files []string
	for _, f := range args.Formats {
		switch f {
		case "xlsx":
			if err := excel.WriteExcelReport(rd); err != nil {
				return nil, fmt.Errorf("render xlsx: %w", err)
			}
			files = append(files, base+".xlsx")
		case "json":
			if err := json.WriteJSONReport(rd); err != nil {
				return nil, fmt.Errorf("render json: %w", err)
			}
			if !a.cfg.Unmask {
				if err := httpapi.MaskReportFile(base+".json", rd); err != nil {
					return nil, fmt.Errorf("mask json: %w", err)
				}
			}
			files = append(files, base+".json")
		case "csv":
			if err := csv.WriteCsvReport(rd); err != nil {
				return nil, fmt.Errorf("render csv: %w", err)
			}
			matches, _ := filepath.Glob(base + ".*.csv")
			sort.Strings(matches)
			files = append(files, matches...)
		}
	}
	return &ExportResult{SessionID: id, Files: files}, nil
}

func (a *api) registerDeleteTool() {
	if !a.cfg.AllowDestructive {
		return
	}
	addTool(a.srv, "azqr_delete_session",
		`Permanently delete a stored scan session and its results. Ask the user to confirm first: the client is asked for confirmation, and when it cannot be asked you must pass confirm=true after the user agreed. A running session cannot be deleted.`,
		toolAnnotations("Delete a session", false, true, true, false), a.deleteSession)
}

func (a *api) deleteSession(ctx context.Context, _ mcp.CallToolRequest, args deleteArgs) (*DeleteResult, error) {
	if args.SessionID == "" {
		return nil, invalidf("sessionId is required; list sessions with azqr_list_sessions")
	}
	sess, err := a.cfg.Service.GetSession(ctx, args.SessionID)
	if err != nil {
		return nil, err
	}
	res := &DeleteResult{SessionID: sess.ID}
	if !args.Confirm {
		accepted, err := a.confirmDelete(ctx, sess)
		if err != nil {
			return nil, invalidf("deletion needs confirmation and this client cannot ask for it; ask the user, then call again with confirm=true")
		}
		if !accepted {
			res.Message = "deletion was not confirmed; nothing was deleted"
			return res, nil
		}
	}
	if err := a.cfg.Service.DeleteSession(ctx, sess.ID); err != nil {
		return nil, err
	}
	res.Deleted = true
	return res, nil
}

// confirmDelete asks the user through elicitation. It returns an error when the client does not
// support elicitation.
func (a *api) confirmDelete(ctx context.Context, sess *service.Session) (bool, error) {
	r, err := a.srv.RequestElicitation(ctx, mcp.ElicitationRequest{
		Params: mcp.ElicitationParams{
			Message: fmt.Sprintf("Permanently delete azqr session %s (%s, started %s)? This cannot be undone.",
				sess.ID, strings.TrimSpace(sess.Status), sess.StartedAt.Format("2006-01-02 15:04")),
			RequestedSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	})
	if err != nil {
		return false, err
	}
	return r.Action == mcp.ElicitationResponseActionAccept, nil
}
