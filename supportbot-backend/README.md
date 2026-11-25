# Support Bot Platform — Backend

Go backend for the multi-tenant Support Bot Platform. The Next.js frontend is maintained in a separate project/repository.

## Scope

This repository currently provides the backend scaffold, infrastructure, and the Ollama chat and embedding provider. Chat orchestration, document ingestion, retrieval, authentication, and HTTP endpoints are not implemented yet.

## Prerequisites

- Go 1.20 or newer
- Docker and Docker Compose
- Optional: `curl` for manual model tests

## Environment variables

Copy `.env.example` to `.env`. The main LLM variables are:

| Variable | Example | Purpose |
| --- | --- | --- |
| `LLM_PROVIDER` | `ollama` | Provider implementation to initialize |
| `OLLAMA_URL` | `http://ollama:11434` | Ollama URL inside Docker; use `http://localhost:11434` for the Go process on the host |
| `CHAT_MODEL` | `qwen3:1.7b` | Chat/generation model |
| `EMBED_MODEL` | `nomic-embed-text` | Embedding model |
| `EMBEDDING_DIMENSIONS` | `768` | Expected embedding dimensions |
| `OLLAMA_TIMEOUT` | `60s` | Ollama HTTP request timeout |

No models are downloaded during application startup.

## Docker infrastructure

Run Compose from the repository root:

```powershell
docker compose up -d
docker compose ps
```

The Ollama service is available to containers on `http://ollama:11434`. Ollama is also bound only to `127.0.0.1:11434` on the host. PostgreSQL and Redis are internal to the Compose network and use persistent volumes.

Pull the configured models once after the Ollama container is running:

```powershell
docker compose exec ollama ollama pull qwen3:1.7b
docker compose exec ollama ollama pull nomic-embed-text
```

Models are stored in the `ollama_data` volume and are not redownloaded every time the container starts.

## Test Ollama manually

List downloaded models:

```powershell
docker compose exec ollama ollama list
```

Test chat:

```powershell
docker compose exec ollama ollama run qwen3:1.7b "Reply with exactly: Ollama chat is ready"
```

Test embeddings through the API:

```powershell
curl.exe -X POST http://127.0.0.1:11434/api/embed -H "Content-Type: application/json" -d "{\"model\":\"nomic-embed-text\",\"input\":\"Support bot embedding test\"}"
```

The embedding response should contain a numeric `embeddings` array with 768 values.

## Run Go processes

From `supportbot-backend`:

```powershell
Copy-Item .env.example .env
go mod download
make run-api
make run-worker
```

The example `.env` uses Docker DNS names, so change `OLLAMA_URL=http://ollama:11434` to `http://localhost:11434` when running Go directly on the host. The API and worker initialization performs an Ollama reachability and model-readiness check before startup.

Alternatively, set variables explicitly:

```powershell
$env:LLM_PROVIDER="ollama"
$env:OLLAMA_URL="http://localhost:11434"
$env:CHAT_MODEL="qwen3:1.7b"
$env:EMBED_MODEL="nomic-embed-text"
$env:EMBEDDING_DIMENSIONS="768"
$env:OLLAMA_TIMEOUT="60s"
go run ./cmd/api
```

## Test

```powershell
cd supportbot-backend
gofmt -w ./cmd ./internal
go test ./...
go vet ./...
```

Unit tests use mocked HTTP servers and do not require Ollama.

## Troubleshooting

- **A configured model is missing:** pull it with `docker compose exec ollama ollama pull <model>`. Startup logs identify the exact chat or embedding model.
- **Cannot connect to Ollama:** verify `docker compose ps`, then `docker compose logs ollama`. Inside Compose use `http://ollama:11434`; on the host use `http://localhost:11434`.
- **Port 11434 is unavailable:** another local process may own the port. Ollama container access remains available on the Docker network.
- **Invalid startup configuration:** set `LLM_PROVIDER`, `OLLAMA_URL`, `CHAT_MODEL`, `EMBED_MODEL`, and `EMBEDDING_DIMENSIONS` in the environment.

## PostgreSQL and pgvector

The Compose stack provides PostgreSQL 16 with pgvector under the `db` service. API and worker processes connect using `DATABASE_URL`.

