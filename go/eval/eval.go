package eval

import (
	"context"
	"errors"
	"fmt"
	"strings"

	af "github.com/microsoft/agent-framework/go"
)

// EvalItem is a single test case for agent evaluation.
type EvalItem struct {
	Messages          []af.Message
	ExpectedOutput    string
	ExpectedToolCalls []string // tool names expected to be called
}

// EvalResult is the result of evaluating a single item.
type EvalResult struct {
	Item   *EvalItem
	Passed bool
	Score  float64
	Error  string
}

// EvalResults aggregates results from evaluating multiple items.
type EvalResults struct {
	Items       []*EvalResult
	PassedCount int
	TotalCount  int
}

// ErrEvalNotPassed is returned by RaiseForStatus when evaluation fails.
var ErrEvalNotPassed = errors.New("eval: evaluation did not pass")

// RaiseForStatus returns an error if any items failed.
func (r *EvalResults) RaiseForStatus() error {
	if r.PassedCount < r.TotalCount {
		return fmt.Errorf("%w: %d/%d passed", ErrEvalNotPassed, r.PassedCount, r.TotalCount)
	}
	return nil
}

// Evaluator checks an agent response against an eval item.
type Evaluator func(ctx context.Context, resp *af.AgentResponse, item *EvalItem) (*EvalResult, error)

// EvaluateAgent runs an agent against a set of eval items and returns aggregate results.
func EvaluateAgent(ctx context.Context, agent af.Agent, items []*EvalItem, evaluator Evaluator) (*EvalResults, error) {
	results := &EvalResults{TotalCount: len(items)}

	for _, item := range items {
		resp, err := agent.Run(ctx, item.Messages)
		if err != nil {
			results.Items = append(results.Items, &EvalResult{
				Item:  item,
				Error: err.Error(),
			})
			continue
		}

		result, err := evaluator(ctx, resp, item)
		if err != nil {
			results.Items = append(results.Items, &EvalResult{
				Item:  item,
				Error: err.Error(),
			})
			continue
		}

		results.Items = append(results.Items, result)
		if result.Passed {
			results.PassedCount++
		}
	}

	return results, nil
}

// CombineEvaluators creates an evaluator that requires all sub-evaluators to pass.
func CombineEvaluators(evaluators ...Evaluator) Evaluator {
	return func(ctx context.Context, resp *af.AgentResponse, item *EvalItem) (*EvalResult, error) {
		for _, eval := range evaluators {
			result, err := eval(ctx, resp, item)
			if err != nil {
				return nil, err
			}
			if !result.Passed {
				return result, nil
			}
		}
		return &EvalResult{Item: item, Passed: true, Score: 1.0}, nil
	}
}

// --- Built-in Checks ---

// KeywordCheck returns an evaluator that checks if the response contains all keywords.
func KeywordCheck(keywords ...string) Evaluator {
	return func(_ context.Context, resp *af.AgentResponse, item *EvalItem) (*EvalResult, error) {
		text := responseText(resp)
		for _, kw := range keywords {
			if !strings.Contains(strings.ToLower(text), strings.ToLower(kw)) {
				return &EvalResult{
					Item:  item,
					Error: fmt.Sprintf("keyword %q not found in response", kw),
				}, nil
			}
		}
		return &EvalResult{Item: item, Passed: true, Score: 1.0}, nil
	}
}

// TextContainsCheck returns an evaluator that checks if the response contains a substring.
func TextContainsCheck(substring string) Evaluator {
	return func(_ context.Context, resp *af.AgentResponse, item *EvalItem) (*EvalResult, error) {
		text := responseText(resp)
		if strings.Contains(text, substring) {
			return &EvalResult{Item: item, Passed: true, Score: 1.0}, nil
		}
		return &EvalResult{
			Item:  item,
			Error: fmt.Sprintf("substring %q not found in response", substring),
		}, nil
	}
}

// ToolCalledCheck returns an evaluator that checks if a specific tool was called.
func ToolCalledCheck(toolName string) Evaluator {
	return func(_ context.Context, resp *af.AgentResponse, item *EvalItem) (*EvalResult, error) {
		for _, msg := range resp.Messages {
			for _, c := range msg.Contents {
				if c.Type == af.ContentTypeFunctionCall && c.Name == toolName {
					return &EvalResult{Item: item, Passed: true, Score: 1.0}, nil
				}
			}
		}
		return &EvalResult{
			Item:  item,
			Error: fmt.Sprintf("tool %q was not called", toolName),
		}, nil
	}
}

func responseText(resp *af.AgentResponse) string {
	var b strings.Builder
	for _, msg := range resp.Messages {
		b.WriteString(msg.Text())
	}
	return b.String()
}
