---
title: "Secure VPN and Idempotent Device Access"
summary: "Research and implementation plan for secure, idempotent remote access to network devices using WireGuard, Unifi DNS, and SSH best practices."
updated: 2025-11-07
---

## 1. Executive Summary

This document outlines the research and plan to establish secure, reliable, and idempotent remote access to the Fluxibri cluster and other network devices. The goal is to enable seamless and secure steering of devices from a laptop connected via a WireGuard VPN.

The core components of the solution are:

- **WireGuard**: For secure VPN connectivity.
- **Unifi Gateway**: For centralized local DNS resolution.
- **SSH with a Certificate Authority**: For scalable and highly secure, certificate-based host and user authentication.
- **Infrastructure as Code (IaC) Principles**: To ensure the entire setup is repeatable, auditable, and easy to manage.

## 2. Core Technologies & Best Practices

### 2.1. WireGuard VPN

Since a functional WireGuard VPN is already in place for mobile access, we will extend its use to the laptop. The key for seamless device access is ensuring the laptop uses the internal DNS server when connected to the VPN.

### Best Practice: Client-Side DNS Configuration

The most straightforward and standard way to achieve this is by specifying the DNS server in the client's WireGuard configuration file (`wg0.conf` or similar).

**Example `[Interface]` section for the laptop client:**

```ini
[Interface]
PrivateKey = <Your-Laptop-PrivateKey>
Address = 10.0.0.5/32 # Example client IP
DNS = 192.168.1.1 # IP of your Unifi Gateway
```

- **`DNS`**: This directive tells the WireGuard client to route all DNS queries through the specified server (your Unifi Gateway) when the tunnel is active. This allows the laptop to resolve local hostnames like `pi-worker-1.lan`.
- **Idempotency**: This is a simple, static configuration on the client, making it perfectly idempotent.

### 2.2. Centralized DNS with Unifi

Using the Unifi Gateway as the central DNS server for the local network is the foundation of this solution.

### Best Practice: Static IP and DNS Mapping

For each device in the cluster, we will:

1. **Assign a Static IP Address**: In the Unifi Network Controller, assign a fixed IP address to each device's MAC address. This prevents IP addresses from changing after a reboot.
2. **Create a DNS Host Record**: Create a local DNS record that maps a hostname to that static IP. For example:
    - `fluxibri-coordinator.lan` -> `192.168.1.10`
    - `pi-worker-1.lan` -> `192.168.1.21`

This approach is managed through the Unifi UI or API, providing a central point of control. While manual, it's a standard practice for small to medium-sized networks. For a more advanced IaC approach, we could investigate using the Unifi Terraform provider to manage these records programmatically.

### 2.3. Secure Access: SSH Certificate Authority (CA)

Managing individual `authorized_keys` files on every server does not scale well and can become a security risk. A modern, more secure, and highly idempotent best practice is to use an **SSH Certificate Authority**.

**How it Works:**

1. **Create a CA**: You generate a special SSH key pair that acts as your internal Certificate Authority.
2. **Trust the CA**: You configure each server (your cluster nodes) to trust your CA by adding the CA's public key to a single file (e.g., `/etc/ssh/trusted-user-ca-keys.pem`). This is a **one-time, idempotent setup**.
3. **Issue User Certificates**: To grant a user (or your laptop) access, you use the CA private key to sign the user's public SSH key, creating a short-lived certificate.
4. **Connect**: The user can then SSH into any server that trusts the CA, using their standard SSH key. The server verifies the certificate against the trusted CA, and grants access without needing the user's public key in `authorized_keys`.

**Advantages:**

- **Scalability**: Add or remove users by issuing or revoking certificates. No need to touch every server.
- **Security**: Certificates can have short expiry times (e.g., 8 hours), automatically revoking access. You can also embed permissions.
- **Idempotency**: Server configuration is minimal and identical across all nodes. You only need to distribute the CA's public key.

We will use `ssh-keygen` to create the CA and sign keys.

## 3. Implementation Plan

### Phase 1: DNS and WireGuard

1. Document the IP address of the Unifi Gateway.
2. Create a new WireGuard peer configuration for the laptop in the Unifi controller.
3. On the laptop, create the `wg0.conf` file, including the `DNS` directive pointing to the Unifi Gateway.
4. For each cluster node, assign a static IP and create a local DNS record in the Unifi controller.
5. Test by connecting the laptop to WireGuard and attempting to `ping fluxibri-coordinator.lan`.

### Phase 2: SSH Certificate Authority

1. Generate a User CA key pair (`user_ca` and `user_ca.pub`).
2. Generate a Host CA key pair (`host_ca` and `host_ca.pub`).
3. Create a script to distribute the CA public keys (`user_ca.pub` and `host_ca.pub`) to all cluster nodes and configure `sshd_config` to trust them.
4. Sign each host's SSH public key with the Host CA to prove their identity.
5. Create a script to sign a user's public SSH key (e.g., your laptop's `id_rsa.pub`) with the User CA, generating a user certificate.
6. Test by SSHing into a node using the certificate.

## 4. Device Onboarding Playbook

This will be a simple markdown file with a checklist:

- [ ] Assign a static IP in Unifi.
- [ ] Create a DNS A-record in Unifi.
- [ ] Run the SSH CA configuration script on the new device.
- [ ] Sign the new device's host key with the Host CA.
- [ ] Verify DNS resolution and SSH access.
