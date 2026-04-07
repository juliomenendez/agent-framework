package workflow_test

import (
	"context"
	"strings"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/workflow"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockAgent struct {
	response string
}

func (m *mockAgent) ID() string          { return "mock" }
func (m *mockAgent) Name() string        { return "MockAgent" }
func (m *mockAgent) Description() string { return "" }
func (m *mockAgent) Run(ctx context.Context, messages []af.Message, opts ...af.RunOption) (*af.AgentResponse, error) {
	return &af.AgentResponse{
		ChatResponse: af.ChatResponse{
			Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, m.response)},
		},
	}, nil
}

func TestFunctionExecutor(t *testing.T) {
	t.Run("runs function and captures output", func(t *testing.T) {
		exec := workflow.NewFunctionExecutor("upper", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return strings.ToUpper(input.(string)), nil
		})
		assert.Equal(t, "upper", exec.ID())
		wctx := workflow.NewTestContext()
		err := exec.Run(context.Background(), wctx, "hello")
		require.NoError(t, err)
		assert.Equal(t, "HELLO", wctx.Output())
	})

	t.Run("propagates error", func(t *testing.T) {
		exec := workflow.NewFunctionExecutor("fail", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, assert.AnError
		})
		wctx := workflow.NewTestContext()
		err := exec.Run(context.Background(), wctx, nil)
		assert.ErrorIs(t, err, assert.AnError)
	})
}

func TestAgentExecutor(t *testing.T) {
	t.Run("wraps agent and maps input/output", func(t *testing.T) {
		agent := &mockAgent{response: "Paris is the capital of France."}
		exec := workflow.NewAgentExecutor("geo", agent)
		assert.Equal(t, "geo", exec.ID())
		wctx := workflow.NewTestContext()
		err := exec.Run(context.Background(), wctx, "What is the capital of France?")
		require.NoError(t, err)
		assert.Equal(t, "Paris is the capital of France.", wctx.Output())
	})
}
