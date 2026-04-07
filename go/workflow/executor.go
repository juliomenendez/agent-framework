package workflow

import (
	"context"
	"fmt"

	af "github.com/microsoft/agent-framework/go"
)

type Executor interface {
	ID() string
	Run(ctx context.Context, wctx *Context, input any) error
}

type FunctionExecutor struct {
	id string
	fn func(ctx context.Context, wctx *Context, input any) (any, error)
}

func NewFunctionExecutor(id string, fn func(ctx context.Context, wctx *Context, input any) (any, error)) *FunctionExecutor {
	return &FunctionExecutor{id: id, fn: fn}
}

func (e *FunctionExecutor) ID() string { return e.id }

func (e *FunctionExecutor) Run(ctx context.Context, wctx *Context, input any) error {
	output, err := e.fn(ctx, wctx, input)
	if err != nil {
		return err
	}
	wctx.SetOutput(output)
	return nil
}

type AgentExecutor struct {
	id    string
	agent af.Agent
}

func NewAgentExecutor(id string, agent af.Agent) *AgentExecutor {
	return &AgentExecutor{id: id, agent: agent}
}

func (e *AgentExecutor) ID() string { return e.id }

func (e *AgentExecutor) Run(ctx context.Context, wctx *Context, input any) error {
	text := fmt.Sprintf("%v", input)
	resp, err := e.agent.Run(ctx, []af.Message{af.NewUserMessage(text)})
	if err != nil {
		return err
	}
	if len(resp.Messages) > 0 {
		wctx.SetOutput(resp.Messages[0].Text())
	}
	return nil
}
