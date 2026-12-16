#!/usr/bin/env python3
"""Compare single-worker and split household tasks through local Powergate."""

from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from datetime import date
import http.client
import json
import math
import os
from pathlib import Path
import re
from statistics import median
import sys
import time
from typing import Callable
import urllib.error
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.calibration import DEFAULT_ALPHA, DEFAULT_MIN_SAMPLES, wilson_upper
from fluxibri.config import default_gate_url
from fluxibri.receipt_work import (CURRENCIES, FIELDS as RECEIPT_FIELDS, MAX_AMOUNT_CENTS,
                                   MAX_SOURCE_CHARS, Receipt, ReceiptError, compare,
                                   extraction_prompt)
from harness.scheduler import local_review_gate


@dataclass(frozen=True)
class Branch:
    source: str
    instruction: str
    expected: dict
    verify_receipt: bool = False


@dataclass(frozen=True)
class Case:
    branches: tuple[Branch, Branch]
    instruction: str
    expected: dict
    combine: Callable[[dict, dict], dict]


def combine_receipts(north, south):
    first = min((north, south), key=lambda row: row["due"])
    return {"total_eur": north["eur"] + south["eur"], "first_id": first["id"],
            "first_due": first["due"]}


def combine_inventory(batteries, chargers):
    kits = min(batteries["batteries"], chargers["chargers"])
    return {"kits": kits, "spare_batteries": batteries["batteries"] - kits}


def combine_hours(workshop, loans):
    return {"start": max(workshop["start"], loans["start"]),
            "end": min(workshop["end"], loans["end"])}


CASES = {
    "receipts": Case(
        (
            Branch("Nord: N-13 ist storniert (15 EUR, fällig 2027-01-03). "
                   "N-24 ist gültig (41 EUR, fällig 2027-01-18).",
                   "Lies die gültige Rechnung. Gib die Kennung (id), den Betrag in EUR (eur) "
                   "und das ISO-Fälligkeitsdatum (due) aus.",
                   {"id": "N-24", "eur": 41, "due": "2027-01-18"}),
            Branch("Süd: S-31 ist gültig (26 EUR, fällig 2027-01-12). "
                   "S-36 ist ein unverbindliches Angebot (37 EUR, Datum 2027-01-09).",
                   "Lies die gültige Rechnung. Gib die Kennung (id), den Betrag in EUR (eur) "
                   "und das ISO-Fälligkeitsdatum (due) aus.",
                   {"id": "S-31", "eur": 26, "due": "2027-01-12"}),
        ),
        "Betrachte nur die gültigen Rechnungen. Addiere ihre Beträge in EUR (total_eur). "
        "Gib auch Kennung (first_id) und ISO-Datum (first_due) der früher fälligen Rechnung aus.",
        {"total_eur": 67, "first_id": "S-31", "first_due": "2027-01-12"}, combine_receipts,
    ),
    "inventory": Case(
        (
            Branch("Regal A: 13 intakte, 4 beschädigte Akkus. "
                   "Regal B: 12 intakte, 1 beschädigter Akku.",
                   "Zähle nur intakte Akkus (batteries).",
                   {"batteries": 25}),
            Branch("Kiste X: 18 passende, 3 fremde Ladegeräte. "
                   "Kiste Y: 4 passende, 6 fremde Ladegeräte.",
                   "Zähle nur passende Ladegeräte (chargers).",
                   {"chargers": 22}),
        ),
        "Ein Set braucht genau einen intakten Akku und ein passendes Ladegerät. "
        "Gib die maximal mögliche Zahl vollständiger Sets (kits) und die danach übrigen "
        "intakten Akkus (spare_batteries) aus.",
        {"kits": 22, "spare_batteries": 3}, combine_inventory,
    ),
    "opening": Case(
        (
            Branch("Werkstatt: Mittwoch 09:00 bis 14:30 Uhr; Donnerstag 10:00 bis 16:00 Uhr.",
                   "Lies das Zeitfenster für Mittwoch. Gib Start (start) und Ende (end) im Format HH:MM aus.",
                   {"start": "09:00", "end": "14:30"}),
            Branch("Ausleihe: Mittwoch 11:15 bis 17:00 Uhr; Donnerstag 08:00 bis 12:00 Uhr.",
                   "Lies das Zeitfenster für Mittwoch. Gib Start (start) und Ende (end) im Format HH:MM aus.",
                   {"start": "11:15", "end": "17:00"}),
        ),
        "Gib am Mittwoch den Beginn (start) und das Ende (end) des gemeinsamen Zeitfensters "
        "beider Stellen im Format HH:MM aus.",
        {"start": "11:15", "end": "14:30"}, combine_hours,
    ),
}

