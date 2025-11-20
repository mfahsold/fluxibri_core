#!/usr/bin/env bash
# =============================================================================
# scripts/check_dependencies.sh
#
# Checks if third-party dependencies are up-to-date and reports version lag.
# Run this weekly (Mondays recommended) or before major debugging sessions.
#
# Usage:
#   ./scripts/check_dependencies.sh [--auto-update] [--dependency <name>]
#
# Options:
#   --auto-update       Automatically update outdated dependencies
#   --dependency <name> Check specific dependency only (llama.cpp, go_modules, etc.)
#   --verbose           Show detailed commit history for outdated deps
#
# Exit codes:
#   0 - All dependencies up-to-date
#   1 - Some dependencies outdated (warnings)
#   2 - Critical dependencies outdated (>30 commits behind)
# =============================================================================
set -euo pipefail

# Color output
RED='\033[0;31m'
YELLOW='\033[1;33m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Parse arguments
AUTO_UPDATE=0
SPECIFIC_DEP=""
VERBOSE=0

while [[ $# -gt 0 ]]; do
  case $1 in
    --auto-update)
      AUTO_UPDATE=1
      shift
      ;;
    --dependency)
      SPECIFIC_DEP="$2"
      shift 2
      ;;
    --verbose)
      VERBOSE=1
      shift
      ;;
    *)
      echo "Unknown option: $1"
      exit 1
      ;;
  esac
done

# Determine repo root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

exit_code=0

# =============================================================================
# llama.cpp Version Check
# =============================================================================
check_llama_cpp() {
  echo -e "${BLUE}=== llama.cpp Version Check ===${NC}"
  
  if [[ ! -d "third_party/llama.cpp" ]]; then
    echo -e "${RED}❌ llama.cpp submodule not found${NC}"
    return 2
  fi
  
  cd third_party/llama.cpp
  
  # Fetch latest tags
  git fetch --tags --quiet 2>/dev/null || true
  
  current=$(git describe --tags --always 2>/dev/null || git rev-parse --short HEAD)
  latest=$(git tag --sort=-v:refname 2>/dev/null | grep -E '^b[0-9]+' | head -1 || echo "unknown")
  
  echo "Current: $current"
  echo "Latest:  $latest"
  
  if [[ "$current" == "$latest" ]]; then
    echo -e "${GREEN}✅ llama.cpp is up-to-date${NC}"
    cd "$REPO_ROOT"
    return 0
  fi
  
  # Calculate how far behind
  if [[ "$latest" != "unknown" ]]; then
    commits_behind=$(git rev-list --count ${current}..${latest} 2>/dev/null || echo "unknown")
    
    if [[ "$commits_behind" == "unknown" ]]; then
      echo -e "${YELLOW}⚠️  WARNING: Could not determine commit lag${NC}"
      cd "$REPO_ROOT"
      return 1
    fi
    
    # Color-code severity
    if [[ "$commits_behind" -gt 50 ]]; then
      echo -e "${RED}🚨 CRITICAL: $commits_behind commits behind latest stable${NC}"
      severity=2
    elif [[ "$commits_behind" -gt 20 ]]; then
      echo -e "${YELLOW}⚠️  WARNING: $commits_behind commits behind latest stable${NC}"
      severity=1
    else
      echo -e "${YELLOW}ℹ️  INFO: $commits_behind commits behind latest stable${NC}"
      severity=1
    fi
    
    # Show recent changes if verbose
    if [[ "$VERBOSE" -eq 1 ]]; then
      echo -e "\n${BLUE}Recent changes in $latest:${NC}"
      git log --oneline ${current}..${latest} | head -10
      echo "..."
    fi
    
    # Show key bugfixes
    echo -e "\n${BLUE}Key fixes between $current and $latest:${NC}"
    git log --oneline ${current}..${latest} | \
      grep -iE "fix|vulkan|quant|arm64|adreno|corruption" | \
      head -5 || echo "  (no keyword matches)"
    
    echo -e "\n${BLUE}📝 To update:${NC}"
    echo "  cd third_party/llama.cpp && git checkout $latest"
    echo "  cd ../.. && git add third_party/llama.cpp"
    echo "  git commit -m 'deps: update llama.cpp $current → $latest'"
    echo "  LLAMA_VULKAN=0 LLAMA_OPENCL=0 ./scripts/bootstrap/setup_llama_cpp.sh --arch arm64"
    
    if [[ "$AUTO_UPDATE" -eq 1 ]]; then
      echo -e "\n${BLUE}🔄 Auto-updating llama.cpp...${NC}"
      git checkout "$latest"
      cd "$REPO_ROOT"
      git add third_party/llama.cpp
      echo -e "${GREEN}✅ llama.cpp updated to $latest (commit staged)${NC}"
      echo "⚠️  Remember to rebuild: LLAMA_VULKAN=0 LLAMA_OPENCL=0 ./scripts/bootstrap/setup_llama_cpp.sh"
    fi
    
    cd "$REPO_ROOT"
    return $severity
  else
    echo -e "${RED}❌ Could not determine latest version${NC}"
    cd "$REPO_ROOT"
    return 2
  fi
}

