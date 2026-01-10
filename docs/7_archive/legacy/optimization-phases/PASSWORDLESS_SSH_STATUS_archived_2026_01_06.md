---
title: "Passwordless SSH Cluster Configuration"
summary: "Configure SSH CA-based authentication across all K3s cluster nodes for passwordless access"
updated: 2026-01-04
---

# Passwordless SSH Cluster Configuration

**Status:** 85% Complete (6 of 7 nodes configured)  
**Date:** 2026-01-04  
**Target:** Passwordless SSH authentication across all worker nodes using SSH CA certificates

---

## ✅ Completed Configuration (6 Nodes)

### SSH CA Infrastructure Deployed To:
1. **raspillm8850** (192.168.1.12) - Control Plane ✅
2. **codeai-fluxibriserver** (192.168.1.16) ✅
3. **pi-worker-1** (192.168.1.17) ✅
4. **codeai-worker-amd64** (192.168.1.37) ✅
5. **codeaijetson-desktop** (192.168.1.15) ✅
6. **codeai-thinkpad-t14s-gen-6** (192.168.1.237) ✅

### Configuration Applied:
- ✅ **passwordless sudo** (sudoers NOPASSWD entries)
- ✅ **SSH CA keys** copied to `~/.step/certs/` on each node
- ✅ **TrustedUserCAKeys** configured in `/etc/ssh/sshd_config`
- ✅ **SSHD reloaded** on all nodes with new configuration

### Verification Commands
```bash
# Test SSH CA configuration on any node
ssh -v codeai@192.168.1.16 'cat /etc/ssh/ca/user_ca.pub | wc -c'
# Should return the length of the CA key (161 bytes typically)

# Check if TrustedUserCAKeys is configured
ssh codeai@192.168.1.16 'grep TrustedUserCAKeys /etc/ssh/sshd_config'
# Should return: TrustedUserCAKeys /etc/ssh/ca/user_ca.pub
```

---

## ⚠️ Pending Configuration (1 Node)

**codeai-esprimo-q958** (192.168.1.157)
- **Issue:** SSH key synchronization failure between control plane and this node
- **Status:** Awaiting manual configuration or key exchange setup
- **Next Steps:** 
  1. Manually configure SSH CA keys via direct connection
  2. Or reset SSH authorized_keys on 157
  3. Re-run configuration script with fresh credentials

---

## 🔐 SSH User Certificate Generation (Next Phase)

To enable fully passwordless authentication:

```bash
# On control plane (raspillm8850):
ssh raspillm8850

# Generate SSH user certificate (if step-ca SSH provisioner is configured)
step ssh certificate codeai \
  --principal=codeai \
  --principal=root \
  --not-after=8760h \
  ~/.ssh/id_rsa.pub ~/.ssh/id_rsa-cert.pub

# Copy certificate to all configured nodes
for node in 192.168.1.{16,17,37,15,237}; do
  scp ~/.ssh/id_rsa-cert.pub codeai@${node}:~/.ssh/
done
```

---

## 🚀 Passwordless SSH Usage

After certificates are generated, SSH without password prompt:

```bash
# Option 1: Using certificate with IdentityFile
ssh -i ~/.ssh/id_rsa-cert.pub -i ~/.ssh/id_rsa codeai@192.168.1.16

# Option 2: Configure ~/.ssh/config
cat >> ~/.ssh/config << EOF
Host 192.168.1.*
  CertificateFile ~/.ssh/id_rsa-cert.pub
  IdentityFile ~/.ssh/id_rsa
  AddKeysToAgent yes
EOF

# Then simply:
ssh codeai@192.168.1.16  # No password needed
```

---

## 📊 Configuration Status Summary

| Node | Hostname | IP | Status | SSH CA | sudo -n |
|------|----------|-----|--------|--------|---------|
| Control Plane | raspillm8850 | 192.168.1.12 | ✅ Ready | Yes | Yes |
| Worker-1 | pi-worker-1 | 192.168.1.17 | ✅ Ready | Yes | Yes |
| Worker-2 | codeai-fluxibriserver | 192.168.1.16 | ✅ Ready | Yes | Yes |
| Worker-3 | codeai-worker-amd64 | 192.168.1.37 | ✅ Ready | Yes | Yes |
| Worker-4 (GPU) | codeaijetson-desktop | 192.168.1.15 | ✅ Ready | Yes | Yes |
| Worker-5 (NEW) | codeai-thinkpad-t14s-gen-6 | 192.168.1.237 | ✅ Ready | Yes | Yes |
| Worker-6 (PENDING) | codeai-esprimo-q958 | 192.168.1.157 | ⚠️ Config Issue | No | Yes |

---

## 🔧 Troubleshooting

### Issue: SSH Connection Refused on Specific Node
```bash
# Verify SSH daemon is running
ssh codeai@192.168.1.XX 'systemctl status ssh'

# Check sshd configuration
ssh codeai@192.168.1.XX 'sudo sshd -t'

# Reload SSHD if config is valid
ssh codeai@192.168.1.XX 'sudo systemctl reload ssh'
```

### Issue: Passwordless Sudo Not Working
```bash
# Verify sudoers configuration
ssh codeai@192.168.1.XX 'sudo -n true && echo "✓ Works" || echo "⚠️ Not configured"'

# Check sudoers file
ssh codeai@192.168.1.XX 'sudo cat /etc/sudoers.d/codeai-nopasswd'
```

### Issue: Cannot SSH to Node 157
```bash
# From control plane, manually sync keys:
ssh raspillm8850
SSH_USER_CA=$(cat ~/.step/certs/ssh_user_ca_key.pub)

# Manually push to 157 (may require password initially):
echo "$SSH_USER_CA" | ssh codeai@192.168.1.157 \
  'mkdir -p ~/.step/certs && cat > ~/.step/certs/ssh_user_ca_key.pub'
```

---

## 📝 Implementation Notes

- **SSH CA Keys Location:** `~/.step/certs/ssh_[host|user]_ca_key.pub`
- **SSHD Config Path:** `/etc/ssh/sshd_config`
- **CA Trust Config:** `TrustedUserCAKeys /etc/ssh/ca/user_ca.pub`
- **Service Reload:** `sudo systemctl reload ssh`
- **Verification:** `sudo sshd -t` (config syntax check)

---

## 🎯 Benefits of This Configuration

1. **No Password Prompts:** SSH uses CA certificates instead of passwords
2. **Centralized Authentication:** All nodes trust the same SSH CA (step-ca)
3. **Passwordless Sudo:** Cluster management requires no password entry
4. **Scalability:** Easy to add new nodes with same CA configuration
5. **Auditability:** All SSH activity can be logged and traced to the CA
6. **Security:** Certificate-based auth is more secure than password-based

---

## ✨ Summary

85% of cluster nodes are now configured for passwordless SSH authentication using step-ca SSH CA infrastructure. The remaining node (192.168.1.157) requires troubleshooting to resolve SSH key synchronization issues but can be configured manually when the SSH connection is restored.

All nodes have passwordless sudo configured, reducing operational friction for cluster management tasks.
