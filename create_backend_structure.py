#!/usr/bin/env python3
"""
Create the Go backend scaffold for the Support Bot Platform.

The Next.js frontend is maintained separately, so this script intentionally
does not create any frontend/web directory.
"""

from pathlib import Path
import argparse

DIRECTORIES = [
    "cmd/api",
    "cmd/worker",
    "internal/api/handlers",
    "internal/api/middleware",
    "internal/chat",
    "internal/ingest",
    "internal/llm",
    "internal/store",
    "internal/config",
    "internal/queue",
    "internal/auth",
    "internal/ratelimit",
    "db/migrations",
    "db/queries",
    "api",
    "scripts",
    "deploy",
    "tests/integration",
]

FILES = {
    "cmd/api/main.go": "// API server entry point.\n",
    "cmd/worker/main.go": "// Background ingestion worker entry point.\n",
    "internal/api/router.go": "// Gin routes and middleware registration.\n",
    "internal/api/handlers/health.go": "// Health check handler.\n",
    "internal/api/middleware/auth.go": "// Public API key and admin authentication middleware.\n",
    "internal/api/middleware/cors.go": "// CORS allow-list middleware.\n",
    "internal/api/middleware/rate_limit.go": "// Redis-backed rate limiting middleware.\n",
    "internal/chat/orchestrator.go": "// Chat request orchestration and response flow.\n",
    "internal/chat/intent.go": "// Greeting, smalltalk, and question classification.\n",
    "internal/chat/prompt.go": "// Prompt construction from bot config, context, and history.\n",
    "internal/ingest/extract.go": "// PDF, Markdown, and plain-text extraction.\n",
    "internal/ingest/chunk.go": "// Document text chunking.\n",
    "internal/ingest/worker.go": "// Document ingestion job processing.\n",
    "internal/llm/llm.go": "// LLM and embedding provider interfaces.\n",
    "internal/llm/ollama.go": "// Ollama provider implementation.\n",
    "internal/llm/openai.go": "// OpenAI provider implementation.\n",
    "internal/store/db.go": "// Database connection and lifecycle.\n",
    "internal/config/config.go": "// Environment-based application configuration.\n",
    "internal/queue/redis.go": "// Redis client and ingestion queue operations.\n",
    "internal/auth/api_keys.go": "// API key hashing, validation, and revocation.\n",
    "internal/auth/paseto.go": "// PASETO admin-token handling.\n",
    "internal/ratelimit/limiter.go": "// Token-bucket rate limiter.\n",
    "db/migrations/.gitkeep": "",
    "db/queries/.gitkeep": "",
    "api/openapi.yaml": "# OpenAPI specification for the Support Bot API.\n",
    "scripts/README.md": "# Backend scripts\n\nAdd migration, development, and maintenance scripts here.\n",
    "deploy/README.md": "# Deployment\n\nAdd backend deployment configuration here.\n",
    "tests/integration/README.md": "# Integration tests\n\nAdd API, ingestion, and chat integration tests here.\n",
    ".env.example": (
        "APP_ENV=development\n"
        "HTTP_ADDR=:8080\n"
        "DATABASE_URL=postgres://supportbot:change-me@localhost:5432/supportbot?sslmode=disable\n"
        "REDIS_URL=redis://localhost:6379\n"
        "LLM_PROVIDER=ollama\n"
        "OLLAMA_URL=http://localhost:11434\n"
        "CHAT_MODEL=qwen2.5:3b\n"
        "EMBED_MODEL=nomic-embed-text\n"
        "PASETO_KEY=replace-with-a-32-byte-secret\n"
        "RATE_LIMIT_PER_MIN=30\n"
    ),
    ".gitignore": (
        ".env\n"
        ".env.*\n"
        "!.env.example\n"
        "/bin/\n"
        "/tmp/\n"
        "*.log\n"
        "vendor/\n"
    ),
    "Makefile": (
        ".PHONY: run-api run-worker test fmt\n\n"
        "run-api:\n\tgo run ./cmd/api\n\n"
        "run-worker:\n\tgo run ./cmd/worker\n\n"
        "test:\n\tgo test ./...\n\n"
        "fmt:\n\tgofmt -w ./cmd ./internal\n"
    ),
    "README.md": (
        "# Support Bot Platform — Backend\n\n"
        "Go backend for the multi-tenant Support Bot Platform. "
        "The Next.js frontend is maintained in a separate project/repository.\n\n"
        "## Initial setup\n\n"
        "1. Copy `.env.example` to `.env` and update secrets.\n"
        "2. Initialize the Go module with `go mod init <module-path>`.\n"
        "3. Add dependencies and implement database migrations.\n"
        "4. Start the API with `make run-api` and worker with `make run-worker`.\n"
    ),
}


def create_scaffold(root: Path, overwrite: bool = False) -> None:
    root.mkdir(parents=True, exist_ok=True)

    for directory in DIRECTORIES:
        (root / directory).mkdir(parents=True, exist_ok=True)

    created = 0
    skipped = 0

    for relative_path, content in FILES.items():
        path = root / relative_path
        path.parent.mkdir(parents=True, exist_ok=True)

        if path.exists() and not overwrite:
            skipped += 1
            continue

        path.write_text(content, encoding="utf-8")
        created += 1

    print(f"Backend scaffold ready at: {root.resolve()}")
    print(f"Files created/updated: {created}")
    print(f"Existing files preserved: {skipped}")
    print("No frontend directory was created; use your separate Next.js app.")


def main() -> None:
    parser = argparse.ArgumentParser(
        description="Generate the Support Bot Platform Go backend structure."
    )
    parser.add_argument(
        "--path",
        default="supportbot-backend",
        help="Target directory (default: supportbot-backend)",
    )
    parser.add_argument(
        "--overwrite",
        action="store_true",
        help="Overwrite scaffold files if they already exist.",
    )
    args = parser.parse_args()

    create_scaffold(Path(args.path), overwrite=args.overwrite)


if __name__ == "__main__":
    main()
