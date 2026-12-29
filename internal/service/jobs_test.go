// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/scanners"
	"github.com/Azure/azqr/internal/store"
)

type fakeStage struct {
	*pipeline.BaseStage
	run func(ctx context.Context, sc *pipeline.ScanContext) error
}

func (s *fakeStage) Execute(ctx context.Context, sc *pipeline.ScanContext) error {
	return s.run(ctx, sc)
}

// fakeScan runs a two-stage pipeline through the scanner's observers; the second stage calls
// during, which lets a test hold the scan open.
func fakeScan(during func(ctx context.Context) error) ScanFunc {
	return func(ctx context.Context, sc *pipeline.Scanner, params *models.ScanParams, _ bool) (*findings.Summary, error) {
		p := pipeline.NewPipeline(
			&fakeStage{BaseStage: pipeline.NewBaseStage("First", true), run: func(context.Context, *pipeline.ScanContext) error { return nil }},
			&fakeStage{BaseStage: pipeline.NewBaseStage("Second", true), run: func(c context.Context, _ *pipeline.ScanContext) error { return during(c) }},
		)
		for _, o := range sc.Observers {
			p.AddObserver(o)
		}
		for _, o := range sc.ProgressObservers {
			p.AddProgressObserver(o)
		}
		sctx := pipeline.NewScanContext(params)
		sctx.ReportData = &renderers.ReportData{}
		if err := p.Execute(ctx, sctx); err != nil {
			return nil, err
		}
		return &findings.Summary{}, nil
	}
}

func noPreflight(context.Context) error { return nil }

func waitFinished(t *testing.T, j Jobs, id string) *ScanJob {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, err := j.GetScan(id)
		if err != nil {
			t.Fatalf("GetScan() error = %v", err)
		}
		if got.Status != JobRunning {
			return got
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("scan did not finish")
	return nil
}

func sessionStatus(t *testing.T, st *store.Store, id string) (store.SessionStatus, store.SessionTrigger) {
	t.Helper()
	sess, err := st.GetSession(context.Background(), id)
	if err != nil {
		t.Fatalf("GetSession() error = %v", err)
	}
	return sess.Status, sess.Trigger
}

func TestJobRecordsConfiguredTrigger(t *testing.T) {
	st, _ := openStore(t)
	jobs := NewJobs(st, JobOptions{
		Scan: fakeScan(func(context.Context) error { return nil }), Preflight: noPreflight, Trigger: store.SessionTriggerMCP,
	})
	defer jobs.Close()

	job, err := jobs.StartScan(ScanRequest{Subscriptions: []string{testSub}})
	if err != nil {
		t.Fatalf("StartScan() error = %v", err)
	}
	done := waitFinished(t, jobs, job.ID)
	if _, trigger := sessionStatus(t, st, done.SessionID); trigger != store.SessionTriggerMCP {
		t.Errorf("trigger = %s, want mcp", trigger)
	}
}

func TestJobStreamsStageEventsAndCompletes(t *testing.T) {
	st, _ := openStore(t)
	jobs := NewJobs(st, JobOptions{Scan: fakeScan(func(context.Context) error { return nil }), Preflight: noPreflight})
	defer jobs.Close()

	job, err := jobs.StartScan(ScanRequest{Subscriptions: []string{testSub}})
	if err != nil {
		t.Fatalf("StartScan() error = %v", err)
	}
	events, cancel, err := jobs.SubscribeScan(job.ID)
	if err != nil {
		t.Fatalf("SubscribeScan() error = %v", err)
	}
	defer cancel()

	var seq []string
	for ev := range events {
		seq = append(seq, ev.Type)
	}
	if seq[0] != EventJobStarted || seq[len(seq)-1] != EventJobFinished {
		t.Errorf("events = %v, want started first and finished last", seq)
	}

	done := waitFinished(t, jobs, job.ID)
	if done.Status != JobCompleted || len(done.Stages) != 2 || done.SessionID == "" {
		t.Fatalf("job = %+v, want completed with two stages and a session", done)
	}
	if status, trigger := sessionStatus(t, st, done.SessionID); status != store.SessionStatusCompleted || trigger != store.SessionTriggerUI {
		t.Errorf("session = %s/%s, want completed/ui", status, trigger)
	}
}

func TestJobAllowsOneActiveScanAndCancelMarksSessionCancelled(t *testing.T) {
	st, _ := openStore(t)
	started := make(chan struct{})
	jobs := NewJobs(st, JobOptions{
		Preflight: noPreflight,
		Scan: fakeScan(func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		}),
	})
	defer jobs.Close()

	job, err := jobs.StartScan(ScanRequest{})
	if err != nil {
		t.Fatalf("StartScan() error = %v", err)
	}
	<-started

	if _, err := jobs.StartScan(ScanRequest{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("second StartScan() error = %v, want ErrConflict", err)
	}
	if err := jobs.CancelScan(job.ID); err != nil {
		t.Fatalf("CancelScan() error = %v", err)
	}

	done := waitFinished(t, jobs, job.ID)
	if done.Status != JobCancelled {
		t.Fatalf("job status = %s, want cancelled", done.Status)
	}
	if status, _ := sessionStatus(t, st, done.SessionID); status != store.SessionStatusCancelled {
		t.Errorf("session status = %s, want cancelled", status)
	}
	if err := jobs.CancelScan(job.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("cancelling a finished scan error = %v, want ErrConflict", err)
	}
	if err := jobs.CancelScan("missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("cancelling an unknown scan error = %v, want ErrNotFound", err)
	}
}

func TestJobRejectsInvalidRequestsAndMissingCredentials(t *testing.T) {
	st, _ := openStore(t)
	ran := false
	scan := func(_ context.Context, _ *pipeline.Scanner, _ *models.ScanParams, _ bool) (*findings.Summary, error) {
		ran = true
		return &findings.Summary{}, nil
	}

	jobs := NewJobs(st, JobOptions{Scan: scan, Preflight: noPreflight})
	defer jobs.Close()
	for name, req := range map[string]ScanRequest{
		"bad stage param":   {StageParams: []string{"plugin.nope=1"}},
		"unknown stage":     {Stages: []string{"nope"}},
		"graph disabled":    {Stages: []string{"-graph"}},
		"mg with sub":       {ManagementGroups: []string{"mg"}, Subscriptions: []string{testSub}},
		"missing filters":   {FiltersFile: "does-not-exist.yaml"},
		"plugin-only empty": {PluginOnly: true},
	} {
		if _, err := jobs.StartScan(req); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: error = %v, want ErrInvalidArgument", name, err)
		}
	}
	if ran {
		t.Error("scan must not run for invalid requests")
	}

	noCreds := NewJobs(st, JobOptions{Scan: scan, Preflight: func(context.Context) error { return errors.New("no token") }})
	_, err := noCreds.StartScan(ScanRequest{})
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "az login") {
		t.Fatalf("StartScan() error = %v, want ErrUnavailable mentioning how to sign in", err)
	}
	if _, err := noCreds.StartScan(ScanRequest{}); errors.Is(err, ErrConflict) {
		t.Error("a failed credential check must release the active slot")
	}
}

