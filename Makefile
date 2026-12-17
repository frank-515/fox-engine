# Fox Engine - developer tasks (splinter branch: template + Splinter / 碎光).
#
# Everything here runs on macOS with Go 1.25+. No CGO, no toolchain tricks.
# Game-specific targets (packaging, store art, trailers, acceptance runs) are in
# the Splinter section at the bottom; the engine targets above are shared with
# main and ember. See docs/WORKFLOW.md.

GO ?= go
# The font subsetter is a Python script; point PYTHON at an interpreter that has
# fonttools installed (or a venv's).
PYTHON ?= python3

# Ebiten does not need cgo on macOS, and some Command Line Tools installs ship a
# linker older than their SDK, which makes the cgo link fail with a tapi error.
# Building with cgo off avoids that whole class of problem. The race detector
# needs cgo, so `make race` switches it back on and points the C toolchain at the
# Xcode SDK instead of the Command Line Tools one (see the target).
export CGO_ENABLED ?= 0

# `xcrun` resolves to whatever xcode-select points at; asking for the macOS SDK
# explicitly is what `make race` needs.
SDK ?= $(shell xcrun --sdk macosx --show-sdk-path 2>/dev/null)
# The Box2D port does pointer arithmetic that the race detector's checkptr
# rejects; see the race target.
BOX2D ?= github.com/oliverbestmann/box2d-go

# The game this branch ships. Every generic target runs against it.
EXAMPLE ?= ./examples/smash

# Release identity. `git describe` gives v0.30.0 on a tag and v0.30.0-3-gabc1234
# after it, which is exactly the question a bug report asks.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo v0.0.0-dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILT   ?= $(shell date -u +%Y-%m-%d)
MODULE   = github.com/frank-515/fox-engine
LDFLAGS  = -X $(MODULE)/pkg/buildinfo.Version=$(VERSION) \
           -X $(MODULE)/pkg/buildinfo.Commit=$(COMMIT) \
           -X $(MODULE)/pkg/buildinfo.Date=$(BUILT)
# Splinter ships as its own product: logs and crash bundles live under the
# "splinter" app-data folder instead of the engine's generic "Fox" folder.
SPLINTER_LDFLAGS = $(LDFLAGS) -X $(MODULE)/pkg/buildinfo.App=splinter

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: run
run: ## Run the demo (the starter on main; the game on a game branch)
	$(GO) run $(EXAMPLE)

.PHONY: build
build: ## Build every package and the demo binary: dist/$(notdir $(EXAMPLE))
	$(GO) build ./...
	mkdir -p dist
	$(GO) build -ldflags "$(LDFLAGS)" -o dist/$(notdir $(EXAMPLE)) $(EXAMPLE)

.PHONY: new
new: ## Scaffold a new demo: make new NAME=mygame [SUMMARY="one line"]
	@test -n "$(NAME)" || { echo "usage: make new NAME=<name> [SUMMARY=...]"; exit 1; }
	$(GO) run ./cmd/fox-new -name $(NAME) -summary "$(or $(SUMMARY),$(NAME): a new demo)"

.PHONY: version
version: ## Print the version line the binary will report
	@$(GO) run -ldflags "$(LDFLAGS)" ./internal/version

.PHONY: font
font: ## Rebuild assets/fonts/fusion-pixel-12px-sc.ttf from the source face (needs fonttools)
	$(PYTHON) tools/subset-font.py tools/font-src/fusion-pixel-12px.ttf assets/fonts/fusion-pixel-12px-sc.ttf

.PHONY: test
test: ## Run the full test suite
	$(GO) test ./...

.PHONY: arch
arch: ## Layering check, uncached: it shells out to `go list`, which the test cache cannot see
	$(GO) test -count=1 ./internal/archtest

.PHONY: cover
cover: ## Run tests with a coverage report
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: race
# The race detector links through cgo. With the Command Line Tools linker that
# link dies with "tapi error: malformed file" (the linker is older than the SDK's
# .tbd stubs). Pointing CC and the flags at the Xcode SDK fixes it, so this
# target turns cgo back on for its own invocation only.
#
# The race detector also turns on checkptr, which rejects the unsafe pointer
# arithmetic Box2D's Go port is built on ("checkptr: pointer arithmetic result
# points to invalid allocation"). Turning checkptr off for that dependency only
# keeps races in our own code visible while letting the solver run.
race: ## Run the full test suite with the race detector (needs Xcode's linker)
	CGO_ENABLED=1 SDKROOT=$(SDK) CGO_CFLAGS="-isysroot $(SDK)" \
		CGO_LDFLAGS="-isysroot $(SDK)" \
		$(GO) test -race -gcflags="$(BOX2D)=-d=checkptr=0" ./...

