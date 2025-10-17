#!/usr/bin/env bash
# =============================================================================
# scripts/setup_llama_cpp.sh
#
# Downloads (or reuses local sources) and builds the llama.cpp library for
# Fluxibri – optionally with GPU support via BUILD_TYPE=cublas|hipblas.
#
# 06-2025-Fixes
#   • Robust paths & copy instead of move
#   • Multi-arch build folders ($LLAMA_DIR/build/<arch>)
#   • Reliable CGO_LDFLAGS export
#   • Direct passing of build flags via -D options
# 11-2026-Docs
#   • Document pkg-config workflow for manual CMake installs
#   • See docs/technical/guides/LlamaCPP_Setup.md for details
# =============================================================================
set -euo pipefail
GO_BIN=${GO_BINARY:-go}
PKGCONFIG_BIN=${PKG_CONFIG_BIN:-pkg-config}
shopt -s inherit_errexit 2>/dev/null || true
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
# shellcheck disable=SC1091
source "$script_dir/../quickstart/common.sh"
flux_silence_mise

# ── Projekt-Root & Konstanten ────────────────────────────────────────────────
ROOT="$(flux_repo_root)"
LLAMA_DIR="$ROOT/third_party/llama.cpp"
# Use submodule HEAD as default (respects git submodule commit)
# Set LLAMA_CPP_REV env var to override (e.g., LLAMA_CPP_REV=b6743)
DEFAULT_LLAMA_REV="HEAD"
# build output directory (default under llama.cpp)
BUILD_ROOT="${LLAMA_OUT_DIR:-$LLAMA_DIR/build}"

# Get MAKE_JOBS from config via Go (respects env vars, .env, config.toml hierarchy)
get_make_jobs() {
  local jobs
  jobs=$("$GO_BIN" run -tags '' ./cmd/config_helper make_jobs 2>/dev/null || echo "")
  if [[ -n "$jobs" && "$jobs" =~ ^[0-9]+$ && "$jobs" -gt 0 ]]; then
    echo "$jobs"
  else
    # Fallback to auto-detection
    command -v nproc >/dev/null && nproc || sysctl -n hw.ncpu
  fi
}

MAKE_JOBS=${MAKE_JOBS:-$(get_make_jobs)}
# Handle 0 as auto-detect (convert to actual core count)
if [[ "$MAKE_JOBS" == "0" || -z "$MAKE_JOBS" ]]; then
  MAKE_JOBS=$(command -v nproc >/dev/null && nproc || sysctl -n hw.ncpu 2>/dev/null || echo "4")
fi
DRY=0 VERBOSE=0 EXPORT_ONLY=0 FORCE=0 SHARED=0
LTO=1
LTO_OVERRIDE_FLAG="${LLAMA_LTO_PLUGIN_FLAGS:-}"
SELECTED_LTO_FLAG=""
OPENMP=${LLAMA_OPENMP:-1}
UPDATE_REMOTE=0
ARCHES=() LOCAL_SRC="" TARGET="" INSTALL_PREFIX=""

# Prefer ccache when available to speed up rebuilds
USE_CCACHE=0
if command -v ccache >/dev/null; then
  USE_CCACHE=1
fi

select_lto_flag() {
  local cc="$1" jobs="$2" march="$3" omp_flag="$4"
  local tmp_c tmp_o tmp_bin
  tmp_c=$(mktemp --suffix=.c)
  tmp_o=$(mktemp --suffix=.o)
  tmp_bin=$(mktemp)
  cat <<'EOF' >"$tmp_c"
int main(void) { return 0; }
EOF
  local -a candidates=()
  if [[ "$jobs" =~ ^[0-9]+$ && "$jobs" -gt 1 ]]; then
    candidates+=("-flto=${jobs}")
  fi
  candidates+=("-flto=auto" "-flto")
  local candidate
  local -a extra_flags=()
  [[ -n "$march" ]] && extra_flags+=("$march")
  [[ -n "$omp_flag" ]] && extra_flags+=("$omp_flag")
  for candidate in "${candidates[@]}"; do
    if "$cc" "$candidate" -fPIE "${extra_flags[@]}" -c "$tmp_c" -o "$tmp_o" >/dev/null 2>&1 \
       && "$cc" "$candidate" -fPIE "${extra_flags[@]}" "$tmp_o" -o "$tmp_bin" >/dev/null 2>&1; then
      rm -f "$tmp_c" "$tmp_o" "$tmp_bin"
      printf '%s' "$candidate"
      return 0
    fi
  done
  rm -f "$tmp_c" "$tmp_o" "$tmp_bin"
  return 1
}

# ── Optional Model Check ─────────────────────────────────────────────────────
# Skip verifying the large model when BIG_MODEL_PATH is unset (commented out in
# .env). The build itself only needs the sources.
if [[ -n ${BIG_MODEL_PATH:-} ]] && [[ ! -f $BIG_MODEL_PATH ]]; then
  echo "⚠️  BIG_MODEL_PATH '$BIG_MODEL_PATH' not found; continuing" >&2
fi

# ── Help ─────────────────────────────────────────────────────────────────────
usage() {
  cat <<EOF
Usage: $(basename "$0") [OPTIONS] [TARGET]

  --arch <list>     Comma-separated target architectures (amd64,arm64)
  --local-src <p>   Use a local llama.cpp directory
  --export          Only print CGO environment variables
  --verbose         Verbose output (set -x)
  --dry-run         Show commands without executing
  --force           Rebuild libllama.a even if present
  --shared          Build shared libraries (.so) in addition to static
  --out-dir <p>    Directory for build artifacts
  --install-prefix <p>
                   Directory to install headers and libraries
  --latest         Pull latest llama.cpp sources
  --lto            Enable LTO and quantization optimisations
  --no-lto         Disable LTO
  -h|--help         Show this help

TARGET may be "libllama.arm64" to build only the ARM archive.

Example:
  scripts/setup_llama_cpp.sh libllama.arm64
EOF
}

