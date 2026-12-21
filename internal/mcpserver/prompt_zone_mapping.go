// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
)

func handleZoneMappingPrompt() func(context.Context, mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	return func(_ context.Context, _ mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		prompt := `Retrieve availability zone mappings for all Azure regions.

Please:
1. Run the zone-mapping plugin with azqr_run_plugin, wait for it with azqr_get_scan (waitSeconds), then read the session with azqr_get_session
2. Present the results showing:
   - Zone mappings per subscription
3. Explain the importance of zone mappings for:
   - High availability architecture
   - Disaster recovery planning
   - Cross-subscription zone alignment considerations
`

		promptMessage := mcp.NewPromptMessage(mcp.RoleUser, mcp.NewTextContent(prompt))

		return mcp.NewGetPromptResult(
			"get availability zone mappings",
			[]mcp.PromptMessage{promptMessage},
		), nil
	}
}
