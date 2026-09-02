# -------------------------------
# Global Setup
# -------------------------------

-include .env
export

GOPATH := $(shell go env GOPATH)
	export PATH := $(PATH):$(GOPATH)/bin
.DEFAULT_GOAL := all

# Registry defaults for developer DX (align with deploy/k3s)
REGISTRY_TLS ?= registry.registry.svc.cluster.local:5000
REGISTRY_DNS ?= registry.registry.svc.cluster.local:5000
REGISTRY_IP  ?= registry.registry.svc.cluster.local:5000

	KUSTOMIZE ?= kustomize
	KUSTOMIZE_FLAGS ?= --load-restrictor=LoadRestrictionsNone
	KUBECONFORM ?= kubeconform
	KUBECONFORM_FLAGS ?= -summary -ignore-missing-schemas
	ENSURE_KUSTOMIZE_TOOLS ?= scripts/install/install_kustomize_tools.sh

# -------------------------------
# Convenience-Targets
# -------------------------------

fmt:
	goimports -w $$(go list ./... | grep -v /third_party/)

vet:
	@# Exclude nested modules that are managed separately (e.g., cmd/fluxibri-dashboard)
	@PKGS=$(shell go list ./... | grep -v -E '(^|/)cmd/fluxibri-dashboard$$' || true); \
	if [ -z "$$PKGS" ]; then echo "No packages to vet"; else go vet $$PKGS; fi

test: test-quick

# Default quick test packages focus on library code; override via env.
QUICK_TEST_PACKAGES ?= \
	./pkg/... \
	./cmd/...

# Optional extra packages for quick tests (space-separated)
QUICK_TEST_EXTRA_PACKAGES ?=

# Core packages for the fastest possible feedback loop
QUICK_TEST_CORE_PACKAGES = \
	./pkg/config \
	./pkg/orchestrator \
	./pkg/voice \
	./pkg/voicesvc

test-quick:
	@set -eu; \
	MODE="$${QUICKSTART_TEST_MODE:-changed}"; \
	FORCE="$${QUICK_TEST_FORCE:-0}"; \
	PHASE_ID="quicktests"; \
	if [ "$$MODE" = "core" ]; then PHASE_ID="quicktests-core"; fi; \
	STAMP="logs/.qs_$${PHASE_ID}_stamp"; \
	CHANGED=""; \
	if [ "$$MODE" = "changed" ] && [ "$$FORCE" -eq 0 ] && [ -f "$$STAMP" ]; then \
		CHANGED=$$(scripts/checks/go_pkgs_from_stamp.sh "$$STAMP" ./cmd ./pkg ./tests || true); \
	fi; \
	if [ "$$MODE" = "changed" ] && [ "$$FORCE" -eq 0 ] && [ -f "$$STAMP" ] && [ -z "$$CHANGED" ]; then \
		echo "↺ Quick tests (sources unchanged)"; \
		exit 0; \
	fi; \
	if [ "$$MODE" = "full" ]; then \
		PKGS="$(strip $(QUICK_TEST_PACKAGES))"; \
	elif [ "$$MODE" = "core" ]; then \
		PKGS="$(strip $(QUICK_TEST_CORE_PACKAGES))"; \
	elif [ -n "$$CHANGED" ]; then \
		PKGS="$$CHANGED"; \
	else \
		PKGS="$(strip $(QUICK_TEST_PACKAGES))"; \
	fi; \
	if [ -z "$$PKGS" ]; then PKGS="./pkg/... ./tests"; fi; \
	EXTRA="$(strip $(QUICK_TEST_EXTRA_PACKAGES))"; \
	if [ -n "$$EXTRA" ]; then PKGS="$$PKGS $$EXTRA"; fi; \
	PKGS=$$(echo "$$PKGS" | tr '\n' ' ' | sed -e 's/[[:space:]]\+/ /g' -e 's/^ //;s/ $$//'); \
	if [ -z "$$PKGS" ]; then \
		echo "warning: no packages selected for quick tests"; \
		exit 0; \
	fi; \
	FLAGS="$${QUICK_TEST_FLAGS:-}"; \
	FAILFAST="$${QUICKSTART_FAILFAST:-1}"; \
	if [ "$$FAILFAST" = "1" ] && ! printf '%s' "$$FLAGS" | grep -q -- '-failfast'; then \
		FLAGS="$${FLAGS:+$$FLAGS }-failfast"; \
	fi; \
	echo "▶ go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $$FLAGS $$PKGS"; \
	if [ -f "local_env/llama_env.sh" ]; then . "local_env/llama_env.sh"; fi; \
	CGO_ENABLED=$${QUICK_TEST_CGO:-0} NO_DOTENV=1 go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $$FLAGS $$PKGS; \
	mkdir -p logs; \
	date -u '+%Y-%m-%dT%H:%M:%SZ' > "$$STAMP"

# Legacy CGO tests removed - archived in archive/legacy_v1_cleanup_20251219/

test-quick-core:
	echo "▶ go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(QUICK_TEST_CORE_PACKAGES)"; \
	CGO_ENABLED=$${QUICK_TEST_CGO:-0} NO_DOTENV=1 \
		go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(QUICK_TEST_CORE_PACKAGES)

test-only:
	PACKAGES="$${GO_TEST_PACKAGES:-$(DEFAULT_GO_PACKAGES)}"; \
	echo "▶ go test -count=1 $$PACKAGES"; \
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go test -count=1 $$PACKAGES

# Legacy smoke tests removed - archived in archive/legacy_v1_cleanup_20251219/

# Run integration tests (may include CGO dependencies)
test-integration:
	@echo "Running integration tests..."
	@PKGS=$$(scripts/checks/go_changed_packages.sh); \
	if [ -z "$$PKGS" ]; then \
		echo "↺ Integration tests (no packages changed)"; \
	else \
		echo "▶ go test -tags integration -count=1 $$PKGS"; \
		go test -tags integration -count=1 $$PKGS; \
	fi

# Run all tests (unit + integration)
test-all: test-quick test-integration

# Protobuf generation
.PHONY: proto
proto:
	bash scripts/generate/generate_proto.sh

test-streaming:
	@echo "Running streaming unit tests..."
	cd cmd/api_server && go test -v -run TestStreamingContextLifetime
	@echo "Running streaming integration tests..."
	INTEGRATION_TEST=1 go test -v ./tests/integration/streaming_test.go

# Generate coverage report for all tests
cover:
	@echo "Running tests with coverage..."
	@mkdir -p logs
	@go test -tags "unit integration" ./... -coverprofile=logs/coverage.out
	@go tool cover -html=logs/coverage.out -o logs/coverage.html
	@go tool cover -func=logs/coverage.out | grep total:
	@echo "Coverage report available at logs/coverage.html"

# Quick coverage for changed packages only
cover-quick:
	@echo "Running coverage for changed packages..."
	@mkdir -p logs
	@scripts/checks/go_changed_packages.sh | xargs -I{} sh -c 'go test -tags unit {} -coverprofile=logs/coverage_$$(echo {} | tr / _).out'
	@echo "Merging coverage reports..."
	@echo "mode: set" > logs/coverage_merged.out
	@find logs -name "coverage_*.out" -exec grep -v "mode: set" {} \; >> logs/coverage_merged.out
	@go tool cover -html=logs/coverage_merged.out -o logs/coverage.html
	@go tool cover -func=logs/coverage_merged.out | grep total:
	@echo "Coverage report available at logs/coverage.html"

