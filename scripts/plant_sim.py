#!/usr/bin/env python3
"""Synthetic balcony plant that behaves like a real one.

fake_plant.py answers "what does the gate do at these fixed numbers". This
answers the harder question: "what does the gate do across a day" — the
morning ramp, a front passing at 11:40, the kettle at breakfast, the battery
filling to its target so surplus finally spills, the evening collapse. The
model is deliberately simple but honest about the shapes:

  PV         clear-sky bell between sunrise and sunset, multiplied by an
             Ornstein-Uhlenbeck cloud factor (mean 1, quick gusts, slow
             recovery), plus an optional scheduled front (deep, sustained)
  load       base load + morning/evening profile + random appliance events
             (kettle 1.8 kW for minutes, dishwasher 1 kW for an hour)
  battery    usable kWh, charge cap in W, charge decays near full and stops
             at the target SOC; discharge reduces the exporter's reported
             load. AC conversion losses are included in offline runs.
  price      day/night shape with a midday dip

Standard library only. Time is accelerated (--speed) deterministically;
everything is driven by --seed so a scenario test is reproducible.

    python3 scripts/plant_sim.py --port 9123 --speed 1800
    curl localhost:9123/energy
    curl localhost:9123/clock        # where the simulated day is

    python3 scripts/plant_sim.py --replay --scenario transitions --details
    python3 scripts/plant_sim.py --closed-loop --peak-pv 1500 --days 2

Endpoints match the exporter contract (docs/power-signals.md):
    GET /energy   {"pv_w", "load_w", "battery_soc", "battery_charge_w",
                   "price_eur_kwh"}
"""

from __future__ import annotations

import argparse
from collections import Counter
from dataclasses import asdict, dataclass
import json
import math
from pathlib import Path
import random
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from socketserver import TCPServer

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.gate_config import (  # noqa: E402
    DEFAULTS, Decision, Policy, PolicyEvaluator, eval_policy_batch,
)


class _BoundHTTPServer(ThreadingHTTPServer):
    allow_reuse_address = True

    def server_bind(self):
        TCPServer.server_bind(self)
        self.server_name, self.server_port = self.server_address[:2]


def _finite_number(raw):
    if isinstance(raw, bool):
        raise ValueError("boolean is not a measurement")
    try:
        value = float(raw)
    except (TypeError, ValueError, OverflowError) as exc:
        raise ValueError("expected a finite number") from exc
    if not math.isfinite(value):
        raise ValueError("expected a finite number")
    return value


DAY_S = 24 * 3600
DEFAULT_STEP_S = 30


def clamp(value, low, high):
    return max(low, min(high, value))


@dataclass(frozen=True)
class Flow:
    """Interval-average AC power and the change in stored battery energy."""

    pv_w: float
    house_w: float
    inference_w: float
    charge_w: float
    discharge_w: float
    grid_import_w: float
    grid_export_w: float
    stored_delta_wh: float


