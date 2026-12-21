// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"regexp"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/store"
)

var embeddedSubscriptionPattern = regexp.MustCompile(
	`(?i)(/subscriptions/)([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)

// embedded masks every /subscriptions/{id} occurrence inside free-form values such as policy
// assignment IDs and portal links, which the plain resource ID masking does not reach.
func (m masker) embedded(s string) string {
	if !m.on || s == "" {
		return s
	}
	return embeddedSubscriptionPattern.ReplaceAllStringFunc(s, func(match string) string {
		return resourceIDPrefix + m.subscription(match[len(resourceIDPrefix):])
	})
}

func (s *impl) QueryAdvisor(ctx context.Context, id string, q AdvisorQuery) (*AdvisorPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryAdvisor(ctx, id, store.AdvisorQuery{
		SubscriptionID: s.unmaskSourceSubscription(ctx, st, id, q.SubscriptionID), Category: q.Category,
		Impact: q.Impact, Type: q.Type, Search: q.Search, SortBy: q.SortBy, SortDesc: q.SortDesc,
		Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &AdvisorPage{Items: make([]AdvisorRecommendation, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, a := range page.Items {
		out.Items = append(out.Items, s.mask.advisor(a))
	}
	return out, nil
}

func (s *impl) QueryDefenderPlans(ctx context.Context, id string, q DefenderPlanQuery) (*DefenderPlanPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryDefenderPlans(ctx, id, store.DefenderPlanQuery{
		SubscriptionID: s.unmaskSourceSubscription(ctx, st, id, q.SubscriptionID), Tier: q.Tier, Search: q.Search,
		SortBy: q.SortBy, SortDesc: q.SortDesc, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &DefenderPlanPage{Items: make([]DefenderPlan, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, d := range page.Items {
		out.Items = append(out.Items, DefenderPlan{
			SubscriptionID: s.mask.subscription(d.SubscriptionID), SubscriptionName: d.SubscriptionName,
			Name: d.Name, Tier: d.Tier,
		})
	}
	return out, nil
}

func (s *impl) QueryDefenderRecommendations(ctx context.Context, id string, q DefenderRecommendationQuery) (*DefenderRecommendationPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryDefenderRecommendations(ctx, id, store.DefenderRecommendationQuery{
		SubscriptionID: s.unmaskSourceSubscription(ctx, st, id, q.SubscriptionID), Severity: q.Severity,
		Category: q.Category, ResourceType: q.ResourceType, Search: q.Search, SortBy: q.SortBy,
		SortDesc: q.SortDesc, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &DefenderRecommendationPage{Items: make([]DefenderRecommendation, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, d := range page.Items {
		out.Items = append(out.Items, s.mask.defenderRecommendation(d))
	}
	return out, nil
}

func (s *impl) QueryPolicy(ctx context.Context, id string, q PolicyQuery) (*PolicyPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryPolicy(ctx, id, store.PolicyQuery{
		SubscriptionID: s.unmaskSourceSubscription(ctx, st, id, q.SubscriptionID), ComplianceState: q.ComplianceState,
		Policy: q.Policy, Type: q.Type, Search: q.Search, SortBy: q.SortBy, SortDesc: q.SortDesc,
		Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &PolicyPage{Items: make([]PolicyResult, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, p := range page.Items {
		out.Items = append(out.Items, s.mask.policy(p))
	}
	return out, nil
}

func (s *impl) QueryArcSQL(ctx context.Context, id string, q ArcSQLQuery) (*ArcSQLPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryArcSQL(ctx, id, store.ArcSQLQuery{
		SubscriptionID: s.unmaskSourceSubscription(ctx, st, id, q.SubscriptionID), Status: q.Status,
		Edition: q.Edition, Search: q.Search, SortBy: q.SortBy, SortDesc: q.SortDesc,
		Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &ArcSQLPage{Items: make([]ArcSQLInstance, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, a := range page.Items {
		out.Items = append(out.Items, ArcSQLInstance{
			AzureArcServer: a.AzureArcServer, SQLInstance: a.SQLInstance,
			SubscriptionID: s.mask.subscription(a.SubscriptionID), SubscriptionName: a.SubscriptionName,
			ResourceGroup: a.ResourceGroup, Status: a.Status, Version: a.Version, Build: a.Build,
			PatchLevel: a.PatchLevel, Edition: a.Edition, VCores: a.VCores, License: a.License,
			DpsStatus: a.DPSStatus, TelStatus: a.TELStatus, DefenderStatus: a.DefenderStatus,
		})
	}
	return out, nil
}

func (s *impl) QueryCosts(ctx context.Context, id string, q CostQuery) (*CostPage, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	page, err := st.QueryCosts(ctx, id, store.CostQuery{
		SubscriptionID: s.unmaskSourceSubscription(ctx, st, id, q.SubscriptionID), Service: q.Service,
		Search: q.Search, SortBy: q.SortBy, SortDesc: q.SortDesc, Limit: q.Limit, Offset: q.Offset,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &CostPage{Items: make([]CostItem, 0, len(page.Items)),
		PageMeta: newPageMeta(page.Total, page.Limit, page.Offset, page.HasMore)}
	for _, c := range page.Items {
		out.Items = append(out.Items, CostItem{
			SubscriptionID: s.mask.subscription(c.SubscriptionID), SubscriptionName: c.SubscriptionName,
			ServiceName: c.ServiceName, Value: c.Value, Currency: c.Currency,
			From: timePtr(c.From), To: timePtr(c.To),
		})
	}
	return out, nil
}

func (s *impl) CostSummary(ctx context.Context, id string, q CostQuery) (*CostSummary, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	sums, err := st.LoadCostSummary(ctx, id, store.CostQuery{
		SubscriptionID: s.unmaskSourceSubscription(ctx, st, id, q.SubscriptionID), Service: q.Service, Search: q.Search,
	})
	if err != nil {
		return nil, translate(err)
	}
	out := &CostSummary{Currencies: make([]CostTotals, 0, len(sums))}
	for _, c := range sums {
		t := CostTotals{
			Currency: c.Currency, Total: c.Total, From: timePtr(c.From), To: timePtr(c.To),
			BySubscription: make([]CostBucket, 0, len(c.BySubscription)),
			ByService:      make([]CostBucket, 0, len(c.ByService)),
		}
		for _, b := range c.BySubscription {
			t.BySubscription = append(t.BySubscription, CostBucket{Key: s.mask.subscription(b.Key), Name: b.Name, Total: b.Total})
		}
		for _, b := range c.ByService {
			t.ByService = append(t.ByService, CostBucket{Key: b.Key, Name: b.Name, Total: b.Total})
		}
		out.Currencies = append(out.Currencies, t)
	}
	return out, nil
}

func (s *impl) SourceFilterOptions(ctx context.Context, id string) (*SourceFilterOptions, error) {
	st, err := s.store()
	if err != nil {
		return nil, err
	}
	opts, err := st.LoadSourceOptions(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	out := &SourceFilterOptions{
		Subscriptions:      s.subscriptionOptions(opts.Subscriptions),
		AdvisorCategories:  opts.AdvisorCategories,
		AdvisorImpacts:     opts.AdvisorImpacts,
		AdvisorTypes:       opts.AdvisorTypes,
		DefenderTiers:      opts.DefenderTiers,
		DefenderSeverities: opts.DefenderSeverities, DefenderCategories: opts.DefenderCategories,
		DefenderResourceTypes: opts.DefenderResourceTypes,
		PolicyStates:          opts.PolicyStates, PolicyNames: opts.PolicyNames, PolicyTypes: opts.PolicyTypes,
		ArcStatuses: opts.ArcStatuses, ArcEditions: opts.ArcEditions, CostServices: opts.CostServices,
	}
	return out, nil
}

// unmaskSourceSubscription turns one masked subscription ID back into the stored ID, matching
// against the subscriptions of the additional result sources.
func (s *impl) unmaskSourceSubscription(ctx context.Context, st *store.Store, sessionID, value string) string {
	if !s.mask.on || value == "" {
		return value
	}
	subs, err := st.LoadSourceSubscriptions(ctx, sessionID)
	if err != nil {
		return value
	}
	return s.unmaskAmong(subs, value)
}

func sourceCounts(c *store.SourceCounts) SourceCounts {
	return SourceCounts(*c)
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// advisor maps an Advisor row to its DTO, masking subscription IDs.
func (m masker) advisor(a *models.AdvisorResult) AdvisorRecommendation {
	return AdvisorRecommendation{
		RecommendationID: a.RecommendationID, ResourceID: m.embedded(a.ResourceID),
		SubscriptionID: m.subscription(a.SubscriptionID), SubscriptionName: a.SubscriptionName,
		Type: a.Type, Name: a.Name, Category: a.Category, Impact: a.Impact, Description: a.Description,
	}
}

// defenderRecommendation maps a Defender recommendation row to its DTO, masking subscription IDs
// in the IDs and the portal link.
func (m masker) defenderRecommendation(d *models.DefenderRecommendation) DefenderRecommendation {
	return DefenderRecommendation{
		RecommendationName: d.RecommendationName, ResourceID: m.embedded(d.ResourceID),
		SubscriptionID: m.subscription(d.SubscriptionID), SubscriptionName: d.SubscriptionName,
		ResourceGroup: d.ResourceGroupName, ResourceType: d.ResourceType, ResourceName: d.ResourceName,
		Category: d.Category, Severity: d.RecommendationSeverity, ActionDescription: d.ActionDescription,
		RemediationDescription: d.RemediationDescription, PortalLink: m.embedded(d.AzPortalLink),
	}
}

// policy maps an Azure Policy row to its DTO, masking subscription IDs in every ID field.
func (m masker) policy(p *models.AzurePolicyResult) PolicyResult {
	return PolicyResult{
		ResourceID: m.embedded(p.ResourceID), SubscriptionID: m.subscription(p.SubscriptionID),
		SubscriptionName: p.SubscriptionName, ResourceGroup: p.ResourceGroupName, Type: p.Type, Name: p.Name,
		PolicyDisplayName: p.PolicyDisplayName, PolicyDescription: p.PolicyDescription,
		ComplianceState: p.ComplianceState, TimeStamp: p.TimeStamp, PolicyDefinitionName: p.PolicyDefinitionName,
		PolicyDefinitionID: m.embedded(p.PolicyDefinitionID), PolicyAssignmentName: p.PolicyAssignmentName,
		PolicyAssignmentID: m.embedded(p.PolicyAssignmentID),
	}
}
