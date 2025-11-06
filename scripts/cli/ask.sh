#!/bin/bash
# Fluxibri NPU Prompt Wrapper
# Easy-to-use script to prompt the Raspberry Pi 5 NPU

set -e

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Check if query provided
if [ $# -eq 0 ]; then
    cat <<'EOF'
Usage: ./ask.sh "<query>"

Examples:
  ./ask.sh "What is Python?"
  ./ask.sh "Explain machine learning" --max-tokens 100
  ./ask.sh "Hello world" --verbose
  ./ask.sh --health     # Check NPU status

For more options, see:
  python3 cmd/npu_prompt/main.py --help
EOF
    exit 0
fi

cd "$REPO_ROOT"

# Forward all arguments to Python script
python3 "$REPO_ROOT/cmd/npu_prompt/main.py" "$@"
