#!/usr/bin/env bash
# Install or update Fluxibri on a remote Linux host (Jetson, Pi 5) from this
# repository, the way the machines in this house are actually run: bundle the
# committed tree, unpack, install systemd units, keep existing config sacred.
#
#   scripts/install_remote.sh --device jetson --host user@ip [--key PATH]
#   scripts/install_remote.sh --device pi     --host user@ip --dry-run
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
case "$device" in
  jetson)
    src_dir=/opt/fluxibri/src
    units="deploy/hosts/jetson/llama.service:llama.service deploy/hosts/jetson/powergate.service:powergate.service"
    env_src=deploy/hosts/jetson/powergate.env.example
    env_dst=/opt/fluxibri/powergate.env
    sudo="sudo -n"
    probe="curl -s -m 3 http://127.0.0.1:8090/power"
    ;;
  pi)
    src_dir=\$HOME/fluxibri_core
    units="deploy/hosts/pi5/llama.service:pi-llama.service deploy/hosts/pi5/npu-vision.service:npu-vision.service"
    env_src=""
    env_dst=""
    sudo="sudo -n"
    probe="curl -s -m 3 http://127.0.0.1:8083/v1/models"
    ;;
  *) echo "unknown device: $device (this script knows: jetson, pi)" >&2; exit 2 ;;
esac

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

echo "== fluxibri install: $device at $host ($(git -C "$repo" rev-parse --short HEAD))"

# 1. Bundle the committed tree through a pipe: no temp files on either side.
if [ "$dry" = 0 ]; then
  echo "+ git archive HEAD | ssh $host 'cat > /tmp/fluxibri-bundle.tar'"
  git -C "$repo" archive HEAD | "${ssh_cmd[@]}" "$host" 'cat > /tmp/fluxibri-bundle.tar'
else
  echo "+ git archive HEAD | ssh $host 'cat > /tmp/fluxibri-bundle.tar'   (dry)"
fi

# 2. Unpack. Jetson keeps a service-owned directory; the Pi installs into the
#    user's home, so no privileges are needed to move files.
if [ "$device" = jetson ]; then
  remote "sudo -n install -d -o fluxibri -g fluxibri $src_dir && sudo -n tar -C $src_dir -xf /tmp/fluxibri-bundle.tar && sudo -n rm -f /tmp/fluxibri-bundle.tar"
else
  remote "mkdir -p \$HOME/fluxibri_core && tar -C \$HOME/fluxibri_core -xf /tmp/fluxibri-bundle.tar && rm -f /tmp/fluxibri-bundle.tar"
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

# 5. One honest probe. Loading a model takes up to a minute; this checks the
#    port answers something, doctor judges the rest.
echo "+ ssh $host '$probe'"
if [ "$dry" = 0 ]; then
  if "${ssh_cmd[@]}" "$host" "$probe" | grep -q .; then
    echo "probe answered"
  else
    echo "probe empty: model still loading, or unit failed. Check:"
    echo "  ssh $host '$sudo systemctl status <unit>'"
  fi
fi

echo
echo "verify on the box:  python3 <src dir>/scripts/doctor.py --url http://127.0.0.1:8090"
echo "done."
