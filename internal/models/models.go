// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package models

import (
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/rs/zerolog/log"
)

type (

	// ScannerConfig - Struct for Scanner Config
	ScannerConfig struct {
		Cred             azcore.TokenCredential
		ClientOptions    *arm.ClientOptions
		SubscriptionID   string
		SubscriptionName string
	}

	// ScanContext - Struct for Scanner Context
	ScanContext struct {
		Filters *Filters
	}

	// IAzureScanner - Interface for all Azure Scanners
	IAzureScanner interface {
		ServiceName() string
		ResourceTypes() []string
	}

	// Resource is an Azure resource discovered during a scan.
	Resource struct {
		ID             string
		SubscriptionID string
		ResourceGroup  string
		Type           string
		Location       string
		Name           string
		SkuName        string
		SkuTier        string
		SkuFamily      string
		SkuCapacity    int
		Kind           string
		Tags           map[string]string
		SLA            string
	}

	// ResourceTypeCount is the number of resources of a type in a subscription.
	ResourceTypeCount struct {
		Subscription string  `json:"Subscription"`
		ResourceType string  `json:"Resource Type"`
		Count        float64 `json:"Number of Resources"`
	}

	// GraphRecommendation is a recommendation backed by an Azure Resource Graph query.
	GraphRecommendation struct {
		RecommendationID    string   `yaml:"aprlGuid"`
		Recommendation      string   `yaml:"description"`
		Category            string   `yaml:"recommendationControl"`
		Impact              string   `yaml:"recommendationImpact"`
		ResourceType        string   `yaml:"recommendationResourceType"`
		MetadataState       string   `yaml:"recommendationMetadataState"`
		LongDescription     string   `yaml:"longDescription"`
		PotentialBenefits   string   `yaml:"potentialBenefits"`
		PgVerified          bool     `yaml:"pgVerified"`
		AutomationAvailable string   `yaml:"automationAvailable"`
		Tags                []string `yaml:"tags,omitempty"`
		GraphQuery          string   `yaml:"graphQuery,omitempty"`
		LearnMoreLink       []struct {
			Name string `yaml:"name"`
			URL  string `yaml:"url"`
		} `yaml:"learnMoreLink,flow"`
		Source string
	}

	// GraphResult is the outcome of evaluating a GraphRecommendation against a resource.
	GraphResult struct {
		RecommendationID    string
		ResourceType        string
		Recommendation      string
		LongDescription     string
		PotentialBenefits   string
		ResourceID          string
		SubscriptionID      string
		SubscriptionName    string
		ResourceGroup       string
		Name                string
		Tags                string
		Category            RecommendationCategory
		Impact              RecommendationImpact
		Learn               string
		Param1              string
		Param2              string
		Param3              string
		Param4              string
		Param5              string
		AutomationAvailable string
		Source              string
	}

	// DefenderRecommendation is a Microsoft Defender for Cloud recommendation for a resource.
	DefenderRecommendation struct {
		SubscriptionID         string
		SubscriptionName       string
		ResourceGroupName      string
		ResourceType           string
		ResourceName           string
		Category               string
		RecommendationSeverity string
		RecommendationName     string
		ActionDescription      string
		RemediationDescription string
		AzPortalLink           string
		ResourceID             string
	}

	// DefenderResult - Defender result
	DefenderResult struct {
		SubscriptionID, SubscriptionName, Name, Tier string
	}

	// CostResult - Cost result,
	CostResult struct {
		SubscriptionID, SubscriptionName, ServiceName, Value, Currency string
		From, To                                                       time.Time
	}

	// AdvisorResult - Advisor result
	AdvisorResult struct {
		RecommendationID, SubscriptionID, SubscriptionName, Type, Name, ResourceID, Category, Impact, Description string
	}

	// AzurePolicyResult - Azure Policy result
	AzurePolicyResult struct {
		SubscriptionID, SubscriptionName, PolicyDisplayName, PolicyDescription, ComplianceState, Type, Name, ResourceGroupName, ResourceID, TimeStamp, PolicyDefinitionName, PolicyDefinitionID, PolicyAssignmentName, PolicyAssignmentID string
	}

	// ArcSQLResult - Arc-enabled SQL Server result
	ArcSQLResult struct {
		SubscriptionID   string
		SubscriptionName string
		Status           string
		AzureArcServer   string
		SQLInstance      string
		ResourceGroup    string
		Version          string
		Build            string
		PatchLevel       string
		Edition          string
		VCores           string
		License          string
		DPSStatus        string
		TELStatus        string
		DefenderStatus   string
	}

	// RecommendationEngine is a placeholder type for recommendation engine behavior.
	RecommendationEngine struct{}

	// RecommendationImpact is the impact level of a recommendation.
	RecommendationImpact string
	// RecommendationCategory is the category of a recommendation.
	RecommendationCategory string
	// RecommendationType is the type of a recommendation.
	RecommendationType string
)

