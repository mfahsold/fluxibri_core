#!/usr/bin/env bash
# =============================================================================
# Fluxibri Video Editor - GPU Capability Check Script
# =============================================================================
# 
# Prüft die verfügbare GPU-Hardware und Video-Encoding-Fähigkeiten.
# Gibt Empfehlungen für optimale FFmpeg-Parameter.
#
# Usage: ./check_gpu.sh [--json]
#
# =============================================================================

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

JSON_OUTPUT=false
if [[ "${1:-}" == "--json" ]]; then
    JSON_OUTPUT=true
fi

# Results storage
GPU_NAME="CPU only"
VULKAN_AVAILABLE=false
VAAPI_AVAILABLE=false
V4L2_AVAILABLE=false
HW_DECODE=false
HW_ENCODE=false
RECOMMENDED_ENCODER="libx264"
RECOMMENDED_HWACCEL=""
CPU_CORES=$(nproc)

log() {
    if [[ "$JSON_OUTPUT" == "false" ]]; then
        echo -e "$1"
    fi
}

# =============================================================================
# Check DRI Devices
# =============================================================================
check_dri() {
    log "${BLUE}=== DRI Devices ===${NC}"
    if [[ -d /dev/dri ]]; then
        local devices=$(ls /dev/dri/ 2>/dev/null | tr '\n' ' ')
        log "   Found: $devices"
        if [[ -e /dev/dri/renderD128 ]] || [[ -e /dev/dri/card0 ]] || [[ -e /dev/dri/card1 ]]; then
            return 0
        fi
    fi
    log "   ${RED}No DRI devices found${NC}"
    return 1
}

# =============================================================================
# Check Vulkan
# =============================================================================
check_vulkan() {
    log ""
    log "${BLUE}=== Vulkan Check ===${NC}"
    
    if ! command -v vulkaninfo &> /dev/null; then
        log "   ${YELLOW}vulkaninfo not installed (apt install vulkan-tools)${NC}"
        return 1
    fi
    
    local vulkan_info=$(vulkaninfo --summary 2>&1)
    
    # Extract GPU name
    local gpu_line=$(echo "$vulkan_info" | grep -E "deviceName\s*=" | head -1)
    if [[ -n "$gpu_line" ]]; then
        GPU_NAME=$(echo "$gpu_line" | sed 's/.*=\s*//' | xargs)
        log "   ${GREEN}✅ GPU: $GPU_NAME${NC}"
        VULKAN_AVAILABLE=true
    else
        log "   ${RED}No Vulkan GPU found${NC}"
        return 1
    fi
    
    # Check for Video Extensions
    local video_encode=$(vulkaninfo 2>&1 | grep -i "VIDEO_ENCODE" | head -1)
    local video_decode=$(vulkaninfo 2>&1 | grep -i "VIDEO_DECODE" | head -1)
    
    if [[ -n "$video_decode" ]]; then
        log "   ${GREEN}✅ Vulkan Video Decode: Available${NC}"
        HW_DECODE=true
        RECOMMENDED_HWACCEL="vulkan"
    fi
    
    if [[ -n "$video_encode" ]]; then
        log "   ${GREEN}✅ Vulkan Video Encode: Available${NC}"
        HW_ENCODE=true
        RECOMMENDED_ENCODER="h264_vulkan"
    else
        log "   ${YELLOW}⚠️ Vulkan Video Encode: NOT available${NC}"
    fi
}

# =============================================================================
# Check VAAPI
# =============================================================================
check_vaapi() {
    log ""
    log "${BLUE}=== VAAPI Check ===${NC}"
    
    if ! command -v vainfo &> /dev/null; then
        log "   ${YELLOW}vainfo not installed (apt install vainfo)${NC}"
        return 1
    fi
    
    local vainfo_output=$(vainfo 2>&1)
    
    if echo "$vainfo_output" | grep -q "vaInitialize failed"; then
        log "   ${YELLOW}⚠️ VAAPI: Not supported on this GPU${NC}"
        return 1
    fi
    
    VAAPI_AVAILABLE=true
    log "   ${GREEN}✅ VAAPI: Available${NC}"
    
    # Check for H.264 encode
    if echo "$vainfo_output" | grep -qi "VAProfileH264.*VAEntrypointEncSlice"; then
        HW_ENCODE=true
        RECOMMENDED_ENCODER="h264_vaapi"
        log "   ${GREEN}✅ H.264 Encoding: Available${NC}"
    fi
}

# =============================================================================
# Check V4L2 (ARM Hardware Encoders)
# =============================================================================
check_v4l2() {
    log ""
    log "${BLUE}=== V4L2 Check ===${NC}"
    
    # Test with FFmpeg
    local test_result=$(ffmpeg -y -f lavfi -i color=c=black:s=64x64:d=0.1 -c:v h264_v4l2m2m -f null - 2>&1)
    
    if echo "$test_result" | grep -qi "Unknown encoder\|not found\|error"; then
        log "   ${YELLOW}⚠️ V4L2 mem2mem: Not available${NC}"
        return 1
    fi
    
    V4L2_AVAILABLE=true
    HW_ENCODE=true
    RECOMMENDED_ENCODER="h264_v4l2m2m"
    log "   ${GREEN}✅ V4L2 mem2mem: Available${NC}"
}

