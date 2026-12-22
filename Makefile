# Verification and operations for a small repository with no build system.
.PHONY: help demo-window demo-hold ask test test-tools test-session test-acp strings verify verify-local verify-rust verify-lean verify-voice verify-native native-client voice-client setup-voice verify-guenther guenther-client setup-guenther voice talk \
        powergate plant plant-day agent links ports serve serve-gate doctor doctor-dev \
        dev-on dev-off dev-status stats routing-report placement release-audit \
        setup app status start stop uninstall config check-exporter up down \
        install-jetson install-pi install-pi-worker install-t14s fleet build-hexagon memory memory-consolidate memory-report kv-gate

.DEFAULT_GOAL := help
RUN := .run

PY ?= python3
LEAN ?= lean

help: ## Show this list
	@grep -hE '^[a-z0-9-]+:.*?## ' $(MAKEFILE_LIST) \
	  | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

demo-hold: ## Stabile Testsonne: PV 1430 W, eingefroren (BIND=0.0.0.0 macht sie auch den Nachbarn sichtbar)
	@mkdir -p $(RUN)
	@pkill -f "plant_sim.py --port 9123" 2>/dev/null || true; sleep 1
	@$(PY) scripts/plant_sim.py --port 9123 --bind $(or $(BIND),127.0.0.1) --speed 0 --seed 7 --start-hour 12 --start-soc 92 --peak-pv 1500 > $(RUN)/plant.log 2>&1 & echo $$! > $(RUN)/plant.pid
	@sleep 2; curl -s http://127.0.0.1:9123/energy | $(PY) -c "import json,sys; d=json.load(sys.stdin); print('Anlage: PV %.0f W, Last %.0f W, Batterie %.0f %%' % (d['pv_w'], d['load_w'], d['battery_soc']))"
	@curl -s -m 2 http://127.0.0.1:8091/power | $(PY) -c "import json,sys; d=json.load(sys.stdin); v=d.get('voice') or {}; print('Tor: voice', 'FREI' if v.get('allowed') else 'zu (' + str(v.get('reason')) + ')')"

demo-window: ## Wandernder Testtag: 11 Uhr, volle Batterie, Tag in 30 min (zeigt auch die Verweigerung am Abend)
	@mkdir -p $(RUN)
	@pkill -f "plant_sim.py --port 9123" 2>/dev/null || true; sleep 1
	@$(PY) scripts/plant_sim.py --port 9123 --speed 48 --seed 7 --start-hour 11 --start-soc 92 --peak-pv 1500 > $(RUN)/plant.log 2>&1 & echo $$! > $(RUN)/plant.pid
	@sleep 2; curl -s http://127.0.0.1:9123/energy | $(PY) -c "import json,sys; d=json.load(sys.stdin); print('Anlage: PV %.0f W, Last %.0f W, Batterie %.0f %%' % (d['pv_w'], d['load_w'], d['battery_soc']))"
	@curl -s -m 2 http://127.0.0.1:8091/power | $(PY) -c "import json,sys; d=json.load(sys.stdin); v=d.get('voice') or {}; print('Tor: voice', 'FREI' if v.get('allowed') else 'zu (' + str(v.get('reason')) + ')')"

