# Fox Engine - developer tasks.
#
# Everything here runs on macOS with Go 1.25+. No CGO, no toolchain tricks.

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
# The default example is the one this repo ships: Ember Ring. The other demos are
# still runnable by name (`fox list`), but `make build`, `make app` and the DMG
# all point at the game.
EXAMPLE ?= ./examples/ember

# Release identity. `git describe` gives v0.30.0 on a tag and v0.30.0-3-gabc1234
# after it, which is exactly the question a bug report asks. The fallback keeps
# `make app` working in a fresh clone with no tags.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo v0.0.0-dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILT   ?= $(shell date -u +%Y-%m-%d)
MODULE   = github.com/frank-515/fox-engine
LDFLAGS  = -X $(MODULE)/pkg/buildinfo.Version=$(VERSION) \
           -X $(MODULE)/pkg/buildinfo.Commit=$(COMMIT) \
           -X $(MODULE)/pkg/buildinfo.Date=$(BUILT)

# Bundle identity and the codesign identity. SIGN empty means ad-hoc: the app runs
# on this machine and on a friend's after "right-click → open", and nowhere else.
APP      ?= dist/Ember Ring.app
APNAME   ?= Ember Ring
BUNDLEID ?= com.frank515.emberring
SIGN     ?=
DMG      ?= dist/Ember Ring.dmg

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}'

.PHONY: run
run: ## Run the game (Ember Ring)
	$(GO) run $(EXAMPLE)

.PHONY: build
build: ## Build every package and the one binary this repo ships: dist/ember
	$(GO) build ./...
	mkdir -p dist
	$(GO) build -ldflags "$(LDFLAGS)" -o dist/ember $(EXAMPLE)

.PHONY: version
version: ## Print the version line the binary will report
	@$(GO) run -ldflags "$(LDFLAGS)" ./internal/version

.PHONY: icon
icon: ## docs/img/icon.png -> dist/icon.icns (needs sips + iconutil)
	$(GO) run ./internal/iconmk -in docs/img/icon.png -out dist/icon.icns

.PHONY: app
app: build icon ## Build the .app (binary + plist + icon), ad-hoc signed
	$(GO) run ./internal/appbundle -bin dist/ember -out "$(APP)" \
		-icon dist/icon.icns -name "$(APNAME)" -pak dist/ember.pak -modules examples/ember/modules \
		-id $(BUNDLEID) -version "$(VERSION)" -build $(COMMIT)
	mkdir -p "$(APP)/Contents/Resources"
	cp -R examples/ember/assets/dcss "$(APP)/Contents/Resources/dcss"
	mkdir -p "$(APP)/Contents/Resources/fonts"
	cp examples/topdown/assets/fonts/fusion-pixel-12px-sc.ttf "$(APP)/Contents/Resources/fonts/"
	$(MAKE) sign

.PHONY: sign
sign: ## Codesign the bundle: $SIGN identity if given, otherwise ad-hoc
	@if [ -z "$(SIGN)" ]; then \
		codesign --force --deep --sign - "$(APP)"; \
		echo "sign: ad-hoc (this build runs here and after right-click → open elsewhere)"; \
	else \
		codesign --force --deep --options runtime --timestamp --sign "$(SIGN)" "$(APP)"; \
		echo "sign: $(SIGN) with hardened runtime"; \
	fi
	codesign --verify --verbose=2 "$(APP)"

.PHONY: dmg
dmg: app ## Pack the .app into a compressed DMG with an /Applications link
	rm -rf dist/dmg && mkdir -p dist/dmg
	cp -R "$(APP)" "dist/dmg/$(APNAME).app"
	ln -s /Applications dist/dmg/Applications
	hdiutil create -volname "$(APNAME)" -srcfolder dist/dmg -ov -format UDZO "$(DMG)"
	@echo "dmg: $(DMG)"

.PHONY: trailer
trailer: build ## Record the 30-second promo and encode it (needs swift; ~5 minutes)
	FOX_NO_AUDIO=1 $(GO) run $(EXAMPLE) -movie dist/trailer-frames -seed 7
	swift tools/mktrailer.swift dist/trailer-frames "dist/$(APNAME) 预告.mp4"

