package patterns_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/agent-framework/go/patterns"
)

func TestConcurrent_ParallelWithAggregation(t *testing.T) {
	agentA := &mockAgent{
		name:     "concurrent-a",
		response: func(input string) string { return "A:" + input },
	}
	agentB := &mockAgent{
		name:     "concurrent-b",
		response: func(input string) string { return "B:" + input },
	}

	b := patterns.NewConcurrentBuilder()
	b.AddAgent(agentA)
	b.AddAgent(agentB)
	b.WithAggregator(func(results []string) string {
		return strings.Join(results, "|")
	})

	wf, err := b.Build()
	require.NoError(t, err)

	result, err := wf.Run(context.Background(), "hello")
	require.NoError(t, err)
	assert.Equal(t, "completed", string(result.State))

	outputs := result.Outputs()
	require.Len(t, outputs, 1)
	out := outputs[0].(string)

	// Both agents should have contributed
	assert.True(t, strings.Contains(out, "A:hello"), "expected A:hello in output, got: %s", out)
	assert.True(t, strings.Contains(out, "B:hello"), "expected B:hello in output, got: %s", out)
}

func TestConcurrent_RequiresAtLeastTwoAgents(t *testing.T) {
	agent := &mockAgent{
		name:     "only-one",
		response: func(input string) string { return input },
	}

	b := patterns.NewConcurrentBuilder()
	b.AddAgent(agent)

	_, err := b.Build()
	assert.Error(t, err)
}

func TestConcurrent_EmptyBuilder_Errors(t *testing.T) {
	b := patterns.NewConcurrentBuilder()
	_, err := b.Build()
	assert.Error(t, err)
}
