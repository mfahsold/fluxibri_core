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
import math
import os
from pathlib import Path
import sys
from typing import Any, Dict, List, Optional
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.config import chat_url_for_gate, default_gate_url

SCHEMA = 1


class GateError(RuntimeError):
    pass


def chat_endpoint(url: str) -> str:
    value = str(url or default_gate_url()).rstrip("/")
    if value.endswith("/chat/completions"):
        return value
    return chat_url_for_gate(value)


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
        api_key: str = "", logprobs: bool = False,
        top_logprobs: int = 5) -> Dict[str, Any]:
    fields = {"model": model, "messages": messages,
              "temperature": 0, "max_tokens": max_tokens, "stream": False}
    if logprobs:
        fields["logprobs"] = True
        fields["top_logprobs"] = top_logprobs
    body = json.dumps(fields).encode("utf-8")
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


def token_logprobs(response: Dict[str, Any]) -> List[Dict[str, Any]]:
    """Per-token logprobs and the server's top-k list, when it returns them.

    llama.cpp returns the full top-k; some servers (MLX) return only the
    chosen token's logprob.  Both are useful, so keep the shape and let the
    metrics decide what is computable.
    """
    choices = response.get("choices") or [{}]
    content = ((choices[0] or {}).get("logprobs") or {}).get("content")
    if not isinstance(content, list):
        return []
    rows = []
    for entry in content:
        if not isinstance(entry, dict):
            continue
        top = []
        for candidate in entry.get("top_logprobs") or []:
            if isinstance(candidate, dict) and candidate.get("token") is not None:
                top.append({"token": str(candidate["token"]),
                            "logprob": float(candidate.get("logprob") or 0.0)})
        rows.append({"token": str(entry.get("token", "")),
                     "logprob": float(entry.get("logprob") or 0.0),
                     "top": top})
    return rows


def probability_metrics(expected: List[Dict[str, Any]],
                        actual: List[Dict[str, Any]]) -> Dict[str, Any]:
    """NLL delta and a KL that only claims what the data supports.

    The NLL delta (baseline logprob - run logprob) is exact for every token.
    The KL is computed on the intersection of both top-k lists, after
    renormalizing each side over that intersection: that is the exact KL of
    the two conditional distributions *given* the token is in the
    intersection.  It is a necessary check, never a proof of equality - mass
    outside the top-k is invisible.
    """
    nll, kls, top1 = [], [], 0
    for wanted, got in zip(expected, actual):
        nll.append(wanted["logprob"] - got["logprob"])
        if wanted.get("top") and got.get("top"):
            if wanted["top"][0]["token"] != got["top"][0]["token"]:
                top1 += 1
            p_raw = {row["token"]: math.exp(row["logprob"]) for row in wanted["top"]}
            q_raw = {row["token"]: math.exp(row["logprob"]) for row in got["top"]}
            shared = sorted(set(p_raw) & set(q_raw))
            p_sum = sum(p_raw[token] for token in shared)
            q_sum = sum(q_raw[token] for token in shared)
            if shared and p_sum > 0 and q_sum > 0:
                kls.append(sum(
                    (p_raw[token] / p_sum)
                    * math.log((p_raw[token] / p_sum) / (q_raw[token] / q_sum))
                    for token in shared))
    return {"positions": len(nll),
            "nll_delta": sum(nll) / len(nll) if nll else None,
            "kl": sum(kls) / len(kls) if kls else None,
            "kl_positions": len(kls),
            "top1_disagreements": top1}


