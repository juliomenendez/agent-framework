package agentframework_test

import (
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSession(t *testing.T) {
	t.Run("generates UUID by default", func(t *testing.T) {
		s := af.NewSession()
		assert.NotEmpty(t, s.ID)
	})

	t.Run("custom ID", func(t *testing.T) {
		s := af.NewSession(af.WithSessionID("my-session"))
		assert.Equal(t, "my-session", s.ID)
	})

	t.Run("state is initialized", func(t *testing.T) {
		s := af.NewSession()
		require.NotNil(t, s.State)
		s.State["key"] = "value"
		assert.Equal(t, "value", s.State["key"])
	})
}

func TestSessionContext(t *testing.T) {
	t.Run("AllMessages returns instructions then context then input", func(t *testing.T) {
		sc := af.NewSessionContext([]af.Message{af.NewUserMessage("hello")})
		sc.Instructions = append(sc.Instructions, "Be helpful.")
		sc.ContextMessages["history"] = []af.Message{
			af.NewUserMessage("prior question"),
			af.NewTextMessage(af.RoleAssistant, "prior answer"),
		}

		msgs := sc.AllMessages()
		require.Len(t, msgs, 4)
		assert.Equal(t, af.RoleSystem, msgs[0].Role)
		assert.Equal(t, "Be helpful.", msgs[0].Text())
		assert.Equal(t, "prior question", msgs[1].Text())
		assert.Equal(t, "prior answer", msgs[2].Text())
		assert.Equal(t, "hello", msgs[3].Text())
	})

	t.Run("AllMessages works with no context or instructions", func(t *testing.T) {
		sc := af.NewSessionContext([]af.Message{af.NewUserMessage("hello")})
		msgs := sc.AllMessages()
		require.Len(t, msgs, 1)
		assert.Equal(t, "hello", msgs[0].Text())
	})

	t.Run("multiple context sources are concatenated", func(t *testing.T) {
		sc := af.NewSessionContext([]af.Message{af.NewUserMessage("hello")})
		sc.ContextMessages["history"] = []af.Message{af.NewUserMessage("h1")}
		sc.ContextMessages["rag"] = []af.Message{af.NewSystemMessage("doc1")}
		msgs := sc.AllMessages()
		assert.Len(t, msgs, 3)
	})
}