```dotenv
POSTGRES_DB=supportbot
POSTGRES_USER=supportbot
POSTGRES_PASSWORD=change-me
DATABASE_URL=postgres://supportbot:change-me@db:5432/supportbot?sslmode=disable
DB_MAX_CONNS=10
DB_MIN_CONNS=0
```

PostgreSQL data is stored in the `postgres_data` Docker volume. The database port is not published publicly.

Start infrastructure:

```powershell
cd ..
docker compose up -d db redis ollama
docker compose ps
cd supportbot-backend
```

Connect to PostgreSQL inside Docker:

```powershell
docker compose exec db psql -U supportbot -d supportbot
```

## Migrations

The versioned migrations are in `db/migrations`. Migrations are run explicitly and are not run by API or worker replicas.

Run migrations:

```powershell
make db-up
```

Roll back one migration:

```powershell
make db-down
```

Equivalent Docker Compose commands:

```powershell
docker compose --profile tools run --rm migrate
docker compose --profile tools run --rm migrate -path /migrations -database "postgres://supportbot:change-me@db:5432/supportbot?sslmode=disable" down 1
```

Set `POSTGRES_*` environment variables before running migrations when changing the database credentials.

## SQLC

SQLC 2 configuration is in `sqlc.yaml`. Schema and query inputs are under `db/migrations` and `db/queries`; generated pgx/v5 code is written to `internal/store/db`.

Install SQLC from https://docs.sqlc.dev/en/latest/overview/install.html or generate it through Docker:

```powershell
docker run --rm -v "${PWD}:/src" -w /src sqlc/sqlc:1.30.0 generate
```

With SQLC installed on the host:

```powershell
sqlc generate
make sqlc
```

Do not modify files under `internal/store/db` manually.

## Database testing

Unit tests cover pool configuration and do not require PostgreSQL:

```powershell
go test ./...
```

Integration tests are opt-in and use `TEST_DATABASE_URL`. Create a disposable database with pgvector, run migrations, then execute:

```powershell
$env:TEST_DATABASE_URL="postgres://supportbot:change-me@localhost:5432/supportbot_test?sslmode=disable"
go test ./internal/store -run TestDatabaseIntegration -v
```

The integration test verifies tenant/bot relationships, bot-scoped vector search, conversation uniqueness, API key hash uniqueness, and document/chunk cascade deletion.

## Semantic retrieval

The retrieval service generates a 768-dimensional query embedding with the configured embedding provider, verifies the bot exists, loads its `bot_configs.similarity_threshold`, and searches ready document chunks only.

The SQLC query always filters by `bot_id`, joins the chunk's document, and excludes documents whose status is not `ready`. It orders by pgvector cosine distance ascending and returns at most 4 chunks by default.

Cosine distance is converted to cosine similarity with:

```text
cosine_similarity = 1 - cosine_distance
```

Retrieval passes when at least one result exists and the highest cosine similarity meets the bot-specific threshold. If no chunks exist or the best similarity is below the threshold, the result is marked out of scope. The final fallback response is intentionally not generated in this layer.

Run retrieval unit tests:

```powershell
go test ./internal/retrieval -v
```

Run PostgreSQL/pgvector retrieval integration tests:

```powershell
docker compose up -d db
docker compose --profile tools run --rm migrate
$env:TEST_DATABASE_URL="postgres://supportbot:change-me@localhost:5432/supportbot?sslmode=disable"
go test ./internal/retrieval -run TestRetrievalPostgreSQLIntegration -v
```

## Chat orchestration

The chat service in `internal/chat` is independent of Gin and HTTP requests. It performs deterministic intent classification, retrieval gating, prompt construction, Qwen3 generation, output validation, and PostgreSQL conversation persistence.

- `greeting`: returns the bot's configured greeting without embedding or chat calls.
- `smalltalk`: returns a short friendly response without retrieval or chat calls.
- `question`: retrieves ready bot-owned chunks, applies the bot threshold, and calls Qwen3 only if the threshold passes.
- Retrieval fallback and `<<OUT_OF_SCOPE>>` model output both return the exact configured fallback and no sources.

Prompts delimit retrieved documents, history, and the current user message as untrusted data. History is loaded from PostgreSQL for the current bot and session, limited to the last 8 messages. Generated answers persist the user and assistant messages, reply type, top similarity, source metadata, and bot config version.