class Plant:
    """One simulated household, stepping forward in simulated seconds."""

    def __init__(self, seed=7, peak_pv_w=800.0, sunrise_h=7.0, sunset_h=19.0,
                 base_load_w=90.0, battery_kwh=2.56, battery_max_in_w=800.0,
                 battery_target_soc=85.0, battery_floor_soc=5.0,
                 cloud_sigma=0.35, cloud_tau_s=600.0, front_at_h=None,
                 front_w=0.12, front_dur_s=3000.0, price_base=0.32,
                 battery_max_out_w=600.0, charge_efficiency=1.0,
                 discharge_efficiency=1.0):
        self.rng = random.Random(seed)
        self.peak_pv_w = peak_pv_w
        self.sunrise = sunrise_h * 3600
        self.sunset = sunset_h * 3600
        self.base_load_w = base_load_w
        self.battery_cap_wh = battery_kwh * 1000.0
        self.battery_max_in_w = battery_max_in_w
        self.battery_max_out_w = battery_max_out_w
        self.charge_efficiency = charge_efficiency
        self.discharge_efficiency = discharge_efficiency
        self.battery_target_soc = battery_target_soc
        self.battery_floor_soc = battery_floor_soc
        self.cloud_sigma = cloud_sigma
        self.cloud_tau_s = cloud_tau_s
        self.front_at_h = None if front_at_h is None else front_at_h * 3600
        self.front_w = front_w
        self.front_dur_s = front_dur_s
        self.price_base = price_base

        self.t = 0.0                      # simulated seconds since 00:00
        self.day = 0
        self.cloud = 1.0                  # OU state, mean 1
        self.soc_wh = 0.30 * self.battery_cap_wh
        self.pv_w = 0.0
        self.load_w = base_load_w
        self.house_w = base_load_w
        self.charge_w = 0.0
        self._plan_day()

    # ---------------------------------------------------------------- day

    def _plan_day(self):
        """Appliance events spread over the day at plausible times."""
        rng = self.rng
        self.events = [
            (7 * 3600 + 3 * 60, 180, rng.uniform(1700, 2200)),  # kettle
            (7 * 3600 + 8 * 60, 600, rng.uniform(300, 600)),    # breakfast
            (12 * 3600 + 15 * 60, 3600, 1000),                 # dishwasher
            (18 * 3600 + 30 * 60, 900, rng.uniform(400, 900)),  # cooking
            (19 * 3600 + 5 * 60, 180, rng.uniform(1700, 2200)),  # kettle
            (21 * 3600, 2400, rng.uniform(60, 120)),            # TV
        ]

    def clear_sky_w(self, t):
        if not (self.sunrise < t < self.sunset):
            return 0.0
        x = (t - self.sunrise) / (self.sunset - self.sunrise)
        return self.peak_pv_w * math.sin(math.pi * x)

    def cloud_factor(self, dt):
        """Ornstein-Uhlenbeck around 1, clamped to what sun through cloud means."""
        theta = dt / self.cloud_tau_s
        self.cloud += -theta * (self.cloud - 1.0) \
            + self.cloud_sigma * math.sqrt(2 * theta) * self.rng.gauss(0, 1)
        self.cloud = clamp(self.cloud, 0.05, 1.02)
        return self.cloud

    def advance_weather_and_load(self, dt):
        days, self.t = divmod(self.t + dt, DAY_S)
        for _ in range(int(days)):
            self.day += 1
            self._plan_day()
        sky = self.clear_sky_w(self.t)
        factor = self.cloud_factor(dt)
        if self.front_at_h is not None:
            d = abs(self.t - self.front_at_h)
            if d < self.front_dur_s / 2:
                # a front is not noise: a wide, deep, sustained drop
                w = (1 - d / (self.front_dur_s / 2))
                factor = min(factor, 1 - w * (1 - self.front_w))
        self.pv_w = max(0.0, sky * factor)

        profile = 0.0
        if 6 * 3600 < self.t < 9 * 3600:
            profile += 60
        elif 17 * 3600 < self.t < 22 * 3600:
            profile += 90
        appliances_w = sum(watts for start, duration, watts in self.events
                           if start <= self.t < start + duration)
        self.house_w = max(0.0, self.base_load_w + profile + appliances_w
                           + self.rng.uniform(-15, 15))

    def dispatch(self, dt, inference_w=0.0):
        """Allocate one interval's power without changing the battery."""
        hours = dt / 3600.0
        net = self.pv_w - self.house_w - inference_w
        charge_w = discharge_w = 0.0
        if net > 0:
            headroom_wh = max(0.0, self.battery_target_soc * self.battery_cap_wh / 100
                              - self.soc_wh)
            taper = 1.0
            if self.soc_wh > 0.8 * self.battery_cap_wh:
                taper = clamp(headroom_wh / (0.2 * self.battery_cap_wh), 0.0, 1.0)
            rate_w = headroom_wh / (hours * self.charge_efficiency)
            charge_w = min(net, self.battery_max_in_w * taper, rate_w)
        elif net < 0:
            stored_wh = max(0.0, self.soc_wh
                            - self.battery_floor_soc * self.battery_cap_wh / 100)
            rate_w = stored_wh * self.discharge_efficiency / hours
            discharge_w = min(-net, self.battery_max_out_w, rate_w)
        grid_w = -net + charge_w - discharge_w
        delta_wh = hours * (charge_w * self.charge_efficiency
                            - discharge_w / self.discharge_efficiency)
        return Flow(self.pv_w, self.house_w, inference_w, charge_w, discharge_w,
                    max(0.0, grid_w), max(0.0, -grid_w), delta_wh)

    def apply(self, flow):
        self.load_w = flow.house_w + flow.inference_w - flow.discharge_w
        self.charge_w = flow.charge_w
        self.soc_wh = clamp(self.soc_wh + flow.stored_delta_wh, 0, self.battery_cap_wh)

    def step(self, dt):
        if dt > 0:
            self.advance_weather_and_load(dt)
            self.apply(self.dispatch(dt))

    def price(self):
        day = self.t / DAY_S
        dip = 0.12 if 11 * 3600 < self.t < 15 * 3600 else 0.0
        return round(self.price_base - dip + 0.04 * math.sin(2 * math.pi * day), 4)

    def reading(self, load_w, charge_w):
        return {
            "pv_w": round(self.pv_w, 1),
            "load_w": round(load_w, 1),
            "battery_soc": round(100 * self.soc_wh / self.battery_cap_wh, 1),
            "battery_charge_w": round(charge_w, 1),
            "price_eur_kwh": self.price(),
        }

    def snapshot(self):
        return {**self.reading(self.load_w, self.charge_w), "sim_clock_s": round(self.t),
                "cloud_factor": round(self.cloud, 3), "source": "simulated"}


