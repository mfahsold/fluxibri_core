---
title: "Troubleshooting: WireGuard Connectivity & Internet Loss"
summary: "Analysis of why the Linux WireGuard client loses internet access and requires restarts, while iOS works fine."
updated: 2025-11-27
---

# Root Cause Analysis: WireGuard Connectivity Issues

## The Symptoms
1.  **Internet Loss**: When VPN is active, the browser cannot open websites, even though `curl` in the terminal works.
2.  **Zombie State**: After deactivating VPN, internet remains broken until a reboot.
3.  **Discrepancy**: iOS client works fine for accessing the Gateway (`192.168.1.1`).

## The Diagnosis

### 1. Why the Internet "Breaks" (DNS Split-Brain)
The issue is not the connection itself (we proved `curl` works), but **DNS Resolution**.
*   **Linux Behavior**: When `wg-quick` starts, it tries to update the system DNS settings (`/etc/resolv.conf` or `systemd-resolved`).
*   **The Conflict**: Your browser (Chrome/Firefox) often uses "Secure DNS" (DNS-over-HTTPS). When the VPN is active, the routing table changes. The browser tries to reach its secure DNS server, but the route might be ambiguous or the latency triggers a fallback that fails.
*   **Why Restart?**: If `wg-quick` is stopped forcefully or crashes, it fails to restore the original DNS settings. Your laptop is left looking for a DNS server that is no longer reachable. A reboot resets the network stack.

### 2. Why iOS Works (and Linux doesn't)
*   **iOS**: The operating system strictly isolates the VPN network stack. The WireGuard app uses Apple's "Network Extension" framework, which handles Split Tunneling cleanly.
*   **Linux**: The VPN interface shares the global kernel routing table. It's much more "raw". If the config isn't 100% perfect for your specific distribution (Ubuntu/Debian/Fedora), it breaks the global connectivity.

### 3. Why you can't reach the Server (`192.168.1.12`)
*   **The Error**: `Destination Host Unreachable` from `192.168.3.1` (The UCG Gateway).
*   **The Cause**: The **Unifi Firewall**.
    *   You can reach `192.168.1.1` because that IS the router. It always allows access to itself.
    *   You cannot reach `192.168.1.12` because the router blocks traffic from the "VPN Network" to the "LAN Network" by default.
    *   *Prediction*: If you tried to ping `.13` from your iPhone, it would likely fail too.

## The Solution Path

We are currently in a "Catch-22":
1.  We want **Tailscale** because it fixes the DNS/Internet issues (it behaves like the iOS app).
2.  To install Tailscale, we need to SSH into the server (`.13`).
3.  To SSH into the server, we need the **WireGuard VPN** to work.
4.  For the WireGuard VPN to reach the server, we need a **Firewall Rule**.

### Immediate Action Required
We must fix the Unifi Firewall rule **one last time** to open the door for the installation.

1.  Connect WireGuard (even if internet breaks).
2.  Open `https://192.168.1.1` (this works).
3.  Add the Firewall Rule: **Allow Traffic from VPN Network to LAN Network**.
4.  SSH into `.13` and install Tailscale.
5.  Delete WireGuard forever.
