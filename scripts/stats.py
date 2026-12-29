#!/usr/bin/env python3
"""Household statistics from local logs and optional loopback power samples.

The installed system already writes what it does: the gate's decision lines,
the voice server's JSONL events, and the durable session records.  This reads
them and prints what actually happened: which channel served what, where it
refused and why, how long ASR, brain and TTS took, which tools ran, and how
many conversations exist.  Prompt content is never printed.

    python3 scripts/stats.py                 # everything on disk
    python3 scripts/stats.py --since 24h     # the last day (also 90m, 7d, ISO)
    python3 scripts/stats.py --json          # machine-readable
    python3 scripts/stats.py --sample-power  # take one private local sample

Standard library only.  Missing sources are named, not invented.
"""

from __future__ import annotations

import argparse
import http.client
import json
import math
import os
import re
import statistics
import sys
import time
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path
from urllib.parse import urlsplit

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.config import default_gate_url, gate_base_url  # noqa: E402
from fluxibri.edgeever_bridge import default_edgeever_log  # noqa: E402
from fluxibri.feedback import feedback_path, state_dir as default_state_dir  # noqa: E402
from fluxibri.power import power_source  # noqa: E402
from fluxibri.routing_evidence import (  # noqa: E402
    default_ask_log, read_labels, read_rows, summary as routing_summary, turn_rows)

GATE_LINE = re.compile(r"^(\S+) (gate\.\w+) (.*)$")
FIELD = re.compile(r'(\w+)=("[^"]*"|\S+)')
POWER_RETENTION_DAYS = 30
POWER_LOG_NAME = re.compile(r"\d{4}-\d{2}-\d{2}\.jsonl")
SIGNAL_KEYS = ("pv_w", "load_w", "battery_soc", "battery_charge_w")
POWER_READINGS = ("exporter_reported", "simulated")


def default_gate_log() -> Path:
    override = os.environ.get("FLUXIBRI_GATE_LOG", "").strip()
    if override:
        return Path(override).expanduser()
    return Path.home() / "Library" / "Logs" / "powergate.log"


def voice_logs() -> list:
    base = REPO / "voice"
    return [base / "voice-server.jsonl", base / "voice-server.jsonl.1"]


def session_records(state_dir=None) -> list:
    root = Path(state_dir) if state_dir else default_state_dir()
    paths = sorted((root / "sessions").glob("s_*.json"))
    if state_dir and not paths:
        # Older callers of --state-dir passed the sessions directory itself.
        paths = sorted(root.glob("s_*.json"))
    records = []
    for path in paths:
        try:
            record = json.loads(path.read_text(encoding="utf-8"))
            if isinstance(record, dict):
                records.append(record)
        except (OSError, ValueError):
            continue
    return records


def parse_ts(value):
    text = str(value or "")
    try:
        return datetime.fromisoformat(text.replace("Z", "+00:00")).timestamp()
    except ValueError:
        return None


def parse_fields(rest: str) -> dict:
    return {match.group(1): match.group(2).strip('"')
            for match in FIELD.finditer(rest)}


def gate_events(paths):
    for path in paths:
        if not path:
            continue
        try:
            with path.open(encoding="utf-8", errors="replace") as handle:
                for line in handle:
                    match = GATE_LINE.match(line)
                    if match:
                        yield parse_ts(match.group(1)), match.group(2), parse_fields(match.group(3))
        except OSError:
            continue


def voice_events(paths):
    for row in read_rows(paths):
        yield parse_ts(row.get("ts")), str(row.get("event", "")), row


