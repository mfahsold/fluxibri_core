# Montage-AI — Preview SLO verification (DEV)

This document describes the opt-in verification steps for the Preview fast-path and metrics.

Verification steps:

- Deploy image to DEV overlay (kustomize):
  kubectl -n montage-ai apply -k deploy/k3s/apps/montage-ai/overlays/dev
- Wait for rollout:
  kubectl -n montage-ai rollout status deploy/montage-ai-web -w
- Confirm metrics:
  curl -sS https://<dev-host>/metrics | grep montage_time_to_preview_seconds_avg
- Run optional benchmark (DEV):
  kubectl -n montage-ai create job --from=cronjob/montage-ai-preview-benchmark run-preview-benchmark
