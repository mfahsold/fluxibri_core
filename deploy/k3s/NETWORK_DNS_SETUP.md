# Network-Wide DNS Configuration for fluxibri.lan

This document describes how to configure network-wide DNS access to your Fluxibri cluster services.

## Overview

The Kubernetes cluster exposes a DNS service (CoreDNS) that resolves `*.fluxibri.lan` domains to cluster services. This allows all computers on your network to access cluster services by name.

## DNS Service Configuration

**Service**: `coredns-external` in namespace `kube-system`
**Type**: LoadBalancer
**Exposed IPs**: All cluster node IPs
**Ports**: 53/UDP and 53/TCP

**Available Node IPs**:
- 192.168.1.12 (raspillm8850)
- 192.168.1.15 (codeaijetson-desktop)
- 192.168.1.16 (codeai-fluxibriserver) **[Primary DNS Server]**
- 192.168.1.17 (pi-worker-1)
- 192.168.1.237 (matthias-thinkpad-t14s-gen-6)
- 192.168.1.37 (codeai-worker-amd64)

## Available Services

All services are accessible via `*.fluxibri.lan` domains and resolve to **192.168.1.16**:

- `fluxibri.lan` - Main cluster endpoint
- `comfyui.fluxibri.lan` - ComfyUI (AI image generation)
- `openwebui.fluxibri.lan` - Open WebUI
- `grafana.fluxibri.lan` - Grafana monitoring
- `searxng.fluxibri.lan` - SearXNG search
- `kubeai.fluxibri.lan` - KubeAI
- `n8n.fluxibri.lan` - n8n automation
- `mcpo.fluxibri.lan` - MCPO

## Network-Wide DNS Configuration

### Option 1: Configure Router/DHCP DNS (Recommended)

Configure your router to use the cluster DNS for all devices:

1. Access your router's admin interface
2. Navigate to DHCP/DNS settings
3. Set **Primary DNS Server** to: `192.168.1.16`
4. Set **Secondary DNS Server** to: `8.8.8.8` (Google DNS as fallback)
5. Save and restart DHCP service

**Advantages**:
- All devices on network get DNS automatically
- No per-device configuration needed
- Fallback to Google DNS for external queries

### Option 2: Configure Individual Devices

#### Linux/macOS
Edit `/etc/resolv.conf` or use NetworkManager:

```bash
# Temporary (will be overwritten on reboot)
sudo bash -c 'echo "nameserver 192.168.1.16" > /etc/resolv.conf.tmp && cat /etc/resolv.conf >> /etc/resolv.conf.tmp && mv /etc/resolv.conf.tmp /etc/resolv.conf'
```

For permanent configuration on Ubuntu/Debian with systemd-resolved:
```bash
sudo bash -c 'echo -e "[Resolve]\nDNS=192.168.1.16\nFallbackDNS=8.8.8.8" > /etc/systemd/resolved.conf.d/fluxibri.conf'
sudo systemctl restart systemd-resolved
```

#### Windows
1. Open **Network and Sharing Center**
2. Click your network connection
3. Click **Properties**
4. Select **Internet Protocol Version 4 (TCP/IPv4)**
5. Click **Properties**
6. Select **Use the following DNS server addresses**
7. **Preferred DNS**: `192.168.1.16`
8. **Alternate DNS**: `8.8.8.8`
9. Click **OK**

#### macOS
1. Open **System Preferences** → **Network**
2. Select your network connection
3. Click **Advanced**
4. Go to **DNS** tab
5. Click **+** and add `192.168.1.16`
6. Click **OK** then **Apply**

### Option 3: Router DNS Forwarding

Configure your router to forward `*.fluxibri.lan` queries to the cluster:

Most routers don't support conditional forwarding, but if yours does (pfSense, OPNsense, etc.):

1. Add DNS forwarding rule:
   - Domain: `fluxibri.lan`
   - DNS Server: `192.168.1.16`
2. Keep existing DNS for all other queries

## Testing DNS Configuration

Test DNS resolution from any device on your network:

```bash
# Test using nslookup
nslookup comfyui.fluxibri.lan 192.168.1.16

# Test using dig
dig @192.168.1.16 comfyui.fluxibri.lan

# Test using your default DNS
nslookup comfyui.fluxibri.lan
```

Expected output:
```
Server:		192.168.1.16
Address:	192.168.1.16#53

Name:	comfyui.fluxibri.lan
Address: 192.168.1.16
```

