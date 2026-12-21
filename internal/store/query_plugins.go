// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// PluginSheet is one result sheet of a plugin execution with its row count.
type PluginSheet struct {
	Name string
	Rows int
}

// PluginExecution is the recorded outcome of one plugin in a session.
type PluginExecution struct {
	Name           string
	Partial        bool
	PartialReasons []string
	Sheets         []PluginSheet
}

// LoadPluginExecutions lists the plugins that ran in a session with their sheets, ordered by
// plugin name. The session must exist.
func (s *Store) LoadPluginExecutions(ctx context.Context, sessionID string) ([]PluginExecution, error) {
	if _, err := s.GetSession(ctx, sessionID); err != nil {
		return nil, err
	}
	rows, err := s.rdb.QueryContext(ctx, s.rebind(
		`SELECT plugin_name, status, error_message FROM plugin_executions WHERE session_id = ? ORDER BY plugin_name`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("load plugin executions for session %q: %w", sessionID, err)
	}
	execs := []PluginExecution{}
	for rows.Next() {
		var name, status string
		var errMsg sql.NullString
		if err := rows.Scan(&name, &status, &errMsg); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan plugin execution: %w", err)
		}
		e := PluginExecution{Name: name, Partial: status == "partial", Sheets: []PluginSheet{}, PartialReasons: []string{}}
		if e.Partial && errMsg.String != "" {
			e.PartialReasons = strings.Split(errMsg.String, "\n")
		}
		execs = append(execs, e)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("load plugin executions for session %q: %w", sessionID, err)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	sheetRows, err := s.rdb.QueryContext(ctx, s.rebind(
		`SELECT plugin_name, sheet_name, COUNT(*) FROM plugin_result_rows WHERE session_id = ?
		 GROUP BY plugin_name, sheet_name ORDER BY plugin_name, sheet_name`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("load plugin sheets for session %q: %w", sessionID, err)
	}
	defer func() { _ = sheetRows.Close() }()
	index := make(map[string]int, len(execs))
	for i, e := range execs {
		index[e.Name] = i
	}
	for sheetRows.Next() {
		var plugin string
		var sh PluginSheet
		if err := sheetRows.Scan(&plugin, &sh.Name, &sh.Rows); err != nil {
			return nil, fmt.Errorf("scan plugin sheet: %w", err)
		}
		if i, ok := index[plugin]; ok {
			execs[i].Sheets = append(execs[i].Sheets, sh)
		}
	}
	if err := sheetRows.Err(); err != nil {
		return nil, fmt.Errorf("load plugin sheets for session %q: %w", sessionID, err)
	}
	return execs, nil
}

// LoadPluginSheet returns one plugin sheet as a table whose first row holds the headers.
// ErrNotFound is returned when the session has no such sheet.
func (s *Store) LoadPluginSheet(ctx context.Context, sessionID, plugin, sheet string) ([][]string, error) {
	table, err := s.loadPluginSheetTable(ctx, sessionID, plugin, sheet)
	if err != nil {
		return nil, err
	}
	if len(table) <= 1 {
		var n int
		if err := s.rdb.QueryRowContext(ctx, s.rebind(
			`SELECT COUNT(*) FROM plugin_executions WHERE session_id = ? AND plugin_name = ?`), sessionID, plugin).Scan(&n); err != nil {
			return nil, fmt.Errorf("check plugin execution %q: %w", plugin, err)
		}
		if n == 0 {
			return nil, fmt.Errorf("plugin %q in session %q: %w", plugin, sessionID, ErrNotFound)
		}
	}
	return table, nil
}
