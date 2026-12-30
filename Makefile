# Verification and operations for a small repository with no build system.
.PHONY: help theme theme-check demo-window demo-hold ask test test-tools test-session test-acp strings verify verify-local verify-rust verify-lean verify-voice verify-native native-client voice-client setup-voice voice talk \
        powergate plant plant-day agent links ports serve-gate doctor doctor-dev \
        dev-on dev-off dev-status stats routing-report placement release-audit \
        app config check-exporter up down \
        install-jetson install-pi install-pi-worker install-t14s install-fluxibri-server install-edgeever nodes fleet build-hexagon build-linux-arm64 memory memory-consolidate memory-report kv-gate rust-gate rust-gate-debug on-demand-rust energy-exporter

.DEFAULT_GOAL := help
RUN := .run

PY ?= python3
LEAN ?= lean

# Keep AF_UNIX test sockets below macOS's 104-byte sun_path limit when a
# caller or sandbox exports a deeply nested TMPDIR.
ifneq ($(shell test $$(printf '%s' "$$TMPDIR" | wc -c) -gt 48 -a -d /tmp && echo 1),)
export TMPDIR := /tmp
endif

help: ## Show this list
	@grep -hE '^[a-z0-9-]+:.*?## ' $(MAKEFILE_LIST) \
	  | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

demo-hold: ## Steady test sun: PV 1430 W, frozen (BIND=0.0.0.0 exposes it to LAN peers too)
	@mkdir -p $(RUN)
	@pkill -f "plant_sim.py --port 9123" 2>/dev/null || true; sleep 1
	@$(PY) scripts/plant_sim.py --port 9123 --bind $(or $(BIND),127.0.0.1) --speed 0 --seed 7 --start-hour 12 --start-soc 92 --peak-pv 1500 > $(RUN)/plant.log 2>&1 & echo $$! > $(RUN)/plant.pid
	@sleep 2; curl -s http://127.0.0.1:9123/energy | $(PY) -c "import json,sys; d=json.load(sys.stdin); print('Plant: PV %.0f W, load %.0f W, battery %.0f %%' % (d['pv_w'], d['load_w'], d['battery_soc']))"
	@curl -s -m 2 http://127.0.0.1:8091/power | $(PY) -c "import json,sys; d=json.load(sys.stdin); v=d.get('voice') or {}; print('Gate: voice', 'OPEN' if v.get('allowed') else 'closed (' + str(v.get('reason')) + ')')"

demo-window: ## Moving test day: 11:00, full battery, full day in 30 min (shows evening refusal too)
	@mkdir -p $(RUN)
	@pkill -f "plant_sim.py --port 9123" 2>/dev/null || true; sleep 1
	@$(PY) scripts/plant_sim.py --port 9123 --speed 48 --seed 7 --start-hour 11 --start-soc 92 --peak-pv 1500 > $(RUN)/plant.log 2>&1 & echo $$! > $(RUN)/plant.pid
	@sleep 2; curl -s http://127.0.0.1:9123/energy | $(PY) -c "import json,sys; d=json.load(sys.stdin); print('Plant: PV %.0f W, load %.0f W, battery %.0f %%' % (d['pv_w'], d['load_w'], d['battery_soc']))"
	@curl -s -m 2 http://127.0.0.1:8091/power | $(PY) -c "import json,sys; d=json.load(sys.stdin); v=d.get('voice') or {}; print('Gate: voice', 'OPEN' if v.get('allowed') else 'closed (' + str(v.get('reason')) + ')')"

up: ## Plant simulator + Rust workstation gate, backgrounded (logs in .run/)
	@mkdir -p $(RUN)
	@cargo build --locked --release --manifest-path rust-gate/Cargo.toml > $(RUN)/rust-gate-build.log 2>&1 || { tail -20 $(RUN)/rust-gate-build.log; exit 1; }
	@cargo build --locked --release --manifest-path workers/on-demand-rust/Cargo.toml > $(RUN)/on-demand-build.log 2>&1 || { tail -20 $(RUN)/on-demand-build.log; exit 1; }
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
	  build/cargo.noindex/release/fluxibri-gate --production --bind 127.0.0.1 --port 8091 > $(RUN)/gate.log 2>&1 & \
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
install-fluxibri-server: ## Update the ROCm GPU server worker (optional HOST, KEY, DRY=1, RESTART=1)
install-jetson install-pi install-pi-worker install-t14s install-fluxibri-server:
	bash scripts/install_remote.sh --device "$(@:install-%=%)" $(if $(HOST),--host "$(HOST)") \
	  $(if $(KEY),--key "$(KEY)") $(if $(filter 1,$(DRY)),--dry-run) $(if $(filter 1,$(DIRTY)),--allow-dirty) \
	  $(if $(filter 1,$(RESTART)),--restart)

install-edgeever: ## Guided EdgeEver workspace installer (DEVICE=..., HOST=..., DRY=1, INSTALL_DOCKER=1, LOCAL=1)
	$(PY) scripts/install_edgeever.py $(if $(DEVICE),--device "$(DEVICE)") $(if $(HOST),--host "$(HOST)") \
	  $(if $(KEY),--key "$(KEY)") $(if $(MEM),--memory-limit "$(MEM)") \
	  $(if $(filter 1,$(LOCAL)),--local) $(if $(filter 1,$(DRY)),--dry-run) \
	  $(if $(filter 1,$(INSTALL_DOCKER)),--install-docker)

nodes: ## Guided node onboarding and rollout menu
	$(PY) scripts/onboard_node.py

fleet: ## Live hardware & service inventory across all configured nodes
	$(PY) -m fluxibri.fleet

