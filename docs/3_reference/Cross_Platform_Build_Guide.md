---
title: "Cross Platform Build Guide"
summary: "Cross Platform Build Guide documentation for Fluxibri."
updated: 2025-12-19
---

# Cross-Platform Build Guide

# # Overview

Fluxibri supports AMD64 (x86_64) and ARM64 (aarch64) architectures. This
guide documents the canonical approach to architecture detection and
explains common pitfalls.

# # Architecture Detection: The Right Way™

# ## Use `flux_detect_arch()` Function

**Always** use the centralized `flux_detect_arch()` function from
`scripts/lib/common.sh`:

``` bash
# ✅ CORRECT - Canonical detection
arch="$(flux_detect_arch)"
libdir="third_party/llama.cpp/build/$arch"

# ❌ WRONG - Inconsistent across platforms
arch="$(go env GOARCH)"           # Works only when Go is installed
arch="$(uname -m)"                # Returns aarch64 instead of arm64
```

# ## Why This Matters

Different tools report different architecture names:

  Tool              AMD64 Value   ARM64 Value   ARM32 Value
  ----------------- ------------- ------------- -------------
  `go env GOARCH`   `amd64`       `arm64`       `arm`
  `uname -m`        `x86_64`      `aarch64`     `armv7l`
  Docker            `amd64`       `arm64`       `arm/v7`

**Fluxibri uses Go's `GOARCH` values** for all paths (`build/arm64`,
`build/amd64`) because: 1. Go build tags match `GOARCH`
(`//go:build arm64`) 2. Consistent with Go's internal architecture
naming 3. Docker BuildKit uses same values (`linux/arm64`,
`linux/amd64`)

# ## Function Implementation

``` bash
flux_detect_arch() {
  local arch=""

# Prefer Go's GOARCH (matches build tags)
  if command -v go >/dev/null 2>&1; then
    arch="$(go env GOARCH 2>/dev/null || true)"
  fi

# Fallback to uname -m and normalize
  if [[ -z "$arch" ]]; then
    case "$(uname -m)" in
      x86_64|amd64)     arch="amd64" ;;
      aarch64|arm64)    arch="arm64" ;;
      armv7l|armhf)     arch="arm"   ;;
      *)                arch="$(uname -m)"
                        flux_log_warn "Unknown arch: $arch" ;;
    esac
  fi

  printf '%s' "$arch"
}
```

# # Common Pitfalls & Solutions

# ## 1. Symlink Checks Fail on ARM64

**Problem**: `[[ ! -f "libllama.a" ]]` fails when library is a symlink

**Why**: Older Bash versions and some filesystems don't follow symlinks
with `-f`

**Solution**: Use `-e` (checks existence, follows symlinks):

``` bash
# ✅ CORRECT - Works with symlinks
if [[ ! -e "$libdir/libllama.a" ]]; then
  flux_die "Library missing"
fi

# Better: Also validate symlink target
if [[ ! -e "$lib" ]] || ! readlink -f "$lib" >/dev/null 2>&1; then
  flux_die "Library missing or broken symlink"
fi
```

# ## 2. Using `local` Outside Functions

**Problem**: `local ncpu` in script body causes "can only be used in a
function" error

**Solution**: Use regular variables or wrap in function:

``` bash
# ❌ WRONG - Bash syntax error
if (( rebuild )); then
  local ncpu=$(nproc)  # ERROR: not in function
  go build -p="$ncpu" ./cmd/...
fi

# ✅ CORRECT - Regular variable
if (( rebuild )); then
  ncpu=$(nproc)
  go build -p="$ncpu" ./cmd/...
fi

# ✅ ALSO CORRECT - Wrap in function
build_cli() {
  local ncpu=$(nproc)
  go build -p="$ncpu" ./cmd/...
}
```

# ## 3. Git Submodule Corruption

**Problem**: Empty git objects cause
`fatal: cannot read existing object` errors

**Symptoms**:

    error: object file .git/modules/third_party/llama.cpp/objects/72/ee736... is empty
    fatal: fetch-pack: invalid index-pack output

**Solution**: Delete corrupt object and re-fetch:

``` bash
# Find corrupt object from error message (e.g., 72/ee736c447...)
rm -f .git/modules/third_party/llama.cpp/objects/72/ee736c447be4ededb51ab97904b4d33c90c261

# Repair submodule
git submodule update --init --recursive third_party/llama.cpp
```

# ## 4. Hardcoded Architecture Paths

**Problem**: Scripts check `/build/amd64` even on ARM64 systems

**Solution**: Always derive paths from `flux_detect_arch()`:

