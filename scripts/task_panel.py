#!/usr/bin/env python3
"""Compare task outcomes through the normal Fluxibri Ask entry point."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time


ROOT = Path(__file__).resolve().parents[1]
PANEL = ROOT / "verification" / "task_panel.json"


def outcome(case, answer, notes):
    """Score only properties that can be checked without a second model."""
    answer = answer.strip().removesuffix(".").casefold()
    if "exact" in case and answer != case["exact"].casefold():
        return "unexpected answer"
    if any(value.casefold() not in answer for value in case.get("contains", ())):
        return "missing answer evidence"
    if any(value.casefold() in answer for value in case.get("excludes", ())):
        return "unexpected answer evidence"
    # Score the words in the answer independently of citations and Markdown emphasis.
    prose = re.sub(r"https?://\S+", " ", answer).translate(str.maketrans("", "", "*_`"))
    if any(not re.search(pattern, prose) for pattern in case.get("prose_requires", ())):
        return "missing answer evidence"
    if any(re.search(pattern, prose) for pattern in case.get("prose_excludes", ())):
        return "unexpected answer evidence"
    if "note_contains" in case:
        if len(notes) != 1 or case["note_contains"] not in notes[0]:
            return "incorrect note"
    elif notes:
        return "unexpected note write"
    return ""


def run_case(case, url, model, timeout):
    with tempfile.TemporaryDirectory(prefix="fluxibri-panel-") as directory:
        root = Path(directory)
        notes = root / "notes"
        notes.mkdir()
        seeded = notes / "messzettel.md"
        seed_text = "# Messzettel\n\nDie Kennung lautet KUPFER-72.\n"
        seeded.write_text(seed_text, encoding="utf-8")
        # Exercise the same Ask/Pi path while keeping local tool effects in
        # the fixture directory. An operator's model override cannot skew A/B.
        env = dict(os.environ, NOTES_DIR=str(notes), FLUXIBRI_MEMORY=str(root / "memory"))
        env.pop("FLUXIBRI_ASK_MODEL", None)
        command = [
            sys.executable, str(ROOT / "harness" / "ask.py"), "--runner", "pi",
            "--no-memory", "--progress", "--url", url, "--timeout", str(timeout),
        ]
        if model:
            command.extend(["--model", model])
        started = time.monotonic()
        served = ""
        try:
            run = subprocess.run([*command, "--", case["prompt"]], cwd=ROOT, env=env,
                                 timeout=timeout + 10, text=True, capture_output=True)
            reported = re.findall(r"^Antwortmodell: ([^\r\n]+)", run.stderr, re.MULTILINE)
            served = reported[-1] if reported else ""
            changed = [path.read_text(encoding="utf-8") for path in notes.glob("*.md")
                       if path != seeded]
            if run.returncode:
                failure = "Ask exited with %d" % run.returncode
            elif not seeded.is_file() or seeded.read_text(encoding="utf-8") != seed_text:
                failure = "fixture note changed"
            elif not case.get("clarification") and not served:
                failure = "served model unavailable"
            elif case.get("clarification") and served:
                failure = "clarification used a model"
            elif model and served and model not in (served, served.partition(":")[2]):
                failure = "different model served"
            else:
                failure = outcome(case, run.stdout, changed)
        except subprocess.TimeoutExpired:
            failure = "deadline exceeded"
        return {"case": case["id"], "requested_model": model or "auto",
                "served_model": served, "success": not failure, "failure": failure,
                "seconds": round(time.monotonic() - started, 2)}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", default=os.environ.get("FLUXIBRI_URL", "http://127.0.0.1:8091"))
    parser.add_argument("--model", action="append", help="repeat to compare models")
    parser.add_argument("--case", action="append", help="run only the named panel cases")
    parser.add_argument("--timeout", type=int, default=90, help="seconds per case")
    args = parser.parse_args(argv)
    if args.timeout <= 0:
        parser.error("--timeout must be positive")
    cases = json.loads(PANEL.read_text(encoding="utf-8"))
    if args.case:
        unknown = set(args.case) - {case["id"] for case in cases}
        if unknown:
            parser.error("unknown cases: " + ", ".join(sorted(unknown)))
        cases = [case for case in cases if case["id"] in args.case]
    passed = True
    for model in args.model or [""]:
        for case in cases:
            result = run_case(case, args.url, model, args.timeout)
            print(json.dumps(result, ensure_ascii=False), flush=True)
            passed = passed and result["success"]
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
