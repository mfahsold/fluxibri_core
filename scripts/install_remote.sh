#!/usr/bin/env bash
# Install or update Fluxibri on a remote Linux host from its device profile.
# Ship the committed tree, stage bare-metal ARM64 binaries, install any systemd
# units the profile manages, and preserve existing operator configuration.
#
#   scripts/install_remote.sh --device jetson --host user@ip [--key PATH]
#   scripts/install_remote.sh --device pi     --host user@ip --dry-run
#   scripts/install_remote.sh --device pi-worker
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
ssh_cmd=(ssh -o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=yes)
[ -n "$key" ] && ssh_cmd+=(-o IdentitiesOnly=yes -i "$key")

# Per-device truth lives in deploy/hosts/*/install.json next to the units,
# not in a case statement: adding a machine means adding a profile.  The same
# manifest drives the release audit.
profile=$(python3 - "$repo" "$device" <<'PY'
import json, re, sys
from pathlib import Path
repo, device = Path(sys.argv[1]), sys.argv[2]
for path in sorted((repo / "deploy" / "hosts").glob("*/install.json")):
    data = json.loads(path.read_text(encoding="utf-8"))
    if data.get("device") == device:
        if not isinstance(data.get("probe"), str) or not data["probe"].strip():
            raise SystemExit("missing readiness probe in %s" % path)
        files = data.get("files", [])
        if not isinstance(files, list):
            raise SystemExit("files must be a list in %s" % path.name)
        for pair in files:
            if not isinstance(pair, str) or not re.fullmatch(r"[\w./-]+:/[\w./-]+", pair, re.ASCII):
                raise SystemExit("invalid runtime file mapping in %s" % path.name)
            source, target = map(Path, pair.split(":"))
            if (source.is_absolute() or ".." in source.parts or ".." in target.parts
                    or not (repo / source).is_file() or not target.name):
                raise SystemExit("invalid runtime file path in %s" % path.name)
        retired = data.get("retired_units", [])
        if not isinstance(retired, list):
            raise SystemExit("retired_units must be a list in %s" % path.name)
        for old_unit in retired:
            if not isinstance(old_unit, str) or not re.fullmatch(
                    r"[A-Za-z0-9@_.-]+\.(?:service|socket|timer|path)", old_unit, re.ASCII):
                raise SystemExit("invalid retired_units entry in %s" % path.name)
        print(json.dumps(data, ensure_ascii=False))
        raise SystemExit(0)
raise SystemExit("unknown device: %s (no deploy/hosts/*/install.json names it)" % device)
PY
) || exit 2

field() {
  python3 -c 'import json, sys
value = json.loads(sys.argv[1]).get(sys.argv[2])
if isinstance(value, list):
    print(" ".join(value))
elif isinstance(value, bool):
    print("1" if value else "")
else:
    print(value or "")' "$profile" "$1"
}

src_dir=$(field root)
root_owner=$(field owner)
systemd_scope=$(field scope)
sudo=""
[ "$(field sudo)" = "1" ] && sudo="sudo -n"
owner_sudo="$sudo"
[ -n "$root_owner" ] && [ -n "$sudo" ] && owner_sudo="$sudo -u ${root_owner%%:*}"
files=$(field files)
units=$(field units)
retired_units=$(field retired_units)
worker_instances=$(field worker_instances)
worker_profiles_dir=$(field worker_profiles_dir)
env_src=$(field env_source)
env_dst=$(field env_target)
probe=$(field probe)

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

remote() {
  echo "+ ssh $host $*"
  [ "$dry" = 1 ] && return 0
  "${ssh_cmd[@]}" -- "$host" "$*"
}

if [ -n "$(git -C "$repo" status --porcelain)" ] && [ "$allow_dirty" = 0 ]; then
  echo "working tree is dirty: the bundle ships HEAD, not your edits." >&2
  echo "commit, or pass --allow-dirty to ship HEAD anyway." >&2
  exit 1
fi

commit_ref=$(git -C "$repo" rev-parse HEAD)
commit_sha=$(git -C "$repo" rev-parse --short "$commit_ref")
echo "== fluxibri install: $device at $host ($commit_sha)"

