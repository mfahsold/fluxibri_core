#!/usr/bin/env python3
"""Exactness gate for KV-cache and quantization changes.

A KV-cache quantization that is merely faster is not a verdict.  Greedy
decoding is deterministic, so the same panel must produce the same tokens
before and after the change - and a panel shorter than a couple of thousand
prompt tokens says nothing about a cache that only misbehaves when it is long.
This tool therefore refuses to record a baseline unless every panel prompt is
at least ``--min-prompt-tokens`` long, as counted by the server itself.

The fingerprint covers the assistant message (text and tool calls) and the
finish reason.  Anything that changes the generated tokens changes the hash.

    # once, on the known-good KV setting
    python3 scripts/quality_gate.py --model voice:chain --panel panel.jsonl \
        --record /tmp/kv-baseline.json

    # after switching KV quantization (server restarted, same model)
    python3 scripts/quality_gate.py --model voice:chain --panel panel.jsonl \
        --check /tmp/kv-baseline.json

Exit codes: 0 identical, 1 different or incomplete, 2 usage/transport error.
Standard library only.
"""

from __future__ import annotations

import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import sys
from typing import Any, Dict, List, Optional
import urllib.error
import urllib.request

SCHEMA = 1
DEFAULT_URL = "http://127.0.0.1:8091"


class GateError(RuntimeError):
    pass


def chat_endpoint(url: str) -> str:
    value = str(url or DEFAULT_URL).rstrip("/")
    if value.endswith("/chat/completions"):
        return value
    if value.endswith("/v1"):
        return value + "/chat/completions"
    return value + "/v1/chat/completions"


def load_panel(path: Path) -> List[Dict[str, Any]]:
    """Read a panel: JSONL items, a JSON list, or one whole text file."""
    path = Path(path)
    text = path.read_text(encoding="utf-8")
    if path.suffix == ".txt":
        return [{"id": path.stem,
                 "messages": [{"role": "user", "content": text}]}]
    if path.suffix == ".json":
        data = json.loads(text)
        raw = data.get("items") if isinstance(data, dict) else data
        if not isinstance(raw, list):
            raise GateError("panel JSON must be a list or {\"items\": [...]}")
        return [normalize_item(item, index) for index, item in enumerate(raw)]
    items = []
    for number, line in enumerate(text.splitlines(), 1):
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        try:
            item = json.loads(line)
        except ValueError as error:
            raise GateError("panel line %d is not JSON: %s" % (number, error))
        items.append(normalize_item(item, len(items)))
    if not items:
        raise GateError("panel is empty")
    return items


def normalize_item(item: Any, index: int) -> Dict[str, Any]:
    if isinstance(item, str):
        return {"id": "item-%03d" % index,
                "messages": [{"role": "user", "content": item}]}
    if not isinstance(item, dict):
        raise GateError("panel item %d must be a string or an object" % index)
    item_id = str(item.get("id") or "item-%03d" % index)
    if "messages" in item:
        messages = item["messages"]
        if not isinstance(messages, list) or not messages:
            raise GateError("panel item %s has no messages" % item_id)
        return {"id": item_id, "messages": messages}
    prompt = item.get("prompt")
    if not isinstance(prompt, str) or not prompt:
        raise GateError("panel item %s needs a non-empty prompt" % item_id)
    return {"id": item_id, "messages": [{"role": "user", "content": prompt}]}


def fingerprint(response: Dict[str, Any]) -> Dict[str, Any]:
    """Stable identity of one greedy answer, long enough to notice drift."""
    choices = response.get("choices")
    if not isinstance(choices, list) or not choices:
        raise GateError("server returned no choices")
    choice = choices[0] or {}
    message = choice.get("message") or {}
    material = {
        "content": message.get("content"),
        "tool_calls": message.get("tool_calls"),
        "finish_reason": choice.get("finish_reason"),
    }
    encoded = json.dumps(material, ensure_ascii=False, sort_keys=True,
                        separators=(",", ":")).encode("utf-8")
    usage = response.get("usage") or {}
    return {
        "fingerprint": hashlib.sha256(encoded).hexdigest()[:16],
        "prompt_tokens": int(usage.get("prompt_tokens") or 0),
        "completion_tokens": int(usage.get("completion_tokens") or 0),
        "finish_reason": choice.get("finish_reason"),
    }


def ask(endpoint: str, model: str, messages: List[Dict[str, Any]],
        max_tokens: int, timeout: float,
        api_key: str = "") -> Dict[str, Any]:
    body = json.dumps({"model": model, "messages": messages,
                       "temperature": 0, "max_tokens": max_tokens,
                       "stream": False}).encode("utf-8")
    request = urllib.request.Request(endpoint, data=body, method="POST")
    request.add_header("Content-Type", "application/json")
    if api_key:
        request.add_header("Authorization", "Bearer " + api_key)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return json.loads(response.read().decode("utf-8"))
    except urllib.error.HTTPError as error:
        detail = error.read(500).decode("utf-8", "replace")
        raise GateError("HTTP %d from %s: %s" % (error.code, endpoint, detail))
    except (urllib.error.URLError, OSError) as error:
        raise GateError("cannot reach %s: %s" % (endpoint, error))
    except ValueError as error:
        raise GateError("server answered with invalid JSON: %s" % error)


