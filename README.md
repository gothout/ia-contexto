# ia-contexto

CLI de RAG em Go com **Qdrant** (vetor), **SQLite** (histórico de conversa) e
suporte intercambiável a **OpenAI** e **Gemini**. Você ingere documentos
(`.pdf`, `.xlsx`, `.md`, `.txt`, `.csv`), eles viram embeddings no Qdrant, e o
chat usa esses trechos como contexto. O system prompt principal vive em
`prompt.md` — recarregado a cada turno, então dá pra iterar sem reiniciar.

## Por que existe

Projeto de aprendizado para entender, lado a lado, as peças de um agente RAG:
loaders, chunking, embeddings, busca vetorial, persistência de conversa e
roteamento entre provedores de LLM. Cada peça é um pacote pequeno em
`internal/`, fácil de ler e adaptar.

## Decisões de design

1. **Embedding desacoplado do chat.** O provedor de embedding é fixo
   (`EMBEDDING_PROVIDER` no `.env`), mas o chat troca em runtime
   (`--provider openai|gemini` ou `/provider` durante a sessão). A coleção do
   Qdrant não muda quando você troca o LLM, então o RAG continua funcionando.
2. **Histórico recarregado do SQLite a cada turno.** Trocar de provider no meio
   da conversa preserva o transcript inteiro, porque ele é relido antes de cada
   chamada (`internal/chat/chat.go`).
3. **Coleção por provider de embedding** (`documents_<provider>`). Como
   dimensões diferem (OpenAI 1536, Gemini 768), separar evita conflito.
4. **PDF com imagens via `--vision`.** Renderiza páginas com `pdftoppm` e pede
   ao modelo multimodal pra descrever. Opcional porque é caro/lento.
5. **System prompt em arquivo** (`prompt.md`). Recarregado por turno — edite e
   a próxima resposta já reflete.

## Estrutura

```
main.go                      CLI: ingest | chat | list | show
prompt.md                    System prompt principal (editável em runtime)
.env.example                 Modelo de configuração
internal/
  config/                    Carrega .env + defaults
  store/                     SQLite (conversations + messages, UUID)
  loader/                    PDF (texto + visão opcional), Excel, MD/TXT/CSV
  chunker/                   Splitter por runes com overlap e sentence boundary
  embed/                     Interface + OpenAI + Gemini
  llm/                       Interface + OpenAI + Gemini (chat e visão)
  vector/                    Wrapper Qdrant (EnsureCollection / Upsert / Search)
  ingest/                    Orquestra load → chunk → embed → upsert
  chat/                      RAG: retrieve → contexto → chat → persiste
```

## Pré-requisitos

- Go 1.25+
- Qdrant (local via Docker **ou** Qdrant Cloud)
- `pdftoppm` (poppler-utils) — somente se for usar `--vision`
- Chave de API: OpenAI **e/ou** Gemini (depende do que configurar)

## Setup

```bash
# 1. Qdrant local (ou use Qdrant Cloud — basta apontar QDRANT_HOST/PORT/API_KEY)
docker run -p 6333:6333 -p 6334:6334 qdrant/qdrant

# 2. configurar
cp .env.example .env
# editar OPENAI_API_KEY / GEMINI_API_KEY / QDRANT_*

# 3. build (opcional — go run também funciona)
go build -o ia-contexto .
```

## Uso

```bash
# Indexar documentos
go run . ingest ./manual.pdf
go run . ingest ./planilha.xlsx
go run . ingest ./catalogo.pdf --vision     # descreve páginas com imagens

# Iniciar chat (gera ID novo)
go run . chat                                # usa CHAT_PROVIDER do .env
go run . chat --provider gemini

# Listar e retomar
go run . list                                # mostra IDs
go run . chat --id <uuid>                    # continua qualquer um
go run . show <uuid>                         # dump do histórico

# Comandos dentro do chat:
#   /provider openai|gemini    troca de motor mantendo o contexto
#   /id                        mostra o ID da conversa atual
#   /quit                      sai (imprime ID pra retomar depois)
```

## Configuração (.env)

Veja `.env.example` para a lista completa. Em destaque:

| Variável               | Default                     | Descrição                                |
| ---------------------- | --------------------------- | ---------------------------------------- |
| `EMBEDDING_PROVIDER`   | `openai`                    | provedor fixo de embedding (openai/gemini) |
| `CHAT_PROVIDER`        | `openai`                    | provedor padrão do chat (override via `--provider`) |
| `PROMPT_PATH`          | `./prompt.md`               | caminho do system prompt                 |
| `SQLITE_PATH`          | `./data/conversations.db`   | banco de conversas                        |
| `TOP_K`                | `5`                         | trechos do RAG injetados por turno        |
| `CHUNK_SIZE`           | `1000`                      | runes por chunk                           |
| `CHUNK_OVERLAP`        | `200`                       | overlap entre chunks adjacentes           |
| `PDF_VISION`           | `false`                     | habilita visão padrão na ingestão de PDF  |

## Fluxo do RAG (resumo)

1. **Ingest** — `loader` lê o arquivo → `chunker` quebra em pedaços com
   overlap → `embed` vetoriza em batch → `vector` faz upsert no Qdrant
   (`documents_<provider>`), com payload `{title, source, tag, text}`.
2. **Chat** — a cada turno: `embed` da pergunta → top-K no Qdrant → monta um
   bloco `Context:` → carrega histórico do SQLite → chama o LLM com
   `system + history + (context+question)` → grava user+assistant no SQLite.

## Limitações conhecidas

- Sem streaming de tokens (resposta vem completa).
- Sem reranking — busca por similaridade pura.
- Loader de `.docx` ainda não foi implementado (sugestão: usar
  `github.com/nguyenthenguyen/docx` ou converter para `.md` antes).
- Sem function-calling / MCP — adicionar isso requer estender `llm.LLM` para
  retornar tool-calls e fazer um loop no `chat.Service`.

## Licença

MIT — uso livre, sem garantia.
