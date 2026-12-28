// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package pipeline provides a composable pipeline pattern for the scan execution flow.
// The pipeline breaks down the monolithic Scan() method into discrete, testable stages.
package pipeline

import (
	"context"
	"maps"
	"time"

	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/rs/zerolog/log"
)

// ScanContext carries the state shared by the pipeline stages during a scan.
type ScanContext struct {
	Cred          azcore.TokenCredential
	ClientOptions *arm.ClientOptions
	Subscriptions map[string]string
	StartTime     time.Time
	Params        *models.ScanParams
	// Accumulated data through pipeline stages
	ReportData *renderers.ReportData
	// Profiler instance (if profiling is enabled)
	Profiler interface {
		Cleanup()
	}
}

// GetParams returns the ScanParams. This is a helper to avoid exposing internal package.
// Stages should type assert to *models.ScanParams.
func (sc *ScanContext) GetParams() interface{} {
	return sc.Params
}

// Stage represents a single stage in the scan pipeline.
// Each stage is a composable unit that processes the scan context.
type Stage interface {
	// Name returns the stage name for logging and metrics.
	Name() string

	// Execute runs the stage logic, modifying the scan context.
	// Returns error if the stage fails critically.
	Execute(ctx context.Context, sc *ScanContext) error

	// Skip determines if this stage can be skipped based on context.
	// For example, skip Graph stage if UseGraphRecommendations is false.
	Skip(sc *ScanContext) bool
}

// Pipeline orchestrates the execution of multiple stages in sequence.
type Pipeline struct {
	stages    []Stage
	metrics   *Metrics
	observers []StageObserver
	progress  []StageProgressObserver
}

// StageStatus describes the outcome of a single stage as reported to StageObserver.
type StageStatus string

const (
	// StageStatusExecuted means the stage ran and returned a nil error.
	StageStatusExecuted StageStatus = "executed"
	// StageStatusSkipped means the stage's Skip(ctx) returned true, so Execute never ran.
	StageStatusSkipped StageStatus = "skipped"
	// StageStatusRunning is reported once, when a stage starts executing.
	StageStatusRunning StageStatus = "running"
	// StageStatusFailed means the stage ran and returned a non-nil error.
	StageStatusFailed StageStatus = "failed"
)

// StageObserver reacts to the completion (executed, skipped, or failed) of each pipeline
// stage. Pipeline.Execute notifies every registered observer immediately after a stage
// resolves, and before deciding whether to continue to the next stage, so an observer can
// persist partial progress even when a later stage goes on to fail.
//
// A Pipeline with no registered observers behaves exactly as it did before this type was
// added: the observer-notification calls are unconditional but become no-ops over an empty
// slice.
type StageObserver interface {
	StageCompleted(ctx context.Context, sc *ScanContext, stageName string, position int, status StageStatus, duration time.Duration, err error)
}

// StageEvent describes a stage start or end. It carries no resource data.
type StageEvent struct {
	Stage    string
	Position int // 1-based
	Total    int
	Status   StageStatus
	// StartedAt is when the stage began; for a skipped stage it equals EndedAt.
	StartedAt time.Time
	// EndedAt is zero while the stage is running.
	EndedAt  time.Time
	Duration time.Duration
	Err      error
}

// StageProgressObserver is an optional capability of a StageObserver: observers that also
// implement it receive a running event when each stage starts and one closing event (executed,
// failed or skipped) when it ends. Skipped stages emit a single event.
type StageProgressObserver interface {
	StageProgress(ev StageEvent)
}

// Metrics tracks performance of each pipeline stage.
type Metrics struct {
	TotalDuration  time.Duration
	StageDurations map[string]time.Duration
	StageErrors    map[string]error
	StagesExecuted int
	StagesSkipped  int
}

// NewPipeline creates a new scan pipeline with the given stages.
func NewPipeline(stages ...Stage) *Pipeline {
	return &Pipeline{
		stages: stages,
		metrics: &Metrics{
			StageDurations: make(map[string]time.Duration),
			StageErrors:    make(map[string]error),
		},
	}
}

// AddObserver registers o to be notified after every stage completes (executed, skipped, or
// failed). Returns the Pipeline for fluent chaining. Safe to call with a nil observer, which
// is ignored.
func (p *Pipeline) AddObserver(o StageObserver) *Pipeline {
	if o != nil {
		p.observers = append(p.observers, o)
		if po, ok := o.(StageProgressObserver); ok {
			p.progress = append(p.progress, po)
		}
	}
	return p
}

// AddProgressObserver registers o to receive stage start and end events without also having to
// implement StageObserver. Safe to call with a nil observer, which is ignored.
func (p *Pipeline) AddProgressObserver(o StageProgressObserver) *Pipeline {
	if o != nil {
		p.progress = append(p.progress, o)
	}
	return p
}

