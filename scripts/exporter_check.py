#!/usr/bin/env python3
"""Check that an exporter's JSON can drive the power gate.

The gate is tolerant: it accepts several field names, fills missing values,
and parses numbers from strings. That tolerance makes a broken exporter easy
to miss. This script fetches the endpoint, validates every field the gate
would read, and prints the decision the gate would take right now.

    python3 scripts/exporter_check.py --url http://127.0.0.1:9100/energy
    python3 scripts/exporter_check.py --url ... --gate http://127.0.0.1:8091
    python3 scripts/exporter_check.py --url ... --samples 2 --interval 5

Exit 1 means the gate would refuse or misread the signal; warnings do not fail.
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO / "powergate"))

import server as gateserver  # noqa: E402 - path set above
from budget import Policy, decide, policy_from_json, surplus_w  # noqa: E402 - path set above

KNOWN_KEYS = set(gateserver.PV_KEYS + gateserver.LOAD_KEYS + gateserver.SOC_KEYS
                 + gateserver.CHARGE_KEYS + gateserver.PRICE_KEYS
                 + ("price_cents", "ts", "timestamp", "updated_at", "time"))

TIME_KEYS = ("ts", "timestamp", "updated_at", "time")


def fetch(url, timeout):
    with urllib.request.urlopen(url, timeout=timeout) as response:
        body = response.read()
        content_type = response.headers.get("Content-Type", "")
    if "json" not in content_type.lower():
        raise ValueError("Content-Type is %r, expected application/json"
                         % (content_type or "missing"))
    return json.loads(body.decode("utf-8"))


def numeric(value):
    if isinstance(value, bool):
        return False
    if isinstance(value, (int, float)):
        return True
    if isinstance(value, str):
        try:
            float(value)
            return True
        except ValueError:
            return False
    return False


def timestamp_age(payload):
    """Seconds since the snapshot's own timestamp, or None when it has none."""
    for key in TIME_KEYS:
        if key not in payload:
            continue
        raw = payload[key]
        if isinstance(raw, (int, float)) or (isinstance(raw, str) and raw.isdigit()):
            seconds = float(raw)
            if seconds > 1e11:      # milliseconds
                seconds /= 1000.0
            return max(0.0, time.time() - seconds)
        if isinstance(raw, str):
            try:
                parsed = datetime.fromisoformat(raw.replace("Z", "+00:00"))
            except ValueError:
                return None
            if parsed.tzinfo is None:
                parsed = parsed.replace(tzinfo=timezone.utc)
            return max(0.0, (datetime.now(timezone.utc) - parsed).total_seconds())
    return None


def validate(payload):
    problems = []
    warnings = []
    if not isinstance(payload, dict):
        return ["expected a JSON object, got %s" % type(payload).__name__], warnings

    if not any(key in payload for key in gateserver.PV_KEYS):
        problems.append("no PV field; accepted: %s" % ", ".join(gateserver.PV_KEYS))
    for key in sorted(set(payload) & KNOWN_KEYS):
        if key in TIME_KEYS:
            continue
        if not numeric(payload[key]):
            problems.append("%s is %r, the gate will skip it (needs a number)"
                            % (key, payload[key]))
        elif isinstance(payload[key], str):
            warnings.append("%s is a string; send a JSON number to avoid rounding surprises"
                            % key)
    unused = sorted(set(payload) - KNOWN_KEYS)
    if unused:
        warnings.append("unused keys: %s" % ", ".join(unused))

    pv = gateserver.first(payload, gateserver.PV_KEYS)
    if pv < 0:
        warnings.append("pv_w is negative (%g); the gate will see no surplus" % pv)
    soc = gateserver.first(payload, gateserver.SOC_KEYS)
    if not 0 <= soc <= 100:
        warnings.append("battery_soc is %g, expected 0-100" % soc)

    age = timestamp_age(payload)
    if age is not None and age > 60:
        warnings.append("snapshot is %.0fs old; the gate refuses after ENERGY_STALE_MAX" % age)
    return problems, warnings


