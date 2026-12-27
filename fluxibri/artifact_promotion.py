"""Pure decisions for promoting and rolling back Unsloth model artifacts.

This module contains no I/O, clocks or process calls. It validates the
content-free ``artifact.json`` written by ``scripts/unsloth_train.py``, selects
a serving artifact for a runtime, checks local file evidence, and returns the
allow/refuse decision for promotion or rollback. The scripts layer performs the
SSH/process work and never invents a decision outside these functions.
"""

from __future__ import annotations

from typing import Any, Dict, List, Mapping, Sequence

SCHEMA = 1
KIND = "fluxibri-unsloth-artifact"
CANONICAL_RUNTIMES = ("llama-cpp", "unsloth-mlx", "tarkh")
PROMOTION_RUNTIMES = ("unsloth-mlx", "llama-cpp")
RUNTIME_ALIASES = {
    "llama-cpp": "llama-cpp",
    "llama.cpp": "llama-cpp",
    "dust": "llama-cpp",
    "unsloth-mlx": "unsloth-mlx",
    "unsloth-core-mlx": "unsloth-mlx",
    "tarkh": "tarkh",
}
# Accept canonical and legacy spellings so existing targets keep working.
RUNTIMES = ("unsloth-mlx", "llama-cpp", "unsloth-core-mlx", "llama.cpp")
_SHA256_CHARS = set("0123456789abcdef")


def normalize_runtime(runtime: Any) -> str:
    """Return the canonical runtime ID (llama-cpp, unsloth-mlx, tarkh), or ''."""
    if not isinstance(runtime, str):
        return ""
    return RUNTIME_ALIASES.get(runtime.strip().lower(), "")


class ArtifactError(ValueError):
    """Malformed artifact manifest or unsupported selection input."""


def _safe_relative(name: Any) -> bool:
    if not isinstance(name, str) or not name or name.startswith("/") or "\\" in name:
        return False
    parts = name.split("/")
    return all(part not in ("", ".", "..") for part in parts)


def _valid_sha256(value: Any) -> bool:
    return (isinstance(value, str) and len(value) == 64
            and all(char in _SHA256_CHARS for char in value))


def artifact_entries(manifest: Mapping[str, Any]) -> List[Dict[str, Any]]:
    """Return validated adapter and GGUF file entries in manifest order."""
    errors = validate_manifest(manifest)
    if errors:
        raise ArtifactError("; ".join(errors))
    entries: List[Dict[str, Any]] = []
    artifacts = manifest["artifacts"]
    adapter = artifacts["adapter"]
    for item in adapter.get("files", []):
        entries.append({"group": "adapter", **dict(item)})
    gguf = artifacts.get("gguf")
    if isinstance(gguf, Mapping):
        for item in gguf.get("files", []):
            entries.append({"group": "gguf", **dict(item)})
    return entries


def validate_manifest(manifest: Any) -> List[str]:
    """Return a list of structural/content-free validation errors."""
    errors: List[str] = []
    if not isinstance(manifest, Mapping):
        return ["manifest must be a JSON object"]
    if manifest.get("schema") != SCHEMA:
        errors.append("unsupported manifest schema")
    if manifest.get("kind") != KIND:
        errors.append("manifest kind must be %s" % KIND)
    if not isinstance(manifest.get("backend"), str) or not manifest["backend"].strip():
        errors.append("manifest backend is missing")
    artifacts = manifest.get("artifacts")
    if not isinstance(artifacts, Mapping):
        errors.append("manifest artifacts must be an object")
        return errors
    adapter = artifacts.get("adapter")
    if not isinstance(adapter, Mapping) or not isinstance(adapter.get("files"), list):
        errors.append("manifest artifacts.adapter.files must be a list")
    names = set()
    groups = [("adapter", adapter if isinstance(adapter, Mapping) else None)]
    gguf = artifacts.get("gguf")
    if gguf is not None:
        if not isinstance(gguf, Mapping) or not isinstance(gguf.get("files"), list):
            errors.append("manifest artifacts.gguf must contain a files list")
        else:
            groups.append(("gguf", gguf))
    for group_name, group in groups:
        if group is None or not isinstance(group.get("files"), list):
            continue
        for index, item in enumerate(group["files"]):
            label = "%s.files[%d]" % (group_name, index)
            if not isinstance(item, Mapping):
                errors.append("%s must be an object" % label)
                continue
            name = item.get("name")
            if not _safe_relative(name):
                errors.append("%s has an unsafe name" % label)
            elif name in names:
                errors.append("%s repeats a file name" % label)
            else:
                names.add(name)
            size = item.get("bytes")
            if type(size) is not int or size < 0:
                errors.append("%s has invalid bytes" % label)
            if not _valid_sha256(item.get("sha256")):
                errors.append("%s has invalid sha256" % label)
    return errors


