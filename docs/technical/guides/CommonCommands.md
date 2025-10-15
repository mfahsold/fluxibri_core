---
title: "Common Commands"
summary: "Frequently used Fluxibri CLI commands and development workflows"
importance: 8
updated: 2025-10-15
review:
  needed: true
  tags:
    - health_cmds
    - stack_control
    - docker_compose
  summary: "Canonical command reference; other guides should link here; move docker-compose specifics into advanced ops."
---

# Common Commands

*Frequently used Fluxibri CLI commands and development workflows*

## 🚀 Quick Command Reference

### Project Setup
```bash
# One-shot complete setup (recommended)
./scripts/quickstart.sh

# Manual setup steps
make deps                    # Install all dependencies
./scripts/bootstrap/setup_llama_cpp.sh  # Setup llama.cpp
make build                   # Build all components
```

### Development Workflow
```bash
# Start development environment
./fluxibri dev-up

# Run tests incrementally
make test-quick         # Fast tests (~2 min)
make test-quick-core    # Core package tests only
make test               # Full test suite (~10 min)

# Check code quality
make precommit          # Full quality checks
make fmt               # Format code only
make static            # Linting and static analysis
```

### Container Operations
```bash
# Start production stack
./fluxibri up --preflight

# Development stack with rebuild
make devstack
make devstack-rebuild

# Check container health
docker ps | grep fluxibri
docker-compose logs orchestrator
```

### Diagnostics & Troubleshooting
```bash
# System health check
./fluxibri doctor        # Environment validation
./fluxibri self-check    # Service health

# Debug information
./fluxibri check         # Config & prerequisites validation
make check-prereqs       # Dependency verification

# Logs and monitoring
docker-compose logs -f orchestrator
tail -f logs/fluxibri.log
```

## 📋 Development Workflow Commands

### Daily Development Cycle
```bash
# 1. Pull latest changes
git pull origin main

# 2. Check environment
make check-prereqs

# 3. Run fast tests
make test-quick

# 4. Start development stack
./fluxibri dev-up

# 5. Make changes...
# 6. Run pre-commit checks
make precommit

# 7. Test changes
make test

# 8. Push for review
git push origin feature/your-branch
```

### Contributing Workflow
```bash
# Fork and clone repository
git clone https://github.com/yourusername/fluxibri_core.git
cd fluxibri_core

# Setup development environment
./scripts/quickstart.sh

# Create feature branch
git checkout -b feature/your-feature-name

# Make changes with TDD
make test-quick      # Red - write test
# implement feature
make test-quick      # Green - test passes

# Quality gates
make precommit       # Code formatting, linting
make test           # Full test coverage
make smoke          # Integration tests

# Commit with DCO sign-off
git add .
git commit -s -m "feat: add your feature description"

# Push and create PR
git push origin feature/your-feature-name
```

## 🏗️ Build System Commands

### Standard Build
```bash
# Build all components
make build

# Build specific components
make build-cli        # CLI tools only
make build-worker     # Worker binaries
make build-api        # API server

# Clean and rebuild
make clean
make build
```

### Optimized Builds
```bash
# Release build (with optimizations)
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" ./cmd/fluxibri

# Debug build (with symbols)
go build -race -gcflags="all=-N -l" ./cmd/fluxibri

# Cross-compilation
GOOS=linux GOARCH=arm64 go build ./cmd/fluxibri
GOOS=darwin GOARCH=arm64 go build ./cmd/fluxibri
```

### Build Troubleshooting
```bash
# Check build dependencies
make check-build-deps

# Debug linker issues
go build -x -v ./cmd/fluxibri 2>&1 | head -50

# Check CGO dependencies
pkg-config --list-all | grep llama
```

## 🧪 Testing Commands

### Test Categories
```bash
# Unit tests only (fast)
go test ./pkg/... -short

# Integration tests
make test-integration

# End-to-end tests
make smoke

# Performance tests
make bench

# CGO-dependent tests
make test-cgo
```

### Test Debugging
```bash
# Run test with verbose output
go test -v ./pkg/config/

# Run specific test
go test -run TestConfigLoad ./pkg/config/

# Run tests with race detection
go test -race ./pkg/warpstore/

# Debug test failures
go test -count=5 ./pkg/orchestrator/  # Run multiple times
make test-verbose                    # Detailed test output
```

