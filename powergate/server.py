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
  ENERGY_STALE_MAX   maximum age of a usable signal, default 30 seconds
  UPSTREAM_BASE      default http://127.0.0.1:8080/v1
  POWERGATE_BIND     default 127.0.0.1
  POWERGATE_PORT     default 8091 (the one gate port, docs/architecture.md)
  POWERGATE_MODE     on (default) or off to bypass gating
  POLICY_JSON        JSON object overriding Policy fields
  BYPASS_TOKEN       when set, X-Power-Bypass must match to skip gating
  MODEL_SMALL        tier model; "channel:name" pins it to a channel
  MODEL_LARGE        tier model (tier defaults live in policy.py)
  CHANNELS_JSON      JSON {name: {base, capability, timeout_s?, session_base?,
                     models?[], max_inflight?}}; capability is text|vision|voice, the energy
                     class follows from it.
                     Without it the single UPSTREAM_BASE is the whole table.
  MODEL_POOLS_JSON   optional same-tier model peers for automatic text routing
  MODEL_VISION       alias for the vision channel (required when one exists)
  VOICE_ALIAS        alias for the voice session (required when a voice
                     channel exists; legacy name: MODEL_VOICE)

Gate-native endpoints: /healthz, /power, /channels, and voice sessions:
  POST /v1/session        {"capability":"voice"} -> grant (id, seconds, url)
  POST /v1/session/renew  {"grant_id":...} -> extension or 410 (revoked)
  POST /v1/session/end    {"grant_id":...} -> release the slot
  GET  /v1/session/<id>   grant status while it lives
