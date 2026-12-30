"""Stand-alone ASR worker: one process so Parakeet cannot freeze the frame loop.

Running Parakeet inside voice.fluxibri_voice looked free and was not: its
generate loop evaluates MLX arrays under the GIL, and the old model
worker thread starved — measured as a 13 s stall in the middle of a live conversation
(2026-11-30, this host). In its own process the audio pipeline keeps its
CPU and Metal schedules to itself; a slow transcription can only make the
transcript late, never the audio stutter.

Protocol on stdin/stdout, one job at a time (the caller holds the lock):

    in   u32 LE byte length, then that many little-endian float32 mono
         samples at 48 kHz
    out  one JSON line: {"text": "..."}; the first line after startup is
         {"ok": true} once the model is loaded

Started by voice.fluxibri_voice.LocalEar; runnable by hand for debugging:

    python -m voice.asr_worker_process <utterance.raw
"""

from __future__ import annotations

import json
import struct
import sys

SAMPLE_RATE = 48_000
TARGET_RATE = 16_000
MAX_FRAME_BYTES = 8 * 1024 * 1024  # 8 MiB, matches voice/client/Shared/Connection.swift
import os

def _asr_env(suffix: str, default: str = "") -> str:
    """Read FLUXIBRI_ASR_<suffix>, falling back silently to legacy HARU_ASR_<suffix>."""
    primary = os.environ.get(f"FLUXIBRI_ASR_{suffix}")
    if primary is not None and primary.strip():
        return primary.strip()
    legacy = os.environ.get(f"HARU_ASR_{suffix}")
    if legacy is not None and legacy.strip():
        return legacy.strip()
    return default


# Backend selection lives in the environment, not in a dependency tree:
# parakeet (default) is the English-tuned 0.6B this repo shipped with;
# qwen3 is the multilingual 1.7B (30+ languages, "de" included) reached
# through mlx-audio inside the spawned voice Python environment (sys.executable).
BACKEND = _asr_env("BACKEND", "parakeet")
DEFAULT_REPOS = {
    "parakeet": "mlx-community/parakeet-tdt-0.6b-v3",
    "qwen3": "mlx-community/Qwen3-ASR-1.7B-8bit",
}
REPO = _asr_env("REPO") or DEFAULT_REPOS.get(
    BACKEND, DEFAULT_REPOS["parakeet"])
LANGUAGE = _asr_env("LANG")


def short_model_name(repo: str) -> str:
    """Return the basename of an ASR repo or path without org/directory prefixes."""
    raw = str(repo or "").strip().rstrip("/")
    return raw.rsplit("/", 1)[-1] if raw else ""


def read_exactly(stream, count):
    buf = b""
    while len(buf) < count:
        chunk = stream.read(count - len(buf))
        if not chunk:
            return None
        buf += chunk
    return buf


def read_frame(stream, max_bytes: int = MAX_FRAME_BYTES) -> bytes | None:
    """Read one length-prefixed PCM frame, rejecting payloads above ``max_bytes``."""
    head = read_exactly(stream, 4)
    if head is None:
        return None
    (length,) = struct.unpack("<I", head)
    if length > max_bytes:
        raise ValueError("oversized ASR frame: %d bytes (limit %d)" % (length, max_bytes))
    return read_exactly(stream, length)


def downsample(pcm, model_hop):
    """48 kHz -> 16 kHz by linear interpolation (matches the old in-process path)."""
    import numpy as np
    n_out = max(model_hop, int(round(len(pcm) * TARGET_RATE / SAMPLE_RATE)))
    pos = np.linspace(0.0, max(0, len(pcm) - 1), n_out)
    i0 = np.floor(pos).astype(np.int64)
    i1 = np.minimum(i0 + 1, len(pcm) - 1)
    frac = (pos - i0).astype(np.float32)
    return pcm[i0] * (1.0 - frac) + pcm[i1] * frac


def set_qos(cls=0x19):  # QOS_CLASS_UTILITY: the voice frame loop outranks us
    """Lower this process's scheduling class so GPU/CPU work cannot stall
    the live model. Utility, not background: ASR must still make progress."""
    import ctypes
    try:
        libc = ctypes.CDLL(None)
        libc.pthread_set_qos_class_self_np(ctypes.c_int(cls), 0)
    except (OSError, AttributeError):
        pass


