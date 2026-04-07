package agentframework

import "github.com/google/uuid"

// AgentSession holds per-session state for multi-turn conversations.
type AgentSession struct {
	ID               string
	ServiceSessionID string
	State            map[string]any
}

// SessionOption configures an AgentSession.
type SessionOption func(*AgentSession)

// NewSession creates a new AgentSession with a generated UUID and empty state.
func NewSession(opts ...SessionOption) *AgentSession {
	s := &AgentSession{
		ID:    uuid.New().String(),
		State: make(map[string]any),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// WithSessionID sets the session ID.
func WithSessionID(id string) SessionOption {
	return func(s *AgentSession) {
		s.ID = id
	}
}

// SessionContext carries all inputs and outputs for a single agent run within a session.
type SessionContext struct {
	InputMessages   []Message
	ContextMessages map[string][]Message
	Instructions    []string
	Tools           []*FunctionTool
	Response        *AgentResponse
	Metadata        map[string]any
}

// NewSessionContext creates a SessionContext with the given input messages.
func NewSessionContext(input []Message) *SessionContext {
	return &SessionContext{
		InputMessages:   input,
		ContextMessages: make(map[string][]Message),
		Metadata:        make(map[string]any),
	}
}

// AllMessages returns all messages in order: instructions, context messages, then input messages.
func (sc *SessionContext) AllMessages() []Message {
	var msgs []Message
	for _, instr := range sc.Instructions {
		msgs = append(msgs, NewSystemMessage(instr))
	}
	for _, contextMsgs := range sc.ContextMessages {
		msgs = append(msgs, contextMsgs...)
	}
	msgs = append(msgs, sc.InputMessages...)
	return msgs
}
