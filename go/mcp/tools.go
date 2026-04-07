package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"

	af "github.com/microsoft/agent-framework/go"
)

// ToolProvider discovers tools from an MCP server and wraps them as FunctionTools.
type ToolProvider struct {
	transport Transport
	nextID    atomic.Int64
}

// NewToolProvider creates a ToolProvider that communicates via the given Transport.
func NewToolProvider(transport Transport) *ToolProvider {
	return &ToolProvider{transport: transport}
}

// DiscoverTools sends a tools/list request to the MCP server and returns
// each discovered tool wrapped as a *af.FunctionTool.
func (p *ToolProvider) DiscoverTools(ctx context.Context) ([]*af.FunctionTool, error) {
	req := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      int(p.nextID.Add(1)),
		Method:  "tools/list",
	}

	resp, err := p.transport.Send(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("mcp: tools/list request failed: %w", err)
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("mcp: tools/list error %d: %s", resp.Error.Code, resp.Error.Message)
	}

	var listResult MCPToolsListResult
	if err := json.Unmarshal(resp.Result, &listResult); err != nil {
		return nil, fmt.Errorf("mcp: failed to decode tools/list result: %w", err)
	}

	tools := make([]*af.FunctionTool, 0, len(listResult.Tools))
	for _, def := range listResult.Tools {
		def := def // capture loop var
		tool := &af.FunctionTool{
			Name:        def.Name,
			Description: def.Description,
			InputSchema: def.InputSchema,
			Invoke:      p.makeInvoke(def.Name),
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

// makeInvoke returns an Invoke function that calls the named tool on the MCP server.
func (p *ToolProvider) makeInvoke(toolName string) func(ctx context.Context, args map[string]any) (string, error) {
	return func(ctx context.Context, args map[string]any) (string, error) {
		params := MCPCallToolParams{
			Name:      toolName,
			Arguments: args,
		}
		rawParams, err := json.Marshal(params)
		if err != nil {
			return "", fmt.Errorf("mcp: failed to marshal tool params: %w", err)
		}

		req := JSONRPCRequest{
			JSONRPC: "2.0",
			ID:      int(p.nextID.Add(1)),
			Method:  "tools/call",
			Params:  json.RawMessage(rawParams),
		}

		resp, err := p.transport.Send(ctx, req)
		if err != nil {
			return "", fmt.Errorf("mcp: tools/call request failed: %w", err)
		}
		if resp.Error != nil {
			return "", fmt.Errorf("mcp: tool %q error %d: %s", toolName, resp.Error.Code, resp.Error.Message)
		}

		var callResult MCPCallToolResult
		if err := json.Unmarshal(resp.Result, &callResult); err != nil {
			return "", fmt.Errorf("mcp: failed to decode tools/call result: %w", err)
		}

		var sb strings.Builder
		for _, c := range callResult.Content {
			if c.Type == "text" {
				sb.WriteString(c.Text)
			}
		}
		return sb.String(), nil
	}
}
