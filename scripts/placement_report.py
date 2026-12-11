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
from dataclasses import asdict
import json
from pathlib import Path
import sys

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.placement import Function, Node, Plan, solve  # noqa: E402


def qualified_latencies(item):
    values = item.get("latency_s", {})
    if not isinstance(values, dict) or any(
            not node.strip() or type(seconds) not in (int, float)
            for node, seconds in values.items()):
        raise ValueError("latency_s must map node names to seconds")
    return tuple(values.items())


def load(path: Path):
    data = json.loads(Path(path).read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError("manifest must be a JSON object")
    nodes = [
        Node(name=str(item["name"]),
             ram_gb=float(item.get("ram_gb", Node.ram_gb)),
             accelerators=frozenset(item.get("accelerators") or Node.accelerators),
             storage=str(item.get("storage", Node.storage)),
             draw_w=float(item.get("draw_w", Node.draw_w)),
             speed=float(item.get("speed", Node.speed)),
             online=bool(item.get("online", Node.online)),
             worker_ram_gb=item.get("worker_ram_gb"))
        for item in data.get("nodes") or [] if isinstance(item, dict) and item.get("name")
    ]
    functions = [
        Function(name=str(item["name"]),
                 ram_gb=float(item.get("ram_gb", Function.ram_gb)),
                 needs=frozenset(item.get("needs") or Function.needs),
                 storage=str(item.get("storage", Function.storage)),
                 latency=str(item.get("latency", Function.latency)),
                 weight=float(item.get("weight", Function.weight)),
                 exclusive=bool(item.get("exclusive", Function.exclusive)),
                 metric=item.get("metric", Function.metric),
                 latency_s=qualified_latencies(item))
        for item in data.get("functions") or [] if isinstance(item, dict) and item.get("name")
    ]
    return nodes, functions


def render(plan: Plan, explain: bool = False) -> str:
    lines = ["Assignment (other functions held fixed in each comparison):"]
    for verdict in plan.verdicts:
        lines.append("  " + verdict.reason())
        if explain and any(c.fit is not None for c in verdict.candidates):
            for candidate in verdict.candidates:
                if candidate.node != verdict.node:
                    lines.append("    %s: %s" % (candidate.node, candidate.reason()))
    lines.append("Utility: %.2f - nodes: %s"
                 % (plan.score, ", ".join(plan.used_nodes) or "-"))
    # The objective line states what the search maximized; the verdicts above
    # state why each function went where.
    if plan.reasons:
        lines.append("  " + plan.reasons[0])
    return "\n".join(lines)


def main(argv=None) -> int:
    parser = argparse.ArgumentParser(description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("manifest")
    parser.add_argument("--explain", action="store_true",
                        help="compare nodes with the other assignments held fixed")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    nodes, functions = load(Path(args.manifest).expanduser())
    plan = solve(nodes, functions)
    if args.json:
        print(json.dumps({"assignment": plan.assignment,
                          "unplaced": plan.unplaced,
                          "score": plan.score,
                          "used_nodes": plan.used_nodes,
                          "reasons": plan.reasons,
                          "verdicts": [asdict(v) for v in plan.verdicts]},
                         ensure_ascii=False, indent=2))
    else:
        print(render(plan, explain=args.explain))
    return 0


if __name__ == "__main__":
    sys.exit(main())