# ── Argumente ────────────────────────────────────────────────────────────────
while [[ $# -gt 0 ]]; do
  case $1 in
    --arch)        IFS=, read -r -a ARCHES <<< "${2:-}"; shift ;;
    --local-src)   LOCAL_SRC=${2:-}; shift ;;
    --export)      EXPORT_ONLY=1 ;;
    --verbose)     VERBOSE=1 ;;
    --dry-run)     DRY=1 ;;
    --force)       FORCE=1 ;;
    --shared)      SHARED=1 ;;
    --out-dir)     BUILD_ROOT=${2:-}; shift ;;
    --install-prefix)
      INSTALL_PREFIX=${2:-}; shift ;;
    --latest)      UPDATE_REMOTE=1 ;;
    --lto)         LTO=1 ;;
    --no-lto)      LTO=0 ;;
    libllama.arm64)
      TARGET=$1
      ARCHES=(arm64)
      ;;
    libllama.amd64)
      TARGET=$1
      ARCHES=(amd64)
      ;;
    -h|--help)
      usage; exit 0 ;;
    *)
      echo "✗ Unknown option: $1"; usage; exit 1 ;;
  esac
  shift
done
(( VERBOSE )) && set -x

# environment variable override
if [[ ${LLAMA_LTO:-1} == 0 ]]; then
  LTO=0
fi
if [[ ${LLAMA_OPENMP:-1} == 0 ]]; then
  OPENMP=0
fi
if [[ -n ${LLAMA_OUT_DIR:-} ]]; then
  BUILD_ROOT=$LLAMA_OUT_DIR
fi
if [[ -n ${LLAMA_INSTALL_PREFIX:-} ]]; then
  INSTALL_PREFIX=$LLAMA_INSTALL_PREFIX
fi
if [[ ${LLAMA_LATEST:-0} == 1 ]]; then
  UPDATE_REMOTE=1
fi

# ── Default-Arch ─────────────────────────────────────────────────────────────
if [[ ${#ARCHES[@]} -eq 0 ]]; then
  case "$(uname -m)" in
    x86_64)  ARCHES=(amd64) ;;
    aarch64|arm64) ARCHES=(arm64) ;;
    *)       ARCHES=(amd64) ;;
  esac
fi

# ── Arch-Alias-Handling ──────────────────────────────────────────────────────
for i in "${!ARCHES[@]}"; do
  case "${ARCHES[$i]}" in
    x86_64)              ARCHES[$i]=amd64 ;;
    aarch64|arm64)       ARCHES[$i]=arm64 ;;
  esac
done

# verify required cross compilers upfront so the build fails early
check_cross_compilers() {
  for arch in "${ARCHES[@]}"; do
    case $arch in
      amd64)
        if [[ $(uname -m) != x86_64 ]] && ! command -v x86_64-linux-gnu-gcc >/dev/null; then
          echo "✗ x86_64-linux-gnu-gcc required for amd64 builds" >&2
          exit 1
        fi
        ;;
      arm64)
        if [[ $(uname -m) != aarch64 && $(uname -m) != arm64 ]] && ! command -v aarch64-linux-gnu-gcc >/dev/null; then
          echo "✗ aarch64-linux-gnu-gcc required for arm64 builds" >&2
          exit 1
        fi
        ;;
    esac
  done
}

check_cross_compilers
(( DRY )) || qs_go_build_smart -o check_llama_env ./cmd/check_llama_env

copy_if_different() {
  local src="$1" dest="$2"
  if [[ -z $src || -z $dest ]]; then
    return 1
  fi
  if [[ "$src" == "$dest" ]]; then
    return 0
  fi
  if [[ -e "$dest" && -e "$src" && "$src" -ef "$dest" ]]; then
    return 0
  fi
  mkdir -p "$(dirname "$dest")"
  cp "$src" "$dest"
}

# ── Export-Only-Pfad ─────────────────────────────────────────────────────────
if (( EXPORT_ONLY )); then
  INC="$LLAMA_DIR"
  echo "export CGO_CFLAGS=\"-I${INC} -I${INC}/common -I${INC}/ggml/include\""
  echo "export CGO_CXXFLAGS=\"\$CGO_CFLAGS\""
  # CGO_LDFLAGS muss arch-spezifisch gesetzt werden → im Build-Script
  exit 0
fi

# ── Vorbedingungen ───────────────────────────────────────────────────────────
for cmd in cmake g++ make git "$PKGCONFIG_BIN"; do
  if ! command -v "$cmd" >/dev/null; then
    echo "✗ '$cmd' missing – run ./fluxibri install --yes" >&2
    exit 1
  fi
done
if ! "$PKGCONFIG_BIN" --exists libcurl; then

  echo "✗ libcurl development files missing – run ./fluxibri install --yes" >&2

  exit 1
fi

# ── Quellen bereitstellen ────────────────────────────────────────────────────
if [[ -n $LOCAL_SRC ]]; then
  echo "▶ Using local sources: $LOCAL_SRC"
  (( DRY )) || { rm -rf "$LLAMA_DIR"; cp -a "$LOCAL_SRC" "$LLAMA_DIR"; }
