#!/usr/bin/env bash
# Provision only the Pi worker service identity.
# Host administration belongs here, not in Powergate or the Fluxibri runtime.
# Default is a read-only plan; --apply creates the account but changes no
# existing files, groups, ACLs, units, or services.
set -euo pipefail

mode="${1:---plan}"
case "$mode" in
  --plan|--apply) ;;
  *) echo "usage: $0 [--plan|--apply]" >&2; exit 2 ;;
esac

if [ "$(id -u)" -ne 0 ]; then
  echo "run as root (for example: sudo bash $0 --plan)" >&2
  exit 1
fi

name=fluxibri
home=/opt/fluxibri
shell=/usr/sbin/nologin

if ! test -x "$shell"; then
  echo "required non-login shell is missing: $shell" >&2
  exit 1
fi

if getent passwd "$name" >/dev/null; then
  entry=$(getent passwd "$name")
  current_home=$(printf '%s\n' "$entry" | cut -d: -f6)
  current_shell=$(printf '%s\n' "$entry" | cut -d: -f7)
  if [ "$current_home" != "$home" ] || [ "$current_shell" != "$shell" ]; then
    echo "existing $name account differs from the expected service identity; review manually" >&2
    exit 1
  fi
  if ! getent group "$name" >/dev/null; then
    echo "existing $name account has no same-name group; review manually" >&2
    exit 1
  fi
  echo "$name service account already matches the expected identity; no change"
  exit 0
fi

if getent group "$name" >/dev/null; then
  echo "group $name already exists without its service account; review manually" >&2
  exit 1
fi
if [ -e "$home" ]; then
  echo "$home already exists without the expected account; review manually" >&2
  exit 1
fi

printf 'plan: create system user/group %s, home %s (mode 0750), shell %s\n' \
  "$name" "$home" "$shell"
echo 'plan: no supplementary groups, existing file permissions, units, or services will be changed'

if [ "$mode" = "--apply" ]; then
  useradd --system --user-group --create-home --home-dir "$home" \
    --shell "$shell" "$name"
  chmod 0750 "$home"
  echo "$name service account created; no files or services were changed"
fi
