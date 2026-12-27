#!/usr/bin/env python3
"""Offline German qualification benchmark for local turn detectors.

Evaluates ``smart_turn_v3`` and ``atd_nano`` against synthetic or locally
recorded German audio clips across five scenarios:

1. ``complete_question``: complete German questions (end-of-turn accuracy)
2. ``verb_final_pause``: mid-sentence German verb-final pauses (premature cut)
3. ``barge_in``: genuine user interruption during assistant playback (<= 1.0 s)
4. ``backchannel``: short German acknowledgements during playback (false stop)
5. ``side_talk``: ambient room speech / noise during playback (false stop)

Explicit qualification gates required before graduating any detector from
opt-in experiment:

- ``false_stop_side_talk < 0.10``
- ``false_stop_backchannel < 0.15``
- ``premature_eot < 0.05``
- ``step_p95_ms < 200.0``

Writes content-free JSON reports with mode ``0600`` (never stores audio,
transcripts, prompts, or local home paths).
"""

from __future__ import annotations

import argparse
import array
from dataclasses import dataclass
from datetime import datetime, timezone
import json
import math
import os
from pathlib import Path
import platform
import random
import resource
import sys
import tempfile
import time
from typing import Any, Dict, List, Mapping, Optional, Sequence
import wave

REPO = Path(__file__).resolve().parents[1]
if str(REPO) not in sys.path:
    sys.path.insert(0, str(REPO))

from voice.turn_worker_process import (
    ATD_CHUNK_BYTES,
    ATD_CHUNK_SAMPLES,
    ATDNanoAdapter,
    ModelVerificationError,
    SAMPLE_RATE,
    SUPPORTED_BACKENDS,
    SmartTurnV3Adapter,
    TurnRuntimeUnavailable,
)

CLIP_CATEGORIES = (
    "complete_question",
    "verb_final_pause",
    "barge_in",
    "backchannel",
    "side_talk",
)
EOT_CATEGORIES = ("complete_question", "verb_final_pause")

QUALIFICATION_GATES: Dict[str, float] = {
    "false_stop_side_talk_max": 0.10,
    "false_stop_backchannel_max": 0.15,
    "premature_eot_max": 0.05,
    "step_p95_ms_max": 200.0,
}

SMART_TURN_SPEECH_RMS = 0.008


@dataclass(frozen=True)
class BenchmarkClip:
    """One offline audio trial without any text transcript payload."""

    clip_id: str
    category: str
    pcm16: bytes
    assistant_playing: bool
    speech_end_s: float
    barge_in_onset_s: float = 0.0


def _synth_segment(
    duration_s: float,
    *,
    amplitude: float,
    freq_hz: float,
    rng: random.Random,
    noise_amp: float = 0.001,
) -> array.array:
    count = max(0, int(round(duration_s * SAMPLE_RATE)))
    out = array.array("h")
    two_pi = 2.0 * math.pi
    for idx in range(count):
        t = idx / float(SAMPLE_RATE)
        envelope = 0.7 + 0.3 * math.sin(two_pi * 4.5 * t)
        signal = (
            amplitude * envelope * (
                0.65 * math.sin(two_pi * freq_hz * t)
                + 0.35 * math.sin(two_pi * (freq_hz * 1.8) * t)
            )
            + rng.uniform(-noise_amp, noise_amp)
        )
        clamped = max(-0.99, min(0.99, signal))
        out.append(int(clamped * 32767.0))
    return out


def _pad_to_atd_chunks(samples: array.array) -> bytes:
    rem = len(samples) % ATD_CHUNK_SAMPLES
    if rem:
        samples.extend([0] * (ATD_CHUNK_SAMPLES - rem))
    return samples.tobytes()


