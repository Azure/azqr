// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Azure/azqr/internal/service"
)

// InfoResponse describes the running server.
type InfoResponse struct {
	Version string `json:"version"`
	// Unmask is true when subscription IDs are returned unmasked.
	Unmask bool `json:"unmask"`
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, InfoResponse{Version: s.cfg.Version, Unmask: s.cfg.Unmask})
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	_, _ = w.Write(openAPISpec)
}

// intParam parses an optional non-negative integer query parameter.
func intParam(q url.Values, name string) (int, error) {
	v := q.Get(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, &paramError{name}
	}
	return n, nil
}

type paramError struct{ name string }

func (e *paramError) Error() string { return "invalid " + e.name + ": expected a non-negative integer" }

func timeParam(q url.Values, name string) (*time.Time, error) {
	v := q.Get(name)
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, &timeParamError{name}
	}
	return &t, nil
}

type timeParamError struct{ name string }

func (e *timeParamError) Error() string { return "invalid " + e.name + ": expected an RFC 3339 time" }

func boolParam(q url.Values, name string) (bool, error) {
	v := q.Get(name)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, &boolParamError{name}
	}
	return b, nil
}

type boolParamError struct{ name string }

func (e *boolParamError) Error() string { return "invalid " + e.name + ": expected true or false" }

// listParam returns the non-empty values of a repeatable query parameter, failing when there
// are more than service.MaxFilterValues.
func listParam(q url.Values, name string) ([]string, error) {
	values := service.NonEmpty(q[name]...)
	if len(values) > service.MaxFilterValues {
		return nil, &listParamError{name}
	}
	return values, nil
}

type listParamError struct{ name string }

func (e *listParamError) Error() string {
	return "invalid " + e.name + ": at most " + strconv.Itoa(service.MaxFilterValues) + " values are allowed"
}

