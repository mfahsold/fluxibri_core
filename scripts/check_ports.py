#!/usr/bin/env python3
"""Fail when deploy inventory, ports or host proxy policies drift from the docs.

`docs/architecture.md` owns the port convention (port -> host -> role). Units,
launch scripts and declarative worker JSON profiles are what actually bind, so
every literal `--port` / `--backend-port` or worker profile port under `deploy/`
must appear in that table. The same check validates `deploy/hosts/*/install.json`
references and any declarative `on_demand_policy` (allowed proxy paths, fallback
script mapping, and resident unit exceptions).
"""

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.artifact_promotion import PROMOTION_RUNTIMES, normalize_runtime  # noqa: E402

TABLE = ROOT / "docs" / "architecture.md"
SCAN_DIRS = ("deploy",)
PORT_FLAG = re.compile(r"--(?:backend-)?port[= ]+(\d{2,5})\b")
TABLE_ROW = re.compile(r"^[ \t]*\|\s*`(\d{2,5})`\s*\|", re.MULTILINE)
UNIT_PAIR = re.compile(r"^([^:]+):([A-Za-z0-9@_.-]+\.(?:service|socket|timer|path))$")
FILE_PAIR = re.compile(r"^([^:]+):(/[^:]*)$")
ON_DEMAND_REF = re.compile(r"([^\s=\"'`]+(?:fluxibri-on-demand|on_demand\.py))")


def documented_ports(text):
    return {int(match) for match in TABLE_ROW.findall(text)}


def bound_ports(root):
    """Port -> files that bind it, from --port/--backend-port literals and worker JSON profiles."""
    found = {}
    for base in SCAN_DIRS:
        for path in (root / base).rglob("*"):
            if not path.is_file() or ".venv" in path.parts:
                continue
            try:
                text = path.read_text(encoding="utf-8")
            except (OSError, UnicodeDecodeError):
                continue
            rel = str(path.relative_to(root))
            for port in PORT_FLAG.findall(text):
                found.setdefault(int(port), set()).add(rel)
            if path.suffix == ".json" and path.parent.name == "workers":
                try:
                    profile = json.loads(text)
                except ValueError:
                    continue
                if isinstance(profile, dict):
                    for key in ("port", "backend_port"):
                        port = profile.get(key)
                        if type(port) is int and 1 <= port <= 65535:
                            found.setdefault(port, set()).add(rel)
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
                if normalize_runtime(target.get("runtime")) not in PROMOTION_RUNTIMES:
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
        if "role" in data and (not isinstance(data["role"], str) or not data["role"].strip()):
            problems.append("%s role must be a non-empty string" % rel)
        if "edgeever_priority" in data:
            prio = data["edgeever_priority"]
            if type(prio) is not int or prio < 0:
                problems.append("%s edgeever_priority must be a non-negative integer" % rel)
        if "worker_channels" in data:
            wc = data["worker_channels"]
            if not isinstance(wc, dict) or not all(
                    isinstance(k, str) and k.strip() and isinstance(v, str) and v.strip()
                    for k, v in wc.items()):
                problems.append("%s worker_channels must map non-empty strings to channel names" % rel)
        if "retired_units" in data:
            ru = data["retired_units"]
            if not isinstance(ru, list) or not all(
                    isinstance(u, str) and re.fullmatch(
                        r"[A-Za-z0-9@_.-]+\.(?:service|socket|timer|path)", u)
                    for u in ru):
                problems.append("%s retired_units must be a list of systemd unit names" % rel)
        if "on_demand_policy" in data:
            policy = data["on_demand_policy"]
            if not isinstance(policy, dict):
                problems.append("%s on_demand_policy must be an object" % rel)
            else:
                allowed = policy.get("allowed_paths")
                if allowed is not None and (
                        not isinstance(allowed, list) or not allowed
                        or not all(isinstance(p, str) and p.strip() for p in allowed)):
                    problems.append("%s on_demand_policy.allowed_paths must be a non-empty string list" % rel)
                fallback = policy.get("python_fallback_target")
                if fallback is not None and (not isinstance(fallback, str) or not fallback.strip()):
                    problems.append("%s on_demand_policy.python_fallback_target must be a non-empty string" % rel)
                resident = policy.get("resident_units")
                if resident is not None and (
                        not isinstance(resident, dict) or not all(
                            isinstance(u, str) and u.endswith(".service")
                            and isinstance(cmd, str) and cmd.strip()
                            for u, cmd in resident.items())):
                    problems.append("%s on_demand_policy.resident_units must map .service units to command tokens" % rel)
    return problems


