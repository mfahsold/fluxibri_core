#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'USAGE'
Usage: scripts/ops/exo_gpu_probe.sh [options]

Options:
  --noshard           Target the exo-noshard deployment (default: app=exo)
  --namespace <ns>    Kubernetes namespace (default: kubeai-system)
  --label <selector>  Override pod label selector
  -h, --help          Show this help

The script inspects each Exo pod and prints the tinygrad default device,
all devices that successfully initialize, and the detected OpenCL platforms.
USAGE
}

NAMESPACE="kubeai-system"
LABEL_SELECTOR="app=exo"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --noshard)
      LABEL_SELECTOR="app=exo-noshard"
      shift
      ;;
    --namespace)
      NAMESPACE="$2"
      shift 2
      ;;
    --label)
      LABEL_SELECTOR="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

PODS=$(kubectl -n "${NAMESPACE}" get pods -l "${LABEL_SELECTOR}" -o jsonpath='{range .items[*]}{.metadata.name} {.spec.nodeName}{"\n"}{end}' 2>/dev/null || true)
if [[ -z "${PODS}" ]]; then
  echo "No Exo pods found in ${NAMESPACE} with selector ${LABEL_SELECTOR}." >&2
  exit 1
fi

printf "%-32s %-24s %-10s %-28s %-30s\n" "Pod" "Node" "Default" "Available" "OpenCL Platforms"
while read -r POD NODE; do
  [[ -z "${POD}" ]] && continue
  RAW_JSON=$(kubectl -n "${NAMESPACE}" exec "${POD}" -c exo -- sh -c "python - <<'PY'
import ctypes, json, contextlib, io
from tinygrad.device import Device
try:
    from tinygrad.runtime.autogen import opencl as cl
except Exception:
    cl = None

def opencl_platforms():
    if cl is None:
        return []
    try:
        num = ctypes.c_uint()
        if cl.clGetPlatformIDs(0, None, num) != 0 or num.value == 0:
            return []
        plats = (cl.cl_platform_id * num.value)()
        cl.clGetPlatformIDs(num.value, plats, None)
        names = []
        for p in plats:
            buf = ctypes.create_string_buffer(256)
            cl.clGetPlatformInfo(p, cl.CL_PLATFORM_NAME, 256, buf, None)
            names.append(buf.value.decode())
        return names
    except Exception as e:
        return [f'error:{e}']

buf = io.StringIO()
with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(buf):
    available, errors = [], {}
    for dev in Device._devices:
        if dev in ('DISK', 'NPY'):
            continue
        try:
            Device[dev]
            available.append(dev)
        except Exception as e:
            errors[dev] = str(e).splitlines()[-1]
    default_dev = getattr(Device.default, 'device', str(Device.default))
print(json.dumps({
    'default': default_dev,
    'available': available,
    'errors': errors,
    'opencl_platforms': opencl_platforms(),
}))
PY" 2>/dev/null || true)

  IFS=$'\t' read -r DEFAULT AVAILABLE PLATFORMS <<<"$(JSON="${RAW_JSON}" python3 - <<'PY'
import json, os, sys
raw = os.environ.get("JSON", "")
data = {}
lines = [ln.strip() for ln in raw.strip().splitlines() if ln.strip()]
for candidate in reversed(lines):
    try:
        data = json.loads(candidate)
        break
    except Exception:
        continue
if not data and "{" in raw and "}" in raw:
    try:
        data = json.loads(raw[raw.find("{"):raw.rfind("}")+1])
    except Exception:
        data = {}
def join_list(val):
    if not val:
        return "-"
    if isinstance(val, list):
        return ",".join(val)
    return str(val)
default = data.get("default", "-")
available = join_list(data.get("available", []))
platforms = join_list(data.get("opencl_platforms", []))
print(f"{default}\t{available}\t{platforms}")
PY
)"

  printf "%-32s %-24s %-10s %-28s %-30s\n" "${POD}" "${NODE}" "${DEFAULT}" "${AVAILABLE}" "${PLATFORMS}"
done <<< "${PODS}"
