---
title: "Service Worker Onboarding Guide"
summary: "Steps for joining the laptop and Raspberry Pi service workers to the Fluxibri K3s cluster while keeping Jetson + Fluxibri Server dedicated to inference."
updated: 2025-11-18
---

## Why this matters

A dedicated "services" tier keeps the control-plane Pi focused on orchestration while the Jetson Nano and Fluxibri Server stay reserved for inference workloads. Joining the spare laptop and Raspberry Pi as worker nodes gives the automation and web stacks (Open WebUI, n8n, MCPO, SearxNG, Postgres, Redis) their own capacity and isolates noisy neighbors from GPU inference.

| Node | Role | Target labels | Taints | Workloads |
|------|------|---------------|--------|-----------|
| `raspillm8850` (192.168.1.13) | Control-plane only | `node.fluxibri.dev/tier=control` | `node-role.kubernetes.io/control-plane` | API server, etcd, controllers |
| `codeai-services-laptop` (192.168.1.215) | **New services worker (x86_64)** | `node.fluxibri.dev/tier=services`, `kubernetes.io/arch=amd64` | `fluxibri.dev/deny-models=true:NoSchedule` | Open WebUI, n8n, Postgres, Redis, searxng |
| `pi-worker-1` (192.168.1.220) | **New services worker (ARM64)** | `node.fluxibri.dev/tier=services`, `kubernetes.io/arch=arm64` | `fluxibri.dev/deny-models=true:NoSchedule` | MCPO, splash-screen, lightweight operators |
| `codeaijetson-desktop` (192.168.1.155) | GPU inference | `node.fluxibri.dev/tier=gpu` | `fluxibri.dev/llm-only=true:NoSchedule` | vLLM, ComfyUI |
| `codeai-fluxibriserver` (GPU tower) | CPU/GPU inference | `node.fluxibri.dev/tier=gpu` | `fluxibri.dev/llm-only=true:NoSchedule` | Ollama, Warp store, backend workers |

> The taints block model workloads from landing on the services tier and keep non-AI pods away from the GPU nodes unless they explicitly tolerate the taints.

## Pre-flight checklist

1. **Control-plane access** – `ssh codeai@raspillm8850` works and `/var/lib/rancher/k3s/server/node-token` is readable.
2. **Kubeconfig** – `k3s-config.yaml` (with `192.168.1.13` endpoint) is available on your workstation.
3. **Registry mirror** – `192.168.1.13:5000` is reachable from both new worker hosts.
4. **Kernel modules** – Each host has `br_netfilter`, `overlay`, and `nf_conntrack` loaded.
5. **Swap disabled** – `sudo swapoff -a && sudo sed -i '/ swap / s/^/#/' /etc/fstab` on both worker nodes.
6. **Cgroups v2** – Ensure `systemd.unified_cgroup_hierarchy=1` (default on Ubuntu 24.04/Debian 13) and reboot if toggled.

## Step 1 – Copy registry + TLS material

On each worker (laptop + Pi):

```bash
sudo mkdir -p /etc/rancher/k3s
scp codeai@192.168.1.13:/home/codeai/fluxibri_core/deploy/k3s/registries.yaml ~/registries.yaml
sudo mv ~/registries.yaml /etc/rancher/k3s/registries.yaml
sudo chmod 644 /etc/rancher/k3s/registries.yaml
```

If you terminate TLS locally, copy the same CA bundle used on the control plane into `/etc/rancher/k3s/ca.crt` and `/etc/rancher/k3s/ca.key` (optional for the current insecure setup).

## Step 2 – Join the laptop service worker (x86_64)

All commands below run on the laptop you want dedicated to cluster services.

1. **Export env vars (once per shell)**
   ```bash
   export K3S_URL=https://192.168.1.13:6443
   export K3S_TOKEN=$(ssh codeai@192.168.1.13 'sudo cat /var/lib/rancher/k3s/server/node-token')
   export INSTALL_K3S_VERSION=v1.33.5+k3s1
   ```
2. **Install the agent**
   ```bash
   curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="agent \
     --node-label node.fluxibri.dev/tier=services \
     --node-label fluxibri.dev/hostclass=laptop \
     --node-taint fluxibri.dev/deny-models=true:NoSchedule" \
     K3S_URL=${K3S_URL} K3S_TOKEN=${K3S_TOKEN} \
     INSTALL_K3S_VERSION=${INSTALL_K3S_VERSION} sh -
   ```
3. **Persist the token in `/etc/systemd/system/k3s-agent.service.env`** so restarts survive shell history wipes:
   ```bash
   sudo tee /etc/systemd/system/k3s-agent.service.env >/dev/null <<'EOF'
   K3S_URL=https://192.168.1.13:6443
   K3S_TOKEN=${K3S_TOKEN}
   EOF
   sudo systemctl daemon-reload
   sudo systemctl restart k3s-agent
   ```
4. **Confirm node registration**
   ```bash
   kubectl --kubeconfig ~/k3s-config.yaml get nodes -o wide | grep services-laptop
   kubectl describe node codeai-services-laptop | grep -E 'Labels|Taints' -A2
   ```

## Step 3 – Join the Raspberry Pi service worker (ARM64)

Repeat the same structure on `pi-worker-1` (adjust hostname/IP).

