// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// SessionListFilter narrows ListSessionsPage. Zero values match everything.
type SessionListFilter struct {
	ScopeID string
	Status  SessionStatus
	Kind    SessionKind
	Since   *time.Time
	Until   *time.Time
	// SortBy is one of: started_at, status, kind, duration_ms, resources_count,
	// impacted_resources. Empty sorts by started_at. NULL values sort last in either direction
	// and ties break on started_at DESC, id DESC.
	SortBy   string
	SortDesc bool
	Limit    int // clamped like result pages
	Offset   int
}

var sessionSortColumns = map[string]string{
	"":                   "started_at",
	"started_at":         "started_at",
	"status":             "status",
	"kind":               "kind",
	"duration_ms":        "duration_ms",
	"resources_count":    "resources_count",
	"impacted_resources": "impacted_resources",
}

// order returns the ORDER BY clause for f.SortBy (without the keyword) or ErrInvalidSort.
func (f SessionListFilter) order() (string, error) {
	col, ok := sessionSortColumns[f.SortBy]
	if !ok {
		return "", fmt.Errorf("%w %q for sessions", ErrInvalidSort, f.SortBy)
	}
	if f.SortBy == "" {
		return "started_at DESC, id DESC", nil
	}
	return "CASE WHEN " + col + " IS NULL THEN 1 ELSE 0 END, " + col + " " + direction(f.SortDesc) +
		", started_at DESC, id DESC", nil
}

// SessionListItem is a session with its headline counts. Counts is nil when they are unknown
// (the session has no persisted summary).
type SessionListItem struct {
	Session *Session
	Counts  *SessionCounts
}

// SessionPage is one page of sessions, in the requested order, plus the total matching the filter.
type SessionPage struct {
	Items   []SessionListItem
	Total   int
	HasMore bool
	Limit   int
	Offset  int
}

func (f SessionListFilter) where() *whereBuilder {
	w := &whereBuilder{}
	w.equal("scope_id", f.ScopeID)
	w.equal("status", string(f.Status))
	w.equal("kind", string(f.Kind))
	if f.Since != nil {
		w.conds = append(w.conds, "started_at >= ?")
		w.args = append(w.args, f.Since.UTC().Format(time.RFC3339Nano))
	}
	if f.Until != nil {
		w.conds = append(w.conds, "started_at <= ?")
		w.args = append(w.args, f.Until.UTC().Format(time.RFC3339Nano))
	}
	return w
}

func scanCounts(resources, impacted, high, medium, low sql.NullInt64) *SessionCounts {
	if !resources.Valid || !impacted.Valid {
		return nil
	}
	return &SessionCounts{
		Resources:         int(resources.Int64),
		ImpactedResources: int(impacted.Int64),
		ImpactedHigh:      int(high.Int64),
		ImpactedMedium:    int(medium.Int64),
		ImpactedLow:       int(low.Int64),
	}
}

const sessionCountColumns = `, resources_count, impacted_resources, impacted_high, impacted_medium, impacted_low`