# Optional: verify BitNet native build if available (skips gracefully otherwise).
test-bitnet:
	@if pkg-config --exists bitnet >/dev/null 2>&1; then \
		echo "▶ running BitNet tagged build/test"; \
		CGO_ENABLED=1 NO_DOTENV=1 go test -count=1 -tags bitnet ./pkg/bitnet; \
	else \
		echo "↺ BitNet tests skipped (bitnet library not installed)"; \
	fi

# ONNX backend tests (requires ONNX Runtime 1.22.0+)
# Note: LD_LIBRARY_PATH=/usr/local/lib ensures we use the correct ONNX Runtime version
# Install with: sudo ./scripts/install_onnxruntime.sh 1.22.0
test-onnx:
	@if [ -f /usr/local/lib/libonnxruntime.so.1.22.0 ]; then \
		echo "▶ running ONNX backend tests with ONNX Runtime 1.22.0+"; \
		LD_LIBRARY_PATH=/usr/local/lib CGO_ENABLED=1 NO_DOTENV=1 \
			go test -v -tags "onnx,cgo" ./pkg/llm_service -run "^TestONNX"; \
	else \
		echo "↺ ONNX tests skipped (ONNX Runtime 1.22.0+ not installed)"; \
		echo "   Install with: sudo ./scripts/install_onnxruntime.sh 1.22.0"; \
	fi

build: build-only

build-only:
	go build -ldflags "-s -w" ./cmd/...

precommit: check-perf-consistency
	pre-commit run --files $(shell git ls-files)

.PHONY: check-perf-consistency
check-perf-consistency:
	@echo "▶ check-perf-consistency"
	@bash ./scripts/checks/check_perf_tier_consistency.sh

.PHONY: kustomize-build-dev kustomize-build-prod kustomize-lint

kustomize-build-dev:
	@$(ENSURE_KUSTOMIZE_TOOLS)
	@echo "▶ $(KUSTOMIZE) build $(KUSTOMIZE_FLAGS) deploy/k3s/overlays/dev"
	@$(KUSTOMIZE) build $(KUSTOMIZE_FLAGS) deploy/k3s/overlays/dev

.PHONY: dev-stabilize
dev-stabilize:
	@echo "▶ dev-stabilize: mirror critical images, apply DEV overlay, run smoke"
	@./scripts/ci/dev-stabilize.sh

.PHONY: check-no-localhost-registries
check-no-localhost-registries: ## Fail if 'localhost:5000' appears in non-dev deploy overlays (preflight for CI/local runs)
	@echo "▶ check-no-localhost-registries"
	@bash ./scripts/checks/no-localhost-in-overlays.sh

kustomize-build-prod:
	@$(ENSURE_KUSTOMIZE_TOOLS)
	@echo "▶ $(KUSTOMIZE) build $(KUSTOMIZE_FLAGS) deploy/k3s/overlays/prod"
	@$(KUSTOMIZE) build $(KUSTOMIZE_FLAGS) deploy/k3s/overlays/prod

kustomize-lint:
	@$(ENSURE_KUSTOMIZE_TOOLS)
	@command -v $(KUSTOMIZE) >/dev/null 2>&1 || { echo "error: kustomize not found"; exit 1; }
	@for overlay in dev prod; do \
		echo "▶ Validating $$overlay overlay"; \
		MANIFEST=$$(mktemp); \
		$(KUSTOMIZE) build $(KUSTOMIZE_FLAGS) deploy/k3s/overlays/$$overlay > $$MANIFEST; \
		if command -v $(KUBECONFORM) >/dev/null 2>&1; then \
			echo "▶ $(KUBECONFORM) $$overlay"; \
			$(KUBECONFORM) $(KUBECONFORM_FLAGS) - < $$MANIFEST; \
		else \
			echo "↺ kubeconform not installed; skipping schema validation"; \
		fi; \
		rm $$MANIFEST; \
	done

.PHONY: manifest-lint k8s-lint

manifest-lint: ## Lint K8s manifests for missing resources, imagePullPolicy, CronJob structure
	@echo "▶ manifest-lint"
	@bash scripts/checks/lint_k8s_manifests.sh

k8s-lint: kustomize-lint manifest-lint ## Combined kustomize + manifest lint

.PHONY: scan-localhost fix-localhost

scan-localhost: ## Scan current branch (vs origin/main) for non-dev localhost:5000 usages
	@echo "▶ scan-localhost: scanning deploy/k3s changes for localhost:5000 (non-dev)"
	@git diff --name-only origin/main...HEAD | grep '^deploy/k3s/' || true
	@git diff --name-only origin/main...HEAD | grep '^deploy/k3s/' | xargs -r -n1 grep -nH "localhost:5000" || echo "No non-dev localhost:5000 usages found in changed files."

fix-localhost: ## Replace non-dev localhost:5000 -> ${REGISTRY:-registry.registry.svc.cluster.local:5000} in changed deploy/k3s files and commit (single-dev helper)
	@echo "▶ fix-localhost: applying safe replacements to changed deploy/k3s files (excludes overlays/dev)";
	@bash -c '\
set -euo pipefail; \
CHANGED=$$(git diff --name-only origin/main...HEAD | grep "^deploy/k3s/" || true); \
if [ -z "$$CHANGED" ]; then echo "No changed deploy/k3s files in this branch."; exit 0; fi; \
for f in $$CHANGED; do \
  if printf "%s" "$$f" | grep -q "/overlays/dev/"; then \
    echo "skipping dev overlay: $$f"; continue; \
  fi; \
  echo "patching: $$f"; \
  sed -E "s#localhost:5000#${REGISTRY:-registry.registry.svc.cluster.local:5000}#g" "$$f" > "$$f.tmp" && mv "$$f.tmp" "$$f"; \
  git add "$$f"; \
done; \
if git diff --cached --name-only | grep -q '^deploy/k3s/'; then \
  git commit -m "fix(registry): replace non-dev localhost:5000 with REGISTRY placeholder" || true; \
  echo "Committed replacements; review and push when ready."; \
else \
  echo "No changes to commit."; \
fi'

# -------------------------------
# Cluster shutdown (ops) — safe, config-driven, dry-run first
# -------------------------------
.PHONY: shutdown-cluster-prepare shutdown-cluster-dryrun shutdown-cluster-exec check-shutdown-script

shutdown-cluster-prepare: ## Run full preflight and emit machine-readable shutdown plan (dry-run)
	@echo "▶ shutdown-cluster-prepare: preflight checks + plan (dry-run)"
	@DRY_RUN=true CONFIG_GLOBAL=deploy/k3s/config-global.yaml ./scripts/ops/safe-cluster-shutdown.sh

shutdown-cluster-dryrun: ## Quick dry-run: validate checks and print human-friendly plan
	@echo "▶ shutdown-cluster-dryrun: quick preflight (dry-run)"
	@DRY_RUN=true ./scripts/ops/safe-cluster-shutdown.sh

