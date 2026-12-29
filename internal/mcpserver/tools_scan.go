// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/mcp"
)

// maxWaitSeconds bounds how long azqr_get_scan may block, so a call stays well under typical
// client and proxy timeouts.
const maxWaitSeconds = 60

type listScopesArgs struct{}

type startScanArgs struct {
	Subscriptions    []string `json:"subscriptions,omitempty" jsonschema:"Subscription ids to scan, exactly as returned by azqr_list_scopes; empty means every accessible subscription"`
	ManagementGroups []string `json:"managementGroups,omitempty" jsonschema:"Management group ids to scan; cannot be combined with subscriptions or resourceGroups"`
	ResourceGroups   []string `json:"resourceGroups,omitempty" jsonschema:"Resource group names; requires exactly one subscription"`
	Services         []string `json:"services,omitempty" jsonschema:"Service abbreviations to scan (see azqr_list_services); empty scans every supported service"`
	Stages           []string `json:"stages,omitempty" jsonschema:"Stages to enable by name, or disable with a - prefix. Examples: -diagnostics, -defender, cost, policy, arc, defender-recommendations"`
	StageParams      []string `json:"stageParams,omitempty" jsonschema:"Stage options in the form stage.key=value"`
	FiltersFile      string   `json:"filtersFile,omitempty" jsonschema:"Path of a filters YAML file on the machine running azqr"`
}

type runPluginArgs struct {
	Plugin         string            `json:"plugin" jsonschema:"Plugin to run; see the tool description for the available plugins"`
	Options        map[string]string `json:"options,omitempty" jsonschema:"Plugin options as key and value, for example target-regions=eastus,westeurope for region-selection"`
	Subscriptions  []string          `json:"subscriptions,omitempty" jsonschema:"Subscription ids, exactly as returned by azqr_list_scopes; empty means every accessible subscription"`
	ResourceGroups []string          `json:"resourceGroups,omitempty" jsonschema:"Resource group names; requires exactly one subscription"`
}

type getScanArgs struct {
	JobID       string `json:"jobId,omitempty" jsonschema:"Scan job id returned by azqr_start_scan; empty means the most recent scan"`
	WaitSeconds int    `json:"waitSeconds,omitempty" jsonschema:"Block up to this many seconds (maximum 60) or until the scan finishes; 0 returns immediately"`
}

type cancelScanArgs struct {
	JobID string `json:"jobId" jsonschema:"Scan job id returned by azqr_start_scan"`
}

func (a *api) registerScanTools() {
	addTool(a.srv, "azqr_list_scopes",
		`List the subscriptions and management groups the current Azure credential can access. Optional: azqr_start_scan and azqr_run_plugin scan every accessible subscription when subscriptions is omitted. Call this only to narrow a scan to specific subscriptions or management groups; they accept only the ids returned here. Subscription ids are masked unless the server was started with --unmask.`,
		toolAnnotations("List scan scopes", true, false, true, true), a.listScopes)
	addTool(a.srv, "azqr_start_scan",
		`Start an azqr scan in the background (all accessible subscriptions unless subscriptions is given) and return its job id and session id at once. Poll with azqr_get_scan (waitSeconds) until the status is completed, partial, failed or cancelled, then read results with azqr_get_session and azqr_query_session. Only one scan runs at a time. The scan reads Azure but changes nothing; results are stored, no report files are written.`,
		toolAnnotations("Start a scan", false, false, false, true), a.startScan)
	addTool(a.srv, "azqr_run_plugin",
		a.pluginDescription(),
		toolAnnotations("Run a plugin", false, false, false, true), a.runPlugin)
	addTool(a.srv, "azqr_get_scan",
		`Get the state of a scan: status, session id, per-stage progress and error. Use waitSeconds to wait for it to finish; progress notifications are sent when the client supplies a progress token. Cancelling this call stops the wait, not the scan.`,
		toolAnnotations("Get scan status", true, false, true, false), a.getScan)
	addTool(a.srv, "azqr_cancel_scan",
		`Ask a running scan to stop. It takes effect before the next pipeline stage starts, so the current stage still finishes. The session ends as cancelled and keeps the stages that already completed.`,
		toolAnnotations("Cancel a scan", false, false, true, false), a.cancelScan)
}

func (a *api) listScopes(ctx context.Context, _ mcp.CallToolRequest, _ listScopesArgs) (*service.ScopeList, error) {
	return a.cfg.Jobs.ListScopes(ctx)
}