def _power_reply(origin, job_class):
    connection = http.client.HTTPConnection(origin.hostname, origin.port, timeout=5)
    try:
        connection.request("GET", "/power?class=" + job_class)
        with connection.getresponse() as response:
            if response.status != 200:
                return {"status": "gate_http_error", "http_status": response.status}
            payload = json.loads(response.read(65536))
    except (OSError, http.client.HTTPException):
        return {"status": "gate_unreachable"}
    except ValueError:
        return {"status": "invalid_response"}
    finally:
        connection.close()

    if not isinstance(payload, dict) or payload.get("mode") not in ("on", "off"):
        return {"status": "invalid_response"}
    if payload["mode"] == "off":
        return {"status": "gate_off"}
    if payload.get("error"):
        return {"status": "exporter_error"}

    signals = _numbers(payload.get("signals"), SIGNAL_KEYS + ("price_eur_kwh",))
    decision = payload.get("decision")
    age = _numbers(payload, ("age_s",))
    if (not all(key in signals for key in SIGNAL_KEYS)
            or "age_s" not in age or not isinstance(decision, dict)
            or not isinstance(decision.get("allowed"), bool)):
        return {"status": "invalid_response"}
    status = {"simulated": "simulated", "exporter": "exporter_reported"}.get(
        power_source(payload), "unknown_source")
    sample = {"status": status, **age, "allowed": decision["allowed"]}
    if decision.get("tier") in ("small", "large", "idle"):
        sample["tier"] = decision["tier"]
    sample.update(_numbers(decision, ("max_tokens", "surplus_w", "retry_after_s")))
    sample.update(_numbers(payload, ("affordable_above_w", "next_window_s", "window_len_s")))
    if job_class == "interactive":
        sample["signals"] = signals
        sample["trend"] = _numbers(payload.get("trend"), ("w_per_min", "samples", "window_s"))
        voice = payload.get("voice")
        if isinstance(voice, dict):
            sample["voice"] = _numbers(voice, ("seconds", "surplus_w"))
            sample["voice"].update(
                (key, voice[key]) for key in ("allowed", "busy")
                if isinstance(voice.get(key), bool)
            )
    else:
        sample["energy"] = _numbers(payload.get("energy"),
                                    ("budget_wh", "used_wh", "remaining_wh"))
    return sample


def _numbers(source, names):
    if not isinstance(source, dict):
        return {}
    return {key: source[key] for key in names
            if type(source.get(key)) is int
            or (type(source.get(key)) is float and math.isfinite(source[key]))}


def sample_power(url, state_dir, now=None):
    """Append one run to the UTC-day file, with 30 UTC days of retention."""
    origin = urlsplit(url)
    if (origin.scheme != "http" or origin.hostname not in ("127.0.0.1", "::1")
            or origin.username or origin.password or origin.path not in ("", "/")
            or origin.query or origin.fragment):
        raise ValueError("--sample-power needs a loopback HTTP origin")

    now = now or datetime.now(timezone.utc)
    interactive = _power_reply(origin, "interactive")
    row = {"ts": now.isoformat(), "interactive": interactive}
    if interactive["status"] in POWER_READINGS:
        row["background"] = _power_reply(origin, "background")

    directory = state_dir / "power-samples"
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    path = directory / (now.date().isoformat() + ".jsonl")
    flags = os.O_WRONLY | os.O_CREAT | os.O_APPEND
    with os.fdopen(os.open(path, flags, 0o600), "a", encoding="utf-8") as handle:
        handle.write(json.dumps(row, separators=(",", ":"), allow_nan=False) + "\n")
    oldest = (now.date() - timedelta(days=POWER_RETENTION_DAYS - 1)).isoformat()
    for old in directory.glob("*.jsonl"):
        if POWER_LOG_NAME.fullmatch(old.name) and old.stem < oldest:
            old.unlink(missing_ok=True)
    return row


def power_summary(state_dir, cutoff):
    """Availability from exporter-reported samples only."""
    paths = sorted((state_dir / "power-samples").glob("*.jsonl"))
    result = {"samples": {}, "allowed": {}, "available": {}}
    for row in read_rows(path for path in paths if POWER_LOG_NAME.fullmatch(path.name)):
        stamp = parse_ts(row.get("ts"))
        if stamp is None or not _inside(stamp, cutoff):
            continue
        interactive = row.get("interactive")
        if not isinstance(interactive, dict):
            continue
        status = interactive.get("status")
        if status not in (*POWER_READINGS, "unknown_source", "exporter_error", "gate_off",
                          "gate_unreachable", "gate_http_error", "invalid_response"):
            continue
        counts = result["samples"]
        counts[status] = counts.get(status, 0) + 1
        if status != "exporter_reported":
            continue
        candidates = {"interactive": interactive, "voice": interactive.get("voice")}
        background = row.get("background")
        if isinstance(background, dict) and background.get("status") == "exporter_reported":
            candidates["background"] = background
        for key, sample in candidates.items():
            if not isinstance(sample, dict):
                continue
            allowed = sample.get("allowed")
            if isinstance(allowed, bool):
                counts = result["available"]
                counts[key] = counts.get(key, 0) + 1
                counts = result["allowed"]
                counts[key] = counts.get(key, 0) + int(allowed)
    return result


