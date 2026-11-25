# Production Readiness Audit

Audit date: 2026-11-22

## Overall assessment

The platform has a functional backend scaffold, tenant-scoped public/admin routes, pgvector retrieval, Ollama streaming, and independent dashboard/widget packages. It is not production-ready yet because document ingestion is not implemented, PASETO issuance/login is missing, and several frontend/backend integration paths lack live verification.

## Severity findings

### Critical

| Finding | Status | Resolution |
| --- | --- | --- |
| Document ingestion worker was missing; uploads could not index real files. | Not fixed | `internal/ingest` remains empty. Uploads register pending documents only. |
| Chunk records could be associated with a document owned by a different bot. | Fixed | Added migration `000005` with composite document/bot foreign key. |
| Bot creation could leave a bot without configuration. | Fixed | Admin bot creation now uses a PostgreSQL transaction. |
| Retried chat persistence could duplicate user or assistant messages. | Fixed | Added request-id idempotency migration `000006` and SHA-256 request keys. |

### High

| Finding | Status | Resolution |
| --- | --- | --- |
| PASETO issuance/login is missing. | Not fixed | Middleware verifies local PASETO v2 tokens and tenant claims, but no issuer exists. |
| PASETO claims did not require a subject. | Fixed | Subject is now required. |
| API-key Redis state used the full hash in a key. | Fixed | Rate limiting uses the stored key hash identifier, not a plaintext key. |
| Invalid API-key allowed-origin values could be stored. | Fixed | Admin API validates origins as HTTP/HTTPS origins without paths or credentials. |
| Upload limit mismatch: implementation allowed 15 MB instead of 5 MB. | Fixed | Upload is capped at 5 MB. |
| PDF MIME/extension validation was insufficient. | Fixed | PDF uploads require a `%PDF-` signature. |
| Graceful HTTP shutdown was missing. | Fixed | API now handles SIGINT/SIGTERM and calls `http.Server.Shutdown`. |
| Security headers and request IDs were missing. | Fixed | Added request ID, nosniff, referrer, frame, and no-store headers. |

### Medium

| Finding | Status | Resolution |
| --- | --- | --- |
| PDF page-count limit is not implemented. | Not fixed | The ingestion worker is required. |
| No structured logging framework or correlation log fields. | Partially fixed | Request IDs are returned in headers; logs do not yet emit structured fields. |
| SSE provider text was buffered rather than emitted immediately. | Fixed as safe marker strategy | Streaming endpoint remains incremental at the HTTP SSE level, but marker-containing model text is validated before token emission. |
| Dashboard and widget tests depend on native Vitest/Rollup binaries unavailable under Windows Application Control. | Not fixed | Mock test sources exist; execution is blocked in this environment. |
| Redis key TTL fixed-window behavior has no sliding semantics. | Fixed by design | Lua fixed-window limiting is atomic and Redis-backed. |

### Low

| Finding | Status | Resolution |
| --- | --- | --- |
| API-key list responses expose labels and prefixes but never plaintext or hashes. | Fixed | Verified by implementation and tests. |
| Widget text is rendered with `textContent`, not HTML injection. | Fixed | No model-generated HTML is inserted. |
| Public API keys must be browser-visible. | Partially fixed | Backend restricts origins and revocation/bot ownership. The key remains necessarily visible. |
| Widget session identifiers use session storage. | Fixed | Sessions are bot-isolated and cryptographically random. |

## Security audit

Tenant isolation is enforced in bot, document, API-key, conversation, and vector queries that accept a bot/tenant ID. SQL vector search filters by bot ID and joins ready documents. Public API keys are SHA-256 hashed and revoked values are rejected. PASETO verifies local symmetric encryption, expiration, tenant claim, subject, and tenant UUID format.

Remaining security risks:

- PASETO key management and token issuance are not implemented.
- PASETO local purpose provides encryption but no issuer/audience/authorized role claims beyond tenant and subject.
- Public API keys are browser-visible by design and rely on origin allowlists and revocation.
- Prompt injection is mitigated by delimiters and marker fallback but not cryptographically guaranteed.
- The ingestion worker is absent, so upload storage/path, MIME, page limits, retries, and delayed-job deletion are not implemented.

## Reliability audit

Verified fixes:

- API and worker database startup use connection pools and ping.
- API Redis startup fails public chat setup closed when Redis is unavailable.
- Ollama streaming closes response bodies and propagates context cancellation.
- SSE disconnect context cancels generation.
- Admin bot creation is transactional.
- Chat message persistence uses request-id uniqueness.
- Composite chunk/document FK prevents cross-bot chunk inconsistency.
- API and migration configuration are validated.

Remaining reliability risks:

- Worker is empty.
- SSE provider answer is buffered before token emission for safe marker handling.
- No distributed queue/worker retry implementation exists.
- Slow-client backpressure is not measured against live load.
- No live LLM or browser integration test exists.

## Performance and bundle measurements

- PostgreSQL migration `000005` and `000006` applied successfully.
- Widget bundle: 14.9 KB minified.
- Widget source map: 38.5 KB.
- Next.js dashboard production build passed.
- No live chat, embedding, vector, Redis, or SSE latency measurement was performed.

## Tests and tools executed

Executed:

- `go test ./...`
- `go vet ./...`
- Docker Compose configuration validation
- PostgreSQL migration application and constraint/index verification
- Widget strict TypeScript check and esbuild build
- Dashboard strict TypeScript check and production build

Not executed or unavailable:

- `go test -race ./...`: first attempt reported Alpine CGO disabled. A CGO race attempt is pending toolchain completion.
- Vitest: native Rollup binary blocked by Windows Application Control.
- Live Ollama integration.
- Live browser/CORS integration.
- Dependency vulnerability audit.

## Recommended next steps

1. Implement a PASETO issuance/login contract or return honest `401` behavior until one exists.
2. Implement document extraction, safe temporary storage, 20-page PDF validation, bounded worker concurrency, idempotent chunk writes, retries, and pending-job invalidation.
3. Add live PostgreSQL integration tests for cross-tenant bots, documents, keys, conversations, and vector retrieval.
4. Add structured logging and metrics with request/correlation IDs.
5. Run race tests on a host with CGO/GCC and Vitest with approved native binaries.
6. Add live SSE slow-client/disconnect tests.
