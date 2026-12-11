#!/usr/bin/env bash
# Install/update the Pi's tiny-voca-de worker to the release Fluxibri pins.
# Run on the Pi from this checkout:
#
#   sudo bash scripts/install_pi_tts.sh
#
# Weights and the upstream checkout are artifacts outside Git.  The script
# downloads into a staging directory, verifies the upstream SHA-256 digests,
# then atomically replaces the ONNX model and restarts pi-tts.  The previous
# model is kept once for a manual rollback; no voice data leaves the house.
set -euo pipefail

CODE_TAG="v0.1.2"             # pinned upstream code release
MODEL_TAG="v0.1.1"            # v0.1.2 ships post-filters, not a new base model
MODEL_SHA256="2820b4238ee9ac6a62684e3a4a4496c9c9d78b24c3f24993dc0e793029d3be74"
JSON_SHA256="aadf3fa588925e21744ff7684fb1e22f8df0509a3eb8d1fdd1c5078e9382adf6"
VOCOS_BIG_SHA256="0ffd6cd0078dc1bff4e6bc3ac1f5e31d4a981df7458beec5902787ee03035e03"
VOCOS_SMALL_SHA256="e8a72c5d43f00c534049eb73a1c3602e4368e7309684005c45d3dd9193c1fedd"
ROOT="${TINY_VOCA_HOME:-/opt/voice/tiny-voca-de}"
SERVICE="pi-tts.service"

usage() {
  cat <<EOF
usage: sudo bash scripts/install_pi_tts.sh [--check]

  install the pinned tiny-voca-de code/model on this Pi and restart pi-tts
  --check   report the running worker's version and AI-mark support, no changes

Environment:
  TINY_VOCA_HOME   installation directory (default /opt/voice/tiny-voca-de)
  FLUXIBRI_TTS_URL health URL for --check (default http://127.0.0.1:8085/health)
EOF
}

if [[ "${1:-}" == "--check" ]]; then
  python3 - "${FLUXIBRI_TTS_URL:-http://127.0.0.1:8085/health}" <<'PY'
import json, sys, urllib.request
try:
    with urllib.request.urlopen(sys.argv[1], timeout=5) as response:
        health = json.load(response)
except Exception as error:
    raise SystemExit("pi-tts health check failed: %r" % (error,))
print(json.dumps(health, indent=2, ensure_ascii=False))
version = health.get("version") or {}
if version.get("code") != "v0.1.2":
    raise SystemExit("expected tiny-voca-de code v0.1.2, got %r" % version.get("code"))
if version.get("model") != "v0.1.1":
    raise SystemExit("expected tiny-voca-de model v0.1.1, got %r" % version.get("model"))
if version.get("vocos") != "big":
    raise SystemExit("expected Vocos big post-filter, got %r" % version.get("vocos"))
PY
  exit 0
fi
[[ "${1:-}" == "" ]] || { usage >&2; exit 2; }

if [[ "$(id -u)" -ne 0 ]]; then
  echo "This installer writes $ROOT and restarts $SERVICE; run it with sudo." >&2
  exit 1
fi
for tool in git python3 sha256sum curl systemctl runuser; do
  command -v "$tool" >/dev/null || { echo "missing tool: $tool" >&2; exit 1; }
done

owner="${TINY_VOCA_USER:-fluxibri}"
id "$owner" >/dev/null 2>&1 || {
  echo "user $owner does not exist; set TINY_VOCA_USER to the Pi worker account." >&2
  exit 1
}
group="$(id -gn "$owner")"
install -d -o "$owner" -g "$group" "$(dirname "$ROOT")"
if [[ ! -d "$ROOT/.git" ]]; then
  if [[ -e "$ROOT" ]]; then
    echo "$ROOT exists but is not a git checkout; refusing to replace it." >&2
    exit 1
  fi
  runuser -u "$owner" -- git clone https://github.com/marselnenaj/tiny-voca-de.git "$ROOT"
fi
runuser -u "$owner" -- git -C "$ROOT" fetch --depth 1 origin "refs/tags/$CODE_TAG:refs/tags/$CODE_TAG"
runuser -u "$owner" -- git -C "$ROOT" checkout --detach "$CODE_TAG"

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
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
repo="$(cd "$(dirname "$0")/.." && pwd)"
install -o "$owner" -g "$group" -m 0644 "$repo/deploy/hosts/pi5/pi-tts.py" /opt/voice/pi-tts.py
install -o root -g root -m 0644 "$repo/deploy/hosts/pi5/pi-tts.service" \
  /etc/systemd/system/pi-tts.service
cat > "$stage/release.json" <<EOF
{"code":"$CODE_TAG","model":"$MODEL_TAG","model_sha256":"$MODEL_SHA256","vocos":"big"}
EOF
install -o "$owner" -g "$group" -m 0644 "$stage/release.json" "$ROOT/fluxibri-tts-release.json"

systemctl daemon-reload
systemctl enable "$SERVICE"
systemctl restart "$SERVICE"
for _ in $(seq 1 30); do
  if curl -fsS -m 2 http://127.0.0.1:8085/health > "$stage/health.json" 2>/dev/null; then
    break
  fi
  sleep 1
done
cat "$stage/health.json" 2>/dev/null || true
echo
python3 - "$stage/health.json" <<'PY'
import json, sys
try:
    health = json.load(open(sys.argv[1], encoding="utf-8"))
except Exception as error:
    raise SystemExit("pi-tts did not become healthy: %r" % (error,))
version = health.get("version") or {}
assert version.get("code") == "v0.1.2", version
assert version.get("model") == "v0.1.1", version
assert version.get("vocos") in ("off", "big", "small") or str(version.get("vocos", "")).endswith(".pt"), version
print("tiny-voca-de updated: code %s, model %s, vocos %s"
      % (version["code"], version["model"], version.get("vocos")))
PY
