package ingest

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"ia-contexto/internal/chunker"
	"ia-contexto/internal/embed"
	"ia-contexto/internal/loader"
	"ia-contexto/internal/vector"
)

type Service struct {
	Embedder     embed.Embedder
	Vector       *vector.Client
	Collection   string
	ChunkSize    int
	ChunkOverlap int
}

func (s *Service) Ingest(ctx context.Context, path string, opts loader.Options) (int, error) {
	doc, err := loader.Load(ctx, path, opts)
	if err != nil {
		return 0, err
	}
	if err := s.Vector.EnsureCollection(ctx, s.Collection, s.Embedder.Dim()); err != nil {
		return 0, fmt.Errorf("ensure collection: %w", err)
	}

	type pendingChunk struct {
		text string
		tag  string
	}
	var pending []pendingChunk
	for i, sec := range doc.Sections {
		for _, c := range chunker.Split(sec, s.ChunkSize, s.ChunkOverlap) {
			pending = append(pending, pendingChunk{text: c, tag: fmt.Sprintf("section %d", i+1)})
		}
	}
	if len(pending) == 0 {
		return 0, nil
	}

	const batchSize = 64
	total := 0
	for start := 0; start < len(pending); start += batchSize {
		end := min(start+batchSize, len(pending))
		batch := pending[start:end]
		texts := make([]string, len(batch))
		for i, c := range batch {
			texts[i] = c.text
		}
		vecs, err := s.Embedder.Embed(ctx, texts)
		if err != nil {
			return total, err
		}
		points := make([]vector.Point, len(batch))
		for i, c := range batch {
			points[i] = vector.Point{
				ID:     uuid.NewString(),
				Vector: vecs[i],
				Payload: map[string]any{
					"title":  doc.Title,
					"source": doc.Source,
					"tag":    c.tag,
					"text":   c.text,
				},
			}
		}
		if err := s.Vector.Upsert(ctx, s.Collection, points); err != nil {
			return total, err
		}
		total += len(points)
	}
	return total, nil
}
