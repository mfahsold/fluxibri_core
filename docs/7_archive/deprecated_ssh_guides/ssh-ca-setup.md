---
title: "SSH Certificate Authority Setup"
summary: "Configure SSH CA using Smallstep step-ca for passwordless cluster authentication"
updated: 2026-01-04
---

# SSH Certificate Authority Setup

This guide covers setting up a modern SSH Certificate Authority (CA) using [Smallstep step-ca](https://smallstep.com/docs/step-ca/) for the Fluxibri K3s cluster.

## Overview

SSH CA eliminates the need for:
- Password-based authentication
- Trust-on-first-use (TOFU) host key warnings
- Maintaining `~/.ssh/authorized_keys` files on each node

Instead, all authentication is delegated to short-lived certificates signed by the CA.

## Architecture

```
┌─────────────┐
│ Control     │ step-ca (192.168.1.12:8443)
│ Plane       ├─► Issues user certificates (8h TTL)
│ raspillm8850│ ├─► Issues host certificates (720h TTL)
└──────┬──────┘
       │
       │ Trust Relationship
       ├───────────────────┐
       │                   │
       ▼                   ▼
┌─────────────┐     ┌─────────────┐
│ Worker      │     │ Worker      │
│ Nodes       │     │ Nodes       │
│ • Trust CA  │     │ • Trust CA  │
│ • Have cert │     │ • Have cert │
└─────────────┘     └─────────────┘
```

## Installation

### 1. Install step-cli on Control Plane

```bash
ssh raspillm8850 'wget https://github.com/smallstep/cli/releases/download/v0.29.0/step_linux_0.29.0_arm64.tar.gz && \
  tar -xzf step_linux_0.29.0_arm64.tar.gz && \
  sudo mv step_0.29.0/bin/step /usr/local/bin/ && \
  step version'
```

### 2. Initialize SSH CA

```bash
ssh raspillm8850 'step ca init --ssh \
  --name fluxibri-ca \
  --provisioner codeai \
  --address :8443 \
  --dns raspillm8850,192.168.1.12 \
  --provisioner-password-file <(echo "fluxibri-ca-provisioner") \
  --password-file <(echo "fluxibri-ca-root")'
```

This creates:
- Root CA certificate (`~/.step/certs/root_ca.crt`)
- Intermediate CA certificate (`~/.step/certs/intermediate_ca.crt`)
- SSH user CA keypair (`~/.step/certs/ssh_user_ca_key.pub`)
- SSH host CA keypair (`~/.step/certs/ssh_host_ca_key.pub`)

### 3. Start CA Server

```bash
ssh raspillm8850 'nohup step-ca ~/.step/config/ca.json \
  --password-file <(echo "fluxibri-ca-root") > /tmp/step-ca.log 2>&1 &'
```

Or create a systemd service:

```ini
[Unit]
Description=Smallstep CA
After=network.target

[Service]
Type=simple
User=codeai
WorkingDirectory=/home/codeai
ExecStart=/usr/local/bin/step-ca /home/codeai/.step/config/ca.json --password-file /home/codeai/.step/secrets/ca_password
Restart=on-failure
RestartSec=10

[Install]
WantedBy=multi-user.target
```

## Cluster-Wide Configuration

Use the automated setup script:

```bash
cd /home/codeai/fluxibri_core
./scripts/setup-ssh-ca.sh
```

This script:
1. Distributes CA public keys to all 6 nodes
2. Configures `TrustedUserCAKeys` in `/etc/ssh/sshd_config`
3. Generates host certificates for each node
4. Configures `HostCertificate` in `/etc/ssh/sshd_config`
5. Generates an 8-hour user certificate for `codeai`

## Manual Configuration (Per-Node)

If you need to configure a node manually:

### Worker Node Configuration

```bash
# On each worker node
NODE_IP="192.168.1.X"
NODE_NAME="node-name"

# Create CA directory
sudo mkdir -p /etc/ssh/ca

# Copy user CA public key (from control plane)
echo "ecdsa-sha2-nistp256 AAAA..." | sudo tee /etc/ssh/ca/user_ca.pub

# Configure sshd to trust user CA
echo "TrustedUserCAKeys /etc/ssh/ca/user_ca.pub" | sudo tee -a /etc/ssh/sshd_config

# Generate host certificate request on control plane
ssh raspillm8850 "step ssh certificate $NODE_NAME /tmp/${NODE_NAME}_host_key.pub \
  --host --sign --provisioner codeai \
  --principal $NODE_NAME --principal $NODE_IP \
  --not-after 720h"

# Copy host certificate back to worker
ssh raspillm8850 "cat /tmp/${NODE_NAME}_host_key.pub" | \
  sudo tee /etc/ssh/ssh_host_ecdsa_key-cert.pub

# Configure sshd to use host certificate
echo "HostCertificate /etc/ssh/ssh_host_ecdsa_key-cert.pub" | \
  sudo tee -a /etc/ssh/sshd_config

# Reload sshd
sudo systemctl reload sshd
```

## User Certificate Management

### Generate User Certificate

```bash
ssh raspillm8850 "step ssh certificate codeai ~/.ssh/id_ecdsa-cert.pub \
  --not-after 8h --provisioner codeai"
```

### Configure SSH Client

Add to `~/.ssh/config`:

```
Host *.fluxibri.lan 192.168.1.*
  CertificateFile ~/.ssh/id_ecdsa-cert.pub
  IdentityFile ~/.ssh/id_ecdsa
```

### Test Certificate Authentication

```bash
ssh -v codeai-fluxibriserver
```

Look for:
```
debug1: Server accepts key: pkalg ssh-ecdsa-cert-v01@openssh.com ...
debug1: Authentication succeeded (publickey).
```

## Certificate Renewal

User certificates expire after 8 hours. To renew:

```bash
ssh raspillm8850 "step ssh certificate codeai ~/.ssh/id_ecdsa-cert.pub \
  --not-after 8h --provisioner codeai --force"
```

Or create a cron job:

```bash
# Renew SSH certificate every 4 hours
0 */4 * * * ssh raspillm8850 "step ssh certificate codeai ~/.ssh/id_ecdsa-cert.pub --not-after 8h --provisioner codeai --force" >/dev/null 2>&1
```

Host certificates last 720 hours (30 days) and should be renewed before expiry.

## Security Hardening

### Disable Password Authentication

After verifying certificate authentication works:

```bash
# On all nodes
for node in 192.168.1.{12,15,16,17,37,157}; do
  ssh $node 'sudo sed -i "s/^#*PasswordAuthentication.*/PasswordAuthentication no/" /etc/ssh/sshd_config && \
    sudo sed -i "s/^#*PubkeyAuthentication.*/PubkeyAuthentication yes/" /etc/ssh/sshd_config && \
    sudo systemctl reload sshd'
done
```

### Enforce Certificate-Only Authentication

Add to `/etc/ssh/sshd_config`:

```
PubkeyAuthentication yes
PasswordAuthentication no
ChallengeResponseAuthentication no
UsePAM yes
AuthorizedKeysFile none  # Disable authorized_keys
```

## Troubleshooting

### Certificate Not Accepted

```bash
# Check certificate validity
ssh-keygen -L -f ~/.ssh/id_ecdsa-cert.pub

# Verify principals match
ssh-keygen -L -f ~/.ssh/id_ecdsa-cert.pub | grep -A5 Principals

# Check CA trust on remote host
ssh <host> 'cat /etc/ssh/ca/user_ca.pub'
```

### Host Certificate Errors

```bash
# On control plane, regenerate host cert
step ssh certificate <hostname> /tmp/${hostname}_host_key.pub \
  --host --sign --provisioner codeai \
  --principal <hostname> --principal <ip> \
  --not-after 720h --force
```

### CA Server Not Running

```bash
# Check CA logs
ssh raspillm8850 'tail -f /tmp/step-ca.log'

# Restart CA
ssh raspillm8850 'pkill step-ca && nohup step-ca ~/.step/config/ca.json \
  --password-file <(echo "fluxibri-ca-root") > /tmp/step-ca.log 2>&1 &'
```

## References

- [Smallstep SSH Documentation](https://smallstep.com/docs/step-cli/reference/ssh/)
- [OpenSSH Certificate Authentication](https://man.openbsd.org/ssh-keygen#CERTIFICATES)
- [Fluxibri Cluster State](../../deploy/k3s/CLUSTER_STATE.md)

## Related

- [K3s Multi-Node Setup](./deploy/Multinode_RPi5_Setup_Guide.md)
- [Security Best Practices](../4_explanation/security.md)
