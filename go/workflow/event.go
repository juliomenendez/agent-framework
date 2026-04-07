package workflow

import "time"

type WorkflowEventType string

const (
	EventOutput      WorkflowEventType = "output"
	EventRequestInfo WorkflowEventType = "request_info"
	EventStatus      WorkflowEventType = "status"
	EventError       WorkflowEventType = "error"
)

type WorkflowEvent struct {
	Type      WorkflowEventType
	Source    string
	Data      any
	Timestamp time.Time
}

type WorkflowRunState string

const (
	StateCompleted WorkflowRunState = "completed"
	StateFailed    WorkflowRunState = "failed"
	StatePaused    WorkflowRunState = "paused"
)

type WorkflowResult struct {
	Events []WorkflowEvent
	State  WorkflowRunState
}

func (r *WorkflowResult) Outputs() []any {
	var out []any
	for _, e := range r.Events {
		if e.Type == EventOutput {
			out = append(out, e.Data)
		}
	}
	return out
}

func (r *WorkflowResult) RequestInfoEvents() []WorkflowEvent {
	var out []WorkflowEvent
	for _, e := range r.Events {
		if e.Type == EventRequestInfo {
			out = append(out, e)
		}
	}
	return out
}
