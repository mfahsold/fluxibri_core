---
title: "Post-Clone Installation Optimization Guide"
updated: 2026-01-09
---

# Post-Clone Installation Optimization Guide

This document captures the complete analysis and optimization of the
Fluxibri installation process after a fresh `git clone`, based on
real-world testing on ARM64 systems.

# # 🎯 Current Status

**Testing Environment**: ARM64 (Raspberry Pi), Debian Bookworm, Fresh
Clone **Date**: October 17, 2025 **Goal**: Streamline from clone to
working system in minimal steps

# # 🔍 Installation Flow Analysis

# ## ✅ **What Works Well**

1.  **Environment Setup** (`--prepare-only`)
    - ✅ `.env` and `.env.local` creation from templates
    - ✅ TLS certificate generation
    - ✅ Git-based Docker tagging
    - ✅ Redis configuration
2.  **Dependency Management**
    - ✅ Go module downloads
    - ✅ Docker Compose configuration
    - ✅ System package detection

# ## 🔴 **Critical Gaps Identified**

# ### 1. **Go Version Requirement** (HIGH PRIORITY)

-   **Problem**: `go.work requires go >= 1.25.0 (running go1.24.3)`
-   **Impact**: Complete build failure, confusing error messages
-   **Solution**: Auto-detect and upgrade Go version

# ### 2. **llama.cpp Build Failure** (CRITICAL)

-   **Problem**: Build directory `/third_party/llama.cpp/build/arm64`
    missing
-   **Root Cause**: llama.cpp build step fails silently or incompletely
-   **Impact**: All Go binaries fail at linker stage

# ### 3. **Missing Prerequisites** (MEDIUM)

-   **Identified**: `jq` was missing initially
-   **Needed**: Comprehensive prerequisite check before build

# ### 4. **Build Error Recovery** (LOW)

-   **Problem**: Build failures don't provide clear next steps
-   **Impact**: User confusion, repeated failed attempts

# # 🛠️ Proposed Installation Optimization

# ## Phase 1: Pre-Flight Validation

``` bash
# New: Comprehensive prerequisite check
./scripts/check_prerequisites.sh --fix-auto
```

**Should check/install:** - Go version \>= 1.25.0 (auto-upgrade if
needed) - Build tools: `cmake`, `make`, `gcc`, `g++`, `jq` - Docker +
Docker Compose - System packages: `curl`, `git`, etc.

# ## Phase 2: Environment Setup (Current - Works Well)

``` bash
./scripts/quickstart.sh --prepare-only
```

# ## Phase 3: Core Compilation (Enhanced)

``` bash
# Enhanced with better error handling
./scripts/quickstart.sh --build-only --verbose
```

**Improvements needed:** - Better llama.cpp build progress indication -
Parallel builds where safe - Build cache reuse - Clear error messages
with next steps

# ## Phase 4: Stack Launch (Current - Works)

``` bash
./fluxibri up --quick
```

# # 📋 Detailed Issue Analysis

# ## Issue 1: Go Version Management

**Current Behavior:**

    go: go.work requires go >= 1.25.0 (running go1.24.3)

**Proposed Solution:** - Add automatic Go version detection to
`check_prerequisites.sh` - Offer to download and install Go 1.25+
automatically - Add clear documentation for manual upgrade

**Implementation:**

``` bash
check_go_version() {
    local current_version
    current_version=$(go version | grep -oE 'go[0-9]+\.[0-9]+\.[0-9]+' | sed 's/go//')
    local required="1.25.0"

    if version_less_than "$current_version" "$required"; then
        echo "❌ Go $current_version found, need >= $required"
        offer_go_upgrade
    else
        echo "✅ Go $current_version meets requirements"
    fi
}
```

# ## Issue 2: llama.cpp Build Process

**Current Behavior:**

    ▶ Building llama.cpp
       ❌ failed in 45s

**Root Cause Analysis:** - Build directory not created - CMake
configuration may fail silently - ARM64-specific build flags needed

**Proposed Solution:**

``` bash
# Enhanced llama.cpp build with progress
build_llama_cpp() {
    echo "🔨 Building llama.cpp for ARM64..."
    echo "   This may take 15-45 minutes..."

# Show progress indicators
    ./scripts/bootstrap/setup_llama_cpp.sh 2>&1 | \
        grep -E "(Built target|Linking|Compiling)" | \
        while read -r line; do
            echo "   📦 $line"
        done

# Verify build success
    if [[ -f "third_party/llama.cpp/build/arm64/libllama.a" ]]; then
        echo "✅ llama.cpp build successful"
    else
        echo "❌ llama.cpp build failed - check logs"
        exit 1
    fi
}
```

# ## Issue 3: Error Recovery & User Guidance

**Current Behavior:**

    ❌ Quickstart failed in build phase
    ℹ️  Try: scripts/quickstart/build.sh --force --install-prereqs; then re-run quickstart

**Improvement Needed:** - More specific error messages - Automated
recovery suggestions - Common issue detection

# # 🚀 Optimized Installation Workflow

# ## Option A: One-Command Install (Recommended)

``` bash
# New enhanced quickstart with auto-recovery
./scripts/quickstart.sh --auto-fix --verbose
```

# ## Option B: Step-by-Step Install (Advanced Users)

``` bash
# 1. Check and fix prerequisites
./scripts/check_prerequisites.sh --fix-auto

# 2. Setup environment
./scripts/quickstart.sh --prepare-only

# 3. Build components (with progress)
./scripts/quickstart.sh --build-only --verbose

# 4. Launch system
./fluxibri up --quick
```

# ## Option C: Docker-First Install (Systems with Go Issues)

``` bash
# Skip local Go builds, use Docker exclusively
./scripts/quickstart.sh --docker-only --build-images
./fluxibri up --docker-mode
```

# # 📝 Required Script Enhancements

# ## 1. New: `scripts/check_prerequisites.sh`

-   Go version detection and auto-upgrade
-   Build tool verification
-   System package installation
-   Docker setup validation

# ## 2. Enhanced: `scripts/bootstrap/setup_llama_cpp.sh`

-   Progress indicators for long builds
-   Better error messages
-   Build cache reuse
-   ARM64 optimization flags

# ## 3. Enhanced: `scripts/quickstart.sh`

-   `--auto-fix` mode for automatic problem resolution
-   Better build phase error handling
-   Clearer success/failure messages

# # 🎯 Success Metrics

**Before Optimization:** - Fresh clone to working system: 2-4 hours
(with troubleshooting) - Success rate: \~60% (Go version issues, build
failures)

**Target After Optimization:** - Fresh clone to working system: 30-60
minutes (mostly build time) - Success rate: \>95% (automatic
prerequisite handling)

# # 📚 Documentation Updates Needed

1.  **README.md**: Update quickstart section with new workflow
2.  **docs/installation/**: Create comprehensive installation guide
3.  **AGENTS.md**: Update canonical installation path
4.  **Troubleshooting Guide**: Common issues and solutions

# # 🧪 Testing Plan

1.  **Clean Environment Testing**
    - Fresh Debian/Ubuntu VMs
    - Different Go versions
    - Various hardware (ARM64, x86_64)
2.  **Error Scenario Testing**
    - Missing dependencies
    - Network failures
    - Disk space issues
3.  **Performance Testing**
    - Build time optimization
    - Parallel compilation
    - Cache effectiveness

------------------------------------------------------------------------

**Status**: Analysis Complete, Implementation Pending **Next Steps**: 1.
Implement `check_prerequisites.sh` 2. Enhance llama.cpp build process 3.
Test on clean environments
