#!/usr/bin/env python3
"""Compare estimated and worker-counted budgets on synthetic text prompts."""

from __future__ import annotations

import argparse
from contextlib import closing
from dataclasses import dataclass
from http.client import HTTPConnection, HTTPException
import json
from pathlib import Path
from statistics import median
import sys
from time import perf_counter
from typing import Callable


ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.documents import render as render_document
from fluxibri.work_checkpoint import dossier_prompt
from harness.memory_base import est_tokens


@dataclass(frozen=True)
class Passage:
    ref: str
    location: str
    text: str


@dataclass(frozen=True)
class Case:
    name: str
    passages: tuple[Passage, ...]
    required: frozenset[str]
    messages: Callable[[tuple[Passage, ...]], list[dict[str, str]]]


@dataclass(frozen=True)
class Packed:
    passages: tuple[Passage, ...]
    tokens: int


def _messages(system, prompt):
    return [{"role": "system", "content": system},
            {"role": "user", "content": prompt}]


def _invoice(passages):
    result = {
        "kind": "text", "name": "rechnung.txt", "truncated": False,
        "segments": [{"id": item.ref, "location": item.location, "text": item.text}
                     for item in passages],
    }
    return _messages(
        "Beantworte die Frage mit dem vorliegenden Beleg und zitiere seine Fundstelle.",
        render_document(result) + "\n\nWann ist dieselbe Rechnung fällig?",
    )


def _dossier(passages):
    work = {
        "request": "Schreibe ein Dossier mit 500 Wörtern über den Energieverbrauch.",
        "evidence": "\n\n".join(f"[{item.ref}] {item.location}\n{item.text}" for item in passages),
        "dossier": {"headings": ["Verbrauch", "Strommix", "Kosten", "Fazit"], "sections": []},
    }
    return _messages("Schreibe einen Abschnitt anhand der bestätigten Quellen.", dossier_prompt(work))


def _ledger(start, count):
    return "\n".join(
        f"INV-{i:06d} | {i % 28 + 1:02}.12.2026 | {(i * 13) % 500},{i % 100:02} € | A-{i % 17:02}"
        for i in range(start, start + count)
    )


def cases():
    issued = Passage("D1", "Seite 1", "Rechnungsdatum: 1. Dezember 2026.")
    due = Passage("D2", "Seite 2", "Fällig am 31. Dezember 2026.")
    # This dense, high-ranked appendix costs many more tokens than its character count suggests.
    appendix = Passage("D3", "Anhang", _ledger(1000, 400))
    january = Passage("D3", "Anhang Januar", _ledger(1000, 140))
    february = Passage("D4", "Anhang Februar", _ledger(1200, 115))
    readings = Passage("S1", "Messprotokoll", _ledger(2000, 88))
    source = Passage("S2", "Auswertung", "Am Messtag betrug der Verbrauch 5,4 kWh.")
    return (
        Case("invoice-follow-up", (issued, due), frozenset({"D2"}), _invoice),
        Case("invoice-with-dense-appendix", (appendix, issued, due), frozenset({"D2"}), _invoice),
        Case("invoice-with-two-appendices", (january, february, issued, due),
             frozenset({"D2"}), _invoice),
        Case("dossier-section", (readings, source), frozenset({"S2"}), _dossier),
    )


def estimate(messages):
    return sum(est_tokens(message["content"]) for message in messages)


def pack(case, count, limit):
    """Keep whole passages, re-counting the assembled prompt before accepting each."""
    full_count = count(case.messages(case.passages))
    if full_count <= limit or not case.passages:
        return Packed(case.passages, full_count)
    picked = ()
    used = count(case.messages(picked))
    if used > limit:
        return Packed(picked, used)
    for passage in case.passages:
        trial = (*picked, passage)
        cost = count(case.messages(trial))
        if cost <= limit:
            picked, used = trial, cost
    return Packed(picked, used)


def count_with_worker(connection, model, messages):
    # HTTPConnection goes straight to the loopback worker without proxies or redirects.
    request = json.dumps({"model": model, "input": messages}, ensure_ascii=False).encode("utf-8")
    connection.request("POST", "/v1/responses/input_tokens", request,
                       {"Content-Type": "application/json"})
    response = connection.getresponse()
    body = response.read()
    if response.status != 200:
        raise ValueError(f"Worker token counting returned HTTP {response.status}.")
    payload = json.loads(body)
    count = payload.get("input_tokens") if isinstance(payload, dict) else None
    if type(count) is not int or count < 1:
        raise ValueError("Worker token counting returned an invalid input_tokens value.")
    return count


def _report(case, packed, actual, limit, times, calls):
    refs = {item.ref for item in packed.passages}
    return {
        "estimated_input_tokens": estimate(case.messages(packed.passages)),
        "actual_input_tokens": actual,
        "headroom_tokens": limit - actual,
        "fits": actual <= limit,
        "retained": [item.ref for item in packed.passages],
        "missing_required": sorted(case.required - refs),
        "median_pack_ms": round(median(times), 3),
        "worker_calls_per_pack": calls,
    }


def compare(case, count, limit, repeats):
    arms = {"estimated": (estimate, []), "exact": (count, [])}
    results = {}
    calls = 0

    def measured_count(messages):
        nonlocal calls
        calls += 1
        return count(messages)

    # Alternate which arm goes first so worker warmth does not always favor one.
    for run in range(repeats):
        order = list(arms) if run % 2 == 0 else list(reversed(arms))
        for name in order:
            estimator, times = arms[name]
            started = perf_counter()
            results[name] = pack(case, measured_count if name == "exact" else estimator, limit)
            times.append((perf_counter() - started) * 1000)
    baseline = results["estimated"]
    exact = results["exact"]
    return {
        "case": case.name,
        "estimated": _report(case, baseline, count(case.messages(baseline.passages)),
                             limit, arms["estimated"][1], 0),
        "exact": _report(case, exact, exact.tokens, limit, arms["exact"][1], calls / repeats),
    }


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, required=True, help="Local worker or SSH forward port.")
    parser.add_argument("--model", required=True, help="Model ID of the running worker.")
    parser.add_argument("--window", type=int, required=True, help="Context window for this worker slot.")
    parser.add_argument("--answer-tokens", type=int, required=True, help="Tokens reserved for the answer.")
    parser.add_argument("--repeats", type=int, default=5, help="Timed packings per case and arm.")
    args = parser.parse_args(argv)
    if not 0 < args.port <= 65535:
        parser.error("--port must be a valid TCP port")
    if not 0 < args.answer_tokens < args.window:
        parser.error("--answer-tokens must be positive and smaller than --window")
    if args.repeats < 1:
        parser.error("--repeats must be positive")

    limit = args.window - args.answer_tokens
    try:
        with closing(HTTPConnection("127.0.0.1", args.port, timeout=5)) as connection:
            def count(messages):
                return count_with_worker(connection, args.model, messages)

            workloads = cases()
            count(workloads[0].messages(()))  # Warm the tokenizer before measuring.
            rows = [compare(case, count, limit, args.repeats) for case in workloads]
    except (OSError, HTTPException, ValueError) as error:
        parser.exit(1, f"Context panel: {error}\n")
    print(json.dumps({"model": args.model, "window": args.window,
                      "answer_tokens": args.answer_tokens, "input_limit": limit,
                      "repeats": args.repeats, "cases": rows}, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
