"""Isolated CPU turn-detection worker: ATD-Nano & Smart Turn v3 sidecar.

Mirrors ``voice/asr_worker_process.py``: runs in its own utility-QoS process
with ``HF_HUB_OFFLINE=1`` so neural turn detection cannot stall the audio loop,
touch Powergate, or ever auto-download model weights.

Pure domain logic (SHA-256 verification, ATD-Nano 8-class state machine, Smart
Turn v3 audio slicing and probability decoding, and bounded IPC framing) is kept
free of ONNX Runtime I/O so every decision rule and failure path can be tested
deterministically without installing ``onnxruntime`` or staging weights.

Wire protocol on stdin/stdout (one request at a time; caller holds lock):

    in   u32 LE header_len (<= 64 KiB) + UTF-8 JSON header
         u32 LE audio_len  (<= 512 KiB) + raw 16 kHz mono Int16 LE PCM
    out  one UTF-8 JSON line per request; first startup line is
         ``{"ok": true, ...}`` on readiness or ``{"ok": false, ...}`` on failure

Supported ops: ``health``, ``reset``, ``step`` (``atd_nano``), ``check_eot``
(``smart_turn_v3``).
"""

from __future__ import annotations

import argparse
from collections import deque
from dataclasses import dataclass
import hashlib
import json
import math
import os
from pathlib import Path
import re
import signal
import struct
import subprocess
import sys
import threading
import time
from typing import Any, Callable, Dict, Mapping, Optional, Sequence

SUPPORTED_BACKENDS = ("smart_turn_v3", "atd_nano")
SAMPLE_RATE = 16_000
ATD_CHUNK_SAMPLES = 5_120           # 320 ms at 16 kHz mono
ATD_CHUNK_BYTES = ATD_CHUNK_SAMPLES * 2
SMART_TURN_MAX_SECONDS = 8.0
SMART_TURN_MAX_SAMPLES = int(SMART_TURN_MAX_SECONDS * SAMPLE_RATE)
SMART_TURN_MAX_BYTES = SMART_TURN_MAX_SAMPLES * 2

MAX_IPC_HEADER_BYTES = 64 * 1024
MAX_IPC_AUDIO_BYTES = 512 * 1024
DEFAULT_STEP_TIMEOUT_S = 0.18       # strict < 200 ms per-step deadline
DEFAULT_LOAD_TIMEOUT_S = 15.0
DEFAULT_COOLDOWN_S = 60.0
MIN_ONNX_FILE_BYTES = 8

ATD_CLASSES = (
    "silent",
    "speaking",
    "someone_else",
    "taken",
    "backchannel",
    "early_end",
    "continue",
    "end",
)
_ATD_INDEX = {name: idx for idx, name in enumerate(ATD_CLASSES)}

_PREFERRED_ONNX_NAMES = {
    "atd_nano": ("atd_nano.onnx", "model.onnx"),
    "smart_turn_v3": (
        "smart-turn-v3.2-cpu.onnx",
        "smart-turn-v3.1-cpu.onnx",
        "smart-turn-v3-cpu.onnx",
        "smart_turn_v3.onnx",
        "smart-turn-v3.onnx",
        "model_int8.onnx",
        "model.onnx",
    ),
}
_SHA256_RE = re.compile(r"^[0-9a-fA-F]{64}$")
_SHA256SUM_LINE_RE = re.compile(r"^([0-9a-fA-F]{64})\s+[* ]?(.+?)\s*$")


class ModelVerificationError(ValueError):
    """Fail-closed error when staged turn-detector weights are missing or corrupt."""

    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code


class TurnRuntimeUnavailable(RuntimeError):
    """Raised when the optional CPU ONNX runtime cannot execute."""

    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code


class TurnProtocolError(ValueError):
    """Malformed or oversized IPC frame."""

    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code


# ---------------------------------------------------------------------------
# Offline weight verification (pure filesystem checks, zero network access)
# ---------------------------------------------------------------------------


def default_turn_model_dir(backend: str) -> Path:
    if backend not in SUPPORTED_BACKENDS:
        raise ModelVerificationError("unknown_backend", "unsupported turn detector backend: %r" % (backend,))
    return Path.home() / ".fluxibri" / "models" / "turn" / backend


def resolve_turn_model_dir(model_dir: str | Path | None, backend: str) -> Path:
    text = str(model_dir or "").strip()
    if text:
        return Path(text).expanduser()
    return default_turn_model_dir(backend)


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        while True:
            block = handle.read(65536)
            if not block:
                break
            digest.update(block)
    return digest.hexdigest()


def _safe_relative_member(root: Path, rel_name: str) -> Path:
    cleaned = rel_name.strip().removeprefix("./")
    if not cleaned or cleaned.startswith("/") or "\\" in cleaned or "\0" in cleaned:
        raise ModelVerificationError("manifest_invalid", "invalid manifest path: %r" % (rel_name,))
    rel = Path(cleaned)
    if rel.is_absolute() or ".." in rel.parts:
        raise ModelVerificationError("manifest_invalid", "manifest path escapes model directory: %r" % (rel_name,))
    resolved_root = root.resolve()
    candidate = (root / rel).resolve()
    try:
        candidate.relative_to(resolved_root)
    except ValueError as error:
        raise ModelVerificationError(
            "manifest_invalid", "manifest path resolves outside model directory: %r" % (rel_name,)
        ) from error
    return candidate


