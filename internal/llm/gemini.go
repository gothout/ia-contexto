package llm

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/genai"
)

type Gemini struct {
	client      *genai.Client
	chatModel   string
	visionModel string
}

func NewGemini(ctx context.Context, apiKey, chatModel, visionModel string) (*Gemini, error) {
	c, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, err
	}
	return &Gemini{client: c, chatModel: chatModel, visionModel: visionModel}, nil
}

func (g *Gemini) Name() string { return "gemini" }

func (g *Gemini) Chat(ctx context.Context, msgs []Message) (string, error) {
	// Gemini has no native "system" role — we fold system prompts into the first user turn.
	var sysParts []string
	contents := make([]*genai.Content, 0, len(msgs))
	for _, m := range msgs {
		switch m.Role {
		case RoleSystem:
			sysParts = append(sysParts, m.Content)
		case RoleUser:
			text := m.Content
			if len(sysParts) > 0 {
				text = strings.Join(sysParts, "\n\n") + "\n\n---\n\n" + text
				sysParts = nil
			}
			contents = append(contents, genai.NewContentFromText(text, genai.RoleUser))
		case RoleAssistant:
			contents = append(contents, genai.NewContentFromText(m.Content, genai.RoleModel))
		}
	}
	if len(contents) == 0 && len(sysParts) > 0 {
		contents = append(contents, genai.NewContentFromText(strings.Join(sysParts, "\n\n"), genai.RoleUser))
	}

	resp, err := g.client.Models.GenerateContent(ctx, g.chatModel, contents, nil)
	if err != nil {
		return "", fmt.Errorf("gemini chat: %w", err)
	}
	return resp.Text(), nil
}

func (g *Gemini) DescribeImage(ctx context.Context, img []byte, mime string, prompt string) (string, error) {
	parts := []*genai.Part{
		genai.NewPartFromText(prompt),
		genai.NewPartFromBytes(img, mime),
	}
	contents := []*genai.Content{genai.NewContentFromParts(parts, genai.RoleUser)}
	resp, err := g.client.Models.GenerateContent(ctx, g.visionModel, contents, nil)
	if err != nil {
		return "", fmt.Errorf("gemini vision: %w", err)
	}
	return resp.Text(), nil
}
