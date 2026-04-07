package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/microsoft/agent-framework/go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// buildListHandler returns a handler that responds to tools/list with the given tool definitions.
func buildListHandler(t *testing.T, defs []mcp.MCPToolDef) func(mcp.JSONRPCRequest) mcp.JSONRPCResponse {
	t.Helper()
	return func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		require.Equal(t, "tools/list", req.Method)
		raw, err := json.Marshal(mcp.MCPToolsListResult{Tools: defs})
		require.NoError(t, err)
		return mcp.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(raw)}
	}
}

func TestToolProvider_DiscoverTools_ReturnsTwoTools(t *testing.T) {
	defs := []mcp.MCPToolDef{
		{Name: "get_weather", Description: "Returns current weather", InputSchema: map[string]any{"type": "object"}},
		{Name: "search_web", Description: "Searches the web", InputSchema: map[string]any{"type": "object"}},
	}
	transport := mcp.NewMockTransport(buildListHandler(t, defs))
	provider := mcp.NewToolProvider(transport)

	tools, err := provider.DiscoverTools(context.Background())
	require.NoError(t, err)
	require.Len(t, tools, 2)

	assert.Equal(t, "get_weather", tools[0].Name)
	assert.Equal(t, "Returns current weather", tools[0].Description)
	assert.NotNil(t, tools[0].Invoke)

	assert.Equal(t, "search_web", tools[1].Name)
	assert.Equal(t, "Searches the web", tools[1].Description)
	assert.NotNil(t, tools[1].Invoke)
}

func TestToolProvider_DiscoverTools_InputSchemaPreserved(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"city": map[string]any{"type": "string"},
		},
		"required": []any{"city"},
	}
	defs := []mcp.MCPToolDef{
		{Name: "get_weather", Description: "Weather tool", InputSchema: schema},
	}
	transport := mcp.NewMockTransport(buildListHandler(t, defs))
	provider := mcp.NewToolProvider(transport)

	tools, err := provider.DiscoverTools(context.Background())
	require.NoError(t, err)
	require.Len(t, tools, 1)
	assert.Equal(t, "object", tools[0].InputSchema["type"])
}

func TestToolProvider_InvokeTool_CallsToolsCall(t *testing.T) {
	defs := []mcp.MCPToolDef{
		{Name: "echo", Description: "Echoes text", InputSchema: map[string]any{"type": "object"}},
	}

	var capturedReq mcp.JSONRPCRequest
	transport := mcp.NewMockTransport(func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		if req.Method == "tools/list" {
			raw, _ := json.Marshal(mcp.MCPToolsListResult{Tools: defs})
			return mcp.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(raw)}
		}
		// tools/call
		capturedReq = req
		result := mcp.MCPCallToolResult{
			Content: []mcp.MCPContent{{Type: "text", Text: "hello world"}},
		}
		raw, _ := json.Marshal(result)
		return mcp.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(raw)}
	})

	provider := mcp.NewToolProvider(transport)
	tools, err := provider.DiscoverTools(context.Background())
	require.NoError(t, err)
	require.Len(t, tools, 1)

	output, err := tools[0].Invoke(context.Background(), map[string]any{"text": "hello"})
	require.NoError(t, err)
	assert.Equal(t, "hello world", output)

	// Verify the tools/call request was well-formed
	assert.Equal(t, "tools/call", capturedReq.Method)
	assert.Equal(t, "2.0", capturedReq.JSONRPC)

	var params mcp.MCPCallToolParams
	require.NoError(t, json.Unmarshal(capturedReq.Params, &params))
	assert.Equal(t, "echo", params.Name)
	assert.Equal(t, "hello", params.Arguments["text"])
}

func TestToolProvider_InvokeTool_ErrorResponse(t *testing.T) {
	defs := []mcp.MCPToolDef{
		{Name: "fail_tool", Description: "Always fails", InputSchema: map[string]any{"type": "object"}},
	}

	transport := mcp.NewMockTransport(func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		if req.Method == "tools/list" {
			raw, _ := json.Marshal(mcp.MCPToolsListResult{Tools: defs})
			return mcp.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(raw)}
		}
		return mcp.JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &mcp.JSONRPCError{Code: -32000, Message: "tool execution failed"},
		}
	})

	provider := mcp.NewToolProvider(transport)
	tools, err := provider.DiscoverTools(context.Background())
	require.NoError(t, err)
	require.Len(t, tools, 1)

	_, err = tools[0].Invoke(context.Background(), map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "tool execution failed")
}

func TestToolProvider_DiscoverTools_ListError(t *testing.T) {
	transport := mcp.NewMockTransport(func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		return mcp.JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &mcp.JSONRPCError{Code: -32601, Message: "Method not found"},
		}
	})

	provider := mcp.NewToolProvider(transport)
	_, err := provider.DiscoverTools(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Method not found")
}

func TestToolProvider_InvokeTool_MultipleContentItems(t *testing.T) {
	defs := []mcp.MCPToolDef{
		{Name: "multi", Description: "Returns multiple content items", InputSchema: map[string]any{"type": "object"}},
	}

	transport := mcp.NewMockTransport(func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		if req.Method == "tools/list" {
			raw, _ := json.Marshal(mcp.MCPToolsListResult{Tools: defs})
			return mcp.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(raw)}
		}
		result := mcp.MCPCallToolResult{
			Content: []mcp.MCPContent{
				{Type: "text", Text: "part one"},
				{Type: "image", Text: "ignored"},
				{Type: "text", Text: " part two"},
			},
		}
		raw, _ := json.Marshal(result)
		return mcp.JSONRPCResponse{JSONRPC: "2.0", ID: req.ID, Result: json.RawMessage(raw)}
	})

	provider := mcp.NewToolProvider(transport)
	tools, err := provider.DiscoverTools(context.Background())
	require.NoError(t, err)

	output, err := tools[0].Invoke(context.Background(), map[string]any{})
	require.NoError(t, err)
	// Only text content is concatenated; image is skipped
	assert.Equal(t, "part one part two", output)
}
