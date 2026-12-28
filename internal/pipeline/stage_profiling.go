// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"

	"github.com/Azure/azqr/internal/profiling"
	"github.com/rs/zerolog/log"
)

// ProfilingStage manages profiling for the scan execution
type ProfilingStage struct {
	*BaseStage
	profiler *profiling.Profiler
}

// NewProfilingStage creates a new profiling stage
func NewProfilingStage() *ProfilingStage {
	return &ProfilingStage{
		BaseStage: NewBaseStage("Profiling Setup", true),
		profiler:  profiling.NewProfiler(),
	}
}

// Execute runs the profiling setup stage.
func (s *ProfilingStage) Execute(ctx context.Context, sc *ScanContext) error {
	// Check if profiling parameters are set
	if sc.Params.CPUProfile != "" || sc.Params.MemProfile != "" || sc.Params.TraceProfile != "" {
		if !profiling.IsProfilingAvailable() {
			log.Warn().Msg("Profiling requested but not available. Build with 'debug' tag to enable profiling.")
			return nil
		}

		log.Info().Msg("Profiling enabled")

		// Start CPU profiling
		if err := s.profiler.StartCPUProfile(sc.Params.CPUProfile); err != nil {
			log.Error().Err(err).Msg("Failed to start CPU profiling")
		}

		// Set memory profile destination
		s.profiler.SetMemoryProfile(sc.Params.MemProfile)

		// Start execution trace
		if err := s.profiler.StartTrace(sc.Params.TraceProfile); err != nil {
			log.Error().Err(err).Msg("Failed to start execution trace")
		}

		// Store profiler in context for cleanup
		sc.Profiler = s.profiler
	}

	return nil
}

// ProfilingCleanupStage handles profiling cleanup after scan completion
type ProfilingCleanupStage struct {
	*BaseStage
}

// NewProfilingCleanupStage creates a new profiling cleanup stage
func NewProfilingCleanupStage() *ProfilingCleanupStage {
	return &ProfilingCleanupStage{
		BaseStage: NewBaseStage("Profiling Cleanup", true),
	}
}

// Execute runs the profiling cleanup stage.
func (s *ProfilingCleanupStage) Execute(ctx context.Context, sc *ScanContext) error {
	if sc.Profiler != nil {
		log.Debug().Msg("Cleaning up profiling resources")
		sc.Profiler.Cleanup()
	}
	return nil
}
