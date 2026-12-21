// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
)

func handleScanPrompt() func(context.Context, mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	return func(_ context.Context, request mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		subID := request.Params.Arguments["subscription_id"]
		target, scanStep := "every Azure subscription the credential can access", "omit subscriptions to scan all of them"
		if subID != "" {
			target, scanStep = "Azure subscription "+subID, "subscriptions: pass the id above as returned by azqr_list_scopes"
		}
		prompt := `Perform a comprehensive azqr scan for %s.

Please:
1. Start a scan with azqr_start_scan (%s), wait with azqr_get_scan (waitSeconds), then review azqr_get_session and drill down with azqr_query_session
2. Analyze the results focusing on:
   - Critical and high-severity recommendations
   - Security posture from Microsoft Defender for Cloud
   - Cost optimization opportunities from Azure Advisor
   - Performance, reliability and observability concerns
   - Operational excellence improvements
3. Provide actionable recommendations for:
   - Highest priority issues to address
   - Quick wins for immediate improvement
   - Long-term architectural enhancements
   - Cost savings opportunities
`
		promptText := fmt.Sprintf(prompt, target, scanStep)
		promptMessage := mcp.NewPromptMessage(mcp.RoleUser, mcp.NewTextContent(promptText))

		return mcp.NewGetPromptResult(
			"azqr scan subscription",
			[]mcp.PromptMessage{promptMessage},
		), nil
	}
}
