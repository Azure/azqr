// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package service is the transport-neutral layer between front ends (the local web API and the
// MCP server) and the session store. It defines JSON-ready DTOs, typed errors, and the
// subscription ID masking policy so every front end behaves the same.
package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/store"
	"github.com/rs/zerolog/log"
)

// Service is what every front end can ask for. Subscription IDs in returned DTOs are masked
// unless the service was created with Options.Unmask.
type Service interface {
	// ListSessions pages sessions newest first with headline counts. It first reconciles
	// sessions abandoned by a dead process.
	ListSessions(ctx context.Context, q SessionQuery) (*SessionPage, error)
	GetSession(ctx context.Context, id string) (*Session, error)
	// ResolveSessionID returns id after confirming it exists, or the most recently completed
	// session when id is empty.
	ResolveSessionID(ctx context.Context, id string) (string, error)
	Overview(ctx context.Context, id string) (*Overview, error)
	// Summary returns the persisted findings summary, or nil when none was recorded.
	Summary(ctx context.Context, id string) (*findings.Summary, error)
	QueryResources(ctx context.Context, id string, q ResourceQuery) (*ResourcePage, error)
	QueryRecommendations(ctx context.Context, id string, q RecommendationQuery) (*RecommendationPage, error)
	// GroupedRecommendations pages the recommendation results matching q's filters grouped by
	// recommendation, with distinct impacted-resource counts. q.SortBy is one of impacted,
	// impact, recommendation, category, resource_type, recommendation_id.
	GroupedRecommendations(ctx context.Context, id string, q RecommendationQuery) (*RecommendationGroupPage, error)
	// ResourceRecommendations lists the recommendations for one resource ID (masked or not).
	ResourceRecommendations(ctx context.Context, id, resourceID string) ([]Recommendation, error)
	// ResourceDetail returns one resource (ID masked or not, matched case-insensitively) with
	// its recommendation, Advisor, Defender, and Azure Policy findings. It fails with
	// ErrNotFound when the ID is neither a discovered resource nor has any finding.
	ResourceDetail(ctx context.Context, id, resourceID string) (*ResourceDetail, error)
	FilterOptions(ctx context.Context, id string) (*FilterOptions, error)
	// The following serve the additional result sources (Advisor, Defender, Azure Policy,
	// Arc-enabled SQL Server, Cost). Subscription IDs and subscription-bearing resource IDs,
	// policy IDs, and portal links are masked like every other DTO.
	QueryAdvisor(ctx context.Context, id string, q AdvisorQuery) (*AdvisorPage, error)
	QueryDefenderPlans(ctx context.Context, id string, q DefenderPlanQuery) (*DefenderPlanPage, error)
	QueryDefenderRecommendations(ctx context.Context, id string, q DefenderRecommendationQuery) (*DefenderRecommendationPage, error)
	QueryPolicy(ctx context.Context, id string, q PolicyQuery) (*PolicyPage, error)
	QueryArcSQL(ctx context.Context, id string, q ArcSQLQuery) (*ArcSQLPage, error)
	QueryCosts(ctx context.Context, id string, q CostQuery) (*CostPage, error)
	// CostSummary totals the rows matching q's filters per currency; paging and sort are ignored.
	CostSummary(ctx context.Context, id string, q CostQuery) (*CostSummary, error)
	// ListPlugins lists the plugins that can be enabled for a scan.
	ListPlugins(ctx context.Context) (*PluginList, error)
	// ListSessionPlugins lists the plugins that ran in a session with their sheets.
	ListSessionPlugins(ctx context.Context, id string) (*PluginRunList, error)
	// PluginTable returns one plugin result sheet as a generic table.
	PluginTable(ctx context.Context, id, plugin, sheet string) (*PluginTable, error)
	SourceFilterOptions(ctx context.Context, id string) (*SourceFilterOptions, error)
	Compare(ctx context.Context, sourceID, targetID string, q CompareQuery) (*Comparison, error)
	// CompareFindings lists the findings (recommendation × resource) that are new, resolved, or
	// unchanged between two sessions, with unfiltered summary counts.
	CompareFindings(ctx context.Context, sourceID, targetID string, q FindingCompareQuery) (*FindingComparison, error)
	Trend(ctx context.Context, scopeID string, limit int) ([]TrendPoint, error)
	// DeleteSession removes a session; a running session yields ErrConflict.
	DeleteSession(ctx context.Context, id string) error
	// ReportData loads the session as export-ready data. Masking follows the service option,
	// and the exporters apply it while rendering.
	ReportData(ctx context.Context, id, outputName string) (*renderers.ReportData, error)
	// LoadResourcesPage and LoadGraphResultsPage return bounded pages of store-shaped models
	// (masked per the service option) for the MCP result envelope.
	LoadResourcesPage(ctx context.Context, id string, limit, offset int) ([]*models.Resource, bool, error)
	LoadGraphResultsPage(ctx context.Context, id string, limit, offset int) ([]*models.GraphResult, bool, error)
}