elif [[ ! -e "$LLAMA_DIR/.git" ]]; then
  echo "▶ fetching llama.cpp submodule" >&2
  (( DRY )) || git submodule update --init --recursive third_party/llama.cpp
  if [[ ! -e "$LLAMA_DIR/.git" ]]; then
    echo "✗ llama.cpp sources missing" >&2
    exit 1
  fi
fi

# Update existing sources when requested
if (( UPDATE_REMOTE )); then
  echo "▶ updating llama.cpp to latest" >&2
  (( DRY )) || git submodule update --remote --recursive third_party/llama.cpp
fi

TARGET_LLAMA_REV="${LLAMA_CPP_REV:-$DEFAULT_LLAMA_REV}"
if [[ $TARGET_LLAMA_REV != "latest" && $TARGET_LLAMA_REV != "master" && $TARGET_LLAMA_REV != "HEAD" ]]; then
  echo "▶ pinning llama.cpp to $TARGET_LLAMA_REV" >&2
  if (( ! DRY )); then
    (cd "$LLAMA_DIR" && git fetch --tags origin && git checkout "$TARGET_LLAMA_REV")
  fi
elif [[ $TARGET_LLAMA_REV == "HEAD" ]]; then
  echo "▶ using llama.cpp at submodule commit (HEAD)" >&2
fi

# ensure common.h exists for the bindings
common_h="$LLAMA_DIR/llama.cpp/common/common.h"

# overwrite binding.cpp with vendored version
# no binding sources needed

# ── ragnarok submodule (if needed) ───────────────────────────────────────────