shutdown-cluster-exec: ## Execute cluster shutdown (REQUIRES CONFIRM=true and will attempt SSH poweroff unless NO_SSH=true). Must also set EXEC_PLAN_HASH to the `plan_hash` from the prepare step (or allow Make to reuse the most recent plan file).
	@echo "▶ shutdown-cluster-exec: executing shutdown (destructive)"
	@if [ "$${CONFIRM:-false}" != "true" ]; then echo "ERROR: CONFIRM=true is required to run destructive shutdowns"; exit 1; fi; \
	# auto-find most recent plan file in LOGDIR (convenience for interactive use)
	@PLANFILE=$$(ls -1t /tmp/safe-cluster-shutdown-logs/shutdown-plan-*.json 2>/dev/null | head -n1 || true); \
	if [ -n "$$PLANFILE" ]; then echo "Using plan file: $$PLANFILE"; export EXEC_PLAN_FILE="$$PLANFILE"; fi; \
	@EXEC_PLAN_HASH="$$EXEC_PLAN_HASH" EXEC_PLAN_FILE="$$EXEC_PLAN_FILE" DRY_RUN=false ./scripts/ops/safe-cluster-shutdown.sh

check-shutdown-script: ## Lint + dry-run smoke test for shutdown automation
	@echo "▶ check-shutdown-script: shellcheck + dry-run smoke"
	@command -v shellcheck >/dev/null 2>&1 && shellcheck -s bash scripts/ops/safe-cluster-shutdown.sh || echo "shellcheck not available; skipping"
	@# strict CI mode: fail if config-global.yaml doesn't declare control-plane nodes (avoid legacy whitelist)
	@if [ "${STRICT:-false}" = "true" ]; then \
	  grep -q "control-plane" deploy/k3s/config-global.yaml 2>/dev/null && { echo "ERROR: legacy whitelist detected; declare control-plane nodes in deploy/k3s/config-global.yaml"; exit 1; } || true; \
	fi
	@DRY_RUN=true ./scripts/ops/safe-cluster-shutdown.sh >/dev/null || true

.PHONY: check-shutdown-config
check-shutdown-config: ## Fail if deploy/k3s/config-global.yaml does not declare any control-plane node names (CI safeguard)
	@echo "▶ check-shutdown-config: ensure config-global.yaml declares control-plane nodes"
	@python3 - <<'PY'
	import sys,yaml
	p='deploy/k3s/config-global.yaml'
	try:
	  j=yaml.safe_load(open(p))
	except FileNotFoundError:
	  print('ERROR: deploy/k3s/config-global.yaml not found'); sys.exit(2)
	nodes=j.get('cluster',{}).get('nodes',[])
	cp=[n for n in nodes if n.get('role')=='control-plane']
	if not cp:
	  print('ERROR: no control-plane nodes declared in deploy/k3s/config-global.yaml')
	  sys.exit(1)
	print('OK: control-plane nodes present')
	PY

# -------------------------------
# Developer Experience (Multi-Arch Builds)
# -------------------------------

# Default registry endpoint for dev checks (NodePort accessible from host)
DEV_REGISTRY_ENDPOINT ?= localhost:30500
DEV_BUILDER ?= fluxibri
DEV_BUILDKIT_CONFIG ?= buildkitd.concrete.toml

.PHONY: dev-setup dev-check dev-registry-check dev-builder-check dev-connectivity-test

dev-setup: ## Full multi-arch build environment setup
	@echo ""
	@echo "======================================================"
	@echo "  Fluxibri Developer Setup - Multi-Arch Build"
	@echo "======================================================"
	@echo ""
	@echo "[1/4] Checking prerequisites..."
	@command -v docker >/dev/null 2>&1 || { echo "ERROR: Docker not installed"; exit 1; }
	@docker buildx version >/dev/null 2>&1 || { echo "ERROR: docker buildx not available"; exit 1; }
	@echo "  OK: Docker and buildx available"
	@echo ""
	@echo "[2/4] Creating/checking BuildKit builder..."
	@if docker buildx inspect "$(DEV_BUILDER)" >/dev/null 2>&1; then \
		echo "  OK: Builder '$(DEV_BUILDER)' already exists"; \
		docker buildx use "$(DEV_BUILDER)" >/dev/null; \
	else \
		echo "  Creating new builder '$(DEV_BUILDER)'..."; \
		if [ ! -f "$(DEV_BUILDKIT_CONFIG)" ]; then \
			echo "  WARNING: $(DEV_BUILDKIT_CONFIG) not found"; \
			echo "  Creating builder without special configuration..."; \
			docker buildx create \
				--name "$(DEV_BUILDER)" \
				--driver docker-container \
				--driver-opt "network=host" \
				--use >/dev/null; \
		else \
			docker buildx create \
				--name "$(DEV_BUILDER)" \
				--driver docker-container \
				--driver-opt "network=host" \
				--config "$(DEV_BUILDKIT_CONFIG)" \
				--use >/dev/null; \
		fi; \
		docker buildx inspect "$(DEV_BUILDER)" --bootstrap >/dev/null; \
		echo "  OK: Builder created and bootstrapped"; \
	fi
	@echo ""
	@echo "[3/4] Checking registry reachability..."
	@if curl -s --max-time 5 "http://$(DEV_REGISTRY_ENDPOINT)/v2/_catalog" >/dev/null 2>&1; then \
		echo "  OK: Registry reachable ($(DEV_REGISTRY_ENDPOINT))"; \
		IMAGES=$$(curl -s "http://$(DEV_REGISTRY_ENDPOINT)/v2/_catalog" 2>/dev/null | grep -o '"repositories":\[[^]]*\]' | grep -o '\[.*\]' | tr -d '[]"' | tr ',' '\n' | wc -l); \
		echo "  Info: $$IMAGES images in registry"; \
	else \
		echo "  WARNING: Registry not reachable via NodePort"; \
		echo "  Checking cluster DNS..."; \
		if command -v kubectl >/dev/null 2>&1 && kubectl --request-timeout=5s get svc -n registry registry >/dev/null 2>&1; then \
			echo "  Tip: Registry running in cluster but NodePort not reachable"; \
			echo "  Try: kubectl port-forward -n registry svc/registry 5000:5000"; \
		else \
			echo "  Info: Registry service not found or cluster temporarily unreachable"; \
		fi; \
	fi
	@echo ""
	@echo "[4/4] Checking cluster connectivity..."
	@if command -v kubectl >/dev/null 2>&1 && kubectl --request-timeout=5s cluster-info >/dev/null 2>&1; then \
		NODES=$$(kubectl --request-timeout=5s get nodes --no-headers 2>/dev/null | wc -l); \
		READY=$$(kubectl --request-timeout=5s get nodes --no-headers 2>/dev/null | grep -c " Ready" || echo 0); \
		echo "  OK: Cluster reachable ($$READY/$$NODES nodes ready)"; \
	else \
		echo "  WARNING: kubectl not configured or cluster not reachable"; \
		echo "  Multi-arch builds still work locally"; \
	fi
	@echo ""
	@echo "======================================================"
	@echo "  Setup complete!"
	@echo ""
	@echo "  Next steps:"
	@echo "    make build-mcp-all      # Build all MCP servers"
	@echo "    make dev-check          # Check environment again"
	@echo "======================================================"
	@echo ""

