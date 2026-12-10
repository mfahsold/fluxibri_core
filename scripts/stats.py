#!/usr/bin/env python3
"""Household statistics from the local logs - no new telemetry, no network.

The installed system already writes what it does: the gate's decision lines,
the voice server's JSONL events, and the durable session records.  This reads
them and prints what actually happened: which channel served what, where it
refused and why, how long ASR, brain and TTS took, which tools ran, and how
many conversations exist.  Prompt content is never printed.

    python3 scripts/stats.py                 # everything on disk
    python3 scripts/stats.py --since 24h     # the last day (also 90m, 7d, ISO)
    python3 scripts/stats.py --json          # machine-readable

Standard library only.  Missing sources are named, not invented.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import statistics
import sys
import time
import urllib.request
from datetime import datetime
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.feedback import feedback_path  # noqa: E402
from fluxibri.routing_evidence import (  # noqa: E402
    read_labels, summary as routing_summary, turn_rows)

GATE_LINE = re.compile(r"^(\S+) (gate\.\w+) (.*)$")
FIELD = re.compile(r'(\w+)=("[^"]*"|\S+)')


def default_gate_log() -> Path:
    override = os.environ.get("FLUXIBRI_GATE_LOG", "").strip()
    if override:
        return Path(override).expanduser()
    return Path.home() / "Library" / "Logs" / "powergate.log"


def voice_logs() -> list:
    base = REPO / "voice"
    return [base / "voice-server.jsonl", base / "voice-server.jsonl.1"]


def session_records(state_dir=None) -> list:
    directory = Path(state_dir or Path.home() / ".fluxibri" / "state" / "sessions")
    records = []
    for path in sorted(directory.glob("s_*.json")):
        try:
            records.append(json.loads(path.read_text(encoding="utf-8")))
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
        if not path or not path.exists():
            continue
        for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
            match = GATE_LINE.match(line)
            if match:
                yield parse_ts(match.group(1)), match.group(2), parse_fields(match.group(3))


def voice_events(paths):
    for path in paths:
        if not path.exists():
            continue
        for line in path.read_text(encoding="utf-8", errors="replace").splitlines():
            try:
                row = json.loads(line)
            except ValueError:
                continue
            if isinstance(row, dict):
                yield parse_ts(row.get("ts")), str(row.get("event", "")), row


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
    return cutoff is None or stamp is None or stamp >= cutoff


def summarize(gate_paths, voice_paths, records, cutoff=None, url="",
              labels_path=None):
    report = {
        "window_cutoff": cutoff,
        "requests": {"total": 0, "allowed": 0, "refused": 0, "bypass": 0,
                     "by_capability": {}, "by_channel": {}, "by_model": {},
                     "refused_reasons": {}, "named_kept": 0, "named_rejected": 0},
        "upstream": {"count": 0, "statuses": {}, "by_channel": {},
                     "latency_ms": {}, "estimated_wh": {}},
        "voice_sessions": {"started": 0, "renewed": 0, "ended": 0,
                           "refused": 0},
        "turns": {"count": 0, "asr_ms": [], "brain_ms": [], "total_ms": [],
                  "first_audio_ms": []},
        "tools": {"count": 0, "by_name": {}, "duration_ms": [], "errors": 0},
        "failures": {},
        "conversations": {"count": 0, "by_lifecycle": {}, "turns": []},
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
            allowed = fields.get("allowed") == "true"
            requests["allowed" if allowed else "refused"] += 1
            if fields.get("bypass") == "true":
                requests["bypass"] += 1
            bump(requests["by_capability"], fields.get("capability", "?"))
            if fields.get("channel"):
                bump(requests["by_channel"], fields["channel"])
            if fields.get("model"):
                bump(requests["by_model"], fields["model"])
            if not allowed and fields.get("reason"):
                bump(requests["refused_reasons"], fields["reason"])
            named = fields.get("named", "")
            if named == "named model kept":
                requests["named_kept"] += 1
            elif named:
                requests["named_rejected"] += 1
        elif event == "gate.forward":
            upstream = report["upstream"]
            upstream["count"] += 1
            bump(upstream["statuses"], fields.get("status", "?"))
            channel = fields.get("channel", "?")
            bump(upstream["by_channel"], channel)
            if fields.get("duration_ms"):
                upstream["latency_ms"].setdefault(channel, []).append(
                    float(fields["duration_ms"]))
        elif event == "gate.session":
            sessions = report["voice_sessions"]
            action = fields.get("action", "")
            allowed = fields.get("allowed") != "false"
            if action == "start":
                sessions["started" if allowed else "refused"] += 1
            elif action == "renew":
                sessions["renewed" if allowed else "refused"] += 1
            elif action == "end":
                sessions["ended"] += 1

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
                if row.get(key) is not None:
                    turns[key].append(float(row[key]))
        elif event == "tool.complete":
            tools = report["tools"]
            tools["count"] += 1
            bump(tools["by_name"], row.get("tool", "?"))
            if row.get("duration_ms") is not None:
                tools["duration_ms"].append(float(row["duration_ms"]))
            if row.get("error"):
                tools["errors"] += 1
        elif event and ("failed" in event or event.endswith(".error")):
            bump(report["failures"], event)

    report["routing"] = routing_summary(
        turn_rows(routing_rows),
        read_labels(labels_path) if labels_path is not None else {})

    conversations = report["conversations"]
    for record in records:
        conversation = record.get("conversation") if isinstance(
            record.get("conversation"), dict) else record
        lease = record.get("lease") if isinstance(record.get("lease"), dict) else record
        stamp = conversation.get("updated_at")
        if cutoff is not None and stamp is not None and float(stamp) < cutoff:
            continue
        conversations["count"] += 1
        bump(conversations["by_lifecycle"], str(lease.get("lifecycle", "?")))
        conversations["turns"].append(len(conversation.get("turns") or []))

    if url:
        live = live_gate(url)
        report["sources"]["live"] = live
        # Wh per channel from the logged serving time and the gate's own
        # draw table. draw_w is an estimate for most channels, so the number
        # is labelled as one; without a reachable gate it is simply absent.
        draw = {str(row.get("name")): float(row["draw_w"])
                for row in live.get("channels") or []
                if row.get("draw_w")}
        for channel, values in report["upstream"]["latency_ms"].items():
            if channel in draw and values:
                wh = draw[channel] * (sum(values) / 1000.0) / 3600.0
                report["upstream"]["estimated_wh"][channel] = round(wh, 4)
    report["sources"].update({
        "gate_log": [str(path) for path in gate_paths if path and path.exists()],
        "voice_log": [str(path) for path in voice_paths if path.exists()],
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
    rows = []
    for channel in channels.get("channels") or []:
        rows.append({"name": channel.get("name"),
                     "draw_w": channel.get("draw_w"),
                     "energy": channel.get("energy"),
                     "wanted": channel.get("wanted", 0)})
    return {"reachable": True, "channels": rows,
            "voice_busy": channels.get("voice_busy")}


def _ms(value):
    return "-" if value is None else "%.0f ms" % value


def render(report) -> str:
    requests = report["requests"]
    upstream = report["upstream"]
    turns = report["turns"]
    tools = report["tools"]
    sessions = report["voice_sessions"]
    conversations = report["conversations"]
    lines = ["Fluxibri Statistik · %s · Fenster: %s" % (
        time.strftime("%Y-%m-%d %H:%M"),
        "alles" if report["window_cutoff"] is None
        else "seit %s" % time.strftime("%Y-%m-%d %H:%M",
                                       time.localtime(report["window_cutoff"])))]
    lines.append("  Gate-Anfragen        %d (%d erlaubt, %d verweigert, %d Bypass)"
                 % (requests["total"], requests["allowed"], requests["refused"],
                    requests["bypass"]))
    if requests["by_capability"]:
        lines.append("    nach Fähigkeit     " + " · ".join(
            "%s %d" % item for item in sorted(requests["by_capability"].items())))
    if requests["by_channel"]:
        lines.append("    nach Kanal         " + " · ".join(
            "%s %d" % item for item in sorted(requests["by_channel"].items())))
    if requests["by_model"]:
        lines.append("    nach Modell        " + " · ".join(
            "%s %d" % item for item in sorted(requests["by_model"].items())))
    if requests["refused_reasons"]:
        lines.append("    verweigert         " + " · ".join(
            "%s (%d)" % item for item in sorted(
                requests["refused_reasons"].items(), key=lambda i: -i[1])[:5]))
    lines.append("    benanntes Modell   %d behalten · %d wegen Watt verworfen"
                 % (requests["named_kept"], requests["named_rejected"]))
    lines.append("  Upstream             %d Antworten · %s"
                 % (upstream["count"], " · ".join(
                     "%s: %d" % item for item in sorted(upstream["statuses"].items()))
                    or "-"))
    for channel, values in sorted(upstream["latency_ms"].items()):
        lines.append("    Latenz             %-12s p50 %s · p95 %s" % (
            channel, _ms(percentile(values, 50)), _ms(percentile(values, 95))))
    if upstream["estimated_wh"]:
        lines.append("    Energie (geschätzt) " + " · ".join(
            "%s %.3f Wh / %d Anfragen" % (
                channel, wh, upstream["by_channel"].get(channel, 0))
            for channel, wh in sorted(upstream["estimated_wh"].items())))
    lines.append("  Sprache              %d Grants · %d verlängert · %d beendet · %d verweigert"
                 % (sessions["started"], sessions["renewed"], sessions["ended"],
                    sessions["refused"]))
    lines.append("  Turns                %d · ASR p50 %s · Gehirn p50 %s · gesamt p50 %s · erstes Audio p50 %s"
                 % (turns["count"], _ms(percentile(turns["asr_ms"], 50)),
                    _ms(percentile(turns["brain_ms"], 50)),
                    _ms(percentile(turns["total_ms"], 50)),
                    _ms(percentile(turns["first_audio_ms"], 50))))
    if turns["brain_ms"]:
        lines.append("    Gehirn p95         %s" % _ms(percentile(turns["brain_ms"], 95)))
    lines.append("  Werkzeuge            %d · %s · Dauer p50 %s · %d Fehler"
                 % (tools["count"], " · ".join(
                     "%s %d" % item for item in sorted(tools["by_name"].items())) or "-",
                    _ms(percentile(tools["duration_ms"], 50)), tools["errors"]))
    routing = report.get("routing") or {}
    if routing.get("turns"):
        lines.append("  Routing              %d Turns · %d gewechselt · %d begrenzt"
                     % (routing["turns"], routing["switched"], routing["limited"]))
        if routing.get("served_models"):
            lines.append("    Modell             " + " · ".join(
                "%s %d" % item for item in sorted(routing["served_models"].items())))
        if routing.get("required"):
            lines.append("    angefordert        " + " · ".join(
                "%s %d" % item for item in sorted(routing["required"].items())))
        feedback = routing.get("feedback") or {}
        if feedback.get("good") or feedback.get("bad"):
            lines.append("    Feedback           gut %d · schlecht %d"
                         % (feedback.get("good", 0), feedback.get("bad", 0)))
            if feedback.get("by_bucket"):
                lines.append("      nach Bucket      " + " · ".join(
                    "%s %d/%d" % (name, counts["good"], counts["bad"])
                    for name, counts in sorted(feedback["by_bucket"].items())))
    if report["failures"]:
        lines.append("  Fehler               " + " · ".join(
            "%s %d" % item for item in sorted(report["failures"].items())))
    lines.append("  Gespräche            %d · %s · Runden p50 %s"
                 % (conversations["count"], " · ".join(
                     "%s %d" % item for item in sorted(conversations["by_lifecycle"].items())),
                    "%.0f" % percentile(conversations["turns"], 50)
                    if conversations["turns"] else "-"))
    live = (report["sources"].get("live") or {})
    if live.get("reachable"):
        lines.append("  Live-Ledger          " + " · ".join(
            "%s %s" % (row["name"], json.dumps(row["energy"], ensure_ascii=False))
            for row in live["channels"] if row.get("energy")))
        lines.append("    wanted             " + " · ".join(
            "%s %d" % (row["name"], row["wanted"]) for row in live["channels"]
            if row.get("wanted")))
    elif live:
        lines.append("  Live-Ledger          Gate nicht erreichbar")
    lines.append("  Quellen              Gate-Log %d · Voice-Log %d · Records %d"
                 % (len(report["sources"]["gate_log"]),
                    len(report["sources"]["voice_log"]),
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
    parser.add_argument("--since", default="", help="24h, 7d, 90m or an ISO time")
    parser.add_argument("--url", default=os.environ.get("FLUXIBRI_URL", ""),
                        help="include the gate's live ledger from this URL")
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    gate_paths = [Path(args.gate_log).expanduser() if args.gate_log
                  else default_gate_log()]
    voice_paths = [Path(path).expanduser() for path in args.voice_log] or voice_logs()
    state_dir = Path(args.state_dir).expanduser() if args.state_dir else None
    report = summarize(gate_paths, voice_paths, session_records(args.state_dir),
                       cutoff=since_cutoff(args.since), url=args.url,
                       labels_path=feedback_path(state_dir))
    if args.json:
        print(json.dumps(report, ensure_ascii=False, indent=2, default=str))
    else:
        print(render(report))
    return 0


if __name__ == "__main__":
    sys.exit(main())
