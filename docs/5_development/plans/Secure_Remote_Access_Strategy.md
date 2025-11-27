---
title: "Secure Remote Access Strategy (SOTA 2025)"
summary: "Analysis and recommendations for securely exposing Fluxibri services using modern Zero Trust principles."
updated: 2025-11-27
---

# Secure Remote Access Strategy (SOTA 2025)

The current setup (WireGuard + `/etc/hosts` + HTTP) is functional but fragile and lacks modern security features like identity-aware access control and automatic HTTPS.

This document outlines the State-of-the-Art (SOTA) options for 2025 to securely expose the Fluxibri environment.

## 1. The Problem with the Current Setup
*   **Fragile DNS**: Relies on manual `/etc/hosts` entries on every client device.
*   **Browser Issues**: Modern browsers force HTTPS or use Secure DNS, breaking local resolution.
*   **No Identity Layer**: Once connected to VPN, a user has full network access (unless firewall rules are very strict).
*   **Certificate Warnings**: Self-signed certs cause browser warnings and "Not Secure" indicators.

## 2. Recommended Solution: Tailscale (Zero Trust Mesh)

**Tailscale** is the industry standard for "Zero Trust Network Access" (ZTNA) for homelabs and small teams. It builds on WireGuard but adds a control plane for identity and routing.

### Why it solves your problems:
1.  **MagicDNS**: Automatically resolves hostnames (e.g., `http://fluxibri`) for all connected devices. No `/etc/hosts` needed.
2.  **Automatic HTTPS**: Tailscale issues valid SSL certificates for your machines (`machine.domain.ts.net`). No browser warnings.
3.  **Identity-Based Access**: You log in with GitHub/Google/Microsoft. You can define ACLs (e.g., "User X can only access Grafana").
4.  **NAT Traversal**: Works even if your home IP changes or is behind a strict firewall (CGNAT).

### Implementation Plan
1.  **Install Tailscale** on the Fluxibri Gateway (Raspberry Pi) and your Laptop.
2.  **Advertise Routes**: Configure the Gateway to advertise the `192.168.1.0/24` subnet.
3.  **Enable MagicDNS**: In the Tailscale Admin Console.
4.  **HTTPS**: Enable "Tailscale HTTPS" to get valid certificates.

## 3. Alternative: Cloudflare Tunnel (Public Exposure)

If you want to access services *without* installing a VPN client on every device (e.g., from a work computer or phone browser directly).

*   **How it works**: A lightweight daemon (`cloudflared`) runs on your cluster and creates an outbound tunnel to Cloudflare.
*   **Security**: You configure "Cloudflare Access" to require a login (Email code, Google, GitHub) before the user sees the app.
*   **Pros**: No client software needed; valid public HTTPS (`https://grafana.yourdomain.com`).
*   **Cons**: Traffic passes through Cloudflare (privacy concern for some); requires a domain name.

## 4. Alternative: Traefik + Let's Encrypt (Self-Hosted)

If you want to keep everything strictly private but fix the HTTPS warnings.

*   **Setup**: Configure Traefik (which you already use) to use **DNS Challenge** with Let's Encrypt.
*   **Result**: You get valid wildcard certificates (`*.fluxibri.lan` or `*.yourdomain.com`) that resolve to private IPs (`192.168.1.x`).
*   **Requirement**: You need a real domain name (e.g., `fluxibri.net`) even if it points to private IPs.

## Recommendation

**Migrate to Tailscale.**
It is the most robust solution for a "distributed homelab" like Fluxibri. It fixes the DNS and HTTPS issues natively and requires the least maintenance.

### Next Steps
1.  Create a Tailscale account (free).
2.  Install `tailscale` on the Gateway and Laptop.
3.  Disable the manual WireGuard interface (`sudo wg-quick down fluxibri-wg`).
