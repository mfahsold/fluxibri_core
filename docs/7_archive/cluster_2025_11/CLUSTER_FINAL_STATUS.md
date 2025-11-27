# Cluster Final Status

**Date:** 2025-11-10 (Updated after Infrastructure Audit)
**Architecture:** K3s + KubeAI + vLLM Distributed Inference

**Status:** ⚠️ **OPERATIONAL WITH ISSUES** - See [INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md) for details.

**Network Configuration:**
*   **Subnet:** All nodes are on the `192.168.1.0/24` subnet
*   **Network Fix:** Asymmetric routing resolved by disabling "Client Device Isolation" on UniFi controller
*   **Security:** Key-based SSH authentication only (password auth disabled)

---

## K3s Cluster Node Inventory

| Role | Device | User@IP Address | K3s Status | SSH Status | Hardware |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **K3s Master** | Raspberry Pi | `codeai@192.168.1.13` | ✅ Ready (6d15h) | ✅ Reachable | ARM Cortex-A76 4-core, 8GB RAM |
| **Worker (GPU)** | FluxibriServer | `codeai@192.168.1.215` | ✅ Ready (2d20h) | ✅ Reachable | x86_64, 48GB RAM, RTX 4090 24GB |
| **Worker** | Pi Worker 1 | `???@192.168.1.220` | ✅ Ready (5d21h) | ⚠️ Unknown SSH | ARM, RAM unknown |
| **Worker** | ThinkPad X1 | `codeai@192.168.1.37` | ❌ NotReady (6d14h) | ✅ Reachable | x86_64, Kubelet offline 3+ days |
| **Not Joined** | Jetson Nano | `codeaijetson@192.168.1.155` | ❌ Not in K3s | ✅ Reachable | ARM Cortex-A57, 4GB RAM, Tegra X1 |

---

## Critical Issues (See Audit Report)

### Infrastructure Issues

1. ❌ **ThinkPad X1 (192.168.1.37)** - NotReady since Nov 7, needs to be removed from cluster
2. ⚠️ **Pi Worker 1 (192.168.1.220)** - Undocumented node, running critical services, unknown access
3. ❌ **Jetson Nano (192.168.1.155)** - Documented as worker but K3s not installed
4. ❌ **Duplicate Prometheus stacks** - Running in both `monitoring` and `prometheus` namespaces

### ⚠️ HIGH AVAILABILITY CRITICAL ISSUE

**DISCOVERED: 2025-11-10** - Services went completely offline when FluxibriServer node failed during GPU replacement.

**Root Causes:**
1. **Single Replicas:** All services running with `replicas: 1` (no redundancy)
2. **Local-Path Storage:** PVCs bound to specific nodes prevent pod migration
3. **StatefulSet Behavior:** OpenWebUI waits for original node instead of failing over

**Impact:**
- ❌ Zero fault tolerance
- ❌ One node failure = complete service outage
- ❌ Violates Kubernetes HA best practices

**Solution:** See [HA_FIX_PLAN.md](./HA_FIX_PLAN.md) for implementation guide (1 hour to fix)

**Why This Matters:** Kubernetes clusters are designed to maintain availability. The current single-replica + local-storage configuration defeats this purpose.

---

## Running Services

**Primary Services (kubeai-system namespace):**
- KubeAI Controller - Model orchestration
- OpenWebUI - Chat interface (`openwebui.fluxibri.lan`)
- N8N - Workflow automation (`n8n.fluxibri.lan`)
- ComfyUI - Image generation (`comfyui.fluxibri.lan`)
- SearXNG - Meta-search (`searxng.fluxibri.lan`)

**Monitoring (prometheus namespace):**
- Prometheus - Metrics collection
- Grafana - Dashboards (NodePort: `http://192.168.1.13:30090`, admin/Ham2025c0deA1)
- AlertManager - Alert routing

**Infrastructure:**
- Traefik - Ingress controller (LoadBalancer on 13, 215, 220)
- Istio - Service mesh (partial deployment)

---

## Access Points

**Web UIs (via NodePort 30551):**
- Landing Page: `http://fluxibri.lan:30551` or `http://192.168.1.13:30551`
- OpenWebUI: `http://openwebui.fluxibri.lan:30551`
- N8N: `http://n8n.fluxibri.lan:30551`
- ComfyUI: `http://comfyui.fluxibri.lan:30551`
- SearXNG: `http://searxng.fluxibri.lan:30551`
- Grafana: `http://grafana.fluxibri.lan:30551` or `http://192.168.1.13:30090` (dedicated NodePort)

**Note:**
- Services use Traefik NodePort **:30551** for HTTP access
- `.fluxibri.lan` domains require DNS resolution via CoreDNS or `/etc/hosts` entries
- Traefik runs as DaemonSet on all nodes with nginx proxy on master node

---

## Next Steps

1. **Immediate:** Fix critical issues (see audit report Sections 1.1-1.4)
2. **Week 1:** Remove duplicate monitoring stack, fix node inventory
3. **Week 2:** Update architecture documentation, deploy observability
4. **Week 3:** Harden security (rotate passwords, add resource quotas)

**Full Action Plan:** See [INFRASTRUCTURE_AUDIT_2025_11_10.md](./INFRASTRUCTURE_AUDIT_2025_11_10.md)