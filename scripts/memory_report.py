#!/usr/bin/env python3
"""Report the four memory numbers separately instead of one "available".

"Available RAM" is a single number that hides which of four different things
moved: the resident set of the process (RSS), memory it pinned (mlock), the
cgroup's charge, and the page cache.  A model that fits because half its
weights are clean page cache is a different machine from one that fits in
anonymous memory - and on a box with an NPU the numbers disagree per process.

Linux reads /proc and the cgroup filesystem.  macOS reports what vm_stat and
ps actually expose and says n/a for the rest; it never guesses a number.

    python3 scripts/memory_report.py                 # system only
    python3 scripts/memory_report.py --pid 4242      # one process
    python3 scripts/memory_report.py --pid 4242 --json

Standard library only.
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
import platform
import re
import subprocess
import sys
from typing import Any, Dict, Iterable, List, Optional


def _number(value: Any) -> int:
    try:
        return max(0, int(value))
    except (TypeError, ValueError):
        return 0


def parse_meminfo(text: str) -> Dict[str, int]:
    """Parse /proc/meminfo: kB fields become bytes, unitless counts stay counts."""
    values: Dict[str, int] = {}
    for line in text.splitlines():
        if ":" not in line:
            continue
        key, rest = line.split(":", 1)
        parts = rest.split()
        if not parts:
            continue
        amount = _number(parts[0])
        unit = parts[1].lower() if len(parts) > 1 else ""
        if unit == "kb":
            amount *= 1024
        elif unit == "mb":
            amount *= 1024 * 1024
        elif unit == "gb":
            amount *= 1024 * 1024 * 1024
        values[key.strip()] = amount
    return values


def parse_status(text: str) -> Dict[str, int]:
    """Parse the Vm* lines of /proc/<pid>/status into bytes."""
    values: Dict[str, int] = {}
    for line in text.splitlines():
        if not line.startswith("Vm"):
            continue
        key, _, rest = line.partition(":")
        parts = rest.split()
        if parts:
            values[key] = _number(parts[0]) * 1024
    return values


def parse_cgroup(text: str) -> Optional[Dict[str, Any]]:
    """Pick the memory controller line from /proc/<pid>/cgroup."""
    for line in text.splitlines():
        fields = line.split(":", 2)
        if len(fields) != 3:
            continue
        hierarchy, controllers, path = fields
        names = controllers.split(",") if controllers else []
        if hierarchy == "0" and not controllers:
            return {"version": 2, "path": path.strip()}
        if "memory" in names:
            return {"version": 1, "path": path.strip()}
    return None


def parse_cgroup_stat(text: str) -> Dict[str, int]:
    values: Dict[str, int] = {}
    for line in text.splitlines():
        fields = line.split()
        if len(fields) == 2:
            values[fields[0]] = _number(fields[1])
    return values


def parse_vm_stat(text: str) -> Dict[str, int]:
    """Parse macOS vm_stat into bytes, keyed by lower-case page label."""
    values: Dict[str, int] = {}
    page_size = 4096
    for line in text.splitlines():
        match = re.search(r"page size of (\d+) bytes", line)
        if match:
            page_size = _number(match.group(1))
            continue
        if ":" not in line:
            continue
        key, rest = line.split(":", 1)
        if not rest.strip().rstrip(".").isdigit():
            continue
        values[key.strip().lower()] = _number(rest.strip().rstrip(".")) * page_size
    return values


def human(amount: Optional[int]) -> str:
    if amount is None:
        return "n/a"
    value = float(amount)
    for unit in ("B", "KiB", "MiB", "GiB", "TiB"):
        if value < 1024 or unit == "TiB":
            return ("%.0f %s" if unit == "B" else "%.1f %s") % (value, unit)
        value /= 1024
    return "%d B" % amount


def _read(path: Path) -> str:
    try:
        return path.read_text(encoding="utf-8", errors="replace")
    except OSError:
        return ""


def _run(argv: List[str]) -> str:
    try:
        result = subprocess.run(argv, capture_output=True, text=True, timeout=5)
    except (OSError, subprocess.TimeoutExpired):
        return ""
    return result.stdout if result.returncode == 0 else ""


def collect_system() -> Dict[str, Any]:
    if sys.platform == "darwin":
        stats = parse_vm_stat(_run(["vm_stat"]))
        total = _number(_run(["sysctl", "-n", "hw.memsize"]).strip())
        free = stats.get("pages free")
        inactive = stats.get("pages inactive")
        speculative = stats.get("pages speculative")
        available = None
        if free is not None and inactive is not None:
            available = free + inactive + (speculative or 0)
        return {
            "platform": "darwin",
            "total": total or None,
            "available": available,
            "available_source": "approx: free + inactive + speculative",
            "page_cache": (stats.get("file-backed pages")
                           if "file-backed pages" in stats else None),
            "page_cache_source": "file-backed pages",
            "pinned": stats.get("pages wired down"),
            "pinned_source": "wired pages (system)",
        }
    meminfo = parse_meminfo(_read(Path("/proc/meminfo")))
    cached = meminfo.get("Cached", 0) + meminfo.get("SReclaimable", 0)
    return {
        "platform": "linux",
        "total": meminfo.get("MemTotal"),
        "available": meminfo.get("MemAvailable"),
        "available_source": "/proc/meminfo MemAvailable",
        "page_cache": cached,
        "page_cache_source": "Cached + SReclaimable",
        "pinned": meminfo.get("Mlocked"),
        "pinned_source": "Mlocked (system)",
    }


def _cgroup_memory(pid: int) -> Optional[Dict[str, Any]]:
    if sys.platform != "linux":
        return None
    entry = parse_cgroup(_read(Path("/proc/%d/cgroup" % pid)))
    if not entry:
        return None
    path = entry["path"]
    if entry["version"] == 2:
        base = Path("/sys/fs/cgroup") / path.lstrip("/")
        current = _read(base / "memory.current")
        limit = _read(base / "memory.max")
        stat = parse_cgroup_stat(_read(base / "memory.stat"))
        return {
            "version": 2, "path": path,
            "current": _number(current.strip()) if current.strip().isdigit() else None,
            "limit": _number(limit.strip()) if limit.strip().isdigit() else None,
            "anon": stat.get("anon"), "file": stat.get("file"),
            "slab_reclaimable": stat.get("slab_reclaimable"),
            "unevictable": stat.get("unevictable"),
        }
    base = Path("/sys/fs/cgroup/memory") / path.lstrip("/")
    usage = _read(base / "memory.usage_in_bytes")
    limit = _read(base / "memory.limit_in_bytes")
    stat = parse_cgroup_stat(_read(base / "memory.stat"))
    return {
        "version": 1, "path": path,
        "current": _number(usage.strip()) if usage.strip().isdigit() else None,
        "limit": _number(limit.strip()) if limit.strip().isdigit() else None,
        "anon": stat.get("rss"), "file": stat.get("cache"),
        "slab_reclaimable": stat.get("slab_reclaimable"),
        "unevictable": stat.get("unevictable"),
    }


def collect_process(pid: int) -> Dict[str, Any]:
    report: Dict[str, Any] = {"pid": pid, "name": "", "rss": None, "peak": None,
                              "swap": None, "pinned": None, "cgroup": None}
    if sys.platform == "darwin":
        output = _run(["ps", "-o", "rss=,vsz=,comm=", "-p", str(pid)]).strip()
        if output:
            fields = output.split(None, 2)
            if len(fields) >= 3:
                report["rss"] = _number(fields[0]) * 1024
                report["name"] = fields[2]
        return report
    status = parse_status(_read(Path("/proc/%d/status" % pid)))
    report["name"] = _read(Path("/proc/%d/comm" % pid)).strip()
    report["rss"] = status.get("VmRSS")
    report["peak"] = status.get("VmHWM")
    report["swap"] = status.get("VmSwap")
    report["pinned"] = status.get("VmLck")
    report["cgroup"] = _cgroup_memory(pid)
    return report


def render(report: Dict[str, Any]) -> str:
    system = report["system"]
    lines = ["== %s (%s) ==" % (report["host"], system["platform"])]
    lines.append("system   total %s · available %s%s" % (
        human(system.get("total")), human(system.get("available")),
        "" if system.get("available") is None
        else " (%s)" % system.get("available_source")))
    lines.append("         page cache %s (%s) · pinned %s (%s)" % (
        human(system.get("page_cache")), system.get("page_cache_source"),
        human(system.get("pinned")), system.get("pinned_source")))
    for process in report["processes"]:
        lines.append("")
        lines.append("pid %d %s" % (process["pid"],
                                    ("(" + process["name"] + ")")
                                    if process.get("name") else ""))
        lines.append("  RSS      %s · peak %s · swap %s" % (
            human(process.get("rss")), human(process.get("peak")),
            human(process.get("swap"))))
        lines.append("  pinned   %s" % (
            human(process.get("pinned")) if process.get("pinned") is not None
            else "n/a (this platform does not expose per-process locked memory)"))
        cgroup = process.get("cgroup")
        if cgroup:
            lines.append(
                "  cgroup   v%d %s · anon %s · file %s · current %s · limit %s" % (
                    cgroup["version"], cgroup["path"], human(cgroup.get("anon")),
                    human(cgroup.get("file")), human(cgroup.get("current")),
                    human(cgroup.get("limit"))))
            lines.append("  page cache %s (cgroup file)" % human(cgroup.get("file")))
        else:
            lines.append("  cgroup   n/a%s" % (
                " (no cgroups on this platform)"
                if sys.platform != "linux" else ""))
            lines.append("  page cache n/a (compare the system page cache above)")
    return "\n".join(lines)


def collect(pids: Iterable[int]) -> Dict[str, Any]:
    return {
        "host": platform.node() or "localhost",
        "system": collect_system(),
        "processes": [collect_process(pid) for pid in pids],
    }


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--pid", type=int, action="append", default=[],
                        help="process to inspect; repeat for several")
    parser.add_argument("--json", action="store_true",
                        help="machine-readable output")
    args = parser.parse_args(argv)
    report = collect(args.pid)
    if args.json:
        print(json.dumps(report, ensure_ascii=False, indent=2))
    else:
        print(render(report))
    missing = [item["pid"] for item in report["processes"]
               if item["rss"] is None]
    return 1 if missing else 0


if __name__ == "__main__":
    raise SystemExit(main())
