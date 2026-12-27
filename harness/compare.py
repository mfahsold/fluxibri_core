#!/usr/bin/env python3
"""Ask several models the same question at once and compare the answers.

    python3 harness/compare.py "Was ist die Hauptstadt von Deutschland?"
    python3 harness/compare.py --models qwen3.5-4b,qwen4-35b-a3b "..."
    python3 harness/compare.py --json "..." > report.json

Every request rides the Powergate, so each model keeps its energy verdict
and its ledger entry — a comparison must not be a back door around the
gate. Workers are only reachable behind the gate, so the tool talks to the
gate and lets it route by model name.

The candidates are the text workers the gate knows, so the list lives in
one place. Display text is English; the models answer in the household
language.
"""

from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import sys
import time
import urllib.error
import urllib.request
from dataclasses import dataclass
from pathlib import Path
from typing import List, Optional

_REPO = Path(__file__).resolve().parents[1]
if str(_REPO) not in sys.path:
    sys.path.insert(0, str(_REPO))

from fluxibri.config import default_gate_url
from fluxibri.gate_http import (
    extract_choice_text,
    fetch_channels,
    local_opener,
    normalize_gate_url,
    suppress_thinking,
)
from fluxibri.prompts import ask_system_prompt

DEFAULT_TIMEOUT = 120.0


@dataclass
class Answer:
    """One model's answer plus what it cost in time and tokens."""

    model: str
    ok: bool
    seconds: float = 0.0
    text: str = ""
    completion_tokens: int = 0
    prompt_tokens: int = 0
    error: str = ""
    served_by: str = ""

    def as_dict(self) -> dict:
        return {
            "model": self.model,
            "ok": self.ok,
            "seconds": round(self.seconds, 3),
            "text": self.text,
            "completion_tokens": self.completion_tokens,
            "prompt_tokens": self.prompt_tokens,
            "error": self.error,
            "served_by": self.served_by,
        }


def fleet_models(base: str, timeout: float = 10.0) -> List[str]:
    """The text models the gate knows.

    The gate owns the channel table, so the candidates come from there and
    not from a second list in this tool. On-demand workers stay out: they
    only answer when they are asked to start.
    """
    try:
        body = fetch_channels(base, timeout=timeout)
    except (urllib.error.URLError, OSError, TimeoutError, ValueError):
        return []
    models = []
    for channel in body.get("channels") or []:
        if channel.get("capability") != "text" or channel.get("on_demand"):
            continue
        for model in channel.get("models") or []:
            if model not in models:
                models.append(model)
    return models


def ask_model(base: str, model: str, question: str,
              timeout: float = DEFAULT_TIMEOUT) -> Answer:
    """Ask one model through the gate. A refusal is a result, not a crash."""
    payload = suppress_thinking({
        "model": model,
        "messages": [
            {"role": "system", "content": ask_system_prompt()},
            {"role": "user", "content": question},
        ],
    })
    request = urllib.request.Request(
        normalize_gate_url(base) + "/v1/chat/completions",
        data=json.dumps(payload).encode("utf-8"),
        headers={"Content-Type": "application/json"})
    started = time.time()
    try:
        with local_opener().open(request, timeout=timeout) as response:
            body = json.loads(response.read().decode("utf-8"))
    except urllib.error.HTTPError as error:
        detail = ""
        try:
            detail = json.dumps(json.loads(error.read().decode("utf-8")))[:200]
        except Exception:
            detail = "HTTP %s" % error.code
        return Answer(model=model, ok=False, seconds=time.time() - started,
                      error=detail)
    except (urllib.error.URLError, OSError, TimeoutError) as error:
        return Answer(model=model, ok=False, seconds=time.time() - started,
                      error=str(error))
    elapsed = time.time() - started
    if not isinstance(body, dict) or not isinstance(body.get("choices"), list) or not body["choices"]:
        return Answer(model=model, ok=False, seconds=elapsed,
                      error="malformed reply from the gate")
    text = extract_choice_text(body)
    usage = body.get("usage") or {}
    return Answer(
        model=model,
        ok=True,
        seconds=elapsed,
        text=text,
        completion_tokens=int(usage.get("completion_tokens") or 0),
        prompt_tokens=int(usage.get("prompt_tokens") or 0),
        served_by=body.get("model") or "")


