// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "azqr.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestCreateSessionInsertsRunningRow(t *testing.T) {
	s := openTestStore(t)

	params := NewSessionParams(&models.ScanParams{
		Subscriptions: []string{"sub-1"},
		Mask:          true,
	})

	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, params, "v1.2.3")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	if sess.ID == "" {
		t.Fatal("CreateSession(context.Background()) returned empty ID")
	}
	if sess.Status != SessionStatusRunning {
		t.Errorf("Status = %q, want %q", sess.Status, SessionStatusRunning)
	}

	var status string
	if err := s.db.QueryRow(`SELECT status FROM sessions WHERE id = ?`, sess.ID).Scan(&status); err != nil {
		t.Fatalf("query inserted session: %v", err)
	}
	if status != string(SessionStatusRunning) {
		t.Errorf("stored status = %q, want %q", status, SessionStatusRunning)
	}
}

func TestCreateSessionName(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	named, err := s.CreateSession(ctx, SessionKindScan, SessionTriggerUI, SessionParams{Name: "Weekly prod"}, "v")
	if err != nil {
		t.Fatalf("CreateSession error = %v", err)
	}
	generated, err := s.CreateSession(ctx, SessionKindScan, SessionTriggerUI, SessionParams{}, "v")
	if err != nil {
		t.Fatalf("CreateSession error = %v", err)
	}
	for sess, want := range map[string]string{named.ID: "Weekly prod"} {
		got, err := s.GetSession(ctx, sess)
		if err != nil || got.Params.Name != want {
			t.Errorf("stored name = %q (err %v), want %q", got.Params.Name, err, want)
		}
	}
	got, err := s.GetSession(ctx, generated.ID)
	if err != nil {
		t.Fatalf("GetSession error = %v", err)
	}
	if !regexp.MustCompile(`^[a-z]+_[a-z]+$`).MatchString(got.Params.Name) {
		t.Errorf("generated name = %q, want adjective_noun", got.Params.Name)
	}
}

func TestCreateSessionNilParams(t *testing.T) {
	s := openTestStore(t)

	sess, err := s.CreateSession(context.Background(), SessionKindPlugin, SessionTriggerMCP, NewSessionParams(nil), "")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	if sess.Kind != SessionKindPlugin {
		t.Errorf("Kind = %q, want %q", sess.Kind, SessionKindPlugin)
	}
}

func TestFinalizeSessionSetsTerminalState(t *testing.T) {
	s := openTestStore(t)

	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "v1.0.0")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}

	time.Sleep(2 * time.Millisecond)

	if err := s.FinalizeSession(context.Background(), sess.ID, SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}

	var status string
	var finishedAt, errMsg *string
	var durationMs *int64
	err = s.db.QueryRow(
		`SELECT status, finished_at, duration_ms, error_message FROM sessions WHERE id = ?`,
		sess.ID,
	).Scan(&status, &finishedAt, &durationMs, &errMsg)
	if err != nil {
		t.Fatalf("query finalized session: %v", err)
	}
	if status != string(SessionStatusCompleted) {
		t.Errorf("status = %q, want %q", status, SessionStatusCompleted)
	}
	if finishedAt == nil {
		t.Error("finished_at is nil, want set")
	}
	if durationMs == nil || *durationMs < 0 {
		t.Errorf("duration_ms = %v, want non-negative", durationMs)
	}
	if errMsg != nil {
		t.Errorf("error_message = %q, want nil", *errMsg)
	}
}

func TestFinalizeSessionRecordsErrorMessage(t *testing.T) {
	s := openTestStore(t)

	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "v1.0.0")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}

	if err := s.FinalizeSession(context.Background(), sess.ID, SessionStatusFailed, "graph stage: boom"); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}

	var errMsg string
	if err := s.db.QueryRow(`SELECT error_message FROM sessions WHERE id = ?`, sess.ID).Scan(&errMsg); err != nil {
		t.Fatalf("query error_message: %v", err)
	}
	if errMsg != "graph stage: boom" {
		t.Errorf("error_message = %q, want %q", errMsg, "graph stage: boom")
	}
}

func TestFinalizeSessionUnknownID(t *testing.T) {
	s := openTestStore(t)

	err := s.FinalizeSession(context.Background(), "unknown-session", SessionStatusFailed, "")
	if err == nil {
		t.Fatal("FinalizeSession(context.Background()) error = nil, want not-found error")
	}
}

