#!/bin/bash
# Fluxibri 'ask' wrapper - Routes to Axera NPU direct inference
# Ultra-quick and dirty implementation

if [ -z "$1" ]; then
    echo "Usage: fluxibri ask \"your prompt\""
    echo "Examples:"
    echo '  fluxibri ask "What is 2+2?"'
    echo '  fluxibri ask "Explain quantum computing"'
    exit 1
fi

# Find the repo root (current directory or parent)
if [ -f "./cmd/axera_final_prompt.py" ]; then
    REPO_ROOT="."
elif [ -f "../cmd/axera_final_prompt.py" ]; then
    REPO_ROOT=".."
elif [ -d "./fluxibri_core" ]; then
    REPO_ROOT="./fluxibri_core"
else
    REPO_ROOT="/home/codeai/fluxibri_core"
fi

# Find the Python tool
PYTHON_TOOL="$REPO_ROOT/cmd/axera_final_prompt.py"
VENV_PYTHON="$REPO_ROOT/.venv/bin/python3"

if [ ! -f "$PYTHON_TOOL" ]; then
    echo "❌ Axera prompt tool not found at: $PYTHON_TOOL"
    exit 1
fi

if [ ! -f "$VENV_PYTHON" ]; then
    echo "⚠️  Python venv not found, using system python3..."
    exec python3 "$PYTHON_TOOL" "$@"
else
    exec "$VENV_PYTHON" "$PYTHON_TOOL" "$@"
fi
