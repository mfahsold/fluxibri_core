---
title: "SSH Troubleshooting Quick Reference"
summary: "Fast fixes for SSH access issues - get back into your nodes in 60 seconds"
updated: 2026-01-08
---

# SSH Troubleshooting Quick Reference

**Can't SSH into a node? Use this checklist to fix it in <2 minutes.**

---

## 🚨 Quick Diagnosis

```bash
# Test SSH connectivity
ssh -v codeai@192.168.1.12
# If blocked, try:
ssh -v -o ConnectTimeout=5 codeai@192.168.1.12

# Test with explicit key
ssh -v -i ~/.ssh/id_rsa codeai@192.168.1.12

# Try password auth (if available)
ssh -v -o PubkeyAuthentication=no codeai@192.168.1.12
```

---

## ❌ Common Issues & Fixes

### Issue 1: "Connection refused" or "Connection timed out"

**Probable cause:** SSH daemon not running or firewall blocked.

**Fix:**

```bash
# Check if you can ping the node first
ping -c 1 192.168.1.12

# If ping works but SSH fails, SSH daemon might be down
# Try restarting from another node (if available)
ssh codeai@192.168.1.16 "ssh -i ~/.ssh/id_rsa codeai@192.168.1.12 'sudo systemctl restart ssh'"

# Or check system status from physical console
```

**Prevention:** SSH should auto-start. If it doesn't, check `/etc/ssh/sshd_config` for `systemctl enable ssh`.

---

### Issue 2: "Permission denied (publickey)"

**Probable cause:** SSH key not in `~/.ssh/authorized_keys`.

**Fix:**

```bash
# From another node or your laptop:
# 1. Generate a key if you don't have one
ssh-keygen -t rsa -b 4096 -f ~/.ssh/id_rsa -N ""

# 2. Copy public key to node (requires password auth first, or physical access)
ssh-copy-id -i ~/.ssh/id_rsa.pub codeai@192.168.1.12

# 3. Test with key
ssh -i ~/.ssh/id_rsa codeai@192.168.1.12

# 4. If ssh-copy-id fails, try manual approach:
cat ~/.ssh/id_rsa.pub | ssh codeai@192.168.1.12 \
  'mkdir -p ~/.ssh && cat >> ~/.ssh/authorized_keys'
```

**Manual add to authorized_keys:**

```bash
# On remote node (if you have access):
sudo nano ~/.ssh/authorized_keys
# Add your public key (from ~/.ssh/id_rsa.pub)
# Save and exit

# Fix permissions
chmod 700 ~/.ssh
chmod 600 ~/.ssh/authorized_keys
sudo chown codeai:codeai ~/.ssh -R
```

---

### Issue 3: "Connection reset by peer" or "Broken pipe"

**Probable cause:** SSH connection dropped (network issue or SSH config).

**Fix:**

```bash
# Add keepalive to ~/.ssh/config
cat >> ~/.ssh/config << 'EOF'
Host 192.168.1.*
  ServerAliveInterval 60
  ServerAliveCountMax 10
  ConnectTimeout 10
EOF

# Reconnect
ssh -v codeai@192.168.1.12
```

---

### Issue 4: "Too many authentication failures" or "Exceeded MaxAuthTries"

**Probable cause:** SSH is trying multiple keys and failing.

**Fix:**

```bash
# Use specific key only
ssh -i ~/.ssh/id_rsa -o IdentitiesOnly=yes codeai@192.168.1.12

# Or add to ~/.ssh/config
cat >> ~/.ssh/config << 'EOF'
Host 192.168.1.12
  User codeai
  IdentityFile ~/.ssh/id_rsa
  IdentitiesOnly yes
EOF
```

---

### Issue 5: "ssh: command not found"

**Probable cause:** SSH not installed (unlikely on Linux).

**Fix:**

```bash
# On Ubuntu/Debian
sudo apt-get update
sudo apt-get install -y openssh-client

# On macOS (Homebrew)
brew install openssh

# Verify
which ssh
ssh -V
```

---

### Issue 6: "Host key verification failed"

**Probable cause:** Node's SSH key is unknown (first-time connection).

**Fix:**

```bash
# Accept the key
ssh -o StrictHostKeyChecking=no codeai@192.168.1.12

# Or manually accept (when prompted):
# Type "yes" and press Enter

# Check known_hosts file
cat ~/.ssh/known_hosts | grep 192.168.1.12
```

---

## 🔍 Node-Specific SSH Usernames

