---
title: "Pkgconfig Generation Pattern (DRY/KISS)"
updated: 2026-01-09
---

# Pkgconfig Generation Pattern (DRY/KISS)

# # Overview

This document describes Fluxibri's canonical pattern for generating
pkgconfig files for llama.cpp integration. The pattern solves the
problem of Docker builds failing when pkgconfig references libraries
that weren't built (e.g., Vulkan/OpenCL libraries on CPU-only builds).

**Key Principle**: **Never hardcode library references**. Use dynamic
detection to generate pkgconfig based on which libraries actually exist.

# # Problem Statement

# ## Before: Hardcoded Pkgconfig (Broken)

Multiple Dockerfiles had hardcoded pkgconfig generation:

``` dockerfile
# infra/docker/worker-base.dockerfile (OLD - DO NOT USE)
RUN mkdir -p /usr/local/lib/pkgconfig && \
    printf '%s\n' \
        'Libs: -L${libdir} -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -lggml-vulkan -lggml-opencl -Wl,--end-group -lcurl -lgomp -lstdc++ -lvulkan -lOpenCL -lm -lpthread -ldl' \
        > /usr/local/lib/pkgconfig/llama.pc

ENV CGO_LDFLAGS="-L/src/build -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -lggml-vulkan -lggml-opencl -Wl,--end-group ..."
```

**Problems with this approach**:

1.  **Brittle**: Breaks on CPU-only builds (llama.cpp built with
    `-DGGML_VULKAN=OFF -DGGML_OPENCL=OFF`)

        /usr/bin/ld: cannot find -lggml-vulkan: No such file or directory
        /usr/bin/ld: cannot find -lggml-opencl: No such file or directory

2.  **Violates DRY**: Pkgconfig logic duplicated across 2+ Dockerfiles
    (worker-base.dockerfile, worker_big/Dockerfile)

3.  **Unmaintainable**: Adding new libraries requires updating multiple
    files

4.  **No validation**: No way to verify libraries in pkgconfig actually
    exist

# ## After: Dynamic Pkgconfig (Correct)

Single script (`scripts/generate_llama_pkgconfig.sh`) generates
pkgconfig based on file existence:

``` dockerfile
# infra/docker/worker-base.dockerfile (NEW - CORRECT)
COPY scripts/generate_llama_pkgconfig.sh /tmp/
RUN LLAMA_LIBDIR=/src/build \
    LLAMA_PKGCONFIG_OUTPUT=/usr/local/lib/pkgconfig/llama.pc \
    bash /tmp/generate_llama_pkgconfig.sh

ENV PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
```

**Benefits**: - ✅ CPU-only builds work (only includes libraries that
exist) - ✅ GPU builds work automatically (includes Vulkan/OpenCL when
present) - ✅ DRY: Library detection in ONE place - ✅ Maintainable: New
libraries = edit one script - ✅ Self-validating: Script checks
pkgconfig syntax

# # Implementation

# ## Script: `scripts/generate_llama_pkgconfig.sh`

``` bash
# !/usr/bin/env bash
set -euo pipefail

# Configuration via environment variables
PREFIX="${LLAMA_PREFIX:-/src}"
LIBDIR="${LLAMA_LIBDIR:-${PREFIX}/build}"
INCLUDEDIR="${LLAMA_INCLUDEDIR:-${PREFIX}/third_party/llama.cpp}"
OUTPUT="${LLAMA_PKGCONFIG_OUTPUT:-/usr/local/lib/pkgconfig/llama.pc}"

# Detect version from upstream llama.pc if available
VERSION="1.0"
if [ -n "${LLAMA_UPSTREAM_PC:-}" ] && [ -f "$LLAMA_UPSTREAM_PC" ]; then
    VERSION=$(grep '^Version:' "$LLAMA_UPSTREAM_PC" | head -n1 | cut -d' ' -f2- || echo "1.0")
fi

# Build Libs line dynamically based on which libraries exist
libs="-L\${libdir} -Wl,--start-group"

# Core libraries (always required)
for lib in llama ggml ggml-base ggml-cpu; do
    if [ -f "${LIBDIR}/lib${lib}.a" ]; then
        libs="$libs -l${lib}"
    else
        echo "ERROR: Required library lib${lib}.a not found in ${LIBDIR}" >&2
        exit 1
    fi
done

# Optional GPU libraries (only if built)
for lib in ggml-vulkan ggml-opencl; do
    if [ -f "${LIBDIR}/lib${lib}.a" ]; then
        libs="$libs -l${lib}"
        echo "INFO: Including GPU library lib${lib}.a" >&2
    else
        echo "INFO: Skipping GPU library lib${lib}.a (not built)" >&2
    fi
done

libs="$libs -Wl,--end-group"

# Add system libraries (always needed)
libs="$libs -lcurl -lgomp -lstdc++"

# Add GPU runtime libraries only if GPU libraries were built
if [ -f "${LIBDIR}/libggml-vulkan.a" ]; then
    libs="$libs -lvulkan"
fi
if [ -f "${LIBDIR}/libggml-opencl.a" ]; then
    libs="$libs -lOpenCL"
fi

# Standard system libraries
libs="$libs -lm -lpthread -ldl"

# Create output directory
mkdir -p "$(dirname "$OUTPUT")"

# Generate pkgconfig file
cat > "$OUTPUT" <<EOF
prefix=${PREFIX}
libdir=\${prefix}/build
includedir=\${prefix}/third_party/llama.cpp

Name: llama
Description: llama.cpp inference library
Version: ${VERSION}
Libs: ${libs}
Cflags: -I\${includedir} -I\${includedir}/common -I\${includedir}/ggml/include
EOF

echo "Generated pkgconfig: $OUTPUT" >&2
echo "Libraries: ${libs}" >&2

# Validate the generated pkgconfig
if command -v pkg-config >/dev/null 2>&1; then
    export PKG_CONFIG_PATH="$(dirname "$OUTPUT"):${PKG_CONFIG_PATH:-}"
    if pkg-config --exists llama; then
        echo "INFO: pkgconfig validation successful" >&2
        pkg-config --libs llama >&2
    else
        echo "WARNING: pkgconfig validation failed" >&2
    fi
fi
```

