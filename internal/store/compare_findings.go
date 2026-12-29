// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// Finding change types returned by CompareFindings.
const (
	FindingNew       = "new"
	FindingResolved  = "resolved"
	FindingUnchanged = "unchanged"
)

// FindingCompareQuery filters and pages the per-finding diff of two sessions. Empty fields
// match everything. Change is "new", "resolved", or "unchanged"; Impact and Category match
// exactly; ResourceType matches case-insensitively; Search is a case-insensitive substring
// match over the recommendation text, resource ID, and name. Limit and Offset are clamped to
// MaxResultPageSize (1000).
type FindingCompareQuery struct {
	Change       string
	Impact       string
	Category     string
	ResourceType string
	Search       string
	Limit        int
	Offset       int
}

// FindingChange is one finding (recommendation × resource) that is new, resolved, or unchanged
// between two sessions. Its fields come from the target session for new and unchanged
// findings and from the source session for resolved ones.
type FindingChange struct {
	Change           string
	RecommendationID string
	Recommendation   string
	Impact           string
	Category         string
	ResourceType     string
	ResourceID       string
	Name             string
}

// FindingChangeSummary holds the unfiltered number of findings per change type.
type FindingChangeSummary struct {
	New       int
	Resolved  int
	Unchanged int
}

// FindingComparisonPage is the per-finding diff of two sessions: unfiltered summary counts and
// one page of the findings matching the query, with Total counting every match.
type FindingComparisonPage struct {
	SourceSessionID string
	TargetSessionID string
	Summary         FindingChangeSummary
	Items           []FindingChange
	Total           int
	HasMore         bool
	Limit           int
	Offset          int
}

type findingKey struct{ rec, res string }

// loadFindings returns a session's de-duplicated findings keyed by the trimmed, lower-cased
// recommendation and resource IDs, with SLA findings excluded, matching findingsSubquery.
func (s *Store) loadFindings(ctx context.Context, sessionID string) (map[findingKey]FindingChange, error) {
	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT LOWER(TRIM(rr.recommendation_id)), LOWER(TRIM(rr.resource_id)),
		MIN(rr.recommendation_id), MIN(rr.resource_id), MIN(COALESCE(rr.name, '')), MIN(COALESCE(rc.recommendation, '')),
		MIN(COALESCE(rc.impact, '')), MIN(COALESCE(rc.category, '')), MIN(COALESCE(rc.resource_type, ''))
		FROM recommendation_results rr
		JOIN recommendation_catalog rc ON rc.recommendation_id = rr.recommendation_id AND rc.session_id = rr.session_id
		WHERE rr.session_id = ? AND LOWER(COALESCE(rc.category, '')) <> 'sla' AND TRIM(rr.recommendation_id) <> ''
		GROUP BY LOWER(TRIM(rr.recommendation_id)), LOWER(TRIM(rr.resource_id))`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("query findings for session %s: %w", sessionID, err)
	}
	type keyed struct {
		key findingKey
		f   FindingChange
	}
	items, err := collectRows(rows, func(r *sql.Rows) (keyed, error) {
		var k keyed
		err := r.Scan(&k.key.rec, &k.key.res, &k.f.RecommendationID, &k.f.ResourceID, &k.f.Name,
			&k.f.Recommendation, &k.f.Impact, &k.f.Category, &k.f.ResourceType)
		return k, err
	})
	if err != nil {
		return nil, fmt.Errorf("query findings for session %s: %w", sessionID, err)
	}
	out := make(map[findingKey]FindingChange, len(items))
	for _, k := range items {
		out[k.key] = k.f
	}
	return out, nil
}

var findingChangeOrder = map[string]int{FindingNew: 0, FindingResolved: 1, FindingUnchanged: 2}

func impactOrder(impact string) int {
	switch impact {
	case "High":
		return 1
	case "Medium":
		return 2
	case "Low":
		return 3
	}
	return 4
}

// CompareFindings diffs the findings of two sessions with the same guards as CompareSessions.
// Items sort by change (new, resolved, unchanged), impact (High to Low), recommendation text,
// then resource ID.
func (s *Store) CompareFindings(ctx context.Context, sourceSessionID, targetSessionID string, q FindingCompareQuery) (*FindingComparisonPage, error) {
	if _, ok := findingChangeOrder[q.Change]; q.Change != "" && !ok {
		return nil, invalidArgumentf("invalid finding change %q: expected new, resolved, or unchanged", q.Change)
	}
	if err := s.checkComparable(ctx, sourceSessionID, targetSessionID); err != nil {
		return nil, err
	}
	source, err := s.loadFindings(ctx, sourceSessionID)
	if err != nil {
		return nil, err
	}
	target, err := s.loadFindings(ctx, targetSessionID)
	if err != nil {
		return nil, err
	}

	all := make([]FindingChange, 0, len(source)+len(target))
	for k, f := range target {
		f.Change = FindingNew
		if _, ok := source[k]; ok {
			f.Change = FindingUnchanged
		}
		all = append(all, f)
	}
	for k, f := range source {
		if _, ok := target[k]; !ok {
			f.Change = FindingResolved
			all = append(all, f)
		}
	}

	limit, offset := clampPageSize(q.Limit), clampOffset(q.Offset)
	page := &FindingComparisonPage{SourceSessionID: sourceSessionID, TargetSessionID: targetSessionID, Limit: limit, Offset: offset}
	search := strings.ToLower(q.Search)
	matched := make([]FindingChange, 0, len(all))
	for _, f := range all {
		switch f.Change {
		case FindingNew:
			page.Summary.New++
		case FindingResolved:
			page.Summary.Resolved++
		default:
			page.Summary.Unchanged++
		}
		if q.Change != "" && f.Change != q.Change || q.Impact != "" && f.Impact != q.Impact ||
			q.Category != "" && f.Category != q.Category ||
			q.ResourceType != "" && !strings.EqualFold(f.ResourceType, q.ResourceType) ||
			search != "" && !containsFold(search, f.Recommendation, f.ResourceID, f.Name) {
			continue
		}
		matched = append(matched, f)
	}
	sort.Slice(matched, func(i, j int) bool {
		a, b := matched[i], matched[j]
		if c1, c2 := findingChangeOrder[a.Change], findingChangeOrder[b.Change]; c1 != c2 {
			return c1 < c2
		}
		if i1, i2 := impactOrder(a.Impact), impactOrder(b.Impact); i1 != i2 {
			return i1 < i2
		}
		if r1, r2 := strings.ToLower(a.Recommendation), strings.ToLower(b.Recommendation); r1 != r2 {
			return r1 < r2
		}
		if r1, r2 := strings.ToLower(a.RecommendationID), strings.ToLower(b.RecommendationID); r1 != r2 {
			return r1 < r2
		}
		return strings.ToLower(a.ResourceID) < strings.ToLower(b.ResourceID)
	})
	page.Total = len(matched)
	page.Items = pageSlice(matched, offset, limit)
	page.HasMore = offset+len(page.Items) < page.Total
	return page, nil
}