INDEPENDENT = (
    Branch("Lieferbeleg: Regal 7, Bestellcode KIEFER-41, Palette 15.",
           "Lies den Bestellcode (code).", {"code": "KIEFER-41"}),
    Branch("Buchungsbeleg: Tisch 12, Reservierung BUCHE-83, zwei Personen.",
           "Lies die Reservierungskennung (code).", {"code": "BUCHE-83"}),
)
ARMS = ("single", "sequential", "parallel")
MAX_REPLY = 256 * 1024
MAX_HELD_OUT_BYTES = 2 * 1024 * 1024


def combine_held_out_receipts(first, second):
    return compare(Receipt(**first, evidence={}), Receipt(**second, evidence={}))


def read_held_out(path):
    """Load operator-labelled two-receipt cases, grouped by source family."""
    with path.open("rb") as handle:
        raw = handle.read(MAX_HELD_OUT_BYTES + 1)
    if len(raw) > MAX_HELD_OUT_BYTES:
        raise ValueError("Held-out panel is too large.")
    rows = json.loads(raw, object_pairs_hook=unique_object)
    if not isinstance(rows, list) or not rows:
        raise ValueError("Held-out panel must contain at least one receipt case.")
    panel = {}
    seen_sources = set()
    for row in rows:
        if (not isinstance(row, dict) or set(row) != {"id", "group", "sources", "expected"}
                or not all(isinstance(row[key], str) and re.fullmatch(r"[a-z0-9][a-z0-9_-]{0,63}", row[key])
                           for key in ("id", "group"))
                or row["id"] in panel):
            raise ValueError("Each held-out case needs a distinct id, a group, two sources and the reference result.")
        name, group, sources, expected = (row[key] for key in ("id", "group", "sources", "expected"))
        if not isinstance(sources, list) or len(sources) != 2:
            raise ValueError(f"{name}: expected exactly two sources.")
        branches = tuple(held_out_branch(source, name) for source in sources)
        first, second = (branch.expected for branch in branches)
        if (first["currency"] != second["currency"]
                or (first["issuer"].casefold(), first["receipt_id"].casefold()) ==
                   (second["issuer"].casefold(), second["receipt_id"].casefold())):
            raise ValueError(f"{name}: use two different receipts in the same currency.")
        if (not isinstance(expected, dict) or set(expected) != {"total_cents", "currency", "first_due", "first_receipts"}
                or type(expected["total_cents"]) is not int or expected["total_cents"] <= 0
                or expected["currency"] != first["currency"]
                or expected["first_due"] not in (first["due"], second["due"])
                or not isinstance(expected["first_receipts"], list) or not 1 <= len(expected["first_receipts"]) <= 2
                or not all(item in (first["receipt_id"], second["receipt_id"]) for item in expected["first_receipts"])):
            raise ValueError(f"{name}: invalid reference result.")
        signature = tuple(sorted(" ".join(branch.source.casefold().split()) for branch in branches))
        if signature[0] == signature[1] or signature in seen_sources:
            raise ValueError(f"{name}: duplicate source pair.")
        seen_sources.add(signature)
        panel[name] = (group, Case(
            branches,
            "Lies die gültige Rechnung pro Quelle. Addiere die Beträge als ganze Cent (total_cents) "
            "und gib den Währungscode (currency) an. Gib das früheste Fälligkeitsdatum "
            "(first_due) im ISO-Format an. Liste alle dort fälligen Rechnungsnummern "
            "(first_receipts) als Array in Quellen-Reihenfolge.",
            expected, combine_held_out_receipts,
        ))
    return panel