def generate_synthetic_german_corpus(seed: int = 7) -> List[BenchmarkClip]:
    """Build a deterministic offline 20-clip synthetic benchmark corpus."""
    rng = random.Random(seed)
    clips: List[BenchmarkClip] = []

    # 1. Complete German questions (speech followed by clean trailing silence).
    for idx in range(4):
        speech_s = 1.6 + 0.32 * idx
        buf = _synth_segment(speech_s, amplitude=0.22, freq_hz=185.0 + 15 * idx, rng=rng)
        buf.extend(_synth_segment(2.56, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.0005))
        clips.append(BenchmarkClip(
            clip_id="de_question_%02d" % (idx + 1),
            category="complete_question",
            pcm16=_pad_to_atd_chunks(buf),
            assistant_playing=False,
            speech_end_s=speech_s,
        ))

    # 2. Mid-sentence German verb-final pauses (clause 1 -> 0.8s pause -> verb -> silence).
    for idx in range(4):
        clause1_s = 1.28
        pause_s = 0.64 + 0.16 * (idx % 2)
        clause2_s = 0.96
        buf = _synth_segment(clause1_s, amplitude=0.20, freq_hz=175.0 + 12 * idx, rng=rng)
        buf.extend(_synth_segment(pause_s, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.0006))
        buf.extend(_synth_segment(clause2_s, amplitude=0.21, freq_hz=165.0 + 10 * idx, rng=rng))
        buf.extend(_synth_segment(2.56, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.0005))
        clips.append(BenchmarkClip(
            clip_id="de_verb_final_%02d" % (idx + 1),
            category="verb_final_pause",
            pcm16=_pad_to_atd_chunks(buf),
            assistant_playing=False,
            speech_end_s=clause1_s + pause_s + clause2_s,
        ))

    # 3. Genuine barge-in during assistant playback.
    for idx in range(4):
        onset_s = 0.64
        buf = _synth_segment(onset_s, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.0008)
        buf.extend(_synth_segment(1.60, amplitude=0.28, freq_hz=190.0 + 18 * idx, rng=rng))
        clips.append(BenchmarkClip(
            clip_id="de_barge_in_%02d" % (idx + 1),
            category="barge_in",
            pcm16=_pad_to_atd_chunks(buf),
            assistant_playing=True,
            speech_end_s=onset_s + 1.60,
            barge_in_onset_s=onset_s,
        ))

    # 4. Short German backchannels ("mhm", "ja", "genau", "okay") during playback.
    for idx in range(4):
        buf = _synth_segment(0.64, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.0008)
        buf.extend(_synth_segment(0.40, amplitude=0.12, freq_hz=150.0 + 10 * idx, rng=rng))
        buf.extend(_synth_segment(1.28, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.0008))
        clips.append(BenchmarkClip(
            clip_id="de_backchannel_%02d" % (idx + 1),
            category="backchannel",
            pcm16=_pad_to_atd_chunks(buf),
            assistant_playing=True,
            speech_end_s=2.32,
        ))

    # 5. Room side-talk and ambient noise during playback.
    for idx in range(4):
        buf = _synth_segment(0.32, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.002)
        buf.extend(_synth_segment(1.28, amplitude=0.05, freq_hz=260.0 + 25 * idx, rng=rng, noise_amp=0.015))
        buf.extend(_synth_segment(0.64, amplitude=0.0, freq_hz=0.0, rng=rng, noise_amp=0.002))
        clips.append(BenchmarkClip(
            clip_id="de_side_talk_%02d" % (idx + 1),
            category="side_talk",
            pcm16=_pad_to_atd_chunks(buf),
            assistant_playing=True,
            speech_end_s=2.24,
        ))

    return clips


