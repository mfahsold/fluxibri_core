#!/usr/bin/env python3
"""OpenAI-compatible gate in front of a local model server.

Reads a balcony-plant signal (PV watts, house load, battery state), asks
budget.decide() whether inference is affordable right now, and either proxies
the request upstream or answers 503 with a Retry-After. Standard library only,
so it runs on the Jetson and on a laptop without a virtualenv.

Usage:
  python3 powergate/server.py --check [--env-file PATH]
  python3 powergate/server.py [--env-file PATH]

--check validates the configuration, prints what the gate would do, and exits
without binding a port; systemd runs it as ExecStartPre. --env-file reads
KEY=VALUE pairs like an EnvironmentFile, with the real environment winning.

Environment (all optional except ENERGY_ENDPOINT when gating is on):
  ENERGY_ENDPOINT    http://exporter:9100/energy, JSON snapshot
  ENERGY_TIMEOUT     seconds per signal fetch, default 3
  ENERGY_TTL         seconds a snapshot stays fresh, default 10
  ENERGY_STALE_MAX   seconds before stale signals fail closed, default 300
  UPSTREAM_BASE      default http://127.0.0.1:8080/v1
  POWERGATE_BIND     default 127.0.0.1
  POWERGATE_PORT     default 8090
  POWERGATE_MODE     on (default) or off to bypass gating
  POLICY_JSON        JSON object overriding Policy fields
  BYPASS_TOKEN       when set, X-Power-Bypass must match to skip gating
  MODEL_SMALL        default bonsai-9b
  MODEL_LARGE        default bonsai-27b
"""

import argparse
import json
import os
import signal
import sys
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import config  # noqa: E402 - path set above
from budget import Decision, Policy, Signals, decide  # noqa: E402 - path set above

PV_KEYS = ("pv_w", "solar_generation_w", "generation_w", "pv_power_w")
LOAD_KEYS = ("load_w", "house_load_w", "consumption_w")
SOC_KEYS = ("battery_soc", "battery_percent", "soc", "battery_state_percent")
CHARGE_KEYS = ("battery_charge_w", "battery_charging_w")
PRICE_KEYS = ("price_eur_kwh", "eur_per_kwh", "electricity_price_eur_kwh")


def first(payload, keys, default=0.0):
    for key in keys:
        if key in payload:
            try:
                return float(payload[key])
            except (TypeError, ValueError):
                continue
    return float(default)


def signals_from(payload):
    signals = Signals(
        pv_w=first(payload, PV_KEYS),
        load_w=first(payload, LOAD_KEYS, 120.0),
        battery_soc=first(payload, SOC_KEYS, 0.0),
        battery_charge_w=first(payload, CHARGE_KEYS, 0.0),
    )
    for key in PRICE_KEYS:
        if key in payload:
            try:
                return Signals(**{**signals.__dict__, "price_eur_kwh": float(payload[key])})
            except (TypeError, ValueError):
                break
    if "price_cents" in payload:
        try:
            return Signals(**{**signals.__dict__,
                              "price_eur_kwh": float(payload["price_cents"]) / 100})
        except (TypeError, ValueError):
            pass
    return signals


def upstream_url(base, path):
    """Join the configured base and the client path without duplicating /v1.

    The base is documented with a /v1 suffix (llama.cpp's root), while clients
    send OpenAI paths that start with /v1 as well. Blind concatenation produced
    /v1/v1/chat/completions and a 404 the caller could not explain.
    """
    if base.endswith("/v1") and path.startswith("/v1/"):
        return base + path[3:]
    return base + path


