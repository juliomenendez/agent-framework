package patterns_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/patterns"
)

// mockAgent is a test double for the af.Agent interface.
type mockAgent struct {
	name     string
	response func(input string) string
}

func (m *mockAgent) ID() string          { return m.name }
func (m *mockAgent) Name() string        { return m.name }
func (m *mockAgent) Description() string { return "" }
func (m *mockAgent) Run(ctx context.Context, messages []af.Message, opts ...af.RunOption) (*af.AgentResponse, error) {
	input := ""
	if len(messages) > 0 {
		input = messages[0].Text()
	}
	return &af.AgentResponse{ChatResponse: af.ChatResponse{Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, m.response(input))}}}, nil
}

func TestSequential_TwoAgents_OutputFlows(t *testing.T) {
	agentA := &mockAgent{
		name:     "agent-a",
		response: func(input string) string { return input + " -> A" },
	}
	agentB := &mockAgent{
		name:     "agent-b",
		response: func(input string) string { return input + " -> B" },
	}

	b := patterns.NewSequentialBuilder()
	b.AddAgent(agentA)
	b.AddAgent(agentB)

	wf, err := b.Build()
	require.NoError(t, err)

	result, err := wf.Run(context.Background(), "start")
	require.NoError(t, err)
	assert.Equal(t, "completed", string(result.State))

	outputs := result.Outputs()
	require.Len(t, outputs, 1)
	out := outputs[0].(string)
	// The final output should have been processed by both agents in order
	assert.True(t, strings.Contains(out, "-> A"), "output should contain '-> A', got: %s", out)
	assert.True(t, strings.Contains(out, "-> B"), "output should contain '-> B', got: %s", out)
}

func TestSequential_SingleAgent(t *testing.T) {
	agent := &mockAgent{
		name:     "solo",
		response: func(input string) string { return "processed: " + input },
	}

	b := patterns.NewSequentialBuilder()
	b.AddAgent(agent)

	wf, err := b.Build()
	require.NoError(t, err)

	result, err := wf.Run(context.Background(), "hello")
	require.NoError(t, err)
	assert.Equal(t, "completed", string(result.State))

	outputs := result.Outputs()
	require.Len(t, outputs, 1)
	assert.Equal(t, "processed: hello", outputs[0])
}

func TestSequential_EmptyBuilder_Errors(t *testing.T) {
	b := patterns.NewSequentialBuilder()
	_, err := b.Build()
	assert.Error(t, err)
}
