// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Azure/azqr/internal/service"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/rs/zerolog/log"
)

// toolAnnotations returns the annotation options of a tool. mcp-go defaults to destructive and
// open-world, so every hint is set explicitly.
func toolAnnotations(title string, readOnly, destructive, idempotent, openWorld bool) []mcp.ToolOption {
	return []mcp.ToolOption{
		mcp.WithTitleAnnotation(title),
		mcp.WithReadOnlyHintAnnotation(readOnly),
		mcp.WithDestructiveHintAnnotation(destructive),
		mcp.WithIdempotentHintAnnotation(idempotent),
		mcp.WithOpenWorldHintAnnotation(openWorld),
	}
}

// readOnlyTool annotates a tool that only reads stored data.
func readOnlyTool(title string) []mcp.ToolOption {
	return toolAnnotations(title, true, false, true, false)
}

// addTool registers a tool with typed input and output. The input and output schemas are
// generated from A and R, and service errors become actionable error results.
func addTool[A, R any](s *server.MCPServer, name, description string, annotations []mcp.ToolOption, h func(context.Context, mcp.CallToolRequest, A) (R, error)) {
	opts := append([]mcp.ToolOption{mcp.WithDescription(description)}, annotations...)
	opts = append(opts, mcp.WithInputSchema[A](), mcp.WithOutputSchema[R]())
	tool := mcp.NewTool(name, opts...)
	portableSchemas(&tool)
	s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var args A
		if err := req.BindArguments(&args); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Invalid arguments: %v. Check the parameter names and types.", err)), nil
		}
		res, err := h(ctx, req, args)
		if err != nil {
			return errorResult(name, err), nil
		}
		return mcp.NewToolResultStructuredOnly(res), nil
	})
}

// errorResult turns an error into a tool error result that tells the model what to do next.
// Untyped errors are logged and reported without internal details.
func errorResult(tool string, err error) *mcp.CallToolResult {
	switch service.Kind(err) {
	case service.KindInvalidArgument:
		return mcp.NewToolResultError(fmt.Sprintf("Invalid argument: %v. Fix the value and call %s again.", err, tool))
	case service.KindNotFound:
		return mcp.NewToolResultError(fmt.Sprintf("Not found: %v. List valid ids with azqr_list_sessions (sessions) or azqr_get_scan (scans).", err))
	case service.KindConflict:
		return mcp.NewToolResultError(fmt.Sprintf("Conflict: %v. Wait for the running scan with azqr_get_scan or stop it with azqr_cancel_scan, then retry.", err))
	case service.KindUnavailable:
		return mcp.NewToolResultError(fmt.Sprintf("Unavailable: %v.", err))
	default:
		log.Error().Err(err).Str("tool", tool).Msg("mcp tool failed")
		return mcp.NewToolResultError(tool + " failed unexpectedly; see the azqr server log for details.")
	}
}

// invalidf builds an error that is reported as an invalid argument.
func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", service.ErrInvalidArgument, fmt.Sprintf(format, args...))
}

// notFoundf builds an error that is reported as not found.
func notFoundf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", service.ErrNotFound, fmt.Sprintf(format, args...))
}

// portableSchemas rewrites the generated input and output schemas into constructs every MCP client
// accepts: nullable types become an anyOf of single-type branches, and a bare true schema becomes
// a free-form object.
func portableSchemas(t *mcp.Tool) {
	if len(t.RawInputSchema) > 0 {
		if raw, ok := portableSchema(t.RawInputSchema); ok {
			t.RawInputSchema = raw
		}
	}
	if raw, ok := portableSchema(t.OutputSchema); ok {
		t.OutputSchema, t.RawOutputSchema = mcp.ToolOutputSchema{}, raw
	}
}

func portableSchema(schema any) (json.RawMessage, bool) {
	b, err := json.Marshal(schema)
	if err != nil {
		return nil, false
	}
	var doc any
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, false
	}
	out, err := json.Marshal(portableNode(doc))
	if err != nil {
		return nil, false
	}
	return out, true
}

func portableNode(n any) any {
	switch v := n.(type) {
	case []any:
		for i := range v {
			v[i] = portableNode(v[i])
		}
	case map[string]any:
		for k, c := range v {
			if props, ok := c.(map[string]any); ok && (k == "properties" || k == "$defs") {
				for pk, pv := range props {
					if b, ok := pv.(bool); ok && b {
						props[pk] = map[string]any{"type": "object", "additionalProperties": true}
					}
				}
			}
			v[k] = portableNode(c)
		}
		types, ok := v["type"].([]any)
		if !ok || len(types) != 2 {
			return v
		}
		var other any
		hasNull := false
		for _, t := range types {
			if t == "null" {
				hasNull = true
			} else {
				other = t
			}
		}
		if !hasNull || other == nil {
			return v
		}
		branch := map[string]any{"type": other}
		wrapped := map[string]any{}
		for k, c := range v {
			switch k {
			case "type":
			case "description", "title", "$comment", "default":
				wrapped[k] = c
			default:
				branch[k] = c
			}
		}
		wrapped["anyOf"] = []any{map[string]any{"type": "null"}, branch}
		return wrapped
	}
	return n
}
