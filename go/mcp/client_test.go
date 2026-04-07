package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/microsoft/agent-framework/go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockTransport_SendToolsList(t *testing.T) {
	toolDefs := []mcp.MCPToolDef{
		{
			Name:        "echo",
			Description: "Echoes input text",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
		},
		{
			Name:        "add",
			Description: "Adds two numbers",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{"type": "number"}, "b": map[string]any{"type": "number"}}},
		},
	}

	transport := mcp.NewMockTransport(func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		assert.Equal(t, "2.0", req.JSONRPC)
		assert.Equal(t, "tools/list", req.Method)

		result := mcp.MCPToolsListResult{Tools: toolDefs}
		rawResult, err := json.Marshal(result)
		require.NoError(t, err)

		return mcp.JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  json.RawMessage(rawResult),
		}
	})

	req := mcp.JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "tools/list",
	}

	resp, err := transport.Send(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "2.0", resp.JSONRPC)
	assert.Equal(t, 1, resp.ID)
	assert.Nil(t, resp.Error)
	assert.NotEmpty(t, resp.Result)

	var listResult mcp.MCPToolsListResult
	require.NoError(t, json.Unmarshal(resp.Result, &listResult))
	assert.Len(t, listResult.Tools, 2)
	assert.Equal(t, "echo", listResult.Tools[0].Name)
	assert.Equal(t, "add", listResult.Tools[1].Name)
}

func TestMockTransport_Close(t *testing.T) {
	transport := mcp.NewMockTransport(func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		return mcp.JSONRPCResponse{}
	})
	assert.NoError(t, transport.Close())
}

func TestJSONRPCError_Error(t *testing.T) {
	e := &mcp.JSONRPCError{Code: -32601, Message: "Method not found"}
	assert.Equal(t, "Method not found", e.Error())
}

func TestMockTransport_ErrorResponse(t *testing.T) {
	transport := mcp.NewMockTransport(func(req mcp.JSONRPCRequest) mcp.JSONRPCResponse {
		return mcp.JSONRPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &mcp.JSONRPCError{Code: -32601, Message: "Method not found"},
		}
	})

	req := mcp.JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      42,
		Method:  "unknown/method",
	}

	resp, err := transport.Send(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, 42, resp.ID)
	require.NotNil(t, resp.Error)
	assert.Equal(t, -32601, resp.Error.Code)
	assert.Equal(t, "Method not found", resp.Error.Message)
}
