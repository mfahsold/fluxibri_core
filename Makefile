# Verification for a small repository with no build system.
.PHONY: test test-acp verify-local powergate plant links serve
.DEFAULT_GOAL := verify-local

PY ?= python3

test: ## Policy tests (standard library only)
	cd powergate && $(PY) -m unittest discover -s . -p "test_*.py"

test-acp: ## ACP bridge tests (standard library only)
	cd scripts/local-llm/bonsai && $(PY) -m unittest test_acp_bridge

links: ## Fail on broken relative markdown links in docs and README
	$(PY) scripts/check_links.py

powergate: ## Run the gate locally in bypass mode
	cd powergate && POWERGATE_MODE=off $(PY) server.py

plant: ## Serve a synthetic plant snapshot on :9100
	$(PY) scripts/fake_plant.py --curve 120 --pv 800

serve: ## Serve the MLX packs as an OpenAI endpoint on :8090 (foreground)
	cd scripts/local-llm/bonsai && .venv/bin/python mlx_server.py

verify-local: test test-acp links ## Everything that must pass before a commit
	@if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then \
		docker compose -f deploy/jetson/docker-compose.yml config --quiet; \
	else echo "↺ compose render skipped (docker compose not installed)"; fi
