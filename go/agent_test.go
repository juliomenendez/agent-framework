package agentframework_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockStreamingChatClient implements both ChatClient and StreamingChatClient.
type mockStreamingChatClient struct {
	mockChatClient
	streamUpdates []af.ChatResponseUpdate
	streamFinal   af.ChatResponse
	streamErr     error
}

func (m *mockStreamingChatClient) GetStreamingResponse(_ context.Context, messages []af.Message, opts ...af.ChatOption) (*af.Stream[af.ChatResponseUpdate, af.ChatResponse], error) {
	m.captured.messages = messages
	m.captured.opts = af.NewChatOptions(opts...)
	if m.streamErr != nil {
		return nil, m.streamErr
	}
	return af.NewStream(func(push func(af.ChatResponseUpdate), done func(af.ChatResponse)) error {
		for _, u := range m.streamUpdates {
			push(u)
		}
		done(m.streamFinal)
		return nil
	}), nil
}

func TestBaseAgentRunStreaming(t *testing.T) {
	t.Run("streams updates from streaming client", func(t *testing.T) {
		mock := &mockStreamingChatClient{
			streamUpdates: []af.ChatResponseUpdate{
				{Role: af.RoleAssistant, Contents: []af.Content{{Type: af.ContentTypeText, Text: "hello "}}},
				{Role: af.RoleAssistant, Contents: []af.Content{{Type: af.ContentTypeText, Text: "world"}}},
			},
			streamFinal: af.ChatResponse{
				Messages:   []af.Message{af.NewTextMessage(af.RoleAssistant, "hello world")},
				ResponseID: "resp-1",
				Usage:      &af.UsageDetails{InputTokens: 5, OutputTokens: 2, TotalTokens: 7},
			},
		}
		agent := af.NewAgent(mock, af.WithName("StreamBot"))

		stream, err := agent.RunStreaming(context.Background(), []af.Message{af.NewUserMessage("hi")})
		require.NoError(t, err)
		defer stream.Close()

		var updates []af.AgentResponseUpdate
		for stream.Next() {
			updates = append(updates, stream.Update())
		}
		require.NoError(t, stream.Err())

		assert.Len(t, updates, 2)
		assert.Equal(t, "hello ", updates[0].Contents[0].Text)
		assert.Equal(t, "world", updates[1].Contents[0].Text)
		assert.Equal(t, agent.ID(), updates[0].AgentID)

		final := stream.Response()
		assert.Equal(t, "hello world", final.Messages[0].Text())
		assert.Equal(t, agent.ID(), final.AgentID)
		assert.Equal(t, 7, final.Usage.TotalTokens)
	})

	t.Run("returns error when client does not support streaming", func(t *testing.T) {
		mock := &mockChatClient{}
		agent := af.NewAgent(mock)
		_, err := agent.RunStreaming(context.Background(), []af.Message{af.NewUserMessage("hi")})
		assert.ErrorIs(t, err, af.ErrStreamingNotSupported)
	})

	t.Run("returns error for empty messages", func(t *testing.T) {
		mock := &mockStreamingChatClient{}
		agent := af.NewAgent(mock)
		_, err := agent.RunStreaming(context.Background(), nil)
		assert.ErrorIs(t, err, af.ErrEmptyMessages)
	})

	t.Run("prepends system instructions in streaming", func(t *testing.T) {
		mock := &mockStreamingChatClient{
			streamFinal: af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}
		agent := af.NewAgent(mock, af.WithInstructions("Be helpful."))

		stream, err := agent.RunStreaming(context.Background(), []af.Message{af.NewUserMessage("hi")})
		require.NoError(t, err)
		defer stream.Close()
		for stream.Next() {
		}
		require.NoError(t, stream.Err())

		msgs := mock.captured.messages
		require.Len(t, msgs, 2)
		assert.Equal(t, af.RoleSystem, msgs[0].Role)
		assert.Equal(t, "Be helpful.", msgs[0].Text())
	})
}

// mockChatClient is a test double for ChatClient.
type mockChatClient struct {
	response *af.ChatResponse
	err      error
	captured struct {
		messages []af.Message
		opts     af.ChatOptions
	}
}

func (m *mockChatClient) GetResponse(_ context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error) {
	m.captured.messages = messages
	m.captured.opts = af.NewChatOptions(opts...)
	if m.err != nil {
		return nil, m.err
	}
	return m.response, nil
}

