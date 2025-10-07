# ==============================================================================
# Fluxibri Makefile
# ==============================================================================
#
# This Makefile provides targets for building, testing, and managing the
# Fluxibri project. It handles CGO compilation with llama.cpp, runs tests
# with varying complexity, and includes cleanup utilities.

# ==============================================================================
# Main Targets & Aliases
# ==============================================================================

# Default target: full build pipeline
all: deps check-llama bindings build-only test-suite

# ==============================================================================
# .PHONY Declarations
# ==============================================================================

.PHONY: all build build-only fluxibri bindings \
        test verify test-suite test-unit test-quick test-quick-cgo test-quick-core test-only test-smoke test-bitnet \
        orchestrator-tests smoke test-binding test-race test-shuffle \
        fmt vet static precommit \
        clean clean-root clean-all \
        deps check-llama check-prereqs update-llama \
        tui tui-quick tui-preflight devstack bootstrap doctor \
        export-latent-model \
        proto help
#
# Quick Reference:
#   make all           - Full build pipeline (deps + check + bindings + build + test)
#   make build         - Build all binaries with dependencies
#   make verify        - Run full verification chain (quick + CGO + smoke)
#   make test-quick    - Run fast tests (no CGO)
#   make test-race     - Run race detector against active packages
#   make test-shuffle  - Run shuffled go test sweep for order sensitivity
#   make clean-root    - Move build artifacts from root to build/
#   make precommit     - Run pre-commit hooks on staged files
#   make static        - Run static analysis (vet + staticcheck)
#   make tui           - Launch Fluxibri TUI
#   make devstack      - Start development stack
#
# Environment Variables:
#   QUICK_TEST_PACKAGES       - Packages to test in quick mode (default: ./pkg/... ./tests)
#   QUICK_TEST_EXTRA_PACKAGES - Additional packages for quick tests
#   QUICK_TEST_FLAGS          - Extra flags for go test
#   QUICK_TEST_TAGS           - Build tags for quick tests
#   QUICK_TEST_CGO            - CGO_ENABLED setting (default: 0)
#   GO_TEST_PACKAGES          - Packages for full test suite
#
# See also: README.md, docs/technical/guides/CommonCommands.md
#
# ==============================================================================

# -------------------------------
# Global Configuration
# -------------------------------

GOPATH := $(shell go env GOPATH)
export PATH := $(PATH):$(GOPATH)/bin
.DEFAULT_GOAL := all

ARCH := $(shell go env GOARCH)
LLAMA_CACHE := build/libllama.a
CPU_COUNT ?= $(shell command -v nproc >/dev/null 2>&1 && nproc || sysctl -n hw.logicalcpu 2>/dev/null || echo 1)
ifeq ($(strip $(CPU_COUNT)),)
CPU_COUNT := 1
endif
ifeq ($(CPU_COUNT),0)
CPU_COUNT := 1
endif
GO_TEST_CONCURRENCY = -p=$(CPU_COUNT) -parallel=$(CPU_COUNT)

# Default packages for quick tests (library code focus)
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

# Default unit-test packages (override via UNIT_TEST_PACKAGES)
UNIT_TEST_PACKAGES ?= \
	./pkg/... \
	./cmd/fluxibri

# CGO-gated packages that require llama.cpp
CGO_QUICK_PACKAGES=\
	./pkg/simpleworker \
	./cmd/worker_small \
	./cmd/worker_micro

# llama.cpp CGO flags
GO_CFLAGS  = -I$(CURDIR)/third_party/llama.cpp
GO_LDFLAGS = -L$(CURDIR)/third_party/llama.cpp/build/$(ARCH) \
-l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a \
-lcurl -lm -pthread -lstdc++ -fopenmp -lgomp

# Auto-detect changed packages for faster testing
DEFAULT_GO_PACKAGES := $(shell scripts/checks/go_changed_packages.sh 2>/dev/null)
ifeq ($(strip $(DEFAULT_GO_PACKAGES)),)
DEFAULT_GO_PACKAGES := ./...
endif

# ==============================================================================
# Build Targets
# ==============================================================================

# Full build: dependencies + llama check + bindings + compilation
build: deps check-llama build-only