def held_out_branch(source, case_id):
    if not isinstance(source, dict) or set(source) != {"text", "expected"}:
        raise ValueError(f"{case_id}: each source needs text and independently labelled expected fields.")
    content, expected = source["text"], source["expected"]
    if not isinstance(content, str) or not content.strip() or len(content) > MAX_SOURCE_CHARS:
        raise ValueError(f"{case_id}: expected 1–{MAX_SOURCE_CHARS:,} source characters per receipt.")
    if (not isinstance(expected, dict) or set(expected) != set(RECEIPT_FIELDS)
            or any(not isinstance(expected[key], str) or not expected[key].strip()
                   or expected[key] != " ".join(expected[key].split()) or len(expected[key]) > 120
                   for key in ("issuer", "receipt_id", "currency", "due"))
            or len(expected["receipt_id"]) > 80 or expected["currency"] not in CURRENCIES
            or type(expected["amount_cents"]) is not int
            or not 0 < expected["amount_cents"] <= MAX_AMOUNT_CENTS):
        raise ValueError(f"{case_id}: invalid reference receipt.")
    try:
        due = date.fromisoformat(expected["due"])
    except ValueError as error:
        raise ValueError(f"{case_id}: expected an ISO due date.") from error
    if due.isoformat() != expected["due"]:
        raise ValueError(f"{case_id}: expected an ISO due date.")
    return Branch(content, "", {key: expected[key] for key in RECEIPT_FIELDS}, verify_receipt=True)


def json_task(source, instruction, expected):
    shape = ", ".join(expected)
    return (f"Daten:\n{source}\n\nAufgabe: {instruction}\n"
            f"Antworte mit genau einem JSON-Objekt mit den Schlüsseln {shape}.")


def unique_object(pairs):
    value = {}
    for key, field in pairs:
        if key in value:
            raise ValueError("Duplicate JSON field.")
        value[key] = field
    return value


def score_answer(answer, expected):
    if not isinstance(answer, str):
        return "missing answer", None
    answer = answer.strip()
    fenced = re.fullmatch(r"```(?:json)?\s*\n(.*?)\n```", answer, re.IGNORECASE | re.DOTALL)
    try:
        value = json.loads(fenced[1] if fenced else answer, object_pairs_hook=unique_object)
    except ValueError:
        return "invalid JSON answer", None
    if not isinstance(value, dict) or value.keys() != expected.keys():
        return "unexpected answer fields", None
    if any(type(value[key]) is not type(target) or value[key] != target
           for key, target in expected.items()):
        return "incorrect answer value", None
    return "", value


def score_receipt(answer, expected, source):
    try:
        receipt = Receipt.parse(answer, {"text": source})
    except ReceiptError:
        return "invalid evidence for receipt", None
    actual = {key: getattr(receipt, key) for key in RECEIPT_FIELDS}
    if actual != expected:
        return "incorrect receipt fields", None
    return "", actual


def read_json(response):
    raw = response.read(MAX_REPLY + 1)
    if len(raw) > MAX_REPLY:
        raise ValueError("Gate response is too large.")
    value = json.loads(raw)
    if not isinstance(value, dict):
        raise ValueError("Expected a JSON object from Powergate.")
    return value


@dataclass(frozen=True)
class MeterSample:
    boundary: str
    meter_id: str
    sampled_at: float
    joules: float


class SupplyMeter:
    """Read an operator's cumulative AC/DC supply counter on the local clock."""

    def __init__(self, path, max_age):
        self.path = path
        self.max_age = max_age
        self.previous = None

    def sample(self):
        with self.path.open("rb") as handle:
            sample = read_json(handle)
        boundary, meter_id = sample.get("boundary"), sample.get("meter_id")
        sampled_at, joules = sample.get("sampled_at_unix_s"), sample.get("joules_total")
        if (not all(isinstance(value, str) and 0 < len(value.strip()) <= 160
                    for value in (boundary, meter_id))
                or not all(type(value) in (float, int) and 0 <= value <= 2**53
                           for value in (sampled_at, joules))
                or not 0 <= time.time() - sampled_at <= self.max_age):
            raise ValueError("Supply meter sample is invalid or stale.")
        current = MeterSample(boundary, meter_id, sampled_at, joules)
        if self.previous is not None and current != self.previous:
            measured_window(self.previous, current)
        self.previous = current
        return current

    def after(self, completed_at):
        deadline = time.monotonic() + self.max_age
        while True:
            sample = self.sample()
            if sample.sampled_at >= completed_at:
                return sample
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise ValueError("Supply meter did not update after task completion.")
            time.sleep(min(0.05, remaining))