// Recommendation impact levels and categories.
const (
	ImpactHigh   RecommendationImpact = "High"
	ImpactMedium RecommendationImpact = "Medium"
	ImpactLow    RecommendationImpact = "Low"

	CategoryBusinessContinuity          RecommendationCategory = "BusinessContinuity"
	CategoryDisasterRecovery            RecommendationCategory = "DisasterRecovery"
	CategoryGovernance                  RecommendationCategory = "Governance"
	CategoryHighAvailability            RecommendationCategory = "HighAvailability"
	CategoryMonitoringAndAlerting       RecommendationCategory = "MonitoringAndAlerting"
	CategoryOtherBestPractices          RecommendationCategory = "OtherBestPractices"
	CategoryScalability                 RecommendationCategory = "Scalability"
	CategorySecurity                    RecommendationCategory = "Security"
	CategoryServiceUpgradeAndRetirement RecommendationCategory = "ServiceUpgradeAndRetirement"
	CategorySLA                         RecommendationCategory = "SLA"
)

// SeverityRank returns a numeric ordering rank for a recommendation impact level.
// High=3, Medium=2, Low=1. Returns (0, false) for unknown values.
func SeverityRank(impact string) (int, bool) {
	switch {
	case strings.EqualFold(impact, string(ImpactHigh)):
		return 3, true
	case strings.EqualFold(impact, string(ImpactMedium)):
		return 2, true
	case strings.EqualFold(impact, string(ImpactLow)):
		return 1, true
	default:
		return 0, false
	}
}

// MaskSubscriptionID shortens a subscription ID for logging, keeping only its last segment.
func MaskSubscriptionID(id string) string {
	const prefix = 29
	if len(id) <= prefix {
		return id
	}
	return id[prefix:]
}

// LogSubscriptionScan logs the start of a scan of a subscription for the given source, masking the subscription ID.
func LogSubscriptionScan(subscriptionID string, source string) {
	log.Info().
		Str("subscriptionID", MaskSubscriptionID(subscriptionID)).
		Str("for", source).
		Msg("Scanning")
}

// LogResourceTypeScan logs the start of a scan for the given source.
func LogResourceTypeScan(source string) {
	log.Info().
		Str("for", source).
		Msg("Scanning")
}

// LogGraphRecommendationScan logs the start of the scan of a recommendation for a resource type.
func LogGraphRecommendationScan(resourceType, recommendationID string) {
	log.Info().
		Str("recommendationId", recommendationID).
		Str("resourceType", resourceType).
		Msg("Scanning")
}

// ShouldSkipError reports whether err is an Azure error that should be skipped instead of failing the scan.
func ShouldSkipError(err error) bool {
	var respErr *azcore.ResponseError
	if errors.As(err, &respErr) {
		switch respErr.ErrorCode {
		case "MissingRegistrationForResourceProvider", "MissingSubscriptionRegistration", "DisallowedOperation", "NotFound":
			log.Warn().Msgf("Subscription failed with code: %s. Skipping Scan...", respErr.ErrorCode)
			return true
		}
	}
	return false
}

// nthSlash returns the byte index of the nth '/' in s (1-based).
// Returns -1 if fewer than n slashes exist.
func nthSlash(s string, n int) int {
	count := 0
	for i := range len(s) {
		if s[i] == '/' {
			count++
			if count == n {
				return i
			}
		}
	}
	return -1
}

