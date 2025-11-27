---
title: "Fluxibri Platform Services Overview"
summary: Quick reference for all Fluxibri platform services and access URLs
updated: 2025-11-05
---

## Service Access URLs

After configuring DNS on your Unifi Gateway, access services at:

| Service | URL | Status | Description |
|---------|-----|--------|-------------|
| **Landing Page** | http://fluxibri.local | ✅ Active | Main splash screen with service selector |
| **Open WebUI** | http://openwebui.fluxibri.local | ✅ Active | ChatGPT-like AI interface |
| **n8n** | http://n8n.fluxibri.local | ✅ Active | Workflow automation platform |
| **SearXNG** | http://searxng.fluxibri.local | ✅ Active | Privacy-focused search engine |
| **Grafana** | http://grafana.fluxibri.local | ✅ Active | Monitoring dashboards |

## Architecture

```
┌─────────────────────────────────────────────────────┐
│              Unifi Gateway (UCG)                    │
│          DNS: *.fluxibri.local → 192.168.1.13       │
└─────────────────────────────────────────────────────┘
                        │
                        ▼
┌─────────────────────────────────────────────────────┐
│         Traefik Ingress Controller (K3s)            │
│          LoadBalancer: 192.168.1.13:80              │
└─────────────────────────────────────────────────────┘
                        │
        ┌───────────────┼───────────────┬─────────┐
        ▼               ▼               ▼         ▼
   ┌────────┐    ┌──────────┐    ┌─────────┐  ┌─────────┐
   │Splash  │    │OpenWebUI │    │  n8n    │  │SearXNG  │
   │Screen  │    │          │    │         │  │         │
   └────────┘    └──────────┘    └─────────┘  └─────────┘
                                       │
                                       ▼
                                  ┌──────────┐
                                  │PostgreSQL│
                                  └──────────┘
```

## Credentials

### n8n
- **URL**: http://n8n.fluxibri.local
- **Basic Auth**:
  - Username: `fluxibri`
  - Password: `Ham2025c0deA1` ⚠️ **Change this immediately!**
- **First login**: Create owner account after basic auth

### Grafana
- **URL**: http://grafana.fluxibri.local
- **Credentials**:
  - Username: `admin`
  - Password: Check `.env` for `FLUXIBRI_MON_GRAFANA_ADMIN_PASSWORD`
  - Default: `Ham2025c0deA1`

### Open WebUI
- **URL**: http://openwebui.fluxibri.local
- **First user becomes admin** - register immediately!
- No authentication enabled by default (local network only)

### SearXNG
- **URL**: http://searxng.fluxibri.local
- No authentication required

## Kubernetes Resources

All services run in the `kubeai-system` namespace except Grafana (in `prometheus`):

```bash
# Check all services
kubectl get all -n kubeai-system

# Check ingresses
kubectl get ingress -A

# Check n8n specifically
kubectl get pods -n kubeai-system -l app=n8n
kubectl logs -n kubeai-system -l app=n8n

# Check splash screen
kubectl get pods -n kubeai-system -l app=splash-screen
```

## Storage

All services use persistent storage:

| Service | PVC Name | Size | Storage Class |
|---------|----------|------|---------------|
| n8n | n8n-pvc | 5Gi | local-path |
| PostgreSQL | postgres-n8n-pvc | 5Gi | local-path |
| Open WebUI | data-open-webui-0 | 5Gi | local-path |

```bash
# Check PVCs
kubectl get pvc -n kubeai-system
```

## Configuration Files

| File | Purpose |
|------|---------|
| `deploy/k3s/splash-screen.yaml` | Landing page deployment |
| `deploy/k3s/ingress-openwebui.yaml` | OpenWebUI ingress |
| `deploy/k3s/ingress-searxng.yaml` | SearXNG ingress |
| `deploy/k3s/ingress-grafana.yaml` | Grafana ingress |
| `deploy/k3s/n8n.yaml` | n8n + PostgreSQL deployment |

## Updating the Splash Screen

The splash screen HTML is stored in a ConfigMap. To update:

1. Edit the ConfigMap:
   ```bash
   kubectl edit configmap splash-screen-html -n kubeai-system
   ```

2. Restart the pod to pick up changes:
   ```bash
   kubectl rollout restart deployment splash-screen -n kubeai-system
   ```

## Security Recommendations

⚠️ **Important**: These services are HTTP-only and intended for internal network use.

### Immediate Actions:
1. **Change n8n password** in `deploy/k3s/n8n.yaml`
2. **Change Grafana password** in `.env`
3. **Register first user** in Open WebUI (becomes admin)
4. **Disable signup** in Open WebUI after registering

### For Production/Internet Exposure:
1. Enable TLS with cert-manager and Let's Encrypt
2. Add authentication to all services
3. Use strong, unique passwords
4. Enable firewall rules
5. Consider VPN access only

## Monitoring

Access Grafana at http://grafana.fluxibri.local to monitor:
- Kubernetes cluster health
- Pod resource usage
- n8n workflow execution metrics
- System metrics (CPU, memory, disk)

## Troubleshooting

### Service not accessible

```bash
# Check pod status
kubectl get pods -n kubeai-system

# Check ingress
kubectl get ingress -A

# Check Traefik logs
kubectl logs -n kube-system -l app.kubernetes.io/name=traefik

# Test direct access
curl http://192.168.1.13
```

### n8n database issues

```bash
# Check PostgreSQL
kubectl logs -n kubeai-system -l app=postgres-n8n

# Check n8n logs
kubectl logs -n kubeai-system -l app=n8n

# Restart n8n
kubectl rollout restart deployment n8n -n kubeai-system
```

### DNS not resolving

1. Configure DNS in Unifi Gateway (see `Unifi_Gateway_DNS_Setup.md`)
2. Or add to `/etc/hosts` on client machines
3. Clear DNS cache on client

## Next Steps

1. **Configure DNS**: Follow `Unifi_Gateway_DNS_Setup.md`
2. **Access splash screen**: Navigate to http://fluxibri.local
3. **Secure services**: Change default passwords
4. **Create workflows**: Start building in n8n
5. **Monitor system**: Check Grafana dashboards

## References

- [Unifi Gateway DNS Setup](./Unifi_Gateway_DNS_Setup.md)
- [n8n Documentation](https://docs.n8n.io/)
- [Open WebUI Documentation](https://docs.openwebui.com/)
- [Traefik Documentation](https://doc.traefik.io/traefik/)