# 0. Pre-build static bare-metal Linux ARM64 binaries on the workstation when
#    a musl cross-target is installed, so edge SBCs need no Rust compiler.
cross_dir="$repo/build/linux-arm64"
have_cross=0
if [ "$dry" = 0 ] && [ "${FLUXIBRI_SKIP_CROSS_BUILD:-0}" != "1" ]; then
  if bash "$repo/scripts/build_linux_arm64.sh" --if-available --quiet; then
    [ -x "$cross_dir/fluxibri-on-demand" ] && have_cross=1
  fi
fi

# 1. Prepare and lock the install root before reading its deployment stamp.
if [ -n "$root_owner" ]; then
  remote "$sudo install -d -o ${root_owner%%:*} -g ${root_owner##*:} $src_dir"
else
  remote "mkdir -p $src_dir"
fi
lock="$src_dir/.fluxibri-deploy-lock"
remote "$sudo mkdir $lock" || {
  echo "could not lock $device; check for another deployment" >&2
  exit 1
}
bundle=""
cleanup() {
  [ "$dry" = 0 ] || return 0
  "${ssh_cmd[@]}" -- "$host" "[ -z '$bundle' ] || rm -f '$bundle'; $sudo rmdir $lock" >/dev/null 2>&1 || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# 2. Unpack the selected commit and reconcile files retired since the stamp.
if [ "$dry" = 0 ]; then
  stamp=$("${ssh_cmd[@]}" -- "$host" "if [ -f $src_dir/.fluxibri-release ]; then cat $src_dir/.fluxibri-release; fi")
  previous=${stamp#commit=}
  previous=${previous%% *}
  retirement=$(python3 "$repo/scripts/reconcile_release.py" plan "$repo" "$previous" "$commit_ref")
  bundle=$("${ssh_cmd[@]}" -- "$host" 'mktemp /tmp/fluxibri-bundle.XXXXXXXX')
  if [[ ! "$bundle" =~ ^/tmp/fluxibri-bundle\.[a-zA-Z0-9]+$ ]]; then
    bundle=""
    echo "unexpected staging path on $device" >&2
    exit 1
  fi
  echo "+ git archive $commit_sha | ssh $host 'cat > $bundle'"
  git -C "$repo" archive "$commit_ref" | "${ssh_cmd[@]}" -- "$host" "cat > '$bundle'"
  if [ "$retirement" != "[]" ]; then
    reconcile_code=$(python3 -c 'from pathlib import Path; import shlex, sys
print(shlex.quote(Path(sys.argv[1]).read_text(encoding="utf-8")))' "$repo/scripts/reconcile_release.py")
    echo "+ reconcile files retired since $previous"
    printf '%s\n' "$retirement" | "${ssh_cmd[@]}" -- "$host" \
      "$sudo python3 -c $reconcile_code prune $src_dir"
  fi
  remote "$sudo tar -C $src_dir -xf '$bundle'"
else
  echo "+ ship git archive $commit_sha through a private staging file and reconcile retired paths (dry)"
fi

# 3. The env file is household truth: created from the example once, never
#    overwritten. A changed example says so loudly instead of silently.
if [ -n "$env_src" ]; then
  remote "test -f $env_dst || { sudo -n install -d \$(dirname $env_dst); sudo -n cp $src_dir/$env_src $env_dst; echo 'env created from example'; }"
  if [ "$dry" = 0 ] && ! "${ssh_cmd[@]}" -- "$host" "sudo -n cmp -s $src_dir/$env_src $env_dst" 2>/dev/null; then
    if "${ssh_cmd[@]}" -- "$host" "test -f $env_dst"; then
      echo "note: $env_dst differs from $env_src (yours wins; diff them if you expected a change)"
    fi
  fi
fi

# 3b. Stage bare-metal Rust binaries on the target node:
#     1) Upload static aarch64-unknown-linux-musl ELF binaries when cross-built.
#     2) Otherwise build natively on the node if Cargo is installed.
#     3) Ensure executable stdlib Python fallbacks exist when no binary was built.
shipped_cross=0
if [ "$dry" = 0 ] && [ "$have_cross" = 1 ]; then
  remote_arch=$("${ssh_cmd[@]}" -- "$host" "uname -s -m" 2>/dev/null || true)
  if [ "$remote_arch" = "Linux aarch64" ]; then
    echo "+ ship static Linux ARM64 bare-metal binaries -> $src_dir/build/cargo.noindex/release"
    remote "$owner_sudo mkdir -p $src_dir/build/cargo.noindex/release $src_dir/build/control-rust/release"
    tar -C "$cross_dir" -cf - fluxibri-on-demand fluxibri-ax-vision | \
      "${ssh_cmd[@]}" -- "$host" "$owner_sudo tar -C $src_dir/build/cargo.noindex/release -xf - && $owner_sudo chmod 0755 $src_dir/build/cargo.noindex/release/fluxibri-on-demand $src_dir/build/cargo.noindex/release/fluxibri-ax-vision"
    if [ -x "$cross_dir/fluxibri-control" ]; then
      tar -C "$cross_dir" -cf - fluxibri-control | \
        "${ssh_cmd[@]}" -- "$host" "$owner_sudo tar -C $src_dir/build/control-rust/release -xf - && $owner_sudo chmod 0755 $src_dir/build/control-rust/release/fluxibri-control"
    fi
    shipped_cross=1
  fi
elif [ "$dry" = 1 ]; then
  echo "+ stage static Linux ARM64 bare-metal binaries (fluxibri-on-demand, fluxibri-ax-vision, fluxibri-control) (dry)"
fi

if [ "$shipped_cross" = 0 ]; then
  remote "if command -v cargo >/dev/null 2>&1 && [ -f $src_dir/workers/on-demand-rust/Cargo.toml ]; then (cd $src_dir && $owner_sudo cargo build --locked --release --manifest-path workers/on-demand-rust/Cargo.toml) || echo 'note: fluxibri-on-demand build skipped; keeping Python fallback'; fi"
  remote "$owner_sudo mkdir -p $src_dir/build/cargo.noindex/release && test -x $src_dir/build/cargo.noindex/release/fluxibri-on-demand || $owner_sudo install -m 0755 $src_dir/workers/on_demand.py $src_dir/build/cargo.noindex/release/fluxibri-on-demand && test -x $src_dir/build/cargo.noindex/release/fluxibri-ax-vision || $owner_sudo install -m 0755 $src_dir/workers/pi-vision/npu_server.py $src_dir/build/cargo.noindex/release/fluxibri-ax-vision"
fi

# 4. Managed runtime files must be present before their units can start.
for pair in $files; do
  file_src=${pair%%:*}; file_dst=${pair#*:}
  remote "$sudo install -D -m 0644 $src_dir/$file_src $file_dst"
  if [ "$file_src" = "workers/on_demand.py" ]; then
    bin_dst="$(dirname "$file_dst")/fluxibri-on-demand"
    remote "if [ -x $src_dir/build/cargo.noindex/release/fluxibri-on-demand ]; then $sudo install -D -m 0755 $src_dir/build/cargo.noindex/release/fluxibri-on-demand $bin_dst; else $sudo install -D -m 0755 $src_dir/workers/on_demand.py $bin_dst; fi"
  elif [ "$file_src" = "workers/pi-vision/npu_server.py" ]; then
    bin_dst="$(dirname "$file_dst")/fluxibri-ax-vision"
    remote "if [ -x $src_dir/build/cargo.noindex/release/fluxibri-ax-vision ]; then $sudo install -D -m 0755 $src_dir/build/cargo.noindex/release/fluxibri-ax-vision $bin_dst; else $sudo install -D -m 0755 $src_dir/workers/pi-vision/npu_server.py $bin_dst; fi"
  fi
done

# 5. Units: install, then enable. Model paths inside are checked by the
#    units themselves (ExecStartPre), so a missing weight fails one start
#    with a message, not a restart loop.
if [ -z "$units" ]; then
  echo "join profile: no systemd units to install"
elif [ "$systemd_scope" = "user" ]; then
  remote "mkdir -p \$HOME/.config/systemd/user"
  shared_units=""
  for pair in $units; do
    unit_src=${pair%%:*}; unit_dst=${pair##*:}
    remote "cp $src_dir/$unit_src \$HOME/.config/systemd/user/$unit_dst"
    case "$unit_dst" in
      *@.service) ;;
      *) shared_units="${shared_units:+$shared_units }$unit_dst" ;;
    esac
  done
  if [ -n "$worker_profiles_dir" ] && [ -n "$worker_instances" ]; then
    remote "mkdir -p \$HOME/.config/fluxibri/workers && cp $src_dir/$worker_profiles_dir/*.json \$HOME/.config/fluxibri/workers/"
  fi
  remote "systemctl --user daemon-reload"
  if [ -n "$retired_units" ]; then
    # Drain and disable any retired legacy units BEFORE stopping shared units
    # (e.g. fluxibri-cdsprpcd.service) or starting renamed replacements.
    removed_unit_files=0
    for old_unit in $retired_units; do
      remote "case \"\$(systemctl --user is-active $old_unit 2>/dev/null || true)\" in active|activating|reloading) systemctl --user stop $old_unit ;; esac && { systemctl --user disable $old_unit 2>/dev/null || true; }"
      case "$old_unit" in
        fluxibri-worker@*.service)
          old_inst=${old_unit#fluxibri-worker@}
          old_inst=${old_inst%.service}
          remote "rm -f \$HOME/.config/fluxibri/workers/$old_inst.json"
          ;;
        *@*.service) ;;
        *)
          remote "rm -f \$HOME/.config/systemd/user/$old_unit"
          removed_unit_files=1
          ;;
      esac
    done
    if [ "$removed_unit_files" = 1 ]; then
      remote "systemctl --user daemon-reload"
    fi
  fi
  drained=0
  if [ "$restart" = 1 ] && [ -n "$worker_instances" ] && [ -n "$shared_units" ]; then
    # Drain dependent worker instances before stopping/restarting shared units
    # (e.g. T14s NPU workers before fluxibri-cdsprpcd.service).
    worker_units=""
    for inst in $worker_instances; do
      worker_units="${worker_units:+$worker_units }fluxibri-worker@$inst.service"
    done
    remote "systemctl --user stop $worker_units"
    remote "systemctl --user stop $shared_units"
    drained=1
  fi
  for unit_dst in $shared_units; do
    if [ "$restart" = 1 ] && [ "$drained" = 0 ]; then
      remote "systemctl --user enable --now $unit_dst && systemctl --user restart $unit_dst"
    else
      remote "systemctl --user enable --now $unit_dst"
    fi
  done
  for inst in $worker_instances; do
    if [ "$restart" = 1 ] && [ "$drained" = 0 ]; then
      remote "systemctl --user enable --now fluxibri-worker@$inst.service && systemctl --user restart fluxibri-worker@$inst.service"
    else
      remote "systemctl --user enable --now fluxibri-worker@$inst.service"
    fi
  done
else
  for pair in $units; do
    unit_src=${pair%%:*}; unit_dst=${pair##*:}
    remote "$sudo cp $src_dir/$unit_src /etc/systemd/system/$unit_dst"
  done
  remote "sudo -n systemctl daemon-reload"
  if [ -n "$retired_units" ]; then
    removed_unit_files=0
    for old_unit in $retired_units; do
      remote "case \"\$(sudo -n systemctl is-active $old_unit 2>/dev/null || true)\" in active|activating|reloading) sudo -n systemctl stop $old_unit ;; esac && { sudo -n systemctl disable $old_unit 2>/dev/null || true; }"
      case "$old_unit" in
        *@*.service) ;;
        *)
          remote "sudo -n rm -f /etc/systemd/system/$old_unit"
          removed_unit_files=1
          ;;
      esac
    done
    if [ "$removed_unit_files" = 1 ]; then
      remote "sudo -n systemctl daemon-reload"
    fi
  fi
  for pair in $units; do
    unit_dst=${pair##*:}
    if [ "$restart" = 1 ]; then
      remote "sudo -n systemctl enable --now $unit_dst && sudo -n systemctl restart $unit_dst"
    else
      remote "sudo -n systemctl enable --now $unit_dst"
    fi
  done
fi

# 6. Give a freshly started worker time to load its model. Keep the last
# healthy stamp when the service fails or the SSH connection drops.
wait_command=$(python3 -c 'import shlex, sys
print("timeout 90s sh -c " + shlex.quote("until (" + sys.argv[1] + ") >/dev/null 2>&1; do sleep 2; done"))' "$probe")
if ! remote "$wait_command"; then
  echo "readiness probe failed on $device; the release stamp was not updated" >&2
  exit 1
fi

# 7. Record the completed install after the configured readiness check.
deployed_at=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
release_line="commit=$commit_sha deployed_at=$deployed_at device=$device"
if [ -n "$root_owner" ]; then
  remote "printf '%s\n' '$release_line' | $sudo tee $src_dir/.fluxibri-release >/dev/null"
else
  remote "printf '%s\n' '$release_line' > $src_dir/.fluxibri-release"
fi

echo
echo "verify from the workstation:  fluxibri fleet && fluxibri doctor"
