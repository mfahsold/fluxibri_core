"""Unified hardware & service fleet probe for Fluxibri.

Concurrently checks the local Powergate, resident hardware channels, the
voice ASR/TTS workers from ``fluxibri/config.py``, and the local
``fluxibri-sessiond`` control socket. On-demand channels use Powergate's
inventory so a diagnostic connection does not wake them.
"""

from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor
import json
from pathlib import Path
import socket
import sys
import time
from typing import Any, Dict, List, Optional, Tuple
import urllib.error
import urllib.parse
import urllib.request

from .network_profile import open_endpoint
from .api import ControlClient
from .config import default_socket, load as load_config
from .gate_http import (
    LOCAL_DISPLAY_HOST,
    channel_display_host,
    channel_is_tunneled,
    normalize_gate_url,
)
from .presentation import summarize_power_state
from .ui_strings import t


def _http_json(url: str, timeout: float) -> Tuple[Optional[int], Dict[str, Any], float]:
    started = time.monotonic()
    try:
        with open_endpoint(url, timeout=timeout) as response:
            raw = response.read(2 * 1024 * 1024)
            status = response.status
    except urllib.error.HTTPError as error:
        raw = error.read(256 * 1024)
        status = error.code
    except (urllib.error.URLError, OSError, TimeoutError) as error:
        reason = getattr(error, "reason", error)
        return None, {"error": str(reason)}, (time.monotonic() - started) * 1000.0
    elapsed_ms = (time.monotonic() - started) * 1000.0
    try:
        body = json.loads(raw.decode("utf-8", "replace"))
    except ValueError:
        body = {"raw": raw[:200].decode("utf-8", "replace")}
    if not isinstance(body, dict):
        body = {"data": body}
    return status, body, elapsed_ms


def _origin(url: str) -> str:
    parsed = urllib.parse.urlparse(url)
    return f"{parsed.scheme}://{parsed.netloc}"


def worker_address(url: str) -> Tuple[str, int]:
    parsed = urllib.parse.urlsplit(url)
    return parsed.hostname or "?", parsed.port or (443 if parsed.scheme == "https" else 80)


def on_demand_addresses(channels: List[Dict[str, Any]]) -> set[Tuple[str, int]]:
    return {worker_address(channel["base"]) for channel in channels
            if channel.get("on_demand") is True and channel.get("base")}


def resident_connections(channels, timeout):
    """TCP readiness for resident workers without waking on-demand endpoints."""
    standby = on_demand_addresses(channels)
    residents = [(channel["name"], *worker_address(channel["base"])) for channel in channels
                 if channel["capability"] != "voice" and worker_address(channel["base"]) not in standby]
    if not residents:
        return {}

    def probe(row):
        name, host, port = row
        try:
            with socket.create_connection((host, port), timeout=timeout):
                reachable = True
        except OSError:
            reachable = False
        return name, (reachable, host, port)

    with ThreadPoolExecutor(max_workers=min(8, len(residents))) as pool:
        return dict(pool.map(probe, residents))


