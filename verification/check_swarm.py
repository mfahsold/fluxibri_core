"""Check the simulated swarm transitions against the Lean specification."""

import argparse
from dataclasses import asdict
from itertools import product
import json
from pathlib import Path
import subprocess

from harness.swarm_budget import Limits, State, finish, try_start


def scenarios():
    for shards, slots, budget, shard_cost, join_cost, bad_shard in product(
            range(1, 4), range(4), range(9), range(4), (1, 2), (-1, 0, 1, 2)):
        actions = [{"stage": shards, "reserve": join_cost},
                   {"stage": shards + 1, "reserve": 1},
                   {"stage": 0, "reserve": shard_cost, "fresh": False}]
        # Try a burst and observe completions out of order. The second pass
        # also exercises work that waited for a slot in the first burst.
        for _ in range(shards):
            actions.extend({"stage": stage, "reserve": shard_cost} for stage in range(shards))
            actions.append({"stage": 0, "reserve": shard_cost})
            actions.append({"stage": shards, "reserve": join_cost})
            actions.extend({"stage": stage, "success": stage != bad_shard}
                           for stage in reversed(range(shards)))
        actions.extend([{"stage": shards, "reserve": join_cost},
                        {"stage": shards, "success": True},
                        {"stage": shards, "success": True},
                        {"stage": shards, "reserve": join_cost}])
        yield {"limits": asdict(Limits(shards, slots, budget)), "actions": actions}


def run(scenario):
    limits = Limits(**scenario["limits"])
    state = State()
    steps = []
    for action in scenario["actions"]:
        if "reserve" in action:
            result = try_start(limits, state, action["stage"], action["reserve"],
                               fresh_signal=action.get("fresh", True))
        else:
            result = finish(state, action["stage"], success=action["success"])
        if result is None:
            steps.append(None)
            continue
        steps.append(asdict(result))
        state = result
    return steps


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean", help="Lean executable")
    args = parser.parse_args()
    fixtures = list(scenarios())
    response = subprocess.run(
        [args.lean, "--error=warning", "--run", "Swarm.lean"],
        cwd=Path(__file__).resolve().parent,
        input="".join(json.dumps(case) + "\n" for case in fixtures),
        stdout=subprocess.PIPE, text=True, timeout=60, check=False,
    )
    if response.returncode:
        raise SystemExit(response.stdout or response.returncode)
    rows = response.stdout.splitlines()
    if len(rows) != len(fixtures):
        raise SystemExit(f"Lean returned {len(rows)} rows for {len(fixtures)} cases")
    transitions = 0
    for row, scenario in zip(rows, fixtures):
        python = run(scenario)
        if json.loads(row) != json.loads(json.dumps(python)):
            raise SystemExit(f"Swarm specification mismatch for {scenario}\nLean {row}\nPython {python}")
        transitions += len(python)
    print(f"Lean swarm proofs checked. Python agreed on {len(fixtures)} cases and {transitions} transitions.")


if __name__ == "__main__":
    main()