// notify calls StageCompleted on every registered observer. No-op when there are none.
func (p *Pipeline) notify(ctx context.Context, sc *ScanContext, stageName string, position int, status StageStatus, duration time.Duration, err error) {
	for _, o := range p.observers {
		o.StageCompleted(ctx, sc, stageName, position, status, duration, err)
	}
}

// report notifies observers of a stage outcome and emits the matching progress event.
func (p *Pipeline) report(ctx context.Context, sc *ScanContext, name string, pos int, status StageStatus, started, ended time.Time, dur time.Duration, err error) {
	p.notify(ctx, sc, name, pos, status, dur, err)
	p.emit(StageEvent{Stage: name, Position: pos, Total: len(p.stages), Status: status, StartedAt: started, EndedAt: ended, Duration: dur, Err: err})
}

// emit sends ev to every observer that implements StageProgressObserver.
func (p *Pipeline) emit(ev StageEvent) {
	for _, o := range p.progress {
		o.StageProgress(ev)
	}
}

// Execute runs all pipeline stages in sequence. It stops with the context's error before
// starting a stage once ctx is cancelled.
func (p *Pipeline) Execute(ctx context.Context, sc *ScanContext) error {
	startTime := time.Now()
	log.Info().
		Int("stages", len(p.stages)).
		Msg("Scan started")

	for i, stage := range p.stages {
		stageName := stage.Name()

		if err := ctx.Err(); err != nil {
			return err
		}

		// Check if stage can be skipped
		if stage.Skip(sc) {
			log.Debug().
				Str("stage", stageName).
				Int("position", i+1).
				Msg("Skipping stage")
			p.metrics.StagesSkipped++
			now := time.Now()
			p.report(ctx, sc, stageName, i+1, StageStatusSkipped, now, now, 0, nil)
			continue
		}

		// Execute stage
		log.Debug().
			Str("stage", stageName).
			Int("position", i+1).
			Int("total", len(p.stages)).
			Msg("Executing stage")

		stageStart := time.Now()
		p.emit(StageEvent{Stage: stageName, Position: i + 1, Total: len(p.stages), Status: StageStatusRunning, StartedAt: stageStart})
		err := stage.Execute(ctx, sc)
		stageDuration := time.Since(stageStart)
		stageEnd := stageStart.Add(stageDuration)

		p.metrics.StageDurations[stageName] = stageDuration
		p.metrics.StagesExecuted++

		if err != nil {
			log.Error().
				Err(err).
				Str("stage", stageName).
				Dur("duration", stageDuration).
				Msg("Stage failed")
			p.metrics.StageErrors[stageName] = err
			p.report(ctx, sc, stageName, i+1, StageStatusFailed, stageStart, stageEnd, stageDuration, err)
			return err
		}

		log.Debug().
			Str("stage", stageName).
			Dur("duration", stageDuration).
			Msg("Stage completed")
		p.report(ctx, sc, stageName, i+1, StageStatusExecuted, stageStart, stageEnd, stageDuration, nil)
	}

	p.metrics.TotalDuration = time.Since(startTime)

	log.Debug().
		Dur("total_duration", p.metrics.TotalDuration).
		Int("executed", p.metrics.StagesExecuted).
		Int("skipped", p.metrics.StagesSkipped).
		Msg("Scan completed")

	return nil
}

// Metrics returns a copy of the pipeline's current execution metrics. Safe to call after
// Execute returns, whether it returned an error or not.
func (p *Pipeline) Metrics() Metrics {
	m := *p.metrics
	m.StageDurations = maps.Clone(m.StageDurations)
	m.StageErrors = maps.Clone(m.StageErrors)
	return m
}

// LogMetrics logs detailed pipeline metrics (for debug mode).
func (p *Pipeline) LogMetrics() {
	log.Debug().Msg("=== Scan Performance Metrics ===")
	for i, stage := range p.stages {
		stageName := stage.Name()
		if duration, ok := p.metrics.StageDurations[stageName]; ok {
			percentage := float64(duration) / float64(p.metrics.TotalDuration) * 100
			log.Debug().
				Int("position", i+1).
				Str("stage", stageName).
				Dur("duration", duration).
				Float64("percentage", percentage).
				Msg("Stage metrics")
		}
	}
	log.Debug().
		Dur("total", p.metrics.TotalDuration).
		Int("executed", p.metrics.StagesExecuted).
		Int("skipped", p.metrics.StagesSkipped).
		Msg("=== End Scan Metrics ===")
}

// BaseStage provides default implementations for Stage interface.
// Stages can embed this to inherit default behavior.
type BaseStage struct {
	name     string
	required bool
}

// NewBaseStage creates a base stage with name and required flag.
func NewBaseStage(name string, required bool) *BaseStage {
	return &BaseStage{
		name:     name,
		required: required,
	}
}

// Name implements Stage.Name().
func (s *BaseStage) Name() string {
	return s.name
}

// Skip implements Stage.Skip().
// By default, required stages cannot be skipped.
func (s *BaseStage) Skip(_ *ScanContext) bool {
	return !s.required
}
