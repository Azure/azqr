// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/store"
)

const (
	testSub      = "12345678-1234-1234-1234-123456789abc"
	testResource = "/subscriptions/" + testSub + "/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm"
)

func openStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "azqr.db")
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, path
}

// seedSession records a finished session with one resource and one recommendation result.
func seedSession(t *testing.T, st *store.Store) string {
	t.Helper()
	params := store.NewSessionParams(&models.ScanParams{Stages: models.NewStageConfigsWithDefaults()})
	params.Subscriptions = []string{testSub}
	sess, err := st.CreateSession(context.Background(), store.SessionKindFull, store.SessionTriggerCLI, params, "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	rec := store.NewRecorder(st, sess.ID, "test")
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Resources: []*models.Resource{{
		ID: testResource, SubscriptionID: testSub, ResourceGroup: "rg1",
		Type: "microsoft.compute/virtualmachines", Location: "westeurope", Name: "vm",
	}}}}, "Resource Discovery", 1, pipeline.StageStatusExecuted, time.Millisecond, nil)
	rec.StageCompleted(context.Background(), &pipeline.ScanContext{ReportData: &renderers.ReportData{Graph: []*models.GraphResult{{
		RecommendationID: "rec-1", ResourceType: "microsoft.compute/virtualmachines", Recommendation: "Do it",
		ResourceID: testResource, SubscriptionID: testSub, ResourceGroup: "rg1", Name: "vm",
		Category: models.CategorySecurity, Impact: models.ImpactHigh, Source: "APRL", Param1: "p1",
	}}}}, "Graph Scan", 2, pipeline.StageStatusExecuted, time.Millisecond, nil)
	if err := st.FinalizeSession(context.Background(), sess.ID, store.SessionStatusCompleted, ""); err != nil {
		t.Fatalf("FinalizeSession() error = %v", err)
	}
	return sess.ID
}

func TestMaskingMatchesExporters(t *testing.T) {
	st, _ := openStore(t)
	id := seedSession(t, st)
	wantSub := renderers.MaskSubscriptionID(testSub, true)
	wantID := renderers.MaskSubscriptionIDInResourceID(testResource, true)

	masked := New(st, Options{})
	rp, err := masked.QueryResources(context.Background(), id, ResourceQuery{})
	if err != nil || len(rp.Items) != 1 {
		t.Fatalf("QueryResources() = %+v, %v", rp, err)
	}
	cp, err := masked.QueryRecommendations(context.Background(), id, RecommendationQuery{})
	if err != nil || len(cp.Items) != 1 {
		t.Fatalf("QueryRecommendations() = %+v, %v", cp, err)
	}
	ov, err := masked.Overview(context.Background(), id)
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	opts, err := masked.FilterOptions(context.Background(), id)
	if err != nil {
		t.Fatalf("FilterOptions() error = %v", err)
	}

	for name, got := range map[string][2]string{
		"resource":        {rp.Items[0].SubscriptionID, rp.Items[0].ID},
		"recommendation":  {cp.Items[0].SubscriptionID, cp.Items[0].ResourceID},
		"overview":        {ov.Aggregates.ImpactedBySubscription[0].Key, wantID},
		"filter options":  {opts.Subscriptions[0].ID, wantID},
		"facets":          {opts.Facets.Recommendations.SubscriptionID[0].Key, wantID},
		"resource facets": {opts.Facets.Resources.SubscriptionID[0].Key, wantID},
		"session params":  {ov.Session.Params.Subscriptions[0], wantID},
	} {
		if got[0] != wantSub || got[1] != wantID {
			t.Errorf("%s masked fields = %v, want [%s %s]", name, got, wantSub, wantID)
		}
	}

	// A masked subscription or resource ID chosen in the UI still selects the stored rows.
	byMasked, err := masked.QueryRecommendations(context.Background(), id, RecommendationQuery{SubscriptionID: []string{wantSub}, ResourceID: wantID})
	if err != nil || len(byMasked.Items) != 1 {
		t.Errorf("QueryRecommendations(masked filters) = %+v, %v, want 1 item", byMasked, err)
	}
	forResource, err := masked.ResourceRecommendations(context.Background(), id, wantID)
	if err != nil || len(forResource) != 1 {
		t.Errorf("ResourceRecommendations(masked id) = %+v, %v, want 1 item", forResource, err)
	}

	rd, err := st.LoadReportData(context.Background(), id, "", true)
	if err != nil || rd.Resources[0].SubscriptionID != testSub {
		t.Fatalf("stored data must stay unmasked: %v, %v", rd, err)
	}

	plain, err := New(st, Options{Unmask: true}).QueryResources(context.Background(), id, ResourceQuery{})
	if err != nil || plain.Items[0].ID != testResource || plain.Items[0].SubscriptionID != testSub {
		t.Errorf("unmasked QueryResources() = %+v, %v, want original IDs", plain, err)
	}
}

