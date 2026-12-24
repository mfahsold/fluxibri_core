#!/usr/bin/env bash
# Install/update the Pi's tiny-voca-de worker to the release Fluxibri pins.
# Run on the Pi from this checkout:
#
#   sudo bash scripts/install_pi_tts.sh
#
# Weights and the upstream checkout are artifacts outside Git.  The script
# downloads into a staging directory, verifies the upstream SHA-256 digests,
# then replaces the ONNX model and restarts pi-tts. The previous
# model is kept once for a manual rollback; no voice data leaves the house.
set -euo pipefail

CODE_TAG="v0.1.2"             # pinned upstream code release
MODEL_TAG="v0.1.1"            # v0.1.2 ships post-filters, not a new base model
MODEL_SHA256="2820b4238ee9ac6a62684e3a4a4496c9c9d78b24c3f24993dc0e793029d3be74"
JSON_SHA256="aadf3fa588925e21744ff7684fb1e22f8df0509a3eb8d1fdd1c5078e9382adf6"
VOCOS_BIG_SHA256="0ffd6cd0078dc1bff4e6bc3ac1f5e31d4a981df7458beec5902787ee03035e03"
VOCOS_SMALL_SHA256="e8a72c5d43f00c534049eb73a1c3602e4368e7309684005c45d3dd9193c1fedd"
SERVICE="pi-tts.service"
ON_DEMAND_PROXY="/opt/npu-vision/on_demand.py"
ON_DEMAND_BIN="/opt/npu-vision/fluxibri-on-demand"
repo="$(cd "$(dirname "$0")/.." && pwd)"

usage() {
  cat <<EOF
usage: sudo bash scripts/install_pi_tts.sh [--check | --dry-run]

  Install the pinned tiny-voca-de code and model on this Pi and restart pi-tts.
  --check     Check the running worker's release without making changes.
  --dry-run   Print the systemd unit and local health endpoint without making changes.

Environment:
  TINY_VOCA_HOME   installation directory (default /opt/voice/tiny-voca-de)
  TINY_VOCA_USER   service account (falls back to FLUXIBRI_USER or fluxibri)
  TINY_VOCA_PORT   worker port (default 8085)
  FLUXIBRI_TTS_URL optional alternate health URL for --check

Existing pi-tts settings are reused if no override is given.
EOF
}

[[ $# -le 1 ]] || { usage >&2; exit 2; }
mode="${1:-}"
case "$mode" in
  -h|--help) usage; exit 0 ;;
  ""|--check|--dry-run) ;;
  *) usage >&2; exit 2 ;;
esac

installed=""
if command -v systemctl >/dev/null; then
  installed="$(systemctl show -p User -p Environment "$SERVICE" 2>/dev/null || true)"
fi
settings="$(python3 - "$installed" <<'PY'
import os, re, shlex, sys

current = dict(line.split("=", 1) for line in sys.argv[1].splitlines() if "=" in line)
env = dict(item.split("=", 1) for item in shlex.split(current.get("Environment", ""))
           if "=" in item)
home = os.environ.get("TINY_VOCA_HOME") or env.get("TINY_VOCA_HOME") or "/opt/voice/tiny-voca-de"
owner = os.environ.get("TINY_VOCA_USER") or os.environ.get("FLUXIBRI_USER") or current.get("User") or "fluxibri"
port = os.environ.get("TINY_VOCA_PORT") or env.get("TINY_VOCA_PORT") or "8085"
if not os.path.isabs(home) or not home.isprintable() or os.path.normpath(home) in ("/", "//"):
    raise SystemExit("TINY_VOCA_HOME must be an absolute installation directory.")
if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*", owner):
    raise SystemExit("TINY_VOCA_USER must name a local service account.")
if not re.fullmatch(r"[0-9]{1,5}", port) or not 1 <= int(port) <= 65535:
    raise SystemExit("TINY_VOCA_PORT must be a port number from 1 to 65535.")
if int(port) + 10000 > 65535:
    raise SystemExit("TINY_VOCA_PORT must be at most 55535 for the on-demand backend port.")
print(os.path.normpath(home), owner, int(port), sep="\n")
PY
)"
{
  IFS= read -r ROOT
  IFS= read -r owner
  IFS= read -r port
} <<< "$settings"
health_url="http://127.0.0.1:$port/health"