func (a *api) startScan(_ context.Context, _ mcp.CallToolRequest, args startScanArgs) (*service.ScanJob, error) {
	return a.cfg.Jobs.StartScan(service.ScanRequest{
		ManagementGroups: args.ManagementGroups,
		Subscriptions:    args.Subscriptions,
		ResourceGroups:   args.ResourceGroups,
		Services:         args.Services,
		Stages:           args.Stages,
		StageParams:      args.StageParams,
		FiltersFile:      args.FiltersFile,
	})
}

func (a *api) pluginDescription() string {
	var b strings.Builder
	b.WriteString("Start a plugin-only scan in the background and return its job id at once; follow it with azqr_get_scan like azqr_start_scan. Plugins:\n")
	for _, p := range plugins.GetRegistry().List() {
		fmt.Fprintf(&b, "- %s: %s\n", p.Metadata.Name, p.Metadata.Description)
	}
	b.WriteString("region-selection needs options target-regions (comma-separated regions).")
	return b.String()
}

func (a *api) runPlugin(_ context.Context, _ mcp.CallToolRequest, args runPluginArgs) (*service.ScanJob, error) {
	if _, ok := plugins.GetRegistry().Get(args.Plugin); !ok {
		return nil, invalidf("plugin %q is not available; use one of %s", args.Plugin, strings.Join(pluginNames(), ", "))
	}
	keys := make([]string, 0, len(args.Options))
	for k := range args.Options {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	params := make([]string, 0, len(keys))
	for _, k := range keys {
		params = append(params, fmt.Sprintf("plugin.%s=%s", k, args.Options[k]))
	}
	return a.cfg.Jobs.StartScan(service.ScanRequest{
		Subscriptions:  args.Subscriptions,
		ResourceGroups: args.ResourceGroups,
		Plugins:        []string{args.Plugin},
		StageParams:    params,
		PluginOnly:     true,
	})
}

func pluginNames() []string {
	var names []string
	for _, p := range plugins.GetRegistry().List() {
		names = append(names, p.Metadata.Name)
	}
	return names
}

func (a *api) getScan(ctx context.Context, req mcp.CallToolRequest, args getScanArgs) (*service.ScanJob, error) {
	id := args.JobID
	if id == "" {
		scans := a.cfg.Jobs.ListScans()
		if len(scans) == 0 {
			return nil, notFoundf("no scan has run in this server process; start one with azqr_start_scan")
		}
		id = scans[0].ID
	}
	if wait := min(max(args.WaitSeconds, 0), maxWaitSeconds); wait > 0 {
		a.waitForScan(ctx, req, id, time.Duration(wait)*time.Second)
	}
	return a.cfg.Jobs.GetScan(id)
}

// waitForScan blocks until the job finishes, the timeout elapses or ctx ends, and reports stage
// changes as progress notifications. The caller rereads the job, so dropped events do no harm.
func (a *api) waitForScan(ctx context.Context, req mcp.CallToolRequest, id string, timeout time.Duration) {
	events, cancel, err := a.cfg.Jobs.SubscribeScan(id)
	if err != nil {
		return
	}
	defer cancel()
	var token mcp.ProgressToken
	if req.Params.Meta != nil {
		token = req.Params.Meta.ProgressToken
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			if token != nil {
				_ = a.srv.SendProgressNotificationToClient(ctx, mcp.ProgressNotification{
					Notification: mcp.Notification{Method: "notifications/progress"},
					Params: mcp.ProgressNotificationParams{
						ProgressToken: token, Progress: float64(ev.Seq), Message: progressMessage(ev),
					},
				})
			}
		case <-timer.C:
			return
		case <-ctx.Done():
			return
		}
	}
}

func progressMessage(ev service.JobEvent) string {
	if n := len(ev.Job.Stages); n > 0 {
		s := ev.Job.Stages[n-1]
		return fmt.Sprintf("stage %s (%d/%d): %s", s.Stage, s.Position, s.Total, s.Status)
	}
	return fmt.Sprintf("scan %s", ev.Job.Status)
}

func (a *api) cancelScan(_ context.Context, _ mcp.CallToolRequest, args cancelScanArgs) (*service.ScanJob, error) {
	if args.JobID == "" {
		return nil, invalidf("jobId is required; it is returned by azqr_start_scan")
	}
	if err := a.cfg.Jobs.CancelScan(args.JobID); err != nil {
		return nil, err
	}
	return a.cfg.Jobs.GetScan(args.JobID)
}