// GetSubscriptionFromResourceID returns the subscription ID extracted from a resource ID.
// Resource ID format: /subscriptions/{sub}/resourceGroups/{rg}/providers/{ns}/{type}/{name}
func GetSubscriptionFromResourceID(resourceID string) string {
	// Fast path: well-formed ARM resource IDs have /subscriptions/ (15 chars) followed by a
	// 36-char UUID, so the subscription ID is always at bytes [15:51].
	if len(resourceID) >= 52 && resourceID[51] == '/' {
		return resourceID[15:51]
	}
	s2 := nthSlash(resourceID, 2)
	s3 := nthSlash(resourceID, 3)
	if s2 < 0 || s3 < 0 {
		return ""
	}
	return resourceID[s2+1 : s3]
}

// GetResourceGroupFromResourceID returns the resource group name extracted from a resource ID.
func GetResourceGroupFromResourceID(resourceID string) string {
	s4 := nthSlash(resourceID, 4)
	s5 := nthSlash(resourceID, 5)
	if s4 < 0 || s5 < 0 {
		return ""
	}
	return resourceID[s4+1 : s5]
}

// GetResourceGroupIDFromResourceID returns the resource group resource ID extracted from a resource ID.
func GetResourceGroupIDFromResourceID(resourceID string) string {
	s5 := nthSlash(resourceID, 5)
	if s5 < 0 {
		return ""
	}
	return resourceID[:s5]
}

// GetResourceTypeFromResourceID returns the resource type (provider/type) extracted from a resource ID.
// The returned string is a zero-allocation substring of resourceID.
func GetResourceTypeFromResourceID(resourceID string) string {
	s6 := nthSlash(resourceID, 6)
	s7 := nthSlash(resourceID, 7)
	if s6 < 0 || s7 < 0 {
		return ""
	}
	// The slash at s7 is already part of the substring, giving "namespace/type" directly.
	s8 := nthSlash(resourceID, 8)
	end := len(resourceID)
	if s8 >= 0 {
		end = s8
	}
	return resourceID[s6+1 : end]
}

// GetResourceNameFromResourceID returns the resource name extracted from a resource ID.
func GetResourceNameFromResourceID(resourceID string) string {
	s8 := nthSlash(resourceID, 8)
	if s8 < 0 {
		return ""
	}
	s9 := nthSlash(resourceID, 9)
	if s9 < 0 {
		return resourceID[s8+1:]
	}
	return resourceID[s8+1 : s9]
}

var (
	scannersMu  sync.RWMutex
	scannerList = map[string][]IAzureScanner{}
)

// RegisterScanners sets the scanners for a service abbreviation. It is intended to be called
// from init functions.
func RegisterScanners(key string, list []IAzureScanner) {
	scannersMu.Lock()
	defer scannersMu.Unlock()
	scannerList[key] = list
}

// ReplaceScanners swaps the whole scanner registry and returns a function restoring the
// previous one. It exists for tests.
func ReplaceScanners(m map[string][]IAzureScanner) (restore func()) {
	scannersMu.Lock()
	defer scannersMu.Unlock()
	prev := scannerList
	scannerList = m
	return func() {
		scannersMu.Lock()
		defer scannersMu.Unlock()
		scannerList = prev
	}
}

// ScannersFor returns a copy of the scanners registered for a service abbreviation and
// whether the abbreviation exists.
func ScannersFor(key string) ([]IAzureScanner, bool) {
	scannersMu.RLock()
	defer scannersMu.RUnlock()
	list, ok := scannerList[key]
	return slices.Clone(list), ok
}

// ScannerKeys returns the registered service abbreviations in sorted order.
func ScannerKeys() []string {
	scannersMu.RLock()
	defer scannersMu.RUnlock()
	keys := make([]string, 0, len(scannerList))
	for key := range scannerList {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// GetScanners returns the sorted service abbreviations and all registered scanners in that order.
func GetScanners() ([]string, []IAzureScanner) {
	keys := ScannerKeys()
	var scanners []IAzureScanner
	for _, key := range keys {
		list, _ := ScannersFor(key)
		scanners = append(scanners, list...)
	}
	return keys, scanners
}
