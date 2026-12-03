# Orchestration only: each target runs the component's own checks.
.DEFAULT_GOAL := help

.PHONY: help check vault extension site site-dev sync-walletchan

help: ## List available commands
	@awk -F ':.*## ' '/^[a-z][a-z-]*:.*## / {printf "  %-16s %s\n", $$1, $$2}' Makefile

check: vault extension site ## Run every component's checks

vault: ## Desktop app: format, lint, race tests, PTY tests
	$(MAKE) -C vault check

extension: ## Extension: install, typecheck, test:sa1 (lint after ROADMAP W2)
	cd walletchan && pnpm install --frozen-lockfile && pnpm typecheck:extension \
		&& pnpm --filter @walletchan/extension test:sa1

site: ## Website: production build (after ROADMAP S1)
	@if [ -d site ]; then hugo -s site --cleanDestinationDir --gc --minify --environment production --printPathWarnings; \
	else echo "site/ not created yet (ROADMAP S1); skipping"; fi

site-dev: ## Website: local preview
	hugo serve -s site

sync-walletchan: ## Pull upstream WalletChan into walletchan/ on a new branch
	git fetch https://github.com/walletchan/walletchan.git master
	git switch -c sync/walletchan-$$(date +%Y-%m-%d)
	git subtree pull --prefix=walletchan https://github.com/walletchan/walletchan.git master --squash \
	  -m "chore(wallet): sync WalletChan to $$(git rev-parse --short FETCH_HEAD)"
