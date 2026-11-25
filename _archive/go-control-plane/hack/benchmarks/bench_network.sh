#!/bin/bash
# Re-create the test python script
cat <<PY > test_dist.py
import time
import requests
import json

url = "http://localhost:8083/v1/chat/completions"
print(f"Benchmarking Distributed Tier: {url}")

payload = {
    "model": "distributed",
    "messages": [{"role": "user", "content": "Explain quantum entanglement in simple terms."}],
    "max_tokens": 150
}

start = time.time()
try:
    res = requests.post(url, json=payload, timeout=600)
    dur = time.time() - start
    if res.status_code == 200:
        data = res.json()
        toks = data['usage']['completion_tokens']
        print(f"Success: {toks} tokens in {dur:.2f}s ({toks/dur:.2f} T/s)")
    else:
        print(f"Failed: {res.status_code}")
except Exception as e:
    print(f"Error: {e}")
PY

# Background network monitor on the node hosting the coordinator
COORD_POD=$(kubectl get pod -n llama-box-system -l app=llama-box-distributed -o jsonpath='{.items[0].metadata.name}')
echo "Monitoring Pod: $COORD_POD"

echo "Initial Net Stats:"
kubectl exec -n llama-box-system $COORD_POD -- cat /proc/net/dev | grep eth0

echo "Starting Benchmark..."
python3 test_dist.py &
PID=$!

# Monitor loop
for i in {1..10}; do
  sleep 2
  kubectl exec -n llama-box-system $COORD_POD -- cat /proc/net/dev | grep eth0
done

wait $PID