# Each tuple covers one tick: PV W, base household W, and exporter reachability.
TRANSITIONS = (
    (0, 100, True),
    (2000, 100, True),  # brief surplus window
    (200, 100, True),   # passing cloud
    (2000, 2450, True), # appliance start
    (2000, 100, True),
    (2000, 100, False), # exporter unavailable while PV keeps producing
    (2000, 100, False),
    (2000, 100, True),  # exporter recovery
    (0, 100, True),
)

POWER_FIELDS = ("pv_w", "house_w", "inference_w", "charge_w", "discharge_w",
                "grid_import_w", "grid_export_w")


class PolicyReplay:
    """Evaluate the same policy for each probe via `fluxibri-gate --eval-policy`."""

    def __init__(self, policy, job_class, max_age_s):
        self.policy = policy if isinstance(policy, Policy) else Policy(**policy)
        self._policy_dict = self.policy.to_dict()
        self.job_class = job_class
        self.max_age_s = max_age_s
        self.probed_at = -1.0
        self.sampled_at = None
        self.signal = {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 0.0,
                       "battery_charge_w": 0.0, "price_eur_kwh": None}
        self.last_surplus_w = -120.0 - self.policy.reserve_w
        self.invalid = False
        self._evaluator = PolicyEvaluator()

    def close(self):
        self._evaluator.close()

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        self.close()

    @staticmethod
    def _decision(raw):
        return Decision(
            allowed=bool(raw["allowed"]),
            tier=str(raw["tier"]),
            model=str(raw["model"]),
            max_tokens=int(raw["max_tokens"]),
            reason=str(raw["reason"]),
            retry_after_s=int(raw["retry_after_s"]),
            surplus_w=float(raw["surplus_w"]),
            seconds=int(raw.get("seconds") or 0),
            job_class=str(raw.get("job_class") or "interactive"),
        )

    def evaluate(self, at_s, reading):
        if at_s <= self.probed_at:
            raise ValueError("trace times must increase strictly")
        self.probed_at = at_s
        fresh_result = None
        if reading is not None:
            res = self._evaluator.evaluate({
                "payload": reading,
                "policy": self._policy_dict,
                "job_class": self.job_class,
                "stale": False,
            })
            if not res.get("ok"):
                self.invalid = True
            else:
                sampled = res.get("sample_timestamp")
                sampled = at_s if sampled is None else sampled
                surplus = res.get("surplus_w")
                if (not 0 <= at_s - sampled <= self.max_age_s
                        or (self.sampled_at is not None and sampled < self.sampled_at)
                        or surplus is None or not math.isfinite(surplus)):
                    self.invalid = True
                else:
                    self.signal = res["signals"]
                    self.sampled_at = sampled
                    self.last_surplus_w = float(surplus)
                    self.invalid = False
                    fresh_result = res
        stale = (self.invalid or self.sampled_at is None
                 or at_s - self.sampled_at > self.max_age_s)
        if fresh_result is not None and not stale:
            return self._decision(fresh_result["decision"])
        res = self._evaluator.evaluate({
            "signals": self.signal,
            "policy": self._policy_dict,
            "job_class": self.job_class,
            "stale": stale,
        })
        self.last_surplus_w = float(res["surplus_w"])
        return self._decision(res["decision"])


