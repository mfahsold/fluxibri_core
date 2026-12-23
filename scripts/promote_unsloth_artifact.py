#!/usr/bin/env python3
"""Promote or roll back a verified Unsloth GGUF artifact on a node profile.

The decision logic lives in ``fluxibri.artifact_promotion`` (Lean-verified).
This script is the thin I/O wrapper: it resolves the host/target profile,
checks local hashes, uploads to a temporary remote path, verifies the remote
hash, backs up an existing model, atomically replaces it, optionally restarts
the managed service and runs the content-free worker contract probe. Rollback
restores the sidecar-verified previous file. No prompts or model text enter
logs or records.

    python3 scripts/promote_unsloth_artifact.py --list-targets
    python3 scripts/promote_unsloth_artifact.py \
        --artifact models/unsloth-adapters/demo --target jetson:gemma4-e2b --verify-only
    python3 scripts/promote_unsloth_artifact.py \
        --artifact models/unsloth-adapters/demo --target jetson:gemma4-e2b \
        --confirm --restart --qualify-base http://127.0.0.1:8080 --qualify-model gemma4-e2b
    python3 scripts/promote_unsloth_artifact.py \
        --artifact models/unsloth-adapters/demo --target jetson:gemma4-e2b \
        --rollback --confirm --restart
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
import time
from typing import Any, Dict, List, Mapping, Optional, Sequence

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from fluxibri.artifact_promotion import (  # noqa: E402
    RUNTIMES,
    ArtifactError,
    decide_promotion,
    decide_rollback,
    select_artifact,
    validate_manifest,
    verify_files,
)

DEFAULT_RECORD_DIR = Path.home() / ".fluxibri" / "training" / "promotions"


class PromotionError(RuntimeError):
    """An operator-visible failure with a stable reason."""


@dataclass(frozen=True)
class Target:
    device: str
    name: str
    runtime: str
    path: str
    service: str
    scope: str
    sudo: bool
    host: str = ""


def load_profiles(root: Path = REPO) -> Dict[str, Dict[str, Any]]:
    profiles: Dict[str, Dict[str, Any]] = {}
    for path in sorted((Path(root) / "deploy" / "hosts").glob("*/install.json")):
        try:
            profile = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, ValueError):
            continue
        if isinstance(profile, dict) and isinstance(profile.get("device"), str):
            profiles[profile["device"]] = profile
    return profiles


def load_hosts(path: Optional[Path] = None) -> Dict[str, str]:
    target = Path(path or os.environ.get(
        "FLUXIBRI_HOSTS_FILE", Path.home() / ".fluxibri" / "hosts.json"))
    try:
        values = json.loads(target.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return {}
    if not isinstance(values, dict):
        return {}
    return {key: value for key, value in values.items()
            if isinstance(key, str) and isinstance(value, str) and value.strip()}


def target_specs(profiles: Mapping[str, Mapping[str, Any]]) -> List[Target]:
    targets: List[Target] = []
    for device, profile in sorted(profiles.items()):
        raw_targets = profile.get("artifact_targets")
        if not isinstance(raw_targets, Mapping):
            continue
        for name, item in sorted(raw_targets.items()):
            if not isinstance(name, str) or not isinstance(item, Mapping):
                continue
            runtime = item.get("runtime")
            path = item.get("path")
            if not isinstance(runtime, str) or runtime not in RUNTIMES:
                continue
            if not isinstance(path, str) or not path.strip():
                continue
            service = item.get("service")
            targets.append(Target(
                device=device, name=name, runtime=runtime, path=path.strip(),
                service=service if isinstance(service, str) else "",
                scope=str(item.get("scope") or profile.get("scope") or "system"),
                sudo=bool(item.get("sudo", profile.get("sudo", False))),
            ))
    return targets


def resolve_target(spec: str, profiles: Mapping[str, Mapping[str, Any]],
                   hosts: Optional[Mapping[str, str]] = None,
                   host_override: str = "") -> Target:
    targets = target_specs(profiles)
    if ":" in spec:
        device, name = spec.split(":", 1)
        matches = [item for item in targets
                   if item.device == device and item.name == name]
    else:
        matches = [item for item in targets if item.name == spec]
    if not matches:
        raise PromotionError("unknown artifact target: %s" % spec)
    if len(matches) != 1:
        raise PromotionError("ambiguous artifact target %s; use device:target" % spec)
    item = matches[0]
    host = (host_override.strip()
            or (hosts or {}).get(item.device, "").strip()
            or (load_hosts().get(item.device, "") if hosts is None else ""))
    return Target(**{**item.__dict__, "host": host})


def _artifact_dir(path: Path) -> Path:
    path = Path(path).expanduser()
    if path.is_dir():
        return path
    if path.name == "artifact.json":
        return path.parent
    raise PromotionError("artifact must be an artifact directory or artifact.json: %s" % path)


def _sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with Path(path).open("rb") as handle:
        while True:
            chunk = handle.read(1024 * 1024)
            if not chunk:
                break
            digest.update(chunk)
    return digest.hexdigest()


def verify_local_artifact(artifact_dir: Path, manifest: Mapping[str, Any],
                           runtime: str, requested: str = "") -> Dict[str, Any]:
    selection = select_artifact(manifest, runtime, requested)
    if selection.get("status") != "ok":
        return selection
    actual: Dict[str, Mapping[str, Any]] = {}
    for entry in selection["files"]:
        candidate = Path(artifact_dir) / entry["name"]
        if candidate.is_file():
            actual[entry["name"]] = {
                "bytes": candidate.stat().st_size,
                "sha256": _sha256_file(candidate),
            }
    checked = verify_files(selection["files"], actual)
    return {**selection, "verification": checked}


def _shell_path(path: str) -> str:
    if path.startswith("$HOME/"):
        return "$HOME/" + shlex.quote(path[6:])
    if path.startswith("~/"):
        return "$HOME/" + shlex.quote(path[2:])
    return shlex.quote(path)


def _remote_prefix(target: Target) -> str:
    return "sudo -n " if target.sudo and target.scope == "system" else ""


def _ssh(host: str, command: str, *, stdin_path: Optional[Path] = None,
         stdin_bytes: Optional[bytes] = None, timeout: float = 120.0):
    argv = ["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
            "-o", "StrictHostKeyChecking=yes", "--", host, command]
    if stdin_path is not None:
        with Path(stdin_path).open("rb") as handle:
            return subprocess.run(argv, stdin=handle, stdout=subprocess.PIPE,
                                  stderr=subprocess.PIPE, timeout=timeout, check=False)
    return subprocess.run(argv, input=stdin_bytes, stdin=None if stdin_bytes is not None else subprocess.DEVNULL,
                          stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                          timeout=timeout, check=False)


def _check(result, what: str):
    if result.returncode != 0:
        detail = (result.stderr or b"").decode("utf-8", "replace").strip()[:300]
        raise PromotionError("%s failed: %s" % (what, detail or "exit %d" % result.returncode))
    return result


def _remote_paths(target: Target) -> Dict[str, str]:
    base = _shell_path(target.path)
    return {
        "path": base,
        "backup": base + ".fluxibri-previous",
        "sidecar": base + ".fluxibri-previous.json",
        "incoming": base + ".fluxibri-incoming",
    }


def _remote_stat(target: Target, expression: str, runner) -> Optional[Dict[str, Any]]:
    prefix = _remote_prefix(target)
    query = "%sstat -c %%s %s && %ssha256sum %s" % (
        prefix, expression, prefix, expression)
    result = runner(target.host, query)
    if result.returncode != 0:
        return None
    lines = (result.stdout or b"").decode("utf-8", "replace").strip().splitlines()
    if len(lines) < 2:
        return None
    try:
        size = int(lines[0].strip())
    except ValueError:
        return None
    digest = lines[1].strip().split()[0] if lines[1].strip() else ""
    if len(digest) != 64:
        return None
    return {"bytes": size, "sha256": digest}


def _restart_service(target: Target, service: str, runner):
    if not service:
        return
    quoted = shlex.quote(service)
    if target.scope == "user":
        command = "systemctl --user restart %s" % quoted
    else:
        command = "%ssystemctl restart %s" % (_remote_prefix(target), quoted)
    _check(runner(target.host, command), "service restart")


def _qualify(base: str, model: str, runtime: str, timeout: float) -> Dict[str, Any]:
    script = REPO / "scripts" / "check_worker_contract.py"
    result = subprocess.run(
        [sys.executable, str(script), "--base", base, "--model", model,
         "--runtime", runtime, "--timeout", str(timeout)],
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout + 30,
        check=False,
    )
    try:
        report = json.loads(result.stdout)
    except ValueError as error:
        raise PromotionError("contract probe returned invalid JSON") from error
    if result.returncode != 0 or not report.get("ok"):
        raise PromotionError("contract qualification failed")
    return report


def _record(record_dir: Path, entry: Mapping[str, Any]):
    directory = Path(record_dir).expanduser()
    directory.mkdir(parents=True, exist_ok=True, mode=0o700)
    try:
        directory.chmod(0o700)
    except OSError:
        pass
    path = directory / "promotions.jsonl"
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_APPEND, 0o600)
    with os.fdopen(descriptor, "a", encoding="utf-8") as handle:
        handle.write(json.dumps(dict(entry), ensure_ascii=False, sort_keys=True) + "\n")
    os.chmod(path, 0o600)


def _remote_rollback(target: Target, runner, *, restart: bool, confirm: bool) -> Dict[str, Any]:
    paths = _remote_paths(target)
    prefix = _remote_prefix(target)
    available = runner(target.host, "%stest -f %s && %stest -f %s" % (
        prefix, paths["backup"], prefix, paths["sidecar"])).returncode == 0
    backup_stat = _remote_stat(target, paths["backup"], runner) if available else None
    verified = False
    if available and backup_stat is not None:
        sidecar = runner(target.host, "%scat %s" % (prefix, paths["sidecar"]))
        if sidecar.returncode == 0:
            try:
                recorded = json.loads((sidecar.stdout or b"{}").decode("utf-8"))
            except ValueError:
                recorded = {}
            verified = (recorded.get("bytes") == backup_stat["bytes"]
                        and recorded.get("sha256") == backup_stat["sha256"])
    decision = decide_rollback(
        backup_available=available, backup_verified=verified,
        target_supported=target.runtime == "llama.cpp", confirm=confirm)
    if decision != "rollback":
        return {"status": "refused", "code": decision}
    _check(runner(target.host, "%scp -p %s %s" % (
        prefix, paths["backup"], paths["incoming"])), "restore copy")
    _check(runner(target.host, "%smv -f %s %s" % (
        prefix, paths["incoming"], paths["path"])), "restore replace")
    _check(runner(target.host, "%schmod 0644 %s" % (
        prefix, paths["path"])), "restore chmod")
    if restart:
        _restart_service(target, target.service, runner)
    return {"status": "ok", "code": "rolled_back", "target": "%s:%s" % (
        target.device, target.name), "bytes": backup_stat["bytes"],
        "sha256": backup_stat["sha256"]}


def promote(*, artifact: Path, target: Target, artifact_file: str = "",
            confirm: bool = False, verify_only: bool = False,
            restart: bool = False, qualify_base: str = "",
            qualify_model: str = "", qualify_timeout: float = 120.0,
            record_dir: Path = DEFAULT_RECORD_DIR, runner=_ssh,
            qualify_fn=_qualify) -> Dict[str, Any]:
    artifact_dir = _artifact_dir(Path(artifact))
    manifest_path = artifact_dir / "artifact.json"
    try:
        manifest_bytes = manifest_path.read_bytes()
        manifest = json.loads(manifest_bytes.decode("utf-8"))
    except (OSError, ValueError) as error:
        raise PromotionError("could not read artifact.json") from error
    manifest_sha = hashlib.sha256(manifest_bytes).hexdigest()
    manifest_valid = not validate_manifest(manifest)
    local = verify_local_artifact(artifact_dir, manifest, target.runtime, artifact_file)
    artifact_selected = local.get("status") == "ok"
    artifact_verified = bool(artifact_selected and local.get("verification", {}).get("ok"))
    if verify_only:
        if not manifest_valid:
            code = "invalid_manifest"
        elif not artifact_selected:
            code = local.get("code", "no_artifact")
        elif not artifact_verified:
            code = "hash_mismatch"
        else:
            code = "local_verified"
        return {
            "status": "ok" if code == "local_verified" else "refused",
            "code": code,
            "target": "%s:%s" % (target.device, target.name),
            "runtime": target.runtime,
            "artifact_manifest_sha256": manifest_sha,
            "selection": local,
        }
    target_supported = (target.runtime == "llama.cpp" and bool(target.host)
                        and bool(target.path))
    if target.runtime == "llama.cpp" and not artifact_selected:
        # Keep the precise selection refusal in front of the generic decision code.
        selection_code = local.get("code", "no_artifact")
        if selection_code not in ("invalid_manifest",):
            return {"status": "refused", "code": selection_code,
                    "target": "%s:%s" % (target.device, target.name)}
    # Refuse locally before touching the remote node.
    decision = decide_promotion(
        manifest_valid=manifest_valid, artifact_selected=artifact_selected,
        target_supported=target_supported, artifact_verified=artifact_verified,
        confirm=confirm, remote_exists=False, backup_ok=True)
    if decision != "promote":
        return {"status": "refused", "code": decision,
                "target": "%s:%s" % (target.device, target.name)}
    selected = local["files"][0]
    local_path = artifact_dir / selected["name"]
    paths = _remote_paths(target)
    prefix = _remote_prefix(target)
    remote_exists = runner(target.host, "%stest -f %s" % (
        prefix, paths["path"])).returncode == 0
    backup_ok = True
    if remote_exists:
        try:
            _check(runner(target.host, "%scp -p %s %s" % (
                prefix, paths["path"], paths["backup"])), "backup copy")
            backup_stat = _remote_stat(target, paths["backup"], runner)
            if backup_stat is None:
                raise PromotionError("backup stat failed")
            sidecar = (json.dumps(backup_stat, sort_keys=True) + "\n").encode("utf-8")
            _check(runner(target.host, "%stee %s >/dev/null" % (
                prefix, paths["sidecar"]), stdin_bytes=sidecar), "backup metadata")
        except PromotionError:
            backup_ok = False
    decision = decide_promotion(
        manifest_valid=manifest_valid, artifact_selected=artifact_selected,
        target_supported=target_supported, artifact_verified=artifact_verified,
        confirm=confirm, remote_exists=remote_exists, backup_ok=backup_ok)
    if decision != "promote":
        return {"status": "refused", "code": decision,
                "target": "%s:%s" % (target.device, target.name)}
    upload_command = ("%stee %s >/dev/null" % (prefix, paths["incoming"])
                      if prefix else "cat > %s" % paths["incoming"])
    try:
        _check(runner(target.host, upload_command, stdin_path=local_path),
               "artifact upload")
        uploaded = _remote_stat(target, paths["incoming"], runner)
        if uploaded != {"bytes": selected["bytes"], "sha256": selected["sha256"]}:
            try:
                runner(target.host, "%srm -f %s" % (prefix, paths["incoming"]))
            except Exception:
                pass
            raise PromotionError("remote upload hash verification failed")
        _check(runner(target.host, "%smv -f %s %s" % (
            prefix, paths["incoming"], paths["path"])), "atomic replace")
        _check(runner(target.host, "%schmod 0644 %s" % (
            prefix, paths["path"])), "artifact chmod")
        if restart:
            _restart_service(target, target.service, runner)
        result = {
            "status": "ok", "code": "promoted",
            "target": "%s:%s" % (target.device, target.name),
            "runtime": target.runtime,
            "artifact_manifest_sha256": manifest_sha,
            "artifact_file": selected["name"],
            "artifact_sha256": selected["sha256"],
            "artifact_bytes": selected["bytes"],
            "backup": bool(remote_exists),
            "restarted": bool(restart and target.service),
        }
        if qualify_base:
            if not qualify_model:
                raise PromotionError("--qualify-model is required with --qualify-base")
            try:
                report = qualify_fn(qualify_base, qualify_model, target.runtime,
                                    qualify_timeout)
                result["qualification"] = {
                    "ok": bool(report.get("ok")),
                    "checks": report.get("checks", {}),
                }
            except PromotionError as error:
                if remote_exists:
                    rollback = _remote_rollback(
                        target, runner, restart=restart, confirm=True)
                    result.update({"status": "rolled_back", "code": "qualification_failed",
                                   "qualification_error": str(error),
                                   "rollback": rollback})
                else:
                    result.update({"status": "failed", "code": "qualification_failed",
                                   "qualification_error": str(error)})
                return result
        return result
    except PromotionError as error:
        return {"status": "failed", "code": "promotion_failed", "error": str(error),
                "target": "%s:%s" % (target.device, target.name)}


def main(argv: Optional[Sequence[str]] = None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--artifact", default="", help="artifact directory or artifact.json")
    parser.add_argument("--target", default="", help="device:target or unique target name")
    parser.add_argument("--artifact-file", default="", help="GGUF file name when the artifact has several")
    parser.add_argument("--host", default="", help="override SSH target for the device")
    parser.add_argument("--confirm", action="store_true")
    parser.add_argument("--verify-only", action="store_true")
    parser.add_argument("--rollback", action="store_true")
    parser.add_argument("--restart", action="store_true")
    parser.add_argument("--qualify-base", default="")
    parser.add_argument("--qualify-model", default="")
    parser.add_argument("--qualify-timeout", type=float, default=120.0)
    parser.add_argument("--record-dir", default=str(DEFAULT_RECORD_DIR))
    parser.add_argument("--list-targets", action="store_true")
    args = parser.parse_args(argv)
    profiles = load_profiles()
    hosts = load_hosts()
    if args.list_targets:
        rows = []
        for target in target_specs(profiles):
            rows.append({
                "target": "%s:%s" % (target.device, target.name),
                "runtime": target.runtime,
                "path": target.path,
                "service": target.service,
                "host_configured": bool(hosts.get(target.device)),
            })
        print(json.dumps(rows, ensure_ascii=False, indent=2))
        return 0
    if not args.artifact or not args.target:
        print("unsloth-promote: --artifact and --target are required (or use --list-targets)",
              file=sys.stderr)
        return 2
    try:
        target = resolve_target(args.target, profiles, hosts, args.host)
        if args.rollback:
            if not args.confirm:
                decision = decide_rollback(
                    backup_available=True, backup_verified=True,
                    target_supported=target.runtime == "llama.cpp", confirm=False)
                result = {"status": "refused", "code": decision,
                          "target": "%s:%s" % (target.device, target.name)}
            elif not target.host:
                result = {"status": "refused", "code": "unsupported_target",
                          "target": "%s:%s" % (target.device, target.name)}
            else:
                result = _remote_rollback(
                    target, _ssh, restart=args.restart, confirm=True)
            outcome = result
        else:
            outcome = promote(
                artifact=Path(args.artifact), target=target,
                artifact_file=args.artifact_file, confirm=args.confirm,
                verify_only=args.verify_only, restart=args.restart,
                qualify_base=args.qualify_base, qualify_model=args.qualify_model,
                qualify_timeout=args.qualify_timeout,
                record_dir=Path(args.record_dir),
            )
        outcome = {**outcome, "recorded_at": time.strftime(
            "%Y-%m-%dT%H:%M:%SZ", time.gmtime())}
        if not args.verify_only and outcome.get("status") in ("ok", "rolled_back", "failed"):
            try:
                _record(Path(args.record_dir), outcome)
            except OSError:
                outcome["record_error"] = True
        print(json.dumps(outcome, ensure_ascii=False, indent=2, sort_keys=True))
        return 0 if outcome.get("status") == "ok" else 2
    except (PromotionError, ArtifactError) as error:
        print("unsloth-promote: %s" % error, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
