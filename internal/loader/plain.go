package loader

import (
	"os"
)

func loadPlain(path, title string) (*Document, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &Document{
		Source:   path,
		Title:    title,
		Sections: []string{string(b)},
	}, nil
}
