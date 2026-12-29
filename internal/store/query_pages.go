// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Azure/azqr/internal/models"
)

// Page size bounds for the paginated session-result loaders. Callers cannot request an
// unbounded page: DefaultResultPageSize applies when a caller passes a non-positive limit, and
// MaxResultPageSize caps any larger request.
const (
	DefaultResultPageSize = 100
	MaxResultPageSize     = 1000
)

// clampPageSize normalizes a caller-supplied page size to (0, MaxResultPageSize], defaulting
// non-positive values to DefaultResultPageSize.
func clampPageSize(limit int) int {
	if limit <= 0 {
		return DefaultResultPageSize
	}
	if limit > MaxResultPageSize {
		return MaxResultPageSize
	}
	return limit
}

// clampOffset normalizes a caller-supplied page offset to a non-negative value. A negative offset
// is not a meaningful request for "rows before the start"; some backends (SQLite) silently treat
// it as 0, while others (Postgres) reject it outright, so this clamp keeps behavior identical and
// well-defined across backends rather than depending on driver-specific tolerance.
func clampOffset(offset int) int {
	if offset < 0 {
		return 0
	}
	return offset
}

// collectRows scans every remaining row with scan and closes rows. Errors are returned
// unwrapped; callers add query context.
func collectRows[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	defer func() { _ = rows.Close() }()
	items := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// trimExtra drops the lookahead row fetched to detect whether another page exists.
func trimExtra[T any](items []T, limit int) ([]T, bool) {
	if len(items) > limit {
		return items[:limit], true
	}
	return items, false
}

// LoadResourcesPage returns one page of a session's non-excluded resources, ordered
// deterministically by resource_id, plus whether more rows remain beyond this page. limit is
// clamped via clampPageSize; offset is clamped via clampOffset to a non-negative value.
func (s *Store) LoadResourcesPage(ctx context.Context, sessionID string, limit, offset int) ([]*models.Resource, bool, error) {
	limit = clampPageSize(limit)
	offset = clampOffset(offset)

	rows, err := s.rdb.QueryContext(ctx,
		s.rebind(resourceSelectColumns+` AND excluded = 0 ORDER BY resource_id LIMIT ? OFFSET ?`),
		sessionID, limit+1, offset,
	)
	if err != nil {
		return nil, false, fmt.Errorf("load resources page for session %q: %w", sessionID, err)
	}
	items, err := collectRows(rows, scanResourceRow)
	if err != nil {
		return nil, false, fmt.Errorf("load resources page for session %q: %w", sessionID, err)
	}
	items, hasMore := trimExtra(items, limit)
	return items, hasMore, nil
}

// LoadGraphResultsPage returns one page of a session's recommendation/graph results, ordered
// deterministically by recommendation_id then resource_id, plus whether more rows remain beyond
// this page. limit is clamped via clampPageSize; offset is clamped via clampOffset to a
// non-negative value.
func (s *Store) LoadGraphResultsPage(ctx context.Context, sessionID string, limit, offset int) ([]*models.GraphResult, bool, error) {
	limit = clampPageSize(limit)
	offset = clampOffset(offset)

	rows, err := s.rdb.QueryContext(ctx,
		s.rebind(graphResultSelectColumns+` ORDER BY rr.recommendation_id, rr.resource_id LIMIT ? OFFSET ?`),
		sessionID, limit+1, offset,
	)
	if err != nil {
		return nil, false, fmt.Errorf("load recommendation results page for session %q: %w", sessionID, err)
	}
	items, err := collectRows(rows, scanGraphResultRow)
	if err != nil {
		return nil, false, fmt.Errorf("load recommendation results page for session %q: %w", sessionID, err)
	}
	items, hasMore := trimExtra(items, limit)
	return items, hasMore, nil
}
