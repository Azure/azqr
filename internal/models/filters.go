// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package models defines the shared data models, filters and scan parameters.
package models

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog/log"
	"gopkg.in/yaml.v3"
)

type (
	// Filters is the root of the azqr filters configuration file.
	Filters struct {
		Azqr *AzqrFilter `yaml:"azqr" json:"azqr"`
	}

	// AzqrFilter holds the include and exclude filters applied to scans.
	AzqrFilter struct {
		Include          *IncludeFilter `yaml:"include" json:"include"`
		Exclude          *ExcludeFilter `yaml:"exclude" json:"exclude"`
		iSubscriptions   map[string]bool
		iResourceGroups  map[string]bool
		iResourceTypes   map[string]bool
		iTags            map[string]string
		xSubscriptions   map[string]bool
		xResourceGroups  map[string]bool
		xServices        map[string]bool
		xRecommendations map[string]bool
		xTags            map[string]string
		resourceScope    map[string]bool
		Scanners         []IAzureScanner
	}

	// ExcludeFilter - Struct for ExcludeFilter
	ExcludeFilter struct {
		Subscriptions   []string          `yaml:"subscriptions,flow" json:"subscriptions"`
		ResourceGroups  []string          `yaml:"resourceGroups,flow" json:"resourceGroups"`
		Services        []string          `yaml:"services,flow" json:"services"`
		Recommendations []string          `yaml:"recommendations,flow" json:"recommendations"`
		Tags            map[string]string `yaml:"tags" json:"tags"`
	}

	// IncludeFilter - Struct for IncludeFilter
	IncludeFilter struct {
		Subscriptions  []string          `yaml:"subscriptions,flow" json:"subscriptions"`
		ResourceGroups []string          `yaml:"resourceGroups,flow" json:"resourceGroups"`
		ResourceTypes  []string          `yaml:"resourceTypes,flow"`
		Tags           map[string]string `yaml:"tags" json:"tags"`
	}
)

// AddSubscription adds a subscription ID to the include filter.
func (e *AzqrFilter) AddSubscription(subscriptionID string) {
	if e.iSubscriptions == nil {
		e.iSubscriptions = make(map[string]bool)
	}
	e.iSubscriptions[strings.ToLower(subscriptionID)] = true
	e.Include.Subscriptions = append(e.Include.Subscriptions, subscriptionID)
}

// AddResourceGroup adds a resource group ID to the include filter.
func (e *AzqrFilter) AddResourceGroup(resourceGroupID string) {
	if e.iResourceGroups == nil {
		e.iResourceGroups = make(map[string]bool)
	}
	e.iResourceGroups[strings.ToLower(resourceGroupID)] = true
	e.Include.ResourceGroups = append(e.Include.ResourceGroups, resourceGroupID)
}

// IsSubscriptionExcluded reports whether the subscription is excluded, either explicitly or because it is not in a non-empty include list.
func (e *AzqrFilter) IsSubscriptionExcluded(subscriptionID string) bool {
	_, ok := e.iSubscriptions[strings.ToLower(subscriptionID)]
	if ok {
		return false
	}

	// If not included, but there are included subscriptions, then exclude it
	if len(e.iSubscriptions) > 0 {
		return true
	}

	_, ok = e.xSubscriptions[strings.ToLower(subscriptionID)]
	return ok
}

// IsServiceExcluded reports whether the resource with the given ID is excluded by the subscription, resource group, resource type, service or tag filters.
func (e *AzqrFilter) IsServiceExcluded(resourceID string) bool {
	if e.isServiceStructurallyExcluded(resourceID) {
		return true
	}

	if !e.hasTagFilters() {
		return false
	}

	if included, ok := e.resourceScopeDecision(resourceID); ok {
		return !included
	}
	if len(e.iTags) > 0 {
		log.Debug().Msgf("Service is excluded because tag-filter scope is unknown: %s", resourceID)
		return true
	}
	log.Debug().Msgf("Service tag-filter scope is unknown; retaining resource for exclude-only filters: %s", resourceID)
	return false
}

// IsResourceExcluded evaluates structural and tag filters during resource discovery.
func (e *AzqrFilter) IsResourceExcluded(resourceID string, tags map[string]string) bool {
	if e.isServiceStructurallyExcluded(resourceID) {
		return true
	}

	normalizedTags := normalizeTags(tags)
	for key, value := range e.xTags {
		if resourceValue, ok := normalizedTags[key]; ok && resourceValue == value {
			return true
		}
	}
	for key, value := range e.iTags {
		if resourceValue, ok := normalizedTags[key]; !ok || resourceValue != value {
			return true
		}
	}
	return false
}

// SetResourceScope records the tag-filter decision for downstream scan results.
func (e *AzqrFilter) SetResourceScope(resourceID string, included bool) {
	if e.resourceScope == nil {
		e.resourceScope = make(map[string]bool)
	}
	e.resourceScope[strings.ToLower(resourceID)] = included
}