def run_panel(args, items: List[Dict[str, Any]],
              logprobs: bool = False) -> List[Dict[str, Any]]:
    endpoint = chat_endpoint(args.url)
    results = []
    for item in items:
        response = ask(endpoint, args.model, item["messages"],
                       args.max_tokens, args.timeout,
                       api_key=args.api_key or os.environ.get("OPENAI_API_KEY", ""),
                       logprobs=logprobs)
        result = {"id": item["id"], **fingerprint(response)}
        probs = token_logprobs(response) if logprobs else []
        if probs:
            result["logprobs"] = probs
        results.append(result)
        print("  %-24s prompt %5d tok · answer %3d tok · %s" % (
            result["id"], result["prompt_tokens"], result["completion_tokens"],
            result["fingerprint"]), file=sys.stderr)
    return results


def record(args, items: List[Dict[str, Any]]) -> int:
    results = run_panel(args, items, logprobs=args.logprobs)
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
        "logprobs": bool(args.logprobs),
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
    want_logprobs = bool(args.logprobs or baseline.get("logprobs"))
    results = run_panel(args, items, logprobs=want_logprobs)
    actual = {str(item["id"]): item for item in results}
    problems = []
    nll_values, kl_values = [], []
    seen_logprobs = False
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
        if want_logprobs:
            wanted_probs = wanted.get("logprobs") or []
            got_probs = got.get("logprobs") or []
            if wanted_probs or got_probs:
                seen_logprobs = True
                if len(wanted_probs) != len(got_probs):
                    problems.append("%s: token count %d -> %d" % (
                        item_id, len(wanted_probs), len(got_probs)))
                metrics = probability_metrics(wanted_probs, got_probs)
                if metrics["nll_delta"] is not None:
                    nll_values.append(metrics["nll_delta"])
                    if (args.max_nll_delta is not None
                            and abs(metrics["nll_delta"]) > args.max_nll_delta):
                        problems.append("%s: mean NLL delta %+.5f exceeds %.5f" % (
                            item_id, metrics["nll_delta"], args.max_nll_delta))
                if metrics["kl"] is not None:
                    kl_values.append(metrics["kl"])
                    if args.max_kl is not None and metrics["kl"] > args.max_kl:
                        problems.append("%s: mean top-k KL %.5f exceeds %.5f" % (
                            item_id, metrics["kl"], args.max_kl))
    for item_id in actual:
        if item_id not in expected:
            problems.append("%s: not in the baseline" % item_id)
    if want_logprobs and not seen_logprobs:
        print("warning: the server returned no logprobs; only the text hash "
              "was checked", file=sys.stderr)
    detail = _metrics_line(nll_values, kl_values)
    if problems:
        print("FAIL - the KV/quant setting is not output-equivalent:")
        for problem in problems:
            print("  - " + problem)
        if detail:
            print("  " + detail)
        return 1
    print("PASS - %d item(s) bit-identical to %s%s" % (
        len(expected), args.check, (" · " + detail) if detail else ""))
    return 0


def _metrics_line(nll: List[float], kl: List[float]) -> str:
    parts = []
    if nll:
        parts.append("NLL delta %+.5f" % (sum(nll) / len(nll)))
    if kl:
        parts.append("KL(top-k) %.5f over %d token(s)" % (
            sum(kl) / len(kl), len(kl)))
    return " · ".join(parts)


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--url", default=default_gate_url(),
                        help="gate base or chat completions URL (default: configured Powergate)")
    parser.add_argument("--model", required=True)
    parser.add_argument("--panel", required=True, type=Path,
                        help="JSONL/JSON panel, or a .txt file as one prompt")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--record", metavar="BASELINE")
    group.add_argument("--check", metavar="BASELINE")
    parser.add_argument("--max-tokens", type=int, default=32)
    parser.add_argument("--min-prompt-tokens", type=int, default=2048)
    parser.add_argument("--logprobs", action="store_true",
                        help="also record per-token logprobs and compare top-k "
                             "distributions (the baseline remembers this)")
    parser.add_argument("--max-kl", type=float, default=None,
                        help="fail when the mean top-k KL exceeds this (nats)")
    parser.add_argument("--max-nll-delta", type=float, default=None,
                        help="fail when |mean NLL delta| exceeds this")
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
