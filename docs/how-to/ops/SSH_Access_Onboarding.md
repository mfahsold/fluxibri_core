---
title: "SSH Access Onboarding"
summary: "Checklist for reviewing existing SSH trust data and safely adding new developer keys (e.g., matthias@thinkpad-t14s-gen6)."
updated: 2025-11-18
---

## 1. Identify the current trust model

Fluxibri aims to use the SSH certificate-authority workflow documented in
`docs/research/2025-11-07_Secure_VPN_and_Idempotent_Access.md`. Before touching
any server, confirm whether the node already trusts the user CA or still relies
on legacy `authorized_keys` files.

```bash
# Check if the host is configured for a user CA
sudo grep -n '^TrustedUserCAKeys' /etc/ssh/sshd_config
sudo test -f /etc/ssh/trusted-user-ca-keys.pem && echo "CA file present"
```

- If `TrustedUserCAKeys` is set, prefer issuing a short-lived certificate by
  signing the user’s public key with the CA. No changes to `authorized_keys`
  are needed; follow the CA playbook instead.
- If the CA file is missing (current situation on several Raspberry Pi and Jetson
  nodes), fall back to the traditional `authorized_keys` procedure below until
  the CA rollout is complete.

## 2. Enumerate existing authorized keys

When operating in legacy mode, inspect which user keys have already been
granted access. This avoids clobbering the file or leaving stale entries.

```bash
# Run as the target user (e.g., codeai) or via sudo -u
cat ~/.ssh/authorized_keys
```

Document the fingerprints of each key so you can track ownership:

```bash
ssh-keygen -lf ~/.ssh/authorized_keys
```

Store this list in the ops log before adding or removing entries.

## 3. Add the new laptop key (matthias@thinkpad-t14s-gen6)

1. Ensure the target account has an `.ssh` directory with correct permissions:

   ```bash
   mkdir -p ~/.ssh
   chmod 700 ~/.ssh
   ```

2. Append the new key to `authorized_keys` atomically:

   ```bash
   printf '%s\n' 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMFNl6jEBJhb+62BkiQmRER274qGrvvE8UHnuOdD9rLa matthias@thinkpad-t14s-gen6' >> ~/.ssh/authorized_keys
   chmod 600 ~/.ssh/authorized_keys
   ```

   *Avoid editing with a text editor over SSH; using `printf >>` prevents races
   and preserves file integrity.*

3. (Optional) Tag the entry with a comment in
   `/var/log/fluxibri/ssh-access.log` or your change log so future operators
   know who added the key and why.

## 4. Validate the new access path

1. From the ThinkPad, test connectivity:

   ```bash
   ssh codeai@<host-name>
   ```

2. On the server, tail the auth log to confirm the key comment appears:

   ```bash
   sudo journalctl -u ssh --since "1 min ago"
   ```

3. If the login fails, verify:
   - File permissions (700 on `~/.ssh`, 600 on `authorized_keys`).
   - The server’s `sshd_config` doesn’t restrict `PubkeyAuthentication`.
   - No `from="..."` restrictions are attached to the key line.

## 5. Plan the CA migration (next steps)

- Track which hosts still require manual `authorized_keys` edits.
- Once the CA infrastructure is deployed, replace the per-key entries by
  distributing the CA public key and removing legacy sprawl.
- Update this document when the certificate flow is live so onboarding reduces
  to "sign the user key" instead of editing every node.
