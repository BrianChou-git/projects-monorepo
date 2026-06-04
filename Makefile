.PHONY: help dev-up dev-down dev-logs build test lint sync clean

help:
	@echo "Targets:"
	@echo "  dev-up      啟動 docker-compose（postgres + 兩個 app）"
	@echo "  dev-down    停掉 docker-compose"
	@echo "  dev-logs    跟 docker-compose log"
	@echo "  build       go build 所有 apps"
	@echo "  test        go test 所有 modules"
	@echo "  lint        golangci-lint 所有 modules"
	@echo "  sync        go work sync"
	@echo "  clean       清掉 build artefacts"

dev-up:
	docker compose up -d --build

dev-down:
	docker compose down

dev-logs:
	docker compose logs -f

build:
	go build ./apps/urlshortener/...
	go build ./apps/ff14-marketwatch/...

test:
	cd apps/urlshortener && go test ./...
	cd apps/ff14-marketwatch && go test ./...

lint:
	cd apps/urlshortener && golangci-lint run --timeout=5m
	cd apps/ff14-marketwatch && golangci-lint run --timeout=5m

sync:
	go work sync

clean:
	rm -f apps/urlshortener/server apps/ff14-marketwatch/server
