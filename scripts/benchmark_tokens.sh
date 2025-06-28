#!/usr/bin/env bash
# benchmark_tokens.sh - measure per-worker throughput via gRPC
# Usage: scripts/benchmark_tokens.sh [prompt]
set -euo pipefail
cd "$(dirname "$0")/.."
PROMPT=${1:-"Benchmark"}
ORCH_HOST=${ORCHESTRATOR_HOST:-localhost}
ORCH_PORT=${ORCHESTRATOR_GRPC_PORT:-9000}
ADDR="$ORCH_HOST:$ORCH_PORT"
WORKERS=$(grep -o '^[a-zA-Z0-9_]*:' infra/nodes.yaml | sed 's/://' | grep '^worker_')
if [[ -z "$WORKERS" ]]; then
  echo "No workers found in infra/nodes.yaml" >&2
  exit 1
fi
RESULTS="worker,tokens_per_s,first_token_s,energy_mJ"
for w in $WORKERS; do
  echo "Running benchmark on $w" >&2
  ENERGY_START=0
  if [[ -r /sys/class/powercap/intel-rapl:0/energy_uj ]]; then
    ENERGY_START=$(cat /sys/class/powercap/intel-rapl:0/energy_uj)
  fi
  read TPS LATENCY <<<$(python3 - "$ADDR" "$PROMPT" <<'PY'
import sys, time, grpc
from proto.fluxibri.orchestrator import grpc_api_pb2 as pb
from proto.fluxibri.orchestrator import grpc_api_pb2_grpc as pb_grpc
addr=sys.argv[1]
prompt=sys.argv[2]
channel=grpc.insecure_channel(addr)
client=pb_grpc.LLMServiceStub(channel)
req=pb.GenerateRequest(prompt=prompt)
start=time.time()
first=None
toks=0
for resp in client.GenerateStream(req):
    if first is None:
        first=time.time()
    if resp.eos:
        break
    toks+=1
end=time.time()
lat=0 if first is None else first-start
tps=0 if end==start else toks/(end-start)
print(f"{tps:.2f} {lat:.2f}")
PY
)
  ENERGY="N/A"
  if [[ -r /sys/class/powercap/intel-rapl:0/energy_uj ]]; then
    ENERGY_END=$(cat /sys/class/powercap/intel-rapl:0/energy_uj)
    ENERGY=$(( (ENERGY_END-ENERGY_START)/1000 ))
  fi
  RESULTS+=$'\n'"$w,$TPS,$LATENCY,$ENERGY"
  sleep 1
done
printf '%s\n' "$RESULTS"
