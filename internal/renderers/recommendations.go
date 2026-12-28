// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

// Package renderers holds the report data and shared rendering helpers.
package renderers

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Azure/azqr/internal/graph"
	"github.com/Azure/azqr/internal/models"
	"github.com/Azure/azqr/internal/scanners"

	"github.com/rs/zerolog/log"
)

// collectRecommendations returns the enabled recommendations keyed by ID, the sorted IDs, and the
// number of resource types that have graph recommendations.
func collectRecommendations() (map[string]models.GraphRecommendation, []string, int) {
	_, serviceScanners := models.GetScanners()
	graphScanner := graph.NewScanner(serviceScanners, nil, nil)
	graphRec := graphScanner.GetRecommendations()
	diagSettingsRec := scanners.GetRecommendations()

	graphRecommendations := map[string]models.GraphRecommendation{}
	for _, scanner := range serviceScanners {
		for _, t := range scanner.ResourceTypes() {
			for _, r := range graphRec[strings.ToLower(t)] {
				if strings.Contains(r.GraphQuery, "cannot-be-validated-with-arg") ||
					strings.Contains(r.GraphQuery, "under-development") ||
					strings.Contains(r.GraphQuery, "under development") ||
					strings.EqualFold(r.MetadataState, "disabled") {
					continue
				}
				graphRecommendations[r.RecommendationID] = r
			}
			for _, r := range diagSettingsRec[strings.ToLower(t)] {
				graphRecommendations[r.RecommendationID] = r
			}
		}
	}

	graphKeys := make([]string, 0, len(graphRecommendations))
	for k := range graphRecommendations {
		graphKeys = append(graphKeys, k)
	}
	sort.Strings(graphKeys)

	return graphRecommendations, graphKeys, len(graphRec)
}

// RecommendationInfo is one recommendation of the catalog.
type RecommendationInfo struct {
	RecommendationID string `json:"recommendationId"`
	ResourceType     string `json:"resourceType"`
	Category         string `json:"category"`
	Impact           string `json:"impact"`
	Recommendation   string `json:"recommendation"`
	LearnMoreURL     string `json:"learnMoreUrl,omitempty"`
}

// GetRecommendationCatalog returns every enabled recommendation sorted by ID.
func GetRecommendationCatalog() []RecommendationInfo {
	recs, keys, _ := collectRecommendations()
	out := make([]RecommendationInfo, 0, len(keys))
	for _, k := range keys {
		r := recs[k]
		info := RecommendationInfo{
			RecommendationID: r.RecommendationID,
			ResourceType:     r.ResourceType,
			Category:         r.Category,
			Impact:           r.Impact,
			Recommendation:   r.Recommendation,
		}
		if len(r.LearnMoreLink) > 0 {
			info.LearnMoreURL = r.LearnMoreLink[0].URL
		}
		out = append(out, info)
	}
	return out
}

// GetAllRecommendations lists all supported recommendations, as a Markdown table when md is true and as plain text otherwise.
func GetAllRecommendations(md bool) string {
	graphRecommendations, graphKeys, typeCount := collectRecommendations()
	var output string

	if md {
		output += "## Recommendations List\n\n"
		output += fmt.Sprintf("Total Supported Azure Resource Types: %d\n\n", typeCount)
		output += "|  | Id | Resource Type | Category | Impact | Recommendation | Learn\n"
		output += "---|---|---|---|---|---|---\n"

		i := 0

		var outputSb97 strings.Builder
		for _, k := range graphKeys {
			r := graphRecommendations[k]
			i++
			fmt.Fprintf(&outputSb97, "%d | %s | %s | %s | %s | %s | [Learn](%s)\n", i, r.RecommendationID, r.ResourceType, r.Category, r.Impact, r.Recommendation, r.LearnMoreLink[0].URL)
		}
		output += outputSb97.String()
	} else {
		j := make([]map[string]string, 0, len(graphKeys))

		for _, k := range graphKeys {
			r := graphRecommendations[k]
			j = append(j, map[string]string{
				"recommendationId": r.RecommendationID,
				"resourceType":     r.ResourceType,
				"category":         r.Category,
				"impact":           r.Impact,
				"recommendation":   r.Recommendation,
				"learnMoreUrl":     r.LearnMoreLink[0].URL,
			})
		}

		// print j as json to stdout
		js, err := json.MarshalIndent(j, "", "\t")
		if err != nil {
			log.Fatal().Err(err).Msg("error marshaling data:")
		}
		output = string(js)
	}

	return output
}