def run_panel(args, items: List[Dict[str, Any]]) -> List[Dict[str, Any]]:
    endpoint = chat_endpoint(args.url)
    results = []
    for item in items:
        response = ask(endpoint, args.model, item["messages"],
                       args.max_tokens, args.timeout,
                       api_key=args.api_key or os.environ.get("OPENAI_API_KEY", ""))
        result = {"id": item["id"], **fingerprint(response)}
        results.append(result)
        print("  %-24s prompt %5d tok · answer %3d tok · %s" % (
            result["id"], result["prompt_tokens"], result["completion_tokens"],
            result["fingerprint"]), file=sys.stderr)
    return results


def record(args, items: List[Dict[str, Any]]) -> int:
    results = run_panel(args, items)
    short = [item for item in results
             if item["prompt_tokens"] < args.min_prompt_tokens]
    if short and not args.allow_short_panel:
        raise GateError(
            "%d prompt(s) below %d tokens (%s); a short panel cannot judge a KV "
            "cache. Lengthen the panel or pass --allow-short-panel for a smoke test."
            % (len(short), args.min_prompt_tokens,
               ", ".join(item["id"] for item in short)))
    baseline = {
        "schema": SCHEMA,
        "created": datetime.datetime.now(datetime.timezone.utc).isoformat(
            timespec="seconds"),
        "model": args.model,
        "endpoint": chat_endpoint(args.url),
        "min_prompt_tokens": args.min_prompt_tokens,
        "max_tokens": args.max_tokens,
        "items": results,
    }
    target = Path(args.record)
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(json.dumps(baseline, ensure_ascii=False, indent=2) + "\n",
                      encoding="utf-8")
    print("recorded %d item(s) in %s" % (len(results), target))
    return 0


def check(args, items: List[Dict[str, Any]]) -> int:
    try:
        baseline = json.loads(Path(args.check).read_text(encoding="utf-8"))
    except (OSError, ValueError) as error:
        raise GateError("cannot read baseline %s: %s" % (args.check, error))
    if baseline.get("schema") != SCHEMA:
        raise GateError("baseline schema is not %d" % SCHEMA)
    expected = {str(item["id"]): item for item in baseline.get("items") or []}
    if not expected:
        raise GateError("baseline has no items")
    if baseline.get("model") and baseline["model"] != args.model:
        print("warning: baseline was recorded for model %r, checking %r" % (
            baseline["model"], args.model), file=sys.stderr)
    results = run_panel(args, items)
    actual = {str(item["id"]): item for item in results}
    problems = []
    for item_id, wanted in expected.items():
        got = actual.get(item_id)
        if got is None:
            problems.append("%s: missing from this run" % item_id)
            continue
        if got["prompt_tokens"] != wanted.get("prompt_tokens"):
            problems.append("%s: prompt tokenized differently (%s -> %s)" % (
                item_id, wanted.get("prompt_tokens"), got["prompt_tokens"]))
        if got["fingerprint"] != wanted.get("fingerprint"):
            problems.append("%s: output changed (%s -> %s)" % (
                item_id, wanted.get("fingerprint"), got["fingerprint"]))
    for item_id in actual:
        if item_id not in expected:
            problems.append("%s: not in the baseline" % item_id)
    if problems:
        print("FAIL - the KV/quant setting is not output-equivalent:")
        for problem in problems:
            print("  - " + problem)
        return 1
    print("PASS - %d item(s) bit-identical to %s" % (len(expected), args.check))
    return 0


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--url", default=os.environ.get("FLUXIBRI_URL", DEFAULT_URL))
    parser.add_argument("--model", required=True)
    parser.add_argument("--panel", required=True, type=Path,
                        help="JSONL/JSON panel, or a .txt file as one prompt")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--record", metavar="BASELINE")
    group.add_argument("--check", metavar="BASELINE")
    parser.add_argument("--max-tokens", type=int, default=32)
    parser.add_argument("--min-prompt-tokens", type=int, default=2048)
    parser.add_argument("--timeout", type=float, default=120.0)
    parser.add_argument("--api-key", default="")
    parser.add_argument("--allow-short-panel", action="store_true",
                        help="record even when the panel is shorter than the minimum")
    args = parser.parse_args(argv)
    try:
        items = load_panel(args.panel)
        if args.record:
            return record(args, items)
        return check(args, items)
    except GateError as error:
        print("quality-gate: %s" % error, file=sys.stderr)
        return 2
    except KeyboardInterrupt:
        return 130


if __name__ == "__main__":
    raise SystemExit(main())