Run chat unit tests:

```powershell
go test ./internal/chat -v
```

## Semantic query cache

`internal/chat/cache.go` wraps the chat pipeline. For each question it embeds the text, finds the closest cached question for the same bot by cosine similarity, and returns the cached answer when the similarity is at least `SEMANTIC_CACHE_THRESHOLD`; otherwise it runs the normal pipeline and caches the new `answer`. Cache hits are returned with `type: "cached"` and are saved to the conversation like any other reply.

| Variable | Default | Meaning |
| --- | --- | --- |
| `SEMANTIC_CACHE_ENABLED` | `true` | Set `false` to bypass the cache entirely. |
| `SEMANTIC_CACHE_THRESHOLD` | `0.80` | Minimum cosine similarity, greater than 0 and at most 1. Raise it if wrong answers are reused; lower it for more hits. |
| `SEMANTIC_CACHE_TTL` | `24h` | Maximum age of a served entry. `0` disables expiry. |

A cached answer is never used when:

- the message is a greeting or small talk (handled without retrieval anyway);
- the message is a contextual follow-up and its history cannot be loaded; otherwise the follow-up is embedded together with the prior user question so only contextually similar cached answers can match;
- the bot's configuration changed since the answer was cached (entries are tagged with `bot_configs.version`);
- the bot's documents changed (entries are purged when ingestion completes or a document is deleted).

Only `answer` replies are cached, never fallbacks or errors. Lookup is an exact scan limited to one bot, so results are never approximate or cross-tenant. Embedding, lookup or write failures are logged and the request falls back to the normal pipeline.

## Public chat API

Start PostgreSQL, Redis, Ollama, and the Go API:

```powershell
docker compose up -d db redis ollama
cd supportbot-backend
Copy-Item .env.example .env
make run-api
```

The public endpoint is:

```text
POST /v1/bots/{bot_id}/chat
```

Send the API key in `X-API-Key` and JSON in the body:

```powershell
curl.exe -X POST "http://localhost:8080/v1/bots/YOUR_BOT_ID/chat" `
  -H "Content-Type: application/json" `
  -H "X-API-Key: YOUR_API_KEY" `
  -d '{\"session_id\":\"demo_session\",\"message\":\"What services do you offer?\"}'
