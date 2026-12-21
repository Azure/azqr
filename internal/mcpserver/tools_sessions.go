// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/mcp"
)

type listSessionsArgs struct {
	ScopeID string `json:"scopeId,omitempty" jsonschema:"Only sessions of this scope id (as shown by azqr_list_sessions)"`
	Status  string `json:"status,omitempty" jsonschema:"Only sessions with this status: running, completed, partial, failed or cancelled"`
	Kind    string `json:"kind,omitempty" jsonschema:"Only sessions of this kind: full or plugin_only"`
	Since   string `json:"since,omitempty" jsonschema:"Only sessions started at or after this RFC 3339 time"`
	Until   string `json:"until,omitempty" jsonschema:"Only sessions started before this RFC 3339 time"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Page size; the server applies its own maximum"`
	Offset  int    `json:"offset,omitempty" jsonschema:"Number of sessions to skip"`
}

type getSessionArgs struct {
	SessionID string `json:"sessionId,omitempty" jsonschema:"Session id; empty means the latest completed session"`
}

// SessionDetail is a session with its aggregates, stage outcomes and persisted summary.
type SessionDetail struct {
	Overview *service.Overview `json:"overview"`
	Summary  *findings.Summary `json:"summary,omitempty"`
}

func (a *api) registerSessionTools() {
	addTool(a.srv, "azqr_list_sessions",
		`List stored scan sessions, newest first, with their headline counts. Use it to pick a session id for other tools or to see whether a scan has already been done. Returns a page; use nextOffset to continue.`,
		readOnlyTool("List scan sessions"), a.listSessions)
	addTool(a.srv, "azqr_get_session",
		`Describe one scan session: status, scope, stage outcomes with errors, counts by impact, category, subscription and resource type, top recommendations, and the stored summary. Start here after a scan finishes, then drill down with azqr_find_findings.`,
		readOnlyTool("Get a scan session"), a.getSession)
}

func (a *api) listSessions(ctx context.Context, _ mcp.CallToolRequest, args listSessionsArgs) (*service.SessionPage, error) {
	q := service.SessionQuery{ScopeID: args.ScopeID, Status: args.Status, Kind: args.Kind, Limit: args.Limit, Offset: args.Offset}
	var err error
	if q.Since, err = parseTime("since", args.Since); err != nil {
		return nil, err
	}
	if q.Until, err = parseTime("until", args.Until); err != nil {
		return nil, err
	}
	return a.cfg.Service.ListSessions(ctx, q)
}

func (a *api) getSession(ctx context.Context, _ mcp.CallToolRequest, args getSessionArgs) (*SessionDetail, error) {
	id, err := a.cfg.Service.ResolveSessionID(ctx, args.SessionID)
	if err != nil {
		return nil, err
	}
	ov, err := a.cfg.Service.Overview(ctx, id)
	if err != nil {
		return nil, err
	}
	// The summary is optional: older sessions may not have one.
	sum, _ := a.cfg.Service.Summary(ctx, id)
	return &SessionDetail{Overview: ov, Summary: sum}, nil
}
