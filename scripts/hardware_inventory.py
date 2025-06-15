#!/usr/bin/env python
"""Print hardware information in JSON format.

Prefer ``go run ./cmd/hardware_inventory`` if Go is available. This Python
version remains for environments without Go.
"""

from __future__ import annotations

import json
import platform
import socket

try:
    import psutil
except Exception as exc:  # pragma: no cover - optional dependency
    raise SystemExit("psutil required for hardware_inventory") from exc

try:
    import GPUtil
    _GPUS = [gpu.name for gpu in GPUtil.getGPUs()]
except Exception:  # pragma: no cover - optional dependency
    _GPUS = []


def main() -> None:
    info = {
        "system": platform.system(),
        "hostname": socket.gethostname(),
        "ip_address": socket.gethostbyname(socket.gethostname()),
        "processor": platform.processor(),
        "cpu_count": psutil.cpu_count(logical=False),
        "total_memory_gb": round(psutil.virtual_memory().total / (1024**3), 2),
        "disk_total_gb": round(psutil.disk_usage("/").total / (1024**3), 2),
        "disk_free_gb": round(psutil.disk_usage("/").free / (1024**3), 2),
        "gpu": _GPUS or "N/A",
    }
    print(json.dumps(info, indent=2))


if __name__ == "__main__":  # pragma: no cover - script mode
    main()