def percentile(values, q):
    """Nearest-rank-ish percentile through stdlib quantiles; None if empty."""
    clean = sorted(float(value) for value in values if value is not None)
    if not clean:
        return None
    if len(clean) == 1:
        return clean[0]
    edges = statistics.quantiles(clean, n=100, method="inclusive")
    return edges[min(98, max(0, q - 1))]


def since_cutoff(text: str):
    """'24h' / '90m' / '7d' / an ISO timestamp -> epoch seconds, or None."""
    text = (text or "").strip()
    if not text:
        return None
    match = re.fullmatch(r"(\d+(?:\.\d+)?)([smhd])", text)
    if match:
        amount, unit = float(match.group(1)), match.group(2)
        return time.time() - amount * {"s": 1, "m": 60, "h": 3600, "d": 86400}[unit]
    return parse_ts(text)


def _inside(stamp, cutoff):
    return cutoff is None or (stamp is not None and stamp >= cutoff)


def _duration(value):
    if isinstance(value, bool):
        return None
    try:
        value = float(value)
    except (TypeError, ValueError, OverflowError):
        return None
    return value if math.isfinite(value) and value >= 0 else None


def _nonneg_int(value):
    if isinstance(value, bool) or value is None:
        return None
    text = str(value).strip()
    if not text or not (text.isascii() and text.isdigit()):
        return None
    return int(text)


def _path_exists(path) -> bool:
    if not path:
        return False
    try:
        return Path(path).exists()
    except OSError:
        return False


