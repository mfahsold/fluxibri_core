---
title: "Headscale Deployment for Fluxibri"
updated: 2026-01-09
---

# Headscale Deployment for Fluxibri

**Self-hosted, Open-Source coordination server for WireGuard mesh networking**

## Deployment Status

✅ **Successfully Deployed** - 2025-11-28
- **Version**: Headscale v0.27.1
- **Database**: PostgreSQL 16
- **Status**: Running (1/1 pods Ready)
- **User Created**: `fluxibri` (ID: 1)
- **Pre-Auth Key**: Saved in `PREAUTH_KEY.txt` (reusable, 24h expiry)
- **Ingress**: `headscale.fluxibri.lan` (Traefik)
- **Next Steps**: Connect nodes, configure DNS, setup TLS

## Overview

This directory contains Kubernetes manifests for deploying Headscale in your Fluxibri cluster. Headscale is the open-source, self-hosted alternative to Tailscale's coordination server.

## Architecture

```
┌─────────────────────────────────────────────────┐
│           Headscale Deployment                   │
├─────────────────────────────────────────────────┤
│                                                  │
│  ┌──────────────┐      ┌──────────────┐        │
│  │  Headscale   │──────│  PostgreSQL  │        │
│  │   Server     │      │   Database   │        │
│  └──────────────┘      └──────────────┘        │
│         │                                        │
│         ▼                                        │
│  ┌──────────────────────────────────┐          │
│  │    Traefik Ingress (HTTPS)       │          │
│  └──────────────────────────────────┘          │
│                                                  │
└───────────────────┼──────────────────────────────┘
                    │
        ┌───────────┼───────────┐
        ▼           ▼           ▼
  ┌─────────┐ ┌─────────┐ ┌─────────┐
  │ Node 1  │ │ Node 2  │ │ Client  │
  │(Tailscale│ │(Tailscale│ │(Tailscale│
  │ client) │ │ client) │ │  app)   │
  └─────────┘ └─────────┘ └─────────┘
```

## Prerequisites

- K3s/Kubernetes cluster running
- `kubectl` configured
- Traefik ingress controller (default in K3s)
- cert-manager (for HTTPS certificates)
- Storage class available (default: `local-path`)

## Quick Deploy

### 1. Update Configuration

**IMPORTANT**: Before deploying, update these values:

```bash
# Generate a secure password
POSTGRES_PASSWORD=$(openssl rand -base64 32)

# Update in these files:
# - base/postgres.yaml (Secret: headscale-db-credentials)
# - base/headscale-config.yaml (db_pass field)
```

### 2. Deploy using kubectl

```bash
# Deploy all resources
kubectl apply -k infrastructure/kubernetes/headscale/base/

# Watch rollout
kubectl get pods -n headscale -w
```

### 3. Verify Deployment

```bash
# Check all resources
kubectl get all -n headscale

# Check logs
kubectl logs -n headscale deployment/headscale -f

# Check database connection
kubectl exec -n headscale deployment/headscale -- headscale nodes list
```

### 4. Access Headscale

```bash
# Port-forward for initial setup (optional)
kubectl port-forward -n headscale svc/headscale 8080:8080

# Or access via ingress
curl https://headscale.fluxibri.lan/health
```

## Initial Setup

### Create First User/Namespace

Headscale uses "users" (also called "namespaces") to organize nodes:

```bash
# Get shell in headscale pod
kubectl exec -n headscale -it deployment/headscale -- sh

# Create user
headscale users create fluxibri

# Create pre-authentication key (for easy node enrollment)
headscale preauthkeys create --user fluxibri --reusable --expiration 24h

# List users
headscale users list
```

### Connect First Node

On any cluster node or client:

```bash
# Install Tailscale client (compatible with Headscale)
curl -fsSL https://tailscale.com/install.sh | sh

# Connect to your Headscale server
sudo tailscale up \
  --login-server=https://headscale.fluxibri.lan \
  --authkey=YOUR_PREAUTH_KEY_FROM_ABOVE

# Check status
tailscale status
```

### Configure Subnet Router (for LAN access)

On your main cluster node (e.g., raspillm8850):

```bash
# Advertise LAN subnet
sudo tailscale up \
  --login-server=https://headscale.fluxibri.lan \
  --authkey=YOUR_PREAUTH_KEY \
  --advertise-routes=192.168.1.0/24

# In headscale, approve the route
kubectl exec -n headscale -it deployment/headscale -- sh
headscale nodes list
headscale routes list
headscale routes enable -r <route-id>
```

## Configuration Files