``` bash
# ❌ WRONG - Hardcoded
libdir="third_party/llama.cpp/build/amd64"

# ✅ CORRECT - Dynamic
arch="$(flux_detect_arch)"
libdir="third_party/llama.cpp/build/$arch"
```

# # Testing Cross-Platform Builds

# ## Quick Smoke Test

``` bash
# Test architecture detection
source scripts/lib/common.sh
flux_detect_arch  # Should print: arm64 or amd64

# Test quickstart on your platform
./scripts/quickstart.sh

# Verify library paths
arch="$(flux_detect_arch)"
ls -lh "third_party/llama.cpp/build/$arch"/lib*.a

# Test stack startup
./fluxibri up --preflight-only
```

# ## Cross-Compilation Test (Advanced)

Build for opposite architecture:

``` bash
# On AMD64, build for ARM64
scripts/setup_llama_cpp.sh --arch arm64
GOARCH=arm64 go build ./cmd/fluxibri

# On ARM64, build for AMD64
scripts/setup_llama_cpp.sh --arch amd64
GOARCH=amd64 go build ./cmd/fluxibri
```

# # Migration Checklist for New Scripts

When creating new scripts that need architecture detection:

-   [ ] Source `scripts/lib/common.sh` at top of script
-   [ ] Use `arch="$(flux_detect_arch)"` instead of `uname -m` or
    `go env GOARCH`
-   [ ] Test paths: `third_party/llama.cpp/build/$arch/libllama.a`
-   [ ] Use `-e` for symlink checks, not `-f`
-   [ ] Avoid `local` keyword in script body (only in functions)
-   [ ] Document architecture assumptions in script header

# # Platform-Specific Notes

# ## AMD64 (x86_64)

-   Most common platform, well-tested
-   Docker images available upstream
-   Full SIMD support (AVX2, AVX-512)

# ## ARM64 (aarch64)

-   ThinkPad T14s Gen 6, Raspberry Pi 5, Apple Silicon
-   Official llama.cpp Docker images **not available** for ARM64
-   Must build llama-server locally (see [LLM_Inference_Stack_Guide.md](LLM_Inference_Stack_Guide.md#arm64-build-notes) for build instructions)
-   SIMD support: NEON (4× speedup vs scalar)
-   LTO disabled by default due to upstream crashes

# ## ARM32 (armv7l)

-   Raspberry Pi 3/4 (32-bit OS)
-   Limited testing, may require additional flags
-   Slower than ARM64 due to 32-bit addressing

# # Debugging Architecture Issues

# ## Check Current Detection

``` bash
# What does the system report?
uname -m            # e.g., aarch64, x86_64

# What does Go report?
go env GOARCH       # e.g., arm64, amd64

# What does Fluxibri use?
source scripts/lib/common.sh
flux_detect_arch    # Canonical answer
```

# ## Verify Library Paths

``` bash
# Check where libraries actually are
find third_party/llama.cpp/build -name "libllama.a" -ls

# Check symlinks
arch="$(flux_detect_arch)"
for lib in libllama.a libggml*.a; do
  path="third_party/llama.cpp/build/$arch/$lib"
  if [[ -L "$path" ]]; then
    echo "$lib is symlink → $(readlink -f "$path")"
  else
    echo "$lib is regular file"
  fi
done
```

# ## Enable Verbose Output

``` bash
# Quickstart with full logging
VERBOSE=1 ./scripts/quickstart.sh

# Check prereqs with architecture override
./scripts/checks/check_prereqs.sh --arch arm64 --verbose
```

# # References

-   Main implementation: `scripts/lib/common.sh` (`flux_detect_arch()`)
-   Used by: `tui_preflight.sh`, `check_prereqs.sh`, `test_quick.sh`,
    `setup_llama_cpp.sh`
-   Related docs: [LLM_Inference_Stack_Guide.md](LLM_Inference_Stack_Guide.md), `Troubleshooting.md`
-   Changelog: "Robust Cross-Platform Architecture Detection"
    (2025-10-04)

# # Future Work

-   Add RISC-V detection (`riscv64` → `riscv64`)
-   Add PowerPC detection (`ppc64le` → `ppc64le`)
-   Investigate Windows cross-compilation (GOOS=windows GOARCH=amd64)
-   Add CI matrix testing both AMD64 and ARM64 builds

------------------------------------------------------------------------

**Takeaway**: Always use `flux_detect_arch()` for architecture
detection. Never hardcode architecture names or mix `uname -m` with Go
build paths. When in doubt, check what `flux_detect_arch()` returns on
your system.
