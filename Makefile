# -------------------------------
# Global Setup
# -------------------------------

-include .env
export

GOPATH := $(shell go env GOPATH)
	export PATH := $(PATH):$(GOPATH)/bin
.DEFAULT_GOAL := all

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
	go vet ./...

# Conditionally check for llama.cpp libraries only if the backend requires them.
# This prevents build failures when using HTTP-only backends like ollama.
ifneq ($(FLUXIBRI_BACKEND),llama.cpp)
check-llama-if-needed:
	@echo "↺ Skipping llama.cpp check (FLUXIBRI_BACKEND is not 'llama.cpp')"
else
check-llama-if-needed: check-llama
endif

test: deps check-llama-if-needed test-quick

# Default quick test packages focus on library code; override via env.
QUICK_TEST_PACKAGES ?= \
	./pkg/... \
	./tests

# Optional extra packages for quick tests (space-separated)
QUICK_TEST_EXTRA_PACKAGES ?=

# Core packages for the fastest possible feedback loop
QUICK_TEST_CORE_PACKAGES = \
	./pkg/config \
	./pkg/orchestrator \
	./pkg/voice \
	./pkg/voicesvc \
	./tests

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

# Like test-quick but focuses on CGO-gated packages to exercise those paths
# without pulling in the entire suite (keeps flakiness and time low).
CGO_QUICK_PACKAGES=\
	./pkg/simpleworker \
	./cmd/worker_small \
	./cmd/worker_micro

test-quick-cgo:
	echo "▶ go test -count=1 $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(CGO_QUICK_PACKAGES)"; \
	CGO_ENABLED=1 NO_DOTENV=1 \
		go test -count=1 $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(CGO_QUICK_PACKAGES)

test-quick-core:
	echo "▶ go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(QUICK_TEST_CORE_PACKAGES)"; \
	CGO_ENABLED=$${QUICK_TEST_CGO:-0} NO_DOTENV=1 \
		go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(QUICK_TEST_CORE_PACKAGES)

test-only:
	PACKAGES="$${GO_TEST_PACKAGES:-$(DEFAULT_GO_PACKAGES)}"; \
	echo "▶ go test -count=1 $$PACKAGES"; \
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go test -count=1 $$PACKAGES

test-smoke: check-llama-if-needed
	@echo "Running smoke tests..."
	@if [ "$(shell bash -c 'source .env && echo $$FLUXIBRI_BACKEND')" = "llama.cpp" ]; then \
		echo "▶ Running CGO smoke tests for llama.cpp backend..."; \
		RUN_DEVSTACK_TESTS=1 RUN_SMOKE_TESTS=1 CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
			go test -count=1 -tags smoke -v ./tests -run Smoke; \
	else \
		echo "↺ Skipping CGO-dependent smoke tests (FLUXIBRI_BACKEND is not 'llama.cpp')"; \
	fi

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

# Run all tests (unit + integration + smoke)
test-all: test-quick test-integration test-smoke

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

build: deps check-llama-if-needed build-only

build-only:
	go build -ldflags "-s -w" ./cmd/...

precommit:
	pre-commit run --files $(shell git ls-files)

.PHONY: kustomize-build-dev kustomize-build-prod kustomize-lint

kustomize-build-dev:
	@$(ENSURE_KUSTOMIZE_TOOLS)
	@echo "▶ $(KUSTOMIZE) build $(KUSTOMIZE_FLAGS) deploy/k3s/overlays/dev"
	@$(KUSTOMIZE) build $(KUSTOMIZE_FLAGS) deploy/k3s/overlays/dev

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
	
# -------------------------------
# Local Test Helpers
# -------------------------------

test-binding:
	go test ./tests -run TestLoadAndFree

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

smoke:
	@echo "Running smoke tests..."
	@if [ "$(shell bash -c 'source .env && echo $$FLUXIBRI_BACKEND')" = "llama.cpp" ]; then \
		echo "▶ Running CGO smoke tests for llama.cpp backend..."; \
		bash scripts/run_smoke_tests.sh --verbose; \
	else \
		echo "↺ Skipping CGO-dependent smoke tests (FLUXIBRI_BACKEND is not 'llama.cpp')"; \
	fi

# Ensure libllama.a and CGO flags are present
check-llama:
	bash scripts/check_llama_env.sh

check-prereqs:
	bash scripts/checks/check_prereqs.sh
tui-preflight:
	scripts/checks/tui_preflight.sh
devstack:
	./fluxibri devstack --build

# -------------------------------
# Llama.cpp / Bindings
# -------------------------------

