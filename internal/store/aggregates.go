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

// Count is one bucket of a grouped aggregate.
type Count struct {
	Key   string
	Count int
}

// TopRecommendation is a recommendation with the number of distinct resources it impacts.
type TopRecommendation struct {
	RecommendationID  string
	Recommendation    string
	Impact            string
	Category          string
	ResourceType      string
	ImpactedResources int
}

// SessionAggregates are dashboard aggregates for one session. Finding counts follow the
// semantics of findings.Build: the SLA category is excluded and findings are de-duplicated by
// recommendation and resource (case-insensitively), so totals match CLI and MCP summaries.
type SessionAggregates struct {
	Resources              int
	ImpactedResources      int
	RecommendationsFound   int
	ImpactedByImpact       []Count
	ImpactedByCategory     []Count
	ImpactedBySubscription []Count
	ImpactedByType         []Count
	TopRecommendations     []TopRecommendation
	ResourcesByType        []Count
	ResourcesByLocation    []Count
}

// DefaultTopRecommendations and MaxTopRecommendations bound the top recommendations list.
const (
	DefaultTopRecommendations = 10
	MaxTopRecommendations     = 100
)

// findingsSubquery yields one row per distinct (recommendation, resource) finding.
const findingsSubquery = `(SELECT LOWER(TRIM(rr.recommendation_id)) AS rid, LOWER(TRIM(rr.resource_id)) AS res,
		MIN(rr.recommendation_id) AS orig_id, MIN(rc.recommendation) AS recommendation,
		MIN(COALESCE(rc.impact, '')) AS impact, MIN(COALESCE(rc.category, '')) AS category,
		MIN(COALESCE(rr.subscription_id, '')) AS subscription, MIN(COALESCE(rc.resource_type, '')) AS rtype
	FROM recommendation_results rr
	JOIN recommendation_catalog rc ON rc.recommendation_id = rr.recommendation_id AND rc.session_id = rr.session_id
	WHERE rr.session_id = ? AND LOWER(COALESCE(rc.category, '')) <> 'sla'
		AND TRIM(rr.recommendation_id) <> ''
	GROUP BY LOWER(TRIM(rr.recommendation_id)), LOWER(TRIM(rr.resource_id))) f`

