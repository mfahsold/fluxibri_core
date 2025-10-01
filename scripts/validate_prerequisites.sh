#!/usr/bin/env bash
# Validate quickstart prerequisites for ARM64 and AMD64 Linux
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

check_pass=0
check_fail=0
check_warn=0

log_check() {
    local status="$1"
    local message="$2"
    case "$status" in
        PASS)
            echo -e "${GREEN}✓${NC} $message"
            check_pass=$((check_pass + 1))
            ;;
        FAIL)
            echo -e "${RED}✗${NC} $message"
            check_fail=$((check_fail + 1))
            ;;
        WARN)
            echo -e "${YELLOW}⚠${NC} $message"
            check_warn=$((check_warn + 1))
            ;;
    esac
}

echo "🔍 Fluxibri Quickstart Prerequisites Validator"
echo "=============================================="
echo ""

# Detect architecture
ARCH="$(uname -m)"
case "$ARCH" in
    x86_64)
        ARCH_NAME="AMD64"
        ;;
    aarch64|arm64)
        ARCH_NAME="ARM64"
        ;;
    *)
        ARCH_NAME="$ARCH"
        ;;
esac

echo "Architecture: $ARCH_NAME ($ARCH)"
echo ""

# Detect OS
if [[ -f /etc/os-release ]]; then
    . /etc/os-release
    OS_NAME="$NAME"
    OS_VERSION="$VERSION_ID"
    echo "OS: $OS_NAME $OS_VERSION"
else
    OS_NAME="Unknown"
    OS_VERSION=""
    echo "OS: Unknown"
fi
echo ""

# Check package manager
echo "Package Manager"
echo "---------------"
PKG_MGR="none"
if command -v apt-get >/dev/null 2>&1; then
    log_check PASS "apt-get available"
    PKG_MGR="apt"
elif command -v dnf >/dev/null 2>&1; then
    log_check PASS "dnf available"
    PKG_MGR="dnf"
elif command -v brew >/dev/null 2>&1; then
    log_check PASS "Homebrew available"
    PKG_MGR="brew"
else
    log_check FAIL "No supported package manager found"
fi
echo ""

# Check core build tools
echo "Core Build Tools"
echo "----------------"

if command -v gcc >/dev/null 2>&1; then
    GCC_VERSION=$(gcc --version | head -n1)
    log_check PASS "gcc: $GCC_VERSION"
else
    log_check FAIL "gcc not found"
fi

if command -v g++ >/dev/null 2>&1; then
    GPP_VERSION=$(g++ --version | head -n1)
    log_check PASS "g++: $GPP_VERSION"
else
    log_check FAIL "g++ not found"
fi

if command -v make >/dev/null 2>&1; then
    MAKE_VERSION=$(make --version | head -n1)
    log_check PASS "make: $MAKE_VERSION"
else
    log_check FAIL "make not found"
fi

if command -v cmake >/dev/null 2>&1; then
    CMAKE_VERSION=$(cmake --version | head -n1)
    log_check PASS "cmake: $CMAKE_VERSION"
else
    log_check FAIL "cmake not found (required for llama.cpp)"
fi

if command -v pkg-config >/dev/null 2>&1 || command -v pkgconf >/dev/null 2>&1; then
    log_check PASS "pkg-config available"
else
    log_check FAIL "pkg-config not found"
fi
echo ""

# Check development libraries
echo "Development Libraries"
echo "---------------------"

check_lib() {
    local lib="$1"
    local pkg="$2"
    if pkg-config --exists "$lib" 2>/dev/null; then
        log_check PASS "$pkg available"
        return 0
    else
        log_check FAIL "$pkg not found"
        return 1
    fi
}

if [[ "$PKG_MGR" == "apt" ]]; then
    if dpkg -s libcurl4-openssl-dev >/dev/null 2>&1 || dpkg -s libcurl4-gnutls-dev >/dev/null 2>&1; then
        log_check PASS "libcurl development files available"
    else
        log_check FAIL "libcurl development files not found"
    fi
elif [[ "$PKG_MGR" == "dnf" ]]; then
    if rpm -q libcurl-devel >/dev/null 2>&1; then
        log_check PASS "libcurl development files available"
    else
        log_check FAIL "libcurl development files not found"
    fi
