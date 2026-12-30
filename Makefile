.PHONY: install db-up db-down db-migrate collect collect-dry-run check-api-db dev-api dev-worker dev-web check

install:
	cd apps/api && go mod download
	cd apps/web && npm ci

db-up:
	docker compose up -d --wait postgres

db-down:
	docker compose down

db-migrate:
	cd apps/api && go run ./cmd/migrate

collect:
	cd apps/api && go run ./cmd/collect -source infoq

collect-dry-run:
	cd apps/api && go run ./cmd/collect -source infoq -dry-run

check-api-db:
	@test -n "$$TEST_DATABASE_URL" || (echo "Set TEST_DATABASE_URL to an isolated test database"; exit 1)
	cd apps/api && go test -race ./internal/platform/database ./internal/accounts ./internal/articles ./internal/checking ./internal/collection ./internal/worker ./internal/providerbudget ./internal/verificationhistory ./internal/publication ./internal/translationstorage ./internal/translationrun ./internal/platform/deepseek ./internal/primarysources ./internal/newsletter ./internal/newsletterdelivery -count=1

dev-api:
	cd apps/api && go run ./cmd/api

dev-worker:
	cd apps/api && go run ./cmd/worker

dev-web:
	cd apps/web && npm run dev

check:
	cd apps/api && go vet ./... && go test -race ./... && go build ./...
	# Stop the web dev server before building; both commands write to .next.
	cd apps/web && npm run lint && npm test && npm run typecheck && npm run build
