.PHONY: run-api run-worker test fmt db-up db-down sqlc db-shell provision-admin

run-api:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

test:
	go test ./...

fmt:
	gofmt -w ./cmd ./internal

db-up:
	docker compose --profile tools run --rm migrate

db-down:
	docker compose --profile tools run --rm migrate -path /migrations -database "postgres://supportbot:change-me@db:5432/supportbot?sslmode=disable" down 1

sqlc:
	sqlc generate

db-shell:
	docker compose exec db psql -U "$(POSTGRES_USER)" -d "$(POSTGRES_DB)"

provision-admin:
	go run ./cmd/provision-admin -username "$(USERNAME)" -tenant-id "$(TENANT_ID)"