dev-check: ## Quick check if build environment is ready
	@echo ""
	@echo "Fluxibri Build Environment Check"
	@echo "---------------------------------"
	@ERRORS=0; \
	\
	echo -n "Docker:     "; \
	if command -v docker >/dev/null 2>&1; then \
		echo "OK ($$(docker --version | head -c 30))"; \
	else \
		echo "MISSING"; ERRORS=$$((ERRORS+1)); \
	fi; \
	\
	echo -n "Buildx:     "; \
	if docker buildx version >/dev/null 2>&1; then \
		echo "OK ($$(docker buildx version 2>/dev/null | head -1 | cut -d' ' -f2))"; \
	else \
		echo "MISSING"; ERRORS=$$((ERRORS+1)); \
	fi; \
	\
	echo -n "Builder:    "; \
	if docker buildx inspect "$(DEV_BUILDER)" >/dev/null 2>&1; then \
		PLATFORMS=$$(docker buildx inspect "$(DEV_BUILDER)" 2>/dev/null | grep -o 'linux/[a-z0-9]*' | sort -u | tr '\n' ' '); \
		echo "OK ($(DEV_BUILDER): $$PLATFORMS)"; \
	else \
		echo "MISSING - run 'make dev-setup'"; ERRORS=$$((ERRORS+1)); \
	fi; \
	\
	echo -n "Registry:   "; \
	if curl -s --max-time 3 "http://$(DEV_REGISTRY_ENDPOINT)/v2/_catalog" >/dev/null 2>&1; then \
		echo "OK ($(DEV_REGISTRY_ENDPOINT))"; \
	else \
		echo "NOT REACHABLE"; ERRORS=$$((ERRORS+1)); \
	fi; \
	\
	echo -n "kubectl:    "; \
	if command -v kubectl >/dev/null 2>&1 && kubectl --request-timeout=5s cluster-info >/dev/null 2>&1; then \
		CONTEXT=$$(kubectl config current-context 2>/dev/null || echo "unknown"); \
		echo "OK (context: $$CONTEXT)"; \
	else \
		echo "NOT CONNECTED (optional)"; \
	fi; \
	\
	echo ""; \
	if [ $$ERRORS -eq 0 ]; then \
		echo "Ready for multi-arch builds!"; \
	else \
		echo "$$ERRORS problem(s) found. Run 'make dev-setup'."; \
		exit 1; \
	fi

dev-registry-check: ## Detailed registry diagnostics
	@echo "Registry Diagnostics"
	@echo "--------------------"
	@echo ""
	@echo "1. NodePort test ($(DEV_REGISTRY_ENDPOINT)):"
	@if curl -s --max-time 5 "http://$(DEV_REGISTRY_ENDPOINT)/v2/_catalog" >/dev/null 2>&1; then \
		echo "   OK - Registry responding"; \
		echo "   Catalog: $$(curl -s "http://$(DEV_REGISTRY_ENDPOINT)/v2/_catalog" 2>/dev/null)"; \
	else \
		echo "   ERROR - No response"; \
	fi
	@echo ""
	@echo "2. Cluster-internal DNS (registry.registry.svc.cluster.local:5000):"
	@if kubectl run --rm -it --restart=Never --image=curlimages/curl:latest curl-test -- \
		curl -s --max-time 5 "http://registry.registry.svc.cluster.local:5000/v2/_catalog" 2>/dev/null; then \
		echo "   OK"; \
	else \
		echo "   Skipped (kubectl not available or test failed)"; \
	fi
	@echo ""
	@echo "3. Registry pod status:"
	@kubectl get pods -n registry -l app=registry 2>/dev/null || echo "   kubectl not available"

dev-builder-check: ## Show builder details and platforms
	@echo "BuildKit Builder Details"
	@echo "------------------------"
	@docker buildx ls
	@echo ""
	@echo "Active builder ($(DEV_BUILDER)):"
	@docker buildx inspect "$(DEV_BUILDER)" 2>/dev/null || echo "Builder not found"

dev-connectivity-test: ## Test network connectivity for builds
	@echo "Connectivity Test"
	@echo "-----------------"
	@echo ""
	@echo "1. Registry via curl:"
	@curl -v --max-time 5 "http://$(DEV_REGISTRY_ENDPOINT)/v2/" 2>&1 | head -20 || true
	@echo ""
	@echo "2. DNS resolution:"
	@nslookup registry.registry.svc.cluster.local 2>/dev/null || echo "   DNS not resolvable (normal outside cluster)"
	@echo ""
	@echo "3. Cluster nodes:"
	@kubectl get nodes -o wide 2>/dev/null || echo "   kubectl not available"

# -------------------------------
# MCP multi-arch builds (local registry)
# -------------------------------

MCP_REGISTRY ?= registry.registry.svc.cluster.local:5000
MCP_NAMESPACE ?= fluxibri
MCP_VERSION ?= latest
MCP_BUILDER ?= fluxibri
MCP_BUILDKIT_CONFIG ?= buildkitd.toml
MCP_BUILDER_NETWORK ?= host

.PHONY: mcp-builder-ensure build-mcp-all mcp-smoke

mcp-builder-ensure:
	@set -euo pipefail; \
	if docker buildx inspect "$(MCP_BUILDER)" >/dev/null 2>&1; then \
		echo "↺ buildx builder exists: $(MCP_BUILDER)"; \
		docker buildx use "$(MCP_BUILDER)" >/dev/null; \
		exit 0; \
	fi; \
	echo "▶ Creating buildx builder $(MCP_BUILDER) (config: $(MCP_BUILDKIT_CONFIG), network: $(MCP_BUILDER_NETWORK))"; \
	if [ ! -f "$(MCP_BUILDKIT_CONFIG)" ]; then \
		echo "error: missing $(MCP_BUILDKIT_CONFIG)" >&2; \
		exit 1; \
	fi; \
	docker buildx create \
		--name "$(MCP_BUILDER)" \
		--driver docker-container \
		--driver-opt "network=$(MCP_BUILDER_NETWORK)" \
		--config "$(MCP_BUILDKIT_CONFIG)" \
		--use >/dev/null; \
	docker buildx inspect "$(MCP_BUILDER)" --bootstrap >/dev/null; \
	echo "✅ buildx builder ready: $(MCP_BUILDER)"

MCP_PLATFORMS ?= linux/amd64,linux/arm64
build-mcp-all:
	@$(MAKE) mcp-builder-ensure
	@echo "Building MCP servers (multi-arch) to $(MCP_REGISTRY)/$(MCP_NAMESPACE) version $(MCP_VERSION)"
	@DOCKER_BUILDKIT=1 REGISTRY=$(MCP_REGISTRY) NAMESPACE=$(MCP_NAMESPACE) VERSION=$(MCP_VERSION) \
		docker buildx bake -f deploy/k3s/core/mcp-servers/build.hcl --push

mcp-smoke:
	@echo "Running MCP smoke tests (namespace $(MCP_NAMESPACE))"
	@MCP_NAMESPACE=$(MCP_NAMESPACE) bash deploy/k3s/core/mcp-servers/smoke-tests.sh

.PHONY: build-mcp-filesystem build-mcp-fetch build-mcp-git build-mcp-searxng

build-mcp-filesystem:
	@$(MAKE) mcp-builder-ensure
	@echo "Building mcp-filesystem => $(MCP_REGISTRY)/$(MCP_NAMESPACE)"
	@DOCKER_BUILDKIT=1 REGISTRY=$(MCP_REGISTRY) NAMESPACE=$(MCP_NAMESPACE) VERSION=$(MCP_VERSION) \
		docker buildx bake -f deploy/k3s/core/mcp-servers/build.hcl mcp-filesystem --push