func TestNewAgent(t *testing.T) {
	t.Run("generates a UUID id by default", func(t *testing.T) {
		agent := af.NewAgent(&mockChatClient{})
		assert.NotEmpty(t, agent.ID())
	})

	t.Run("uses custom id when provided", func(t *testing.T) {
		agent := af.NewAgent(&mockChatClient{}, af.WithID("custom-id"))
		assert.Equal(t, "custom-id", agent.ID())
	})

	t.Run("sets name and description", func(t *testing.T) {
		agent := af.NewAgent(&mockChatClient{},
			af.WithName("TestBot"),
			af.WithDescription("A test bot"),
		)
		assert.Equal(t, "TestBot", agent.Name())
		assert.Equal(t, "A test bot", agent.Description())
	})
}

func TestBaseAgentRun(t *testing.T) {
	t.Run("delegates to chat client and returns AgentResponse", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages:   []af.Message{af.NewTextMessage(af.RoleAssistant, "Paris")},
				ResponseID: "resp-1",
				Usage:      &af.UsageDetails{InputTokens: 10, OutputTokens: 5, TotalTokens: 15},
			},
		}
		agent := af.NewAgent(mock, af.WithName("Geo"))

		resp, err := agent.Run(context.Background(), []af.Message{
			af.NewUserMessage("What is the capital of France?"),
		})

		require.NoError(t, err)
		assert.Equal(t, "resp-1", resp.ResponseID)
		assert.Equal(t, agent.ID(), resp.AgentID)
		assert.Len(t, resp.Messages, 1)
		assert.Equal(t, "Paris", resp.Messages[0].Text())
		assert.Equal(t, 15, resp.Usage.TotalTokens)
	})

	t.Run("prepends system message from instructions", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}
		agent := af.NewAgent(mock,
			af.WithInstructions("You are helpful.", "Be concise."),
		)

		_, err := agent.Run(context.Background(), []af.Message{
			af.NewUserMessage("hi"),
		})

		require.NoError(t, err)
		msgs := mock.captured.messages
		require.Len(t, msgs, 3)
		assert.Equal(t, af.RoleSystem, msgs[0].Role)
		assert.Equal(t, "You are helpful.", msgs[0].Text())
		assert.Equal(t, af.RoleSystem, msgs[1].Role)
		assert.Equal(t, "Be concise.", msgs[1].Text())
		assert.Equal(t, af.RoleUser, msgs[2].Role)
		assert.Equal(t, "hi", msgs[2].Text())
	})

	t.Run("applies default chat options", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}
		agent := af.NewAgent(mock,
			af.WithDefaultChatOptions(af.WithTemperature(0.3), af.WithModel("gpt-4o")),
		)

		_, err := agent.Run(context.Background(), []af.Message{
			af.NewUserMessage("hi"),
		})

		require.NoError(t, err)
		assert.InDelta(t, 0.3, *mock.captured.opts.Temperature, 0.001)
		assert.Equal(t, "gpt-4o", mock.captured.opts.Model)
	})

	t.Run("run options override default chat options", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}
		agent := af.NewAgent(mock,
			af.WithDefaultChatOptions(af.WithTemperature(0.3)),
		)

		_, err := agent.Run(context.Background(), []af.Message{
			af.NewUserMessage("hi"),
		}, af.WithChatOption(af.WithTemperature(0.9)))

		require.NoError(t, err)
		assert.InDelta(t, 0.9, *mock.captured.opts.Temperature, 0.001)
	})

	t.Run("propagates client error", func(t *testing.T) {
		clientErr := errors.New("api error")
		mock := &mockChatClient{err: clientErr}
		agent := af.NewAgent(mock)

		_, err := agent.Run(context.Background(), []af.Message{
			af.NewUserMessage("hi"),
		})

		assert.ErrorIs(t, err, clientErr)
	})

	t.Run("returns error for empty messages", func(t *testing.T) {
		agent := af.NewAgent(&mockChatClient{})

		_, err := agent.Run(context.Background(), nil)

		assert.ErrorIs(t, err, af.ErrEmptyMessages)
	})

	t.Run("returns error for empty messages slice", func(t *testing.T) {
		agent := af.NewAgent(&mockChatClient{})

		_, err := agent.Run(context.Background(), []af.Message{})

		assert.ErrorIs(t, err, af.ErrEmptyMessages)
	})
}

type dynamicChatClient struct {
	fn func(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error)
}

func (d *dynamicChatClient) GetResponse(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error) {
	return d.fn(ctx, messages, opts...)
}

type testContextProvider struct {
	beforeFn func(ctx context.Context, agent af.Agent, session *af.AgentSession, sc *af.SessionContext) error
	afterFn  func(ctx context.Context, agent af.Agent, session *af.AgentSession, sc *af.SessionContext) error
}

func (p *testContextProvider) BeforeRun(ctx context.Context, agent af.Agent, session *af.AgentSession, sc *af.SessionContext) error {
	if p.beforeFn != nil {
		return p.beforeFn(ctx, agent, session, sc)
	}
	return nil
}

