// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

// PluginOption is a stage option a plugin accepts, passed as the stage parameter plugin.<key>=<value>.
type PluginOption struct {
	Key         string `json:"key"`
	Description string `json:"description"`
}

// PluginInfo describes a plugin that can be enabled for a scan.
type PluginInfo struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Version     string         `json:"version,omitempty"`
	Type        string         `json:"type"`
	Options     []PluginOption `json:"options"`
}

// PluginList is the set of available plugins.
type PluginList struct {
	Items []PluginInfo `json:"items"`
}

// PluginSheetInfo is one result sheet of a plugin with its row count.
type PluginSheetInfo struct {
	Name string `json:"name"`
	Rows int    `json:"rows"`
}

// PluginRun is the outcome of one plugin in a session. A partial run holds usable results
// that are incomplete; PartialReasons says why.
type PluginRun struct {
	Name           string            `json:"name"`
	Description    string            `json:"description,omitempty"`
	Partial        bool              `json:"partial"`
	PartialReasons []string          `json:"partialReasons"`
	Sheets         []PluginSheetInfo `json:"sheets"`
}

// PluginRunList is the plugins that ran in a session.
type PluginRunList struct {
	Items []PluginRun `json:"items"`
}

// PluginTable is one plugin result sheet as a generic table. Every row has one cell per column.
type PluginTable struct {
	Plugin  string   `json:"plugin"`
	Sheet   string   `json:"sheet"`
	Columns []string `json:"columns"`
	// Filters has one entry per column: "dropdown", "search" or "none" as declared by the plugin,
	// or "" when the plugin declares nothing for the column.
	Filters []string   `json:"filters"`
	Rows    [][]string `json:"rows"`
}
