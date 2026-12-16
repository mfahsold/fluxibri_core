"""Compare the receipt checkpoint transitions with the Lean specification."""

import argparse
from itertools import product
import json
from pathlib import Path
import subprocess

from fluxibri.receipt_work import accept_receipt, join_ready, new_checkpoint, release_attempt, start_attempt


def action(kind, stage, attempt=0, version="", value=0):
    return {"kind": kind, "stage": stage, "attempt": attempt, "version": version, "value": value}


def scenarios():
    for first, restarts_a, restarts_b, release_a, release_b, overlap in product(
            (0, 1), range(4), range(4), (False, True), (False, True), (False, True)):
        version = "receipt-job"
        second = 1 - first
        actions = [
            action("accept", first, 0, version),
            action("release", second, 0, version),
            action("start", first),
        ]
        if overlap:
            actions.append(action("start", second))
        for stage, restarts, released in ((first, restarts_a, release_a), (second, restarts_b, release_b)):
            if stage == second and not overlap:
                actions.append(action("start", stage))
            for attempt in range(1, restarts + 1):
                actions.extend((
                    action("start", stage),
                    action("release", stage, attempt, version),
                    action("accept", stage, attempt, version, 400),
                ))
            attempt = restarts + 1
            actions.extend((
                action("release", stage, attempt, "previous-input"),
                action("accept", stage, attempt, "previous-input", 900),
                action("accept", stage, attempt + 1, version, 600),
            ))
            if released:
                actions.extend((
                    action("release", stage, attempt, version),
                    action("accept", stage, attempt, version, 800),
                    action("start", stage),
                    action("release", stage, attempt, version),
                ))
                attempt += 1
            actions.extend((
                action("accept", stage, attempt, version, stage + 1),
                action("accept", stage, attempt, version, 500),
                action("release", stage, attempt, version),
                action("start", stage),
            ))
        yield {"version": version, "actions": actions}


def observe(checkpoint):
    return {**checkpoint, "join_ready": join_ready(checkpoint)}


def run(scenario):
    checkpoint = new_checkpoint(scenario["version"])
    states = [observe(checkpoint)]
    for step in scenario["actions"]:
        stage, attempt, version = step["stage"], step["attempt"], step["version"]
        if step["kind"] == "start":
            checkpoint = start_attempt(checkpoint, stage)
        elif step["kind"] == "accept":
            checkpoint = accept_receipt(checkpoint, stage, attempt, version, {"value": step["value"]})
        else:
            checkpoint = release_attempt(checkpoint, stage, attempt, version)
        states.append(observe(checkpoint))
    return states


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean", help="Lean executable")
    args = parser.parse_args()
    fixtures = list(scenarios())
    response = subprocess.run(
        [args.lean, "--run", "ReceiptWork.lean"], cwd=Path(__file__).resolve().parent,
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
        if json.loads(row) != python:
            raise SystemExit(f"Receipt specification mismatch for {scenario}\nLean {row}\nPython {python}")
        transitions += len(scenario["actions"])
    print(f"Lean receipt proofs checked. Python agreed on {len(fixtures)} cases and {transitions} transitions.")


if __name__ == "__main__":
    main()