# ## Key Features

1.  **Environment Variables** (overridable for flexibility):
    - `LLAMA_PREFIX`: Base path (default: `/src`)
    - `LLAMA_LIBDIR`: Library directory (default: `${PREFIX}/build`)
    - `LLAMA_INCLUDEDIR`: Include directory (default:
        `${PREFIX}/third_party/llama.cpp`)
    - `LLAMA_PKGCONFIG_OUTPUT`: Output file path (default:
        `/usr/local/lib/pkgconfig/llama.pc`)
    - `LLAMA_UPSTREAM_PC`: Path to upstream llama.pc (optional, for
        version detection)
2.  **Error Handling**:
    - Exits with code 1 if required libraries missing
    - Clear error messages to stderr
    - Informational logging for included/skipped libraries
3.  **Self-Validation**:
    - Runs `pkg-config --exists llama` if available
    - Warns if validation fails
    - Prints final library list for debugging

# # Usage in Dockerfiles

# ## Pattern 1: Basic Usage (worker-base.dockerfile)

``` dockerfile
# Copy script into build stage
COPY scripts/generate_llama_pkgconfig.sh /tmp/

# Generate pkgconfig with custom paths
RUN --mount=type=bind,from=llama-build,src=/src/third_party/llama.cpp/build,target=/mnt/llama,ro \
    set -eux; \
    pc=$(find /mnt/llama -maxdepth 4 -path '*/install/lib/pkgconfig/llama.pc' -print -quit || true); \
    LLAMA_UPSTREAM_PC="${pc}" \
    LLAMA_PREFIX=/src \
    LLAMA_LIBDIR=/src/build \
    LLAMA_INCLUDEDIR=/src/third_party/llama.cpp \
    LLAMA_PKGCONFIG_OUTPUT=/usr/local/lib/pkgconfig/llama.pc \
    bash /tmp/generate_llama_pkgconfig.sh

# Set PKG_CONFIG_PATH (CGO_LDFLAGS automatic via pkgconfig)
ENV CGO_ENABLED=1 \
    PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
```

# ## Pattern 2: Minimal Usage (worker_big/Dockerfile)

``` dockerfile
# Copy script and generate pkgconfig
COPY scripts/generate_llama_pkgconfig.sh /tmp/
RUN LLAMA_PREFIX=/src \
    LLAMA_LIBDIR=/src/build \
    LLAMA_INCLUDEDIR=/src/third_party/llama.cpp \
    LLAMA_PKGCONFIG_OUTPUT=/usr/lib/pkgconfig/llama.pc \
    bash /tmp/generate_llama_pkgconfig.sh

# Set environment (CGO_CFLAGS may be needed, CGO_LDFLAGS automatic)
ENV CGO_ENABLED=1 \
    CGO_CFLAGS="-I/src/third_party/llama.cpp -I/src/third_party/llama.cpp/common ..." \
    PKG_CONFIG_PATH=/usr/lib/pkgconfig
```

# ## What to Remove

When migrating from hardcoded pkgconfig, **remove**:

