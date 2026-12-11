# Tenure: local development tasks.
#
# The backend lives in ./backend and is a normal Go module; the client lives in
# ./client. Nothing here needs to run as root.

BACKEND := backend
DATABASE_URL ?= postgres://tenure:tenure@localhost:5432/tenure?sslmode=disable
TEST_DATABASE_URL ?= postgres://tenure:tenure@localhost:5432/tenure_test?sslmode=disable

.PHONY: help
help:
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

.PHONY: build
build: ## Build the API and worker binaries
	cd $(BACKEND) && go build -o bin/tenured ./cmd/tenured
	cd $(BACKEND) && go build -o bin/worker ./cmd/worker

.PHONY: run-api
run-api: ## Run the HTTP API
	cd $(BACKEND) && TENURE_DATABASE_URL='$(DATABASE_URL)' TENURE_TOKEN_SECRET='$${TENURE_TOKEN_SECRET:-dev-secret-dev-secret-dev-secret}' go run ./cmd/tenured

.PHONY: run-worker
run-worker: ## Run the background worker
	cd $(BACKEND) && TENURE_DATABASE_URL='$(DATABASE_URL)' TENURE_TOKEN_SECRET='$${TENURE_TOKEN_SECRET:-dev-secret-dev-secret-dev-secret}' go run ./cmd/worker

.PHONY: test
test: ## Unit tests only (no database required)
	cd $(BACKEND) && go test ./...

.PHONY: test-integration
test-integration: ## Full suite, including tests against a real PostgreSQL
	cd $(BACKEND) && TENURE_TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test -count=1 ./...

.PHONY: race
race: ## Full suite with the race detector
	cd $(BACKEND) && TENURE_TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test -race -count=1 ./...

.PHONY: fmt
fmt: ## Format the Go sources
	cd $(BACKEND) && gofmt -w . && go mod tidy

.PHONY: vet
vet: ## Static checks
	cd $(BACKEND) && go vet ./...
