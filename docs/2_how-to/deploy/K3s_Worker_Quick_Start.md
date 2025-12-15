---
title: "K3s Worker Node - Quick Commands"
summary: Copy-paste commands to add Pi 2 as K3s worker (execute on Pi 2 after getting token from Pi 5)
updated: 2025-11-03
---

# K3s Worker Node - Quick Setup (Pi 2)

**Execute these commands ON THE NEW RASPBERRY PI 2** after getting the join token from Pi 5.

---

## 🚀 STEP 1: Enable cgroup memory (REQUIRED)

```bash
# Backup and add cgroup parameters
sudo cp /boot/firmware/cmdline.txt /boot/firmware/cmdline.txt.backup
sudo bash -c 'tr -d "\n" < /boot/firmware/cmdline.txt > /tmp/cmdline_oneline.txt && \
echo " cgroup_memory=1 cgroup_enable=memory" >> /tmp/cmdline_oneline.txt && \
cat /tmp/cmdline_oneline.txt > /boot/firmware/cmdline.txt'

# Reboot NOW
sudo reboot
```

---

## 🔑 STEP 2: Get Token from Pi 5 Coordinator

**ON PI 5 COORDINATOR** (SSH from laptop or use monitor):

```bash
sudo cat /var/lib/rancher/k3s/server/node-token
```

**Copy the output** (looks like: `K10abc123def456::server:xyz789`)

---

## 📦 STEP 3: Install K3s Agent (ON PI 2)

**After reboot**, run on Pi 2:

```bash
# Replace these with YOUR values:
export K3S_URL="https://192.168.1.12:6443"  # Pi 5 IP
export K3S_TOKEN="PASTE_TOKEN_FROM_STEP_2_HERE"  # Token from Pi 5

# Install K3s agent
curl -sfL https://get.k3s.io | sh -s - agent \
  --server ${K3S_URL} \
  --token ${K3S_TOKEN}

# Check status
sudo systemctl status k3s-agent
```

---

## ✅ STEP 4: Verify from Pi 5

**ON PI 5 COORDINATOR**:

```bash
kubectl get nodes

# Expected: 2 nodes (raspillm8850 + new worker)
```

---

## 🏷️ STEP 5: Label Worker (Optional)

**ON PI 5**:

```bash
# Replace "raspi-worker" with actual node name from kubectl get nodes
kubectl label nodes raspi-worker node-role.kubernetes.io/worker=worker
kubectl label nodes raspi-worker hardware=raspberry-pi
kubectl label nodes raspi-worker accelerator=cpu
```

---

## 🔧 Troubleshooting

**Agent won't start:**
```bash
# Check logs
sudo journalctl -u k3s-agent -f

# Common fix: verify cgroup is enabled
cat /proc/cgroups | grep memory
# Should show: memory ... 1 1 1
```

**Can't reach coordinator:**
```bash
# Test connectivity
ping 192.168.1.12  # Pi 5 IP
telnet 192.168.1.12 6443  # K3s API port
```

**Wrong token:**
```bash
# Get fresh token from Pi 5 again
# Uninstall and reinstall agent:
sudo /usr/local/bin/k3s-agent-uninstall.sh
# Then repeat Step 3
```

---

## Summary

1. **Pi 2**: Enable cgroup → Reboot
2. **Pi 5**: Get token
3. **Pi 2**: Install K3s agent with token
4. **Pi 5**: Verify with `kubectl get nodes`
5. **Done!** 🎉

Full guide: `docs/2_how-to/deploy/K3s_Worker_Node_Setup.md`
