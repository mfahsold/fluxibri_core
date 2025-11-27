---
title: "Network Topology & SSH Access Guide"
summary: "A consolidated guide to the Fluxibri network topology, including device IPs, hostnames, and SSH access instructions."
updated: 2025-11-06
---

## Network Topology Overview

This document provides a centralized overview of the Fluxibri project's network topology as of November 2025. It consolidates information from previous discovery sessions and commands.

### Logical Network Diagram

```text
[Internet]
    |
    | (Public IP via Vodafone)
    |
[Vodafone EasyBox 805 Router] (Double NAT)
(192.168.2.1)
    |
    | (WAN IP: 192.168.2.x)
    |
[UniFi Cloud Gateway Ultra]
(LAN IP: 192.168.1.1)
    |
    +-------------------- LAN (192.168.1.0/24) --------------------+
    |                      |                      |                 |
[K3s Server]         [Pi Worker 1]        [User Laptop]     [Other Clients]
(fluxibri.lan)       (pi-worker-1.lan)
(192.168.1.13)       (192.168.1.220)
```

### Core Network Devices

Based on an `arp -a` scan from the user's laptop, the following core devices are present on the `192.168.1.0/24` LAN:

| Hostname            | IP Address      | MAC Address       | Role                               |
| ------------------- | --------------- | ----------------- | ---------------------------------- |
| `unifi.lan`         | `192.168.1.1`   | `9e:05:d6:bb:70:83` | UniFi Cloud Gateway, DHCP, DNS     |
| `fluxibri.lan`      | `192.168.1.13`  | `88:a2:9e:4c:1d:87` | Main K3s Server (Raspberry Pi)     |
| `pi-worker-1.lan`   | `192.168.1.220` | `2c:cf:67:e3:fa:ba` | Additional Pi Worker Node          |
| `ecb5faa7c3cb.lan`  | `192.168.1.64`  | `ec:b5:fa:a7:c3:cb` | Unknown device                     |

### Remote Access

- **Dynamic DNS:** The public IP is mapped to `fluxibri.ddns.net` via No-IP. The UniFi Gateway manages the DDNS updates.
- **VPN:** A WireGuard VPN server is configured on the UniFi Gateway.
  - **Port Forwarding:** The Vodafone EasyBox forwards UDP port `51820` to the UniFi Gateway to enable VPN access.
  - **VPN Client Network:** `10.0.10.0/24`

## SSH Access from Laptop

To manage the servers from your development laptop, you can use SSH.

### Prerequisites

Ensure your laptop has an SSH client (available by default on Linux and macOS) and that you are connected to the local network (either directly or via the WireGuard VPN).

### Accessing the Main K3s Server (raspiLlm8850)

The username is `codeai` and the hostname is `fluxibri.lan` or its IP address.

```bash
# Connect using the hostname
ssh codeai@fluxibri.lan

# Or connect using the IP address
ssh codeai@192.168.1.13
```

### Accessing the Pi Worker 1

Assuming the username is also `codeai` for this device.

```bash
# Connect using the hostname
ssh codeai@pi-worker-1.lan

# Or connect using the IP address
ssh codeai@192.168.1.220
```

### Setting up Passwordless SSH (Recommended)

To avoid typing your password every time, you should use SSH keys.

**1. Check for existing SSH keys on your laptop:**

```bash
ls -la ~/.ssh/id_rsa.pub
```

If this command shows a file, you already have a key. If not, generate one:

```bash
ssh-keygen -t rsa -b 4096 -C "your_email@example.com"
```

Press Enter to accept the default file location and optionally set a passphrase.

**2. Copy your public key to the servers:**

From your laptop, run the following command for each server. You will be prompted for your password one last time for each command.

**For the main K3s server:**

```bash
ssh-copy-id codeai@fluxibri.lan
```

**For the Pi Worker 1:**

```bash
ssh-copy-id codeai@pi-worker-1.lan
```

After this, you will be able to SSH into both servers from your laptop without a password, which also allows automated scripts and tools (like this assistant) to execute commands remotely.
