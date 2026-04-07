package workflow_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework/go/workflow"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkflowRun(t *testing.T) {
	t.Run("linear workflow passes output through chain", func(t *testing.T) {
		upper := workflow.NewFunctionExecutor("upper", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return strings.ToUpper(input.(string)), nil
		})
		reverse := workflow.NewFunctionExecutor("reverse", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			r := []rune(input.(string))
			slices.Reverse(r)
			return string(r), nil
		})
		wf, err := workflow.NewBuilder("text-processor").
			AddExecutor(upper).AddExecutor(reverse).
			AddEdge("upper", "reverse").SetStart("upper").Build()
		require.NoError(t, err)

		result, err := wf.Run(context.Background(), "hello")
		require.NoError(t, err)
		assert.Equal(t, workflow.StateCompleted, result.State)
		outputs := result.Outputs()
		require.Len(t, outputs, 1)
		assert.Equal(t, "OLLEH", outputs[0])
	})

	t.Run("single executor workflow", func(t *testing.T) {
		exec := workflow.NewFunctionExecutor("echo", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return input, nil
		})
		wf, err := workflow.NewBuilder("echo").AddExecutor(exec).SetStart("echo").Build()
		require.NoError(t, err)
		result, err := wf.Run(context.Background(), "test")
		require.NoError(t, err)
		assert.Equal(t, workflow.StateCompleted, result.State)
		assert.Equal(t, []any{"test"}, result.Outputs())
	})

	t.Run("conditional edge routing", func(t *testing.T) {
		router := workflow.NewFunctionExecutor("router", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return input, nil
		})
		pathA := workflow.NewFunctionExecutor("pathA", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "went A", nil
		})
		pathB := workflow.NewFunctionExecutor("pathB", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "went B", nil
		})
		isA := func(ctx context.Context, output any) (bool, error) { return output.(string) == "A", nil }
		isB := func(ctx context.Context, output any) (bool, error) { return output.(string) == "B", nil }

		wf, err := workflow.NewBuilder("conditional").
			AddExecutor(router).AddExecutor(pathA).AddExecutor(pathB).
			AddConditionalEdge("router", "pathA", isA).
			AddConditionalEdge("router", "pathB", isB).
			SetStart("router").Build()
		require.NoError(t, err)

		result, err := wf.Run(context.Background(), "B")
		require.NoError(t, err)
		assert.Equal(t, []any{"went B"}, result.Outputs())
	})

	t.Run("fan-out and fan-in", func(t *testing.T) {
		dispatcher := workflow.NewFunctionExecutor("dispatch", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return input, nil
		})
		w1 := workflow.NewFunctionExecutor("w1", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "result1", nil
		})
		w2 := workflow.NewFunctionExecutor("w2", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "result2", nil
		})
		agg := workflow.NewFunctionExecutor("agg", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			inputs := input.([]any)
			parts := make([]string, len(inputs))
			for i, v := range inputs {
				parts[i] = v.(string)
			}
			slices.Sort(parts)
			return strings.Join(parts, "+"), nil
		})

		wf, err := workflow.NewBuilder("parallel").
			AddExecutor(dispatcher).AddExecutor(w1).AddExecutor(w2).AddExecutor(agg).
			AddFanOut("dispatch", "w1", "w2").
			AddFanIn("agg", "w1", "w2").
			SetStart("dispatch").Build()
		require.NoError(t, err)

		result, err := wf.Run(context.Background(), "go")
		require.NoError(t, err)
		outputs := result.Outputs()
		require.Len(t, outputs, 1)
		assert.Equal(t, "result1+result2", outputs[0])
	})

	t.Run("executor error results in failed state", func(t *testing.T) {
		failing := workflow.NewFunctionExecutor("fail", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return nil, assert.AnError
		})
		wf, err := workflow.NewBuilder("failing").AddExecutor(failing).SetStart("fail").Build()
		require.NoError(t, err)
		result, err := wf.Run(context.Background(), nil)
		require.NoError(t, err)
		assert.Equal(t, workflow.StateFailed, result.State)
	})

	t.Run("max iterations exceeded", func(t *testing.T) {
		a := workflow.NewFunctionExecutor("a", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "from-a", nil
		})
		b := workflow.NewFunctionExecutor("b", func(ctx context.Context, wctx *workflow.Context, input any) (any, error) {
			return "from-b", nil
		})
		wf, err := workflow.NewBuilder("cycle").
			AddExecutor(a).AddExecutor(b).
			AddEdge("a", "b").AddEdge("b", "a").
			SetStart("a").WithMaxIterations(5).Build()
		require.NoError(t, err)
		result, err := wf.Run(context.Background(), "start")
		require.NoError(t, err)
		assert.Equal(t, workflow.StateFailed, result.State)
	})
}