# Compile all binaries (assumes dependencies already built)
build-only:
	@echo "▶ Building core commands..."
	@CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
		go build -p=$$(nproc) -ldflags "-s -w" \
		./cmd/fluxibri \
		./cmd/orchestrator \
		./cmd/retriever \
		./cmd/worker_small \
		./cmd/worker_micro \
		./cmd/worker_big \
		./cmd/worker_pico \
		./cmd/context_builder \
		./cmd/api_server \
		./cmd/check_llama_env \
		./cmd/check_prereqs \
		./cmd/embed_server
	@echo "▶ Building optional commands (with tags)..."
	@CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
		go build -p=$$(nproc) -ldflags "-s -w" -tags latentpb \
		./cmd/latentreasoner 2>/dev/null || echo "⚠️  latentreasoner skipped (needs latentpb tag + deps)"
	@CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
		go build -p=$$(nproc) -ldflags "-s -w" -tags batcherproto \
		./cmd/worker_batcher 2>/dev/null || echo "⚠️  worker_batcher skipped (needs batcherproto tag + deps)"
	@echo "✅ Core binaries built successfully"

# Compile the main fluxibri binary
fluxibri:
	@echo "▶ Building fluxibri binary..."
	@. local_env/llama_env.sh && CGO_ENABLED=1 go build -tags llama -o fluxibri ./cmd/fluxibri

# Compile llama.cpp bindings to static library
bindings: third_party/llama.cpp/build/$(ARCH)/libllama.a

# ==============================================================================
# Test Targets
# ==============================================================================

# Comprehensive test suite with llama.cpp checks
TEST_CHAIN = test-quick test-quick-cgo test-smoke

test-suite: $(TEST_CHAIN)

verify: deps check-llama test-suite

test: verify

# Pure Go unit tests (./pkg and ./cmd) without external services
test-unit:
	@echo "▶ go test (unit profile: $(UNIT_TEST_PACKAGES))"
	TEST_PROFILE=$${TEST_PROFILE:-pure} \
		CGO_ENABLED=0 NO_DOTENV=1 \
		go test $(GO_TEST_CONCURRENCY) -count=1 $(UNIT_TEST_PACKAGES)

# Fast test suite (no CGO, library packages only)
test-quick:
	PACKAGES="$${QUICK_TEST_PACKAGES:-}"; \
	if [ -z "$$PACKAGES" ]; then PACKAGES="$(DEFAULT_GO_PACKAGES)"; fi; \
	EXTRA="$(strip $(QUICK_TEST_EXTRA_PACKAGES))"; \
	echo "▶ go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $$PACKAGES $$EXTRA"; \
	CGO_ENABLED=$${QUICK_TEST_CGO:-0} NO_DOTENV=1 \
		go test $(GO_TEST_CONCURRENCY) $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $$PACKAGES $$EXTRA

# Test CGO-gated packages (requires llama.cpp)
test-quick-cgo:
	echo "▶ go test -count=1 $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(CGO_QUICK_PACKAGES)"; \
	CGO_ENABLED=1 NO_DOTENV=1 \
		go test $(GO_TEST_CONCURRENCY) -count=1 $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(CGO_QUICK_PACKAGES)

# Test core packages only (fastest feedback loop)
test-quick-core:
	echo "▶ go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(QUICK_TEST_CORE_PACKAGES)"; \
	CGO_ENABLED=$${QUICK_TEST_CGO:-0} NO_DOTENV=1 \
		go test $(GO_TEST_CONCURRENCY) $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $(QUICK_TEST_CORE_PACKAGES)

# Run tests without dependency checks (assumes environment ready)
test-only:
	PACKAGES="$${GO_TEST_PACKAGES:-$(DEFAULT_GO_PACKAGES)}"; \
	echo "▶ go test -count=1 $$PACKAGES"; \
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go test $(GO_TEST_CONCURRENCY) -count=1 $$PACKAGES

# Smoke tests for devstack integration
test-smoke: check-llama
	RUN_DEVSTACK_TESTS=1 RUN_SMOKE_TESTS=1 CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
		go test $(GO_TEST_CONCURRENCY) -count=1 -tags smoke ./tests -run Smoke

.PHONY: test-integration
test-integration: fluxibri
	./scripts/tests/run_integration.sh

# Verify BitNet native build (optional, skips if not available)
test-bitnet:
	@if pkg-config --exists bitnet >/dev/null 2>&1; then \
		echo "▶ running BitNet tagged build/test"; \
		CGO_ENABLED=1 NO_DOTENV=1 go test -count=1 -tags bitnet ./pkg/bitnet; \
	else \
		echo "⏭  skipping BitNet tests — pkg-config 'bitnet' not found"; \
	fi

# Test orchestrator package specifically
orchestrator-tests:
	go test ./pkg/orchestrator/...

# Alias for test-smoke
smoke: test-smoke
	bash scripts/run_smoke_tests.sh

# Test llama.cpp bindings
test-binding:
	go test ./tests -run TestLoadAndFree

# Extended validation helpers
RACE_TEST_PACKAGES ?= $(DEFAULT_GO_PACKAGES)
SHUFFLE_TEST_PACKAGES ?= $(DEFAULT_GO_PACKAGES)
SHUFFLE_MODE ?= on