A grant is held in memory only: a gate restart drops it, and clients renew.
Voice audio is never proxied; the granted client talks to the voice server
directly. One concurrent voice session.
"""

import argparse
import http.client
import json
import math
import os
from dataclasses import dataclass, replace as _replace
from datetime import datetime, timezone
import re
import secrets
import signal
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from collections import deque
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Optional

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import config  # noqa: E402 - path set above
from policy import (  # noqa: E402 - path set above
    Signals,
    decide,
    decide_voice,
    surplus_w,
)
from routing import image_parts, pool_routes, select_route  # noqa: E402 - path set above

PV_KEYS = ("pv_w", "solar_generation_w", "generation_w", "pv_power_w")
LOAD_KEYS = ("load_w", "house_load_w", "consumption_w")
SOC_KEYS = ("battery_soc", "battery_percent", "soc", "battery_state_percent")
CHARGE_KEYS = ("battery_charge_w", "battery_charging_w")
PRICE_KEYS = ("price_eur_kwh", "eur_per_kwh", "electricity_price_eur_kwh")
TIME_KEYS = ("ts", "timestamp", "updated_at", "time")


def finite_number(raw):
    if isinstance(raw, bool):
        raise ValueError("boolean is not a measurement")
    try:
        value = float(raw)
    except (TypeError, ValueError, OverflowError) as exc:
        raise ValueError("expected a finite number") from exc
    if not math.isfinite(value):
        raise ValueError("expected a finite number")
    return value


def signal_value(payload, keys, default=None, minimum=None, maximum=None):
    for key in keys:
        if key in payload:
            try:
                value = finite_number(payload[key])
                if ((minimum is not None and value < minimum)
                        or (maximum is not None and value > maximum)):
                    raise ValueError("outside the supported range")
                return value
            except ValueError as exc:
                raise ValueError("%s: %s" % (key, exc)) from exc
    return default


def signals_from(payload):
    if not isinstance(payload, dict):
        raise ValueError("expected a JSON object")
    pv = signal_value(payload, PV_KEYS, minimum=0)
    if pv is None:
        raise ValueError("no PV field; accepted: %s" % ", ".join(PV_KEYS))
    price = signal_value(payload, PRICE_KEYS)
    if price is None and "price_cents" in payload:
        price = signal_value(payload, ("price_cents",)) / 100
    signals = Signals(
        pv_w=pv,
        load_w=signal_value(payload, LOAD_KEYS, 120.0, minimum=0),
        battery_soc=signal_value(payload, SOC_KEYS, 0.0, minimum=0, maximum=100),
        battery_charge_w=signal_value(payload, CHARGE_KEYS, 0.0, minimum=0),
        price_eur_kwh=price,
    )
    if not math.isfinite(signals.pv_w - signals.load_w - signals.battery_charge_w):
        raise ValueError("measurements do not yield a finite surplus")
    return signals


def sample_timestamp(payload):
    for key in TIME_KEYS:
        if key not in payload:
            continue
        raw = payload[key]
        try:
            try:
                seconds = finite_number(raw)
                return seconds / 1000 if seconds > 1e11 else seconds
            except ValueError:
                if not isinstance(raw, str):
                    raise
                parsed = datetime.fromisoformat(raw.replace("Z", "+00:00"))
                if parsed.tzinfo is None:
                    parsed = parsed.replace(tzinfo=timezone.utc)
                return parsed.timestamp()
        except (ValueError, OverflowError, OSError) as exc:
            raise ValueError("%s: expected a timestamp in epoch seconds, milliseconds or ISO 8601"
                             % key) from exc
    return None


def upstream_url(base, path):
    """Join the configured base and the client path without duplicating /v1.

    The base is documented with a /v1 suffix (llama.cpp's root), while clients
    send OpenAI paths that start with /v1 as well. Blind concatenation produced
    /v1/v1/chat/completions and a 404 the caller could not explain.
    """
    if base.endswith("/v1") and path.startswith("/v1/"):
        return base + path[3:]
    return base + path


TREND_RETENTION_S = 900.0
TREND_MIN_SAMPLES = 3
TREND_DEADBAND_W_PER_MIN = 0.2
TREND_MAX_POINTS = 128   # pairwise slopes are O(n^2); a stride keeps it ms


def median(values):
    ordered = sorted(values)
    n = len(ordered)
    if not n:
        return None
    mid = n // 2
    return ordered[mid] if n % 2 else (ordered[mid - 1] + ordered[mid]) / 2.0


@dataclass(frozen=True)
class PowerReading:
    signals: Signals
    age: Optional[float] = 0.0
    error: str = ""
    stale: bool = False


def stale_verdict(decision):
    return _replace(decision, allowed=False, tier="idle", max_tokens=0, seconds=0,
                    reason="stale power signal", retry_after_s=decision.retry_after_s or 60)


class Sampler:
    """Caches the plant snapshot so a burst of requests costs one fetch.

    Every real fetch is also recorded as a (time, surplus) point, which is
    what /power reports as a trend. This is a regression over observed
    signals, not a forecast: it can say "the surplus rose 40 W/min for the
    last ten minutes", it cannot know a cloud is coming. Too few samples
    means no number at all, never a guessed one.
    """

    def __init__(self, endpoint, timeout, ttl, policy, stale_max=30.0):
        self.endpoint = endpoint
        self.timeout = timeout
        self.ttl = ttl
        self.policy = policy
        self.stale_max = stale_max
        self.lock = threading.Lock()
        self.signals = Signals()
        self.checked_at = None
        self.sample_at = None
        self.source_timestamp = None
        self.last_error = ""
        self.invalid_sample = False
        self.samples = deque(maxlen=512)

    def snapshot(self):
        with self.lock:
            now = time.monotonic()
            if self.checked_at is None or now - self.checked_at >= self.ttl:
                self._fetch()
                now = time.monotonic()
                self.checked_at = now
            age = None if self.sample_at is None else now - self.sample_at
            stale = self.invalid_sample or age is None or age > self.stale_max
            error = self.last_error
            if stale and not error:
                error = "exporter sample is older than ENERGY_STALE_MAX"
            return PowerReading(self.signals, age, error, stale)

    def _fetch(self):
        if not self.endpoint:
            self.last_error = "ENERGY_ENDPOINT not configured"
            return
        try:
            with urllib.request.urlopen(self.endpoint, timeout=self.timeout) as response:
                body = response.read()
        except (OSError, http.client.HTTPException) as exc:
            self.last_error = str(exc)
            return
        now = time.monotonic()
        try:
            payload = json.loads(body)
            signals = signals_from(payload)
            source_time = sample_timestamp(payload)
            source_age = 0.0 if source_time is None else time.time() - source_time
            repeated_source = source_time is not None and source_time == self.source_timestamp
            if source_time is not None and self.source_timestamp is not None:
                if source_time < self.source_timestamp:
                    raise ValueError("exporter timestamp moved backwards")
                if repeated_source:
                    source_age = max(source_age, now - self.sample_at)
            if source_age < -self.ttl:
                raise ValueError("exporter timestamp is in the future")
            if source_age > self.stale_max:
                raise ValueError("exporter sample is older than ENERGY_STALE_MAX")
            surplus = surplus_w(signals, self.policy)
            if not math.isfinite(surplus):
                raise ValueError("sample and policy do not yield a finite surplus")
        except ValueError as exc:
            self.invalid_sample = True
            self.last_error = str(exc)
            return
        self.signals = signals
        self.source_timestamp = source_time
        self.sample_at = now - max(0.0, source_age)
        self.invalid_sample = False
        self.last_error = ""
        if not repeated_source and (not self.samples or self.sample_at > self.samples[-1][0]):
            self._record(self.sample_at, surplus)

    def _record(self, when, surplus):
        cutoff = when - TREND_RETENTION_S
        self.samples.append((when, surplus))
        while self.samples and self.samples[0][0] < cutoff:
            self.samples.popleft()

    @staticmethod
    def _trend_from(points):
        n = len(points)
        if n < TREND_MIN_SAMPLES:
            return {"w_per_min": None, "samples": n, "window_s": 0}
        stride = max(1, n // TREND_MAX_POINTS)
        pts = points[::stride]
        t0 = pts[0][0]
        slopes = []
        for i in range(len(pts)):
            xi = (pts[i][0] - t0) / 60.0
            yi = pts[i][1]
            for j in range(i + 1, len(pts)):
                dx = (pts[j][0] - t0) / 60.0 - xi
                if dx > 0.0:
                    slopes.append((pts[j][1] - yi) / dx)
        slope = median(slopes)
        if slope is None:
            slope = 0.0
        return {"w_per_min": round(slope, 2), "samples": n,
                "window_s": round(points[-1][0] - points[0][0])}

    def trend(self):
        """Theil-Sen slope of surplus: the median of pairwise slopes. Robust
        where least squares is not — one passing cloud moved every promise
        built on an OLS slope (breakdown point 29 %: the promise survives
        outliers that would otherwise flip yes and no). See arXiv 2310.19343
        on quantile forecasts; the median is the degenerate quantile we can
        afford to compute here. Points are strided so the quadratic pair
        count stays in milliseconds."""
        with self.lock:
            points = list(self.samples)
        return self._trend_from(points)

    def window(self, threshold_w):
        """(seconds_until_open, seconds_open) for an affordable bar, under
        the robust slope of the retained samples — the feasibility question
        from arXiv 2610.13047: not "can it start" but "can it finish".
        None means unknowable, never optimistic: a straight-line
        extrapolation cannot see a cloud, so a length beyond the retained
        horizon is reported as unknown rather than as a promise."""
        with self.lock:
            points = list(self.samples)
        trend = self._trend_from(points)
        slope = trend["w_per_min"]
        if slope is None or not points:
            return None, None
        last_t, last_s = points[-1]
        s_now = last_s + slope * (time.monotonic() - last_t) / 60.0
        if s_now >= threshold_w:
            start = 0.0
        elif slope <= TREND_DEADBAND_W_PER_MIN:
            return None, None
        else:
            start = (threshold_w - s_now) / slope * 60.0
            if start > TREND_RETENTION_S:
                return None, None
        if start > 0.0 or slope >= -TREND_DEADBAND_W_PER_MIN:
            # still to open, or rising: a line this coarse cannot name a
            # closing moment for a window that has not begun
            return round(start, 1), None
        close = (threshold_w - s_now) / slope * 60.0
        if close > TREND_RETENTION_S:
            return 0.0, None
        return 0.0, round(max(0.0, close), 1)


class Grants:
    """Live voice session grants. The first state the gate has ever kept.

    One voice slot, deadlines on the monotonic clock, expiry on read. A gate
    restart empties it by design: the client's next renew gets 410 and the
    teardown is spoken by the voice server, not silence.
    """

    def __init__(self):
        self.lock = threading.Lock()
        self.by_id = {}

    def start(self, channel, model, seconds):
        with self.lock:
            self._prune()
            if any(g["capability"] == "voice" for g in self.by_id.values()):
                return None
            now = time.monotonic()
            grant_id = secrets.token_urlsafe(16)
            self.by_id[grant_id] = {
                "capability": "voice", "channel": channel, "model": model,
                "deadline": now + seconds, "hard": now + seconds,
            }
            return grant_id

    def info(self, grant_id):
        """(grant, seconds_left) under the lock; expired grants are dropped."""
        with self.lock:
            grant = self.by_id.get(grant_id)
            if grant is None:
                return None, 0.0
            left = grant["deadline"] - time.monotonic()
            if left <= 0:
                del self.by_id[grant_id]
                return None, 0.0
            return grant, left

    def extend(self, grant_id, seconds):
        """Renew, capped at the grant's hard end. Returns seconds_left."""
        with self.lock:
            grant = self.by_id.get(grant_id)
            if grant is None:
                return 0.0
            now = time.monotonic()
            left = grant["deadline"] - now
            if left <= 0:
                del self.by_id[grant_id]
                return 0.0
            grant["deadline"] = min(grant["hard"], now + seconds)
            return grant["deadline"] - now

    def drop(self, grant_id):
        with self.lock:
            return self.by_id.pop(grant_id, None) is not None

    def busy(self):
        with self.lock:
            self._prune()
            return any(g["capability"] == "voice" for g in self.by_id.values())

    def _prune(self):
        now = time.monotonic()
        for key in [k for k, g in self.by_id.items() if g["deadline"] <= now]:
            del self.by_id[key]


class Circuits:
    """Per-channel upstream health: closed -> open -> half-open.

    It can only refuse, never reroute: while a channel is open the set of
    requests allowed to it is empty, and after the cooldown exactly one probe
    is let through. A success closes it; a failed probe opens it again.
    """

    def __init__(self, failures: int = 3, cooldown_s: float = 60.0):
        self.failures = failures
        self.cooldown_s = float(cooldown_s)
        self._lock = threading.Lock()
        self._rows = {}

    def blocked(self, channel: str, attempt=None) -> int:
        """Seconds to wait, or 0 when a request may run (one probe if half-open)."""
        now = time.monotonic()
        with self._lock:
            row = self._rows.get(channel)
            if not row or not row["open_until"]:
                return 0
            if now < row["open_until"]:
                return max(1, int(row["open_until"] - now + 0.999))
            if row["probing"]:
                return max(1, int(row["open_until"] + self.cooldown_s - now + 0.999))
            row.update(probing=True, probe_attempt=attempt)
            return 0

    def record(self, channel: str, ok: bool, attempt=None) -> None:
        now = time.monotonic()
        with self._lock:
            row = self._rows.setdefault(
                channel, {"failures": 0, "open_until": 0.0, "probing": False,
                          "probe_attempt": None})
            if (row["open_until"] and attempt is not None
                    and (not row["probing"] or row["probe_attempt"] != attempt)):
                return
            if ok:
                row.update(failures=0, open_until=0.0, probing=False, probe_attempt=None)
                return
            if row["probing"]:
                row.update(open_until=now + self.cooldown_s, probing=False,
                           probe_attempt=None, failures=0)
                return
            if row["open_until"] and now < row["open_until"]:
                return  # already open: one verdict per cooldown
            row["failures"] += 1
            if row["failures"] >= self.failures:
                row.update(open_until=now + self.cooldown_s, failures=0)

    def snapshot(self):
        with self._lock:
            return {name: {"open": bool(row["open_until"]),
                           "failures": row["failures"]}
                    for name, row in self._rows.items()}

    def cancel_probe(self, channel, attempt):
        """A disconnected caller provides no backend health verdict."""
        with self._lock:
            row = self._rows.get(channel)
            if row and row["probing"] and row["probe_attempt"] == attempt:
                row.update(probing=False, probe_attempt=None)


class InFlight:
    """Reserve one backend slot before sending a request. There is no queue."""

    def __init__(self):
        self.lock = threading.Lock()
        self.active = {}

    def snapshot(self):
        with self.lock:
            return {base: len(draws) for base, draws in self.active.items()}

    def acquire(self, candidates, settings, circuits, available_w=None, single=False,
                attempt=None):
        with self.lock:
            # A backend reserves its board draw once, even with multiple slots.
            reserved = sum(max(draws) for draws in self.active.values())
            ready = []
            failure = None
            for candidate in candidates:
                channel = candidate.channel
                active = self.active.get(channel.base, [])
                limit = settings.max_inflight(channel)
                if limit and len(active) >= limit:
                    failure = ("busy", 5)
                    continue
                additional = max(0, channel.draw_w - max(active, default=0))
                if (available_w is not None
                        and ((single and self.active)
                             or (not single and reserved + additional > available_w))):
                    failure = ("power", 5)
                    continue
                ready.append((len(active) / (limit or 1), candidate))
            for _, candidate in sorted(ready, key=lambda entry: entry[0]):
                channel = candidate.channel
                wait = circuits.blocked(channel.name, attempt=attempt)
                if wait:
                    failure = failure or ("circuit", wait)
                    continue
                self.active.setdefault(channel.base, []).append(channel.draw_w)
                return candidate, None
            return None, failure

    def release(self, channel):
        with self.lock:
            active = self.active[channel.base]
            active.remove(channel.draw_w)
            if not active:
                del self.active[channel.base]


class ChannelLedger:
    """Display-only watt-hours per channel: the arithmetic is P x t, nothing else.

    It never gates anything - the background budget stays in EnergyMeter - but
    it turns the estimated ``draw_w`` into an observable number, so the
    estimates can be calibrated instead of believed.
    """

    def __init__(self):
        self._lock = threading.Lock()
        self._rows = {}

    def charge(self, channel: str, draw_w: float, seconds: float) -> None:
        if seconds <= 0:
            return
        with self._lock:
            row = self._rows.setdefault(
                channel, {"wh": 0.0, "seconds": 0.0, "requests": 0})
            row["requests"] += 1
            row["seconds"] += seconds
            if draw_w > 0:
                row["wh"] += draw_w * seconds / 3600.0

    def snapshot(self):
        with self._lock:
            # Raw numbers: the ledger is arithmetic and a caller may want to
            # prove wh == draw_w * seconds / 3600, which rounding would break.
            return {name: {"wh": row["wh"], "seconds": row["seconds"],
                           "requests": row["requests"]}
                    for name, row in self._rows.items()}


class EnergyMeter:
    """Wh accounting for background traffic: E = sum of P * t, per request,
    reset at the household's midnight. Budget semantics follow codecarbon
    (soft warn, hard stop), the arithmetic follows the SCI spec's E term.
    The gate cannot know a model's duration before it runs, so it charges
    what actually happened and refuses what no longer fits."""

    def __init__(self):
        self._lock = threading.Lock()
        self._day = None
        self._used = 0.0

    def _roll(self):
        today = time.strftime("%Y-%m-%d")
        if today != self._day:
            self._day, self._used = today, 0.0

    def snapshot(self, budget_wh):
        if budget_wh <= 0:
            return None
        with self._lock:
            self._roll()
            return {"budget_wh": round(budget_wh, 4),
                    "used_wh": round(self._used, 4),
                    "remaining_wh": round(budget_wh - self._used, 4)}

    def charge(self, wh):
        if wh <= 0:
            return
        with self._lock:
            self._roll()
            self._used += wh


def seconds_to_midnight():
    """Seconds to the next local midnight. Calendar arithmetic, not
    86400-minus: a DST day is 23 or 25 hours long, and a Retry-After that
    sleeps through midnight is a day of budget wasted."""
    now = time.localtime()
    end = time.mktime((now.tm_year, now.tm_mon, now.tm_mday + 1, 0, 0, 0, 0, 0, -1))
    return max(60, int(end - time.time()))


_LOG_LOCK = threading.Lock()


def gate_log(event, **fields):
    """One greppable line per decision, next to the access log on stderr.

    Values are ``key=value``; text with spaces is quoted.  Prompt content
    never goes here - counts, model names, watts and verdicts do.
    """
    parts = []
    for key, value in fields.items():
        if value is None:
            continue
        if isinstance(value, bool):
            text = "true" if value else "false"
        elif isinstance(value, float):
            text = "%.1f" % value
        else:
            text = str(value)
        if not text or any(ch.isspace() or ch in '="' for ch in text):
            text = '"' + text.replace('"', "'") + '"'
        parts.append("%s=%s" % (key, text))
    with _LOG_LOCK:
        sys.stderr.write("%s %s %s\n" % (
            time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            event, " ".join(parts)))


def request_id(supplied: str = "") -> str:
    """Correlate a client request with its log lines; never trust the header."""
    value = str(supplied or "").strip()
    if re.fullmatch(r"[A-Za-z0-9._-]{1,64}", value):
        return value
    return "r_" + secrets.token_hex(4)


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    sampler = None
    settings = None
    grants = Grants()
    energy = EnergyMeter()
    circuits = Circuits()
    inflight = InFlight()
    ledger = ChannelLedger()
    # How often a request wanted a channel that was cooling down.  A host-side
    # lease reads this to decide whether starting an on-demand unit is useful;
    # it is a demand signal, never a permission.
    wanted = {}

    def log_message(self, fmt, *args):
        sys.stderr.write("%s %s\n" % (self.address_string(), fmt % args))

    def begin_request(self):
        """Every request gets one id, echoed in the answer and in the log."""
        self.request_id = request_id(self.headers.get("X-Request-ID", ""))

    def send_json(self, status, body, extra_headers=None):
        blob = json.dumps(body).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(blob)))
        if getattr(self, "request_id", ""):
            self.send_header("X-Fluxibri-Request", self.request_id)
        for key, value in (extra_headers or {}).items():
            self.send_header(key, value)
        self.end_headers()
        self.wfile.write(blob)

    def collect_signals(self):
        if self.settings.mode == "off":
            return PowerReading(Signals(pv_w=10_000, load_w=0))
        return self.sampler.snapshot()

    @staticmethod
    def path_and_query(path):
        head, sep, query = path.partition("?")
        return head, urllib.parse.parse_qs(query) if sep else {}

    def affordable_bar(self, wanted):
        """The first surplus number that would say yes for this class.

        Background waits for the batch bar; interactive reaches its first
        bar at the small threshold (the battery buffer is a different,
        less predictable door and is not projected).
        """
        policy = self.settings.policy
        if wanted == "background":
            return policy.batch_threshold_w
        return policy.small_threshold_w

    def job_class(self, default="interactive"):
        """X-Job-Class: interactive (default) or background; anything else 400s."""
        raw = self.headers.get("X-Job-Class", default).strip().lower() or default
        if raw not in ("interactive", "background"):
            self.send_json(400, {"error": {
                "type": "job_class", "message":
                    "X-Job-Class must be interactive or background, got %r" % raw}})
            return None
        return raw

    def do_GET(self):
        self.begin_request()
        route, query = self.path_and_query(self.path)
        if route == "/healthz":
            return self.send_json(200, {"status": "ok", "mode": self.settings.mode})
        if route == "/power":
            wanted = (query.get("class") or ["interactive"])[0]
            if wanted not in ("interactive", "background"):
                return self.send_json(400, {"error": {
                    "type": "job_class", "message": "class must be interactive or background"}})
            reading = self.collect_signals()
            signals, stale = reading.signals, reading.stale
            decision = decide(signals, self.settings.policy, self.settings.models,
                              job_class=wanted)
            if wanted == "background" and decision.allowed and not stale:
                # The same ledger verdict the proxy applies, so /power never
                # promises a route the budget cannot honour.
                blocked = self.budget_block(self.settings.channels[
                    self.settings.route_for(decision.model)[0]])
                if blocked:
                    decision = _replace(decision, allowed=False, reason=blocked[0],
                                        retry_after_s=blocked[1])
            if stale:
                # A stale snapshot means "we do not know", and unknown is a
                # no — the proxy refuses on it, so /power must not promise.
                decision = stale_verdict(decision)
            start_s, len_s = ((None, None) if stale
                              else self.sampler.window(self.affordable_bar(wanted)))
            payload = {
                "mode": self.settings.mode,
                "signals": signals.__dict__,
                "decision": decision.__dict__,
                "trend": self.sampler.trend(),
                "next_window_s": None if decision.allowed else start_s,
                "window_len_s": len_s,
                "affordable_above_w": self.affordable_bar(wanted),
                "energy": self.energy.snapshot(self.settings.policy
                                               .background_energy_budget_wh),
                "age_s": round(reading.age, 1) if reading.age is not None else None,
                "error": reading.error,
            }
            # Per-channel availability: the same verdict POST /v1/session
            # would reach, readable without occupying anything. A harness
            # (or talk.sh) can block on it before loading a model.
            voice_channel = next((c for c in self.settings.channels.values()
                                  if c.capability == "voice"), None)
            if voice_channel is not None and self.settings.voice_model:
                voice = decide_voice(signals, self.settings.policy,
                                     self.settings.voice_model)
                payload["voice"] = {
                    "allowed": voice.allowed and not stale,
                    "reason": "stale power signal" if stale else voice.reason,
                    "seconds": 0 if stale else voice.seconds, "surplus_w": voice.surplus_w,
                    "busy": self.grants.busy(),
                }
            return self.send_json(200, payload)
        if route == "/channels":
            channels_out = []
            ledger = self.ledger.snapshot()
            occupied = self.inflight.snapshot()
            for c in self.settings.channels.values():
                # Mirror the models table so callers can see what routes
                # to this channel without guessing the table.
                model_names = sorted(
                    m for m, (chan, _upstream) in self.settings.routes.items()
                    if chan == c.name
                )
                channels_out.append({
                    "name": c.name, "capability": c.capability,
                    "energy_class": c.energy_class, "base": c.base,
                    "timeout_s": c.timeout, "draw_w": c.draw_w,
                    "models": model_names, "energy": ledger.get(c.name),
                    "inflight": occupied.get(c.base, 0),
                    "max_inflight": self.settings.max_inflight(c) or None,
                    "wanted": self.wanted.get(c.name, 0),
                })
            return self.send_json(200, {
                "channels": channels_out,
                "voice_busy": self.grants.busy(),
                "energy": ledger,
            })
        if route.startswith("/v1/session/"):
            grant, left = self.grants.info(self.path.rsplit("/", 1)[1])
            if grant is None:
                return self.send_json(410, {"error": {"type": "grant",
                                                      "message": "no such grant or expired"}})
            return self.send_json(200, {"alive": True, "capability": grant["capability"],
                                        "model": grant["model"], "seconds_left": int(left)})
        self.proxy(gated=False)

    def do_POST(self):
        self.begin_request()
        if self.path_and_query(self.path)[0] == "/v1/session":
            return self.session_start()
        if self.path_and_query(self.path)[0] == "/v1/session/renew":
            return self.session_renew()
        if self.path_and_query(self.path)[0] == "/v1/session/end":
            return self.session_end()
        self.proxy(gated=True)

    def bypassed(self):
        token = self.settings.bypass
        return bool(token) and self.headers.get("X-Power-Bypass", "") == token

    def refuse(self, decision, error, stale=False):
        if stale:
            decision = stale_verdict(decision)
        # "power" is the gate saying not now; "power_budget" stays reserved
        # for the ledger's spent-for-today verdict, so clients can tell a
        # dark hour from a full day.
        return self.send_json(503, {
            "error": {"type": "power", "message": decision.reason},
            "power": {**decision.__dict__, "error": error},
        }, {"Retry-After": str(decision.retry_after_s or 60)})

    def read_body(self):
        length = int(self.headers.get("Content-Length", "0") or 0)
        body = self.rfile.read(length) if length else b""
        try:
            payload = json.loads(body.decode("utf-8")) if body else None
        except ValueError:
            payload = None
        return body, payload

    def session_start(self):
        body, payload = self.read_body()
        capability = (payload or {}).get("capability", "voice") if isinstance(payload, dict) else "voice"
        if capability != "voice":
            gate_log("gate.session", id=self.request_id, action="start",
                     capability=capability, allowed=False,
                     reason="only voice needs a session")
            return self.send_json(400, {"error": {
                "type": "session", "message":
                    "only voice needs a session; %s is gated per request" % capability}})
        channel = self.settings.channel_for_capability("voice")
        if channel is None or not self.settings.voice_model:
            gate_log("gate.session", id=self.request_id, action="start",
                     capability="voice", allowed=False,
                     reason="no voice channel configured", retry_after_s=3600)
            return self.send_json(503, {
                "error": {"type": "session", "message": "no voice channel configured"},
            }, {"Retry-After": "3600"})
        decision = None
        if not self.bypassed():
            reading = self.collect_signals()
            signals, stale = reading.signals, reading.stale
            decision = decide_voice(signals, self.settings.policy, self.settings.voice_model)
            if stale or not decision.allowed:
                gate_log("gate.session", id=self.request_id, action="start",
                         capability="voice", channel=channel.name,
                         model=self.settings.voice_model, allowed=False,
                         surplus_w=decision.surplus_w,
                         reason="stale power signal" if stale else decision.reason,
                         retry_after_s=decision.retry_after_s or 60)
                return self.refuse(decision, reading.error, stale)
            seconds = decision.seconds
        else:
            seconds = int(self.settings.policy.voice_max_minutes * 60)
        grant_id = self.grants.start(channel.name, self.settings.voice_model, seconds)
        if grant_id is None:
            gate_log("gate.session", id=self.request_id, action="start",
                     capability="voice", channel=channel.name,
                     model=self.settings.voice_model, allowed=False,
                     reason="one voice session at a time", retry_after_s=30)
            return self.send_json(429, {"error": {
                "type": "session", "message": "one voice session at a time; end the other first",
            }}, {"Retry-After": "30"})
        gate_log("gate.session", id=self.request_id, action="start",
                 capability="voice", grant=grant_id, channel=channel.name,
                 model=self.settings.voice_model, allowed=True, seconds=seconds,
                 surplus_w=decision.surplus_w if decision else None,
                 reason=decision.reason if decision else "gating bypassed",
                 bypass=decision is None)
        return self.send_json(200, {
            "ok": True, "grant_id": grant_id, "capability": "voice",
            "model": self.settings.voice_model, "base_url": channel.base,
            "session_base": channel.session_base or channel.base,
            "seconds_left": int(self.grants.info(grant_id)[1]),
        })

    def session_renew(self):
        _body, payload = self.read_body()
        grant_id = (payload or {}).get("grant_id", "") if isinstance(payload, dict) else ""
        grant, left = self.grants.info(grant_id)
        if grant is None:
            gate_log("gate.session", id=self.request_id, action="renew",
                     grant=grant_id or "-", allowed=False,
                     reason="grant expired or unknown", retry_after_s=30)
            return self.send_json(410, {"error": {
                "type": "session", "message": "grant expired or unknown; the voice "
                    "session must end with a spoken goodbye, then ask again"}})
        if not self.bypassed():
            reading = self.collect_signals()
            signals, stale = reading.signals, reading.stale
            decision = decide_voice(signals, self.settings.policy, self.settings.voice_model)
            if stale or not decision.allowed:
                self.grants.drop(grant_id)
                if stale:
                    decision = stale_verdict(decision)
                reason = decision.reason
                gate_log("gate.session", id=self.request_id, action="renew",
                         grant=grant_id, allowed=False, surplus_w=decision.surplus_w,
                         reason="revoked: " + reason,
                         retry_after_s=decision.retry_after_s or 60)
                return self.send_json(410, {
                    "error": {"type": "session", "message": "revoked: " + reason},
                    "power": {**decision.__dict__, "error": reading.error},
                })
            left = self.grants.extend(grant_id, decision.seconds)
        gate_log("gate.session", id=self.request_id, action="renew",
                 grant=grant_id, allowed=True, seconds_left=int(left))
        return self.send_json(200, {"ok": True, "seconds_left": int(left)})

    def session_end(self):
        _body, payload = self.read_body()
        grant_id = (payload or {}).get("grant_id", "") if isinstance(payload, dict) else ""
        released = self.grants.drop(grant_id)
        gate_log("gate.session", id=self.request_id, action="end",
                 grant=grant_id or "-", released=bool(released))
        return self.send_json(200, {"ok": True, "released": released})

    def budget_block(self, channel):
        """The ledger's refusal for background traffic, or None. One
        implementation behind /power and the proxy, so a promise and a
        delivery can never drift. A channel without draw_w is refused,
        not guessed: unknown energy is not zero energy."""
        budget = self.settings.policy.background_energy_budget_wh
        if budget <= 0:
            return None
        if channel is None or channel.draw_w <= 0:
            name = channel.name if channel else "(none)"
            return ("channel %r has no measured draw_w: its energy cannot "
                    "be accounted for" % name, 3600)
        if self.energy.snapshot(budget)["remaining_wh"] <= 0:
            return ("background energy budget spent for today", seconds_to_midnight())
        return None

    def _log_route(self, route, job_class, metered, payload=None, **extra):
        fields = route.log_fields()
        fields.update(
            id=self.request_id, job_class=job_class, bypass=not metered, mode=self.settings.mode,
            image_parts=image_parts(payload) or None)
        if isinstance(payload, dict):
            messages, tools = payload.get("messages"), payload.get("tools")
            fields.update(
                max_tokens=payload.get("max_tokens"),
                messages=len(messages) if isinstance(messages, list) else None,
                tools=len(tools) if isinstance(tools, list) else None,
                stream=bool(payload.get("stream")))
        gate_log("gate.request", **fields, **extra)

    def proxy(self, gated):
        body, payload = self.read_body()
        job_class = self.job_class() if gated else "interactive"
        if job_class is None:
            return  # job_class() already answered 400
        metered = gated and not self.bypassed()
        # One pure selection: capability, tier, named-model override, channel.
        # The log line below is derived from its result, never written twice.
        signals, stale, error = None, False, ""
        if metered:
            reading = self.collect_signals()
            signals, stale, error = reading.signals, reading.stale, reading.error
        route = select_route(payload=payload, job_class=job_class,
                             metered=metered, settings=self.settings,
                             signals=signals, stale=stale, error=error,
                             required_tier=self.headers.get(
                                 "X-Required-Tier", ""))
        if route.status >= 400:
            if gated:
                self._log_route(route, job_class, metered)
            if route.refused:
                return self.refuse(route.decision, error, route.stale)
            extra = ({"Retry-After": str(route.retry_after_s)}
                     if route.retry_after_s and route.status == 503 else None)
            return self.send_json(route.status, {"error": {
                "type": route.error_type,
                "message": route.error_message}}, extra)
        if not gated:
            return self.emit(*self.forward(body, route.channel),
                             {"X-Fluxibri-Request": self.request_id})

        budget_wh = self.settings.policy.background_energy_budget_wh
        if metered and job_class == "background" and budget_wh:
            # Pool peers have known draw inside the primary's envelope. The
            # energy ledger is checked before reserving a half-open probe.
            blocked = self.budget_block(route.channel)
            if blocked:
                reason, retry = blocked
                denied = _replace(route, status=503, error_type="power_budget",
                                  error_message=reason, retry_after_s=retry)
                self._log_route(denied, job_class, metered)
                return self.send_json(503, {"error": {
                    "type": "power_budget", "message": reason,
                    "budget_wh": budget_wh}}, {"Retry-After": str(retry)})

        candidates = pool_routes(route, payload, self.settings)
        available = surplus_w(signals, self.settings.policy) if metered else None
        # A battery or tariff grant can pay for one small request. It cannot
        # extend that grant to concurrent work on additional workers.
        single = (metered and route.decision.tier == "small"
                  and available < self.settings.policy.small_threshold_w)
        started = time.monotonic()
        chosen, blocked = self.inflight.acquire(candidates, self.settings, self.circuits,
                                               available_w=available, single=single,
                                               attempt=started)
        if blocked:
            kind, wait = blocked
            channel = route.channel.name
            if kind == "circuit":
                self.wanted[channel] = self.wanted.get(channel, 0) + 1
                status, error_type = 503, "upstream"
                reason = "channel %r is cooling down after upstream errors" % channel
            elif kind == "busy":
                status, error_type = 429, "capacity"
                reason = "all eligible model slots are busy"
            else:
                status, error_type = 503, "power_busy"
                reason = "not enough surplus for another active model request"
            denied = _replace(route, status=status, error_type=error_type,
                              error_message=reason, retry_after_s=wait)
            self._log_route(denied, job_class, metered,
                            circuit="open" if kind == "circuit" else None)
            return self.send_json(status, {"error": {
                "type": error_type, "message": reason}},
                {"Retry-After": str(wait), "X-Fluxibri-Error-Type": error_type})
        try:
            return self.forward_admitted(body, payload, chosen, job_class, metered, started)
        finally:
            self.inflight.release(chosen.channel)

    def forward_admitted(self, body, payload, route, job_class, metered, started):
        channel, routed = route.channel, route.served_model
        headers = {}
        decision = route.decision
        if decision is not None:
            headers["X-Power-Tier"] = decision.tier
            headers["X-Power-Surplus-W"] = str(int(decision.surplus_w))
            headers["X-Power-Model"] = decision.model
            headers["X-Power-Job-Class"] = job_class
        elif route.pool_tier:
            headers["X-Power-Model"] = routed
        if (metered and job_class == "background"
                and self.settings.policy.background_energy_budget_wh > 0):
            headers["X-Power-Wh-Remaining"] = str(self.energy.snapshot(
                self.settings.policy.background_energy_budget_wh)["remaining_wh"])
        if isinstance(payload, dict):
            payload["model"] = routed
            # Channel defaults ride along last: caller fields win, so a client
            # that knows what it wants is never overridden by the channel.
            for key, value in (channel.params or {}).items():
                payload.setdefault(key, value)
            if decision is not None and decision.max_tokens:
                requested = (payload.get("max_tokens"), payload.pop("max_completion_tokens", None))
                payload["max_tokens"] = min(
                    [decision.max_tokens] + [n for n in requested if type(n) is int and n > 0])
            body = json.dumps(payload).encode("utf-8")
        headers["X-Fluxibri-Request"] = self.request_id
        headers["X-Fluxibri-Channel"] = channel.name
        self._log_route(route, job_class, metered, payload=payload)
        if (isinstance(payload, dict) and payload.get("stream") is True
                and self.path.startswith("/v1/chat")):
            # the answer flows as SSE; tier headers still travel, refusals
            # never got here (they are answered above, before any byte)
            return self.forward_stream(body, channel, headers, metered, job_class, started)
        status, resp_headers, data = self.forward(body, channel)
        outcome = "complete" if status < 500 else "upstream_error"
        self.finish_forward(channel, metered, job_class, started, status, False, outcome)
        return self.emit(status, resp_headers, data, headers)

    def finish_forward(self, channel, metered, job_class, started, status, streaming,
                       outcome, first_data_ms=None):
        seconds = time.monotonic() - started
        if outcome == "client_closed":
            self.circuits.cancel_probe(channel.name, started)
        else:
            self.circuits.record(channel.name, ok=outcome == "complete", attempt=started)
        if metered:
            self.ledger.charge(channel.name, channel.draw_w, seconds)
            if job_class == "background":
                self.energy.charge(channel.draw_w * seconds / 3600.0)
        gate_log("gate.forward", id=self.request_id, channel=channel.name,
                 status=status, stream=streaming, outcome=outcome,
                 first_data_ms=first_data_ms, duration_ms=round(seconds * 1000))

    def route(self, model):
        channel_name, upstream_model = self.settings.route_for(model)
        return self.settings.channels[channel_name], upstream_model

    def build_request(self, body, channel):
        url = upstream_url(channel.base, self.path)
        request = urllib.request.Request(url, data=body or None, method=self.command)
        sent = set()
        for key, value in self.headers.items():
            if key.lower() in ("host", "content-length", "connection",
                               "x-required-tier"):
                continue
            sent.add(key.lower())
            request.add_header(key, value)
        # A keyed upstream gets its header from the channel when the caller
        # does not supply one. The gate never returns the configured key.
        for key, value in (channel.headers or {}).items():
            if key.lower() not in sent:
                request.add_header(key, value)
        return request

    def emit(self, status, resp_headers, data, extra_headers):
        """One buffered answer to the client — the shape the streaming path
        falls back to when the upstream errored before any event."""
        self.send_response(status)
        overridden = {key.lower() for key in extra_headers}
        for key, value in resp_headers:
            if key.lower() in overridden or key.lower() in (
                    "transfer-encoding", "connection", "content-length"):
                continue
            self.send_header(key, value)
        for key, value in extra_headers.items():
            self.send_header(key, value)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def forward_stream(self, body, channel, extra_headers, metered, job_class, started):
        """Forward immediately and distinguish a completed stream from a dropped one."""
        try:
            response = self.open_upstream(body, channel)
        except (OSError, http.client.HTTPException) as exc:
            self.finish_forward(channel, metered, job_class, started, 502, False, "upstream_error")
            return self.emit(502, [("Content-Type", "application/json")],
                             self.upstream_error(channel, str(exc)), extra_headers)
        if response.headers.get_content_type() != "text/event-stream" or response.status >= 400:
            status, headers, data = self.read_upstream(response, channel)
            outcome = "complete" if status < 500 else "upstream_error"
            self.finish_forward(channel, metered, job_class, started, status, False, outcome)
            return self.emit(status, headers, data, extra_headers)

        outcome, first_data_ms, done = None, None, False
        try:
            self.send_response(response.status)
            self.send_header("Content-Type", "text/event-stream")
            self.send_header("Cache-Control", "no-cache")
            self.send_header("Connection", "close")
            self.close_connection = True
            for key, value in extra_headers.items():
                self.send_header(key, value)
            self.end_headers()
            while True:
                try:
                    line = response.readline()
                except (OSError, http.client.HTTPException):
                    outcome = "upstream_error"
                    break
                if not line:
                    outcome = "upstream_truncated"
                    break
                stripped = line.strip()
                if stripped.startswith(b"data:"):
                    data = stripped[5:].strip()
                    if data == b"[DONE]":
                        done = True
                    elif data and first_data_ms is None:
                        first_data_ms = round((time.monotonic() - started) * 1000)
                self.wfile.write(line)
                self.wfile.flush()
                if done and not stripped:
                    outcome = "complete"
                    break
            if outcome in ("upstream_error", "upstream_truncated"):
                message = self.upstream_error(channel, "stream ended before its completion marker")
                self.wfile.write(b"\n\nevent: error\ndata: " + message + b"\n\n")
                self.wfile.flush()
        except OSError:
            outcome = outcome or "client_closed"
        finally:
            response.close()
            self.finish_forward(channel, metered, job_class, started, response.status,
                                True, outcome, first_data_ms=first_data_ms)

    @staticmethod
    def upstream_error(channel, detail):
        return json.dumps({"error": {"type": "upstream",
                                     "message": "%s: %s" % (channel.name, detail)}}).encode()

    def open_upstream(self, body, channel):
        try:
            return urllib.request.urlopen(self.build_request(body, channel), timeout=channel.timeout)
        except urllib.error.HTTPError as error:
            return error

    def read_upstream(self, response, channel):
        with response:
            try:
                return response.status, list(response.headers.items()), response.read()
            except (OSError, http.client.HTTPException) as exc:
                return 502, [("Content-Type", "application/json")], self.upstream_error(channel, str(exc))

    def forward(self, body, channel=None):
        channel = channel or self.settings.default_channel()
        try:
            return self.read_upstream(self.open_upstream(body, channel), channel)
        except (OSError, http.client.HTTPException) as exc:
            return 502, [("Content-Type", "application/json")], self.upstream_error(channel, str(exc))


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
    Handler.sampler = Sampler(settings.endpoint, settings.timeout, settings.ttl,
                              settings.policy, stale_max=settings.stale_max)
    Handler.grants = Grants()  # a restart starts from no grants, by design
    Handler.circuits = Circuits()
    Handler.inflight = InFlight()
    Handler.ledger = ChannelLedger()
    Handler.wanted = {}
    try:
        server = ThreadingHTTPServer((settings.bind, settings.port), Handler)
        server.daemon_threads = True
    except OSError as exc:
        print("cannot bind %s:%d: %s" % (settings.bind, settings.port, exc), file=sys.stderr)
        print("another service on that port? set POWERGATE_PORT, or stop the model "
              "server first.", file=sys.stderr)
        return 1

    print("powergate on %s:%d -> %s (mode=%s, channels: %s)"
          % (settings.bind, settings.port, settings.upstream, settings.mode,
             ", ".join("%s/%s" % (c.name, c.capability)
                       for c in settings.channels.values())), file=sys.stderr)
    # The routing table once per start: a decision line is only readable if
    # the reader knows which name maps to which channel.
    print("  routes: " + (", ".join(
        "%s -> %s" % (model, channel)
        for model, (channel, _upstream) in sorted(settings.routes.items()))
        or "(none)"), file=sys.stderr)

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