up: ## Plant simulator + workstation gate, backgrounded (logs in .run/)
	@mkdir -p $(RUN)
	@if curl -s -m 1 http://127.0.0.1:9123/energy | grep -q .; then \
	  echo "plant already answering on :9123"; elif [ -f $(RUN)/plant.pid ] && kill -0 $$(cat $(RUN)/plant.pid) 2>/dev/null; then \
	  echo "plant already running ($$(cat $(RUN)/plant.pid))"; else \
	  $(PY) scripts/plant_sim.py --speed 1800 --seed 7 --front-at 13 > $(RUN)/plant.log 2>&1 & \
	  echo $$! > $(RUN)/plant.pid; echo "plant_sim :9123 ($$!)"; fi
	@if curl -s -m 1 http://127.0.0.1:8091/power | grep -q .; then \
	  echo "gate already answering on :8091"; elif [ -f $(RUN)/gate.pid ] && kill -0 $$(cat $(RUN)/gate.pid) 2>/dev/null; then \
	  echo "gate already running ($$(cat $(RUN)/gate.pid))"; else \
	  ENERGY_ENDPOINT=http://127.0.0.1:9123/energy \
	  UPSTREAM_BASE=$${UPSTREAM_BASE:-http://127.0.0.1:8090/v1} \
	  POWERGATE_PORT=8091 $(PY) powergate/server.py > $(RUN)/gate.log 2>&1 & \
	  echo $$! > $(RUN)/gate.pid; echo "gate :8091 ($$!)"; fi
	@sleep 1; curl -s -m 2 http://127.0.0.1:8091/power | head -c 120; echo

down: ## Stop what `make up` started
	@for name in plant gate; do \
	  if [ -f $(RUN)/$$name.pid ]; then kill $$(cat $(RUN)/$$name.pid) 2>/dev/null && echo "stopped $$name"; rm -f $(RUN)/$$name.pid; fi; done

memory: ## Report the harness memory (MEMORY_DIR=...)
	@$(PY) scripts/doctor.py --memory-dir $(or $(MEMORY_DIR),tasks/memory) 2>/dev/null || true

release-audit: ## Compare each host's deployed commit with this checkout
	$(PY) scripts/release_audit.py

stats: ## Statistics from the installed system's own logs (SINCE=24h, JSON=1)
	$(PY) scripts/stats.py $(if $(SINCE),--since $(SINCE),) $(if $(JSON),--json,)

routing-report: ## Calibrate model choice from feedback labels (WRITE=1 stores it)
	$(PY) scripts/routing_report.py $(if $(WRITE),--write,)

placement: ## Plan where functions should run (MANIFEST=..., default the example)
	$(PY) scripts/placement_report.py $(or $(MANIFEST),deploy/placement.example.json)

memory-consolidate: ## Merge exact duplicate facts and compact old episodes (archive kept)
	$(PY) -c "import sys; sys.path.insert(0, 'harness'); from memory import Memory, default_dir; print(Memory(default_dir()).consolidate())"

memory-report: ## Separate memory numbers (PID=1234, repeat PID for more)
	$(PY) scripts/memory_report.py $(foreach pid,$(PID),--pid $(pid))

kv-gate: ## Exactness gate for KV/quant (MODEL=... PANEL=... BASELINE=... [RECORD=1])
	$(PY) scripts/quality_gate.py --model "$(MODEL)" --panel "$(PANEL)" \
	  $(if $(URL),--url "$(URL)",) \
	  $(if $(RECORD),--record "$(BASELINE)",--check "$(BASELINE)")

install-jetson: ## Update the Jetson CUDA worker (optional HOST, KEY, DRY=1, RESTART=1)
install-pi: ## Update the Pi vision worker (optional HOST, KEY, DRY=1, RESTART=1)
install-pi-worker: ## Update the second Pi's checkout (optional HOST, KEY, DRY=1)
install-t14s: ## Update the T14s Hexagon worker (optional HOST, KEY, DRY=1, RESTART=1)
install-jetson install-pi install-pi-worker install-t14s:
	bash scripts/install_remote.sh --device "$(@:install-%=%)" $(if $(HOST),--host "$(HOST)") \
	  $(if $(KEY),--key "$(KEY)") $(if $(filter 1,$(DRY)),--dry-run) $(if $(filter 1,$(DIRTY)),--allow-dirty) \
	  $(if $(filter 1,$(RESTART)),--restart)

fleet: ## Live hardware & service inventory across all configured nodes
	$(PY) -m fluxibri.fleet

build-hexagon: ## Cross-build llama.cpp Hexagon backend; push (HOST=user@host) or build only (PUSH=0)
	$(if $(HOST),HOST="$(HOST)",) $(if $(PUSH),PUSH="$(PUSH)",) bash scripts/build_hexagon.sh

ask: ## Frage stellen: make ask Q="Was ist der Plan?" (MOD=… erzwingt ein Modell, URL=… das Tor)
	@$(PY) harness/ask.py $(if $(URL),--url $(URL)) $(if $(MOD),--model "$(MOD)") $(if $(T),--timeout $(T)) "$(Q)"

test: ## Gate tests: policy, configuration, HTTP (standard library only)
	cd powergate && $(PY) -m unittest discover -s . -p "test_*.py"

test-tools: ## Harness + script tests: scheduler, memory, front doors, exporter
	$(PY) -m unittest discover -s harness -p "test_*.py"
	$(PY) -m unittest discover -s scripts -p "test_*.py"
	$(PY) -m unittest discover -s bridges/browser -p "test_*.py"

test-session: ## Fluxibri session service, API, and user configuration tests
	$(PY) -m unittest discover -s tests/session -p "test_*.py"

test-acp: ## ACP bridge tests (standard library only)
	cd bridges/acp && $(PY) -m unittest test_bridge

native-client: ## Build the optional Rust status and MCP client on macOS or Linux
	cargo build --locked --release --manifest-path clients/control/Cargo.toml --target-dir build/control-rust

verify-native: ## Verify the shared Rust socket client and MCP stdio protocol
	cargo test --locked --manifest-path clients/control/Cargo.toml

verify-lean: ## Check Lean admission, memory, swarm and receipt proofs against Python
	$(PY) -m verification.check_powergate --lean "$(LEAN)"
	$(PY) -m verification.check_memory --lean "$(LEAN)"
	$(PY) -m verification.check_swarm --lean "$(LEAN)"
	$(PY) -m verification.check_receipt_work --lean "$(LEAN)"
	$(PY) -m verification.check_tool_access --lean "$(LEAN)"
	$(PY) -m verification.check_fleet_dispatch --lean "$(LEAN)"

voice: ## Start Fluxibri Voice through the shared session service
	$(PY) bin/fluxibri.py voice

talk: voice ## Compatibility alias for voice

verify-voice: ## Fluxibri Voice runtime tests and imports
	$(MAKE) -C voice verify

voice-client: ## Build the native Fluxibri Voice CLI
	$(MAKE) -C voice client-build

setup-voice: ## Python environment for Fluxibri Voice (no model download)
	$(PY) scripts/setup_voice.py

# Temporary compatibility aliases for earlier public make targets.
verify-guenther: verify-voice ## Deprecated alias; use verify-voice

guenther-client: voice-client ## Deprecated alias; use voice-client

setup-guenther: setup-voice ## Deprecated alias; use setup-voice

strings: ## Check English display copy in Python, Swift and Pi chat
	$(PY) scripts/check_strings.py

links: ## Fail on links to missing files or headings
	$(PY) scripts/check_links.py

ports: ## Fail when a tracked unit binds a port missing from architecture.md
	$(PY) scripts/check_ports.py

setup: ## Install venv, dependencies and the LaunchAgent, then start it
	$(PY) scripts/setup.py --install

app: ## Build the menu-bar app into ~/Applications
	$(PY) scripts/build_app.py --install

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

dev-on: ## Temporarily generous development energy (120-minute voice grants)
	$(PY) scripts/setup.py --dev-on

dev-off: ## Restore the gate mode and policy from before dev-on
	$(PY) scripts/setup.py --dev-off

dev-status: ## Show whether development energy is active
	$(PY) scripts/setup.py --dev-status

powergate: ## Run the gate locally in bypass mode
	cd powergate && POWERGATE_MODE=off $(PY) server.py

plant: ## Serve a synthetic plant snapshot on :9100
	$(PY) scripts/fake_plant.py --curve 120 --pv 800

plant-day: ## One simulated household-day on :9123 (24 h in 48 s, by seed)
	$(PY) scripts/plant_sim.py --speed 1800 --seed 7 --front-at 13

agent: ## Run the ambient agent (FLUXIBRI_URL=..., TASKS=tasks)
	$(PY) harness/scheduler.py $(if $(FLUXIBRI_URL),--url "$(FLUXIBRI_URL)",) $(if $(TASKS),--tasks "$(TASKS)",) $(if $(MEMORY_DIR),--memory-dir "$(MEMORY_DIR)",)

check-exporter: ## Validate a real exporter (URL=http://host:9100/energy)
	$(PY) scripts/exporter_check.py --url "$(URL)"

doctor: ## Check the running chain; DOCTOR_ARGS=--acp also sends a real prompt
	$(PY) scripts/doctor.py $(DOCTOR_ARGS)

doctor-dev: ## Check an isolated local chain with simulated power and a fixture worker
	$(PY) -m unittest discover -s tests/session -p test_user_journeys.py -k test_development_chain -v

serve-gate: ## Workstation gate in front of the model server (:8091 -> :8090)
	ENERGY_ENDPOINT=$${ENERGY_ENDPOINT:-http://127.0.0.1:9100/energy} \
	UPSTREAM_BASE=$${UPSTREAM_BASE:-http://127.0.0.1:8090/v1} \
	POWERGATE_PORT=$${POWERGATE_PORT:-8091} $(PY) powergate/server.py

serve: ## Serve the MLX packs as an OpenAI endpoint on :8090 (foreground)
	cd workers/apple-text && .venv/bin/python server.py

verify-rust: ## Run the experimental Rust gate tests and Python parity checks
	cargo test --locked --manifest-path rust-gate/Cargo.toml

verify-local: test test-tools test-session test-acp verify-rust strings links ports ## Everything that must pass before a commit

verify: verify-local verify-voice voice-client ## Full checkout verification on the Mac


release: verify-local ## Verify, push, and roll out to all configured nodes
	git push origin HEAD
	@for dev in jetson pi pi-worker t14s; do \
	  make install-$$dev RESTART=1 || echo "unreachable: $$dev"; \
	done
	make release-audit
	make doctor

rust-gate: ## Build the Rust Powergate (experimental)
	cargo build --locked --release --manifest-path rust-gate/Cargo.toml
