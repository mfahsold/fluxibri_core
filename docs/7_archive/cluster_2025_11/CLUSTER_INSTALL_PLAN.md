---
title: "State-of-the-Art Cluster Install Plan"
summary: "High-level architecture and step-by-step k3s + service deployment workflow for Fluxibri."
updated: 2025-11-18
---

## High-Level Blueprint

| Stage | Goal | Key Outputs |
|-------|------|-------------|
| 0. Prereqs | Normalize firmware, OS, and tooling across control-plane Pi + laptop worker | Patched OS, SSH access, `fluxibri_core` repo synced |
| 1. Control Plane | Install clean k3s server with SOTA flags, registries, and baseline add-ons | k3s API at `192.168.1.13:6443`, `registries.yaml`, sealed etcd backup |
| 2. Worker Join | Promote laptop as GPU/CPU worker with taints cleared + labels applied | Worker node labeled `node.fluxibri.dev/tier=services` |
| 3. Platform Services | Deploy External Secrets, storage class validation, Redis, and TLS assets | `kubeai-system` namespace ready, `fluxibri-vault` SecretStore healthy |
| 4. AI + Automation Apps | Roll out KubeAI core, n8n+Postgres, OpenWebUI, ComfyUI, Depth Anything | Deployments running with PVCs + KEDA scalers active |
| 5. Observability & Ingress | Install Traefik NodePort + kube-prometheus-stack and validate dashboards | Grafana reachable, Traefik routing certs valid |
| 6. Validation & Runbooks | Smoke tests, snapshot docs, schedule next maintenance | `./fluxibri ask`, `kubectl get keda` clean, docs updated |

## Detailed Implementation Steps

### Stage 0 – Prerequisites

1. **Firmware & OS**
   - Update the Raspberry Pi control-plane and laptop worker to latest stable kernel.
   - Verify required kernel modules: `br_netfilter`, `overlay`, `ip_vs*`.
2. **Access & Tooling**
   - Ensure passwordless SSH with `ssh-copy-id codeai@<host>`.
   - Clone repo to both hosts: `git clone git@github.com:mfahsold/fluxibri_core.git && cd fluxibri_core`.
   - Sync `.env`, `.env.local`, and TLS assets via secure copy (`scp certs/*.crt`).
3. **Quickstart Cache**
   - Run `./scripts/quickstart.sh --prepare-only` on a dev machine to pre-fetch container images into the local registry at `192.168.1.13:5000`.

### Stage 1 – Control Plane Bootstrap

1. **Wipe Previous Install** (if necessary)
   ```bash
   sudo /usr/local/bin/k3s-uninstall.sh || true
   sudo rm -rf /etc/rancher /var/lib/rancher /var/lib/kubelet ~/.kube
   ```
2. **Seed Container Registry Mirrors**
   - Copy `deploy/k3s/registries.yaml` into `/etc/rancher/k3s/registries.yaml` to map `localhost:5000` to `http://192.168.1.13:5000`.
3. **Install k3s Server**
   ```bash
   curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="server --disable traefik --cluster-init \
     --tls-san 192.168.1.13 --flannel-backend=wireguard-native \
     --node-label node.fluxibri.dev/tier=control \
     --write-kubeconfig-mode=644" \
     INSTALL_K3S_VERSION=v1.33.5+k3s1 sh -
   ```
   - Store `/var/lib/rancher/k3s/server/node-token` securely.
4. **Copy kubeconfig**
   ```bash
   sudo cp /etc/rancher/k3s/k3s.yaml ~/k3s-config-remote.yaml
   sed -i 's/127.0.0.1/192.168.1.13/' ~/k3s-config-remote.yaml
   ```
5. **Baseline Namespaces & Secrets**
   ```bash
   kubectl --kubeconfig ~/k3s-config-remote.yaml create ns kubeai-system || true
   kubectl apply -f deploy/k3s/secrets/fluxibri-vault-secret.yaml
   kubectl apply -f deploy/k3s/secretstores/fluxibri-vault.yaml
   ```

