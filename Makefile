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
