// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"slices"
	"strings"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/renderers"
)

func (s *impl) ListPlugins(context.Context) (*PluginList, error) {
	stageOptions := models.PluginStageOptions()
	out := &PluginList{Items: []PluginInfo{}}
	for _, p := range plugins.GetRegistry().List() {
		if p.InternalScanner == nil {
			continue // only internal plugins run from a scan
		}
		info := PluginInfo{
			Name: p.Metadata.Name, Description: p.Metadata.Description, Version: p.Metadata.Version,
			Type: "internal", Options: []PluginOption{},
		}
		if p.Command != nil {
			for key, spec := range stageOptions {
				if p.Command.Flags().Lookup(key) != nil {
					info.Options = append(info.Options, PluginOption{Key: key, Description: pluginOptionDescription(p, key, spec)})
				}
			}
			slices.SortFunc(info.Options, func(a, b PluginOption) int { return strings.Compare(a.Key, b.Key) })
		}
		out.Items = append(out.Items, info)
	}
	slices.SortFunc(out.Items, func(a, b PluginInfo) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// pluginOptionDescription prefers the plugin's own flag help over the generic stage option text.
func pluginOptionDescription(p *plugins.Plugin, key string, spec models.OptionSpec) string {
	if f := p.Command.Flags().Lookup(key); f != nil && f.Usage != "" {
		return f.Usage
	}
	return spec.Description
}

func (s *impl) ListSessionPlugins(ctx context.Context, id string) (*PluginRunList, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	execs, err := st.LoadPluginExecutions(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	out := &PluginRunList{Items: make([]PluginRun, 0, len(execs))}
	for _, e := range execs {
		run := PluginRun{Name: e.Name, Partial: e.Partial, PartialReasons: make([]string, 0, len(e.PartialReasons)),
			Sheets: make([]PluginSheetInfo, 0, len(e.Sheets))}
		if p, ok := plugins.GetRegistry().Get(e.Name); ok {
			run.Description = p.Metadata.Description
		}
		for _, r := range e.PartialReasons {
			run.PartialReasons = append(run.PartialReasons, s.mask.embedded(r))
		}
		for _, sh := range e.Sheets {
			run.Sheets = append(run.Sheets, PluginSheetInfo{Name: sh.Name, Rows: sh.Rows})
		}
		out.Items = append(out.Items, run)
	}
	return out, nil
}

func (s *impl) PluginTable(ctx context.Context, id, plugin, sheet string) (*PluginTable, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	table, err := st.LoadPluginSheet(ctx, id, plugin, sheet)
	if err != nil {
		return nil, translate(err)
	}
	headers := []string{}
	if len(table) > 0 {
		headers = table[0]
	}
	order := orderedColumns(plugin, headers)
	out := &PluginTable{Plugin: plugin, Sheet: sheet, Columns: make([]string, len(order)), Filters: make([]string, len(order)), Rows: make([][]string, 0, max(len(table)-1, 0))}
	declared := map[string]string{}
	if p, ok := plugins.GetRegistry().Get(plugin); ok {
		for _, col := range p.Metadata.ColumnMetadata {
			declared[col.Name] = string(col.FilterType)
		}
	}
	for i, c := range order {
		out.Columns[i] = headers[c]
		out.Filters[i] = declared[headers[c]]
	}
	for _, row := range table[min(1, len(table)):] {
		cells := make([]string, len(order))
		for i, c := range order {
			cells[i] = row[c]
			if s.mask.on {
				cells[i] = renderers.MaskPluginCell(headers[c], cells[i])
			}
		}
		out.Rows = append(out.Rows, cells)
	}
	return out, nil
}

// orderedColumns returns header indexes in the plugin's declared column order. The store
// keeps rows as unordered documents, so columns the plugin does not declare follow, sorted.
func orderedColumns(plugin string, headers []string) []int {
	order := make([]int, 0, len(headers))
	used := make([]bool, len(headers))
	if p, ok := plugins.GetRegistry().Get(plugin); ok {
		for _, col := range p.Metadata.ColumnMetadata {
			if i := slices.Index(headers, col.Name); i >= 0 && !used[i] {
				order = append(order, i)
				used[i] = true
			}
		}
	}
	rest := make([]int, 0, len(headers)-len(order))
	for i := range headers {
		if !used[i] {
			rest = append(rest, i)
		}
	}
	slices.SortFunc(rest, func(a, b int) int { return strings.Compare(headers[a], headers[b]) })
	return append(order, rest...)
}
