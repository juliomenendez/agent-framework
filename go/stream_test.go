package agentframework_test

import (
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStream(t *testing.T) {
	t.Run("iterates over updates and returns final response", func(t *testing.T) {
		updates := []string{"hello ", "world"}
		s := af.NewStream(func(push func(string), done func(string)) error {
			for _, u := range updates {
				push(u)
			}
			done("hello world")
			return nil
		})

		var collected []string
		for s.Next() {
			collected = append(collected, s.Update())
		}
		require.NoError(t, s.Err())
		assert.Equal(t, updates, collected)
		assert.Equal(t, "hello world", s.Response())
		assert.NoError(t, s.Close())
	})

	t.Run("Err returns error when producer fails", func(t *testing.T) {
		s := af.NewStream(func(push func(string), done func(string)) error {
			push("partial")
			return assert.AnError
		})

		var collected []string
		for s.Next() {
			collected = append(collected, s.Update())
		}
		assert.Equal(t, []string{"partial"}, collected)
		assert.ErrorIs(t, s.Err(), assert.AnError)
	})

	t.Run("zero updates with final response", func(t *testing.T) {
		s := af.NewStream(func(push func(string), done func(string)) error {
			done("immediate")
			return nil
		})

		assert.False(t, s.Next())
		require.NoError(t, s.Err())
		assert.Equal(t, "immediate", s.Response())
	})

	t.Run("Close before exhaustion releases resources", func(t *testing.T) {
		s := af.NewStream(func(push func(int), done func(int)) error {
			for i := range 100 {
				push(i)
			}
			done(99)
			return nil
		})

		require.True(t, s.Next())
		assert.Equal(t, 0, s.Update())
		assert.NoError(t, s.Close())
	})

	t.Run("Close is idempotent", func(t *testing.T) {
		s := af.NewStream(func(push func(string), done func(string)) error {
			done("ok")
			return nil
		})
		for s.Next() {
		}
		assert.NoError(t, s.Close())
		assert.NoError(t, s.Close())
	})
}