### config.yaml (ConfigMap)
- Server URL: `https://headscale.fluxibri.lan`
- IP Range: `100.64.0.0/10` (Tailscale-compatible)
- Database: PostgreSQL
- MagicDNS: Enabled (base domain: `fluxibri.headscale`)

### acl.yaml (ConfigMap)
- Default: Allow all (simplify initial setup)
- Can be tightened for Zero-Trust model
- Supports user groups, tags, SSH rules

## Monitoring

### Prometheus Metrics

Headscale exposes metrics on port 9090:

```yaml
# Prometheus ServiceMonitor (if using prometheus-operator)
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: headscale
  namespace: headscale
spec:
  selector:
    matchLabels:
      app: headscale
  endpoints:
  - port: metrics
    interval: 30s
```

### Grafana Dashboard

Import dashboard for Headscale metrics (to be created).

## Troubleshooting

### Pods not starting

```bash
# Check events
kubectl describe pod -n headscale <pod-name>

# Check logs
kubectl logs -n headscale deployment/headscale
kubectl logs -n headscale statefulset/headscale-db
```

### Database connection issues

```bash
# Test PostgreSQL connection
kubectl exec -n headscale -it statefulset/headscale-db -- psql -U headscale -d headscale -c "SELECT version();"
```

### Nodes can't connect

1. Check ingress is accessible:
   ```bash
   curl https://headscale.fluxibri.lan/health
   ```

2. Check DNS resolution:
   ```bash
   nslookup headscale.fluxibri.lan
   ```

3. Check firewall rules (allow WireGuard port 41641/UDP)

### HTTPS certificate issues

```bash
# Check cert-manager
kubectl get certificate -n headscale
kubectl describe certificate -n headscale headscale-tls

# Check issuer
kubectl get clusterissuer
```

## Security Considerations

### Production Checklist

- [ ] **Change default passwords** in `postgres.yaml`
- [ ] **Use Sealed Secrets or External Secrets** for credentials
- [ ] **Enable HTTPS** with valid certificates (Let's Encrypt)
- [ ] **Restrict ACLs** in `acl.yaml` (Zero-Trust model)
- [ ] **Enable audit logging**
- [ ] **Set up backup** for PostgreSQL database
- [ ] **Limit ingress access** (e.g., only from VPN or specific IPs)

### Backup & Restore

#### Backup Database

```bash
kubectl exec -n headscale statefulset/headscale-db-0 -- \
  pg_dump -U headscale headscale > headscale-backup-$(date +%Y%m%d).sql
```

#### Restore Database

```bash
kubectl exec -i -n headscale statefulset/headscale-db-0 -- \
  psql -U headscale headscale < headscale-backup-20241128.sql
```

## Integration with Fluxibri

### Service Discovery

Once nodes are connected to Headscale, they can access Kubernetes services:

```bash
# From any Headscale-connected device
curl http://openwebui.fluxibri.lan
curl http://grafana.fluxibri.lan
```

### DNS Integration

Option 1: Use Headscale's MagicDNS for node names
Option 2: Integrate with CoreDNS for custom domains

### Energy Scheduler Integration

The Energy-aware Scheduler can consider Headscale network metrics:
- Node connectivity status
- Network latency (for optimal workload placement)
- Geographic distribution (future: multi-site)

## Advanced: Multi-User Setup

For production with multiple teams:

```bash
# Create users per team/project
headscale users create team-admin
headscale users create team-dev
headscale users create team-ops

# Create nodes under different users
headscale preauthkeys create --user team-admin --reusable
headscale preauthkeys create --user team-dev --reusable

# Update ACLs to restrict cross-team access
# Edit acl.yaml accordingly
```

## Upgrade

```bash
# Update image version in headscale.yaml
# Then apply changes
kubectl apply -k infrastructure/kubernetes/headscale/base/

# Watch rollout
kubectl rollout status -n headscale deployment/headscale
```

## Uninstall

```bash
# Delete all resources
kubectl delete -k infrastructure/kubernetes/headscale/base/

# Or delete namespace (removes everything)
kubectl delete namespace headscale
```

## Resources

- **Headscale Docs**: https://headscale.net/
- **GitHub**: https://github.com/juanfont/headscale
- **Tailscale Client Docs**: https://tailscale.com/kb/
- **ACL Policy Examples**: https://github.com/juanfont/headscale/tree/main/docs/examples

## Support

For Fluxibri-specific Headscale questions:
- **Docs**: [docs/customers/guides/headscale-setup.md](../../../docs/customers/guides/)
- **Forum**: https://community.fluxibri.org
- **GitHub Issues**: https://github.com/fluxibri/fluxibri_core/issues