```

Example success response:

```json
{
  "reply": "We provide customer support consulting.",
  "type": "answer",
  "sources": [
    {"document": "services.pdf", "page": 2}
  ],
  "session_id": "demo_session"
}
```

Greeting, fallback, and smalltalk responses use an empty `sources` array. API keys must belong to the bot in the URL and must not be revoked. Browser origins must exactly match an entry in the API key's `allowed_origins`; requests without an `Origin` header are allowed for server-to-server clients.

Public chat request limits default to 30 requests per minute per API key. `X-RateLimit-Remaining` and `Retry-After` are included for rate-limit decisions. Redis failures fail closed with HTTP 503.

Error envelope:

```json
{
  "error": {
    "code": "invalid_request",
    "message": "The request is invalid."
  }
}
```

Supported public error codes include `invalid_request`, `unauthorized`, `origin_not_allowed`, `bot_not_found`, `bot_not_ready`, `file_too_large`, `rate_limited`, `llm_unavailable`, and `service_unavailable`.

### Streaming chat

```text
POST /v1/bots/{bot_id}/chat/stream
```

The streaming endpoint uses the same API key, allowed-origin, rate-limit, request validation, retrieval, and conversation persistence behavior as the regular chat endpoint.

SSE event names:

- `start`: response and session announced
- `token`: generated text fragment
- `sources`: document filename/page metadata
- `done`: successful completion
- `error`: safe structured failure

Responses use `text/event-stream`, `Cache-Control: no-cache, no-transform`, and `X-Accel-Buffering: no`. Provider and persistence failures are emitted as terminal SSE `error` events after the stream starts. Ollama output is fully validated before answer token events are emitted, preventing an unsupported `<<OUT_OF_SCOPE>>` marker from leaking partial unsupported text.

The SSE endpoint keeps the regular chat endpoint unchanged for compatibility.

Additional environment variables:

| Variable | Default | Purpose |
| --- | --- | --- |
| `RATE_LIMIT_PER_MIN` | `30` | Public chat rate limit per API key |
| `API_REQUEST_TIMEOUT` | `30s` | HTTP read/write and orchestrator timeout |

## Username/password admin authentication

Admin users are stored in PostgreSQL with Argon2id password hashes. Passwords are never stored or returned.

Required environment variables:

```dotenv
PASETO_KEY=0123456789abcdef0123456789abcdef
PASETO_TTL=8h
PASETO_ISSUER=supportbot-admin
AUTH_COOKIE_NAME=supportbot_admin_session
AUTH_COOKIE_SECURE=false
ADMIN_ALLOWED_ORIGINS=http://localhost:3000
LOGIN_LIMIT_PER_MIN=10
PUBLIC_SIGNUP_ENABLED=false
```

`PASETO_KEY` must be exactly 32 bytes. Use a strong independently managed secret in production and set `AUTH_COOKIE_SECURE=true` with HTTPS.

Provision the first tenant administrator. Provisioning is CLI-only and is not a public registration endpoint:

```powershell
$env:PROVISION_PASSWORD="replace-with-a-long-password"
go run ./cmd/provision-admin -username admin -tenant-id "YOUR_TENANT_UUID"
Remove-Item Env:PROVISION_PASSWORD
```

Authentication endpoints:

```text
POST /v1/auth/login
GET  /v1/auth/me
POST /v1/auth/logout
```

Login sets an HttpOnly, SameSite=Lax session cookie. The login response also includes the PASETO token for bearer-compatible clients. Production deployments should prefer the cookie and enable HTTPS. Logout inserts the token JTI into the revoked-token table and clears the cookie.

## Admin API

Admin routes require a PASETO bearer token:

```text
Authorization: Bearer <token>
```

The token must include a valid `tenant_id` claim. Every bot and related resource is resolved only inside that tenant. No tenant or ownership identifier is accepted from the client as authorization data.

Implemented routes:

```text
POST   /v1/admin/bots
GET    /v1/admin/bots
GET    /v1/admin/bots/{bot_id}
PATCH  /v1/admin/bots/{bot_id}
DELETE /v1/admin/bots/{bot_id}

GET    /v1/admin/bots/{bot_id}/config
PUT    /v1/admin/bots/{bot_id}/config

POST   /v1/admin/bots/{bot_id}/documents
GET    /v1/admin/bots/{bot_id}/documents
GET    /v1/admin/bots/{bot_id}/documents/{document_id}
DELETE /v1/admin/bots/{bot_id}/documents/{document_id}

POST   /v1/admin/bots/{bot_id}/api-keys
GET    /v1/admin/bots/{bot_id}/api-keys
DELETE /v1/admin/bots/{bot_id}/api-keys/{key_id}

GET    /v1/admin/bots/{bot_id}/conversations
GET    /v1/admin/bots/{bot_id}/conversations/{conversation_id}
```

Example bot creation:

```powershell
curl.exe -X POST "http://localhost:8080/v1/admin/bots" `
  -H "Authorization: Bearer YOUR_PASETO_TOKEN" `
  -H "Content-Type: application/json" `
  -d '{\"name\":\"Acme Support\",\"description\":\"Customer support assistant\"}'
```

Bot configuration fields are `bot_name`, `company_name`, `greeting`, `tone`, `style_notes`, `response_rules`, `out_of_scope_reply`, `escalation_contact`, `language`, and `similarity_threshold`. The similarity threshold must be between `0` and `1`.

Document uploads accept PDF, Markdown, and TXT files up to 15 MB. The current ingestion pipeline is incomplete: uploaded files are registered as `pending` and do not receive a storage path or extracted chunks. This is intentional until the extraction/worker milestone is completed.

Bot deletion is permanent and relies on cascading foreign keys for bot configuration, documents, chunks, API keys, and conversations.

API keys are generated securely, hashed with SHA-256, and verified by the public Chat API using the same hash format. The plaintext secret is returned only when created. Subsequent list responses include only an ID, safe prefix, name, origins, status, and creation time.

List endpoints accept `limit` and `offset`. Limits range from 1 through 100 and default to 20.
