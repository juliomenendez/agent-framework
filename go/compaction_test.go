package agentframework_test

import (
	"context"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCharEstimatorTokenizer(t *testing.T) {
	tok := af.CharEstimatorTokenizer{}
	t.Run("estimates tokens as len/4", func(t *testing.T) {
		assert.Equal(t, 3, tok.CountTokens("hello world!"))
	})
	t.Run("empty string is zero tokens", func(t *testing.T) {
		assert.Equal(t, 0, tok.CountTokens(""))
	})
}

func TestTruncationStrategy(t *testing.T) {
	t.Run("keeps last N messages preserving system messages", func(t *testing.T) {
		strategy := af.NewTruncationStrategy(3)
		msgs := []af.Message{
			af.NewSystemMessage("instructions"),
			af.NewUserMessage("turn 1"),
			af.NewTextMessage(af.RoleAssistant, "response 1"),
			af.NewUserMessage("turn 2"),
			af.NewTextMessage(af.RoleAssistant, "response 2"),
			af.NewUserMessage("turn 3"),
		}
		result, compacted, err := strategy.Compact(nil, msgs)
		require.NoError(t, err)
		assert.True(t, compacted)
		assert.Len(t, result, 4) // system + last 3
		assert.Equal(t, af.RoleSystem, result[0].Role)
		assert.Equal(t, "turn 2", result[1].Text())
		assert.Equal(t, "turn 3", result[len(result)-1].Text())
	})

	t.Run("no compaction needed when under limit", func(t *testing.T) {
		strategy := af.NewTruncationStrategy(10)
		msgs := []af.Message{af.NewUserMessage("hello"), af.NewTextMessage(af.RoleAssistant, "hi")}
		result, compacted, err := strategy.Compact(nil, msgs)
		require.NoError(t, err)
		assert.False(t, compacted)
		assert.Equal(t, msgs, result)
	})

	t.Run("only system messages — no compaction", func(t *testing.T) {
		strategy := af.NewTruncationStrategy(1)
		msgs := []af.Message{af.NewSystemMessage("sys1"), af.NewSystemMessage("sys2")}
		result, compacted, err := strategy.Compact(nil, msgs)
		require.NoError(t, err)
		assert.False(t, compacted)
		assert.Len(t, result, 2)
	})
}

func TestSlidingWindowStrategy(t *testing.T) {
	tok := af.CharEstimatorTokenizer{}

	t.Run("removes oldest messages to fit token budget", func(t *testing.T) {
		// "sys"=0, "this is a long first message!!"=7, "short"=1, "last"=1 => total=9
		// MaxTokens=8 forces removal of the long first message
		strategy := af.NewSlidingWindowStrategy(8, tok)
		msgs := []af.Message{
			af.NewSystemMessage("sys"),
			af.NewUserMessage("this is a long first message!!"),
			af.NewTextMessage(af.RoleAssistant, "short"),
			af.NewUserMessage("last"),
		}
		result, compacted, err := strategy.Compact(nil, msgs)
		require.NoError(t, err)
		assert.True(t, compacted)
		assert.Equal(t, af.RoleSystem, result[0].Role)
		assert.NotEqual(t, "this is a long first message!!", result[1].Text())
	})

	t.Run("no compaction when already within budget", func(t *testing.T) {
		strategy := af.NewSlidingWindowStrategy(1000, tok)
		msgs := []af.Message{af.NewUserMessage("hi"), af.NewTextMessage(af.RoleAssistant, "hello")}
		result, compacted, err := strategy.Compact(nil, msgs)
		require.NoError(t, err)
		assert.False(t, compacted)
		assert.Equal(t, msgs, result)
	})

	t.Run("preserves system messages even if over budget", func(t *testing.T) {
		strategy := af.NewSlidingWindowStrategy(1, tok)
		msgs := []af.Message{
			af.NewSystemMessage("important system instructions that are very long"),
			af.NewUserMessage("q"),
		}
		result, _, err := strategy.Compact(nil, msgs)
		require.NoError(t, err)
		var hasSystem bool
		for _, m := range result {
			if m.Role == af.RoleSystem {
				hasSystem = true
			}
		}
		assert.True(t, hasSystem)
	})
}

func TestSummarizationStrategy(t *testing.T) {
	tok := af.CharEstimatorTokenizer{}

	t.Run("summarizes older messages using provided client", func(t *testing.T) {
		summaryClient := &mockChatClient{
			response: &af.ChatResponse{
				Messages: []af.Message{af.NewTextMessage(af.RoleAssistant, "Summary: user asked about weather")},
			},
		}
		strategy := af.NewSummarizationStrategy(summaryClient, 5, tok, 2)
		msgs := []af.Message{
			af.NewSystemMessage("instructions"),
			af.NewUserMessage("what's the weather?"),
			af.NewTextMessage(af.RoleAssistant, "it's sunny and warm today in seattle"),
			af.NewUserMessage("what about tomorrow?"),
			af.NewTextMessage(af.RoleAssistant, "tomorrow will be cloudy"),
			af.NewUserMessage("thanks"),
		}
		result, compacted, err := strategy.Compact(context.Background(), msgs)
		require.NoError(t, err)
		assert.True(t, compacted)
		assert.Equal(t, af.RoleSystem, result[0].Role)
		assert.Equal(t, "instructions", result[0].Text())
		assert.Equal(t, af.RoleSystem, result[1].Role)
		assert.Contains(t, result[1].Text(), "Summary")
		assert.Equal(t, "tomorrow will be cloudy", result[len(result)-2].Text())
		assert.Equal(t, "thanks", result[len(result)-1].Text())
	})

	t.Run("no compaction when under token budget", func(t *testing.T) {
		strategy := af.NewSummarizationStrategy(&mockChatClient{}, 10000, tok, 2)
		msgs := []af.Message{af.NewUserMessage("hi"), af.NewTextMessage(af.RoleAssistant, "hello")}
		result, compacted, err := strategy.Compact(context.Background(), msgs)
		require.NoError(t, err)
		assert.False(t, compacted)
		assert.Equal(t, msgs, result)
	})
}

func TestPipelineStrategy(t *testing.T) {
	t.Run("runs strategies in order stops when one compacts", func(t *testing.T) {
		noop := af.NewTruncationStrategy(100)
		truncator := af.NewTruncationStrategy(2)
		pipeline := af.NewPipelineStrategy(noop, truncator)
		msgs := []af.Message{
			af.NewUserMessage("a"), af.NewUserMessage("b"),
			af.NewUserMessage("c"), af.NewUserMessage("d"),
		}
		result, compacted, err := pipeline.Compact(nil, msgs)
		require.NoError(t, err)
		assert.True(t, compacted)
		assert.Len(t, result, 2)
	})

	t.Run("no compaction when no strategy triggers", func(t *testing.T) {
		pipeline := af.NewPipelineStrategy(af.NewTruncationStrategy(100), af.NewTruncationStrategy(100))
		msgs := []af.Message{af.NewUserMessage("hello")}
		result, compacted, err := pipeline.Compact(nil, msgs)
		require.NoError(t, err)
		assert.False(t, compacted)
		assert.Equal(t, msgs, result)
	})
}
