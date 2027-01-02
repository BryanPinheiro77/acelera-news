# Builds the API, worker, migration, withdrawal, erasure replay and read-only
# pipeline report commands, and the worker's isolated PDF reader (ADR 0065), into one small image. The command is chosen by the Compose service, so all share one release.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/withdraw ./cmd/withdraw \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pipeline-report ./cmd/pipeline-report \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/admin-hash ./cmd/admin-hash \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/erasure-replay ./cmd/erasure-replay \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pdftext ./cmd/pdftext

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
USER nonroot:nonroot
ENTRYPOINT ["/usr/local/bin/api"]
