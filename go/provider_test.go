package agentframework_test

import (
	"context"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInMemoryHistoryProvider(t *testing.T) {
	t.Run("returns empty history for new session", func(t *testing.T) {
		hp := af.NewInMemoryHistoryProvider()
		session := af.NewSession()
		msgs, err := hp.GetMessages(context.Background(), session)
		require.NoError(t, err)
		assert.Empty(t, msgs)
	})

	t.Run("saves and retrieves messages", func(t *testing.T) {
		hp := af.NewInMemoryHistoryProvider()
		session := af.NewSession()
		toSave := []af.Message{
			af.NewUserMessage("hello"),
			af.NewTextMessage(af.RoleAssistant, "hi there"),
		}
		err := hp.SaveMessages(context.Background(), session, toSave)
		require.NoError(t, err)
		retrieved, err := hp.GetMessages(context.Background(), session)
		require.NoError(t, err)
		require.Len(t, retrieved, 2)
		assert.Equal(t, "hello", retrieved[0].Text())
		assert.Equal(t, "hi there", retrieved[1].Text())
	})

	t.Run("appends messages across saves", func(t *testing.T) {
		hp := af.NewInMemoryHistoryProvider()
		session := af.NewSession()
		_ = hp.SaveMessages(context.Background(), session, []af.Message{af.NewUserMessage("turn 1")})
		_ = hp.SaveMessages(context.Background(), session, []af.Message{af.NewUserMessage("turn 2")})
		msgs, err := hp.GetMessages(context.Background(), session)
		require.NoError(t, err)
		assert.Len(t, msgs, 2)
	})

	t.Run("different sessions have independent history", func(t *testing.T) {
		hp := af.NewInMemoryHistoryProvider()
		s1 := af.NewSession()
		s2 := af.NewSession()
		_ = hp.SaveMessages(context.Background(), s1, []af.Message{af.NewUserMessage("session 1")})
		msgs1, _ := hp.GetMessages(context.Background(), s1)
		msgs2, _ := hp.GetMessages(context.Background(), s2)
		assert.Len(t, msgs1, 1)
		assert.Empty(t, msgs2)
	})

	t.Run("BeforeRun loads history and AfterRun saves messages", func(t *testing.T) {
		hp := af.NewInMemoryHistoryProvider()
		session := af.NewSession()

		_ = hp.SaveMessages(context.Background(), session, []af.Message{
			af.NewUserMessage("prior"),
			af.NewTextMessage(af.RoleAssistant, "response"),
		})

		sc := af.NewSessionContext([]af.Message{af.NewUserMessage("new question")})
		err := hp.BeforeRun(context.Background(), nil, session, sc)
		require.NoError(t, err)

		history := sc.ContextMessages["history"]
		require.Len(t, history, 2)
		assert.Equal(t, "prior", history[0].Text())

		sc.Response = &af.AgentResponse{
			ChatResponse: af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "new answer")},
			},
		}

		err = hp.AfterRun(context.Background(), nil, session, sc)
		require.NoError(t, err)

		allMsgs, _ := hp.GetMessages(context.Background(), session)
		assert.Len(t, allMsgs, 4)
	})
}
