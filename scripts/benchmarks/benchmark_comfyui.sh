#!/bin/bash
set -e

# ComfyUI Benchmark Script
# Tests KEDA autoscaling with realistic image generation workflows

# DNS-first pattern: Load from .env if available
if [ -f "$(dirname "$0")/../../.env" ]; then
    source "$(dirname "$0")/../../.env" 2>/dev/null || true
fi

# Use K3S_CONTROL_PLANE_IP or KUBEAI_ENDPOINT host, fallback to default
COMFYUI_HOST="${COMFYUI_HOST:-${K3S_CONTROL_PLANE_IP:-192.168.1.12}}"
COMFYUI_URL="http://${COMFYUI_HOST}/"
OUTPUT_DIR="/home/codeai/fluxibri_core/benchmark_results/comfyui"
LOG_FILE="${OUTPUT_DIR}/logs/benchmark_$(date +%Y%m%d_%H%M%S).log"

# Test scenarios
declare -A PROMPTS=(
    ["landscape"]="Beautiful mountain landscape at sunset, photorealistic, 4k, detailed"
    ["portrait"]="Professional portrait of a person, studio lighting, high detail"
    ["abstract"]="Abstract colorful geometric patterns, vibrant colors, modern art"
    ["architecture"]="Modern futuristic architecture, glass and steel, cityscape"
    ["nature"]="Dense tropical rainforest, sunlight filtering through canopy, wildlife"
)

echo "═══════════════════════════════════════════════════════════════════════════"
echo "  ComfyUI KEDA Autoscaling Benchmark"
echo "═══════════════════════════════════════════════════════════════════════════"
echo ""
echo "Target: ${COMFYUI_URL}"
echo "Output: ${OUTPUT_DIR}"
echo "Log:    ${LOG_FILE}"
echo ""

# Function to log with timestamp
log() {
    echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*" | tee -a "${LOG_FILE}"
}

# Function to check if ComfyUI is ready
wait_for_comfyui() {
    log "Waiting for ComfyUI to become ready..."
    local max_attempts=60
    local attempt=0
    
    while [ $attempt -lt $max_attempts ]; do
        if curl -s -o /dev/null -w "%{http_code}" -H "Host: comfyui.fluxibri.lan" "${COMFYUI_URL}" | grep -q "200"; then
            log "✅ ComfyUI is ready!"
            return 0
        fi
        
        attempt=$((attempt + 1))
        if [ $((attempt % 10)) -eq 0 ]; then
            log "  Still waiting... (${attempt}/${max_attempts})"
        fi
        sleep 2
    done
    
    log "❌ ComfyUI did not become ready after ${max_attempts} attempts"
    return 1
}

# Function to trigger scale-up if needed
ensure_comfyui_running() {
    local pod_count=$(kubectl get pods -n kubeai-system -l app=comfyui --no-headers 2>/dev/null | wc -l)
    
    if [ "$pod_count" -eq 0 ]; then
        log "Pod count is 0, triggering scale-up..."
        curl -s -H "Host: comfyui.fluxibri.lan" "${COMFYUI_URL}" > /dev/null || true
        log "Scale-up triggered, waiting for pod..."
        kubectl wait --for=condition=Ready pod -l app=comfyui -n kubeai-system --timeout=300s 2>&1 | tee -a "${LOG_FILE}"
    else
        log "ComfyUI pod already running (count: ${pod_count})"
    fi
    
    wait_for_comfyui
}