def gate_decision(base, timeout):
    url = base.rstrip("/") + "/power"
    payload = fetch(url, timeout)
    return payload.get("decision", {})


def main(argv=None):
    parser = argparse.ArgumentParser(description="Validate a plant exporter against the gate contract")
    parser.add_argument("--url", required=True, help="exporter endpoint, e.g. http://host:9100/energy")
    parser.add_argument("--gate", help="optional gate base URL; also reads its /power decision")
    parser.add_argument("--timeout", type=float, default=5.0)
    parser.add_argument("--policy", default=os.environ.get("POLICY_JSON", ""),
                        help="policy JSON (default: POLICY_JSON, else built-in defaults)")
    parser.add_argument("--samples", type=int, default=1,
                        help="fetch N times; 2 shows whether the values move at all")
    parser.add_argument("--interval", type=float, default=5.0, help="seconds between samples")
    args = parser.parse_args(argv)

    try:
        policy = policy_from_json(args.policy) if args.policy.strip() else Policy()
    except (ValueError, json.JSONDecodeError) as exc:
        print("policy is not valid: %s" % exc, file=sys.stderr)
        return 2

    models = {"small": os.environ.get("MODEL_SMALL", "bonsai-9b"),
              "large": os.environ.get("MODEL_LARGE", "bonsai-27b")}

    samples = []
    started = time.time()
    for index in range(max(1, args.samples)):
        if index:
            time.sleep(args.interval)
        try:
            samples.append(fetch(args.url, args.timeout))
        except (urllib.error.URLError, OSError, ValueError) as exc:
            print("exporter unreachable: %s" % exc, file=sys.stderr)
            print("start the exporter and check the URL; see docs/power-signals.md", file=sys.stderr)
            return 1

    problems, warnings = validate(samples[-1])
    for warning in warnings:
        print("warning: " + warning, file=sys.stderr)
    if problems:
        print("exporter does not satisfy the contract:", file=sys.stderr)
        for problem in problems:
            print("  - " + problem, file=sys.stderr)
        return 1

    signals = gateserver.signals_from(samples[-1])
    decision = decide(signals, policy, models)
    print("exporter ok (%d sample(s) in %.0f ms)" % (len(samples), (time.time() - started) * 1000))
    print("  pv_w            %8g W" % signals.pv_w)
    print("  load_w          %8g W" % signals.load_w)
    print("  battery_soc     %8g %%" % signals.battery_soc)
    print("  battery_charge  %8g W" % signals.battery_charge_w)
    if signals.price_eur_kwh is not None:
        print("  price           %8g EUR/kWh" % signals.price_eur_kwh)
    print("  surplus         %8g W" % surplus_w(signals, policy))
    verdict = "allow %s" % decision.tier if decision.allowed else "refuse: " + decision.reason
    print("  decision        %s" % verdict)
    if decision.allowed:
        print("  model           %s, max %d tokens" % (decision.model, decision.max_tokens))

    if len(samples) > 1:
        first, last = samples[0], samples[-1]
        pv_first = gateserver.first(first, gateserver.PV_KEYS)
        pv_last = gateserver.first(last, gateserver.PV_KEYS)
        if pv_first == pv_last:
            print("warning: pv_w stayed at %g for %gs; is the exporter updating?"
                  % (pv_last, args.interval), file=sys.stderr)

    if args.gate:
        try:
            remote = gate_decision(args.gate, args.timeout)
        except (urllib.error.URLError, OSError, ValueError) as exc:
            print("gate check failed: %s" % exc, file=sys.stderr)
            return 1
        print("  gate            %s -> %s" % (args.gate.rstrip("/"),
                                              remote.get("tier", "unknown")))
        if remote.get("tier") != decision.tier:
            print("warning: the gate decided %r, this check %r; do both use the same POLICY_JSON?"
                  % (remote.get("tier"), decision.tier), file=sys.stderr)
    return 0


if __name__ == "__main__":
    sys.exit(main())