def _parse_sha256_manifest(root: Path) -> tuple[Optional[str], Dict[str, str]]:
    json_path = root / "sha256.json"
    sums_path = root / "SHA256SUMS"
    if json_path.is_file():
        try:
            raw = json.loads(json_path.read_text(encoding="utf-8"))
        except (OSError, ValueError) as error:
            raise ModelVerificationError("manifest_invalid", "sha256.json is unreadable: %s" % error) from error
        if not isinstance(raw, dict):
            raise ModelVerificationError("manifest_invalid", "sha256.json must be a JSON object")
        mapping = raw.get("files") if isinstance(raw.get("files"), dict) and len(raw) <= 3 else raw
        if not isinstance(mapping, dict) or not mapping:
            raise ModelVerificationError("manifest_invalid", "sha256.json contains no file digests")
        digests: Dict[str, str] = {}
        for name, expected in mapping.items():
            if not isinstance(name, str) or not isinstance(expected, str) or not _SHA256_RE.fullmatch(expected.strip()):
                raise ModelVerificationError(
                    "manifest_invalid", "sha256.json has invalid digest entry for %r" % (name,)
                )
            _safe_relative_member(root, name)
            digests[name.strip().removeprefix("./")] = expected.strip().lower()
        return "sha256.json", digests
    if sums_path.is_file():
        try:
            lines = sums_path.read_text(encoding="utf-8").splitlines()
        except OSError as error:
            raise ModelVerificationError("manifest_invalid", "SHA256SUMS is unreadable: %s" % error) from error
        digests = {}
        for line_no, raw_line in enumerate(lines, 1):
            stripped = raw_line.strip()
            if not stripped or stripped.startswith("#"):
                continue
            match = _SHA256SUM_LINE_RE.fullmatch(stripped)
            if not match:
                raise ModelVerificationError(
                    "manifest_invalid", "SHA256SUMS line %d is malformed" % line_no
                )
            digest_hex, rel_name = match.group(1).lower(), match.group(2).strip()
            _safe_relative_member(root, rel_name)
            digests[rel_name.removeprefix("./")] = digest_hex
        if not digests:
            raise ModelVerificationError("manifest_invalid", "SHA256SUMS contains no file digests")
        return "SHA256SUMS", digests
    return None, {}


def _select_onnx_file(root: Path, backend: str) -> Path:
    for candidate_name in _PREFERRED_ONNX_NAMES.get(backend, ()):
        candidate = root / candidate_name
        if candidate.is_file():
            return candidate
    onnx_files = sorted(path for path in root.iterdir() if path.is_file() and path.suffix == ".onnx")
    if len(onnx_files) == 1:
        return onnx_files[0]
    if len(onnx_files) > 1:
        raise ModelVerificationError(
            "onnx_ambiguous",
            "multiple ONNX files found in %s for %s; rename to %s"
            % (root, backend, _PREFERRED_ONNX_NAMES[backend][0]),
        )
    raise ModelVerificationError(
        "onnx_missing",
        "no ONNX model file found in %s for %s" % (root, backend),
    )


def verify_turn_model_dir(
    model_dir: str | Path,
    backend: str,
    *,
    expected_sha256: Optional[str] = None,
) -> Dict[str, Any]:
    """Validate staged offline turn-detector weights fail-closed.

    Checks:
    - ``backend`` is a supported neural turn detector (``smart_turn_v3`` or ``atd_nano``).
    - ``model_dir`` exists and is a directory.
    - The expected ONNX model exists, is non-empty, and is not truncated.
    - If ``sha256.json`` or ``SHA256SUMS`` is present, every listed file exists
      inside ``model_dir``, matches its SHA-256 digest, and covers the ONNX file.
    - If ``bundle_config.json`` is present, it parses as a valid JSON object.
    """
    if backend not in SUPPORTED_BACKENDS:
        raise ModelVerificationError("unknown_backend", "unsupported turn detector backend: %r" % (backend,))
    root = resolve_turn_model_dir(model_dir, backend)
    if not root.exists() or not root.is_dir():
        raise ModelVerificationError("model_dir_missing", "turn model directory does not exist: %s" % root)

    onnx_path = _select_onnx_file(root, backend)
    try:
        onnx_size = onnx_path.stat().st_size
    except OSError as error:
        raise ModelVerificationError("onnx_unreadable", "cannot stat ONNX file: %s" % error) from error
    if onnx_size == 0:
        raise ModelVerificationError("onnx_empty", "ONNX model file is empty: %s" % onnx_path.name)
    if onnx_size < MIN_ONNX_FILE_BYTES:
        raise ModelVerificationError(
            "onnx_truncated",
            "ONNX model file is truncated (%d bytes): %s" % (onnx_size, onnx_path.name),
        )

    onnx_digest = sha256_file(onnx_path)
    if expected_sha256 is not None:
        cleaned = str(expected_sha256).strip().lower()
        if not _SHA256_RE.fullmatch(cleaned):
            raise ModelVerificationError("manifest_invalid", "expected_sha256 must be 64 hex characters")
        if onnx_digest != cleaned:
            raise ModelVerificationError(
                "sha256_mismatch",
                "SHA-256 mismatch for %s (expected %s, got %s)" % (onnx_path.name, cleaned, onnx_digest),
            )

    manifest_name, manifest_digests = _parse_sha256_manifest(root)
    verified_files: Dict[str, str] = {onnx_path.name: onnx_digest}
    if manifest_name is not None:
        onnx_rel = onnx_path.relative_to(root).as_posix()
        if onnx_rel not in manifest_digests:
            raise ModelVerificationError(
                "manifest_missing_onnx",
                "%s does not include ONNX model %s" % (manifest_name, onnx_rel),
            )
        for rel_name, expected in manifest_digests.items():
            member_path = _safe_relative_member(root, rel_name)
            if not member_path.is_file():
                raise ModelVerificationError(
                    "manifest_file_missing",
                    "file listed in %s is missing: %s" % (manifest_name, rel_name),
                )
            actual = onnx_digest if member_path.resolve() == onnx_path.resolve() else sha256_file(member_path)
            if actual != expected:
                raise ModelVerificationError(
                    "sha256_mismatch",
                    "SHA-256 mismatch for %s in %s (expected %s, got %s)"
                    % (rel_name, manifest_name, expected, actual),
                )
            verified_files[rel_name] = actual

    bundle_path = root / "bundle_config.json"
    bundle_config: Optional[Dict[str, Any]] = None
    if bundle_path.exists():
        if not bundle_path.is_file():
            raise ModelVerificationError("bundle_config_invalid", "bundle_config.json is not a regular file")
        try:
            parsed = json.loads(bundle_path.read_text(encoding="utf-8"))
        except (OSError, ValueError) as error:
            raise ModelVerificationError(
                "bundle_config_invalid", "bundle_config.json is invalid JSON: %s" % error
            ) from error
        if not isinstance(parsed, dict):
            raise ModelVerificationError("bundle_config_invalid", "bundle_config.json must be a JSON object")
        bundle_config = parsed

    return {
        "ok": True,
        "backend": backend,
        "model_dir": str(root),
        "onnx_path": str(onnx_path),
        "onnx_name": onnx_path.name,
        "onnx_sha256": onnx_digest,
        "onnx_bytes": onnx_size,
        "manifest": manifest_name,
        "verified_files": verified_files,
        "bundle_config_path": str(bundle_path) if bundle_config is not None else None,
        "bundle_config": bundle_config,
    }


