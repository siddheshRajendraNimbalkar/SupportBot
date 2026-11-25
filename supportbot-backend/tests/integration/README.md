# Integration tests

API, database, ingestion, and chat integration tests are intentionally not implemented by this provider setup.

To manually exercise Ollama:

```powershell
docker compose up -d
docker compose exec ollama ollama pull qwen3:1.7b
docker compose exec ollama ollama pull nomic-embed-text
docker compose exec ollama ollama run qwen3:1.7b "Say hello"
curl.exe -X POST http://127.0.0.1:11434/api/embed -H "Content-Type: application/json" -d "{\"model\":\"nomic-embed-text\",\"input\":\"test\"}"
```
