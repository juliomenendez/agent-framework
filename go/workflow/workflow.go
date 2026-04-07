package workflow

import (
	"context"
	"fmt"
	"time"
)

type Workflow struct {
	name          string
	description   string
	executors     map[string]Executor
	edgeGroups    []EdgeGroup
	startExecutor string
	maxIterations int
}

func (w *Workflow) Name() string { return w.name }

type WorkflowOption func(*workflowRunConfig)

type workflowRunConfig struct {
	checkpointStorage CheckpointStorage
	checkpointID      string
}

func WithCheckpointStorage(cs CheckpointStorage) WorkflowOption {
	return func(c *workflowRunConfig) { c.checkpointStorage = cs }
}

func WithCheckpointID(id string) WorkflowOption {
	return func(c *workflowRunConfig) { c.checkpointID = id }
}

func (w *Workflow) Run(ctx context.Context, input any, opts ...WorkflowOption) (*WorkflowResult, error) {
	result := &WorkflowResult{}
	outputs := make(map[string]any)
	firedFanIn := make(map[string]bool)
	pending := []pendingExec{{id: w.startExecutor, input: input}}

	for iteration := 0; iteration < w.maxIterations && len(pending) > 0; iteration++ {
		current := pending
		pending = nil

		for _, p := range current {
			exec, ok := w.executors[p.id]
			if !ok {
				result.Events = append(result.Events, WorkflowEvent{
					Type: EventError, Source: p.id,
					Data: fmt.Sprintf("executor %q not found", p.id), Timestamp: time.Now(),
				})
				result.State = StateFailed
				return result, nil
			}

			wctx := &Context{WorkflowID: w.name, ExecutorID: p.id}
			err := exec.Run(ctx, wctx, p.input)
			if err != nil {
				result.Events = append(result.Events, WorkflowEvent{
					Type: EventError, Source: p.id, Data: err.Error(), Timestamp: time.Now(),
				})
				result.State = StateFailed
				return result, nil
			}

			output := wctx.Output()
			outputs[p.id] = output
			result.Events = append(result.Events, wctx.Events()...)
			result.Events = append(result.Events, WorkflowEvent{
				Type: EventStatus, Source: p.id, Data: "completed", Timestamp: time.Now(),
			})

			next := w.findNext(ctx, p.id, output, outputs, firedFanIn)
			pending = append(pending, next...)
		}
	}

	if len(pending) > 0 {
		result.State = StateFailed
		result.Events = append(result.Events, WorkflowEvent{
			Type: EventError, Source: "workflow",
			Data: "maximum iterations exceeded", Timestamp: time.Now(),
		})
		return result, nil
	}

	terminals := w.findTerminals()
	for _, id := range terminals {
		if out, ok := outputs[id]; ok {
			result.Events = append(result.Events, WorkflowEvent{
				Type: EventOutput, Source: id, Data: out, Timestamp: time.Now(),
			})
		}
	}
	result.State = StateCompleted
	return result, nil
}

type pendingExec struct {
	id    string
	input any
}

func (w *Workflow) findNext(ctx context.Context, executorID string, output any, allOutputs map[string]any, firedFanIn map[string]bool) []pendingExec {
	var next []pendingExec
	for _, eg := range w.edgeGroups {
		switch eg.Type {
		case EdgeGroupSingle:
			for _, e := range eg.Edges {
				if e.From != executorID {
					continue
				}
				if e.Condition != nil {
					ok, err := e.Condition(ctx, output)
					if err != nil || !ok {
						continue
					}
				}
				next = append(next, pendingExec{id: e.To, input: output})
			}
		case EdgeGroupFanOut:
			for _, e := range eg.Edges {
				if e.From != executorID {
					continue
				}
				next = append(next, pendingExec{id: e.To, input: output})
			}
		case EdgeGroupFanIn:
			if len(eg.Edges) == 0 {
				continue
			}
			target := eg.Edges[0].To
			// Only evaluate fan-in if the current executor is one of the sources
			isSource := false
			for _, e := range eg.Edges {
				if e.From == executorID {
					isSource = true
					break
				}
			}
			if !isSource || firedFanIn[target] {
				continue
			}
			allReady := true
			var inputs []any
			for _, e := range eg.Edges {
				out, ok := allOutputs[e.From]
				if !ok {
					allReady = false
					break
				}
				inputs = append(inputs, out)
			}
			if allReady {
				firedFanIn[target] = true
				next = append(next, pendingExec{id: target, input: inputs})
			}
		}
	}
	return next
}

func (w *Workflow) findTerminals() []string {
	hasOutgoing := make(map[string]bool)
	for _, eg := range w.edgeGroups {
		for _, e := range eg.Edges {
			hasOutgoing[e.From] = true
		}
	}
	var terminals []string
	for id := range w.executors {
		if !hasOutgoing[id] {
			terminals = append(terminals, id)
		}
	}
	return terminals
}