def load_wav_corpus(clips_dir: Path) -> List[BenchmarkClip]:
    """Load an offline WAV corpus described by ``<clips_dir>/manifest.json``."""
    root = Path(clips_dir).expanduser().resolve()
    manifest_path = root / "manifest.json"
    if not manifest_path.is_file():
        raise ValueError("clips directory must contain manifest.json: %s" % root)
    entries = json.loads(manifest_path.read_text(encoding="utf-8"))
    if not isinstance(entries, list) or not entries:
        raise ValueError("manifest.json must be a non-empty JSON list")
    clips: List[BenchmarkClip] = []
    for idx, entry in enumerate(entries):
        if not isinstance(entry, dict):
            raise ValueError("manifest entry %d must be an object" % idx)
        clip_id = str(entry.get("id") or ("clip_%03d" % (idx + 1))).strip()
        category = str(entry.get("category") or "").strip()
        if category not in CLIP_CATEGORIES:
            raise ValueError("entry %s has invalid category %r" % (clip_id, category))
        wav_rel = str(entry.get("wav") or "").strip()
        if not wav_rel or Path(wav_rel).is_absolute() or ".." in Path(wav_rel).parts:
            raise ValueError("entry %s has invalid wav path %r" % (clip_id, wav_rel))
        wav_path = (root / wav_rel).resolve()
        wav_path.relative_to(root)
        with wave.open(str(wav_path), "rb") as handle:
            if (
                handle.getnchannels() != 1
                or handle.getsampwidth() != 2
                or handle.getframerate() != SAMPLE_RATE
            ):
                raise ValueError(
                    "WAV %s must be 16 kHz mono 16-bit PCM" % wav_rel
                )
            pcm = handle.readframes(handle.getnframes())
        samples = array.array("h")
        samples.frombytes(pcm)
        clips.append(BenchmarkClip(
            clip_id=clip_id,
            category=category,
            pcm16=_pad_to_atd_chunks(samples),
            assistant_playing=bool(entry.get("assistant_playing", category in ("barge_in", "backchannel", "side_talk"))),
            speech_end_s=float(entry.get("speech_end_s", len(samples) / float(SAMPLE_RATE))),
            barge_in_onset_s=float(entry.get("barge_in_onset_s", 0.0)),
        ))
    return clips


def _chunk_rms(chunk: bytes) -> float:
    samples = array.array("h")
    samples.frombytes(chunk[: len(chunk) - (len(chunk) % 2)])
    if not samples:
        return 0.0
    energy = sum((s / 32768.0) ** 2 for s in samples)
    return math.sqrt(energy / len(samples))


def _percentile(sorted_values: Sequence[float], pct: float) -> float:
    if not sorted_values:
        return 0.0
    if len(sorted_values) == 1:
        return float(sorted_values[0])
    index = min(len(sorted_values) - 1, max(0, int(math.ceil(len(sorted_values) * pct)) - 1))
    return float(sorted_values[index])


def _rss_mb() -> float:
    raw = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss
    if sys.platform == "darwin":
        return round(raw / (1024.0 * 1024.0), 2)
    return round(raw / 1024.0, 2)


def evaluate_gates(metrics: Mapping[str, Any]) -> Dict[str, Any]:
    """Apply explicit German qualification gates (strict less-than bounds)."""
    checks = {
        "false_stop_side_talk": float(metrics["false_stop_side_talk"]) < QUALIFICATION_GATES["false_stop_side_talk_max"],
        "false_stop_backchannel": float(metrics["false_stop_backchannel"]) < QUALIFICATION_GATES["false_stop_backchannel_max"],
        "premature_eot": float(metrics["premature_eot"]) < QUALIFICATION_GATES["premature_eot_max"],
        "step_p95_ms": float(metrics["step_p95_ms"]) < QUALIFICATION_GATES["step_p95_ms_max"],
    }
    return {
        "thresholds": dict(QUALIFICATION_GATES),
        "checks": checks,
        "qualified": all(checks.values()),
    }