.PHONY: notarize
notarize: app ## Notarize + staple $DMG (needs APPLE_ID / APPLE_TEAM_ID / APPLE_PASSWORD)
	@if [ -z "$$APPLE_ID" ] || [ -z "$$APPLE_TEAM_ID" ] || [ -z "$$APPLE_PASSWORD" ]; then \
		echo "notarize: skipped (set APPLE_ID, APPLE_TEAM_ID, APPLE_PASSWORD to notarize)"; \
		exit 0; \
	fi
	@test -f "$(DMG)" || { echo "notarize: build the dmg first (make dmg)"; exit 1; }
	xcrun notarytool submit "$(DMG)" --apple-id "$$APPLE_ID" --team-id "$$APPLE_TEAM_ID" \
		--password "$$APPLE_PASSWORD" --wait
	xcrun stapler staple "$(DMG)"
	@echo "notarize: $(DMG) is stapled"

.PHONY: release
release: dmg notarize ## app + dmg + notarize-if-possible: the whole ship line
	@echo "release: $(VERSION) -> $(DMG)"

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

.PHONY: assets
assets: ## Rebuild the atlas and the pak from the asset directory
	$(GO) run ./internal/atlasgen -src examples/topdown/assets/images/actors \
		-out examples/topdown/assets/atlas/actors.png \
		-json examples/topdown/assets/atlas/actors.json
	$(GO) run ./internal/pakgen -src examples/topdown/assets -out dist/game.pak

.PHONY: atlas
.PHONY: gltf
gltf: ## Rebuild the diorama's lantern .glb from internal/gltfmk (asset = code)
	$(GO) run ./internal/gltfmk -out examples/diorama/assets/lantern.glb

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

PLATFORMER ?= ./examples/platformer
CRATES ?= ./examples/crates
UILAB ?= ./examples/uilab
ENCHANT ?= ./examples/enchant
DIORAMA ?= ./examples/diorama

# Deterministic capture: the engine feeds the clock a constant delta, so frame N
# is always the same picture. The overlay and the HUD are off because they print
# wall-clock numbers that change on every run.
DET = FOX_DET=1 FOX_DEBUG=0 FOX_HUD=0
BASELINE_DIR ?= docs/img/baselines

.PHONY: arena
arena: ## Two-process netplay proof: `make arena` hosts; `make arena ARENA_ARGS="-join ADDR -code CODE"` joins
	$(GO) run ./cmd/fox-arena $(ARENA_ARGS)

.PHONY: run-platformer
run-platformer: ## Run the platformer demo
	$(GO) run $(PLATFORMER)

.PHONY: shot-platformer
shot-platformer: ## Capture one deterministic platformer frame into dist/capture-platformer/
	rm -rf dist/capture-platformer
	FOX_AUTO=run FOX_CAPTURE=dist/capture-platformer FOX_CAPTURE_FRAME=200 $(GO) run $(PLATFORMER)

.PHONY: run-crates
run-crates: ## Run the Box2D sandbox (F2 toggles the wireframe, R resets)
	$(GO) run $(CRATES)

.PHONY: run-uilab
run-uilab: ## Run the UI demo (tabs, sliders, toggles, confirmation dialog)
	$(GO) run $(UILAB)

.PHONY: run-enchant
run-enchant: ## Run the enchant-table demo (floating windows, slots, drag and drop)
	$(GO) run $(ENCHANT)

.PHONY: run-diorama
run-diorama: ## Run the 3D hall (orbit with a drag, zoom with the wheel)
	$(GO) run $(DIORAMA)

.PHONY: shot-diorama
shot-diorama: ## Capture the 3D hall, the title screen and a boxed exhibit
	rm -rf dist/capture-diorama
	FOX_DET=1 FOX_CAPTURE=dist/capture-diorama/hall FOX_CAPTURE_FRAME=20 $(GO) run $(DIORAMA)
	FOX_DET=1 FOX_CAPTURE=dist/capture-diorama/menu FOX_CAPTURE_FRAME=20 $(GO) run $(DIORAMA) -menu
	FOX_DET=1 FOX_CAPTURE=dist/capture-diorama/crate FOX_CAPTURE_FRAME=20 $(GO) run $(DIORAMA) -exhibit crate
	@echo "captures: dist/capture-diorama/{hall,menu,crate}/frame.png"

.PHONY: shot-crates
shot-crates: ## Capture the sandbox with the solver wireframe on
	rm -rf dist/capture-crates
	FOX_WIRE=1 FOX_CAPTURE=dist/capture-crates FOX_CAPTURE_FRAME=240 $(GO) run $(CRATES)

