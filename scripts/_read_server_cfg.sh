#!/usr/bin/env bash
# _read_server_cfg.sh – YAML → Shell-Exports  ©2025 – v1.2
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

[[ $# -eq 1 ]] || { echo "usage: $0 <phi3|mistral>" >&2; exit 1; }
MODEL_NAME="$1"

python - <<'PY' "$ROOT" "$MODEL_NAME"
import os, re, sys, json, yaml, pathlib
root   = pathlib.Path(sys.argv[1])
name   = sys.argv[2]
cfg    = yaml.safe_load((root/'config.yml').read_text())
model  = cfg['models'][name]
server = model['server']

out = {f"{name.upper()}_{k.upper()}": v for k, v in server.items()}
out.update({f"{name.upper()}_FILE": model['file'],
            f"{name.upper()}_PORT": model['port']})

env_re = re.compile(r"\$\{([^}:]+)(:-([^}]+))?\}")
def expand(s: str) -> str:
    return env_re.sub(lambda m: os.getenv(m.group(1), m.group(3) or ""), str(s))

for k, v in out.items():
    print(f'export {k}="{expand(v)}"')
PY