test-race:
	PACKAGES="$(strip $(RACE_TEST_PACKAGES))"; \
	if [ -z "$$PACKAGES" ]; then \
		echo "No Go packages resolved for race detection."; \
		exit 0; \
	fi; \
	echo "▶ go test -race $(GO_TEST_CONCURRENCY) -count=1 $$PACKAGES"; \
	CGO_ENABLED=1 NO_DOTENV=1 \
		go test -race $(GO_TEST_CONCURRENCY) -count=1 $$PACKAGES

test-shuffle:
	PACKAGES="$(strip $(SHUFFLE_TEST_PACKAGES))"; \
	if [ -z "$$PACKAGES" ]; then \
		echo "No Go packages resolved for shuffle run."; \
		exit 0; \
	fi; \
	echo "▶ go test $(GO_TEST_CONCURRENCY) -shuffle=$(SHUFFLE_MODE) -count=1 $$PACKAGES"; \
	CGO_ENABLED=0 NO_DOTENV=1 \
		go test $(GO_TEST_CONCURRENCY) -shuffle=$(SHUFFLE_MODE) -count=1 $$PACKAGES

# ==============================================================================
# Static Analysis & Code Quality
# ==============================================================================

# Format Go code with goimports
fmt:
	goimports -w $$(go list ./... | grep -v /third_party/)

# Run go vet
vet:
	go vet ./...

# Run static analysis (vet + staticcheck, skips llm_service if llama.cpp unavailable)
static:
	@echo "Running static checks (will skip pkg/llm_service if 'llama' pkg-config not found)..."
	@if pkg-config --exists llama >/dev/null 2>&1; then \
		go vet ./... && staticcheck ./...; \
	else \
		echo "pkg-config cannot find 'llama' — excluding pkg/llm_service from static checks"; \
		go vet $(shell go list ./... | grep -v '/pkg/llm_service') && staticcheck $(shell go list ./... | grep -v '/pkg/llm_service'); \
	fi

# Run pre-commit hooks on tracked files
precommit:
	pre-commit run --files $(shell git ls-files)

# ==============================================================================
# Cleanup & Maintenance
# ==============================================================================

# Move root-level build artifacts to build/ directory
clean-root:
	@echo "▶ Cleaning root directory build artifacts..."
	@mkdir -p build/
	@for file in *.test api_server orchestrator retriever worker_* check_llama_env check_prereqs client_stub latentreasoner latentreasoner_http warp_pca_refit warpbench warpclient; do \
		if [ -f "$$file" ] && [ -x "$$file" ]; then \
			echo "  Moving $$file → build/"; \
			mv "$$file" build/; \
		fi; \
	done
	@echo "✓ Root directory cleaned"
	
# Build llama.cpp static library (internal target)
third_party/llama.cpp/build/$(ARCH)/libllama.a:
	@set -e; \
	cmake -S third_party/llama.cpp -B third_party/llama.cpp/build/$(ARCH) -DLLAMA_BUILD_TESTS=OFF && \
	if cmake --build third_party/llama.cpp/build/$(ARCH) --config Release --parallel $(shell nproc); then \
	mkdir -p $(dir $(LLAMA_CACHE)); \
	cp third_party/llama.cpp/build/$(ARCH)/libllama.a $(LLAMA_CACHE); \
	else \
		rm -f $(LLAMA_CACHE); \
		exit 1; \
	fi

# Clean llama.cpp build artifacts
clean:
	rm -rf third_party/llama.cpp/build
	rm -f $(LLAMA_CACHE)

# Clean all build artifacts including third_party builds
clean-all: clean
	@echo "▶ Removing all build artifacts..."
	rm -rf build/
	@echo "✓ All artifacts removed"

# ==============================================================================
# Dependencies & Prerequisites
# ==============================================================================

# Fetch and build llama.cpp if not present
deps:
	@if [ ! -d third_party/llama.cpp ]; then \
	echo "▶ fetching llama.cpp" >&2; \
	bash scripts/setup_llama_cpp.sh --arch $(ARCH); \
	else \
	$(MAKE) third_party/llama.cpp/build/$(ARCH)/libllama.a; \
	fi

# Ensure libllama.a and CGO flags are present
check-llama:
	bash scripts/check_llama_env.sh

# Check system prerequisites
check-prereqs:
	bash scripts/check_prereqs.sh

# ==============================================================================
# Development Workflow
# ==============================================================================

# Launch Fluxibri TUI (uses built binary when present, otherwise go run)
tui:
	@if [ -x ./fluxibri ]; then \
		./fluxibri up; \
	else \
		go run ./cmd/fluxibri up; \
	fi