build-mcp-fetch:
	@$(MAKE) mcp-builder-ensure
	@echo "Building mcp-fetch => $(MCP_REGISTRY)/$(MCP_NAMESPACE)"
	@DOCKER_BUILDKIT=1 REGISTRY=$(MCP_REGISTRY) NAMESPACE=$(MCP_NAMESPACE) VERSION=$(MCP_VERSION) \
		docker buildx bake -f deploy/k3s/core/mcp-servers/build.hcl mcp-fetch --push

build-mcp-git:
	@$(MAKE) mcp-builder-ensure
	@echo "Building mcp-git => $(MCP_REGISTRY)/$(MCP_NAMESPACE)"
	@DOCKER_BUILDKIT=1 REGISTRY=$(MCP_REGISTRY) NAMESPACE=$(MCP_NAMESPACE) VERSION=$(MCP_VERSION) \
		docker buildx bake -f deploy/k3s/core/mcp-servers/build.hcl mcp-git --push

build-mcp-searxng:
	@$(MAKE) mcp-builder-ensure
	@echo "Building mcp-searxng => $(MCP_REGISTRY)/$(MCP_NAMESPACE)"
	@DOCKER_BUILDKIT=1 REGISTRY=$(MCP_REGISTRY) NAMESPACE=$(MCP_NAMESPACE) VERSION=$(MCP_VERSION) \
		docker buildx bake -f deploy/k3s/core/mcp-servers/build.hcl mcp-searxng --push

# -------------------------------
# Local Test Helpers
# -------------------------------

# Copy a secret into multiple namespaces (reuses existing kubectl patterns)
copy-secret:
	@echo "▶ Copy secret"; \
	if [ -z "$(SECRET)" ] || [ -z "$(FROM_NS)" ] || [ -z "$(TO_NS)" ]; then \
		echo "Usage: make copy-secret SECRET=<name> FROM_NS=<ns> TO_NS=ns1,ns2" && exit 1; \
	fi; \
	./scripts/ops/copy-secret-to-namespaces.sh --secret "$(SECRET)" --from "$(FROM_NS)" --to "$(TO_NS)"

# -------------------------------
# Tekton install & smoke helpers
# -------------------------------

.PHONY: tekton-install-tasks tekton-install-pipeline tekton-install-triggers tekton-install-all tekton-smoke

tekton-install-tasks:
	@echo "▶ Apply Tekton Tasks"
	kubectl -n ci apply -f deploy/ci/tekton/tasks/

tekton-install-pipeline:
	@echo "▶ Apply Tekton Pipelines"
	kubectl -n ci apply -f deploy/ci/tekton/pipelines/

tekton-install-triggers:
	@echo "▶ Apply Tekton Triggers (bindings/templates/eventlisteners)"
	kubectl -n ci apply -f deploy/ci/tekton/triggers/

tekton-install-all: tekton-install-tasks tekton-install-pipeline tekton-install-triggers
	@echo "▶ Tekton resources applied"

tekton-smoke:
	@echo "▶ Smoke-test: port-forward listener and send test payload"
	@kubectl -n ci port-forward svc/el-github-build-listener 8080:8080 >/dev/null 2>&1 & \
	PID=$$!; sleep 1; \
	./scripts/ci/trigger_pipeline_via_webhook.sh http://localhost:8080/ "$${WEBHOOK_SECRET:-}" examples/ci/payloads/push.json || true; \
	kill $$PID || true

# Build and push the energy_manager image to the local registry (using dummy implementation for now)
build-energy-manager:
	@echo "▶ Building energy_manager image"; \
	DOCKER_BUILDKIT=1 REGISTRY=$(REGISTRY_IP) TAG=$${TAG:-latest} docker buildx bake -f deploy/config/docker-bake.hcl energy_manager --push

# Deploy the energy_manager to a namespace (default: energy)
deploy-energy-manager:
	@echo "▶ Deploying energy_manager to ${NAMESPACE:-energy}"; \
	./scripts/ops/deploy-energy-manager.sh --image ${REGISTRY_IP}/fluxibri-energy_manager:$${TAG:-latest} --namespace ${NAMESPACE:-energy}

# Send dummy energy signals to API server
energy-dummy-feed:


# Legacy test-binding removed - archived in archive/legacy_v1_cleanup_20251219/

static:
	@echo "Running static checks (will skip pkg/llm_service if 'llama' pkg-config not found)..."
	@if pkg-config --exists llama >/dev/null 2>&1; then \
		go vet ./... && staticcheck ./...; \
	else \
		echo "pkg-config cannot find 'llama' — excluding pkg/llm_service from static checks"; \
		go vet $(shell go list ./... | grep -v '/pkg/llm_service') && staticcheck $(shell go list ./... | grep -v '/pkg/llm_service'); \
	fi

orchestrator-tests:
	go test ./pkg/orchestrator/...

# Legacy smoke target removed - archived in archive/legacy_v1_cleanup_20251219/

# Legacy check-llama removed - archived in archive/legacy_v1_cleanup_20251219/

check-prereqs:
	bash scripts/checks/check_prereqs.sh

BUILD_MANIFEST ?=
preflight-build:
	@echo "▶ Preflight build (manifest: $(BUILD_MANIFEST))"
	@MANIFEST="$(BUILD_MANIFEST)" bash scripts/checks/build_preflight.sh $(if $(BUILD_MANIFEST),--manifest $(BUILD_MANIFEST),)

tui-preflight:
	scripts/checks/tui_preflight.sh
devstack:
	./fluxibri devstack --build

# -------------------------------
# Legacy llama.cpp / CGO removed
# Archived in: archive/legacy_v1_cleanup_20251219/
# -------------------------------

.PHONY: clean all static orchestrator-tests check-prereqs preflight-build fmt vet test test-quick test-integration test-all cover cover-quick build precommit
.PHONY: build-energy-manager deploy-energy-manager energy-dummy-feed
.PHONY: copy-secret registry-smoke bootstrap bootstrap-cluster bootstrap-worker deploy-v2 doctor undeploy

