.DEFAULT_GOAL := help

# Use the same system webview for checks, PTY subprocesses and desktop builds.
ifeq ($(shell go env GOHOSTOS),linux)
ifeq ($(filter -tags%,$(GOFLAGS)),)
export GOFLAGS := $(strip $(GOFLAGS) -tags=gtk3)
endif
endif

# Go 1.27 requires macOS 13. Match cgo objects and the final Wails link.
ifeq ($(or $(GOOS),$(shell go env GOOS)),darwin)
macos_min_flag := -mmacosx-version-min=13.0
build release-gui test-go test-window: export CGO_CFLAGS := $(or $(CGO_CFLAGS),$(shell go env CGO_CFLAGS)) $(macos_min_flag)
macos_ldflags := -extldflags=$(macos_min_flag)
macos_go_link := -ldflags=$(macos_ldflags)
release-gui: release_platform_ldflags := $(macos_ldflags)
endif

RUFF_VERSION := 0.16.2
TOOL_DIR := .tools/ruff-$(RUFF_VERSION)
RUFF := $(TOOL_DIR)/bin/ruff

# Include platform-specific Go files on either OS.
GO_FILES = find . -type d \( -name .git -o -name .tools -o -name vendor \) -prune -o -type f -name '*.go'

.PHONY: help check build release release-gui release-nogui fmt fmt-check lint test test-go test-pty test-window

help: ## List available commands
	@printf 'Usage: make <command>\n\n'
	@awk -F ':.*## ' '/^[a-z][a-z-]*:.*## / {printf "  %-10s %s\n", $$1, $$2}' Makefile

# Pass the directory to the shell as a literal path, including dollar signs.
export OUT_DIR
build: override OUT_DIR := $(value OUT_DIR)
build: ## Build svault and lvtool (optional: OUT_DIR=path)
	@sh scripts/build.sh "$(macos_ldflags)"

release: release-gui release-nogui ## Build both release binaries for the host platform

release-gui release-nogui: override OUT_DIR := $(value OUT_DIR)
release-gui release-nogui: export VERSION ?= $(shell git describe --tags --match 'vault-v*' --always --dirty)
release_vcs := true
release-nogui: release_vcs := false
release_flags = -trimpath -buildvcs=$(release_vcs) -ldflags "$(strip $(release_platform_ldflags) -s -w) -X main.version=$${VERSION:?missing release version} -X github.com/Donnywork/localvault/internal/chromereg.buildExtensionID=$${WALLET_EXTENSION_ID:-}"
release_dir = $${OUT_DIR:-dist}/$$(go env GOOS)-$$(go env GOARCH)

ifeq ($(or $(GOOS),$(shell go env GOOS)),windows)
release-gui: ## Build the desktop binary with its console launcher
	python3 scripts/build_windows.py "$(release_dir)/svault.exe" "$${WALLET_EXTENSION_ID:-}"
else
release-gui: ## Build the native desktop binary
	CGO_ENABLED=1 go build -tags production,gtk3 $(release_flags) -o "$(release_dir)/svault" .
endif

release-nogui: ## Build the terminal binary (supports GOOS and GOARCH)
	CGO_ENABLED=0 go build -tags nogui $(release_flags) -o "$(release_dir)/svault-nogui$$(go env GOEXE)" .

.PHONY: package package-signed
package package-signed: export VERSION := $(value VERSION)
package package-signed: override OUT_DIR := $(value OUT_DIR)
package: ## Package the native desktop candidate (VERSION=X.Y.Z)
	python3 scripts/package.py

package-signed: ## Package and verify a signed release on its native OS (VERSION=X.Y.Z)
	python3 scripts/package.py --signed

check: fmt-check lint test ## Run the same checks as CI

fmt: $(RUFF) ## Format Go and Python files
	$(GO_FILES) -exec gofmt -w {} +
	$(RUFF) check --select I --fix .
	$(RUFF) format .

fmt-check: $(RUFF) ## Check formatting without rewriting files
	@files="$$($(GO_FILES) -exec gofmt -l {} +)" || exit 1; \
	if [ -n "$$files" ]; then printf 'Run make fmt to format:\n%s\n' "$$files"; exit 1; fi
	$(RUFF) format --check .

lint: $(RUFF) ## Run Go and Python lint checks and verify module metadata
	go vet ./...
	go mod tidy -diff
	$(RUFF) check .

test: test-go test-pty ## Run Go race tests and interactive terminal tests

test-go:
	go test $(macos_go_link) -race ./...

test-window: ## Exercise the native window and browser relay in a desktop session
	go test $(macos_go_link) -tags production,gtk3 -c -o .tools/svault-window-check$(shell go env GOEXE) ./internal/gui
	cd internal/gui && SVAULT_TEST_WINDOW=1 python3 ../../tests/offline_sockets.py ../../.tools/svault-window-check$(shell go env GOEXE) -test.v -test.count=1 -test.run '^(TestNativeWindow|TestBrowserReviewLifecycle)$$'

test-pty:
	python3 tests/tui_pty.py

$(RUFF):
	python3 -m pip install --only-binary=:all: --target $(TOOL_DIR) ruff==$(RUFF_VERSION)

.PHONY: gui-bundle gui-check
gui-bundle: ## Rebuild the embedded desktop script
	cd internal/gui/web && go run github.com/evanw/esbuild/cmd/esbuild@v0.28.0 app.ts --bundle --target=es2020 --outfile=app.js

gui-check: gui-bundle ## Verify the TypeScript and committed desktop bundle
	cd internal/gui/web && npm ci --ignore-scripts && npm run typecheck
	node --test internal/gui/testdata/*.test.mjs
	git diff --exit-code -- internal/gui/web/app.js
