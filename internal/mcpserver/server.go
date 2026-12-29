// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package mcpserver exposes azqr through the Model Context Protocol. It is a thin adapter over
// service.Service (stored results) and service.Jobs (scans), so masking, errors, filtering and
// cancellation behave as they do in the web UI.
package mcpserver

import (
	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/server"
)

// Config holds the dependencies and switches of the MCP server.
type Config struct {
	Service service.Service
	Jobs    service.Jobs
	Version string
	// Unmask reports that the service returns unmasked subscription IDs. Exports follow it.
	Unmask bool
	// AllowDestructive registers azqr_delete_session.
	AllowDestructive bool
	// AllowExport registers azqr_export_session. It writes files on the machine running the server.
	AllowExport bool
}

const instructions = `Azure Quick Review (azqr) scans Azure resources and stores the results as sessions.
Workflow: azqr_list_scopes (when subscription IDs are unknown), azqr_start_scan, azqr_get_scan (use waitSeconds), then azqr_get_session and azqr_query_session.
Existing results: azqr_list_sessions, azqr_query_session, azqr_compare_sessions.
Only one scan runs at a time; scans stop between stages when cancelled.
Subscription IDs are masked unless the server was started with --unmask.`

// api carries the dependencies shared by tool handlers.
type api struct {
	srv *server.MCPServer
	cfg Config
}

// New builds the MCP server with its tools, resources and prompts.
func New(cfg Config) *server.MCPServer {
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	s := server.NewMCPServer(
		"Azure Quick Review",
		cfg.Version,
		server.WithInstructions(instructions),
		server.WithToolCapabilities(false),
		server.WithResourceCapabilities(false, false),
		server.WithPromptCapabilities(false),
		server.WithElicitation(),
		server.WithRecovery(),
	)
	a := &api{srv: s, cfg: cfg}
	a.registerSessionTools()
	a.registerFindingTools()
	a.registerPluginTools()
	a.registerReferenceTools()
	a.registerScanTools()
	a.registerExportTool()
	a.registerDeleteTool()
	a.registerResources()
	registerPrompts(s)
	return s
}

// ServeStdio serves the server over stdin and stdout. Nothing else may write to stdout.
func ServeStdio(s *server.MCPServer) error {
	return server.ServeStdio(s)
}
