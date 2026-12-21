// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Azure/azqr/internal/renderers"
	"github.com/mark3labs/mcp-go/mcp"
)

func (a *api) registerResources() {
	a.srv.AddResource(
		mcp.NewResource("azqr://services", "Supported services",
			mcp.WithResourceDescription("Service abbreviations and Azure resource types azqr can scan"),
			mcp.WithMIMEType("text/markdown")),
		func(context.Context, mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			st := renderers.SupportedTypes{}
			return []mcp.ResourceContents{mcp.TextResourceContents{URI: "azqr://services", MIMEType: "text/markdown", Text: st.GetAll()}}, nil
		})
	a.srv.AddResource(
		mcp.NewResource("azqr://recommendations", "Recommendations catalog",
			mcp.WithResourceDescription("Every recommendation azqr can check"),
			mcp.WithMIMEType("text/markdown")),
		func(context.Context, mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			return []mcp.ResourceContents{mcp.TextResourceContents{URI: "azqr://recommendations", MIMEType: "text/markdown", Text: renderers.GetAllRecommendations(true)}}, nil
		})
	a.srv.AddResourceTemplate(
		mcp.NewResourceTemplate("azqr://sessions/{id}/summary", "Session summary",
			mcp.WithTemplateDescription("Overview of a stored scan session: status, counts and top recommendations"),
			mcp.WithTemplateMIMEType("application/json")),
		func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
			sid := sessionIDFromURI(req.Params.URI)
			if sid == "" {
				return nil, fmt.Errorf("invalid resource URI %q: expected azqr://sessions/{id}/summary", req.Params.URI)
			}
			id, err := a.cfg.Service.ResolveSessionID(ctx, sid)
			if err != nil {
				return nil, err
			}
			ov, err := a.cfg.Service.Overview(ctx, id)
			if err != nil {
				return nil, err
			}
			b, err := json.MarshalIndent(ov, "", "  ")
			if err != nil {
				return nil, err
			}
			return []mcp.ResourceContents{mcp.TextResourceContents{URI: req.Params.URI, MIMEType: "application/json", Text: string(b)}}, nil
		})
}

// sessionIDFromURI extracts the id from azqr://sessions/{id}/summary.
func sessionIDFromURI(uri string) string {
	const prefix, suffix = "azqr://sessions/", "/summary"
	if len(uri) > len(prefix)+len(suffix) && uri[:len(prefix)] == prefix && uri[len(uri)-len(suffix):] == suffix {
		return uri[len(prefix) : len(uri)-len(suffix)]
	}
	return ""
}
