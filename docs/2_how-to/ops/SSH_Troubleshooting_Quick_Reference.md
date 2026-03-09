---
title: "SSH Troubleshooting Quick Reference"
summary: "Fast fixes for config-driven SSH access issues in the active Fluxibri cluster."
updated: 2026-03-09
---

# SSH Troubleshooting Quick Reference

The active cluster no longer assumes one global SSH user. Read users and node IPs from [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml), then confirm the live map in [CLUSTER_STATE.md](/home/codeai/fluxibri_core/deploy/k3s/CLUSTER_STATE.md).

## Quick Diagnosis

```bash
# Fleet-wide canonical check
bash scripts/ops/push-registry-config.sh --check

# Focused control-plane diagnosis
ssh -v codeai@192.168.1.12
ssh -v -o ConnectTimeout=5 codeai@192.168.1.12
ssh -v -i ~/.ssh/id_ed25519 codeai@192.168.1.12
```

## Common Issues

### Connection refused or timed out

Probable cause: SSH daemon down, wrong IP, or firewall issue.

```bash
ping -c 1 192.168.1.12
nc -zv 192.168.1.12 22
ssh codeai@192.168.1.179 "ssh -i ~/.ssh/id_ed25519 codeai@192.168.1.12 'sudo systemctl restart ssh'"
```

### Permission denied (publickey)

Probable cause: public key missing or wrong remote user.

```bash
ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519 -N ""
ssh-copy-id -i ~/.ssh/id_ed25519.pub codeai@192.168.1.12
ssh -i ~/.ssh/id_ed25519 codeai@192.168.1.12
cat ~/.ssh/id_ed25519.pub | ssh codeai@192.168.1.12 \
  'mkdir -p ~/.ssh && cat >> ~/.ssh/authorized_keys'
```

### Too many authentication failures

Probable cause: SSH client is offering too many keys.

```bash
ssh -i ~/.ssh/id_ed25519 -o IdentitiesOnly=yes codeai@192.168.1.12
cat >> ~/.ssh/config << 'EOF'
Host fluxibri-control-plane
  HostName 192.168.1.12
  User codeai
  IdentityFile ~/.ssh/id_ed25519
  IdentitiesOnly yes
EOF
```

### Host key verification failed

Probable cause: first connection or rotated host key.

```bash
ssh -o StrictHostKeyChecking=accept-new codeai@192.168.1.12
ssh-keygen -R 192.168.1.12
```

## Current Node/User Map

| Node | IP | Username | Notes |
| ---- | -- | -------- | ----- |
| `raspillm8850` | `192.168.1.12` | `codeai` | Control plane |
| `codeai-fluxibriserver` | `192.168.1.179` | `codeai` | AMD64 GPU worker |
| `codeai-worker-amd64` | `192.168.1.37` | `codeai` | Intel iGPU workstation |
| `codeai-esprimo-q958` | `192.168.1.157` | `codeai` | Eco compute |
| `pi-worker-1` | `192.168.1.219` | `codeai` | ARM64 worker |
| `codeai-thinkpad-t14s-gen-6` | `192.168.1.237` | `codeai` | Qualcomm workstation |
| `codeaijetson-desktop` | `192.168.1.105` | `codeaijetson` | Jetson exception |

## Advanced Checks

```bash
ssh -vvv codeai@192.168.1.12
ls -la ~/.ssh/id_ed25519
file ~/.ssh/id_ed25519
head -1 ~/.ssh/id_ed25519
```

## Done Criteria

- `bash scripts/ops/push-registry-config.sh --check` returns all nodes `OK`
- `ssh codeai@192.168.1.12` connects without password prompt
- the Jetson is reachable specifically as `codeaijetson@192.168.1.105`
