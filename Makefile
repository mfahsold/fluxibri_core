# -------------------------------
# Global Setup
# -------------------------------

GOPATH := $(shell go env GOPATH)
	export PATH := $(PATH):$(GOPATH)/bin
.DEFAULT_GOAL := all

# -------------------------------
# Convenience-Targets
# -------------------------------

fmt:
	goimports -w $$(go list ./... | grep -v /third_party/)

vet:
	go vet ./...

test: deps check-llama test-quick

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
	PACKAGES="$${QUICK_TEST_PACKAGES:-}"; \
	if [ -z "$$PACKAGES" ]; then PACKAGES="$(DEFAULT_GO_PACKAGES)"; fi; \
	EXTRA="$(strip $(QUICK_TEST_EXTRA_PACKAGES))"; \
	echo "▶ go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $$PACKAGES $$EXTRA"; \
	CGO_ENABLED=$${QUICK_TEST_CGO:-0} NO_DOTENV=1 \
		go test $${QUICK_TEST_TAGS:+-tags $${QUICK_TEST_TAGS}} $${QUICK_TEST_FLAGS} $$PACKAGES $$EXTRA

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

test-smoke: check-llama
	RUN_DEVSTACK_TESTS=1 RUN_SMOKE_TESTS=1 CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
		go test -count=1 -tags smoke ./tests -run Smoke

# Optional: verify BitNet native build if available (skips gracefully otherwise).
test-bitnet:
	@if pkg-config --exists bitnet >/dev/null 2>&1; then \
		echo "▶ running BitNet tagged build/test"; \
		CGO_ENABLED=1 NO_DOTENV=1 go test -count=1 -tags bitnet ./pkg/bitnet; \
	else \
		echo "⏭  skipping BitNet tests — pkg-config 'bitnet' not found"; \
	fi

build: deps check-llama build-only

build-only:
       CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
       go build -ldflags "-s -w" ./cmd/...

precommit:
	pre-commit run --files $(shell git ls-files)

# -------------------------------
# Cleanup Targets
# -------------------------------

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

# Clean all build artifacts including third_party builds
clean-all: clean
	@echo "▶ Removing all build artifacts..."
	rm -rf build/
	@echo "✓ All artifacts removed"
	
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

smoke: test-smoke
	bash scripts/run_smoke_tests.sh

# Ensure libllama.a and CGO flags are present
check-llama:
	bash scripts/check_llama_env.sh

check-prereqs:
	bash scripts/check_prereqs.sh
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
	cmake -S third_party/llama.cpp -B third_party/llama.cpp/build/$(ARCH) -DLLAMA_BUILD_TESTS=OFF && \
	if cmake --build third_party/llama.cpp/build/$(ARCH) --config Release --parallel $(shell nproc); then \
	mkdir -p $(dir $(LLAMA_CACHE)); \
	cp third_party/llama.cpp/build/$(ARCH)/libllama.a $(LLAMA_CACHE); \
	else \
		rm -f $(LLAMA_CACHE); \
		exit 1; \
	fi

bindings: third_party/llama.cpp/build/$(ARCH)/libllama.a

# Generate Go code from protobuf files
proto:
	@echo "Generating Go code from .proto files..."
	protoc -I proto --go_out=. --go-grpc_out=. proto/fluxibri/latent/latent.proto
	@echo "Moving generated files to correct location..."
	@mv ./github.com/mfahsold/fluxibri_core/proto/fluxibri/latent/*.pb.go proto/fluxibri/latent/ 2>/dev/null || true
	@rm -rf ./github.com 2>/dev/null || true
	@echo "Proto generation complete"

# -------------------------------
# Komplett-Pipeline
# -------------------------------

GO_CFLAGS  = -I$(CURDIR)/third_party/llama.cpp
GO_LDFLAGS = -L$(CURDIR)/third_party/llama.cpp/build/$(ARCH) \
-l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a \
-lcurl -lm -pthread -lstdc++ -fopenmp -lgomp

.PHONY: deps update-llama clean clean-root clean-all all test-binding static orchestrator-tests smoke check-llama check-prereqs fmt vet test build precommit bindings proto

deps:
	@if [ ! -d third_party/llama.cpp ]; then \
	echo "▶ fetching llama.cpp" >&2; \
	bash scripts/setup_llama_cpp.sh --arch $(ARCH); \
	else \
	$(MAKE) third_party/llama.cpp/build/$(ARCH)/libllama.a; \
	fi
	
update-llama:
	echo "update-llama target removed" >&2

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

doctor: ## Run doctor checks
	./scripts/doctor.sh
DEFAULT_GO_PACKAGES := $(shell scripts/checks/go_changed_packages.sh 2>/dev/null)
ifeq ($(strip $(DEFAULT_GO_PACKAGES)),)
DEFAULT_GO_PACKAGES := ./...
endif
