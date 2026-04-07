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

func TestGroupChat_RoundRobinOrder(t *testing.T) {
	var callOrder []string

	agentA := &mockAgent{
		name: "gc-agent-a",
		response: func(input string) string {
			callOrder = append(callOrder, "A")
			return "response from A"
		},
	}
	agentB := &mockAgent{
		name: "gc-agent-b",
		response: func(input string) string {
			callOrder = append(callOrder, "B")
			return "response from B"
		},
	}

	gc, err := patterns.NewGroupChatBuilder().
		AddParticipant(agentA).
		AddParticipant(agentB).
		WithSelector(&patterns.RoundRobinSelector{}).
		WithMaxTurns(4).
		Build()
	require.NoError(t, err)

	result, err := gc.Run(context.Background(), "start")
	require.NoError(t, err)
	assert.Equal(t, "completed", string(result.State))

	// With 4 turns and round-robin between 2 agents: A, B, A, B
	require.Len(t, callOrder, 4)
	assert.Equal(t, []string{"A", "B", "A", "B"}, callOrder)
}

func TestGroupChat_TerminationStopsEarly(t *testing.T) {
	turnCount := 0

	agent := &mockAgent{
		name: "gc-termination-agent",
		response: func(input string) string {
			turnCount++
			if turnCount >= 2 {
				return "STOP"
			}
			return "continue"
		},
	}

	gc, err := patterns.NewGroupChatBuilder().
		AddParticipant(agent).
		WithMaxTurns(10).
		WithTermination(func(history []af.Message) bool {
			for _, msg := range history {
				if strings.Contains(msg.Text(), "STOP") {
					return true
				}
			}
			return false
		}).
		Build()
	require.NoError(t, err)

	result, err := gc.Run(context.Background(), "go")
	require.NoError(t, err)
	assert.Equal(t, "completed", string(result.State))

	// Should stop after 2 turns due to termination condition
	assert.Equal(t, 2, turnCount, "should have stopped after 2 turns")
}

func TestGroupChat_EmptyParticipants_Errors(t *testing.T) {
	_, err := patterns.NewGroupChatBuilder().Build()
	assert.Error(t, err)
}
