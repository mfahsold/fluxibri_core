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
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(REPO / "powergate"))

from config import DEFAULTS  # noqa: E402 - path set above
from telemetry import MEASUREMENT_KEYS, TIME_KEYS, finite_number, sample_timestamp, signals_from
from policy import Policy, decide, policy_from_json, surplus_w  # noqa: E402 - path set above

KNOWN_KEYS = MEASUREMENT_KEYS.union(TIME_KEYS)


def fetch(url, timeout):
    with urllib.request.urlopen(url, timeout=timeout) as response:
        body = response.read()
        content_type = response.headers.get("Content-Type", "")
    if "json" not in content_type.lower():
        raise ValueError("Content-Type is %r, expected application/json"
                         % (content_type or "missing"))
    return json.loads(body.decode("utf-8"))


def validate(payload, max_age, clock_skew):
    problems = []
    warnings = []
    try:
        signals_from(payload)
        stamp = sample_timestamp(payload)
    except ValueError as exc:
        return [str(exc)], warnings
    for key in sorted(set(payload) & MEASUREMENT_KEYS):
        if isinstance(payload[key], str):
            warnings.append("%s is a string; send a JSON number" % key)
    unused = sorted(set(payload) - KNOWN_KEYS)
    if unused:
        warnings.append("unused keys: %s" % ", ".join(unused))

    if stamp is not None:
        age = time.time() - stamp
        if age > max_age:
            problems.append("snapshot is %.0fs old; ENERGY_STALE_MAX is %gs" % (age, max_age))
        if age < -clock_skew:
            problems.append("snapshot is dated %.0fs in the future; ENERGY_TTL is %gs"
                            % (-age, clock_skew))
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
        errors = policy.validate()
        if errors:
            raise ValueError(", ".join(errors))
        limit = finite_number(os.environ.get(
            "ENERGY_STALE_MAX", DEFAULTS["ENERGY_STALE_MAX"]))
        ttl = finite_number(os.environ.get(
            "ENERGY_TTL", DEFAULTS["ENERGY_TTL"]))
        if ttl < 0 or limit < ttl:
            raise ValueError("ENERGY_TTL must be between zero and ENERGY_STALE_MAX")
    except (ValueError, json.JSONDecodeError) as exc:
        print("policy is not valid: %s" % exc, file=sys.stderr)
        return 2

    models = {tier: os.environ.get(key, DEFAULTS[key])
              for tier, key in (("small", "MODEL_SMALL"), ("large", "MODEL_LARGE"))}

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

    problems, warnings = validate(samples[-1], limit, ttl)
    for warning in warnings:
        print("warning: " + warning, file=sys.stderr)
    if problems:
        print("exporter does not satisfy the contract:", file=sys.stderr)
        for problem in problems:
            print("  - " + problem, file=sys.stderr)
        return 1

    signals = signals_from(samples[-1])
    decision = decide(signals, policy, models)
    print("exporter ok (%d sample(s) in %.0f ms)" % (len(samples), (time.time() - started) * 1000))
    print("  pv_w            %8g W" % signals.pv_w)
    print("  load_w          %8g W" % signals.load_w)
    print("  battery_soc     %8g %%" % signals.battery_soc)
    print("  battery_charge  %8g W" % signals.battery_charge_w)
    if signals.price_eur_kwh is not None:
        print("  price           %8g EUR/kWh" % signals.price_eur_kwh)
    if signals.grid_renewable_pct is not None:
        print("  grid_renewable  %8g %%" % signals.grid_renewable_pct)
    if signals.grid_co2_g_kwh is not None:
        print("  grid_co2        %8g g/kWh" % signals.grid_co2_g_kwh)
    if signals.surplus_price_eur_kwh is not None:
        print("  surplus_price   %8g EUR/kWh" % signals.surplus_price_eur_kwh)
    print("  surplus         %8g W" % surplus_w(signals, policy))
    verdict = "allow %s" % decision.tier if decision.allowed else "refuse: " + decision.reason
    print("  decision        %s" % verdict)
    if decision.allowed:
        print("  model           %s, max %d tokens" % (decision.model, decision.max_tokens))

    if len(samples) > 1:
        first = samples[0]
        try:
            pv_first = signals_from(first).pv_w
        except ValueError as exc:
            print("initial sample was invalid: %s" % exc, file=sys.stderr)
            return 1
        pv_last = signals.pv_w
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
