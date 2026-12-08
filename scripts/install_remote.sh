#!/usr/bin/env bash
# Install or update Fluxibri on a remote Linux host (Jetson, Pi 5, T14s) from
# this repository, the way the machines in this house are actually run: bundle
# the committed tree, unpack, stamp .fluxibri-release, install systemd units,
# and keep existing config sacred.
#
#   scripts/install_remote.sh --device jetson --host user@ip [--key PATH]
#   scripts/install_remote.sh --device pi     --host user@ip --dry-run
#   scripts/install_remote.sh --device t14s   --host user@ip
#
# Nothing here downloads weights, edits an existing env file, or touches a
# machine the profiles below do not describe. --dry-run prints every command.

set -euo pipefail

device=""; host=""; key=""; dry=0; allow_dirty=0; restart=0
while [ $# -gt 0 ]; do
  case "$1" in
    --device) device=$2; shift 2 ;;
    --host)   host=$2; shift 2 ;;
    --key)    key=$2; shift 2 ;;
    --dry-run) dry=1; shift ;;
    --allow-dirty) allow_dirty=1; shift ;;
    --restart) restart=1; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

repo=$(cd "$(dirname "$0")/.." && pwd)
ssh_cmd=(ssh -o BatchMode=yes -o ConnectTimeout=10)
[ -n "$key" ] && ssh_cmd+=(-i "$key")

# Per-device truth. Adding a machine means adding a profile, not a flag soup.
# Pi 5 is a dedicated Sensorik/I/O node (NPU vision + ASR + TTS); CPU LLM
# serving (pi-llama) is retired from the productive fleet.
systemd_scope="system"
case "$device" in
  jetson)
    src_dir=/opt/fluxibri/src
    units="deploy/hosts/jetson/llama.service:llama.service"
    env_src=""
    env_dst=""
    sudo="sudo -n"
    probe="curl -s -m 3 http://127.0.0.1:8080/health"
    ;;
  pi)
    src_dir=\$HOME/fluxibri_core
    units="deploy/hosts/pi5/npu-vision.service:npu-vision.service"
    env_src=""
    env_dst=""
    sudo="sudo -n"
    probe="curl -fsS -m 3 http://127.0.0.1:8082/health && curl -fsS -m 3 http://127.0.0.1:8085/health && curl -fsS -m 3 http://127.0.0.1:8086/health"
    ;;
  t14s)
    src_dir=\$HOME/fluxibri_core
    units="deploy/hosts/t14s/fluxibri-lfm3.service:fluxibri-lfm3.service"
    env_src=""
    env_dst=""
    sudo=""
    systemd_scope="user"
    probe="curl -s -m 3 http://127.0.0.1:8087/health"
    ;;
  *) echo "unknown device: $device (this script knows: jetson, pi, t14s)" >&2; exit 2 ;;
esac

