// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"net/http"
	"net/url"

	"github.com/Azure/azqr/internal/service"
)

// listParams are the sort and paging parameters every result source list accepts.
type listParams struct {
	SortBy   string
	SortDesc bool
	Limit    int
	Offset   int
}

func parseListParams(q url.Values) (listParams, error) {
	p := listParams{SortBy: q.Get("sortBy")}
	var err error
	if p.SortDesc, err = boolParam(q, "sortDesc"); err != nil {
		return p, err
	}
	if p.Limit, err = intParam(q, "limit"); err != nil {
		return p, err
	}
	p.Offset, err = intParam(q, "offset")
	return p, err
}

// serveList parses the list parameters, runs query, and writes the page or the mapped error.
func serveList[T any](w http.ResponseWriter, r *http.Request, query func(id string, p listParams) (T, error)) {
	p, err := parseListParams(r.URL.Query())
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	page, err := query(r.PathValue("id"), p)
	writeResult(w, page, err)
}

func (s *Server) handleAdvisor(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	serveList(w, r, func(id string, p listParams) (*service.AdvisorPage, error) {
		return s.cfg.Service.QueryAdvisor(r.Context(), id, service.AdvisorQuery{
			SubscriptionID: q.Get("subscriptionId"), Category: q.Get("category"), Impact: q.Get("impact"),
			Type: q.Get("type"), Search: q.Get("search"),
			SortBy: p.SortBy, SortDesc: p.SortDesc, Limit: p.Limit, Offset: p.Offset,
		})
	})
}

func (s *Server) handleDefenderPlans(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	serveList(w, r, func(id string, p listParams) (*service.DefenderPlanPage, error) {
		return s.cfg.Service.QueryDefenderPlans(r.Context(), id, service.DefenderPlanQuery{
			SubscriptionID: q.Get("subscriptionId"), Tier: q.Get("tier"), Search: q.Get("search"),
			SortBy: p.SortBy, SortDesc: p.SortDesc, Limit: p.Limit, Offset: p.Offset,
		})
	})
}

func (s *Server) handleDefenderRecommendations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	serveList(w, r, func(id string, p listParams) (*service.DefenderRecommendationPage, error) {
		return s.cfg.Service.QueryDefenderRecommendations(r.Context(), id, service.DefenderRecommendationQuery{
			SubscriptionID: q.Get("subscriptionId"), Severity: q.Get("severity"), Category: q.Get("category"),
			ResourceType: q.Get("resourceType"), Search: q.Get("search"),
			SortBy: p.SortBy, SortDesc: p.SortDesc, Limit: p.Limit, Offset: p.Offset,
		})
	})
}

func (s *Server) handlePolicy(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	serveList(w, r, func(id string, p listParams) (*service.PolicyPage, error) {
		return s.cfg.Service.QueryPolicy(r.Context(), id, service.PolicyQuery{
			SubscriptionID: q.Get("subscriptionId"), ComplianceState: q.Get("complianceState"),
			Policy: q.Get("policy"), Type: q.Get("type"), Search: q.Get("search"),
			SortBy: p.SortBy, SortDesc: p.SortDesc, Limit: p.Limit, Offset: p.Offset,
		})
	})
}

func (s *Server) handleArcSQL(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	serveList(w, r, func(id string, p listParams) (*service.ArcSQLPage, error) {
		return s.cfg.Service.QueryArcSQL(r.Context(), id, service.ArcSQLQuery{
			SubscriptionID: q.Get("subscriptionId"), Status: q.Get("status"), Edition: q.Get("edition"),
			Search: q.Get("search"), SortBy: p.SortBy, SortDesc: p.SortDesc, Limit: p.Limit, Offset: p.Offset,
		})
	})
}

func (s *Server) handleCosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	serveList(w, r, func(id string, p listParams) (*service.CostPage, error) {
		return s.cfg.Service.QueryCosts(r.Context(), id, service.CostQuery{
			SubscriptionID: q.Get("subscriptionId"), Service: q.Get("service"), Search: q.Get("search"),
			SortBy: p.SortBy, SortDesc: p.SortDesc, Limit: p.Limit, Offset: p.Offset,
		})
	})
}

func (s *Server) handleCostSummary(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sum, err := s.cfg.Service.CostSummary(r.Context(), r.PathValue("id"), service.CostQuery{
		SubscriptionID: q.Get("subscriptionId"), Service: q.Get("service"), Search: q.Get("search"),
	})
	writeResult(w, sum, err)
}

func (s *Server) handleSourceFilters(w http.ResponseWriter, r *http.Request) {
	opts, err := s.cfg.Service.SourceFilterOptions(r.Context(), r.PathValue("id"))
	writeResult(w, opts, err)
}
