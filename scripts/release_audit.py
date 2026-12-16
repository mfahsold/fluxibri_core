#!/usr/bin/env python3
"""Compare the deployed release stamp on every host with this checkout.

Each install writes ``<root>/.fluxibri-release`` with ``commit``,
``deployed_at`` and ``device``.  This reads them back over SSH - using the
same ``deploy/hosts/*/install.json`` profiles as the installer, so a machine
is described once - and says which node runs which commit and how far it is
from HEAD.

    python3 scripts/release_audit.py
    python3 scripts/release_audit.py --json

Exit code 0 when every configured target has a matching stamp,
1 when a configured target cannot be verified. Unconfigured profiles are
listed separately. Standard library only.
"""

from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys

REPO = Path(__file__).resolve().parents[1]


def load_profiles(root=REPO):
    """Every deploy/hosts/*/install.json, the one place a machine is described."""
    profiles = []
    for path in sorted((Path(root) / "deploy" / "hosts").glob("*/install.json")):
        try:
            profiles.append(json.loads(path.read_text(encoding="utf-8")))
        except (OSError, ValueError):
            continue
    return profiles


def load_hosts(path=None):
    target = Path(path or os.environ.get(
        "FLUXIBRI_HOSTS_FILE", Path.home() / ".fluxibri" / "hosts.json"))
    try:
        table = json.loads(target.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    return table if isinstance(table, dict) else {}


def local_head(root=REPO):
    try:
        result = subprocess.run(["git", "-C", str(root), "rev-parse", "--short", "HEAD"],
                                capture_output=True, text=True, timeout=10)
    except (OSError, subprocess.TimeoutExpired):
        return ""
    return result.stdout.strip() if result.returncode == 0 else ""


def run_ssh(host, command, timeout=15):
    result = subprocess.run(
        ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
         "-o", "StrictHostKeyChecking=yes", "--", host, command],
        capture_output=True, text=True, timeout=timeout)
    return result.returncode, result.stdout.strip()


def parse_stamp(text):
    fields = {}
    for part in str(text or "").split():
        key, separator, value = part.partition("=")
        if separator:
            fields[key] = value
    return fields


def audit(profiles, hosts, head, runner=run_ssh):
    """One row per profile: what it runs, and whether that is HEAD."""
    rows = []
    for profile in profiles:
        device = str(profile.get("device", "?"))
        host = str(hosts.get(device, "") or "")
        row = {"device": device, "commit": "", "deployed_at": "",
               "status": ""}
        if not host:
            row["status"] = "kein SSH-Target"
        else:
            try:
                code, output = runner(
                    host, "cat %s/.fluxibri-release 2>/dev/null"
                          % str(profile.get("root", "")))
            except (OSError, subprocess.TimeoutExpired):
                code, output = 255, ""
            stamp = parse_stamp(output)
            row["commit"] = stamp.get("commit", "")
            row["deployed_at"] = stamp.get("deployed_at", "")
            if code == 255:
                row["status"] = "SSH fehlgeschlagen"
            elif code != 0 or not row["commit"]:
                row["status"] = "kein Stamp / nicht lesbar"
            elif row["commit"] == head:
                row["status"] = "gleich"
            else:
                row["status"] = "abweichend"
        rows.append(row)
    return rows


def render(rows, head):
    lines = ["Fluxibri Release-Audit · lokal HEAD %s" % (head or "?")]
    lines.append("  %-12s %-10s %-22s %s" % ("device", "commit", "deployed_at", "Status"))
    for row in rows:
        lines.append("  %-12s %-10s %-22s %s" % (
            row["device"], row["commit"] or "-", row["deployed_at"] or "-",
            row["status"]))
    drift = [row["device"] for row in rows if row["status"] == "abweichend"]
    if drift:
        lines.append("  Drift: " + ", ".join(drift)
                     + " laufen nicht auf HEAD - 'make install-<device>' gleicht aus.")
    return "\n".join(lines)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--hosts", default="", help="hosts.json (default ~/.fluxibri)")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    head = local_head()
    rows = audit(load_profiles(), load_hosts(args.hosts or None), head)
    if args.json:
        print(json.dumps({"head": head, "rows": rows}, ensure_ascii=False, indent=2))
    else:
        print(render(rows, head))
    return 1 if any(row["status"] not in ("gleich", "kein SSH-Target")
                    for row in rows) else 0


if __name__ == "__main__":
    sys.exit(main())
