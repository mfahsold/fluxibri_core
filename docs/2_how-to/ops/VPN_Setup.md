---
title: "VPN Setup & Troubleshooting"
summary: "Guide for configuring WireGuard VPN for remote access to the Fluxibri environment."
updated: 2026-03-07
---

# VPN Setup & Troubleshooting

This guide explains how to set up the WireGuard VPN to access the Fluxibri environment (`fluxibri.lan`, `<SUBNET>.x`) remotely while maintaining internet access.

## 1. Configuration (Split Tunnel)

To access the internal network without routing all internet traffic through the VPN (which can be slow), use a **Split Tunnel** configuration.

### Recommended Config (`WireGuard-Fluxibri-SplitTunnel.conf`)

```ini
[Interface]
PrivateKey = <YOUR_PRIVATE_KEY>
Address = <IP>/32
# DNS disabled to use local internet DNS (faster).
# Internal names (fluxibri.lan) must be in /etc/hosts.
# DNS = <IP>

[Peer]
PublicKey = FH85XMad+qaaWVkvBTYP+EO46nkk+sK5aoxhJH2mb1g=
# Only route Home LAN (<SUBNET>.x) and VPN IPs (<SUBNET>.x) through tunnel
AllowedIPs = <IP>/24, <IP>/24
Endpoint = fluxibri.ddns.net:51820
PersistentKeepalive = 25
```

## 2. Hostname Resolution

Since we disabled the VPN DNS to keep the internet fast, your computer needs to know how to find `fluxibri.lan`.

Add these lines to your `/etc/hosts` file (Linux/macOS) or `C:\Windows\System32\drivers\etc\hosts` (Windows):

```text
<NFS_SERVER_IP>  fluxibri.lan grafana.fluxibri.lan prometheus.fluxibri.lan n8n.fluxibri.lan openwebui.fluxibri.lan llama-box.fluxibri.lan searxng.fluxibri.lan
```

## 3. Troubleshooting

### "I can't access the internet"
*   **Cause**: You are likely using a "Full Tunnel" config (`AllowedIPs = 0.0.0.0/0`).
*   **Fix**: Change `AllowedIPs` to `<IP>/24, <IP>/24`.

### "I can't access fluxibri.lan in the browser"
*   **Cause 1 (HTTPS)**: The browser might force `https://`. Try `http://fluxibri.lan` explicitly.
*   **Cause 2 (Secure DNS)**: Browsers like Chrome/Firefox use "DNS over HTTPS" which ignores your `/etc/hosts` file.
    *   **Fix**: Go to Browser Settings -> Privacy & Security -> Security -> **Disable "Use Secure DNS"**.

### Linux Commands

```bash
# Start VPN
sudo wg-quick up fluxibri-wg

# Stop VPN
sudo wg-quick down fluxibri-wg

# Check Status
sudo wg show
```
