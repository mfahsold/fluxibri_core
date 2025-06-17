#!/usr/bin/env bash
# Run a quick vLLM benchmark with 8-bit quantisation.
# Usage: ./scripts/run_vllm_benchmark.sh <model-id>
set -euo pipefail
cd "$(dirname "$0")/.."

MODEL=${1:-mistralai/Mistral-7B-Instruct-v0.2}
QUANT=${QUANT:-awq}

if ! command -v python3 >/dev/null; then
  echo "python3 is required" >&2
  exit 1
fi

if ! python3 -m pip show vllm >/dev/null 2>&1; then
  echo "vllm is not installed. Run 'pip install \"vllm[cu118]\"' first." >&2
  exit 1
fi

python3 - "$MODEL" "$QUANT" <<'PY'
import sys, time
from vllm import LLM, SamplingParams
model = sys.argv[1]
quant = sys.argv[2]
start = time.time()
llm = LLM(model=model, quantization=quant)
load_time = time.time() - start
params = SamplingParams(max_tokens=16)
t0 = time.time()
res = llm.generate(["Benchmark"] * 2, params)
elapsed = time.time() - t0
tokens = sum(len(o.outputs[0].token_ids) for o in res)
tps = tokens / elapsed if elapsed else 0
print("Model load time: %.2f s" % load_time)
print("Tokens per second: %.2f" % tps)
print("First output:", res[0].outputs[0].text)
PY