# ── Build-Funktion ───────────────────────────────────────────────────────────
build_arch() {
  local arch=$1
  local shared_flag=OFF
  [[ $SHARED -eq 1 ]] && shared_flag=ON
  local enableLTO=$LTO
  local CC CXX MARCH
  local -a CMAKE_FLAGS=(
    -DLLAMA_BUILD_EXAMPLES=OFF
    -DLLAMA_BUILD_TESTS=OFF
    -DLLAMA_BUILD_TOOLS=OFF
    -DLLAMA_BUILD_SERVER=ON
    -DLLAMA_BUILD_COMMON=ON
    -DLLAMA_CURL=ON
    -DBUILD_SHARED_LIBS=${shared_flag}
    -DCMAKE_POSITION_INDEPENDENT_CODE=ON
  )
  if (( OPENMP )); then
    CMAKE_FLAGS+=(-DGGML_OPENMP=ON)
  else
    CMAKE_FLAGS+=(-DGGML_OPENMP=OFF)
  fi
  if (( USE_CCACHE )); then
    CMAKE_FLAGS+=(
      -DCMAKE_C_COMPILER_LAUNCHER=ccache
      -DCMAKE_CXX_COMPILER_LAUNCHER=ccache
    )
  fi
  # Always compile with k-quants so the Go bindings link successfully
  CMAKE_FLAGS+=(-DGGML_K_QUANTS=ON)
  case $arch in
    amd64)
      if [[ $(uname -m) != x86_64 ]]; then
        CC=$(command -v x86_64-linux-gnu-gcc || true)
        CXX=$(command -v x86_64-linux-gnu-g++ || true)
        if [[ -z $CC || -z $CXX ]]; then
          echo "✗ x86_64 cross compiler not found (install gcc-x86-64-linux-gnu)" >&2
          exit 1
        fi
        MARCH="-march=x86-64"
        CMAKE_FLAGS+=(
          -DCMAKE_SYSTEM_NAME=Linux
          -DCMAKE_SYSTEM_PROCESSOR=x86_64
          -DGGML_NATIVE=OFF
        )
      else
        # Prefer the multiarch driver to match Go's CGO default on Debian/Ubuntu
        CC=$(command -v x86_64-linux-gnu-gcc || echo cc)
        CXX=$(command -v x86_64-linux-gnu-g++ || echo g++)
        MARCH="-march=native"
      fi
      ;;
    arm64)
      CC=$(command -v aarch64-linux-gnu-gcc || true)
      CXX=$(command -v aarch64-linux-gnu-g++ || true)
      if [[ -z $CC || -z $CXX ]]; then
        echo "✗ aarch64 cross compiler not found (install gcc-aarch64-linux-gnu)" >&2
        exit 1
      fi
      local arm_baseline="${LLAMA_ARM_BASELINE:-armv8-a}"
      MARCH="-march=${arm_baseline}"
      if (( enableLTO )); then
        echo "ℹ️  Disabling LTO for arm64 builds to avoid llama batch free crashes"
        enableLTO=0
      fi
      CMAKE_FLAGS+=(
        -DCMAKE_SYSTEM_NAME=Linux
        -DCMAKE_SYSTEM_PROCESSOR=aarch64
        -DGGML_NATIVE=OFF
        -DGGML_F16C=OFF
        -DGGML_FMA=OFF
        -DGGML_AVX=OFF
        -DGGML_AVX2=OFF
        -DGGML_CPU_ARM_ARCH=${arm_baseline}
      )
      ;;
    *)
      echo "✗ Unsupported arch $arch"
      exit 1
      ;;
  esac

  local omp_flag=""
  if (( OPENMP )); then
    omp_flag="-fopenmp"
  fi

  if (( enableLTO )); then
    if [[ -n $LTO_OVERRIDE_FLAG ]]; then
      SELECTED_LTO_FLAG="$(echo "$LTO_OVERRIDE_FLAG" | xargs)"
      echo "ℹ️  Using custom LTO flag '${SELECTED_LTO_FLAG}'"
    else
      if command -v "$CC" >/dev/null; then
        if SELECTED_LTO_FLAG=$(select_lto_flag "$CC" "$MAKE_JOBS" "$MARCH" "$omp_flag"); then
          if [[ $SELECTED_LTO_FLAG == "-flto" ]]; then
            echo "ℹ️  Enabling LTO (compiler picked serial -flto)"
          else
            echo "ℹ️  Enabling LTO via '${SELECTED_LTO_FLAG}'"
          fi
        else
          echo "⚠️  Compiler rejected multi-threaded LTO flags – disabling LTO to avoid slow serial builds" >&2
          enableLTO=0
          SELECTED_LTO_FLAG=""
        fi
      else
        echo "⚠️  Compiler '$CC' not found – disabling LTO" >&2
        enableLTO=0
      fi
    fi
  fi

  # ── Vulkan GPU support ──────────────────────────────────────────────────────
  # ENV override: LLAMA_VULKAN=0 forces Vulkan OFF even if detected
  # ENV override: LLAMA_VULKAN=1 forces Vulkan ON (requires Vulkan SDK/drivers)
  local vulkan_available=0
  if [[ "${LLAMA_VULKAN:-}" == "0" ]]; then
    echo "ℹ️  Vulkan DISABLED by LLAMA_VULKAN=0 override" >&2
    vulkan_available=0
  elif [[ "${LLAMA_VULKAN:-}" == "1" ]]; then
    echo "▶ Vulkan ENABLED by LLAMA_VULKAN=1 override (skipping detection)" >&2
    vulkan_available=1
  elif command -v vulkaninfo >/dev/null 2>&1; then
    echo "▶ Vulkan detected (vulkaninfo found)" >&2
    vulkan_available=1
  elif [[ -f /usr/lib/aarch64-linux-gnu/libvulkan.so.1 ]] || [[ -f /usr/lib/x86_64-linux-gnu/libvulkan.so.1 ]]; then
    echo "▶ Vulkan library detected" >&2
    vulkan_available=1
  fi

  if (( vulkan_available )); then
    echo "▶ Enabling Vulkan GPU acceleration" >&2
    CMAKE_FLAGS+=(
      -DGGML_VULKAN=ON
      -DGGML_VULKAN_CHECK_RESULTS=OFF  # Disable validation for performance
    )
  else
    CMAKE_FLAGS+=( -DGGML_VULKAN=OFF )
  fi

  # ── OpenCL GPU support (Adreno optimizations) ───────────────────────────────
  # ENV override: LLAMA_OPENCL=0 forces OpenCL OFF even if detected
  # ENV override: LLAMA_OPENCL=1 forces OpenCL ON (requires OpenCL SDK/drivers)
  # Note: OpenCL is primarily for ARM/Adreno GPUs. On x86_64, Vulkan is preferred for Intel/AMD GPUs.
  # Disable OpenCL on x86_64 due to upstream llama.cpp kernel issues (missing mul_mv_id_q8_0_f32.cl)
  local opencl_available=0
  if [[ "${LLAMA_OPENCL:-}" == "0" ]]; then
    echo "ℹ️  OpenCL DISABLED by LLAMA_OPENCL=0 override" >&2
    opencl_available=0
  elif [[ "${LLAMA_OPENCL:-}" == "1" ]]; then
    echo "▶ OpenCL ENABLED by LLAMA_OPENCL=1 override (skipping detection)" >&2
    opencl_available=1
  elif [[ "$arch" == "arm64" ]]; then
    if [[ -f /usr/lib/aarch64-linux-gnu/libOpenCL.so.1 ]]; then
      echo "▶ OpenCL library detected (ARM64)" >&2
      opencl_available=1
    elif [[ -d /usr/include/CL ]]; then
      echo "▶ OpenCL headers detected (ARM64)" >&2
      opencl_available=1
    elif command -v clinfo >/dev/null 2>&1; then
      echo "▶ OpenCL detected (clinfo found on ARM64)" >&2
      opencl_available=1
    fi
  else
    echo "ℹ️  OpenCL disabled on x86_64 (Vulkan is preferred for Intel/AMD GPUs)" >&2
  fi

  if (( opencl_available )); then
    echo "▶ Enabling OpenCL GPU acceleration (Adreno-optimized kernels)" >&2
    CMAKE_FLAGS+=(
      -DGGML_OPENCL=ON
      -DGGML_OPENCL_USE_ADRENO_KERNELS=ON  # Enable Adreno-specific optimizations (PR #15732, #14809, #14841)
      -DGGML_OPENCL_PROFILING=OFF          # Disable profiling overhead in production
      -DGGML_OPENCL_EMBED_KERNELS=ON       # Embed OpenCL kernels for faster startup
    )
  else
    CMAKE_FLAGS+=( -DGGML_OPENCL=OFF )
  fi

  if (( enableLTO )); then
    CMAKE_FLAGS+=(
      -DGGML_LTO=ON
      -DGGML_CUDA_FA_ALL_QUANTS=ON
    )
  else
    CMAKE_FLAGS+=( -DGGML_LTO=OFF )
  fi

  if (( enableLTO )) && [[ -n $SELECTED_LTO_FLAG ]]; then
    export LLAMA_LTO_PLUGIN_FLAGS="$SELECTED_LTO_FLAG"
  else
    unset LLAMA_LTO_PLUGIN_FLAGS
  fi

  local flags_hash
  flags_hash=$(printf '%s\n' "${CMAKE_FLAGS[@]}" | sha256sum | awk '{print $1}')
  
  echo "▶ Building libllama.a"
  local build_dir="$BUILD_ROOT/$arch"
  local stamp="$build_dir/.stamp"
  local cache_file="$build_dir/CMakeCache.txt"
  mkdir -p "$build_dir"
  local rev="unknown"
  if git -C "$LLAMA_DIR" rev-parse HEAD &>/dev/null; then
    rev=$(git -C "$LLAMA_DIR" rev-parse HEAD)
  fi
  local cache_hash=""
  [[ -f "$cache_file" ]] && cache_hash=$(sha256sum "$cache_file" | awk '{print $1}')
  if (( FORCE == 0 )) && [[ -f "$stamp" ]]; then
    read -r old_rev old_flags old_cache < "$stamp"
    if [[ "$old_rev" == "$rev" && "$old_flags" == "$flags_hash" && "$old_cache" == "$cache_hash" ]]; then
      if [[ -f "$build_dir/libllama.a" ]]; then
        echo "▶ libllama.a already up to date – skipping build (use --force to rebuild)"
        return
      else
        echo "✗ build stamp found but '$build_dir/libllama.a' missing" >&2
        echo "  Re-run this script with --force to rebuild" >&2
        return 1
      fi
    fi
  fi
  (( DRY )) && return

  pushd "$LLAMA_DIR" >/dev/null
    if (( FORCE )); then
      rm -rf "build/$arch"
    fi
    local OPT_FLAGS="-O3 $MARCH -fPIC"
    local LINK_FLAGS="-fPIE"
    if (( OPENMP )); then
      OPT_FLAGS+=" -fopenmp"
      LINK_FLAGS+=" -fopenmp"
    fi
    if (( LTO )) && [[ -n $SELECTED_LTO_FLAG ]]; then
      OPT_FLAGS+=" ${SELECTED_LTO_FLAG}"
      LINK_FLAGS+=" ${SELECTED_LTO_FLAG}"
    fi
    local install_dir
    if [[ -n $INSTALL_PREFIX ]]; then
      install_dir="$INSTALL_PREFIX/$arch"
    else
      install_dir="$LLAMA_DIR/build/$arch/install"
    fi
    # Set parallel build level explicitly for CMake and Make
    # Get values from config (respects MAKE_JOBS/CMAKE_BUILD_PARALLEL_LEVEL env vars via Viper)
    local cmake_parallel="${MAKE_JOBS}"
    if [[ -x "$ROOT/cmd/config_helper/main.go" ]]; then
      local viper_level
      viper_level=$("$GO_BIN" run -tags '' ./cmd/config_helper cmake_parallel_level 2>/dev/null || echo "")
      if [[ -n "$viper_level" && "$viper_level" =~ ^[0-9]+$ && "$viper_level" -gt 0 ]]; then
        cmake_parallel="$viper_level"
      fi
    fi
    
    # Handle 0 as auto-detect (CMake doesn't accept 0 as value)
    if [[ "$cmake_parallel" == "0" || -z "$cmake_parallel" ]]; then
      cmake_parallel=$(command -v nproc >/dev/null && nproc || sysctl -n hw.ncpu 2>/dev/null || echo "4")
    fi
    
    export CMAKE_BUILD_PARALLEL_LEVEL="$cmake_parallel"
    export MAKEFLAGS="-j${cmake_parallel}"
    
    echo "▶ Configuring CMake for $arch ..."
    cmake -S . -B "build/$arch" "${CMAKE_FLAGS[@]}" \
      -DCMAKE_C_FLAGS="$OPT_FLAGS" -DCMAKE_CXX_FLAGS="$OPT_FLAGS" \
      -DCMAKE_EXE_LINKER_FLAGS="$LINK_FLAGS" \
      -DCMAKE_C_COMPILER="$CC" -DCMAKE_CXX_COMPILER="$CXX" \
      -DBUILD_SHARED_LIBS=${shared_flag} \
      -DCMAKE_INSTALL_PREFIX="$install_dir" \
      -DCMAKE_BUILD_TYPE=Release
    
    echo "▶ Building llama.cpp libraries for $arch (parallel=$cmake_parallel) ..."
    cmake --build "build/$arch" --target install --config Release --parallel "$cmake_parallel"
    
    echo "▶ Installing llama.cpp to $install_dir ..."
    cmake --install "build/$arch" --prefix "$install_dir"
    
    # CRITICAL FIX: Patch llama.pc to include Vulkan/OpenCL backends
    # The upstream llama.pc.in template only lists core libraries (libllama, libggml, libggml-cpu, libggml-base)
    # but omits GPU backends. This causes workers to link without GPU support despite build flags.
    # See: https://github.com/ggerganov/llama.cpp/issues/xxxxx (upstream bug)
    local pkgconfig_file="$install_dir/lib/pkgconfig/llama.pc"
    if [[ -f "$pkgconfig_file" ]]; then
      echo "▶ Patching llama.pc to include GPU backends..." >&2
      # Check which backends were actually built
      local extra_libs=""
      if [[ -f "$install_dir/lib/libggml-vulkan.a" ]]; then
        extra_libs+=" -l:libggml-vulkan.a -lvulkan"
        echo "  ✓ Added Vulkan backend to llama.pc" >&2
      fi
      if [[ -f "$install_dir/lib/libggml-opencl.a" ]]; then
        extra_libs+=" -l:libggml-opencl.a -lOpenCL"
        echo "  ✓ Added OpenCL backend to llama.pc" >&2
      fi
      
      if [[ -n "$extra_libs" ]]; then
        # Insert GPU backend libraries between libggml-cpu.a and libggml-base.a
        # Pattern: "-lggml-cpu -lggml-base" → "-lggml-cpu <GPU_LIBS> -lggml-base"
        if grep -q -- "-lggml-cpu -lggml-base" "$pkgconfig_file"; then
          sed -i "s|-lggml-cpu -lggml-base|-lggml-cpu$extra_libs -lggml-base|g" "$pkgconfig_file"
          echo "  ✅ llama.pc patched successfully" >&2
        elif grep -q -- "-l:libggml-cpu.a -l:libggml-base.a" "$pkgconfig_file"; then
          sed -i "s|-l:libggml-cpu.a -l:libggml-base.a|-l:libggml-cpu.a$extra_libs -l:libggml-base.a|g" "$pkgconfig_file"
          echo "  ✅ llama.pc patched successfully" >&2
        else
          echo "  ⚠️  Could not patch llama.pc - unexpected Libs format" >&2
        fi
      else
        echo "  ℹ️  No GPU backends found - skipping llama.pc patch" >&2
      fi
    fi
  popd >/dev/null
  local src
  if [[ -f "$LLAMA_DIR/build/$arch/libllama.a" ]]; then
    src="$LLAMA_DIR/build/$arch/libllama.a"
  elif [[ -f "$LLAMA_DIR/build/$arch/src/libllama.a" ]]; then
    src="$LLAMA_DIR/build/$arch/src/libllama.a"
  else
    echo "✗ libllama.a not found in build directory" >&2
    echo "Looked for $LLAMA_DIR/build/$arch/libllama.a" >&2
    echo "and $LLAMA_DIR/build/$arch/src/libllama.a" >&2
    exit 1
  fi
  if [[ -f "$LLAMA_DIR/build/$arch/libllama.so" ]]; then
    copy_if_different "$LLAMA_DIR/build/$arch/libllama.so" "$build_dir/libllama.so"
    copy_if_different "$LLAMA_DIR/build/$arch/libllama.so" "$install_dir/lib/libllama.so"
  fi
  copy_if_different "$src" "$build_dir/libllama.a"
  copy_if_different "$src" "$install_dir/lib/libllama.a"
  # copy ggml archives (ggml/src/ or ggml/lib/) + Vulkan/OpenCL backends
  for l in libggml-cpu.a libggml.a libggml-base.a libggml-vulkan.a libggml-opencl.a; do
    f1="$LLAMA_DIR/build/$arch/ggml/src/$l"
    f2="$LLAMA_DIR/build/$arch/ggml/$l"
    f3="$LLAMA_DIR/build/$arch/ggml/lib/$l"
    f4="$LLAMA_DIR/build/$arch/ggml/src/ggml-vulkan/$l"  # Vulkan subdirectory
    f5="$LLAMA_DIR/build/$arch/ggml/src/ggml-opencl/$l"  # OpenCL subdirectory
    if [[ -f "$f1" ]]; then
      copy_if_different "$f1" "$build_dir/$l"
      copy_if_different "$f1" "$install_dir/lib/$l"
    elif [[ -f "$f2" ]]; then
      copy_if_different "$f2" "$build_dir/$l"
      copy_if_different "$f2" "$install_dir/lib/$l"
    elif [[ -f "$f3" ]]; then
      copy_if_different "$f3" "$build_dir/$l"
      copy_if_different "$f3" "$install_dir/lib/$l"
    elif [[ -f "$f4" ]]; then
      copy_if_different "$f4" "$build_dir/$l"
      copy_if_different "$f4" "$install_dir/lib/$l"
    elif [[ -f "$f5" ]]; then
      copy_if_different "$f5" "$build_dir/$l"
      copy_if_different "$f5" "$install_dir/lib/$l"
    elif [[ "$l" == "libggml-vulkan.a" ]]; then
      # Vulkan is optional - skip if not built
      echo "ℹ️  Vulkan backend not built - skipping $l" >&2
      continue
    elif [[ "$l" == "libggml-opencl.a" ]]; then
      # OpenCL is optional - skip if not built
      echo "ℹ️  OpenCL backend not built - skipping $l" >&2
      continue
    else
      echo "✗ $l not found. Checked: $f1, $f2, $f3, $f4, $f5" >&2
    so="${l%.a}.so"
    if [[ -f "$LLAMA_DIR/build/$arch/ggml/$so" ]]; then
      copy_if_different "$LLAMA_DIR/build/$arch/ggml/$so" "$build_dir/$so"
      copy_if_different "$LLAMA_DIR/build/$arch/ggml/$so" "$install_dir/lib/$so"
    fi
      exit 1
    fi
    if command -v ranlib >/dev/null; then
      ranlib "$build_dir/$l"
    fi
  done
  # ensure the archive index of libllama.a is up to date
  if command -v ranlib >/dev/null; then
    ranlib "$build_dir/libllama.a"
  fi
  
  # Copy llama-server binary if built
  local server_bin="$LLAMA_DIR/build/$arch/bin/llama-server"
  if [[ -f "$server_bin" ]]; then
    echo "▶ Copying llama-server binary to root directory" >&2
    copy_if_different "$server_bin" "$ROOT/llama-server"
    chmod +x "$ROOT/llama-server"
    echo "✅ llama-server binary ready at $ROOT/llama-server" >&2
  else
    echo "ℹ️  llama-server binary not found (not built or LLAMA_BUILD_SERVER=OFF)" >&2
  fi
  
  cache_hash=""
  [[ -f "$cache_file" ]] && cache_hash=$(sha256sum "$cache_file" | awk '{print $1}')
  echo "$rev $flags_hash $cache_hash" > "$stamp"
}

