#!/usr/bin/env bash
# scripts/requantize_for_vulkan.sh
# Requantizes models from Q4_K_M to Q4_0 for Vulkan compatibility on ARM64/Adreno
#
# Usage:
#   ./scripts/requantize_for_vulkan.sh [--format Q4_0|Q8_0|F16] [--models-dir /path/to/models]
#
# Background:
# llama.cpp's Vulkan backend on ARM64/Adreno GPUs cannot use q4_K quantized tensors
# with Vulkan_Host buffer type, causing all layers to fall back to CPU.
# Q4_0, Q8_0, and F16 formats are compatible with Vulkan on ARM64.

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Default configuration
TARGET_FORMAT="${TARGET_FORMAT:-Q4_0}"
MODELS_DIR="${MODELS_DIR:-/models}"
LLAMA_QUANTIZE_BIN="${LLAMA_QUANTIZE_BIN:-third_party/llama.cpp/build/arm64/bin/llama-quantize}"
BACKUP_DIR="${MODELS_DIR}/.backups"
DRY_RUN="${DRY_RUN:-0}"

# Parse command line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        --format)
            TARGET_FORMAT="$2"
            shift 2
            ;;
        --models-dir)
            MODELS_DIR="$2"
            shift 2
            ;;
        --dry-run)
            DRY_RUN=1
            shift
            ;;
        --help)
            cat <<EOF
Usage: $0 [OPTIONS]

Requantizes GGUF models for Vulkan compatibility on ARM64/Adreno GPUs.

OPTIONS:
    --format FORMAT       Target quantization format (Q4_0, Q8_0, or F16)
                         Default: Q4_0
    --models-dir PATH    Directory containing .gguf models
                         Default: /models
    --dry-run            Show what would be done without doing it
    --help               Show this help message

ENVIRONMENT VARIABLES:
    TARGET_FORMAT        Same as --format
    MODELS_DIR          Same as --models-dir
    DRY_RUN             Set to 1 for dry-run mode

QUANTIZATION FORMATS:
    Q4_0    4-bit quantization (recommended)
            - Works with Vulkan on ARM64
            - ~10% larger than Q4_K_M
            - Minimal quality loss
            - Expected speed: ~2-3x CPU baseline

    Q8_0    8-bit quantization (better quality)
            - Works with Vulkan on ARM64
            - ~2x larger than Q4_K_M
            - Better quality than Q4_0
            - Expected speed: ~2-3x CPU baseline

    F16     16-bit float (maximum compatibility)
            - Guaranteed Vulkan support
            - ~4x larger than Q4_K_M
            - Full precision
            - Expected speed: ~2-3x CPU baseline

EXAMPLES:
    # Convert all models to Q4_0 (default)
    ./scripts/requantize_for_vulkan.sh

    # Convert to Q8_0 for better quality
    ./scripts/requantize_for_vulkan.sh --format Q8_0

    # Dry run to see what would happen
    ./scripts/requantize_for_vulkan.sh --dry-run

    # Custom models directory
    ./scripts/requantize_for_vulkan.sh --models-dir /mnt/models

REFERENCES:
    - https://github.com/ggml-org/llama.cpp/discussions/8273
    - docs/technical/guides/GPU_Acceleration_ARM64.md

EOF
            exit 0
            ;;
        *)
            echo -e "${RED}✗ Unknown option: $1${NC}"
            echo "Use --help for usage information"
            exit 1
            ;;
    esac
done

# Recalculate BACKUP_DIR after parsing --models-dir
BACKUP_DIR="${MODELS_DIR}/.backups"

# Validate target format
case "$TARGET_FORMAT" in
    Q4_0|Q8_0|F16)
        ;;
    *)
        echo -e "${RED}✗ Invalid format: $TARGET_FORMAT${NC}"
        echo "Valid formats: Q4_0, Q8_0, F16"
        exit 1
        ;;
esac