// LoadSessionAggregates computes grouped aggregates for a session. topN is clamped to
// [1, MaxTopRecommendations], defaulting to DefaultTopRecommendations.
func (s *Store) LoadSessionAggregates(ctx context.Context, sessionID string, topN int) (*SessionAggregates, error) {
	if topN <= 0 {
		topN = DefaultTopRecommendations
	}
	if topN > MaxTopRecommendations {
		topN = MaxTopRecommendations
	}
	agg := &SessionAggregates{}

	if err := s.rdb.QueryRowContext(ctx,
		s.rebind(`SELECT COUNT(*) FROM resources WHERE session_id = ? AND excluded = 0`), sessionID,
	).Scan(&agg.Resources); err != nil {
		return nil, fmt.Errorf("count resources for session %q: %w", sessionID, err)
	}
	if err := s.rdb.QueryRowContext(ctx,
		s.rebind(`SELECT COUNT(*), COUNT(DISTINCT f.rid) FROM `+findingsSubquery), sessionID,
	).Scan(&agg.ImpactedResources, &agg.RecommendationsFound); err != nil {
		return nil, fmt.Errorf("count findings for session %q: %w", sessionID, err)
	}

	var err error
	groups := []struct {
		dest *[]Count
		col  string
	}{
		{&agg.ImpactedByImpact, "f.impact"},
		{&agg.ImpactedByCategory, "f.category"},
		{&agg.ImpactedBySubscription, "f.subscription"},
		{&agg.ImpactedByType, "f.rtype"},
	}
	for _, g := range groups {
		*g.dest, err = s.countQuery(ctx,
			`SELECT `+g.col+`, COUNT(*) FROM `+findingsSubquery+` GROUP BY `+g.col, sessionID)
		if err != nil {
			return nil, err
		}
	}
	agg.ResourcesByType, err = s.countQuery(ctx,
		`SELECT COALESCE(type, ''), COUNT(*) FROM resources WHERE session_id = ? AND excluded = 0 GROUP BY COALESCE(type, '')`, sessionID)
	if err != nil {
		return nil, err
	}
	agg.ResourcesByLocation, err = s.countQuery(ctx,
		`SELECT COALESCE(location, ''), COUNT(*) FROM resources WHERE session_id = ? AND excluded = 0 GROUP BY COALESCE(location, '')`, sessionID)
	if err != nil {
		return nil, err
	}

	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT MIN(f.orig_id), MIN(f.recommendation), MIN(f.impact), MIN(f.category),
		MIN(f.rtype), COUNT(*) AS impacted FROM `+findingsSubquery+`
		GROUP BY f.rid ORDER BY impacted DESC, f.rid ASC LIMIT ?`), sessionID, topN)
	if err != nil {
		return nil, fmt.Errorf("top recommendations for session %q: %w", sessionID, err)
	}
	agg.TopRecommendations, err = collectRows(rows, func(r *sql.Rows) (TopRecommendation, error) {
		var t TopRecommendation
		err := r.Scan(&t.RecommendationID, &t.Recommendation, &t.Impact, &t.Category,
			&t.ResourceType, &t.ImpactedResources)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("top recommendations for session %q: %w", sessionID, err)
	}
	if len(agg.TopRecommendations) == 0 {
		agg.TopRecommendations = nil
	}
	return agg, nil
}

// countQuery runs a `key, count` grouped query with a single session id argument and returns
// the buckets ordered by count descending, then key.
func (s *Store) countQuery(ctx context.Context, query, sessionID string) ([]Count, error) {
	rows, err := s.rdb.QueryContext(ctx, s.rebind(query), sessionID)
	if err != nil {
		return nil, fmt.Errorf("aggregate query for session %q: %w", sessionID, err)
	}
	defer func() { _ = rows.Close() }()

	out := []Count{}
	for rows.Next() {
		var c Count
		if err := rows.Scan(&c.Key, &c.Count); err != nil {
			return nil, fmt.Errorf("scan aggregate row: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("aggregate query for session %q: %w", sessionID, err)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

// SubscriptionOption is a subscription id with its display name when known.
type SubscriptionOption struct {
	ID   string
	Name string
}

// FilterOptions are the distinct values a UI can offer in filter dropdowns for one session.
type FilterOptions struct {
	Impacts        []string
	Categories     []string
	Sources        []string
	ResourceTypes  []string
	ResourceGroups []string
	Locations      []string
	Subscriptions  []SubscriptionOption
}

// LoadFilterOptions returns the distinct filter values present in a session's resources and
// recommendation results.
func (s *Store) LoadFilterOptions(ctx context.Context, sessionID string) (*FilterOptions, error) {
	const results = ` FROM recommendation_results rr JOIN recommendation_catalog rc
		ON rc.recommendation_id = rr.recommendation_id AND rc.session_id = rr.session_id WHERE rr.session_id = ? AND ` + notSLA
	opts := &FilterOptions{}
	var err error

	single := []struct {
		dest  *[]string
		query string
	}{
		{&opts.Impacts, `SELECT DISTINCT rc.impact` + results + ` AND rc.impact IS NOT NULL`},
		{&opts.Categories, `SELECT DISTINCT rc.category` + results + ` AND rc.category IS NOT NULL`},
		{&opts.Sources, `SELECT DISTINCT rc.source` + results},
		{&opts.ResourceTypes, `SELECT type FROM resources WHERE session_id = ? AND excluded = 0 AND type IS NOT NULL
			UNION SELECT rc.resource_type` + results + ` AND rc.resource_type IS NOT NULL`},
		{&opts.ResourceGroups, `SELECT resource_group FROM resources WHERE session_id = ? AND excluded = 0 AND resource_group IS NOT NULL
			UNION SELECT rr.resource_group` + results + ` AND rr.resource_group IS NOT NULL`},
		{&opts.Locations, `SELECT DISTINCT location FROM resources WHERE session_id = ? AND excluded = 0 AND location IS NOT NULL`},
	}
	for _, q := range single {
		*q.dest, err = s.distinctValues(ctx, q.query, sessionID)
		if err != nil {
			return nil, err
		}
	}

	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT subscription_id, MAX(subscription_name)
		FROM recommendation_results WHERE session_id = ? AND subscription_id IS NOT NULL GROUP BY subscription_id`), sessionID)
	if err != nil {
		return nil, fmt.Errorf("load subscription options for session %q: %w", sessionID, err)
	}
	seen := map[string]int{}
	for rows.Next() {
		var id string
		var name *string
		if err := rows.Scan(&id, &name); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan subscription option: %w", err)
		}
		opt := SubscriptionOption{ID: id}
		if name != nil {
			opt.Name = *name
		}
		seen[strings.ToLower(id)] = len(opts.Subscriptions)
		opts.Subscriptions = append(opts.Subscriptions, opt)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load subscription options for session %q: %w", sessionID, err)
	}
	resourceSubs, err := s.distinctValues(ctx,
		`SELECT DISTINCT subscription_id FROM resources WHERE session_id = ? AND excluded = 0 AND subscription_id IS NOT NULL`, sessionID)
	if err != nil {
		return nil, err
	}
	for _, id := range resourceSubs {
		if _, ok := seen[strings.ToLower(id)]; !ok {
			opts.Subscriptions = append(opts.Subscriptions, SubscriptionOption{ID: id})
		}
	}
	sort.Slice(opts.Subscriptions, func(i, j int) bool {
		return strings.ToLower(opts.Subscriptions[i].ID) < strings.ToLower(opts.Subscriptions[j].ID)
	})
	return opts, nil
}

// distinctValues runs a single-session-arg query returning one text column (possibly with the
// session id bound more than once for UNION queries), dropping empty values and de-duplicating
// case-insensitively.
func (s *Store) distinctValues(ctx context.Context, query, sessionID string) ([]string, error) {
	args := make([]any, strings.Count(query, "?"))
	for i := range args {
		args[i] = sessionID
	}
	rows, err := s.rdb.QueryContext(ctx, s.rebind(query), args...)
	if err != nil {
		return nil, fmt.Errorf("filter options for session %q: %w", sessionID, err)
	}
	defer func() { _ = rows.Close() }()

	seen := map[string]bool{}
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("scan filter option: %w", err)
		}
		key := strings.ToLower(v)
		if v == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("filter options for session %q: %w", sessionID, err)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}
