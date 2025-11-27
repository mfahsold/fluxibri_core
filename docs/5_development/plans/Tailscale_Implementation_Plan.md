---
title: "Plan: Tailscale Implementation Strategy"
summary: "Step-by-step plan to migrate from WireGuard to a Tailscale Subnet Router setup for the Homelab."
updated: 2025-11-27
---

# Tailscale Implementation Plan

## Objective
Replace the manual WireGuard VPN (hosted on UCG Ultra) with a Zero Trust Mesh (Tailscale) to enable seamless, secure remote access to the Homelab (`192.168.1.x`) without port forwarding or manual client configuration.

## Architecture

*   **Gateway**: UCG Ultra (remains the internet gateway, but no longer the VPN endpoint).
*   **Subnet Router**: A permanent node inside the Homelab (e.g., K3s Master `192.168.1.13`). This node will bridge the Tailscale mesh to the local LAN.
*   **Client**: ThinkPad T14s (and other devices).

## Implementation Steps

### Phase 1: Preparation (Current Status)
1.  [x] **Activate WireGuard**: Establish a temporary connection from the Client (ThinkPad) to the Homelab to gain administrative access.
    *   *Status*: Handshake active, but ping to `192.168.1.13` currently failing (Firewall/Routing issue?).
2.  [ ] **Verify Connectivity**: Ensure SSH access to the target Subnet Router node (`192.168.1.13`).

### Phase 2: Deployment (On Homelab Node)
1.  **SSH into Node**: Connect to `192.168.1.13` via the WireGuard tunnel.
2.  **Install Tailscale**:
    ```bash
    curl -fsSL https://tailscale.com/install.sh | sh
    ```
3.  **Configure Subnet Routing**:
    ```bash
    sudo tailscale up --advertise-routes=192.168.1.0/24
    ```
    *Note: This advertises the entire Homelab subnet to the mesh.*

### Phase 3: Configuration (Tailscale Admin Console)
1.  **Approve Route**: In the web console, enable the advertised route (`192.168.1.0/24`) for the Homelab node.
2.  **Enable MagicDNS**: Turn on MagicDNS to resolve hostnames automatically.
3.  **Enable HTTPS**: Generate certificates for internal services.

### Phase 4: Transition
1.  **Connect Client**: Ensure ThinkPad is connected to Tailscale.
2.  **Test Access**: Attempt to reach `http://192.168.1.13` (or other services) *without* WireGuard active.
3.  **Decommission WireGuard**: Once stable, disable the WireGuard interface on the Client.

## Troubleshooting
*   **WireGuard Connectivity**: If ping fails, check UCG Ultra Firewall rules ("LAN Local" or "LAN In") to ensure the WireGuard network (`192.168.3.x`) is allowed to access the LAN (`192.168.1.x`).
