# -------------------------------
# Global Setup
# -------------------------------

# 1) Go-Workspace ermitteln
GOPATH := $(shell go env GOPATH)

# 2) Externe Go-Tools (goimports, golangci-lint …) verfügbar machen
export PATH := $(PATH):$(GOPATH)/bin   # <- löst "goimports: command not found"

# Standard-Ziel, falls "make" ohne Argument aufgerufen wird
.DEFAULT_GOAL := all

# -------------------------------
# Convenience-Targets
# -------------------------------

# goimports & statisches Go-Linting
fmt:
	goimports -w $$(go list ./... | grep -v /third_party/)

# Vet + statische Checks
vet:
	go vet ./...

# Voller Test-Lauf
test:
	go test ./...

# Build aller Binaries (nur ein Beispiel – passen Sie die Liste an)
build: fmt vet
	go build ./cmd/...

# -------------------------------
# Llama.cpp Bindings
# -------------------------------

# Baut libbinding.a genau einmal; erkennt Updates automatisch
third_party/go-llama.cpp/libbinding.a:
	$(MAKE) -C third_party/go-llama.cpp libbinding.a  # Upstream-Target

bindings: third_party/go-llama.cpp/libbinding.a

# Komplett-Pipeline
all: bindings build test
GO_CFLAGS  = -I$(CURDIR)/third_party/go-llama.cpp
GO_LDFLAGS = -L$(CURDIR)/third_party/go-llama.cpp -lbinding -ldl -pthread

.PHONY: deps build test clean

deps:
	git submodule update --init --recursive --remote
	$(MAKE) -C third_party/go-llama.cpp libbinding.a

build: deps
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go build ./...

test: deps
	CGO_CFLAGS="$(GO_CFLAGS)" CGO_LDFLAGS="$(GO_LDFLAGS)" go test ./...

clean:
	$(MAKE) -C third_party/go-llama.cpp clean