# =============================================================================
# CPU Info
# =============================================================================
check_cpu() {
    log ""
    log "${BLUE}=== CPU Info ===${NC}"
    
    local cpu_model=$(grep "model name" /proc/cpuinfo 2>/dev/null | head -1 | cut -d: -f2 | xargs)
    if [[ -z "$cpu_model" ]]; then
        # ARM CPUs often don't have model name
        cpu_model="ARM64 $(grep "CPU implementer" /proc/cpuinfo | head -1 | cut -d: -f2 | xargs)"
    fi
    
    log "   CPU: $cpu_model"
    log "   Cores: $CPU_CORES"
    
    # Check for NEON (ARM SIMD)
    if grep -q "asimd" /proc/cpuinfo 2>/dev/null; then
        log "   ${GREEN}✅ NEON SIMD: Available (fast video processing)${NC}"
    fi
}

# =============================================================================
# FFmpeg Capabilities
# =============================================================================
check_ffmpeg() {
    log ""
    log "${BLUE}=== FFmpeg Encoders ===${NC}"
    
    local encoders=$(ffmpeg -encoders 2>&1 | grep -E "h264|hevc|av1" | grep -v "^ ")
    log "$encoders"
}

# =============================================================================
# Recommendations
# =============================================================================
print_recommendations() {
    log ""
    log "${BLUE}============================================${NC}"
    log "${GREEN}RECOMMENDATIONS FOR FLUXIBRI VIDEO EDITOR${NC}"
    log "${BLUE}============================================${NC}"
    log ""
    log "GPU: $GPU_NAME"
    log "CPU Cores: $CPU_CORES"
    log ""
    
    if [[ "$HW_ENCODE" == "true" ]]; then
        log "${GREEN}✅ Hardware Encoding Available${NC}"
        log "   Recommended Encoder: $RECOMMENDED_ENCODER"
    else
        log "${YELLOW}⚠️ Hardware Encoding NOT Available${NC}"
        log "   Using CPU encoding with libx264"
        log "   Recommended: PARALLEL_ENHANCE=true MAX_PARALLEL_JOBS=$((CPU_CORES - 2))"
    fi
    
    if [[ "$HW_DECODE" == "true" ]]; then
        log "${GREEN}✅ Hardware Decoding Available${NC}"
        log "   Add: -hwaccel $RECOMMENDED_HWACCEL"
    fi
    
    log ""
    log "${BLUE}=== Optimal Docker Run Command ===${NC}"
    log ""
    
    if [[ -e /dev/dri/renderD128 ]]; then
        echo 'docker run --rm \'
        echo '  --device=/dev/dri \'
        echo '  -e FFMPEG_THREADS=0 \'
        echo '  -e FFMPEG_PRESET=medium \'
        echo "  -e PARALLEL_ENHANCE=true \\"
        echo "  -e MAX_PARALLEL_JOBS=$((CPU_CORES - 2)) \\"
        echo '  -e ENHANCE=true \'
        echo '  -v $(pwd)/gallery_data:/data \'
        echo '  fluxibri-video-editor:latest'
    else
        echo 'docker run --rm \'
        echo '  -e FFMPEG_THREADS=0 \'
        echo '  -e FFMPEG_PRESET=medium \'
        echo "  -e PARALLEL_ENHANCE=true \\"
        echo "  -e MAX_PARALLEL_JOBS=$((CPU_CORES - 2)) \\"
        echo '  -e ENHANCE=true \'
        echo '  -v $(pwd)/gallery_data:/data \'
        echo '  fluxibri-video-editor:latest'
    fi
}

# =============================================================================
# JSON Output
# =============================================================================
print_json() {
    cat <<EOF
{
  "gpu": {
    "name": "$GPU_NAME",
    "vulkan_available": $VULKAN_AVAILABLE,
    "vaapi_available": $VAAPI_AVAILABLE,
    "v4l2_available": $V4L2_AVAILABLE,
    "hw_decode": $HW_DECODE,
    "hw_encode": $HW_ENCODE
  },
  "cpu": {
    "cores": $CPU_CORES
  },
  "recommendations": {
    "encoder": "$RECOMMENDED_ENCODER",
    "hwaccel": "$RECOMMENDED_HWACCEL",
    "parallel_jobs": $((CPU_CORES - 2)),
    "use_gpu_device": $(if [[ -e /dev/dri/renderD128 ]]; then echo "true"; else echo "false"; fi)
  }
}
EOF
}

# =============================================================================
# Main
# =============================================================================
main() {
    log "${GREEN}🔍 Fluxibri Video Editor - GPU Capability Check${NC}"
    log ""
    
    check_dri || true
    check_vulkan || true
    check_vaapi || true
    check_v4l2 || true
    check_cpu
    check_ffmpeg
    
    if [[ "$JSON_OUTPUT" == "true" ]]; then
        print_json
    else
        print_recommendations
    fi
}

main "$@"
