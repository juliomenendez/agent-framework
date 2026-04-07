package patterns

import (
	"context"
	"errors"
	"strings"
	"time"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/workflow"
)

// Handoff orchestrates routing from a triage agent to specialist agents.
// The triage agent's response is checked for "transfer_to_<name>" to route
// to the appropriate specialist.
type Handoff struct {
	triage      af.Agent
	specialists map[string]af.Agent
}

// Run executes the handoff starting with the triage agent.
func (h *Handoff) Run(ctx context.Context, input string) (*workflow.WorkflowResult, error) {
	result := &workflow.WorkflowResult{}

	result.Events = append(result.Events, workflow.WorkflowEvent{
		Type:      workflow.EventStatus,
		Source:    "handoff",
		Data:      "started",
		Timestamp: time.Now(),
	})

	// Run triage
	triageResp, err := h.triage.Run(ctx, []af.Message{af.NewUserMessage(input)})
	if err != nil {
		result.State = workflow.StateFailed
		result.Events = append(result.Events, workflow.WorkflowEvent{
			Type:      workflow.EventError,
			Source:    h.triage.ID(),
			Data:      err.Error(),
			Timestamp: time.Now(),
		})
		return result, nil
	}

	triageText := ""
	if len(triageResp.Messages) > 0 {
		triageText = triageResp.Messages[0].Text()
	}

	result.Events = append(result.Events, workflow.WorkflowEvent{
		Type:      workflow.EventStatus,
		Source:    h.triage.ID(),
		Data:      triageText,
		Timestamp: time.Now(),
	})

	// Check for transfer directive
	specialist := h.findSpecialist(triageText)
	if specialist != nil {
		specResp, err := specialist.Run(ctx, []af.Message{af.NewUserMessage(input)})
		if err != nil {
			result.State = workflow.StateFailed
			result.Events = append(result.Events, workflow.WorkflowEvent{
				Type:      workflow.EventError,
				Source:    specialist.ID(),
				Data:      err.Error(),
				Timestamp: time.Now(),
			})
			return result, nil
		}

		specText := ""
		if len(specResp.Messages) > 0 {
			specText = specResp.Messages[0].Text()
		}

		result.Events = append(result.Events, workflow.WorkflowEvent{
			Type:      workflow.EventOutput,
			Source:    specialist.ID(),
			Data:      specText,
			Timestamp: time.Now(),
		})
	} else {
		// Triage handled it directly
		result.Events = append(result.Events, workflow.WorkflowEvent{
			Type:      workflow.EventOutput,
			Source:    h.triage.ID(),
			Data:      triageText,
			Timestamp: time.Now(),
		})
	}

	result.State = workflow.StateCompleted
	return result, nil
}

// findSpecialist scans the triage response for a transfer directive.
func (h *Handoff) findSpecialist(triageText string) af.Agent {
	lower := strings.ToLower(triageText)
	for name, agent := range h.specialists {
		if strings.Contains(lower, "transfer_to_"+strings.ToLower(name)) {
			return agent
		}
	}
	return nil
}

// HandoffBuilder constructs a Handoff.
type HandoffBuilder struct {
	triage      af.Agent
	specialists map[string]af.Agent
}

// NewHandoffBuilder creates a new HandoffBuilder.
func NewHandoffBuilder() *HandoffBuilder {
	return &HandoffBuilder{
		specialists: make(map[string]af.Agent),
	}
}

// WithTriage sets the triage agent.
func (b *HandoffBuilder) WithTriage(agent af.Agent) *HandoffBuilder {
	b.triage = agent
	return b
}

// AddSpecialist registers a specialist agent under the given name.
func (b *HandoffBuilder) AddSpecialist(name string, agent af.Agent) *HandoffBuilder {
	b.specialists[name] = agent
	return b
}

// Build creates the Handoff. Returns an error if no triage agent has been set.
func (b *HandoffBuilder) Build() (*Handoff, error) {
	if b.triage == nil {
		return nil, errors.New("patterns: handoff builder requires a triage agent")
	}
	specialists := make(map[string]af.Agent, len(b.specialists))
	for k, v := range b.specialists {
		specialists[k] = v
	}
	return &Handoff{
		triage:      b.triage,
		specialists: specialists,
	}, nil
}
