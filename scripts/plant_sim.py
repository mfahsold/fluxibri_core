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
             at the target SOC (balcony storage behaviour: the surplus that
             the battery refuses is what the gate may sell to inference);
             discharges to the house at night, reported as load_w already
             reduced (what a grid-side sensor sees), never as negative
             charge in the snapshot
  price      day/night shape with a midday dip

Standard library only. Time is accelerated (--speed) deterministically;
everything is driven by --seed so a scenario test is reproducible.

    python3 scripts/plant_sim.py --port 9123 --speed 1800
    curl localhost:9123/energy
    curl localhost:9123/clock        # where the simulated day is

Endpoints match the exporter contract (docs/power-signals.md):
    GET /energy   {"pv_w", "load_w", "battery_soc", "battery_charge_w",
                   "price_eur_kwh"}
"""

from __future__ import annotations

import argparse
import json
import math
import random
import threading
import time
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


def clamp(value, low, high):
    return max(low, min(high, value))


class Plant:
    """One simulated household, stepping forward in simulated seconds."""

    def __init__(self, seed=7, peak_pv_w=800.0, sunrise_h=7.0, sunset_h=19.0,
                 base_load_w=90.0, battery_kwh=2.56, battery_max_in_w=800.0,
                 battery_target_soc=85.0, battery_floor_soc=5.0,
                 cloud_sigma=0.35, cloud_tau_s=600.0, front_at_h=None,
                 front_w=0.12, front_dur_s=3000.0, price_base=0.32):
        self.rng = random.Random(seed)
        self.peak_pv_w = peak_pv_w
        self.sunrise = sunrise_h * 3600
        self.sunset = sunset_h * 3600
        self.base_load_w = base_load_w
        self.battery_cap_wh = battery_kwh * 1000.0
        self.battery_max_in_w = battery_max_in_w
        self.battery_target_soc = battery_target_soc
        self.battery_floor_soc = battery_floor_soc
        self.cloud_sigma = cloud_sigma
        self.cloud_tau_s = cloud_tau_s
        self.front_at_h = None if front_at_h is None else front_at_h * 3600
        self.front_w = front_w
        self.front_dur_s = front_dur_s
        self.price_base = price_base

        self.t = 0.0                      # simulated seconds since 00:00
        self.cloud = 1.0                  # OU state, mean 1
        self.soc_wh = 0.30 * self.battery_cap_wh
        self.pv_w = 0.0
        self.load_w = base_load_w
        self.charge_w = 0.0
        self.appliances = []              # (until_t, watts) currently on
        self.events = []                  # (start_t, dur_s, watts), a day
        self._plan_day()

    # ---------------------------------------------------------------- day

    def _plan_day(self):
        """Appliance events spread over the day at plausible times."""
        rng = self.rng
        def at(h, m=0):
            return (h * 3600 + m * 60)
        self.events.append((at(7, 3), 180, rng.uniform(1700, 2200)))   # kettle
        self.events.append((at(7, 8), 600, rng.uniform(300, 600)))     # breakfast
        self.events.append((at(12, 15), 3600, 1000))                   # dishwasher
        self.events.append((at(18, 30), 900, rng.uniform(400, 900)))   # cooking
        self.events.append((at(19, 5), 180, rng.uniform(1700, 2200)))  # kettle
        self.events.append((at(21, 0), 2400, rng.uniform(60, 120)))    # TV
        self.events.sort()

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

    def step(self, dt):
        self.t = (self.t + dt) % 86400
        sky = self.clear_sky_w(self.t)
        factor = self.cloud_factor(dt)
        if self.front_at_h is not None:
            d = abs(self.t - self.front_at_h)
            if d < self.front_dur_s / 2:
                # a front is not noise: a wide, deep, sustained drop
                w = (1 - d / (self.front_dur_s / 2))
                factor = min(factor, 1 - w * (1 - self.front_w))
        self.pv_w = max(0.0, sky * factor)

        # household load: base + active appliances (only this simulated day)
        day_t = self.t
        self.appliances = [(u, w) for (u, w) in self.appliances if u > day_t]
        while self.events and self.events[0][0] <= day_t:
            start, dur, watts = self.events.pop(0)
            self.appliances.append((start + dur, watts))
        profile = 0.0
        if 6 * 3600 < day_t < 9 * 3600:
            profile += 60
        elif 17 * 3600 < day_t < 22 * 3600:
            profile += 90
        self.load_w = self.base_load_w + profile + sum(w for _, w in self.appliances) \
            + self.rng.uniform(-15, 15)

        # battery: soak what the house cannot use, refuse to pass the target,
        # and the refused spill is exactly what the gate may spend
        net = self.pv_w - self.load_w
        self.charge_w = 0.0
        if net > 0:
            headroom_w = (self.battery_target_soc * self.battery_cap_wh / 100) - self.soc_wh
            headroom_w = max(0.0, headroom_w / 3600 * 1000)  # W usable this step-scale
            taper = 1.0
            if self.soc_wh > 0.8 * self.battery_cap_wh:
                taper = clamp((self.battery_target_soc / 100 * self.battery_cap_wh
                               - self.soc_wh) / (0.2 * self.battery_cap_wh), 0.0, 1.0)
            want = min(net, self.battery_max_in_w * taper, headroom_w)
            self.charge_w = max(0.0, want)
            self.soc_wh = clamp(self.soc_wh + self.charge_w * dt / 3600,
                                0, self.battery_cap_wh)
        elif net < 0 and self.soc_wh > self.battery_floor_soc * self.battery_cap_wh / 100:
            draw = min(-net, 600.0, (self.soc_wh - self.battery_floor_soc
                                     * self.battery_cap_wh / 100) * 3600 / max(dt, 1e-9))
            # discharge feeds the house: a grid-side sensor sees less load
            self.load_w = max(0.0, self.load_w - draw)
            self.soc_wh = clamp(self.soc_wh - draw * dt / 3600, 0, self.battery_cap_wh)

    def price(self):
        day = self.t / 86400
        dip = 0.12 if 11 * 3600 < self.t < 15 * 3600 else 0.0
        return round(self.price_base - dip + 0.04 * math.sin(2 * math.pi * day), 4)

    def snapshot(self):
        return {
            "pv_w": round(self.pv_w, 1),
            "load_w": round(self.load_w, 1),
            "battery_soc": round(100 * self.soc_wh / self.battery_cap_wh, 1),
            "battery_charge_w": round(self.charge_w, 1),
            "price_eur_kwh": self.price(),
            # extras beyond the contract, useful in tests and dashboards:
            "sim_clock_s": round(self.t),
            "cloud_factor": round(self.cloud, 3),
        }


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
    args = parser.parse_args(argv)

    plant = Plant(seed=args.seed, peak_pv_w=args.peak_pv, front_at_h=args.front_at,
                  front_dur_s=args.front_dur)
    plant.t = args.start_hour * 3600
    plant.soc_wh = args.start_soc / 100 * plant.battery_cap_wh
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
    server = ThreadingHTTPServer((args.bind, args.port), Handler)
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