clean:
	rm -rf logs/*.out build/

all: build-only test-quick

# -------------------------------
# TUI helpers
# -------------------------------

.PHONY: tui tui-quick

# Launch the Fluxibri TUI (uses built binary when present, otherwise go run)
tui:
	@if [ -x ./fluxibri ]; then \
		./fluxibri up; \
	else \
		go run ./cmd/fluxibri up; \
	fi

# Run preflight and jump into Quick Up in one go
tui-quick:
	@if [ -x ./fluxibri ]; then \
		./fluxibri up --preflight --quick; \
	else \
		go run ./cmd/fluxibri up --preflight --quick; \
	fi
registry-smoke: ## Developer-friendly registry smoke test (HTTP+HTTPS)
	@REGISTRY_IP=$(REGISTRY_IP) REGISTRY_TLS=$(REGISTRY_TLS) bash scripts/ops/registry_smoke.sh

registry-status: ## Cluster registry status (proxy to deploy/k3s)
	@$(MAKE) -C deploy/k3s registry-status

.PHONY: mcp-deploy
mcp-deploy: ## Deploy MCP servers via Kustomize (router + backends)
	@$(MAKE) -C deploy/k3s mcp-deploy
bootstrap: ## Only checks & minimal prep (no global installs)
	./scripts/doctor.sh

bootstrap-cluster: ## Bootstrap K3s cluster with v2 stack (control plane)
	@echo "▶ Bootstrapping Fluxibri v2 cluster (control plane + apps)"
	sudo ./scripts/bootstrap_cluster.sh --control-plane

bootstrap-worker: ## Join K3s cluster as worker node (requires SERVER_URL and TOKEN env vars)
	@echo "▶ Joining cluster as worker node"
	@if [ -z "$$SERVER_URL" ] || [ -z "$$TOKEN" ]; then \
		echo "Error: Set SERVER_URL and TOKEN environment variables"; \
		echo "Example: SERVER_URL=https://<CONTROL_PLANE_IP>:6443 TOKEN=K10xxx... make bootstrap-worker"; \
		exit 1; \
	fi
	sudo ./scripts/bootstrap_cluster.sh --worker --server-url "$$SERVER_URL" --token "$$TOKEN"

deploy-v2: ## Deploy v2 stack to existing K3s cluster
	@echo "▶ Deploying Fluxibri v2 stack to existing cluster"
	./scripts/bootstrap_cluster.sh --skip-k3s

doctor: ## Run doctor checks
	./scripts/doctor.sh

# -------------------------------
# Dependency Health (DRY/SOTA)
# -------------------------------

.PHONY: deps-audit deps-outdated

deps-audit: ## Run dependency vulnerability audits (Go + Python)
	@bash scripts/ops/deps_audit.sh

deps-outdated: ## List available dependency updates (Go + Python)
	@MODE=outdated bash scripts/ops/deps_audit.sh

# -------------------------------
# Axera asset automation
# -------------------------------

AXERA_REMOTE ?=
AXERA_BUNDLE ?=
AXERA_MODEL ?=
AXERA_REMOTE_ROOT ?=
AXERA_COMPONENTS ?=
AXERA_DRY_RUN ?=0
AXERA_MODELS ?=
AXERA_STRICT ?=1

.PHONY: axera-refresh axera-validate

axera-refresh:
	@set -euo pipefail; \
		if [ -z "$(AXERA_REMOTE)" ]; then echo "AXERA_REMOTE is required (e.g., <user>@<control-plane-ip>)" >&2; exit 1; fi; \
		if [ -z "$(AXERA_BUNDLE)" ]; then echo "AXERA_BUNDLE is required (e.g., [model-bundle])" >&2; exit 1; fi; \
		if [ -z "$(AXERA_MODEL)" ]; then echo "AXERA_MODEL is required (e.g., [model-name])" >&2; exit 1; fi; \
		ARGS=""; \
		if [ -n "$(AXERA_REMOTE_ROOT)" ]; then ARGS="$$ARGS --remote-root $(AXERA_REMOTE_ROOT)"; fi; \
		if [ -n "$(AXERA_COMPONENTS)" ]; then ARGS="$$ARGS --components $(AXERA_COMPONENTS)"; fi; \
		if [ "$(AXERA_DRY_RUN)" = "1" ]; then ARGS="$$ARGS --dry-run"; fi; \
		CMD="bash scripts/models/sync_axera_assets.sh --remote $(AXERA_REMOTE) --bundle $(AXERA_BUNDLE) --model $(AXERA_MODEL) $$ARGS"; \
		echo "▶ $$CMD"; \
		eval "$$CMD"; \
		:
	@$(MAKE) axera-validate AXERA_MODELS="$(AXERA_MODEL)" AXERA_STRICT=1

axera-validate:
	@set -euo pipefail; \
		ARGS=""; \
		if [ -n "$(AXERA_MODELS)" ]; then ARGS="$$ARGS --models $(AXERA_MODELS)"; fi; \
		if [ "$(AXERA_STRICT)" = "1" ]; then ARGS="$$ARGS --strict"; fi; \
		CMD="python3 scripts/models/check_axera_assets.py $$ARGS"; \
		echo "▶ $$CMD"; \
		eval "$$CMD"

AXERA_CMD ?= status
AXERA_ARGS ?=
AXERA_WAIT_TIMEOUT ?= 360

DEFAULT_GO_PACKAGES := $(shell scripts/checks/go_changed_packages.sh 2>/dev/null)
ifeq ($(strip $(DEFAULT_GO_PACKAGES)),)
DEFAULT_GO_PACKAGES := ./...
endif

# -------------------------------
# Documentation & Feature Matrix
# -------------------------------

.PHONY: docs-feature-matrix docs-feature-matrix-html docs-feature-matrix-csv docs-competitive-quickref docs-all-formats

docs-feature-matrix: ## Generate feature comparison matrix (Markdown)
	@echo "📊 Generating feature comparison matrix (Markdown)..."
	python3 scripts/generate-feature-matrix.py --format markdown > docs/3_reference/FEATURE_COMPARISON.md
	@echo "✅ Generated: docs/3_reference/FEATURE_COMPARISON.md"

docs-feature-matrix-html: ## Generate feature comparison matrix (HTML)
	@echo "📊 Generating feature comparison matrix (HTML)..."
	python3 scripts/generate-feature-matrix.py --format html > docs/3_reference/FEATURE_COMPARISON.html
	@echo "✅ Generated: docs/3_reference/FEATURE_COMPARISON.html"

docs-feature-matrix-csv: ## Generate feature comparison matrix (CSV)
	@echo "📊 Generating feature comparison matrix (CSV)..."
	python3 scripts/generate-feature-matrix.py --format csv > docs/3_reference/FEATURE_COMPARISON.csv
	@echo "✅ Generated: docs/3_reference/FEATURE_COMPARISON.csv"

docs-competitive-quickref: ## Open competitive quick reference (exec summary)
	@less docs/3_reference/COMPETITIVE_QUICK_REFERENCE.md

docs-all-formats: docs-feature-matrix docs-feature-matrix-html docs-feature-matrix-csv ## Generate all feature matrix formats
	@echo "✅ All formats generated (Markdown, HTML, CSV)"

# -------------------------------
# Unified Service Deployment
# -------------------------------
# Single command to build + push + deploy any service
# Registry auto-detected from cluster NodePort
#
# Usage:
#   make deploy SERVICE=birefnet VARIANT=cpu
#   make deploy SERVICE=llama-cpp
#   make deploy-build SERVICE=birefnet VARIANT=cpu   # build only
#   make deploy-apply SERVICE=pxltshirt             # deploy only

.PHONY: deploy deploy-build deploy-apply deploy-list

deploy: ## Build, push, and deploy a service (SERVICE=name VARIANT=optional)
	@if [ -z "$(SERVICE)" ]; then \
		echo "Usage: make deploy SERVICE=<name> [VARIANT=<variant>]"; \
		echo ""; \
		./scripts/deploy.sh --help; \
		exit 1; \
	fi
	./scripts/deploy.sh $(SERVICE) $(VARIANT)

deploy-build: ## Build and push only (SERVICE=name VARIANT=optional)
	@if [ -z "$(SERVICE)" ]; then echo "Usage: make deploy-build SERVICE=<name>"; exit 1; fi
	./scripts/deploy.sh $(SERVICE) $(VARIANT) --build

deploy-apply: ## Deploy only, no build (SERVICE=name)
	@if [ -z "$(SERVICE)" ]; then echo "Usage: make deploy-apply SERVICE=<name>"; exit 1; fi
	./scripts/deploy.sh $(SERVICE) --apply

undeploy: ## Remove a service's deployment (SERVICE=name)
	@if [ -z "$(SERVICE)" ]; then \
		echo "Usage: make undeploy SERVICE=<name>"; \
		exit 1; \
	fi
	./scripts/undeploy.sh $(SERVICE)

deploy-list: ## List available services for deployment
	@echo "Available services:"
	@echo ""
	@for dir in images/*/ deploy/k3s/apps/*/; do \
		[ -d "$$dir" ] || continue; \
		name=$$(basename "$$dir"); \
		[ "$$name" = "archive" ] && continue; \
		echo "  - $$name"; \
	done

# -------------------------------
# LLaMA Box Fleet Management
# -------------------------------
.PHONY: deploy-llama deploy-llama-eco deploy-llama-perf deploy-llama-dist benchmark-llama

deploy-llama: ## Deploy the full 3-tier LLaMA fleet
	kubectl apply -k deploy/k3s/llama-box/

deploy-llama-eco: ## Deploy only the Eco-tier (0.5B model)
	kubectl apply -f deploy/k3s/llama-box/server-eco.yaml

deploy-llama-perf: ## Deploy only the Performance-tier (2B-VL model)
	kubectl apply -f deploy/k3s/llama-box/server-performance.yaml

deploy-llama-dist: ## Deploy only the Distributed-tier (32B model)
	kubectl apply -f deploy/k3s/llama-box/server-distributed.yaml

benchmark-llama: ## Run quality and performance benchmarks against the fleet
	kubectl run benchmark-$(shell date +%s) --image=python:3.10-slim --restart=Never -it --rm -- /bin/sh -c \
	  "pip install requests && curl -sSL https://raw.githubusercontent.com/<user>/fluxibri_core/main/scripts/test/benchmark_fleet.py | python3"

# Native workstation Pi / llama.cpp operator surface.  These targets never
# imply lifecycle changes beyond the explicit operator verb they delegate.
.PHONY: local-pi-preflight local-pi-install local-pi-start local-pi-stop local-pi-status local-pi-benchmark local-pi-test local-pi-check local-pi-host-tuning

local-pi-preflight:
	@bash scripts/ops/local-pi.sh preflight

local-pi-host-tuning:
	@bash scripts/ops/local-pi-host-tuning.sh

local-pi-install:
	@bash scripts/ops/local-pi.sh install

local-pi-start:
	@bash scripts/ops/local-pi.sh start

local-pi-stop:
	@bash scripts/ops/local-pi.sh stop

local-pi-status:
	@bash scripts/ops/local-pi.sh status

local-pi-benchmark:
	@bash scripts/ops/local-pi.sh benchmark

local-pi-test:
	@bash scripts/ops/local-pi.sh test

# local-pi-check: read-only aggregate (syntax + static contracts + fake-host fixtures).
# Expected wall time on T14s throttled 40%: ~600-900s (was ~400s unthrottled), 70+ CASE
# (service/router/safe/build/supply-chain fakes). `make local-pi-check 2>&1 | tail -20`
# will appear to hang until completion because `tail` waits for EOF. Use
# `timeout 900 make local-pi-check --output-sync` for progress. The throttle
# (nice/ionice + GOMAXPROCS 4 + buildJobs 7) protects against qcom-apm/GMU reboots.
local-pi-check:
	@set -euo pipefail; \
	echo "▶ local-pi-check (offline, throttled ~600-900s, 70+ CASE)"; \
	bash -n scripts/ops/local-pi.sh; \
	bash -n integrations/pi/bin/fluxibri-local-llama; \
	bash -n integrations/pi/bin/pi-local; \
	bash -n integrations/pi/bin/pi-safe; \
	bash -n scripts/checks/check-local-pi-runtime.sh; \
	echo "  - check-local-pi-runtime --contract-only"; \
	bash scripts/checks/check-local-pi-runtime.sh --contract-only; \
	echo "  - test-local-pi-assets"; \
	bash tests/ops/test-local-pi-assets.sh; \
	echo "  - check-local-pi-assets"; \
	bash scripts/checks/check-local-pi-assets.sh; \
	echo "  - test-local-pi.sh (all, throttled)"; \
	$(THROTTLE) bash tests/ops/test-local-pi.sh

# ------------------------------------------------------------------
# SOTA lane vocabulary (issue #3369) — additive wrappers, no replacement
# Keep existing targets (test, test-quick, precommit, local-pi-*) for compat.
# New lanes satisfy the Zielkommandos without duplicating logic.
# ------------------------------------------------------------------

# Curated deterministic unit packages. Explicitly includes the fixed
# products/energy-scheduler/core/scheduler; previously excluded due to "<IP>" fixtures.
TEST_UNIT_PACKAGES ?= ./pkg/... ./products/energy-scheduler/...

# Throttling wrapper. The T14s X1E reboots under parallel load because
# qcom-apm (gprsvc:1001002), q6apm-lpass-dais (DISPLAY_PORT_RX_2) and
# gcc/gpucc 3d6a000.gmu sync_state race with the 22 GB llama mmap.
# Wrap every heavy target in $(THROTTLE) instead of repeating nice/ionice.
# Override with `make verify-local THROTTLE=` to disable throttling on a
# stable host, or THROTTLE="nice -n 19" for an even lower profile.
THROTTLE ?= nice -n 10 ionice -c 2 -n 7

# Timeout for one test-local-pi.sh selector (~60-90s throttled on T14s).
# Raise on slower hardware: `make verify-local CONTRACT_TIMEOUT=400`.
CONTRACT_TIMEOUT ?= 200

.PHONY: test-unit test-dev-changed test-contract-native check-compose check-k8s-offline check-docs check-hygiene verify-local acceptance-cluster acceptance-native-hardware test-cognee

test-unit: ## Deterministic unit lane (no network, no Docker, no K8s) — throttled
	@set -euo pipefail; \
	echo "▶ test-unit (CGO_ENABLED=0, throttled)"; \
	GOMAXPROCS=4 CGO_ENABLED=0 NO_DOTENV=1 $(THROTTLE) go test -count=1 -p 1 -parallel 1 $(TEST_UNIT_PACKAGES)

test-dev-changed: ## Fast feedback loop — stamp-based changed-packages gate
	@echo "▶ test-dev-changed (stamp-based fast feedback)"
	@$(MAKE) test-quick QUICKSTART_TEST_MODE=changed

test-contract-native: ## Offline native contracts (no network, no docker, no kubectl) — throttled 40% for T14s
	@set -euo pipefail; \
	echo "▶ test-contract-native (offline, deterministic, throttled 40%)"; \
	bash -n scripts/ops/local-pi.sh; \
	bash -n integrations/pi/bin/fluxibri-local-llama; \
	bash -n integrations/pi/bin/pi-local; \
	bash -n integrations/pi/bin/pi-safe; \
	bash -n scripts/checks/check-local-pi-assets.sh; \
	bash -n scripts/checks/check-local-pi-runtime.sh; \
	bash -n scripts/checks/check-pi-safe.sh; \
	bash -n scripts/checks/check-local-runtime-consolidation.sh; \
	bash -n tests/ops/test-local-pi-assets.sh; \
	bash -n tests/ops/test-local-pi.sh; \
	echo "  - test-local-pi-assets"; \
	bash tests/ops/test-local-pi-assets.sh; \
	echo "  - check-local-pi-assets"; \
	bash scripts/checks/check-local-pi-assets.sh; \
	echo "  - check-local-pi-runtime --contract-only"; \
	bash scripts/checks/check-local-pi-runtime.sh --contract-only; \
	echo "  - check-pi-safe --contract-only"; \
	bash scripts/checks/check-pi-safe.sh --contract-only; \
	echo "  - test-gondolin-upstream"; \
	bash tests/ops/test-gondolin-upstream.sh; \
	for selector in runtime safe build supply-chain; do \
		echo "  - test-local-pi.sh $$selector (timeout $(CONTRACT_TIMEOUT)s, throttled)"; \
		timeout $(CONTRACT_TIMEOUT) $(THROTTLE) bash tests/ops/test-local-pi.sh $$selector; \
	done

check-compose: ## Render-only Compose validation (no up), fail closed if docker missing
	@set -euo pipefail; \
	echo "▶ check-compose (render only)"; \
	command -v docker >/dev/null 2>&1 || { echo "FAIL: docker not found" >&2; exit 1; }; \
	docker compose version >/dev/null 2>&1 || { echo "FAIL: docker compose plugin not found" >&2; exit 1; }; \
	docker compose -f deploy/compose/docker-compose.yml config --quiet

check-k8s-offline: ## Offline Kustomize/kubeconform validation (no cluster contact)
	@set -euo pipefail; \
	echo "▶ check-k8s-offline (offline)"; \
	$(MAKE) -C deploy/k3s validate

check-docs: ## Strict docs build to /tmp + doc Pi-asset hygiene (never to sealed baseline)
	@set -euo pipefail; \
	echo "▶ check-docs"; \
	mkdocs build --strict --site-dir /tmp/fluxibri-verify-docs; \
	bash scripts/checks/check-local-pi-assets.sh docs

check-hygiene: ## Aggregated hygiene: diff-check, GDPR, consolidation, go vet, prereqs
	@set -euo pipefail; \
	echo "▶ check-hygiene"; \
	git diff --check; \
	bash scripts/checks/check-local-runtime-consolidation.sh; \
	CGO_ENABLED=0 go vet $(TEST_UNIT_PACKAGES); \
	bash scripts/checks/check_prereqs.sh; \
	if command -v kubectl >/dev/null 2>&1; then \
		if kubectl cluster-info --request-timeout=2s >/dev/null 2>&1; then \
			echo "audit_gdpr: cluster reachable, running full audit"; \
			bash scripts/ops/audit_gdpr.sh; \
		else \
			echo "audit_gdpr: no cluster reachable (offline) — skip" >&2; \
		fi; \
	else \
		echo "audit_gdpr: kubectl not found — offline skip" >&2; \
	fi

# verify-local: small trusted local standard path (SOTA, issue #3369).
# Expected wall time on T14s Gen 6 (X1E) throttled 40% (7d5afd85d): ~300-400s total
#   - test-unit (CGO_ENABLED=0, GOMAXPROCS=4, -p 1, -parallel 1, nice/ionice): ~80s
#   - test-contract-native (throttled): ~200-260s
#       * test-local-pi-assets / check-local-pi-assets / runtime+safeness contract: ~15s
#       * test-local-pi.sh runtime (~90s) + safe (~60s) + build (~80s) + supply-chain (~60s)
#   - check-compose / check-k8s-offline / check-docs / check-hygiene: ~15s combined
# The throttling (GOMAXPROCS 4, -j buildJobs 7, nice/ionice) prevents the
# qcom-apm gprsvc:1001002 + q6apm-lpass-dais DISPLAY_PORT_RX_2 + gcc/gpucc
# 3d6a000.gmu sync_state pending reboots seen at 16:07 / 16:58 / 17:02 / 17:08.
# Note: `make verify-local 2>&1 | tail -20` will appear to hang until the full run
# completes because `tail` waits for EOF. Use `timeout 400 make verify-local
# --output-sync` for progress.
verify-local: ## Small trusted local standard path (fail-fast, no network, no || true)
	@set -euo pipefail; \
	echo "▶ verify-local (local deterministic standard path, throttled ~300-400s on T14s)"; \
	echo "  hint: use 'timeout 400 make verify-local --output-sync' for progress; '2>&1 | tail -20' will appear to hang until EOF"; \
	$(MAKE) test-unit; \
	$(MAKE) test-contract-native; \
	$(MAKE) check-compose; \
	$(MAKE) check-k8s-offline; \
	$(MAKE) check-docs; \
	$(MAKE) check-hygiene

# verify-local-quick: pre-push fast lane (offline, deterministic, no docker/k8s/docs).
# Runs test-contract-native + check-hygiene only — throttled on T14s: ~200-260s
# (dominated by test-contract-native's four test-local-pi.sh selectors at ~60-90s each).
verify-local-quick: ## Fast pre-push lane: test-contract-native + check-hygiene only
	@set -euo pipefail; \
	echo "▶ verify-local-quick (offline, throttled ~200-260s: test-contract-native + check-hygiene)"; \
	$(MAKE) test-contract-native; \
	$(MAKE) check-hygiene

acceptance-cluster: ## Explicit opt-in cluster lane (requires ACCEPTANCE=1, KUBECONFIG)
	@set -euo pipefail; \
	if [ "$${ACCEPTANCE:-0}" != "1" ]; then echo "ACCEPTANCE=1 required" >&2; exit 1; fi; \
	echo "▶ acceptance-cluster (explicit opt-in)"; \
	kubectl config current-context; \
	$(MAKE) -C deploy/k3s validate; \
	$(MAKE) -C deploy/k3s diff; \
	if [ -f tests/cognee/test_proxy_search_scope.py ]; then \
		echo "▶ acceptance-cluster: cognee cluster tests (timeout 60s)"; \
		timeout 60 pytest -m cluster tests/cognee -v; \
	fi

acceptance-native-hardware: ## Explicit opt-in hardware lane (requires ACCEPTANCE=1, STATE_ROOT)
	@set -euo pipefail; \
	if [ "$${ACCEPTANCE:-0}" != "1" ]; then echo "ACCEPTANCE=1 required" >&2; exit 1; fi; \
	if [ -z "$${STATE_ROOT:-}" ]; then echo "STATE_ROOT required containing model+PIs" >&2; exit 1; fi; \
	if [ ! -d "$${STATE_ROOT}" ]; then echo "STATE_ROOT not found: $${STATE_ROOT}" >&2; exit 1; fi; \
	echo "▶ acceptance-native-hardware (explicit opt-in)"; \
	bash scripts/ops/local-pi.sh test; \
	bash scripts/ops/local-pi.sh benchmark; \
	bash scripts/ops/local-pi.sh test --safe; \
	bash scripts/checks/check-local-pi-runtime.sh; \
	bash tests/ops/test-local-pi.sh all

test-cognee: ## Explicit Cognee cluster tests (requires live services or ACCEPTANCE=1)
	@set -euo pipefail; \
	pytest -m cluster tests/cognee -v