# Function to generate image using ComfyUI API
generate_image() {
    local prompt="$1"
    local output_file="$2"
    local workflow_name="$3"
    
    log "Generating image: ${workflow_name}"
    log "  Prompt: ${prompt}"
    
    # Create a simple text-to-image workflow JSON
    # Note: This is a simplified example - real ComfyUI uses complex node graphs
    local workflow=$(cat <<EOF
{
    "prompt": {
        "3": {
            "class_type": "KSampler",
            "inputs": {
                "seed": $(date +%s),
                "steps": 20,
                "cfg": 8.0,
                "sampler_name": "euler",
                "scheduler": "normal",
                "denoise": 1.0,
                "model": ["4", 0],
                "positive": ["6", 0],
                "negative": ["7", 0],
                "latent_image": ["5", 0]
            }
        },
        "4": {
            "class_type": "CheckpointLoaderSimple",
            "inputs": {
                "ckpt_name": "sd_xl_base_1.0.safetensors"
            }
        },
        "5": {
            "class_type": "EmptyLatentImage",
            "inputs": {
                "width": 1024,
                "height": 1024,
                "batch_size": 1
            }
        },
        "6": {
            "class_type": "CLIPTextEncode",
            "inputs": {
                "text": "${prompt}",
                "clip": ["4", 1]
            }
        },
        "7": {
            "class_type": "CLIPTextEncode",
            "inputs": {
                "text": "low quality, blurry, distorted",
                "clip": ["4", 1]
            }
        },
        "8": {
            "class_type": "VAEDecode",
            "inputs": {
                "samples": ["3", 0],
                "vae": ["4", 2]
            }
        },
        "9": {
            "class_type": "SaveImage",
            "inputs": {
                "filename_prefix": "ComfyUI",
                "images": ["8", 0]
            }
        }
    }
}
EOF
)
    
    local start_time=$(date +%s)
    
    # Send workflow to ComfyUI API
    local response=$(curl -s -X POST \
        -H "Host: comfyui.fluxibri.lan" \
        -H "Content-Type: application/json" \
        -d "${workflow}" \
        "${COMFYUI_URL}prompt" 2>&1 || echo "CURL_ERROR")
    
    local end_time=$(date +%s)
    local duration=$((end_time - start_time))
    
    if echo "$response" | grep -q "CURL_ERROR\|error\|Error"; then
        log "  ❌ Generation failed (${duration}s)"
        log "  Response: ${response}"
        return 1
    else
        log "  ✅ Generation completed (${duration}s)"
        # For this benchmark, we'll create a placeholder since we don't have direct image download
        echo "Generated at: $(date)" > "${output_file}.txt"
        echo "Prompt: ${prompt}" >> "${output_file}.txt"
        echo "Duration: ${duration}s" >> "${output_file}.txt"
        return 0
    fi
}

# Main benchmark flow
log "═══════════════════════════════════════════════════════════════════════════"
log "Starting ComfyUI Benchmark"
log "═══════════════════════════════════════════════════════════════════════════"
log ""

# Check initial pod status
log "Step 1: Check initial pod status"
INITIAL_POD_COUNT=$(kubectl get pods -n kubeai-system -l app=comfyui --no-headers 2>/dev/null | wc -l)
log "Initial pod count: ${INITIAL_POD_COUNT}"
log ""

# Ensure ComfyUI is running
log "Step 2: Ensure ComfyUI is running"
ensure_comfyui_running
log ""

# Run benchmark tests
log "Step 3: Run benchmark image generation tests"
test_count=0
success_count=0

for workflow in "${!PROMPTS[@]}"; do
    test_count=$((test_count + 1))
    prompt="${PROMPTS[$workflow]}"
    output_file="${OUTPUT_DIR}/images/${workflow}_$(date +%Y%m%d_%H%M%S)"
    
    if generate_image "${prompt}" "${output_file}" "${workflow}"; then
        success_count=$((success_count + 1))
    fi
    
    # Small delay between requests
    sleep 5
done

log ""
log "═══════════════════════════════════════════════════════════════════════════"
log "Benchmark Results Summary"
log "═══════════════════════════════════════════════════════════════════════════"
log "Total tests: ${test_count}"
log "Successful: ${success_count}"
log "Failed: $((test_count - success_count))"
log "Success rate: $(( success_count * 100 / test_count ))%"
log ""

# Show pod metrics
log "Step 4: Pod metrics"
kubectl get pods -n kubeai-system -l app=comfyui -o wide 2>&1 | tee -a "${LOG_FILE}"
log ""

# Show KEDA metrics
log "Step 5: KEDA autoscaling metrics"
kubectl get httpscaledobject -n kubeai-system comfyui-http-scaler 2>&1 | tee -a "${LOG_FILE}"
kubectl get scaledobject -n kubeai-system comfyui-http-scaler -o json 2>/dev/null | jq '.status | {lastActiveTime, currentMetrics: .externalMetricNames}' | tee -a "${LOG_FILE}"
log ""

log "Benchmark completed! Results saved to: ${OUTPUT_DIR}"
log "Log file: ${LOG_FILE}"