1. **Copy the token & registry file** (as above).
2. **Install the agent with ARM-specific labels**
   ```bash
   curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="agent \
     --node-label node.fluxibri.dev/tier=services \
     --node-label fluxibri.dev/hostclass=pi5 \
     --node-taint fluxibri.dev/deny-models=true:NoSchedule" \
     K3S_URL=${K3S_URL} K3S_TOKEN=${K3S_TOKEN} \
     INSTALL_K3S_VERSION=${INSTALL_K3S_VERSION} sh -
   ```
3. **Override systemd env**
   ```bash
   sudo tee /etc/systemd/system/k3s-agent.service.env >/dev/null <<'EOF'
   K3S_URL=https://192.168.1.13:6443
   K3S_TOKEN=${K3S_TOKEN}
   EOF
   sudo systemctl daemon-reload
   sudo systemctl restart k3s-agent
   ```
4. **Validate**
   ```bash
   kubectl --kubeconfig ~/k3s-config.yaml get nodes -o wide | grep pi-worker-1
   kubectl describe node pi-worker-1 | grep -E 'Labels|Taints' -A2
   ```

> The `fluxibri.dev/deny-models=true:NoSchedule` taint is the same guard already tolerated by n8n, Postgres, MCPO, searxng, and Redis manifests. Model pods avoid these nodes automatically.

## Step 4 – Keep inference nodes dedicated

Run the following once per GPU node (Fluxibri Server, Jetson Nano) so the services tier never steals GPUs:

```bash
kubectl taint nodes codeai-fluxibriserver fluxibri.dev/llm-only=true:NoSchedule --overwrite
kubectl taint nodes codeaijetson-desktop fluxibri.dev/llm-only=true:NoSchedule --overwrite
kubectl label nodes codeai-fluxibriserver node.fluxibri.dev/tier=gpu --overwrite
kubectl label nodes codeaijetson-desktop node.fluxibri.dev/tier=gpu --overwrite
```

Ensure GPU workloads (vLLM, ComfyUI, Ollama) declare `tolerations` for `fluxibri.dev/llm-only=true:NoSchedule`—they already do in the `deploy/k3s/bases/**/*` manifests.

## Step 5 – Pin core services to the new tier

Most manifests already require `node.fluxibri.dev/tier in {services,control}`. Double-check critical apps and patch if necessary:

```bash
# Example: ensure Open WebUI StatefulSet follows the services tier
kubectl patch statefulset open-webui -n kubeai-system \
  --type merge \
  -p '{"spec":{"template":{"spec":{"affinity":{"nodeAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":{"nodeSelectorTerms":[{"matchExpressions":[{"key":"node.fluxibri.dev/tier","operator":"In","values":["services"]}]}]}}}}}}'

# Apply identical affinity to the Deployment replica, if still present
kubectl patch deployment open-webui -n kubeai-system --type merge \
  -p '{"spec":{"template":{"spec":{"affinity":{"nodeAffinity":{"requiredDuringSchedulingIgnoredDuringExecution":{"nodeSelectorTerms":[{"matchExpressions":[{"key":"node.fluxibri.dev/tier","operator":"In","values":["services"]}]}]}}}}}}'
```

Other services already configured:

- `deploy/k3s/bases/n8n/n8n.yaml` – enforces the services tier.
- `deploy/k3s/bases/kubeai-core/redis.yaml` – selects `node.fluxibri.dev/tier=services`.
- `deploy/k3s/bases/mcpo/*.yaml` – inherits the same affinity block.
- `deploy/k3s/bases/searxng` – tolerates the `fluxibri.dev/deny-models` taint.

## Step 6 – Validate scheduling

1. **Nodes**
   ```bash
   kubectl get nodes -o wide
   kubectl top nodes
   ```
2. **Service pods**
   ```bash
   kubectl get pods -n kubeai-system -o wide | egrep 'open-webui|n8n|postgres|mcpo|searxng|redis'
   ```
   Confirm their `NODE` column points to `codeai-services-laptop` or `pi-worker-1`.
3. **Workload labels**
   ```bash
   kubectl describe node codeai-services-laptop | grep Allocated -A6
   ```
4. **Ingress smoke test**
   ```bash
   curl -s https://openwebui.fluxibri.lan/healthz
   curl -s https://n8n.fluxibri.lan/healthz
   ```

## Troubleshooting

| Symptom | Root cause | Fix |
|---------|------------|-----|
| `ImagePullBackOff` on laptop services | `/etc/rancher/k3s/registries.yaml` missing mirror entries | Re-copy the file from the repo and restart `k3s-agent`. |
| `node not found` after reboot | `/etc/systemd/system/k3s-agent.service.env` missing | Recreate the env file with `K3S_URL` + `K3S_TOKEN`, daemon-reload, restart. |
| Pods scheduling onto Jetson/Fluxibri Server | Missing taints on GPU nodes or services tolerate GPU taints | Reapply `fluxibri.dev/llm-only=true:NoSchedule` and ensure services have no matching toleration. |
| Raspberry Pi hits disk pressure | Clean `/var/lib/rancher/k3s/agent/containerd`, prune `docker system prune -a --volumes`, or add USB SSD for `/var/lib/rancher`. |

## Next steps

- After both workers are stable, run `kubectl get nodes -L node.fluxibri.dev/tier,fluxibri.dev/hostclass` and capture the output in `docs/status/Cluster_State_YYYY-MM-DD.md`.
- Use `k label node ... topology.kubernetes.io/zone=services-tier` if you plan to add topology spread constraints later.
- Keep jetson + Fluxibri Server focused on inference by refusing to add the `fluxibri.dev/deny-models` toleration to any GPU-only workloads.
