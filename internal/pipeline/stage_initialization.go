// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package pipeline

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Azure/azqr/internal/az"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/renderers"
	"github.com/Azure/azqr/internal/scanners/registry"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/golang-jwt/jwt/v5"
	"github.com/rs/zerolog/log"
)

// InitializationStage sets up the scan context (credentials, subscriptions, etc.)
type InitializationStage struct {
	*BaseStage
}

// NewInitializationStage creates the initialization stage.
func NewInitializationStage() *InitializationStage {
	return &InitializationStage{
		BaseStage: NewBaseStage("Initialization", true),
	}
}

// Execute runs the initialization stage.
func (s *InitializationStage) Execute(ctx context.Context, sc *ScanContext) error {
	// Step 1: Check scanner registry
	s.logScannerRegistryInfo()

	// Step 2: Generate output file name
	outputFile := s.generateOutputFileName(sc.Params.OutputName)
	sc.Params.OutputName = outputFile

	// Step 3: Validate and prepare filters
	if err := s.validateAndPrepareFilters(sc.Params); err != nil {
		return err
	}

	// Step 4: Create Azure credentials
	cred, err := az.NewAzureCredentialE()
	if err != nil {
		return err
	}
	sc.Cred = cred

	// Step 5: Create client options
	sc.ClientOptions = az.NewDefaultClientOptions()

	// Step 6: Initialize report data
	reportData := renderers.NewReportData(
		outputFile,
		sc.Params.Mask,
		sc.Params.Stages,
	)
	sc.ReportData = &reportData

	// Step 7: Best-effort tenant ID capture from the credential's token. A failure here must
	// not fail the scan: the token/tenant is informational for session comparison, not required
	// for scanning to proceed.
	reportData.TenantID = s.captureTenantID(ctx, sc)

	log.Debug().Msg("Initialization stage completed")
	return nil
}

// captureTenantID acquires a token for the resource-manager scope azqr already uses for every
// ARM call, then decodes the `tid` (tenant ID) claim from it without verifying the token's
// signature: azqr does not have Azure AD's signing keys, and the token was already accepted by
// Azure AD itself when the credential obtained it, so reading a claim from a token already
// trusted is not an independent authentication step. The captured value reflects the
// credential's token tenant, which may not equal the tenant owning every individual
// subscription in scope (for example, Lighthouse/delegated-access scenarios).
func (s *InitializationStage) captureTenantID(ctx context.Context, sc *ScanContext) string {
	scope := az.GetResourceManagerEndpoint() + "/.default"
	token, err := sc.Cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{scope}})
	if err != nil {
		log.Debug().Err(err).Msg("Initialization stage: tenant ID capture skipped (token acquisition failed)")
		return ""
	}

	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(token.Token, claims); err != nil {
		log.Debug().Err(err).Msg("Initialization stage: tenant ID capture skipped (token parse failed)")
		return ""
	}

	tenantID, ok := claims["tid"].(string)
	if !ok || tenantID == "" {
		log.Debug().Msg("Initialization stage: tenant ID capture skipped (no tid claim)")
		return ""
	}
	return tenantID
}

// logScannerRegistryInfo logs information about registered scanners (debug mode)
func (s *InitializationStage) logScannerRegistryInfo() {
	scannerInfo := registry.ListScannerInfo()

	log.Debug().
		Int("total_scanners", registry.GetScannerCount()).
		Int("unique_keys", len(registry.GetScannerKeys())).
		Int("scanner_types", len(scannerInfo)).
		Msg("Scanner registry initialized")

	// Log sample of registered scanners
	sampleSize := min(5, len(scannerInfo))

	for i := range sampleSize {
		info := scannerInfo[i]
		log.Debug().
			Str("key", info.Key).
			Strs("resource_types", info.ResourceTypes).
			Int("count", info.ScannerCount).
			Msg("Registered scanner")
	}

	if len(scannerInfo) > sampleSize {
		log.Debug().Msgf("... and %d more scanners", len(scannerInfo)-sampleSize)
	}
}

// generateOutputFileName generates output file name from params
func (s *InitializationStage) generateOutputFileName(outputName string) string {
	if outputName != "" {
		return outputName
	}

	currentTime := time.Now()
	outputFileStamp := fmt.Sprintf("%d_%02d_%02d_T%02d%02d%02d",
		currentTime.Year(), currentTime.Month(), currentTime.Day(),
		currentTime.Hour(), currentTime.Minute(), currentTime.Second())

	return fmt.Sprintf("%s_%s", "azqr_action_plan", outputFileStamp)
}

// validateAndPrepareFilters validates input parameters and prepares filters
func (s *InitializationStage) validateAndPrepareFilters(params *models.ScanParams) error {
	filters := params.Filters

	log.Debug().
		Int("scanners_before", len(filters.Azqr.Scanners)).
		Msg("Filters validation starting")

	// validate input
	if len(params.ManagementGroups) > 0 && (len(params.Subscriptions) > 0 || len(params.ResourceGroups) > 0) {
		return errors.New("management group name cannot be used with a subscription ID or resource group name")
	}

	if len(params.Subscriptions) < 1 && len(params.ResourceGroups) > 0 {
		return errors.New("resource group name can only be used with a subscription ID")
	}

	if len(params.Subscriptions) > 1 && len(params.ResourceGroups) > 0 {
		return errors.New("resource group name can only be used with one subscription ID")
	}

	if len(params.Subscriptions) > 0 {
		for _, sub := range params.Subscriptions {
			filters.Azqr.AddSubscription(sub)
		}
	}

	if len(params.ResourceGroups) > 0 {
		for _, rg := range params.ResourceGroups {
			filters.Azqr.AddResourceGroup(fmt.Sprintf("/subscriptions/%s/resourceGroups/%s", params.Subscriptions[0], rg))
		}
	}

	log.Debug().
		Int("scanners_after", len(filters.Azqr.Scanners)).
		Msg("Filters validation completed")
	return nil
}