.PHONY: bench
bench: ## Time the rigid body backend at the engine's performance target
	$(GO) test ./pkg/physics/box2d -run XXX -bench . -benchtime 120x

.PHONY: check-windows
check-windows: ## Cross-compile and vet for Windows (build target, not a supported platform)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build ./...
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) vet ./...
	for d in platformer topdown uilab diorama enchant; do \
		GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build -o /tmp/fox-$$d.exe ./examples/$$d || exit 1; \
	done
	@echo "windows: builds, not run"

.PHONY: stability
stability: ## Every pkg/* is classified in docs/STABILITY.md
	$(GO) run ./internal/stabilitycheck

.PHONY: soak
SOAK_FRAMES ?= 3000

.PHONY: playtest
soak: headless-build ## Run every demo for a long time and fail if memory climbs
	$(GO) run ./internal/soak -frames $(SOAK_FRAMES)

playtest: ## Let the top-down demo play itself, then judge the report
	rm -rf dist/playtest
	FOX_PLAYTEST=dist/playtest FOX_PLAYTEST_FRAMES=300 FOX_NO_AUDIO=1 $(GO) run $(EXAMPLE)
	$(GO) run ./internal/playtest -in dist/playtest/playtest.json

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

.PHONY: shot-menu
shot-menu: ## Render a frame with the pause menu open (UI layer evidence)
	rm -rf dist/capture-menu
	FOX_MENU=1 FOX_CAPTURE=dist/capture-menu FOX_CAPTURE_FRAME=25 $(GO) run $(EXAMPLE)

.PHONY: shot-ui
shot-ui: ## Render the UI demo's four pages and its dialog (UI layer evidence)
	rm -rf dist/capture-ui
	FOX_DET=1 FOX_CAPTURE=dist/capture-ui/audio FOX_CAPTURE_FRAME=20 $(GO) run $(UILAB)
	FOX_DET=1 FOX_CAPTURE=dist/capture-ui/video FOX_CAPTURE_FRAME=20 $(GO) run $(UILAB) -tab 1
	FOX_DET=1 FOX_CAPTURE=dist/capture-ui/keys FOX_CAPTURE_FRAME=20 $(GO) run $(UILAB) -tab 2
	FOX_DET=1 FOX_CAPTURE=dist/capture-ui/chat FOX_CAPTURE_FRAME=20 $(GO) run $(UILAB) -tab 3
	FOX_DET=1 FOX_CAPTURE=dist/capture-ui/dialog FOX_CAPTURE_FRAME=20 $(GO) run $(UILAB) -tab 1 -modal
	@echo "shots: dist/capture-ui/{audio,video,keys,chat,dialog}/frame.png"

.PHONY: shot-enchant
shot-enchant: ## Render the enchant-table demo: table, bag, settings, light skin
	rm -rf dist/capture-enchant
	FOX_DET=1 FOX_CAPTURE=dist/capture-enchant/table FOX_CAPTURE_FRAME=20 $(GO) run $(ENCHANT)
	FOX_DET=1 FOX_CAPTURE=dist/capture-enchant/bag FOX_CAPTURE_FRAME=20 $(GO) run $(ENCHANT) -bag
	FOX_DET=1 FOX_CAPTURE=dist/capture-enchant/settings FOX_CAPTURE_FRAME=20 $(GO) run $(ENCHANT) -set
	FOX_DET=1 FOX_CAPTURE=dist/capture-enchant/light FOX_CAPTURE_FRAME=20 $(GO) run $(ENCHANT) -bag -theme light
	@echo "shots: dist/capture-enchant/{table,bag,settings,light}/frame.png"

.PHONY: shot-wall
shot-wall: ## Render a frame where the fox is stopped by a crate (walk only)
	rm -rf dist/capture-wall
	FOX_CAPTURE=dist/capture-wall FOX_CAPTURE_FRAME=70 FOX_AUTO=walk $(GO) run $(EXAMPLE)

HEADLESS ?= dist/fox-headless

.PHONY: headless-build
headless-build: ## Build the headless host into dist/fox-headless
	mkdir -p dist
	$(GO) build -o $(HEADLESS) ./cmd/fox-headless

.PHONY: headless
headless: headless-build ## Drive the headless host by hand: JSON lines on stdin (see docs/HEADLESS.md)
	@echo 'examples: {"cmd":"step","n":60}  {"cmd":"press","action":"jump"}  {"cmd":"frame","path":"dist/headless-shot"}'
	./$(HEADLESS) -game platformer -auto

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