func (p *testContextProvider) AfterRun(ctx context.Context, agent af.Agent, session *af.AgentSession, sc *af.SessionContext) error {
	if p.afterFn != nil {
		return p.afterFn(ctx, agent, session, sc)
	}
	return nil
}

func TestToolLoop(t *testing.T) {
	t.Run("agent invokes tool and sends result back to LLM", func(t *testing.T) {
		callCount := 0

		type callCapture struct {
			messages []af.Message
		}
		var calls []callCapture

		dynamicMock := &dynamicChatClient{
			fn: func(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error) {
				calls = append(calls, callCapture{messages: messages})
				callCount++
				if callCount == 1 {
					return &af.ChatResponse{
						Messages: []af.Message{
							{
								Role: af.RoleAssistant,
								Contents: []af.Content{
									{
										Type:      af.ContentTypeFunctionCall,
										Name:      "get_weather",
										CallID:    "call-1",
										Arguments: map[string]any{"location": "Seattle"},
									},
								},
							},
						},
					}, nil
				}
				return &af.ChatResponse{
					Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "It's 72°F in Seattle")},
				}, nil
			},
		}

		weatherTool := &af.FunctionTool{
			Name:        "get_weather",
			Description: "Get weather",
			InputSchema: map[string]any{"type": "object"},
			Invoke: func(ctx context.Context, args map[string]any) (string, error) {
				return "72°F in " + args["location"].(string), nil
			},
		}

		agent := af.NewAgent(dynamicMock, af.WithTools(weatherTool))

		resp, err := agent.Run(context.Background(), []af.Message{af.NewUserMessage("weather in Seattle?")})
		require.NoError(t, err)
		assert.Equal(t, "It's 72°F in Seattle", resp.Messages[0].Text())
		assert.Equal(t, 2, callCount, "LLM should be called twice")

		secondCallMsgs := calls[1].messages
		var foundToolResult bool
		for _, msg := range secondCallMsgs {
			if msg.Role == af.RoleTool {
				for _, c := range msg.Contents {
					if c.Type == af.ContentTypeFunctionResult {
						foundToolResult = true
						assert.Equal(t, "72°F in Seattle", c.Result)
						assert.Equal(t, "call-1", c.CallID)
					}
				}
			}
		}
		assert.True(t, foundToolResult, "expected tool result in second LLM call")
	})

	t.Run("max tool rounds exceeded returns error", func(t *testing.T) {
		dynamicMock := &dynamicChatClient{
			fn: func(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error) {
				return &af.ChatResponse{
					Messages: []af.Message{
						{
							Role: af.RoleAssistant,
							Contents: []af.Content{
								{
									Type:      af.ContentTypeFunctionCall,
									Name:      "loop_tool",
									CallID:    "call-loop",
									Arguments: map[string]any{},
								},
							},
						},
					},
				}, nil
			},
		}

		loopTool := &af.FunctionTool{
			Name:   "loop_tool",
			Invoke: func(ctx context.Context, args map[string]any) (string, error) { return "again", nil },
		}

		agent := af.NewAgent(dynamicMock,
			af.WithTools(loopTool),
			af.WithMaxToolRounds(3),
		)

		_, err := agent.Run(context.Background(), []af.Message{af.NewUserMessage("go")})
		assert.ErrorIs(t, err, af.ErrMaxToolRounds)
	})

	t.Run("tool invocation error sent as error content to LLM", func(t *testing.T) {
		callCount := 0
		dynamicMock := &dynamicChatClient{
			fn: func(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error) {
				callCount++
				if callCount == 1 {
					return &af.ChatResponse{
						Messages: []af.Message{
							{
								Role: af.RoleAssistant,
								Contents: []af.Content{
									{
										Type:      af.ContentTypeFunctionCall,
										Name:      "failing_tool",
										CallID:    "call-fail",
										Arguments: map[string]any{},
									},
								},
							},
						},
					}, nil
				}
				return &af.ChatResponse{
					Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "handled error")},
				}, nil
			},
		}

		failTool := &af.FunctionTool{
			Name: "failing_tool",
			Invoke: func(ctx context.Context, args map[string]any) (string, error) {
				return "", fmt.Errorf("tool failed")
			},
		}

		agent := af.NewAgent(dynamicMock, af.WithTools(failTool))

		resp, err := agent.Run(context.Background(), []af.Message{af.NewUserMessage("go")})
		require.NoError(t, err)
		assert.Equal(t, "handled error", resp.Messages[0].Text())
		assert.Equal(t, 2, callCount)
	})
}

