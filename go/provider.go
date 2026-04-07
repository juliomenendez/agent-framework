package agentframework

import "context"

// ContextProvider is called before and after each agent run to inject or persist context.
type ContextProvider interface {
	BeforeRun(ctx context.Context, agent Agent, session *AgentSession, sc *SessionContext) error
	AfterRun(ctx context.Context, agent Agent, session *AgentSession, sc *SessionContext) error
}

// HistoryProvider extends ContextProvider with explicit message storage operations.
type HistoryProvider interface {
	ContextProvider
	GetMessages(ctx context.Context, session *AgentSession) ([]Message, error)
	SaveMessages(ctx context.Context, session *AgentSession, messages []Message) error
}

// InMemoryHistoryProvider stores conversation history in the session's State map.
type InMemoryHistoryProvider struct{}

// NewInMemoryHistoryProvider creates a new InMemoryHistoryProvider.
func NewInMemoryHistoryProvider() *InMemoryHistoryProvider {
	return &InMemoryHistoryProvider{}
}

const historyStateKey = "_history"

// GetMessages retrieves the stored messages for the given session.
func (p *InMemoryHistoryProvider) GetMessages(_ context.Context, session *AgentSession) ([]Message, error) {
	raw, ok := session.State[historyStateKey]
	if !ok {
		return nil, nil
	}
	msgs, ok := raw.([]Message)
	if !ok {
		return nil, nil
	}
	result := make([]Message, len(msgs))
	copy(result, msgs)
	return result, nil
}

// SaveMessages appends messages to the session's stored history.
func (p *InMemoryHistoryProvider) SaveMessages(_ context.Context, session *AgentSession, messages []Message) error {
	var existing []Message
	if raw, ok := session.State[historyStateKey]; ok {
		if msgs, ok := raw.([]Message); ok {
			existing = msgs
		}
	}
	session.State[historyStateKey] = append(existing, messages...)
	return nil
}

// BeforeRun loads history from the session and injects it into the session context.
func (p *InMemoryHistoryProvider) BeforeRun(ctx context.Context, _ Agent, session *AgentSession, sc *SessionContext) error {
	msgs, err := p.GetMessages(ctx, session)
	if err != nil {
		return err
	}
	if len(msgs) > 0 {
		sc.ContextMessages["history"] = msgs
	}
	return nil
}

// AfterRun saves the input messages and agent response to the session history.
func (p *InMemoryHistoryProvider) AfterRun(ctx context.Context, _ Agent, session *AgentSession, sc *SessionContext) error {
	var toSave []Message
	toSave = append(toSave, sc.InputMessages...)
	if sc.Response != nil {
		toSave = append(toSave, sc.Response.Messages...)
	}
	return p.SaveMessages(ctx, session, toSave)
}