// ListSessionsPage lists sessions (newest first unless f.SortBy says otherwise) with headline
// counts and the total number of matches.
func (s *Store) ListSessionsPage(ctx context.Context, f SessionListFilter) (*SessionPage, error) {
	order, err := f.order()
	if err != nil {
		return nil, err
	}
	limit, offset := clampPageSize(f.Limit), clampOffset(f.Offset)
	w := f.where()
	where := " WHERE 1 = 1" + w.sql()

	var total int
	if err := s.rdb.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM sessions`+where), w.args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count sessions: %w", err)
	}

	args := append(append([]any{}, w.args...), limit, offset)
	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT `+sessionSelectColumns+sessionCountColumns+
		` FROM sessions`+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`), args...)
	if err != nil {
		return nil, fmt.Errorf("list sessions page: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := []SessionListItem{}
	for rows.Next() {
		var res, imp, hi, med, lo sql.NullInt64
		sess, err := scanSessionRow(rows, &res, &imp, &hi, &med, &lo)
		if err != nil {
			return nil, err
		}
		items = append(items, SessionListItem{Session: sess, Counts: scanCounts(res, imp, hi, med, lo)})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list sessions page: %w", err)
	}
	return &SessionPage{Items: items, Total: total, HasMore: offset+len(items) < total, Limit: limit, Offset: offset}, nil
}

// TrendPoint is one session's headline counts within a scope's history.
type TrendPoint struct {
	SessionID string
	StartedAt time.Time
	Status    SessionStatus
	Counts    SessionCounts
	ByImpact  map[string]int
}

// SessionTrend returns the headline counts of the most recent sessions sharing scopeID, oldest
// first, so a UI can chart how findings change over time. Only completed or partial sessions
// with known counts are included; sessions recorded before scope ids existed (empty scope) are
// excluded. limit is clamped like result pages.
func (s *Store) SessionTrend(ctx context.Context, scopeID string, limit int) ([]TrendPoint, error) {
	if scopeID == "" {
		return []TrendPoint{}, nil
	}
	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT id, started_at, status`+sessionCountColumns+` FROM sessions
		WHERE scope_id = ? AND status IN (?, ?) AND impacted_resources IS NOT NULL
		ORDER BY started_at DESC, id DESC LIMIT ?`),
		scopeID, string(SessionStatusCompleted), string(SessionStatusPartial), clampPageSize(limit))
	if err != nil {
		return nil, fmt.Errorf("session trend for scope %q: %w", scopeID, err)
	}
	defer func() { _ = rows.Close() }()

	points := []TrendPoint{}
	for rows.Next() {
		var p TrendPoint
		var startedRaw, status string
		var res, imp, hi, med, lo sql.NullInt64
		if err := rows.Scan(&p.SessionID, &startedRaw, &status, &res, &imp, &hi, &med, &lo); err != nil {
			return nil, fmt.Errorf("scan trend row: %w", err)
		}
		started, err := time.Parse(time.RFC3339Nano, startedRaw)
		if err != nil {
			return nil, fmt.Errorf("session %q: parse started_at %q: %w", p.SessionID, startedRaw, err)
		}
		p.StartedAt, p.Status = started, SessionStatus(status)
		if c := scanCounts(res, imp, hi, med, lo); c != nil {
			p.Counts = *c
		}
		p.ByImpact = map[string]int{"High": p.Counts.ImpactedHigh, "Medium": p.Counts.ImpactedMedium, "Low": p.Counts.ImpactedLow}
		points = append(points, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("session trend for scope %q: %w", scopeID, err)
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].StartedAt.Before(points[j].StartedAt) })
	return points, nil
}

// CompareQuery filters and pages the change lists of a session comparison. Limit and Offset
// apply to each requested list and are clamped to MaxResultPageSize (1000).
type CompareQuery struct {
	// Section selects "resources" or "recommendations"; empty returns both.
	Section string
	// ChangeType filters to "added", "removed", or (recommendations only) "changed".
	ChangeType   string
	ResourceType string // case-insensitive, both sections
	Impact       string // recommendations only
	Category     string // recommendations only
	Search       string // case-insensitive substring over id and name/recommendation text
	Limit        int
	Offset       int
}

// ComparisonSummary holds the unfiltered change counts of a comparison.
type ComparisonSummary struct {
	ResourcesAdded         int
	ResourcesRemoved       int
	RecommendationsAdded   int
	RecommendationsRemoved int
	RecommendationsChanged int
}

// SessionComparisonPage is a comparison with unfiltered summary counts and one page of each
// requested change list. Totals count the rows matching the query filters.
type SessionComparisonPage struct {
	SourceSessionID       string
	TargetSessionID       string
	Summary               ComparisonSummary
	ResourceChanges       []ResourceChange
	ResourceTotal         int
	RecommendationChanges []RecommendationChange
	RecommendationTotal   int
	Limit                 int
	Offset                int
}