# ── Build-Schleife ───────────────────────────────────────────────────────────
build_arch "${ARCHES[0]}"
if [[ -n $INSTALL_PREFIX ]]; then
  pkgdir="$INSTALL_PREFIX/${ARCHES[0]}/lib/pkgconfig"
else
  pkgdir="$LLAMA_DIR/build/${ARCHES[0]}/install/lib/pkgconfig"
fi
if [[ -d $pkgdir ]]; then
  export PKG_CONFIG_PATH="$pkgdir${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
fi

# ── Verify Header ────────────────────────────────────────────────────────────
if [[ ! -f "$LLAMA_DIR/ggml/include/ggml.h" ]]; then
  echo "✗ ggml/include/ggml.h missing – please rerun this script or inspect the clone" >&2
  exit 1
fi

# ── CGO-Flags ausgeben ───────────────────────────────────────────────────────
echo
echo "🎉 Build finished – export the following flags into your shell:"
echo "-----------------------------------------------------------------"
INC="$LLAMA_DIR"
for a in "${ARCHES[@]}"; do
  echo "export CGO_CFLAGS=\"-I${INC} -I${INC}/common -I${INC}/ggml/include\""
  echo "export CGO_CXXFLAGS=\"\$CGO_CFLAGS\""
  if (( SHARED )); then
    # ggml before ggml-cpu for correct registration resolution
    # C++ standard library MUST come first for proper symbol resolution
    ld_flags="-L${BUILD_ROOT}/${a} -lstdc++ -lllama -lggml -lggml-cpu -lggml-base"
    # Add Vulkan if available
    if [[ -f "${BUILD_ROOT}/${a}/libggml-vulkan.a" ]] || [[ -f "${BUILD_ROOT}/${a}/libggml-vulkan.so" ]]; then
      ld_flags+=" -lggml-vulkan -lvulkan"
    fi
    # Add OpenCL if available
    if [[ -f "${BUILD_ROOT}/${a}/libggml-opencl.a" ]] || [[ -f "${BUILD_ROOT}/${a}/libggml-opencl.so" ]]; then
      ld_flags+=" -lggml-opencl -lOpenCL"
    fi
    ld_flags+=" -lcurl -lm -lpthread"
  else
    # Static linking: Group our libs first, then C++ stdlib, then system libs
    # Use -Wl,--start-group/-Wl,--end-group to resolve circular dependencies
    # IMPORTANT: -lstdc++ MUST come AFTER static libs but BEFORE system libs
    # (llama.cpp b6700+ uses C++ features in unicode.cpp requiring std::wstring, etc.)
    ld_flags="-L${BUILD_ROOT}/${a} -Wl,--start-group -l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-base.a"
    # Add Vulkan if available (within the group to resolve circular deps)
    if [[ -f "${BUILD_ROOT}/${a}/libggml-vulkan.a" ]]; then
      ld_flags+=" -l:libggml-vulkan.a"
    fi
    # Add OpenCL if available (within the group to resolve circular deps)
    if [[ -f "${BUILD_ROOT}/${a}/libggml-opencl.a" ]]; then
      ld_flags+=" -l:libggml-opencl.a"
    fi
    ld_flags+=" -Wl,--end-group"
    # C++ standard library AFTER static libs (required for unicode.cpp, regex, etc.)
    ld_flags+=" -lstdc++"
    # Vulkan system library (outside the group)
    if [[ -f "${BUILD_ROOT}/${a}/libggml-vulkan.a" ]]; then
      ld_flags+=" -lvulkan"
    fi
    # OpenCL system library (outside the group)
    if [[ -f "${BUILD_ROOT}/${a}/libggml-opencl.a" ]]; then
      ld_flags+=" -lOpenCL"
    fi
    ld_flags+=" -lcurl -lm -lpthread"
  fi
  if (( OPENMP )); then
    ld_flags+=" -fopenmp -lgomp"
  fi
  if [[ -n $SELECTED_LTO_FLAG ]]; then
    ld_flags+=" ${SELECTED_LTO_FLAG}"
  fi
  echo "export CGO_LDFLAGS=\"${ld_flags}\"  # for $a"
