# DNS Troubleshooting Guide for fluxibri.lan

## Setup Overview

This Raspberry Pi (192.168.1.13) is running dnsmasq as a DNS server to resolve `*.fluxibri.lan` domains for the local network.

### Configuration Files
- **dnsmasq config**: `/etc/dnsmasq.d/fluxibri.conf`
- **dnsmasq logs**: `/var/log/dnsmasq.log`
- **hosts file**: `/etc/hosts`

---

## Quick Status Check on DNS Server (Pi)

```bash
# Check if dnsmasq is running
sudo systemctl status dnsmasq

# Check if listening on port 53
sudo ss -tulnp | grep :53

# View recent DNS queries
sudo tail -50 /var/log/dnsmasq.log

# Test DNS locally
getent hosts fluxibri.lan
curl -I http://fluxibri.lan
```

---

## Troubleshooting from Client Device (Laptop/Phone/etc)

### Step 1: Check Current DNS Server

**Windows:**
```cmd
ipconfig /all
# Look for "DNS Servers" - should show 192.168.1.13
```

**macOS:**
```bash
scutil --dns | grep nameserver
# Should show nameserver[0] : 192.168.1.13
```

**Linux:**
```bash
cat /etc/resolv.conf
# Should show: nameserver 192.168.1.13
```

**iOS/Android:**
- Settings → WiFi → Network Details → DNS
- Should show: 192.168.1.13

---

### Step 2: Test DNS Resolution Directly

**Test if the DNS server responds:**

**Windows:**
```cmd
nslookup fluxibri.lan 192.168.1.13
nslookup openwebui.fluxibri.lan 192.168.1.13
```

**macOS/Linux:**
```bash
dig @192.168.1.13 fluxibri.lan
dig @192.168.1.13 openwebui.fluxibri.lan

# Or using host command
host fluxibri.lan 192.168.1.13
```

**Expected result:** Should return `192.168.1.13`

---

### Step 3: Renew DHCP Lease

If DNS server is not 192.168.1.13, renew the DHCP lease:

**Windows:**
```cmd
ipconfig /release
ipconfig /renew
ipconfig /flushdns
```

**macOS:**
```bash
# Flush DNS cache
sudo dscacheutil -flushcache
sudo killall -HUP mDNSResponder

# Renew DHCP
sudo ipconfig set en0 DHCP
# or for WiFi: sudo ipconfig set en1 DHCP
```

**Linux:**
```bash
# Flush DNS cache
sudo systemd-resolve --flush-caches

# Renew DHCP lease
sudo dhclient -r
sudo dhclient

# Or if using NetworkManager
sudo nmcli connection down <connection-name>
sudo nmcli connection up <connection-name>
```

**iOS/Android:**
- Turn WiFi off and on
- Or: Forget network and reconnect

---

### Step 4: Test HTTP Access

Once DNS resolves, test HTTP access:

```bash
# Test main domain
curl -I http://fluxibri.lan

# Test subdomains
curl -I http://openwebui.fluxibri.lan
curl -I http://n8n.fluxibri.lan
curl -I http://grafana.fluxibri.lan
```

Or open in a browser:
- http://fluxibri.lan
- http://openwebui.fluxibri.lan
- http://n8n.fluxibri.lan
- http://searxng.fluxibri.lan
- http://grafana.fluxibri.lan

---

## Common Issues

### Issue 1: Client not getting DNS server from DHCP

**Check UniFi Gateway Settings:**
1. UniFi Controller → Settings → Networks → LAN
2. DHCP → DHCP Name Server should be "Manual"
3. DNS Server 1: `192.168.1.13`
4. DNS Server 2: `1.1.1.1`
5. DNS Server 3: `8.8.8.8`

**Force clients to renew:** Restart WiFi or renew DHCP lease

---

### Issue 2: dnsmasq not listening on network interface

**Check config:**
```bash
cat /etc/dnsmasq.d/fluxibri.conf
# Should contain:
#   interface=wlan0
#   bind-interfaces
#   address=/fluxibri.lan/192.168.1.13
```

**Restart dnsmasq:**
```bash
sudo systemctl restart dnsmasq
sudo systemctl status dnsmasq
```

---

### Issue 3: Firewall blocking DNS

**Check if port 53 is blocked:**
```bash
sudo iptables -L INPUT -n -v | grep dpt:53
```

**If blocked, allow DNS:**
```bash
sudo iptables -I INPUT -p udp --dport 53 -j ACCEPT
sudo iptables -I INPUT -p tcp --dport 53 -j ACCEPT
```

