---
title: "SSH Access Onboarding"
summary: "Config-driven onboarding for SSH access to the active Fluxibri cluster."
updated: 2026-03-09
---

# SSH Access Onboarding

Use [config-global.yaml](/home/codeai/fluxibri_core/deploy/k3s/config-global.yaml) as the source of truth for node IPs and per-node SSH users. Use [CLUSTER_STATE.md](/home/codeai/fluxibri_core/deploy/k3s/CLUSTER_STATE.md) to confirm the current live mapping before touching access.

## 1. Check the current access model

Fluxibri prefers an SSH certificate-authority flow long term, but several nodes still rely on classic `authorized_keys`.

```bash
sudo grep -n '^TrustedUserCAKeys' /etc/ssh/sshd_config
sudo test -f /etc/ssh/trusted-user-ca-keys.pem && echo "CA file present"
```

- If `TrustedUserCAKeys` is configured, use the CA workflow instead of editing `authorized_keys`.
- If not, use the temporary legacy path below.

## 2. Identify the target account from cluster config

Current active exceptions matter:
- most nodes use `codeai`
- the Jetson uses `codeaijetson`

Do not assume `cpu-worker` or a single global SSH user anymore.

## 3. Inspect existing keys

Run as the actual target user on the node:

```bash
cat ~/.ssh/authorized_keys
ssh-keygen -lf ~/.ssh/authorized_keys
```

Record the key fingerprints in your ops notes before making changes.

## 4. Add the new workstation key

```bash
mkdir -p ~/.ssh
chmod 700 ~/.ssh
printf '%s\n' 'ssh-ed25519 AAAA... developer@workstation' >> ~/.ssh/authorized_keys
chmod 600 ~/.ssh/authorized_keys
```

Prefer append-only, non-interactive updates over hand-editing in a remote editor.

## 5. Validate from the operator machine

Example control-plane validation:

```bash
ssh codeai@192.168.1.12 "hostname && uptime"
```

Example Jetson validation:

```bash
ssh codeaijetson@192.168.1.105 "hostname && uptime"
```

Then check recent auth activity on the node:

```bash
sudo journalctl -u ssh --since "2 min ago"
```

## 6. Preferred fleet-level verification

```bash
bash scripts/ops/push-registry-config.sh --check
```

That path validates that the configured SSH users and node targets are actually usable across the active cluster.

## 7. Done criteria

- the new key is present with correct permissions
- direct SSH works for the intended node/user pair
- `push-registry-config.sh --check` still returns all configured nodes `OK`