def measured_window(before, after):
    if (before.boundary != after.boundary or before.meter_id != after.meter_id
            or after.sampled_at <= before.sampled_at or after.joules < before.joules):
        raise ValueError("Supply meter boundary or counter changed during the task.")
    return {"boundary": before.boundary, "meter_id": before.meter_id,
            "started_at_unix_s": before.sampled_at, "ended_at_unix_s": after.sampled_at,
            "joules": after.joules - before.joules}


class PanelGate:
    def __init__(self, base, timeout, tokens, job_class):
        self.client = local_review_gate(base, timeout)
        self.timeout = timeout
        self.tokens = tokens
        self.job_class = job_class

    def inventory(self, baseline, workers, allow_unmetered):
        def get(path):
            with self.client.open(self.client.base + path, timeout=self.timeout) as response:
                return read_json(response)

        mode = get("/healthz").get("mode")
        if mode not in ("on", "off"):
            raise ValueError("Cannot determine Powergate mode.")
        if mode == "off" and not allow_unmetered:
            raise ValueError("Powergate is in development bypass. Use --allow-unmetered to label that test.")
        channels = {row["name"]: row for row in get("/channels")["channels"]}
        for route in (baseline, *workers):
            channel, _, model = route.partition(":")
            row = channels.get(channel)
            if not row or row.get("capability") != "text":
                raise ValueError(f"{channel} is not a configured text channel.")
            if model not in row.get("models", ()) and route not in row.get("models", ()):
                raise ValueError(f"{route} is not a configured model route.")
        groups = [channels[route.partition(":")[0]].get("host_group") for route in workers]
        if not all(groups) or groups[0] == groups[1]:
            raise ValueError("The branch workers need two distinct configured physical host groups.")
        return mode

    def call(self, model, stage, prompt, expected, origin, show_answers, *, receipt_source=None):
        started = time.monotonic()
        row = {"stage": stage, "requested_model": model,
               "started_after_s": round(started - origin, 6), "success": False}
        body = {"model": model, "messages": [{"role": "user", "content": prompt}],
                "temperature": 0, "max_tokens": self.tokens, "stream": False}
        request = urllib.request.Request(
            self.client.base + "/v1/chat/completions",
            data=json.dumps(body).encode("utf-8"),
            headers={"Content-Type": "application/json", "X-Job-Class": self.job_class},
        )
        answer = value = None
        try:
            with self.client.open(request, timeout=self.timeout) as response:
                row.update(http_status=response.status,
                           channel=response.headers.get("X-Fluxibri-Channel"),
                           request_id=response.headers.get("X-Fluxibri-Request"))
                report = read_json(response)
                served = response.headers.get("X-Power-Model") or report.get("model")
            channel, _, pack = model.partition(":")
            row["served_model"] = served
            if row["channel"] != channel or served not in (pack, model):
                row["failure"] = "different route served"
            else:
                choice = report["choices"][0]
                message = choice["message"]
                answer = message.get("content")
                row["finish_reason"] = choice.get("finish_reason")
                usage = report.get("usage")
                if isinstance(usage, dict):
                    for field in ("prompt_tokens", "completion_tokens"):
                        if type(usage.get(field)) is int:
                            row[field] = usage[field]
                if row["finish_reason"] != "stop" or message.get("tool_calls"):
                    row["failure"] = "incomplete text response"
                else:
                    row["failure"], value = (score_answer(answer, expected) if receipt_source is None
                                             else score_receipt(answer, expected, receipt_source))
                    row["success"] = value is not None
        except urllib.error.HTTPError as error:
            with error:
                row.update(http_status=error.code, failure="request refused or failed",
                           admission=error.headers.get("X-Fluxibri-Error-Type"),
                           retry_after=error.headers.get("Retry-After"))
                if not row["admission"]:
                    try:
                        reason = read_json(error).get("error") or {}
                        if isinstance(reason, dict):
                            row["admission"] = reason.get("type")
                    except (ValueError, OSError, http.client.HTTPException):
                        pass
                undispatched = (error.headers.get("X-Fluxibri-Error-Type")
                                or row["admission"] in ("power", "power_budget"))
                if error.code >= 500 and (error.headers.get("X-Fluxibri-Channel") or not undispatched):
                    row["worker_completion_unknown"] = True
        except (OSError, http.client.HTTPException) as error:
            row.update(failure=type(error).__name__, worker_completion_unknown=True)
        except (ValueError, TypeError, KeyError, IndexError, AttributeError) as error:
            row["failure"] = type(error).__name__
        row["seconds"] = round(time.monotonic() - started, 6)
        if show_answers:
            row.update(expected=expected, answer=answer[:1000] if isinstance(answer, str) else answer)
        return row, value


