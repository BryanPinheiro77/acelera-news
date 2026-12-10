.PHONY: install db-up db-down dev-api dev-web check

install:
	cd apps/api && go mod download
	cd apps/web && npm ci

db-up:
	docker compose up -d --wait postgres

db-down:
	docker compose down

dev-api:
	cd apps/api && go run ./cmd/api

dev-web:
	cd apps/web && npm run dev

check:
	cd apps/api && go vet ./... && go test -race ./... && go build ./...
	# Stop the web dev server before building; both commands write to .next.
	cd apps/web && npm run lint && npm run typecheck && npm run build
