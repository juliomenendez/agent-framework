package eval_test

import (
	"context"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/eval"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockAgent struct {
	responses []string
	callIdx   int
}

func (m *mockAgent) ID() string          { return "mock" }
func (m *mockAgent) Name() string        { return "MockAgent" }
func (m *mockAgent) Description() string { return "" }
func (m *mockAgent) Run(ctx context.Context, messages []af.Message, opts ...af.RunOption) (*af.AgentResponse, error) {
	resp := m.responses[m.callIdx%len(m.responses)]
	m.callIdx++
	return &af.AgentResponse{
		ChatResponse: af.ChatResponse{
			Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, resp)},
		},
	}, nil
}

func TestEvaluateAgent(t *testing.T) {
	t.Run("all items pass", func(t *testing.T) {
		agent := &mockAgent{responses: []string{"The weather in Paris is sunny"}}
		items := []*eval.EvalItem{
			{Messages: []af.Message{af.NewUserMessage("weather in Paris?")}},
		}

		results, err := eval.EvaluateAgent(context.Background(), agent, items,
			eval.KeywordCheck("weather", "paris"),
		)
		require.NoError(t, err)
		assert.Equal(t, 1, results.PassedCount)
		assert.Equal(t, 1, results.TotalCount)
		assert.NoError(t, results.RaiseForStatus())
	})

	t.Run("item fails keyword check", func(t *testing.T) {
		agent := &mockAgent{responses: []string{"I don't know"}}
		items := []*eval.EvalItem{
			{Messages: []af.Message{af.NewUserMessage("weather?")}},
		}

		results, err := eval.EvaluateAgent(context.Background(), agent, items,
			eval.KeywordCheck("weather"),
		)
		require.NoError(t, err)
		assert.Equal(t, 0, results.PassedCount)
		assert.ErrorIs(t, results.RaiseForStatus(), eval.ErrEvalNotPassed)
	})

	t.Run("multiple items mixed results", func(t *testing.T) {
		agent := &mockAgent{responses: []string{"sunny weather", "no idea"}}
		items := []*eval.EvalItem{
			{Messages: []af.Message{af.NewUserMessage("q1")}},
			{Messages: []af.Message{af.NewUserMessage("q2")}},
		}

		results, err := eval.EvaluateAgent(context.Background(), agent, items,
			eval.KeywordCheck("weather"),
		)
		require.NoError(t, err)
		assert.Equal(t, 1, results.PassedCount)
		assert.Equal(t, 2, results.TotalCount)
	})
}

func TestTextContainsCheck(t *testing.T) {
	t.Run("passes when substring found", func(t *testing.T) {
		resp := &af.AgentResponse{
			ChatResponse: af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "Hello world!")},
			},
		}
		result, err := eval.TextContainsCheck("world")(context.Background(), resp, &eval.EvalItem{})
		require.NoError(t, err)
		assert.True(t, result.Passed)
	})

	t.Run("fails when substring not found", func(t *testing.T) {
		resp := &af.AgentResponse{
			ChatResponse: af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "Hello")},
			},
		}
		result, err := eval.TextContainsCheck("world")(context.Background(), resp, &eval.EvalItem{})
		require.NoError(t, err)
		assert.False(t, result.Passed)
	})
}

func TestToolCalledCheck(t *testing.T) {
	t.Run("passes when tool was called", func(t *testing.T) {
		resp := &af.AgentResponse{
			ChatResponse: af.ChatResponse{
				Messages: []af.Message{
					{
						Role: af.RoleAssistant,
						Contents: []af.Content{
							{Type: af.ContentTypeFunctionCall, Name: "get_weather", CallID: "c1"},
						},
					},
				},
			},
		}
		result, err := eval.ToolCalledCheck("get_weather")(context.Background(), resp, &eval.EvalItem{})
		require.NoError(t, err)
		assert.True(t, result.Passed)
	})

	t.Run("fails when tool was not called", func(t *testing.T) {
		resp := &af.AgentResponse{
			ChatResponse: af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "no tools")},
			},
		}
		result, err := eval.ToolCalledCheck("get_weather")(context.Background(), resp, &eval.EvalItem{})
		require.NoError(t, err)
		assert.False(t, result.Passed)
	})
}

func TestCombineEvaluators(t *testing.T) {
	t.Run("all must pass", func(t *testing.T) {
		resp := &af.AgentResponse{
			ChatResponse: af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "sunny weather in Paris")},
			},
		}

		combined := eval.CombineEvaluators(
			eval.KeywordCheck("weather"),
			eval.TextContainsCheck("Paris"),
		)

		result, err := combined(context.Background(), resp, &eval.EvalItem{})
		require.NoError(t, err)
		assert.True(t, result.Passed)
	})

	t.Run("fails if any sub-evaluator fails", func(t *testing.T) {
		resp := &af.AgentResponse{
			ChatResponse: af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "sunny day")},
			},
		}

		combined := eval.CombineEvaluators(
			eval.KeywordCheck("sunny"),
			eval.TextContainsCheck("Paris"),
		)

		result, err := combined(context.Background(), resp, &eval.EvalItem{})
		require.NoError(t, err)
		assert.False(t, result.Passed)
	})
}
