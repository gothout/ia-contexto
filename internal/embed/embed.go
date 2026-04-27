package embed

import "context"

// Embedder converts text into vectors. Each provider exposes a fixed dim.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Dim() int
	Name() string // "openai" | "gemini"
}