elif [[ "$PKG_MGR" == "brew" ]]; then
    if brew list curl >/dev/null 2>&1; then
        log_check PASS "curl available (Homebrew)"
    else
        log_check WARN "curl not installed via Homebrew"
    fi
fi
echo ""

# Check utilities
echo "Required Utilities"
echo "------------------"

if command -v git >/dev/null 2>&1; then
    GIT_VERSION=$(git --version)
    log_check PASS "git: $GIT_VERSION"
else
    log_check FAIL "git not found"
fi

if command -v git-lfs >/dev/null 2>&1; then
    GIT_LFS_VERSION=$(git-lfs version | head -n1)
    log_check PASS "git-lfs: $GIT_LFS_VERSION"
else
    log_check WARN "git-lfs not found (optional but recommended)"
fi

if command -v curl >/dev/null 2>&1; then
    CURL_VERSION=$(curl --version | head -n1)
    log_check PASS "curl: $CURL_VERSION"
else
    log_check FAIL "curl not found"
fi

if command -v ffmpeg >/dev/null 2>&1; then
    FFMPEG_VERSION=$(ffmpeg -version 2>&1 | head -n1)
    log_check PASS "ffmpeg: $FFMPEG_VERSION"
else
    log_check WARN "ffmpeg not found (required for voice features)"
fi

if command -v ccache >/dev/null 2>&1; then
    CCACHE_VERSION=$(ccache --version | head -n1)
    log_check PASS "ccache: $CCACHE_VERSION"
else
    log_check WARN "ccache not found (speeds up rebuilds)"
fi
echo ""

# Check Redis
echo "Redis"
echo "-----"

if command -v redis-server >/dev/null 2>&1; then
    REDIS_VERSION=$(redis-server --version)
    log_check PASS "redis-server: $REDIS_VERSION"
elif command -v redis-stack-server >/dev/null 2>&1; then
    REDIS_VERSION=$(redis-stack-server --version 2>&1 | head -n1)
    log_check PASS "redis-stack-server: $REDIS_VERSION"
else
    log_check FAIL "redis not found (required for context cache)"
fi
echo ""

# Check Go
echo "Go Language"
echo "-----------"

if command -v go >/dev/null 2>&1; then
    GO_VERSION=$(go version)
    log_check PASS "Go: $GO_VERSION"
    
    GO_VERSION_NUM=$(go version | awk '{print $3}' | sed 's/go//')
    REQUIRED_GO="1.23"
    if [[ "$(printf '%s\n' "$REQUIRED_GO" "$GO_VERSION_NUM" | sort -V | head -n1)" == "$REQUIRED_GO" ]]; then
        log_check PASS "Go version >= $REQUIRED_GO"
    else
        log_check FAIL "Go version < $REQUIRED_GO (found $GO_VERSION_NUM)"
    fi
else
    log_check FAIL "Go not found (required version >= 1.23)"
fi
echo ""

# Check Docker
echo "Docker (optional for compose mode)"
echo "----------------------------------"

if command -v docker >/dev/null 2>&1; then
    DOCKER_VERSION=$(docker --version)
    log_check PASS "Docker: $DOCKER_VERSION"
    
    if docker compose version >/dev/null 2>&1; then
        COMPOSE_VERSION=$(docker compose version)
        log_check PASS "Docker Compose: $COMPOSE_VERSION"
    else
        log_check WARN "Docker Compose plugin not found"
    fi
else
    log_check WARN "Docker not found (needed for 'docker compose' mode)"
fi
echo ""

# Check GPU prerequisites
# Load environment variables from .env if available
if [[ -f "$repo_root/.env" ]]; then
    set -a
    # shellcheck disable=SC1091
    source "$repo_root/.env" 2>/dev/null || true
    set +a
fi

echo "GPU Detection & Drivers"
echo "-----------------------"

