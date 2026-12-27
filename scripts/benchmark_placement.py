#!/usr/bin/env python3
"""Compare bounded, checkable requests through Powergate. Print one JSON row per trial."""

import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
import json
import os
from pathlib import Path
from statistics import median
import struct
import sys
import time
from urllib import error, request
import zlib

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.config import chat_url_for_gate, default_gate_url, qualify_model
from fluxibri.gate_http import extract_choice_text, fetch_channels, suppress_thinking
from fluxibri.tool_catalog import TOOL_SCHEMAS

TOOLS = {tool["function"]["name"]: tool for tool in TOOL_SCHEMAS}
VISION_COLORS = {"red": (255, 0, 0), "blue": (0, 0, 255),
                 "green": (0, 255, 0), "yellow": (255, 255, 0)}


def color_tile(rgb):
    """Encode a uniform RGB fixture as a data URL with no image dependency."""
    def chunk(kind, data):
        return (struct.pack(">I", len(data)) + kind + data
                + struct.pack(">I", zlib.crc32(kind + data)))

    size = 448
    header = struct.pack(">IIBBBBB", size, size, 8, 2, 0, 0, 0)
    pixels = (b"\x00" + bytes(rgb) * size) * size
    png = (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
           + chunk(b"IDAT", zlib.compress(pixels)) + chunk(b"IEND", b""))
    return "data:image/png;base64," + base64.b64encode(png).decode("ascii")


def task(workload, index):
    if workload == "vision-color":
        color, rgb = tuple(VISION_COLORS.items())[index]
        content = [
            {"type": "text", "text": "Which single color fills this image? Answer with just the color name."},
            {"type": "image_url", "image_url": {"url": color_tile(rgb)}},
        ]
        return {"messages": [{"role": "user", "content": content}]}, color
    if workload == "lookup":
        code = "TEAL-%d" % (37 + index)
        prompt = "Return just the order code from this label: crate 12, order %s, shelf 8." % code
        return {"messages": [{"role": "user", "content": prompt}]}, code
    name = ("power_status", "current_time")[index % 2]
    prompt = ("Wie ist der Energiestatus?", "Wie spät ist es?")[index % 2]
    return {"messages": [{"role": "user", "content": prompt}],
            "tools": [TOOLS[name]],
            "tool_choice": {"type": "function", "function": {"name": name}}}, name


def correct(workload, expected, choice):
    message = choice["message"]
    calls = message.get("tool_calls") or []
    if workload in ("lookup", "vision-color"):
        answer = extract_choice_text({"choices": [choice]}, strip_think=True)
        if workload == "vision-color":
            answer = answer.casefold().rstrip(".!")
        return (choice.get("finish_reason") == "stop" and not calls and
                answer == expected)
    if choice.get("finish_reason") != "tool_calls" or len(calls) != 1:
        return False
    call = calls[0]["function"]
    try:
        return call["name"] == expected and json.loads(call["arguments"]) == {}
    except (ValueError, TypeError, KeyError):
        return False


def discover_candidates(payload, capability):
    """Return advertised ``channel:model`` candidates for one capability.

    The gate inventory is the source of truth: no host, channel or model name
    is hardcoded in evaluation tooling. Roles stay capability-based so new
    nodes and replacement models are picked up on the next inventory refresh.
    """
    channels = payload.get("channels") if isinstance(payload, dict) else None
    if not isinstance(channels, list):
        raise ValueError("gate inventory has no channels list")
    candidates = []
    for channel in channels:
        if not isinstance(channel, dict) or channel.get("capability") != capability:
            continue
        name = channel.get("name")
        if not isinstance(name, str) or not name:
            continue
        for model in channel.get("models") or []:
            if isinstance(model, str) and model:
                candidate = qualify_model(name, model)
                if candidate not in candidates:
                    candidates.append(candidate)
    return sorted(candidates)


def fetch_candidates(gate_url, capability):
    payload = fetch_channels(gate_url, timeout=5.0)
    return discover_candidates(payload, capability)


def record_row(path, row, *, role, candidate):
    """Append a content-free local benchmark observation outside Git."""
    path = Path(path).expanduser()
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    observation = {k: v for k, v in row.items() if k != "answer"}
    observation.setdefault("schema", 1)
    observation.setdefault("kind", "benchmark_trial")
    observation.setdefault("role", role)
    observation.setdefault("candidate", candidate)
    observation.setdefault("route", candidate)
    observation.setdefault("channel", observation.get("channel") or candidate.partition(":")[0])
    observation.setdefault("served_model", observation.get("served") or "")
    mode = str(observation.get("mode") or "default")
    observation.setdefault("thinking_mode", "thinking_off" if mode == "thinking-off" else mode)
    observation.setdefault("recorded_at", datetime.now(timezone.utc).isoformat())
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
    with os.fdopen(fd, "a", encoding="utf-8") as handle:
        handle.write(json.dumps(observation, ensure_ascii=False) + "\n")
    try:
        os.chmod(path, 0o600)
    except OSError:
        pass