def summarize(gate_paths, voice_paths, records, cutoff=None, url="",
              labels_path=None, ask_paths=(), edgeever_paths=()):
    report = {
        "window_cutoff": cutoff,
        "requests": {"total": 0, "allowed": 0, "refused": 0, "unknown": 0, "bypass": 0,
                     "by_capability": {}, "by_channel": {}, "by_model": {},
                     "by_route_request": {}, "by_mode": {},
                     "pool_peers": {},
                     "refused_reasons": {}, "named_kept": 0, "named_rejected": 0},
        "upstream": {"count": 0, "statuses": {}, "by_channel": {},
                     "outcomes": {}, "latency_ms": {}, "first_data_ms": {}, "estimated_wh": {},
                     "tokens": {"prompt": 0, "completion": 0, "total": 0,
                                "requests_with_usage": 0, "by_channel": {}}},
        "voice_sessions": {"started": 0, "renewed": 0, "ended": 0,
                           "refused": 0, "unconfirmed": 0},
        "turns": {"count": 0, "asr_ms": [], "brain_ms": [], "total_ms": [],
                  "first_audio_ms": []},
        "tools": {"count": 0, "by_name": {}, "duration_ms": [], "errors": 0},
        "failures": {},
        "conversations": {"count": 0, "by_lifecycle": {}, "turns": []},
        "edgeever": {"events": 0, "exports_ok": 0, "exports_err": 0,
                     "resolves_ok": 0, "resolves_err": 0, "comments_handled": 0,
                     "reads": 0, "lists": 0, "status_checks": 0, "status_unreachable": 0, "login_copies": 0,
                     "errors": {}, "duration_ms_p50": None},
        "sources": {},
    }

    def bump(mapping, key, amount=1):
        mapping[key] = mapping.get(key, 0) + amount

    for stamp, event, fields in gate_events(gate_paths):
        if not _inside(stamp, cutoff):
            continue
        if event == "gate.request":
            requests = report["requests"]
            requests["total"] += 1
            verdict = fields.get("allowed")
            allowed = verdict == "true"
            requests["allowed" if allowed else "refused" if verdict == "false" else "unknown"] += 1
            if fields.get("bypass") == "true":
                requests["bypass"] += 1
            mode = fields.get("mode")
            if mode in ("on", "off"):
                bump(requests["by_mode"], mode)
            requested = fields.get("requested")
            if requested is not None:
                auto = requested in ("-", "agent", "fluxibri-small")
                bump(requests["by_route_request"], "automatic" if auto else "named")
            bump(requests["by_capability"], fields.get("capability", "?"))
            if fields.get("channel"):
                bump(requests["by_channel"], fields["channel"])
                if allowed and fields.get("pool_peer") == "true":
                    bump(requests["pool_peers"], fields["channel"])
            if fields.get("model"):
                bump(requests["by_model"], fields["model"])
            if verdict == "false" and fields.get("reason"):
                bump(requests["refused_reasons"], fields["reason"])
            named = fields.get("named", "")
            if named == "named model kept":
                requests["named_kept"] += 1
            elif named.startswith("named "):
                requests["named_rejected"] += 1
        elif event == "gate.forward":
            upstream = report["upstream"]
            upstream["count"] += 1
            bump(upstream["statuses"], fields.get("status", "?"))
            if fields.get("outcome"):
                bump(upstream["outcomes"], fields["outcome"])
            channel = fields.get("channel", "?")
            bump(upstream["by_channel"], channel)
            duration = _duration(fields.get("duration_ms"))
            first_data = _duration(fields.get("first_data_ms"))
            if duration is not None:
                upstream["latency_ms"].setdefault(channel, []).append(duration)
            if first_data is not None:
                upstream["first_data_ms"].setdefault(channel, []).append(first_data)
            prompt_tok = _nonneg_int(fields.get("prompt_tokens"))
            completion_tok = _nonneg_int(fields.get("completion_tokens"))
            if prompt_tok is not None or completion_tok is not None:
                tokens = upstream["tokens"]
                p_val = prompt_tok or 0
                c_val = completion_tok or 0
                tokens["requests_with_usage"] += 1
                tokens["prompt"] += p_val
                tokens["completion"] += c_val
                tokens["total"] += p_val + c_val
                ch_tokens = tokens["by_channel"].setdefault(
                    channel, {"prompt": 0, "completion": 0, "total": 0, "requests": 0}
                )
                ch_tokens["prompt"] += p_val
                ch_tokens["completion"] += c_val
                ch_tokens["total"] += p_val + c_val
                ch_tokens["requests"] += 1
        elif event == "gate.session":
            sessions = report["voice_sessions"]
            action = fields.get("action", "")
            verdict = fields.get("allowed")
            if action in ("start", "renew"):
                if verdict == "true":
                    sessions["started" if action == "start" else "renewed"] += 1
                elif verdict == "false":
                    sessions["refused"] += 1
                else:
                    sessions["unconfirmed"] += 1
            elif action == "end":
                sessions["ended" if fields.get("released") == "true" else "unconfirmed"] += 1

    routing_rows = []
    for stamp, event, row in voice_events(voice_paths):
        if not _inside(stamp, cutoff):
            continue
        if event in ("task.requirement", "brain.pi_done"):
            routing_rows.append(row)
        if event == "turn.complete":
            turns = report["turns"]
            turns["count"] += 1
            for key in ("asr_ms", "brain_ms", "total_ms", "first_audio_ms"):
                duration = _duration(row.get(key))
                if duration is not None:
                    turns[key].append(duration)
        elif event == "tool.complete":
            tools = report["tools"]
            tools["count"] += 1
            bump(tools["by_name"], row.get("tool", "?"))
            duration = _duration(row.get("duration_ms"))
            if duration is not None:
                tools["duration_ms"].append(duration)
            if row.get("error"):
                tools["errors"] += 1
        elif event and ("failed" in event or event.endswith(".error")):
            bump(report["failures"], event)

    ask_existing = []
    for path in (ask_paths or ()):
        if _path_exists(path):
            ask_existing.append(str(path))
            for row in read_rows([Path(path)]):
                if row.get("event") == "ask.done" and _inside(parse_ts(row.get("ts")), cutoff):
                    routing_rows.append(row)

    report["routing"] = routing_summary(
        turn_rows(routing_rows),
        read_labels(labels_path) if labels_path is not None else {})

    conversations = report["conversations"]
    for record in records:
        if not isinstance(record, dict):
            continue
        conversation = record.get("conversation") if isinstance(
            record.get("conversation"), dict) else record
        lease = record.get("lease") if isinstance(record.get("lease"), dict) else record
        stamp = _duration(conversation.get("updated_at"))
        if not _inside(stamp, cutoff):
            continue
        conversations["count"] += 1
        bump(conversations["by_lifecycle"], str(lease.get("lifecycle", "?")))
        turns = conversation.get("turns")
        conversations["turns"].append(len(turns) if isinstance(turns, list) else 0)

    if url:
        live = live_gate(url)
        report["sources"]["live"] = live
        # Wh per channel from the logged serving time and the gate's own
        # draw table. draw_w is an estimate for most channels, so the number
        # is labelled as one; without a reachable gate it is simply absent.
        draw = {}
        for row in live.get("channels") or []:
            if isinstance(row, dict):
                watts = _duration(row.get("draw_w"))
                if watts is not None:
                    draw[str(row.get("name"))] = watts
        for channel, values in report["upstream"]["latency_ms"].items():
            if channel in draw and values:
                wh = draw[channel] * (sum(values) / 1000.0) / 3600.0
                report["upstream"]["estimated_wh"][channel] = round(wh, 4)
    edgeever_existing = []
    ee_durations = []
    ee = report["edgeever"]
    for path in (edgeever_paths or ()):
        if _path_exists(path):
            edgeever_existing.append(str(path))
            for row in read_rows([Path(path)]):
                if not _inside(parse_ts(row.get("ts")), cutoff):
                    continue
                ev = str(row.get("event") or "")
                ok = row.get("ok") is True
                ee["events"] += 1
                dur = _duration(row.get("duration_ms"))
                if dur is not None and ev in ("edgeever.export", "edgeever.resolve", "edgeever.status", "edgeever.read", "edgeever.list"):
                    ee_durations.append(dur)
                if ev == "edgeever.export":
                    ee["exports_ok" if ok else "exports_err"] += 1
                elif ev == "edgeever.resolve":
                    ee["resolves_ok" if ok else "resolves_err"] += 1
                    handled = _duration(row.get("handled"))
                    if handled is not None:
                        ee["comments_handled"] += int(handled)
                elif ev == "edgeever.list":
                    ee["lists"] += 1
                elif ev == "edgeever.read":
                    ee["reads"] += 1
                elif ev == "edgeever.status":
                    ee["status_checks"] += 1
                    if not ok:
                        ee["status_unreachable"] += 1
                elif ev == "edgeever.login_copy":
                    ee["login_copies"] += 1
                if not ok and row.get("error_type"):
                    bump(ee["errors"], str(row["error_type"]))
    if ee_durations:
        ee["duration_ms_p50"] = round(float(statistics.median(ee_durations)), 1)

    report["sources"].update({
        "gate_log": [str(path) for path in gate_paths if _path_exists(path)],
        "voice_log": [str(path) for path in voice_paths if _path_exists(path)],
        "ask_log": ask_existing,
        "edgeever_log": edgeever_existing,
        "records": len(records),
    })
    return report


