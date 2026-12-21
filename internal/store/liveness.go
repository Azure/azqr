// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/rs/zerolog/log"
)

const (
	// HeartbeatInterval is how often a live scan refreshes its session heartbeat.
	HeartbeatInterval = 30 * time.Second
	// StaleSessionThreshold is the minimum heartbeat age after which a running session is
	// considered abandoned. It is three heartbeat intervals so a single missed or delayed
	// heartbeat never reaps a live scan.
	StaleSessionThreshold = 3 * HeartbeatInterval
)

// SessionCounts are the headline counts persisted per session so lists and trends do not need
// to parse summary_json per row.
type SessionCounts struct {
	Resources         int
	ImpactedResources int
	ImpactedHigh      int
	ImpactedMedium    int
	ImpactedLow       int
}

func countsFromSummary(summary *findings.Summary) SessionCounts {
	if summary == nil {
		return SessionCounts{}
	}
	return SessionCounts{
		Resources:         summary.Resources,
		ImpactedResources: summary.ImpactedResources,
		ImpactedHigh:      summary.ImpactedByImpact[string(models.ImpactHigh)],
		ImpactedMedium:    summary.ImpactedByImpact[string(models.ImpactMedium)],
		ImpactedLow:       summary.ImpactedByImpact[string(models.ImpactLow)],
	}
}

// backfillSessionCounts fills the headline-count columns for sessions saved before they
// existed, using their persisted summary_json. Sessions without a summary keep NULL counts,
// which readers treat as unknown. It is idempotent and failures are only logged.
func (s *Store) backfillSessionCounts(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, summary_json FROM sessions
		WHERE resources_count IS NULL AND summary_json IS NOT NULL AND summary_json <> ''`)
	if err != nil {
		log.Warn().Err(err).Msg("store: backfill session counts query failed")
		return
	}
	type pending struct {
		id     string
		counts SessionCounts
	}
	var todo []pending
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			continue
		}
		var summary findings.Summary
		if err := json.Unmarshal([]byte(raw), &summary); err != nil {
			continue
		}
		todo = append(todo, pending{id: id, counts: countsFromSummary(&summary)})
	}
	_ = rows.Close()

	for _, p := range todo {
		_, err := s.db.ExecContext(ctx, s.rebind(`UPDATE sessions SET resources_count = ?, impacted_resources = ?,
			impacted_high = ?, impacted_medium = ?, impacted_low = ? WHERE id = ?`),
			p.counts.Resources, p.counts.ImpactedResources, p.counts.ImpactedHigh,
			p.counts.ImpactedMedium, p.counts.ImpactedLow, p.id)
		if err != nil {
			log.Warn().Err(err).Str("session", p.id).Msg("store: backfill session counts failed")
		}
	}
}

// Heartbeat marks a running session as alive. It never touches a session that has already
// left the running state.
func (s *Store) Heartbeat(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx,
		s.rebind(`UPDATE sessions SET heartbeat_at = ? WHERE id = ? AND status = ?`),
		time.Now().UTC().Format(time.RFC3339Nano), id, string(SessionStatusRunning),
	)
	if err != nil {
		return fmt.Errorf("heartbeat session %q: %w", id, err)
	}
	return nil
}

// ReapStaleSessions marks sessions that are still running but whose heartbeat is older than
// threshold as failed (their process died) and returns how many it changed. A threshold below
// StaleSessionThreshold is raised to it. Sessions without a heartbeat fall back to started_at.
// A session that sends a heartbeat or is finalized concurrently is left alone: the update only
// applies while the heartbeat value read here is still current, and FinalizeSession overwrites
// a reaper mark.
func (s *Store) ReapStaleSessions(ctx context.Context, threshold time.Duration) (int, error) {
	if threshold < StaleSessionThreshold {
		threshold = StaleSessionThreshold
	}
	now := time.Now().UTC()
	cutoff := now.Add(-threshold)

	rows, err := s.db.QueryContext(ctx, s.rebind(`SELECT id, started_at, heartbeat_at FROM sessions WHERE status = ?`),
		string(SessionStatusRunning))
	if err != nil {
		return 0, fmt.Errorf("reap stale sessions: %w", err)
	}
	type candidate struct {
		id        string
		startedAt time.Time
		heartbeat sql.NullString
		last      time.Time
	}
	var stale []candidate
	for rows.Next() {
		var c candidate
		var startedRaw string
		if err := rows.Scan(&c.id, &startedRaw, &c.heartbeat); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("reap stale sessions: %w", err)
		}
		started, err := time.Parse(time.RFC3339Nano, startedRaw)
		if err != nil {
			continue
		}
		c.startedAt, c.last = started, started
		if c.heartbeat.Valid {
			if hb, err := time.Parse(time.RFC3339Nano, c.heartbeat.String); err == nil {
				c.last = hb
			}
		}
		if c.last.Before(cutoff) {
			stale = append(stale, c)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, fmt.Errorf("reap stale sessions: %w", err)
	}
	_ = rows.Close()

	reaped := 0
	for _, c := range stale {
		msg := "scan abandoned: no heartbeat since " + c.last.Format(time.RFC3339)
		args := []any{string(SessionStatusFailed), now.Format(time.RFC3339Nano), now.Sub(c.startedAt).Milliseconds(), msg,
			c.id, string(SessionStatusRunning)}
		heartbeatCond := `heartbeat_at IS NULL`
		if c.heartbeat.Valid {
			heartbeatCond = `heartbeat_at = ?`
			args = append(args, c.heartbeat.String)
		}
		res, err := s.db.ExecContext(ctx, s.rebind(`UPDATE sessions SET status = ?, finished_at = ?, duration_ms = ?, error_message = ?
			WHERE id = ? AND status = ? AND `+heartbeatCond), args...)
		if err != nil {
			return reaped, fmt.Errorf("reap stale session %q: %w", c.id, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			reaped++
		}
	}
	return reaped, nil
}
