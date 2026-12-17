"""Network settings, local diagnostics and the workstation's explicit apply action."""

import argparse
import copy
import ipaddress
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time
from urllib.parse import urlsplit
from urllib.request import build_opener, HTTPRedirectHandler, ProxyHandler

from powergate import network as profile
from .config import default_gate_url
from .ui_strings import t


def settings():
    return profile.load(profile.default_path())


def save(value):
    return profile.save(profile.default_path(), value)


class _NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def _gate(gate_url, path):
    host = urlsplit(gate_url).hostname
    if host not in ("127.0.0.1", "::1", "localhost"):
        return None
    try:
        with build_opener(ProxyHandler({}), _NoRedirect()).open(gate_url + path, timeout=1.5) as response:
            value = json.load(response)
    except (OSError, ValueError):
        return None
    return value if isinstance(value, dict) else None


def _tailscale_status():
    candidates = (shutil.which("tailscale"), "/Applications/Tailscale.app/Contents/MacOS/Tailscale",
                  "/opt/homebrew/bin/tailscale", "/usr/local/bin/tailscale")
    binary = next((path for path in candidates if path and os.access(path, os.X_OK)), None)
    if not binary:
        return None, "cli_missing"
    try:
        run = subprocess.run([binary, "status", "--json"], capture_output=True, timeout=3,
                             env={**os.environ, "TAILSCALE_BE_CLI": "1"})
        data = json.loads(run.stdout)
    except (OSError, ValueError, subprocess.TimeoutExpired):
        return None, "client_unavailable"
    if not isinstance(data, dict):
        return None, "client_unavailable"
    if data.get("BackendState") != "Running" or run.returncode:
        return None, "disconnected"
    return data, "running"


def check(gate_url):
    from .fleet import resident_connections

    configured = settings()
    applied = _gate(gate_url, "/network")
    data, status = _tailscale_status()
    peers = []
    hints = [t("network." + status)]
    if not applied:
        hints.append(t("network.gate_unverified"))
    elif applied != profile.active(configured):
        hints.append(t("network.pending"))
    if configured["mode"] == "lan":
        hints.append(t("network.lan_hint"))
    elif not configured["hosts"]:
        hints.append(t("network.no_mappings"))
    if data:
        reported = data.get("Peer") or {}
        online = {}
        for peer in reported.values() if isinstance(reported, dict) else ():
            if not isinstance(peer, dict):
                continue
            for address in peer.get("TailscaleIPs") or ():
                try:
                    online[str(ipaddress.ip_address(address))] = peer.get("Online")
                except ValueError:
                    continue
        for lan, tail in sorted(configured["hosts"].items()):
            state = "online" if online.get(tail) is True else "offline" if online.get(tail) is False else "unknown"
            peers.append({"lan": lan, "tailnet": tail, "state": state})
            hints.append(t("network.peer", lan=lan, tail=tail, state=state))
        if peers:
            hints.append(t("network.worker_ports"))
    channels = _gate(gate_url, "/channels") if applied else None
    connections = resident_connections(channels.get("channels", ()), 1.5) if channels else {}
    down = sorted(name for name, result in connections.items() if not result[0])
    if down:
        hints.append(t("network.workers_down", names=", ".join(down)))
    healthy = (bool(channels) and applied == profile.active(configured) and not down
               and (configured["mode"] == "lan" or (status == "running" and peers
                    and all(peer["state"] == "online" for peer in peers))))
    return {"mode": configured["mode"], "status": status, "applied": applied,
            "peers": peers, "workers_down": down, "ok": bool(healthy), "message": "\n".join(hints)}


def applied_settings(gate_url):
    path = profile.default_path()
    if not path.exists():
        return None
    configured = profile.load(path)
    active = _gate(gate_url, "/network")
    if configured["mode"] == "lan" and not active:
        return None
    if active != profile.active(configured):
        raise ValueError(t("network.pending"))
    return configured