def trial(url, model, workload, index, mode, timeout):
    channel, _, pack = model.partition(":")
    body, expected = task(workload, index)
    body.update(model=model, temperature=0, max_tokens=64, stream=False)
    if mode == "thinking-off":
        suppress_thinking(body, enabled=False)
    started = time.monotonic()
    row = dict(model=model, workload=workload, index=index, mode=mode, success=False)
    req = request.Request(url, data=json.dumps(body).encode(),
                          headers={"Content-Type": "application/json"})
    try:
        with request.urlopen(req, timeout=timeout) as response:
            data = json.load(response)
            row["channel"] = response.headers.get("X-Fluxibri-Channel")
        row["served"] = data.get("model")
        choice = data["choices"][0]
        if workload == "vision-color":
            row.update(expected=expected, answer=choice["message"].get("content"))
        row.update(tokens=data.get("usage", {}).get("completion_tokens"),
                   finish=choice.get("finish_reason"),
                   success=(row["channel"] == channel and row["served"] == pack
                            and correct(workload, expected, choice)))
    except (OSError, ValueError, KeyError, IndexError, TypeError) as exc:
        row["error"] = "HTTP %d" % exc.code if isinstance(exc, error.HTTPError) else type(exc).__name__
    row["seconds"] = round(time.monotonic() - started, 4)
    return row


def benchmark(model, args):
    # Index zero warms both modes. Reverse their order on alternate pairs.
    modes = ("default", "thinking-off")
    for index in range(args.pairs + 1):
        for workload in ("lookup", "forced-status"):
            for mode in (modes if index % 2 else reversed(modes)):
                row = trial(args.url, model, workload, index, mode, args.timeout)
                yield row
                if "error" in row:
                    return


def bursts(model, args):
    """Time the same two independent tasks sequentially and concurrently."""
    with ThreadPoolExecutor(max_workers=2) as pool:
        for index in range(args.pairs + 1):
            for clients in ((1, 2) if index % 2 else (2, 1)):
                def run(i):
                    return trial(args.url, model, args.burst_workload, 2 * index + i,
                                 "default", args.timeout)

                started = time.monotonic()
                pair = list(map(run, range(2)) if clients == 1 else pool.map(run, range(2)))
                finished = time.monotonic()
                row = {"model": model, "index": index, "clients": clients,
                       "started_monotonic_s": started, "finished_monotonic_s": finished,
                       "seconds": round(finished - started, 4), "requests": pair,
                       "success": all(r["success"] for r in pair)}
                yield row
                if any("error" in r for r in pair):
                    return


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model", action="append", help="channel:model, repeatable")
    parser.add_argument("--capability", choices=("text", "vision"),
                        help="discover candidates for a capability from the configured gate")
    parser.add_argument("--discover", action="store_true",
                        help="print capability candidates from /channels and exit")
    parser.add_argument("--gate-url", default=default_gate_url(),
                        help="gate base URL for capability discovery")
    parser.add_argument("--url", default=None,
                        help="chat completions endpoint (default: configured Powergate)")
    parser.add_argument("--record", type=Path, default=None,
                        help="append content-free JSONL observations to this local file")
    parser.add_argument("--pairs", type=int, default=4)
    panel = parser.add_mutually_exclusive_group()
    panel.add_argument("--burst-comparison", action="store_true",
                       help="compare a pair of tasks in sequence and in parallel using channel defaults")
    panel.add_argument("--vision", action="store_true",
                       help="check the color of four synthetic tiles on an instruction-following vision model")
    parser.add_argument("--burst-workload", choices=("lookup", "forced-status"), default="lookup")
    parser.add_argument("--timeout", type=float, default=45)
    args = parser.parse_args(argv)
    args.url = args.url or chat_url_for_gate(args.gate_url)
    models = list(args.model or [])
    if args.capability:
        try:
            discovered = fetch_candidates(args.gate_url, args.capability)
        except (OSError, ValueError) as exc:
            print("could not discover %s candidates from %s: %s" % (
                args.capability, args.gate_url.rstrip("/") + "/channels", exc), file=sys.stderr)
            return 2
        if args.discover:
            print(json.dumps({"capability": args.capability, "candidates": discovered}, indent=2))
            return 0
        for candidate in discovered:
            if candidate not in models:
                models.append(candidate)
    if args.discover:
        parser.error("--discover requires --capability")
    if not models:
        parser.error("supply --model or --capability with configured candidates")
    if args.pairs < 1 or args.timeout <= 0 or any(not all(m.partition(":")[::2]) for m in models):
        parser.error("supply channel:model and positive pairs and timeout")
    role = args.capability or ("vision" if args.vision else "text")

    def emit(row, model):
        print(json.dumps(row), flush=True)
        if args.record is not None:
            record_row(args.record, row, role=role, candidate=model)

    failed_vision = False
    for model in models:
        if args.vision:
            for index in range(len(VISION_COLORS)):
                row = trial(args.url, model, "vision-color", index, "default", args.timeout)
                emit(row, model)
                failed_vision |= not row["success"]
            continue
        if args.burst_comparison:
            for row in bursts(model, args):
                emit(row, model)
            continue
        results = []
        for row in benchmark(model, args):
            emit(row, model)
            if row["index"]:
                results.append(row)
        for workload in ("lookup", "forced-status"):
            for mode in ("default", "thinking-off"):
                times = [r["seconds"] for r in results if r["workload"] == workload
                         and r["mode"] == mode and r["success"]]
                elapsed = "%.3f s" % median(times) if times else "n/a"
                print("%s %s %s: %d/%d planned checks passed, successful median %s"
                      % (model, workload, mode, len(times), args.pairs, elapsed), file=sys.stderr)
    return int(failed_vision)


if __name__ == "__main__":
    sys.exit(main())
