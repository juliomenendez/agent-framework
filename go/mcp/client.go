package mcp

import "context"

// Transport sends JSON-RPC requests and receives responses.
type Transport interface {
	Send(ctx context.Context, req JSONRPCRequest) (JSONRPCResponse, error)
	Close() error
}

// MockTransport is an in-process Transport backed by a handler function, useful for testing.
type MockTransport struct {
	handler func(req JSONRPCRequest) JSONRPCResponse
}

// NewMockTransport returns a MockTransport that delegates to the provided handler.
func NewMockTransport(handler func(req JSONRPCRequest) JSONRPCResponse) *MockTransport {
	return &MockTransport{handler: handler}
}

// Send invokes the handler synchronously and returns its response.
func (t *MockTransport) Send(_ context.Context, req JSONRPCRequest) (JSONRPCResponse, error) {
	return t.handler(req), nil
}

// Close is a no-op for MockTransport.
func (t *MockTransport) Close() error { return nil }