def ask_all(base: str, models: List[str], question: str,
            timeout: float = DEFAULT_TIMEOUT,
            workers: Optional[int] = None) -> List[Answer]:
    """Ask every model, in parallel where the gate has room for it.

    The gate owns admission: if a channel is busy it says so, and that
    answer is reported as a result. The tool never retries on its own,
    because a retry would hide a real capacity verdict.
    """
    if not models:
        return []
    count = workers if workers and workers > 0 else len(models)
    with ThreadPoolExecutor(max_workers=count) as pool:
        futures = [pool.submit(ask_model, base, model, question, timeout)
                   for model in models]
        return [future.result() for future in futures]


def agreement(answers: List[Answer]) -> float:
    """How much the successful answers agree, as a share of common words.

    A cheap, honest measure: the fraction of words that appear in every
    successful answer. It is not a quality score, and the report says so.
    """
    word_sets = []
    for answer in answers:
        if not answer.ok or not answer.text.strip():
            continue
        words = {word.strip(".,!?;:\"'()").casefold()
                 for word in answer.text.split()}
        words = {word for word in words if len(word) > 2}
        if words:
            word_sets.append(words)
    if len(word_sets) < 2:
        return 0.0
    common = set.intersection(*word_sets)
    union = set.union(*word_sets)
    if not union:
        return 0.0
    return len(common) / len(union)


def summarize(answers: List[Answer]) -> dict:
    """Build the machine-readable report for a comparison run."""
    good = [answer for answer in answers if answer.ok]
    report = {
        "models": [answer.as_dict() for answer in answers],
        "asked": len(answers),
        "answered": len(good),
        "failed": len(answers) - len(good),
        "agreement": round(agreement(answers), 3),
        "fastest": min(good, key=lambda a: a.seconds).model if good else "",
        "slowest": max(good, key=lambda a: a.seconds).model if good else "",
        "total_completion_tokens": sum(a.completion_tokens for a in good),
    }
    return report


def render(report: dict) -> str:
    """The human-readable report. Display text is English."""
    lines = ["%d of %d models answered." % (report["answered"], report["asked"])]
    for entry in report["models"]:
        if entry["ok"]:
            text = entry["text"].strip().replace("\n", " ")
            if len(text) > 160:
                text = text[:157] + "..."
            lines.append("")
            lines.append("  %s  (%.2fs, %d tokens)"
                         % (entry["model"], entry["seconds"],
                            entry["completion_tokens"]))
            lines.append("    %s" % text)
        else:
            lines.append("")
            lines.append("  %s  failed: %s" % (entry["model"], entry["error"]))
    lines.append("")
    lines.append("  shared vocabulary: %.0f%%" % (report["agreement"] * 100))
    if report["fastest"]:
        lines.append("  fastest: %s   slowest: %s"
                     % (report["fastest"], report["slowest"]))
    return "\n".join(lines)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(
        description="Ask several models the same question and compare answers.")
    parser.add_argument("question", help="the question every model gets")
    parser.add_argument("--models", default="",
                        help="comma-separated model names (default: the gate's text workers)")
    parser.add_argument("--gate", default=default_gate_url(),
                        help="Powergate base URL")
    parser.add_argument("--timeout", type=float, default=DEFAULT_TIMEOUT,
                        help="per-model timeout in seconds")
    parser.add_argument("--workers", type=int, default=0,
                        help="parallel requests (default: one per model)")
    parser.add_argument("--json", action="store_true",
                        help="print the report as JSON")
    arguments = parser.parse_args(argv)

    models = [item.strip() for item in arguments.models.split(",") if item.strip()]
    if not models:
        models = fleet_models(arguments.gate)
    if not models:
        print("no models to ask: the gate lists no text workers", file=sys.stderr)
        return 2

    answers = ask_all(arguments.gate, models, arguments.question,
                      arguments.timeout, arguments.workers)
    report = summarize(answers)
    if arguments.json:
        print(json.dumps(report, indent=2, ensure_ascii=False))
    else:
        print(render(report))
    # A model that could not answer is a finding, not a crash of the tool.
    return 0 if report["answered"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
