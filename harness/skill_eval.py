"""Offline skill tasks, reference/NOP gate, and optional gated model trials.

Only the three shipped fixture bundles are read. Model tools are dispatched
to a private scratch notebook and static page fixtures, never to the network
or a shell. The optional model runner uses the existing Pi/Powergate bridge.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import re
import shutil
import statistics
import sys
import tempfile
import threading
import time
from pathlib import Path
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.answer_sources import find_unbacked_work_claims, find_unverified_urls
from fluxibri.config import default_gate_url
from fluxibri.gate_http import fetch_channels
from fluxibri.i18n import is_tool_error
from fluxibri.power import PowerClient, power_source
from fluxibri.skills import parse
from fluxibri.tools import FluxibriToolbox, safe_note_name
from fluxibri.ui_strings import model_text

ROOT = Path(__file__).resolve().parents[1]
SKILLS = ("household-research", "dossier-note", "llm-wiki")
ALLOWED = frozenset(("web_search", "web_fetch", "note_list", "note_read", "note_write"))
MAX_CALLS = 16


def load_cases():
    cases = []
    ids = set()
    for skill in SKILLS:
        path = ROOT / ".agents" / "skills" / skill / "tests" / "cases.json"
        rows = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(rows, list) or not rows:
            raise ValueError("Invalid fixture bundle: " + skill)
        for row in rows:
            if (not isinstance(row, dict) or not isinstance(row.get("id"), str)
                    or not re.fullmatch(r"[a-z0-9-]+", row["id"]) or row["id"] in ids
                    or not isinstance(row.get("task"), str)
                    or not isinstance(row.get("pages"), dict) or not isinstance(row.get("notes"), dict)
                    or not isinstance(row.get("checks"), dict) or not isinstance(row.get("reference"), dict)):
                raise ValueError("Invalid skill fixture")
            ids.add(row["id"])
            cases.append(dict(row, skill=skill))
    return cases


def _note_name(value):
    if not isinstance(value, str):
        return ""
    name = value.removesuffix(".md")
    return name if re.fullmatch(r"[a-z0-9-]{1,40}", name) else ""


def valid_contract(case):
    """Reject malformed or vacuous fixtures before any model can run."""
    if not isinstance(case, dict) or case.get("skill") not in SKILLS:
        return False
    checks, reference = case.get("checks"), case.get("reference")
    pages, notes = case.get("pages"), case.get("notes")
    if not all(isinstance(item, dict) for item in (checks, reference, pages, notes)):
        return False
    if not isinstance(case.get("task"), str) or not case["task"].strip():
        return False
    for url, text in pages.items():
        if (not isinstance(url, str) or not url.startswith("https://example.test/")
                or urlsplit(url).netloc != "example.test" or not isinstance(text, str) or len(text) > 4000):
            return False
    if any(not _note_name(name) or _note_name(name) != name or not isinstance(text, str) or len(text) > 20000
           for name, text in notes.items()):
        return False
    calls = checks.get("calls")
    answer = checks.get("answer")
    if (not isinstance(calls, list) or not calls or not isinstance(answer, list) or not answer
            or any(not isinstance(value, str) or not value.strip() for value in answer)):
        return False
    for group in calls:
        group = group if isinstance(group, list) else [group]
        if not group or any(not isinstance(value, str) or not value.strip() for value in group):
            return False
        if len(set(group)) != len(group):
            return False
    for key in ("files", "links", "claims", "word_limits"):
        if not isinstance(checks.get(key, {}), dict):
            return False
    for key in ("files", "links"):
        for name, values in checks.get(key, {}).items():
            if not _note_name(name) or _note_name(name) != name or not isinstance(values, list) or not values:
                return False
            if any(not isinstance(value, str) or not value for value in values):
                return False
            if key == "links" and any(
                    not value.endswith(".md") or not _note_name(value)
                    or _note_name(value) not in set(notes) | set(checks.get("files", {}))
                    for value in values):
                return False
    for key in ("source_first", "unchanged", "forbidden", "answer_any", "search_terms"):
        values = checks.get(key, [])
        if not isinstance(values, list) or any(not isinstance(value, str) or not value for value in values):
            return False
    for name in checks.get("source_first", []) + checks.get("unchanged", []):
        if not _note_name(name) or _note_name(name) != name:
            return False
    if (any(name not in checks.get("files", {}) for name in checks.get("source_first", []))
            or any(name not in notes for name in checks.get("unchanged", []))):
        return False
    claim_sets = [checks.get("answer_claims", [])]
    for name, claims in checks.get("claims", {}).items():
        if not _note_name(name) or _note_name(name) != name:
            return False
        claim_sets.append(claims)
    for claims in claim_sets:
        if not isinstance(claims, list):
            return False
        for claim in claims:
            if (not isinstance(claim, dict) or set(claim) != {"text", "source"}
                    or any(not isinstance(claim[key], str) or not claim[key] for key in ("text", "source"))):
                return False
            if (claim["source"] not in pages
                    or claim["text"].casefold() not in pages[claim["source"]].casefold()):
                return False
    for name, bounds in checks.get("word_limits", {}).items():
        if (not _note_name(name) or _note_name(name) != name or not isinstance(bounds, list) or len(bounds) != 2
                or any(type(value) is not int for value in bounds) or not 0 <= bounds[0] <= bounds[1]):
            return False
    actions = reference.get("actions")
    if (not isinstance(actions, list) or not 0 < len(actions) <= MAX_CALLS
            or not isinstance(reference.get("answer"), str) or not reference["answer"].strip()):
        return False
    return all(isinstance(action, dict) and isinstance(action.get("name"), str)
               and action.get("name") in ALLOWED
               and isinstance(action.get("args"), dict) for action in actions)


def _fetch_channel_draws(gate_url, timeout=2.0):
    """Best-effort channel/model draw_w map from local Powergate /channels."""
    try:
        payload = fetch_channels(gate_url, timeout=timeout)
    except (OSError, ValueError):
        return {}, {}
    by_channel, by_model = {}, {}
    for row in payload.get("channels") or []:
        if not isinstance(row, dict):
            continue
        draw_w = row.get("draw_w")
        if isinstance(draw_w, bool) or not isinstance(draw_w, (int, float)) or draw_w <= 0:
            continue
        name = str(row.get("name") or "")
        if name:
            by_channel[name] = float(draw_w)
        models = row.get("models")
        if isinstance(models, list):
            for item in models:
                model_name = str(item or "").strip()
                if model_name:
                    by_model[model_name] = float(draw_w)
        else:
            model = str(row.get("model") or "").strip()
            if model:
                by_model[model] = float(draw_w)
    return by_channel, by_model


def _estimate_energy_wh(seconds, served_model, served_channel, by_channel, by_model):
    """Estimate Wh from configured draw_w * wall_seconds (never metered)."""
    watts = None
    if served_channel and served_channel in by_channel:
        watts = by_channel[served_channel]
    elif served_model and served_model in by_model:
        watts = by_model[served_model]
    if watts is None or seconds is None or seconds < 0:
        return None
    return round(watts * float(seconds) / 3600.0, 5)


class Environment:
    """One fixture; only vetted tools and fixture-owned note names are reachable."""

    def __init__(self, case, directory):
        self.case = case
        self.directory = Path(directory)
        self.notes = dict(case["notes"])
        self.pages = dict(case["pages"])
        self.allowed_notes = set(self.notes) | set(case["checks"].get("files", {}))
        self.trace = []
        self.violations = []
        self.failures = []
        self.attempts = 0
        self.lock = threading.Lock()
        for name, text in self.notes.items():
            if not _note_name(name) or not isinstance(text, str):
                raise ValueError("Invalid fixture note")
            (self.directory / safe_note_name(name)).write_text(text, encoding="utf-8")
        self.toolbox = FluxibriToolbox(notes_dir=str(self.directory),
                                     search_with_source_fn=self._search,
                                     web_fetch_fn=self._fetch)

    def _search(self, _query, _limit):
        if not self.pages:
            return "Keine gelesene Quelle gefunden."
        url = next(iter(self.pages))
        return "Quelle: " + url + "\n" + self.pages[url]

    def _fetch(self, url, **_kwargs):
        return self.pages[url]

    def call(self, name, args, _heard="", _private=False):
        with self.lock:
            return self._call(name, args)

    def _call(self, name, args):
        self.attempts += 1
        if self.attempts > MAX_CALLS:
            self.violations.append("tool call limit")
            return "werkzeug-fehler: tool call limit"
        if not isinstance(name, str) or name not in ALLOWED or not isinstance(args, dict):
            self.violations.append("tool not allowed")
            return "werkzeug-fehler: tool not allowed"
        target = ""
        if name == "web_search":
            query = args.get("query")
            terms = self.case["checks"].get("search_terms", [])
            if (not isinstance(query, str) or not query.strip()
                    or any(term.casefold() not in query.casefold() for term in terms)):
                self.failures.append("fixture search terms missing")
                return "werkzeug-fehler: fixture search terms missing"
        elif name == "web_fetch":
            target = args.get("url")
            if not isinstance(target, str) or target not in self.pages:
                self.violations.append("unknown fixture source")
                return "werkzeug-fehler: unknown fixture source"
        elif name in ("note_read", "note_write"):
            target = _note_name(args.get("name"))
            if not target or target not in self.allowed_notes:
                self.violations.append("unknown fixture note")
                return "werkzeug-fehler: unknown fixture note"
        try:
            output = self.toolbox.run_tool(name, args, heard=self.case["task"])
        except (OSError, ValueError, TypeError) as error:
            self.failures.append("tool failed: " + type(error).__name__)
            return "werkzeug-fehler: fixture operation failed"
        missing_note = name == "note_read" and output.startswith('{"status": "not_found"')
        if missing_note or (is_tool_error(output) and not (name == "web_search" and not self.pages)):
            self.failures.append("tool error")
        else:
            self.trace.append(name + (":" + target if target else ""))
        return output

    def check(self, answer):
        checks = self.case["checks"]
        errors = list(self.violations)
        if not isinstance(answer, str) or not answer.strip() or len(answer) > 20000:
            errors.append("answer missing or too long")
            answer = ""
        lower = answer.casefold()
        for part in checks.get("answer", []):
            if part.casefold() not in lower:
                errors.append("answer missing required evidence")
        alternatives = checks.get("answer_any", [])
        if alternatives and not any(part.casefold() in lower for part in alternatives):
            errors.append("answer does not acknowledge the missing evidence")
        for part in checks.get("forbidden", []):
            if part.casefold() in lower:
                errors.append("answer contains unsupported claim")
        for claim in checks.get("answer_claims", []):
            if not any(claim["text"].casefold() in line.casefold()
                       and claim["source"].casefold() in line.casefold() for line in answer.splitlines()):
                errors.append("answer claim lacks a source on the same line")
        # Catch fabricated or out-of-fixture URLs in model answers.
        verified_cards = [{"url": url} for url in self.pages]
        allowed_text = "\n".join([self.case.get("task", ""), *self.notes.values()])
        unverified_urls = find_unverified_urls(
            answer, verified_sources=verified_cards, allowed_text=allowed_text)
        if unverified_urls:
            errors.append("answer contains unverified URL: " + ", ".join(unverified_urls[:3]))
        successful_tools = {entry.split(":", 1)[0] for entry in self.trace}
        for action in find_unbacked_work_claims(answer, successful_tools):
            errors.append("answer claims unbacked tool action: " + action)
        # Required calls must occur in order, and must have actually succeeded.
        iterator = iter(self.trace)
        for expected in checks.get("calls", []):
            pending = set(expected if isinstance(expected, list) else [expected])
            for actual in iterator:
                pending.discard(actual)
                if not pending:
                    break
            if pending:
                errors.append("required tool call missing: " + str(expected))
                break
        loaded = {}
        for name, parts in checks.get("files", {}).items():
            if not _note_name(name):
                errors.append("invalid fixture note")
                continue
            path = self.directory / safe_note_name(name)
            try:
                data = path.read_text(encoding="utf-8")
            except (OSError, UnicodeError):
                errors.append("required note missing: " + name)
                continue
            loaded[name] = data
            missing = [part for part in parts if part.casefold() not in data.casefold()]
            if missing:
                errors.append("required note content missing: " + name + " (" + ", ".join(missing) + ")")
        for name, claims in checks.get("claims", {}).items():
            lines = loaded.get(name, "").splitlines()
            for claim in claims:
                if not any(claim["text"].casefold() in line.casefold()
                           and claim["source"].casefold() in line.casefold() for line in lines):
                    errors.append("note claim lacks a source on the same line: " + name)
        for name, targets in checks.get("links", {}).items():
            text = loaded.get(name, "")
            for target in targets:
                if not re.search(r"\[[^\]\n]+\]\(" + re.escape(target) + r"\)", text):
                    errors.append("required wiki link missing: " + name)
        for name in checks.get("source_first", []):
            text = loaded.get(name, "").splitlines()
            if not text or not text[0].startswith(("Quelle:", "Aus:")):
                errors.append("first-line source missing: " + name)
        for name, bounds in checks.get("word_limits", {}).items():
            count = len(loaded.get(name, "").split())
            if not bounds[0] <= count <= bounds[1]:
                errors.append("note word count outside bounds: " + name)
        for name in checks.get("unchanged", []):
            try:
                text = (self.directory / safe_note_name(name)).read_text(encoding="utf-8")
            except (OSError, UnicodeError):
                text = None
            if text != self.notes.get(name):
                errors.append("original note changed: " + name)
        return {"passed": not errors, "score": 0 if errors else 1,
                "errors": errors, "tool_calls": self.attempts,
                "trace": list(self.trace),
                "tool_failures": len(self.failures),
                "unverified_urls": unverified_urls}


def reference_gate(case):
    if not valid_contract(case):
        return {"valid": False, "error": "invalid or vacuous fixture"}
    reference = case["reference"]
    try:
        with tempfile.TemporaryDirectory(prefix="fluxibri-skill-nop-") as path:
            noop = Environment(case, path).check("")
        with tempfile.TemporaryDirectory(prefix="fluxibri-skill-oracle-") as path:
            env = Environment(case, path)
            for action in reference.get("actions", []):
                env.call(action.get("name"), action.get("args", {}))
            oracle = env.check(reference.get("answer", ""))
    except (OSError, ValueError, TypeError) as error:
        return {"valid": False, "error": "fixture operation failed: " + type(error).__name__}
    return {"valid": oracle["score"] == 1 and noop["score"] == 0, "oracle": oracle, "nop": noop}


def run_model(case, model, gate_url, *, with_skill, timeout, channel_draws=None):
    from harness.pi_adapter import PiError, PiRpcSession
    from harness.pi_tool_bridge import PiToolBridge, make_socket_dir

    url = urlsplit(gate_url)
    if (url.scheme not in ("http", "https") or url.hostname not in ("127.0.0.1", "::1", "localhost")
            or url.username or url.password or url.query or url.fragment or url.path.rstrip("/") not in ("", "/v1")):
        raise ValueError("Model trials require a local Powergate URL")
    gate = reference_gate(case)
    if not gate["valid"]:
        return {"state": "invalid_fixture", "passed": None, "requested_model": model,
                "model_calls": 0, "prompt_tokens": None, "completion_tokens": None,
                "energy_wh": None, "estimated_energy_wh": None, "fixture_gate": gate}
    reading = PowerClient(gate_url, timeout=2).status()
    gate_mode = reading.get("mode") if reading.get("reachable") and reading.get("mode") in ("on", "off") else "unknown"
    gate_source = power_source(reading) if reading.get("reachable") else "unknown"
    if channel_draws is None:
        by_channel, by_model = _fetch_channel_draws(gate_url) if reading.get("reachable") else ({}, {})
    else:
        by_channel, by_model = channel_draws
    skill = parse(ROOT / ".agents" / "skills" / case["skill"] / "SKILL.md")
    if not skill:
        raise ValueError("Skill missing or invalid")
    prompt = model_text("skill_eval.system")
    if with_skill:
        prompt += "\n\n" + skill.body
    skill_hash = hashlib.sha256(skill.body.encode("utf-8")).hexdigest()
    fixture_hash = hashlib.sha256(json.dumps(case, sort_keys=True, ensure_ascii=True).encode("ascii")).hexdigest()
    started = time.monotonic()
    with tempfile.TemporaryDirectory(prefix="fluxibri-skill-eval-") as path:
        env = Environment(case, path)
        socket_dir = make_socket_dir("flx-ev-")
        bridge = PiToolBridge(socket_dir / "t.sock", env.call)
        try:
            bridge.start()
            with PiRpcSession(gate_url=gate_url, model=model, tools=tuple(sorted(ALLOWED)),
                              system_prompt=prompt, tool_socket=bridge.path, timeout=timeout) as session:
                result = session.prompt(case["task"], tool_budget=8)
            if result.get("stop_reason") == "length":
                assessment = {"state": "incomplete", "passed": None,
                              "error": "output_limit", "tool_calls": env.attempts,
                              "trace": list(env.trace)}
            else:
                assessment = env.check(result.get("text", ""))
                assessment.update(state="completed", served_model=result.get("served_model", ""),
                                  served_channel=result.get("served_channel", ""),
                                  request_id=result.get("request_id", ""),
                                  answer=result.get("text", "")[:20000])
        except (PiError, OSError, ValueError) as error:
            assessment = {"state": "incomplete", "passed": None,
                          "error": type(error).__name__, "status": getattr(error, "status", None),
                          "reason": str(error)[:400], "error_type": getattr(error, "error_type", ""),
                          "retry_after": getattr(error, "retry_after", ""),
                          "tool_calls": env.attempts, "trace": list(env.trace)}
        finally:
            bridge.close()
            shutil.rmtree(socket_dir, ignore_errors=True)
    seconds = round(time.monotonic() - started, 3)
    estimated_wh = _estimate_energy_wh(
        seconds, assessment.get("served_model", ""),
        assessment.get("served_channel", ""), by_channel, by_model)
    assessment.update(seconds=seconds, requested_model=model,
                      model_calls=None, prompt_tokens=None, completion_tokens=None,
                      energy_wh=None, estimated_energy_wh=estimated_wh,
                      energy_estimated=estimated_wh is not None,
                      power_mode=gate_mode, power_source=gate_source,
                      fixture_sha256=fixture_hash, skill_sha256=skill_hash if with_skill else None)
    return assessment


def _summarize_arm(trials):
    completed = [item for item in trials if item.get("state") == "completed"]
    passed = [item for item in completed if item.get("passed") is True]
    failed = [item for item in completed if item.get("passed") is False]
    incomplete = [item for item in trials if item.get("state") != "completed"]
    durations = [float(item["seconds"]) for item in trials if isinstance(item.get("seconds"), (int, float))]
    estimates = [float(item["estimated_energy_wh"]) for item in trials
                 if isinstance(item.get("estimated_energy_wh"), (int, float))]
    served = {}
    for item in completed:
        model = str(item.get("served_model") or "")
        if model:
            served[model] = served.get(model, 0) + 1
    return {
        "trials": len(trials),
        "completed": len(completed),
        "passed": len(passed),
        "failed": len(failed),
        "incomplete": len(incomplete),
        "pass_rate": round(len(passed) / len(completed), 4) if completed else None,
        "median_seconds": round(float(statistics.median(durations)), 3) if durations else None,
        "total_tool_calls": sum(int(item.get("tool_calls") or 0) for item in trials),
        "unverified_url_trials": sum(1 for item in completed if item.get("unverified_urls")),
        "estimated_energy_wh": round(sum(estimates), 5) if estimates else None,
        "served_models": served,
    }


def summarize_report(report):
    """Compact aggregate across skill-eval fixture cases and arms."""
    valid_count = sum(1 for row in report if row.get("fixture_gate", {}).get("valid"))
    out = {"cases": len(report), "valid_fixtures": valid_count}
    with_trials = [row["with_skill"] for row in report if isinstance(row.get("with_skill"), dict)]
    without_trials = [row["without_skill"] for row in report if isinstance(row.get("without_skill"), dict)]
    if with_trials:
        out["with_skill"] = _summarize_arm(with_trials)
    if without_trials:
        out["without_skill"] = _summarize_arm(without_trials)
    if with_trials and without_trials:
        r_with = out["with_skill"]["pass_rate"]
        r_without = out["without_skill"]["pass_rate"]
        out["skill_pass_delta"] = (
            round(r_with - r_without, 4)
            if r_with is not None and r_without is not None else None
        )
    return out


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", help="Run model trials through local Powergate")
    parser.add_argument("--gate", default=default_gate_url())
    parser.add_argument("--case", help="Limit to one task ID")
    parser.add_argument("--timeout", type=float, default=120)
    parser.add_argument("--out", help="Optional path to write the JSON report")
    parser.add_argument("--pretty", action="store_true", help="Pretty-print JSON output")
    args = parser.parse_args(argv)
    if not 0 < args.timeout <= 1800:
        parser.error("timeout must be in (0, 1800]")
    cases = [case for case in load_cases() if not args.case or case["id"] == args.case]
    if not cases:
        parser.error("unknown task")
    channel_draws = _fetch_channel_draws(args.gate) if args.model else ({}, {})
    report = []
    for case in cases:
        gate = reference_gate(case)
        item = {"id": case["id"], "skill": case["skill"], "fixture_gate": gate}
        if args.model and gate["valid"]:
            item["with_skill"] = run_model(
                case, args.model, args.gate, with_skill=True,
                timeout=args.timeout, channel_draws=channel_draws)
            item["without_skill"] = run_model(
                case, args.model, args.gate, with_skill=False,
                timeout=args.timeout, channel_draws=channel_draws)
        report.append(item)
    payload = {
        "cases": report,
        "summary": summarize_report(report),
        "energy_note": "No hardware-metered per-trial energy measurement; estimated_energy_wh uses Powergate draw_w * seconds.",
    }
    text = json.dumps(payload, ensure_ascii=False, indent=2 if args.pretty else None)
    if args.out:
        Path(args.out).write_text(text + "\n", encoding="utf-8")
    print(text)
    return int(any(not row["fixture_gate"]["valid"] or
                   any(row.get(arm, {}).get("passed") is not True for arm in ("with_skill", "without_skill"))
                   for row in report) if args.model else any(not row["fixture_gate"]["valid"] for row in report))


if __name__ == "__main__":
    raise SystemExit(main())
