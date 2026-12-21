// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"
	"sync"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/scanners"
)

// CostStage executes Cost analysis scan.
type CostStage struct {
	*BaseStage
}

// NewCostStage creates the cost analysis stage.
func NewCostStage() *CostStage {
	return &CostStage{
		BaseStage: NewBaseStage("Cost Analysis Scan", false),
	}
}

// Skip reports whether the cost analysis stage is disabled for this scan.
func (s *CostStage) Skip(sc *ScanContext) bool {
	return !sc.Params.Stages.IsStageEnabled(models.StageNameCost)
}

// Execute runs the cost analysis stage.
func (s *CostStage) Execute(ctx context.Context, sc *ScanContext) error {
	subCount := len(sc.Subscriptions)
	if subCount == 0 {
		sc.ReportData.Cost = nil
		return nil
	}

	// Worker count is capped at the costLimiter burst (2) so no worker ever
	// waits for a token that another worker already holds. More workers than
	// burst capacity just adds goroutine overhead without increasing throughput.
	const numCostWorkers = 2
	workerCount := min(numCostWorkers, subCount)

	jobs := make(chan string, subCount)
	results := make(chan []*models.CostResult, subCount)

	// The first worker error stops further queries; workers still drain the job queue.
	var (
		errMu    sync.Mutex
		firstErr error
	)

	// Start worker pool
	var workerWg sync.WaitGroup
	for range workerCount {
		workerWg.Add(1)
		go func() {
			defer workerWg.Done()
			// Create a new CostScanner per worker to avoid race conditions
			// since CostScanner stores state in struct fields during Scan()
			workerScanner := scanners.CostScanner{}
			for subID := range jobs {
				errMu.Lock()
				failed := firstErr != nil
				errMu.Unlock()
				if failed {
					continue
				}
				scannerConfig := &models.ScannerConfig{
					Cred:           sc.Cred,
					ClientOptions:  sc.ClientOptions,
					SubscriptionID: subID,
				}
				result, err := workerScanner.Scan(ctx, scannerConfig)
				if err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					continue
				}
				if len(result) > 0 {
					results <- result
				}
			}
		}()
	}

	// Send subscription jobs to workers
	for subID := range sc.Subscriptions {
		jobs <- subID
	}
	close(jobs)

	// Wait for workers to finish and close results channel
	go func() {
		workerWg.Wait()
		close(results)
	}()

	// Collect results from all workers
	var allCosts []*models.CostResult
	for result := range results {
		allCosts = append(allCosts, result...)
	}
	if firstErr != nil {
		return firstErr
	}

	// Aggregate all cost items into report data
	sc.ReportData.Cost = allCosts

	return nil
}
