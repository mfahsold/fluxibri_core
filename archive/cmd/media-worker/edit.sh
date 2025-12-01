#!/bin/bash
# ============================================================================
# Fluxibri Video Editor - Simple CLI
# ============================================================================
# Usage: ./edit.sh [STYLE] [OPTIONS]
#
# Styles:   hitchcock | action | mtv | documentary | minimalist | wes_anderson
# Options:  --hq (high quality) | --fast | --max (maximum quality, slow)
#           --gpu-check (check GPU capabilities)
#
# Examples:
#   ./edit.sh hitchcock          # Hitchcock style, balanced quality
#   ./edit.sh action --hq        # Action style, high quality
#   ./edit.sh mtv --fast         # MTV style, fast render
#   ./edit.sh --max              # Maximum quality with dynamic style
#   ./edit.sh --gpu-check        # Check GPU capabilities
# ============================================================================

set -e

# Auto-detect CPU cores
CPU_CORES=$(nproc 2>/dev/null || echo 4)
MAX_PARALLEL_JOBS=$((CPU_CORES - 2))
if [[ $MAX_PARALLEL_JOBS -lt 1 ]]; then
    MAX_PARALLEL_JOBS=1
fi

# Default values
STYLE="${1:-dynamic}"
QUALITY="balanced"
UPSCALE="false"
STABILIZE="false"
ENHANCE="true"
PRESET="medium"
THREADS="0"  # 0 = auto (all cores)
PARALLEL_ENHANCE="true"

# GPU check function
gpu_check() {
    SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
    if [[ -x "$SCRIPT_DIR/scripts/check_gpu.sh" ]]; then
        exec "$SCRIPT_DIR/scripts/check_gpu.sh" "$@"
    else
        echo "=== Quick GPU Check ==="
        echo "DRI Devices: $(ls /dev/dri/ 2>/dev/null || echo 'None')"
        echo "CPU Cores: $CPU_CORES"
        echo "Recommended Parallel Jobs: $MAX_PARALLEL_JOBS"
    fi
    exit 0
}

# Check for --gpu-check first
if [[ "${1:-}" == "--gpu-check" ]]; then
    gpu_check
fi

# Parse options
shift 2>/dev/null || true
while [[ $# -gt 0 ]]; do
    case $1 in
        --fast)
            QUALITY="fast"
            PRESET="ultrafast"
            ENHANCE="false"
            ;;
        --hq)
            QUALITY="high"
            PRESET="slow"
            STABILIZE="true"
            ;;
        --max)
            QUALITY="maximum"
            PRESET="veryslow"
            STABILIZE="true"
            UPSCALE="true"
            ENHANCE="true"
            ;;
        --gpu-check)
            gpu_check
            ;;
        *)
            echo "Unknown option: $1"
            exit 1
            ;;
    esac
    shift
done

# Map style aliases
case "$STYLE" in
    h|hitch|hitchcock)  PROMPT="Edit like a Hitchcock thriller" ;;
    a|action|blockbuster) PROMPT="Hollywood action blockbuster style" ;;
    m|mtv|music)        PROMPT="Fast-paced MTV music video style" ;;
    d|doc|documentary)  PROMPT="Cinematic documentary with natural pacing" ;;
    min|minimalist|art) PROMPT="Minimalist art film with long takes" ;;
    w|wes|wes_anderson) PROMPT="Whimsical Wes Anderson symmetry" ;;
    dynamic|*)          PROMPT="Cinematic masterpiece with elegant pacing" ;;
esac

# Show banner
echo ""
echo "╔═══════════════════════════════════════════════════════════════╗"
echo "║           🎬 Fluxibri Video Editor v0.2.0                     ║"
echo "╠═══════════════════════════════════════════════════════════════╣"
echo "║  Style:    $STYLE"
echo "║  Quality:  $QUALITY"
echo "║  Prompt:   $PROMPT"
echo "╚═══════════════════════════════════════════════════════════════╝"
echo ""

# Find gallery_data directory
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

if [[ -d "$REPO_ROOT/gallery_data" ]]; then
    DATA_DIR="$REPO_ROOT/gallery_data"
elif [[ -d "./gallery_data" ]]; then
    DATA_DIR="./gallery_data"
else
    echo "❌ gallery_data directory not found!"
    echo "   Expected at: $REPO_ROOT/gallery_data"
    exit 1
fi

echo "📁 Using data from: $DATA_DIR"
echo "🔧 CPU Cores: $CPU_CORES | Parallel Jobs: $MAX_PARALLEL_JOBS"
echo ""

# Build Docker arguments
DOCKER_ARGS=(
    "docker" "run" "--rm"
    "-e" "PYTHONUNBUFFERED=1"
    "-e" "CREATIVE_PROMPT=$PROMPT"
    "-e" "STABILIZE=$STABILIZE"
    "-e" "UPSCALE=$UPSCALE"
    "-e" "ENHANCE=$ENHANCE"
    "-e" "FFMPEG_PRESET=$PRESET"
    "-e" "FFMPEG_THREADS=$THREADS"
    "-e" "PARALLEL_ENHANCE=$PARALLEL_ENHANCE"
    "-e" "MAX_PARALLEL_JOBS=$MAX_PARALLEL_JOBS"
    "-e" "NUM_VARIANTS=1"
    "-v" "$DATA_DIR/input:/data/input:ro"
    "-v" "$DATA_DIR/music:/data/music:ro"
    "-v" "$DATA_DIR/assets:/data/assets:ro"
    "-v" "$DATA_DIR/output:/data/output"
)

# Add GPU device if available (for hardware decoding)
if [[ -e /dev/dri/renderD128 ]]; then
    echo "🎮 GPU detected: Adding --device=/dev/dri for hardware acceleration"
    DOCKER_ARGS+=("--device=/dev/dri")
fi

DOCKER_ARGS+=("fluxibri-video-editor:latest")

# Run Docker container
"${DOCKER_ARGS[@]}"

echo ""
echo "✅ Done! Output saved to: $DATA_DIR/output/"
