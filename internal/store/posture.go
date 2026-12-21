// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
)

// PostureScore is an Advisor-style healthy-resource ratio for one session. A resource is
// healthy when no finding (as defined by findingsSubquery: SLA excluded, de-duplicated by
// recommendation and resource) targets it. Only discovered, non-excluded resources count;
// findings on other IDs are ignored. Resource IDs match case-insensitively.
type PostureScore struct {
	// Overall is 100 × HealthyResources / TotalResources, rounded to one decimal place.
	Overall          float64
	HealthyResources int
	TotalResources   int
	// ByCategory lists the categories with at least one finding on a discovered resource,
	// ordered by category.
	ByCategory []CategoryScore
}

// CategoryScore is the share of resources with no finding in one category.
type CategoryScore struct {
	Category string
	// Score is 100 × (TotalResources − UnhealthyResources) / TotalResources, rounded to one
	// decimal place.
	Score float64
	// UnhealthyResources is the number of distinct resources with a finding in the category.
	UnhealthyResources int
}

// LoadPostureScore computes the session's posture score. It returns nil when the session has
// no discovered resources, because a ratio over zero resources is meaningless.
func (s *Store) LoadPostureScore(ctx context.Context, sessionID string) (*PostureScore, error) {
	var total int
	if err := s.rdb.QueryRowContext(ctx,
		s.rebind(`SELECT COUNT(DISTINCT LOWER(TRIM(resource_id))) FROM resources WHERE session_id = ? AND excluded = 0`), sessionID,
	).Scan(&total); err != nil {
		return nil, fmt.Errorf("count resources for posture score of session %q: %w", sessionID, err)
	}
	if total == 0 {
		return nil, nil
	}

	const impacted = ` FROM resources r JOIN ` + findingsSubquery + ` ON f.res = LOWER(TRIM(r.resource_id))
		WHERE r.session_id = ? AND r.excluded = 0`
	var unhealthy int
	if err := s.rdb.QueryRowContext(ctx,
		s.rebind(`SELECT COUNT(DISTINCT LOWER(TRIM(r.resource_id)))`+impacted), sessionID, sessionID,
	).Scan(&unhealthy); err != nil {
		return nil, fmt.Errorf("count unhealthy resources of session %q: %w", sessionID, err)
	}
	rows, err := s.rdb.QueryContext(ctx,
		s.rebind(`SELECT f.category, COUNT(DISTINCT LOWER(TRIM(r.resource_id)))`+impacted+
			` GROUP BY f.category ORDER BY f.category`), sessionID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("posture score by category for session %q: %w", sessionID, err)
	}
	byCategory, err := collectRows(rows, func(r *sql.Rows) (CategoryScore, error) {
		var c CategoryScore
		if err := r.Scan(&c.Category, &c.UnhealthyResources); err != nil {
			return c, err
		}
		c.Score = scorePercent(total-c.UnhealthyResources, total)
		return c, nil
	})
	if err != nil {
		return nil, fmt.Errorf("posture score by category for session %q: %w", sessionID, err)
	}
	return &PostureScore{
		Overall:          scorePercent(total-unhealthy, total),
		HealthyResources: total - unhealthy,
		TotalResources:   total,
		ByCategory:       byCategory,
	}, nil
}

// scorePercent returns 100 × part / total rounded to one decimal place.
func scorePercent(part, total int) float64 {
	return math.Round(1000*float64(part)/float64(total)) / 10
}

// PreviousSession returns the ID of the most recent session before sessionID with the same
// non-empty scope, using SessionTrend's rule (completed or partial, with known counts) and its
// order (started_at, then id). It returns "" when there is none.
func (s *Store) PreviousSession(ctx context.Context, sessionID string) (string, error) {
	var scopeID, startedAt string
	if err := s.rdb.QueryRowContext(ctx,
		s.rebind(`SELECT COALESCE(scope_id, ''), started_at FROM sessions WHERE id = ?`), sessionID,
	).Scan(&scopeID, &startedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("session %q: %w", sessionID, ErrNotFound)
		}
		return "", fmt.Errorf("load session %q: %w", sessionID, err)
	}
	if scopeID == "" {
		return "", nil
	}
	var prev string
	err := s.rdb.QueryRowContext(ctx, s.rebind(`SELECT id FROM sessions
		WHERE scope_id = ? AND id <> ? AND status IN (?, ?) AND impacted_resources IS NOT NULL
			AND (started_at < ? OR (started_at = ? AND id < ?))
		ORDER BY started_at DESC, id DESC LIMIT 1`),
		scopeID, sessionID, string(SessionStatusCompleted), string(SessionStatusPartial), startedAt, startedAt, sessionID,
	).Scan(&prev)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("previous session of %q: %w", sessionID, err)
	}
	return prev, nil
}