def _probe_channel(channel: Dict[str, Any], timeout: float, *, passive_only: bool = False) -> Dict[str, Any]:
    base = str(channel.get("base", "")).rstrip("/")
    host, port = worker_address(base)
    capability = str(channel.get("capability", "?"))
    on_demand = channel.get("on_demand") is True
    inflight = channel.get("inflight", 0)
    result = {
        "name": str(channel.get("name", "?")),
        "capability": capability,
        "energy_class": str(channel.get("energy_class", "?")),
        "host": host,
        "host_group": str(channel.get("host_group") or ""),
        "io_host_group": str(channel.get("io_host_group") or ""),
        "tunneled": channel_is_tunneled(channel),
        "port": port,
        "draw_w": float(channel.get("draw_w", 0) or 0),
        "configured_models": list(channel.get("models") or []),
        "inflight": inflight,
        "on_demand": on_demand,
    }
    if passive_only:
        # These are observations reported by the gate, not a liveness probe.
        result.update({key: channel.get(key) for key in
                       ("circuit_open", "last_outcome", "last_status", "wanted",
                        "backend_running", "max_inflight", "voice_yield")})
        result["reported_latency_ms"] = channel.get("latency_ms")
        return {**result, "live_models": [], "ok": None, "latency_ms": None,
                "detail": "not probed"}
    if on_demand:
        return {**result, "live_models": [], "ok": None, "latency_ms": None,
                "detail": t("fleet.on_demand", inflight=inflight)}

    origin = _origin(base)
    health_ok = False
    health_ms = 0.0
    health_detail = ""
    for suffix in ("/health", "/healthz"):
        status, body, ms = _http_json(origin + suffix, timeout)
        health_ms = ms
        if status == 200:
            if body.get("model_ready") is False:
                return {**result, "live_models": [], "ok": False, "latency_ms": round(ms, 1),
                        "detail": t("fleet.model_loading")}
            health_ok = True
            health_detail = str(body.get("status") or body.get("model") or "ok")
            break
        if status is None:
            health_detail = str(body.get("error") or "unreachable")
            break
        health_detail = f"HTTP {status}"

    models_live: List[str] = []
    if capability != "voice":
        models_url = base + "/models" if base.endswith("/v1") else origin + "/v1/models"
        m_status, m_body, m_ms = _http_json(models_url, timeout)
        if m_status == 200:
            if not health_ok:
                health_ok = True
                health_ms = m_ms
                health_detail = "models ok"
            for item in m_body.get("data") or []:
                if isinstance(item, dict) and item.get("id"):
                    # For MLX servers with multiple cached models, mark loaded ones first.
                    if item.get("loaded") is False:
                        continue
                    models_live.append(str(item["id"]))
            if not models_live:
                for item in m_body.get("data") or []:
                    if isinstance(item, dict) and item.get("id"):
                        models_live.append(str(item["id"]))

    return {
        **result,
        "live_models": models_live,
        "ok": health_ok,
        "latency_ms": round(health_ms, 1),
        "detail": health_detail,
    }


def _probe_worker(name: str, url: str, timeout: float) -> Dict[str, Any]:
    origin = _origin(url)
    parsed = urllib.parse.urlparse(origin)
    status, body, ms = _http_json(origin + "/health", timeout)
    ok = status == 200
    version = body.get("version")
    version_str = ""
    if isinstance(version, dict):
        code = version.get("code") or version.get("runtime", "")
        model_v = version.get("model", "")
        version_str = " ".join(p for p in (code, f"model:{model_v}" if model_v else "") if p)
    elif version:
        version_str = str(version)
    return {
        "name": name,
        "host": parsed.hostname or "?",
        "port": parsed.port or (443 if parsed.scheme == "https" else 80),
        "ok": ok,
        "latency_ms": round(ms, 1),
        "model": str(body.get("model") or ""),
        "version": version_str,
        "detail": str(body.get("status") or body.get("error") or (f"HTTP {status}" if status else "unreachable")),
    }


def _probe_sessiond(socket_path: Path, timeout: float) -> Dict[str, Any]:
    if not socket_path.exists():
        return {"ok": False, "pid": None, "active_sessions": 0, "detail": "socket missing"}
    try:
        client = ControlClient(socket_path, timeout=timeout)
        hello = client.call("system.hello")
        status = client.call("status.get")
        active = [
            s for s in (status.get("sessions") or [])
            if s.get("lifecycle") not in ("closed", "failed")
        ]
        return {
            "ok": hello.get("protocol") == 1,
            "pid": hello.get("pid"),
            "active_sessions": len(active),
            "detail": "ok",
        }
    except Exception as error:
        return {"ok": False, "pid": None, "active_sessions": 0, "detail": str(error)}


