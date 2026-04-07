package workflow_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/agent-framework/go/workflow"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInMemoryCheckpointStorage(t *testing.T) {
	t.Run("save and load round-trip", func(t *testing.T) {
		cs := workflow.NewInMemoryCheckpointStorage()
		data := []byte(`{"state":"test"}`)
		err := cs.Save(context.Background(), "cp-1", data)
		require.NoError(t, err)
		loaded, err := cs.Load(context.Background(), "cp-1")
		require.NoError(t, err)
		assert.Equal(t, data, loaded)
	})

	t.Run("load non-existent returns nil", func(t *testing.T) {
		cs := workflow.NewInMemoryCheckpointStorage()
		loaded, err := cs.Load(context.Background(), "nope")
		require.NoError(t, err)
		assert.Nil(t, loaded)
	})
}

func TestFileCheckpointStorage(t *testing.T) {
	t.Run("save and load round-trip", func(t *testing.T) {
		dir := t.TempDir()
		cs := workflow.NewFileCheckpointStorage(dir)
		data := []byte(`{"state":"file-test"}`)
		err := cs.Save(context.Background(), "cp-file", data)
		require.NoError(t, err)
		_, err = os.Stat(filepath.Join(dir, "cp-file.json"))
		require.NoError(t, err)
		loaded, err := cs.Load(context.Background(), "cp-file")
		require.NoError(t, err)
		assert.Equal(t, data, loaded)
	})

	t.Run("load non-existent returns nil", func(t *testing.T) {
		dir := t.TempDir()
		cs := workflow.NewFileCheckpointStorage(dir)
		loaded, err := cs.Load(context.Background(), "nope")
		require.NoError(t, err)
		assert.Nil(t, loaded)
	})
}
