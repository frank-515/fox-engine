# Fox Engine - developer tasks.
#
# Everything here runs on macOS with Go 1.25+. No CGO, no toolchain tricks.

GO ?= go
# The font subsetter is a Python script; point PYTHON at an interpreter that has
# fonttools installed (or a venv's).
PYTHON ?= python3

# Ebiten does not need cgo on macOS, and some Command Line Tools installs ship a
# linker older than their SDK, which makes the cgo link fail with a tapi error.
# Building with cgo off avoids that whole class of problem.
export CGO_ENABLED ?= 0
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

.PHONY: race
# Needs a working cgo link. On this machine the Command Line Tools linker is
# older than the macOS SDK, so every cgo link dies with "tapi error: malformed
# file" and this target cannot run; nothing in the engine is goroutine-driven,
# so the plain `make test` is the safety net that matters.
race: ## Run the full test suite with the race detector
	$(GO) test -race ./...

.PHONY: assets
assets: ## Rebuild the atlas and the pak from the asset directory
	$(GO) run ./internal/atlasgen -src examples/topdown/assets/images/actors \
		-out examples/topdown/assets/atlas/actors.png \
		-json examples/topdown/assets/atlas/actors.json
	$(GO) run ./internal/pakgen -src examples/topdown/assets -out dist/game.pak

.PHONY: atlas
atlas: ## Rebuild only the atlas sheet from assets/images/actors
	$(GO) run ./internal/atlasgen -src examples/topdown/assets/images/actors \
		-out examples/topdown/assets/atlas/actors.png \
		-json examples/topdown/assets/atlas/actors.json

.PHONY: pak
pak: ## Rebuild only the .pak from the asset directory
	$(GO) run ./internal/pakgen -src examples/topdown/assets -out dist/game.pak

.PHONY: run-prod
run-prod: pak ## Run the demo from dist/game.pak, the way a build ships
	$(GO) run $(EXAMPLE) -pak dist/game.pak

.PHONY: shot
shot: ## Render one frame + scene dump to dist/capture/ (walks and shoots, no input)
	rm -rf dist/capture
	FOX_CAPTURE=dist/capture FOX_CAPTURE_FRAME=70 FOX_AUTO=run $(GO) run $(EXAMPLE)

.PHONY: shot-pak
shot-pak: pak ## Render a frame from the packed build into dist/capture-pak/
	rm -rf dist/capture-pak
	FOX_PAK=dist/game.pak FOX_CAPTURE=dist/capture-pak FOX_CAPTURE_FRAME=70 FOX_AUTO=run $(GO) run $(EXAMPLE)

.PHONY: shot-fx
shot-fx: ## Render a frame mid-impact (sparks + damage number + hitstop), HUD panel off
	rm -rf dist/capture-fx
	FOX_HUD=0 FOX_CAPTURE_ON=impact FOX_CAPTURE=dist/capture-fx FOX_CAPTURE_FRAME=60 FOX_AUTO=run $(GO) run $(EXAMPLE)

.PHONY: font
font: ## Re-cut the CJK font down to the characters the demo can draw (needs fonttools)
	$(PYTHON) tools/subset-font.py \
		tools/font-src/fusion-pixel-12px.ttf \
		examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf \
		--scan .

.PHONY: shot-menu
shot-menu: ## Render a frame with the pause menu open (UI layer evidence)
	rm -rf dist/capture-menu
	FOX_MENU=1 FOX_CAPTURE=dist/capture-menu FOX_CAPTURE_FRAME=25 $(GO) run $(EXAMPLE)

.PHONY: shot-wall
shot-wall: ## Render a frame where the fox is stopped by a crate (walk only)
	rm -rf dist/capture-wall
	FOX_CAPTURE=dist/capture-wall FOX_CAPTURE_FRAME=70 FOX_AUTO=walk $(GO) run $(EXAMPLE)

.PHONY: mcp
mcp: ## Run the MCP server on stdio (see docs/MCP.md)
	$(GO) run ./cmd/fox-mcp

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
