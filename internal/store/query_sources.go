// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azqr/internal/models"
)

// SourcePage is one page of rows from a result source (Advisor, Defender, Policy, Arc SQL,
// Cost) plus the total number of rows matching the filters.
type SourcePage[T any] struct {
	Items   []T
	Total   int
	HasMore bool
	Limit   int
	Offset  int
}

type (
	// AdvisorPage is a page of Azure Advisor results.
	AdvisorPage = SourcePage[*models.AdvisorResult]
	// DefenderPlanPage is a page of Defender for Cloud plan results.
	DefenderPlanPage = SourcePage[*models.DefenderResult]
	// DefenderRecommendationsPage is a page of Defender for Cloud recommendations.
	DefenderRecommendationsPage = SourcePage[*models.DefenderRecommendation]
	// PolicyPage is a page of Azure Policy results.
	PolicyPage = SourcePage[*models.AzurePolicyResult]
	// ArcSQLPage is a page of Arc-enabled SQL Server results.
	ArcSQLPage = SourcePage[*models.ArcSQLResult]
	// CostPage is a page of cost results.
	CostPage = SourcePage[*models.CostResult]
)

// AdvisorQuery filters, sorts, and pages Azure Advisor results. Empty filters match everything;
// identifier filters match case-insensitively. Search is a case-insensitive substring match
// over recommendation id, description, resource id, and name. SortBy is one of
// recommendation_id, resource_id, name, type, category, impact, subscription_id (impact sorts
// High, Medium, Low); empty sorts by recommendation_id.
type AdvisorQuery struct {
	SubscriptionID string
	Category       string
	Impact         string
	Type           string
	Search         string
	SortBy         string
	SortDesc       bool
	Limit          int
	Offset         int
}

// DefenderPlanQuery filters, sorts, and pages Defender for Cloud plan statuses. SortBy is one
// of name, tier, subscription_id, subscription_name; empty sorts by name.
type DefenderPlanQuery struct {
	SubscriptionID string
	Tier           string
	Search         string
	SortBy         string
	SortDesc       bool
	Limit          int
	Offset         int
}

// DefenderRecommendationQuery filters, sorts, and pages Defender for Cloud recommendations.
// SortBy is one of recommendation_name, resource_name, resource_type, category, severity,
// subscription_id, resource_group; empty sorts by recommendation_name. Severity sorts High,
// Medium, Low.
type DefenderRecommendationQuery struct {
	SubscriptionID string
	Severity       string
	Category       string
	ResourceType   string
	Search         string
	SortBy         string
	SortDesc       bool
	Limit          int
	Offset         int
}

// PolicyQuery filters, sorts, and pages Azure Policy compliance results. Policy matches the
// policy display name. SortBy is one of resource_id, name, type, policy_name,
// compliance_state, subscription_id, resource_group, time_stamp; empty sorts by resource_id.
type PolicyQuery struct {
	SubscriptionID  string
	ComplianceState string
	Policy          string
	Type            string
	Search          string
	SortBy          string
	SortDesc        bool
	Limit           int
	Offset          int
}

// ArcSQLQuery filters, sorts, and pages Arc-enabled SQL Server results. SortBy is one of
// server, instance, status, version, edition, license, subscription_id, resource_group; empty
// sorts by server then instance.
type ArcSQLQuery struct {
	SubscriptionID string
	Status         string
	Edition        string
	Search         string
	SortBy         string
	SortDesc       bool
	Limit          int
	Offset         int
}

// CostQuery filters, sorts, and pages cost rows (one per subscription and service). SortBy is
// one of service, subscription_id, value (numeric); empty sorts by service.
type CostQuery struct {
	SubscriptionID string
	Service        string
	Search         string
	SortBy         string
	SortDesc       bool
	Limit          int
	Offset         int
}

const impactRank = `CASE %s WHEN 'High' THEN 1 WHEN 'Medium' THEN 2 WHEN 'Low' THEN 3 ELSE 4 END`

var advisorSortColumns = map[string]string{
	"": "recommendation_id", "recommendation_id": "recommendation_id", "resource_id": "resource_id",
	"name": "name", "type": "type", "category": "category", "subscription_id": "subscription_id",
	"impact": fmt.Sprintf(impactRank, "impact"),
}

