#!/usr/bin/env python3
"""Check the Fluxibri chain and say what is broken, not just that it is.

The gate, the model server and the editor bridge fail in different ways and
all of them look like "it does not work". This walks the chain from the
outside: is anything listening, which component is it, what does the gate
decide right now, does the model list answer, and (optionally) does a real
prompt survive the round trip.

Standard library only, so it runs wherever the gate runs.

    python3 scripts/doctor.py                  # configured Powergate
    python3 scripts/doctor.py --acp
    python3 scripts/doctor.py --url http://127.0.0.1:8090
    python3 scripts/doctor.py --timeout 10

Exit code 0 when nothing failed, 1 when a check failed.
"""

from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
import os
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

OK = "ok"
WARN = "warn"
FAIL = "fail"
SKIP = "skip"

HERE = os.path.dirname(os.path.abspath(__file__))
BRIDGE = os.path.join(HERE, "..", "bridges", "acp", "bridge.py")
ROOT = os.path.dirname(HERE)
if ROOT not in sys.path:
    sys.path.insert(0, ROOT)

from fluxibri.api import ApiError, ControlClient
from fluxibri.config import ConfigError, default_gate_url, default_path, default_socket, load
from fluxibri.fleet import on_demand_addresses, worker_address
from fluxibri.ui_strings import t


class Report:
    def __init__(self):
        self.rows = []
        self.hints = []
        self.failed = False

    def add(self, state, name, detail, hint=None):
        self.rows.append((state, name, detail))
        if hint:
            self.hints.append(hint)
        if state == FAIL:
            self.failed = True

    def render(self):
        width = max(len(name) for _, name, _ in self.rows) if self.rows else 0
        for state, name, detail in self.rows:
            print("  %-4s %-*s  %s" % (state, width, name, detail))
        if self.hints:
            print("\nWhat to do:")
            for hint in self.hints:
                print("  - " + hint)
        counts = {}
        for state, _, _ in self.rows:
            counts[state] = counts.get(state, 0) + 1
        fails, warns = counts.get(FAIL, 0), counts.get(WARN, 0)
        print()
        if fails:
            print(f"Diagnostics found {fails} failed checks and {warns} warnings. Review the details above.")
        elif warns:
            print(f"Diagnostics passed with {warns} warnings.")
        else:
            print("All checks passed.")


def get(url, timeout):
    """Return (status, parsed body, seconds). Never raises for HTTP errors."""
    started = time.time()
    try:
        with urllib.request.urlopen(url, timeout=timeout) as response:
            raw = response.read()
            status = response.status
    except urllib.error.HTTPError as error:
        raw = error.read()
        status = error.code
    except (urllib.error.URLError, OSError) as error:
        return None, {"error": str(getattr(error, "reason", error))}, time.time() - started
    try:
        body = json.loads(raw.decode("utf-8", "replace"))
    except ValueError:
        body = {"raw": raw[:200].decode("utf-8", "replace")}
    return status, body, time.time() - started


def refusal_hint(body):
    power = body.get("power") or {}
    reason = (body.get("error") or {}).get("message") or power.get("reason") or "no surplus"
    retry = power.get("retry_after_s")
    text = "the gate is doing its job: " + str(reason)
    if retry:
        text += "; retry in %s s" % retry
    return text + "."