# Print configuration
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${BLUE}  Vulkan-Compatible Model Requantization${NC}"
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${YELLOW}Configuration:${NC}"
echo -e "  Target Format: ${GREEN}${TARGET_FORMAT}${NC}"
echo -e "  Models Dir:    ${GREEN}${MODELS_DIR}${NC}"
echo -e "  Quantizer:     ${GREEN}${LLAMA_QUANTIZE_BIN}${NC}"
echo -e "  Backup Dir:    ${GREEN}${BACKUP_DIR}${NC}"
echo -e "  Dry Run:       ${GREEN}${DRY_RUN}${NC}"
echo ""

# Check if llama-quantize exists
if [[ ! -f "$LLAMA_QUANTIZE_BIN" ]]; then
    echo -e "${RED}✗ llama-quantize not found at: ${LLAMA_QUANTIZE_BIN}${NC}"
    echo -e "${YELLOW}▶ Building llama.cpp...${NC}"
    
    if [[ $DRY_RUN -eq 0 ]]; then
        ./scripts/bootstrap/setup_llama_cpp.sh
    else
        echo -e "${BLUE}  [DRY RUN] Would run: ./scripts/bootstrap/setup_llama_cpp.sh${NC}"
    fi
    
    if [[ ! -f "$LLAMA_QUANTIZE_BIN" ]]; then
        echo -e "${RED}✗ Failed to build llama-quantize${NC}"
        exit 1
    fi
fi

# Check if models directory exists
if [[ ! -d "$MODELS_DIR" ]]; then
    echo -e "${RED}✗ Models directory not found: ${MODELS_DIR}${NC}"
    exit 1
fi

# Create backup directory
if [[ $DRY_RUN -eq 0 ]]; then
    mkdir -p "$BACKUP_DIR"
else
    echo -e "${BLUE}  [DRY RUN] Would create: ${BACKUP_DIR}${NC}"
fi

# Find all Q4_K_M models (recursively search subdirectories)
echo -e "${YELLOW}▶ Scanning for Q4_K_M models...${NC}"
mapfile -t models < <(find "$MODELS_DIR" -type f \( -name "*Q4_K_M*.gguf" -o -name "*q4_k_m*.gguf" \))

