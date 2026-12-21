// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// e2e_server serves the azqr HTTP API and a built web UI over a temporary SQLite store seeded
// with two completed sessions of one scope. The web UI end-to-end tests run against it; it
// never reaches Azure and is not part of the azqr binary.
//
// Usage:
//
//	go run ./hack/code/e2e_server [--addr 127.0.0.1:4174] [--dist internal/webui/dist] [--token <token>]
//
// The token defaults to AZQR_E2E_TOKEN, or to a fixed development token when that is unset.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Azure/azqr/internal/findings"
	"github.com/Azure/azqr/internal/httpapi"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/pipeline"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/service"
	"github.com/Azure/azqr/internal/store"
	_ "modernc.org/sqlite" // registers the sqlite database/sql driver used to backdate sessions
)

// defaultToken is the launch token used when neither --token nor AZQR_E2E_TOKEN is set.
const defaultToken = "e2e0123456789abcdef0123456789abc"

const (
	subID   = "00000000-0000-0000-0000-00000000e2e0"
	subName = "E2E Subscription"
	rg      = "rg-e2e"
	vmType  = "microsoft.compute/virtualmachines"
	stType  = "microsoft.storage/storageaccounts"
	vnType  = "microsoft.network/virtualnetworks"
)

var (
	vm1 = resourceID("Microsoft.Compute/virtualMachines", "vm-web")
	vm2 = resourceID("Microsoft.Compute/virtualMachines", "vm-api")
	st1 = resourceID("Microsoft.Storage/storageAccounts", "ste2edata")
	vn1 = resourceID("Microsoft.Network/virtualNetworks", "vnet-e2e")
)

func resourceID(provider, name string) string {
	return "/subscriptions/" + subID + "/resourceGroups/" + rg + "/providers/" + provider + "/" + name
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e_server:", err)
		os.Exit(1)
	}
}

