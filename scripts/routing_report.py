#!/usr/bin/env python3
"""Join voice routing decisions with labels and propose a calibrated tier table.

    python3 scripts/routing_report.py              # table only
    python3 scripts/routing_report.py --write      # store ~/.fluxibri/state/routing-calibration.json
    python3 scripts/routing_report.py --json

Sources: the voice JSONL for ``task.requirement`` / ``brain.pi_done`` and
``~/.fluxibri/state/feedback.jsonl`` for the explicit ``fluxibri feedback``
labels. Only counts and bucket names are printed - no prompt or answer text.
The shared evidence model lives in ``fluxibri/routing_evidence.py``.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import sys

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.calibration import (  # noqa: E402
    DEFAULT_ALPHA, DEFAULT_MIN_SAMPLES, SCHEMA, calibration_path, decide_bucket)
from fluxibri.feedback import feedback_path  # noqa: E402
from fluxibri.routing_evidence import (  # noqa: E402
    collect, read_labels, read_rows, turn_rows)


def voice_logs() -> list:
    base = REPO / "voice"
    return [base / "voice-server.jsonl.1", base / "voice-server.jsonl"]


def build_table(buckets: dict, *, alpha: float = DEFAULT_ALPHA,
                min_samples: int = DEFAULT_MIN_SAMPLES) -> dict:
    return {
        "schema": SCHEMA,
        "alpha": alpha,
        "min_samples": min_samples,
        "buckets": {name: decide_bucket(counts, alpha=alpha,
                                        min_samples=min_samples)
                    for name, counts in sorted(buckets.items())},
    }


def render(table: dict) -> str:
    if not table.get("buckets"):
        return ("Fluxibri Routing-Kalibrierung: noch keine gelabelten Turns - "
                "der Prior bleibt.")
    lines = ["Fluxibri Routing-Kalibrierung · alpha=%.2f · min. %d Turns pro Bucket"
             % (table.get("alpha", DEFAULT_ALPHA),
                table.get("min_samples", DEFAULT_MIN_SAMPLES)),
             "  %-28s %-22s %-22s %s" % ("Bucket", "klein n/Fehler/UCB",
                                         "gross n/Fehler/UCB", "Entscheidung")]
    for name, row in sorted((table.get("buckets") or {}).items()):
        lines.append("  %-28s %-22s %-22s %s" % (
            name,
            "%d/%d/%.2f" % (row.get("n_small", 0), row.get("bad_small", 0),
                           row.get("ucb_small", 1.0)),
            "%d/%d/%.2f" % (row.get("n_large", 0), row.get("bad_large", 0),
                           row.get("ucb_large", 1.0)),
            row.get("tier") or "Prior"))
    return "\n".join(lines)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--voice-log", action="append", default=[],
                        help="repeatable; default voice/voice-server.jsonl(.1)")
    parser.add_argument("--feedback", default="",
                        help="default $FLUXIBRI_STATE_DIR/feedback.jsonl")
    parser.add_argument("--state-dir", default=None,
                        help="where the calibration is written")
    parser.add_argument("--alpha", type=float, default=DEFAULT_ALPHA)
    parser.add_argument("--min-samples", type=int, default=DEFAULT_MIN_SAMPLES)
    parser.add_argument("--write", action="store_true",
                        help="store the table for the task profile")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    logs = [Path(path).expanduser() for path in args.voice_log] or voice_logs()
    state_dir = Path(args.state_dir) if args.state_dir else None
    labels_path = (Path(args.feedback).expanduser() if args.feedback
                   else feedback_path(state_dir))
    table = build_table(collect(turn_rows(read_rows(logs)),
                                read_labels(labels_path)),
                        alpha=args.alpha, min_samples=args.min_samples)
    if args.write:
        target = calibration_path(state_dir)
        target.parent.mkdir(parents=True, exist_ok=True)
        temp = target.with_name(target.name + ".tmp")
        temp.write_text(json.dumps(table, ensure_ascii=False, indent=2) + "\n",
                        encoding="utf-8")
        temp.replace(target)
        print("geschrieben: %s" % target)
    print(json.dumps(table, ensure_ascii=False, indent=2) if args.json
          else render(table))
    return 0


if __name__ == "__main__":
    sys.exit(main())
