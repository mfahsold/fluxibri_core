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

from fluxibri.config import chat_url_for_gate, default_gate_url

QUESTIONS = {
    "de": "Erklaere in zwei Saetzen, warum Photovoltaik im Winter weniger Strom liefert.",
    "tool": "Use the power_status tool, then answer with one short German sentence.",
    "json": "Answer with one JSON object only: {\"washer\": true} if 4200 W - 900 W - 1500 W pays a 2000 W washer, else {\"washer\": false}.",
}

def probe(url, model, question, max_tokens, timeout):
    body = {"model": model, "max_tokens": max_tokens, "temperature": 0,
            "messages": [{"role": "user", "content": question}]}
    request = urllib.request.Request(url, data=json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json"},
                                     method="POST")
    started = time.perf_counter()
    with urllib.request.urlopen(request, timeout=timeout) as response:
        model_served = response.headers.get("X-Power-Model", "")
        tokens = response.headers.get("X-Power-Tokens", "")
        payload = json.loads(response.read() or b"{}")
    wall = time.perf_counter() - started
    usage = payload.get("usage") or {}
    completion = usage.get("completion_tokens") or 0
    return {"wall_s": round(wall, 2), "completion_tokens": completion,
            "tok_s": round(completion / wall, 2) if wall else 0.0,
            "served": model_served, "grant_tokens": tokens,
            "answer": (payload.get("choices") or [{}])[0].get("message", {}).get("content", "")[:80]}

def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default=chat_url_for_gate(default_gate_url()),
                        help="chat completions endpoint (default: configured Powergate)")
    parser.add_argument("--model", default="qwen4-35b-a3b")
    parser.add_argument("--questions", default="de,tool,json")
    parser.add_argument("--max-tokens", type=int, default=128)
    parser.add_argument("--timeout", type=float, default=400.0)
    args = parser.parse_args(argv)
    for name in args.questions.split(","):
        try:
            result = probe(args.url, args.model, QUESTIONS[name], args.max_tokens, args.timeout)
        except Exception as error:  # noqa: BLE001 - a probe reports, never crashes
            result = {"error": repr(error)[:120]}
        print(name, json.dumps(result, ensure_ascii=False), flush=True)
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
