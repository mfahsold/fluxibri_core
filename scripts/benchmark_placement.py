#!/usr/bin/env python3
"""Compare bounded, checkable requests through Powergate. Print one JSON row per trial."""

import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
import json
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

from fluxibri.config import chat_url_for_gate, default_gate_url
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
        answer = (message.get("content") or "").strip()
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


def trial(url, model, workload, index, mode, timeout):
    channel, _, pack = model.partition(":")
    body, expected = task(workload, index)
    body.update(model=model, temperature=0, max_tokens=64, stream=False)
    if mode == "thinking-off":
        body["chat_template_kwargs"] = {"enable_thinking": False}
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
    parser.add_argument("--model", action="append", required=True, help="channel:model, repeatable")
    parser.add_argument("--url", default=chat_url_for_gate(default_gate_url()),
                        help="chat completions endpoint (default: configured Powergate)")
    parser.add_argument("--pairs", type=int, default=4)
    panel = parser.add_mutually_exclusive_group()
    panel.add_argument("--burst-comparison", action="store_true",
                       help="compare a pair of tasks in sequence and in parallel using channel defaults")
    panel.add_argument("--vision", action="store_true",
                       help="check the color of four synthetic tiles on an instruction-following vision model")
    parser.add_argument("--burst-workload", choices=("lookup", "forced-status"), default="lookup")
    parser.add_argument("--timeout", type=float, default=45)
    args = parser.parse_args(argv)
    if args.pairs < 1 or args.timeout <= 0 or any(not all(m.partition(":")[::2]) for m in args.model):
        parser.error("supply channel:model and positive pairs and timeout")
    failed_vision = False
    for model in args.model:
        if args.vision:
            for index in range(len(VISION_COLORS)):
                row = trial(args.url, model, "vision-color", index, "default", args.timeout)
                print(json.dumps(row), flush=True)
                failed_vision |= not row["success"]
            continue
        if args.burst_comparison:
            for row in bursts(model, args):
                print(json.dumps(row), flush=True)
            continue
        results = []
        for row in benchmark(model, args):
            print(json.dumps(row), flush=True)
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