var defenderPlanSortColumns = map[string]string{
	"": "name", "name": "name", "tier": "tier", "subscription_id": "subscription_id",
	"subscription_name": "subscription_name",
}

var defenderRecommendationSortColumns = map[string]string{
	"": "recommendation_name", "recommendation_name": "recommendation_name", "resource_name": "resource_name",
	"resource_type": "resource_type", "category": "category", "subscription_id": "subscription_id",
	"resource_group": "resource_group_name",
	"severity":       fmt.Sprintf(impactRank, "recommendation_severity"),
}

var policySortColumns = map[string]string{
	"": "resource_id", "resource_id": "resource_id", "name": "name", "type": "type",
	"policy_name": "policy_display_name", "compliance_state": "compliance_state",
	"subscription_id": "subscription_id", "resource_group": "resource_group_name", "time_stamp": "time_stamp",
}

var arcSQLSortColumns = map[string]string{
	"": "azure_arc_server", "server": "azure_arc_server", "instance": "sql_instance", "status": "status",
	"version": "version", "edition": "edition", "license": "license", "subscription_id": "subscription_id",
	"resource_group": "resource_group",
}

var costSortColumns = map[string]string{
	"": "service_name", "service": "service_name", "subscription_id": "subscription_id",
	"value": "CAST(NULLIF(value, '') AS NUMERIC)",
}

// sourceSpec describes one result table for queryPage. tieBreak lists the primary-key columns
// that make the order deterministic.
type sourceSpec[T any] struct {
	label    string
	table    string
	columns  string
	sorts    map[string]string
	tieBreak string
	scan     func(*sql.Rows) (T, error)
}