1.  ❌ Manual pkgconfig generation:

    ``` dockerfile
# DELETE THIS
    RUN mkdir -p /usr/local/lib/pkgconfig && \
        printf '%s\n' 'Libs: -L${libdir} ... -lggml-vulkan -lggml-opencl ...' \
        > /usr/local/lib/pkgconfig/llama.pc
    ```

2.  ❌ Hardcoded `CGO_LDFLAGS`:

    ``` dockerfile
# DELETE THIS
    ENV CGO_LDFLAGS="-L/src/build -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -lggml-vulkan -lggml-opencl -Wl,--end-group ..."
    ```

3.  ❌ Profile scripts for CGO environment:

    ``` dockerfile
# DELETE THIS
    RUN echo 'export CGO_LDFLAGS="$CGO_LDFLAGS"' > /etc/profile.d/cgo.sh
    ```

# ## What to Keep

**Keep `PKG_CONFIG_PATH`** - this tells Go where to find the generated
pkgconfig:

``` dockerfile
# KEEP THIS
ENV PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
```

**Keep `CGO_CFLAGS`** if needed for include paths not covered by
pkgconfig:

``` dockerfile
# KEEP THIS (if needed)
ENV CGO_CFLAGS="-I/src/internal/llama/hooks"
```

# # Build Output

# ## CPU-only Build (Expected)

When llama.cpp is built with `-DGGML_VULKAN=OFF -DGGML_OPENCL=OFF`:

# 47 [worker-base gobuild 3/12] RUN LLAMA_LIBDIR=/src/build ...
# 47 0.123 INFO: Skipping GPU library libggml-vulkan.a (not built)
# 47 0.124 INFO: Skipping GPU library libggml-opencl.a (not built)
# 47 0.125 Generated pkgconfig: /usr/local/lib/pkgconfig/llama.pc
# 47 0.126 Libraries: -L${libdir} -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -Wl,--end-group -lcurl -lgomp -lstdc++ -lm -lpthread -ldl
# 47 0.127 INFO: pkgconfig validation successful
# 47 0.128 -L/src/build -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -Wl,--end-group -lcurl -lgomp -lstdc++ -lm -lpthread -ldl

# ## GPU-enabled Build (Expected)

When llama.cpp is built with `-DGGML_VULKAN=ON -DGGML_OPENCL=ON`:

# 47 [worker-base gobuild 3/12] RUN LLAMA_LIBDIR=/src/build ...
# 47 0.123 INFO: Including GPU library libggml-vulkan.a
# 47 0.124 INFO: Including GPU library libggml-opencl.a
# 47 0.125 Generated pkgconfig: /usr/local/lib/pkgconfig/llama.pc
# 47 0.126 Libraries: -L${libdir} -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -lggml-vulkan -lggml-opencl -Wl,--end-group -lcurl -lgomp -lstdc++ -lvulkan -lOpenCL -lm -lpthread -ldl
# 47 0.127 INFO: pkgconfig validation successful

# # Testing and Validation

# ## Test 1: Verify Generated Pkgconfig

``` bash
# After building worker image
docker run --rm localhost:5000/fluxibri-worker-base:latest \
    cat /usr/local/lib/pkgconfig/llama.pc

# Expected output (CPU-only):
# prefix=/src
# libdir=${prefix}/build
# includedir=${prefix}/third_party/llama.cpp
# 
# Name: llama
# Description: llama.cpp inference library
# Version: 1.0
# Libs: -L${libdir} -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -Wl,--end-group -lcurl -lgomp -lstdc++ -lm -lpthread -ldl
# Cflags: -I${includedir} -I${includedir}/common -I${includedir}/ggml/include
```

# ## Test 2: Verify Libraries Referenced Match Files Present

``` bash
# Check that all libraries in pkgconfig actually exist
docker run --rm localhost:5000/fluxibri-worker-base:latest sh -c '
  pkg-config --libs llama | grep -o -- "-l[^ ]*" | while read lib; do
# Skip system libraries
    case "$lib" in
      -lm|-lpthread|-ldl|-lcurl|-lgomp|-lstdc++|-lvulkan|-lOpenCL) continue ;;
    esac

    libname=$(echo $lib | sed "s/-l/lib/").a
    if ! find /src/build -name "$libname" | grep -q .; then
      echo "ERROR: $lib referenced in pkgconfig but $libname not found in /src/build"
      exit 1
    fi
  done
  echo "✅ All referenced libraries exist"
'
```

# ## Test 3: Verify Go Build Succeeds

``` bash
# Full rebuild should succeed without linker errors
./scripts/quickstart.sh --force-build --prebuild-all

# Should NOT see:
# /usr/bin/ld: cannot find -lggml-vulkan: No such file or directory
# /usr/bin/ld: cannot find -lggml-opencl: No such file or directory

# Should complete with:
# Successfully built worker images
```

