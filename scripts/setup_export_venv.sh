#!/usr/bin/env bash
# Setup virtual environment for ONNX export dependencies
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
VENV_DIR="$REPO_ROOT/.venv-export"

echo "Creating virtual environment for ONNX export..."

# Create venv if it doesn't exist
if [[ ! -d "$VENV_DIR" ]]; then
    python3 -m venv "$VENV_DIR"
    echo "✅ Virtual environment created: $VENV_DIR"
else
    echo "ℹ️  Virtual environment already exists: $VENV_DIR"
fi

# Activate and install dependencies
source "$VENV_DIR/bin/activate"

echo "Installing export dependencies..."
pip install --upgrade pip
pip install -r "$SCRIPT_DIR/requirements-export.txt"

# Provide quick feedback when authentication is missing.
if [[ -z "${HF_TOKEN:-}" && -z "${HUGGINGFACE_TOKEN:-}" ]]; then
    echo "WARNING: HF_TOKEN/HUGGINGFACE_TOKEN environment variables are not set."
    echo "         Export your token (export HF_TOKEN=hf_xxx) before running the exporter."
fi

if command -v huggingface-cli >/dev/null 2>&1; then
    if ! huggingface-cli whoami >/dev/null 2>&1; then
        echo "WARNING: 'huggingface-cli whoami' failed. Run 'huggingface-cli login' to authenticate before exporting."
    fi
fi

echo ""
echo "✅ Setup complete!"
echo ""
echo "To use the export script:"
echo "  source .venv-export/bin/activate"
echo "  python scripts/export_perceiver_onnx.py --quantize --validate"
echo ""
echo "Or run directly:"
echo "  .venv-export/bin/python scripts/export_perceiver_onnx.py --quantize --validate"