def read_trace(lines):
    """Read one request probe per line; a null reading represents an outage."""
    for number, line in enumerate(lines, start=1):
        if not line.strip():
            continue
        try:
            item = json.loads(line)
            at_s = _finite_number(item["at_s"])
            if at_s < 0:
                raise ValueError("at_s must be nonnegative")
            yield at_s, item["signals"]
        except (ValueError, KeyError, TypeError) as exc:
            raise ValueError(f"trace line {number}: expected at_s and signals: {exc}") from exc


class Results:
    def __init__(self, details):
        self.probes = self.allowed = 0
        self.denied = Counter()
        self.records = [] if details else None

    def observe(self, at_s, decision, **extra):
        self.probes += 1
        self.allowed += decision.allowed
        if not decision.allowed:
            self.denied[decision.reason] += 1
        if self.records is not None:
            self.records.append({"at_s": at_s, "allowed": decision.allowed,
                                 "tier": decision.tier, "reason": decision.reason,
                                 "surplus_w": decision.surplus_w, **extra})

    def report(self, **extra):
        summary = {"probes": self.probes, "policy_allowed": self.allowed,
                   "policy_denials": dict(self.denied), **extra}
        if self.records is not None:
            summary["trace"] = self.records
        return summary


def simulate(plant, probe, results, *, ticks, step_s, transitions=False,
             run_s=None, inference_w=0.0):
    """Propagate battery charge and household demand through a fixed workload."""
    active_until = 0
    started = completed = 0
    dispatch_blocks = Counter()
    initial_wh = plant.soc_wh
    totals = dict.fromkeys(POWER_FIELDS, 0.0)
    closed_loop = run_s is not None
    for tick in range(ticks):
        at_s = tick * step_s
        if transitions:
            plant.pv_w, plant.house_w, exporter_up = TRANSITIONS[tick]
        else:
            plant.advance_weather_and_load(step_s if tick else 0)
            exporter_up = True

        running = at_s < active_until
        flow = plant.dispatch(step_s, inference_w if running else 0.0)
        reading = None
        if exporter_up:
            reading = plant.reading(flow.house_w + flow.inference_w - flow.discharge_w,
                                    flow.charge_w)
        decision = probe.evaluate(at_s, reading)
        if not closed_loop:
            plant.apply(flow)
            results.observe(at_s, decision, signals=reading)
            continue

        available_w = probe.last_surplus_w
        single = decision.tier == "small" and available_w < probe.policy.small_threshold_w
        if running:
            dispatch = "busy"
        elif not decision.allowed:
            dispatch = "policy"
        elif not single and available_w < inference_w:
            dispatch = "draw exceeds surplus"
        else:
            dispatch = "started"
            active_until = at_s + run_s
            started += 1
            flow = plant.dispatch(step_s, inference_w)
        if dispatch != "started":
            dispatch_blocks[dispatch] += 1
        plant.apply(flow)
        if at_s + step_s == active_until:
            completed += 1
        for field in POWER_FIELDS:
            totals[field] += getattr(flow, field) * step_s / 3600
        results.observe(at_s, decision, signals=reading, dispatch=dispatch,
                        flow=asdict(flow) if results.records is not None else None)

    if not closed_loop:
        return results.report(mode="trace-replay", source="synthetic", step_s=step_s)
    pv, house, inference, charge, discharge, grid_in, grid_out = (
        totals[field] for field in POWER_FIELDS
    )
    stored_delta = plant.soc_wh - initial_wh
    loss = (charge * (1 - plant.charge_efficiency)
            + discharge * (1 / plant.discharge_efficiency - 1))
    energy = {field.removesuffix("_w") + "_wh": value for field, value in totals.items()}
    energy.update(battery_delta_wh=stored_delta, battery_loss_wh=loss,
                  battery_balance_error_wh=charge - discharge - stored_delta - loss,
                  ac_balance_error_wh=pv + discharge + grid_in - house - inference - charge - grid_out)
    return results.report(mode="closed-loop", step_s=step_s, inference_draw_w=inference_w,
                          inference_duration_s=run_s, starts=started, completions=completed,
                          dispatch_blocks=dict(dispatch_blocks),
                          initial_soc=round(initial_wh * 100 / plant.battery_cap_wh, 3),
                          final_soc=round(plant.soc_wh * 100 / plant.battery_cap_wh, 3),
                          energy_wh={key: round(value, 6) or 0.0 for key, value in energy.items()})


