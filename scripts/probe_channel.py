#!/usr/bin/env python3
"""One bounded decode probe per channel: tok/s, served model, grant.

Standard library only. Sends a handful of short requests, never a flood.
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path
import sys
import time
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.config import AUTO_TEXT_MODEL, chat_url_for_gate, default_gate_url, qualify_model
from fluxibri.gate_http import (
    extract_choice_text,
    fetch_channels,
    local_opener,
    normalize_gate_url,
    suppress_thinking,
)

QUESTIONS = {
    "de": "Erklaere in zwei Saetzen, warum Photovoltaik im Winter weniger Strom liefert.",
    "tool": "Use the power_status tool, then answer with one short German sentence.",
    "json": "Answer with one JSON object only: {\"washer\": true} if 4200 W - 900 W - 1500 W pays a 2000 W washer, else {\"washer\": false}.",
}

def discover_default_model(url: str) -> str:
    """Resolve the first advertised text ``channel:model`` from Powergate."""
    base = str(url or "").strip()
    if base.endswith("/chat/completions"):
        base = base[:-len("/chat/completions")]
    try:
        inventory = fetch_channels(normalize_gate_url(base), timeout=5.0)
    except (OSError, ValueError):
        return AUTO_TEXT_MODEL
    for channel in inventory.get("channels") or ():
        if not isinstance(channel, dict) or channel.get("capability") != "text":
            continue
        name = str(channel.get("name") or "").strip()
        models = [str(m).strip() for m in (channel.get("models") or ()) if str(m).strip()]
        if name and models:
            return qualify_model(name, models[0])
    return AUTO_TEXT_MODEL


def probe(url, model, question, max_tokens, timeout):
    body = suppress_thinking({
        "model": model, "max_tokens": max_tokens, "temperature": 0,
        "messages": [{"role": "user", "content": question}],
    })
    request = urllib.request.Request(url, data=json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json"},
                                     method="POST")
    started = time.perf_counter()
    with local_opener().open(request, timeout=timeout) as response:
        model_served = response.headers.get("X-Power-Model", "")
        tokens = response.headers.get("X-Power-Tokens", "")
        payload = json.loads(response.read() or b"{}")
    wall = time.perf_counter() - started
    usage = payload.get("usage") or {}
    completion = usage.get("completion_tokens") or 0
    return {"wall_s": round(wall, 2), "completion_tokens": completion,
            "tok_s": round(completion / wall, 2) if wall else 0.0,
            "served": model_served, "grant_tokens": tokens,
            "answer": extract_choice_text(payload)[:80]}

def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default=chat_url_for_gate(default_gate_url()),
                        help="chat completions endpoint (default: configured Powergate)")
    parser.add_argument("--model", default="",
                        help="model or channel:model (default: first text channel from /channels)")
    parser.add_argument("--questions", default="de,tool,json")
    parser.add_argument("--max-tokens", type=int, default=128)
    parser.add_argument("--timeout", type=float, default=400.0)
    args = parser.parse_args(argv)
    model = args.model.strip() or discover_default_model(args.url)
    for name in args.questions.split(","):
        try:
            result = probe(args.url, model, QUESTIONS[name], args.max_tokens, args.timeout)
        except Exception as error:  # noqa: BLE001 - a probe reports, never crashes
            result = {"error": repr(error)[:120]}
        print(name, json.dumps(result, ensure_ascii=False), flush=True)
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