def live_gate(url):
    """The gate's in-memory ledger/circuits, if it answers: what the logs
    cannot know after a restart."""
    try:
        with urllib.request.urlopen(url.rstrip("/") + "/channels",
                                    timeout=5) as response:
            channels = json.loads(response.read().decode("utf-8"))
    except (OSError, ValueError):
        return {"reachable": False}
    if not isinstance(channels, dict) or not isinstance(channels.get("channels"), list):
        return {"reachable": False, "reason": "invalid_response"}
    rows = []
    invalid = 0
    for channel in channels["channels"]:
        if not isinstance(channel, dict) or not isinstance(channel.get("name"), str) or not channel["name"]:
            invalid += 1
            continue
        wanted = channel.get("wanted")
        energy = channel.get("energy")
        rows.append({"name": channel["name"],
                     "draw_w": _duration(channel.get("draw_w")),
                     "energy": energy if isinstance(energy, dict) else None,
                     "wanted": wanted if type(wanted) is int and wanted >= 0 else None})
    result = {"reachable": True, "channels": rows,
              "voice_busy": channels.get("voice_busy")}
    if invalid:
        result["invalid_channels"] = invalid
    return result


def _ms(value):
    return "-" if value is None else "%.0f ms" % value


def render(report) -> str:
    requests = report["requests"]
    upstream = report["upstream"]
    turns = report["turns"]
    tools = report["tools"]
    sessions = report["voice_sessions"]
    conversations = report["conversations"]
    lines = ["Fluxibri stats · %s · window: %s" % (
        time.strftime("%Y-%m-%d %H:%M"),
        "all" if report["window_cutoff"] is None
        else "since %s" % time.strftime("%Y-%m-%d %H:%M",
                                        time.localtime(report["window_cutoff"])))]
    lines.append("  Gate requests        %d (%d allowed, %d refused, %d unknown, %d bypass)"
                 % (requests["total"], requests["allowed"], requests["refused"], requests["unknown"],
                    requests["bypass"]))
    if requests["by_capability"]:
        lines.append("    by capability      " + " · ".join(
            "%s %d" % item for item in sorted(requests["by_capability"].items())))
    if requests["by_channel"]:
        lines.append("    by channel         " + " · ".join(
            "%s %d" % item for item in sorted(requests["by_channel"].items())))
    if requests["by_model"]:
        lines.append("    by model           " + " · ".join(
            "%s %d" % item for item in sorted(requests["by_model"].items())))
    route_request = requests["by_route_request"]
    if route_request:
        lines.append("    model selection    %d automatic · %d named"
                     % (route_request.get("automatic", 0), route_request.get("named", 0)))
    if requests["by_mode"]:
        lines.append("    gate mode          %d normal · %d bypass"
                     % (requests["by_mode"].get("on", 0), requests["by_mode"].get("off", 0)))
    if requests["pool_peers"]:
        lines.append("    pool overflow      " + " · ".join(
            "%s %d" % item for item in sorted(requests["pool_peers"].items())))
    if requests["refused_reasons"]:
        lines.append("    refused            " + " · ".join(
            "%s (%d)" % item for item in sorted(
                requests["refused_reasons"].items(), key=lambda i: -i[1])[:5]))
    lines.append("    named model        %d kept · %d rejected"
                 % (requests["named_kept"], requests["named_rejected"]))
    lines.append("  Upstream             %d replies · %s"
                 % (upstream["count"], " · ".join(
                     "%s: %d" % item for item in sorted(upstream["statuses"].items()))
                    or "-"))
    if upstream["outcomes"]:
        names = {"complete": "complete", "upstream_error": "worker error",
                 "upstream_truncated": "stream truncated", "client_closed": "client closed"}
        lines.append("    transport          " + " · ".join(
            "%s %d" % (names.get(outcome, outcome), count)
            for outcome, count in sorted(upstream["outcomes"].items())))
    for channel, values in sorted(upstream["latency_ms"].items()):
        lines.append("    latency            %-12s p50 %s · p95 %s" % (
            channel, _ms(percentile(values, 50)), _ms(percentile(values, 95))))
    for channel, values in sorted(upstream["first_data_ms"].items()):
        lines.append("    first stream data  %-12s p50 %s · p95 %s"
                     % (channel, _ms(percentile(values, 50)), _ms(percentile(values, 95))))
    if upstream["estimated_wh"]:
        lines.append("    energy (estimated) " + " · ".join(
            "%s %.3f Wh / %d req" % (
                channel, wh, upstream["by_channel"].get(channel, 0))
            for channel, wh in sorted(upstream["estimated_wh"].items())))
    tokens = upstream.get("tokens") or {}
    if tokens.get("requests_with_usage"):
        lines.append(
            "    tokens             %d total (%d prompt · %d completion · %d req)"
            % (tokens["total"], tokens["prompt"], tokens["completion"],
               tokens["requests_with_usage"])
        )
        if tokens.get("by_channel"):
            lines.append("      by channel       " + " · ".join(
                "%s %d (%d/%d)" % (
                    channel, row["total"], row["prompt"], row["completion"])
                for channel, row in sorted(tokens["by_channel"].items())))
    lines.append("  Voice                %d grants · %d renewed · %d ended · %d refused · %d unconfirmed"
                 % (sessions["started"], sessions["renewed"], sessions["ended"],
                    sessions["refused"], sessions["unconfirmed"]))
    lines.append("  Turns                %d · ASR p50 %s · brain p50 %s · total p50 %s · first audio p50 %s"
                 % (turns["count"], _ms(percentile(turns["asr_ms"], 50)),
                    _ms(percentile(turns["brain_ms"], 50)),
                    _ms(percentile(turns["total_ms"], 50)),
                    _ms(percentile(turns["first_audio_ms"], 50))))
    if turns["brain_ms"]:
        lines.append("    brain p95          %s" % _ms(percentile(turns["brain_ms"], 95)))
    lines.append("  Tools                %d · %s · duration p50 %s · %d errors"
                 % (tools["count"], " · ".join(
                     "%s %d" % item for item in sorted(tools["by_name"].items())) or "-",
                    _ms(percentile(tools["duration_ms"], 50)), tools["errors"]))
    routing = report.get("routing") or {}
    if routing.get("turns"):
        lines.append("  Routing              %d turns · %d switched · %d limited"
                     % (routing["turns"], routing["switched"], routing["limited"]))
        if routing.get("served_models"):
            lines.append("    model              " + " · ".join(
                "%s %d" % item for item in sorted(routing["served_models"].items())))
        if routing.get("served_channels"):
            lines.append("    channel            " + " · ".join(
                "%s %d" % item for item in sorted(routing["served_channels"].items())))
        if routing.get("elapsed_ms_p50") is not None:
            lines.append("    duration p50       %s" % _ms(routing["elapsed_ms_p50"]))
        burst = routing.get("swarm_burst") or {}
        if burst.get("runs"):
            lines.append("    swarm burst        %d runs · %d verified · %d verifier skipped · %d sources"
                         % (burst.get("runs", 0), burst.get("verified", 0),
                            burst.get("verifier_skipped", 0), burst.get("evidence_total", 0)))
        stages = routing.get("swarm_stages") or {}
        if stages:
            lines.append("    swarm stages       " + " · ".join(
                "%s p50 %s (%s)" % (
                    stage,
                    _ms(info.get("p50_ms")),
                    ",".join(sorted((info.get("channels") or {}).keys())) or "-",
                )
                for stage, info in sorted(stages.items())
            ))
        unverified = routing.get("unverified_urls") or {}
        if unverified.get("turns"):
            lines.append("    unverified URLs    %d turns · %d links flagged"
                         % (unverified.get("turns", 0), unverified.get("total", 0)))
        oor = routing.get("out_of_range_citations") or {}
        if oor.get("turns"):
            lines.append("    phantom citations  %d turns · %d numbers"
                         % (oor.get("turns", 0), oor.get("total", 0)))
        ask_tools = routing.get("tools_ran") or {}
        if ask_tools:
            lines.append("    ask tools          " + " · ".join(
                "%s %d" % item for item in sorted(ask_tools.items())))
        if routing.get("workspace_notes"):
            lines.append("    workspace notes    %d" % routing["workspace_notes"])
        if routing.get("required"):
            lines.append("    required           " + " · ".join(
                "%s %d" % item for item in sorted(routing["required"].items())))
        feedback = routing.get("feedback") or {}
        if feedback.get("good") or feedback.get("bad"):
            lines.append("    feedback           good %d · bad %d"
                         % (feedback.get("good", 0), feedback.get("bad", 0)))
            if feedback.get("by_bucket"):
                lines.append("      by bucket        " + " · ".join(
                    "%s %d/%d" % (name, counts["good"], counts["bad"])
                    for name, counts in sorted(feedback["by_bucket"].items())))
    ee = report.get("edgeever") or {}
    if ee.get("events"):
        parts = [
            "Export %d/%d" % (ee.get("exports_ok", 0), ee.get("exports_ok", 0) + ee.get("exports_err", 0)),
            "Resolve %d/%d (%d comments)" % (ee.get("resolves_ok", 0), ee.get("resolves_ok", 0) + ee.get("resolves_err", 0), ee.get("comments_handled", 0)),
        ]
        if ee.get("lists") or ee.get("reads"):
            parts.append("Search %d · Read %d" % (ee.get("lists", 0), ee.get("reads", 0)))
        parts.append("Health %d (%d offline)" % (ee.get("status_checks", 0), ee.get("status_unreachable", 0)))
        if ee.get("duration_ms_p50") is not None:
            parts.append("p50 %s" % _ms(ee["duration_ms_p50"]))
        lines.append("  EdgeEver             " + " · ".join(parts))
        if ee.get("errors"):
            lines.append("    EdgeEver errors    " + " · ".join(
                "%s %d" % item for item in sorted(ee["errors"].items())))
    if report["failures"]:
        lines.append("  Failures             " + " · ".join(
            "%s %d" % item for item in sorted(report["failures"].items())))
    lines.append("  Conversations        %d · %s · turns p50 %s"
                 % (conversations["count"], " · ".join(
                     "%s %d" % item for item in sorted(conversations["by_lifecycle"].items())),
                    "%.0f" % percentile(conversations["turns"], 50)
                    if conversations["turns"] else "-"))
    live = (report["sources"].get("live") or {})
    if live.get("reachable"):
        lines.append("  Live ledger          " + " · ".join(
            "%s %s" % (row["name"], json.dumps(row["energy"], ensure_ascii=False))
            for row in live["channels"] if row.get("energy")))
        lines.append("    wanted             " + " · ".join(
            "%s %d" % (row["name"], row["wanted"]) for row in live["channels"]
            if row.get("wanted")))
    elif live:
        lines.append("  Live ledger          " + (
            "gate reply invalid" if live.get("reason") == "invalid_response"
            else "gate unreachable"))
    power = report.get("power", {})
    if power.get("samples"):
        lines.append("  Power samples        " + " · ".join(
            "%s %d" % item for item in sorted(power["samples"].items())))
        if power["available"]:
            lines.append("    availability       " + " · ".join(
                "%s %d/%d" % (key, power["allowed"][key], count)
                for key, count in sorted(power["available"].items())))
    lines.append("  Sources              gate log %d · voice log %d · ask log %d · EdgeEver log %d · records %d"
                 % (len(report["sources"]["gate_log"]),
                    len(report["sources"]["voice_log"]),
                    len(report["sources"].get("ask_log") or ()),
                    len(report["sources"].get("edgeever_log") or ()),
                    report["sources"]["records"]))
    return "\n".join(lines)


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--gate-log", default="",
                        help="default: $FLUXIBRI_GATE_LOG or ~/Library/Logs/powergate.log")
    parser.add_argument("--voice-log", action="append", default=[],
                        help="repeatable; default: voice/voice-server.jsonl(.1)")
    parser.add_argument("--state-dir", default=None,
                        help="session records and feedback (default ~/.fluxibri/state)")
    parser.add_argument("--since", default=None, help="24h, 7d, 90m or an ISO time")
    parser.add_argument("--url", default=os.environ.get("FLUXIBRI_URL", ""),
                        help="gate URL for the live ledger or --sample-power (uses the configured gate)")
    parser.add_argument("--sample-power", action="store_true",
                        help="append one power sample from localhost and exit")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    cutoff = since_cutoff(args.since)
    if args.since is not None and (cutoff is None or not math.isfinite(cutoff)):
        parser.error("--since must be a duration like 24h or an ISO timestamp")
    gate_paths = [Path(args.gate_log).expanduser() if args.gate_log
                  else default_gate_log()]
    voice_paths = [Path(path).expanduser() for path in args.voice_log] or voice_logs()
    state_dir = Path(args.state_dir).expanduser() if args.state_dir else default_state_dir()
    if args.sample_power:
        try:
            sample_power(gate_base_url(args.url) if args.url else default_gate_url(), state_dir)
        except ValueError as error:
            parser.error(str(error))
        return 0
    report = summarize(gate_paths, voice_paths, session_records(state_dir),
                       cutoff=cutoff, url=gate_base_url(args.url),
                       labels_path=feedback_path(state_dir),
                       ask_paths=[default_ask_log(state_dir)],
                       edgeever_paths=[default_edgeever_log(state_dir)])
    report["power"] = power_summary(state_dir, cutoff)
    if args.json:
        print(json.dumps(report, ensure_ascii=False, indent=2, default=str))
    else:
        print(render(report))
    return 0


if __name__ == "__main__":
    sys.exit(main())