| Node | IP | Username | Notes |
| ---- | -- | -------- | ----- |
| Control Plane (RPi5) | 192.168.1.12 | `codeai` | K3s master |
| Worker (x86) | 192.168.1.16 | `codeai` | GPU worker |
| Worker (x86) | 192.168.1.17 | `codeai` | CPU worker |
| Worker (ARM) | 192.168.1.37 | `codeai` | ARM worker |
| Worker (ARM) | 192.168.1.157 | `codeai` | ARM worker |
| Worker (ARM) | 192.168.1.237 | `codeai` | ARM worker |
| Jetson Orin Nano | 192.168.1.15 | `codeaijetson` | ⚠️ Different user! |

---

## 🛠️ Advanced Troubleshooting

### Enable SSH debug mode

```bash
# See detailed connection info
ssh -vvv codeai@192.168.1.12

# Even more verbose
ssh -vvvv codeai@192.168.1.12
```

### Check SSH daemon logs on remote

```bash
# If you can access the node:
sudo journalctl -u ssh -n 50
sudo tail -f /var/log/auth.log

# Or check SSH config validity
sudo sshd -t
```

### Test SSH key directly

```bash
# Check if key is readable
ls -la ~/.ssh/id_rsa
file ~/.ssh/id_rsa

# Verify key format (should show OpenSSH format)
head -1 ~/.ssh/id_rsa

# Expected output:
# -----BEGIN OPENSSH PRIVATE KEY-----
# (NOT "-----BEGIN RSA PRIVATE KEY-----" - that's old PEM format)
```

### Network diagnostics

```bash
# Check if port 22 is open
nc -zv 192.168.1.12 22
telnet 192.168.1.12 22

# Check routing
traceroute 192.168.1.12

# Check DNS (if using hostname)
nslookup control-plane.local
```

---

## ✅ Quick Verification Checklist

Before declaring it fixed:

- [ ] `ssh codeai@192.168.1.12` connects without password
- [ ] Can run commands: `ssh codeai@192.168.1.12 'kubectl get nodes'`
- [ ] Multiple SSH sessions work in parallel
- [ ] Connection doesn't drop after 10 minutes idle
- [ ] `~/.ssh/known_hosts` contains the node's key

---

## 🔑 Public Key Setup (One-Time)

Generate and distribute your SSH key once:

```bash
# 1. Generate (if not already done)
ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519 -N "" -C "$(whoami)@$(hostname)"

# 2. Copy to all nodes (requires initial password auth)
for node in 192.168.1.{12,15,16,17,37,157,237}; do
  echo "Adding key to $node..."
  ssh-copy-id -i ~/.ssh/id_ed25519.pub codeai@$node 2>/dev/null || \
  ssh-copy-id -i ~/.ssh/id_ed25519.pub codeaijetson@$node 2>/dev/null || \
  echo "Failed for $node (may already exist)"
done

# 3. Test all nodes
for node in 192.168.1.{12,15,16,17,37,157,237}; do
  ssh -i ~/.ssh/id_ed25519 codeai@$node 'hostname' 2>/dev/null || \
  ssh -i ~/.ssh/id_ed25519 codeaijetson@$node 'hostname' 2>/dev/null || \
  echo "FAILED: $node"
done
```

---

## 📝 SSH Config Template

Add this to `~/.ssh/config` for convenient access:

```text
# Control Plane
Host cp
  HostName 192.168.1.12
  User codeai
  IdentityFile ~/.ssh/id_rsa
  ServerAliveInterval 60

# All Fluxibri nodes
Host node-*
  User codeai
  IdentityFile ~/.ssh/id_rsa
  ServerAliveInterval 60
  ConnectTimeout 5

Host node-cp
  HostName 192.168.1.12

Host node-worker-x86-1
  HostName 192.168.1.16

Host node-jetson
  HostName 192.168.1.15
  User codeaijetson
```

Then: `ssh cp` instead of `ssh -i ~/.ssh/id_rsa codeai@192.168.1.12`

---

## 🆘 If All Else Fails

1. **Physical access:** Reboot node from console, check `/var/log/auth.log`
2. **Network check:** Verify node is powered on, has network connectivity
3. **Reinstall SSH:** `sudo apt-get install --reinstall openssh-server` (extreme case)
4. **File an issue:** [GitHub Issues](https://github.com/mfahsold/fluxibri_core/issues/new)

---

**Last updated:** 2026-01-08  
**Quick reference for SSH access** - If still stuck, check [Operations Index](README.md)
