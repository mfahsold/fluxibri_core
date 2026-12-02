#!/usr/bin/env bash
# Omarchy-Guest starten — der Booter, den scripts/omarchy_lease.py aufruft,
# wenn die Lease die VM hochfahren muss (bare-Metal-Gäste brauchen ihn nie:
# dort läuft die Engine schon auf der Maschine selbst).
#
#   deploy/hosts/omarchy/omarchy-vm.sh          # starten (idempotent)
#   OMARCHY_VM_MEM=13G ./omarchy-vm.sh    # Größe wählen
#
# Alles patient: Gastdisk, Firmware-Variablen und Serial-Log liegen unter
# $OMARCHY_DIR (Default $HOME/.fluxibri/omarchy — die zaehlt waechst mit dem
# Rechnerleben, /tmp tut das nicht). Der SSH-Key steht dauerhaft unter
# $HOME/.fluxibri/id_omarchy. Wird etwas vermisst, sagt der Script genau,
# was fehlt — und bootet trotzdem nichts Falsches.
set -euo pipefail

DIR="${OMARCHY_DIR:-$HOME/.fluxibri/omarchy}"
DISK="$DIR/omarchy-disk.qcow2"
NVRAM="$DIR/ovmf-vars.fd"
SERIAL="$DIR/serial.log"
QEMU="${QEMU:-qemu-system-aarch64}"
QEMU_EFI="${QEMU_EFI:-/opt/homebrew/share/qemu/edk2-aarch64-code.fd}"

# 13G Default: die Engine reserviert 8 GiB für den Desktop und
# qwen3-4b-llamacpp meldet einen Peak von 3,5 GiB — unter ca. 12 GiB
# lehnt die Engine den Start ab (Engine-Regel, nicht unsere). Auf einem
# 16-GB-Mac teilt sich der Gast das RAM mit dem Modellserver: wer parallel
# Sprachdienste fährt, startet kleiner (OMARCHY_VM_MEM=5G) und lässt die
# erste Modell-Charge nachladen — die Lease wartet mit `status --json` auf
# den Moment, in dem es läuft (Startzeiten sind bewusst irrelevant).
MEM="${OMARCHY_VM_MEM:-13G}"
PORT="${OMARCHY_SSH_PORT:-2202}"

say() { printf 'omarchy-vm: %s\n' "$1"; }
fail() { printf 'omarchy-vm: FEHLER — %s\n' "$1" >&2; exit 1; }

command -v "$QEMU" >/dev/null 2>&1 || fail "$QEMU nicht gefunden (brew install qemu)"
[[ -f "$QEMU_EFI" ]] || fail "UEFI-Firmware fehlt: $QEMU_EFI (brew install qemu)"
[[ -f "$DISK" ]] || fail "Gastdisk fehlt: $DISK — einmalig per ISO installieren, siehe deploy/hosts/omarchy/README.md"
if [[ ! -f "$NVRAM" ]]; then
  VARS_TEMPLATE="${QEMU_EFI/-code.fd/-vars.fd}"
  [[ -f "$VARS_TEMPLATE" ]] || fail "Firmware-Variablen fehlen und kein Template da: $NVRAM / $VARS_TEMPLATE"
  cp "$VARS_TEMPLATE" "$NVRAM"
  say "Firmware-Variablen $NVRAM neu angelegt"
fi
KEY="${OMARCHY_SSH_ID:-$HOME/.fluxibri/id_omarchy}"
[[ -f "$KEY" ]] || say "Warnung: SSH-Key $KEY fehlt — die Lease kann nicht hinein"

# Idempotent: derselbe Gast nur einmal.
if pgrep -f "qemu-system-aarch64.*$(basename "$DISK")" >/dev/null 2>&1; then
  say "läuft bereits (pid $(pgrep -f "qemu-system-aarch64.*$(basename "$DISK")" | head -1))"
  exit 0
fi

mkdir -p "$DIR"
nohup "$QEMU" \
  -machine virt,gic-version=3 -accel hvf -cpu host -smp 4 \
  -m "$MEM" \
  -drive "if=pflash,format=raw,readonly=on,file=$QEMU_EFI" \
  -drive "if=pflash,format=raw,file=$NVRAM" \
  -drive "if=virtio,format=qcow2,file=$DISK" \
  -netdev "user,id=net0,hostfwd=tcp::${PORT}-:22" \
  -device virtio-net-pci,netdev=net0 \
  -device virtio-rng-pci \
  -display none \
  -serial "file:$SERIAL" \
  >/dev/null 2>> "$DIR/qemu.err" &
disown "$!" 2>/dev/null || true
say "gestartet (pid $!, mem=$MEM, ssh-port=$PORT) — der Gast braucht Sekunden bis Minuten bis ssh antwortet"
