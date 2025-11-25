#!/bin/bash
# scripts/pulsar2_compile.sh
# Compiles Qwen3-1.7B using Axera Pulsar 2 Toolchain
# Reference: docs/general/archive/work_logs/nov_2025_sprint/2025-11-06_pulsar2-recompilation-strategy.md

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
PULSAR2_DIR="$PROJECT_ROOT/scripts/pulsar2"

MODEL_NAME="Qwen3-1.7B"
ONNX_PATH="$PROJECT_ROOT/Qwen3-1.7B/qwen3_1.7b.onnx"
OUTPUT_DIR="$PROJECT_ROOT/Qwen3-1.7B/pulsar2_output"
PULSAR2_IMAGE="axera/pulsar2:latest"

echo "========================================"
echo "Pulsar 2 Compilation Script"
echo "========================================"

# Check for Docker
if ! command -v docker &> /dev/null; then
    echo "Error: docker could not be found."
    exit 1
fi

# Pull Pulsar 2 image
echo "[1] Checking Pulsar 2 image..."
if ! docker image inspect $PULSAR2_IMAGE &> /dev/null; then
    echo "    Image not found locally. Pulling..."
    docker pull $PULSAR2_IMAGE || {
        echo "Error: Failed to pull $PULSAR2_IMAGE. Please ensure you have access or load the image manually."
        exit 1
    }
else
    echo "    Image found locally."
fi

# Check for ONNX model
if [ ! -f "$ONNX_PATH" ]; then
    echo "[2] ONNX model not found at $ONNX_PATH"
    echo "    Initiating export process..."

    # Setup Python Environment for Export
    EXPORT_VENV="$PULSAR2_DIR/venv_export"
    if [ ! -d "$EXPORT_VENV" ]; then
        echo "    Creating virtual environment for export..."
        python3 -m venv "$EXPORT_VENV"
        source "$EXPORT_VENV/bin/activate"
        pip install -r "$PULSAR2_DIR/requirements-export.txt"
    else
        source "$EXPORT_VENV/bin/activate"
    fi

    # Download Model (if not present)
    MODEL_DIR="$PROJECT_ROOT/$MODEL_NAME"
    if [ ! -f "$MODEL_DIR/config.json" ]; then
        echo "    Downloading model $MODEL_NAME..."
        huggingface-cli download Qwen/Qwen3-1.7B --local-dir "$MODEL_DIR" --local-dir-use-symlinks False
    fi

    # Run Export
    echo "    Exporting to ONNX (this may take a while)..."
    python3 "$PULSAR2_DIR/export_to_onnx.py" --model_path "$MODEL_DIR" --output "$ONNX_PATH"
    
    if [ ! -f "$ONNX_PATH" ]; then
        echo "Error: ONNX export failed."
        exit 1
    fi
    echo "    ONNX export successful."
fi

# Generate Calibration Data
echo "[3] Generating Calibration Data..."
cd "$PULSAR2_DIR"
# Use the export venv if active, or check if we need to activate it
if [ -z "${VIRTUAL_ENV:-}" ] && [ -d "venv_export" ]; then
    source "venv_export/bin/activate"
fi

if [ ! -d "calibration_data" ]; then
    python3 create_calibration_data.py || {
        echo "Error: Failed to generate calibration data."
        exit 1
    }
fi
cd "$PROJECT_ROOT"

# Create output directory
mkdir -p "$OUTPUT_DIR"

# Run Compilation
echo "[4] Running Pulsar 2 Compilation..."
docker run --rm \
    -v "$(dirname "$ONNX_PATH")":/workspace \
    -v "$PULSAR2_DIR":/config \
    -v "$OUTPUT_DIR":/output \
    $PULSAR2_IMAGE \
    pulsar2 build --input /workspace/$(basename "$ONNX_PATH") \
                  --output_dir /output \
                  --config /config/qwen3_build_config.json \
                  --target_hardware AX650 \
                  --npu_mode NPU3 \
                  --batch_size 1 \
                  --log_level INFO

echo "========================================"
echo "Compilation Complete!"
echo "Output in: $OUTPUT_DIR"