**Make persistent (requires iptables-persistent):**
```bash
sudo apt install iptables-persistent
sudo netfilter-persistent save
```

---

### Issue 4: DNS queries not appearing in logs

**Monitor logs in real-time:**
```bash
sudo tail -f /var/log/dnsmasq.log
```

**From client, try to resolve:**
```bash
nslookup fluxibri.lan 192.168.1.13
```

**If no queries appear in log:**
- Check firewall (Issue 3)
- Verify client is using correct DNS server (Step 1)
- Check network connectivity: `ping 192.168.1.13`

---

### Issue 5: Can resolve but can't access HTTP

**Check if Traefik is running:**
```bash
kubectl get pods -n kube-system | grep traefik
kubectl get svc -n kube-system traefik
```

**Check ingresses:**
```bash
kubectl get ingress --all-namespaces
```

**Test direct IP access:**
```bash
curl -I http://192.168.1.13
curl -H "Host: fluxibri.lan" http://192.168.1.13
```

---

## Verify Complete Setup

**On DNS Server (Pi):**
```bash
# 1. dnsmasq running and listening
sudo systemctl status dnsmasq
sudo ss -tulnp | grep :53

# 2. Config correct
cat /etc/dnsmasq.d/fluxibri.conf

# 3. Local resolution works
getent hosts fluxibri.lan
curl -I http://fluxibri.lan

# 4. Seeing queries in logs
sudo tail -20 /var/log/dnsmasq.log
```

**On Client Device:**
```bash
# 1. Using correct DNS server
# Windows: ipconfig /all
# Mac: scutil --dns | grep nameserver
# Linux: cat /etc/resolv.conf

# 2. Can query DNS server
nslookup fluxibri.lan 192.168.1.13

# 3. Domain resolves
ping fluxibri.lan

# 4. HTTP accessible
curl http://fluxibri.lan
```

---

## Advanced Diagnostics

### Capture DNS traffic
```bash
# On Pi, capture DNS queries
sudo tcpdump -i wlan0 port 53 -n

# On client, try to resolve
nslookup fluxibri.lan
```

### Check if client is caching DNS
```bash
# Windows - view DNS cache
ipconfig /displaydns

# macOS - no built-in command, but clear it
sudo dscacheutil -flushcache

# Linux - check systemd-resolved
systemd-resolve --statistics
```

### Test with different DNS tools
```bash
# Using dig (most detailed)
dig @192.168.1.13 fluxibri.lan

# Using nslookup
nslookup fluxibri.lan 192.168.1.13

# Using host
host fluxibri.lan 192.168.1.13

# Using getent (uses system resolver)
getent hosts fluxibri.lan
```

---

## Maintenance

### View dnsmasq logs
```bash
# Recent queries
sudo tail -50 /var/log/dnsmasq.log

# Follow in real-time
sudo tail -f /var/log/dnsmasq.log

# Search for specific domain
sudo grep "fluxibri.lan" /var/log/dnsmasq.log
```

### Restart dnsmasq after config changes
```bash
sudo systemctl restart dnsmasq
sudo systemctl status dnsmasq
```

### Check dnsmasq is auto-starting
```bash
sudo systemctl is-enabled dnsmasq
# Should show: enabled
```

---

## Quick Reference

| Service | Purpose | Port | Status Command |
|---------|---------|------|----------------|
| dnsmasq | DNS server for *.fluxibri.lan | 53 | `sudo systemctl status dnsmasq` |
| Traefik | Ingress controller / HTTP proxy | 80, 443 | `kubectl get svc -n kube-system traefik` |
| Avahi | mDNS/Zeroconf (for .local) | 5353 | `systemctl status avahi-daemon` |

| Domain | IP | Purpose |
|--------|-----|---------|
| fluxibri.lan | 192.168.1.13 | Main splash screen |
| openwebui.fluxibri.lan | 192.168.1.13 | Open WebUI interface |
| n8n.fluxibri.lan | 192.168.1.13 | n8n automation |
| searxng.fluxibri.lan | 192.168.1.13 | SearXNG search |
| grafana.fluxibri.lan | 192.168.1.13 | Grafana monitoring |
| kubeai.fluxibri.lan | 192.168.1.13 | KubeAI API |
| comfyui.fluxibri.lan | 192.168.1.13 | ComfyUI interface |

---

## Contact & Support

If issues persist:
1. Check Pi is online: `ping 192.168.1.13`
2. Check Pi static IP hasn't changed in UniFi
3. Verify UniFi DHCP settings are correct
4. Try accessing by IP: `http://192.168.1.13`
