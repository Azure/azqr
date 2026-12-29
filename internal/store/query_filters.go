// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Azure/azqr/internal/models"
)

// ErrInvalidSort is returned when a caller asks to sort by a column outside the allowlist.
var ErrInvalidSort = errors.New("invalid sort column")

// ResourceQuery filters, sorts, and pages a session's resources. Empty filter fields match
// everything. The list filters match any of their values (OR) and are AND-ed with each other.
// Type, SubscriptionID, ResourceGroup, and Location match case-insensitively (Azure
// identifiers are case-insensitive); Search is a case-insensitive substring match over id,
// name, type, resource group, and location.
type ResourceQuery struct {
	Type           []string
	SubscriptionID []string
	ResourceGroup  []string
	Location       []string
	Search         string
	// OutOfScope lists the resources excluded from the scan scope instead of the in-scope ones.
	OutOfScope bool
	// SortBy is one of: id, name, type, location, resource_group, subscription_id. Empty
	// sorts by id.
	SortBy   string
	SortDesc bool
	Limit    int
	Offset   int
}

// ResourcePage is one page of resources plus the total number of rows matching the filters.
type ResourcePage struct {
	Items   []*models.Resource
	Total   int
	HasMore bool
	Limit   int
	Offset  int
}

// ResultQuery filters, sorts, and pages a session's recommendation results. Empty filter fields
// match everything. The list filters match any of their values (OR) and are AND-ed with each
// other. Impact, Category, and Source match exactly as stored; the remaining identifier filters
// match case-insensitively. Search is a case-insensitive substring match over recommendation
// id, recommendation text, resource id, and name.
type ResultQuery struct {
	Impact           []string
	Category         []string
	Source           []string
	ResourceType     []string
	SubscriptionID   []string
	ResourceGroup    []string
	RecommendationID string
	ResourceID       string
	Search           string
	// SortBy is one of: recommendation_id, resource_id, impact, category, source,
	// resource_type, subscription_id, resource_group, name. Empty sorts by recommendation_id
	// then resource_id. Impact sorts High, Medium, Low.
	SortBy   string
	SortDesc bool
	Limit    int
	Offset   int
}

// ResultPage is one page of recommendation results plus the total matching the filters.
type ResultPage struct {
	Items   []*models.GraphResult
	Total   int
	HasMore bool
	Limit   int
	Offset  int
}

var resourceSortColumns = map[string]string{
	"":                "resource_id",
	"id":              "resource_id",
	"name":            "name",
	"type":            "type",
	"location":        "location",
	"resource_group":  "resource_group",
	"subscription_id": "subscription_id",
}

var resultSortColumns = map[string]string{
	"":                  "rr.recommendation_id",
	"recommendation_id": "rr.recommendation_id",
	"resource_id":       "rr.resource_id",
	"impact":            fmt.Sprintf(impactRank, "rc.impact"),
	"category":          "rc.category",
	"source":            "rc.source",
	"resource_type":     "rc.resource_type",
	"subscription_id":   "rr.subscription_id",
	"resource_group":    "rr.resource_group",
	"name":              "rr.name",
}

// likePattern builds a lower-cased, escaped substring pattern for use with
// `LOWER(col) LIKE ? ESCAPE '\'`, which behaves the same on SQLite and Postgres.
func likePattern(search string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.ToLower(search)) + "%"
}

// whereBuilder accumulates AND-ed conditions and their bound arguments.
type whereBuilder struct {
	conds []string
	args  []any
}

func (w *whereBuilder) equalFold(col, value string) {
	if value != "" {
		w.conds = append(w.conds, "LOWER("+col+") = ?")
		w.args = append(w.args, strings.ToLower(value))
	}
}

func (w *whereBuilder) equal(col, value string) {
	if value != "" {
		w.conds = append(w.conds, col+" = ?")
		w.args = append(w.args, value)
	}
}

// inFold adds `LOWER(col) IN (...)` over the non-empty values, or nothing when there are none.
func (w *whereBuilder) inFold(col string, values []string) {
	w.in("LOWER("+col+")", values, strings.ToLower)
}

// inExact adds `col IN (...)` over the non-empty values, or nothing when there are none.
func (w *whereBuilder) inExact(col string, values []string) {
	w.in(col, values, func(v string) string { return v })
}

func (w *whereBuilder) in(expr string, values []string, norm func(string) string) {
	marks := make([]string, 0, len(values))
	for _, v := range values {
		if v == "" {
			continue
		}
		marks = append(marks, "?")
		w.args = append(w.args, norm(v))
	}
	switch len(marks) {
	case 0:
	case 1:
		w.conds = append(w.conds, expr+" = ?")
	default:
		w.conds = append(w.conds, expr+" IN ("+strings.Join(marks, ", ")+")")
	}
}

func (w *whereBuilder) search(value string, cols ...string) {
	if value == "" {
		return
	}
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = "LOWER(COALESCE(" + c + ", '')) LIKE ? ESCAPE '\\'"
		w.args = append(w.args, likePattern(value))
	}
	w.conds = append(w.conds, "("+strings.Join(parts, " OR ")+")")
}

func (w *whereBuilder) sql() string {
	if len(w.conds) == 0 {
		return ""
	}
	return " AND " + strings.Join(w.conds, " AND ")
}

func direction(desc bool) string {
	if desc {
		return "DESC"
	}
	return "ASC"
}

