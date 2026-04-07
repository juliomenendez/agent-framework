package patterns

import (
	"errors"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/workflow"
)

// SequentialBuilder builds a sequential chain of agents where output of each
// agent becomes the input of the next.
type SequentialBuilder struct {
	agents []af.Agent
}

// NewSequentialBuilder creates a new SequentialBuilder.
func NewSequentialBuilder() *SequentialBuilder {
	return &SequentialBuilder{}
}

// AddAgent appends an agent to the sequential chain.
func (b *SequentialBuilder) AddAgent(agent af.Agent) *SequentialBuilder {
	b.agents = append(b.agents, agent)
	return b
}

// Build constructs the workflow from the registered agents.
// Returns an error if no agents have been added.
func (b *SequentialBuilder) Build() (*workflow.Workflow, error) {
	if len(b.agents) == 0 {
		return nil, errors.New("patterns: sequential builder requires at least one agent")
	}

	wb := workflow.NewBuilder("sequential")

	for _, agent := range b.agents {
		exec := workflow.NewAgentExecutor(agent.ID(), agent)
		wb.AddExecutor(exec)
	}

	wb.SetStart(b.agents[0].ID())

	for i := 0; i < len(b.agents)-1; i++ {
		wb.AddEdge(b.agents[i].ID(), b.agents[i+1].ID())
	}

	return wb.Build()
}