// CompareSessionsPaged compares two sessions like CompareSessions but returns summary counts and
// a bounded, filtered, deterministically ordered page of each change list instead of every row.
func (s *Store) CompareSessionsPaged(ctx context.Context, sourceSessionID, targetSessionID string, q CompareQuery) (*SessionComparisonPage, error) {
	if q.Section != "" && q.Section != "resources" && q.Section != "recommendations" {
		return nil, invalidArgumentf("invalid compare section %q", q.Section)
	}
	full, err := s.CompareSessions(ctx, sourceSessionID, targetSessionID)
	if err != nil {
		return nil, err
	}
	limit, offset := clampPageSize(q.Limit), clampOffset(q.Offset)
	page := &SessionComparisonPage{
		SourceSessionID: sourceSessionID, TargetSessionID: targetSessionID, Limit: limit, Offset: offset,
	}

	summarizeChanges(&page.Summary, full)

	search := strings.ToLower(q.Search)
	if q.Section != "recommendations" {
		matched := filterResourceChanges(full.ResourceChanges, q, search)
		sort.Slice(matched, func(i, j int) bool {
			return strings.ToLower(matched[i].ResourceID) < strings.ToLower(matched[j].ResourceID)
		})
		page.ResourceTotal = len(matched)
		page.ResourceChanges = pageSlice(matched, offset, limit)
	}
	if q.Section != "resources" {
		matched := filterRecommendationChanges(full.RecommendationChanges, q, search)
		sort.Slice(matched, func(i, j int) bool { return matched[i].RecommendationID < matched[j].RecommendationID })
		page.RecommendationTotal = len(matched)
		page.RecommendationChanges = pageSlice(matched, offset, limit)
	}
	return page, nil
}

func summarizeChanges(summary *ComparisonSummary, full *SessionComparisonResult) {
	for _, c := range full.ResourceChanges {
		switch c.ChangeType {
		case "added":
			summary.ResourcesAdded++
		case "removed":
			summary.ResourcesRemoved++
		}
	}
	for _, c := range full.RecommendationChanges {
		switch c.ChangeType {
		case "added":
			summary.RecommendationsAdded++
		case "removed":
			summary.RecommendationsRemoved++
		case "changed":
			summary.RecommendationsChanged++
		}
	}
}

func filterResourceChanges(changes []ResourceChange, q CompareQuery, search string) []ResourceChange {
	var matched []ResourceChange
	for _, c := range changes {
		if q.ChangeType != "" && c.ChangeType != q.ChangeType {
			continue
		}
		if q.ResourceType != "" && !strings.EqualFold(c.Type, q.ResourceType) {
			continue
		}
		if search != "" && !containsFold(search, c.ResourceID, c.Name, c.ResourceGroup) {
			continue
		}
		matched = append(matched, c)
	}
	return matched
}

func filterRecommendationChanges(changes []RecommendationChange, q CompareQuery, search string) []RecommendationChange {
	var matched []RecommendationChange
	for _, c := range changes {
		if q.ChangeType != "" && c.ChangeType != q.ChangeType {
			continue
		}
		if q.ResourceType != "" && !strings.EqualFold(c.ResourceType, q.ResourceType) {
			continue
		}
		if q.Impact != "" && c.Impact != q.Impact || q.Category != "" && c.Category != q.Category {
			continue
		}
		if search != "" && !containsFold(search, c.RecommendationID, c.Recommendation) {
			continue
		}
		matched = append(matched, c)
	}
	return matched
}

func containsFold(lowerNeedle string, values ...string) bool {
	for _, v := range values {
		if strings.Contains(strings.ToLower(v), lowerNeedle) {
			return true
		}
	}
	return false
}

func pageSlice[T any](items []T, offset, limit int) []T {
	if offset >= len(items) {
		return []T{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}