build-hexagon: ## Cross-build llama.cpp Hexagon backend; push (HOST=user@host) or build only (PUSH=0)
	$(if $(HOST),HOST="$(HOST)",) $(if $(PUSH),PUSH="$(PUSH)",) bash scripts/build_hexagon.sh

ask: ## Ask a question: make ask Q="What is the plan?" (MOD=... forces a model, URL=... sets the gate)
	@$(PY) harness/ask.py $(if $(URL),--url $(URL)) $(if $(MOD),--model "$(MOD)") $(if $(T),--timeout $(T)) "$(Q)"

test: ## Gate tests: Rust Powergate unit, HTTP, and golden contract suites
	cargo test --locked --manifest-path rust-gate/Cargo.toml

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

verify-lean: ## Check Lean admission, memory, swarm, receipt, and fleet proofs against Rust & Python
	$(PY) -m verification.check_powergate --lean "$(LEAN)"
	$(PY) -m verification.check_memory --lean "$(LEAN)"
	$(PY) -m verification.check_swarm --lean "$(LEAN)"
	$(PY) -m verification.check_receipt_work --lean "$(LEAN)"
	$(PY) -m verification.check_tool_access --lean "$(LEAN)"
	$(PY) -m verification.check_fleet_dispatch --lean "$(LEAN)"
	$(PY) -m verification.check_artifact_promotion --lean "$(LEAN)"

voice: ## Start Fluxibri Voice through the shared session service
	$(PY) bin/fluxibri.py voice

talk: voice ## Compatibility alias for voice

verify-voice: ## Fluxibri Voice runtime tests and imports
	$(MAKE) -C voice verify

voice-client: ## Build the native Fluxibri Voice CLI
	$(MAKE) -C voice client-build

setup-voice: ## Python environment for Fluxibri Voice (no model download)
	$(PY) scripts/setup_voice.py

theme: ## Regenerate the shared Minimalist Studio Glossy theme (site CSS tokens + Rust/Swift constants)
	$(PY) scripts/gen_theme.py

theme-check: ## Fail when the generated theme is stale
	$(PY) scripts/gen_theme.py --check

strings: ## Check English display copy in Python, Swift and Pi chat
	$(PY) scripts/check_strings.py

links: ## Fail on links to missing files or headings
	$(PY) scripts/check_links.py

ports: ## Check documented ports, host profiles and the Pi proxy path
	$(PY) scripts/check_ports.py

app: ## Build the menu-bar app into ~/Applications
	$(PY) scripts/build_app.py --install

config: ## Validate the gate configuration (ENV_FILE=powergate.env)
	cargo build --locked --manifest-path rust-gate/Cargo.toml
	build/cargo.noindex/debug/fluxibri-gate --check $(if $(ENV_FILE),--env $(ENV_FILE))

dev-on: ## Temporarily generous development energy (120-minute voice grants)
	$(PY) scripts/setup.py --dev-on

dev-off: ## Restore the gate mode and policy from before dev-on
	$(PY) scripts/setup.py --dev-off

dev-status: ## Show whether development energy is active
	$(PY) scripts/setup.py --dev-status

powergate: ## Run the Rust Powergate locally in bypass mode
	cargo build --locked --release --manifest-path rust-gate/Cargo.toml
	POWERGATE_MODE=off build/cargo.noindex/release/fluxibri-gate --production --bind 127.0.0.1 --port 8091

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

doctor-dev: rust-gate-debug ## Check an isolated local chain with simulated power and a fixture worker
	$(PY) -m unittest discover -s tests/session -p test_user_journeys.py -k test_development_chain -v

serve-gate: ## Rust Powergate in front of the model server (:8091 -> :8090)
	cargo build --locked --release --manifest-path rust-gate/Cargo.toml
	ENERGY_ENDPOINT=$${ENERGY_ENDPOINT:-http://127.0.0.1:9100/energy} \
	UPSTREAM_BASE=$${UPSTREAM_BASE:-http://127.0.0.1:8090/v1} \
	POWERGATE_PORT=$${POWERGATE_PORT:-8091} \
	build/cargo.noindex/release/fluxibri-gate --production --bind 127.0.0.1 --port $${POWERGATE_PORT:-8091}

rust-gate-debug: ## Build debug Rust Powergate binary for local tests and CLI checks
	cargo build --locked --manifest-path rust-gate/Cargo.toml

verify-rust: ## Run Rust Powergate, on-demand worker proxy, and energy exporter tests
	cargo test --locked --manifest-path rust-gate/Cargo.toml
	cargo test --locked --manifest-path workers/on-demand-rust/Cargo.toml
	cargo test --locked --manifest-path bridges/energy-exporter-rust/Cargo.toml

verify-local: rust-gate-debug verify-rust test-tools test-session test-acp theme-check strings links ports ## Everything that must pass before a commit

verify: verify-local verify-voice voice-client ## Full checkout verification on the Mac


release: verify-local rust-gate on-demand-rust ## Verify, build, push, and roll out to all configured nodes
	git push origin HEAD
	@for dev in jetson pi pi-worker t14s fluxibri-server; do \
	  make install-$$dev RESTART=1 || echo "unreachable: $$dev"; \
	done
	make release-audit
	make doctor

rust-gate: ## Build the production Rust Powergate
	cargo build --locked --release --manifest-path rust-gate/Cargo.toml

on-demand-rust: ## Build the Rust on-demand worker proxy and Axera vision worker
	cargo build --locked --release --manifest-path workers/on-demand-rust/Cargo.toml

energy-exporter: ## Build the bare-metal Rust /energy v2 renewable-grid exporter
	cargo build --locked --release --manifest-path bridges/energy-exporter-rust/Cargo.toml

build-linux-arm64: ## Cross-build static bare-metal Linux ARM64 worker and control binaries
	bash scripts/build_linux_arm64.sh
