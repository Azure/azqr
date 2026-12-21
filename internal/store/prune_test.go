// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"testing"
	"time"
)

func createAgedSession(t *testing.T, s *Store, status SessionStatus, startedAt time.Time) *Session {
	t.Helper()
	sess, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession(context.Background()) error = %v", err)
	}
	if _, err := s.db.Exec(`UPDATE sessions SET started_at = ? WHERE id = ?`, startedAt.Format(time.RFC3339Nano), sess.ID); err != nil {
		t.Fatalf("backdate session %q: %v", sess.ID, err)
	}
	if err := s.FinalizeSession(context.Background(), sess.ID, status, ""); err != nil {
		t.Fatalf("FinalizeSession(context.Background()) error = %v", err)
	}
	sess.StartedAt = startedAt
	return sess
}

func TestPruneSessionsRejectsZeroPolicy(t *testing.T) {
	s := openTestStore(t)
	if _, err := s.PruneSessions(context.Background(), PrunePolicy{}); err == nil {
		t.Error("PruneSessions(context.Background(), zero policy) error = nil, want error (both guards disabled)")
	}
}

func TestPruneSessionsByMaxAge(t *testing.T) {
	s := openTestStore(t)
	now := time.Now().UTC()

	old := createAgedSession(t, s, SessionStatusCompleted, now.Add(-200*24*time.Hour))
	recent := createAgedSession(t, s, SessionStatusCompleted, now.Add(-1*time.Hour))

	result, err := s.PruneSessions(context.Background(), PrunePolicy{MaxAge: 180 * 24 * time.Hour})
	if err != nil {
		t.Fatalf("PruneSessions(context.Background()) error = %v", err)
	}
	if len(result.Removed) != 1 || result.Removed[0].ID != old.ID {
		t.Fatalf("Removed = %+v, want only %s", result.Removed, old.ID)
	}
	if result.DryRun {
		t.Error("result.DryRun = true, want false")
	}

	if _, err := s.GetSession(context.Background(), old.ID); err == nil {
		t.Error("GetSession(context.Background(), old) error = nil, want not-found after prune")
	}
	if _, err := s.GetSession(context.Background(), recent.ID); err != nil {
		t.Errorf("GetSession(context.Background(), recent) error = %v, want nil (recent session must survive)", err)
	}
}

func TestPruneSessionsByMaxCount(t *testing.T) {
	s := openTestStore(t)
	now := time.Now().UTC()

	oldest := createAgedSession(t, s, SessionStatusCompleted, now.Add(-3*time.Hour))
	middle := createAgedSession(t, s, SessionStatusCompleted, now.Add(-2*time.Hour))
	newest := createAgedSession(t, s, SessionStatusCompleted, now.Add(-1*time.Hour))

	result, err := s.PruneSessions(context.Background(), PrunePolicy{MaxCount: 2})
	if err != nil {
		t.Fatalf("PruneSessions(context.Background()) error = %v", err)
	}
	if len(result.Removed) != 1 || result.Removed[0].ID != oldest.ID {
		t.Fatalf("Removed = %+v, want only %s", result.Removed, oldest.ID)
	}

	if _, err := s.GetSession(context.Background(), oldest.ID); err == nil {
		t.Error("GetSession(context.Background(), oldest) error = nil, want not-found after prune")
	}
	if _, err := s.GetSession(context.Background(), middle.ID); err != nil {
		t.Errorf("GetSession(context.Background(), middle) error = %v, want nil", err)
	}
	if _, err := s.GetSession(context.Background(), newest.ID); err != nil {
		t.Errorf("GetSession(context.Background(), newest) error = %v, want nil", err)
	}
}

func TestPruneSessionsDryRunDeletesNothing(t *testing.T) {
	s := openTestStore(t)
	now := time.Now().UTC()

	old := createAgedSession(t, s, SessionStatusCompleted, now.Add(-200*24*time.Hour))

	result, err := s.PruneSessions(context.Background(), PrunePolicy{MaxAge: 180 * 24 * time.Hour, DryRun: true})
	if err != nil {
		t.Fatalf("PruneSessions(context.Background()) error = %v", err)
	}
	if !result.DryRun {
		t.Error("result.DryRun = false, want true")
	}
	if len(result.Removed) != 1 || result.Removed[0].ID != old.ID {
		t.Fatalf("Removed = %+v, want only %s (dry run must still report candidates)", result.Removed, old.ID)
	}

	if _, err := s.GetSession(context.Background(), old.ID); err != nil {
		t.Errorf("GetSession(context.Background(), old) error = %v, want nil (dry run must not delete)", err)
	}
}

func TestPruneSessionsNoMatchesReturnsEmptyResult(t *testing.T) {
	s := openTestStore(t)
	createAgedSession(t, s, SessionStatusCompleted, time.Now().UTC())

	result, err := s.PruneSessions(context.Background(), PrunePolicy{MaxAge: 180 * 24 * time.Hour})
	if err != nil {
		t.Fatalf("PruneSessions(context.Background()) error = %v", err)
	}
	if len(result.Removed) != 0 {
		t.Errorf("Removed = %+v, want empty (session is recent)", result.Removed)
	}
}

