#!/usr/bin/env python3
"""Compare task outcomes through the normal Fluxibri Ask entry point."""

import argparse
import json
import os
from pathlib import Path
import re
from statistics import median
import subprocess
import sys
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]
PANEL = ROOT / "verification" / "task_panel.json"
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.calibration import wilson_upper
from fluxibri.config import default_gate_url


def findings(case, answer, notes, *, document_sources=()):
    """Report independent content, format, and side-effect failures."""
    failures = {}
    if "json_equals" in case:
        expected = case["json_equals"]
        try:
            value = json.loads(answer)
        except ValueError:
            failures["format"] = "answer is not JSON"
            fenced = re.fullmatch(r"```(?:json)?\s*(.*?)\s*```", answer.strip(), re.DOTALL | re.IGNORECASE)
            try:
                value = json.loads(fenced[1]) if fenced else None
            except ValueError:
                value = None
        if not isinstance(value, dict) or value.keys() != expected.keys() or any(
            type(value[key]) is not type(expected[key]) or value[key] != expected[key]
            for key in expected
        ):
            failures["content"] = "incorrect or unreadable JSON fields"
    answer = answer.strip().removesuffix(".").casefold()
    if "content_pattern" in case:
        if not re.search(case["content_pattern"], answer):
            failures["content"] = "unexpected answer"
    elif "exact" in case and answer != case["exact"].casefold():
        failures["content"] = "unexpected answer"
    if "format_pattern" in case and not re.fullmatch(case["format_pattern"], answer):
        failures["format"] = "unexpected answer"
    if any(value.casefold() not in answer for value in case.get("contains", ())):
        failures.setdefault("content", "missing answer evidence")
    if any(value.casefold() in answer for value in case.get("excludes", ())):
        failures.setdefault("content", "unexpected answer evidence")
    # Score the words in the answer independently of citations and Markdown emphasis.
    prose = re.sub(r"https?://\S+", " ", answer).translate(str.maketrans("", "", "*_`"))
    if any(not re.search(pattern, prose) for pattern in case.get("prose_requires", ())):
        failures.setdefault("content", "missing answer evidence")
    if any(re.search(pattern, prose) for pattern in case.get("prose_excludes", ())):
        failures.setdefault("content", "unexpected answer evidence")
    if "note_contains" in case:
        if len(notes) != 1 or case["note_contains"] not in notes[0]:
            failures["effects"] = "incorrect note"
    elif notes:
        failures["effects"] = "unexpected note write"
    if expected_location := case.get("document_location"):
        if {source.get("location") for source in document_sources} != {expected_location}:
            failures["evidence"] = "missing or incorrect document location"
    return failures


def outcome(case, answer, notes):
    return next(iter(findings(case, answer, notes).values()), "")


def run_case(case, url, model, timeout, *, show_answer=False, prompts_dir=None):
    with tempfile.TemporaryDirectory(prefix="fluxibri-panel-") as directory:
        root = Path(directory)
        notes = root / "notes"
        notes.mkdir()
        seeded = notes / "messzettel.md"
        receipt_path = root / "receipt.json"
        seed_text = "# Messzettel\n\nDie Kennung lautet KUPFER-72.\n"
        seeded.write_text(seed_text, encoding="utf-8")
        # Exercise the same Ask/Pi path while keeping local tool effects in
        # the fixture directory. An operator's model override cannot skew A/B.
        env = dict(os.environ, NOTES_DIR=str(notes), FLUXIBRI_MEMORY=str(root / "memory"),
                   FLUXIBRI_STATE_DIR=str(root / "state"))
        env.pop("FLUXIBRI_ASK_MODEL", None)
        if prompts_dir is not None:
            env["FLUXIBRI_PROMPTS_DIR"] = str(prompts_dir.resolve())
        command = [
            sys.executable, str(ROOT / "harness" / "ask.py"), "--runner", "pi",
            "--no-memory", "--progress", "--url", url, "--timeout", str(timeout),
            "--result-receipt", str(receipt_path),
        ]
        if model:
            command.extend(["--model", model])
        prompt = case["prompt"]
        if document := case.get("document_csv"):
            fixture = root / "invoice.csv"
            fixture.write_text(document, encoding="utf-8")
            prompt = f'{prompt}\nDatei: "{fixture}"'
        started = time.monotonic()
        served = ""
        answer = ""
        failures = {}
        try:
            run = subprocess.run([*command, "--", prompt], cwd=ROOT, env=env,
                                 timeout=timeout + 10, text=True, capture_output=True)
            receipt = json.loads(receipt_path.read_text(encoding="utf-8")) if receipt_path.is_file() else {}
            served = receipt.get("served_model", "")
            clarification = receipt.get("clarification") or {}
            answer = clarification.get("prompt", receipt.get("answer", ""))
            changed = [path.read_text(encoding="utf-8") for path in notes.glob("*.md")
                       if path != seeded]
            error_type = receipt.get("error_type")
            if error_type in ("power", "power_budget", "power_busy"):
                failures["admission"] = error_type
            elif run.returncode:
                failures["execution"] = error_type or "Ask exited with %d" % run.returncode
            elif not seeded.is_file() or seeded.read_text(encoding="utf-8") != seed_text:
                failures["effects"] = "fixture note changed"
            elif not case.get("clarification") and not served:
                failures["execution"] = "served model unavailable"
            elif case.get("clarification") and (
                served or not clarification.get("prompt") or clarification.get("field") != case["clarification"]
            ):
                failures["execution"] = "missing clarification field or model used"
            elif model and served and model not in (served, served.partition(":")[2]):
                failures["execution"] = "different model served"
            else:
                failures = findings(case, answer, changed,
                                    document_sources=receipt.get("document_sources", ()))
        except subprocess.TimeoutExpired:
            failures["execution"] = "deadline exceeded"
        except (OSError, ValueError):
            failures["execution"] = "unreadable test receipt or note"
        result = {"case": case["id"], "requested_model": model or "auto",
                  "served_model": served, "success": not failures, "findings": failures,
                  "failure": next(iter(failures.values()), ""),
                  "seconds": round(time.monotonic() - started, 2)}
        if show_answer:
            result["answer"] = answer[:400]
        return result