// Options configure a Service.
type Options struct {
	// Unmask turns subscription ID masking off. Masking is on by default, matching the CLI.
	Unmask bool
}

// reapInterval throttles stale-session reconciliation so frequent listing stays cheap.
const reapInterval = 30 * time.Second

type impl struct {
	st   *store.Store
	mask masker

	reapMu   sync.Mutex
	lastReap time.Time
}

// New returns a Service over st and reconciles sessions abandoned by a dead process. A nil
// store yields a Service whose calls all fail with ErrUnavailable. The caller keeps ownership
// of st.
func New(st *store.Store, opts Options) Service {
	s := &impl{st: st, mask: masker{on: !opts.Unmask}}
	// New has no caller context; this is a one-off startup reconciliation.
	s.reap(context.Background(), true)
	return s
}

func (s *impl) reap(ctx context.Context, force bool) {
	if s.st == nil {
		return
	}
	s.reapMu.Lock()
	defer s.reapMu.Unlock()
	if !force && time.Since(s.lastReap) < reapInterval {
		return
	}
	s.lastReap = time.Now()
	if n, err := s.st.ReapStaleSessions(ctx, store.StaleSessionThreshold); err != nil {
		log.Warn().Err(err).Msg("service: reconciling stale sessions failed")
	} else if n > 0 {
		log.Info().Int("sessions", n).Msg("service: marked abandoned sessions as failed")
	}
}

func (s *impl) store() (*store.Store, error) {
	if s.st == nil {
		return nil, newError(ErrUnavailable, "session store unavailable")
	}
	return s.st, nil
}

