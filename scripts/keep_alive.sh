while true; do
  kubectl scale deployment -n llama-box-system llama-box-performance --replicas=1 >/dev/null 2>&1
  sleep 5
done
