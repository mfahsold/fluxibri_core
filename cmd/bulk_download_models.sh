#!/bin/bash

# Bulk Model Downloader for Fluxibri
# Downloads multiple models with progress bars and auto-resume

set -e  # Exit on error

OUTPUT_DIR="${1:-$HOME/fluxibri_models}"
mkdir -p "$OUTPUT_DIR"

# Color codes for output
CYAN='\033[0;36m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${CYAN}╔════════════════════════════════════════════════════════════════╗${NC}"
echo -e "${CYAN}║         🤗 BULK MODEL DOWNLOADER FOR FLUXIBRI                 ║${NC}"
echo -e "${CYAN}╚════════════════════════════════════════════════════════════════╝${NC}"
echo ""

# Define models to download
# Format: REPO_ID|FILENAME|DESCRIPTION|SIZE
MODELS=(
    "TheBloke/SmolLM2-360M-Instruct-GGUF|smollm2-360m-instruct.Q4_K_M.gguf|SmolLM2 360M (Fast)|150MB"
    "teknium/OpenHermes-2.5-Mistral-7B-GGUF|OpenHermes-2.5-Mistral-7B.Q4_K_M.gguf|OpenHermes 7B (Quality)|4GB"
    "TheBloke/neural-chat-7B-v3-1-GGUF|neural-chat-7b-v3-1.Q4_K_M.gguf|Neural Chat 7B|4GB"
    "Qwen/Qwen2.5-1.5B-Instruct-GGUF|qwen2.5-1.5b-instruct-q4_k_m.gguf|Qwen2.5 1.5B|600MB"
    "TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF|tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf|TinyLlama 1.1B (Ultra-Fast)|400MB"
)

echo -e "${YELLOW}Available models:${NC}"
for i in "${!MODELS[@]}"; do
    IFS='|' read -r repo filename desc size <<< "${MODELS[$i]}"
    echo "  [$((i+1))] $desc ($size)"
done

echo ""
echo -e "${YELLOW}Which models would you like to download? (comma-separated list, e.g., 1,2,4)${NC}"
echo -e "${YELLOW}Press Enter to download ALL, or 'q' to quit:${NC}"
read -r choice

if [ "$choice" = "q" ]; then
    echo "Cancelled."
    exit 0
fi

# Determine which models to download
if [ -z "$choice" ]; then
    # Download all
    INDICES=($(seq 0 $((${#MODELS[@]} - 1))))
else
    # Parse comma-separated list
    IFS=',' read -ra INDICES <<< "$choice"
    # Convert to 0-based indices
    for i in "${!INDICES[@]}"; do
        INDICES[$i]=$((INDICES[$i] - 1))
    done
fi

echo ""
echo -e "${GREEN}Starting bulk download to: $OUTPUT_DIR${NC}"
echo ""

TOTAL_MODELS=${#INDICES[@]}
DOWNLOADED=0
SKIPPED=0

for idx in "${INDICES[@]}"; do
    if [ "$idx" -lt 0 ] || [ "$idx" -ge "${#MODELS[@]}" ]; then
        continue
    fi
    
    IFS='|' read -r repo filename desc size <<< "${MODELS[$idx]}"
    output_file="$OUTPUT_DIR/$filename"
    
    echo -e "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${CYAN}Downloading: $desc${NC}"
    echo "  Repository: $repo"
    echo "  Filename:   $filename"
    echo "  Expected:   $size"
    echo ""
    
    if [ -f "$output_file" ]; then
        size_mb=$(du -m "$output_file" | cut -f1)
        echo -e "${YELLOW}⚠️  File already exists ($size_mb MB)${NC}"
        echo -e "${YELLOW}Resuming download...${NC}"
    fi
    
    # Download with curl - follows redirects, shows progress, auto-resumes
    if curl -f \
        --location \
        --progress-bar \
        --continue-at - \
        --max-time 600 \
        --connect-timeout 30 \
        --retry 3 \
        "https://huggingface.co/$repo/resolve/main/$filename" \
        -o "$output_file" \
        2>/dev/null
    then
        file_size=$(ls -lh "$output_file" | awk '{print $5}')
        echo -e "${GREEN}✅ Downloaded successfully ($file_size)${NC}"
        ((DOWNLOADED++))
    else
        echo -e "${YELLOW}⚠️  Download failed or interrupted${NC}"
        echo "   Tip: Run this script again to resume"
        ((SKIPPED++))
    fi
    
    echo ""
done

echo ""
echo -e "${CYAN}╔════════════════════════════════════════════════════════════════╗${NC}"
echo -e "${CYAN}║                    📊 DOWNLOAD SUMMARY                        ║${NC}"
echo -e "${CYAN}╚════════════════════════════════════════════════════════════════╝${NC}"

echo -e "${GREEN}Downloaded:  $DOWNLOADED/${TOTAL_MODELS}${NC}"
[ "$SKIPPED" -gt 0 ] && echo -e "${YELLOW}Skipped/Failed: $SKIPPED${NC}"

echo ""
echo "Models in $OUTPUT_DIR:"
ls -lh "$OUTPUT_DIR"/*.gguf 2>/dev/null | awk '{print "  ✓ " $9 " (" $5 ")"}'

echo ""
echo -e "${GREEN}Next steps:${NC}"
echo "  1. Start inference server:"
echo "     python3 cmd/real_inference_server/server.py --port 8888 --type llamacpp --model ~/fluxibri_models/<MODEL>.gguf"
echo ""
echo "  2. Test with prompt tool:"
echo "     ./ask.sh \"your prompt here\""
echo ""
