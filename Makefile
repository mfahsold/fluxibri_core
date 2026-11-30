# Verification and operations for a small repository with no build system.
.PHONY: test test-tools test-acp verify-local powergate plant plant-day agent links serve serve-gate doctor \
        setup status start stop uninstall config check-exporter

.DEFAULT_GOAL := verify-local

PY ?= python3

test: ## Gate tests: policy, configuration, HTTP (standard library only)
	cd powergate && $(PY) -m unittest discover -s . -p "test_*.py"

test-tools: ## Script tests: exporter contract (standard library only)
	$(PY) -m unittest discover -s scripts -p "test_*.py"

test-acp: ## ACP bridge tests (standard library only)
	cd scripts/local-llm/bonsai && $(PY) -m unittest test_acp_bridge

links: ## Fail on links to missing files or headings
	$(PY) scripts/check_links.py

setup: ## Install venv, dependencies and the LaunchAgent, then start it
	$(PY) scripts/setup.py --install

status: ## Report what the workstation install is missing
	$(PY) scripts/setup.py --check

start: ## Start the model server via launchd
	$(PY) scripts/setup.py --start

stop: ## Stop the model server
	$(PY) scripts/setup.py --stop

uninstall: ## Remove the LaunchAgent; venv and weights stay
	$(PY) scripts/setup.py --uninstall

config: ## Validate the gate configuration (ENV_FILE=powergate.env)
	$(PY) powergate/server.py --check $(if $(ENV_FILE),--env-file $(ENV_FILE))

powergate: ## Run the gate locally in bypass mode
	cd powergate && POWERGATE_MODE=off $(PY) server.py

plant: ## Serve a synthetic plant snapshot on :9100
	$(PY) scripts/fake_plant.py --curve 120 --pv 800

plant-day: ## One simulated household-day on :9123 (24 h in 48 s, by seed)
	$(PY) scripts/plant_sim.py --speed 1800 --seed 7 --front-at 13

agent: ## Run the ambient agent (FLUXIBRI_URL=..., TASKS=tasks)
	$(PY) scripts/agent_loop.py --url $(or $(FLUXIBRI_URL),http://127.0.0.1:8090) --tasks $(or $(TASKS),tasks)

check-exporter: ## Validate a real exporter (URL=http://host:9100/energy)
	$(PY) scripts/exporter_check.py --url "$(URL)"

doctor: ## Check the running chain; DOCTOR_ARGS=--acp also sends a real prompt
	$(PY) scripts/doctor.py $(DOCTOR_ARGS)

serve-gate: ## Workstation gate in front of the model server (:8091 -> :8090)
	ENERGY_ENDPOINT=$${ENERGY_ENDPOINT:-http://127.0.0.1:9100/energy} \
	UPSTREAM_BASE=$${UPSTREAM_BASE:-http://127.0.0.1:8090/v1} \
	POWERGATE_PORT=$${POWERGATE_PORT:-8091} $(PY) powergate/server.py

serve: ## Serve the MLX packs as an OpenAI endpoint on :8090 (foreground)
	cd scripts/local-llm/bonsai && .venv/bin/python mlx_server.py

verify-local: test test-tools test-acp links ## Everything that must pass before a commit
