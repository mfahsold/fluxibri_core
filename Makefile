# Verification for a small repository with no build system.
.PHONY: test verify-local powergate links
.DEFAULT_GOAL := verify-local

PY ?= python3

test: ## Policy tests (standard library only)
	cd powergate && $(PY) -m unittest discover -s . -p "test_*.py"

links: ## Fail on broken relative markdown links in docs and README
	$(PY) scripts/check_links.py

powergate: ## Run the gate locally in bypass mode
	cd powergate && POWERGATE_MODE=off $(PY) server.py

verify-local: test links ## Everything that must pass before a commit
	@if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then \
		docker compose -f deploy/jetson/docker-compose.yml config --quiet; \
	else echo "↺ compose render skipped (docker compose not installed)"; fi
