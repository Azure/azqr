// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/plugins"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/store"
)

func seedPluginData(t *testing.T, st *store.Store) string {
	t.Helper()
	sess, err := st.CreateSession(context.Background(), store.SessionKindPlugin, store.SessionTriggerCLI, store.NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	rd := &renderers.ReportData{PluginResults: []*renderers.PluginResult{
		{PluginName: "demo", SheetName: "Findings", Table: [][]string{
			{"Zeta", "Alpha", "Resource"},
			{"z1", "a1", testResource},
		}},
		{PluginName: "broken", SheetName: "broken", Partial: true, PartialReasons: []string{"scan failed: " + testResource}},
	}}
	store.NewRecorder(st, sess.ID, "test").StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd},
		"Plugin Execution", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	return sess.ID
}

func TestSessionPluginsAndTable(t *testing.T) {
	st, _ := openStore(t)
	id := seedPluginData(t, st)
	svc := New(st, Options{})

	runs, err := svc.ListSessionPlugins(context.Background(), id)
	if err != nil || len(runs.Items) != 2 {
		t.Fatalf("ListSessionPlugins() = %+v, %v", runs, err)
	}
	broken, demo := runs.Items[0], runs.Items[1]
	if !broken.Partial || len(broken.PartialReasons) != 1 || strings.Contains(broken.PartialReasons[0], testSub) {
		t.Errorf("partial run not reported or not masked: %+v", broken)
	}
	if demo.Partial || demo.PartialReasons == nil || len(demo.Sheets) != 1 || demo.Sheets[0].Rows != 1 {
		t.Errorf("demo run = %+v", demo)
	}

	tbl, err := svc.PluginTable(context.Background(), id, "demo", "Findings")
	if err != nil || len(tbl.Rows) != 1 {
		t.Fatalf("PluginTable() = %+v, %v", tbl, err)
	}
	if !slices.Equal(tbl.Columns, []string{"Alpha", "Resource", "Zeta"}) {
		t.Errorf("columns = %v, want sorted when the plugin is not registered", tbl.Columns)
	}
	if strings.Contains(strings.Join(tbl.Rows[0], ","), testSub) {
		t.Errorf("table row not masked: %v", tbl.Rows[0])
	}
	if !slices.Equal(tbl.Filters, []string{"", "", ""}) {
		t.Errorf("filters = %v, want one empty entry per column when the plugin declares none", tbl.Filters)
	}

	if _, err := svc.PluginTable(context.Background(), id, "missing", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("PluginTable() unknown plugin error = %v, want ErrNotFound", err)
	}
	if _, err := svc.ListSessionPlugins(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ListSessionPlugins() unknown session error = %v, want ErrNotFound", err)
	}
	ov, err := svc.Overview(context.Background(), id)
	if err != nil || ov.SourceCounts.Plugins != 2 {
		t.Errorf("Overview().SourceCounts.Plugins = %+v, %v; want one row plus one partial run", ov, err)
	}
}

func TestOrderedColumnsFollowPluginMetadata(t *testing.T) {
	name := "ordered-columns-test"
	if err := plugins.GetRegistry().Register(&plugins.Plugin{Metadata: plugins.PluginMetadata{
		Name: name, ColumnMetadata: []plugins.ColumnMetadata{{Name: "Zeta"}, {Name: "Alpha"}},
	}}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	headers := []string{"Alpha", "Extra", "Zeta"}
	var got []string
	for _, i := range orderedColumns(name, headers) {
		got = append(got, headers[i])
	}
	if !slices.Equal(got, []string{"Zeta", "Alpha", "Extra"}) {
		t.Errorf("orderedColumns() = %v", got)
	}
}

func TestPluginTableReportsDeclaredFilters(t *testing.T) {
	st, _ := openStore(t)
	sess, err := st.CreateSession(context.Background(), store.SessionKindPlugin, store.SessionTriggerCLI, store.NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	id := sess.ID
	rd := &renderers.ReportData{PluginResults: []*renderers.PluginResult{
		{PluginName: "filters-test", SheetName: "Findings", Table: [][]string{{"Zeta", "Alpha", "Resource"}, {"z1", "a1", "r1"}}},
	}}
	store.NewRecorder(st, id, "test").StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: rd},
		"Plugin Execution", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	if err := plugins.GetRegistry().Register(&plugins.Plugin{Metadata: plugins.PluginMetadata{
		Name: "filters-test", ColumnMetadata: []plugins.ColumnMetadata{
			{Name: "Zeta", FilterType: plugins.FilterTypeDropdown},
			{Name: "Alpha", FilterType: plugins.FilterTypeNone},
		},
	}}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	tbl, err := New(st, Options{}).PluginTable(context.Background(), id, "filters-test", "Findings")
	if err != nil {
		t.Fatalf("PluginTable() error = %v", err)
	}
	if !slices.Equal(tbl.Columns, []string{"Zeta", "Alpha", "Resource"}) || !slices.Equal(tbl.Filters, []string{"dropdown", "none", ""}) {
		t.Errorf("columns = %v, filters = %v", tbl.Columns, tbl.Filters)
	}
}
