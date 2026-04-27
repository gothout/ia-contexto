package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	OpenAIKey    string
	GeminiKey    string
	QdrantHost   string
	QdrantPort   int
	QdrantAPIKey string

	SQLitePath string
	PromptPath string

	ChatProvider      string
	EmbeddingProvider string

	OpenAIChatModel   string
	OpenAIEmbedModel  string
	OpenAIVisionModel string

	GeminiChatModel   string
	GeminiEmbedModel  string
	GeminiVisionModel string

	TopK         int
	ChunkSize    int
	ChunkOverlap int

	PDFVision bool
}

func Load() (*Config, error) {
	loadDotenv(".env")

	c := &Config{
		OpenAIKey:    os.Getenv("OPENAI_API_KEY"),
		GeminiKey:    os.Getenv("GEMINI_API_KEY"),
		QdrantHost:   getenv("QDRANT_HOST", "localhost"),
		QdrantAPIKey: os.Getenv("QDRANT_API_KEY"),
		SQLitePath:   getenv("SQLITE_PATH", "./data/conversations.db"),
		PromptPath:   getenv("PROMPT_PATH", "./prompt.md"),

		ChatProvider:      strings.ToLower(getenv("CHAT_PROVIDER", "openai")),
		EmbeddingProvider: strings.ToLower(getenv("EMBEDDING_PROVIDER", "openai")),

		OpenAIChatModel:   getenv("OPENAI_CHAT_MODEL", "gpt-4o-mini"),
		OpenAIEmbedModel:  getenv("OPENAI_EMBED_MODEL", "text-embedding-3-small"),
		OpenAIVisionModel: getenv("OPENAI_VISION_MODEL", "gpt-4o-mini"),

		GeminiChatModel:   getenv("GEMINI_CHAT_MODEL", "gemini-2.0-flash"),
		GeminiEmbedModel:  getenv("GEMINI_EMBED_MODEL", "text-embedding-004"),
		GeminiVisionModel: getenv("GEMINI_VISION_MODEL", "gemini-2.0-flash"),
	}

	c.QdrantPort = getenvInt("QDRANT_PORT", 6334)
	c.TopK = getenvInt("TOP_K", 5)
	c.ChunkSize = getenvInt("CHUNK_SIZE", 1000)
	c.ChunkOverlap = getenvInt("CHUNK_OVERLAP", 200)
	c.PDFVision = strings.EqualFold(getenv("PDF_VISION", "false"), "true")

	if c.ChatProvider != "openai" && c.ChatProvider != "gemini" {
		return nil, fmt.Errorf("CHAT_PROVIDER must be openai or gemini, got %q", c.ChatProvider)
	}
	if c.EmbeddingProvider != "openai" && c.EmbeddingProvider != "gemini" {
		return nil, fmt.Errorf("EMBEDDING_PROVIDER must be openai or gemini, got %q", c.EmbeddingProvider)
	}
	return c, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return i
}

func loadDotenv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.Trim(strings.TrimSpace(line[eq+1:]), `"'`)
		if _, ok := os.LookupEnv(k); !ok {
			os.Setenv(k, v)
		}
	}
}