# Deterministic capture: the engine feeds the clock a constant delta, so frame N
# is always the same picture. The overlay and the HUD are off because they print
# wall-clock numbers that change on every run.
DET = FOX_DET=1 FOX_DEBUG=0 FOX_HUD=0
BASELINE_DIR ?= docs/img/baselines

.PHONY: bench
bench: ## Time the rigid body backend at the engine's performance target
	$(GO) test ./pkg/physics/box2d -run XXX -bench . -benchtime 120x

.PHONY: check-windows
check-windows: ## Cross-compile and vet for Windows (build target, not a supported platform)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build ./...
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) vet ./...
	@echo "windows: builds, not run"

.PHONY: stability
stability: ## Every pkg/* is classified in docs/STABILITY.md
	$(GO) run ./internal/stabilitycheck

.PHONY: soak
SOAK_FRAMES ?= 3000

soak: headless-build ## Run every demo in the registry for a long time; fail if memory climbs
	$(GO) run ./internal/soak -frames $(SOAK_FRAMES)

.PHONY: baseline
baseline: ## Refresh every visual baseline from fresh captures (table in internal/demos)
	rm -rf dist/capture-visreg
	$(GO) run ./internal/captureall -out dist/capture-visreg
	mkdir -p $(BASELINE_DIR)
	@for d in dist/capture-visreg/*/; do \
		name=$$(basename "$$d"); \
		cp "$$d/frame.png" "$(BASELINE_DIR)/$$name.png"; \
		echo "baseline: $$name.png"; \
	done

.PHONY: visreg
visreg: ## Compare fresh captures against the committed baselines
	rm -rf dist/capture-visreg
	$(GO) run ./internal/captureall -out dist/capture-visreg
	$(GO) run ./internal/visreg -table -dir dist/capture-visreg -quiet

.PHONY: visreg-update
visreg-update: ## Adopt only the baselines that actually moved (prints the list)
	rm -rf dist/capture-visreg
	$(GO) run ./internal/captureall -out dist/capture-visreg
	$(GO) run ./internal/visreg -table -dir dist/capture-visreg -update

# One frame, for looking at a change without launching a window. Frame 60 is the
# hello baseline's frame.
SHOT_FRAME ?= 190

.PHONY: shot
shot: ## Render one frame of the demo into dist/capture/ and exit
	$(DET) FOX_NO_AUDIO=1 $(GO) run $(EXAMPLE) -auto -capture dist/capture -capture-frame $(SHOT_FRAME)

.PHONY: shot-smooth
shot-smooth: ## The same frame in the smooth (non-pixel) presentation, into dist/capture-smooth
	FOX_STYLE=smooth $(DET) FOX_NO_AUDIO=1 $(GO) run $(EXAMPLE) -auto \
		-capture dist/capture-smooth -capture-frame $(SHOT_FRAME)

.PHONY: run-smooth
run-smooth: ## Run the demo with the smooth presentation: fractional scale, linear sampling
	FOX_STYLE=smooth $(GO) run $(EXAMPLE)

HEADLESS ?= dist/fox-headless

.PHONY: headless-build
headless-build: ## Build the headless host into dist/fox-headless
	mkdir -p dist
	$(GO) build -o $(HEADLESS) ./cmd/fox-headless

.PHONY: headless
headless: headless-build ## Drive the headless host by hand: JSON lines on stdin (see docs/HEADLESS.md)
	@echo 'examples: {"cmd":"step","n":60}  {"cmd":"hold","action":"right","n":20}  {"cmd":"frame","path":"dist/headless-shot"}'
	./$(HEADLESS) -auto

.PHONY: headless-check
headless-check: headless-build ## Headless acceptance: determinism, input, frames, parity with the window
	$(GO) run ./internal/headlesscheck

.PHONY: headless-check-fast
headless-check-fast: headless-build ## Same, but skip the windowed parity runs (no display needed)
	$(GO) run ./internal/headlesscheck -parity=false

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

.PHONY: fmt-check
fmt-check: ## Fail if anything needs formatting (the gate; `make fmt` is the fix)
	@out=$$(gofmt -l pkg internal cmd examples tools 2>/dev/null); \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	@echo "gofmt: clean"

.PHONY: doccheck
doccheck: ## Reconcile the numbers the docs claim with the tree
	$(GO) run ./internal/doccheck

.PHONY: democheck
democheck: ## Verify the demo registry matches the disk and the baselines
	$(GO) run ./internal/democheck

.PHONY: i18ncheck
i18ncheck: ## Every translated key is used, and zh and en have the same keys
	$(GO) run ./internal/i18ncheck

.PHONY: check
check: fmt-check vet arch test doccheck democheck i18ncheck stability ## The full gate: format, vet, layering, test, doc numbers, demo registry, translations, stability table

# ---- Splinter · 碎光 (examples/smash) --------------------------------------
SPLINTER      ?= ./examples/smash
SPLINTER_DIR  ?= examples/smash
SPLINTER_SRC  ?= assets/fonts/fusion-pixel-12px-sc.ttf

.PHONY: splinter
splinter: ## Build the host Splinter binary (dist/splinter, with Steam tag + noop fallback)
	mkdir -p dist
	$(GO) build -tags steam -ldflags "$(SPLINTER_LDFLAGS)" -o dist/splinter $(SPLINTER)
	@echo "splinter: dist/splinter ($(VERSION))"

.PHONY: splinter-run
splinter-run: ## Play Splinter from source (title menu)
	$(GO) run $(SPLINTER)

.PHONY: splinter-screens
splinter-screens: ## Refresh the Phase-2 QA shots in dist/smash-p2 (1080p title + every menu page + 10 locales)
	rm -rf dist/smash-p2/screens && mkdir -p dist/smash-p2/screens
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -nosave -lang zh -capture dist/smash-p2/screens/title-zh -capture-frame 70 -capture-scale 4
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode settings -nosave -lang zh -capture dist/smash-p2/screens/settings-video -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode settings -tab 1 -nosave -lang zh -capture dist/smash-p2/screens/settings-audio -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode settings -tab 2 -nosave -lang zh -capture dist/smash-p2/screens/settings-controls -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode settings -tab 3 -nosave -lang zh -capture dist/smash-p2/screens/settings-assist -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode settings -tab 4 -nosave -lang zh -capture dist/smash-p2/screens/settings-lang -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode settings -tab 5 -nosave -lang zh -capture dist/smash-p2/screens/settings-other -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode select -nosave -lang zh -capture dist/smash-p2/screens/select -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode credits -nosave -lang zh -capture dist/smash-p2/screens/credits -capture-frame 20
	FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -mode campaign -level 1 -pause -notutorial -nosave -lang zh -capture dist/smash-p2/screens/pause -capture-frame 60
	for l in zh zh-Hant en ja ko fr de es pt ru; do \
		FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -nosave -lang $$l -capture dist/smash-p2/screens/title-$$l -capture-frame 70 || exit 1; \
	done
	@echo "splinter-screens: dist/smash-p2/screens/"

# Package layout shared by all three platforms:
#   <name>/{splinter[.exe], assets/tex/*, assets/fonts/fusion-pixel-12px-sc.ttf}
# resolveArtDir / resolveFile look next to the executable, so the game runs
# from any working directory once unpacked.
.PHONY: splinter-win
splinter-win: ## Package dist/splinter-win64.zip (Windows amd64, -tags steam)
	rm -rf dist/splinter-win64 && mkdir -p dist/splinter-win64/assets/tex dist/splinter-win64/assets/fonts
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build -tags steam -ldflags "$(SPLINTER_LDFLAGS)" -o dist/splinter-win64/splinter.exe $(SPLINTER)
	cp $(SPLINTER_DIR)/assets/tex/* dist/splinter-win64/assets/tex/
	cp $(SPLINTER_SRC) dist/splinter-win64/assets/fonts/
	cp $(SPLINTER_DIR)/assets/CREDITS.md dist/splinter-win64/assets/
	@if [ -n "$(STEAM_WIN_DLL)" ]; then cp "$(STEAM_WIN_DLL)" dist/splinter-win64/steam_api64.dll; else echo "splinter-win: steam_api64.dll not bundled (pass STEAM_WIN_DLL=path to include it)"; fi
	cd dist && rm -f splinter-win64.zip && zip -qr splinter-win64.zip splinter-win64
	@echo "splinter-win: dist/splinter-win64.zip"

.PHONY: splinter-linux
splinter-linux: ## Package dist/splinter-linux.tar.gz (Linux amd64, -tags steam)
	rm -rf dist/splinter-linux && mkdir -p dist/splinter-linux/assets/tex dist/splinter-linux/assets/fonts
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -tags steam -ldflags "$(SPLINTER_LDFLAGS)" -o dist/splinter-linux/splinter $(SPLINTER)
	cp $(SPLINTER_DIR)/assets/tex/* dist/splinter-linux/assets/tex/
	cp $(SPLINTER_SRC) dist/splinter-linux/assets/fonts/
	cp $(SPLINTER_DIR)/assets/CREDITS.md dist/splinter-linux/assets/
	@if [ -n "$(STEAM_LINUX_SO)" ]; then cp "$(STEAM_LINUX_SO)" dist/splinter-linux/libsteam_api.so; else echo "splinter-linux: libsteam_api.so not bundled (pass STEAM_LINUX_SO=path to include it)"; fi
	cd dist && rm -f splinter-linux.tar.gz && tar czf splinter-linux.tar.gz splinter-linux
	@echo "splinter-linux: dist/splinter-linux.tar.gz"

.PHONY: splinter-mac
splinter-mac: ## Package dist/Splinter.app (host macOS arch, -tags steam, ad-hoc signed unless SIGN is set)
	rm -rf dist/splinter-mac dist/Splinter.app && mkdir -p dist
	$(GO) build -tags steam -ldflags "$(SPLINTER_LDFLAGS)" -o dist/splinter $(SPLINTER)
	$(GO) run ./internal/appbundle -bin dist/splinter -out "dist/splinter-mac/Splinter.app" \
		-pak "" -icon "" -modules "" -name "Splinter" -id com.frank515.splinter -version "$(VERSION)" -build $(COMMIT)
	mkdir -p "dist/splinter-mac/Splinter.app/Contents/Resources/assets/tex" "dist/splinter-mac/Splinter.app/Contents/Resources/assets/fonts"
	cp $(SPLINTER_DIR)/assets/tex/* "dist/splinter-mac/Splinter.app/Contents/Resources/assets/tex/"
	cp $(SPLINTER_SRC) "dist/splinter-mac/Splinter.app/Contents/Resources/assets/fonts/"
	cp $(SPLINTER_DIR)/assets/CREDITS.md "dist/splinter-mac/Splinter.app/Contents/Resources/assets/"
	@if [ -z "$(SIGN)" ]; then \
		codesign --force --deep --sign - "dist/splinter-mac/Splinter.app"; \
	else \
		codesign --force --deep --options runtime --timestamp --sign "$(SIGN)" "dist/splinter-mac/Splinter.app"; \
	fi
	codesign --verify --verbose=2 "dist/splinter-mac/Splinter.app"
	@echo "splinter-mac: dist/splinter-mac/Splinter.app"

# -- Splinter demo build (Steam Demo AppID) ------------------------------------
# Same binary, content cut in game/demo.go: chapter 1, first two endless zones,
# daily open, zen locked, 3 achievements, save files shared with the full game.
DEMO_LDFLAGS = $(SPLINTER_LDFLAGS) -X main.demoBuild=true

.PHONY: splinter-demo
splinter-demo: ## Build the host demo binary (dist/splinter-demo)
	mkdir -p dist
	$(GO) build -tags steam -ldflags "$(DEMO_LDFLAGS)" -o dist/splinter-demo $(SPLINTER)
	@echo "splinter-demo: dist/splinter-demo"

.PHONY: splinter-demo-win
splinter-demo-win: ## Package dist/splinter-demo-win64.zip
	rm -rf dist/splinter-demo-win64 && mkdir -p dist/splinter-demo-win64/assets/tex dist/splinter-demo-win64/assets/fonts
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build -tags steam -ldflags "$(DEMO_LDFLAGS)" -o dist/splinter-demo-win64/splinter.exe $(SPLINTER)
	cp $(SPLINTER_DIR)/assets/tex/* dist/splinter-demo-win64/assets/tex/
	cp $(SPLINTER_SRC) dist/splinter-demo-win64/assets/fonts/
	cp $(SPLINTER_DIR)/assets/CREDITS.md dist/splinter-demo-win64/assets/
	cd dist && rm -f splinter-demo-win64.zip && zip -qr splinter-demo-win64.zip splinter-demo-win64
	@echo "splinter-demo-win: dist/splinter-demo-win64.zip"

.PHONY: splinter-demo-linux
splinter-demo-linux: ## Package dist/splinter-demo-linux.tar.gz
	rm -rf dist/splinter-demo-linux && mkdir -p dist/splinter-demo-linux/assets/tex dist/splinter-demo-linux/assets/fonts
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -tags steam -ldflags "$(DEMO_LDFLAGS)" -o dist/splinter-demo-linux/splinter $(SPLINTER)
	cp $(SPLINTER_DIR)/assets/tex/* dist/splinter-demo-linux/assets/tex/
	cp $(SPLINTER_SRC) dist/splinter-demo-linux/assets/fonts/
	cp $(SPLINTER_DIR)/assets/CREDITS.md dist/splinter-demo-linux/assets/
	cd dist && rm -f splinter-demo-linux.tar.gz && tar czf splinter-demo-linux.tar.gz splinter-demo-linux
	@echo "splinter-demo-linux: dist/splinter-demo-linux.tar.gz"

.PHONY: splinter-demo-mac
splinter-demo-mac: ## Package dist/splinter-demo-mac/Splinter Demo.app + tar.gz
	rm -rf dist/splinter-demo-mac && mkdir -p dist
	$(GO) build -tags steam -ldflags "$(DEMO_LDFLAGS)" -o dist/splinter-demo $(SPLINTER)
	$(GO) run ./internal/appbundle -bin dist/splinter-demo -out "dist/splinter-demo-mac/Splinter Demo.app" \
		-pak "" -icon "" -modules "" -name "Splinter Demo" -id com.frank515.splinter.demo -version "$(VERSION)" -build $(COMMIT)
	mkdir -p "dist/splinter-demo-mac/Splinter Demo.app/Contents/Resources/assets/tex" "dist/splinter-demo-mac/Splinter Demo.app/Contents/Resources/assets/fonts"
	cp $(SPLINTER_DIR)/assets/tex/* "dist/splinter-demo-mac/Splinter Demo.app/Contents/Resources/assets/tex/"
	cp $(SPLINTER_SRC) "dist/splinter-demo-mac/Splinter Demo.app/Contents/Resources/assets/fonts/"
	cp $(SPLINTER_DIR)/assets/CREDITS.md "dist/splinter-demo-mac/Splinter Demo.app/Contents/Resources/assets/"
	@if [ -z "$(SIGN)" ]; then \
		codesign --force --deep --sign - "dist/splinter-demo-mac/Splinter Demo.app"; \
	else \
		codesign --force --deep --options runtime --timestamp --sign "$(SIGN)" "dist/splinter-demo-mac/Splinter Demo.app"; \
	fi
	codesign --verify --verbose=2 "dist/splinter-demo-mac/Splinter Demo.app"
	cd dist/splinter-demo-mac && rm -f ../splinter-demo-mac.tar.gz && tar czf ../splinter-demo-mac.tar.gz "Splinter Demo.app"
	@echo "splinter-demo-mac: dist/splinter-demo-mac/Splinter Demo.app + dist/splinter-demo-mac.tar.gz"

.PHONY: splinter-demo-all
splinter-demo-all: splinter-demo-win splinter-demo-linux splinter-demo-mac ## Package all three demo builds

# -- Splinter Phase-3: store art and trailers ----------------------------------
# Raw 480x270 captures live in a scratch dir; storeart turns them into the
# 1080p screenshots, nine capsules and 48 achievement icons (pixel art only:
# nearest-neighbour upscales of the game's own canvas plus the bitmap font).
RAW_SHOTS_DIR ?= /tmp/smash-raw
ART_SHOTS_DIR ?= /tmp/smash-art
TRAILER_DIR ?= /tmp/smash-trailer

.PHONY: splinter-storeart-raw
splinter-storeart-raw: ## Capture the raw frames storeart needs (8 HUD shots + 5 HUD-free key-art frames)
	rm -rf $(RAW_SHOTS_DIR) $(ART_SHOTS_DIR) && mkdir -p $(RAW_SHOTS_DIR) $(ART_SHOTS_DIR)
	@run() { FOX_HIDDEN=1 FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -nosave -lang en -notutorial -auto -mode campaign \
		-level $$1 -capture $$2 -capture-frame $$3 >/dev/null; }; \
	run 2 $(RAW_SHOTS_DIR)/c1 1050; run 10 $(RAW_SHOTS_DIR)/c2 1050; run 18 $(RAW_SHOTS_DIR)/c3 1000; \
	run 26 $(RAW_SHOTS_DIR)/c4 1000; run 34 $(RAW_SHOTS_DIR)/c5 1050; run 3 $(RAW_SHOTS_DIR)/b1 560; \
	run 12 $(RAW_SHOTS_DIR)/b2 640; run 27 $(RAW_SHOTS_DIR)/b3 640
	@runart() { FOX_HIDDEN=1 FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -nosave -lang en -notutorial -nohud -auto -mode campaign \
		-level $$1 -capture $$2 -capture-frame $$3 >/dev/null; }; \
	runart 2 $(ART_SHOTS_DIR)/c1 1050; runart 10 $(ART_SHOTS_DIR)/c2 1050; runart 18 $(ART_SHOTS_DIR)/c3 1000; \
	runart 26 $(ART_SHOTS_DIR)/c4 1000; runart 34 $(ART_SHOTS_DIR)/c5 1050
	@echo "splinter-storeart-raw: $(RAW_SHOTS_DIR) + $(ART_SHOTS_DIR)"

.PHONY: splinter-storeart
splinter-storeart: ## Build screenshots, capsules and achievement icons into dist/smash-p3
	$(GO) run ./internal/storeart -raw $(RAW_SHOTS_DIR) -art $(ART_SHOTS_DIR) -out dist/smash-p3 \
		-font assets/fonts/fusion-pixel-12px-sc.ttf
	@echo "splinter-storeart: dist/smash-p3/{screens,capsule,achievements}"

.PHONY: splinter-trailer
splinter-trailer: ## Record and encode the 30 s teaser + 60 s gameplay trailer (H.264 1920x1080)
	rm -rf $(TRAILER_DIR)/30 $(TRAILER_DIR)/60 && mkdir -p $(TRAILER_DIR) dist/smash-p3
	FOX_HIDDEN=1 FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -nosave -lang en -movie $(TRAILER_DIR)/30 -movie-sec 30
	FOX_HIDDEN=1 FOX_NO_AUDIO=1 $(GO) run $(SPLINTER) -nosave -lang en -movie $(TRAILER_DIR)/60 -movie-sec 60
	swift tools/mktrailer.swift $(TRAILER_DIR)/30 dist/smash-p3/trailer-30s.mp4 4 12000000
	swift tools/mktrailer.swift $(TRAILER_DIR)/60 dist/smash-p3/trailer-60s.mp4 4 12000000
	@echo "splinter-trailer: dist/smash-p3/trailer-{30s,60s}.mp4"

# -- Splinter Phase-4: acceptance, soak and release candidates ------------------
.PHONY: splinter-accept
splinter-accept: ## Phase-4 acceptance: bot 40 levels x 20 attempts (about 2 minutes)
	SPLINTER_BOT_RATES=1 $(GO) test ./examples/smash/game -run BotRates -count=1 -v -timeout 30m

.PHONY: splinter-soak
splinter-soak: ## Phase-4 release soak: 3 simulated game-hours, plateau check on the heap (about 1 minute)
	SPLINTER_SOAK=1 $(GO) test ./examples/smash/game -run SoakThreeGameHours -count=1 -v

# Release candidates: the full three-platform packages (run after tagging, so
# VERSION comes from git describe) plus a SHA256 manifest in dist/smash-rc.
RC_DIR ?= dist/smash-rc
.PHONY: splinter-rc
splinter-rc: splinter-win splinter-linux splinter-mac ## Build the three shipping packages and write dist/smash-rc/SHA256SUMS.txt
	rm -rf $(RC_DIR) && mkdir -p $(RC_DIR)
	cp dist/splinter-win64.zip dist/splinter-linux.tar.gz $(RC_DIR)/
	(cd dist/splinter-mac && tar czf ../../$(RC_DIR)/splinter-mac.tar.gz Splinter.app)
	cd $(RC_DIR) && shasum -a 256 splinter-win64.zip splinter-linux.tar.gz splinter-mac.tar.gz > SHA256SUMS.txt
	@echo "splinter-rc: $(RC_DIR)/ ($(VERSION))"; cat $(RC_DIR)/SHA256SUMS.txt
