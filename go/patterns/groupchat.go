package patterns

import (
	"context"
	"errors"
	"time"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/workflow"
)

// SpeakerSelector chooses the next agent to speak in a group chat.
type SpeakerSelector interface {
	Select(participants []af.Agent, history []af.Message) af.Agent
}

// RoundRobinSelector cycles through participants in order.
type RoundRobinSelector struct {
	index int
}

// Select returns the next participant in a round-robin order.
func (r *RoundRobinSelector) Select(participants []af.Agent, history []af.Message) af.Agent {
	if len(participants) == 0 {
		return nil
	}
	agent := participants[r.index%len(participants)]
	r.index++
	return agent
}

// GroupChat orchestrates a multi-turn conversation among multiple agents.
type GroupChat struct {
	participants []af.Agent
	selector     SpeakerSelector
	maxTurns     int
	termination  func([]af.Message) bool
}

// Run executes the group chat starting with the given input.
func (g *GroupChat) Run(ctx context.Context, input string) (*workflow.WorkflowResult, error) {
	result := &workflow.WorkflowResult{}
	history := []af.Message{af.NewUserMessage(input)}

	result.Events = append(result.Events, workflow.WorkflowEvent{
		Type:      workflow.EventStatus,
		Source:    "group-chat",
		Data:      "started",
		Timestamp: time.Now(),
	})

	turns := g.maxTurns
	if turns <= 0 {
		turns = 10
	}

	for i := 0; i < turns; i++ {
		if g.termination != nil && g.termination(history) {
			break
		}

		agent := g.selector.Select(g.participants, history)
		if agent == nil {
			break
		}

		resp, err := agent.Run(ctx, history)
		if err != nil {
			result.State = workflow.StateFailed
			result.Events = append(result.Events, workflow.WorkflowEvent{
				Type:      workflow.EventError,
				Source:    agent.ID(),
				Data:      err.Error(),
				Timestamp: time.Now(),
			})
			return result, nil
		}

		if len(resp.Messages) == 0 {
			continue
		}

		msg := resp.Messages[0]
		history = append(history, msg)

		result.Events = append(result.Events, workflow.WorkflowEvent{
			Type:      workflow.EventStatus,
			Source:    agent.ID(),
			Data:      msg.Text(),
			Timestamp: time.Now(),
		})
	}

	// Emit final output: last message in history
	if len(history) > 1 {
		last := history[len(history)-1]
		result.Events = append(result.Events, workflow.WorkflowEvent{
			Type:      workflow.EventOutput,
			Source:    "group-chat",
			Data:      last.Text(),
			Timestamp: time.Now(),
		})
	}

	result.State = workflow.StateCompleted
	return result, nil
}

// GroupChatBuilder constructs a GroupChat.
type GroupChatBuilder struct {
	participants []af.Agent
	selector     SpeakerSelector
	maxTurns     int
	termination  func([]af.Message) bool
}

// NewGroupChatBuilder creates a new GroupChatBuilder.
func NewGroupChatBuilder() *GroupChatBuilder {
	return &GroupChatBuilder{}
}

// AddParticipant adds an agent to the group chat.
func (b *GroupChatBuilder) AddParticipant(agent af.Agent) *GroupChatBuilder {
	b.participants = append(b.participants, agent)
	return b
}

// WithSelector sets the SpeakerSelector for the group chat.
func (b *GroupChatBuilder) WithSelector(s SpeakerSelector) *GroupChatBuilder {
	b.selector = s
	return b
}

// WithMaxTurns sets the maximum number of conversation turns.
func (b *GroupChatBuilder) WithMaxTurns(n int) *GroupChatBuilder {
	b.maxTurns = n
	return b
}

// WithTermination sets a function that returns true when the conversation should end.
func (b *GroupChatBuilder) WithTermination(fn func([]af.Message) bool) *GroupChatBuilder {
	b.termination = fn
	return b
}

// Build creates the GroupChat. Returns an error if no participants have been added.
func (b *GroupChatBuilder) Build() (*GroupChat, error) {
	if len(b.participants) == 0 {
		return nil, errors.New("patterns: group chat requires at least one participant")
	}

	selector := b.selector
	if selector == nil {
		selector = &RoundRobinSelector{}
	}

	return &GroupChat{
		participants: b.participants,
		selector:     selector,
		maxTurns:     b.maxTurns,
		termination:  b.termination,
	}, nil
}