### Stage 2 – Join Service Workers (Laptop + Raspberry Pi)

See `docs/how-to/deploy/Service_Worker_Onboarding.md` for the full walkthrough, including registry prep and troubleshooting. The condensed steps are below. Export these variables once per shell:

```bash
export K3S_URL=https://192.168.1.13:6443
export K3S_TOKEN=$(ssh codeai@192.168.1.13 'sudo cat /var/lib/rancher/k3s/server/node-token')
export INSTALL_K3S_VERSION=v1.33.5+k3s1
```

#### 2.1 Laptop service worker (`codeai-services-laptop`, 192.168.1.215)

1. **Install k3s agent with services labels/taints**
   ```bash
    curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="agent \
     --node-label node.fluxibri.dev/tier=services \
     --node-label fluxibri.dev/hostclass=laptop \
     --node-taint fluxibri.dev/deny-models=true:NoSchedule" \
       K3S_URL=${K3S_URL} \
       K3S_TOKEN=${K3S_TOKEN} \
       INSTALL_K3S_VERSION=${INSTALL_K3S_VERSION} sh -
   ```
2. **Persist env + restart agent**
   ```bash
   sudo tee /etc/systemd/system/k3s-agent.service.env >/dev/null <<'EOF'
   K3S_URL=https://192.168.1.13:6443
   K3S_TOKEN=<copied token>
   EOF
   sudo systemctl daemon-reload && sudo systemctl restart k3s-agent
   ```
3. **Validate**
   ```bash
   kubectl get nodes -o wide | grep services-laptop
   kubectl describe node codeai-services-laptop | grep -E "Labels|Taints" -A2
   ```

#### 2.2 Raspberry Pi service worker (`pi-worker-1`, 192.168.1.220)

1. **Install k3s agent (ARM64)**
   ```bash
    curl -sfL https://get.k3s.io | INSTALL_K3S_EXEC="agent \
     --node-label node.fluxibri.dev/tier=services \
     --node-label fluxibri.dev/hostclass=pi5 \
     --node-taint fluxibri.dev/deny-models=true:NoSchedule" \
       K3S_URL=${K3S_URL} \
       K3S_TOKEN=${K3S_TOKEN} \
       INSTALL_K3S_VERSION=${INSTALL_K3S_VERSION} sh -
   ```
2. **Ensure env + restart**
   ```bash
   sudo tee /etc/systemd/system/k3s-agent.service.env >/dev/null <<'EOF'
   K3S_URL=https://192.168.1.13:6443
   K3S_TOKEN=<copied token>
   EOF
   sudo systemctl daemon-reload && sudo systemctl restart k3s-agent
   ```
3. **Validate**
   ```bash
   kubectl get nodes -o wide | grep pi-worker-1
   kubectl describe node pi-worker-1 | grep -E "Labels|Taints" -A2
   ```

### Stage 3 – Platform Services

1. **External Secrets Operator**
   ```bash
   helm upgrade --install external-secrets external-secrets/external-secrets \
     --namespace kubeai-system --create-namespace \
     -f deploy/k3s/external-secrets-values.yaml
   kubectl wait deploy -n kubeai-system external-secrets --for=condition=Available --timeout=90s
   ```
2. **Storage & PVCs**
   - Confirm `local-path` storage class exists: `kubectl get sc`.
   - Pre-create PVCs via `kubectl apply -f deploy/k3s/bases/n8n/n8n.yaml -o yaml --dry-run=client` if verifying.
3. **Redis / Core Infra**
   ```bash
   kubectl apply -f deploy/k3s/bases/kubeai-core/redis.yaml
   kubectl label node 192-168-1-13 node.fluxibri.dev/tier=services
   kubectl get pod fluxibri-redis -n kubeai-system -w
   ```
4. **TLS + Certs**
   - Ensure `certs/` content is mirrored to `kubeai-system` secrets via `kubectl create secret tls ...` for Traefik/OpenWebUI ingress.