# ---------------------------------------------------------------------------
# Pure ATD-Nano 8-class state machine (I/O-free, deterministic)
# ---------------------------------------------------------------------------


def validate_atd_chunk(chunk: Any) -> int:
    """Enforce exact 5,120-sample (320 ms @ 16 kHz mono Int16) ATD-Nano framing."""
    if isinstance(chunk, (bytes, bytearray, memoryview)):
        byte_len = len(chunk)
        if byte_len != ATD_CHUNK_BYTES:
            raise ValueError(
                "ATD-Nano requires exact %d bytes (%d int16 samples), got %d bytes"
                % (ATD_CHUNK_BYTES, ATD_CHUNK_SAMPLES, byte_len)
            )
        return ATD_CHUNK_SAMPLES
    try:
        sample_count = len(chunk)
    except TypeError as error:
        raise ValueError("ATD-Nano chunk must be bytes or a 1-D sample sequence") from error
    if sample_count != ATD_CHUNK_SAMPLES:
        raise ValueError(
            "ATD-Nano requires exact %d samples (320 ms @ 16 kHz), got %d"
            % (ATD_CHUNK_SAMPLES, sample_count)
        )
    return sample_count


@dataclass(frozen=True)
class ATDNanoConfig:
    """Decoder parameters matching ATD-Nano ``bundle_config.json`` rules."""

    taken_threshold: float = 0.50
    taken_spike_threshold: float = 0.40
    taken_spike_delta: float = 0.25
    taken_ema_alpha: float = 0.60
    backchannel_threshold: float = 0.40
    backchannel_suppress_chunks: int = 2
    barge_in_cooldown_chunks: int = 3       # 3 * 0.32 s = 0.96 s
    speaking_threshold: float = 0.40
    eot_min_quiet_chunks: int = 3           # >= 0.96 s quiet before EOT commit
    eot_force_quiet_chunks: int = 7         # 7 * 0.32 s = 2.24 s forced commit (sm_code=8)
    eot_accum_threshold: float = 1.20

    @classmethod
    def from_bundle_config(cls, data: Optional[Mapping[str, Any]]) -> "ATDNanoConfig":
        if not data:
            return cls()
        decode = data.get("decode") if isinstance(data.get("decode"), Mapping) else data

        def _float(key: str, default: float) -> float:
            raw = decode.get(key, data.get(key, default))
            if isinstance(raw, bool) or not isinstance(raw, (int, float)) or not math.isfinite(raw):
                return default
            return float(raw)

        def _int(key: str, default: int, lo: int = 1) -> int:
            raw = decode.get(key, data.get(key, default))
            if isinstance(raw, bool) or not isinstance(raw, int) or raw < lo:
                return default
            return raw

        return cls(
            taken_threshold=_float("taken_threshold", cls.taken_threshold),
            taken_spike_threshold=_float("taken_spike_threshold", cls.taken_spike_threshold),
            taken_spike_delta=_float("taken_spike_delta", cls.taken_spike_delta),
            taken_ema_alpha=_float("taken_ema_alpha", cls.taken_ema_alpha),
            backchannel_threshold=_float("backchannel_threshold", cls.backchannel_threshold),
            backchannel_suppress_chunks=_int("backchannel_suppress_chunks", cls.backchannel_suppress_chunks),
            barge_in_cooldown_chunks=_int("barge_in_cooldown_chunks", cls.barge_in_cooldown_chunks),
            speaking_threshold=_float("speaking_threshold", cls.speaking_threshold),
            eot_min_quiet_chunks=_int("eot_min_quiet_chunks", cls.eot_min_quiet_chunks),
            eot_force_quiet_chunks=_int("eot_force_quiet_chunks", cls.eot_force_quiet_chunks),
            eot_accum_threshold=_float("eot_accum_threshold", cls.eot_accum_threshold),
        )


def _normalize_atd_probs(probs: Mapping[str, float] | Sequence[float]) -> tuple[float, ...]:
    if isinstance(probs, Mapping):
        values = [float(probs.get(name, 0.0)) for name in ATD_CLASSES]
    else:
        if len(probs) != len(ATD_CLASSES):
            raise ValueError("expected %d ATD-Nano class probabilities, got %d" % (len(ATD_CLASSES), len(probs)))
        values = [float(x) for x in probs]
    if any(not math.isfinite(x) for x in values):
        raise ValueError("ATD-Nano probabilities must be finite numbers")
    if any(x < -1e-6 or x > 1.0 + 1e-6 for x in values):
        # Accept unnormalized logits safely by applying stable softmax.
        peak = max(values)
        exps = [math.exp(x - peak) for x in values]
        total = sum(exps) or 1.0
        return tuple(x / total for x in exps)
    clamped = [max(0.0, min(1.0, x)) for x in values]
    total = sum(clamped)
    if total > 0.0 and abs(total - 1.0) > 0.05:
        clamped = [x / total for x in clamped]
    return tuple(clamped)


