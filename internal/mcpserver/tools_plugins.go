// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"

	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/mcp"
)

const (
	defaultPluginRows = 50
	maxPluginRows     = 200
)

type getPluginResultsArgs struct {
	SessionID string `json:"sessionId,omitempty" jsonschema:"Session id; empty means the latest completed session"`
	Plugin    string `json:"plugin,omitempty" jsonschema:"Plugin name. Leave empty to list the plugins that ran in the session with their sheets"`
	Sheet     string `json:"sheet,omitempty" jsonschema:"Result sheet of the plugin; empty means the plugin's first sheet"`
	Limit     int    `json:"limit,omitempty" jsonschema:"Page size, default 50, maximum 200"`
	Offset    int    `json:"offset,omitempty" jsonschema:"Number of rows to skip"`
}

// PluginResultsResult lists the plugin runs of a session, or returns one page of a plugin sheet.
type PluginResultsResult struct {
	SessionID string              `json:"sessionId"`
	Runs      []service.PluginRun `json:"runs,omitempty"`
	Table     *PluginResultsPage  `json:"table,omitempty"`
}

// PluginResultsPage is one page of a plugin result sheet.
type PluginResultsPage struct {
	Plugin  string     `json:"plugin"`
	Sheet   string     `json:"sheet"`
	Columns []string   `json:"columns"`
	Filters []string   `json:"filters"`
	Rows    [][]string `json:"rows"`
	Total   int        `json:"total"`
	Limit   int        `json:"limit"`
	Offset  int        `json:"offset"`
}

func (a *api) registerPluginTools() {
	addTool(a.srv, "azqr_get_plugin_results",
		`Read the results of the plugins that ran in a scan session (carbon-emissions, region-selection, zone-mapping, sql-eol, service-health, vm-modernization, ai-gov). Without plugin, lists the plugins that ran with their result sheets, row counts and partial-result reasons. With plugin, returns one page of that sheet as columns and rows; filters gives the filter type each column uses in the UI (dropdown, search, none or empty).`,
		readOnlyTool("Get plugin results"), a.getPluginResults)
}

func (a *api) getPluginResults(ctx context.Context, _ mcp.CallToolRequest, args getPluginResultsArgs) (*PluginResultsResult, error) {
	svc := a.cfg.Service
	id, err := svc.ResolveSessionID(ctx, args.SessionID)
	if err != nil {
		return nil, err
	}
	runs, err := svc.ListSessionPlugins(ctx, id)
	if err != nil {
		return nil, err
	}
	res := &PluginResultsResult{SessionID: id}
	if args.Plugin == "" {
		res.Runs = runs.Items
		if res.Runs == nil {
			res.Runs = []service.PluginRun{}
		}
		return res, nil
	}

	sheet := args.Sheet
	if sheet == "" {
		for _, r := range runs.Items {
			if r.Name == args.Plugin && len(r.Sheets) > 0 {
				sheet = r.Sheets[0].Name
			}
		}
	}
	if sheet == "" {
		return nil, notFoundf("plugin %q has no results in this session; call azqr_get_plugin_results without plugin to list the plugins that ran", args.Plugin)
	}
	tbl, err := svc.PluginTable(ctx, id, args.Plugin, sheet)
	if err != nil {
		return nil, err
	}

	limit := args.Limit
	if limit <= 0 {
		limit = defaultPluginRows
	}
	limit = min(limit, maxPluginRows)
	offset := min(max(args.Offset, 0), len(tbl.Rows))
	end := min(offset+limit, len(tbl.Rows))
	res.Table = &PluginResultsPage{
		Plugin: tbl.Plugin, Sheet: tbl.Sheet, Columns: tbl.Columns, Filters: tbl.Filters,
		Rows: tbl.Rows[offset:end], Total: len(tbl.Rows), Limit: limit, Offset: offset,
	}
	return res, nil
}
