package llm

import "context"

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

type Message struct {
	Role    Role
	Content string
}

// LLM is the provider-agnostic chat interface used by the chat service.
// All providers also expose DescribeImage via the Vision interface.
type LLM interface {
	Chat(ctx context.Context, messages []Message) (string, error)
	Name() string
}

type Vision interface {
	DescribeImage(ctx context.Context, image []byte, mime string, prompt string) (string, error)
}
