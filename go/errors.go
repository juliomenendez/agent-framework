package agentframework

import "errors"

var (
	// ErrEmptyMessages is returned when an agent is called with no messages.
	ErrEmptyMessages = errors.New("agentframework: messages must not be empty")

	// ErrNilClient is returned when an agent is created with a nil ChatClient.
	ErrNilClient = errors.New("agentframework: chat client must not be nil")

	// ErrStreamingNotSupported is returned when RunStreaming is called but the
	// underlying ChatClient does not implement StreamingChatClient.
	ErrStreamingNotSupported = errors.New("agentframework: streaming not supported by chat client")

	// ErrMaxToolRounds is returned when the tool invocation loop exceeds the maximum number of rounds.
	ErrMaxToolRounds = errors.New("agentframework: maximum tool invocation rounds exceeded")
)
