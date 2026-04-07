package patterns

import (
	"context"
	"errors"
	"fmt"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/workflow"
)

// ConcurrentBuilder builds a workflow that runs agents in parallel and
// aggregates their results via a fan-in aggregator.
type ConcurrentBuilder struct {
	agents     []af.Agent
	aggregator func([]string) string
}

// NewConcurrentBuilder creates a new ConcurrentBuilder.
func NewConcurrentBuilder() *ConcurrentBuilder {
	return &ConcurrentBuilder{}
}

// AddAgent adds an agent to be run concurrently.
func (b *ConcurrentBuilder) AddAgent(agent af.Agent) *ConcurrentBuilder {
	b.agents = append(b.agents, agent)
	return b
}

// WithAggregator sets a function to combine the outputs of all parallel agents.
func (b *ConcurrentBuilder) WithAggregator(fn func([]string) string) *ConcurrentBuilder {
	b.aggregator = fn
	return b
}

// Build constructs the concurrent workflow. Returns an error if fewer than 2
// agents have been added.
func (b *ConcurrentBuilder) Build() (*workflow.Workflow, error) {
	if len(b.agents) < 2 {
		return nil, errors.New("patterns: concurrent builder requires at least 2 agents")
	}

	aggregatorFn := b.aggregator
	if aggregatorFn == nil {
		aggregatorFn = func(results []string) string {
			combined := ""
			for i, r := range results {
				if i > 0 {
					combined += "\n"
				}
				combined += r
			}
			return combined
		}
	}

	wb := workflow.NewBuilder("concurrent")

	// Create a dispatcher that fans out to all agents
	const dispatcherID = "_dispatcher"
	dispatcher := workflow.NewFunctionExecutor(dispatcherID, func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
		wctx.SetOutput(input)
		return input, nil
	})
	wb.AddExecutor(dispatcher)
	wb.SetStart(dispatcherID)

	// Add all agent executors
	agentIDs := make([]string, len(b.agents))
	for i, agent := range b.agents {
		exec := workflow.NewAgentExecutor(agent.ID(), agent)
		wb.AddExecutor(exec)
		agentIDs[i] = agent.ID()
	}

	// Fan-out from dispatcher to all agents
	wb.AddFanOut(dispatcherID, agentIDs...)

	// Create aggregator executor
	const aggregatorID = "_aggregator"
	agg := workflow.NewFunctionExecutor(aggregatorID, func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
		inputs, ok := input.([]any)
		if !ok {
			return nil, fmt.Errorf("patterns: aggregator expected []any, got %T", input)
		}
		strs := make([]string, 0, len(inputs))
		for _, v := range inputs {
			strs = append(strs, fmt.Sprintf("%v", v))
		}
		result := aggregatorFn(strs)
		return result, nil
	})
	wb.AddExecutor(agg)

	// Fan-in from all agents to aggregator
	wb.AddFanIn(aggregatorID, agentIDs...)

	return wb.Build()
}