func TestSaveAndLoadSessionSummaryRoundTrips(t *testing.T) {
	s := openTestStore(t)

	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "v1.0.0")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}

	summary := &findings.Summary{
		Resources:            10,
		ImpactedResources:    4,
		RecommendationsFound: 2,
		ImpactedByImpact:     map[string]int{"High": 3, "Medium": 1},
		ImpactedByCategory:   map[string]int{"Security": 4},
		Recommendations: []findings.Recommendation{
			{ID: "rec-1", ImpactedResources: 3},
		},
	}
	if err := s.SaveSessionSummary(context.Background(), sess.ID, summary); err != nil {
		t.Fatalf("SaveSessionSummary(context.Background()) error = %v", err)
	}

	loaded, err := s.LoadSessionSummary(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("LoadSessionSummary(context.Background()) error = %v", err)
	}
	if loaded == nil {
		t.Fatal("LoadSessionSummary(context.Background()) = nil, want persisted summary")
	}
	if loaded.Resources != 10 || loaded.ImpactedResources != 4 || loaded.RecommendationsFound != 2 {
		t.Errorf("LoadSessionSummary(context.Background()) = %+v, want matching counts from saved summary", loaded)
	}
	if len(loaded.Recommendations) != 1 || loaded.Recommendations[0].ID != "rec-1" {
		t.Errorf("LoadSessionSummary(context.Background()).Recommendations = %+v, want one entry rec-1", loaded.Recommendations)
	}
}

func TestLoadSessionSummaryReturnsNilWhenNotPersisted(t *testing.T) {
	s := openTestStore(t)

	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "v1.0.0")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}

	loaded, err := s.LoadSessionSummary(context.Background(), sess.ID)
	if err != nil {
		t.Fatalf("LoadSessionSummary(context.Background()) error = %v, want nil (summary simply not available yet)", err)
	}
	if loaded != nil {
		t.Errorf("LoadSessionSummary(context.Background()) = %+v, want nil", loaded)
	}
}

func TestLoadSessionSummaryMissingSessionReturnsError(t *testing.T) {
	s := openTestStore(t)

	_, err := s.LoadSessionSummary(context.Background(), "does-not-exist")
	if err == nil {
		t.Fatal("LoadSessionSummary(context.Background()) error = nil, want not-found error")
	}
}

func TestDeriveStatus(t *testing.T) {
	cases := []struct {
		name           string
		pipelineErr    error
		stagesExecuted int
		want           SessionStatus
	}{
		{"no error", nil, 5, SessionStatusCompleted},
		{"error on first stage", errors.New("boom"), 1, SessionStatusFailed},
		{"error with nothing executed", errors.New("boom"), 0, SessionStatusFailed},
		{"error after earlier stages succeeded", errors.New("boom"), 3, SessionStatusPartial},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DeriveStatus(tc.pipelineErr, tc.stagesExecuted)
			if got != tc.want {
				t.Errorf("DeriveStatus(%v, %d) = %q, want %q", tc.pipelineErr, tc.stagesExecuted, got, tc.want)
			}
		})
	}
}

func TestNewSessionParamsCapturesScope(t *testing.T) {
	stages := models.NewStageConfigsWithDefaults()
	params := &models.ScanParams{
		Subscriptions:    []string{"sub-1", "sub-2"},
		ManagementGroups: []string{"mg-1"},
		ResourceGroups:   []string{"rg-1"},
		ScannerKeys:      []string{"vm"},
		OutputName:       "report",
		Mask:             true,
		Xlsx:             true,
		Stages:           stages,
	}

	sp := NewSessionParams(params)

	if len(sp.Subscriptions) != 2 {
		t.Errorf("Subscriptions = %v, want 2 entries", sp.Subscriptions)
	}
	if !sp.Mask || !sp.Xlsx {
		t.Errorf("Mask/Xlsx not captured: %+v", sp)
	}
	if len(sp.EnabledStages) == 0 {
		t.Error("EnabledStages is empty, want default-enabled stages")
	}
}

