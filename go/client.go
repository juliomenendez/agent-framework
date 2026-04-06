package agentframework

import "context"

// ChatClient sends messages to a language model and returns a response.
type ChatClient interface {
	GetResponse(ctx context.Context, messages []Message, opts ...ChatOption) (*ChatResponse, error)
}

// StreamingChatClient extends ChatClient with streaming support.
type StreamingChatClient interface {
	ChatClient
	GetStreamingResponse(ctx context.Context, messages []Message, opts ...ChatOption) (*Stream[ChatResponseUpdate, ChatResponse], error)
}