def _entry_dict(entry: Mapping[str, Any]) -> Dict[str, Any]:
    return {"name": entry["name"], "bytes": entry["bytes"],
            "sha256": entry["sha256"]}


def select_artifact(manifest: Mapping[str, Any], runtime: str,
                    requested: str = "") -> Dict[str, Any]:
    """Select the runtime artifact or fail closed with a stable code."""
    canonical = normalize_runtime(runtime)
    if canonical not in PROMOTION_RUNTIMES:
        return {"status": "refused", "code": "unsupported_runtime"}
    errors = validate_manifest(manifest)
    if errors:
        return {"status": "refused", "code": "invalid_manifest", "errors": errors}
    artifacts = manifest["artifacts"]
    if canonical == "unsloth-mlx":
        if normalize_runtime(manifest.get("backend")) != "unsloth-mlx":
            return {"status": "refused", "code": "runtime_mismatch"}
        entries = [entry for entry in artifact_entries(manifest)
                   if entry["group"] == "adapter"]
        names = {entry["name"] for entry in entries}
        if "adapters.safetensors" not in names or "adapter_config.json" not in names:
            return {"status": "refused", "code": "artifact_incomplete"}
        return {"status": "ok", "code": "selected", "runtime": canonical,
                "primary": "adapters.safetensors",
                "files": [_entry_dict(entry) for entry in entries]}
    gguf = artifacts.get("gguf")
    if not isinstance(gguf, Mapping):
        return {"status": "refused", "code": "no_gguf_artifact"}
    entries = [_entry_dict(entry) for entry in gguf.get("files", [])
               if isinstance(entry, Mapping)]
    if not entries:
        return {"status": "refused", "code": "no_gguf_artifact"}
    if requested:
        wanted = [entry for entry in entries
                  if entry["name"] == requested
                  or entry["name"].rsplit("/", 1)[-1] == requested]
        if len(wanted) != 1:
            return {"status": "refused", "code": "artifact_not_found" if not wanted
                    else "artifact_ambiguous"}
        chosen = wanted[0]
    else:
        if len(entries) != 1:
            return {"status": "refused", "code": "artifact_ambiguous"}
        chosen = entries[0]
    return {"status": "ok", "code": "selected", "runtime": canonical,
            "primary": chosen["name"], "files": [chosen]}


def verify_files(entries: Sequence[Mapping[str, Any]],
                 actual: Mapping[str, Mapping[str, Any]]) -> Dict[str, Any]:
    """Compare manifest entries with observed local bytes and hashes."""
    mismatches = []
    for entry in entries:
        name = entry["name"]
        observed = actual.get(name)
        if not isinstance(observed, Mapping):
            mismatches.append({"name": name, "reason": "missing"})
            continue
        if observed.get("bytes") != entry["bytes"]:
            mismatches.append({"name": name, "reason": "bytes"})
            continue
        if observed.get("sha256") != entry["sha256"]:
            mismatches.append({"name": name, "reason": "sha256"})
    return {"ok": not mismatches, "checked": len(entries), "mismatches": mismatches}


def decide_promotion(*, manifest_valid: bool, artifact_selected: bool,
                     target_supported: bool, artifact_verified: bool,
                     confirm: bool, remote_exists: bool,
                     backup_ok: bool) -> str:
    """Return ``promote`` or a stable refusal code; mirrored by Lean."""
    if not manifest_valid:
        return "refuse_invalid_manifest"
    if not artifact_selected:
        return "refuse_no_artifact"
    if not target_supported:
        return "refuse_unsupported_target"
    if not artifact_verified:
        return "refuse_hash_mismatch"
    if not confirm:
        return "refuse_unconfirmed"
    if remote_exists and not backup_ok:
        return "refuse_backup_failed"
    return "promote"


def decide_rollback(*, backup_available: bool, backup_verified: bool,
                    target_supported: bool, confirm: bool) -> str:
    """Return ``rollback`` or a stable refusal code; mirrored by Lean."""
    if not backup_available:
        return "refuse_no_backup"
    if not backup_verified:
        return "refuse_backup_mismatch"
    if not target_supported:
        return "refuse_unsupported_target"
    if not confirm:
        return "refuse_unconfirmed"
    return "rollback"