## Accessing Services

Once DNS is configured, access services directly in your browser:

- http://comfyui.fluxibri.lan
- http://grafana.fluxibri.lan
- http://openwebui.fluxibri.lan
- etc.

## Troubleshooting

### DNS queries timeout
- Check if port 53 is blocked by firewall
- Verify CoreDNS pods are running: `kubectl get pods -n kube-system -l k8s-app=kube-dns`
- Check LoadBalancer service: `kubectl get svc coredns-external -n kube-system`

### NXDOMAIN errors
- Verify NodeHosts entries: `kubectl get configmap coredns -n kube-system -o jsonpath='{.data.NodeHosts}'`
- Check CoreDNS logs: `kubectl logs -n kube-system -l k8s-app=kube-dns`

### Can resolve but can't access service
- Test ingress: `curl -H "Host: comfyui.fluxibri.lan" http://192.168.1.16`
- Check ingress status: `kubectl get ingress -A`
- Verify service endpoints: `kubectl get endpoints -n kubeai-system comfyui`

## Maintenance

### Updating DNS Entries

To add new services to DNS, edit the CoreDNS ConfigMap:

```bash
kubectl edit configmap coredns -n kube-system
```

Add new domains to the line with `192.168.1.16`:
```
192.168.1.16 codeai-fluxibriserver codeai-FluxibriServer openwebui.fluxibri.lan ... newservice.fluxibri.lan
```

Then restart CoreDNS:
```bash
kubectl rollout restart deployment coredns -n kube-system
```

### Making Changes Persistent

K3s manages the CoreDNS ConfigMap, so changes may be reverted. To make persistent changes:

1. Create a ConfigMap patch file:
```yaml
# /var/lib/rancher/k3s/server/manifests/coredns-custom.yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: coredns
  namespace: kube-system
data:
  NodeHosts: |
    192.168.1.12 raspillm8850 raspiLlm8850
    192.168.1.15 codeaijetson-desktop
    192.168.1.16 codeai-fluxibriserver codeai-FluxibriServer openwebui.fluxibri.lan grafana.fluxibri.lan searxng.fluxibri.lan kubeai.fluxibri.lan n8n.fluxibri.lan comfyui.fluxibri.lan mcpo.fluxibri.lan fluxibri.lan
    192.168.1.17 pi-worker-1
    192.168.1.37 codeai-worker-amd64
    192.168.1.237 matthias-thinkpad-t14s-gen-6 matthias-ThinkPad-T14s-Gen-6
```

2. K3s will automatically apply this on startup

## Architecture

```
┌─────────────────┐
│  Your Computer  │
│                 │
│ Browser Request │
│ comfyui.fluxibri.lan
└────────┬────────┘
         │
         │ DNS Query (Port 53)
         ▼
┌─────────────────────────────┐
│  Cluster Node: 192.168.1.16 │
│                             │
│  ┌───────────────────┐      │
│  │ CoreDNS External  │      │
│  │ LoadBalancer      │      │
│  │ (Port 53)         │      │
│  └─────────┬─────────┘      │
│            │                │
│            ▼                │
│  ┌───────────────────┐      │
│  │ CoreDNS Pods      │      │
│  │ (Hosts Plugin)    │      │
│  └─────────┬─────────┘      │
│            │                │
│  Returns: 192.168.1.16     │
└────────────┼────────────────┘
             │
             │ HTTP Request
             ▼
┌─────────────────────────────┐
│  Traefik Ingress            │
│  (Port 80/443)              │
│                             │
│  Routes based on Host:      │
│  - comfyui.fluxibri.lan     │
│  - grafana.fluxibri.lan     │
│  etc.                       │
└─────────────┬───────────────┘
              │
              ▼
┌─────────────────────────────┐
│  Kubernetes Services        │
│  - ComfyUI Service          │
│  - Grafana Service          │
│  etc.                       │
└─────────────────────────────┘
```

## Files

- CoreDNS External Service: `/home/matthias/fluxibri_core/deploy/k3s/core/system/coredns-external.yaml`
- CoreDNS ConfigMap: `kubectl get configmap coredns -n kube-system`

## Notes

- DNS resolution requires CoreDNS LoadBalancer service to be running
- All `*.fluxibri.lan` domains resolve to the same IP (192.168.1.16)
- Traefik ingress controller handles routing to the correct service based on Host header
- External DNS queries are forwarded to upstream resolvers (configured in `/etc/resolv.conf` on nodes)
