// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"fmt"
)

// ResultGroup is one recommendation with the number of distinct resources it impacts within
// the filtered results.
type ResultGroup struct {
	RecommendationID  string
	Recommendation    string
	Impact            string
	Category          string
	ResourceType      string
	Source            string
	ImpactedResources int
}

// ResultGroupPage is one page of recommendation groups plus the total number of groups matching
// the filters.
type ResultGroupPage struct {
	Items   []ResultGroup
	Total   int
	HasMore bool
	Limit   int
	Offset  int
}

// groupedSortColumns maps the grouped sort keys to aggregate or catalog expressions. Every
// non-aggregate column belongs to recommendation_catalog, whose primary key (session_id,
// recommendation_id) is the GROUP BY columns, so Postgres accepts them as functionally dependent.
var groupedSortColumns = map[string]string{
	"impacted":          "COUNT(DISTINCT LOWER(rr.resource_id))",
	"impact":            "MIN(" + fmt.Sprintf(impactRank, "rc.impact") + ")",
	"recommendation":    "COALESCE(rc.recommendation, '')",
	"category":          "COALESCE(rc.category, '')",
	"resource_type":     "COALESCE(rc.resource_type, '')",
	"recommendation_id": "rc.recommendation_id",
}

// QueryResultGroups returns one page of a session's recommendation results grouped by
// recommendation, applying the same filters as QueryResults. SortBy is one of impacted,
// impact, recommendation, category, resource_type, recommendation_id; empty sorts by impacted
// resources descending, then impact. Ties break by recommendation ID. Limit and Offset are
// clamped like QueryResults.
func (s *Store) QueryResultGroups(ctx context.Context, sessionID string, q ResultQuery) (*ResultGroupPage, error) {
	var order string
	if q.SortBy == "" {
		order = groupedSortColumns["impacted"] + " DESC, " + groupedSortColumns["impact"] + " ASC"
	} else {
		col, ok := groupedSortColumns[q.SortBy]
		if !ok {
			return nil, fmt.Errorf("%w %q for grouped recommendations", ErrInvalidSort, q.SortBy)
		}
		order = col + " " + direction(q.SortDesc)
	}
	order += ", rc.recommendation_id ASC"
	limit, offset := clampPageSize(q.Limit), clampOffset(q.Offset)
	w := q.where()
	base := sessionIDArgs(sessionID, w)
	const from = ` FROM recommendation_results rr
		JOIN recommendation_catalog rc ON rc.recommendation_id = rr.recommendation_id AND rc.session_id = rr.session_id
		WHERE rr.session_id = ?`

	var total int
	if err := s.rdb.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM (SELECT rc.recommendation_id`+from+w.sql()+
		` GROUP BY rc.session_id, rc.recommendation_id) g`), base...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count recommendation groups for session %q: %w", sessionID, err)
	}

	args := append(append([]any{}, base...), limit, offset)
	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT rc.recommendation_id, COALESCE(rc.recommendation, ''),
		COALESCE(rc.impact, ''), COALESCE(rc.category, ''), COALESCE(rc.resource_type, ''), rc.source,
		COUNT(DISTINCT LOWER(rr.resource_id))`+from+w.sql()+
		` GROUP BY rc.session_id, rc.recommendation_id ORDER BY `+order+` LIMIT ? OFFSET ?`), args...)
	if err != nil {
		return nil, fmt.Errorf("query recommendation groups for session %q: %w", sessionID, err)
	}
	items, err := collectRows(rows, func(r *sql.Rows) (ResultGroup, error) {
		var g ResultGroup
		err := r.Scan(&g.RecommendationID, &g.Recommendation, &g.Impact, &g.Category, &g.ResourceType, &g.Source, &g.ImpactedResources)
		return g, err
	})
	if err != nil {
		return nil, fmt.Errorf("query recommendation groups for session %q: %w", sessionID, err)
	}
	return &ResultGroupPage{Items: items, Total: total, HasMore: offset+len(items) < total, Limit: limit, Offset: offset}, nil
}
