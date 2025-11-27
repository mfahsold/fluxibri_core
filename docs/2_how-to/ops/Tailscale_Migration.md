---
title: "Migration: WireGuard to Tailscale"
summary: "Step-by-step guide to implementing a Zero Trust Mesh network using Tailscale, replacing the manual WireGuard setup."
updated: 2025-11-27
---

# Migration Guide: WireGuard to Tailscale

This guide details how to migrate from a manual WireGuard setup to a Tailscale Zero Trust Mesh. This will solve DNS resolution issues, HTTPS warnings, and simplify remote access.

## Prerequisites
- **Tailscale Account**: Create a free account at [tailscale.com](https://tailscale.com) (Free for up to 3 users/100 devices).
- **Root Access**: You need `sudo` rights on the Linux Gateway.

## Architecture Change

| Component | Old Setup (WireGuard) | New Setup (Tailscale) |
| :--- | :--- | :--- |
| **Gateway** | Runs `wg-quick`, manual routing tables. | Runs `tailscaled`, acts as **Subnet Router**. |
| **Client** | Manual config file, `/etc/hosts` edits. | Tailscale App, auto-discovered routes & DNS. |
| **Access** | IP-based (`192.168.0.218`). | Name-based (`fluxibri`, `grafana`) or MagicDNS IP. |

---

## Step 1: Install on Gateway (Linux Server)

We will configure this machine (`192.168.0.218`) to act as a **Subnet Router**. This allows you to access *other* devices on your home network (like your router, printer, or other servers) through the mesh.

1.  **Install Tailscale**:
    ```bash
    curl -fsSL https://tailscale.com/install.sh | sh
    ```

2.  **Enable IP Forwarding** (if not already enabled for WireGuard):
    ```bash
    echo 'net.ipv4.ip_forward = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf
    echo 'net.ipv6.conf.all.forwarding = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf
    sudo sysctl -p /etc/sysctl.d/99-tailscale.conf
    ```

3.  **Start Tailscale & Advertise Subnet**:
    This command connects the machine and tells Tailscale "I can route traffic to `192.168.0.0/24`".
    ```bash
    sudo tailscale up --advertise-routes=192.168.0.0/24
    ```
    *Follow the link printed in the terminal to authenticate.*

---

## Step 2: Configure Admin Console (Critical!)

By default, advertised routes are **disabled** for security. You must approve them.

1.  Go to the [Tailscale Admin Console](https://login.tailscale.com/admin/machines).
2.  Find your Linux Gateway in the list.
3.  Click the **three dots (...)** > **Edit route settings**.
4.  Toggle the switch for `192.168.0.0/24` to **ON**.

---

## Step 3: Install on Client (Laptop/Phone)

1.  **Download**: Install the Tailscale app for your OS (macOS, Windows, iOS, Android).
2.  **Login**: Use the same account as Step 1.
3.  **Connect**: Turn the toggle to "Active".

**That's it.** You should now be able to ping `192.168.0.218` from your laptop, even if you are in a different city.

---

## Step 4: Enable MagicDNS & HTTPS (The "SOTA" Part)

To fix your browser issues, we enable the advanced features.

1.  **MagicDNS**:
    - In the Admin Console, go to **DNS**.
    - Enable **MagicDNS**.
    - Now you can access this server using its machine name (e.g., `http://fluxibri-core`).

2.  **HTTPS Certificates**:
    - In the Admin Console, go to **DNS** > **HTTPS Certificates**.
    - Click **Enable HTTPS**.
    - On the Linux Gateway, run:
      ```bash
      sudo tailscale cert
      ```
    - This generates valid certificates for `machine-name.tailnet-name.ts.net`.

## Step 5: Cleanup (Optional)

Once Tailscale is working, you can stop the old WireGuard interface to avoid conflicts (though they can run side-by-side).

```bash
sudo wg-quick down fluxibri-wg
sudo systemctl disable wg-quick@fluxibri-wg
```
