TEXT ?= Hello! I am Bia, and this is Vocabbia speaking.
LANGUAGE ?= en

.PHONY: setup dev try check test format generate

GOLANGCI = go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

setup: ## Install what the website needs (Go fetches its own)
	cd web && pnpm install

dev: ## Run everything on this computer
	cd backend && go run ./cmd/dev

try: ## Hear it speak, while make dev is running: make try TEXT="Namaste" LANGUAGE=hi
	cd backend && go run ./cmd/try -text "$(TEXT)" -language "$(LANGUAGE)"

test: ## Test the backend against a real throwaway Postgres
	cd backend && go test -race ./...

check: ## Everything GitHub checks, except the Docker images
	cd backend && go generate ./... && $(GOLANGCI) run ./...
	$(MAKE) test
	cd web && pnpm check

format: ## Tidy the code
	cd backend && $(GOLANGCI) fmt ./...
	cd web && pnpm format

generate: ## Rebuild the Go code made from SQL queries
	cd backend && go generate ./...