if [[ -x "$repo_root/scripts/detect_gpu.sh" ]] || [[ -f "$repo_root/scripts/detect_gpu.sh" ]]; then
    log_check PASS "GPU detection script available"
    
    GPU_INFO=$("$repo_root/scripts/detect_gpu.sh" 2>/dev/null || true)
    if [[ -n "$GPU_INFO" ]]; then
        eval "$GPU_INFO"
        if [[ "${GPU_VENDOR:-none}" != "none" ]]; then
            log_check PASS "GPU detected: ${GPU_VENDOR} ${GPU_MODEL}"
            
            # Check GPU-specific setup scripts
            case "${GPU_VENDOR}" in
                NVIDIA)
                    if [[ -x "$repo_root/scripts/setup_nvidia_cuda.sh" ]]; then
                        log_check PASS "NVIDIA CUDA setup script available"
                    else
                        log_check WARN "NVIDIA CUDA setup script not executable"
                    fi
                    if command -v nvidia-smi >/dev/null 2>&1; then
                        log_check PASS "nvidia-smi available"
                    else
                        log_check WARN "nvidia-smi not found (driver not installed?)"
                    fi
                    ;;
                AMD)
                    if [[ -x "$repo_root/scripts/setup_amd_rocm.sh" ]]; then
                        log_check PASS "AMD ROCm setup script available"
                    else
                        log_check WARN "AMD ROCm setup script not executable"
                    fi
                    if command -v rocm-smi >/dev/null 2>&1; then
                        log_check PASS "rocm-smi available"
                    else
                        log_check WARN "rocm-smi not found (ROCm not installed?)"
                    fi
                    ;;
                Intel)
                    if [[ -x "$repo_root/scripts/setup_intel_oneapi.sh" ]]; then
                        log_check PASS "Intel oneAPI setup script available"
                    else
                        log_check WARN "Intel oneAPI setup script not executable"
                    fi
                    ;;
                Qualcomm)
                    if [[ -x "$repo_root/scripts/setup_adreno_vulkan.sh" ]]; then
                        log_check PASS "Adreno Vulkan setup script available"
                    else
                        log_check WARN "Adreno Vulkan setup script not executable"
                    fi
                    if command -v vulkaninfo >/dev/null 2>&1; then
                        log_check PASS "vulkaninfo available"
                    else
                        log_check WARN "vulkaninfo not found (Vulkan SDK not installed?)"
                    fi
                    ;;
                Apple)
                    if [[ -x "$repo_root/scripts/setup_apple_metal.sh" ]]; then
                        log_check PASS "Apple Metal setup script available"
                    else
                        log_check WARN "Apple Metal setup script not executable"
                    fi
                    ;;
                ARM)
                    if [[ -x "$repo_root/scripts/setup_arm_mali.sh" ]]; then
                        log_check PASS "ARM Mali setup script available"
                    else
                        log_check WARN "ARM Mali setup script not executable"
                    fi
                    ;;
            esac
        else
            log_check PASS "No GPU detected (CPU-only mode, inference will use CPU)"
        fi
    else
        log_check WARN "GPU detection returned no data"
    fi
else
    log_check WARN "GPU detection script not found"
fi
echo ""

# Check Hugging Face CLI
echo "Hugging Face"
echo "------------"

if command -v huggingface-cli >/dev/null 2>&1; then
    log_check PASS "huggingface-cli available"
    # Try new 'hf auth whoami' first, fall back to deprecated command
    if command -v hf >/dev/null 2>&1 && hf auth whoami >/dev/null 2>&1; then
        HF_USER=$(hf auth whoami 2>/dev/null | head -n1 || echo "unknown")
        log_check PASS "Logged in as: $HF_USER"
    elif huggingface-cli whoami >/dev/null 2>&1; then
        HF_USER=$(huggingface-cli whoami 2>&1 | grep -v "Warning:" | head -n1 || echo "unknown")
        log_check PASS "Logged in as: $HF_USER (consider using 'hf auth' instead)"
    else
        log_check WARN "Not logged in (run: hf auth login or huggingface-cli login)"
    fi
elif command -v hf >/dev/null 2>&1; then
    log_check PASS "hf CLI available"
    if hf auth whoami >/dev/null 2>&1; then
        HF_USER=$(hf auth whoami | head -n1 || echo "unknown")
        log_check PASS "Logged in as: $HF_USER"
    else
        log_check WARN "Not logged in (run: hf auth login)"
    fi
else
    log_check WARN "Hugging Face CLI not found (pip install huggingface-hub[cli])"
fi