done
if (( OPENMP )); then
  echo "export LLAMA_OPENMP=1"
else
  echo "export LLAMA_OPENMP=0"
fi
if [[ -n $SELECTED_LTO_FLAG ]]; then
  echo "export LLAMA_LTO_PLUGIN_FLAGS=\"$SELECTED_LTO_FLAG\""
else
  echo "unset LLAMA_LTO_PLUGIN_FLAGS"
fi
echo "-----------------------------------------------------------------"
echo "# pkg-config now resolves all flags automatically:"
if [[ -n $INSTALL_PREFIX ]]; then
  echo "#   export PKG_CONFIG_PATH=\"$INSTALL_PREFIX/${ARCHES[0]}/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\""
else
  echo "#   export PKG_CONFIG_PATH=\"$LLAMA_DIR/build/${ARCHES[0]}/install/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}\""
fi
echo "#   # go build will call pkg-config via cgo"

# ── Verify Archive ────────────────────────────────────────────────────────────
  for a in "${ARCHES[@]}"; do
  dir="${BUILD_ROOT}/${a}"
  if [[ -n $INSTALL_PREFIX ]]; then
    inst="$INSTALL_PREFIX/${a}/lib"
  else
    inst="${LLAMA_DIR}/build/${a}/install/lib"
  fi
  libs=(libllama.a libggml-cpu.a libggml.a libggml-base.a)
  # Add Vulkan library if it exists
  if [[ -f "$dir/libggml-vulkan.a" ]]; then
    libs+=(libggml-vulkan.a)
  fi
  # Add OpenCL library if it exists
  if [[ -f "$dir/libggml-opencl.a" ]]; then
    libs+=(libggml-opencl.a)
  fi
  if (( SHARED )); then
    libs+=(libllama.so libggml-cpu.so libggml.so libggml-base.so)
  fi
  for l in "${libs[@]}"; do
    lib="$dir/$l"
    if [[ ! -f "$lib" ]] || [[ ! -f "$inst/$l" ]]; then
      echo "✗ $lib missing. Rerun this script or verify CGO flags" >&2
      echo "   as documented in docs/technical/guides/Troubleshooting.md" >&2
      exit 1
    fi
  done

  # verify required symbols. ggml moved ggml_backend_cpu_repack_buffer_type
  # from libllama.a into libggml-cpu.a. Accept either location so older builds
  # remain compatible. Also ensure ggml_backend_cpu_reg is exported so the
  # registration call added in ggml 0.0.6497 links correctly in Go binaries.
  for sym in ggml_backend_cpu_repack_buffer_type ggml_backend_cpu_reg; do
    set +o pipefail
    nm -g "$dir/libllama.a" | grep -q "$sym" || true
    ll_status=$?
    nm -g "$dir/libggml-cpu.a" | grep -q "$sym" || true
    cpu_status=$?
    set -o pipefail
    if [[ $ll_status -ne 0 && $cpu_status -ne 0 ]]; then
      echo "✗ symbol $sym missing in libllama.a and libggml-cpu.a – check ggml linkage" >&2
      exit 1
    fi
  done
