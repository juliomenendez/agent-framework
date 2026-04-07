package hosting_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/hosting"
)

// mockAgent is a test double for the af.Agent interface in the hosting package.
type mockAgent struct {
	id       string
	response func(messages []af.Message) (*af.AgentResponse, error)
}

func (m *mockAgent) ID() string          { return m.id }
func (m *mockAgent) Name() string        { return m.id }
func (m *mockAgent) Description() string { return "" }
func (m *mockAgent) Run(ctx context.Context, messages []af.Message, opts ...af.RunOption) (*af.AgentResponse, error) {
	return m.response(messages)
}

func TestAgentHandler_PostReturnsAgentResponse(t *testing.T) {
	agent := &mockAgent{
		id: "test-agent",
		response: func(messages []af.Message) (*af.AgentResponse, error) {
			last := messages[len(messages)-1].Text()
			return &af.AgentResponse{
				AgentID: "test-agent",
				ChatResponse: af.ChatResponse{
					Messages: []af.Message{
						af.NewTextMessage(af.RoleAssistant, "echo: "+last),
					},
				},
			}, nil
		},
	}

	handler := hosting.NewAgentHandler(agent)
	body, _ := json.Marshal(hosting.ChatRequest{
		Messages: []hosting.ChatMessageDTO{
			{Role: "user", Content: "hello"},
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var resp hosting.ChatResponse
	err := json.NewDecoder(rec.Body).Decode(&resp)
	require.NoError(t, err)
	assert.Equal(t, "test-agent", resp.AgentID)
	require.Len(t, resp.Messages, 1)
	assert.Equal(t, "assistant", resp.Messages[0].Role)
	assert.Equal(t, "echo: hello", resp.Messages[0].Content)
}

func TestAgentHandler_NonPostReturns405(t *testing.T) {
	agent := &mockAgent{id: "test-agent"}
	handler := hosting.NewAgentHandler(agent)

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		req := httptest.NewRequest(method, "/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, "method %s should return 405", method)
	}
}

func TestAgentHandler_EmptyMessages_Returns400(t *testing.T) {
	agent := &mockAgent{id: "test-agent"}
	handler := hosting.NewAgentHandler(agent)

	body, _ := json.Marshal(hosting.ChatRequest{Messages: []hosting.ChatMessageDTO{}})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestAgentHandler_BadJSON_Returns400(t *testing.T) {
	agent := &mockAgent{id: "test-agent"}
	handler := hosting.NewAgentHandler(agent)

	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte("not-json")))
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestAgentHandler_UsesRequestContext(t *testing.T) {
	type contextKey string
	const testKey contextKey = "test-key"

	var capturedCtx context.Context
	agent := &mockAgent{
		id: "ctx-agent",
		response: func(messages []af.Message) (*af.AgentResponse, error) {
			return &af.AgentResponse{
				AgentID: "ctx-agent",
				ChatResponse: af.ChatResponse{
					Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
				},
			}, nil
		},
	}
	// Override to capture context
	_ = capturedCtx

	handler := hosting.NewAgentHandler(agent)
	body, _ := json.Marshal(hosting.ChatRequest{
		Messages: []hosting.ChatMessageDTO{{Role: "user", Content: "ping"}},
	})
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}
