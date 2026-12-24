#!/usr/bin/env python3
"""Fail when deploy inventory, ports or Pi proxy paths drift from the docs.

`docs/architecture.md` owns the port convention (port -> host -> role). Units
and launch scripts are what actually bind, so every literal `--port` or
`--backend-port` under `deploy/` must appear in that table. The same check
validates `deploy/hosts/*/install.json` references and keeps every Pi model
or speech unit on one canonical on-demand proxy path; `pi-asr.service` stays
the resident exception because its Vosk startup misses the voice deadline.
"""

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
TABLE = ROOT / "docs" / "architecture.md"
SCAN_DIRS = ("deploy",)
PORT_FLAG = re.compile(r"--(?:backend-)?port[= ]+(\d{2,5})\b")
TABLE_ROW = re.compile(r"^\|\s*`(\d{2,5})`\s*\|", re.MULTILINE)
UNIT_PAIR = re.compile(r"^([^:]+):([A-Za-z0-9@_.-]+\.(?:service|socket|timer|path))$")
FILE_PAIR = re.compile(r"^([^:]+):(/[^:]*)$")
ON_DEMAND_REF = re.compile(r"([^\s=\"'`]+(?:fluxibri-on-demand|on_demand\.py))")
PI_PROXY_TARGET = "/opt/npu-vision/on_demand.py"
PI_PROXY_BIN = "/opt/npu-vision/fluxibri-on-demand"
PI_PROXY_ALLOWED = {PI_PROXY_TARGET, PI_PROXY_BIN}


def documented_ports(text):
    return {int(match) for match in TABLE_ROW.findall(text)}


def bound_ports(root):
    """Port -> files that bind it, from --port/--backend-port literals."""
    found = {}
    for base in SCAN_DIRS:
        for path in (root / base).rglob("*"):
            if not path.is_file() or ".venv" in path.parts:
                continue
            try:
                text = path.read_text(encoding="utf-8")
            except (OSError, UnicodeDecodeError):
                continue
            for port in PORT_FLAG.findall(text):
                found.setdefault(int(port), set()).add(str(path.relative_to(root)))
    return found


def check(documented, bound):
    return ["%s binds :%d but docs/architecture.md does not list it"
            % (", ".join(sorted(paths)), port)
            for port, paths in sorted(bound.items())
            if port not in documented]


def manifest_problems(root):
    """Validate every host profile's runtime files, units and probe."""
    problems = []
    devices = {}
    for path in sorted((root / "deploy" / "hosts").glob("*/install.json")):
        rel = str(path.relative_to(root))
        try:
            data = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError) as error:
            problems.append("%s is not readable JSON: %s" % (rel, error))
            continue
        if not isinstance(data, dict):
            problems.append("%s must contain a JSON object" % rel)
            continue
        device = data.get("device")
        if not isinstance(device, str) or not device:
            problems.append("%s has no device name" % rel)
        elif device in devices:
            problems.append("%s repeats device %r from %s" % (rel, device, devices[device]))
        else:
            devices[device] = rel
        if not isinstance(data.get("root"), str) or not data["root"].strip():
            problems.append("%s has no install root" % rel)
        if data.get("scope") not in ("system", "user"):
            problems.append("%s scope must be system or user" % rel)
        if not isinstance(data.get("probe"), str) or not data["probe"].strip():
            problems.append("%s has no readiness probe" % rel)
        units = data.get("units", [])
        files = data.get("files", [])
        if not isinstance(units, list):
            problems.append("%s units must be a list" % rel)
            units = []
        if not isinstance(files, list):
            problems.append("%s files must be a list" % rel)
            files = []
        destinations = set()
        for pair in units:
            match = UNIT_PAIR.fullmatch(pair) if isinstance(pair, str) else None
            if not match:
                problems.append("%s has invalid unit mapping %r" % (rel, pair))
                continue
            source, target = match.groups()
            if not (root / source).is_file():
                problems.append("%s names missing unit %s" % (rel, source))
            if target in destinations:
                problems.append("%s installs unit %s twice" % (rel, target))
            destinations.add(target)
        for pair in files:
            match = FILE_PAIR.fullmatch(pair) if isinstance(pair, str) else None
            if not match or ".." in Path(match.group(1)).parts or ".." in Path(match.group(2)).parts:
                problems.append("%s has invalid runtime file mapping %r" % (rel, pair))
                continue
            source, target = match.groups()
            if not (root / source).is_file():
                problems.append("%s names missing runtime file %s" % (rel, source))
            if target in destinations:
                problems.append("%s installs target %s twice" % (rel, target))
            destinations.add(target)
        targets = data.get("artifact_targets", {})
        if not isinstance(targets, dict):
            problems.append("%s artifact_targets must be an object" % rel)
        else:
            for name, target in targets.items():
                label = "%s artifact_targets.%s" % (rel, name)
                if not isinstance(name, str) or not re.fullmatch(r"[a-z0-9][a-z0-9._-]{0,62}", name):
                    problems.append("%s has an invalid target name" % label)
                if not isinstance(target, dict):
                    problems.append("%s must be an object" % label)
                    continue
                if target.get("runtime") not in ("llama.cpp", "unsloth-core-mlx"):
                    problems.append("%s has an unsupported runtime" % label)
                path = target.get("path")
                if (not isinstance(path, str) or not path.strip() or "\n" in path
                        or not (path.startswith("/") or path.startswith("$HOME/")
                                or path.startswith("~/"))):
                    problems.append("%s has an invalid path" % label)
                service = target.get("service", "")
                if not isinstance(service, str) or (service and not re.fullmatch(
                        r"[A-Za-z0-9@_.-]+\.service", service)):
                    problems.append("%s has an invalid service" % label)
                if "scope" in target and target.get("scope") not in ("system", "user"):
                    problems.append("%s scope must be system or user" % label)
    return problems