def transcriber():
    """One callable float32-48k -> text, chosen by FLUXIBRI_ASR_BACKEND."""
    if _asr_env("CPU") == "1":
        # Opt-in only: Parakeet on CPU returns empty text (measured 2026-12-01),
        # and the qwen3 backend on CPU needs minutes per utterance. On the GPU the
        # transcription costs the realtime model a bounded slice per turn —
        # bounded because the upstream server trims utterances to UTTERANCE_MAX_SECONDS.
        import mlx.core as _mx
        _mx.set_default_device(_mx.cpu)
    if BACKEND == "qwen3":
        from mlx_audio.stt import load
        model = load(REPO)
        language = LANGUAGE or None

        def say(pcm):
            audio = downsample(pcm, TARGET_RATE).astype("float32")
            item = model.generate([audio], language=language)[0]
            meta = {}
            detected = getattr(item, "language", None) or language
            if isinstance(detected, str) and detected.strip():
                meta["lang"] = detected.strip()
            return item.text, meta
        return say

    from parakeet_mlx import from_pretrained
    from parakeet_mlx.audio import get_logmel
    import mlx.core as mx
    model = from_pretrained(REPO)

    def say(pcm):
        audio = downsample(pcm, model.preprocessor_config.hop_length)
        mel = get_logmel(mx.array(audio), model.preprocessor_config)
        return model.generate(mel)[0].text
    return say


def main(argv=None):
    set_qos()
    import time
    import numpy as np
    say = transcriber()
    # The first generate of a process pays kernel compilation and GPU
    # allocation: measured 2.00 s cold vs 0.43 s warm in isolation, and
    # 12 s for the first turn of a live session (2026-12-01) where the
    # resident model and other tenants share the device. Pay it now on
    # silence — before {"ok": true} — so the conversation's first turn
    # is warm like every later one.
    warmup_started = time.perf_counter()
    try:
        say(np.zeros(int(0.3 * 48_000), dtype=np.float32))
    except Exception as error:  # a warm-up must never block readiness
        sys.stderr.write("asr_worker: warm-up %r\n" % (error,))
    sys.stderr.write("asr_worker: warm-up %.2f s\n"
                     % (time.perf_counter() - warmup_started))
    model_name = short_model_name(REPO)
    sys.stdout.write(json.dumps({"ok": True, "backend": BACKEND, "model": model_name}) + "\n")
    sys.stdout.flush()

    stdin = sys.stdin.buffer
    stdout = sys.stdout
    while True:
        try:
            raw = read_frame(stdin, MAX_FRAME_BYTES)
        except ValueError as error:
            sys.stderr.write("asr_worker: %s\n" % error)
            sys.stderr.flush()
            stdout.write(json.dumps({
                "text": "",
                "error": "frame_too_large",
                "backend": BACKEND,
                "model": model_name,
            }, ensure_ascii=False) + "\n")
            stdout.flush()
            return 1
        if raw is None:
            return 0  # the server closed the pipe: exit quietly
        # a WebSocket client can send an empty/no-frame utterance; keep the
        # worker alive instead of dying on a numpy shape error.
        payload = {"text": "", "backend": BACKEND, "model": model_name}
        if not raw:
            pass
        else:
            try:
                pcm = np.frombuffer(raw, dtype="<f4")
                payload["duration_s"] = round(len(pcm) / float(SAMPLE_RATE), 3)
                spoken = say(pcm)
                if isinstance(spoken, tuple):
                    text_part, meta = spoken
                    payload["text"] = (text_part or "").strip()
                    if isinstance(meta, dict):
                        payload.update(meta)
                else:
                    payload["text"] = (spoken or "").strip()
            except Exception as error:  # never take the conversation down with us
                sys.stderr.write("asr_worker: %r\n" % (error,))
        stdout.write(json.dumps(payload, ensure_ascii=False) + "\n")
        stdout.flush()


if __name__ == "__main__":
    try:
        sys.exit(main())
    except BrokenPipeError:
        # The voice server went away during shutdown; stdout is a socket
        # nobody reads any more, not an error worth a traceback.
        sys.exit(0)
