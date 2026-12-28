// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package scanners

import "testing"

func TestDiagnosticSettingsRecommendationsHaveGuidance(t *testing.T) {
	for resourceType, recs := range GetRecommendations() {
		for id, rec := range recs {
			if rec.LongDescription == "" {
				t.Errorf("%s (%s): empty long description", id, resourceType)
			}
			if len(rec.LearnMoreLink) == 0 || rec.LearnMoreLink[0].URL == "" {
				t.Errorf("%s (%s): missing learn more URL", id, resourceType)
			}
		}
	}
}

func TestParseResourceID(t *testing.T) {
	valid := "/subscriptions/S/resourceGroups/R/providers/Microsoft.Storage/storageAccounts/A/providers/microsoft.insights/diagnosticSettings/ds"
	tests := []struct {
		name   string
		in     *string
		want   string
		wantOK bool
	}{
		{"valid", &valid, "/subscriptions/s/resourcegroups/r/providers/microsoft.storage/storageaccounts/a", true},
		{"nil", nil, "", false},
		{"not a diagnostic setting", func() *string { s := "/subscriptions/x"; return &s }(), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseResourceID(tt.in)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("parseResourceID() = %q, %v; want %q, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
