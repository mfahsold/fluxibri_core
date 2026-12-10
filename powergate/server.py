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
  POWERGATE_PORT     default 8091 (the one gate port, docs/architecture.md)
  POWERGATE_MODE     on (default) or off to bypass gating
  POLICY_JSON        JSON object overriding Policy fields
  BYPASS_TOKEN       when set, X-Power-Bypass must match to skip gating
  MODEL_SMALL        tier model; "channel:name" pins it to a channel
  MODEL_LARGE        tier model (tier defaults live in policy.py)
  CHANNELS_JSON      JSON {name: {base, capability, timeout_s?, session_base?,
                     models?[]}}; capability is text|vision|voice, the energy
                     class follows from it.
                     Without it the single UPSTREAM_BASE is the whole table.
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
import json
import os
from dataclasses import replace as _replace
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

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import config  # noqa: E402 - path set above
from policy import (  # noqa: E402 - path set above
    Signals,
    decide,
    decide_voice,
    surplus_w,
)
from routing import image_parts, select_route  # noqa: E402 - path set above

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


class Sampler:
    """Caches the plant snapshot so a burst of requests costs one fetch.

    Every real fetch is also recorded as a (time, surplus) point, which is
    what /power reports as a trend. This is a regression over observed
    signals, not a forecast: it can say "the surplus rose 40 W/min for the
    last ten minutes", it cannot know a cloud is coming. Too few samples
    means no number at all, never a guessed one.
    """

    def __init__(self, endpoint, timeout, ttl, policy):
        self.endpoint = endpoint
        self.timeout = timeout
        self.ttl = ttl
        self.policy = policy
        self.lock = threading.Lock()
        self.signals = Signals()
        self.fetched_at = 0.0
        self.last_error = ""
        self.samples = deque(maxlen=512)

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
                self._record(self.fetched_at, surplus_w(self.signals, self.policy))
            except (urllib.error.URLError, OSError, ValueError, json.JSONDecodeError) as exc:
                self.last_error = str(exc)
            return self.signals, time.time() - self.fetched_at, self.last_error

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
        s_now = last_s + slope * (time.time() - last_t) / 60.0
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

    def blocked(self, channel: str) -> int:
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
            row["probing"] = True
            return 0

    def record(self, channel: str, ok: bool) -> None:
        now = time.monotonic()
        with self._lock:
            row = self._rows.setdefault(
                channel, {"failures": 0, "open_until": 0.0, "probing": False})
            if ok:
                row.update(failures=0, open_until=0.0, probing=False)
                return
            if row["probing"]:
                row.update(open_until=now + self.cooldown_s, probing=False,
                           failures=0)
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
            return Signals(pv_w=10_000, load_w=0), 0.0, ""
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
            signals, age, error = self.collect_signals()
            stale = error and age > self.settings.stale_max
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
            if stale and decision.allowed:
                # A stale snapshot means "we do not know", and unknown is a
                # no — the proxy refuses on it, so /power must not promise.
                decision = _replace(decision, allowed=False,
                                    reason="stale power signal",
                                    retry_after_s=decision.retry_after_s or 60)
            start_s, len_s = self.sampler.window(self.affordable_bar(wanted))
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
                "age_s": round(age, 1),
                "error": error,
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
                    "allowed": voice.allowed, "reason": voice.reason,
                    "seconds": voice.seconds, "surplus_w": voice.surplus_w,
                    "busy": self.grants.busy(),
                }
            return self.send_json(200, payload)
        if route == "/channels":
            channels_out = []
            ledger = self.ledger.snapshot()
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
        reason = "stale power signal" if stale else decision.reason
        # "power" is the gate saying not now; "power_budget" stays reserved
        # for the ledger's spent-for-today verdict, so clients can tell a
        # dark hour from a full day.
        return self.send_json(503, {
            "error": {"type": "power", "message": reason},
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
            signals, age, error = self.collect_signals()
            stale = error and age > self.settings.stale_max
            decision = decide_voice(signals, self.settings.policy, self.settings.voice_model)
            if stale or not decision.allowed:
                gate_log("gate.session", id=self.request_id, action="start",
                         capability="voice", channel=channel.name,
                         model=self.settings.voice_model, allowed=False,
                         surplus_w=decision.surplus_w,
                         reason="stale power signal" if stale else decision.reason,
                         retry_after_s=decision.retry_after_s or 60)
                return self.refuse(decision, error, stale)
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
            signals, age, error = self.collect_signals()
            stale = error and age > self.settings.stale_max
            decision = decide_voice(signals, self.settings.policy, self.settings.voice_model)
            if stale or not decision.allowed:
                self.grants.drop(grant_id)
                reason = "stale power signal" if stale else decision.reason
                gate_log("gate.session", id=self.request_id, action="renew",
                         grant=grant_id, allowed=False, surplus_w=decision.surplus_w,
                         reason="revoked: " + reason,
                         retry_after_s=decision.retry_after_s or 60)
                return self.send_json(410, {
                    "error": {"type": "session", "message": "revoked: " + reason},
                    "power": {**decision.__dict__, "error": error},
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

    def _log_route(self, route, job_class, metered, payload=None):
        fields = route.log_fields()
        fields.update(
            id=self.request_id, job_class=job_class, bypass=not metered,
            image_parts=image_parts(payload) or None)
        if isinstance(payload, dict):
            fields.update(
                max_tokens=payload.get("max_tokens"),
                messages=len(payload.get("messages") or []),
                tools=len(payload.get("tools") or []),
                stream=bool(payload.get("stream")))
        gate_log("gate.request", **fields)

    def proxy(self, gated):
        body, payload = self.read_body()
        headers = {}
        job_class = self.job_class() if gated else "interactive"
        if job_class is None:
            return  # job_class() already answered 400
        metered = gated and not self.bypassed()
        # One pure selection: capability, tier, named-model override, channel.
        # The log line below is derived from its result, never written twice.
        signals, stale, error = None, False, ""
        if metered:
            signals, age, error = self.collect_signals()
            stale = error and age > self.settings.stale_max
        route = select_route(payload=payload, job_class=job_class,
                             metered=metered, settings=self.settings,
                             signals=signals, stale=stale, error=error,
                             required_tier=self.headers.get(
                                 "X-Required-Tier", ""))
        channel, routed = route.channel, route.served_model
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
        decision = route.decision
        if decision is not None:
            headers["X-Power-Tier"] = decision.tier
            headers["X-Power-Surplus-W"] = str(int(decision.surplus_w))
            headers["X-Power-Model"] = decision.model
            headers["X-Power-Job-Class"] = job_class
            if decision.max_tokens and isinstance(payload, dict):
                requested = payload.get("max_tokens")
                if not isinstance(requested, int) or requested > decision.max_tokens:
                    payload["max_tokens"] = decision.max_tokens
        if (metered and job_class == "background"
                and self.settings.policy.background_energy_budget_wh > 0):
            blocked = self.budget_block(channel)
            if blocked:
                reason, retry = blocked
                gate_log("gate.request", id=self.request_id,
                         capability=route.capability, job_class=job_class,
                         requested=route.requested or "-",
                         model=routed or "-", channel=channel.name,
                         allowed=False, reason=reason, retry_after_s=retry)
                return self.send_json(503, {"error": {
                    "type": "power_budget", "message": reason,
                    "budget_wh": self.settings.policy.background_energy_budget_wh,
                }}, {"Retry-After": str(retry)})
            headers["X-Power-Wh-Remaining"] = str(self.energy.snapshot(
                self.settings.policy.background_energy_budget_wh)["remaining_wh"])
        wait = self.circuits.blocked(channel.name)
        if wait:
            # Fail closed and fast: the channel just failed repeatedly, so the
            # honest answer is a refusal with its name - never a quiet reroute.
            self.wanted[channel.name] = self.wanted.get(channel.name, 0) + 1
            gate_log("gate.request", id=self.request_id,
                     capability=route.capability, job_class=job_class,
                     requested=route.requested or "-", model=routed or "-",
                     channel=channel.name, allowed=False, circuit="open",
                     reason="channel cooling down after upstream errors",
                     retry_after_s=wait)
            return self.send_json(503, {"error": {
                "type": "upstream", "message":
                    "channel %r is cooling down after upstream errors; retry in %d s"
                    % (channel.name, wait)}}, {"Retry-After": str(wait)})
        if isinstance(payload, dict):
            payload["model"] = routed
            # Channel defaults ride along last: caller fields win, so a client
            # that knows what it wants is never overridden by the channel.
            for key, value in (channel.params or {}).items():
                payload.setdefault(key, value)
            body = json.dumps(payload).encode("utf-8")
        headers["X-Fluxibri-Request"] = self.request_id
        if gated:
            self._log_route(route, job_class, metered, payload=payload)
        started = time.monotonic()
        if (isinstance(payload, dict) and payload.get("stream") is True
                and self.path.startswith("/v1/chat")):
            # the answer flows as SSE; tier headers still travel, refusals
            # never got here (they are answered above, before any byte)
            return self.forward_stream(body, channel, headers, metered, job_class, started)
        status, resp_headers, data = self.forward(body, channel)
        if gated:
            self.circuits.record(channel.name, ok=status < 500)
        if metered:
            seconds = time.monotonic() - started
            self.ledger.charge(channel.name, channel.draw_w, seconds)
            if job_class == "background" and status < 400:
                self.energy.charge(channel.draw_w * seconds / 3600.0)
        if gated:
            gate_log("gate.forward", id=self.request_id, channel=channel.name,
                     status=status, stream=False,
                     duration_ms=round((time.monotonic() - started) * 1000))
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
        # A keyed upstream (omarchy's share proxy keeps the recipe's key check)
        # gets its header from the channel: the caller's own header wins, the
        # channel fills only what the caller did not send. Nobody outside the
        # gate ever learns the key, and no client can be locked out by it.
        for key, value in (channel.headers or {}).items():
            if key.lower() not in sent:
                request.add_header(key, value)
        return request

    def emit(self, status, resp_headers, data, extra_headers):
        """One buffered answer to the client — the shape the streaming path
        falls back to when the upstream errored before any event."""
        self.send_response(status)
        for key, value in resp_headers:
            if key.lower() in ("transfer-encoding", "connection", "content-length"):
                continue
            self.send_header(key, value)
        for key, value in extra_headers.items():
            self.send_header(key, value)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def forward_stream(self, body, channel, extra_headers, metered, job_class, started):
        """SSE pass-through (decision record 2026-12-01): the decision stays
        the gate's — refusals were answered as 503 JSON BEFORE this point —
        but a granted stream moves chunk by chunk, so the voice chain can
        speak while the engine is still generating. A client that leaves
        mid-stream closes the upstream too: nobody keeps generating for a
        room that stopped listening.
        """
        try:
            response = urllib.request.urlopen(
                self.build_request(body, channel), timeout=channel.timeout)
        except urllib.error.HTTPError as exc:
            self.circuits.record(channel.name, ok=exc.code < 500)
            gate_log("gate.forward", id=self.request_id, channel=channel.name,
                     status=exc.code, stream=True,
                     duration_ms=round((time.monotonic() - started) * 1000))
            return self.emit(exc.code, list(exc.headers.items()), exc.read(), extra_headers)
        except (urllib.error.URLError, OSError) as exc:
            self.circuits.record(channel.name, ok=False)
            data = json.dumps({"error": {"type": "upstream",
                                         "message": "%s: %s" % (channel.name, exc)}}).encode("utf-8")
            gate_log("gate.forward", id=self.request_id, channel=channel.name,
                     status=502, stream=True,
                     duration_ms=round((time.monotonic() - started) * 1000))
            return self.emit(502, [("Content-Type", "application/json")], data, extra_headers)
        self.send_response(response.status)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.send_header("Connection", "close")
        self.close_connection = True
        for key, value in extra_headers.items():
            self.send_header(key, value)
        self.end_headers()
        gone = False
        try:
            # line-wise, because that is what an event stream is: a buffered
            # block read would sit on 64 kB of hurry and arrive too late
            # for a voice that already knows its first sentence
            while True:
                line = response.readline()
                if not line:
                    break
                self.wfile.write(line)
                self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError, OSError):
            gone = True               # the listener left; stop generating
        finally:
            response.close()
        self.circuits.record(channel.name, ok=True)
        if metered:
            seconds = time.monotonic() - started
            self.ledger.charge(channel.name, channel.draw_w, seconds)
            if job_class == "background":
                self.energy.charge(channel.draw_w * seconds / 3600.0)
        gate_log("gate.forward", id=self.request_id, channel=channel.name,
                 status=response.status, stream=True,
                 duration_ms=round((time.monotonic() - started) * 1000),
                 client_gone=gone or None)

    def forward(self, body, channel=None):
        channel = channel or self.settings.default_channel()
        request = self.build_request(body, channel)
        try:
            with urllib.request.urlopen(request, timeout=channel.timeout) as response:
                return response.status, list(response.headers.items()), response.read()
        except urllib.error.HTTPError as exc:
            return exc.code, list(exc.headers.items()), exc.read()
        except (urllib.error.URLError, OSError) as exc:
            return 502, [("Content-Type", "application/json")], json.dumps(
                {"error": {"type": "upstream", "message": "%s: %s" % (channel.name, exc)}}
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
    Handler.sampler = Sampler(settings.endpoint, settings.timeout, settings.ttl,
                              settings.policy)
    Handler.grants = Grants()  # a restart starts from no grants, by design
    Handler.circuits = Circuits()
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