def voice_runtime(runtime, gate_url):
    configured = applied_settings(gate_url)
    if not configured or configured["mode"] == "lan":
        return runtime
    result = copy.deepcopy(runtime)
    for field in ("asr_url", "tts_url", "searxng_url"):
        if result.get(field):
            result[field] = profile.endpoint(result[field], configured)
    for entry in result.get("tts_profiles", {}).values():
        entry["url"] = profile.endpoint(entry["url"], configured)
    return result


def apply(gate_url):
    configured = profile.active(settings())
    if _gate(gate_url, "/network") == configured:
        return {"message": t("network.applied")}
    if sys.platform != "darwin" or urlsplit(gate_url).hostname not in ("127.0.0.1", "::1", "localhost"):
        raise ValueError(t("network.manual_apply"))
    channels = _gate(gate_url, "/channels")
    if channels is None:
        raise ValueError(t("network.gate_unverified"))
    if channels.get("voice_busy") or any(row.get("inflight") for row in channels.get("channels", ())):
        raise ValueError(t("network.busy"))
    try:
        result = subprocess.run(["/bin/launchctl", "kickstart", "-k",
                                 f"gui/{os.getuid()}/com.fluxibri.powergate"],
                                capture_output=True, timeout=8)
    except (OSError, subprocess.TimeoutExpired) as error:
        raise ValueError(t("network.restart_failed")) from error
    if result.returncode:
        raise ValueError(t("network.restart_failed"))
    deadline = time.monotonic() + 10
    while time.monotonic() < deadline:
        if _gate(gate_url, "/network") == configured:
            return {"message": t("network.applied")}
        time.sleep(0.25)
    raise ValueError(t("network.restart_failed"))


def menu(read=input):
    while True:
        main([])
        print(t("network.menu"))
        choice = read("> ").strip().lower()
        if choice in ("q", ""):
            return 0
        if choice in ("c", "p"):
            main(["check" if choice == "c" else "apply"])
        elif choice == "m":
            mode = read(t("network.mode_prompt")).strip().lower()
            if mode in ("lan", "tailscale"):
                main(["mode", mode])
            elif mode:
                print(t("network.choose"))
        elif choice in ("a", "r"):
            host = read(t("network.lan_prompt")).strip()
            if host and choice == "r":
                main(["unmap", host])
            elif host:
                peer = read(t("network.tailnet_prompt")).strip()
                if peer:
                    main(["map", host, peer])
        else:
            print(t("network.choose"))


def main(argv=None):
    parser = argparse.ArgumentParser(prog="fluxibri network", description=t("network.help"))
    commands = parser.add_subparsers(dest="action")
    commands.add_parser("show")
    commands.add_parser("check")
    commands.add_parser("apply")
    mode = commands.add_parser("mode")
    mode.add_argument("value", choices=("lan", "tailscale"))
    peer = commands.add_parser("map")
    peer.add_argument("lan")
    peer.add_argument("tailnet")
    remove = commands.add_parser("unmap")
    remove.add_argument("lan")
    args = parser.parse_args(argv)
    try:
        if args.action == "check":
            result = check(default_gate_url())
            print(result["message"])
            return 0 if result["ok"] else 1
        elif args.action == "apply":
            print(apply(default_gate_url())["message"])
        else:
            config = settings()
            if args.action == "mode":
                config["mode"] = args.value
            elif args.action == "map":
                key = profile.lan_host(args.lan)
                config["hosts"][key] = args.tailnet
            elif args.action == "unmap":
                config["hosts"].pop(profile.lan_host(args.lan), None)
            if args.action in ("mode", "map", "unmap"):
                save(config)
                print(t("network.saved"))
            else:
                print(json.dumps(config, indent=2))
    except (ValueError, OSError, subprocess.TimeoutExpired) as error:
        print(str(error), file=sys.stderr)
        return 1
    return 0
