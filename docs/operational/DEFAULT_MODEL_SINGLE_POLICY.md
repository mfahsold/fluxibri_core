---
title: "Single Default Model Policy"
summary: Present a single model to users while the cluster intelligently routes inference requests across available hardware.
updated: 2025-11-15
---

This policy describes how to present a single model choice in the Open WebUI while ensuring the cluster uses available resources (Pi 5s and Jetson Nano) effectively.

Goals:
- Keep the Open WebUI simple (one model option for users)
- Allow KubeAI to manage resource allocation and placement across nodes (Pi 5 + Jetson Nano)
- Use `pi5-cpu` resource profile for Pi 5 replicas, `jetson-nano-gpu` for Jetson model

Example configuration:

- Open WebUI helm values (`deploy/k3s/kubeai-values-open-webui-enhanced.yaml`):
  - `DEFAULT_MODELS=qwen2-5-3b-instruct` (single visible model)
  - `DEFAULT_MODEL=qwen2-5-3b-instruct`

- Pi 5 model (KubeAI model CR `qwen2-5-3b-instruct`):
  - `resourceProfile: pi5-cpu:2` (uses both Pi 5 nodes)
  - `minReplicas: 2` (keeps one replica per Pi 5)
  - `autoscalingDisabled: true` (always-on; if needed adapt to minReplicas + autoscaling)

- Jetson model (KubeAI model CR `qwen2-5-1.5b-instruct`):
  - `resourceProfile: jetson-nano-gpu:1`
  - `minReplicas: 1` (single Jetson deployment as fallback)

Notes and recommendations:
- Keep `raptor-mini` on lighter resource profiles (e.g., `cpu-light:1`) so it does not compete for Pi node CPU.
- Avoid placing multiple `pi5-cpu`:4-resources concurrently unless you have spare Pi CPU capacity.
- Use KubeAI `resourceProfile` node selectors to control where a model lands (Pi vs Jetson vs GPU worker).
- `open-webui` should point to `kubeai` address and use `DEFAULT_MODELS` env var to restrict the displayed models list to the chosen default.

Operational checks:
- Verify model CRs: `kubectl get model -n kubeai-system -o jsonpath='{range .items[*]}{.metadata.name}: {.spec.resourceProfile} {.spec.minReplicas}-{.spec.maxReplicas}\n{end}'`
- Verify Pi model pods run: `kubectl get pods -n kubeai-system -l app=qwen25-3b-pi5 -o wide`
- Confirm Open WebUI shows only one model list item: `kubectl exec -n kubeai-system <open-webui-pod> -- curl -s http://localhost:8080/api/models`

If you later want to enable multiple model choices in the UI, update `DEFAULT_MODELS` to a comma-separated list of model IDs and restart the `open-webui` deployment/statefulset.