func queryPage[T any](ctx context.Context, s *Store, spec sourceSpec[T], sessionID string, w *whereBuilder,
	sortBy string, desc bool, limit, offset int) (*SourcePage[T], error) {
	sortCol, ok := spec.sorts[sortBy]
	if !ok {
		return nil, fmt.Errorf("%w %q for %s", ErrInvalidSort, sortBy, spec.label)
	}
	limit, offset = clampPageSize(limit), clampOffset(offset)
	base := sessionIDArgs(sessionID, w)

	var total int
	if err := s.rdb.QueryRowContext(ctx,
		s.rebind(`SELECT COUNT(*) FROM `+spec.table+` WHERE session_id = ?`+w.sql()), base...,
	).Scan(&total); err != nil {
		return nil, fmt.Errorf("count %s for session %q: %w", spec.label, sessionID, err)
	}

	args := append(append([]any{}, base...), limit, offset)
	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT `+spec.columns+` FROM `+spec.table+` WHERE session_id = ?`+w.sql()+
		` ORDER BY `+sortCol+` `+direction(desc)+`, `+spec.tieBreak+` LIMIT ? OFFSET ?`), args...)
	if err != nil {
		return nil, fmt.Errorf("query %s for session %q: %w", spec.label, sessionID, err)
	}
	items, err := collectRows(rows, spec.scan)
	if err != nil {
		return nil, fmt.Errorf("query %s for session %q: %w", spec.label, sessionID, err)
	}
	return &SourcePage[T]{Items: items, Total: total, HasMore: offset+len(items) < total, Limit: limit, Offset: offset}, nil
}

var advisorSpec = sourceSpec[*models.AdvisorResult]{
	label: "advisor results", table: "advisor_results", sorts: advisorSortColumns,
	columns:  `recommendation_id, resource_id, subscription_id, subscription_name, type, name, category, impact, description`,
	tieBreak: "recommendation_id ASC, resource_id ASC",
	scan: func(r *sql.Rows) (*models.AdvisorResult, error) {
		var a models.AdvisorResult
		err := r.Scan(&a.RecommendationID, &a.ResourceID, &a.SubscriptionID, &a.SubscriptionName,
			&a.Type, &a.Name, &a.Category, &a.Impact, &a.Description)
		return &a, err
	},
}

var defenderPlanSpec = sourceSpec[*models.DefenderResult]{
	label: "defender plans", table: "defender_results", sorts: defenderPlanSortColumns,
	columns:  `subscription_id, subscription_name, name, tier`,
	tieBreak: "subscription_id ASC, name ASC",
	scan: func(r *sql.Rows) (*models.DefenderResult, error) {
		var d models.DefenderResult
		err := r.Scan(&d.SubscriptionID, &d.SubscriptionName, &d.Name, &d.Tier)
		return &d, err
	},
}

var defenderRecommendationSpec = sourceSpec[*models.DefenderRecommendation]{
	label: "defender recommendations", table: "defender_recommendations", sorts: defenderRecommendationSortColumns,
	columns: `resource_id, recommendation_name, subscription_id, subscription_name, resource_group_name,
		resource_type, resource_name, category, recommendation_severity, action_description,
		remediation_description, az_portal_link`,
	tieBreak: "recommendation_name ASC, resource_id ASC",
	scan: func(r *sql.Rows) (*models.DefenderRecommendation, error) {
		var d models.DefenderRecommendation
		err := r.Scan(&d.ResourceID, &d.RecommendationName, &d.SubscriptionID, &d.SubscriptionName,
			&d.ResourceGroupName, &d.ResourceType, &d.ResourceName, &d.Category, &d.RecommendationSeverity,
			&d.ActionDescription, &d.RemediationDescription, &d.AzPortalLink)
		return &d, err
	},
}

var policySpec = sourceSpec[*models.AzurePolicyResult]{
	label: "azure policy results", table: "azure_policy_results", sorts: policySortColumns,
	columns: `resource_id, policy_assignment_id, subscription_id, subscription_name, policy_display_name,
		policy_description, compliance_state, type, name, resource_group_name, time_stamp,
		policy_definition_name, policy_definition_id, policy_assignment_name`,
	tieBreak: "resource_id ASC, policy_assignment_id ASC",
	scan: func(r *sql.Rows) (*models.AzurePolicyResult, error) {
		var p models.AzurePolicyResult
		err := r.Scan(&p.ResourceID, &p.PolicyAssignmentID, &p.SubscriptionID, &p.SubscriptionName,
			&p.PolicyDisplayName, &p.PolicyDescription, &p.ComplianceState, &p.Type, &p.Name,
			&p.ResourceGroupName, &p.TimeStamp, &p.PolicyDefinitionName, &p.PolicyDefinitionID,
			&p.PolicyAssignmentName)
		return &p, err
	},
}

var arcSQLSpec = sourceSpec[*models.ArcSQLResult]{
	label: "arc sql results", table: "arc_sql_results", sorts: arcSQLSortColumns,
	columns: `azure_arc_server, sql_instance, subscription_id, subscription_name, status, resource_group,
		version, build, patch_level, edition, v_cores, license, dps_status, tel_status, defender_status`,
	tieBreak: "azure_arc_server ASC, sql_instance ASC",
	scan: func(r *sql.Rows) (*models.ArcSQLResult, error) {
		var a models.ArcSQLResult
		err := r.Scan(&a.AzureArcServer, &a.SQLInstance, &a.SubscriptionID, &a.SubscriptionName,
			&a.Status, &a.ResourceGroup, &a.Version, &a.Build, &a.PatchLevel, &a.Edition, &a.VCores,
			&a.License, &a.DPSStatus, &a.TELStatus, &a.DefenderStatus)
		return &a, err
	},
}

var costSpec = sourceSpec[*models.CostResult]{
	label: "cost results", table: "cost_results", sorts: costSortColumns,
	columns:  `subscription_id, service_name, subscription_name, value, currency, from_date, to_date`,
	tieBreak: "subscription_id ASC, service_name ASC",
	scan: func(r *sql.Rows) (*models.CostResult, error) {
		var c models.CostResult
		var from, to string
		if err := r.Scan(&c.SubscriptionID, &c.ServiceName, &c.SubscriptionName, &c.Value, &c.Currency, &from, &to); err != nil {
			return nil, err
		}
		c.From, c.To = parseStoredTime(from), parseStoredTime(to)
		return &c, nil
	},
}

// parseStoredTime parses a stored RFC 3339 timestamp, returning the zero time when it is empty
// or malformed.
func parseStoredTime(raw string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}
	}
	return t
}

// QueryAdvisor returns one filtered, sorted page of a session's Advisor results.
func (s *Store) QueryAdvisor(ctx context.Context, sessionID string, q AdvisorQuery) (*AdvisorPage, error) {
	w := &whereBuilder{}
	w.equalFold("subscription_id", q.SubscriptionID)
	w.equalFold("category", q.Category)
	w.equalFold("impact", q.Impact)
	w.equalFold("type", q.Type)
	w.search(q.Search, "recommendation_id", "description", "resource_id", "name")
	return queryPage(ctx, s, advisorSpec, sessionID, w, q.SortBy, q.SortDesc, q.Limit, q.Offset)
}

// QueryDefenderPlans returns one filtered, sorted page of a session's Defender plan statuses.
func (s *Store) QueryDefenderPlans(ctx context.Context, sessionID string, q DefenderPlanQuery) (*DefenderPlanPage, error) {
	w := &whereBuilder{}
	w.equalFold("subscription_id", q.SubscriptionID)
	w.equalFold("tier", q.Tier)
	w.search(q.Search, "name", "subscription_name")
	return queryPage(ctx, s, defenderPlanSpec, sessionID, w, q.SortBy, q.SortDesc, q.Limit, q.Offset)
}

// QueryDefenderRecommendations returns one filtered, sorted page of a session's Defender
// recommendations.
func (s *Store) QueryDefenderRecommendations(ctx context.Context, sessionID string, q DefenderRecommendationQuery) (*DefenderRecommendationsPage, error) {
	w := &whereBuilder{}
	w.equalFold("subscription_id", q.SubscriptionID)
	w.equalFold("recommendation_severity", q.Severity)
	w.equalFold("category", q.Category)
	w.equalFold("resource_type", q.ResourceType)
	w.search(q.Search, "recommendation_name", "resource_name", "resource_id", "action_description")
	return queryPage(ctx, s, defenderRecommendationSpec, sessionID, w, q.SortBy, q.SortDesc, q.Limit, q.Offset)
}

// QueryPolicy returns one filtered, sorted page of a session's Azure Policy results.
func (s *Store) QueryPolicy(ctx context.Context, sessionID string, q PolicyQuery) (*PolicyPage, error) {
	w := &whereBuilder{}
	w.equalFold("subscription_id", q.SubscriptionID)
	w.equalFold("compliance_state", q.ComplianceState)
	w.equalFold("policy_display_name", q.Policy)
	w.equalFold("type", q.Type)
	w.search(q.Search, "policy_display_name", "policy_assignment_name", "resource_id", "name")
	return queryPage(ctx, s, policySpec, sessionID, w, q.SortBy, q.SortDesc, q.Limit, q.Offset)
}

// QueryArcSQL returns one filtered, sorted page of a session's Arc-enabled SQL Server results.
func (s *Store) QueryArcSQL(ctx context.Context, sessionID string, q ArcSQLQuery) (*ArcSQLPage, error) {
	w := &whereBuilder{}
	w.equalFold("subscription_id", q.SubscriptionID)
	w.equalFold("status", q.Status)
	w.equalFold("edition", q.Edition)
	w.search(q.Search, "azure_arc_server", "sql_instance", "version", "resource_group")
	return queryPage(ctx, s, arcSQLSpec, sessionID, w, q.SortBy, q.SortDesc, q.Limit, q.Offset)
}

func (q CostQuery) where() *whereBuilder {
	w := &whereBuilder{}
	w.equalFold("subscription_id", q.SubscriptionID)
	w.equalFold("service_name", q.Service)
	w.search(q.Search, "service_name", "subscription_name")
	return w
}

// QueryCosts returns one filtered, sorted page of a session's cost rows.
func (s *Store) QueryCosts(ctx context.Context, sessionID string, q CostQuery) (*CostPage, error) {
	return queryPage(ctx, s, costSpec, sessionID, q.where(), q.SortBy, q.SortDesc, q.Limit, q.Offset)
}

// CostBucket is the total cost of one subscription or service.
type CostBucket struct {
	Key   string
	Name  string
	Total float64
}

// CostSummary totals the cost rows of one currency. Totals are never mixed across currencies.
type CostSummary struct {
	Currency       string
	Total          float64
	From           time.Time
	To             time.Time
	BySubscription []CostBucket
	ByService      []CostBucket
}

// LoadCostSummary totals the cost rows matching q's filters per currency (largest total first),
// with per-subscription and per-service buckets (largest first). Paging and sort fields of q
// are ignored.
func (s *Store) LoadCostSummary(ctx context.Context, sessionID string, q CostQuery) ([]CostSummary, error) {
	w := q.where()
	rows, err := s.rdb.QueryContext(ctx, s.rebind(`SELECT subscription_id, subscription_name, service_name, value, currency,
		from_date, to_date FROM cost_results WHERE session_id = ?`+w.sql()), sessionIDArgs(sessionID, w)...)
	if err != nil {
		return nil, fmt.Errorf("load cost summary for session %q: %w", sessionID, err)
	}
	defer func() { _ = rows.Close() }()

	type totals struct {
		summary *CostSummary
		subs    map[string]*CostBucket
		svcs    map[string]*CostBucket
	}
	byCurrency := map[string]*totals{}
	for rows.Next() {
		var subID, subName, service, value, currency, fromRaw, toRaw string
		if err := rows.Scan(&subID, &subName, &service, &value, &currency, &fromRaw, &toRaw); err != nil {
			return nil, fmt.Errorf("scan cost summary row: %w", err)
		}
		t := byCurrency[currency]
		if t == nil {
			t = &totals{summary: &CostSummary{Currency: currency}, subs: map[string]*CostBucket{}, svcs: map[string]*CostBucket{}}
			byCurrency[currency] = t
		}
		amount := parseCostValue(value)
		t.summary.Total += amount
		addToBucket(t.subs, strings.ToLower(subID), subID, subName, amount)
		addToBucket(t.svcs, strings.ToLower(service), service, "", amount)
		if from := parseStoredTime(fromRaw); !from.IsZero() && (t.summary.From.IsZero() || from.Before(t.summary.From)) {
			t.summary.From = from
		}
		if to := parseStoredTime(toRaw); to.After(t.summary.To) {
			t.summary.To = to
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load cost summary for session %q: %w", sessionID, err)
	}

	out := make([]CostSummary, 0, len(byCurrency))
	for _, t := range byCurrency {
		t.summary.BySubscription = sortedBuckets(t.subs)
		t.summary.ByService = sortedBuckets(t.svcs)
		out = append(out, *t.summary)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Currency < out[j].Currency
	})
	return out, nil
}

func addToBucket(m map[string]*CostBucket, key, display, name string, amount float64) {
	b := m[key]
	if b == nil {
		b = &CostBucket{Key: display, Name: name}
		m[key] = b
	}
	if b.Name == "" {
		b.Name = name
	}
	b.Total += amount
}

func sortedBuckets(m map[string]*CostBucket) []CostBucket {
	out := make([]CostBucket, 0, len(m))
	for _, b := range m {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// SourceCounts are the row counts of each result source in a session.
type SourceCounts struct {
	Advisor                 int
	DefenderPlans           int
	DefenderRecommendations int
	Policy                  int
	ArcSQL                  int
	Cost                    int
	Plugins                 int
}

// LoadSourceCounts counts a session's rows in each result source.
func (s *Store) LoadSourceCounts(ctx context.Context, sessionID string) (*SourceCounts, error) {
	var c SourceCounts
	err := s.rdb.QueryRowContext(ctx, s.rebind(`SELECT
		(SELECT COUNT(*) FROM advisor_results WHERE session_id = ?),
		(SELECT COUNT(*) FROM defender_results WHERE session_id = ?),
		(SELECT COUNT(*) FROM defender_recommendations WHERE session_id = ?),
		(SELECT COUNT(*) FROM azure_policy_results WHERE session_id = ?),
		(SELECT COUNT(*) FROM arc_sql_results WHERE session_id = ?),
		(SELECT COUNT(*) FROM cost_results WHERE session_id = ?),
		(SELECT COUNT(*) FROM plugin_result_rows WHERE session_id = ?)
			+ (SELECT COUNT(*) FROM plugin_executions WHERE session_id = ? AND status = 'partial')`),
		sessionID, sessionID, sessionID, sessionID, sessionID, sessionID, sessionID, sessionID,
	).Scan(&c.Advisor, &c.DefenderPlans, &c.DefenderRecommendations, &c.Policy, &c.ArcSQL, &c.Cost, &c.Plugins)
	if err != nil {
		return nil, fmt.Errorf("count source results for session %q: %w", sessionID, err)
	}
	return &c, nil
}

// SourceOptions are the distinct values a UI can offer in filter dropdowns for the result
// sources of one session.
type SourceOptions struct {
	Subscriptions         []SubscriptionOption
	AdvisorCategories     []string
	AdvisorImpacts        []string
	AdvisorTypes          []string
	DefenderTiers         []string
	DefenderSeverities    []string
	DefenderCategories    []string
	DefenderResourceTypes []string
	PolicyStates          []string
	PolicyNames           []string
	PolicyTypes           []string
	ArcStatuses           []string
	ArcEditions           []string
	CostServices          []string
}

const sourceSubscriptionsQuery = `SELECT subscription_id, subscription_name FROM advisor_results WHERE session_id = ?
	UNION ALL SELECT subscription_id, subscription_name FROM defender_results WHERE session_id = ?
	UNION ALL SELECT subscription_id, subscription_name FROM defender_recommendations WHERE session_id = ?
	UNION ALL SELECT subscription_id, subscription_name FROM azure_policy_results WHERE session_id = ?
	UNION ALL SELECT subscription_id, subscription_name FROM arc_sql_results WHERE session_id = ?
	UNION ALL SELECT subscription_id, subscription_name FROM cost_results WHERE session_id = ?`

// LoadSourceOptions returns the distinct filter values present in a session's result sources.
func (s *Store) LoadSourceOptions(ctx context.Context, sessionID string) (*SourceOptions, error) {
	opts := &SourceOptions{}
	single := []struct {
		dest  *[]string
		table string
		col   string
	}{
		{&opts.AdvisorCategories, "advisor_results", "category"},
		{&opts.AdvisorImpacts, "advisor_results", "impact"},
		{&opts.AdvisorTypes, "advisor_results", "type"},
		{&opts.DefenderTiers, "defender_results", "tier"},
		{&opts.DefenderSeverities, "defender_recommendations", "recommendation_severity"},
		{&opts.DefenderCategories, "defender_recommendations", "category"},
		{&opts.DefenderResourceTypes, "defender_recommendations", "resource_type"},
		{&opts.PolicyStates, "azure_policy_results", "compliance_state"},
		{&opts.PolicyNames, "azure_policy_results", "policy_display_name"},
		{&opts.PolicyTypes, "azure_policy_results", "type"},
		{&opts.ArcStatuses, "arc_sql_results", "status"},
		{&opts.ArcEditions, "arc_sql_results", "edition"},
		{&opts.CostServices, "cost_results", "service_name"},
	}
	var err error
	for _, q := range single {
		*q.dest, err = s.distinctValues(ctx,
			`SELECT DISTINCT `+q.col+` FROM `+q.table+` WHERE session_id = ? AND `+q.col+` IS NOT NULL`, sessionID)
		if err != nil {
			return nil, err
		}
	}
	opts.Subscriptions, err = s.LoadSourceSubscriptions(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	return opts, nil
}

// LoadSourceSubscriptions returns the distinct subscriptions (with names when known) present
// in a session's result sources, ordered by id.
func (s *Store) LoadSourceSubscriptions(ctx context.Context, sessionID string) ([]SubscriptionOption, error) {
	args := make([]any, strings.Count(sourceSubscriptionsQuery, "?"))
	for i := range args {
		args[i] = sessionID
	}
	rows, err := s.rdb.QueryContext(ctx, s.rebind(sourceSubscriptionsQuery), args...)
	if err != nil {
		return nil, fmt.Errorf("load source subscriptions for session %q: %w", sessionID, err)
	}
	defer func() { _ = rows.Close() }()

	index := map[string]int{}
	out := []SubscriptionOption{}
	for rows.Next() {
		var id, name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan source subscription: %w", err)
		}
		if id.String == "" {
			continue
		}
		key := strings.ToLower(id.String)
		i, seen := index[key]
		if !seen {
			index[key] = len(out)
			out = append(out, SubscriptionOption{ID: id.String, Name: name.String})
		} else if out[i].Name == "" {
			out[i].Name = name.String
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load source subscriptions for session %q: %w", sessionID, err)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID) })
	return out, nil
}

// parseCostValue parses a stored cost amount; unparsable values count as zero.
func parseCostValue(raw string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0
	}
	return v
}