func TestTypedErrors(t *testing.T) {
	st, _ := openStore(t)
	id := seedSession(t, st)
	svc := New(st, Options{})

	running, err := st.CreateSession(context.Background(), store.SessionKindFull, store.SessionTriggerCLI, store.NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}

	_, notFound := svc.GetSession(context.Background(), "missing")
	_, badSort := svc.QueryResources(context.Background(), id, ResourceQuery{SortBy: "nope; DROP TABLE"})
	_, badSection := svc.Compare(context.Background(), id, id, CompareQuery{Section: "bogus"})
	_, noScope := svc.Trend(context.Background(), "", 0)
	_, unavailable := New(nil, Options{}).ListSessions(context.Background(), SessionQuery{})

	cases := []struct {
		name string
		err  error
		want string
		is   error
	}{
		{"missing session", notFound, KindNotFound, ErrNotFound},
		{"invalid sort", badSort, KindInvalidArgument, ErrInvalidArgument},
		{"invalid section", badSection, KindInvalidArgument, ErrInvalidArgument},
		{"missing trend scope", noScope, KindInvalidArgument, ErrInvalidArgument},
		{"delete running", svc.DeleteSession(context.Background(), running.ID), KindConflict, ErrConflict},
		{"nil store", unavailable, KindUnavailable, ErrUnavailable},
	}
	for _, c := range cases {
		if !errors.Is(c.err, c.is) || Kind(c.err) != c.want {
			t.Errorf("%s: error = %v (kind %q), want kind %q", c.name, c.err, Kind(c.err), c.want)
		}
	}
	if Kind(errors.New("boom")) != KindInternal {
		t.Error("untyped error should be internal")
	}
	if err := svc.DeleteSession(context.Background(), id); err != nil {
		t.Errorf("DeleteSession(finished) error = %v", err)
	}
	if _, err := svc.GetSession(context.Background(), id); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetSession after delete error = %v, want not found", err)
	}
}

func TestPagingMetadataAndSessionList(t *testing.T) {
	st, _ := openStore(t)
	id := seedSession(t, st)
	svc := New(st, Options{})

	page, err := svc.QueryResources(context.Background(), id, ResourceQuery{Limit: 1, SortBy: "name", SortDesc: true})
	if err != nil || page.Total != 1 || page.Limit != 1 || page.HasMore || page.NextOffset != nil {
		t.Errorf("QueryResources() = %+v, %v, want total 1 limit 1 no more", page, err)
	}

	list, err := svc.ListSessions(context.Background(), SessionQuery{Status: "completed"})
	if err != nil || list.Total != 1 || list.Limit != store.DefaultResultPageSize {
		t.Fatalf("ListSessions() = %+v, %v", list, err)
	}
	if list.Items[0].Counts != nil {
		t.Errorf("counts = %+v, want nil for a session without a persisted summary", list.Items[0].Counts)
	}

	got, err := svc.ResolveSessionID(context.Background(), "")
	if err != nil || got != id {
		t.Errorf("ResolveSessionID(\"\") = %q, %v, want %q", got, err, id)
	}
}

