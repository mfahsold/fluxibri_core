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
# Llama.cpp / Bindings
# -------------------------------

third_party/go-llama.cpp/libbinding.a:
	$(MAKE) -C third_party/go-llama.cpp libbinding.a

bindings: third_party/go-llama.cpp/libbinding.a

# -------------------------------
# Komplett-Pipeline
# -------------------------------

GO_CFLAGS  = -I$(CURDIR)/third_party/go-llama.cpp
GO_LDFLAGS = -L$(CURDIR)/third_party/go-llama.cpp -lbinding -ldl -pthread

.PHONY: deps clean all test-binding static orchestrator-tests smoke

deps:
	# nur die gepinnten Commits laden – keine Automat­ik-Updates!
	git submodule update --init --recursive
	$(MAKE) -C third_party/go-llama.cpp libbinding.a

clean:
	$(MAKE) -C third_party/go-llama.cpp clean

all: bindings build test
