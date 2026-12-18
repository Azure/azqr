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
			if len(rec.LearnMoreLink) == 0 || rec.LearnMoreLink[0].Url == "" {
				t.Errorf("%s (%s): missing learn more URL", id, resourceType)
			}
		}
	}
}
