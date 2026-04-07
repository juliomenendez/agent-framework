package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	af "github.com/microsoft/agent-framework/go"
	gogpt "github.com/sashabaranov/go-openai"
)

// Client is an OpenAI-backed ChatClient.
type Client struct {
	inner *gogpt.Client
	model string
}

// NewClient creates a new OpenAI ChatClient.
func NewClient(apiKey string, model string, opts ...ClientOption) *Client {
	var cfg clientConfig
	for _, opt := range opts {
		opt(&cfg)
	}

	clientCfg := gogpt.DefaultConfig(apiKey)
	if cfg.baseURL != "" {
		clientCfg.BaseURL = cfg.baseURL
	}

	return &Client{
		inner: gogpt.NewClientWithConfig(clientCfg),
		model: model,
	}
}

// GetResponse sends messages to OpenAI and returns the response.
func (c *Client) GetResponse(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.ChatResponse, error) {
	chatOpts := af.NewChatOptions(opts...)

	model := c.model
	if chatOpts.Model != "" {
		model = chatOpts.Model
	}

	req := gogpt.ChatCompletionRequest{
		Model:    model,
		Messages: toOpenAIMessages(messages),
	}

	if chatOpts.Temperature != nil {
		req.Temperature = float32(*chatOpts.Temperature)
	}
	if chatOpts.MaxTokens != nil {
		req.MaxTokens = *chatOpts.MaxTokens
	}
	if len(chatOpts.Tools) > 0 {
		req.Tools = toOpenAITools(chatOpts.Tools)
	}

	resp, err := c.inner.CreateChatCompletion(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("openai: %w", err)
	}

	return fromOpenAIResponse(resp), nil
}

// GetStreamingResponse sends messages to OpenAI and returns a streaming response.
func (c *Client) GetStreamingResponse(ctx context.Context, messages []af.Message, opts ...af.ChatOption) (*af.Stream[af.ChatResponseUpdate, af.ChatResponse], error) {
	chatOpts := af.NewChatOptions(opts...)

	model := c.model
	if chatOpts.Model != "" {
		model = chatOpts.Model
	}

	req := gogpt.ChatCompletionRequest{
		Model:    model,
		Messages: toOpenAIMessages(messages),
		Stream:   true,
		StreamOptions: &gogpt.StreamOptions{
			IncludeUsage: true,
		},
	}

	if chatOpts.Temperature != nil {
		req.Temperature = float32(*chatOpts.Temperature)
	}
	if chatOpts.MaxTokens != nil {
		req.MaxTokens = *chatOpts.MaxTokens
	}

	stream, err := c.inner.CreateChatCompletionStream(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("openai: %w", err)
	}

	return af.NewStream(func(push func(af.ChatResponseUpdate), done func(af.ChatResponse)) error {
		defer stream.Close()

		var (
			responseID string
			fullText   string
			role       af.Role
			usage      af.UsageDetails
		)

		for {
			chunk, err := stream.Recv()
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return fmt.Errorf("openai: %w", err)
			}

			if responseID == "" {
				responseID = chunk.ID
			}

			for _, choice := range chunk.Choices {
				delta := choice.Delta
				if delta.Role != "" {
					role = af.Role(delta.Role)
				}
				if delta.Content != "" {
					fullText += delta.Content
					push(af.ChatResponseUpdate{
						Role: role,
						Contents: []af.Content{
							{Type: af.ContentTypeText, Text: delta.Content},
						},
					})
				}
			}

			if chunk.Usage != nil {
				usage = af.UsageDetails{
					InputTokens:  chunk.Usage.PromptTokens,
					OutputTokens: chunk.Usage.CompletionTokens,
					TotalTokens:  chunk.Usage.TotalTokens,
				}
			}
		}

		done(af.ChatResponse{
			Messages:   []af.Message{af.NewTextMessage(role, fullText)},
			ResponseID: responseID,
			Usage:      &usage,
		})
		return nil
	}), nil
}

func toOpenAIMessages(messages []af.Message) []gogpt.ChatCompletionMessage {
	out := make([]gogpt.ChatCompletionMessage, 0, len(messages))
	for _, m := range messages {
		if m.Role == af.RoleTool {
			for _, c := range m.Contents {
				if c.Type == af.ContentTypeFunctionResult {
					out = append(out, gogpt.ChatCompletionMessage{
						Role:       string(af.RoleTool),
						Content:    c.Result,
						ToolCallID: c.CallID,
					})
				}
			}
			continue
		}

		var toolCalls []gogpt.ToolCall
		var textContent string
		for _, c := range m.Contents {
			switch c.Type {
			case af.ContentTypeText:
				textContent += c.Text
			case af.ContentTypeFunctionCall:
				argsBytes, _ := json.Marshal(c.Arguments)
				toolCalls = append(toolCalls, gogpt.ToolCall{
					ID:   c.CallID,
					Type: gogpt.ToolTypeFunction,
					Function: gogpt.FunctionCall{
						Name:      c.Name,
						Arguments: string(argsBytes),
					},
				})
			}
		}

		msg := gogpt.ChatCompletionMessage{
			Role:    string(m.Role),
			Content: textContent,
		}
		if len(toolCalls) > 0 {
			msg.ToolCalls = toolCalls
		}
		out = append(out, msg)
	}
	return out
}

func fromOpenAIResponse(resp gogpt.ChatCompletionResponse) *af.ChatResponse {
	messages := make([]af.Message, 0, len(resp.Choices))
	for _, choice := range resp.Choices {
		var contents []af.Content

		if choice.Message.Content != "" {
			contents = append(contents, af.Content{
				Type: af.ContentTypeText,
				Text: choice.Message.Content,
			})
		}

		for _, tc := range choice.Message.ToolCalls {
			var args map[string]any
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
			contents = append(contents, af.Content{
				Type:      af.ContentTypeFunctionCall,
				Name:      tc.Function.Name,
				CallID:    tc.ID,
				Arguments: args,
			})
		}

		if len(contents) == 0 {
			continue
		}

		msg := af.Message{
			Role:     af.Role(choice.Message.Role),
			Contents: contents,
			ID:       resp.ID,
		}
		messages = append(messages, msg)
	}

	return &af.ChatResponse{
		Messages:   messages,
		ResponseID: resp.ID,
		Usage: &af.UsageDetails{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
			TotalTokens:  resp.Usage.TotalTokens,
		},
	}
}

func toOpenAITools(tools []af.FunctionTool) []gogpt.Tool {
	out := make([]gogpt.Tool, 0, len(tools))
	for _, t := range tools {
		paramsBytes, _ := json.Marshal(t.InputSchema)
		out = append(out, gogpt.Tool{
			Type: gogpt.ToolTypeFunction,
			Function: &gogpt.FunctionDefinition{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  json.RawMessage(paramsBytes),
			},
		})
	}
	return out
}
