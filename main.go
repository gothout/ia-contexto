package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"ia-contexto/internal/chat"
	"ia-contexto/internal/config"
	"ia-contexto/internal/embed"
	"ia-contexto/internal/ingest"
	"ia-contexto/internal/llm"
	"ia-contexto/internal/loader"
	"ia-contexto/internal/store"
	"ia-contexto/internal/vector"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) < 2 {
		printHelp()
		return nil
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	switch cmd {
	case "ingest":
		return cmdIngest(ctx, cfg, args)
	case "chat":
		return cmdChat(ctx, cfg, args)
	case "list":
		return cmdList(ctx, cfg, args)
	case "show":
		return cmdShow(ctx, cfg, args)
	case "help", "-h", "--help":
		printHelp()
		return nil
	default:
		printHelp()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func printHelp() {
	fmt.Println(`ia-contexto — RAG (Qdrant) + chat persistido (SQLite) com OpenAI/Gemini

Usage:
  ia-contexto ingest <file> [--vision]
      Indexa um arquivo (.pdf .xlsx .md .txt .csv) na collection do Qdrant.
      --vision: além do texto, descreve imagens das páginas do PDF (precisa pdftoppm).

  ia-contexto chat [--id <conversation-id>] [--provider openai|gemini]
      Inicia uma conversa nova (ID gerado) ou continua uma existente.
      Trocar --provider mantém o histórico — ele é recarregado do SQLite.

  ia-contexto list
      Lista conversas existentes (id, provider, título, atualização).

  ia-contexto show <conversation-id>
      Mostra todas as mensagens de uma conversa.

Configuração: copie .env.example para .env e preencha as chaves.`)
}

func collectionName(cfg *config.Config) string {
	return "documents_" + cfg.EmbeddingProvider
}

func buildEmbedder(ctx context.Context, cfg *config.Config) (embed.Embedder, error) {
	switch cfg.EmbeddingProvider {
	case "openai":
		if cfg.OpenAIKey == "" {
			return nil, errors.New("OPENAI_API_KEY not set")
		}
		return embed.NewOpenAI(cfg.OpenAIKey, cfg.OpenAIEmbedModel), nil
	case "gemini":
		if cfg.GeminiKey == "" {
			return nil, errors.New("GEMINI_API_KEY not set")
		}
		return embed.NewGemini(ctx, cfg.GeminiKey, cfg.GeminiEmbedModel)
	}
	return nil, fmt.Errorf("unknown embedding provider %q", cfg.EmbeddingProvider)
}

func buildLLM(ctx context.Context, cfg *config.Config, provider string) (llm.LLM, error) {
	switch provider {
	case "openai":
		if cfg.OpenAIKey == "" {
			return nil, errors.New("OPENAI_API_KEY not set")
		}
		return llm.NewOpenAI(cfg.OpenAIKey, cfg.OpenAIChatModel, cfg.OpenAIVisionModel), nil
	case "gemini":
		if cfg.GeminiKey == "" {
			return nil, errors.New("GEMINI_API_KEY not set")
		}
		return llm.NewGemini(ctx, cfg.GeminiKey, cfg.GeminiChatModel, cfg.GeminiVisionModel)
	}
	return nil, fmt.Errorf("unknown chat provider %q", provider)
}

func cmdIngest(ctx context.Context, cfg *config.Config, args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ExitOnError)
	visionFlag := fs.Bool("vision", cfg.PDFVision, "describe PDF page images via vision LLM")
	_ = fs.Parse(args)
	if fs.NArg() == 0 {
		return errors.New("ingest: file path required")
	}
	path := fs.Arg(0)

	emb, err := buildEmbedder(ctx, cfg)
	if err != nil {
		return err
	}
	vec, err := vector.New(cfg.QdrantHost, cfg.QdrantPort, cfg.QdrantAPIKey)
	if err != nil {
		return err
	}
	defer vec.Close()

	opts := loader.Options{PDFVision: *visionFlag}
	if *visionFlag {
		visionLLM, err := buildLLM(ctx, cfg, cfg.ChatProvider)
		if err != nil {
			return err
		}
		describer, ok := visionLLM.(loader.VisionDescriber)
		if !ok {
			return errors.New("chat provider does not implement vision")
		}
		opts.Describer = describer
	}

	svc := &ingest.Service{
		Embedder:     emb,
		Vector:       vec,
		Collection:   collectionName(cfg),
		ChunkSize:    cfg.ChunkSize,
		ChunkOverlap: cfg.ChunkOverlap,
	}
	n, err := svc.Ingest(ctx, path, opts)
	if err != nil {
		return err
	}
	fmt.Printf("indexed %d chunks from %s into collection %q (provider=%s, dim=%d)\n",
		n, path, svc.Collection, emb.Name(), emb.Dim())
	return nil
}

func cmdChat(ctx context.Context, cfg *config.Config, args []string) error {
	fs := flag.NewFlagSet("chat", flag.ExitOnError)
	id := fs.String("id", "", "continue an existing conversation")
	providerFlag := fs.String("provider", cfg.ChatProvider, "chat provider: openai|gemini")
	_ = fs.Parse(args)
	provider := strings.ToLower(*providerFlag)

	st, err := store.Open(cfg.SQLitePath)
	if err != nil {
		return err
	}
	defer st.Close()

	emb, err := buildEmbedder(ctx, cfg)
	if err != nil {
		return err
	}
	vec, err := vector.New(cfg.QdrantHost, cfg.QdrantPort, cfg.QdrantAPIKey)
	if err != nil {
		return err
	}
	defer vec.Close()
	if err := vec.EnsureCollection(ctx, collectionName(cfg), emb.Dim()); err != nil {
		return err
	}

	svc := chat.New(st, emb, vec, collectionName(cfg), cfg.PromptPath, cfg.TopK)

	convID := *id
	if convID == "" {
		convID, err = svc.StartConversation(ctx, provider, "")
		if err != nil {
			return err
		}
		fmt.Printf("new conversation: %s\n", convID)
	} else {
		conv, err := st.GetConversation(ctx, convID)
		if err != nil {
			return fmt.Errorf("conversation %s not found", convID)
		}
		fmt.Printf("continuing conversation %s (last provider=%s, %d messages)\n",
			conv.ID, conv.Provider, countMessages(ctx, st, convID))
	}

	model, err := buildLLM(ctx, cfg, provider)
	if err != nil {
		return err
	}
	fmt.Printf("provider=%s  collection=%s  topK=%d\n", model.Name(), collectionName(cfg), cfg.TopK)
	fmt.Println("Comandos: /provider <openai|gemini>, /id, /quit. ENTER em branco sai.")

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for {
		fmt.Print("\n> ")
		if !scanner.Scan() {
			return scanner.Err()
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line == "/quit" || line == "/exit" {
			fmt.Println("conversation id:", convID)
			return nil
		}
		if strings.HasPrefix(line, "/provider") {
			parts := strings.Fields(line)
			if len(parts) != 2 {
				fmt.Println("uso: /provider openai|gemini")
				continue
			}
			next, err := buildLLM(ctx, cfg, strings.ToLower(parts[1]))
			if err != nil {
				fmt.Println("erro:", err)
				continue
			}
			model = next
			fmt.Println("provider agora:", model.Name())
			continue
		}
		if line == "/id" {
			fmt.Println(convID)
			continue
		}

		answer, err := svc.Ask(ctx, convID, model, line)
		if err != nil {
			fmt.Println("erro:", err)
			continue
		}
		fmt.Println(answer)
	}
}

func countMessages(ctx context.Context, st *store.Store, id string) int {
	msgs, _ := st.ListMessages(ctx, id)
	return len(msgs)
}

func cmdList(ctx context.Context, cfg *config.Config, _ []string) error {
	st, err := store.Open(cfg.SQLitePath)
	if err != nil {
		return err
	}
	defer st.Close()
	convs, err := st.ListConversations(ctx, 100)
	if err != nil {
		return err
	}
	if len(convs) == 0 {
		fmt.Println("(no conversations yet)")
		return nil
	}
	for _, c := range convs {
		title := c.Title
		if title == "" {
			title = "(untitled)"
		}
		fmt.Printf("%s  %-7s  %s  %s\n", c.ID, c.Provider, c.UpdatedAt.Format("2006-01-02 15:04"), title)
	}
	return nil
}

func cmdShow(ctx context.Context, cfg *config.Config, args []string) error {
	if len(args) == 0 {
		return errors.New("show: conversation id required")
	}
	st, err := store.Open(cfg.SQLitePath)
	if err != nil {
		return err
	}
	defer st.Close()
	msgs, err := st.ListMessages(ctx, args[0])
	if err != nil {
		return err
	}
	for _, m := range msgs {
		fmt.Printf("[%s/%s] %s\n%s\n\n",
			m.CreatedAt.Format("15:04"), m.Provider, strings.ToUpper(m.Role), m.Content)
	}
	return nil
}
