package agentframework

import "context"

// Tokenizer counts the number of tokens in a text string.
type Tokenizer interface {
	CountTokens(text string) int
}

// CharEstimatorTokenizer estimates token count as len(text)/4.
type CharEstimatorTokenizer struct{}

// CountTokens returns len(text)/4 as a rough token estimate.
func (t CharEstimatorTokenizer) CountTokens(text string) int {
	return len(text) / 4
}

// CompactionStrategy reduces a message list to fit within some constraint.
type CompactionStrategy interface {
	Compact(ctx context.Context, messages []Message) ([]Message, bool, error)
}

// TruncationStrategy keeps system messages and the last MaxMessages non-system messages.
type TruncationStrategy struct {
	MaxMessages int
}

// NewTruncationStrategy creates a TruncationStrategy that retains at most maxMessages non-system messages.
func NewTruncationStrategy(maxMessages int) *TruncationStrategy {
	return &TruncationStrategy{MaxMessages: maxMessages}
}

// Compact drops the oldest non-system messages so at most MaxMessages remain.
func (s *TruncationStrategy) Compact(_ context.Context, messages []Message) ([]Message, bool, error) {
	var system []Message
	var nonSystem []Message
	for _, m := range messages {
		if m.Role == RoleSystem {
			system = append(system, m)
		} else {
			nonSystem = append(nonSystem, m)
		}
	}
	if len(nonSystem) <= s.MaxMessages {
		return messages, false, nil
	}
	kept := nonSystem[len(nonSystem)-s.MaxMessages:]
	result := make([]Message, 0, len(system)+len(kept))
	result = append(result, system...)
	result = append(result, kept...)
	return result, true, nil
}

// SlidingWindowStrategy drops the oldest non-system messages until the total token count
// fits within MaxTokens.
type SlidingWindowStrategy struct {
	MaxTokens int
	Tokenizer Tokenizer
}

// NewSlidingWindowStrategy creates a SlidingWindowStrategy with the given token budget and tokenizer.
func NewSlidingWindowStrategy(maxTokens int, tokenizer Tokenizer) *SlidingWindowStrategy {
	return &SlidingWindowStrategy{MaxTokens: maxTokens, Tokenizer: tokenizer}
}

// Compact removes the oldest non-system messages until the token budget is satisfied.
func (s *SlidingWindowStrategy) Compact(_ context.Context, messages []Message) ([]Message, bool, error) {
	if s.totalTokens(messages) <= s.MaxTokens {
		return messages, false, nil
	}
	var system []Message
	var nonSystem []Message
	for _, m := range messages {
		if m.Role == RoleSystem {
			system = append(system, m)
		} else {
			nonSystem = append(nonSystem, m)
		}
	}
	systemTokens := s.totalTokens(system)
	for len(nonSystem) > 0 && systemTokens+s.totalTokens(nonSystem) > s.MaxTokens {
		nonSystem = nonSystem[1:]
	}
	result := make([]Message, 0, len(system)+len(nonSystem))
	result = append(result, system...)
	result = append(result, nonSystem...)
	return result, true, nil
}

func (s *SlidingWindowStrategy) totalTokens(messages []Message) int {
	total := 0
	for _, m := range messages {
		total += s.Tokenizer.CountTokens(m.Text())
	}
	return total
}

// SummarizationStrategy uses a ChatClient to summarize old messages when over the token budget.
type SummarizationStrategy struct {
	Client     ChatClient
	MaxTokens  int
	Tokenizer  Tokenizer
	KeepRecent int
}

// NewSummarizationStrategy creates a SummarizationStrategy.
func NewSummarizationStrategy(client ChatClient, maxTokens int, tokenizer Tokenizer, keepRecent int) *SummarizationStrategy {
	return &SummarizationStrategy{Client: client, MaxTokens: maxTokens, Tokenizer: tokenizer, KeepRecent: keepRecent}
}

// Compact summarizes older messages via the Client when the token budget is exceeded.
func (s *SummarizationStrategy) Compact(ctx context.Context, messages []Message) ([]Message, bool, error) {
	total := 0
	for _, m := range messages {
		total += s.Tokenizer.CountTokens(m.Text())
	}
	if total <= s.MaxTokens {
		return messages, false, nil
	}
	var system []Message
	var nonSystem []Message
	for _, m := range messages {
		if m.Role == RoleSystem {
			system = append(system, m)
		} else {
			nonSystem = append(nonSystem, m)
		}
	}
	if len(nonSystem) <= s.KeepRecent {
		return messages, false, nil
	}
	toSummarize := nonSystem[:len(nonSystem)-s.KeepRecent]
	kept := nonSystem[len(nonSystem)-s.KeepRecent:]

	summaryMessages := []Message{NewSystemMessage("Summarize the following conversation concisely:")}
	summaryMessages = append(summaryMessages, toSummarize...)
	resp, err := s.Client.GetResponse(ctx, summaryMessages)
	if err != nil {
		return messages, false, err
	}
	summaryText := ""
	if len(resp.Messages) > 0 {
		summaryText = resp.Messages[0].Text()
	}

	result := make([]Message, 0, len(system)+1+len(kept))
	result = append(result, system...)
	result = append(result, NewSystemMessage("Previous conversation summary: "+summaryText))
	result = append(result, kept...)
	return result, true, nil
}

// PipelineStrategy runs a sequence of CompactionStrategies in order, stopping at the first
// that compacts the messages.
type PipelineStrategy struct {
	Strategies []CompactionStrategy
}

// NewPipelineStrategy creates a PipelineStrategy from the given strategies.
func NewPipelineStrategy(strategies ...CompactionStrategy) *PipelineStrategy {
	return &PipelineStrategy{Strategies: strategies}
}

// Compact runs each strategy in order and returns as soon as one compacts the messages.
func (s *PipelineStrategy) Compact(ctx context.Context, messages []Message) ([]Message, bool, error) {
	for _, strategy := range s.Strategies {
		result, compacted, err := strategy.Compact(ctx, messages)
		if err != nil {
			return nil, false, err
		}
		if compacted {
			return result, true, nil
		}
	}
	return messages, false, nil
}