class Sampler:
    """Caches the plant snapshot so a burst of requests costs one fetch."""

    def __init__(self, endpoint, timeout, ttl):
        self.endpoint = endpoint
        self.timeout = timeout
        self.ttl = ttl
        self.lock = threading.Lock()
        self.signals = Signals()
        self.fetched_at = 0.0
        self.last_error = ""

    def snapshot(self):
        with self.lock:
            age = time.time() - self.fetched_at
            if age <= self.ttl and not self.last_error:
                return self.signals, age, self.last_error
            if not self.endpoint:
                self.last_error = "ENERGY_ENDPOINT not configured"
                return self.signals, age, self.last_error
            try:
                with urllib.request.urlopen(self.endpoint, timeout=self.timeout) as response:
                    payload = json.loads(response.read().decode("utf-8"))
                self.signals = signals_from(payload)
                self.fetched_at = time.time()
                self.last_error = ""
            except (urllib.error.URLError, OSError, ValueError, json.JSONDecodeError) as exc:
                self.last_error = str(exc)
            return self.signals, time.time() - self.fetched_at, self.last_error


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    sampler = None
    settings = None

    def log_message(self, fmt, *args):
        sys.stderr.write("%s %s\n" % (self.address_string(), fmt % args))

    def send_json(self, status, body, extra_headers=None):
        blob = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        for key, value in (extra_headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(blob)

    def collect_signals(self):
        if self.settings.mode == "off":
            return Signals(pv_w=10_000, load_w=0), 0.0, ""
        return self.sampler.snapshot()

    def do_GET(self):
        if self.path == "/healthz":
            return self.send_json(200, {"status": "ok", "mode": self.settings.mode})
        if self.path == "/power":
            signals, age, error = self.collect_signals()
            decision = decide(signals, self.settings.policy, self.settings.models)
            return self.send_json(200, {
                "signals": signals.__dict__,
                "decision": decision.__dict__,
                "age_s": round(age, 1),
                "error": error,
            })
        self.proxy(gated=False)

    def do_POST(self):
        self.proxy(gated=True)

    def bypassed(self):
        token = self.settings.bypass
        return bool(token) and self.headers.get("X-Power-Bypass", "") == token

    def proxy(self, gated):
        length = int(self.headers.get("Content-Length", "0") or 0)
        body = self.rfile.read(length) if length else b""
        headers = {}
        if gated and not self.bypassed():
            signals, age, error = self.collect_signals()
            stale = error and age > self.settings.stale_max
            decision = decide(signals, self.settings.policy, self.settings.models)
            if stale or not decision.allowed:
                reason = "stale power signal" if stale else decision.reason
                return self.send_json(503, {
                    "error": {"type": "power_budget", "message": reason},
                    "power": {**decision.__dict__, "error": error},
                }, {"Retry-After": str(decision.retry_after_s or 60)})
            headers["X-Power-Tier"] = decision.tier
            headers["X-Power-Surplus-W"] = str(int(decision.surplus_w))
            headers["X-Power-Model"] = decision.model
            if body and decision.max_tokens:
                try:
                    payload = json.loads(body.decode("utf-8"))
                except ValueError:
                    payload = None
                if isinstance(payload, dict):
                    payload["model"] = decision.model
                    requested = payload.get("max_tokens")
                    if not isinstance(requested, int) or requested > decision.max_tokens:
                        payload["max_tokens"] = decision.max_tokens
                    body = json.dumps(payload).encode("utf-8")
        status, resp_headers, data = self.forward(body)
        self.send_response(status)
        for key, value in resp_headers:
            if key.lower() in ("transfer-encoding", "connection", "content-length"):
                continue
            self.send_header(key, value)
        for key, value in headers.items():
            self.send_header(key, value)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def forward(self, body):
        url = upstream_url(self.settings.upstream, self.path)
        request = urllib.request.Request(url, data=body or None, method=self.command)
        for key, value in self.headers.items():
            if key.lower() in ("host", "content-length", "connection"):
                continue
            request.add_header(key, value)
        try:
            with urllib.request.urlopen(request, timeout=600) as response:
                return response.status, list(response.headers.items()), response.read()
        except urllib.error.HTTPError as exc:
            return exc.code, list(exc.headers.items()), exc.read()
        except (urllib.error.URLError, OSError) as exc:
            return 502, [("Content-Type", "application/json")], json.dumps(
                {"error": {"type": "upstream", "message": str(exc)}}
            ).encode("utf-8")


def parse_args(argv=None):
    parser = argparse.ArgumentParser(
        description="Power-gated OpenAI proxy for a local model server.")
    parser.add_argument("--env-file", metavar="PATH",
                        help="read KEY=VALUE pairs first; the environment wins")
    parser.add_argument("--check", action="store_true",
                        help="validate the configuration and exit without binding")
    return parser.parse_args(argv)


def main(argv=None):
    args = parse_args(argv)
    environ = dict(os.environ)
    try:
        if args.env_file:
            for key, value in config.read_env_file(args.env_file).items():
                environ.setdefault(key, value)
        settings = config.load(environ)
    except config.ConfigError as exc:
        print("configuration is not valid:", file=sys.stderr)
        for problem in exc.problems:
            print("  - " + problem, file=sys.stderr)
        return 2

    for warning in settings.warnings:
        print("warning: " + warning, file=sys.stderr)
    if args.check:
        print(config.describe(settings))
        return 0

    Handler.settings = settings
    Handler.sampler = Sampler(settings.endpoint, settings.timeout, settings.ttl)
    try:
        server = ThreadingHTTPServer((settings.bind, settings.port), Handler)
    except OSError as exc:
        print("cannot bind %s:%d: %s" % (settings.bind, settings.port, exc), file=sys.stderr)
        print("another service on that port? set POWERGATE_PORT, or stop the model "
              "server first.", file=sys.stderr)
        return 1

    print("powergate on %s:%d -> %s (mode=%s)"
          % (settings.bind, settings.port, settings.upstream, settings.mode), file=sys.stderr)

    def stop(signum, _frame):
        print("powergate stopping (signal %d)" % signum, file=sys.stderr)
        threading.Thread(target=server.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    try:
        server.serve_forever()
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
