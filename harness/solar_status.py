"""Read-only, deterministic solar-status job and optional memory review.

Run ``python3 -m harness.solar_status``. ``--review`` records a bounded local
observation and sends its candidate to the existing interactive memory review.
No model, generated code, or gate policy change is involved.
"""
from __future__ import annotations

import argparse
import datetime
import hashlib
import json
import math
from pathlib import Path
import re
import sys
import time

from fluxibri.config import default_gate_url
from fluxibri.power import PowerClient, capability_verdicts, power_source
from fluxibri.ui_strings import t
from harness.memory import Memory, default_dir
from harness.memory_compiler import validate_review

MODEL_PATH = Path(__file__).resolve().parents[1] / ".agents/skills/solar-status/map.json"


def load_model():
    model = json.loads(MODEL_PATH.read_text(encoding="utf-8"))
    if (not isinstance(model, dict) or model.get("schema") != 1
            or model.get("job") != "solar-status" or type(model.get("version")) is not int
            or model.get("expected_plant_source") != "exporter"
            or model.get("states") != ["simulated", "exporter", "development", "unknown"]):
        raise ValueError(t("solar_status.invalid_model"))
    return model


def summarize(power, model):
    """Project only validated gate values; never infer a capability grant."""
    if not isinstance(power, dict) or power.get("reachable") is not True or power.get("error"):
        return {"state": "unknown", "error": t("solar_status.unavailable")}
    source = power_source(power)
    age = power.get("age_s")
    decision = power.get("decision")
    if (power.get("mode") not in ("on", "off") or source not in model["states"]
            or source == "unknown" or type(age) not in (int, float) or not math.isfinite(age)
            or age < 0 or not isinstance(decision, dict)
            or type(decision.get("allowed")) is not bool):
        return {"state": "unknown", "error": t("solar_status.incomplete")}
    verdicts = capability_verdicts(power)
    result = {"state": source, "age_s": age}
    for name, verdict in verdicts.items():
        result[name + "_allowed"] = verdict
    return result


def candidate(status, observed_at, model):
    """A dated observation, not an instruction or an automatically applied patch."""
    state = status.get("state")
    if state not in ("simulated", "development") or model["expected_plant_source"] != "exporter":
        return None
    when = datetime.datetime.fromtimestamp(observed_at, datetime.timezone.utc).isoformat()
    quote = ("At %s Powergate reported a simulated energy source." % when if state == "simulated"
             else "At %s Powergate reported development mode with energy admission bypassed." % when)
    ref = "solar-status:" + hashlib.sha256(quote.encode()).hexdigest()[:16]
    proposal = {"text": quote, "evidence": {"kind": "episode", "ref": ref, "quote": quote},
                "change": "new", "replaces": None}
    validate_review([proposal])
    return {"kind": "map_observation", "status": "pending", "job": "solar-status",
            "map_version": model["version"], "observed_at": observed_at,
            "change": {"operation": "record_observation", "field": "source",
                       "expected_for_plant": model["expected_plant_source"],
                       "observed": status["state"]},
            "proposal": proposal}


def record(memory, status, observed_at, model):
    patch = candidate(status, observed_at, model)
    if patch is None:
        return None
    memory.append({"ts": observed_at, "kind": "solar_status", "prompt": patch["proposal"]["evidence"]["quote"],
                   "job_model_patch": patch})
    return patch


def saved_candidate(memory, ref):
    if not re.fullmatch(r"solar-status:[0-9a-f]{16}", ref):
        raise ValueError(t("solar_status.invalid_reference"))
    found = []
    for row in memory.journal_store.evidence_rows():
        patch = row.get("job_model_patch") if isinstance(row, dict) and row.get("kind") == "solar_status" else None
        if not isinstance(patch, dict) or patch.get("job") != "solar-status" or patch.get("status") != "pending":
            continue
        proposal = patch.get("proposal")
        if not isinstance(proposal, dict) or not isinstance(proposal.get("evidence"), dict):
            continue
        evidence = proposal["evidence"]
        quote = evidence.get("quote")
        digest_ref = "solar-status:" + hashlib.sha256(quote.encode()).hexdigest()[:16] if isinstance(quote, str) else ""
        if evidence.get("ref") == ref == digest_ref and quote == row.get("prompt"):
            validate_review([proposal])
            found.append(proposal)
    if not found or any(item != found[0] for item in found):
        raise ValueError(t("solar_status.missing_reference"))
    return found[0]


def evaluate(model):
    """Compare independent vision verdict reporting on synthetic fixtures."""
    from fluxibri.tools import format_power_status

    fixtures = [
        {"reachable": True, "mode": "on", "source": "simulated", "age_s": 0,
         "signals": {}, "decision": {"allowed": True}, "vision": {"allowed": False}},
        {"reachable": True, "mode": "on", "source": "exporter", "age_s": 2,
         "signals": {}, "decision": {"allowed": False}, "vision": {"allowed": True}},
    ]
    start = time.perf_counter()
    tool_results = [format_power_status(row) for row in fixtures]
    tool_seconds = time.perf_counter() - start
    start = time.perf_counter()
    results = [summarize(row, model) for row in fixtures]
    job_seconds = time.perf_counter() - start
    return {"scope": "synthetic fixtures; independent vision verdict only",
            "cases": len(fixtures),
            "tool": {"correct": sum("vision: erlaubt=%s" % row["vision"]["allowed"] in text
                                    for text, row in zip(tool_results, fixtures)),
                     "seconds": tool_seconds, "model_calls": 0, "watt_hours": None},
            "job": {"correct": sum(result.get("vision_allowed") is row["vision"]["allowed"]
                                   for result, row in zip(results, fixtures)),
                    "seconds": job_seconds, "model_calls": 0, "watt_hours": None}}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--gate", default=default_gate_url())
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--review", action="store_true", help=t("solar_status.review"))
    modes.add_argument("--review-ref", help=t("solar_status.review_ref"))
    modes.add_argument("--evaluate", action="store_true", help=t("solar_status.evaluate"))
    parser.add_argument("--memory-dir", default=default_dir())
    args = parser.parse_args(argv)
    if args.review_ref:
        from harness.memory_cli import _approve
        memory = Memory(args.memory_dir)
        try:
            proposal = saved_candidate(memory, args.review_ref)
        except ValueError as error:
            parser.exit(1, str(error) + "\n")
        except OSError:
            parser.exit(1, t("solar_status.storage_error") + "\n")
        return _approve(memory, [proposal])
    started = time.monotonic()
    try:
        model = load_model()
    except (OSError, ValueError, TypeError):
        print(json.dumps({"job": "solar-status", "status": {"state": "unknown", "error": t("solar_status.invalid_model")}}))
        return 1
    if args.evaluate:
        print(json.dumps(evaluate(model)))
        return 0
    status = summarize(PowerClient(args.gate).status(), model)
    observed_at = time.time()
    patch = candidate(status, observed_at, model)
    print(json.dumps({"job": "solar-status", "status": status, "candidate": patch,
                      "measurement": {"seconds": round(time.monotonic() - started, 6),
                                      "model_calls": 0, "watt_hours": None}}, ensure_ascii=False))
    if status["state"] == "unknown":
        return 1
    if args.review and patch is not None:
        from harness.memory_cli import _approve
        memory = Memory(args.memory_dir)
        try:
            patch = record(memory, status, observed_at, model)
        except OSError:
            print(t("solar_status.storage_error"), file=sys.stderr)
            return 1
        return _approve(memory, [patch["proposal"]])
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
