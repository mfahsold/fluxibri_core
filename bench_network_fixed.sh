#!/bin/bash
COORD_POD=$(kubectl get pod -n llama-box-system -l tier=distributed -o jsonpath='{.items[0].metadata.name}')
echo "Monitoring Pod: $COORD_POD"

echo "Initial Net Stats:"
# Need to find the physical interface name, usually eth0 or enp* inside the container if hostNetwork is used?
# No, server deployment does NOT use hostNetwork, so it's eth0 inside the pod.
kubectl exec -n llama-box-system $COORD_POD -- cat /proc/net/dev

echo "Starting Benchmark..."
# Re-use the python script from previous step
python3 test_dist.py &
PID=$!

# Monitor loop
for i in {1..20}; do
  sleep 1
  echo "--- Tick $i ---"
  kubectl exec -n llama-box-system $COORD_POD -- cat /proc/net/dev | grep eth0
done

wait $PID