### Coverage & Quality
```bash
# Generate coverage report
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html

# Check test coverage
make coverage

# Quality metrics
make staticcheck    # Static analysis
make govet         # Standard vet checks
```

## 🔧 Configuration & Environment

### Environment Setup
```bash
# Load development environment
set -a && source .env.local && set +a

# Check environment and prerequisites
./fluxibri check

# Show effective configuration
./fluxibri env-info

# Override config for debugging
FLU_XIBRI_LOG_LEVEL=debug ./fluxibri up
```

### Configuration Management
```bash
# Validate configuration
./fluxibri config validate

# Show current settings
./fluxibri config show

# Migrate configuration
./fluxibri config migrate

# Reset to defaults
./fluxibri config reset
```

## 📊 Monitoring & Observability

### Service Monitoring
```bash
# Health status
curl http://localhost:8080/health

# Metrics endpoint
curl http://localhost:9090/metrics

# Service discovery
curl http://localhost:8080/debug/service-registry
```

### Log Analysis
```bash
# Follow logs
docker-compose logs -f orchestrator

# Search logs
docker-compose logs orchestrator | grep "ERROR"

# Performance monitoring
docker stats
htop
```

### Benchmarking
```bash
# Quick benchmark
make bench-quick

# Full benchmark suite
make bench

# Custom benchmarks
go test -bench=. -benchmem ./pkg/warpstore/
```

## 🚀 Operational Commands

### Production Deployment
```bash
# Preflight checks
./fluxibri doctor

# Zero-downtime deployment
docker-compose pull
docker-compose up -d orchestrator
docker-compose up -d worker

# Health verification
./fluxibri up --check-only
```

### Backup & Recovery
```bash
# Backup data
./scripts/backup.sh

# Backup models (if using local storage)
cp -r models/ /backup/models/

# Restore from backup
docker-compose down
./scripts/restore.sh /path/to/backup
```

### Maintenance Operations
```bash
# Graceful shutdown
docker-compose down --timeout 30

# Force restart
docker-compose restart orchestrator

# Update without downtime
./scripts/rolling-update.sh
```

## 🐛 Emergency Commands

### Service Recovery
```bash
# Quick system restart
docker-compose down && docker-compose up -d

# Force clean restart
docker system prune -f
docker-compose up --build --force-recreate

# Emergency logging
docker-compose logs --tail=1000 > emergency_logs.txt
```

### Debug Mode
```bash
# Maximum logging
export FLUXIBRI_LOG_LEVEL=trace
export RUST_LOG=debug

# Verbose startup
./fluxibri up --verbose --debug

# Preserve logs on failure
PRESERVE_LOGS=1 make test
```

## 📚 Development Helper Commands

### Documentation
```bash
# Build documentation
make docs

# Serve docs locally
mkdocs serve

# Check links
./scripts/checks/check_links.sh

# Generate API docs
make docs-api
```

### Code Quality
```bash
# Format code
make fmt

# Comprehensive quality check
make precommit

# Generate dependency graph
go mod graph | head -20

# Check for unused dependencies
go mod tidy
go mod why ./pkg/worker
```

## 🎯 Command Patterns

### Common Flag Patterns
```bash
# Quiet execution (no interactive prompts)
./fluxibri up --yes --quiet

# Debug mode
./fluxibri up --debug --verbose

# Custom configuration
./fluxibri up --config /path/to/custom.yaml

# Temporary overrides
FLU_XIBRI_WORKER_COUNT=4 ./fluxibri up
```

### Command Chaining
```bash
# Setup → Test → Build → Deploy
make deps && make test-quick && make build && ./fluxibri up

# Clean development cycle
make clean && make build && make test && ./fluxibri dev-up

# Production deploy with checks
./fluxibri doctor && docker-compose pull && docker-compose up -d && ./fluxibri self-check
```

---

Note: Prefer the Fluxibri TUI/CLI to manage the stack; avoid manual docker compose.

*This command reference is automatically maintained. Last updated: 2025-10-15*

## Quick Reference
- **Setup**: `./scripts/quickstart.sh`
- **Develop**: `./fluxibri dev-up`
- **Test**: `make test-quick`
- **Deploy**: `./fluxibri up --preflight`
- **Debug**: `./fluxibri doctor`