func (s *impl) ListSessions(ctx context.Context, q SessionQuery) (*SessionPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	s.reap(ctx, false)
	page, err := st.ListSessionsPage(ctx, store.SessionListFilter{
		ScopeID: q.ScopeID, Status: store.SessionStatus(q.Status), Kind: store.SessionKind(q.Kind),
		Since: q.Since, Until: q.Until, SortBy: q.SortBy, SortDesc: q.SortDesc, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &SessionPage{Items: make([]SessionListItem, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, it := range page.Items {
		out.Items = append(out.Items, SessionListItem{Session: s.session(it.Session), Counts: counts(it.Counts)})
	}
	return out, nil
}

func (s *impl) GetSession(ctx context.Context, id string) (*Session, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	sess, err := st.GetSession(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	dto := s.session(sess)
	return &dto, nil
}

func (s *impl) ResolveSessionID(ctx context.Context, id string) (string, error) {
	st, err := s.store()
	if err != nil {
		return "", err
	}
	if id != "" {
		if _, err := st.GetSession(ctx, id); err != nil {
			return "", translate(fmt.Errorf("session %q not found: %w", id, err))
		}
		return id, nil
	}
	sessions, err := st.ListSessions(ctx, store.SessionFilter{Status: store.SessionStatusCompleted, Limit: 1})
	if err != nil {
		return "", fmt.Errorf("failed to find latest completed session: %w", err)
	}
	if len(sessions) == 0 {
		return "", newError(ErrNotFound, "no completed session found; run a scan first")
	}
	return sessions[0].ID, nil
}

func (s *impl) Overview(ctx context.Context, id string) (*Overview, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	sess, err := st.GetSession(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	agg, err := st.LoadSessionAggregates(ctx, id, store.DefaultTopRecommendations)
	if err != nil {
		return nil, translate(err)
	}
	runs, err := st.ListStageRuns(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	srcCounts, err := st.LoadSourceCounts(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	out := &Overview{
		Session:      s.session(sess),
		SourceCounts: sourceCounts(srcCounts),
		Aggregates: Aggregates{
			Resources: agg.Resources, ImpactedResources: agg.ImpactedResources,
			RecommendationsFound:   agg.RecommendationsFound,
			ImpactedByImpact:       toCounts(agg.ImpactedByImpact, nil),
			ImpactedByCategory:     toCounts(agg.ImpactedByCategory, nil),
			ImpactedBySubscription: toCounts(agg.ImpactedBySubscription, s.mask.subscription),
			ImpactedByType:         toCounts(agg.ImpactedByType, nil),
			ResourcesByType:        toCounts(agg.ResourcesByType, nil),
			ResourcesByLocation:    toCounts(agg.ResourcesByLocation, nil),
			TopRecommendations:     make([]TopRecommendation, 0, len(agg.TopRecommendations)),
		},
		Stages: make([]StageRun, 0, len(runs)),
	}
	for _, t := range agg.TopRecommendations {
		out.Aggregates.TopRecommendations = append(out.Aggregates.TopRecommendations, TopRecommendation(t))
	}
	for _, r := range runs {
		out.Stages = append(out.Stages, StageRun(r))
	}
	score, err := st.LoadPostureScore(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	if score != nil {
		out.Score = &PostureScore{
			Overall: score.Overall, HealthyResources: score.HealthyResources, TotalResources: score.TotalResources,
			ByCategory: make([]CategoryScore, 0, len(score.ByCategory)),
		}
		for _, c := range score.ByCategory {
			out.Score.ByCategory = append(out.Score.ByCategory, CategoryScore(c))
		}
	}
	s.addDelta(ctx, st, out, agg)
	return out, nil
}

// countOf returns the count for key, or 0 when it is absent.
func countOf(counts []store.Count, key string) int {
	for _, c := range counts {
		if c.Key == key {
			return c.Count
		}
	}
	return 0
}

// addDelta sets the previous session and the headline deltas. A previous session that fails
// to load is logged and omitted, because the overview is still useful without it.
func (s *impl) addDelta(ctx context.Context, st *store.Store, out *Overview, agg *store.SessionAggregates) {
	id := out.Session.ID
	prevID, err := st.PreviousSession(ctx, id)
	if err != nil {
		log.Warn().Err(err).Str("session", id).Msg("failed to find previous session for overview delta")
		return
	}
	if prevID == "" {
		return
	}
	prev, err := st.LoadSessionAggregates(ctx, prevID, 1)
	if err != nil {
		log.Warn().Err(err).Str("session", id).Str("previous", prevID).Msg("failed to load previous session for overview delta")
		return
	}
	out.PreviousSessionID = prevID
	out.Delta = &OverviewDelta{
		Resources:            agg.Resources - prev.Resources,
		ImpactedResources:    agg.ImpactedResources - prev.ImpactedResources,
		RecommendationsFound: agg.RecommendationsFound - prev.RecommendationsFound,
		ImpactedHigh:         countOf(agg.ImpactedByImpact, "High") - countOf(prev.ImpactedByImpact, "High"),
		ImpactedMedium:       countOf(agg.ImpactedByImpact, "Medium") - countOf(prev.ImpactedByImpact, "Medium"),
		ImpactedLow:          countOf(agg.ImpactedByImpact, "Low") - countOf(prev.ImpactedByImpact, "Low"),
	}
}

func (s *impl) Summary(ctx context.Context, id string) (*findings.Summary, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	summary, err := st.LoadSessionSummary(ctx, id)
	return summary, translate(err)
}

func (s *impl) QueryResources(ctx context.Context, id string, q ResourceQuery) (*ResourcePage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryResources(ctx, id, store.ResourceQuery{
		Type: q.Type, SubscriptionID: s.unmaskSubscriptions(ctx, st, id, q.SubscriptionID),
		ResourceGroup: q.ResourceGroup, Location: q.Location, Search: q.Search, OutOfScope: q.OutOfScope,
		SortBy: q.SortBy, SortDesc: q.SortDesc, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &ResourcePage{Items: make([]Resource, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, r := range page.Items {
		out.Items = append(out.Items, resourceDTO(s.mask.resource(r)))
	}
	return out, nil
}

func (s *impl) QueryRecommendations(ctx context.Context, id string, q RecommendationQuery) (*RecommendationPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryResults(ctx, id, store.ResultQuery{
		Impact: q.Impact, Category: q.Category, Source: q.Source, ResourceType: q.ResourceType,
		SubscriptionID: s.unmaskSubscriptions(ctx, st, id, q.SubscriptionID), ResourceGroup: q.ResourceGroup,
		RecommendationID: q.RecommendationID, ResourceID: s.unmaskResourceID(ctx, st, id, q.ResourceID),
		Search: q.Search, SortBy: q.SortBy, SortDesc: q.SortDesc, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &RecommendationPage{Items: make([]Recommendation, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, r := range page.Items {
		out.Items = append(out.Items, recommendationDTO(s.mask.graphResult(r)))
	}
	return out, nil
}

func (s *impl) GroupedRecommendations(ctx context.Context, id string, q RecommendationQuery) (*RecommendationGroupPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryResultGroups(ctx, id, store.ResultQuery{
		Impact: q.Impact, Category: q.Category, Source: q.Source, ResourceType: q.ResourceType,
		SubscriptionID: s.unmaskSubscriptions(ctx, st, id, q.SubscriptionID), ResourceGroup: q.ResourceGroup,
		RecommendationID: q.RecommendationID, ResourceID: s.unmaskResourceID(ctx, st, id, q.ResourceID),
		Search: q.Search, SortBy: q.SortBy, SortDesc: q.SortDesc, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &RecommendationGroupPage{Items: make([]RecommendationGroup, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, g := range page.Items {
		out.Items = append(out.Items, RecommendationGroup(g))
	}
	return out, nil
}

func (s *impl) ResourceRecommendations(ctx context.Context, id, resourceID string) ([]Recommendation, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	rows, err := st.ListResultsForResource(ctx, id, s.unmaskResourceID(ctx, st, id, resourceID))
	if err != nil {
		return nil, translate(err)
	}
	out := make([]Recommendation, 0, len(rows))
	for _, r := range rows {
		out = append(out, recommendationDTO(s.mask.graphResult(r)))
	}
	return out, nil
}

func (s *impl) FilterOptions(ctx context.Context, id string) (*FilterOptions, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	opts, err := st.LoadFilterOptions(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	facets, err := st.LoadFacets(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	out := &FilterOptions{
		Impacts: opts.Impacts, Categories: opts.Categories, Sources: opts.Sources,
		ResourceTypes: opts.ResourceTypes, ResourceGroups: opts.ResourceGroups, Locations: opts.Locations,
		Subscriptions: s.subscriptionOptions(opts.Subscriptions),
		Facets: Facets{
			Recommendations: RecommendationFacets{
				Impact: facetCounts(facets.Recommendations.Impact, nil), Category: facetCounts(facets.Recommendations.Category, nil),
				Source: facetCounts(facets.Recommendations.Source, nil), ResourceType: facetCounts(facets.Recommendations.ResourceType, nil),
				SubscriptionID: facetCounts(facets.Recommendations.SubscriptionID, s.mask.subscription),
				ResourceGroup:  facetCounts(facets.Recommendations.ResourceGroup, nil),
			},
			Resources: ResourceFacets{
				Type: facetCounts(facets.Resources.Type, nil), SubscriptionID: facetCounts(facets.Resources.SubscriptionID, s.mask.subscription),
				ResourceGroup: facetCounts(facets.Resources.ResourceGroup, nil), Location: facetCounts(facets.Resources.Location, nil),
			},
		},
	}
	return out, nil
}

// facetCounts converts store facet counts, applying key (for example masking) when non-nil.
func facetCounts(in []store.FacetCount, key func(string) string) []FacetCount {
	out := make([]FacetCount, 0, len(in))
	for _, c := range in {
		k := c.Key
		if key != nil {
			k = key(k)
		}
		out = append(out, FacetCount{Key: k, Count: c.Count})
	}
	return out
}

func (s *impl) Compare(ctx context.Context, sourceID, targetID string, q CompareQuery) (*Comparison, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.CompareSessionsPaged(ctx, sourceID, targetID, store.CompareQuery(q))
	if err != nil {
		return nil, translate(err)
	}
	out := &Comparison{
		SourceSessionID: page.SourceSessionID, TargetSessionID: page.TargetSessionID,
		Summary:       ComparisonSummary(page.Summary),
		ResourceTotal: page.ResourceTotal, RecommendationTotal: page.RecommendationTotal,
		Limit: page.Limit, Offset: page.Offset,
		ResourceChanges:       make([]ResourceChange, 0, len(page.ResourceChanges)),
		RecommendationChanges: make([]RecommendationChange, 0, len(page.RecommendationChanges)),
	}
	for _, c := range page.ResourceChanges {
		c.ResourceID = s.mask.resourceID(c.ResourceID)
		out.ResourceChanges = append(out.ResourceChanges, ResourceChange(c))
	}
	for _, c := range page.RecommendationChanges {
		out.RecommendationChanges = append(out.RecommendationChanges, RecommendationChange(c))
	}
	return out, nil
}

func (s *impl) CompareFindings(ctx context.Context, sourceID, targetID string, q FindingCompareQuery) (*FindingComparison, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.CompareFindings(ctx, sourceID, targetID, store.FindingCompareQuery(q))
	if err != nil {
		return nil, translate(err)
	}
	out := &FindingComparison{
		SourceSessionID: page.SourceSessionID, TargetSessionID: page.TargetSessionID,
		Summary:  FindingChangeSummary(page.Summary),
		Items:    make([]FindingChange, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore),
	}
	for _, f := range page.Items {
		f.ResourceID = s.mask.resourceID(f.ResourceID)
		out.Items = append(out.Items, FindingChange(f))
	}
	return out, nil
}

func (s *impl) Trend(ctx context.Context, scopeID string, limit int) ([]TrendPoint, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	if scopeID == "" {
		return nil, newError(ErrInvalidArgument, "scope id is required")
	}
	points, err := st.SessionTrend(ctx, scopeID, limit)
	if err != nil {
		return nil, translate(err)
	}
	out := make([]TrendPoint, 0, len(points))
	for _, p := range points {
		out = append(out, TrendPoint{
			SessionID: p.SessionID, StartedAt: p.StartedAt, Status: string(p.Status),
			Counts: SessionCounts(p.Counts), ByImpact: p.ByImpact,
		})
	}
	return out, nil
}

func (s *impl) DeleteSession(ctx context.Context, id string) error {
	st, err := s.store()
	if err != nil {
		return err
	}
	s.reap(ctx, false)
	sess, err := st.GetSession(ctx, id)
	if err != nil {
		return translate(err)
	}
	if sess.Status == store.SessionStatusRunning {
		return newError(ErrConflict, "session %q is still running", id)
	}
	return translate(st.DeleteSession(ctx, id))
}

func (s *impl) ReportData(ctx context.Context, id, outputName string) (*renderers.ReportData, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	if _, err := st.GetSession(ctx, id); err != nil {
		return nil, translate(err)
	}
	rd, err := st.LoadReportData(ctx, id, outputName, s.mask.on)
	return rd, translate(err)
}

func (s *impl) LoadResourcesPage(ctx context.Context, id string, limit, offset int) ([]*models.Resource, bool, error) {
	st, err := s.store()
	if err != nil {
		return nil, false, err
	}
	items, hasMore, err := st.LoadResourcesPage(ctx, id, limit, offset)
	if err != nil {
		return nil, false, translate(err)
	}
	for i, r := range items {
		items[i] = s.mask.resource(r)
	}
	return items, hasMore, nil
}

func (s *impl) LoadGraphResultsPage(ctx context.Context, id string, limit, offset int) ([]*models.GraphResult, bool, error) {
	st, err := s.store()
	if err != nil {
		return nil, false, err
	}
	items, hasMore, err := st.LoadGraphResultsPage(ctx, id, limit, offset)
	if err != nil {
		return nil, false, translate(err)
	}
	for i, r := range items {
		items[i] = s.mask.graphResult(r)
	}
	return items, hasMore, nil
}

// unmaskSubscriptions turns masked subscription IDs chosen from the filter options back into
// the stored IDs, loading the options at most once. Empty values are dropped; values that match
// no option are passed through.
func (s *impl) unmaskSubscriptions(ctx context.Context, st *store.Store, sessionID string, values []string) []string {
	values = NonEmpty(values...)
	if !s.mask.on || len(values) == 0 {
		return values
	}
	opts, err := st.LoadFilterOptions(ctx, sessionID)
	if err != nil {
		return values
	}
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = s.unmaskAmong(opts.Subscriptions, v)
	}
	return out
}

// unmaskAmong returns the stored ID whose masked form equals value, or value itself.
func (s *impl) unmaskAmong(subs []store.SubscriptionOption, value string) string {
	for _, sub := range subs {
		if strings.EqualFold(s.mask.subscription(sub.ID), value) {
			return sub.ID
		}
	}
	return value
}

func (s *impl) subscriptionOptions(in []store.SubscriptionOption) []SubscriptionOption {
	out := make([]SubscriptionOption, 0, len(in))
	for _, sub := range in {
		out = append(out, SubscriptionOption{ID: s.mask.subscription(sub.ID), Name: sub.Name})
	}
	return out
}

// unmaskResourceID turns a masked resource ID back into the stored ID by searching for the
// unmasked tail. Values that are not masked, or match nothing, are passed through.
func (s *impl) unmaskResourceID(ctx context.Context, st *store.Store, sessionID, value string) string {
	if !s.mask.on || !isMaskedResourceID(value) || len(value) < maskedResourceIDPrefixLength {
		return value
	}
	tail := value[maskedResourceIDPrefixLength:]
	if tail == "" {
		return value
	}
	page, err := st.QueryResources(ctx, sessionID, store.ResourceQuery{Search: tail, Limit: store.MaxResultPageSize})
	if err != nil {
		return value
	}
	for _, r := range page.Items {
		if strings.EqualFold(s.mask.resourceID(r.ID), value) {
			return r.ID
		}
	}
	return value
}

func (s *impl) session(sess *store.Session) Session {
	subs := make([]string, 0, len(sess.Params.Subscriptions))
	for _, sub := range sess.Params.Subscriptions {
		subs = append(subs, s.mask.subscription(sub))
	}
	if len(subs) == 0 {
		subs = nil
	}
	return Session{
		ID: sess.ID, Name: sess.Params.Name, Kind: string(sess.Kind), Trigger: string(sess.Trigger), Status: string(sess.Status),
		AzqrVersion: sess.AzqrVersion,
		Params: SessionParams{
			ManagementGroups: sess.Params.ManagementGroups, Subscriptions: subs,
			ResourceGroups: sess.Params.ResourceGroups, ScannerKeys: sess.Params.ScannerKeys,
			EnabledStages: sess.Params.EnabledStages,
		},
		StartedAt: sess.StartedAt, FinishedAt: sess.FinishedAt, DurationMs: sess.DurationMs,
		ErrorMessage: sess.ErrorMessage, ScopeID: sess.ScopeID, TenantID: sess.TenantID,
		HeartbeatAt: sess.HeartbeatAt,
	}
}

func counts(c *store.SessionCounts) *SessionCounts {
	if c == nil {
		return nil
	}
	out := SessionCounts(*c)
	return &out
}

func toCounts(in []store.Count, keyFn func(string) string) []Count {
	out := make([]Count, 0, len(in))
	for _, c := range in {
		key := c.Key
		if keyFn != nil {
			key = keyFn(key)
		}
		out = append(out, Count{Key: key, Count: c.Count})
	}
	return out
}

func resourceDTO(r *models.Resource) Resource {
	return Resource{
		ID: r.ID, SubscriptionID: r.SubscriptionID, ResourceGroup: r.ResourceGroup, Type: r.Type,
		Location: r.Location, Name: r.Name, SkuName: r.SkuName, SkuTier: r.SkuTier, SkuFamily: r.SkuFamily,
		SkuCapacity: r.SkuCapacity, Kind: r.Kind, Tags: r.Tags, SLA: r.SLA,
	}
}

func recommendationDTO(r *models.GraphResult) Recommendation {
	params := []string{r.Param1, r.Param2, r.Param3, r.Param4, r.Param5}
	for len(params) > 0 && params[len(params)-1] == "" {
		params = params[:len(params)-1]
	}
	if len(params) == 0 {
		params = nil
	}
	return Recommendation{
		RecommendationID: r.RecommendationID, ResourceType: r.ResourceType, Recommendation: r.Recommendation,
		LongDescription: r.LongDescription, PotentialBenefits: r.PotentialBenefits, ResourceID: r.ResourceID,
		SubscriptionID: r.SubscriptionID, SubscriptionName: r.SubscriptionName, ResourceGroup: r.ResourceGroup,
		Name: r.Name, Tags: r.Tags, Category: string(r.Category), Impact: string(r.Impact), Learn: r.Learn,
		Params: params, Source: r.Source,
	}
}