def run_arm(name, arm, baseline, workers, gate, show_answers=False, *, case=None, deadline=None):
    start = time.monotonic()
    if case is None:
        case = CASES.get(name)

    def call(route, stage, source, instruction, expected):
        return gate.call(route, stage, json_task(source, instruction, expected), expected, start, show_answers)

    if arm == "single":
        source = "\n".join(branch.source for branch in case.branches)
        stages = [call(baseline, "whole", source, case.instruction, case.expected)[0]]
    else:
        branches = case.branches if case else INDEPENDENT
        branch_models = (baseline, baseline) if arm == "same-model" else workers

        def run_branch(index):
            branch = branches[index]
            route, stage = branch_models[index], f"branch-{index + 1}"
            if branch.verify_receipt:
                return gate.call(route, stage, extraction_prompt({"text": branch.source}),
                                 branch.expected, start, show_answers, receipt_source=branch.source)
            return call(route, stage, branch.source, branch.instruction, branch.expected)

        if arm in ("parallel", "code-join"):
            with ThreadPoolExecutor(max_workers=2) as pool:
                parts = list(pool.map(run_branch, range(2)))
        else:
            parts = [run_branch(index) for index in range(2)]
        stages = [row for row, _ in parts]
        if case and all(row["success"] for row in stages) and arm == "code-join":
            started = time.monotonic()
            combined = None
            try:
                combined = case.combine(*(part for _, part in parts))
                failure, value = score_answer(json.dumps(combined), case.expected)
            except ReceiptError:
                failure, value = "receipt join refused", None
            stages.append({"stage": "join", "local": True, "success": value is not None,
                           "failure": failure, "started_after_s": round(started - start, 6),
                           "seconds": round(time.monotonic() - started, 6)})
            if show_answers:
                stages[-1].update(expected=case.expected, answer=combined)
        elif case and all(row["success"] for row in stages):
            # Use only validated outputs here. The expected final answer is
            # passed to the grader, never inserted into the join prompt.
            source = "\n".join(f"Quelle {index}: {json.dumps(value, ensure_ascii=False)}"
                               for index, (_, value) in enumerate(parts, 1))
            stages.append(call(baseline, "join", source, case.instruction, case.expected)[0])
    elapsed = time.monotonic() - start
    success = all(row["success"] for row in stages)
    return {"case": name, "arm": arm, "success": success, "seconds": round(elapsed, 6),
            "correct_by_deadline": success and elapsed <= deadline if deadline is not None else None,
            "requests": sum(not row.get("local", False) for row in stages), "stages": stages}


def measure_arm(meter, settle_s, run):
    if meter is None:
        return run()
    before = None
    try:
        before = meter.sample()
    except (OSError, ValueError):
        pass
    outcome = run()
    completed_at = time.time() + settle_s
    if settle_s:
        time.sleep(settle_s)
    try:
        after = meter.after(completed_at)
        if before is None:
            raise ValueError("Supply meter reading before submission is missing.")
        outcome["supply_energy"] = measured_window(before, after)
        if any(stage.get("worker_completion_unknown") for stage in outcome["stages"]):
            outcome["energy_error"] = "Worker completion is unknown."
    except (OSError, ValueError) as error:
        outcome["energy_error"] = str(error)
    return outcome


def on_time(row):
    result = row.get("correct_by_deadline")
    return row["success"] if result is None else result


