// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"
	"fmt"

	"github.com/Azure/azqr/internal/scanners"
	"github.com/rs/zerolog/log"
)

// ResourceDiscoveryStage fetches all resources from Azure Resource Graph.
type ResourceDiscoveryStage struct {
	*BaseStage
}

// NewResourceDiscoveryStage creates the resource discovery stage.
func NewResourceDiscoveryStage() *ResourceDiscoveryStage {
	return &ResourceDiscoveryStage{
		BaseStage: NewBaseStage("Resource Discovery", true),
	}
}

// Execute runs the resource discovery stage.
func (s *ResourceDiscoveryStage) Execute(ctx context.Context, sc *ScanContext) error {
	scanner := scanners.ResourceDiscovery{}

	resources, excludedResources := scanner.GetAllResources(
		ctx,
		sc.Cred,
		sc.Subscriptions,
		sc.Params.Filters,
	)

	sc.ReportData.Resources = resources
	sc.ReportData.ExludedResources = excludedResources

	// Only enforce the Excel row limit when Excel output is actually requested.
	const excelMaxRows = 1048566
	if sc.Params.Xlsx && len(resources) > excelMaxRows {
		return fmt.Errorf("resource count (%d) exceeds Excel's maximum row limit (%d); use --csv or --json instead",
			len(resources), excelMaxRows)
	}

	log.Info().
		Int("resources", len(resources)).
		Int("excluded", len(excludedResources)).
		Msg("Discovered resources")

	return nil
}