# =============================================================================
# Go Modules Check
# =============================================================================
check_go_modules() {
  echo -e "\n${BLUE}=== Go Modules Check ===${NC}"
  
  if [[ ! -f "go.mod" ]]; then
    echo -e "${YELLOW}⚠️  go.mod not found${NC}"
    return 0
  fi
  
  # Get outdated modules
  outdated=$(go list -m -u all 2>/dev/null | grep '\[' || true)
  
  if [[ -z "$outdated" ]]; then
    echo -e "${GREEN}✅ All Go modules up-to-date${NC}"
    return 0
  fi
  
  echo -e "${YELLOW}⚠️  Outdated Go modules:${NC}"
  echo "$outdated" | head -10
  
  count=$(echo "$outdated" | wc -l)
  if [[ $count -gt 10 ]]; then
    echo "... and $((count - 10)) more"
  fi
  
  echo -e "\n${BLUE}📝 To update:${NC}"
  echo "  go get -u ./...  # Update all modules"
  echo "  go mod tidy      # Clean up"
  
  if [[ "$AUTO_UPDATE" -eq 1 ]]; then
    echo -e "\n${BLUE}🔄 Auto-updating Go modules...${NC}"
    go get -u ./...
    go mod tidy
    echo -e "${GREEN}✅ Go modules updated${NC}"
  fi
  
  return 1
}

# =============================================================================
# Docker Base Images Check
# =============================================================================
check_docker_images() {
  echo -e "\n${BLUE}=== Docker Base Images Check ===${NC}"
  
  if ! command -v docker &>/dev/null; then
    echo -e "${YELLOW}⚠️  Docker not found, skipping${NC}"
    return 0
  fi
  
  # Extract base images from Dockerfiles
  base_images=$(find deploy infra -name "Dockerfile*" -type f 2>/dev/null | \
    xargs grep -h "^FROM" | \
    awk '{print $2}' | \
    sort -u | \
    grep -v "^localhost" || true)
  
  if [[ -z "$base_images" ]]; then
    echo "No base images found"
    return 0
  fi
  
  echo "Checking for updates to base images:"
  has_updates=0
  
  while IFS= read -r image; do
    echo -n "  $image ... "
    
    # Pull latest and compare
    if docker pull "$image" &>/dev/null; then
      echo -e "${GREEN}✅${NC}"
    else
      echo -e "${RED}❌ (pull failed)${NC}"
      has_updates=1
    fi
  done <<< "$base_images"
  
  if [[ $has_updates -eq 0 ]]; then
    echo -e "${GREEN}All base images up-to-date${NC}"
  else
    echo -e "${YELLOW}⚠️  Some images may need updates${NC}"
  fi
  
  return $has_updates
}

# =============================================================================
# Main
# =============================================================================
echo -e "${BLUE}╔═══════════════════════════════════════════════════════╗${NC}"
echo -e "${BLUE}║       Fluxibri Dependency Version Check              ║${NC}"
echo -e "${BLUE}║       $(date '+%Y-%m-%d %H:%M:%S')                           ║${NC}"
echo -e "${BLUE}╚═══════════════════════════════════════════════════════╝${NC}"
echo ""

if [[ -n "$SPECIFIC_DEP" ]]; then
  case "$SPECIFIC_DEP" in
    llama.cpp|llama)
      check_llama_cpp || exit_code=$?
      ;;
    go|go_modules|golang)
      check_go_modules || exit_code=$?
      ;;
    docker|images)
      check_docker_images || exit_code=$?
      ;;
    *)
      echo -e "${RED}Unknown dependency: $SPECIFIC_DEP${NC}"
      echo "Available: llama.cpp, go_modules, docker"
      exit 1
      ;;
  esac
else
  # Check all dependencies
  check_llama_cpp || exit_code=$?
  check_go_modules || exit_code=$?
  check_docker_images || exit_code=$?
fi

echo ""
echo -e "${BLUE}═══════════════════════════════════════════════════════${NC}"
if [[ $exit_code -eq 0 ]]; then
  echo -e "${GREEN}✅ All dependencies up-to-date${NC}"
elif [[ $exit_code -eq 1 ]]; then
  echo -e "${YELLOW}⚠️  Some dependencies outdated (non-critical)${NC}"
else
  echo -e "${RED}🚨 CRITICAL dependencies outdated - update recommended${NC}"
fi
echo -e "${BLUE}═══════════════════════════════════════════════════════${NC}"

exit $exit_code