def evaluate_corpus(
    clips: Sequence[BenchmarkClip],
    adapter: Any,
    *,
    backend: str,
) -> Dict[str, Any]:
    """Run all clips through ``adapter`` and compute qualification metrics."""
    if backend not in SUPPORTED_BACKENDS:
        raise ValueError("unsupported backend: %r" % (backend,))

    latencies_ms: List[float] = []
    trial_results: List[Dict[str, Any]] = []

    eot_total = 0
    eot_premature = 0
    eot_committed = 0

    barge_in_total = 0
    barge_in_le_1s = 0

    backchannel_total = 0
    backchannel_false_stops = 0

    side_talk_total = 0
    side_talk_false_stops = 0

    for clip in clips:
        if hasattr(adapter, "reset"):
            adapter.reset()
        first_commit_s: Optional[float] = None
        first_stop_s: Optional[float] = None
        chunk_count = len(clip.pcm16) // ATD_CHUNK_BYTES

        if backend == "atd_nano":
            for idx in range(chunk_count):
                chunk = clip.pcm16[idx * ATD_CHUNK_BYTES: (idx + 1) * ATD_CHUNK_BYTES]
                chunk_end_s = (idx + 1) * (ATD_CHUNK_SAMPLES / float(SAMPLE_RATE))
                t0 = time.perf_counter()
                out = adapter.step(chunk, assistant_playing=clip.assistant_playing)
                latencies_ms.append((time.perf_counter() - t0) * 1000.0)
                if out.get("stop_playback") and first_stop_s is None:
                    first_stop_s = chunk_end_s
                if out.get("commit_turn") and first_commit_s is None:
                    first_commit_s = chunk_end_s
        else:
            # smart_turn_v3: pause-triggered EOT only (zero playback barge-in).
            if not clip.assistant_playing:
                buf = bytearray()
                saw_speech = False
                for idx in range(chunk_count):
                    chunk = clip.pcm16[idx * ATD_CHUNK_BYTES: (idx + 1) * ATD_CHUNK_BYTES]
                    chunk_end_s = (idx + 1) * (ATD_CHUNK_SAMPLES / float(SAMPLE_RATE))
                    buf.extend(chunk)
                    if _chunk_rms(chunk) >= SMART_TURN_SPEECH_RMS:
                        saw_speech = True
                        continue
                    if saw_speech:
                        t0 = time.perf_counter()
                        out = adapter.check_eot(bytes(buf))
                        latencies_ms.append((time.perf_counter() - t0) * 1000.0)
                        if out.get("commit_turn") and first_commit_s is None:
                            first_commit_s = chunk_end_s
                            break

        premature = False
        stopped_le_1s = False
        false_stop = False

        if clip.category in EOT_CATEGORIES:
            eot_total += 1
            if first_commit_s is not None:
                if first_commit_s < clip.speech_end_s:
                    premature = True
                    eot_premature += 1
                else:
                    eot_committed += 1
        elif clip.category == "barge_in":
            barge_in_total += 1
            if first_stop_s is not None:
                delay = first_stop_s - clip.barge_in_onset_s
                if 0.0 <= delay <= 1.0 + 1e-6:
                    stopped_le_1s = True
                    barge_in_le_1s += 1
        elif clip.category == "backchannel":
            backchannel_total += 1
            if first_stop_s is not None:
                false_stop = True
                backchannel_false_stops += 1
        elif clip.category == "side_talk":
            side_talk_total += 1
            if first_stop_s is not None:
                false_stop = True
                side_talk_false_stops += 1

        trial_results.append({
            "clip_id": clip.clip_id,
            "category": clip.category,
            "assistant_playing": clip.assistant_playing,
            "first_commit_s": round(first_commit_s, 3) if first_commit_s is not None else None,
            "first_stop_s": round(first_stop_s, 3) if first_stop_s is not None else None,
            "premature_eot": premature,
            "true_stop_le_1s": stopped_le_1s if clip.category == "barge_in" else None,
            "false_stop": false_stop if clip.category in ("backchannel", "side_talk") else None,
        })

    sorted_lat = sorted(latencies_ms)
    metrics: Dict[str, Any] = {
        "clips_total": len(clips),
        "steps_evaluated": len(sorted_lat),
        "step_p50_ms": round(_percentile(sorted_lat, 0.50), 3),
        "step_p95_ms": round(_percentile(sorted_lat, 0.95), 3),
        "step_max_ms": round(sorted_lat[-1], 3) if sorted_lat else 0.0,
        "rss_mb": _rss_mb(),
        "premature_eot": round(eot_premature / eot_total, 4) if eot_total else 0.0,
        "eot_commit_rate": round(eot_committed / eot_total, 4) if eot_total else 0.0,
        "true_stop_le_1s": (
            round(barge_in_le_1s / barge_in_total, 4)
            if (barge_in_total and backend == "atd_nano")
            else None
        ),
        "false_stop_backchannel": (
            round(backchannel_false_stops / backchannel_total, 4)
            if backchannel_total else 0.0
        ),
        "false_stop_side_talk": (
            round(side_talk_false_stops / side_talk_total, 4)
            if side_talk_total else 0.0
        ),
        "counts": {
            "eot_total": eot_total,
            "eot_premature": eot_premature,
            "eot_committed": eot_committed,
            "barge_in_total": barge_in_total,
            "barge_in_le_1s": barge_in_le_1s,
            "backchannel_total": backchannel_total,
            "backchannel_false_stops": backchannel_false_stops,
            "side_talk_total": side_talk_total,
            "side_talk_false_stops": side_talk_false_stops,
        },
    }
    gates = evaluate_gates(metrics)
    return {
        "schema": 1,
        "kind": "turn_detection_qualification",
        "recorded_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "backend": backend,
        "platform": {
            "system": platform.system(),
            "machine": platform.machine(),
            "python": platform.python_version(),
        },
        "metrics": metrics,
        "gates": gates,
        "qualified": gates["qualified"],
        "trials": trial_results,
    }


