# Orchestration only: each target runs the component's own checks.
.DEFAULT_GOAL := help

.PHONY: help check vault extension extension-ci site site-dev sync-walletchan

help: ## List available commands
	@awk -F ':.*## ' '/^[a-z][a-z-]*:.*## / {printf "  %-16s %s\n", $$1, $$2}' Makefile

check: vault extension site ## Run every component's checks

vault: ## Desktop app: format, lint, race tests, PTY tests
	$(MAKE) -C vault check

extension: ## Extension: install, lint, typecheck, integration and onboarding tests
	cd walletchan && pnpm install --frozen-lockfile && pnpm lint && pnpm typecheck:extension \
		&& pnpm --filter @walletchan/extension test:sa1
	node --test walletchan/apps/extension/tests/onboarding/legacyOnboarding.test.mjs

extension-ci: extension ## Also check reproducible ZIPs, Chromium onboarding, pairing and upgrades
	bash .github/release/check-extension.sh package
	cd walletchan && pnpm --filter @walletchan/extension exec playwright install chromium
	node walletchan/apps/extension/scripts/stealthvault-onboarding-smoke.mjs
	bash .github/release/check-extension.sh pairing

site: ## Website: production build
	hugo -s site --cleanDestinationDir --gc --minify --environment production --printPathWarnings

site-dev: ## Website: local preview
	hugo serve -s site

sync-walletchan: ## Pull upstream WalletChan into walletchan/ on a new branch
	git fetch https://github.com/walletchan/walletchan.git master
	git switch -c sync/walletchan-$$(date +%Y-%m-%d)
	git subtree pull --prefix=walletchan https://github.com/walletchan/walletchan.git master --squash \
	  -m "chore(wallet): sync WalletChan to $$(git rev-parse --short FETCH_HEAD)"
