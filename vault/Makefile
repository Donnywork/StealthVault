.DEFAULT_GOAL := help

RUFF_VERSION := 0.16.2
TOOL_DIR := .tools/ruff-$(RUFF_VERSION)
RUFF := $(TOOL_DIR)/bin/ruff

# Include platform-specific Go files on either OS.
GO_FILES = find . -type d \( -name .git -o -name .tools -o -name vendor \) -prune -o -type f -name '*.go'

.PHONY: help check build fmt fmt-check lint test test-go test-pty

help: ## List available commands
	@printf 'Usage: make <command>\n\n'
	@awk -F ':.*## ' '/^[a-z][a-z-]*:.*## / {printf "  %-10s %s\n", $$1, $$2}' Makefile

# Pass the directory to the shell as a literal path, including dollar signs.
export OUT_DIR
build: override OUT_DIR := $(value OUT_DIR)
build: ## Build localvault and lvtool (optional: OUT_DIR=path)
	@sh scripts/build.sh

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
	go test -race ./...

test-pty:
	python3 tests/tui_pty.py

$(RUFF):
	python3 -m pip install --only-binary=:all: --target $(TOOL_DIR) ruff==$(RUFF_VERSION)
