package workflow

import (
	"sync"
	"time"
)

type Context struct {
	WorkflowID string
	ExecutorID string

	mu     sync.Mutex
	output any
	events []WorkflowEvent
}

func (c *Context) SetOutput(output any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.output = output
}

func (c *Context) Output() any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.output
}

func (c *Context) YieldOutput(output any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, WorkflowEvent{
		Type:      EventOutput,
		Source:    c.ExecutorID,
		Data:      output,
		Timestamp: time.Now(),
	})
}

func (c *Context) Events() []WorkflowEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := make([]WorkflowEvent, len(c.events))
	copy(result, c.events)
	return result
}

func NewTestContext() *Context {
	return &Context{
		WorkflowID: "test-workflow",
		ExecutorID: "test-executor",
	}
}
