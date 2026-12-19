APP        := hardcheck
MODULE     := github.com/hardcheck-dev/hardcheck
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
SERVER_URL ?= http://localhost:8080
BIN        := bin
LDFLAGS    := -s -w -X $(MODULE)/internal/app.Version=$(VERSION)

.DEFAULT_GOAL := help
.PHONY: help run build agent test cover lint fmt docker up down clean

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "} {printf "  \033[1m%-8s\033[0m %s\n", $$1, $$2}'

run: ## Run the server locally with in-memory storage
	HC_STORAGE=memory HC_DOWNLOADS_DIR=$(BIN) go run ./cmd/server

build: ## Build the server binary into bin/
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN)/$(APP)-server ./cmd/server

agent: ## Build the Windows agent into bin/ (SERVER_URL=https://...)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -X main.serverURL=$(SERVER_URL)" -o $(BIN)/$(APP)-agent.exe ./cmd/agent

test: ## Run tests with the race detector
	go test -race -count=1 ./...

cover: ## Show test coverage
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

lint: ## Run golangci-lint
	golangci-lint run ./...

fmt: ## Format code
	gofmt -w .

docker: ## Build the Docker image
	docker build --build-arg VERSION=$(VERSION) --build-arg SERVER_URL=$(SERVER_URL) -t $(APP):$(VERSION) .

up: ## Start with docker compose
	docker compose up -d --build

down: ## Stop docker compose
	docker compose down

clean: ## Remove build output and local data
	rm -rf $(BIN) coverage.out data