check_health() {
  python3 - "$1" "$CODE_TAG" "$MODEL_TAG" "$2" <<'PY'
import json, sys, time, urllib.parse, urllib.request

url, code, model, count = sys.argv[1:]
if urllib.parse.urlsplit(url).scheme not in ("http", "https"):
    raise SystemExit("pi-tts health check needs an HTTP or HTTPS URL.")
attempts = int(count)
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
for attempt in range(attempts):
    try:
        with opener.open(url, timeout=2 if attempts > 1 else 5) as response:
            health = json.load(response)
        version = health.get("version") or {}
        if health.get("status") != "ok" or health.get("model") != "tiny-voca-de":
            raise ValueError("endpoint is not a healthy tiny-voca-de worker")
        if version.get("code") != code or version.get("model") != model:
            raise ValueError("expected code %s and model %s, got %r" % (code, model, version))
        vocos = version.get("vocos")
        if vocos not in ("off", "big", "small") and not str(vocos).endswith(".pt"):
            raise ValueError("invalid Vocos filter %r" % (vocos,))
    except (OSError, ValueError, AttributeError) as error:
        if attempt + 1 == attempts:
            raise SystemExit("pi-tts health check failed: %s" % error)
        time.sleep(1)
    else:
        print(json.dumps(health, indent=2, ensure_ascii=False))
        break
PY
}

if [[ "$mode" == "--check" ]]; then
  check_health "${FLUXIBRI_TTS_URL:-$health_url}" 1
  exit 0
fi

if ! group="$(id -gn "$owner" 2>/dev/null)"; then
  if [[ "$mode" != "--dry-run" ]]; then
    echo "User $owner does not exist. Set TINY_VOCA_USER to the Pi worker account." >&2
    exit 1
  fi
  group="$owner"
  echo "Account $owner does not exist on this host. Assuming a same-named group for the preview." >&2
fi

render_unit() {
  python3 - "$repo/deploy/hosts/pi5/$SERVICE.template" "$ROOT" "$owner" "$group" "$port" <<'PY'
from pathlib import Path
import re, sys

template, home, owner, group, port = sys.argv[1:]
if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*", group):
    raise SystemExit("The service account must have a valid systemd group name.")

def quote(value):
    return '"' + value.replace("\\", "\\\\").replace('"', '\\"').replace("%", "%%") + '"'

values = {"HOME_ENV": quote("TINY_VOCA_HOME=" + home), "PORT": port,
          "BACKEND_PORT": str(int(port) + 10000),
          "USER": owner, "GROUP": group}
print(re.sub(r"@([A-Z_]+)@", lambda match: values[match[1]],
             Path(template).read_text(encoding="utf-8")), end="")
PY
}

if [[ "$mode" == "--dry-run" ]]; then
  render_unit
  echo "# Health check: $health_url"
  exit 0
fi

if [[ "$(id -u)" -ne 0 ]]; then
  echo "This installer writes $ROOT and restarts $SERVICE; run it with sudo." >&2
  exit 1
fi
for tool in git python3 sha256sum curl systemctl runuser; do
  command -v "$tool" >/dev/null || { echo "missing tool: $tool" >&2; exit 1; }
done

stage="$(mktemp -d)"
clone=""
trap 'rm -rf -- "$stage"; if [[ -n "$clone" ]]; then rm -rf -- "$clone"; fi' EXIT
render_unit > "$stage/$SERVICE"

if [[ ! -d "$ROOT/.git" ]]; then
  if [[ -e "$ROOT" ]]; then
    echo "$ROOT exists but is not a git checkout; refusing to replace it." >&2
    exit 1
  fi
  parent="$(dirname "$ROOT")"
  if [[ ! -d "$parent" ]]; then
    install -d "$parent"
  fi
  clone="$(mktemp -d "$parent/.tiny-voca-clone.XXXXXX")"
  chown "$owner:$group" "$clone"
  runuser -u "$owner" -- git clone https://github.com/marselnenaj/tiny-voca-de.git "$clone"
  mv -T -- "$clone" "$ROOT"
  clone=""
fi
runuser -u "$owner" -- git -C "$ROOT" fetch --depth 1 origin "refs/tags/$CODE_TAG:refs/tags/$CODE_TAG"
runuser -u "$owner" -- git -C "$ROOT" checkout --detach "$CODE_TAG"

base="https://github.com/marselnenaj/tiny-voca-de/releases/download"
curl -fL --retry 3 -o "$stage/tiny-voca-de.onnx" "$base/$MODEL_TAG/tiny-voca-de.onnx"
curl -fL --retry 3 -o "$stage/tiny-voca-de.json" "$base/$MODEL_TAG/tiny-voca-de.json"
curl -fL --retry 3 -o "$stage/tiny-voca-de-vocos-big.pt" \
  "$base/$CODE_TAG/tiny-voca-de-vocos-big.pt"