// TestScopeIDDeterministicRegardlessOfOrder confirms NFR-001: two SessionParams values with the
// same logical scope produce the same scope_id regardless of slice element order.
func TestScopeIDDeterministicRegardlessOfOrder(t *testing.T) {
	a := SessionParams{
		ManagementGroups: []string{"mg-1", "mg-2"},
		Subscriptions:    []string{"sub-1", "sub-2"},
		ResourceGroups:   []string{"rg-1", "rg-2"},
		ScannerKeys:      []string{"vm", "disk"},
		EnabledStages:    []string{"Resource Discovery", "Graph Scan"},
	}
	b := SessionParams{
		ManagementGroups: []string{"mg-2", "mg-1"},
		Subscriptions:    []string{"sub-2", "sub-1"},
		ResourceGroups:   []string{"rg-2", "rg-1"},
		ScannerKeys:      []string{"disk", "vm"},
		EnabledStages:    []string{"Graph Scan", "Resource Discovery"},
	}

	if ScopeID(a) != ScopeID(b) {
		t.Errorf("ScopeID(a) = %q, ScopeID(b) = %q, want equal regardless of slice order", ScopeID(a), ScopeID(b))
	}
	if ScopeID(a) == "" {
		t.Error("ScopeID(a) is empty, want a non-empty hash")
	}

	c := SessionParams{Subscriptions: []string{"sub-3"}}
	if ScopeID(a) == ScopeID(c) {
		t.Error("ScopeID(a) == ScopeID(c), want different hashes for different scopes")
	}
}

func setHeartbeat(t *testing.T, s *Store, id string, at time.Time) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE sessions SET heartbeat_at = ? WHERE id = ?`, at.UTC().Format(time.RFC3339Nano), id); err != nil {
		t.Fatalf("set heartbeat error = %v", err)
	}
}

func TestReapStaleSessionsOnlyTouchesStaleRunningSessions(t *testing.T) {
	s := openTestStore(t)
	mk := func() *Session {
		sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "test")
		if err != nil {
			t.Fatalf("CreateSession(context.Background()) error = %v", err)
		}
		return sess
	}
	fresh, stale, almost, finished := mk(), mk(), mk(), mk()
	setHeartbeat(t, s, stale.ID, time.Now().Add(-StaleSessionThreshold-time.Minute))
	setHeartbeat(t, s, almost.ID, time.Now().Add(-StaleSessionThreshold+time.Minute))
	setHeartbeat(t, s, finished.ID, time.Now().Add(-time.Hour))
	if err := s.FinalizeSession(context.Background(), finished.ID, SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}

	// A threshold below the minimum is raised, so a one-second threshold must not reap "almost".
	n, err := s.ReapStaleSessions(context.Background(), time.Second)
	if err != nil || n != 1 {
		t.Fatalf("ReapStaleSessions(context.Background()) = %d, %v, want 1 reaped", n, err)
	}
	want := map[string]SessionStatus{
		fresh.ID: SessionStatusRunning, almost.ID: SessionStatusRunning,
		stale.ID: SessionStatusFailed, finished.ID: SessionStatusCompleted,
	}
	for id, status := range want {
		got, err := s.GetSession(context.Background(), id)
		if err != nil || got.Status != status {
			t.Errorf("session %s status = %v (err %v), want %s", id, got, err, status)
		}
	}

	// FinalizeSession wins over a reaper mark.
	if err := s.FinalizeSession(context.Background(), stale.ID, SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession(context.Background(), stale) error = %v", err)
	}
	if got, _ := s.GetSession(context.Background(), stale.ID); got.Status != SessionStatusCompleted {
		t.Errorf("status after late finalize = %s, want completed", got.Status)
	}
}

func TestRecorderAndHeartbeatRefreshRunningSessionsOnly(t *testing.T) {
	s := openTestStore(t)
	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	old := time.Now().Add(-time.Hour)
	setHeartbeat(t, s, sess.ID, old)

	NewRecorder(s, sess.ID, "test").StageCompleted(context.Background(), &pipeline.ScanContext{}, "Initialization", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	got, _ := s.GetSession(context.Background(), sess.ID)
	if got.HeartbeatAt == nil || !got.HeartbeatAt.After(old.Add(time.Minute)) {
		t.Fatalf("HeartbeatAt after stage = %v, want refreshed", got.HeartbeatAt)
	}

	if err := s.FinalizeSession(context.Background(), sess.ID, SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}
	setHeartbeat(t, s, sess.ID, old)
	if err := s.Heartbeat(context.Background(), sess.ID); err != nil {
		t.Fatalf("Heartbeat(context.Background()) error = %v", err)
	}
	got, _ = s.GetSession(context.Background(), sess.ID)
	if got.HeartbeatAt.After(old.Add(time.Minute)) {
		t.Errorf("Heartbeat(context.Background()) modified a finished session: %v", got.HeartbeatAt)
	}
}
