#!/usr/bin/env python3
"""Lease an on-demand model channel: ask the gate, then start or stop its unit.

The gate stays the decision authority.  This sidecar runs on the workstation
and only acts on what the gate already says:

- **start** a whitelisted unit when the gate saw demand for its channel
  (``wanted`` in /channels grows only when a request was refused because the
  channel was cooling down) *and* ``/power`` allows the work;
- **stop** it after an idle window (no change in the channel's served-request
  ledger).

The unit whitelist is derived from tracked declarative worker profiles under
``deploy/hosts/*/workers/*.json`` (with optional channel-name overrides in each
host's ``install.json``): a unit not derived there cannot be started or
stopped, and a unit is bound to exactly one channel.  Nothing here grants power
- a denied /power means no start, however large the demand.

    python3 scripts/channel_lease.py --unit fluxibri-worker@cpu.service --once
    python3 scripts/channel_lease.py --unit fluxibri-worker@cpu.service --interval 60 --idle-minutes 15
    python3 scripts/channel_lease.py --unit fluxibri-worker@cpu.service --once --dry-run

Standard library only.
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import time
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.config import default_gate_url
from fluxibri.gate_http import fetch_gate_json, normalize_gate_url

if __package__:
    from ._hosts import hosts_file_path, load_hosts, load_profile_entries, validate_ssh_target
else:
    from _hosts import hosts_file_path, load_hosts, load_profile_entries, validate_ssh_target

DEFAULT_STATE = Path.home() / ".fluxibri" / "channel-lease.json"


def discover_unit_leases(repo: Path = ROOT):
    """Derive ``{unit: (channel, device)}`` from ``deploy/hosts/*/workers/*.json``."""
    leases = {}
    for device, (manifest, manifest_path) in sorted(load_profile_entries(repo).items()):
        rel_workers = manifest.get("worker_profiles_dir")
        workers_dir = (
            Path(repo) / rel_workers
            if isinstance(rel_workers, str) and rel_workers.strip()
            else manifest_path.parent / "workers"
        )
        if not workers_dir.is_dir():
            continue
        overrides = manifest.get("worker_channels")
        if not isinstance(overrides, dict):
            overrides = {}
        for profile_path in sorted(workers_dir.glob("*.json")):
            try:
                raw = json.loads(profile_path.read_text(encoding="utf-8"))
            except (OSError, ValueError):
                continue
            name = raw.get("name") if isinstance(raw, dict) else None
            if not isinstance(name, str) or not name.strip():
                continue
            worker_name = name.strip()
            unit = f"fluxibri-worker@{worker_name}.service"
            channel = str(overrides.get(worker_name) or f"{device}-{worker_name}").strip()
            leases[unit] = (channel, device)
    return leases


UNIT_SPECS = discover_unit_leases()
# Derived whitelist: unit -> the one channel it serves.
UNITS = {unit: spec[0] for unit, spec in UNIT_SPECS.items()}


def get_json(url, timeout=10.0):
    parsed = urlsplit(str(url or "").strip())
    if not parsed.scheme or not parsed.netloc:
        raise ValueError("invalid URL")
    return fetch_gate_json(f"{parsed.scheme}://{parsed.netloc}", parsed.path or "/", timeout=timeout)


def host_for(device):
    """SSH target from the operator's hosts table, the same one installs use."""
    path = hosts_file_path()
    table = load_hosts(path)
    host = table.get(device, "")
    if not host:
        raise SystemExit("no SSH target for %r: add it to %s or pass --host"
                         % (device, path))
    return host


def run_ssh(host, *command, dry=False):
    """Run one remote command; returns (exit code, stdout)."""
    target = validate_ssh_target(host)
    argv = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
            "-o", "StrictHostKeyChecking=yes", "--", target, *command]
    if dry:
        print("+ " + " ".join(argv))
        return 0, ""
    result = subprocess.run(argv, capture_output=True, text=True)
    return result.returncode, result.stdout.strip()


def load_state(path):
    try:
        data = json.loads(Path(path).read_text(encoding="utf-8"))
    except (OSError, ValueError):
        data = {}
    return data if isinstance(data, dict) else {}


def save_state(path, state):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = path.with_name(path.name + ".tmp")
    temp.write_text(json.dumps(state, ensure_ascii=False, indent=1) + "\n",
                    encoding="utf-8")
    os.replace(temp, path)


def poll_once(gate_url, host, unit, channel, idle_minutes, state,
              now=None, dry=False, get=get_json, ssh=run_ssh):
    """One decision. Returns a short report string, or "" when nothing changed.

    Preconditions are re-checked every poll; the unit's active state is the
    only thing this sidecar trusts from the host.
    """
    now = time.time() if now is None else now
    base = normalize_gate_url(gate_url)
    power = get(base + "/power")
    allowed = bool((power.get("decision") or {}).get("allowed"))
    channels = get(base + "/channels")
    row = next((item for item in channels.get("channels") or []
                if item.get("name") == channel), {})
    wanted = int(row.get("wanted") or 0)
    served = int((row.get("energy") or {}).get("requests") or 0)

    slot = state.setdefault("channels", {}).setdefault(
        channel, {"wanted_seen": 0, "served_seen": 0, "last_activity": 0.0})
    if not slot["last_activity"]:
        slot["last_activity"] = now
    if served != slot["served_seen"]:
        slot["served_seen"] = served
        slot["last_activity"] = now

    code, output = ssh(host, "systemctl", "--user", "is-active", unit, dry=dry)
    active = output.strip() == "active"

    report = ""
    if not active and wanted > slot["wanted_seen"] and allowed:
        code, _ = ssh(host, "systemctl", "--user", "start", unit, dry=dry)
        if code == 0:
            slot["wanted_seen"] = wanted
            slot["last_activity"] = now
            report = "started %s on %s (wanted %d, surplus %s W)" % (
                unit, channel, wanted,
                (power.get("decision") or {}).get("surplus_w"))
    elif active and now - slot["last_activity"] >= idle_minutes * 60:
        code, _ = ssh(host, "systemctl", "--user", "stop", unit, dry=dry)
        if code == 0:
            report = "stopped %s on %s after %.0f min idle" % (
                unit, channel, (now - slot["last_activity"]) / 60)
    elif active:
        # No restart is needed for demand the running unit already serves.
        slot["wanted_seen"] = max(slot["wanted_seen"], wanted)
    return report


def parse_args(argv=None, *, units=None):
    allowed_units = sorted(UNITS if units is None else units)
    parser = argparse.ArgumentParser(
        description="Start/stop a whitelisted on-demand channel unit with the gate's permission.")
    parser.add_argument("--gate", default=default_gate_url(),
                        help="base URL (default: configured Powergate)")
    parser.add_argument("--device", default="",
                        help="hosts.json entry (default: derived from the selected worker profile)")
    parser.add_argument("--host", default="")
    parser.add_argument("--unit", default=None, choices=allowed_units or None,
                        help="whitelisted systemd worker unit derived from deploy/hosts/*/workers/*.json")
    parser.add_argument("--idle-minutes", type=float, default=15.0)
    parser.add_argument("--interval", type=float, default=60.0)
    parser.add_argument("--state", default=str(DEFAULT_STATE))
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--once", action="store_true")
    return parser.parse_args(argv)


def main(argv=None):
    args = parse_args(argv)
    if not args.unit or args.unit not in UNIT_SPECS:
        print("channel-lease: --unit is required (available: %s)"
              % (", ".join(sorted(UNITS)) or "none"), file=sys.stderr)
        return 2
    channel, default_device = UNIT_SPECS[args.unit]
    host = args.host or host_for(args.device or default_device)
    state = load_state(args.state)
    while True:
        try:
            report = poll_once(args.gate, host, args.unit, channel,
                               args.idle_minutes, state,
                               dry=args.dry_run)
            if not args.dry_run:
                save_state(args.state, state)
        except (OSError, ValueError) as error:
            print("channel-lease: %s" % error, file=sys.stderr)
            report = ""
        if report:
            print("%s %s" % (time.strftime("%Y-%m-%dT%H:%M:%S"), report))
        if args.once:
            return 0
        time.sleep(args.interval)


if __name__ == "__main__":
    raise SystemExit(main())
