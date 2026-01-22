# Infrastructure healthchecks (opt-in)

This document describes the opt-in infra health CronJob and the recommended operator runbook for keeping the cluster healthy.

Why
- Proactively detect registry/NodePort problems, node-local-dns regressions, and svclb hostPort collisions.
- Provide reproducible artifacts for PRs and on-call debugging.

What we added (opt-in)
- `deploy/k3s/iac/cronjobs/infra-healthcheck.yaml` — a non-destructive CronJob (disabled by default) that records a health snapshot to a ConfigMap in `kube-system`.

How to enable (operator)
1. Create a kustomize overlay or patch that sets the annotation to enable the job:

```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: infra-healthcheck
  namespace: kube-system
  annotations:
    fluxibri.ai/infra-healthcheck-enabled: "true"
```

2. Apply the overlay:

```bash
kubectl -k deploy/k3s/iac/overlays/infra-healthcheck
```

Manual checks (recommended)
- Registry NodePort (from dev host):
  - `./scripts/ops/check-registry-nodeport.sh 127.0.0.1:30500`
- svclb scheduling / hostPort collisions:
  - `./scripts/ops/check-svclb-scheduling.sh`
- node-local-dns per-node status:
  - `kubectl -n kube-system get daemonset node-local-dns -o wide`;
  - `kubectl get pods -n kube-system -l k8s-app=kube-dns -o wide`

Emergency quick-fix (non-destructive)
- If NodePort is blocked on the operator's host, use:
  - `kubectl -n registry port-forward svc/registry 5000:5000 &`

Follow-ups (recommended)
- Add a Prometheus exporter from infra-healthcheck ConfigMap for long-term alerting.
- Create a Tekton PipelineRun to exercise the registry push/mirror path in CI.
