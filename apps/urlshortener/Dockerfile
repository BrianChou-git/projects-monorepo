FROM golang:1.25-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -o server ./cmd/api/
RUN go install github.com/pressly/goose/v3/cmd/goose@v3.27.0

FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /go/bin/goose .
COPY --from=builder /app/internal/db/migrations ./migrations
COPY entrypoint.sh .
RUN chmod +x entrypoint.sh

EXPOSE 8080
CMD ["./entrypoint.sh"]