class ATDNanoStateMachine:
    """Pure 8-class ATD-Nano probability decoder with barge-in and EOT state."""

    def __init__(self, config: Optional[ATDNanoConfig] = None):
        self.config = config or ATDNanoConfig()
        self._dampened_taken: float = 0.0
        self._prev_raw_taken: float = 0.0
        self._recent_backchannels: deque[bool] = deque(maxlen=max(1, self.config.backchannel_suppress_chunks))
        self._cooldown_remaining: int = 0
        self._user_spoke: bool = False
        self._quiet_chunks: int = 0
        self._end_accum: float = 0.0
        self._step_index: int = 0

    def reset(self) -> None:
        self._dampened_taken = 0.0
        self._prev_raw_taken = 0.0
        self._recent_backchannels.clear()
        self._cooldown_remaining = 0
        self._user_spoke = False
        self._quiet_chunks = 0
        self._end_accum = 0.0
        self._step_index = 0

    def decode_probs(
        self,
        probs: Mapping[str, float] | Sequence[float],
        *,
        assistant_playing: bool,
    ) -> Dict[str, Any]:
        vec = _normalize_atd_probs(probs)
        self._step_index += 1
        top_idx = max(range(len(vec)), key=lambda i: vec[i])
        top_class = ATD_CLASSES[top_idx]

        p_speaking = vec[_ATD_INDEX["speaking"]]
        p_taken = vec[_ATD_INDEX["taken"]]
        p_backchannel = vec[_ATD_INDEX["backchannel"]]
        p_end = vec[_ATD_INDEX["end"]]

        cfg = self.config
        alpha = max(0.0, min(1.0, cfg.taken_ema_alpha))
        dampened_taken = alpha * p_taken + (1.0 - alpha) * self._dampened_taken
        sharp_spike = (
            p_taken >= cfg.taken_spike_threshold
            and (p_taken - self._prev_raw_taken) >= cfg.taken_spike_delta
        )

        # Backchannel suppression uses the prior N chunks before the current chunk.
        suppressed_by_backchannel = (
            len(self._recent_backchannels) >= cfg.backchannel_suppress_chunks
            and all(self._recent_backchannels)
        )

        stop_playback = False
        if self._cooldown_remaining > 0:
            self._cooldown_remaining -= 1
        elif assistant_playing and not suppressed_by_backchannel:
            if dampened_taken >= cfg.taken_threshold or sharp_spike:
                stop_playback = True
                self._cooldown_remaining = cfg.barge_in_cooldown_chunks

        is_backchannel = top_class == "backchannel" or p_backchannel >= cfg.backchannel_threshold
        self._recent_backchannels.append(is_backchannel)
        self._dampened_taken = dampened_taken
        self._prev_raw_taken = p_taken

        commit_turn = False
        sm_code = 0
        quiet_snapshot = self._quiet_chunks
        end_accum_snapshot = self._end_accum

        if assistant_playing:
            self._user_spoke = False
            self._quiet_chunks = 0
            self._end_accum = 0.0
            quiet_snapshot = 0
            end_accum_snapshot = 0.0
            sm_code = 3 if stop_playback else 1
        else:
            is_speaking = (
                top_class in ("speaking", "continue", "taken")
                or p_speaking >= cfg.speaking_threshold
                or p_taken >= cfg.speaking_threshold
            )
            if is_speaking:
                self._user_spoke = True
                self._quiet_chunks = 0
                self._end_accum = 0.0
                quiet_snapshot = 0
                end_accum_snapshot = 0.0
                sm_code = 2
            elif self._user_spoke:
                self._quiet_chunks += 1
                self._end_accum += p_end
                quiet_snapshot = self._quiet_chunks
                end_accum_snapshot = self._end_accum
                if self._quiet_chunks >= cfg.eot_force_quiet_chunks:
                    commit_turn = True
                    sm_code = 8
                elif (
                    self._quiet_chunks >= cfg.eot_min_quiet_chunks
                    and self._end_accum >= cfg.eot_accum_threshold
                ):
                    commit_turn = True
                    sm_code = 7
                else:
                    sm_code = 5
                if commit_turn:
                    self._user_spoke = False
                    self._quiet_chunks = 0
                    self._end_accum = 0.0

        return {
            "stop_playback": stop_playback,
            "commit_turn": commit_turn,
            "sm_code": sm_code,
            "top_class": top_class,
            "probs": {name: round(val, 6) for name, val in zip(ATD_CLASSES, vec)},
            "dampened_taken": round(dampened_taken, 6),
            "sharp_spike": sharp_spike,
            "quiet_chunks": quiet_snapshot,
            "end_accum": round(end_accum_snapshot, 6),
            "cooldown_remaining": self._cooldown_remaining,
            "suppressed_backchannel": suppressed_by_backchannel,
            "step_index": self._step_index,
        }

    def step(
        self,
        chunk: Any,
        *,
        assistant_playing: bool,
        probs: Optional[Mapping[str, float] | Sequence[float]] = None,
        predictor: Optional[Callable[[Any, bool], Mapping[str, float] | Sequence[float]]] = None,
    ) -> Dict[str, Any]:
        validate_atd_chunk(chunk)
        if probs is None:
            if predictor is None:
                raise ValueError("ATDNanoStateMachine.step requires probs or a predictor")
            probs = predictor(chunk, bool(assistant_playing))
        return self.decode_probs(probs, assistant_playing=bool(assistant_playing))


# ---------------------------------------------------------------------------
# Pure Smart Turn v3 audio slicing & decoding
# ---------------------------------------------------------------------------


def prepare_smart_turn_audio(
    pcm_int16: bytes,
    *,
    max_seconds: float = SMART_TURN_MAX_SECONDS,
) -> tuple[bytes, float]:
    """Slice trailing up to 8 s of 16 kHz mono Int16 LE audio."""
    if not isinstance(pcm_int16, (bytes, bytearray, memoryview)):
        raise ValueError("Smart Turn v3 expects 16 kHz Int16 PCM bytes")
    raw = bytes(pcm_int16)
    if len(raw) % 2 != 0:
        raise ValueError("Smart Turn v3 PCM byte length must be even, got %d" % len(raw))
    max_bytes = max(2, int(round(max_seconds * SAMPLE_RATE)) * 2)
    trimmed = raw[-max_bytes:] if len(raw) > max_bytes else raw
    seconds = len(trimmed) / 2.0 / float(SAMPLE_RATE)
    return trimmed, round(seconds, 4)


def decode_smart_turn_probability(probability: float, *, threshold: float = 0.50) -> Dict[str, Any]:
    value = float(probability)
    if not math.isfinite(value):
        raise ValueError("Smart Turn v3 probability must be finite")
    if value < 0.0 or value > 1.0:
        # Handle raw logit cleanly via logistic sigmoid.
        value = 1.0 / (1.0 + math.exp(-max(-40.0, min(40.0, value))))
    return {
        "commit_turn": value >= float(threshold),
        "probability": round(value, 6),
        "threshold": float(threshold),
    }


