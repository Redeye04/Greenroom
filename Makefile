.PHONY: all build web backend dev test test-privacy clean docker

BINARY := bin/greenroom

all: build

web:
	cd web && pnpm install --frozen-lockfile || pnpm install
	cd web && pnpm build
	rm -rf internal/webui/dist
	mkdir -p internal/webui/dist
	cp -R web/dist/* internal/webui/dist/

backend:
	mkdir -p bin
	go build -o $(BINARY) ./cmd/greenroom

build: web backend

dev:
	go run ./cmd/greenroom serve

test:
	go test -v ./...

test-privacy:
	go test -v ./tests/privacy/...

clean:
	rm -rf bin web/dist internal/webui/dist/*
	touch internal/webui/dist/.gitkeep

docker:
	docker compose -f deploy/docker-compose.yml up --build
