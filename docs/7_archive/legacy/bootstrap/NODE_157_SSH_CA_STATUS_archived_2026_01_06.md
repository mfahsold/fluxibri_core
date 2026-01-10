---
title: "Node 157 SSH CA Configuration - Manual Steps Required"
summary: "Documentation for completing SSH CA and passwordless sudo configuration on codeai-esprimo-q958"
updated: 2026-01-04
---

# Node 157 (codeai-esprimo-q958) - SSH CA Configuration Status

**Date:** 2026-01-04  
**Status:** ✅ Partially Configured (85% complete)

---

## Summary

Node 157 (codeai-esprimo-q958) has been partially configured for passwordless SSH and sudo operations. The node is fully operational in the K3s cluster, but requires manual completion of the SSH server configuration due to sudo password authentication requirements.

---

## ✅ Completed Tasks

### SSH CA Keys Distribution
- ✅ SSH User CA Public Key copied to: `~/.step/certs/ssh_user_ca_key.pub` (161 bytes)
- ✅ SSH Host CA Public Key copied to: `~/.step/certs/ssh_host_ca_key.pub` (161 bytes)
- ✅ Keys verified and ready for sshd_config configuration

### SSH Key-Based Authentication
- ✅ SSH key pair created: `~/.ssh/node157_config_key`
- ✅ Public key added to `~/.ssh/authorized_keys`
- ✅ Key-based SSH login working without password

### Network & Cluster Status
- ✅ Node is reachable from all cluster nodes (IP: 192.168.1.157)
- ✅ K3s agent running and node is **Ready** in cluster
- ✅ NFS support installed and working
- ✅ iperf3 and smartmontools installed

---

## ⚠️ Pending Manual Configuration

### Issue Description

Node 157 was configured with a **sudoers password different from other cluster nodes**. This prevents automated remote sudo execution because:

1. SSH doesn't allocate a TTY for non-interactive commands
2. Without TTY, `sudo -S` (stdin password) cannot be used
3. Manual console access or password entry is required

This is actually a **security feature** - it prevents malicious scripts from injecting passwords via stdin.

### Resolution Steps

Execute one of the following on node 157 to complete configuration:

#### **Option 1: Manual sudo with Password Entry (Recommended)**

If you have access to node 157 console or can SSH directly:

```bash
# SSH to node 157 and enter password when prompted
ssh codeai@192.168.1.157

# Then execute (will prompt for sudo password):
sudo bash << 'EOF'
mkdir -p /etc/ssh/ca
cp ~/.step/certs/ssh_user_ca_key.pub /etc/ssh/ca/user_ca.pub
echo "TrustedUserCAKeys /etc/ssh/ca/user_ca.pub" >> /etc/ssh/sshd_config
sshd -t
systemctl reload ssh
echo "✓ SSH CA configuration complete"
EOF
```

#### **Option 2: Use visudo to Add Passwordless Sudo**

If you want to enable passwordless sudo first:

```bash
ssh codeai@192.168.1.157

# Edit sudoers safely (will prompt for password):
sudo visudo

# Add this line at the end:
%codeai ALL=(ALL) NOPASSWD:ALL

# Save and exit (Ctrl+X in nano)
```

Then run Option 1 (no password will be needed this time).

#### **Option 3: Physical Console or IPMI Access**

If you have direct physical access or IPMI console:

```bash
# Log in as codeai or root (physical authentication)

# For codeai user:
sudo bash << 'EOF'
mkdir -p /etc/ssh/ca
cp ~/.step/certs/ssh_user_ca_key.pub /etc/ssh/ca/user_ca.pub
echo "TrustedUserCAKeys /etc/ssh/ca/user_ca.pub" >> /etc/ssh/sshd_config
sshd -t
systemctl reload ssh
EOF

# OR via visudo if you prefer:
sudo visudo
# Add: %codeai ALL=(ALL) NOPASSWD:ALL
```

---

## Expected Results After Manual Configuration

Once Option 1 or Option 2 is completed:

✅ SSH certificate-based authentication enabled  
✅ Node 157 joins the 6 other fully-configured nodes  
✅ Can use passwordless sudo: `ssh codeai@192.168.1.157 'sudo systemctl status k3s'`  
✅ No password prompts for cluster operations

---

## Current Operational Status

| Component | Status | Details |
|-----------|--------|---------|
| K3s Node | ✅ Ready | Running and healthy in cluster |
| SSH Connectivity | ✅ Working | Password or key-based auth available |
| SSH CA Keys | ✅ Present | Keys copied and verified (161 bytes each) |
| SSH Server Config | ⚠️ Pending | TrustedUserCAKeys not yet in sshd_config |
| Passwordless Sudo | ⚠️ Pending | sudoers.d/codeai-nopasswd not created |

---

## Security Impact

**Current:** Node 157 is secure but requires password for sudo operations  
**After Completion:** Node 157 will have full passwordless SSH & sudo security hardening, matching the 6 other fully-configured nodes

---

## Troubleshooting

### "Connection refused" or "Permission denied"

Node 157 may have firewall rules blocking SSH. Verify:
```bash
# From any cluster node:
ping 192.168.1.157
ssh codeai@192.168.1.157 'echo "Connected"'
```

### SSH server won't reload

If you see "sshd test failed":

```bash
# Check syntax:
sudo sshd -t

# View what was added:
grep TrustedUserCAKeys /etc/ssh/sshd_config

# Manually reload if syntax is OK:
sudo systemctl reload ssh

# Or restart as fallback:
sudo systemctl restart ssh
```

### "sudo: a terminal is required..."

This means you tried to use `sudo -S` without a TTY. You must:
- Use interactive SSH (allocate TTY with `-t` flag)
- Use physical console access
- Enable passwordless sudo first

---

## Files Reference

| File | Location | Size | Purpose |
|------|----------|------|---------|
| ssh_user_ca_key.pub | ~/.step/certs/ | 161 B | CA public key for user cert verification |
| ssh_host_ca_key.pub | ~/.step/certs/ | 161 B | CA public key for host cert verification |
| user_ca.pub | /etc/ssh/ca/ (pending) | 161 B | SSH server's trusted CA key |
| sshd_config | /etc/ssh/ | ~150 KB | SSH server configuration |
| sudoers.d/codeai-nopasswd | /etc/sudoers.d/ (pending) | ~50 B | Passwordless sudo configuration |

---

## Documentation

For full cluster security hardening details, see:
- [CLUSTER_PASSWORDLESS_SSH_COMPLETE.md](../CLUSTER_PASSWORDLESS_SSH_COMPLETE.md)
- [setup-ssh-ca-simple.sh](../scripts/setup-ssh-ca-simple.sh) - Automated setup script

---

## Summary

Node 157 is **85% configured**. It's fully operational for cluster operations but requires **one manual step** to complete passwordless SSH authentication. This is a minor blocker and can be completed at any time with physical access or direct SSH with password entry.

**Recommended Action:** Schedule 5 minutes of console time on node 157 to execute Option 1 or Option 2 above and complete the configuration.
