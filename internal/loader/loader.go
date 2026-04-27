package loader

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

// VisionDescriber describes raw image bytes (PNG/JPEG) using a multimodal LLM.
// Used by the PDF loader to OCR/describe page images when PDF_VISION is on.
type VisionDescriber interface {
	DescribeImage(ctx context.Context, image []byte, mime string, prompt string) (string, error)
}

// Document is the result of a load. Sections become chunk seeds.
type Document struct {
	Source   string   // file path
	Title    string   // human-readable title (filename)
	Sections []string // logical pieces (page text, sheet rows, full doc)
}

// Options carries optional knobs to the loader pipeline.
type Options struct {
	PDFVision  bool
	Describer  VisionDescriber
	VisionHint string // optional prompt for the vision model (e.g. "describe in pt-BR")
}

func Load(ctx context.Context, path string, opts Options) (*Document, error) {
	ext := strings.ToLower(filepath.Ext(path))
	title := filepath.Base(path)

	switch ext {
	case ".pdf":
		return loadPDF(ctx, path, title, opts)
	case ".xlsx", ".xlsm":
		return loadExcel(path, title)
	case ".md", ".markdown", ".txt", ".log", ".csv":
		return loadPlain(path, title)
	default:
		return nil, fmt.Errorf("unsupported file type %q", ext)
	}
}
