"""Compare the Lean admission specification with the Python policy."""

import argparse
from itertools import product
import json
from pathlib import Path
import subprocess

from fluxibri.calibration import route_tier
from harness.conversation import pack
from powergate.policy import Policy, Signals, decide, decide_vision, decide_voice


def cases():
    # Integer units in Lean, quarter watts in Python. These values and the
    # plant arithmetic are exactly representable in binary floating point.
    for small, large, batch, vision, voice, voice_draw in (
        (100, 450, 900, 150, 300, 20),
        (0, 0, 0, 0, 0, 0),
        (50, 50, 100, 20, 40, 60),
        (25, 100, 100, 500, 300, 300),
    ):
        thresholds = {"small": 4 * small, "large": 4 * large, "batch": 4 * batch,
                      "vision": 4 * vision, "voice": 4 * voice, "voiceDraw": 4 * voice_draw}
        surpluses = {bar + offset for bar in thresholds.values() for offset in (-1, 0, 1)}
        surpluses.update((-800, 0, 4800))
        tariffs = ((False, None, False), (False, 0.125, False), (True, None, False),
                   (True, 0.125, True), (True, 0.25, False))
        for surplus, battery, (opt_in, price, cheap) in product(sorted(surpluses),
                                                              (False, True), tariffs):
            policy = Policy(small_threshold_w=small, large_threshold_w=large,
                            batch_threshold_w=batch, vision_min_surplus_w=vision,
                            voice_min_surplus_w=voice, voice_draw_w=voice_draw,
                            reserve_w=100, cheap_price_eur_kwh=0.125, allow_cheap_grid=opt_in)
            signals = Signals(pv_w=530 + surplus / 4, load_w=360, battery_charge_w=70,
                              battery_soc=70 if battery else 69, price_eur_kwh=price)
            yield ({"thresholds": thresholds, "surplus": surplus, "battery": battery,
                    "tariff": cheap}, signals, policy)


def python_outcomes(signals, policy):
    grants = {(True, "small", policy.small_max_tokens): 1,
              (True, "large", policy.large_max_tokens): 2,
              (True, "large", policy.batch_max_tokens): 3,
              (False, "idle", 0): 0}
    text = [decide(signals, policy, job_class=kind) for kind in ("interactive", "background")]
    ranks = [grants[d.allowed, d.tier, d.max_tokens] for d in text]
    return ranks + [int(decide_vision(signals, policy).allowed),
                    int(decide_voice(signals, policy).allowed)]


def harness_cases():
    for floor, candidate, qualified, budget, lines in product(
        ("small", "large"), ("", "small", "large"), (False, True), range(9),
        ([], ["abcd"], ["abcdef", "ä", "x"], ["⌛", "€", "🪶", "ab"], ["aa", "bb", "cc"]),
    ):
        costs = [len(line.encode("utf-8")) for line in lines]
        yield ({"floorLarge": floor == "large", "candidateLarge": candidate == "large",
                "qualified": qualified, "budget": budget, "costs": costs},
               [int(route_tier(floor, candidate, qualified) == "large"),
                *(len(line.encode("utf-8")) for line in pack(lines, budget))])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean", help="Lean executable")
    args = parser.parse_args()
    admission = [(item, python_outcomes(signals, policy)) for item, signals, policy in cases()]
    harness = list(harness_cases())
    fixtures = admission + harness
    inputs = "".join(json.dumps(item) + "\n" for item, _ in fixtures)
    proof_dir = Path(__file__).resolve().parent
    result = subprocess.run([args.lean, "--error=warning", "--run", "Powergate.lean"],
                            cwd=proof_dir, input=inputs, text=True, stdout=subprocess.PIPE,
                            timeout=60)
    if result.returncode:
        raise SystemExit(result.stdout or result.returncode)
    lines = result.stdout.splitlines()
    if len(lines) != len(fixtures):
        raise SystemExit(f"Lean returned {len(lines)} rows for {len(fixtures)} cases")
    for row, (item, python) in zip(lines, fixtures):
        lean = json.loads(row)
        if lean != python:
            raise SystemExit(f"Specification mismatch for {item}: Lean {lean}, Python {python}")
    print(f"Lean proofs checked. Python agreed on {len(admission)} admission cases "
          f"and {len(harness)} routing and context cases.")


if __name__ == "__main__":
    main()
