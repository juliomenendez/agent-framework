package hosting

import (
	"encoding/json"
	"net/http"

	af "github.com/microsoft/agent-framework/go"
)

// ChatMessageDTO is the JSON representation of a chat message.
type ChatMessageDTO struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest is the incoming JSON body for agent invocations.
type ChatRequest struct {
	Messages []ChatMessageDTO `json:"messages"`
}

// ChatResponse is the outgoing JSON body returned after agent invocation.
type ChatResponse struct {
	Messages []ChatMessageDTO `json:"messages"`
	AgentID  string           `json:"agent_id,omitempty"`
}

// AgentHandler exposes an af.Agent over HTTP.
type AgentHandler struct {
	agent af.Agent
}

// NewAgentHandler creates a new AgentHandler for the given agent.
func NewAgentHandler(agent af.Agent) *AgentHandler {
	return &AgentHandler{agent: agent}
}

// ServeHTTP handles HTTP requests. Only POST is accepted.
// Returns 405 for non-POST methods, 400 for bad/empty requests, 500 on agent errors.
func (h *AgentHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}

	if len(req.Messages) == 0 {
		http.Error(w, "bad request: messages must not be empty", http.StatusBadRequest)
		return
	}

	messages := make([]af.Message, 0, len(req.Messages))
	for _, dto := range req.Messages {
		role := af.Role(dto.Role)
		messages = append(messages, af.NewTextMessage(role, dto.Content))
	}

	resp, err := h.agent.Run(r.Context(), messages)
	if err != nil {
		http.Error(w, "internal server error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	var outMessages []ChatMessageDTO
	for _, msg := range resp.Messages {
		outMessages = append(outMessages, ChatMessageDTO{
			Role:    string(msg.Role),
			Content: msg.Text(),
		})
	}

	out := ChatResponse{
		Messages: outMessages,
		AgentID:  resp.AgentID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(out)
}