curl -fL --retry 3 -o "$stage/tiny-voca-de-vocos-small.pt" \
  "$base/$CODE_TAG/tiny-voca-de-vocos-small.pt"
printf '%s  %s\n' \
  "$MODEL_SHA256" "$stage/tiny-voca-de.onnx" \
  "$JSON_SHA256" "$stage/tiny-voca-de.json" \
  "$VOCOS_BIG_SHA256" "$stage/tiny-voca-de-vocos-big.pt" \
  "$VOCOS_SMALL_SHA256" "$stage/tiny-voca-de-vocos-small.pt" | sha256sum -c -

# Python runtime dependencies for ONNX inference, the German frontend and
# the Vocos post-filter. Use --system-site-packages: Pi OS may already carry
# the large native wheels (numpy/onnxruntime/torch), and a fresh venv must
# not force a second copy through pip. Missing packages are installed into
# the venv. We intentionally do not import tiny_voca.infer: its extra CLI and
# training helper paths are not needed by the HTTP worker.
if [[ ! -x "$ROOT/.venv/bin/python" ]]; then
  runuser -u "$owner" -- python3 -m venv --system-site-packages "$ROOT/.venv"
fi
runuser -u "$owner" -- "$ROOT/.venv/bin/python" -m pip install --disable-pip-version-check -q -U pip
runuser -u "$owner" -- "$ROOT/.venv/bin/python" -m pip install --disable-pip-version-check -q \
  'numpy>=1.24,<3' 'onnxruntime>=1.18' 'espeakng-loader>=0.2.4,<0.3'
if ! runuser -u "$owner" -- "$ROOT/.venv/bin/python" -c 'import torch' 2>/dev/null; then
  echo "installing CPU torch for the optional Vocos post-filter"
  runuser -u "$owner" -- "$ROOT/.venv/bin/python" -m pip install --disable-pip-version-check -q \
    --index-url https://download.pytorch.org/whl/cpu 'torch>=2.4,<3'
fi

# Keep one previous model. Code changes are in Git; model artifacts are not.
if [[ -f "$ROOT/tiny-voca-de.onnx" && ! -f "$ROOT/tiny-voca-de.onnx.previous" ]]; then
  cp -a "$ROOT/tiny-voca-de.onnx" "$ROOT/tiny-voca-de.onnx.previous"
  [[ ! -f "$ROOT/tiny-voca-de.json" ]] || cp -a "$ROOT/tiny-voca-de.json" "$ROOT/tiny-voca-de.json.previous"
fi
install -o "$owner" -g "$group" -m 0644 "$stage/tiny-voca-de.onnx" "$ROOT/tiny-voca-de.onnx"
install -o "$owner" -g "$group" -m 0644 "$stage/tiny-voca-de.json" "$ROOT/tiny-voca-de.json"
install -o "$owner" -g "$group" -m 0644 "$stage/tiny-voca-de-vocos-big.pt" \
  "$ROOT/tiny-voca-de-vocos-big.pt"
install -o "$owner" -g "$group" -m 0644 "$stage/tiny-voca-de-vocos-small.pt" \
  "$ROOT/tiny-voca-de-vocos-small.pt"
install -o "$owner" -g "$group" -m 0644 "$repo/deploy/hosts/pi5/pi-tts.py" "$ROOT/fluxibri-pi-tts.py"
# One resident proxy copy serves all Pi model/speech units. The vision
# profile installs the same path from install.json.
install -D -o root -g root -m 0644 "$repo/workers/on_demand.py" "$ON_DEMAND_PROXY"
if [[ -x "$repo/build/cargo.noindex/release/fluxibri-on-demand" ]]; then
  install -D -o root -g root -m 0755 "$repo/build/cargo.noindex/release/fluxibri-on-demand" "$ON_DEMAND_BIN"
elif [[ ! -x "$ON_DEMAND_BIN" ]]; then
  install -D -o root -g root -m 0755 "$repo/workers/on_demand.py" "$ON_DEMAND_BIN"
fi
cat > "$stage/release.json" <<EOF
{"code":"$CODE_TAG","model":"$MODEL_TAG","model_sha256":"$MODEL_SHA256","vocos":"big"}
EOF
install -o "$owner" -g "$group" -m 0644 "$stage/release.json" "$ROOT/fluxibri-tts-release.json"
install -o root -g root -m 0644 "$stage/$SERVICE" "/etc/systemd/system/$SERVICE"

systemctl daemon-reload
systemctl enable "$SERVICE"
systemctl restart "$SERVICE"
# The old private copy was only for this service; drop it once the canonical
# proxy is running.
rm -f "$ROOT/fluxibri-on-demand.py"
check_health "$health_url" 30