func TestServiceReapsAbandonedSessions(t *testing.T) {
	st, path := openStore(t)
	sess, err := st.CreateSession(context.Background(), store.SessionKindFull, store.SessionTriggerCLI, store.NewSessionParams(nil), "test")
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()
	old := time.Now().Add(-store.StaleSessionThreshold - time.Hour).UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`UPDATE sessions SET heartbeat_at = ?, started_at = ? WHERE id = ?`, old, old, sess.ID); err != nil {
		t.Fatalf("backdate heartbeat: %v", err)
	}

	New(st, Options{})
	got, err := st.GetSession(context.Background(), sess.ID)
	if err != nil || got.Status != store.SessionStatusFailed {
		t.Errorf("session after New() = %+v, %v, want failed", got, err)
	}
}

func TestOverviewPreviousSessionDeltaAndScore(t *testing.T) {
	ctx := context.Background()
	st, path := openStore(t)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	defer func() { _ = db.Close() }()

	base := time.Now().Add(-time.Hour).UTC()
	// session creates a finished, empty session of the given subscription scope started at at.
	session := func(sub string, at time.Time) string {
		t.Helper()
		params := store.NewSessionParams(&models.ScanParams{Stages: models.NewStageConfigsWithDefaults()})
		params.Subscriptions = []string{sub}
		sess, err := st.CreateSession(ctx, store.SessionKindFull, store.SessionTriggerCLI, params, "test")
		if err != nil {
			t.Fatalf("CreateSession() error = %v", err)
		}
		if err := st.FinalizeSession(ctx, sess.ID, store.SessionStatusCompleted, ""); err != nil {
			t.Fatalf("FinalizeSession() error = %v", err)
		}
		backdate(t, db, sess.ID, at)
		return sess.ID
	}

	older := session(testSub, base.Add(-time.Hour))
	sameSecondEarlierID := session(testSub, base)
	current := seedSession(t, st)
	backdate(t, db, current, base)
	sameSecondLaterID := session(testSub, base)
	_ = session(testSub, base.Add(time.Minute))
	_ = session("87654321-4321-4321-4321-cba987654321", base.Add(-time.Minute))

	tests := []struct {
		name      string
		id        string
		wantPrev  string
		wantDelta *OverviewDelta
	}{
		{
			name: "same second ordered by id, later and other scope ignored", id: current, wantPrev: sameSecondEarlierID,
			wantDelta: &OverviewDelta{Resources: 1, ImpactedResources: 1, RecommendationsFound: 1, ImpactedHigh: 1},
		},
		{name: "same second with a later id", id: sameSecondLaterID, wantPrev: current,
			wantDelta: &OverviewDelta{Resources: -1, ImpactedResources: -1, RecommendationsFound: -1, ImpactedHigh: -1}},
		{name: "no earlier session", id: older},
	}
	svc := New(st, Options{})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ov, err := svc.Overview(ctx, tt.id)
			if err != nil {
				t.Fatalf("Overview() error = %v", err)
			}
			if ov.PreviousSessionID != tt.wantPrev {
				t.Errorf("PreviousSessionID = %q, want %q", ov.PreviousSessionID, tt.wantPrev)
			}
			if !reflect.DeepEqual(ov.Delta, tt.wantDelta) {
				t.Errorf("Delta = %+v, want %+v", ov.Delta, tt.wantDelta)
			}
		})
	}

	ov, err := svc.Overview(ctx, current)
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	wantScore := &PostureScore{Overall: 0, HealthyResources: 0, TotalResources: 1,
		ByCategory: []CategoryScore{{Category: string(models.CategorySecurity), Score: 0, UnhealthyResources: 1}}}
	if !reflect.DeepEqual(ov.Score, wantScore) {
		t.Errorf("Score = %+v, want %+v", ov.Score, wantScore)
	}
	if ov, err := svc.Overview(ctx, older); err != nil || ov.Score != nil {
		t.Errorf("Overview(no resources).Score = %+v, %v, want nil", ov.Score, err)
	}
}

// backdate sets a session's started_at and gives it non-null headline counts, as SessionTrend
// and the previous-session lookup require.
func backdate(t *testing.T, db *sql.DB, id string, at time.Time) {
	t.Helper()
	if _, err := db.Exec(`UPDATE sessions SET started_at = ?, resources_count = COALESCE(resources_count, 0),
		impacted_resources = COALESCE(impacted_resources, 0) WHERE id = ?`, at.Format(time.RFC3339Nano), id); err != nil {
		t.Fatalf("backdate session %s: %v", id, err)
	}
}