def collect_fleet(gate_url: Optional[str] = None,
                  socket_path: Optional[Path] = None,
                  timeout: float = 4.0, *,
                  probe_session: bool = True,
                  passive_only: bool = False) -> Dict[str, Any]:
    """Collect gate and worker status.

    ``passive_only`` leaves worker readiness unknown without contacting them.
    ``probe_session=False`` also avoids calling the session socket from a
    handler already serving that socket. Existing callers retain live probes.
    """
    url = normalize_gate_url(gate_url)
    sock = socket_path or default_socket()
    try:
        cfg = load_config()
    except Exception:
        cfg = {}
    runtime_cfg = cfg.get("runtime") or {}
    from .network import voice_runtime
    try:
        runtime_cfg = voice_runtime(runtime_cfg, url)
    except ValueError as error:
        runtime_cfg = {}
        voice_network_error = str(error)
    else:
        voice_network_error = ""

    h_status, h_body, h_ms = _http_json(url + "/healthz", timeout)
    p_status, p_body, _ = _http_json(url + "/power", timeout)
    c_status, c_body, _ = _http_json(url + "/channels", timeout)

    gate_ok = h_status == 200 and p_status == 200
    mode = str(h_body.get("mode") or p_body.get("mode") or "unknown")
    if p_status == 200 and "mode" not in p_body and mode != "unknown":
        p_body["mode"] = mode

    reported_channels = c_body.get("channels")
    inventory_error = ""
    if c_status is None:
        inventory_error = t("fleet.inventory.unreachable")
    elif c_status != 200:
        inventory_error = t("fleet.inventory.http", status=c_status)
    elif (not isinstance(reported_channels, list) or not reported_channels
          or any(not isinstance(channel, dict) for channel in reported_channels)):
        inventory_error = t("fleet.inventory.invalid")
    channels_raw = reported_channels if not inventory_error else []
    standby_addresses = on_demand_addresses(channels_raw)
    # Aliases and separate speech settings can point to the same listening socket.
    channels_raw = [
        {**channel, "on_demand": True}
        if worker_address(channel.get("base", "")) in standby_addresses else channel
        for channel in channels_raw
    ]
    worker_targets: List[Tuple[str, str]] = []
    for key, label in (("asr_url", "voice-asr"), ("tts_url", "voice-tts")):
        w_url = str((runtime_cfg or {}).get(key, "")).strip()
        if w_url and worker_address(w_url) not in standby_addresses:
            worker_targets.append((label, w_url))

    channels: List[Dict[str, Any]] = []
    workers: List[Dict[str, Any]] = []
    total_jobs = len(channels_raw) + len(worker_targets) + 1
    with ThreadPoolExecutor(max_workers=min(12, max(1, total_jobs))) as pool:
        chan_futs = [pool.submit(_probe_channel, ch, timeout, passive_only=True)
                     if passive_only else pool.submit(_probe_channel, ch, timeout)
                     for ch in channels_raw]
        work_futs = ([] if passive_only else
                     [pool.submit(_probe_worker, name, w_url, timeout) for name, w_url in worker_targets])
        sess_fut = pool.submit(_probe_sessiond, sock, timeout) if probe_session else None
        channels = [f.result() for f in chan_futs]
        if passive_only:
            workers = []
            for name, w_url in worker_targets:
                parsed = urllib.parse.urlparse(_origin(w_url))
                workers.append({"name": name, "host": parsed.hostname or "?",
                                "port": parsed.port or (443 if parsed.scheme == "https" else 80),
                                "ok": None, "latency_ms": None, "model": "",
                                "version": "", "detail": "not probed"})
        else:
            workers = [f.result() for f in work_futs]
        sessiond = (sess_fut.result() if sess_fut is not None else
                    {"ok": None, "pid": None, "active_sessions": None,
                     "detail": "not independently probed"})
    summary = summarize_power_state(p_body) if p_status == 200 else None
    all_ok = (
        gate_ok
        and not inventory_error
        and not voice_network_error
        and sessiond["ok"]
        and all(ch["ok"] or ch.get("on_demand") for ch in channels)
        and all(w["ok"] for w in workers)
    )
    # An RPC made from sessiond cannot independently probe its own socket.
    # Preserve failures, but do not claim the unprobed fleet is healthy.
    if not probe_session or passive_only:
        known_failure = (not gate_ok or bool(inventory_error) or bool(voice_network_error)
                         or sessiond["ok"] is False
                         or any(ch["ok"] is False for ch in channels)
                         or any(w["ok"] is False for w in workers))
        all_ok = False if known_failure else None
    return {
        "ok": all_ok,
        "gate": {
            "url": url,
            "ok": gate_ok,
            "mode": mode,
            "dev_mode": mode == "off",
            "latency_ms": round(h_ms, 1),
            "voice_busy": bool(c_body.get("voice_busy")) if c_status == 200 else False,
            "power": summary,
            "error": "" if gate_ok else str(h_body.get("error") or p_body.get("error") or f"HTTP {h_status}"),
        },
        "channel_inventory": {"ok": not inventory_error, "error": inventory_error},
        "sessiond": sessiond,
        "channels": channels,
        "workers": workers,
        **({"network_error": voice_network_error} if voice_network_error else {}),
    }


