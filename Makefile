# Fox Engine - developer tasks.
#
# Everything here runs on macOS with Go 1.25+. No CGO, no toolchain tricks.

GO ?= go
EXAMPLE ?= ./examples/topdown

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

.PHONY: run
run: ## Run the top-down demo
	$(GO) run $(EXAMPLE)

.PHONY: build
build: ## Build every package and the demo binary
	$(GO) build ./...
	mkdir -p dist
	$(GO) build -o dist/fox-topdown $(EXAMPLE)

.PHONY: test
test: ## Run the full test suite (includes the layering architecture test)
	$(GO) test ./...

.PHONY: cover
cover: ## Run tests with a coverage report
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

.PHONY: lint
lint: ## Run golangci-lint (must be installed separately)
	golangci-lint run ./...

.PHONY: fmt
fmt: ## Format the tree
	gofmt -w .

.PHONY: check
check: fmt vet test ## Format, vet and test in one go
