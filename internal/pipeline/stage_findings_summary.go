// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"

	"github.com/Azure/azqr/internal/findings"
)

// FindingsSummaryStage builds the canonical recommendation summary.
type FindingsSummaryStage struct {
	*BaseStage
}

// NewFindingsSummaryStage creates a findings summary stage.
func NewFindingsSummaryStage() *FindingsSummaryStage {
	return &FindingsSummaryStage{BaseStage: NewBaseStage("Findings Summary", true)}
}

// Execute builds the summary after all recommendation-producing stages finish.
func (s *FindingsSummaryStage) Execute(ctx context.Context, sc *ScanContext) error {
	sc.ReportData.Summary = findings.Build(
		sc.ReportData.Recommendations,
		sc.ReportData.Graph,
		len(sc.ReportData.Resources),
	)
	return nil
}
