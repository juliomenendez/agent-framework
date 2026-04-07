package openai_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/openai"
	gogpt "github.com/sashabaranov/go-openai"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientGetResponse(t *testing.T) {
	t.Run("sends messages and returns response", func(t *testing.T) {
		var capturedReq gogpt.ChatCompletionRequest

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &capturedReq)

			resp := gogpt.ChatCompletionResponse{
				ID: "chatcmpl-123",
				Choices: []gogpt.ChatCompletionChoice{
					{
						Message: gogpt.ChatCompletionMessage{
							Role:    "assistant",
							Content: "Paris is the capital of France.",
						},
						FinishReason: gogpt.FinishReasonStop,
					},
				},
				Usage: gogpt.Usage{
					PromptTokens:     10,
					CompletionTokens: 8,
					TotalTokens:      18,
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(resp)
		}))
		defer server.Close()

		client := openai.NewClient("test-key", "gpt-4o",
			openai.WithBaseURL(server.URL+"/v1"),
		)

		messages := []af.Message{
			af.NewSystemMessage("You are helpful."),
			af.NewUserMessage("What is the capital of France?"),
		}

		resp, err := client.GetResponse(context.Background(), messages)

		require.NoError(t, err)

		// Verify request was mapped correctly
		require.Len(t, capturedReq.Messages, 2)
		assert.Equal(t, "system", capturedReq.Messages[0].Role)
		assert.Equal(t, "You are helpful.", capturedReq.Messages[0].Content)
		assert.Equal(t, "user", capturedReq.Messages[1].Role)
		assert.Equal(t, "What is the capital of France?", capturedReq.Messages[1].Content)
		assert.Equal(t, "gpt-4o", capturedReq.Model)

		// Verify response was mapped correctly
		require.Len(t, resp.Messages, 1)
		assert.Equal(t, af.RoleAssistant, resp.Messages[0].Role)
		assert.Equal(t, "Paris is the capital of France.", resp.Messages[0].Text())
		assert.Equal(t, "chatcmpl-123", resp.ResponseID)
		require.NotNil(t, resp.Usage)
		assert.Equal(t, 10, resp.Usage.InputTokens)
		assert.Equal(t, 8, resp.Usage.OutputTokens)
		assert.Equal(t, 18, resp.Usage.TotalTokens)
	})

	t.Run("applies chat options", func(t *testing.T) {
		var capturedReq gogpt.ChatCompletionRequest

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &capturedReq)

			resp := gogpt.ChatCompletionResponse{
				Choices: []gogpt.ChatCompletionChoice{
					{Message: gogpt.ChatCompletionMessage{Role: "assistant", Content: "ok"}},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(resp)
		}))
		defer server.Close()

		client := openai.NewClient("test-key", "gpt-4o",
			openai.WithBaseURL(server.URL+"/v1"),
		)

		_, err := client.GetResponse(context.Background(),
			[]af.Message{af.NewUserMessage("hi")},
			af.WithTemperature(0.5),
			af.WithMaxTokens(100),
		)

		require.NoError(t, err)
		assert.InDelta(t, 0.5, capturedReq.Temperature, 0.001)
		assert.Equal(t, 100, capturedReq.MaxTokens)
	})

	t.Run("returns error on API failure", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":{"message":"server error"}}`))
		}))
		defer server.Close()

		client := openai.NewClient("test-key", "gpt-4o",
			openai.WithBaseURL(server.URL+"/v1"),
		)

		_, err := client.GetResponse(context.Background(),
			[]af.Message{af.NewUserMessage("hi")},
		)

		assert.Error(t, err)
	})

	t.Run("model option overrides default model", func(t *testing.T) {
		var capturedReq gogpt.ChatCompletionRequest

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &capturedReq)

			resp := gogpt.ChatCompletionResponse{
				Choices: []gogpt.ChatCompletionChoice{
					{Message: gogpt.ChatCompletionMessage{Role: "assistant", Content: "ok"}},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(resp)
		}))
		defer server.Close()

		client := openai.NewClient("test-key", "gpt-4o",
			openai.WithBaseURL(server.URL+"/v1"),
		)

		_, err := client.GetResponse(context.Background(),
			[]af.Message{af.NewUserMessage("hi")},
			af.WithModel("gpt-3.5-turbo"),
		)

		require.NoError(t, err)
		assert.Equal(t, "gpt-3.5-turbo", capturedReq.Model)
	})
}