type fakeScopes struct{ mgErr error }

func (f fakeScopes) Subscriptions(context.Context) ([]scanners.ScopeItem, error) {
	return []scanners.ScopeItem{{ID: testSub, Name: "Prod"}}, nil
}

func (f fakeScopes) ManagementGroups(context.Context) ([]scanners.ScopeItem, error) {
	return []scanners.ScopeItem{{ID: "mg1", Name: "Root"}}, f.mgErr
}

func TestScopesAreMaskedAndMaskedPicksResolveToRealIDs(t *testing.T) {
	st, _ := openStore(t)
	got := make(chan []string, 1)
	jobs := NewJobs(st, JobOptions{
		Preflight: noPreflight,
		Scopes:    fakeScopes{},
		Scan: func(_ context.Context, _ *pipeline.Scanner, p *models.ScanParams, _ bool) (*findings.Summary, error) {
			got <- p.Subscriptions
			return &findings.Summary{}, nil
		},
	})
	defer jobs.Close()

	scopes, err := jobs.ListScopes(context.Background())
	if err != nil {
		t.Fatalf("ListScopes() error = %v", err)
	}
	masked := scopes.Subscriptions[0].ID
	if masked == testSub || scopes.Subscriptions[0].Name != "Prod" || len(scopes.ManagementGroups) != 1 {
		t.Fatalf("scopes = %+v, want masked subscription ID, name and one management group", scopes)
	}

	if _, err := jobs.StartScan(ScanRequest{Subscriptions: []string{"xxxxxxxx-xxxx-xxxx-xxxx-xxxxx999"}}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("unknown masked ID error = %v, want ErrInvalidArgument", err)
	}
	job, err := jobs.StartScan(ScanRequest{Subscriptions: []string{masked}})
	if err != nil {
		t.Fatalf("StartScan() error = %v", err)
	}
	waitFinished(t, jobs, job.ID)
	if subs := <-got; len(subs) != 1 || subs[0] != testSub {
		t.Errorf("scan subscriptions = %v, want the real ID", subs)
	}

	withErr := NewJobs(st, JobOptions{Scopes: fakeScopes{mgErr: errors.New("forbidden")}})
	list, err := withErr.ListScopes(context.Background())
	if err != nil || list.ManagementGroupsError == "" {
		t.Errorf("management group failure = %+v, %v; want the list with an error note", list, err)
	}
}

func TestJobSnapshotEncodesEmptyStagesAsArray(t *testing.T) {
	j := &scanJob{info: ScanJob{ID: "j1", Status: JobRunning}}
	b, err := json.Marshal(j.snapshot())
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if !strings.Contains(string(b), `"stages":[]`) {
		t.Errorf("snapshot JSON = %s, want an empty stages array rather than null", b)
	}
}