ARCH := $(shell go env GOARCH)
LLAMA_CACHE := build/libllama.a

third_party/llama.cpp/build/$(ARCH)/libllama.a:
	@set -e; \
	cmake -S third_party/llama.cpp -B third_party/llama.cpp/build/$(ARCH) \
		-DLLAMA_BUILD_TESTS=OFF \
		-DBUILD_SHARED_LIBS=OFF && \
	if cmake --build third_party/llama.cpp/build/$(ARCH) --config Release --parallel $(shell nproc); then \
	mkdir -p $(dir $(LLAMA_CACHE)); \
	cp third_party/llama.cpp/build/$(ARCH)/libllama.a $(LLAMA_CACHE); \
	else \
		rm -f $(LLAMA_CACHE); \
		exit 1; \
	fi

bindings: third_party/llama.cpp/build/$(ARCH)/libllama.a

# -------------------------------
# Komplett-Pipeline
# -------------------------------

GO_CFLAGS  = -I$(CURDIR)/third_party/llama.cpp
GO_LDFLAGS = -L$(CURDIR)/third_party/llama.cpp/build/$(ARCH) \
-l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a \
-lcurl -lm -pthread -lstdc++ -fopenmp -lgomp

.PHONY: deps clean all test-binding static orchestrator-tests smoke check-llama check-prereqs fmt vet test test-quick test-integration test-smoke test-all cover cover-quick build precommit bindings

deps:
	@if [ ! -d third_party/llama.cpp ]; then \
	echo "▶ fetching llama.cpp" >&2; \
	bash scripts/setup_llama_cpp.sh --arch $(ARCH); \
	else \
	$(MAKE) third_party/llama.cpp/build/$(ARCH)/libllama.a; \
	fi

clean:
	rm -rf third_party/llama.cpp/build
	rm -f $(LLAMA_CACHE)

all: deps check-llama bindings build-only test-only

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
bootstrap: ## Only checks & minimal prep (no global installs)
	./scripts/doctor.sh

bootstrap-cluster: ## Bootstrap K3s cluster with v2 stack (control plane)
	@echo "▶ Bootstrapping Fluxibri v2 cluster (control plane + apps)"
	sudo ./scripts/bootstrap_cluster.sh --control-plane

bootstrap-worker: ## Join K3s cluster as worker node (requires SERVER_URL and TOKEN env vars)
	@echo "▶ Joining cluster as worker node"
	@if [ -z "$$SERVER_URL" ] || [ -z "$$TOKEN" ]; then \
		echo "Error: Set SERVER_URL and TOKEN environment variables"; \
		echo "Example: SERVER_URL=https://192.168.1.12:6443 TOKEN=K10xxx... make bootstrap-worker"; \
		exit 1; \
	fi
	sudo ./scripts/bootstrap_cluster.sh --worker --server-url "$$SERVER_URL" --token "$$TOKEN"

deploy-v2: ## Deploy v2 stack to existing K3s cluster
	@echo "▶ Deploying Fluxibri v2 stack to existing cluster"
	./scripts/bootstrap_cluster.sh --skip-k3s

doctor: ## Run doctor checks
	./scripts/doctor.sh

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
		if [ -z "$(AXERA_REMOTE)" ]; then echo "AXERA_REMOTE is required (e.g., codeai@192.168.1.12)" >&2; exit 1; fi; \
		if [ -z "$(AXERA_BUNDLE)" ]; then echo "AXERA_BUNDLE is required (e.g., qwen3-0.6B-ax630c)" >&2; exit 1; fi; \
		if [ -z "$(AXERA_MODEL)" ]; then echo "AXERA_MODEL is required (e.g., qwen3-0.6b)" >&2; exit 1; fi; \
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

.PHONY: axera-kubeai
axera-kubeai:
	@set -euo pipefail; \
		CMD="AXERA_MODEL=$(AXERA_MODEL) AXERA_WAIT_TIMEOUT=$(AXERA_WAIT_TIMEOUT) KUBEAI_NAMESPACE=$(KUBEAI_NAMESPACE) KUBECTL=$(KUBECTL) bash scripts/kubeai/axera_stack.sh $(AXERA_CMD) $(AXERA_ARGS)"; \
		echo "▶ $$CMD"; \
		eval "$$CMD"
DEFAULT_GO_PACKAGES := $(shell scripts/checks/go_changed_packages.sh 2>/dev/null)
ifeq ($(strip $(DEFAULT_GO_PACKAGES)),)
DEFAULT_GO_PACKAGES := ./...
endif