func TestClientGetResponseWithTools(t *testing.T) {
	t.Run("sends tools to OpenAI and receives tool call response", func(t *testing.T) {
		var capturedReq gogpt.ChatCompletionRequest

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &capturedReq)

			resp := gogpt.ChatCompletionResponse{
				ID: "chatcmpl-tools",
				Choices: []gogpt.ChatCompletionChoice{
					{
						Message: gogpt.ChatCompletionMessage{
							Role: "assistant",
							ToolCalls: []gogpt.ToolCall{
								{
									ID:   "call-1",
									Type: gogpt.ToolTypeFunction,
									Function: gogpt.FunctionCall{
										Name:      "get_weather",
										Arguments: `{"location":"Seattle"}`,
									},
								},
							},
						},
						FinishReason: gogpt.FinishReasonToolCalls,
					},
				},
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(resp)
		}))
		defer server.Close()

		client := openai.NewClient("test-key", "gpt-4o",
			openai.WithBaseURL(server.URL+"/v1"),
		)

		tools := []af.FunctionTool{
			{
				Name:        "get_weather",
				Description: "Get current weather",
				InputSchema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"location": map[string]any{"type": "string"},
					},
					"required": []string{"location"},
				},
			},
		}

		resp, err := client.GetResponse(context.Background(),
			[]af.Message{af.NewUserMessage("weather?")},
			af.WithToolDefs(tools...),
		)
		require.NoError(t, err)

		require.Len(t, capturedReq.Tools, 1)
		assert.Equal(t, "get_weather", capturedReq.Tools[0].Function.Name)
		assert.Equal(t, "Get current weather", capturedReq.Tools[0].Function.Description)

		require.Len(t, resp.Messages, 1)
		msg := resp.Messages[0]
		assert.Equal(t, af.RoleAssistant, msg.Role)

		var foundToolCall bool
		for _, c := range msg.Contents {
			if c.Type == af.ContentTypeFunctionCall {
				foundToolCall = true
				assert.Equal(t, "get_weather", c.Name)
				assert.Equal(t, "call-1", c.CallID)
				assert.Equal(t, map[string]any{"location": "Seattle"}, c.Arguments)
			}
		}
		assert.True(t, foundToolCall, "expected a function_call content")
	})
}

func TestClientGetStreamingResponse(t *testing.T) {
	t.Run("streams updates and returns final response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			flusher := w.(http.Flusher)

			chunks := []string{
				`{"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[{"delta":{"role":"assistant","content":""},"index":0}]}`,
				`{"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[{"delta":{"content":"Hello"},"index":0}]}`,
				`{"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[{"delta":{"content":" world"},"index":0}]}`,
				`{"id":"chatcmpl-1","object":"chat.completion.chunk","choices":[{"delta":{},"index":0,"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":2,"total_tokens":7}}`,
			}
			for _, chunk := range chunks {
				fmt.Fprintf(w, "data: %s\n\n", chunk)
				flusher.Flush()
			}
			fmt.Fprintf(w, "data: [DONE]\n\n")
			flusher.Flush()
		}))
		defer server.Close()

		client := openai.NewClient("test-key", "gpt-4o",
			openai.WithBaseURL(server.URL+"/v1"),
		)

		stream, err := client.GetStreamingResponse(context.Background(),
			[]af.Message{af.NewUserMessage("hi")},
		)
		require.NoError(t, err)
		defer stream.Close()

		var texts []string
		for stream.Next() {
			u := stream.Update()
			for _, c := range u.Contents {
				if c.Text != "" {
					texts = append(texts, c.Text)
				}
			}
		}
		require.NoError(t, stream.Err())

		assert.Equal(t, []string{"Hello", " world"}, texts)

		final := stream.Response()
		require.Len(t, final.Messages, 1)
		assert.Equal(t, "Hello world", final.Messages[0].Text())
		assert.Equal(t, "chatcmpl-1", final.ResponseID)
	})

	t.Run("streaming returns error on API failure", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":{"message":"server error"}}`))
		}))
		defer server.Close()

		client := openai.NewClient("test-key", "gpt-4o",
			openai.WithBaseURL(server.URL+"/v1"),
		)

		_, err := client.GetStreamingResponse(context.Background(),
			[]af.Message{af.NewUserMessage("hi")},
		)
		assert.Error(t, err)
	})
}