STATE = {"plant": None, "lock": threading.Lock()}


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def _json(self, body, status=200):
        blob = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        self.end_headers()
        self.wfile.write(blob)

    def do_GET(self):
        with STATE["lock"]:
            plant = STATE["plant"]
            if self.path == "/energy":
                return self._json(plant.snapshot())
            if self.path == "/clock":
                return self._json({"sim_clock_s": plant.t})
        self._json({"error": "unknown path"}, 404)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--port", type=int, default=9123)
    parser.add_argument("--bind", default="127.0.0.1")
    parser.add_argument("--speed", type=float, default=1.0,
                        help="simulated seconds per real second (1800 = a day in 48 s)")
    parser.add_argument("--seed", type=int, default=7)
    parser.add_argument("--start-hour", type=float, default=0.0,
                        help="begin the simulated day here (0-24)")
    parser.add_argument("--peak-pv", type=float, default=800.0)
    parser.add_argument("--front-at", type=float, default=None,
                        help="hour of a passing cloud front (deep, sustained)")
    parser.add_argument("--front-dur", type=float, default=3000.0,
                        help="length of the front in simulated seconds")
    parser.add_argument("--start-soc", type=float, default=30.0,
                        help="battery state of charge at the start, percent")
    parser.add_argument("--calibrate", action="store_true",
                        help="print a table of the day and exit (no server)")
    experiments = parser.add_mutually_exclusive_group()
    experiments.add_argument("--replay", action="store_true",
                             help="evaluate text policy against a trace without serving HTTP")
    experiments.add_argument("--closed-loop", action="store_true",
                             help="apply an admitted synthetic worker's draw to the plant")
    parser.add_argument("--trace", type=Path, help="read probes from JSONL with --replay")
    parser.add_argument("--scenario", choices=("transitions",),
                        help="simulate nine ticks of surplus, cloud, load and exporter failure")
    parser.add_argument("--days", type=int, default=1, help="number of days in the synthetic trace")
    parser.add_argument("--step-seconds", type=int, default=DEFAULT_STEP_S)
    parser.add_argument("--inference-w", type=float, default=40.0)
    parser.add_argument("--inference-seconds", type=int,
                        help="synthetic request length, a positive multiple of the step (default: one step)")
    parser.add_argument("--charge-efficiency", type=float, default=0.95)
    parser.add_argument("--discharge-efficiency", type=float, default=0.95)
    parser.add_argument("--job-class", choices=("interactive", "background"), default="background")
    parser.add_argument("--stale-seconds", type=float, default=float(DEFAULTS["ENERGY_STALE_MAX"]))
    parser.add_argument("--policy", help="Powergate policy JSON (default: built-in policy)")
    parser.add_argument("--details", action="store_true", help="include each probe in the offline JSON")
    args = parser.parse_args(argv)

    offline = args.replay or args.closed_loop
    if args.trace and (not args.replay or args.scenario):
        parser.error("--trace requires --replay and cannot be combined with --scenario")
    if args.scenario and not offline:
        parser.error("--scenario requires --replay or --closed-loop")
    if offline and args.calibrate:
        parser.error("--calibrate cannot be combined with an offline experiment")
    if not (math.isfinite(args.speed) and args.speed >= 0 and
            math.isfinite(args.peak_pv) and args.peak_pv >= 0 and
            0 <= args.start_hour <= 24 and 0 <= args.start_soc <= 100 and
            (args.front_at is None or 0 <= args.front_at <= 24) and
            math.isfinite(args.front_dur) and args.front_dur >= 0):
        parser.error("invalid plant parameters")
    plant = Plant(seed=args.seed, peak_pv_w=args.peak_pv, front_at_h=args.front_at,
                  front_dur_s=args.front_dur,
                  charge_efficiency=args.charge_efficiency if offline else 1.0,
                  discharge_efficiency=args.discharge_efficiency if offline else 1.0)
    plant.t = args.start_hour * 3600
    plant.soc_wh = args.start_soc / 100 * plant.battery_cap_wh
    if offline:
        run_s = args.step_seconds if args.inference_seconds is None else args.inference_seconds
        if (args.days < 1 or args.step_seconds < 1 or DAY_S % args.step_seconds
                or run_s < 1 or run_s % args.step_seconds
                or not math.isfinite(args.inference_w) or args.inference_w < 0
                or not math.isfinite(args.stale_seconds) or args.stale_seconds < 0
                or not 0 < args.charge_efficiency <= 1 or not 0 < args.discharge_efficiency <= 1):
            parser.error("invalid experiment parameters; the step must divide a day and the inference duration")
        try:
            if args.policy:
                checked = eval_policy_batch([{"policy_json": args.policy, "signals": {}}])[0]
                if not checked.get("ok"):
                    raise ValueError("; ".join(checked.get("problems") or ["invalid policy"]))
                policy = Policy(**checked["policy"])
            else:
                policy = Policy()
            with PolicyReplay(policy, args.job_class, args.stale_seconds) as probe:
                results = Results(args.details)
                if args.trace:
                    with args.trace.open(encoding="utf-8") as handle:
                        for at_s, reading in read_trace(handle):
                            results.observe(at_s, probe.evaluate(at_s, reading), signals=reading)
                    summary = results.report(mode="trace-replay", source="file")
                else:
                    ticks = len(TRANSITIONS) if args.scenario else args.days * DAY_S // args.step_seconds
                    summary = simulate(plant, probe, results, ticks=ticks, step_s=args.step_seconds,
                                       transitions=bool(args.scenario), inference_w=args.inference_w,
                                       run_s=run_s if args.closed_loop else None)
            print(json.dumps({"job_class": args.job_class, **summary}, indent=2))
        except (OSError, ValueError, RuntimeError) as exc:
            parser.error(str(exc))
        return 0

    for _ in range(4):
        plant.step(60)  # settle the OU cloud factor before the first answer
    STATE["plant"] = plant

    if args.calibrate:
        print("hour    pv   load  charge   soc   surplus")
        for hour in range(24):
            while plant.t < hour * 3600:
                plant.step(30)
            snap = plant.snapshot()
            surplus = snap["pv_w"] - snap["load_w"] - snap["battery_charge_w"]
            print("%02d:00  %5.0f  %5.0f   %5.0f  %5.1f   %6.0f"
                  % (hour, snap["pv_w"], snap["load_w"], snap["battery_charge_w"],
                     snap["battery_soc"], surplus))
        return 0

    def ticker():
        dt = args.speed / 4  # four simulated updates per real second
        while True:
            with STATE["lock"]:
                plant.step(dt)
            time.sleep(0.25)

    threading.Thread(target=ticker, daemon=True).start()
    server = _BoundHTTPServer((args.bind, args.port), Handler)
    banner = "frozen" if args.speed == 0 else "a day in %.0f s" % (86400 / args.speed)
    print("[plant-sim] %s:%d speed %gx seed %d (%s)"
          % (args.bind, args.port, args.speed, args.seed, banner),
          flush=True)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