# ## Test 4: Runtime Verification

``` bash
# Start stack and check worker logs
./fluxibri up
docker logs compose-worker_micro-1 | grep -E "backend|Vulkan|CPU"

# CPU-only should show:
# [LLAMA_BACKEND] Registering CPU backend...

# GPU-enabled should show:
# [LLAMA_BACKEND] Registering Vulkan backend...
# [LLAMA_BACKEND] Registering OpenCL backend...
```

# # Troubleshooting

# ## Error: "cannot find -lggml-vulkan"

**Cause**: Pkgconfig references Vulkan library but it wasn't built.

**Solution**: Ensure you're using the centralized script (not hardcoded
pkgconfig). If using script and still seeing error:

``` bash
# Check which libraries were built
docker run --rm localhost:5000/fluxibri-llama-build:latest ls -la /src/build/

# Should see:
# libllama.a
# libggml.a
# libggml-base.a
# libggml-cpu.a
# (and possibly libggml-vulkan.a, libggml-opencl.a if GPU enabled)

# Verify script was called during build
docker history localhost:5000/fluxibri-worker-base:latest | grep generate_llama_pkgconfig
```

# ## Error: "Required library libllama.a not found"

**Cause**: Script couldn't find core llama.cpp libraries.

**Solution**: Check `LLAMA_LIBDIR` points to correct directory:

``` bash
# Verify LLAMA_LIBDIR in Dockerfile RUN command
grep -A5 "generate_llama_pkgconfig.sh" infra/docker/worker-base.dockerfile

# Should show:
# LLAMA_LIBDIR=/src/build

# Verify llama-build stage copied libraries
grep "COPY.*llama-build" infra/docker/worker-base.dockerfile

# Should show:
# COPY --from=llama-build /src/build/libllama*.a /src/build/
# COPY --from=llama-build /src/build/libggml*.a /src/build/
```

# ## Warning: "pkgconfig validation failed"

**Cause**: `pkg-config` tool not available during build (non-fatal).

**Impact**: Script generates pkgconfig but can't self-validate. Build
should still succeed.

**Solution** (optional): Install pkg-config in build stage:

``` dockerfile
RUN apt-get update && apt-get install -y pkg-config
```

# # Migration Checklist

When adding a new worker type or migrating existing Dockerfile:

-   [ ] Copy `scripts/generate_llama_pkgconfig.sh /tmp/` in build stage
-   [ ] Call script with appropriate `LLAMA_*` environment variables
-   [ ] Set `PKG_CONFIG_PATH` to include pkgconfig directory
-   [ ] Remove hardcoded pkgconfig generation (manual `printf` or
    heredoc)
-   [ ] Remove hardcoded `CGO_LDFLAGS` from ENV
-   [ ] Remove `/etc/profile.d/cgo.sh` wrapper scripts
-   [ ] Keep `CGO_CFLAGS` if needed for additional includes
-   [ ] Test CPU-only build succeeds
-   [ ] Test GPU build succeeds (if applicable)
-   [ ] Verify worker logs show correct backend (CPU vs GPU)

# # Related Documentation

-   **CHANGELOG**: `CHANGELOG_pkgconfig_dry_kiss.md` - Complete
    changelog with problem statement, solution, testing
-   **AGENTS.md**: `AGENTS.md` section "Integration Specifics →
    Pkgconfig Generation" - Quick reference for AI agents
-   **Config Pattern**:
    `docs/2_how-to/guides/Config_Pattern_Comparison.md` - Related
    DRY/KISS patterns
-   **ARM64 Config**: `CHANGELOG_arm64_timeout_config.md` - Related
    CPU-only configuration fixes
-   **Build Guide**: `docs/2_how-to/guides/Build_Configuration.md` -
    Related build system patterns

# # References

-   **DRY Principle**:
    https://en.wikipedia.org/wiki/Don%27t_repeat_yourself
-   **KISS Principle**: https://en.wikipedia.org/wiki/KISS_principle
-   **pkg-config Guide**:
    https://people.freedesktop.org/\~dbn/pkg-config-guide.html
-   **CGO and pkg-config**:
    https://pkg.go.dev/cmd/cgo#hdr-Using_cgo_with_the_go_command
-   **Commit**: d2326641b (2025-10-17)

# # Summary

The pkgconfig generation pattern solves a critical build problem
(CPU-only linker failures) while improving code maintainability through
DRY and KISS principles. By centralizing library detection logic in a
single script, we ensure consistency across all worker images and make
the system robust to both CPU-only and GPU-enabled configurations.

**Key Takeaway**: Never hardcode library references. Always use dynamic
detection based on what actually exists.