# ---------------------------------------------------------------------------
# Optional CPU ONNX Runtime execution adapters (lazy import, offline only)
# ---------------------------------------------------------------------------


def _load_onnx_cpu_session(onnx_path: str):
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    try:
        import onnxruntime as ort
    except ImportError as error:
        raise TurnRuntimeUnavailable(
            "onnxruntime_missing",
            "onnxruntime is not installed; run scripts/setup_voice.py --with-turn-detector",
        ) from error
    try:
        opts = ort.SessionOptions()
        opts.intra_op_num_threads = 2
        opts.inter_op_num_threads = 1
        opts.graph_optimization_level = ort.GraphOptimizationLevel.ORT_ENABLE_ALL
        return ort.InferenceSession(onnx_path, sess_options=opts, providers=["CPUExecutionProvider"])
    except Exception as error:
        raise TurnRuntimeUnavailable(
            "onnx_load_failed",
            "failed to initialize CPU ONNX session for %s: %s" % (onnx_path, error),
        ) from error


def _whisper_log_mel_80(audio_f32, *, n_fft: int = 400, hop: int = 160, n_mels: int = 80, frames: int = 800):
    """Pure numpy Whisper-style 80-bin log-mel features over trailing 8 s."""
    import numpy as np

    target_samples = frames * hop
    if len(audio_f32) < target_samples:
        padded = np.zeros(target_samples, dtype=np.float32)
        padded[-len(audio_f32):] = audio_f32
    else:
        padded = audio_f32[-target_samples:]

    window = np.hanning(n_fft + 1)[:-1].astype(np.float32)
    pad = n_fft // 2
    reflected = np.pad(padded, (pad, pad), mode="reflect")
    strides = (reflected.strides[0] * hop, reflected.strides[0])
    framed = np.lib.stride_tricks.as_strided(
        reflected, shape=(frames, n_fft), strides=strides
    )
    spectrum = np.fft.rfft(framed * window, n=n_fft, axis=1)
    magnitudes = (np.abs(spectrum) ** 2).astype(np.float32)

    # Slaney-style triangular mel filterbank from 0..8000 Hz.
    freqs = np.linspace(0.0, SAMPLE_RATE / 2.0, n_fft // 2 + 1, dtype=np.float32)
    mel_min = 2595.0 * math.log10(1.0 + 0.0 / 700.0)
    mel_max = 2595.0 * math.log10(1.0 + (SAMPLE_RATE / 2.0) / 700.0)
    mel_points = np.linspace(mel_min, mel_max, n_mels + 2, dtype=np.float32)
    hz_points = 700.0 * (10.0 ** (mel_points / 2595.0) - 1.0)
    fb = np.zeros((n_mels, len(freqs)), dtype=np.float32)
    for m in range(n_mels):
        left, center, right = hz_points[m], hz_points[m + 1], hz_points[m + 2]
        up = (freqs - left) / max(1e-6, center - left)
        down = (right - freqs) / max(1e-6, right - center)
        fb[m] = np.maximum(0.0, np.minimum(up, down))
    mel_spec = np.maximum(fb @ magnitudes.T, 1e-10)
    log_spec = np.log10(mel_spec)
    log_spec = np.maximum(log_spec, log_spec.max() - 8.0)
    log_spec = (log_spec + 4.0) / 4.0
    return log_spec.astype(np.float32)[None, :, :]


class SmartTurnV3Adapter:
    """Pause-triggered German/multilingual EOT adapter (Smart Turn v3 INT8 CPU)."""

    backend = "smart_turn_v3"

    def __init__(
        self,
        model_dir: str | Path = "",
        *,
        threshold: float = 0.50,
        scorer: Optional[Callable[[bytes], float]] = None,
        expected_sha256: Optional[str] = None,
    ):
        self.threshold = float(threshold)
        self._scorer = scorer
        self.session = None
        self.model_info: Dict[str, Any] = {}
        if scorer is None:
            self.model_info = verify_turn_model_dir(
                model_dir, self.backend, expected_sha256=expected_sha256
            )
            self.session = _load_onnx_cpu_session(self.model_info["onnx_path"])

    def reset(self) -> None:
        return None

    def _infer_probability(self, trimmed_pcm: bytes) -> float:
        if self._scorer is not None:
            return float(self._scorer(trimmed_pcm))
        import numpy as np

        audio = np.frombuffer(trimmed_pcm, dtype="<i2").astype(np.float32) / 32768.0
        inp = self.session.get_inputs()[0]
        shape = inp.shape or []
        if len(shape) == 3:
            features = _whisper_log_mel_80(audio)
        elif len(shape) == 2:
            target = SMART_TURN_MAX_SAMPLES
            padded = np.zeros(target, dtype=np.float32)
            padded[-len(audio):] = audio[-target:]
            features = padded[None, :]
        else:
            features = audio
        outputs = self.session.run(None, {inp.name: features})
        flat = np.asarray(outputs[0], dtype=np.float32).reshape(-1)
        return float(flat[-1]) if flat.size else 0.0

    def check_eot(self, pcm_int16: bytes) -> Dict[str, Any]:
        trimmed, audio_seconds = prepare_smart_turn_audio(pcm_int16)
        if not trimmed:
            return {
                "commit_turn": False,
                "probability": 0.0,
                "threshold": self.threshold,
                "audio_seconds": 0.0,
            }
        prob = self._infer_probability(trimmed)
        result = decode_smart_turn_probability(prob, threshold=self.threshold)
        result["audio_seconds"] = audio_seconds
        return result


class ATDNanoAdapter:
    """Streaming 320 ms ATD-Nano CPU ONNX adapter wrapping ``ATDNanoStateMachine``."""

    backend = "atd_nano"

    def __init__(
        self,
        model_dir: str | Path = "",
        *,
        config: Optional[ATDNanoConfig] = None,
        predictor: Optional[Callable[[bytes, bool], Mapping[str, float] | Sequence[float]]] = None,
        expected_sha256: Optional[str] = None,
    ):
        self._predictor = predictor
        self.session = None
        self.model_info: Dict[str, Any] = {}
        self._ring_f32 = None
        self._hidden_states: Dict[str, Any] = {}
        if predictor is None:
            self.model_info = verify_turn_model_dir(
                model_dir, self.backend, expected_sha256=expected_sha256
            )
            if config is None:
                config = ATDNanoConfig.from_bundle_config(self.model_info.get("bundle_config"))
            self.session = _load_onnx_cpu_session(self.model_info["onnx_path"])
        self.state_machine = ATDNanoStateMachine(config=config)

    def reset(self) -> None:
        self.state_machine.reset()
        self._ring_f32 = None
        self._hidden_states.clear()

    def _infer_probs(self, chunk_bytes: bytes, assistant_playing: bool):
        if self._predictor is not None:
            return self._predictor(chunk_bytes, assistant_playing)
        import numpy as np

        chunk_f32 = np.frombuffer(chunk_bytes, dtype="<i2").astype(np.float32) / 32768.0
        if self._ring_f32 is None:
            self._ring_f32 = np.zeros(SMART_TURN_MAX_SAMPLES, dtype=np.float32)
        self._ring_f32 = np.roll(self._ring_f32, -len(chunk_f32))
        self._ring_f32[-len(chunk_f32):] = chunk_f32

        feed: Dict[str, Any] = {}
        for inp in self.session.get_inputs():
            name_low = inp.name.lower()
            shape = inp.shape or []
            if "assistant" in name_low or "playing" in name_low:
                val = 1.0 if assistant_playing else 0.0
                if "bool" in inp.type:
                    feed[inp.name] = np.asarray([assistant_playing], dtype=np.bool_)
                else:
                    feed[inp.name] = np.asarray([val], dtype=np.float32)
            elif "mel" in name_low or len(shape) == 3:
                feed[inp.name] = _whisper_log_mel_80(self._ring_f32)
            elif "hidden" in name_low or "state" in name_low or inp.name.startswith("h"):
                if inp.name not in self._hidden_states:
                    resolved = [d if isinstance(d, int) and d > 0 else 1 for d in shape]
                    self._hidden_states[inp.name] = np.zeros(resolved, dtype=np.float32)
                feed[inp.name] = self._hidden_states[inp.name]
            else:
                if len(shape) == 2 and shape[-1] == ATD_CHUNK_SAMPLES:
                    feed[inp.name] = chunk_f32[None, :]
                elif len(shape) == 2:
                    feed[inp.name] = self._ring_f32[None, :]
                else:
                    feed[inp.name] = chunk_f32

        outputs = self.session.run(None, feed)
        out_meta = self.session.get_outputs()
        for meta, value in zip(out_meta[1:], outputs[1:]):
            if meta.name in self._hidden_states:
                self._hidden_states[meta.name] = value
            elif meta.name.endswith("_out") and meta.name[:-4] in self._hidden_states:
                self._hidden_states[meta.name[:-4]] = value
        flat = np.asarray(outputs[0], dtype=np.float32).reshape(-1)
        if flat.size < len(ATD_CLASSES):
            raise TurnRuntimeUnavailable(
                "onnx_bad_output",
                "ATD-Nano ONNX returned %d outputs, expected >= %d" % (flat.size, len(ATD_CLASSES)),
            )
        return flat[:len(ATD_CLASSES)].tolist()

    def step(self, chunk_bytes: bytes, *, assistant_playing: bool) -> Dict[str, Any]:
        return self.state_machine.step(
            chunk_bytes,
            assistant_playing=bool(assistant_playing),
            predictor=self._infer_probs,
        )


# ---------------------------------------------------------------------------
# Bounded IPC framing + QoS + Worker entrypoint
# ---------------------------------------------------------------------------


def set_qos(cls: int = 0x19) -> None:
    """QOS_CLASS_UTILITY on macOS: keep turn detection below the audio loop."""
    import ctypes
    try:
        libc = ctypes.CDLL(None)
        libc.pthread_set_qos_class_self_np(ctypes.c_int(cls), 0)
    except (OSError, AttributeError):
        pass


def read_exactly(stream, count: int) -> Optional[bytes]:
    buf = bytearray()
    while len(buf) < count:
        chunk = stream.read(count - len(buf))
        if not chunk:
            return None
        buf.extend(chunk)
    return bytes(buf)


def write_frame(stream, header: Mapping[str, Any], audio: bytes = b"") -> None:
    header_bytes = json.dumps(header, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    if len(header_bytes) > MAX_IPC_HEADER_BYTES:
        raise TurnProtocolError("header_too_large", "IPC header exceeds %d bytes" % MAX_IPC_HEADER_BYTES)
    if len(audio) > MAX_IPC_AUDIO_BYTES:
        raise TurnProtocolError("audio_too_large", "IPC audio exceeds %d bytes" % MAX_IPC_AUDIO_BYTES)
    stream.write(
        struct.pack("<I", len(header_bytes))
        + header_bytes
        + struct.pack("<I", len(audio))
        + audio
    )
    stream.flush()


def read_frame(stream) -> Optional[tuple[Dict[str, Any], bytes]]:
    head_len_raw = read_exactly(stream, 4)
    if head_len_raw is None:
        return None
    (head_len,) = struct.unpack("<I", head_len_raw)
    if head_len == 0 or head_len > MAX_IPC_HEADER_BYTES:
        raise TurnProtocolError("header_too_large", "invalid IPC header length %d" % head_len)
    head_bytes = read_exactly(stream, head_len)
    if head_bytes is None:
        return None
    try:
        header = json.loads(head_bytes.decode("utf-8"))
    except (UnicodeDecodeError, ValueError) as error:
        raise TurnProtocolError("invalid_header", "IPC header is not valid JSON: %s" % error) from error
    if not isinstance(header, dict):
        raise TurnProtocolError("invalid_header", "IPC header must be a JSON object")
    audio_len_raw = read_exactly(stream, 4)
    if audio_len_raw is None:
        return None
    (audio_len,) = struct.unpack("<I", audio_len_raw)
    if audio_len > MAX_IPC_AUDIO_BYTES:
        raise TurnProtocolError("audio_too_large", "IPC audio payload exceeds %d bytes" % MAX_IPC_AUDIO_BYTES)
    audio = read_exactly(stream, audio_len) if audio_len else b""
    if audio is None:
        return None
    return header, audio


def build_adapter(backend: str, model_dir: str | Path = ""):
    if backend == "atd_nano":
        return ATDNanoAdapter(model_dir=model_dir)
    if backend == "smart_turn_v3":
        return SmartTurnV3Adapter(model_dir=model_dir)
    raise ModelVerificationError("unknown_backend", "unsupported turn detector backend: %r" % (backend,))


def dispatch_request(adapter: Any, header: Mapping[str, Any], audio: bytes) -> Dict[str, Any]:
    op = str(header.get("op", "")).strip()
    started = time.perf_counter()
    if op == "health":
        return {"ok": True, "backend": adapter.backend, "ready": True}
    if op == "reset":
        adapter.reset()
        return {"ok": True, "backend": adapter.backend, "reset": True}
    if op == "step":
        if adapter.backend != "atd_nano":
            return {"ok": False, "code": "unsupported_op", "error": "step is only supported by atd_nano"}
        result = adapter.step(audio, assistant_playing=bool(header.get("assistant_playing", False)))
        result["ok"] = True
        result["backend"] = adapter.backend
        result["latency_ms"] = round((time.perf_counter() - started) * 1000.0, 2)
        return result
    if op == "check_eot":
        if adapter.backend != "smart_turn_v3":
            return {"ok": False, "code": "unsupported_op", "error": "check_eot is only supported by smart_turn_v3"}
        result = adapter.check_eot(audio)
        result["ok"] = True
        result["backend"] = adapter.backend
        result["latency_ms"] = round((time.perf_counter() - started) * 1000.0, 2)
        return result
    return {"ok": False, "code": "unknown_op", "error": "unknown turn worker op: %r" % (op,)}


def main(argv: Optional[Sequence[str]] = None) -> int:
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"
    set_qos()

    parser = argparse.ArgumentParser(description="Isolated CPU turn-detection sidecar.")
    parser.add_argument(
        "--backend",
        default=os.environ.get("FLUXIBRI_TURN_DETECTOR", "").strip(),
        help="Turn detector backend (smart_turn_v3 or atd_nano).",
    )
    parser.add_argument(
        "--model-dir",
        default=os.environ.get("FLUXIBRI_TURN_MODEL_DIR", "").strip(),
        help="Directory holding offline-staged ONNX weights and optional SHA-256 manifest.",
    )
    args = parser.parse_args(argv)

    stdout = sys.stdout
    try:
        adapter = build_adapter(args.backend, args.model_dir)
    except (ModelVerificationError, TurnRuntimeUnavailable) as error:
        stdout.write(json.dumps({"ok": False, "code": error.code, "error": str(error)}) + "\n")
        stdout.flush()
        return 1
    except Exception as error:
        stdout.write(json.dumps({"ok": False, "code": "init_failed", "error": repr(error)}) + "\n")
        stdout.flush()
        return 1

    ready_payload = {
        "ok": True,
        "backend": adapter.backend,
        "model_dir": adapter.model_info.get("model_dir", ""),
        "onnx_sha256": adapter.model_info.get("onnx_sha256", ""),
    }
    stdout.write(json.dumps(ready_payload, ensure_ascii=False) + "\n")
    stdout.flush()

    stdin = sys.stdin.buffer
    while True:
        try:
            frame = read_frame(stdin)
        except TurnProtocolError as error:
            stdout.write(json.dumps({"ok": False, "code": error.code, "error": str(error)}) + "\n")
            stdout.flush()
            return 1
        if frame is None:
            return 0
        header, audio = frame
        try:
            reply = dispatch_request(adapter, header, audio)
        except ValueError as error:
            reply = {"ok": False, "code": "invalid_input", "error": str(error)}
        except Exception as error:
            sys.stderr.write("turn_worker: %r\n" % (error,))
            reply = {"ok": False, "code": "inference_error", "error": repr(error)}
        stdout.write(json.dumps(reply, ensure_ascii=False) + "\n")
        stdout.flush()


# ---------------------------------------------------------------------------
# Subprocess supervisor client with strict <200 ms deadline & DSP fallback
# ---------------------------------------------------------------------------


class TurnDetectorClient:
    """Supervise ``voice.turn_worker_process`` with fail-closed DSP fallback."""

    def __init__(
        self,
        backend: str,
        model_dir: str | Path = "",
        *,
        step_timeout_s: float = DEFAULT_STEP_TIMEOUT_S,
        load_timeout_s: float = DEFAULT_LOAD_TIMEOUT_S,
        max_consecutive_timeouts: int = 3,
        cooldown_s: float = DEFAULT_COOLDOWN_S,
        command: Optional[Sequence[str]] = None,
        verify_before_spawn: bool = True,
    ):
        self.backend = str(backend or "").strip()
        self.model_dir = str(model_dir or "").strip()
        self.step_timeout_s = min(0.199, max(0.01, float(step_timeout_s)))
        self.load_timeout_s = max(0.1, float(load_timeout_s))
        self.max_consecutive_timeouts = max(1, int(max_consecutive_timeouts))
        self.cooldown_s = max(0.0, float(cooldown_s))
        self._custom_command = list(command) if command is not None else None
        self._verify_before_spawn = verify_before_spawn

        self._lock = threading.Lock()
        self.proc: Optional[subprocess.Popen] = None
        self.fallback_active: bool = False
        self.fallback_reason: str = ""
        self.retry_at: float = 0.0
        self.consecutive_failures: int = 0
        self.model_info: Dict[str, Any] = {}

    @property
    def active(self) -> bool:
        return not self.fallback_active and self.backend in SUPPORTED_BACKENDS

    def _trigger_fallback(self, reason: str, *, permanent: bool = False) -> None:
        self._kill()
        self.fallback_active = True
        self.fallback_reason = reason
        self.retry_at = float("inf") if permanent else (time.monotonic() + self.cooldown_s)

    def _kill(self) -> None:
        proc, self.proc = self.proc, None
        if proc is None:
            return
        if proc.stdin is not None:
            try:
                proc.stdin.close()
            except OSError:
                pass
        if proc.poll() is None:
            pid = getattr(proc, "pid", None)
            if isinstance(pid, int) and pid > 0:
                try:
                    os.killpg(pid, signal.SIGTERM)
                except (ProcessLookupError, PermissionError, OSError):
                    try:
                        proc.terminate()
                    except OSError:
                        pass
            else:
                try:
                    proc.terminate()
                except OSError:
                    pass
            try:
                proc.wait(timeout=0.25)
            except (OSError, subprocess.TimeoutExpired):
                if isinstance(pid, int) and pid > 0:
                    try:
                        os.killpg(pid, signal.SIGKILL)
                    except (ProcessLookupError, PermissionError, OSError):
                        try:
                            proc.kill()
                        except OSError:
                            pass
                else:
                    try:
                        proc.kill()
                    except OSError:
                        pass
                try:
                    proc.wait(timeout=1.0)
                except (OSError, subprocess.TimeoutExpired):
                    pass
        else:
            try:
                proc.wait(timeout=0.1)
            except (OSError, subprocess.TimeoutExpired):
                pass
        for pipe in (proc.stdout, proc.stderr):
            if pipe is not None:
                try:
                    pipe.close()
                except OSError:
                    pass

    def _read_line(self, seconds: float) -> Optional[Dict[str, Any]]:
        proc = self.proc
        if proc is None or proc.stdout is None:
            return None
        box: Dict[str, Any] = {}

        def _read():
            try:
                line = proc.stdout.readline()
                box["obj"] = json.loads(line) if line else None
            except (ValueError, OSError):
                box["obj"] = None

        thread = threading.Thread(target=_read, daemon=True)
        thread.start()
        thread.join(seconds)
        if thread.is_alive():
            box["timed_out"] = True
            return None
        return box.get("obj")

    def ensure(self) -> bool:
        with self._lock:
            return self._ensure_locked()

    def _ensure_locked(self) -> bool:
        if self.backend not in SUPPORTED_BACKENDS:
            self._trigger_fallback("unknown_backend", permanent=True)
            return False
        if self.proc is not None:
            if self.proc.poll() is None:
                return True
            self._kill()
        if self.fallback_active and time.monotonic() < self.retry_at:
            return False
        if self.fallback_active and time.monotonic() >= self.retry_at:
            # Cooldown expired: allow one fresh restart attempt.
            self.fallback_active = False
            self.fallback_reason = ""
            self.consecutive_failures = 0

        if self._verify_before_spawn and self._custom_command is None:
            try:
                self.model_info = verify_turn_model_dir(self.model_dir, self.backend)
            except ModelVerificationError as error:
                self._trigger_fallback(error.code, permanent=True)
                return False

        env = dict(os.environ)
        env["HF_HUB_OFFLINE"] = "1"
        env["TRANSFORMERS_OFFLINE"] = "1"
        env["FLUXIBRI_TURN_DETECTOR"] = self.backend
        if self.model_dir:
            env["FLUXIBRI_TURN_MODEL_DIR"] = self.model_dir

        cmd = self._custom_command or [
            sys.executable,
            "-m",
            "voice.turn_worker_process",
            "--backend",
            self.backend,
            "--model-dir",
            self.model_dir,
        ]
        try:
            self.proc = subprocess.Popen(
                cmd,
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                env=env,
                start_new_session=True,
            )
        except OSError:
            self._trigger_fallback("spawn_failed")
            return False

        ready = self._read_line(self.load_timeout_s)
        if not isinstance(ready, dict) or not ready.get("ok"):
            code = str((ready or {}).get("code") or ("load_timeout" if ready is None else "init_failed"))
            permanent = code in (
                "model_dir_missing",
                "onnx_missing",
                "onnx_empty",
                "onnx_truncated",
                "sha256_mismatch",
                "manifest_invalid",
                "manifest_file_missing",
                "manifest_missing_onnx",
                "onnxruntime_missing",
            )
            self._trigger_fallback(code, permanent=permanent)
            return False
        self.consecutive_failures = 0
        self.fallback_active = False
        self.fallback_reason = ""
        return True

    def _request(self, header: Mapping[str, Any], audio: bytes = b"") -> Optional[Dict[str, Any]]:
        with self._lock:
            if not self._ensure_locked():
                return None
            assert self.proc is not None and self.proc.stdin is not None
            try:
                write_frame(self.proc.stdin, header, audio)
            except (OSError, TurnProtocolError):
                self.consecutive_failures += 1
                self._trigger_fallback("worker_crashed")
                return None
            reply = self._read_line(self.step_timeout_s)
            if reply is None:
                self.consecutive_failures += 1
                crashed = self.proc is not None and self.proc.poll() is not None
                reason = "worker_crashed" if crashed else "step_timeout"
                self._kill()
                if crashed or self.consecutive_failures >= self.max_consecutive_timeouts:
                    self._trigger_fallback(reason)
                return None
            if not isinstance(reply, dict):
                self.consecutive_failures += 1
                self._trigger_fallback("protocol_error")
                return None
            self.consecutive_failures = 0
            return reply

    def health(self) -> Optional[Dict[str, Any]]:
        return self._request({"op": "health"})

    def reset(self) -> bool:
        reply = self._request({"op": "reset"})
        return bool(reply and reply.get("ok"))

    def step(self, pcm_int16: bytes, *, assistant_playing: bool = False) -> Optional[Dict[str, Any]]:
        validate_atd_chunk(pcm_int16)
        return self._request({"op": "step", "assistant_playing": bool(assistant_playing)}, bytes(pcm_int16))

    def check_eot(self, pcm_int16: bytes) -> Optional[Dict[str, Any]]:
        trimmed, _ = prepare_smart_turn_audio(pcm_int16)
        return self._request({"op": "check_eot"}, trimmed)

    def close(self) -> None:
        with self._lock:
            self._kill()


if __name__ == "__main__":
    try:
        sys.exit(main())
    except BrokenPipeError:
        sys.exit(0)
