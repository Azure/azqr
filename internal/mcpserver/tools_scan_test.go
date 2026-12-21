// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/scanners"
	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/server"
)

type fakeScopes struct{}

func (fakeScopes) Subscriptions(context.Context) ([]scanners.ScopeItem, error) {
	return []scanners.ScopeItem{{ID: testSub, Name: "Prod"}}, nil
}

func (fakeScopes) ManagementGroups(context.Context) ([]scanners.ScopeItem, error) { return nil, nil }

// scanFixture serves a scan that stays open until release is closed.
func scanFixture(t *testing.T) (*server.MCPServer, chan struct{}, chan []string) {
	t.Helper()
	release := make(chan struct{})
	subs := make(chan []string, 4)
	s, _ := newTestServerJobs(t, Config{}, service.JobOptions{
		Preflight: func(context.Context) error { return nil },
		Scopes:    fakeScopes{},
		Scan: func(ctx context.Context, _ *pipeline.Scanner, p *models.ScanParams, _ bool) (*findings.Summary, error) {
			subs <- p.Subscriptions
			select {
			case <-release:
				return &findings.Summary{}, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	})
	return s, release, subs
}

type scanState struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func decodeScan(t *testing.T, r callResult) scanState {
	t.Helper()
	if r.Result.IsError {
		t.Fatalf("unexpected error: %+v", r.Result.Content)
	}
	var st scanState
	if err := json.Unmarshal(r.Result.StructuredContent, &st); err != nil {
		t.Fatalf("decode %s: %v", r.Result.StructuredContent, err)
	}
	return st
}

func TestScanLifecycle(t *testing.T) {
	s, release, subs := scanFixture(t)

	begin := time.Now()
	job := decodeScan(t, call(t, s, "azqr_start_scan", nil))
	if time.Since(begin) > time.Second || job.ID == "" || job.Status != "running" {
		t.Fatalf("start must return a running job at once, got %+v after %v", job, time.Since(begin))
	}
	<-subs

	r := call(t, s, "azqr_start_scan", nil)
	if !r.Result.IsError || !strings.Contains(r.Result.Content[0].Text, "azqr_cancel_scan") {
		t.Errorf("second start should report a conflict, got %+v", r.Result)
	}

	begin = time.Now()
	if got := decodeScan(t, call(t, s, "azqr_get_scan", map[string]any{"jobId": job.ID, "waitSeconds": 1})); got.Status != "running" {
		t.Errorf("wait should time out while running, got %s", got.Status)
	}
	if d := time.Since(begin); d < 900*time.Millisecond || d > 5*time.Second {
		t.Errorf("wait took %v, want about 1s", d)
	}

	go func() { time.Sleep(100 * time.Millisecond); close(release) }()
	begin = time.Now()
	got := decodeScan(t, call(t, s, "azqr_get_scan", map[string]any{"waitSeconds": 30}))
	if got.Status != "completed" || time.Since(begin) > 10*time.Second {
		t.Errorf("wait should end when the scan completes, got %s after %v", got.Status, time.Since(begin))
	}
}

func TestCancelScan(t *testing.T) {
	s, _, subs := scanFixture(t)
	job := decodeScan(t, call(t, s, "azqr_start_scan", nil))
	<-subs

	if r := call(t, s, "azqr_cancel_scan", map[string]any{"jobId": job.ID}); r.Result.IsError {
		t.Fatalf("cancel failed: %+v", r.Result.Content)
	}
	if got := decodeScan(t, call(t, s, "azqr_get_scan", map[string]any{"jobId": job.ID, "waitSeconds": 10})); got.Status != "cancelled" {
		t.Errorf("status = %s, want cancelled", got.Status)
	}
	if r := call(t, s, "azqr_cancel_scan", map[string]any{"jobId": "missing"}); !r.Result.IsError {
		t.Error("cancelling an unknown job must be an error")
	}
}

func TestStartScanAcceptsMaskedScopeIDs(t *testing.T) {
	s, release, subs := scanFixture(t)
	close(release)

	var scopes struct {
		Subscriptions []struct {
			ID string `json:"id"`
		} `json:"subscriptions"`
	}
	r := call(t, s, "azqr_list_scopes", nil)
	if err := json.Unmarshal(r.Result.StructuredContent, &scopes); err != nil || len(scopes.Subscriptions) != 1 {
		t.Fatalf("scopes = %s (%v)", r.Result.StructuredContent, err)
	}
	masked := scopes.Subscriptions[0].ID
	if masked == testSub {
		t.Fatal("scope ids must be masked by default")
	}

	if r := call(t, s, "azqr_start_scan", map[string]any{"subscriptions": []string{"xxxxxxxx-xxxx-xxxx-xxxx-xxxxx999"}}); !r.Result.IsError {
		t.Error("an id that azqr_list_scopes did not return must be rejected")
	}
	decodeScan(t, call(t, s, "azqr_start_scan", map[string]any{"subscriptions": []string{masked}}))
	if got := <-subs; len(got) != 1 || got[0] != testSub {
		t.Errorf("scan received %v, want the real subscription id", got)
	}
}

func TestRunPluginStartsPluginOnlyScan(t *testing.T) {
	s, release, subs := scanFixture(t)
	close(release)
	decodeScan(t, call(t, s, "azqr_run_plugin", map[string]any{"plugin": "zone-mapping"}))
	<-subs
}
