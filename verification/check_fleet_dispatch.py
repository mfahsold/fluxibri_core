"""Compare the Lean dynamic fleet dispatch specification with Rust Powergate."""

from __future__ import annotations

import argparse
from itertools import product
import json
from pathlib import Path
import random
import subprocess

from fluxibri.gate_config import eval_fleet_batch


def _worker(
    *,
    id: int,
    host_group: int,
    capability_ok: bool = True,
    online: bool = True,
    active_slots: int = 0,
    max_slots: int = 1,
    draw_w: int = 0,
    additional_w: int = 0,
    on_demand: bool = False,
    backend_running: bool = False,
    host_image_busy: bool = False,
    host_voice_yield: bool = False,
    host_any_busy: bool = False,
    quality_rank: int = 0,
    latency_bucket: int = 0,
) -> dict:
    return {
        "id": id,
        "hostGroup": host_group,
        "capabilityOk": capability_ok,
        "online": online,
        "activeSlots": active_slots,
        "maxSlots": max_slots,
        "drawW": draw_w,
        "additionalW": additional_w,
        "onDemand": on_demand,
        "backendRunning": backend_running,
        "hostImageBusy": host_image_busy,
        "hostVoiceYield": host_voice_yield,
        "hostAnyBusy": host_any_busy,
        "qualityRank": quality_rank,
        "latencyBucket": latency_bucket,
    }


def _request(
    *,
    is_image: bool = False,
    metered: bool = False,
    single: bool = False,
    available_w: int = 0,
    reserved_w: int = 0,
    any_active: bool = False,
    ordered: bool = False,
) -> dict:
    return {
        "isImage": is_image,
        "metered": metered,
        "single": single,
        "availableW": available_w,
        "reservedW": reserved_w,
        "anyActive": any_active,
        "ordered": ordered,
    }


def cases():
    # 1. Structured 5-node heterogeneous fleet scenarios (Mac, T14s, Jetson, Pi1, Pi2)
    #    exercising dynamic joins, drops, voice-yield, image exclusivity, on-demand spill,
    #    latency shifts, and metered power limits.
    base_fleet = [
        (0, 0, 0, 2, 140, 140, False, 0, 0),
        (1, 1, 0, 1, 140, 140, False, 1, 1),
        (2, 0, 0, 1, 140, 0, False, 2, 1),
        (3, 2, 0, 2, 80, 80, False, 3, 0),
        (4, 3, 0, 1, 108, 108, True, 4, 2),
        (5, 4, 0, 1, 108, 108, True, 5, 2),
    ]

    for ordered, metered, single, is_image, voice_pi1, mac_img in product(
            (False, True), (False, True), (False, True), (False, True), (False, True), (False, True)):
        workers = [
            _worker(
                id=wid,
                host_group=hg,
                capability_ok=True,
                online=True,
                active_slots=active,
                max_slots=max_slots,
                draw_w=draw_w,
                additional_w=additional_w,
                on_demand=on_demand,
                backend_running=(not on_demand) or (wid == 4 and voice_pi1),
                host_image_busy=(mac_img and hg == 0),
                host_voice_yield=(voice_pi1 and hg == 4),
                host_any_busy=(mac_img and hg == 0) or (voice_pi1 and hg == 4),
                quality_rank=qrank,
                latency_bucket=lbucket,
            )
            for wid, hg, active, max_slots, draw_w, additional_w, on_demand, qrank, lbucket in base_fleet
        ]
        req = _request(
            is_image=is_image,
            metered=metered,
            single=single,
            available_w=320,
            reserved_w=120,
            any_active=mac_img or voice_pi1,
            ordered=ordered,
        )
        yield {"request": req, "workers": workers, "maxCap": 8, "includeOnDemand": True}
        yield {"request": req, "workers": workers, "maxCap": 8, "includeOnDemand": False}

    # 2. Deterministic randomized dynamic fleet topologies (0..8 nodes joining/dropping).
    rng = random.Random(20261221)
    for _ in range(400):
        count = rng.randint(0, 8)
        workers = []
        for idx in range(count):
            max_slots = rng.choice([0, 1, 1, 2, 3])
            active = 0 if max_slots == 0 else rng.randint(0, max_slots)
            draw = rng.choice([20, 60, 80, 108, 140, 200])
            additional = 0 if active > 0 else rng.choice([0, draw])
            img_busy = rng.random() < 0.15
            voice_yield = rng.random() < 0.2
            workers.append(_worker(
                id=idx,
                host_group=rng.randint(0, 5),
                capability_ok=rng.random() > 0.1,
                online=rng.random() > 0.2,
                active_slots=active,
                max_slots=max_slots,
                draw_w=draw,
                additional_w=additional,
                on_demand=rng.random() < 0.35,
                backend_running=rng.random() < 0.5,
                host_image_busy=img_busy,
                host_voice_yield=voice_yield,
                host_any_busy=img_busy or voice_yield or active > 0 or rng.random() < 0.15,
                quality_rank=rng.randint(0, 6),
                latency_bucket=rng.randint(0, 4),
            ))
        req = _request(
            is_image=rng.random() < 0.15,
            metered=rng.random() < 0.6,
            single=rng.random() < 0.2,
            available_w=rng.choice([0, 100, 220, 400, 900]),
            reserved_w=rng.choice([0, 80, 160, 300]),
            any_active=rng.random() < 0.4,
            ordered=rng.random() < 0.5,
        )
        yield {
            "request": req,
            "workers": workers,
            "maxCap": rng.choice([0, 1, 4, 8, 16]),
            "includeOnDemand": rng.choice([True, False]),
        }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean", help="Lean executable")
    parser.add_argument("--rust-only", action="store_true",
                        help="evaluate all cases through Rust fluxibri-gate without invoking Lean")
    args = parser.parse_args()
    fixtures = list(cases())
    rust_rows = eval_fleet_batch(fixtures, timeout=60.0)
    if args.rust_only:
        for item, res in zip(fixtures, rust_rows):
            if res["selected"] is not None:
                ids = {w["id"] for w in item["workers"]}
                if res["selected"] not in ids:
                    raise SystemExit(f"Rust selected invalid worker {res['selected']} for {item}")
            if not (0 <= res["autoWorkers"] <= item["maxCap"]):
                raise SystemExit(f"Rust autoWorkers out of bounds {res} for {item}")
        print(f"Rust fleet dispatch batch ok ({len(fixtures)} dynamic multi-node cases).")
        return
    payload = "".join(json.dumps(item) + "\n" for item in fixtures)
    response = subprocess.run(
        [args.lean, "--error=warning", "--run", "FleetDispatch.lean"],
        cwd=Path(__file__).resolve().parent,
        input=payload,
        stdout=subprocess.PIPE,
        text=True,
        timeout=120,
        check=False,
    )
    if response.returncode:
        raise SystemExit(response.stdout or response.returncode)
    rows = response.stdout.splitlines()
    if len(rows) != len(fixtures):
        raise SystemExit(f"Lean returned {len(rows)} rows for {len(fixtures)} cases")
    for row, item, rust_out in zip(rows, fixtures, rust_rows):
        lean_out = json.loads(row)
        if lean_out != rust_out:
            raise SystemExit(
                f"FleetDispatch specification mismatch!\n"
                f"Input: {item}\nLean: {lean_out}\nRust: {rust_out}"
            )
    print(f"Lean fleet dispatch proofs checked. Rust Powergate agreed on {len(fixtures)} dynamic multi-node cases.")


if __name__ == "__main__":
    main()