done

# pkg-config file
for a in "${ARCHES[@]}"; do
  if [[ -n $INSTALL_PREFIX ]]; then
    install_dir="$INSTALL_PREFIX/$a"
  else
    install_dir="$LLAMA_DIR/build/$a/install"
  fi
  pcdir="$install_dir/lib/pkgconfig"
  mkdir -p "$pcdir"
  version=$(git -C "$LLAMA_DIR" describe --tags --abbrev=0 2>/dev/null || git -C "$LLAMA_DIR" rev-parse --short HEAD)
  # Link order matters for static archives. Use --start-group to handle circular
  # dependencies between llama.a, ggml.a, and backend libraries.
  libs_line="-L\${libdir} -Wl,--start-group -l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-base.a"

  # Add optional backends to the group
  if [[ -f "\${libdir}/libggml-vulkan.a" ]]; then
    libs_line+=" -l:libggml-vulkan.a"
  fi
  if [[ -f "\${libdir}/libggml-opencl.a" ]]; then
    libs_line+=" -l:libggml-opencl.a"
  fi
  libs_line+=" -Wl,--end-group"

  # Add system libraries and C++ standard library AFTER the group.
  # -lstdc++ is critical for linking C++ features used in llama.cpp.
  libs_line+=" -lstdc++"
  if [[ -f "\${libdir}/libggml-vulkan.a" ]]; then
    libs_line+=" -lvulkan"
  fi
  if [[ -f "\${libdir}/libggml-opencl.a" ]]; then
    libs_line+=" -lOpenCL"
  fi
  libs_line+=" -lcurl -lm -lpthread"

  if (( OPENMP )); then
    libs_line+=" -fopenmp -lgomp"
  fi
  if [[ -n $SELECTED_LTO_FLAG ]]; then
    libs_line+=" ${SELECTED_LTO_FLAG}"
  fi
  cat > "$pcdir/llama.pc" <<EOF
