// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package commands

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Azure/azqr/internal/store"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

func init() {
	compareCmd.Flags().StringP("output", "o", "", "Output file for comparison results (optional, prints to console if not specified)")
	compareCmd.Flags().StringP("source", "", "", "Source session ID to compare")
	compareCmd.Flags().StringP("target", "", "", "Target session ID to compare")
	rootCmd.AddCommand(compareCmd)
}

var compareCmd = &cobra.Command{
	Use:   "compare",
	Short: "Compare two azqr scan sessions",
	Long: `Compare two azqr scan sessions to identify differences in recommendations and resources.
Sessions are persisted in the azqr SQLite session store.

The comparison provides:
  - Added/removed resources (by resource ID)
  - Added/removed/changed recommendation hit counts (by recommendation ID)

The comparison is refused (with no override flag) when both sessions have a scan scope
(scope_id) or tenant (tenant_id) recorded and those values differ, since comparing two sessions
scanned against different scopes or Azure AD tenants would produce a misleading diff. A session
predating this feature, or one where tenant capture failed, simply skips that specific check.`,
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		output, _ := cmd.Flags().GetString("output")
		source, _ := cmd.Flags().GetString("source")
		target, _ := cmd.Flags().GetString("target")

		if source == "" || target == "" {
			return errors.New("both --source and --target are required")
		}

		resultStr, err := compareSessions(cmd, source, target)
		if err != nil {
			return err
		}

		if output != "" {
			if err := os.WriteFile(output, []byte(resultStr), 0600); err != nil {
				return fmt.Errorf("failed to write output file: %w", err)
			}
			log.Info().Msgf("Comparison results written to: %s", output)
			return nil
		}
		fmt.Println(resultStr)
		return nil
	},
}

// compareSessions compares two persisted sessions by ID and returns formatted results.
func compareSessions(cmd *cobra.Command, sourceID, targetID string) (string, error) {
	log.Info().Msgf("Comparing sessions %s and %s...", sourceID, targetID)

	var resultStr string
	err := withStore(cmd, func(st *store.Store) error {
		result, err := st.CompareSessions(cmdContext(cmd), sourceID, targetID)
		if err != nil {
			return fmt.Errorf("failed to compare sessions: %w", err)
		}
		resultStr = formatSessionComparisonResult(result)
		return nil
	})
	return resultStr, err
}

// formatSessionComparisonResult renders a store.SessionComparisonResult as a human-readable report.
func formatSessionComparisonResult(result *store.SessionComparisonResult) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Session Comparison Results:\nSource Session: %s\nTarget Session: %s\n\n", result.SourceSessionID, result.TargetSessionID)

	var added, removed []store.ResourceChange
	for _, rc := range result.ResourceChanges {
		if rc.ChangeType == "added" {
			added = append(added, rc)
		} else {
			removed = append(removed, rc)
		}
	}

	fmt.Fprintf(&sb, "Resources: %d added, %d removed\n", len(added), len(removed))
	writeResourceChanges(&sb, "Added Resources", "+", added)
	writeResourceChanges(&sb, "Removed Resources", "-", removed)

	if len(result.RecommendationChanges) > 0 {
		sb.WriteString("\nRecommendation Changes:\n")
		fmt.Fprintf(&sb, "%-20s | %-8s | %-50s | %10s | %10s | %10s\n",
			"Category", "Change", "Recommendation", "Old", "New", "Diff")
		sb.WriteString("---------------------------------------------------------------------------------------------------------\n")
		for _, change := range result.RecommendationChanges {
			fmt.Fprintf(&sb, "%-20s | %-8s | %-50s | %10d | %10d | %10s\n",
				change.Category, change.ChangeType, change.Recommendation,
				change.OldImpactedResources, change.NewImpactedResources, fmt.Sprintf("%+d", change.ImpactedResourcesDiff))
		}
	}

	return sb.String()
}

func writeResourceChanges(sb *strings.Builder, title, marker string, changes []store.ResourceChange) {
	if len(changes) == 0 {
		return
	}
	fmt.Fprintf(sb, "\n%s:\n", title)
	for _, rc := range changes {
		fmt.Fprintf(sb, "  %s %-60s %-30s %s\n", marker, rc.ResourceID, rc.Type, rc.Name)
	}
}
