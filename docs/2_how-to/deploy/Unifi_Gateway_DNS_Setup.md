---
title: "OUTDATED - UniFi Gateway DNS Setup (use UniFi DNS Setup Updated)"
summary: Superseded by UniFi DNS Setup (Updated) with .lan domains and resilience notes
updated: 2025-12-16
---

Diese Anleitung ist ersetzt. Bitte nutze die aktuelle, konsolidierte Variante:

- `docs/2_how-to/deploy/Unifi_Simple_DNS_Setup.md` (UniFi DNS Setup (Updated))

Die neue Version deckt `.lan` Domains, Single-Device (/etc/hosts), UniFi Local DNS Records, Pi-hole, Mobile sowie den Verweis auf die DNS-Resilience-Runbook ab.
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
