#!/usr/bin/env python
# llama_local/orchestrator/health_api.py
"""
Minimal FastAPI service exposing /healthz (JSON) and / (HTML dashboard).

Run:  python -m orchestrator.health_api
"""

from __future__ import annotations

import json
import os
from pathlib import Path
from typing import Dict

import uvicorn
from fastapi import FastAPI, Response, status
from fastapi.responses import HTMLResponse

from orchestrator.health import ping_hosts, ping_redis
from orchestrator.settings import CFG

app = FastAPI(title="LLM-Stack-Health", version="0.2.0")


def _build_targets() -> Dict[str, str]:
    return {
        "mistral": f"http://127.0.0.1:{CFG.models['mistral']['port']}/v1/models",
        "phi3":    f"http://127.0.0.1:{CFG.models['phi3']['port']}/v1/models",
    }


@app.get("/healthz", response_class=Response)
def healthz() -> Response:
    redis_ok = ping_redis(CFG.redis_url)
    hosts_ok = ping_hosts(_build_targets(), timeout=CFG.health_timeout)
    status_code = status.HTTP_200_OK if redis_ok and all(hosts_ok.values()) else 503

    payload = {"redis": redis_ok, **hosts_ok}
    return Response(
        content=json.dumps(payload),
        media_type="application/json",
        status_code=status_code,
    )


@app.get("/", response_class=HTMLResponse)
def dashboard() -> str:
    redis_ok = ping_redis(CFG.redis_url)
    hosts_ok = ping_hosts(_build_targets(), timeout=CFG.health_timeout)

    def badge(ok: bool) -> str:
        color = "limegreen" if ok else "crimson"
        label = "OK" if ok else "DOWN"
        return f'<span style="color:{color};font-weight:bold">{label}</span>'

    html = [
        "<h1>LLM-Local – Health-Dashboard</h1>",
        "<ul>",
        f"<li>Redis … {badge(redis_ok)}</li>",
        f"<li>Mistral … {badge(hosts_ok['mistral'])}</li>",
        f"<li>Phi-3 … {badge(hosts_ok['phi3'])}</li>",
        "</ul>",
    ]
    return "\n".join(html)


if __name__ == "__main__":
    port = int(os.getenv("HEALTH_PORT", "8077"))
    uvicorn.run(app, host="0.0.0.0", port=port, log_level="warning")