// multiParams fills each destination from its repeatable query parameter, stopping at the first
// error.
func multiParams(q url.Values, dests map[string]*[]string) error {
	for name, dest := range dests {
		values, err := listParam(q, name)
		if err != nil {
			return err
		}
		*dest = values
	}
	return nil
}

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sq := service.SessionQuery{ScopeID: q.Get("scopeId"), Status: q.Get("status"), Kind: q.Get("kind"), SortBy: q.Get("sortBy")}
	var err error
	if sq.SortDesc, err = boolParam(q, "sortDesc"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if sq.Since, err = timeParam(q, "since"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if sq.Until, err = timeParam(q, "until"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if sq.Limit, err = intParam(q, "limit"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if sq.Offset, err = intParam(q, "offset"); err != nil {
		badRequest(w, err.Error())
		return
	}
	page, err := s.cfg.Service.ListSessions(r.Context(), sq)
	writeResult(w, page, err)
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	sess, err := s.cfg.Service.GetSession(r.Context(), r.PathValue("id"))
	writeResult(w, sess, err)
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := s.cfg.Service.Overview(r.Context(), r.PathValue("id"))
	writeResult(w, ov, err)
}

func (s *Server) handleResources(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rq := service.ResourceQuery{Search: q.Get("search"), SortBy: q.Get("sortBy")}
	err := multiParams(q, map[string]*[]string{
		"type": &rq.Type, "subscriptionId": &rq.SubscriptionID, "resourceGroup": &rq.ResourceGroup, "location": &rq.Location,
	})
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	if rq.SortDesc, err = boolParam(q, "sortDesc"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if rq.Limit, err = intParam(q, "limit"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if rq.Offset, err = intParam(q, "offset"); err != nil {
		badRequest(w, err.Error())
		return
	}
	page, err := s.cfg.Service.QueryResources(r.Context(), r.PathValue("id"), rq)
	writeResult(w, page, err)
}

func (s *Server) handleRecommendations(w http.ResponseWriter, r *http.Request) {
	rq, err := recommendationQuery(r.URL.Query())
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	page, err := s.cfg.Service.QueryRecommendations(r.Context(), r.PathValue("id"), rq)
	writeResult(w, page, err)
}

func (s *Server) handleGroupedRecommendations(w http.ResponseWriter, r *http.Request) {
	rq, err := recommendationQuery(r.URL.Query())
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	page, err := s.cfg.Service.GroupedRecommendations(r.Context(), r.PathValue("id"), rq)
	writeResult(w, page, err)
}

// recommendationQuery parses the filter, sort and paging parameters shared by the flat and
// grouped recommendation lists.
func recommendationQuery(q url.Values) (service.RecommendationQuery, error) {
	rq := service.RecommendationQuery{
		RecommendationID: q.Get("recommendationId"), ResourceID: q.Get("resourceId"),
		Search: q.Get("search"), SortBy: q.Get("sortBy"),
	}
	err := multiParams(q, map[string]*[]string{
		"impact": &rq.Impact, "category": &rq.Category, "source": &rq.Source, "resourceType": &rq.ResourceType,
		"subscriptionId": &rq.SubscriptionID, "resourceGroup": &rq.ResourceGroup,
	})
	if err != nil {
		return rq, err
	}
	if rq.SortDesc, err = boolParam(q, "sortDesc"); err != nil {
		return rq, err
	}
	if rq.Limit, err = intParam(q, "limit"); err != nil {
		return rq, err
	}
	rq.Offset, err = intParam(q, "offset")
	return rq, err
}

func (s *Server) handleResourceRecommendations(w http.ResponseWriter, r *http.Request) {
	resourceID := r.URL.Query().Get("resourceId")
	if resourceID == "" {
		badRequest(w, "resourceId is required")
		return
	}
	items, err := s.cfg.Service.ResourceRecommendations(r.Context(), r.PathValue("id"), resourceID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if items == nil {
		items = []service.Recommendation{}
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleResourceDetail(w http.ResponseWriter, r *http.Request) {
	resourceID := r.URL.Query().Get("resourceId")
	if resourceID == "" {
		badRequest(w, "resourceId is required")
		return
	}
	detail, err := s.cfg.Service.ResourceDetail(r.Context(), r.PathValue("id"), resourceID)
	writeResult(w, detail, err)
}

func (s *Server) handleFilters(w http.ResponseWriter, r *http.Request) {
	opts, err := s.cfg.Service.FilterOptions(r.Context(), r.PathValue("id"))
	writeResult(w, opts, err)
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	source, target := q.Get("source"), q.Get("target")
	if source == "" || target == "" {
		badRequest(w, "source and target are required")
		return
	}
	cq := service.CompareQuery{
		Section: q.Get("section"), ChangeType: q.Get("changeType"), ResourceType: q.Get("resourceType"),
		Impact: q.Get("impact"), Category: q.Get("category"), Search: q.Get("search"),
	}
	var err error
	if cq.Limit, err = intParam(q, "limit"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if cq.Offset, err = intParam(q, "offset"); err != nil {
		badRequest(w, err.Error())
		return
	}
	cmp, err := s.cfg.Service.Compare(r.Context(), source, target, cq)
	writeResult(w, cmp, err)
}

func (s *Server) handleCompareFindings(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	source, target := q.Get("source"), q.Get("target")
	if source == "" || target == "" {
		badRequest(w, "source and target are required")
		return
	}
	fq := service.FindingCompareQuery{
		Change: q.Get("change"), Impact: q.Get("impact"), Category: q.Get("category"),
		ResourceType: q.Get("resourceType"), Search: q.Get("search"),
	}
	var err error
	if fq.Limit, err = intParam(q, "limit"); err != nil {
		badRequest(w, err.Error())
		return
	}
	if fq.Offset, err = intParam(q, "offset"); err != nil {
		badRequest(w, err.Error())
		return
	}
	cmp, err := s.cfg.Service.CompareFindings(r.Context(), source, target, fq)
	writeResult(w, cmp, err)
}

func (s *Server) handleTrends(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := intParam(q, "limit")
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	points, err := s.cfg.Service.Trend(r.Context(), q.Get("scope"), limit)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if points == nil {
		points = []service.TrendPoint{}
	}
	writeJSON(w, http.StatusOK, points)
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if r.URL.Query().Get("confirm") != id {
		badRequest(w, "confirm must equal the session id")
		return
	}
	if err := s.cfg.Service.DeleteSession(r.Context(), id); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
