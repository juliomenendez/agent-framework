package workflow_test

import (
	"context"
	"testing"

	"github.com/microsoft/agent-framework/go/workflow"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuilder(t *testing.T) {
	t.Run("builds a simple linear workflow", func(t *testing.T) {
		upper := workflow.NewFunctionExecutor("upper", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "UPPER", nil
		})
		reverse := workflow.NewFunctionExecutor("reverse", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "REVERSED", nil
		})
		wf, err := workflow.NewBuilder("test-workflow").
			AddExecutor(upper).
			AddExecutor(reverse).
			AddEdge(upper.ID(), reverse.ID()).
			SetStart(upper.ID()).
			Build()
		require.NoError(t, err)
		assert.Equal(t, "test-workflow", wf.Name())
	})

	t.Run("rejects missing start executor", func(t *testing.T) {
		exec := workflow.NewFunctionExecutor("a", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, nil
		})
		_, err := workflow.NewBuilder("test").AddExecutor(exec).Build()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "start executor")
	})

	t.Run("rejects edge to non-existent executor", func(t *testing.T) {
		exec := workflow.NewFunctionExecutor("a", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, nil
		})
		_, err := workflow.NewBuilder("test").AddExecutor(exec).AddEdge("a", "nonexistent").SetStart("a").Build()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "nonexistent")
	})

	t.Run("rejects orphan executor", func(t *testing.T) {
		a := workflow.NewFunctionExecutor("a", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, nil
		})
		orphan := workflow.NewFunctionExecutor("orphan", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, nil
		})
		_, err := workflow.NewBuilder("test").AddExecutor(a).AddExecutor(orphan).SetStart("a").Build()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "orphan")
	})

	t.Run("rejects duplicate edge", func(t *testing.T) {
		a := workflow.NewFunctionExecutor("a", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, nil
		})
		b := workflow.NewFunctionExecutor("b", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, nil
		})
		_, err := workflow.NewBuilder("test").AddExecutor(a).AddExecutor(b).AddEdge("a", "b").AddEdge("a", "b").SetStart("a").Build()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "duplicate")
	})

	t.Run("single executor workflow is valid", func(t *testing.T) {
		a := workflow.NewFunctionExecutor("a", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "done", nil
		})
		wf, err := workflow.NewBuilder("single").AddExecutor(a).SetStart("a").Build()
		require.NoError(t, err)
		assert.NotNil(t, wf)
	})
}