def energy_summary(rows, successes):
    if any(row.get("energy_error") or not row.get("supply_energy") for row in rows):
        return {"boundary": None, "meter_id": None, "total_joules": None, "joules_per_success": None}
    windows = sorted((row["supply_energy"] for row in rows), key=lambda window: window["started_at_unix_s"])
    boundaries = {(window["boundary"], window["meter_id"]) for window in windows}
    if len(boundaries) != 1 or any(first["ended_at_unix_s"] > second["started_at_unix_s"]
                                   for first, second in zip(windows, windows[1:])):
        return {"boundary": None, "meter_id": None, "total_joules": None, "joules_per_success": None}
    boundary, meter_id = next(iter(boundaries))
    total = sum(window["joules"] for window in windows)
    return {"boundary": boundary, "meter_id": meter_id, "total_joules": round(total, 6),
            "joules_per_success": round(total / successes, 6) if successes else None}


def end_to_end(rows):
    elapsed = [row["seconds"] for row in rows]
    successes = sum(on_time(row) for row in rows)
    return {
        "correct_by_deadline": successes if rows[0].get("correct_by_deadline") is not None else None,
        "total_seconds": round(sum(elapsed), 6),
        "median_seconds_all_attempts": round(median(elapsed), 6),
        "seconds_per_success": round(sum(elapsed) / successes, 6) if successes else None,
        "supply_energy": energy_summary(rows, successes),
    }


def summarize(trials):
    arms = {}
    outcomes = {}
    deltas = {}
    for rows in trials:
        for arm, row in rows.items():
            totals = arms.setdefault(arm, {"trials": 0, "passed": 0, "requests": 0})
            totals["trials"] += 1
            totals["passed"] += int(row["success"])
            totals["requests"] += row["requests"]
            outcomes.setdefault(arm, []).append(row)
        for reference in ("parallel", "single"):
            if reference not in rows:
                continue
            for arm, row in rows.items():
                if arm == reference or (reference == "single" and arm == "parallel"):
                    continue
                differences = deltas.setdefault(arm + "_to_" + reference, [])
                if on_time(row) and on_time(rows[reference]):
                    differences.append(row["seconds"] - rows[reference]["seconds"])
    return {"arms": arms,
            "end_to_end": {arm: end_to_end(rows) for arm, rows in outcomes.items()},
            "matched": {key: {"pairs": len(values),
                              "median_seconds_saved": round(median(values), 6) if values else None}
                        for key, values in deltas.items()}}