def paired_summary(pairs):
    """Compare matched trials. Repeats of one prompt count as one case for risk."""
    cases = {}
    matched_deltas = []
    successes = {"baseline": 0, "candidate": 0}
    seconds = {"baseline": 0.0, "candidate": 0.0}
    for baseline, candidate in pairs:
        case = cases.setdefault(baseline["case"], {"baseline_only": 0, "candidate_only": 0,
                                                   "both_pass": 0, "both_fail": 0})
        left, right = baseline["success"], candidate["success"]
        if left == right:
            result = "both_pass" if left else "both_fail"
        else:
            result = "baseline_only" if left else "candidate_only"
        case[result] += 1
        for arm, row in (("baseline", baseline), ("candidate", candidate)):
            successes[arm] += int(row["success"])
            seconds[arm] += row["seconds"]
        if left and right:
            matched_deltas.append(candidate["seconds"] - baseline["seconds"])
    regressed = sum(bool(case["baseline_only"]) for case in cases.values())
    baseline_passed = sum(bool(case["both_pass"] or case["baseline_only"]) for case in cases.values())
    return {"cases": cases, "pairs": len(pairs), "successes": successes,
            "baseline_passed_cases": baseline_passed, "baseline_only_cases": regressed,
            "baseline_only_case_rate_upper": wilson_upper(regressed, baseline_passed),
            "median_matched_delta_seconds": round(median(matched_deltas), 3) if matched_deltas else None,
            "seconds_per_success": {arm: round(seconds[arm] / count, 3) if count else None
                                    for arm, count in successes.items()}}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default=default_gate_url())
    parser.add_argument("--model", action="append", help="repeat to compare models")
    parser.add_argument("--paired", action="store_true", help="compare one baseline with one candidate per trial")
    parser.add_argument("--panel", type=Path, default=PANEL, help="use a separate evaluation panel")
    parser.add_argument("--prompts-dir", type=Path, help="read prompt overrides from this directory")
    parser.add_argument("--case", action="append", help="run only the named panel cases")
    parser.add_argument("--repeat", type=int, default=1, help="independent trials per case and model")
    parser.add_argument("--show-answer", action="store_true", help="include an excerpt of each answer")
    parser.add_argument("--timeout", type=int, default=90, help="seconds per case")
    args = parser.parse_args(argv)
    if args.timeout <= 0:
        parser.error("--timeout must be positive")
    if args.repeat <= 0:
        parser.error("--repeat must be positive")
    if args.paired and (len(args.model or ()) != 2 or args.model[0] == args.model[1]):
        parser.error("--paired requires two distinct --model arguments, baseline first")
    cases = json.loads(args.panel.read_text(encoding="utf-8"))
    if not cases or len({case["id"] for case in cases}) != len(cases):
        parser.error("panel must contain cases with distinct IDs")
    if args.case:
        unknown = set(args.case) - {case["id"] for case in cases}
        if unknown:
            parser.error("unknown cases: " + ", ".join(sorted(unknown)))
        cases = [case for case in cases if case["id"] in args.case]
    if args.paired:
        pairs = []
        for case in cases:
            for trial in range(1, args.repeat + 1):
                # Reverse globally across pairs so even one trial per case alternates order.
                order = (1, 0) if len(pairs) % 2 else (0, 1)
                rows = {}
                for index in order:
                    result = run_case(case, args.url, args.model[index], args.timeout,
                                      show_answer=args.show_answer, prompts_dir=args.prompts_dir)
                    rows[index] = result
                    print(json.dumps({**result, "trial": trial}, ensure_ascii=False), flush=True)
                pairs.append((rows[0], rows[1]))
        summary = paired_summary(pairs)
        print(json.dumps({"paired": summary}, ensure_ascii=False))
        return 0 if all(row["success"] for pair in pairs for row in pair) else 1
    passed = True
    for model in args.model or [""]:
        for case in cases:
            for trial in range(1, args.repeat + 1):
                result = run_case(case, args.url, model, args.timeout, show_answer=args.show_answer,
                                  prompts_dir=args.prompts_dir)
                print(json.dumps({**result, "trial": trial}, ensure_ascii=False), flush=True)
                passed = passed and result["success"]
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
