// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package models

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rs/zerolog/log"
)

type (
	// ScanParams holds the configuration of a scan.
	ScanParams struct {
		ManagementGroups []string
		Subscriptions    []string
		ResourceGroups   []string
		OutputName       string
		// SessionName is an optional display name for the recorded session; empty lets the store generate one.
		SessionName            string
		Stages                 *StageConfigs
		Xlsx                   bool
		Mask                   bool
		Csv                    bool
		JSON                   bool
		Debug                  bool
		ScannerKeys            []string
		Filters                *Filters
		EnabledInternalPlugins map[string]bool
		// Profiling options (only effective when built with 'debug' tag)
		CPUProfile   string
		MemProfile   string
		TraceProfile string
		Sarif        bool
		Version      string
	}

	// ScanArgs are the user-supplied arguments of a scan request.
	ScanArgs struct {
		Subscriptions  []string `json:"subscriptions,omitempty"`
		ResourceGroups []string `json:"resourceGroups,omitempty"`
		Services       []string `json:"services,omitempty"`
		Stages         []string `json:"stages,omitempty"`
		StageParams    []string `json:"stageParams,omitempty"`
		Mask           *bool    `json:"mask,omitempty"`
		// Xlsx and Json are opt-in and default to false when nil, the inverse of Mask (which
		// defaults to true for safety). File export is disabled by default so a typical MCP scan
		// does not write an Excel/JSON file to disk unless the caller explicitly requests one.
		Xlsx *bool `json:"xlsx,omitempty"`
		JSON *bool `json:"json,omitempty"`

		// The fields below are not part of the MCP tool schema; they let other callers (such as
		// the web API) express every scan option through BuildScanParams.
		ManagementGroups []string `json:"-"`
		Plugins          []string `json:"-"`
		FiltersFile      string   `json:"-"`
		Csv              *bool    `json:"-"`
		// PluginOnly builds parameters for a plugin-only scan: no stages are enabled.
		PluginOnly bool `json:"-"`
		// SessionName is an optional display name for the recorded session.
		SessionName string `json:"-"`
	}

	// PluginScanArgs are the user-supplied arguments of a plugin-only scan request.
	PluginScanArgs struct {
		Subscriptions  []string       `json:"subscriptions,omitempty"`
		ResourceGroups []string       `json:"resourceGroups,omitempty"`
		Mask           *bool          `json:"mask,omitempty"`
		Options        map[string]any `json:"options,omitempty"`
		// Xlsx and Json are opt-in and default to false when nil; see ScanArgs for the rationale.
		Xlsx *bool `json:"xlsx,omitempty"`
		JSON *bool `json:"json,omitempty"`
	}
)

// NewScanParamsWithDefaults builds scan parameters from args and exits the process when they
// are invalid; use BuildScanParams where the failure must be reported to a caller.
func NewScanParamsWithDefaults(args ScanArgs) *ScanParams {
	params, err := BuildScanParams(args)
	if err != nil {
		log.Fatal().Err(err).Msg("failed building scan parameters")
	}
	return params
}

// BuildScanParams validates args and builds the scan parameters. Unlike
// NewScanParamsWithDefaults it never exits the process. File exports are off unless requested.
func BuildScanParams(args ScanArgs) (*ScanParams, error) {
	if len(args.ManagementGroups) > 0 && (len(args.Subscriptions) > 0 || len(args.ResourceGroups) > 0) {
		return nil, errors.New("management groups cannot be combined with subscriptions or resource groups")
	}
	if len(args.ResourceGroups) > 0 && len(args.Subscriptions) != 1 {
		return nil, errors.New("resource groups require exactly one subscription")
	}

	var stages *StageConfigs
	if args.PluginOnly {
		stages = NewStageConfigs()
	} else {
		stages = NewStageConfigsWithDefaults()
		if err := stages.ApplyStages(args.Stages); err != nil {
			return nil, fmt.Errorf("invalid stages: %w", err)
		}
	}

	if err := stages.ApplyStageParams(args.StageParams); err != nil {
		return nil, fmt.Errorf("failed applying stage parameters: %w", err)
	}

	filters, err := LoadFiltersE(args.FiltersFile, args.Services)
	if err != nil {
		return nil, err
	}

	mask := args.Mask == nil || *args.Mask

	plugins := map[string]bool{}
	for _, name := range args.Plugins {
		if name != "" {
			plugins[name] = true
		}
	}

	managementGroups := args.ManagementGroups
	if managementGroups == nil {
		managementGroups = []string{}
	}

	return &ScanParams{
		ManagementGroups:       managementGroups,
		Subscriptions:          args.Subscriptions,
		ResourceGroups:         args.ResourceGroups,
		SessionName:            strings.TrimSpace(args.SessionName),
		Stages:                 stages,
		Mask:                   mask,
		Xlsx:                   args.Xlsx != nil && *args.Xlsx,
		Csv:                    args.Csv != nil && *args.Csv,
		JSON:                   args.JSON != nil && *args.JSON,
		ScannerKeys:            args.Services,
		Filters:                filters,
		EnabledInternalPlugins: plugins,
	}, nil
}

// NewScanParamsForPlugins builds ScanParams for a plugin-only scan from args.
func NewScanParamsForPlugins(args PluginScanArgs) *ScanParams {
	stages := NewStageConfigs()
	filters := LoadFilters("", []string{})
	mask := args.Mask == nil || *args.Mask

	return &ScanParams{
		ManagementGroups: []string{},
		Subscriptions:    args.Subscriptions,
		ResourceGroups:   args.ResourceGroups,
		Stages:           stages,
		Mask:             mask,
		Xlsx:             args.Xlsx != nil && *args.Xlsx,
		JSON:             args.JSON != nil && *args.JSON,
		ScannerKeys:      []string{},
		Filters:          filters,
	}
}
