package patterns_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/microsoft/agent-framework/go/patterns"
)

func TestHandoff_RoutesToCorrectSpecialist(t *testing.T) {
	triage := &mockAgent{
		name:     "triage",
		response: func(input string) string { return "transfer_to_billing" },
	}
	billing := &mockAgent{
		name:     "billing",
		response: func(input string) string { return "billing handled: " + input },
	}
	support := &mockAgent{
		name:     "support",
		response: func(input string) string { return "support handled: " + input },
	}

	h, err := patterns.NewHandoffBuilder().
		WithTriage(triage).
		AddSpecialist("billing", billing).
		AddSpecialist("support", support).
		Build()
	require.NoError(t, err)

	result, err := h.Run(context.Background(), "I have a billing question")
	require.NoError(t, err)
	assert.Equal(t, "completed", string(result.State))

	outputs := result.Outputs()
	require.Len(t, outputs, 1)
	assert.Equal(t, "billing handled: I have a billing question", outputs[0])
}

func TestHandoff_HandlesDirectlyWhenNoTransfer(t *testing.T) {
	triage := &mockAgent{
		name:     "direct-triage",
		response: func(input string) string { return "I can handle this directly: " + input },
	}
	specialist := &mockAgent{
		name:     "specialist",
		response: func(input string) string { return "specialist handled: " + input },
	}

	h, err := patterns.NewHandoffBuilder().
		WithTriage(triage).
		AddSpecialist("specialist", specialist).
		Build()
	require.NoError(t, err)

	result, err := h.Run(context.Background(), "general question")
	require.NoError(t, err)
	assert.Equal(t, "completed", string(result.State))

	outputs := result.Outputs()
	require.Len(t, outputs, 1)
	assert.Equal(t, "I can handle this directly: general question", outputs[0])
}

func TestHandoff_RequiresTriage(t *testing.T) {
	_, err := patterns.NewHandoffBuilder().Build()
	assert.Error(t, err)
}