func (e *AzqrFilter) isServiceStructurallyExcluded(resourceID string) bool {
	t := GetResourceTypeFromResourceID(resourceID)
	if _, included := e.iResourceTypes[strings.ToLower(t)]; included {
		sID := GetSubscriptionFromResourceID(resourceID)
		excluded := e.IsSubscriptionExcluded(sID)

		if !excluded {
			rgID := GetResourceGroupIDFromResourceID(resourceID)
			excluded = e.isResourceGroupExcluded(rgID)

			if !excluded {
				_, excluded = e.xServices[strings.ToLower(resourceID)]
			}
		}

		if excluded {
			log.Debug().Msgf("Service is excluded: %s", resourceID)
		}

		return excluded
	}

	log.Debug().Msgf("Service type is excluded: %s", t)
	return true
}

// IsRecommendationExcluded reports whether the recommendation ID is in the exclude list.
func (e *AzqrFilter) IsRecommendationExcluded(recommendationID string) bool {
	_, ok := e.xRecommendations[strings.ToLower(recommendationID)]
	return ok
}

// IsResourceTypeExcluded reports whether the resource type is not in the included resource types.
func (e *AzqrFilter) IsResourceTypeExcluded(resourceType string) bool {
	_, ok := e.iResourceTypes[strings.ToLower(resourceType)]
	return !ok
}

// validateResourceGroupID validates that a resource group ID matches the expected ARM format:
// /subscriptions/{subscription-id}/resourceGroups/{resource-group-name}
func validateResourceGroupID(resourceGroupID string) error {
	parts := strings.Split(resourceGroupID, "/")

	// ARM resource group ID should have exactly 5 parts: ["", "subscriptions", "sub-id", "resourceGroups", "rg-name"]
	if len(parts) != 5 {
		return fmt.Errorf("resource group ID '%s' has incorrect format. Expected format: /subscriptions/{subscription-id}/resourceGroups/{resource-group-name}", resourceGroupID)
	}

	// Validate the structure
	if parts[0] != "" || parts[1] != "subscriptions" || parts[3] != "resourceGroups" {
		return fmt.Errorf("resource group ID '%s' has incorrect format. Expected format: /subscriptions/{subscription-id}/resourceGroups/{resource-group-name}", resourceGroupID)
	}

	// Validate subscription ID and resource group name are not empty
	if parts[2] == "" {
		return fmt.Errorf("resource group ID '%s' has empty subscription ID. Expected format: /subscriptions/{subscription-id}/resourceGroups/{resource-group-name}", resourceGroupID)
	}

	if parts[4] == "" {
		return fmt.Errorf("resource group ID '%s' has empty resource group name. Expected format: /subscriptions/{subscription-id}/resourceGroups/{resource-group-name}", resourceGroupID)
	}

	return nil
}

// NewFilters returns Filters with empty include and exclude lists.
func NewFilters() *Filters {
	filters := &Filters{
		Azqr: &AzqrFilter{
			Include: &IncludeFilter{
				Subscriptions:  []string{},
				ResourceGroups: []string{},
				ResourceTypes:  []string{},
				Tags:           map[string]string{},
			},
			Exclude: &ExcludeFilter{
				Subscriptions:   []string{},
				ResourceGroups:  []string{},
				Services:        []string{},
				Recommendations: []string{},
				Tags:            map[string]string{},
			},
			Scanners: []IAzureScanner{},
		},
	}
	return filters
}

// LoadFilters loads the filters file (when set) and the scanners it selects. It exits the
// process on invalid input; use LoadFiltersE where a failure must be reported to a caller.
func LoadFilters(filterFile string, scannerKeys []string) *Filters {
	filters, err := LoadFiltersE(filterFile, scannerKeys)
	if err != nil {
		log.Fatal().Err(err).Msg("failed loading filters")
	}
	return filters
}

// LoadFiltersE is LoadFilters returning an error instead of exiting the process.
func LoadFiltersE(filterFile string, scannerKeys []string) (*Filters, error) {
	filters := NewFilters()

	if filterFile != "" {
		if err := loadFiltersFile(filterFile, filters); err != nil {
			return nil, err
		}
	}

	filters.Azqr.iSubscriptions = lowerSet(filters.Azqr.Include.Subscriptions, "subscription", "include")

	// Validate resource group IDs
	if err := validateResourceGroupIDs(filters.Azqr.Include.ResourceGroups, "include"); err != nil {
		return nil, err
	}
	if err := validateResourceGroupIDs(filters.Azqr.Exclude.ResourceGroups, "exclude"); err != nil {
		return nil, err
	}

	filters.Azqr.iResourceGroups = lowerSet(filters.Azqr.Include.ResourceGroups, "resource group", "include")
	filters.Azqr.xResourceGroups = lowerSet(filters.Azqr.Exclude.ResourceGroups, "resource group", "exclude")
	filters.Azqr.xSubscriptions = lowerSet(filters.Azqr.Exclude.Subscriptions, "subscription", "exclude")
	filters.Azqr.xServices = lowerSet(filters.Azqr.Exclude.Services, "service", "exclude")
	filters.Azqr.xRecommendations = lowerSet(filters.Azqr.Exclude.Recommendations, "recommendation", "exclude")

	s := selectScanners(filters, scannerKeys)
	filters.Azqr.Scanners = s

	filters.Azqr.iResourceTypes = make(map[string]bool)
	for _, t := range s {
		for _, r := range t.ResourceTypes() {
			filters.Azqr.iResourceTypes[strings.ToLower(r)] = true
		}
	}

	return filters, nil
}