def on_demand_problems(root):
    """Keep each host's service units on one proxy path and enforce declarative on_demand_policy."""
    problems = []
    hosts = root / "deploy" / "hosts"
    if not hosts.is_dir():
        return problems
    for host in sorted(path for path in hosts.iterdir() if path.is_dir()):
        references = {}
        for path in sorted(host.iterdir()):
            if not path.is_file() or not (
                    path.suffix == ".service" or path.name.endswith(".service.template")):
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
        workers_dir = host / "workers"
        if workers_dir.is_dir():
            for path in sorted(workers_dir.glob("*.json")):
                try:
                    wdata = json.loads(path.read_text(encoding="utf-8"))
                except (OSError, ValueError):
                    continue
                proxy_bin = wdata.get("proxy_bin") if isinstance(wdata, dict) else None
                if isinstance(proxy_bin, str) and proxy_bin.strip():
                    references.setdefault(proxy_bin.strip(), set()).add(str(path.relative_to(root)))

        profile = {}
        profile_path = host / "install.json"
        if profile_path.is_file():
            try:
                loaded = json.loads(profile_path.read_text(encoding="utf-8"))
                if isinstance(loaded, dict):
                    profile = loaded
            except (OSError, ValueError):
                profile = {}
        policy = profile.get("on_demand_policy")
        if not isinstance(policy, dict):
            policy = {}

        if not policy.get("allow_multiple_paths") and len(references) > 1:
            problems.append("%s uses multiple on-demand proxy paths: %s"
                            % (host.name, ", ".join(sorted(references))))

        allowed_paths = policy.get("allowed_paths")
        if isinstance(allowed_paths, list) and allowed_paths:
            allowed_set = set(allowed_paths)
            if len(references) != 1 or not (set(references) <= allowed_set):
                problems.append("%s units must all use %s (found %s)"
                                % (host.name, " or ".join(allowed_paths),
                                   ", ".join(sorted(references)) or "none"))

        fallback_target = policy.get("python_fallback_target")
        if isinstance(fallback_target, str) and fallback_target:
            mapped = [pair.split(":", 1)[1] for pair in profile.get("files", [])
                      if isinstance(pair, str) and pair.startswith("workers/on_demand.py:")]
            if mapped != [fallback_target]:
                problems.append("%s install.json must map workers/on_demand.py to %s"
                                % (host.name, fallback_target))

        resident_units = policy.get("resident_units")
        if isinstance(resident_units, dict):
            for unit_name, expected_cmd in sorted(resident_units.items()):
                unit_path = host / unit_name
                if not unit_path.is_file():
                    problems.append("%s %s is missing" % (host.name, unit_name))
                    continue
                source = unit_path.read_text(encoding="utf-8")
                if "on_demand" in source or "fluxibri-on-demand" in source:
                    problems.append("%s %s must stay resident, not on-demand"
                                    % (host.name, unit_name))
                for line in source.splitlines():
                    if line.startswith("ExecStart=") and expected_cmd not in line:
                        problems.append("%s %s must run %s directly"
                                        % (host.name, unit_name, expected_cmd))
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
    print("ports ok (%d documented, %d bound by units/profiles); host profiles and proxy policies ok"
          % (len(documented), len(bound)))
    return 0


if __name__ == "__main__":
    sys.exit(main())
