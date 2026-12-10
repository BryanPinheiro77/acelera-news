# Acelera News API

Go modular monolith foundation. Requires Go 1.26+ and an isolated PostgreSQL database.

Set DATABASE_URL and optionally API_ADDR (default 127.0.0.1:8080), then run:

```sh
go run ./cmd/api
```

GET /healthz checks process liveness. GET /readyz checks PostgreSQL with a bounded
timeout. Database unavailability returns 503 without exposing connection details.

```sh
go vet ./...
go test -race ./...
go build ./...
```

sources, collection, and articles currently declare intended module boundaries only.
No content schema, ingestion, or article API exists. See the root README for local
database setup and docs/decisions for accepted architecture versus proposals.
