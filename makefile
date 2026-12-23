GOLANGCI_LINT_VERSION := v2.16.0

.PHONY: build
build: ## Build the desk CLI to bin/desk.
	go build -o bin/desk ./cmd/cli

.PHONY: clean
clean: ## Remove build artifacts.
	rm -rf bin

.PHONY: fmt
fmt: ## Format Go sources.
	go fmt ./...

.PHONY: lint
lint: ## Lint Go sources.
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run --config build/.golangci.yml

.PHONY: test
test: ## Run tests with the race detector.
	go test -race ./...

.PHONY: test-coverage
test-coverage: ## Run tests and report coverage.
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

.PHONY: tidy
tidy: ## Reconcile Go dependencies.
	go mod tidy

.PHONY: help
help:
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "%-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