func run() error {
	token := os.Getenv("AZQR_E2E_TOKEN")
	if token == "" {
		token = defaultToken
	}
	addr := flag.String("addr", "127.0.0.1:4174", "address to listen on")
	dist := flag.String("dist", "internal/webui/dist", "directory of the built web UI")
	flag.StringVar(&token, "token", token, "launch token (at least 16 characters)")
	flag.Parse()

	if _, err := os.Stat(filepath.Join(*dist, "index.html")); err != nil {
		return fmt.Errorf("web UI build not found in %s (run make web): %w", *dist, err)
	}

	dir, err := os.MkdirTemp("", "azqr-e2e-")
	if err != nil {
		return fmt.Errorf("create temporary store directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(filepath.Join(dir, "azqr.db"))
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer func() { _ = st.Close() }()

	if err := seed(ctx, st); err != nil {
		return fmt.Errorf("seed store: %w", err)
	}

	ln, err := httpapi.Listen(*addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", *addr, err)
	}
	srv, err := httpapi.New(httpapi.Config{
		Service: service.New(st, service.Options{}),
		Jobs:    noJobs{},
		Token:   token,
		Version: "e2e",
		Static:  os.DirFS(*dist),
	}, ln)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("create server: %w", err)
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	fmt.Printf("e2e_server listening on http://%s/?token=%s\n", ln.Addr(), token)

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// seed records an older and a newer completed session of the same scope. Between them one
// finding is resolved and one is new, so overview deltas, trends and compare views have data.
func seed(ctx context.Context, st *store.Store) error {
	resources := []*models.Resource{
		{ID: vm1, SubscriptionID: subID, ResourceGroup: rg, Type: vmType, Location: "westeurope", Name: "vm-web"},
		{ID: vm2, SubscriptionID: subID, ResourceGroup: rg, Type: vmType, Location: "westeurope", Name: "vm-api"},
		{ID: st1, SubscriptionID: subID, ResourceGroup: rg, Type: stType, Location: "westeurope", Name: "ste2edata"},
		{ID: vn1, SubscriptionID: subID, ResourceGroup: rg, Type: vnType, Location: "westeurope", Name: "vnet-e2e"},
	}
	backup := graph("e2e-vm-backup", vmType, "Enable backup for virtual machines", models.CategoryDisasterRecovery, models.ImpactHigh)
	zones := graph("e2e-vm-zones", vmType, "Deploy virtual machines across availability zones", models.CategoryHighAvailability, models.ImpactMedium)
	tls := graph("e2e-st-tls", stType, "Enforce TLS 1.2 on storage accounts", models.CategorySecurity, models.ImpactMedium)
	redundancy := graph("e2e-st-zrs", stType, "Use zone-redundant storage", models.CategoryHighAvailability, models.ImpactLow)

	older := []*models.GraphResult{
		backup.on(vm1, "vm-web"), backup.on(vm2, "vm-api"),
		zones.on(vm1, "vm-web"),
		redundancy.on(st1, "ste2edata"),
	}
	newer := []*models.GraphResult{
		backup.on(vm1, "vm-web"),
		zones.on(vm1, "vm-web"), zones.on(vm2, "vm-api"),
		tls.on(st1, "ste2edata"),
		redundancy.on(st1, "ste2edata"),
	}
	definitions := map[string]map[string]*models.GraphRecommendation{}
	for _, g := range []graphRec{backup, zones, tls, redundancy} {
		if definitions[g.resourceType] == nil {
			definitions[g.resourceType] = map[string]*models.GraphRecommendation{}
		}
		definitions[g.resourceType][g.id] = &models.GraphRecommendation{
			RecommendationID: g.id, Recommendation: g.text, Category: string(g.category),
			Impact: string(g.impact), ResourceType: g.resourceType, Source: "AZQR",
		}
	}

	firstID, err := seedSession(ctx, st, resources, older, definitions, false)
	if err != nil {
		return err
	}
	if _, err := seedSession(ctx, st, resources, newer, definitions, true); err != nil {
		return err
	}

	// CreateSession stamps time.Now(); move the first session back so ordering is deterministic.
	db, err := sql.Open("sqlite", st.Path())
	if err != nil {
		return fmt.Errorf("open store for backdating: %w", err)
	}
	defer func() { _ = db.Close() }()
	start := time.Now().Add(-10 * time.Minute).UTC()
	if _, err := db.ExecContext(ctx, `UPDATE sessions SET started_at = ?, finished_at = ? WHERE id = ?`,
		start.Format(time.RFC3339Nano), start.Add(time.Minute).Format(time.RFC3339Nano), firstID); err != nil {
		return fmt.Errorf("backdate session %s: %w", firstID, err)
	}
	return nil
}

// seedSession records one completed session through the same recorder a real scan uses.
func seedSession(ctx context.Context, st *store.Store, resources []*models.Resource, results []*models.GraphResult,
	definitions map[string]map[string]*models.GraphRecommendation, withSources bool) (string, error) {
	params := store.NewSessionParams(&models.ScanParams{Stages: models.NewStageConfigsWithDefaults()})
	params.Subscriptions = []string{subID}
	sess, err := st.CreateSession(ctx, store.SessionKindFull, store.SessionTriggerCLI, params, "e2e")
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	rec := store.NewRecorder(st, sess.ID, "e2e")
	position := 0
	stage := func(name string, rd *renderers.ReportData) {
		position++
		rec.StageCompleted(ctx, &pipeline.ScanContext{ReportData: rd}, name, position, pipeline.StageStatusExecuted, time.Second, nil)
	}
	stage("Resource Discovery", &renderers.ReportData{Resources: resources})
	stage("Graph Scan", &renderers.ReportData{Graph: results})
	if withSources {
		stage("Advisor Scan", &renderers.ReportData{Advisor: []*models.AdvisorResult{{
			RecommendationID: "e2e-advisor-1", SubscriptionID: subID, SubscriptionName: subName, Type: vmType,
			Name: "vm-web", ResourceID: vm1, Category: "Cost", Impact: "High",
			Description: "Right-size or shut down underutilized virtual machines",
		}}})
		stage("Defender Recommendations Scan", &renderers.ReportData{DefenderRecommendations: []*models.DefenderRecommendation{{
			SubscriptionID: subID, SubscriptionName: subName, ResourceGroupName: rg, ResourceType: vmType,
			ResourceName: "vm-web", Category: "Compute", RecommendationSeverity: "High",
			RecommendationName: "Machines should have vulnerability findings resolved", ResourceID: vm1,
		}}})
		stage("Azure Policy Scan", &renderers.ReportData{AzurePolicy: []*models.AzurePolicyResult{{
			SubscriptionID: subID, SubscriptionName: subName, PolicyDisplayName: "Require a tag on resources",
			ComplianceState: "NonCompliant", Type: vmType, Name: "vm-web", ResourceGroupName: rg, ResourceID: vm1,
			PolicyAssignmentID:   "/subscriptions/" + subID + "/providers/Microsoft.Authorization/policyAssignments/require-tags",
			PolicyAssignmentName: "require-tags",
		}}})
	}
	if err := st.FinalizeSession(ctx, sess.ID, store.SessionStatusCompleted, ""); err != nil {
		return "", fmt.Errorf("finalize session: %w", err)
	}
	// The count columns drive previous-session lookups, deltas and trends.
	if err := st.SaveSessionSummary(ctx, sess.ID, findings.Build(definitions, results, len(resources))); err != nil {
		return "", fmt.Errorf("save session summary: %w", err)
	}
	return sess.ID, nil
}

type graphRec struct {
	id, resourceType, text string
	category               models.RecommendationCategory
	impact                 models.RecommendationImpact
}

func graph(id, resourceType, text string, category models.RecommendationCategory, impact models.RecommendationImpact) graphRec {
	return graphRec{id: id, resourceType: resourceType, text: text, category: category, impact: impact}
}

func (g graphRec) on(resourceID, name string) *models.GraphResult {
	return &models.GraphResult{
		RecommendationID: g.id, ResourceType: g.resourceType, Recommendation: g.text,
		ResourceID: resourceID, SubscriptionID: subID, SubscriptionName: subName, ResourceGroup: rg, Name: name,
		Category: g.category, Impact: g.impact, Source: "AZQR",
	}
}

// noJobs is a service.Jobs that cannot start scans, so the harness never reaches Azure.
type noJobs struct{}

func (noJobs) StartScan(service.ScanRequest) (*service.ScanJob, error) {
	return nil, service.ErrUnavailable
}
func (noJobs) ListScans() []service.ScanJob             { return nil }
func (noJobs) GetScan(string) (*service.ScanJob, error) { return nil, service.ErrNotFound }
func (noJobs) CancelScan(string) error                  { return service.ErrNotFound }
func (noJobs) ListScopes(context.Context) (*service.ScopeList, error) {
	return &service.ScopeList{}, nil
}
func (noJobs) Close() {}
func (noJobs) SubscribeScan(string) (<-chan service.JobEvent, func(), error) {
	return nil, nil, service.ErrNotFound
}
