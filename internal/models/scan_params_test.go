// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package models

import "testing"

func boolPtr(b bool) *bool {
	return &b
}

func TestNewScanParamsWithDefaultsXlsxJsonDefaultOff(t *testing.T) {
	tests := []struct {
		name     string
		args     ScanArgs
		wantXlsx bool
		wantJSON bool
	}{
		{
			name:     "nil Xlsx and Json default to false",
			args:     ScanArgs{},
			wantXlsx: false,
			wantJSON: false,
		},
		{
			name:     "explicit true is honored",
			args:     ScanArgs{Xlsx: boolPtr(true), JSON: boolPtr(true)},
			wantXlsx: true,
			wantJSON: true,
		},
		{
			name:     "explicit false stays false",
			args:     ScanArgs{Xlsx: boolPtr(false), JSON: boolPtr(false)},
			wantXlsx: false,
			wantJSON: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewScanParamsWithDefaults(tt.args)
			if got.Xlsx != tt.wantXlsx {
				t.Errorf("NewScanParamsWithDefaults().Xlsx = %v, want %v", got.Xlsx, tt.wantXlsx)
			}
			if got.JSON != tt.wantJSON {
				t.Errorf("NewScanParamsWithDefaults().Json = %v, want %v", got.JSON, tt.wantJSON)
			}
		})
	}
}

func TestNewScanParamsForPluginsXlsxJsonDefaultOff(t *testing.T) {
	tests := []struct {
		name     string
		args     PluginScanArgs
		wantXlsx bool
		wantJSON bool
	}{
		{
			name:     "nil Xlsx and Json default to false",
			args:     PluginScanArgs{},
			wantXlsx: false,
			wantJSON: false,
		},
		{
			name:     "explicit true is honored",
			args:     PluginScanArgs{Xlsx: boolPtr(true), JSON: boolPtr(true)},
			wantXlsx: true,
			wantJSON: true,
		},
		{
			name:     "explicit false stays false",
			args:     PluginScanArgs{Xlsx: boolPtr(false), JSON: boolPtr(false)},
			wantXlsx: false,
			wantJSON: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewScanParamsForPlugins(tt.args)
			if got.Xlsx != tt.wantXlsx {
				t.Errorf("NewScanParamsForPlugins().Xlsx = %v, want %v", got.Xlsx, tt.wantXlsx)
			}
			if got.JSON != tt.wantJSON {
				t.Errorf("NewScanParamsForPlugins().Json = %v, want %v", got.JSON, tt.wantJSON)
			}
		})
	}
}

func TestBuildScanParamsReturnsErrorsInsteadOfExiting(t *testing.T) {
	cases := map[string]ScanArgs{
		"unknown stage param": {StageParams: []string{"plugin.nope=1"}},
		"malformed param":     {StageParams: []string{"oops"}},
		"unknown stage":       {Stages: []string{"nope"}},
		"mg with sub":         {ManagementGroups: []string{"mg"}, Subscriptions: []string{"s"}},
		"rg without sub":      {ResourceGroups: []string{"rg"}},
		"missing filters":     {FiltersFile: "does-not-exist.yaml"},
	}
	for name, args := range cases {
		if _, err := BuildScanParams(args); err == nil {
			t.Errorf("%s: BuildScanParams() error = nil, want an error", name)
		}
	}

	yes := true
	p, err := BuildScanParams(ScanArgs{ManagementGroups: []string{"mg"}, Plugins: []string{"carbon"}, JSON: &yes})
	if err != nil {
		t.Fatalf("BuildScanParams() error = %v", err)
	}
	if !p.EnabledInternalPlugins["carbon"] || len(p.ManagementGroups) != 1 || p.Xlsx || !p.JSON || !p.Mask {
		t.Errorf("params = %+v, want plugin, management group, json only, masked", p)
	}
}
