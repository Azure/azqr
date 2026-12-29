// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"fmt"
)

// FacetCount is one filter value with the number of rows that match it.
type FacetCount struct {
	Key   string
	Count int
}

// RecommendationFacets are per-value counts over a session's recommendation results. Each count
// equals QueryResults(...).Total for the same single-value filter.
type RecommendationFacets struct {
	Impact         []FacetCount
	Category       []FacetCount
	Source         []FacetCount
	ResourceType   []FacetCount
	SubscriptionID []FacetCount
	ResourceGroup  []FacetCount
}

// ResourceFacets are per-value counts over a session's non-excluded resources. Each count equals
// QueryResources(...).Total for the same single-value filter.
type ResourceFacets struct {
	Type           []FacetCount
	SubscriptionID []FacetCount
	ResourceGroup  []FacetCount
	Location       []FacetCount
}

// Facets are the unfiltered per-value counts of a session's filterable fields.
type Facets struct {
	Recommendations RecommendationFacets
	Resources       ResourceFacets
}

// LoadFacets counts a session's recommendation results and resources by each filterable field.
// Fields matched exactly (impact, category, source) are grouped as stored; fields matched
// case-insensitively are grouped by their lower-cased value and keyed by one stored spelling, so
// the counts agree with QueryResults and QueryResources. NULL and empty values are omitted.
func (s *Store) LoadFacets(ctx context.Context, sessionID string) (*Facets, error) {
	const results = ` FROM recommendation_results rr JOIN recommendation_catalog rc
		ON rc.recommendation_id = rr.recommendation_id AND rc.session_id = rr.session_id WHERE rr.session_id = ? AND ` + notSLA
	const resources = ` FROM resources WHERE session_id = ? AND excluded = 0`
	f := &Facets{}
	queries := []struct {
		dest *[]FacetCount
		from string
		col  string
		fold bool
	}{
		{&f.Recommendations.Impact, results, "rc.impact", false},
		{&f.Recommendations.Category, results, "rc.category", false},
		{&f.Recommendations.Source, results, "rc.source", false},
		{&f.Recommendations.ResourceType, results, "rc.resource_type", true},
		{&f.Recommendations.SubscriptionID, results, "rr.subscription_id", true},
		{&f.Recommendations.ResourceGroup, results, "rr.resource_group", true},
		{&f.Resources.Type, resources, "type", true},
		{&f.Resources.SubscriptionID, resources, "subscription_id", true},
		{&f.Resources.ResourceGroup, resources, "resource_group", true},
		{&f.Resources.Location, resources, "location", true},
	}
	for _, q := range queries {
		key, group := q.col, q.col
		if q.fold {
			key, group = "MIN("+q.col+")", "LOWER("+q.col+")"
		}
		counts, err := s.facetCounts(ctx, `SELECT `+key+`, COUNT(*)`+q.from+
			` AND `+q.col+` IS NOT NULL AND `+q.col+` <> '' GROUP BY `+group+` ORDER BY 1`, sessionID)
		if err != nil {
			return nil, fmt.Errorf("facet %s for session %q: %w", q.col, sessionID, err)
		}
		*q.dest = counts
	}
	return f, nil
}

func (s *Store) facetCounts(ctx context.Context, query, sessionID string) ([]FacetCount, error) {
	rows, err := s.rdb.QueryContext(ctx, s.rebind(query), sessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []FacetCount{}
	for rows.Next() {
		var c FacetCount
		if err := rows.Scan(&c.Key, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
