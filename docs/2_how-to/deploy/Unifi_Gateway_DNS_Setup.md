---
title: "Unifi Gateway DNS Setup for Fluxibri Platform"
summary: Configure local DNS on Unifi UCG to access Fluxibri services via friendly domain names
updated: 2025-11-05
---

## Overview

This guide shows you how to configure your Unifi Gateway (UCG) to resolve `*.fluxibri.local` domain names to your Kubernetes cluster IP address.

## Prerequisites

- Unifi Gateway (UCG) or UniFi Dream Machine
- Admin access to UniFi Network application
- Kubernetes cluster IP: **192.168.1.12** (or your Traefik LoadBalancer IP)

## Quick Recommendation

**Can't find DNS settings in UniFi?** The easiest solution is to use `/etc/hosts` on your computer (see "Alternative: /etc/hosts File" below). This takes 30 seconds and works immediately.

For network-wide DNS, UniFi's interface can be confusing - follow the methods below based on your device and software version.

## Service Addresses

After configuration, these services will be accessible:

| Service | URL | Description |
|---------|-----|-------------|
| Landing Page | http://fluxibri.local | Main splash screen with service links |
| Open WebUI | http://openwebui.fluxibri.local | AI chat interface |
| n8n | http://n8n.fluxibri.local | Workflow automation |
| SearXNG | http://searxng.fluxibri.local | Privacy-focused search |
| Grafana | http://grafana.fluxibri.local | Monitoring dashboards |

---

## ⚡ Quick Start: /etc/hosts Method (Recommended for Single Computer)

**This is the fastest way to get started.** If you only need access from one computer:

### macOS/Linux:
```bash
sudo nano /etc/hosts
```

### Windows:
Run Notepad as Administrator, then open:
```
C:\Windows\System32\drivers\etc\hosts
```

**Add these lines:**
```
192.168.1.12 fluxibri.local
192.168.1.12 openwebui.fluxibri.local
192.168.1.12 n8n.fluxibri.local
192.168.1.12 searxng.fluxibri.local
192.168.1.12 grafana.fluxibri.local
```

**Save the file** and immediately test:
```bash
ping fluxibri.local
```

Then open your browser to: **http://fluxibri.local**

✅ **Done!** Skip the UniFi configuration below unless you need network-wide DNS.

---

## Method 1: Local DNS Records via Client Devices (Easiest for UCG)

**Note**: UniFi Network 7.2+ supports Local DNS Records, but the interface varies by device model.

### Option A: Using the "Clients" Page (Simplest)

This works by creating a "dummy" client entry for your Kubernetes cluster IP:

1. **Log into UniFi Network Application**
   - Navigate to your UCG admin interface (usually `https://192.168.1.1` or `https://unifi.ui.com`)
   - Sign in with your admin credentials

2. **Create Fixed IP Assignments**
   - Click **Clients** in the left sidebar
   - If you see your Kubernetes node in the list, select it
   - If not, you'll need to use Option B below

3. **For each service, add a Local DNS Record**:
   - Click on the client device
   - Go to **Settings** (or click the edit icon)
   - Enable **Fixed IP Address**
   - Set IP to `192.168.1.12`
   - Enable **Local DNS Record**
   - Enter hostname (e.g., `fluxibri`, `openwebui`, `n8n`, etc.)
   - Click **Apply**

**Limitation**: This method requires one "client" entry per hostname, which can be tedious for multiple services.

### Option B: Direct DNS Records (UniFi Network 8.2+)

**Check your UniFi Network version first**: Settings > System > About

If you have version 8.2 or higher:

1. **Navigate to Settings**
   - Click **Settings** (gear icon) in the bottom left

2. **Look for DNS Section**
   - Try: **Settings > DNS** (top-level menu item)
   - Or: **Settings > System > Advanced > DNS**
   - Or: **Settings > Profiles > DNS Records**

   **Note**: The exact location varies by UniFi Network version and device model.