def qualification(results, groups, deadline, mode):
    outcomes = {}
    group_outcomes = {}
    for name, trials in results.items():
        if name not in groups:
            continue
        group = groups[name]
        for rows in trials:
            for arm, row in rows.items():
                outcomes.setdefault(arm, []).append(row)
                arm_groups = group_outcomes.setdefault(arm, {})
                arm_groups[group] = arm_groups.get(group, True) and on_time(row)
    report = {}
    for arm, grouped in group_outcomes.items():
        bad = sum(not passed for passed in grouped.values())
        upper = wilson_upper(bad, len(grouped))
        total = end_to_end(outcomes[arm])
        report[arm] = {"groups": len(grouped), "failed_groups": bad,
                       "failure_rate_upper": upper,
                       "quality_threshold_met": (mode == "on" and deadline is not None
                                                 and len(grouped) >= DEFAULT_MIN_SAMPLES
                                                 and upper <= DEFAULT_ALPHA),
                       **total}
    return {"scope": "operator-declared held-out groups, evaluated offline",
            "deadline_s": deadline, "minimum_groups": DEFAULT_MIN_SAMPLES,
            "maximum_failure_rate_upper": DEFAULT_ALPHA, "arms": report}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default=os.environ.get("FLUXIBRI_URL") or default_gate_url())
    parser.add_argument("--baseline", required=True, help="channel:model for the single and join requests")
    parser.add_argument("--worker", action="append", required=True, help="channel:model for each of two branches")
    parser.add_argument("--case", action="append", choices=(*CASES, "independent"))
    parser.add_argument("--held-out", type=Path, help="operator-labelled receipt cases kept out of development")
    parser.add_argument("--repeat", type=int, default=1, help="matched trials per case")
    parser.add_argument("--timeout", type=float, default=45.0, help="socket timeout in seconds per request")
    parser.add_argument("--deadline", type=float, help="whole-task success deadline in seconds")
    parser.add_argument("--supply-meter", type=Path, help="file with a cumulative supply meter reading")
    parser.add_argument("--meter-max-age", type=float, default=2.0,
                        help="maximum meter sample age and post-task wait in seconds")
    parser.add_argument("--meter-settle", type=float, default=0.0,
                        help="seconds of post-task supply use to include in each meter window")
    parser.add_argument("--max-tokens", type=int, help="response cap (by default 512 held-out, 128 development)")
    parser.add_argument("--job-class", choices=("background", "interactive"), default="background")
    parser.add_argument("--allow-unmetered", action="store_true", help="permit and label development bypass")
    parser.add_argument("--same-model-control", action="store_true",
                        help="also run each split step serially on the baseline model")
    parser.add_argument("--code-join", action="store_true",
                        help="also merge validated parallel results using local code for each fixture")
    parser.add_argument("--show-answers", action="store_true", help="include excerpts for local diagnosis")
    args = parser.parse_args(argv)
    if args.max_tokens is None:
        args.max_tokens = 512 if args.held_out else 128
    if len(args.worker) != 2 or any(not all(route.partition(":")[::2])
                                   for route in (args.baseline, *args.worker)):
        parser.error("Supply a baseline and exactly two branch workers as channel:model.")
    if (not 1 <= args.repeat <= 10 or not 1 <= args.max_tokens <= 4096
            or not math.isfinite(args.timeout) or args.timeout <= 0):
        parser.error("Choose 1–10 repeats, 1–4096 tokens and a finite positive timeout.")
    if args.deadline is not None and (not math.isfinite(args.deadline) or args.deadline <= 0):
        parser.error("--deadline must be finite and positive.")
    if args.held_out and (args.case or args.deadline is None):
        parser.error("--held-out requires --deadline and runs separately from --case.")
    if (not math.isfinite(args.meter_max_age) or args.meter_max_age <= 0
            or not math.isfinite(args.meter_settle) or args.meter_settle < 0
            or (args.meter_settle and not args.supply_meter)):
        parser.error("Choose a positive finite meter sample age and use --supply-meter with --meter-settle.")
    try:
        panel = read_held_out(args.held_out) if args.held_out else {}
        meter = SupplyMeter(args.supply_meter, args.meter_max_age) if args.supply_meter else None
        gate = PanelGate(args.url, args.timeout, args.max_tokens, args.job_class)
        mode = gate.inventory(args.baseline, args.worker, args.allow_unmetered)
    except (OSError, ValueError, KeyError, TypeError) as error:
        parser.exit(2, f"{error}\n")
    print(json.dumps({"configuration": {"gate_mode": mode, "job_class": args.job_class,
          "baseline": args.baseline, "workers": args.worker, "max_tokens": args.max_tokens,
          "deadline_s": args.deadline, "socket_timeout_s": args.timeout,
          "post_task_meter_seconds": args.meter_settle if meter else None,
          "energy_measurement": "cumulative supply counter" if meter else None,
          "scope": "operator-declared held-out receipts" if panel else "synthetic development fixtures"}}), flush=True)
    results = {}
    passed = True
    trial_index = 0
    for name in dict.fromkeys(panel or args.case or (*CASES, "independent")):
        results[name] = []
        case = panel[name][1] if panel else CASES.get(name)
        arms = ARMS if case else ARMS[1:]
        if args.same_model_control and case:
            arms = (*arms, "same-model")
        if case and (args.code_join or panel):
            arms = (*arms, "code-join")
        for trial in range(1, args.repeat + 1):
            # Rotate and flip execution order across successive trials so the
            # same arm does not always pay the first-use/model-loading cost.
            rotated = arms[trial_index % len(arms):] + arms[:trial_index % len(arms)]
            order = rotated if (trial_index // len(arms)) % 2 == 0 else rotated[::-1]
            rows = {}
            for arm in order:
                row = measure_arm(meter, args.meter_settle, lambda: run_arm(
                    name, arm, args.baseline, args.worker, gate, args.show_answers,
                    case=case, deadline=args.deadline,
                ))
                print(json.dumps({**row, "trial": trial}, ensure_ascii=False), flush=True)
                rows[arm] = row
                passed = passed and on_time(row) and not row.get("energy_error")
            results[name].append(rows)
            trial_index += 1
    summary = {"summary": {name: summarize(trials) for name, trials in results.items()}}
    if panel:
        groups = {name: group for name, (group, _) in panel.items()}
        summary["qualification"] = qualification(results, groups, args.deadline, mode)
    print(json.dumps(summary))
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