prefix=$install_dir
libdir=\${prefix}/lib
includedir=\${prefix}/include

Name: llama
Description: Llama.cpp static library
Version: $version
Cflags: -I\${includedir}
Libs: $libs_line
EOF
done

echo "▶ writing local_env/llama_env.sh"
mkdir -p "$ROOT/local_env"

# Determine pkg-config path before generating flags
if [[ -n $INSTALL_PREFIX ]]; then
  pkgdir="$INSTALL_PREFIX/${ARCHES[0]}/lib/pkgconfig"
else
  pkgdir="$LLAMA_DIR/build/${ARCHES[0]}/install/lib/pkgconfig"
fi

# CRITICAL: Build llama_flags with CGO_ENABLED=0 and PKG_CONFIG_PATH to avoid chicken-egg problem
# (llama_flags generates CGO_LDFLAGS, but can't be built if those flags are broken)
if [[ -d "$pkgdir" ]]; then
  (( DRY )) || env CGO_ENABLED=0 PKG_CONFIG_PATH="$pkgdir${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}" "$GO_BIN" run ./cmd/llama_flags > "$ROOT/local_env/llama_env.sh"
else
  (( DRY )) || env CGO_ENABLED=0 "$GO_BIN" run ./cmd/llama_flags > "$ROOT/local_env/llama_env.sh"
fi

# Source the newly generated llama_env.sh so check_llama_env can build correctly
if [[ -f "$ROOT/local_env/llama_env.sh" ]]; then
  # shellcheck disable=SC1091
  source "$ROOT/local_env/llama_env.sh"
fi

echo "▶ building check_llama_env"
(( DRY )) || qs_go_build_smart -tags llama -o check_llama_env ./cmd/check_llama_env