// QueryResources returns one filtered, sorted page of a session's in-scope (or, with OutOfScope, excluded) resources with
// the total number of matches. Limit and Offset are clamped like LoadResourcesPage.
func (s *Store) QueryResources(ctx context.Context, sessionID string, q ResourceQuery) (*ResourcePage, error) {
	sortCol, ok := resourceSortColumns[q.SortBy]
	if !ok {
		return nil, fmt.Errorf("%w %q for resources", ErrInvalidSort, q.SortBy)
	}
	limit, offset := clampPageSize(q.Limit), clampOffset(q.Offset)

	w := &whereBuilder{}
	w.inFold("type", q.Type)
	w.inFold("subscription_id", q.SubscriptionID)
	w.inFold("resource_group", q.ResourceGroup)
	w.inFold("location", q.Location)
	w.search(q.Search, "resource_id", "name", "type", "resource_group", "location")

	excluded := 0
	if q.OutOfScope {
		excluded = 1
	}
	scope := fmt.Sprintf(" AND excluded = %d", excluded)
	base := sessionIDArgs(sessionID, w)
	var total int
	if err := s.rdb.QueryRowContext(ctx,
		s.rebind(`SELECT COUNT(*) FROM resources WHERE session_id = ?`+scope+w.sql()), base...,
	).Scan(&total); err != nil {
		return nil, fmt.Errorf("count resources for session %q: %w", sessionID, err)
	}

	order := sortCol + " " + direction(q.SortDesc)
	if sortCol != "resource_id" {
		order += ", resource_id ASC"
	}
	args := append(append([]any{}, base...), limit, offset)
	rows, err := s.rdb.QueryContext(ctx, s.rebind(resourceSelectColumns+scope+w.sql()+` ORDER BY `+order+` LIMIT ? OFFSET ?`), args...)
	if err != nil {
		return nil, fmt.Errorf("query resources for session %q: %w", sessionID, err)
	}
	items, err := collectRows(rows, scanResourceRow)
	if err != nil {
		return nil, fmt.Errorf("query resources for session %q: %w", sessionID, err)
	}
	return &ResourcePage{Items: items, Total: total, HasMore: offset+len(items) < total, Limit: limit, Offset: offset}, nil
}

func sessionIDArgs(sessionID string, w *whereBuilder) []any {
	return append([]any{sessionID}, w.args...)
}

// notSLA excludes SLA results, which report a value rather than a finding.
const notSLA = "LOWER(COALESCE(rc.category, '')) <> 'sla'"

func (q ResultQuery) where() *whereBuilder {
	w := &whereBuilder{}
	// SLA results stay out of the finding lists, like the summary counts, unless asked for by category.
	if !slices.ContainsFunc(q.Category, func(c string) bool { return strings.EqualFold(c, "sla") }) {
		w.conds = append(w.conds, notSLA)
	}
	w.inExact("rc.impact", q.Impact)
	w.inExact("rc.category", q.Category)
	w.inExact("rc.source", q.Source)
	w.inFold("rc.resource_type", q.ResourceType)
	w.inFold("rr.subscription_id", q.SubscriptionID)
	w.inFold("rr.resource_group", q.ResourceGroup)
	w.equalFold("rr.recommendation_id", q.RecommendationID)
	w.equalFold("rr.resource_id", q.ResourceID)
	w.search(q.Search, "rr.recommendation_id", "rc.recommendation", "rr.resource_id", "rr.name")
	return w
}

// QueryResults returns one filtered, sorted page of a session's recommendation results with the
// total number of matches. Limit and Offset are clamped like LoadGraphResultsPage.
func (s *Store) QueryResults(ctx context.Context, sessionID string, q ResultQuery) (*ResultPage, error) {
	sortCol, ok := resultSortColumns[q.SortBy]
	if !ok {
		return nil, fmt.Errorf("%w %q for recommendation results", ErrInvalidSort, q.SortBy)
	}
	limit, offset := clampPageSize(q.Limit), clampOffset(q.Offset)
	w := q.where()
	base := sessionIDArgs(sessionID, w)

	var total int
	if err := s.rdb.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM recommendation_results rr
		JOIN recommendation_catalog rc ON rc.recommendation_id = rr.recommendation_id AND rc.session_id = rr.session_id
		WHERE rr.session_id = ?`+w.sql()), base...).Scan(&total); err != nil {
		return nil, fmt.Errorf("count recommendation results for session %q: %w", sessionID, err)
	}

	order := sortCol + " " + direction(q.SortDesc) + ", rr.recommendation_id ASC, rr.resource_id ASC"
	args := append(append([]any{}, base...), limit, offset)
	rows, err := s.rdb.QueryContext(ctx, s.rebind(graphResultSelectColumns+w.sql()+` ORDER BY `+order+` LIMIT ? OFFSET ?`), args...)
	if err != nil {
		return nil, fmt.Errorf("query recommendation results for session %q: %w", sessionID, err)
	}
	items, err := collectRows(rows, scanGraphResultRow)
	if err != nil {
		return nil, fmt.Errorf("query recommendation results for session %q: %w", sessionID, err)
	}
	return &ResultPage{Items: items, Total: total, HasMore: offset+len(items) < total, Limit: limit, Offset: offset}, nil
}

// ListResultsForResource returns every recommendation result recorded for one resource in a
// session (matched case-insensitively), ordered by impact then recommendation id. The set is
// bounded by the number of recommendations that apply to a single resource.
func (s *Store) ListResultsForResource(ctx context.Context, sessionID, resourceID string) ([]*models.GraphResult, error) {
	w := &whereBuilder{}
	w.equalFold("rr.resource_id", resourceID)
	rows, err := s.rdb.QueryContext(ctx,
		s.rebind(graphResultSelectColumns+w.sql()+` ORDER BY `+resultSortColumns["impact"]+`, rr.recommendation_id`),
		sessionIDArgs(sessionID, w)...)
	if err != nil {
		return nil, fmt.Errorf("list results for resource %q in session %q: %w", resourceID, sessionID, err)
	}
	return collectRows(rows, scanGraphResultRow)
}