func TestPruneSessionsCallsBeforeDeleteForEachRemovedSession(t *testing.T) {
	s := openTestStore(t)
	now := time.Now().UTC()

	old1 := createAgedSession(t, s, SessionStatusCompleted, now.Add(-200*24*time.Hour))
	old2 := createAgedSession(t, s, SessionStatusCompleted, now.Add(-190*24*time.Hour))

	var exported []string
	result, err := s.PruneSessions(context.Background(), PrunePolicy{
		MaxAge: 180 * 24 * time.Hour,
		BeforeDelete: func(sess *Session) error {
			exported = append(exported, sess.ID)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("PruneSessions(context.Background()) error = %v", err)
	}
	if len(result.Removed) != 2 {
		t.Fatalf("Removed = %+v, want 2 sessions", result.Removed)
	}
	if len(exported) != 2 || exported[0] != old1.ID || exported[1] != old2.ID {
		t.Errorf("exported = %v, want [%s, %s] in oldest-first order", exported, old1.ID, old2.ID)
	}

	if _, err := s.GetSession(context.Background(), old1.ID); err == nil {
		t.Error("GetSession(context.Background(), old1) error = nil, want not-found after prune")
	}
	if _, err := s.GetSession(context.Background(), old2.ID); err == nil {
		t.Error("GetSession(context.Background(), old2) error = nil, want not-found after prune")
	}
}

func TestPruneSessionsBeforeDeleteErrorAbortsAndPreservesSession(t *testing.T) {
	s := openTestStore(t)
	now := time.Now().UTC()

	old := createAgedSession(t, s, SessionStatusCompleted, now.Add(-200*24*time.Hour))

	_, err := s.PruneSessions(context.Background(), PrunePolicy{
		MaxAge:       180 * 24 * time.Hour,
		BeforeDelete: func(_ *Session) error { return errFake },
	})
	if err == nil {
		t.Fatal("PruneSessions(context.Background()) error = nil, want error from BeforeDelete failure")
	}

	if _, err := s.GetSession(context.Background(), old.ID); err != nil {
		t.Errorf("GetSession(context.Background(), old) error = %v, want nil (a failed export must not delete the session)", err)
	}
}

func TestPruneSessionsDryRunNeverCallsBeforeDelete(t *testing.T) {
	s := openTestStore(t)
	now := time.Now().UTC()

	createAgedSession(t, s, SessionStatusCompleted, now.Add(-200*24*time.Hour))

	called := false
	_, err := s.PruneSessions(context.Background(), PrunePolicy{
		MaxAge:       180 * 24 * time.Hour,
		DryRun:       true,
		BeforeDelete: func(_ *Session) error { called = true; return nil },
	})
	if err != nil {
		t.Fatalf("PruneSessions(context.Background()) error = %v", err)
	}
	if called {
		t.Error("BeforeDelete was called during a dry run, want it skipped")
	}
}

func TestPruneSessionsSkipsRunningSessions(t *testing.T) {
	s := openTestStore(t)
	now := time.Now().UTC()

	running, err := s.CreateSession(context.Background(), SessionKindScan, SessionTriggerCLI, NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession error = %v", err)
	}
	if _, err := s.db.Exec(`UPDATE sessions SET started_at = ? WHERE id = ?`,
		now.Add(-400*24*time.Hour).Format(time.RFC3339Nano), running.ID); err != nil {
		t.Fatalf("backdate running session: %v", err)
	}
	done := createAgedSession(t, s, SessionStatusCompleted, now.Add(-300*24*time.Hour))

	result, err := s.PruneSessions(context.Background(), PrunePolicy{MaxAge: 180 * 24 * time.Hour, MaxCount: 1})
	if err != nil {
		t.Fatalf("PruneSessions error = %v", err)
	}
	if len(result.Removed) != 1 || result.Removed[0].ID != done.ID {
		t.Fatalf("Removed = %+v, want only %s", result.Removed, done.ID)
	}
	if _, err := s.GetSession(context.Background(), running.ID); err != nil {
		t.Errorf("GetSession(running) error = %v, want nil (running session must survive)", err)
	}
}

func TestSessionTimestampsSortChronologicallyAtSecondBoundaries(t *testing.T) {
	s := openTestStore(t)
	base := time.Date(2026, 12, 29, 12, 34, 56, 0, time.UTC)

	frac := createAgedSession(t, s, SessionStatusCompleted, base.Add(123*time.Millisecond))
	// The stored value must come from the store's writer, not the test's backdating helper.
	if _, err := s.db.Exec(`UPDATE sessions SET started_at = ? WHERE id = ?`, formatTimestamp(frac.StartedAt), frac.ID); err != nil {
		t.Fatalf("update started_at: %v", err)
	}
	exact := createAgedSession(t, s, SessionStatusCompleted, base)
	if _, err := s.db.Exec(`UPDATE sessions SET started_at = ? WHERE id = ?`, formatTimestamp(base), exact.ID); err != nil {
		t.Fatalf("update started_at: %v", err)
	}

	ids := func(f SessionListFilter) map[string]bool {
		page, err := s.ListSessionsPage(context.Background(), f)
		if err != nil {
			t.Fatalf("ListSessionsPage error = %v", err)
		}
		out := map[string]bool{}
		for _, it := range page.Items {
			out[it.Session.ID] = true
		}
		return out
	}

	since := ids(SessionListFilter{Since: &base})
	if !since[frac.ID] || !since[exact.ID] {
		t.Errorf("since=base got %v, want both sessions", since)
	}
	until := ids(SessionListFilter{Until: &base})
	if until[frac.ID] || !until[exact.ID] {
		t.Errorf("until=base got %v, want only the exact-second session", until)
	}
}
