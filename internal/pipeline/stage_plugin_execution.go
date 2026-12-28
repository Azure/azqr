// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"

	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/rs/zerolog/log"
)

// PluginExecutionStage executes internal plugin scanners.
type PluginExecutionStage struct {
	*BaseStage
}

// NewPluginExecutionStage creates the plugin execution stage.
func NewPluginExecutionStage() *PluginExecutionStage {
	return &PluginExecutionStage{
		BaseStage: NewBaseStage("Plugin Execution", false),
	}
}

// Skip reports whether the plugin execution stage is disabled for this scan.
func (s *PluginExecutionStage) Skip(sc *ScanContext) bool {
	return len(sc.Params.EnabledInternalPlugins) == 0
}

// Execute runs the plugin execution stage.
func (s *PluginExecutionStage) Execute(ctx context.Context, sc *ScanContext) error {
	pluginRegistry := plugins.GetRegistry()
	registeredPlugins := pluginRegistry.List()

	var internalPluginScanners []plugins.InternalPluginScanner
	for _, plugin := range registeredPlugins {
		if plugin.InternalScanner != nil {
			if enabled, ok := sc.Params.EnabledInternalPlugins[plugin.Metadata.Name]; ok && enabled {
				log.Info().
					Str("plugin", plugin.Metadata.Name).
					Str("version", plugin.Metadata.Version).
					Msg("Executing internal plugin")
				internalPluginScanners = append(internalPluginScanners, plugin.InternalScanner)
			}
		}
	}

	// Execute plugins and collect results
	results := []*renderers.PluginResult{}
	for _, pluginScanner := range internalPluginScanners {
		pluginName := pluginScanner.GetMetadata().Name
		scanCtx, collector := plugins.WithPartialCollector(ctx)
		sheets, err := pluginScanner.Scan(scanCtx, sc.Cred, sc.Subscriptions, sc.Params)
		reasons := collector.Reasons()
		if err != nil {
			log.Error().Err(err).Str("plugin", pluginName).Msg("Plugin scan failed")
			// Keep a marker so the failure is visible in the report, not only in logs.
			results = append(results, &renderers.PluginResult{
				PluginName:     pluginName,
				SheetName:      pluginName,
				Partial:        true,
				PartialReasons: append(reasons, "scan failed: "+err.Error()),
			})
			continue
		}
		if len(reasons) > 0 {
			log.Warn().Str("plugin", pluginName).Strs("reasons", reasons).Msg("Plugin results are partial")
		}
		for _, sheet := range sheets {
			results = append(results, &renderers.PluginResult{
				PluginName:     pluginName,
				SheetName:      sheet.SheetName,
				Description:    sheet.Description,
				Table:          sheet.Table,
				Partial:        len(reasons) > 0,
				PartialReasons: reasons,
			})
		}
		if len(sheets) == 0 && len(reasons) > 0 {
			results = append(results, &renderers.PluginResult{
				PluginName: pluginName, SheetName: pluginName, Partial: true, PartialReasons: reasons,
			})
		}
	}

	sc.ReportData.PluginResults = results

	log.Info().
		Int("plugins", len(internalPluginScanners)).
		Msg("Plugin execution completed")

	return nil
}