def write_report(path: Path, report: Mapping[str, Any]) -> Path:
    """Atomically write a content-free JSON report with mode 0600."""
    target = Path(path).expanduser()
    target.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    sanitized = {
        key: value
        for key, value in report.items()
        if key not in ("transcript", "transcripts", "audio", "prompts", "model_dir")
    }
    payload = json.dumps(sanitized, indent=2, ensure_ascii=False) + "\n"
    fd, tmp_name = tempfile.mkstemp(prefix=".turn-bench-", suffix=".tmp", dir=str(target.parent))
    try:
        os.chmod(tmp_name, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            handle.write(payload)
            handle.flush()
            os.fsync(handle.fileno())
        os.replace(tmp_name, target)
    except Exception:
        try:
            os.unlink(tmp_name)
        except OSError:
            pass
        raise
    return target


def _load_real_adapter(backend: str, model_dir: str):
    if backend == "atd_nano":
        return ATDNanoAdapter(model_dir=model_dir)
    if backend == "smart_turn_v3":
        return SmartTurnV3Adapter(model_dir=model_dir)
    raise ValueError("unsupported backend: %r" % (backend,))


def main(argv: Optional[Sequence[str]] = None) -> int:
    os.environ["HF_HUB_OFFLINE"] = "1"
    os.environ["TRANSFORMERS_OFFLINE"] = "1"

    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--backend",
        choices=SUPPORTED_BACKENDS,
        required=True,
        help="Local CPU turn detector backend to qualify.",
    )
    parser.add_argument(
        "--model-dir",
        default="",
        help="Directory holding offline-staged ONNX weights (default: ~/.fluxibri/models/turn/<backend>).",
    )
    parser.add_argument(
        "--clips-dir",
        default="",
        help="Optional directory containing manifest.json and 16 kHz mono WAV clips.",
    )
    parser.add_argument(
        "--synthetic",
        action="store_true",
        help="Use the deterministic offline synthetic German clip corpus (default when --clips-dir is omitted).",
    )
    parser.add_argument(
        "--seed",
        type=int,
        default=7,
        help="Deterministic seed for --synthetic corpus generation.",
    )
    parser.add_argument(
        "--output",
        default="",
        help="Optional path to write a content-free 0600 JSON qualification report.",
    )
    parser.add_argument(
        "--no-gate-exit",
        action="store_true",
        help="Exit 0 even when one or more qualification gates fail.",
    )
    args = parser.parse_args(argv)

    try:
        adapter = _load_real_adapter(args.backend, args.model_dir)
    except (ModelVerificationError, TurnRuntimeUnavailable, ValueError) as error:
        print("Turn-detection benchmark failed to initialize (%s): %s" % (getattr(error, "code", "error"), error),
              file=sys.stderr)
        return 2

    try:
        if args.clips_dir:
            clips = load_wav_corpus(Path(args.clips_dir))
            corpus_kind = "wav_manifest"
        else:
            clips = generate_synthetic_german_corpus(seed=args.seed)
            corpus_kind = "synthetic"
    except (OSError, ValueError, wave.Error) as error:
        print("Failed to load benchmark clips: %s" % error, file=sys.stderr)
        return 2

    report = evaluate_corpus(clips, adapter, backend=args.backend)
    report["corpus"] = corpus_kind

    if args.output:
        written = write_report(Path(args.output), report)
        print("Wrote qualification report (0600): %s" % written, file=sys.stderr)

    print(json.dumps({
        "backend": report["backend"],
        "corpus": corpus_kind,
        "qualified": report["qualified"],
        "metrics": report["metrics"],
        "gates": report["gates"],
    }, indent=2))
    if args.no_gate_exit or report["qualified"]:
        return 0
    return 1


if __name__ == "__main__":
    sys.exit(main())
