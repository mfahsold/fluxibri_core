"""Compare the Lean admission specification with the Rust Powergate policy."""

import argparse
from itertools import product
import json
from pathlib import Path
import subprocess

from fluxibri.calibration import route_tier
from fluxibri.gate_config import Policy, eval_policy_batch
from harness.conversation import pack


def cases():
    # Integer units in Lean, quarter watts / sixteenth euros in Powergate.
    # These values and the plant arithmetic are exact in binary floating point.
    green_grid_variants = (
        (False, None, None, None),
        (False, 90, 50, -1),
        (True, None, None, None),
        (True, None, 50, None),
        (True, 74, None, None),
        (True, 75, None, None),
        (True, 90, 150, None),
        (True, 90, 151, None),
        (True, None, None, 1),
        (True, None, None, 2),
        (True, None, 150, -1),
        (True, None, 151, -1),
    )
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
            gp = {"allowGreenGrid": False, "minRenewablePct": 75, "maxCo2": 150, "maxPrice": 1}
            gs = {"renewablePct": None, "co2": None, "surplusPrice": None}
            policy = Policy(small_threshold_w=small, large_threshold_w=large,
                            batch_threshold_w=batch, vision_min_surplus_w=vision,
                            voice_min_surplus_w=voice, voice_draw_w=voice_draw,
                            reserve_w=100, cheap_price_eur_kwh=0.125, allow_cheap_grid=opt_in,
                            allow_green_grid=False, green_grid_min_renewable_pct=75.0,
                            green_grid_max_co2_g_kwh=150.0, green_grid_max_price_eur_kwh=1 / 16)
            signals = {"pv_w": 530 + surplus / 4, "load_w": 360.0, "battery_charge_w": 70.0,
                       "battery_soc": 70.0 if battery else 69.0, "price_eur_kwh": price}
            yield ({"thresholds": thresholds, "surplus": surplus, "battery": battery,
                    "greenGridPolicy": gp, "greenGridSignal": gs,
                    "tariff": cheap, "stale": False}, signals, policy.to_dict(), False)
        for surplus, (allow_gg, ren, co2, sprice_16), stale in product(
            (-800, 4 * small - 1, 4 * small, 4 * batch),
            green_grid_variants,
            (False, True),
        ):
            gp = {"allowGreenGrid": allow_gg, "minRenewablePct": 75, "maxCo2": 150, "maxPrice": 1}
            gs = {"renewablePct": ren, "co2": co2, "surplusPrice": sprice_16}
            policy = Policy(small_threshold_w=small, large_threshold_w=large,
                            batch_threshold_w=batch, vision_min_surplus_w=vision,
                            voice_min_surplus_w=voice, voice_draw_w=voice_draw,
                            reserve_w=100, cheap_price_eur_kwh=0.125, allow_cheap_grid=False,
                            allow_green_grid=allow_gg, green_grid_min_renewable_pct=75.0,
                            green_grid_max_co2_g_kwh=150.0, green_grid_max_price_eur_kwh=1 / 16)
            signals = {
                "pv_w": 530 + surplus / 4, "load_w": 360.0, "battery_charge_w": 70.0,
                "battery_soc": 20.0, "price_eur_kwh": None,
                "grid_renewable_pct": float(ren) if ren is not None else None,
                "grid_co2_g_kwh": float(co2) if co2 is not None else None,
                "surplus_price_eur_kwh": sprice_16 / 16 if sprice_16 is not None else None,
            }
            yield ({"thresholds": thresholds, "surplus": surplus, "battery": False,
                    "greenGridPolicy": gp, "greenGridSignal": gs,
                    "tariff": False, "stale": stale}, signals, policy.to_dict(), stale)


def evaluate_admission_cases():
    raw_cases = list(cases())
    eval_inputs = [
        {"signals": signals, "policy": policy, "stale": stale}
        for _item, signals, policy, stale in raw_cases
    ]
    results = eval_policy_batch(eval_inputs, timeout=60.0)
    admission = []
    for (item, _signals, _policy, _stale), res in zip(raw_cases, results):
        if not res.get("ok"):
            raise SystemExit(f"Rust policy evaluation failed for {item}: {res}")
        rank = res["rank"]
        if any(v < 0 for v in rank):
            raise SystemExit(f"Unexpected rank vector {rank} for {item}")
        admission.append((item, rank))
    return admission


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
    parser.add_argument("--rust-only", action="store_true",
                        help="evaluate all cases through Rust fluxibri-gate without invoking Lean")
    args = parser.parse_args()
    admission = evaluate_admission_cases()
    harness = list(harness_cases())
    if args.rust_only:
        print(f"Rust policy batch ok ({len(admission)} admission cases, {len(harness)} harness cases).")
        return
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
    for row, (item, rust_out) in zip(lines, fixtures):
        lean = json.loads(row)
        if lean != rust_out:
            raise SystemExit(f"Specification mismatch for {item}: Lean {lean}, Rust {rust_out}")
    print(f"Lean proofs checked. Rust Powergate agreed on {len(admission)} admission cases "
          f"and {len(harness)} routing and context cases.")


if __name__ == "__main__":
    main()