func TestMultiTurn(t *testing.T) {
	t.Run("multi-turn conversation with history provider", func(t *testing.T) {
		callCount := 0
		dynamicMock := &dynamicChatClient{
			fn: func(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error) {
				callCount++
				if callCount == 1 {
					return &af.ChatResponse{
						Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "Nice to meet you, Julio!")},
					}, nil
				}
				var foundPriorUser, foundPriorAssistant bool
				for _, m := range messages {
					if m.Role == af.RoleUser && m.Text() == "My name is Julio." {
						foundPriorUser = true
					}
					if m.Role == af.RoleAssistant && m.Text() == "Nice to meet you, Julio!" {
						foundPriorAssistant = true
					}
				}
				if foundPriorUser && foundPriorAssistant {
					return &af.ChatResponse{
						Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "Your name is Julio.")},
					}, nil
				}
				return &af.ChatResponse{
					Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "I don't know your name.")},
				}, nil
			},
		}

		agent := af.NewAgent(dynamicMock, af.WithHistoryProvider(af.NewInMemoryHistoryProvider()))
		session := af.NewSession()

		resp, err := agent.Run(context.Background(),
			[]af.Message{af.NewUserMessage("My name is Julio.")},
			af.WithSession(session),
		)
		require.NoError(t, err)
		assert.Equal(t, "Nice to meet you, Julio!", resp.Messages[0].Text())

		resp, err = agent.Run(context.Background(),
			[]af.Message{af.NewUserMessage("What's my name?")},
			af.WithSession(session),
		)
		require.NoError(t, err)
		assert.Equal(t, "Your name is Julio.", resp.Messages[0].Text())
	})

	t.Run("no session — agent works statelessly", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}
		agent := af.NewAgent(mock, af.WithHistoryProvider(af.NewInMemoryHistoryProvider()))
		resp, err := agent.Run(context.Background(), []af.Message{af.NewUserMessage("hi")})
		require.NoError(t, err)
		assert.Equal(t, "ok", resp.Messages[0].Text())
	})

	t.Run("context provider injects instructions", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}

		provider := &testContextProvider{
			beforeFn: func(ctx context.Context, agent af.Agent, session *af.AgentSession, sc *af.SessionContext) error {
				sc.Instructions = append(sc.Instructions, "Extra instruction from provider")
				return nil
			},
		}

		agent := af.NewAgent(mock, af.WithContextProviders(provider))
		session := af.NewSession()

		_, err := agent.Run(context.Background(),
			[]af.Message{af.NewUserMessage("hi")},
			af.WithSession(session),
		)
		require.NoError(t, err)

		var foundInstruction bool
		for _, m := range mock.captured.messages {
			if m.Role == af.RoleSystem && m.Text() == "Extra instruction from provider" {
				foundInstruction = true
			}
		}
		assert.True(t, foundInstruction, "expected provider instruction in messages")
	})

	t.Run("context provider AfterRun receives response", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "hello")},
			},
		}

		var capturedResponse *af.AgentResponse
		provider := &testContextProvider{
			afterFn: func(ctx context.Context, agent af.Agent, session *af.AgentSession, sc *af.SessionContext) error {
				capturedResponse = sc.Response
				return nil
			},
		}

		agent := af.NewAgent(mock, af.WithContextProviders(provider))
		session := af.NewSession()

		_, err := agent.Run(context.Background(),
			[]af.Message{af.NewUserMessage("hi")},
			af.WithSession(session),
		)
		require.NoError(t, err)
		require.NotNil(t, capturedResponse)
		assert.Equal(t, "hello", capturedResponse.Messages[0].Text())
	})
}

func TestCompaction(t *testing.T) {
	t.Run("compaction reduces messages before sending to LLM", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}
		agent := af.NewAgent(mock,
			af.WithInstructions("Be helpful."),
			af.WithCompactionStrategy(af.NewTruncationStrategy(2)),
		)
		msgs := []af.Message{
			af.NewUserMessage("msg1"), af.NewUserMessage("msg2"),
			af.NewUserMessage("msg3"), af.NewUserMessage("msg4"),
		}
		_, err := agent.Run(context.Background(), msgs)
		require.NoError(t, err)
		captured := mock.captured.messages
		assert.Len(t, captured, 3) // 1 system + 2 non-system
		assert.Equal(t, af.RoleSystem, captured[0].Role)
		assert.Equal(t, "msg3", captured[1].Text())
		assert.Equal(t, "msg4", captured[2].Text())
	})

	t.Run("no compaction strategy — all messages sent", func(t *testing.T) {
		mock := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "ok")},
			},
		}
		agent := af.NewAgent(mock)
		msgs := []af.Message{af.NewUserMessage("a"), af.NewUserMessage("b"), af.NewUserMessage("c")}
		_, err := agent.Run(context.Background(), msgs)
		require.NoError(t, err)
		assert.Len(t, mock.captured.messages, 3)
	})
}
