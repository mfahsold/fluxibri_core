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

test: deps check-llama
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go test ./...

build: deps check-llama
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" \
	go build -ldflags="-s -w" -trimpath ./cmd/...

# -------------------------------
# Local Test Helpers
# -------------------------------

test-binding:
	go test ./tests -run TestLoadAndFree

static:
	go vet ./... && staticcheck ./...

orchestrator-tests:
	go test ./pkg/orchestrator/...

smoke:
		bash scripts/run_smoke_tests.sh

# Ensure libllama.a and CGO flags are present
check-llama:
	bash scripts/check_llama_env.sh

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

# -------------------------------
# Komplett-Pipeline
# -------------------------------

GO_CFLAGS  = -I$(CURDIR)/third_party/llama.cpp
GO_LDFLAGS = -L$(CURDIR)/third_party/llama.cpp/build/$(ARCH) \
	-l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a \
	-lcurl -lm -pthread -lstdc++

.PHONY: deps update-llama clean all test-binding static orchestrator-tests smoke check-llama

deps:
	# nur die gepinnten Commits laden – keine Automat­ik-Updates!
	git submodule update --init --recursive
	$(MAKE) third_party/llama.cpp/build/$(ARCH)/libllama.a

update-llama:
	git submodule update --remote third_party/llama.cpp
	$(MAKE) third_party/llama.cpp/build/$(ARCH)/libllama.a

	clean:
	# Only drop build artifacts so llama.cpp itself stays intact
	rm -rf third_party/llama.cpp/build
	rm -f $(LLAMA_CACHE)

	clean-all:
	rm -rf third_party/llama.cpp
	rm -f $(LLAMA_CACHE)

all: bindings build test