func loadFiltersFile(filterFile string, filters *Filters) error {
	cleanPath := filepath.Clean(filterFile)
	data, err := os.ReadFile(cleanPath) //nolint:gosec // filterFile comes from CLI flag
	if err != nil {
		return fmt.Errorf("failed reading data from file %s: %w", filterFile, err)
	}

	err = yaml.Unmarshal(data, filters)
	if err != nil {
		return fmt.Errorf("failed parsing yaml from file %s: %w", filterFile, err)
	}

	if filters.Azqr == nil {
		filters.Azqr = NewFilters().Azqr
	}
	if filters.Azqr.Include == nil {
		filters.Azqr.Include = NewFilters().Azqr.Include
	}
	if filters.Azqr.Exclude == nil {
		filters.Azqr.Exclude = NewFilters().Azqr.Exclude
	}

	filters.Azqr.iTags = normalizeTags(filters.Azqr.Include.Tags)
	filters.Azqr.xTags = normalizeTags(filters.Azqr.Exclude.Tags)
	filters.Azqr.resourceScope = make(map[string]bool)
	return nil
}

func validateResourceGroupIDs(ids []string, list string) error {
	for _, id := range ids {
		if err := validateResourceGroupID(id); err != nil {
			return fmt.Errorf("invalid resource group ID in %s list: %w", list, err)
		}
	}
	return nil
}

func lowerSet(ids []string, kind, list string) map[string]bool {
	set := make(map[string]bool)
	for _, id := range ids {
		log.Debug().Msgf("Adding %s to %s: %s", kind, list, id)
		set[strings.ToLower(id)] = true
	}
	return set
}

func selectScanners(filters *Filters, scannerKeys []string) []IAzureScanner {
	s := []IAzureScanner{}

	switch {
	case len(scannerKeys) > 1 && len(filters.Azqr.Include.ResourceTypes) > 0:
		s = appendScanners(s, filters.Azqr.Include.ResourceTypes)
		log.Debug().
			Strs("resource_types", filters.Azqr.Include.ResourceTypes).
			Int("scanners", len(s)).
			Msg("Loaded scanners by resource types")
	case len(scannerKeys) >= 1:
		s = appendScanners(s, scannerKeys)
		log.Debug().
			Strs("scanner_keys", scannerKeys).
			Int("scanners", len(s)).
			Msg("Loaded scanners by keys")
	default:
		_, s = GetScanners()
		log.Debug().
			Int("scanners", len(s)).
			Msg("Loaded all scanners")
	}
	return s
}

func appendScanners(s []IAzureScanner, keys []string) []IAzureScanner {
	for _, key := range keys {
		if scannerList, exists := ScannersFor(key); exists {
			s = append(s, scannerList...)
		}
	}
	return s
}

func (e *AzqrFilter) hasTagFilters() bool {
	return len(e.iTags) > 0 || len(e.xTags) > 0
}

func (e *AzqrFilter) resourceScopeDecision(resourceID string) (bool, bool) {
	id := strings.ToLower(resourceID)
	for {
		if included, ok := e.resourceScope[id]; ok {
			return included, true
		}
		lastSlash := strings.LastIndexByte(id, '/')
		if lastSlash <= 0 {
			return false, false
		}
		id = id[:lastSlash]
	}
}

func normalizeTags(tags map[string]string) map[string]string {
	normalized := make(map[string]string, len(tags))
	for key, value := range tags {
		normalized[strings.ToLower(strings.TrimSpace(key))] = value
	}
	return normalized
}

func (e *AzqrFilter) isResourceGroupExcluded(resourceGroupID string) bool {
	// Check if the resource group is included
	_, ok := e.iResourceGroups[strings.ToLower(resourceGroupID)]
	if ok {
		return false
	}

	// If not included, but there are included resource groups, then exclude it
	if len(e.iResourceGroups) > 0 {
		return true
	}

	// Check if the resource group is excluded
	_, ok = e.xResourceGroups[strings.ToLower(resourceGroupID)]
	return ok
}