# Launch TUI with preflight and quick mode
tui-quick:
	@if [ -x ./fluxibri ]; then \
		./fluxibri up --preflight --quick; \
	else \
		go run ./cmd/fluxibri up --preflight --quick; \
	fi

# Run TUI preflight checks
tui-preflight:
	scripts/checks/tui_preflight.sh

# Start development stack (with image build)
devstack:
	./fluxibri devstack --build

# Run system health checks (minimal prep, no global installs)
bootstrap:
	./scripts/doctor.sh

# Alias for bootstrap
doctor:
	./scripts/doctor.sh

# ==============================================================================
# Model Management
# ==============================================================================

# Export Perceiver model from PyTorch to ONNX for latent reasoning
export-latent-model:
	@echo "Exporting Perceiver model to ONNX..."
	@if [ ! -x scripts/export_perceiver_onnx.py ]; then \
		echo "ERROR: Export script not found or not executable: scripts/export_perceiver_onnx.py"; \
		exit 1; \
	fi
	@if ! command -v python3 >/dev/null 2>&1; then \
		echo "ERROR: python3 not found. Install Python 3 to continue."; \
		exit 1; \
	fi
	@if ! python3 -c "import torch" 2>/dev/null; then \
		echo "ERROR: PyTorch not installed."; \
		echo "Install dependencies: pip install torch transformers onnx onnxruntime huggingface-hub"; \
		exit 1; \
	fi
	python3 scripts/export_perceiver_onnx.py --quantize --validate

# ==============================================================================
# Code Generation
# ==============================================================================

# Generate Go code from protobuf files
proto:
	@echo "Generating Go code from .proto files..."
	protoc -I proto --go_out=. --go-grpc_out=. proto/fluxibri/latent/latent.proto
	protoc -I proto --go_out=. --go-grpc_out=. proto/fluxibri/embedding/embedding.proto
	protoc -I proto --go_out=. --go-grpc_out=. proto/fluxibri/latentpanel/panel.proto
	@echo "Moving generated files to correct location..."
	@mv ./github.com/mfahsold/fluxibri_core/proto/fluxibri/latent/*.pb.go proto/fluxibri/latent/ 2>/dev/null || true
	@mv ./github.com/mfahsold/fluxibri_core/proto/fluxibri/embedding/*.pb.go proto/fluxibri/embedding/ 2>/dev/null || true
	@mv ./github.com/mfahsold/fluxibri_core/proto/fluxibri/latentpanel/*.pb.go proto/fluxibri/latentpanel/ 2>/dev/null || true
	@rm -rf ./github.com 2>/dev/null || true
	@echo "Proto generation complete"

# ==============================================================================
# Help
# ==============================================================================

# Display common targets and their purpose
help:
	@echo "Fluxibri Makefile targets:" && \
	echo "  all                - Full build: deps + check + bindings + build + test" && \
	echo "  build              - Build all binaries (runs deps + check-llama)" && \
	echo "  build-only         - Build binaries only (no deps)" && \
	echo "  fluxibri           - Build the main fluxibri binary" && \
	echo "  bindings           - Compile llama.cpp static library" && \
	echo "  test               - Run comprehensive test suite" && \
	echo "  test-quick         - Fast tests without CGO (lib packages)" && \
	echo "  test-quick-core    - Fastest tests (core pkgs)" && \
	echo "  test-quick-cgo     - Tests requiring CGO + llama.cpp" && \
	echo "  test-only          - Run tests without env/deps checks" && \
	echo "  test-smoke         - Devstack smoke tests" && \
	echo "  fmt                - goimports format" && \
	echo "  vet                - go vet checks" && \
	echo "  static             - vet + staticcheck (skips CGO-gated when missing)" && \
	echo "  precommit          - Run pre-commit hooks" && \
	echo "  clean              - Remove third_party llama builds" && \
	echo "  clean-root         - Move root binaries to build/" && \
	echo "  clean-all          - Remove all build artefacts" && \
	echo "  deps               - Fetch/build third_party deps (llama.cpp)" && \
	echo "  check-llama        - Verify llama.cpp environment" && \
	echo "  check-prereqs      - Check system prerequisites" && \
	echo "  tui                - Launch Fluxibri TUI" && \
	echo "  tui-quick          - TUI with preflight + quick mode" && \
	echo "  tui-preflight      - Run TUI preflight checks" && \
	echo "  devstack           - Start development stack (with build)" && \
	echo "  doctor/bootstrap   - Environment diagnostics" && \
	echo "  proto              - Generate protobuf stubs"

# ==============================================================================
# Internal Targets (llama.cpp compilation)
# ==============================================================================
