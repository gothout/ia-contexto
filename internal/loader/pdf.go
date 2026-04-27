package loader

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ledongthuc/pdf"
)

func loadPDF(ctx context.Context, path, title string, opts Options) (*Document, error) {
	pages, err := extractPDFText(path)
	if err != nil {
		return nil, fmt.Errorf("pdf text: %w", err)
	}

	if opts.PDFVision && opts.Describer != nil {
		descs, err := describePDFPages(ctx, path, opts.Describer, opts.VisionHint)
		if err == nil {
			for i, d := range descs {
				if i >= len(pages) {
					pages = append(pages, "")
				}
				if strings.TrimSpace(d) != "" {
					pages[i] += "\n\n[image description]\n" + d
				}
			}
		} else {
			fmt.Fprintf(os.Stderr, "pdf vision skipped: %v\n", err)
		}
	}

	sections := make([]string, 0, len(pages))
	for i, p := range pages {
		if strings.TrimSpace(p) == "" {
			continue
		}
		sections = append(sections, fmt.Sprintf("# Page %d\n%s", i+1, p))
	}
	return &Document{Source: path, Title: title, Sections: sections}, nil
}

func extractPDFText(path string) ([]string, error) {
	f, r, err := pdf.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	n := r.NumPage()
	pages := make([]string, n)
	fonts := make(map[string]*pdf.Font)
	for i := 1; i <= n; i++ {
		p := r.Page(i)
		if p.V.IsNull() {
			continue
		}
		for _, name := range p.Fonts() {
			if _, ok := fonts[name]; !ok {
				fnt := p.Font(name)
				fonts[name] = &fnt
			}
		}
		txt, err := p.GetPlainText(fonts)
		if err != nil {
			continue
		}
		pages[i-1] = txt
	}
	return pages, nil
}

// describePDFPages renders each page to PNG via `pdftoppm` and asks the vision model to describe it.
func describePDFPages(ctx context.Context, pdfPath string, d VisionDescriber, hint string) ([]string, error) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return nil, fmt.Errorf("pdftoppm not in PATH (install poppler-utils): %w", err)
	}
	tmp, err := os.MkdirTemp("", "ia-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	prefix := filepath.Join(tmp, "page")
	cmd := exec.CommandContext(ctx, "pdftoppm", "-r", "120", "-png", pdfPath, prefix)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdftoppm: %w: %s", err, string(out))
	}
	entries, err := filepath.Glob(prefix + "-*.png")
	if err != nil {
		return nil, err
	}
	sort.Strings(entries)

	if hint == "" {
		hint = "Describe what is shown on this PDF page (charts, diagrams, photos, OCR any visible text). Be concise but complete."
	}

	out := make([]string, len(entries))
	for i, p := range entries {
		img, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		desc, err := d.DescribeImage(ctx, img, "image/png", hint)
		if err != nil {
			out[i] = ""
			continue
		}
		out[i] = desc
	}
	return out, nil
}