def on_demand_problems(root):
    """Keep a host's units on one proxy path and Pi Vosk ASR resident."""
    problems = []
    hosts = root / "deploy" / "hosts"
    if not hosts.is_dir():
        return problems
    for host in sorted(path for path in hosts.iterdir() if path.is_dir()):
        references = {}
        for path in sorted(host.iterdir()):
            if not path.is_file() or not (
                    path.suffix == ".service" or path.name.endswith(".service.template")
                    or path.suffix == ".sh"):
                continue
            try:
                lines = path.read_text(encoding="utf-8").splitlines()
            except (OSError, UnicodeDecodeError):
                continue
            for line in lines:
                stripped = line.strip()
                if not stripped or stripped.startswith("#"):
                    continue
                for match in ON_DEMAND_REF.finditer(line):
                    value = match.group(1).rstrip("\\'\");,")
                    references.setdefault(value, set()).add(str(path.relative_to(root)))
        # start-image.sh keeps both the native binary fast path and Python fallback.
        if host.name == "workstation":
            pass
        elif len(references) > 1:
            problems.append("%s uses multiple on-demand proxy paths: %s"
                            % (host.name, ", ".join(sorted(references))))
        if host.name == "pi5":
            if len(references) != 1 or not (set(references) <= PI_PROXY_ALLOWED):
                problems.append("Pi 5 units must all use %s or %s (found %s)"
                                % (PI_PROXY_BIN, PI_PROXY_TARGET,
                                   ", ".join(sorted(references)) or "none"))
            profile_path = host / "install.json"
            try:
                profile = json.loads(profile_path.read_text(encoding="utf-8"))
            except (OSError, ValueError):
                profile = {}
            mapped = [pair.split(":", 1)[1] for pair in profile.get("files", [])
                      if isinstance(pair, str) and pair.startswith("workers/on_demand.py:")]
            if mapped != [PI_PROXY_TARGET]:
                problems.append("Pi 5 install.json must map workers/on_demand.py to %s"
                                % PI_PROXY_TARGET)
            asr = host / "pi-asr.service"
            if not asr.is_file():
                problems.append("Pi 5 pi-asr.service is missing")
            else:
                source = asr.read_text(encoding="utf-8")
                if "on_demand" in source or "fluxibri-on-demand" in source:
                    problems.append("Pi 5 pi-asr.service must stay resident, not on-demand")
                for line in source.splitlines():
                    if line.startswith("ExecStart=") and "pi-asr.py" not in line:
                        problems.append("Pi 5 pi-asr.service must run pi-asr.py directly")
                        break
    return problems


def main():
    documented = documented_ports(TABLE.read_text(encoding="utf-8"))
    bound = bound_ports(ROOT)
    problems = (check(documented, bound) + manifest_problems(ROOT)
                + on_demand_problems(ROOT))
    if problems:
        print("deploy inventory drift:")
        for line in problems:
            print("  " + line)
        return 1
    print("ports ok (%d documented, %d bound by units); host profiles and Pi proxy path ok"
          % (len(documented), len(bound)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
