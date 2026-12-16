"""Compare the Lean evidence-selection specification with the memory runtime."""

import argparse
from dataclasses import dataclass
from itertools import product
import json
from pathlib import Path
import subprocess

from harness.memory import select_evidence
from memory_recall import fact_is_active


@dataclass(frozen=True)
class Candidate:
    id: int
    cost: int


def packing_cases():
    # Include zero budgets and exact fits. Descending IDs distinguish equal
    # costs and make unintended reordering visible.
    for length in range(5):
        for costs in product(range(1, 4), repeat=length):
            items = [Candidate(length - index, cost) for index, cost in enumerate(costs)]
            candidates = [vars(item) for item in items]
            for max_items, budget in product(range(5), range(11)):
                yield ({"candidates": candidates, "maxItems": max_items, "budget": budget},
                       [item.id for item in select_evidence(items, max_items, budget)])


def temporal_cases():
    bounds = (None, 0, 1, 7)
    for start, finish, now, historical in product(bounds, bounds, range(9), (False, True)):
        fact = {}
        if start is not None:
            fact["valid_from"] = start
        if finish is not None:
            fact["valid_to"] = finish
        yield ({"start": start, "finish": finish, "now": now, "historical": historical},
               fact_is_active(fact, now=now, historical=historical))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean", help="Lean executable")
    args = parser.parse_args()
    packing = list(packing_cases())
    temporal = list(temporal_cases())
    fixtures = packing + temporal
    inputs = "".join(json.dumps(item) + "\n" for item, _ in fixtures)
    result = subprocess.run(
        [args.lean, "--error=warning", "--run", "Memory.lean"],
        cwd=Path(__file__).resolve().parent, input=inputs, text=True,
        stdout=subprocess.PIPE, timeout=60, check=False,
    )
    if result.returncode:
        raise SystemExit(result.stdout or result.returncode)
    lines = result.stdout.splitlines()
    if len(lines) != len(fixtures):
        raise SystemExit(f"Lean returned {len(lines)} rows for {len(fixtures)} cases")
    for row, (item, runtime) in zip(lines, fixtures):
        lean = json.loads(row)
        if lean != runtime:
            raise SystemExit(f"Memory specification mismatch for {item}: Lean {lean}, Python {runtime}")
    print(f"Lean memory proofs checked. Python agreed on {len(packing)} selection cases "
          f"and {len(temporal)} validity cases.")


if __name__ == "__main__":
    main()
