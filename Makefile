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

test: deps
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go test ./...

build: deps
        CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go build ./cmd/...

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
	scripts/run_smoke_tests.sh

# -------------------------------
# llama.cpp library
# -------------------------------

third_party/llama.cpp/build/libllama.a:
       cmake -S third_party/llama.cpp -B third_party/llama.cpp/build -DLLAMA_BUILD_TESTS=OFF
       cmake --build third_party/llama.cpp/build --config Release

bindings: third_party/llama.cpp/build/libllama.a

# -------------------------------
# Komplett-Pipeline
# -------------------------------

GO_CFLAGS  = -I$(CURDIR)/third_party/llama.cpp
GO_LDFLAGS = -L$(CURDIR)/third_party/llama.cpp/build/bin -lllama -ldl -pthread

.PHONY: deps clean all test-binding static orchestrator-tests smoke

deps:
	# nur die gepinnten Commits laden – keine Automat­ik-Updates!
	git submodule update --init --recursive
       $(MAKE) third_party/llama.cpp/build/libllama.a

clean:
       rm -rf third_party/llama.cpp/build

all: bindings build test
