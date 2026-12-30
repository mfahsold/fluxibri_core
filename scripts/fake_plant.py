#!/usr/bin/env python3
"""Serve a synthetic balcony-plant snapshot for testing the gate.

No hardware, no dependencies. Point the gate at it:

    python3 scripts/fake_plant.py --pv 500 --load 120
    ENERGY_ENDPOINT=http://127.0.0.1:9100/energy build/cargo.noindex/release/fluxibri-gate --production

With --curve the values follow a half-day sine between 0 and --pv, so you can
watch the tiers change without waiting for the weather.
"""

import argparse
import json
import math
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ARGS = None


def snapshot():
    pv = ARGS.pv
    if ARGS.curve:
        phase = (time.time() % ARGS.curve) / ARGS.curve
        pv = max(0.0, math.sin(phase * math.pi) * ARGS.pv)
    payload = {
        "pv_w": round(pv, 1),
        "load_w": ARGS.load,
        "battery_soc": ARGS.soc,
        "battery_charge_w": ARGS.charge,
    }
    if ARGS.price is not None:
        payload["price_eur_kwh"] = ARGS.price
    return payload


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path not in ("/energy", "/"):
            self.send_error(404)
            return
        blob = json.dumps(snapshot()).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        self.end_headers()
        self.wfile.write(blob)

    def log_message(self, fmt, *args):
        pass


def main():
    global ARGS
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--pv", type=float, default=500.0, help="peak PV watts")
    parser.add_argument("--load", type=float, default=120.0, help="house load watts")
    parser.add_argument("--soc", type=float, default=55.0, help="battery state of charge %%")
    parser.add_argument("--charge", type=float, default=0.0, help="battery charging watts")
    parser.add_argument("--price", type=float, default=None, help="grid price EUR/kWh")
    parser.add_argument("--curve", type=float, default=0.0, metavar="SECONDS",
                        help="cycle through a half-day curve every N seconds")
    parser.add_argument("--port", type=int, default=9100)
    ARGS = parser.parse_args()
    server = ThreadingHTTPServer(("127.0.0.1", ARGS.port), Handler)
    print("fake plant on http://127.0.0.1:%d/energy" % ARGS.port)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