### Stage 4 – AI & Automation Applications

Apply workloads in priority order to catch dependency issues early.

1. **KubeAI Core + Worker Profiles**
   ```bash
   helm upgrade --install kubeai-core deploy/k3s/charts/kubeai-core \
     --namespace kubeai-system -f deploy/k3s/kubeai-resource-profiles-enhanced.yaml
   ```
2. **n8n Stack (Postgres + app)**
   ```bash
   kubectl apply -f deploy/k3s/bases/n8n/n8n.yaml
   kubectl rollout status deploy/postgres-n8n -n kubeai-system
   kubectl rollout status deploy/n8n -n kubeai-system
   ```
3. **OpenWebUI**
   ```bash
   kustomize build deploy/k3s/bases/openwebui --load-restrictor=LoadRestrictionsNone | kubectl apply -f -
   ```
4. **ComfyUI (KEDA-backed)**
   ```bash
   kubectl apply -k deploy/k3s/bases/comfyui
   kubectl get scaledobjects -n kubeai-system
   ```
5. **Depth Anything v3**
   ```bash
   kubectl apply -f deploy/k3s/depth-anything-v3/
   kubectl describe pod -n kubeai-system -l app=depth-anything-v3 | grep Image
   ```
   - If ImagePullBackOff occurs, confirm laptop `/etc/rancher/k3s/registries.yaml` mirrors `192.168.1.13:5000`.

### Stage 5 – Observability & Ingress

1. **Traefik NodePort**
   ```bash
   helm upgrade --install flux-traefik traefik/traefik \
     --namespace traefik --create-namespace \
     -f traefik-values.yaml
   kubectl --namespace traefik get svc flux-traefik
   ```
   - Install iptables redirect unit per `traefik-hostnetwork-deployment.yaml` if running on bare metal.
2. **kube-prometheus-stack**
   ```bash
   helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
   helm upgrade --install kube-prometheus-stack prometheus-community/kube-prometheus-stack \
     --namespace monitoring --create-namespace \
     -f deploy/k3s/prometheus-stack-values.yaml
   kubectl get pods -n monitoring
   ```
3. **Dashboards & Alerts**
   - Port-forward Grafana if NodePort unreachable: `kubectl -n monitoring port-forward svc/kube-prometheus-stack-grafana 3000:80`.
   - Import dashboards for KubeAI, KEDA, and Traefik from `docs/monitoring/dashboards/*`.

### Stage 6 – Validation & Runbooks

1. **Smoke Tests**
   ```bash
   ./fluxibri up --quick --non-interactive
   ./fluxibri ask "Hello from SOTA cluster"
   kubectl get pods -n kubeai-system
   ```
2. **Autoscaling Checks**
   - Trigger KEDA scale by queueing jobs: `kubectl get hpa -n kubeai-system`.
3. **Document Snapshots**
   - Update `CLUSTER_INSTALL_PLAN.md`, `CLUSTER_ARCHITECTURE.md`, and `CLUSTER_STATUS_README.md` with any deviations.
4. **Backups**
   - Run `sudo k3s etcd-snapshot save --data-dir /var/lib/rancher/k3s`.
   - Sync `logs/` and `deploy/` diffs to backups directory.

## Appendices

- **Node Label Matrix**
  - Control plane: `node.fluxibri.dev/tier=control`, `node-role.kubernetes.io/control-plane=true`
  - Services Pi / laptop: `node.fluxibri.dev/tier=services`
  - GPU nodes (future): `node.fluxibri.dev/tier=gpu`
- **Key Namespaces**: `kubeai-system`, `monitoring`, `traefik`, `automation`
- **Critical Secrets**: `fluxibri-vault-secret`, `n8n-postgres-secret`, `n8n-secret`, TLS certs for `fluxibri.lan`

Keep this guide in sync with field experience—after each cluster change, edit the relevant stage above and bump the front matter `updated` date.
