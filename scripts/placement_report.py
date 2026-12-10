#!/usr/bin/env python3
"""Print the exact placement plan for a node/function manifest.

    python3 scripts/placement_report.py deploy/placement.example.json
    python3 scripts/placement_report.py my-house.json --json

The manifest is operator data: nodes with RAM, accelerators, storage class and
measured speed/draw, functions with their needs. The solver is pure
(``fluxibri/placement.py``); this script only loads and renders. Applying the
plan - units, gate channel table - stays a human step.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import sys

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.placement import Function, Node, Plan, solve  # noqa: E402


def load(path: Path):
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError("manifest must be a JSON object")
    nodes = [
        Node(name=str(item["name"]),
             ram_gb=float(item.get("ram_gb", 0)),
             accelerators=frozenset(item.get("accelerators") or ["cpu"]),
             storage=str(item.get("storage", "sd")),
             draw_w=float(item.get("draw_w", 0)),
             speed=float(item.get("speed", 0)),
             online=bool(item.get("online", True)))
        for item in data.get("nodes") or [] if isinstance(item, dict) and item.get("name")
    ]
    functions = [
        Function(name=str(item["name"]),
                 ram_gb=float(item.get("ram_gb", 0)),
                 needs=frozenset(item.get("needs") or []),
                 storage=str(item.get("storage", "")),
                 latency=str(item.get("latency", "background")),
                 weight=float(item.get("weight", 1)),
                 exclusive=bool(item.get("exclusive", False)))
        for item in data.get("functions") or [] if isinstance(item, dict) and item.get("name")
    ]
    return nodes, functions


def render(plan: Plan) -> str:
    lines = ["Zuordnung:"]
    for function, node in plan.assignment:
        lines.append("  %-22s -> %s" % (function, node))
    for name in plan.unplaced:
        lines.append("  %-22s -> (kein Platz)" % name)
    lines.append("Nutzen: %.2f · Knoten: %s"
                 % (plan.score, ", ".join(plan.used_nodes) or "-"))
    lines.extend("  " + reason for reason in plan.reasons)
    return "\n".join(lines)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("manifest")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    nodes, functions = load(Path(args.manifest).expanduser())
    plan = solve(nodes, functions)
    if args.json:
        print(json.dumps({"assignment": plan.assignment,
                          "unplaced": plan.unplaced,
                          "score": plan.score,
                          "used_nodes": plan.used_nodes,
                          "reasons": plan.reasons},
                         ensure_ascii=False, indent=2))
    else:
        print(render(plan))
    return 0


if __name__ == "__main__":
    sys.exit(main())
