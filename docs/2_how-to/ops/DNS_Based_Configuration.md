---
title: "DNS-Based Configuration Architecture"
summary: "How Fluxibri uses DNS and environment variables for elegant infrastructure configuration"
updated: 2026-03-07
---

# DNS-Based Configuration Architecture

## Overview

Fluxibri uses a **3-tier configuration strategy** that eliminates hardcoded IP addresses throughout the codebase. This follows the [12-Factor App methodology](https://12factor.net/config) and Kubernetes best practices.

**Resilience baseline (Dec 2025):** Nodes keep Internet access even when CoreDNS is unhealthy via host-level fallback resolv.conf, NodeLocal DNSCache (external-first forwarding, iptables redirects enabled), and CoreDNS upstream health checks. See `deploy/k3s/core/networking/dns-resilience/README.md` for the runbook.

## The Problem (Anti-Pattern)

Before this architecture, IP addresses were scattered across 70+ files:

```bash
# BAD: Hardcoded IPs everywhere
scripts/k3s/join_cluster.sh:   K3S_URL=https://<IP>:6443
.env.local:                    REGISTRY=<IP>:5000
docs/deployment.md:            curl http://<IP>:30090
deploy/k3s/values.yaml:        host: <IP>
```

**Problems:**
- IP change requires updating 70+ files
- Easy to miss files, causing partial outages
- Different environments (dev/prod) need different files
- No single source of truth

## The Solution (3-Tier Architecture)

### Tier 1: DNS Names (Recommended)

Use DNS names that resolve via your infrastructure:

| DNS Name                | Resolves To        | Purpose                   |
| ----------------------- | ------------------ | ------------------------- |
| `llama-box.fluxibri.lan`| <CONTROL_PLANE_IP> | LLM Inference API         |
| `grafana.fluxibri.lan`  | <CONTROL_PLANE_IP> | Monitoring Dashboard      |
| `registry.fluxibri.lan` | <CONTROL_PLANE_IP> | Container Registry        |
| `*.fluxibri.lan`        | <CONTROL_PLANE_IP> | Wildcard for all services |

**Usage in scripts:**
```bash
# GOOD: DNS names work everywhere
curl https://llama-box.fluxibri.lan/v1/models
curl https://grafana.fluxibri.lan/api/health
```

**DNS Infrastructure:**
- **UniFi UCG Ultra** provides centralized wildcard `*.fluxibri.lan` resolution
- **mDNS/Avahi** provides `*.local` names on LAN
- **Headscale** provides VPN-stable DNS names

### Tier 2: Kubernetes Internal DNS

For services communicating within the cluster:

```bash
# In-cluster service discovery (automatic)
orchestrator.llama-box-system.svc.cluster.local:9000
redis.llama-box-system.svc.cluster.local:6379
retriever.llama-box-system.svc.cluster.local:9001
```

**Usage in Kubernetes manifests:**
```yaml
env:
  - name: ORCHESTRATOR_ADDR
    value: "orchestrator.llama-box-system.svc.cluster.local:9000"
```

### Tier 3: Environment Variables (Fallback)

When DNS is unavailable, use centralized environment variables:

```bash
# .env (central definitions - ONE place to update)
K3S_CONTROL_PLANE_HOST=control-plane.local
K3S_CONTROL_PLANE_IP=<CONTROL_PLANE_IP>
K3S_API_URL=https://${K3S_CONTROL_PLANE_IP}:6443
REGISTRY=${K3S_CONTROL_PLANE_IP}:5000
```

**Usage in scripts:**
```bash
#!/bin/bash
source .env

# Use variable instead of hardcoded IP
K3S_URL="${K3S_API_URL}"
curl -k "${K3S_URL}/api/v1/nodes"
```

## Configuration Hierarchy

```
┌─────────────────────────────────────────────────────────────────────┐
│                    CONFIGURATION PRECEDENCE                         │
├─────────────────────────────────────────────────────────────────────┤
│                                                                     │
│  1. DNS Names (PREFERRED)                                           │
│     ├── llama-box.fluxibri.lan   → UniFi UCG Local DNS             │
│     ├── control-plane.local       → mDNS/Avahi                      │
│     └── *.svc.cluster.local      → Kubernetes CoreDNS              │
│                                                                     │
│  2. Environment Variables                                           │
│     ├── .env                     → Central defaults (git tracked)  │
│     ├── .env.local               → Machine overrides (gitignored)  │
│     └── Process env vars         → Runtime/CI overrides            │
│                                                                     │
│  3. Kubernetes ConfigMaps/Secrets                                   │
│     └── config/environments/     → Environment-specific values     │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
```

## Central Variables Reference

These variables are defined in `.env` and should be used throughout:

```bash
# Cluster Identification
K3S_CONTROL_PLANE_HOST=control-plane.local
K3S_CONTROL_PLANE_IP=<CONTROL_PLANE_IP>
K3S_API_URL=https://${K3S_CONTROL_PLANE_HOST}:6443

# Service DNS Names (external access)
LLAMA_BOX_HOST=llama-box.fluxibri.lan
GRAFANA_HOST=grafana.fluxibri.lan
PROMETHEUS_HOST=prometheus.fluxibri.lan
ALERTMANAGER_HOST=alertmanager.fluxibri.lan
N8N_HOST=n8n.fluxibri.lan
REGISTRY_HOST=registry.fluxibri.lan

# Kubernetes Internal DNS (in-cluster only)
ORCHESTRATOR_SVC=orchestrator.llama-box-system.svc.cluster.local
REDIS_SVC=redis.llama-box-system.svc.cluster.local
RETRIEVER_SVC=retriever.llama-box-system.svc.cluster.local
API_SERVER_SVC=llama-box-server.llama-box-system.svc.cluster.local

# Derived Variables
REGISTRY=${K3S_CONTROL_PLANE_IP}:5000
LLAMA_BOX_ENDPOINT=https://${LLAMA_BOX_HOST}
```

## Migration Guide

### Updating Scripts

**Before:**
```bash
# scripts/check_cluster.sh
K3S_URL="https://<CONTROL_PLANE_IP>:6443"
curl -k "$K3S_URL/api/v1/nodes"
```

**After:**
```bash
# scripts/check_cluster.sh
source "${BASH_SOURCE%/*}/../.env" 2>/dev/null || source .env
K3S_URL="${K3S_API_URL:-https://<CONTROL_PLANE_IP>:6443}"
curl -k "$K3S_URL/api/v1/nodes"
```

### Updating Documentation

**Before:**
```markdown
Access llama-box at: http://<CONTROL_PLANE_IP>:31080/v1/models
```

**After:**
```markdown
Access llama-box at: https://llama-box.fluxibri.lan/v1/models

Or using environment variables:
```bash
source .env
curl ${LLAMA_BOX_ENDPOINT}/v1/models
```

### Bulk Migration (Careful!)

```bash
# Preview changes first
grep -r "192\.168\.1\.12" --include="*.sh" scripts/

# Apply to scripts (backup first!)
find scripts -name "*.sh" -exec sed -i 's/192\.168\.1\.12/\${K3S_CONTROL_PLANE_IP}/g' {} \;
```

## DNS Infrastructure Details

### UniFi Local DNS (Wildcard DNS)

**Centralized DNS configuration** (replaces legacy in-cluster dnsmasq and local `/etc/hosts` changes):

To update or configure DNS:
1. Open your UniFi Controller UI (e.g. `192.168.1.1`).
2. Go to **Settings -> Routing -> DNS -> DNS Records**.
3. Create an `A Record` for Name: `*.fluxibri.lan` pointing to Target: `192.168.1.12` (or your active Ingress Node IP).

> 🚨 **Warning**: Never install local `dnsmasq` directly on the cluster nodes (like `raspillm8850` or `codeai-thinkpad-t14s-gen-6`), as it conflicts with the Kubernetes `node-cache` which strictly requires Port 53.

### Testing DNS Resolution

```bash
# From any machine on the network
nslookup llama-box.fluxibri.lan
# Should return: <CONTROL_PLANE_IP>

# From inside a pod
kubectl run -it --rm debug --image=busybox -- nslookup llama-box-server.llama-box-system.svc.cluster.local
```

## Troubleshooting

### DNS Not Resolving

```bash


# Check DNS from local machine
dig @<CONTROL_PLANE_IP> llama-box.fluxibri.lan

# Verify /etc/resolv.conf includes cluster DNS
cat /etc/resolv.conf
```

### Variable Not Expanding

```bash
# WRONG: Single quotes prevent expansion
curl 'https://${LLAMA_BOX_HOST}/v1/models'

# RIGHT: Double quotes or no quotes
curl "https://${LLAMA_BOX_HOST}/v1/models"
```

### .env Not Loaded

```bash
# Ensure .env is sourced
source .env
echo $K3S_CONTROL_PLANE_IP  # Should print <CONTROL_PLANE_IP>

# In scripts, add at top:
source "${BASH_SOURCE%/*}/../.env" 2>/dev/null || source .env
```

## Best Practices

1. **Prefer DNS names** over IPs for external access
2. **Use Kubernetes DNS** for in-cluster communication
3. **Define variables once** in `.env`, reference everywhere
4. **Use `.env.local`** for machine-specific overrides only
5. **Never commit IPs** in scripts or docs (use variables/DNS)
6. **Test DNS resolution** before deploying changes

## Related Documentation

- [12-Factor App: Config](https://12factor.net/config)
- [Kubernetes DNS](https://kubernetes.io/docs/concepts/services-networking/dns-pod-service/)
- [dnsmasq Documentation](https://thekelleys.org.uk/dnsmasq/doc.html)
- Fluxibri Multi-Node Setup
