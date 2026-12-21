// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
)

func handleSQLESUPrompt() func(context.Context, mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	return func(_ context.Context, _ mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		prompt := `Analyze SQL Server End-of-Life and Extended Security Update (ESU) status.

Please:
1. Run the sql-eol plugin with azqr_run_plugin, wait for it with azqr_get_scan (waitSeconds), then read the session with azqr_get_session
2. Analyze the results focusing on:
   - SQL Server instances approaching or past end-of-life
   - ESU coverage and cost implications
   - Estimated costs for ESU vs migration to SQL Managed Instance
   - Potential savings from modernization
3. Provide actionable recommendations for:
   - Prioritizing migrations based on cost and risk
   - Optimizing ESU spend where migration is not immediately feasible
   - Planning timeline for end-of-support transitions
`

		promptMessage := mcp.NewPromptMessage(mcp.RoleUser, mcp.NewTextContent(prompt))

		return mcp.NewGetPromptResult(
			"analyze SQL EOL status",
			[]mcp.PromptMessage{promptMessage},
		), nil
	}
}
