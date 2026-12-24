"""Compare the Lean dynamic fleet dispatch specification with Python."""

from __future__ import annotations

import argparse
from itertools import product
import json
from pathlib import Path
import random
import subprocess

from powergate.fleet_scheduler import (
    DispatchRequest,
    Worker,
    auto_concurrency,
    select_worker,
)


def _worker_json(w: Worker) -> dict:
    return {
        "id": w.id,
        "hostGroup": w.host_group,
        "capabilityOk": w.capability_ok,
        "online": w.online,
        "activeSlots": w.active_slots,
        "maxSlots": w.max_slots,
        "drawW": w.draw_w,
        "additionalW": w.additional_w,
        "onDemand": w.on_demand,
        "backendRunning": w.backend_running,
        "hostImageBusy": w.host_image_busy,
        "hostVoiceYield": w.host_voice_yield,
        "hostAnyBusy": w.host_any_busy,
        "qualityRank": w.quality_rank,
        "latencyBucket": w.latency_bucket,
    }


def _request_json(r: DispatchRequest) -> dict:
    return {
        "isImage": r.is_image,
        "metered": r.metered,
        "single": r.single,
        "availableW": r.available_w,
        "reservedW": r.reserved_w,
        "anyActive": r.any_active,
        "ordered": r.ordered,
    }


def cases():
    # 1. Structured 5-node heterogeneous fleet scenarios (Mac, T14s, Jetson, Pi1, Pi2)
    #    exercising dynamic joins, drops, voice-yield, image exclusivity, on-demand spill,
    #    latency shifts, and metered power limits.
    base_fleet = [
        Worker(id=0, host_group=0, active_slots=0, max_slots=2, draw_w=140, additional_w=140,
               on_demand=False, quality_rank=0, latency_bucket=0),
        Worker(id=1, host_group=1, active_slots=0, max_slots=1, draw_w=140, additional_w=140,
               on_demand=False, quality_rank=1, latency_bucket=1),
        Worker(id=2, host_group=0, active_slots=0, max_slots=1, draw_w=140, additional_w=0,
               on_demand=False, quality_rank=2, latency_bucket=1),
        Worker(id=3, host_group=2, active_slots=0, max_slots=2, draw_w=80, additional_w=80,
               on_demand=False, quality_rank=3, latency_bucket=0),
        Worker(id=4, host_group=3, active_slots=0, max_slots=1, draw_w=108, additional_w=108,
               on_demand=True, quality_rank=4, latency_bucket=2),
        Worker(id=5, host_group=4, active_slots=0, max_slots=1, draw_w=108, additional_w=108,
               on_demand=True, quality_rank=5, latency_bucket=2),
    ]

    for ordered, metered, single, is_image, voice_pi1, mac_img in product(
            (False, True), (False, True), (False, True), (False, True), (False, True), (False, True)):
        workers = [
            Worker(
                id=w.id,
                host_group=w.host_group,
                capability_ok=True,
                online=True,
                active_slots=w.active_slots,
                max_slots=w.max_slots,
                draw_w=w.draw_w,
                additional_w=w.additional_w,
                on_demand=w.on_demand,
                backend_running=(not w.on_demand) or (w.id == 4 and voice_pi1),
                host_image_busy=(mac_img and w.host_group == 0),
                host_voice_yield=(voice_pi1 and w.host_group == 4),
                host_any_busy=(mac_img and w.host_group == 0) or (voice_pi1 and w.host_group == 4),
                quality_rank=w.quality_rank,
                latency_bucket=w.latency_bucket,
            )
            for w in base_fleet
        ]
        req = DispatchRequest(
            is_image=is_image,
            metered=metered,
            single=single,
            available_w=320,
            reserved_w=120,
            any_active=mac_img or voice_pi1,
            ordered=ordered,
        )
        yield req, workers, 8, True
        yield req, workers, 8, False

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
            workers.append(Worker(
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
        req = DispatchRequest(
            is_image=rng.random() < 0.15,
            metered=rng.random() < 0.6,
            single=rng.random() < 0.2,
            available_w=rng.choice([0, 100, 220, 400, 900]),
            reserved_w=rng.choice([0, 80, 160, 300]),
            any_active=rng.random() < 0.4,
            ordered=rng.random() < 0.5,
        )
        yield req, workers, rng.choice([0, 1, 4, 8, 16]), rng.choice([True, False])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--lean", default="lean", help="Lean executable")
    args = parser.parse_args()
    fixtures = list(cases())
    payload = "".join(
        json.dumps({
            "request": _request_json(req),
            "workers": [_worker_json(w) for w in workers],
            "maxCap": max_cap,
            "includeOnDemand": include_od,
        }) + "\n"
        for req, workers, max_cap, include_od in fixtures
    )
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
    for row, (req, workers, max_cap, include_od) in zip(rows, fixtures):
        lean_out = json.loads(row)
        chosen = select_worker(req, workers)
        py_out = {
            "selected": chosen.id if chosen is not None else None,
            "autoWorkers": auto_concurrency(workers, max_cap, include_on_demand=include_od),
        }
        if lean_out != py_out:
            raise SystemExit(
                f"FleetDispatch specification mismatch!\n"
                f"Request: {req}\nWorkers: {workers}\nLean: {lean_out}\nPython: {py_out}"
            )
    print(f"Lean fleet dispatch proofs checked. Python agreed on {len(fixtures)} dynamic multi-node cases.")


if __name__ == "__main__":
    main()
