#!/usr/bin/env python3
"""OpenAI-compatible gate in front of a local llama.cpp server.

Reads a balcony-plant signal (PV watts, house load, battery state), asks
budget.decide() whether inference is affordable right now, and either proxies
the request upstream or answers 503 with a Retry-After. Standard library only,
so it runs on the Jetson and on a laptop without a virtualenv.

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
"""

import json
import os
import sys
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from budget import Decision, Policy, Signals, decide  # noqa: E402 - path set above

ENDPOINT = os.environ.get("ENERGY_ENDPOINT", "")
TIMEOUT = float(os.environ.get("ENERGY_TIMEOUT", "3"))
TTL = float(os.environ.get("ENERGY_TTL", "10"))
STALE_MAX = float(os.environ.get("ENERGY_STALE_MAX", "300"))
UPSTREAM = os.environ.get("UPSTREAM_BASE", "http://127.0.0.1:8080/v1").rstrip("/")
BIND = os.environ.get("POWERGATE_BIND", "127.0.0.1")
PORT = int(os.environ.get("POWERGATE_PORT", "8090"))
MODE = os.environ.get("POWERGATE_MODE", "on").lower()
BYPASS = os.environ.get("BYPASS_TOKEN", "")
MODEL_SMALL = os.environ.get("MODEL_SMALL", "bonsai-9b")
MODEL_LARGE = os.environ.get("MODEL_LARGE", "bonsai-27b")
MODELS = {"small": MODEL_SMALL, "large": MODEL_LARGE}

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
            return Signals(**{**signals.__dict__, "price_eur_kwh": float(payload["price_cents"]) / 100})
        except (TypeError, ValueError):
            pass
    return signals


def load_policy():
    raw = os.environ.get("POLICY_JSON", "").strip()
    if not raw:
        return Policy()
    data = json.loads(raw)
    fields = Policy.__dataclass_fields__
    unknown = set(data) - set(fields)
    if unknown:
        raise SystemExit("unknown policy keys: %s" % ", ".join(sorted(unknown)))
    return Policy(**data)


class Sampler:
    """Caches the plant snapshot so a burst of requests costs one fetch."""

    def __init__(self, endpoint, policy):
        self.endpoint = endpoint
        self.policy = policy
        self.lock = threading.Lock()
        self.signals = Signals()
        self.fetched_at = 0.0
        self.last_error = ""

    def snapshot(self):
        with self.lock:
            age = time.time() - self.fetched_at
            if age <= TTL and not self.last_error:
                return self.signals, age, self.last_error
            if not self.endpoint:
                self.last_error = "ENERGY_ENDPOINT not configured"
                return self.signals, age, self.last_error
            try:
                with urllib.request.urlopen(self.endpoint, timeout=TIMEOUT) as response:
                    payload = json.loads(response.read().decode("utf-8"))
                self.signals = signals_from(payload)
                self.fetched_at = time.time()
                self.last_error = ""
            except (urllib.error.URLError, OSError, ValueError, json.JSONDecodeError) as exc:
                self.last_error = str(exc)
            return self.signals, time.time() - self.fetched_at, self.last_error


def upstream_url(path):
    """Join the configured base and the client path without duplicating /v1.

    UPSTREAM is documented with a /v1 suffix (llama.cpp's base), while clients
    send OpenAI paths that start with /v1 as well. Blind concatenation produced
    /v1/v1/chat/completions and a 404 the caller could not explain.
    """
    if UPSTREAM.endswith("/v1") and path.startswith("/v1/"):
        return UPSTREAM + path[3:]
    return UPSTREAM + path


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    sampler = None
    policy = None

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
        if MODE == "off":
            return Signals(pv_w=10_000, load_w=0), 0.0, ""
        signals, age, error = self.sampler.snapshot()
        return signals, age, error

    def do_GET(self):
        if self.path == "/healthz":
            return self.send_json(200, {"status": "ok", "mode": MODE})
        if self.path == "/power":
            signals, age, error = self.collect_signals()
            decision = decide(signals, self.policy, MODELS)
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
        return bool(BYPASS) and self.headers.get("X-Power-Bypass", "") == BYPASS

    def proxy(self, gated):
        length = int(self.headers.get("Content-Length", "0") or 0)
        body = self.rfile.read(length) if length else b""
        headers = {}
        if gated and not self.bypassed():
            signals, age, error = self.collect_signals()
            stale = error and age > STALE_MAX
            decision = decide(signals, self.policy, MODELS)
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
        url = upstream_url(self.path)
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


def main():
    policy = load_policy()
    sampler = Sampler(ENDPOINT, policy)
    Handler.sampler = sampler
    Handler.policy = policy
    if MODE != "off" and not ENDPOINT:
        print("warning: ENERGY_ENDPOINT is unset, gating will fail closed", file=sys.stderr)
    server = ThreadingHTTPServer((BIND, PORT), Handler)
    print("powergate on %s:%d -> %s (mode=%s)" % (BIND, PORT, UPSTREAM, MODE), file=sys.stderr)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
