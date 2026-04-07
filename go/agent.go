package agentframework

import (
	"context"
	"fmt"
	"maps"

	"github.com/google/uuid"
)

// Agent runs a conversation with a language model.
type Agent interface {
	ID() string
	Name() string
	Description() string
	Run(ctx context.Context, messages []Message, opts ...RunOption) (*AgentResponse, error)
}

// StreamingAgent extends Agent with streaming support.
type StreamingAgent interface {
	Agent
	RunStreaming(ctx context.Context, messages []Message, opts ...RunOption) (*Stream[AgentResponseUpdate, AgentResponse], error)
}

// BaseAgent is the standard Agent implementation backed by a ChatClient.
type BaseAgent struct {
	id                 string
	name               string
	description        string
	client             ChatClient
	instructions       []string
	defaultChatOpts    []ChatOption
	agentMiddleware    []AgentMiddleware
	chatMiddleware     []ChatMiddleware
	functionMiddleware []FunctionMiddleware
	tools              map[string]*FunctionTool
	maxToolRounds      int
	historyProvider    HistoryProvider
	contextProviders   []ContextProvider
	compactionStrategy CompactionStrategy
}

// AgentOption configures a BaseAgent.
type AgentOption func(*BaseAgent)

// NewAgent creates a new BaseAgent with the given ChatClient and options.
func NewAgent(client ChatClient, opts ...AgentOption) *BaseAgent {
	a := &BaseAgent{
		id:     uuid.New().String(),
		client: client,
	}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

func (a *BaseAgent) ID() string          { return a.id }
func (a *BaseAgent) Name() string        { return a.name }
func (a *BaseAgent) Description() string { return a.description }

// Run executes the agent with the given messages.
func (a *BaseAgent) Run(ctx context.Context, messages []Message, opts ...RunOption) (*AgentResponse, error) {
	if len(messages) == 0 {
		return nil, ErrEmptyMessages
	}

	runOpts := NewRunOptions(opts...)

	ac := &AgentContext{
		Agent:    a,
		Messages: messages,
		Options:  &runOpts,
		Metadata: make(map[string]any),
	}

	terminal := func(ctx context.Context, ac *AgentContext) error {
		resp, err := a.runWithProviders(ctx, ac)
		if err != nil {
			return err
		}
		ac.Response = resp
		return nil
	}

	handler := buildAgentChain(a.agentMiddleware, terminal)
	if err := handler(ctx, ac); err != nil {
		return nil, err
	}

	return ac.Response, nil
}

func (a *BaseAgent) runWithProviders(ctx context.Context, ac *AgentContext) (*AgentResponse, error) {
	session := ac.Options.Session

	if session == nil {
		return a.runCore(ctx, ac)
	}

	sc := NewSessionContext(ac.Messages)

	if a.historyProvider != nil {
		if err := a.historyProvider.BeforeRun(ctx, a, session, sc); err != nil {
			return nil, err
		}
	}

	for _, cp := range a.contextProviders {
		if err := cp.BeforeRun(ctx, a, session, sc); err != nil {
			return nil, err
		}
	}

	// Build messages from session context.
	var contextMsgs []Message
	for _, cms := range sc.ContextMessages {
		contextMsgs = append(contextMsgs, cms...)
	}
	allInput := make([]Message, 0, len(contextMsgs)+len(sc.InputMessages))
	allInput = append(allInput, contextMsgs...)
	allInput = append(allInput, sc.InputMessages...)

	origMessages := ac.Messages
	ac.Messages = allInput

	if len(sc.Instructions) > 0 {
		if ac.Metadata == nil {
			ac.Metadata = make(map[string]any)
		}
		ac.Metadata["_provider_instructions"] = sc.Instructions
	}

	resp, err := a.runCore(ctx, ac)

	ac.Messages = origMessages

	if err != nil {
		return nil, err
	}

	sc.Response = resp

	for _, cp := range a.contextProviders {
		if err := cp.AfterRun(ctx, a, session, sc); err != nil {
			return nil, err
		}
	}
	if a.historyProvider != nil {
		if err := a.historyProvider.AfterRun(ctx, a, session, sc); err != nil {
			return nil, err
		}
	}

	return resp, nil
}

func (a *BaseAgent) RunStreaming(ctx context.Context, messages []Message, opts ...RunOption) (*Stream[AgentResponseUpdate, AgentResponse], error) {
	if len(messages) == 0 {
		return nil, ErrEmptyMessages
	}

	sc, ok := a.client.(StreamingChatClient)
	if !ok {
		return nil, ErrStreamingNotSupported
	}

	runOpts := NewRunOptions(opts...)

	var fullMessages []Message
	for _, instr := range a.instructions {
		fullMessages = append(fullMessages, NewSystemMessage(instr))
	}
	fullMessages = append(fullMessages, messages...)

	chatOpts := make([]ChatOption, 0, len(a.defaultChatOpts)+1)
	chatOpts = append(chatOpts, a.defaultChatOpts...)
	chatOpts = append(chatOpts, func(o *ChatOptions) {
		merged := runOpts.ChatOptions
		if merged.Temperature != nil {
			o.Temperature = merged.Temperature
		}
		if merged.MaxTokens != nil {
			o.MaxTokens = merged.MaxTokens
		}
		if merged.Model != "" {
			o.Model = merged.Model
		}
		if merged.Metadata != nil {
			if o.Metadata == nil {
				o.Metadata = make(map[string]any)
			}
			maps.Copy(o.Metadata, merged.Metadata)
		}
	})

	resolvedOpts := NewChatOptions(chatOpts...)

	var finalOpts []ChatOption
	if resolvedOpts.Temperature != nil {
		t := *resolvedOpts.Temperature
		finalOpts = append(finalOpts, WithTemperature(t))
	}
	if resolvedOpts.MaxTokens != nil {
		n := *resolvedOpts.MaxTokens
		finalOpts = append(finalOpts, WithMaxTokens(n))
	}
	if resolvedOpts.Model != "" {
		finalOpts = append(finalOpts, WithModel(resolvedOpts.Model))
	}

	innerStream, err := sc.GetStreamingResponse(ctx, fullMessages, finalOpts...)
	if err != nil {
		return nil, err
	}

	agentID := a.id
	return NewStream(func(push func(AgentResponseUpdate), done func(AgentResponse)) error {
		defer innerStream.Close()
		for innerStream.Next() {
			u := innerStream.Update()
			push(AgentResponseUpdate{
				ChatResponseUpdate: u,
				AgentID:            agentID,
			})
		}
		if err := innerStream.Err(); err != nil {
			return err
		}
		final := innerStream.Response()
		done(AgentResponse{
			ChatResponse: final,
			AgentID:      agentID,
		})
		return nil
	}), nil
}

func (a *BaseAgent) runCore(ctx context.Context, ac *AgentContext) (*AgentResponse, error) {
	var fullMessages []Message
	for _, instr := range a.instructions {
		fullMessages = append(fullMessages, NewSystemMessage(instr))
	}
	if provInstr, ok := ac.Metadata["_provider_instructions"].([]string); ok {
		for _, instr := range provInstr {
			fullMessages = append(fullMessages, NewSystemMessage(instr))
		}
	}
	fullMessages = append(fullMessages, ac.Messages...)

	if a.compactionStrategy != nil {
		compacted, _, err := a.compactionStrategy.Compact(ctx, fullMessages)
		if err != nil {
			return nil, err
		}
		fullMessages = compacted
	}

	chatOpts := make([]ChatOption, 0, len(a.defaultChatOpts)+1)
	chatOpts = append(chatOpts, a.defaultChatOpts...)
	chatOpts = append(chatOpts, func(o *ChatOptions) {
		merged := ac.Options.ChatOptions
		if merged.Temperature != nil {
			o.Temperature = merged.Temperature
		}
		if merged.MaxTokens != nil {
			o.MaxTokens = merged.MaxTokens
		}
		if merged.Model != "" {
			o.Model = merged.Model
		}
		if merged.Metadata != nil {
			if o.Metadata == nil {
				o.Metadata = make(map[string]any)
			}
			maps.Copy(o.Metadata, merged.Metadata)
		}
	})

	if len(a.tools) > 0 {
		toolDefs := make([]FunctionTool, 0, len(a.tools))
		for _, t := range a.tools {
			toolDefs = append(toolDefs, *t)
		}
		chatOpts = append(chatOpts, WithToolDefs(toolDefs...))
	}

	maxRounds := a.maxToolRounds
	if maxRounds <= 0 {
		maxRounds = 10
	}

	for range maxRounds {
		resolvedOpts := NewChatOptions(chatOpts...)

		cc := &ChatContext{
			Client:   a.client,
			Messages: fullMessages,
			Options:  &resolvedOpts,
			Metadata: make(map[string]any),
		}

		chatTerminal := func(ctx context.Context, cc *ChatContext) error {
			var opts []ChatOption
			if cc.Options.Temperature != nil {
				t := *cc.Options.Temperature
				opts = append(opts, WithTemperature(t))
			}
			if cc.Options.MaxTokens != nil {
				n := *cc.Options.MaxTokens
				opts = append(opts, WithMaxTokens(n))
			}
			if cc.Options.Model != "" {
				opts = append(opts, WithModel(cc.Options.Model))
			}
			if len(cc.Options.Tools) > 0 {
				opts = append(opts, WithToolDefs(cc.Options.Tools...))
			}
			resp, err := cc.Client.GetResponse(ctx, cc.Messages, opts...)
			if err != nil {
				return err
			}
			cc.Response = resp
			return nil
		}

		chatHandler := buildChatChain(a.chatMiddleware, chatTerminal)
		if err := chatHandler(ctx, cc); err != nil {
			return nil, err
		}

		toolCalls := extractToolCalls(cc.Response)
		if len(toolCalls) == 0 {
			return &AgentResponse{
				ChatResponse: *cc.Response,
				AgentID:      a.id,
			}, nil
		}

		fullMessages = append(fullMessages, cc.Response.Messages...)

		for _, tc := range toolCalls {
			result, err := a.invokeTool(ctx, tc)
			var resultContent Content
			if err != nil {
				resultContent = Content{
					Type:   ContentTypeFunctionResult,
					CallID: tc.CallID,
					Result: "Error: " + err.Error(),
				}
			} else {
				resultContent = Content{
					Type:   ContentTypeFunctionResult,
					CallID: tc.CallID,
					Result: result,
				}
			}
			fullMessages = append(fullMessages, Message{
				Role:     RoleTool,
				Contents: []Content{resultContent},
			})
		}
	}

	return nil, ErrMaxToolRounds
}

func extractToolCalls(resp *ChatResponse) []Content {
	var calls []Content
	for _, msg := range resp.Messages {
		for _, c := range msg.Contents {
			if c.Type == ContentTypeFunctionCall {
				calls = append(calls, c)
			}
		}
	}
	return calls
}

func (a *BaseAgent) invokeTool(ctx context.Context, tc Content) (string, error) {
	tool, ok := a.tools[tc.Name]
	if !ok {
		return "", fmt.Errorf("agentframework: unknown tool %q", tc.Name)
	}

	fc := &FunctionContext{
		ToolName:  tc.Name,
		Arguments: tc.Arguments,
		Metadata:  make(map[string]any),
	}

	terminal := func(ctx context.Context, fc *FunctionContext) error {
		result, err := tool.Invoke(ctx, fc.Arguments)
		fc.Result = result
		fc.Err = err
		return nil
	}

	handler := buildFunctionChain(a.functionMiddleware, terminal)
	if err := handler(ctx, fc); err != nil {
		return "", err
	}

	return fc.Result, fc.Err
}

// WithID sets the agent ID.
func WithID(id string) AgentOption {
	return func(a *BaseAgent) {
		a.id = id
	}
}

// WithName sets the agent name.
func WithName(name string) AgentOption {
	return func(a *BaseAgent) {
		a.name = name
	}
}

// WithDescription sets the agent description.
func WithDescription(desc string) AgentOption {
	return func(a *BaseAgent) {
		a.description = desc
	}
}

// WithInstructions sets the system instructions prepended to every request.
func WithInstructions(instructions ...string) AgentOption {
	return func(a *BaseAgent) {
		a.instructions = instructions
	}
}

// WithDefaultChatOptions sets default ChatOptions applied to every request.
func WithDefaultChatOptions(opts ...ChatOption) AgentOption {
	return func(a *BaseAgent) {
		a.defaultChatOpts = opts
	}
}

// WithAgentMiddleware appends agent-level middleware to the pipeline.
func WithAgentMiddleware(mw ...AgentMiddleware) AgentOption {
	return func(a *BaseAgent) {
		a.agentMiddleware = append(a.agentMiddleware, mw...)
	}
}

// WithChatMiddleware appends chat-level middleware to the pipeline.
func WithChatMiddleware(mw ...ChatMiddleware) AgentOption {
	return func(a *BaseAgent) {
		a.chatMiddleware = append(a.chatMiddleware, mw...)
	}
}

// WithFunctionMiddleware appends function-level middleware to the pipeline.
func WithFunctionMiddleware(mw ...FunctionMiddleware) AgentOption {
	return func(a *BaseAgent) {
		a.functionMiddleware = append(a.functionMiddleware, mw...)
	}
}

// WithTools registers one or more FunctionTools on the agent.
func WithTools(tools ...*FunctionTool) AgentOption {
	return func(a *BaseAgent) {
		if a.tools == nil {
			a.tools = make(map[string]*FunctionTool)
		}
		for _, t := range tools {
			a.tools[t.Name] = t
		}
	}
}

// WithMaxToolRounds sets the maximum number of tool invocation rounds.
func WithMaxToolRounds(n int) AgentOption {
	return func(a *BaseAgent) {
		a.maxToolRounds = n
	}
}

// WithHistoryProvider sets the HistoryProvider for the agent.
func WithHistoryProvider(hp HistoryProvider) AgentOption {
	return func(a *BaseAgent) {
		a.historyProvider = hp
	}
}

// WithContextProviders appends ContextProviders to the agent's provider list.
func WithContextProviders(providers ...ContextProvider) AgentOption {
	return func(a *BaseAgent) {
		a.contextProviders = append(a.contextProviders, providers...)
	}
}

// WithCompactionStrategy sets the CompactionStrategy used to reduce messages before each LLM call.
func WithCompactionStrategy(cs CompactionStrategy) AgentOption {
	return func(a *BaseAgent) {
		a.compactionStrategy = cs
	}
}