if [[ -n "${HF_TOKEN:-}" ]]; then
    TOKEN_LEN=${#HF_TOKEN}
    if [[ $TOKEN_LEN -ge 20 ]]; then
        MASKED_TOKEN="${HF_TOKEN:0:7}...${HF_TOKEN: -4}"
        log_check PASS "HF_TOKEN set: $MASKED_TOKEN (length: $TOKEN_LEN)"
    else
        log_check WARN "HF_TOKEN set but looks invalid (too short: $TOKEN_LEN chars)"
    fi
elif [[ -n "${HUGGINGFACE_TOKEN:-}" ]]; then
    log_check PASS "HUGGINGFACE_TOKEN set (will be used as HF_TOKEN)"
else
    log_check WARN "HF_TOKEN not set (model downloads from private repos will fail)"
fi
echo ""

# Check Fluxibri prerequisites scripts
echo "Fluxibri Scripts"
echo "----------------"

if [[ -f "$repo_root/scripts/bootstrap/quickstart.sh" ]]; then
    if [[ -x "$repo_root/scripts/bootstrap/quickstart.sh" ]]; then
        log_check PASS "quickstart.sh available and executable"
    else
        log_check WARN "quickstart.sh exists but not executable (chmod +x needed)"
    fi
else
    log_check FAIL "quickstart.sh not found"
fi

if [[ -f "$repo_root/scripts/bootstrap/install_system_prereqs.sh" ]]; then
    if [[ -x "$repo_root/scripts/bootstrap/install_system_prereqs.sh" ]]; then
        log_check PASS "install_system_prereqs.sh available"
    else
        log_check WARN "install_system_prereqs.sh exists but not executable"
    fi
else
    log_check WARN "install_system_prereqs.sh not found"
fi

if [[ -f "$repo_root/.env.example" ]]; then
    log_check PASS ".env.example exists"
else
    log_check FAIL ".env.example not found"
fi

if [[ -f "$repo_root/.env" ]]; then
    log_check PASS ".env exists"
elif [[ -f "$repo_root/.env.dev" ]]; then
    log_check WARN ".env not found (but .env.dev exists)"
else
    log_check WARN ".env not found (will be created by quickstart)"
fi
echo ""

# Summary
echo "=============================================="
echo "Summary"
echo "=============================================="
echo -e "${GREEN}✓ Passed:${NC} $check_pass"
if [[ $check_warn -gt 0 ]]; then
    echo -e "${YELLOW}⚠ Warnings:${NC} $check_warn"
fi
if [[ $check_fail -gt 0 ]]; then
    echo -e "${RED}✗ Failed:${NC} $check_fail"
fi
echo ""

if [[ $check_fail -eq 0 ]]; then
    echo -e "${GREEN}✅ All critical prerequisites satisfied!${NC}"
    echo ""
    echo "Ready to run:"
    echo "  ./scripts/bootstrap/quickstart.sh"
    echo ""
    echo "Or install missing optional components with:"
    if [[ "$PKG_MGR" == "apt" ]]; then
        echo "  sudo apt-get install -y git-lfs ffmpeg ccache"
    elif [[ "$PKG_MGR" == "dnf" ]]; then
        echo "  sudo dnf install -y git-lfs ffmpeg ccache"
    elif [[ "$PKG_MGR" == "brew" ]]; then
        echo "  brew install git-lfs ffmpeg ccache"
    fi
    exit 0
else
    echo -e "${RED}❌ Critical prerequisites missing!${NC}"
    echo ""
    echo "Install missing packages with:"
    if [[ "$PKG_MGR" == "apt" ]]; then
        echo "  sudo ./scripts/bootstrap/install_system_prereqs.sh"
        echo ""
        echo "Or manually:"
        echo "  sudo apt-get update"
        echo "  sudo apt-get install -y build-essential cmake pkg-config ffmpeg libcurl4-openssl-dev git git-lfs ccache redis-stack-server"
    elif [[ "$PKG_MGR" == "dnf" ]]; then
        echo "  sudo ./scripts/bootstrap/install_system_prereqs.sh"
        echo ""
        echo "Or manually:"
        echo "  sudo dnf install -y gcc-c++ cmake pkgconf-pkg-config ffmpeg libcurl-devel git git-lfs ccache redis"
    elif [[ "$PKG_MGR" == "brew" ]]; then
        echo "  ./scripts/bootstrap/install_system_prereqs.sh"
        echo ""
        echo "Or manually:"
        echo "  brew install cmake pkg-config ffmpeg curl git git-lfs ccache redis"
    else
        echo "  Manually install: build tools, cmake, pkg-config, ffmpeg, libcurl, git, redis"
    fi
    echo ""
    exit 1
fi
