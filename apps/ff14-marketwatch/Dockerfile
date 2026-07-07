# Build context is the monorepo root (needed for packages/httpclient workspace dependency).
FROM golang:1.25-alpine AS builder

WORKDIR /monorepo

# Copy only the modules needed by ff14-marketwatch.
# GOWORK=off so Go uses go.mod replace directives instead of requiring the full workspace.
COPY packages/httpclient/ packages/httpclient/
COPY apps/ff14-marketwatch/ apps/ff14-marketwatch/

WORKDIR /monorepo/apps/ff14-marketwatch

ENV GOWORK=off
RUN go mod download
RUN go build -o server ./cmd/api/
RUN go install github.com/pressly/goose/v3/cmd/goose@latest

FROM alpine:latest
WORKDIR /app
COPY --from=builder /monorepo/apps/ff14-marketwatch/server .
COPY --from=builder /go/bin/goose .
COPY --from=builder /monorepo/apps/ff14-marketwatch/internal/db/migrations ./migrations
COPY --from=builder /monorepo/apps/ff14-marketwatch/entrypoint.sh .
RUN chmod +x entrypoint.sh
EXPOSE 8080
CMD ["./entrypoint.sh"]
