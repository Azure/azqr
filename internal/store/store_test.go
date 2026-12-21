// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
)

func TestOpenAppliesMigrationsAndPragmas(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "azqr.db")

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	if s.Path() != dbPath {
		t.Errorf("Path() = %q, want %q", s.Path(), dbPath)
	}

	wantTables := []string{
		"sessions",
		"session_stage_runs",
		"resources",
		"recommendation_catalog",
		"recommendation_results",
		"advisor_results",
		"defender_results",
		"defender_recommendations",
		"azure_policy_results",
		"arc_sql_results",
		"cost_results",
		"plugin_executions",
		"plugin_result_rows",
	}
	for _, table := range wantTables {
		var name string
		err := s.db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&name)
		if err != nil {
			t.Errorf("table %q not found after migration: %v", table, err)
		}
	}

	var journalMode string
	if err := s.db.QueryRow(`PRAGMA journal_mode`).Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Errorf("journal_mode = %q, want %q", journalMode, "wal")
	}

	var foreignKeys int
	if err := s.db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}

	var busyTimeout int
	if err := s.db.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("query busy_timeout: %v", err)
	}
	if busyTimeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", busyTimeout)
	}
}

func TestOpenEmptyPathUsesDefault(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	s, err := Open("")
	if err != nil {
		t.Fatalf("Open(\"\") error = %v", err)
	}
	defer func() { _ = s.Close() }()

	wantPath, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath() error = %v", err)
	}
	if s.Path() != wantPath {
		t.Errorf("Path() = %q, want %q", s.Path(), wantPath)
	}
}

func TestOpenIsIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "azqr.db")

	s1, err := Open(dbPath)
	if err != nil {
		t.Fatalf("first Open() error = %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	s2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	defer func() { _ = s2.Close() }()
}

func TestReadsDoNotBlockOnOpenWriteTransaction(t *testing.T) {
	s := openTestStore(t)
	sess, err := s.CreateSession(context.Background(), SessionKindFull, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}

	tx, err := s.db.Begin()
	if err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`UPDATE sessions SET error_message = 'in flight' WHERE id = ?`, sess.ID); err != nil {
		t.Fatalf("tx update error = %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := s.GetSession(context.Background(), sess.ID)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("GetSession(context.Background()) during open write transaction error = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("read blocked behind the open write transaction")
	}
}

func TestMigrationUpgradesVersion1Database(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "azqr.db")
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	goose.SetBaseFS(migrationFiles)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect(string(goose.DialectSQLite3)); err != nil {
		t.Fatalf("SetDialect() error = %v", err)
	}
	if err := goose.UpTo(db, "migrations", 1); err != nil {
		t.Fatalf("goose.UpTo(1) error = %v", err)
	}
	summary := `{"resources":7,"impactedResources":5,"impactedByImpact":{"High":3,"Low":2}}`
	if _, err := db.Exec(`INSERT INTO sessions (id, kind, trigger, status, azqr_version, scan_params_json, started_at, summary_json)
		VALUES ('old', 'full', 'cli', 'completed', 'v1', '{}', '2025-01-01T00:00:00Z', ?)`, summary); err != nil {
		t.Fatalf("insert v1 session error = %v", err)
	}
	_ = db.Close()

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() on v1 database error = %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	page, err := s.ListSessionsPage(context.Background(), SessionListFilter{})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("ListSessionsPage(context.Background()) = %+v err = %v, want the surviving session", page, err)
	}
	counts := page.Items[0].Counts
	if counts == nil || counts.Resources != 7 || counts.ImpactedResources != 5 || counts.ImpactedHigh != 3 || counts.ImpactedLow != 2 {
		t.Errorf("backfilled counts = %+v, want 7/5 with High 3 Low 2", counts)
	}
	if page.Items[0].Session.HeartbeatAt != nil {
		t.Errorf("HeartbeatAt = %v, want nil for a pre-heartbeat session", page.Items[0].Session.HeartbeatAt)
	}
}