if [[ ${#models[@]} -eq 0 ]]; then
    echo -e "${YELLOW}⚠️  No Q4_K_M models found in ${MODELS_DIR}${NC}"
    echo -e "${YELLOW}▶ Scanning for any .gguf models to requantize...${NC}"
    mapfile -t models < <(find "$MODELS_DIR" -type f -name "*.gguf" ! -name "*${TARGET_FORMAT}*.gguf")
fi

if [[ ${#models[@]} -eq 0 ]]; then
    echo -e "${YELLOW}⚠️  No models found to requantize${NC}"
    exit 0
fi

echo -e "${GREEN}✓ Found ${#models[@]} model(s) to requantize${NC}"
echo ""

# Requantize each model
SUCCESS_COUNT=0
SKIP_COUNT=0
FAIL_COUNT=0

for model_path in "${models[@]}"; do
    model_name=$(basename "$model_path")
    model_dir=$(dirname "$model_path")
    model_base="${model_name%.gguf}"
    
    # Determine output filename
    if [[ "$model_base" =~ (Q4_K_M|q4_k_m) ]]; then
        # Replace Q4_K_M with target format
        output_base="${model_base//Q4_K_M/${TARGET_FORMAT}}"
        output_base="${output_base//q4_k_m/${TARGET_FORMAT}}"
    else
        # Append target format
        output_base="${model_base}-${TARGET_FORMAT}"
    fi
    output_path="${model_dir}/${output_base}.gguf"
    backup_path="${MODELS_DIR}/.backups/${model_name}"
    
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${YELLOW}Processing: ${model_name}${NC}"
    echo -e "  Input:  ${model_path}"
    echo -e "  Output: ${output_path}"
    echo -e "  Backup: ${backup_path}"
    
    # Check if output already exists
    if [[ -f "$output_path" ]]; then
        echo -e "${YELLOW}⚠️  Output file already exists: ${output_path}${NC}"
        echo -e "${YELLOW}   Skipping...${NC}"
        SKIP_COUNT=$((SKIP_COUNT + 1))
        continue
    fi
    
    # Get input file size
    input_size=$(du -h "$model_path" | cut -f1)
    echo -e "  Input size: ${input_size}"
    
    if [[ $DRY_RUN -eq 1 ]]; then
        echo -e "${BLUE}  [DRY RUN] Would run:${NC}"
        echo -e "${BLUE}    ${LLAMA_QUANTIZE_BIN} --allow-requantize \\${NC}"
        echo -e "${BLUE}      \"${model_path}\" \\${NC}"
        echo -e "${BLUE}      \"${output_path}\" \\${NC}"
        echo -e "${BLUE}      ${TARGET_FORMAT}${NC}"
        SUCCESS_COUNT=$((SUCCESS_COUNT + 1))
        continue
    fi
    
    # Run quantization
    echo -e "${YELLOW}▶ Requantizing to ${TARGET_FORMAT}...${NC}"
    
    if "$LLAMA_QUANTIZE_BIN" --allow-requantize "$model_path" "$output_path" "$TARGET_FORMAT" 2>&1 | tee -a "logs/requantize_${model_base}.log"; then
        # Get output file size
        output_size=$(du -h "$output_path" | cut -f1)
        echo -e "${GREEN}✓ Successfully requantized to ${TARGET_FORMAT}${NC}"
        echo -e "  Output size: ${output_size}"
        
        # Move original to backup
        echo -e "${YELLOW}▶ Backing up original model...${NC}"
        if mv "$model_path" "$backup_path"; then
            echo -e "${GREEN}✓ Original backed up to: ${backup_path}${NC}"
        else
            echo -e "${RED}✗ Failed to backup original${NC}"
        fi
        
        SUCCESS_COUNT=$((SUCCESS_COUNT + 1))
    else
        echo -e "${RED}✗ Quantization failed${NC}"
        echo -e "${RED}  See logs/requantize_${model_base}.log for details${NC}"
        FAIL_COUNT=$((FAIL_COUNT + 1))
    fi
    
    echo ""
done

# Summary
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "${BLUE}  Summary${NC}"
echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
echo -e "  ${GREEN}Success: ${SUCCESS_COUNT}${NC}"
echo -e "  ${YELLOW}Skipped: ${SKIP_COUNT}${NC}"
echo -e "  ${RED}Failed:  ${FAIL_COUNT}${NC}"
echo -e "  ${BLUE}Total:   ${#models[@]}${NC}"
echo ""

if [[ $SUCCESS_COUNT -gt 0 ]] && [[ $DRY_RUN -eq 0 ]]; then
    echo -e "${GREEN}✓ Requantization complete!${NC}"
    echo ""
    echo -e "${YELLOW}Next steps:${NC}"
    echo -e "  1. Rebuild workers:  ${BLUE}./scripts/quickstart.sh --force-build --prebuild-all${NC}"
    echo -e "  2. Restart stack:    ${BLUE}./fluxibri down && ./fluxibri up${NC}"
    echo -e "  3. Test inference:   ${BLUE}./fluxibri ask \"What is 2+2?\"${NC}"
    echo ""
    echo -e "${YELLOW}Expected results:${NC}"
    echo -e "  - Logs should show: ${GREEN}offloaded 31/31 layers to GPU${NC}"
    echo -e "  - Speed: ${GREEN}~2-3× faster than CPU baseline${NC}"
    echo -e "  - Answers: ${GREEN}Correct and coherent${NC}"
    echo ""
    echo -e "${YELLOW}Original models backed up to: ${BACKUP_DIR}${NC}"
    echo -e "${YELLOW}To restore, run: mv ${BACKUP_DIR}/* ${MODELS_DIR}/${NC}"
elif [[ $DRY_RUN -eq 1 ]]; then
    echo -e "${BLUE}[DRY RUN] No changes made${NC}"
    echo -e "${YELLOW}Run without --dry-run to proceed${NC}"
fi

exit 0
