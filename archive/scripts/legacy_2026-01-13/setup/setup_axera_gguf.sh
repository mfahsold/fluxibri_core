#!/usr/bin/env bash
# Quick setup script for Axera GGUF model integration
# Run this to prepare everything needed

set -e

echo "========================================"
echo "AXERA GGUF INTEGRATION SETUP"
echo "========================================"
echo ""

# Check Python version
echo "[1] Checking Python environment..."
python3 --version || { echo "Error: Python 3 not found"; exit 1; }

# Install required packages
echo "[2] Installing Python dependencies..."
pip install -q llama-cpp-python numpy 2>/dev/null || {
    echo "Warning: Could not install some packages"
    echo "Try: pip install llama-cpp-python numpy"
}

# Check SDK availability
echo "[3] Checking Axera SDK..."
SDK_PATH="/home/codeai/ax-llm/build/msp_3.6.2/out"
if [ -d "$SDK_PATH" ]; then
    echo "    ✓ SDK found: $SDK_PATH"
else
    echo "    ⚠ SDK not found at $SDK_PATH"
fi

# Create directories
echo "[4] Creating directories..."
mkdir -p ~/models
mkdir -p /home/codeai/fluxibri_core/logs

# Make scripts executable
echo "[5] Setting permissions..."
chmod +x /home/codeai/fluxibri_core/cmd/axera_gguf_inference.py
chmod +x /home/codeai/fluxibri_core/tests/axera_gguf_integration_test.py
chmod +x /home/codeai/fluxibri_core/examples/example_simple_inference.py
chmod +x /home/codeai/fluxibri_core/examples/example_advanced_inference.py

echo ""
echo "✅ Setup complete!"
echo ""
echo "Next steps:"
echo "  1. Download a GGUF model:"
echo "     wget -O ~/models/tinyllama.gguf \\"
echo "       'https://huggingface.co/TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF/resolve/main/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf'"
echo ""
echo "  2. Run simple inference:"
echo "     python3 /home/codeai/fluxibri_core/examples/example_simple_inference.py \\"
echo "       --model ~/models/tinyllama.gguf"
echo ""
echo "  3. Run test suite:"
echo "     python3 /home/codeai/fluxibri_core/tests/axera_gguf_integration_test.py \\"
echo "       --model ~/models/tinyllama.gguf"
echo ""