def check(url, timeout, with_acp, report):
    status, body, seconds = get(url + "/healthz", timeout)
    if status == 404:
        # llama.cpp has /health, not /healthz — the Pi's pi-llama. Fall back
        # rather than fail a box that is actually serving.
        status2, body2, seconds2 = get(url + "/health", timeout)
        if status2 == 200:
            # shape it like the model server body so the report says what it is
            status, body, seconds = 200, {"model": "llama.cpp (%s)" % body2.get("status")}, seconds2
        else:
            status = status2 or status
    if status is None:
        report.add(FAIL, "reachable", "%s does not answer: %s" % (url, body.get("error")),
                   "Check the configured Powergate URL and listener. "
                   "On an Apple Silicon workstation, run 'bash install.sh --core' to start the local services.")
        return
    if status != 200:
        report.add(FAIL, "reachable", "HTTP %d from /healthz" % status,
                   "inspect the process log; /healthz must answer 200 before anything else.")
        return

    kind = "model server" if "model" in body else "powergate" if "mode" in body else "unknown service"
    report.add(OK, "reachable", "%s at %s (%.0f ms)" % (kind, url, seconds * 1000))

    skip_models = ""
    if kind == "model server":
        ready = body.get("ready")
        if ready is False:
            report.add(WARN, "model", "%s is still loading" % body.get("model"),
                       "the first request pays the load; wait and run doctor again.")
        else:
            report.add(OK, "model", "%s ready" % body.get("model"))
    elif kind == "powergate":
        mode = body.get("mode")
        report.add(OK if mode == "on" else WARN, "mode", str(mode),
                   None if mode == "on" else "POWERGATE_MODE=off bypasses the budget; "
                   "do not leave it off in production.")
        status, power, _ = get(url + "/power", timeout)
        if status != 200:
            report.add(FAIL, "/power", "HTTP %s" % status,
                       "the gate answers /healthz but not /power; check the process "
                       "log — or this is the bare model server: on the workstation "
                       "the gate listens on POWERGATE_PORT (8091 by convention)")
        else:
            decision = power.get("decision") or {}
            signals = power.get("signals") or {}
            detail = "surplus %.0f W, tier %s, %s" % (
                decision.get("surplus_w", 0.0),
                decision.get("tier", "?"),
                "allowed" if decision.get("allowed") else "refused: " + str(decision.get("reason")),
            )
            report.add(OK, "/power", detail)
            if power.get("source") == "simulated":
                report.add(OK, "energy source", "simulated solar readings")
            age = power.get("age_s")
            if age is None:
                report.add(WARN, "signal", "no accepted exporter sample")
            else:
                report.add(OK, "signal", "age %.1f s (pv %.0f W, load %.0f W, soc %.0f %%)" % (
                    age, signals.get("pv_w", 0.0), signals.get("load_w", 0.0),
                    signals.get("battery_soc", 0.0)))
            if power.get("error"):
                report.add(WARN, "exporter", str(power["error"]),
                           "check the exporter data and timestamp with make check-exporter.")
            energy = power.get("energy")
            if energy:
                report.add(OK, "ledger", "background %g of %g Wh spent today" % (
                    energy["used_wh"], energy["budget_wh"]))
        skip_models = check_channels(url, timeout, report)

    if skip_models:
        report.add(SKIP, "models", skip_models)
    else:
        status, models, _ = get(url + "/v1/models", timeout)
        if status == 200:
            names = [item.get("id") for item in models.get("data") or [] if item.get("id")]
            report.add(OK, "models", ", ".join(names) if names else "endpoint lists no models")
        elif status == 503:
            report.add(WARN, "models", "HTTP 503 (refused for power)",
                       refusal_hint(models))
        elif status is None:
            report.add(FAIL, "models", str(models.get("error")),
                       "the model server behind the gate is not reachable.")
        else:
            report.add(FAIL, "models", "HTTP %s: %s" % (status, json.dumps(models)[:160]),
                       "the upstream model server is down, on the wrong port, or still loading.")

    if with_acp:
        if not os.path.exists(BRIDGE):
            report.add(SKIP, "acp", "bridge not found at " + BRIDGE)
            return
        started = time.time()
        result = subprocess.run(
            [sys.executable, BRIDGE, "--self-test", "--base-url", url + "/v1"],
            capture_output=True, text=True, timeout=timeout * 20,
        )
        took = time.time() - started
        answer = result.stdout.strip()
        detail = result.stderr.strip()[:200] or "bridge failed"
        if result.returncode == 0:
            report.add(OK, "acp", "bridge answered %r in %.1f s" % (answer, took))
        elif "surplus" in detail or "stale power signal" in detail:
            report.add(WARN, "acp", detail,
                       "the gate refused on purpose and the bridge forwarded the reason \u2014 "
                       "this is what a client sees when the plant is dark. Not a fault.")
        else:
            report.add(FAIL, "acp", detail,
                       "the bridge is fine but the prompt did not get an answer; check "
                       "the gate decision above and the model server log.")


def check_channels(url, timeout, report):
    """Probe resident channels and return a reason when model discovery should be skipped."""
    status, body, _ = get(url + "/channels", timeout)
    if status == 404:
        return ""  # an old gate without the channel table: single upstream, nothing to say
    if status != 200:
        report.add(WARN, "channels", "HTTP %s from /channels" % status,
                   "the gate does not expose its channel table; update powergate.")
        return t("fleet.unverified_models")
    def _probe(channel):
        host, port = worker_address(channel["base"])
        try:
            with socket.create_connection((host, port), timeout=timeout):
                return True, host, port
        except (OSError, socket.timeout):
            return False, host, port

    channels = body.get("channels") or []
    standby_addresses = on_demand_addresses(channels)
    to_probe = [c for c in channels if c.get("capability") != "voice"
                and worker_address(c["base"]) not in standby_addresses]
    probed = {}
    if to_probe:
        with ThreadPoolExecutor(max_workers=min(8, len(to_probe))) as pool:
            futures = {c["name"]: pool.submit(_probe, c) for c in to_probe}
            for cname, fut in futures.items():
                probed[cname] = fut.result()

    down = []
    for channel in channels:
        name = "%s/%s" % (channel["name"], channel["capability"])
        if worker_address(channel["base"]) in standby_addresses:
            report.add(SKIP, "channel " + name,
                       t("fleet.on_demand", inflight=channel.get("inflight", 0)))
        elif channel.get("capability") == "voice":
            # A voice server answers to its own transport (often a local
            # socket) only while a conversation runs; the gate never
            # proxies it. Probing it like a service would call every
            # quiet house broken. Its availability is the grant verdict.
            report.add(OK, "channel " + name,
                       "grant-controlled, not probed (see /power)")
        else:
            ok, host, port = probed[channel["name"]]
            if ok:
                report.add(OK, "channel " + name,
                           "%s:%d (class %s)" % (host, port, channel["energy_class"]))
            else:
                down.append(name)
    if down:
        report.add(WARN, "channels down", ", ".join(down),
                   "configured in CHANNELS_JSON but nothing listens; start it or "
                   "remove the channel. Requests routed there answer 502.")
    if body.get("voice_busy"):
        report.add(OK, "voice session", "one grant is live")
    # Powergate forwards this read to the first configured text channel.
    default = next((c for c in channels if c.get("capability") == "text"), None)
    if default and worker_address(default["base"]) in standby_addresses:
        return t("fleet.on_demand_models")
    return ""



