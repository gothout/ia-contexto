package chat

import (
	"context"
	"fmt"
	"os"
	"strings"

	"ia-contexto/internal/embed"
	"ia-contexto/internal/llm"
	"ia-contexto/internal/store"
	"ia-contexto/internal/vector"
)

const defaultSystemPrompt = `You are a helpful assistant. Answer using the provided context when relevant. Reply in the same language as the user.`

type Service struct {
	Store      *store.Store
	Embedder   embed.Embedder
	Vector     *vector.Client
	Collection string
	TopK       int
	PromptPath string
}

func New(s *store.Store, e embed.Embedder, v *vector.Client, collection, promptPath string, topK int) *Service {
	return &Service{Store: s, Embedder: e, Vector: v, Collection: collection, PromptPath: promptPath, TopK: topK}
}

func (s *Service) loadSystemPrompt() string {
	if s.PromptPath == "" {
		return defaultSystemPrompt
	}
	b, err := os.ReadFile(s.PromptPath)
	if err != nil || len(strings.TrimSpace(string(b))) == 0 {
		return defaultSystemPrompt
	}
	return string(b)
}

// StartConversation creates a fresh conversation row; returns its ID.
func (s *Service) StartConversation(ctx context.Context, provider, title string) (string, error) {
	c, err := s.Store.CreateConversation(ctx, title, provider)
	if err != nil {
		return "", err
	}
	return c.ID, nil
}

// Ask runs one user turn against `model`, persists both messages, and returns the answer.
// History is reloaded from SQLite each turn so a provider switch picks up where the other left off.
func (s *Service) Ask(ctx context.Context, convID string, model llm.LLM, userInput string) (string, error) {
	conv, err := s.Store.GetConversation(ctx, convID)
	if err != nil {
		return "", fmt.Errorf("conversation %s not found: %w", convID, err)
	}

	// Update the conversation provider so listings stay accurate.
	if conv.Provider != model.Name() {
		_ = s.Store.UpdateConversationProvider(ctx, convID, model.Name())
	}

	// 1) retrieve docs relevant to this turn
	context, sources, err := s.retrieve(ctx, userInput)
	if err != nil {
		return "", err
	}

	// 2) build chat input: system + history + augmented user turn
	history, err := s.Store.ListMessages(ctx, convID)
	if err != nil {
		return "", err
	}
	messages := []llm.Message{{Role: llm.RoleSystem, Content: s.loadSystemPrompt()}}
	for _, m := range history {
		messages = append(messages, llm.Message{Role: llm.Role(m.Role), Content: m.Content})
	}
	augmented := userInput
	if context != "" {
		augmented = fmt.Sprintf("Context:\n%s\n\n---\n\nQuestion: %s", context, userInput)
	}
	messages = append(messages, llm.Message{Role: llm.RoleUser, Content: augmented})

	// 3) call provider
	answer, err := model.Chat(ctx, messages)
	if err != nil {
		return "", err
	}

	// 4) persist (store the *raw* user input — keeps history portable across providers)
	if err := s.Store.AddMessage(ctx, convID, string(llm.RoleUser), userInput, model.Name()); err != nil {
		return "", err
	}
	if err := s.Store.AddMessage(ctx, convID, string(llm.RoleAssistant), answer, model.Name()); err != nil {
		return "", err
	}

	if len(sources) > 0 {
		answer = fmt.Sprintf("%s\n\n[sources: %s]", answer, strings.Join(sources, ", "))
	}
	return answer, nil
}

func (s *Service) retrieve(ctx context.Context, query string) (string, []string, error) {
	if s.Vector == nil {
		return "", nil, nil
	}
	vec, err := s.Embedder.Embed(ctx, []string{query})
	if err != nil {
		return "", nil, err
	}
	if len(vec) == 0 {
		return "", nil, nil
	}
	hits, err := s.Vector.Search(ctx, s.Collection, vec[0], s.TopK)
	if err != nil {
		return "", nil, err
	}
	if len(hits) == 0 {
		return "", nil, nil
	}
	var b strings.Builder
	seen := map[string]bool{}
	var sources []string
	for i, h := range hits {
		title, _ := h.Payload["title"].(string)
		text, _ := h.Payload["text"].(string)
		tag, _ := h.Payload["tag"].(string)
		if title != "" && !seen[title] {
			sources = append(sources, title)
			seen[title] = true
		}
		fmt.Fprintf(&b, "[%d] %s%s\n%s\n\n", i+1, title, formatTag(tag), text)
	}
	return strings.TrimSpace(b.String()), sources, nil
}

func formatTag(t string) string {
	if t == "" {
		return ""
	}
	return " (" + t + ")"
}