3. **Add DNS Records**
   - Click **Create New** or **Add Record**
   - Select **Host (A)** record type
   - Enter the following records:

   | Hostname | IP Address | Type |
   |----------|------------|------|
   | fluxibri.local | 192.168.1.12 | A |
   | openwebui.fluxibri.local | 192.168.1.12 | A |
   | n8n.fluxibri.local | 192.168.1.12 | A |
   | searxng.fluxibri.local | 192.168.1.12 | A |
   | grafana.fluxibri.local | 192.168.1.12 | A |

4. **Apply Changes**
   - Click **Apply** or **Save**
   - Wait 30-60 seconds for the changes to propagate

**If you cannot find the DNS Records section**, your UCG may not support this feature directly. Use Method 2 or 3 instead.

## Method 2: Wildcard DNS (Alternative)

**Note:** UniFi doesn't support wildcard DNS records natively. If you need wildcard DNS, consider Method 3.

## Method 3: Custom DNS Server (Advanced)

If you need wildcard DNS (`*.fluxibri.local`), you can set up a custom DNS server:

### Option A: dnsmasq on the Kubernetes cluster

1. **Deploy dnsmasq to Kubernetes**:
   ```bash
   kubectl apply -f deploy/k3s/dnsmasq.yaml
   ```

2. **Configure UniFi to use custom DNS**:
   - Settings > Networks > [Your Network] > DHCP
   - Set **DHCP DNS Server** to your Kubernetes node IP (192.168.1.12)

### Option B: Pi-hole or AdGuard Home

Deploy Pi-hole or AdGuard Home and configure it as your network's DNS server.

## Verification

After configuring DNS, test from any device on your network:

```bash
# Test DNS resolution
nslookup fluxibri.local
nslookup openwebui.fluxibri.local

# Test HTTP access
curl http://fluxibri.local
curl http://openwebui.fluxibri.local
```

Or simply open a web browser and navigate to:
- http://fluxibri.local

You should see the Fluxibri Platform splash screen with links to all services.

## Troubleshooting

### DNS not resolving

1. **Clear DNS cache on client device**:
   ```bash
   # macOS
   sudo dscacheutil -flushcache; sudo killall -HUP mDNSResponder

   # Windows
   ipconfig /flushdns

   # Linux
   sudo systemd-resolve --flush-caches
   ```

2. **Check DNS server in use**:
   ```bash
   # macOS/Linux
   nslookup fluxibri.local

   # Windows
   nslookup fluxibri.local
   ```

   The server should be your UCG IP (e.g., 192.168.1.1)

3. **Verify DNS records in UniFi**:
   - Settings > Networks > [Network] > DHCP > DNS
   - Ensure records are saved and applied

### Can resolve but can't connect

1. **Check ingress status**:
   ```bash
   kubectl get ingress -A
   ```

   All ingresses should show your cluster IPs in the ADDRESS column

2. **Check pod status**:
   ```bash
   kubectl get pods -n kubeai-system
   ```

   All pods should be Running

3. **Test directly with IP**:
   ```bash
   curl http://192.168.1.12
   ```

   If this works but the domain doesn't, it's a DNS issue

### Services show 404 or 502

1. **Check service endpoints**:
   ```bash
   kubectl get svc -n kubeai-system
   ```

2. **Check Traefik logs**:
   ```bash
   kubectl logs -n kube-system -l app.kubernetes.io/name=traefik
   ```

## Security Considerations

1. **These services are HTTP only** - No encryption in transit
   - Fine for internal home network
   - Do NOT expose to internet without TLS

2. **n8n has Basic Auth enabled**:
   - Username: `fluxibri`
   - Password: `Ham2025c0deA1` (change this!)
   - Update in: `deploy/k3s/n8n.yaml`

3. **Grafana credentials**:
   - Check `.env` file for `FLUXIBRI_MON_GRAFANA_ADMIN_USER` and password

4. **Open WebUI**:
   - First user to register becomes admin
   - Register immediately after setup

## Next Steps

1. Visit http://fluxibri.local to see your splash screen
2. Click on Open WebUI to start chatting with AI models
3. Click on n8n to create automation workflows
4. Click on Grafana to view monitoring dashboards

## References

- UniFi Network Application: https://help.ui.com/
- Traefik Documentation: https://doc.traefik.io/traefik/
- Kubernetes Ingress: https://kubernetes.io/docs/concepts/services-networking/ingress/