def check_memory(directory, report):
    """The harness memory is files; a runtime check is a line count and a
    freshness look. Silence here means the loop is not writing, which is
    exactly the kind of quiet failure doctor exists to make loud."""
    journal = os.path.join(directory, "journal.jsonl")
    facts = os.path.join(directory, "facts.jsonl")
    if not os.path.isdir(directory):
        report.add(FAIL, "memory", "no directory at %s" % directory,
                   "start scheduler with --memory-dir %s" % directory)
        return
    episodes = 0
    newest = 0.0
    if os.path.exists(journal):
        with open(journal, encoding="utf-8") as handle:
            for line in handle:
                line = line.strip()
                if not line:
                    continue
                try:
                    episodes += 1
                    newest = max(newest, float(json.loads(line).get("ts", 0)))
                except ValueError:
                    continue
    live_facts = 0
    if os.path.exists(facts):
        with open(facts, encoding="utf-8") as handle:
            for line in handle:
                try:
                    if json.loads(line).get("valid_to") is None:
                        live_facts += 1
                except ValueError:
                    continue
    age = (time.time() - newest) if newest else None
    state = OK if episodes else WARN
    detail = "%d episodes, %d live facts" % (episodes, live_facts)
    hint = None
    if age is None:
        hint = "the journal is empty: finished tasks append here; run the loop and check again"
    elif age > 3 * 86400:
        hint = "last write %.0f h ago: is scheduler actually running with this --memory-dir?" % (age / 3600)
    report.add(state, "memory", detail + (" (last write %.0f h ago)" % (age / 3600) if age is not None else ""), hint)


def check_local_setup(timeout, report):
    try:
        status = ControlClient(default_socket(), timeout=timeout).workspace_status()
    except (ApiError, OSError, ValueError):
        if sys.platform == "darwin":
            report.add(WARN, "session service", "no response from the local socket",
                       "Run 'fluxibri service start' to install or start the user service.")
        return
    report.add(OK, "session service", "responding")
    setup = status.get("setup") if isinstance(status, dict) else None
    available = setup.get("pi_runner_available") if isinstance(setup, dict) else None
    if available is False:
        report.add(WARN, "Pi coding agent", "not available to the session service",
                   "Install Pi from https://docs.pi.dev/latest/quickstart "
                   "and run 'fluxibri service restart'.")
    elif available is True:
        report.add(OK, "Pi coding agent", "available to the session service")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--url", help="endpoint to check (default: configured Powergate)")
    parser.add_argument("--timeout", type=float, default=5.0, help="seconds per probe")
    parser.add_argument("--acp", action="store_true", help="also run a real prompt through the bridge")
    parser.add_argument("--memory-dir", default=os.environ.get("FLUXIBRI_MEMORY", ""),
                        help="also report the harness memory (journal + facts)")
    arguments = parser.parse_args(argv)
    report = Report()
    try:
        config = load()
    except ConfigError as error:
        explicit_url = bool(arguments.url or os.environ.get("FLUXIBRI_URL", "").strip())
        report.add(WARN if explicit_url else FAIL, "configuration",
                   "%s is invalid: %s" % (default_path(), error),
                   "Correct the configuration, then run diagnostics again.")
        if not explicit_url:
            report.render()
            return 1
        config = {}
    configured_gate = default_gate_url(config)
    url = (arguments.url or configured_gate).rstrip("/")
    print("Fluxibri doctor  " + url)
    try:
        check(url, arguments.timeout, arguments.acp, report)
    except subprocess.TimeoutExpired:
        report.add(FAIL, "acp", "the bridge did not answer in time",
                   "the model may be loading or the gate is waiting on a slow signal.")
    if arguments.memory_dir:
        check_memory(os.path.expanduser(arguments.memory_dir), report)
    if url == configured_gate and urllib.parse.urlparse(url).hostname in ("127.0.0.1", "::1", "localhost"):
        check_local_setup(arguments.timeout, report)
        from fluxibri.tasks import task_snapshot
        queue = task_snapshot()
        scheduler = queue["scheduler"]
        state = scheduler.get("state")
        unavailable = state in ("stopped", "unknown", "gate_unavailable", "queue_error")
        report.add(WARN if unavailable and queue["pending"] else SKIP if unavailable else OK,
                   "scheduler", scheduler["message"])
    report.render()
    return 1 if report.failed else 0


if __name__ == "__main__":
    sys.exit(main())