def render_fleet(snapshot: Dict[str, Any]) -> str:
    gate = snapshot["gate"]
    sessiond = snapshot["sessiond"]
    channels = snapshot["channels"]
    workers = snapshot["workers"]
    lines: List[str] = []

    lines.append(f"Fluxibri Fleet · Gate {gate['url']}")
    if gate["ok"]:
        power = gate.get("power") or {}
        mode_tag = ("🧪 Development mode (POWERGATE_MODE=off)" if gate["dev_mode"]
                    else "Live solar readings")
        lines.append(
            f"  Powergate:   OK ({gate['latency_ms']:.0f} ms) · {mode_tag}"
        )
        if power:
            soc = power.get("soc")
            soc_str = f" · Battery {soc:.0f} %" if soc is not None else ""
            lines.append(
                f"  Energy:      {power['icon']} " +
                t("fleet.energy", pv=power["pv_w"], load=power["load_w"],
                  surplus=power["surplus_w"], soc=soc_str)
            )
    else:
        lines.append(f"  Powergate:   ERROR ({gate['error']})")

    inventory = snapshot.get("channel_inventory")
    if inventory and not inventory["ok"]:
        lines.append(t("fleet.inventory.line", error=inventory["error"]))
    if snapshot.get("network_error"):
        lines.append(snapshot["network_error"])

    if sessiond["ok"]:
        lines.append(
            f"  Sessiond:    OK (PID {sessiond['pid']}, {sessiond['active_sessions']} active sessions)"
        )
    else:
        lines.append(f"  Sessiond:    ERROR ({sessiond['detail']})")

    if channels:
        lines.append("")
        lines.append("  Worker channels:")
        by_host: Dict[str, List[Dict[str, Any]]] = {}
        for ch in channels:
            by_host.setdefault(channel_display_host(ch), []).append(ch)
        for host in sorted(by_host, key=lambda h: (0 if h == LOCAL_DISPLAY_HOST else 1, h)):
            total_w = max(ch["draw_w"] for ch in by_host[host])
            lines.append(f"    Host {host} (max. ~{total_w:.0f} W):")
            for ch in sorted(by_host[host], key=lambda item: (item["port"], item["name"])):
                badge = "○" if ch.get("on_demand") else "✓" if ch["ok"] else "✗"
                models = ch["live_models"] or ch["configured_models"]
                model_str = ", ".join(models) if models else "-"
                lat = f"{ch['latency_ms']:.0f} ms" if ch["ok"] else ch["detail"]
                tunneled = ch.get("tunneled") is True or channel_is_tunneled(ch)
                port_label = f":{ch['port']} (tunnel)" if tunneled else f":{ch['port']}"
                lines.append(
                    f"      {badge} {ch['name']:<14} {port_label:<15} {ch['capability']:<7} "
                    f"{ch['draw_w']:>4.0f} W  {lat:<12} {model_str}"
                )

    if workers:
        lines.append("")
        lines.append("  Speech workers (ASR / TTS):")
        for w in workers:
            badge = "✓" if w["ok"] else "✗"
            lat = f"{w['latency_ms']:.0f} ms" if w["ok"] else w["detail"]
            meta = " ".join(p for p in (w["model"], w["version"]) if p) or "-"
            lines.append(
                f"    {badge} {w['name']:<11} {w['host']}:{w['port']:<5} {lat:<12} {meta}"
            )

    lines.append("")
    if snapshot["ok"]:
        if any(ch.get("on_demand") for ch in channels):
            lines.append(t("fleet.verdict.standby_dev" if gate["dev_mode"] else
                           "fleet.verdict.standby"))
        elif gate["dev_mode"]:
            lines.append(t("fleet.verdict.dev"))
        else:
            lines.append(t("fleet.verdict.ok"))
    else:
        lines.append(t("fleet.verdict.broken"))
    return "\n".join(lines)


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(description="Fluxibri fleet status")
    parser.add_argument("--url", default=None, help="Powergate URL (default: from configuration)")
    parser.add_argument("--timeout", type=float, default=4.0, help="Timeout per probe in seconds")
    parser.add_argument("--json", action="store_true", help="Print JSON")
    args = parser.parse_args(argv)
    snapshot = collect_fleet(gate_url=args.url, timeout=args.timeout)
    if args.json:
        print(json.dumps(snapshot, ensure_ascii=False, indent=2))
    else:
        print(render_fleet(snapshot))
    return 0 if snapshot["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())