# SSH targets are operator data, not repository truth: --host wins, otherwise
# look the device up in ~/.fluxibri/hosts.json (never committed).
hosts_file=${FLUXIBRI_HOSTS_FILE:-$HOME/.fluxibri/hosts.json}
if [ -z "$host" ] && [ -r "$hosts_file" ]; then
  host=$(python3 -c 'import json, sys
try:
    table = json.load(open(sys.argv[1], encoding="utf-8"))
except (OSError, ValueError):
    sys.exit(0)
value = table.get(sys.argv[2], "") if isinstance(table, dict) else ""
print(value if isinstance(value, str) else "")' "$hosts_file" "$device")
fi
if [ -z "$host" ]; then
  echo "no SSH target for $device: pass --host user@host or add \"$device\": \"user@host\" to $hosts_file" >&2
  exit 2
fi

run() {  # echo, then run unless dry
  echo "+ $*"
  [ "$dry" = 1 ] && return 0
  "$@"
}

remote() {
  echo "+ ssh $host $*"
  [ "$dry" = 1 ] && return 0
  "${ssh_cmd[@]}" "$host" "$*"
}

if [ -n "$(git -C "$repo" status --porcelain)" ] && [ "$allow_dirty" = 0 ]; then
  echo "working tree is dirty: the bundle ships HEAD, not your edits." >&2
  echo "commit, or pass --allow-dirty to ship HEAD anyway." >&2
  exit 1
fi

commit_sha=$(git -C "$repo" rev-parse --short HEAD)
deployed_at=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
echo "== fluxibri install: $device at $host ($commit_sha)"

# 1. Bundle the committed tree through a pipe: no temp files on either side.
if [ "$dry" = 0 ]; then
  echo "+ git archive HEAD | ssh $host 'cat > /tmp/fluxibri-bundle.tar'"
  git -C "$repo" archive HEAD | "${ssh_cmd[@]}" "$host" 'cat > /tmp/fluxibri-bundle.tar'
else
  echo "+ git archive HEAD | ssh $host 'cat > /tmp/fluxibri-bundle.tar'   (dry)"
fi

# 2. Unpack and stamp .fluxibri-release so fleet audits can verify deployed HEAD.
release_line="commit=$commit_sha deployed_at=$deployed_at device=$device"
if [ "$device" = jetson ]; then
  remote "sudo -n install -d -o fluxibri -g fluxibri $src_dir && sudo -n tar -C $src_dir -xf /tmp/fluxibri-bundle.tar && sudo -n rm -f /tmp/fluxibri-bundle.tar && printf '%s\n' '$release_line' | sudo -n tee $src_dir/.fluxibri-release >/dev/null"
else
  remote "mkdir -p \$HOME/fluxibri_core && tar -C \$HOME/fluxibri_core -xf /tmp/fluxibri-bundle.tar && rm -f /tmp/fluxibri-bundle.tar && printf '%s\n' '$release_line' > \$HOME/fluxibri_core/.fluxibri-release"
fi

# 3. The env file is household truth: created from the example once, never
#    overwritten. A changed example says so loudly instead of silently.
if [ -n "$env_src" ]; then
  remote "test -f $env_dst || { sudo -n install -d \$(dirname $env_dst); sudo -n cp $src_dir/$env_src $env_dst; echo 'env created from example'; }"
  if [ "$dry" = 0 ] && ! "${ssh_cmd[@]}" "$host" "sudo -n cmp -s $src_dir/$env_src $env_dst" 2>/dev/null; then
    if "${ssh_cmd[@]}" "$host" "test -f $env_dst"; then
      echo "note: $env_dst differs from $env_src (yours wins; diff them if you expected a change)"
    fi
  fi
fi

# 4. Units: install, then enable. Model paths inside are checked by the
#    units themselves (ExecStartPre), so a missing weight fails one start
#    with a message, not a restart loop.
if [ "$systemd_scope" = "user" ]; then
  remote "mkdir -p \$HOME/.config/systemd/user"
  for pair in $units; do
    unit_src=${pair%%:*}; unit_dst=${pair##*:}
    remote "cp \$HOME/fluxibri_core/$unit_src \$HOME/.config/systemd/user/$unit_dst"
  done
  remote "systemctl --user daemon-reload"
  for pair in $units; do
    unit_dst=${pair##*:}
    if [ "$restart" = 1 ]; then
      remote "systemctl --user enable --now $unit_dst && systemctl --user restart $unit_dst"
    else
      remote "systemctl --user enable --now $unit_dst"
    fi
  done
else
  for pair in $units; do
    unit_src=${pair%%:*}; unit_dst=${pair##*:}
    if [ "$device" = jetson ]; then
      remote "sudo -n cp $src_dir/$unit_src /etc/systemd/system/$unit_dst"
    else
      remote "sudo -n cp \$HOME/fluxibri_core/$unit_src /etc/systemd/system/$unit_dst"
    fi
  done
  remote "sudo -n systemctl daemon-reload"
  for pair in $units; do
    unit_dst=${pair##*:}
    if [ "$restart" = 1 ]; then
      remote "sudo -n systemctl enable --now $unit_dst && sudo -n systemctl restart $unit_dst"
    else
      remote "sudo -n systemctl enable --now $unit_dst"
    fi
  done
fi

# 5. One honest probe. Loading a model takes up to a minute; this checks the
#    port answers something, doctor/fleet judges the rest.
echo "+ ssh $host '$probe'"
if [ "$dry" = 0 ]; then
  if "${ssh_cmd[@]}" "$host" "$probe" | grep -q .; then
    echo "probe answered"
  else
    echo "probe empty: model still loading, or unit failed. Check:"
    if [ "$systemd_scope" = "user" ]; then
      echo "  ssh $host 'systemctl --user status <unit>'"
    else
      echo "  ssh $host '$sudo systemctl status <unit>'"
    fi
  fi
fi

echo
echo "verify from the workstation:  fluxibri fleet && fluxibri doctor"
echo "done."
