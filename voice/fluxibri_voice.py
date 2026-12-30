"""The split voice chain: the model-free server behind the same client.

``python -m voice.fluxibri_voice`` listens on the socket the Swift client already
knows and answers it with *workers* instead of an end-to-end speech model:

    utterance  ->  ASR worker   (Pi 5, :8086, vosk de-0.21)
    text       ->  brain         (gate :8091 -> jetson:qwen3.5-4b, metered)
    answer     ->  TTS worker    (Pi 5, :8085, tiny-voca-de)  -> frames

Decision record: fluxibri_core/docs/decisions.md, "the voice chain splits"
(2026-12-01). Measured round trip of the parts: ear 0.78 s, brain 1.60 s,
mouth 0.11 s — 2.5 s end to end, every hop its own failure domain.

The client keeps everything it earned: the turn machine, the noise floors,
the word gate, the walkie-talkie endpointing. What it hears back is paced
frames at 48 kHz, which is all ``Message.frame`` ever promised.

Environment (defaults are the household as installed 2026-12-01):

    CHAIN_SOCKET         path of the unix socket   ($TMPDIR/voice.sock;
                         legacy name: HARU_SOCKET)
    GATE_URL             powergate base URL        (empty = standalone)
    FLUXIBRI_GATE_MODEL  voice alias in the gate   (voice:chain; legacy:
                         GATE_MODEL, HARU_GATE_MODEL)
    CHAIN_ASR            local | pi                (local: Parakeet on this
                         Mac's GPU, the Pi Vosk stays the per-turn fallback)
    ASR_URL              remote ASR worker         (runtime configuration)
    TTS_URL              TTS worker                (runtime configuration)
    CHAIN_TTS_PROFILES   managed economy and quality speech endpoints
    CHAT_URL             chat endpoint             (http://127.0.0.1:8091/v1/chat/completions)
    CHAIN_MODEL          baseline text route       (agent)
    CHAIN_VOICE          DE-F | DE-M               (DE-F)
    CHAIN_PERSONA        system prompt override    (default, short)
    FLUXIBRI_CORE        fluxibri checkout          (this repository; override
                                                   only for a split development setup)
    FLUXIBRI_MEMORY      shared memory dir         (<core>/tasks/memory)
    NOTES_DIR            note sandbox for edits    (~/.fluxibri/notes)
"""

from __future__ import annotations

import argparse
import array
from contextlib import contextmanager, nullcontext
import datetime as _datetime
import io
import json
import logging
import os
import queue
import re
import signal
import socket
import struct
import subprocess
import math
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
import wave
from pathlib import Path

from .gate import Grant
from . import observability as obs
from .turn_worker_process import (
    ATD_CHUNK_BYTES,
    SUPPORTED_BACKENDS as TURN_BACKENDS,
    TurnDetectorClient,
)
from fluxibri.answer_sources import SourceCollector, clean_sources, find_unbacked_work_claims, map_places
from fluxibri.asr_context import (
    apply_hotwords,
    asr_log_fields,
    asr_prompt_hint,
    load_hotwords,
    parse_asr_payload,
)
from fluxibri.memory_capsule import verify_capsule_integrity
from fluxibri.prompts import (
    compose_residual_turn_block,
    compose_voice_system_prompt,
    resolve_persona as _resolve_persona_prompt,
    source_answer_prompt,
    turn_instructions,
    voice_tools_prompt,
)
from fluxibri.calibration import load as load_calibration
from fluxibri import documents
from fluxibri.config import (
    DEFAULT_ASR_URL, DEFAULT_GATE_URL, DEFAULT_TTS_URL, DEFAULT_VOICE_MODEL, chat_url_for_gate,
)
from fluxibri.gate_http import (
    InflightPoller,
    extract_choice_text,
    fetch_cluster_summary,
    parse_surplus_header,
    parse_warm_header,
    suppress_thinking,
)
from fluxibri.model_output import has_tool_protocol
from fluxibri.network_profile import open_endpoint
from fluxibri.search_core import dated_opening_request, single_page_url
from fluxibri.openui import strip_openui_for_speech
from fluxibri.presentation import (
    clean_answer,
    format_answer_sources,
    is_short_draft,
    strip_model_thought_tags,
    summarize_tool_finding,
)
from fluxibri.i18n import active_household_locale, is_tool_error, wrap_tool_error
from fluxibri.ui_strings import fail, model_text, speak, t
from fluxibri.skills import for_turn as skills_for_turn
from fluxibri.task_profile import (SMALL_ROUTE, answer_map_allowed, intent_text, note_append_requested,
                                   plan_turn, rich_answer_requested, tool_prohibitions)
from fluxibri.tool_access import ToolAccess
from fluxibri.tool_catalog import WEB_READ_TOOLS
from fluxibri.tool_intent import ToolIntent
from fluxibri.tools import (
    VOICE_TOOL_NAMES, FluxibriToolbox, TOOL_SCHEMAS, get_json, with_source_instructions,
    default_memory_store as _memory_store, search_with_source, web_fetch,
)
from fluxibri.work_checkpoint import (
    DossierLengthError, checkpoint, confirm_step, dossier_limits, dossier_progress, remaining_steps,
    short_draft, work_prompt,
)
from fluxibri.work_recall import continuation_topic, generic_continuation, recall_work, research_followup, work_progress_requested

logger = logging.getLogger("fluxibri_voice")

FRAME_SAMPLES = 4800            # 100 ms at 48 kHz, what the client's clock wants
STEP_MS = 100.0
SEND_PACE = 0.025               # frames leave at 4x realtime: buffer-friendly
FINAL_MAX_TOKENS = 220          # one or two spoken sentences, no essay
TOOL_CALL_MAX_TOKENS = 96       # a tool call is JSON, not a preamble
VOICE_SEARCH_EXCERPT_CHARS = 900  # compact spoken-turn budget per read source
VOICE_SEARCH_MAX_SOURCES = 2    # cap Voice web_search reads to avoid prefill bloat
PROGRESS_TTS_TIMEOUT_S = 3.0
IN_RATE = 48000                 # the client speaks 48 kHz float32
ASR_RATE = 16000                # what Vosk wants to hear

AUDIO, START, PREPARE, UTTERANCE, INTERRUPT = 0x01, 0x02, 0x03, 0x04, 0x05
HELLO, FRAME, TEXT, ASSETS, ERROR, READY, TRANSCRIPT, GRANT_MSG, STATUS, ACTIVITY = (
    0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16, 0x17, 0x18, 0x19)
MAX_FRAME_BYTES = 8 * 1024 * 1024  # 8 MiB, matches voice/client/Shared/Connection.swift


def _spoken_length_unit(unit: str) -> str:
    """Format a dossier length unit in the active household language."""
    primary = active_household_locale().split("-", 1)[0]
    if primary == "de":
        return "Wörtern" if unit == "words" else "Zeichen"
    return "words" if unit == "words" else "characters"

TURN_BUFFER_MAX_SECONDS = 20.0
TURN_BUFFER_MAX_BYTES = int(TURN_BUFFER_MAX_SECONDS * ASR_RATE) * 2   # 640 KB @ 16 kHz Int16
TURN_PRE_ROLL_MAX_BYTES = int(2.0 * ASR_RATE) * 2                     # 64 KB pre-roll during playback
TURN_MIN_UTTERANCE_BYTES = ATD_CHUNK_BYTES                            # 320 ms min
TURN_COMMIT_DEDUP_WINDOW_S = 2.5
SMART_TURN_SPEECH_RMS = 0.008

CURRENT_DATE = _datetime.date.today()

# Loaded from prompts/ (with ~/.fluxibri/prompts/ override support); kept as
# module attributes for backwards compatibility while sessions resolve fresh
# prompts at runtime so date placeholders and file edits apply without restart.
DEFAULT_PERSONA = _resolve_persona_prompt(None, today=CURRENT_DATE)


def resolve_persona(value: str | None) -> str:
    """Resolve the configured persona ID via prompts/, preserving inline overrides."""
    return _resolve_persona_prompt(value)


PERSONA = resolve_persona(os.environ.get("CHAIN_PERSONA"))
PERSONA_TOOLS = voice_tools_prompt()


class WorkerError(Exception):
    pass


class ClientGone(Exception):
    """The listener left mid-sentence; the session ends, the turn dies,
    the process and the grant cleanup continue as if asked politely."""


class TurnInterrupted(Exception):
    """Barge-in or client INTERRUPT (0x05) cancelled playback or generation."""

    def __init__(self, reason: str = "atd_barge_in", *, partial_text: str = "",
                 first_audio: float | None = None, stage: str = "turn"):
        super().__init__(reason)
        self.reason = reason
        self.partial_text = partial_text
        self.first_audio = first_audio
        self.stage = stage


class TurnAudioBuffer:
    """Bounded rolling 16 kHz mono Int16 buffer (capped at 20 s to bound RAM)."""

    def __init__(self, max_bytes: int = TURN_BUFFER_MAX_BYTES,
                 speech_rms: float = SMART_TURN_SPEECH_RMS):
        self.max_bytes = max(ATD_CHUNK_BYTES, int(max_bytes))
        self.speech_rms = float(speech_rms)
        self._lock = threading.Lock()
        self._buf = bytearray()
        self._saw_speech = False
        self._quiet_chunks = 0

    @staticmethod
    def chunk_rms(chunk: bytes) -> float:
        usable = len(chunk) - (len(chunk) % 2)
        if usable <= 0:
            return 0.0
        samples = array.array("h")
        samples.frombytes(chunk[:usable])
        if not samples:
            return 0.0
        energy = 0.0
        for sample in samples:
            scaled = sample / 32768.0
            energy += scaled * scaled
        return math.sqrt(energy / len(samples))

    def append(self, chunk: bytes, *, max_bytes: int | None = None) -> int:
        if not chunk:
            return len(self)
        cap = self.max_bytes if max_bytes is None else max(2, min(self.max_bytes, int(max_bytes)))
        with self._lock:
            self._buf.extend(chunk)
            if len(self._buf) > cap:
                del self._buf[:-cap]
            return len(self._buf)

    def note_smart_turn_chunk(self, chunk: bytes) -> bool:
        """Append one 16 kHz Int16 chunk; return True on a short pause after speech."""
        rms = self.chunk_rms(chunk)
        with self._lock:
            self._buf.extend(chunk)
            if len(self._buf) > self.max_bytes:
                del self._buf[:-self.max_bytes]
            if rms >= self.speech_rms:
                self._saw_speech = True
                self._quiet_chunks = 0
                return False
            if self._saw_speech:
                self._quiet_chunks += 1
                return self._quiet_chunks >= 1
            return False

    def snapshot(self) -> bytes:
        with self._lock:
            return bytes(self._buf)

    def take_and_clear(self) -> bytes:
        with self._lock:
            data = bytes(self._buf)
            self._buf.clear()
            self._saw_speech = False
            self._quiet_chunks = 0
            return data

    def clear(self) -> None:
        with self._lock:
            self._buf.clear()
            self._saw_speech = False
            self._quiet_chunks = 0

    def __len__(self) -> int:
        with self._lock:
            return len(self._buf)


_BRAIN_BUSY = {
    "capacity": t("voice.brain_capacity.headline"),
    "power_busy": t("voice.brain_power_busy.headline"),
    "model_loading": t("voice.brain_loading.headline"),
}
_BRAIN_REPLY_FAILURES = {
    "context_window": ("brain_context_window", t("http.context_window")),
    "context_unavailable": ("brain_context_unavailable", t("http.context_unavailable")),
    "tool_protocol_output": (
        "brain_tool_protocol_output",
        t("voice.brain_tool_protocol_output.headline")),
    "output_limit": (
        "brain_output_limit",
        t("voice.brain_output_limit.headline")),
    "empty_assistant": (
        "brain_empty_answer",
        t("voice.brain_empty_answer.headline")),
}


def _brain_busy_message(error_type: str, status: int) -> str:
    return _BRAIN_BUSY.get(error_type, "") or (_BRAIN_BUSY["capacity"] if status == 429 else "")


class VoiceFailure(Exception):
    """A stage failed in a way the household can act on.

    ``code`` is stable for logs and automation. ``message`` is display copy.
    The technical detail stays in the log.
    """

    def __init__(self, code: str, message: str, *, stage: str,
                 detail: str = "", retryable: bool = False,
                 hint: str = ""):
        super().__init__(detail or message)
        self.code = code
        self.message = message
        self.stage = stage
        self.detail = detail or message
        self.retryable = retryable
        self.hint = hint

    def payload(self) -> dict:
        body = {"reason": self.stage, "stage": self.stage, "code": self.code,
                "message": self.message, "detail": self.detail,
                "retryable": self.retryable}
        if self.hint:
            body["hint"] = self.hint
        if self.code in ("power_revoked", "session_owner_unreachable"):
            body["spoken_message"] = speak("voice.power_session_ended")
        body.update(obs.context())
        return body


def _validate_voice_answer(text: str) -> None:
    if has_tool_protocol(text):
        code, message = _BRAIN_REPLY_FAILURES["tool_protocol_output"]
        raise VoiceFailure(
            code, message,
            stage="brain", detail="model returned tool protocol in answer text",
            retryable=True, hint=fail("voice", "brain_tool_protocol_output", "tip"))


def post_bytes(url: str, body: bytes, ctype: str, timeout: float) -> bytes:
    request = urllib.request.Request(url, data=body, headers={"content-type": ctype})
    with open_endpoint(request, timeout=timeout) as response:
        return response.read()


def pcm16_from_float32(raw: bytes) -> bytes:
    """Client audio (float32 mono) to the int16 both workers understand."""
    samples = array.array("f")
    samples.frombytes(raw[: len(raw) - len(raw) % 4])
    out = array.array("h")
    for value in samples:
        if value > 1.0:
            value = 1.0
        elif value < -1.0:
            value = -1.0
        out.append(int(value * 32767.0))
    return out.tobytes()


def wav_bytes(pcm: bytes, rate: int) -> bytes:
    buffer = io.BytesIO()
    with wave.open(buffer, "wb") as handle:
        handle.setnchannels(1)
        handle.setsampwidth(2)
        handle.setframerate(rate)
        handle.writeframes(pcm)
    return buffer.getvalue()


def wav_pcm16(raw: bytes) -> tuple[bytes, int]:
    with wave.open(io.BytesIO(raw), "rb") as handle:
        if handle.getnchannels() != 1 or handle.getsampwidth() != 2:
            raise WorkerError("TTS returned %dch/%d-bit, expected mono 16-bit"
                              % (handle.getnchannels(), handle.getsampwidth() * 8))
        return handle.readframes(handle.getnframes()), handle.getframerate()


def downsample_int16(pcm: bytes, src_rate: int, dst_rate: int) -> bytes:
    """Boxcar decimation, integer ratio exact (48k -> 16k = average of 3).

    Vosk answers an honest 48k feed with silence (measured 2026-12-01:
    same clip, 24k -> text, 48k -> ""); its native 16 kHz works best, so
    the client's audio is brought down to what the ear was trained on.
    """
    if src_rate % dst_rate:
        raise WorkerError("boxcar needs an integer ratio, got %d -> %d" % (src_rate, dst_rate))
    step = src_rate // dst_rate
    src = array.array("h")
    src.frombytes(pcm)
    out = array.array("h")
    for start in range(0, len(src) - step + 1, step):
        total = 0
        for offset in range(step):
            total += src[start + offset]
        out.append(total // step)
    return out.tobytes()


def _half_sample_kernel(radius: int) -> tuple[float, ...]:
    # One side of a symmetric Blackman-windowed sinc. Normalize both halves
    # together so inserting samples preserves a constant input level.
    weights = []
    for tap in range(radius):
        x = tap + 0.5
        window = 0.42 + 0.5 * math.cos(math.pi * x / radius) + 0.08 * math.cos(2 * math.pi * x / radius)
        weights.append((-1) ** tap * window / (math.pi * x))
    scale = 2 * sum(weights)
    return tuple(weight / scale for weight in weights)


_TTS_HALF_SAMPLE_KERNEL = _half_sample_kernel(8)


def resample_to_48k(pcm: bytes, rate: int) -> bytes:
    """Convert PCM16 to the client's 48 kHz mono float32 format.

    Matching sample rates still require a sample-format conversion. For
    the common 24 kHz worker rate, interpolate half samples with a short
    low-pass filter to suppress spectral images above 12 kHz.
    """
    src = array.array("h")
    src.frombytes(pcm)
    if not src:
        return b""
    scale = 32768.0
    if rate == IN_RATE:
        return array.array("f", (sample / scale for sample in src)).tobytes()
    if rate * 2 == IN_RATE:
        radius = len(_TTS_HALF_SAMPLE_KERNEL)
        padded = [src[0]] * (radius - 1) + list(src) + [src[-1]] * radius
        weights = tuple(enumerate(weight / scale for weight in _TTS_HALF_SAMPLE_KERNEL))
        dst = array.array("f")
        for center, sample in enumerate(src, radius - 1):
            dst.append(sample / scale)
            between = sum((padded[center - offset] + padded[center + offset + 1]) * weight
                          for offset, weight in weights)
            dst.append(max(-1.0, min(1.0, between)))
        return dst.tobytes()
    # position walks the SOURCE (seconds x src rate), never the destination:
    # an inverted factor once made every second half of an answer pure DC
    count = int(len(src) * IN_RATE / rate)
    dst = array.array("f")
    for index in range(count):
        position = index * rate / IN_RATE
        left = min(int(position), len(src) - 1)
        right = min(left + 1, len(src) - 1)
        weight = position - left
        dst.append((src[left] * (1.0 - weight) + src[right] * weight) / scale)
    return dst.tobytes()


class LocalEar:
    """Parakeet on this machine's GPU, in the worker process the upstream server uses.

    The protocol is the worker's own: u32 LE byte length, then that many
    float32 mono samples at 48 kHz, and one JSON line back. The deadline is
    the 2026-12-01 lesson (ASR deadline, not nurse): a starving worker is
    killed, the turn falls back to the Pi, the conversation lives.
    """

    LOAD_SECONDS = 60.0         # model load + warm-up before {"ok": true}

    # A failed local start must not spend the same load timeout on every
    # turn. The Pi is the working ear; retry the local one only after a
    # cooldown so one bad boot does not tax the whole conversation.
    RETRY_SECONDS = 60.0
    MAX_CONSECUTIVE_CRASHES = 2

    def __init__(self, timeout: float = 10.0):
        self.timeout = timeout
        self.proc = None
        self.dead = False
        self.retry_at = 0.0
        self.backend = ""
        self.model = ""
        self.last_meta = {}
        self._lock = threading.Lock()
        self._consecutive_crashes = 0

    def _line(self, seconds: float) -> dict | None:
        proc = self.proc
        if proc is None or proc.stdout is None:
            return None
        answer = {}

        def read():
            try:
                line = proc.stdout.readline()
                answer["obj"] = json.loads(line) if line else None
            except (ValueError, OSError):
                answer["obj"] = None

        reader = threading.Thread(target=read, daemon=True)
        reader.start()
        reader.join(seconds)
        if reader.is_alive():
            return None          # caller kills: the read thread dies with the pipe
        return answer.get("obj")

    def _ensure(self) -> bool:
        with self._lock:
            return self._ensure_locked()

    def _ensure_locked(self) -> bool:
        if self.dead:
            return False
        if self.proc is not None:
            if self.proc.poll() is None:
                return True
            self._kill_locked()
        if time.monotonic() < self.retry_at:
            return False
        try:
            self.proc = subprocess.Popen(
                [sys.executable, "-m", "voice.asr_worker_process"],
                stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                # Ctrl+C in the foreground launcher must not traceback through
                # the worker's pipes; the parent's exit closes them anyway
                # (field log 2026-12-02: KeyboardInterrupt dump in the session log)
                start_new_session=True)
        except OSError as error:
            obs.warning(logger, "asr.local_start_failed",
                        "local ASR cannot start; using Pi",
                        error=repr(error), retry_in_s=self.RETRY_SECONDS)
            self.retry_at = time.monotonic() + self.RETRY_SECONDS
            return False
        started = time.monotonic()
        ready = self._line(self.LOAD_SECONDS)
        if ready is None:
            obs.warning(logger, "asr.local_load_timeout",
                        "local ASR did not load; using Pi",
                        timeout_s=self.LOAD_SECONDS,
                        duration_ms=round((time.monotonic() - started) * 1000),
                        retry_in_s=self.RETRY_SECONDS)
            self._kill_locked()
            self.retry_at = time.monotonic() + self.RETRY_SECONDS
            return False
        if isinstance(ready, dict):
            if isinstance(ready.get("backend"), str) and ready["backend"].strip():
                self.backend = ready["backend"].strip()[:64]
            if isinstance(ready.get("model"), str) and ready["model"].strip():
                self.model = ready["model"].strip()[:120]
        obs.info(logger, "asr.local_ready", "local ASR worker ready",
                 duration_ms=round((time.monotonic() - started) * 1000),
                 pid=getattr(self.proc, "pid", None))
        self.retry_at = 0.0
        return True

    def _kill(self) -> None:
        with self._lock:
            self._kill_locked()

    def _kill_locked(self) -> None:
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
                proc.wait(timeout=1.0)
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

    def close(self) -> None:
        with self._lock:
            self.dead = True
            self._kill_locked()

    def transcribe(self, float_bytes: bytes) -> str | None:
        """None means: no words from this ear this turn — caller decides."""
        if len(float_bytes) > MAX_FRAME_BYTES:
            obs.warning(logger, "asr.local_oversized_audio",
                        "utterance exceeds local ASR frame limit; using Pi",
                        bytes=len(float_bytes), max_bytes=MAX_FRAME_BYTES)
            return None
        with self._lock:
            self.last_meta = {}
            if self.dead:
                return None
            obj = None
            for attempt in range(2):
                if not self._ensure_locked():
                    return None
                try:
                    self.proc.stdin.write(struct.pack("<I", len(float_bytes)) + float_bytes)
                    self.proc.stdin.flush()
                except OSError as error:
                    self._kill_locked()
                    if attempt == 0:
                        continue
                    self._consecutive_crashes += 1
                    self.retry_at = time.monotonic() + self.RETRY_SECONDS
                    if self._consecutive_crashes >= self.MAX_CONSECUTIVE_CRASHES:
                        self.dead = True
                    obs.warning(logger, "asr.local_write_failed",
                                "local ASR worker crashed repeatedly; using Pi",
                                error=repr(error),
                                retry_in_s=self.RETRY_SECONDS,
                                dead=self.dead)
                    return None
                obj = self._line(self.timeout)
                if obj is None:
                    obs.warning(logger, "asr.local_timeout",
                                "local ASR exceeded deadline; turn goes to Pi",
                                timeout_s=self.timeout,
                                retry_in_s=self.RETRY_SECONDS)
                    self._kill_locked()
                    self.retry_at = time.monotonic() + self.RETRY_SECONDS
                    return None
                break
            if obj is None:
                return None
            self._consecutive_crashes = 0
            if obj.get("error"):
                obs.warning(logger, "asr.local_worker_error",
                            "local ASR worker returned an error",
                            error=obj.get("error"))
            text, meta = parse_asr_payload(obj)
            if isinstance(obj.get("backend"), str) and obj["backend"].strip():
                meta["backend"] = obj["backend"].strip()[:64]
                self.backend = meta["backend"]
            elif self.backend:
                meta["backend"] = self.backend
            if isinstance(obj.get("model"), str) and obj["model"].strip():
                meta["model"] = obj["model"].strip()[:120]
                self.model = meta["model"]
            elif self.model:
                meta["model"] = self.model
            self.last_meta = meta
            return text


class ChainServer(ToolIntent):
    """One client at a time, like the model server was.

    A session-service started runtime receives the already acquired lease via
    ``CHAIN_EXTERNAL_GRANT_ID``.  Standalone development keeps the historical
    ``GATE_URL`` behaviour.  In both cases the grant object is only the lease
    handle: policy remains in Powergate.
    """

    def __init__(self, path: str, *, turn_detector: str | None = None,
                 turn_model_dir: str | None = None):
        self.path = path
        self.active_grant = None
        self.external_grant = bool(os.environ.get("CHAIN_EXTERNAL_GRANT_ID"))
        self.external_session_id = os.environ.get("FLUXIBRI_SESSION_ID", "")
        self.legacy_grant = self.external_session_id == ""
        self.control_socket = os.environ.get("FLUXIBRI_CONTROL_SOCKET", "")
        self.session_service_grant_id = os.environ.get("CHAIN_EXTERNAL_GRANT_ID", "")
        self.session_id = ""
        self.current_turn_id = ""
        self._client_started = False
        self.turn_count = 0
        # placement follows measurement, not wish (docs/decisions.md, 2026-12-01):
        # the Mac's GPU wins the ear when it is actually free; while it is
        # swap-bound the Pi ear is equal or better, and the fallback covers
        # both worlds without a config change mid-conversation.
        self.asr_mode = os.environ.get("CHAIN_ASR", "local").strip().lower()
        if self.asr_mode == "auto":
            self.asr_mode = "local"
        self.ear = LocalEar()
        self.asr_url = os.environ.get("ASR_URL", DEFAULT_ASR_URL)
        self.tts_url = os.environ.get("TTS_URL", DEFAULT_TTS_URL)
        self.tts_profiles = json.loads(os.environ.get("CHAIN_TTS_PROFILES", "{}"))
        self.tts_tier = "economy" if self.tts_profiles else "standard"
        self.turn_tts_voice = None
        self._worker_models: dict[str, str] = {}
        self.gate_url = os.environ.get("GATE_URL", "").rstrip("/")
        self.chat_url = os.environ.get("CHAT_URL", chat_url_for_gate(self.gate_url or DEFAULT_GATE_URL))
        self.model = os.environ.get("CHAIN_MODEL", DEFAULT_VOICE_MODEL)
        self.voice = os.environ.get("CHAIN_VOICE", "DE-F")
        self.lock = __import__("threading").Lock()
        self.notes_dir = os.environ.get(
            "NOTES_DIR", os.path.expanduser("~/.fluxibri/notes"))
        self.grant_seconds = 0
        self._memory = None
        self._capsule_rev = ""
        self._capsule_carrier = ""
        # One executor for voice and text: schemas and dispatch live in
        # fluxibri/tools.py; voice injects its own search, fetch and gate
        # helpers so measured voice behavior stays behind the same catalog.
        self.toolbox = FluxibriToolbox(
            gate_url=self.gate_url,
            notes_dir=self.notes_dir,
            memory_factory=self._memory_for_tools,
            control_socket_fn=lambda: getattr(self, "control_socket", ""),
            include_private=False,
            model=self.model,
            source_label="voice",
            grant_seconds_fn=lambda: self.grant_seconds,
            # Lambdas resolve the module globals at call time, so patching
            # chain.web_fetch / chain.get_json keeps working in tests.
            search_with_source_fn=lambda query, n, **kwargs: search_with_source(
                query, n, logger_obj=logger,
                excerpt_chars=VOICE_SEARCH_EXCERPT_CHARS,
                max_sources=VOICE_SEARCH_MAX_SOURCES,
                **kwargs),
            web_fetch_fn=lambda url, **kwargs: web_fetch(url, **kwargs),
            get_json_fn=lambda url, timeout: get_json(url, timeout),
            logger_obj=logger,
        )
        self.history = []          # (user, assistant) pairs of THIS session
        # Composing the system prompt renders the date and time, so a per-turn
        # call would change the prompt prefix every minute and throw away the
        # model server's prefix cache. One prompt per session and variant.
        self._prompt_cache = {}
        self._inherited_context = ""
        self._required_tool = ""   # the route's hard demand for this turn
        self._current_heard = ""
        self._direct_fetch_url = ""
        self._tool_access = ToolAccess(frozenset(VOICE_TOOL_NAMES), frozenset())
        self._private_tool_history = False
        self._turn_tools = []      # what actually ran, for the log
        self.harness = os.environ.get("CHAIN_HARNESS", "pi").strip().lower()
        if self.harness not in ("pi", "chat"):
            raise ValueError("CHAIN_HARNESS must be 'pi' or 'chat'")
        self.pi_session = None
        self.pi_tool_bridge = None
        self._pi_lock = threading.RLock()
        self._successful_tools = set()
        self.work_checkpoint = None
        self._work_choices = []
        self._pending_note_receipt = None
        self._tool_lock = threading.Lock()
        self._active_work_turn = ""
        self._finished_work_turn = ""
        self._simulated_power = False
        self.active_grant = None   # what a SIGTERM still owes the gate
        self._last_answered = None  # (transcript, monotonic) for the echo window
        # Optional local CPU turn detector (default "dsp", strictly opt-in).
        raw_detector = (
            os.environ.get("FLUXIBRI_TURN_DETECTOR", "dsp")
            if turn_detector is None else turn_detector
        )
        configured_detector = str(raw_detector or "dsp").strip().lower() or "dsp"
        if configured_detector not in ("dsp", *TURN_BACKENDS):
            obs.warning(logger, "turn.fallback",
                        "unknown turn detector configured; falling back to dsp",
                        backend=configured_detector, reason="unknown_backend",
                        fallback="dsp")
            configured_detector = "dsp"
        self.turn_detector_name = configured_detector
        self.active_turn_detector = configured_detector
        self.turn_model_dir = str(
            os.environ.get("FLUXIBRI_TURN_MODEL_DIR", "")
            if turn_model_dir is None else turn_model_dir
        ).strip()
        self.audio_aec = os.environ.get("FLUXIBRI_AUDIO_AEC", "").strip().lower() in ("1", "true", "yes")
        self.turn_client: TurnDetectorClient | None = None
        self._turn_buffer = TurnAudioBuffer(max_bytes=TURN_BUFFER_MAX_BYTES)
        self._last_turn_commit_at = 0.0
        self._saw_post_commit_audio = False
        self._cancel_event = threading.Event()
        self._cancel_reason = ""
        self._turn_active = False
        self._queued_turns = 0
        self._queued_turns_lock = threading.Lock()
        self._assistant_playing = False
        self._turn_interrupted = False
        self._tool_write_lock = threading.Lock()
        self._tool_write_in_progress = 0
        self._pending_cancel_reason = ""

    # -- framing ----------------------------------------------------------
    def send(self, conn: socket.socket, kind: int, payload: bytes) -> None:
        header = struct.pack("<BI", kind, len(payload))
        with self.lock:
            try:
                conn.sendall(header + payload)
            except OSError:
                raise           # writer's caller decides; never spin into the void

    def send_json(self, conn, kind, obj) -> None:
        self.send(conn, kind, json.dumps(obj).encode("utf-8"))

    def send_status(self, conn, stage: str, **fields) -> None:
        """A short, language-neutral progress note for the client.

        The stage is a code (``thinking``, ``tool``, ``speaking``, ``done``);
        the client owns the wording. A status write is cosmetic: a broken
        socket must never turn a working answer into a failed turn.
        """
        try:
            self.send_json(conn, STATUS, {"stage": stage, **fields})
        except OSError:
            pass

    def send_activity(self, conn, **fields) -> None:
        """Sidecar telemetry (active route, intermediate findings) without changing stage."""
        if conn is None or not fields:
            return
        try:
            self.send_json(conn, ACTIVITY, fields)
        except OSError:
            pass

    def _emit_cluster_snapshot(self, conn) -> None:
        """Emit one passive Powergate cluster summary, failing silently if unreachable."""
        if conn is None or not self.gate_url:
            return
        summary = fetch_cluster_summary(self.gate_url, timeout=0.6)
        if summary is not None:
            self.send_activity(conn, **summary)

    def _forward_poller_event(self, conn, event: dict) -> None:
        if conn is None or not isinstance(event, dict):
            return
        kind = event.get("kind")
        if kind in ("cluster", "route"):
            self.send_activity(conn, **event)
        elif kind == "stage":
            self.send_activity(
                conn,
                kind="stage",
                stage=str(event.get("stage") or ""),
                detail=str(event.get("detail") or event.get("label") or ""),
            )
        elif kind == "finding":
            text = str(event.get("text") or event.get("finding") or event.get("summary") or "")
            if text:
                self.send_activity(
                    conn,
                    kind="finding",
                    tool=str(event.get("tool") or ""),
                    text=text,
                    finding=text,
                )

    def _inflight_poller(self, conn):
        if conn is None or not self.gate_url:
            return nullcontext()
        return InflightPoller(
            self.gate_url,
            emit=lambda event: self._forward_poller_event(conn, event),
            interval_s=0.7,
        )

    def _emit_response_route(
        self,
        conn,
        *,
        channel: str,
        model: str,
        tier: str,
        warm: bool | None,
        surplus_w: float | None,
        tokens: int | None,
        pool: str = "",
    ) -> None:
        """Emit route telemetry from response headers without clobbering poller fields."""
        payload = {
            "kind": "route",
            "channel": channel,
            "model": model,
            "tier": tier,
            "surplus_w": surplus_w,
            "phase": "generating",
            "tokens": tokens,
        }
        if pool:
            payload["pool"] = pool
        if warm is not None:
            payload["warm"] = warm
        self.send_activity(conn, **payload)

    def _resolve_worker_model(self, kind: str, url: str) -> str:
        """Read cached worker model metadata from ``/health`` (never hardcoded)."""
        target = str(url or "").strip()
        cached = self._worker_models.get(target)
        if cached:
            return cached
        cached_kind = self._worker_models.get(kind)
        if cached_kind:
            return cached_kind
        if not target:
            return ""
        model = ""
        try:
            parsed = urllib.parse.urlsplit(target)
            if parsed.scheme in ("http", "https") and parsed.netloc:
                health_url = urllib.parse.urlunsplit(
                    (parsed.scheme, parsed.netloc, "/health", "", "")
                )
                with open_endpoint(health_url, timeout=0.4) as response:
                    if getattr(response, "status", 200) == 200:
                        data = json.loads(response.read(8192).decode("utf-8", "replace"))
                        if isinstance(data, dict) and isinstance(data.get("model"), str):
                            model = data["model"].strip()[:120]
        except Exception as error:
            obs.debug(logger, "worker.model_probe_failed",
                      "worker /health model lookup failed; will retry later",
                      kind=kind, url=target, error=repr(error))
            model = ""
        if model:
            self._worker_models[target] = model
        return model

    def send_interrupt(self, conn, reason: str = "atd_barge_in") -> None:
        """Send INTERRUPT (0x05) to flush client TTS playback immediately."""
        if conn is None:
            return
        try:
            self.send_json(conn, INTERRUPT, {"reason": reason})
        except OSError:
            pass

    @contextmanager
    def _protect_tool_write(self, tool_name: str = ""):
        """Never abort mid-write during durable tool execution (AGENTS.md Rule 10)."""
        with self._tool_write_lock:
            self._tool_write_in_progress += 1
        try:
            yield
        finally:
            deferred_reason = ""
            with self._tool_write_lock:
                self._tool_write_in_progress = max(0, self._tool_write_in_progress - 1)
                if self._tool_write_in_progress == 0 and self._pending_cancel_reason:
                    deferred_reason = self._pending_cancel_reason
                    self._pending_cancel_reason = ""
            if deferred_reason:
                obs.info(logger, "turn.interrupt_honored_after_tool",
                         "honoring deferred cancellation after protected tool write",
                         tool=tool_name or None, reason=deferred_reason,
                         backend=self.active_turn_detector)
                self._abort_pi_session()

    def _abort_pi_session(self) -> None:
        with self._pi_lock:
            session = getattr(self, "pi_session", None)
        if session is None:
            return
        abort_fn = getattr(session, "abort", None)
        if callable(abort_fn):
            try:
                abort_fn()
            except Exception as error:
                obs.warning(logger, "pi.abort_failed",
                            "Pi abort command failed", error=repr(error))

    def request_interrupt(self, conn, *, reason: str = "atd_barge_in",
                          notify_client: bool = False) -> bool:
        """Request safe turn cancellation; defer Pi abort while a tool write is active."""
        if notify_client and conn is not None:
            self.send_interrupt(conn, reason=reason)
        self._cancel_reason = reason
        self._cancel_event.set()
        with self._tool_write_lock:
            protected = self._tool_write_in_progress > 0
            if protected:
                self._pending_cancel_reason = reason
        if protected:
            obs.info(logger, "turn.interrupt_deferred",
                     "cancellation deferred until active tool write finishes",
                     reason=reason, backend=self.active_turn_detector)
            return False
        obs.info(logger, "turn.interrupt_requested",
                 "turn cancellation requested",
                 reason=reason, backend=self.active_turn_detector)
        self._abort_pi_session()
        return True

    def _fallback_turn_detector(self, reason: str) -> None:
        previous = self.active_turn_detector
        self.active_turn_detector = "dsp"
        self._turn_buffer.clear()
        client, self.turn_client = self.turn_client, None
        if client is not None:
            try:
                client.close()
            except Exception:
                pass
        if previous != "dsp":
            obs.warning(logger, "turn.fallback",
                        "turn detector unavailable; falling back to dsp",
                        backend=previous, reason=reason, fallback="dsp")

    def _ensure_turn_detector(self) -> bool:
        if self.active_turn_detector == "dsp":
            return False
        if self.turn_client is None:
            self.turn_client = TurnDetectorClient(
                self.active_turn_detector,
                self.turn_model_dir,
            )
        if not self.turn_client.ensure():
            reason = getattr(self.turn_client, "fallback_reason", "") or "worker_unavailable"
            self._fallback_turn_detector(reason)
            return False
        self.turn_client.reset()
        obs.info(logger, "turn.ready", "local turn detector ready",
                 backend=self.active_turn_detector, aec=self.audio_aec)
        return True

    def _parse_interrupt_reason(self, payload: bytes) -> str:
        if not payload:
            return "client_interrupt"
        try:
            obj = json.loads(payload.decode("utf-8"))
            if isinstance(obj, dict) and isinstance(obj.get("reason"), str) and obj["reason"].strip():
                return obj["reason"].strip()[:64]
        except (UnicodeDecodeError, ValueError):
            pass
        return "client_interrupt"

    def _turn_busy(self) -> bool:
        with self._queued_turns_lock:
            return self._turn_active or self._queued_turns > 0

    def _enqueue_turn(self, turn_queue: "queue.Queue", raw_audio: bytes) -> bool:
        with self._queued_turns_lock:
            self._queued_turns += 1
            self._turn_active = True
        try:
            turn_queue.put_nowait(("utterance", raw_audio))
            return True
        except queue.Full:
            with self._queued_turns_lock:
                self._queued_turns = max(0, self._queued_turns - 1)
                if self._queued_turns == 0:
                    self._turn_active = False
            obs.warning(logger, "turn.queue_full",
                        "turn queue full; dropping utterance to keep reader responsive",
                        backend=self.active_turn_detector)
            return False

    def _dispatch_turn_commit(self, conn, turn_queue: "queue.Queue",
                              *, latency_ms: float | None = None,
                              probability: float | None = None) -> bool:
        pcm16 = self._turn_buffer.take_and_clear()
        if len(pcm16) < TURN_MIN_UTTERANCE_BYTES:
            return False
        if turn_queue.full():
            obs.warning(logger, "turn.queue_full",
                        "turn queue full; dropping committed turn to keep reader responsive",
                        backend=self.active_turn_detector)
            return False
        self._last_turn_commit_at = time.monotonic()
        self._saw_post_commit_audio = False
        self.send_status(conn, "turn_commit", state="turn_commit")
        fields = {
            "backend": self.active_turn_detector,
            "action": "commit_turn",
            "audio_seconds": round(len(pcm16) / 2.0 / float(ASR_RATE), 3),
        }
        if latency_ms is not None:
            fields["latency_ms"] = latency_ms
        if probability is not None:
            fields["probability"] = probability
        obs.info(logger, "turn.action", "turn detector committed utterance", **fields)
        float48 = resample_to_48k(pcm16, ASR_RATE)
        return self._enqueue_turn(turn_queue, float48)

    def _is_duplicate_utterance(self, now_mono: float) -> bool:
        if self._last_turn_commit_at <= 0.0:
            return False
        elapsed = now_mono - self._last_turn_commit_at
        if elapsed < TURN_COMMIT_DEDUP_WINDOW_S and not self._saw_post_commit_audio:
            return True
        return False

    def _handle_turn_audio(self, conn, payload: bytes, turn_queue: "queue.Queue") -> None:
        backend = self.active_turn_detector
        if backend == "dsp" or self.turn_client is None:
            return
        if not payload or (len(payload) % 2) != 0:
            return
        if backend == "atd_nano":
            if len(payload) != ATD_CHUNK_BYTES:
                obs.debug(logger, "turn.chunk_skipped",
                          "ignoring non-320ms audio chunk for atd_nano",
                          backend=backend, bytes=len(payload))
                return
            playing = self._assistant_playing
            busy = self._turn_busy()
            if playing or busy:
                self._turn_buffer.append(payload, max_bytes=TURN_PRE_ROLL_MAX_BYTES)
            else:
                self._turn_buffer.append(payload, max_bytes=TURN_BUFFER_MAX_BYTES)
                if (self._last_turn_commit_at > 0.0
                        and TurnAudioBuffer.chunk_rms(payload) >= SMART_TURN_SPEECH_RMS):
                    self._saw_post_commit_audio = True
            reply = self.turn_client.step(payload, assistant_playing=playing)
            if not isinstance(reply, dict) or not reply.get("ok"):
                if getattr(self.turn_client, "fallback_active", False):
                    self._fallback_turn_detector(
                        getattr(self.turn_client, "fallback_reason", "") or "worker_failed"
                    )
                return
            obs.debug(logger, "turn.step", "ATD-Nano chunk evaluated",
                      backend=backend, latency_ms=reply.get("latency_ms"),
                      action=("stop_playback" if reply.get("stop_playback")
                              else ("commit_turn" if reply.get("commit_turn") else "hold")),
                      assistant_playing=playing)
            if reply.get("stop_playback") and (playing or busy):
                obs.info(logger, "turn.action", "ATD-Nano triggered barge-in",
                         backend=backend, action="stop_playback",
                         latency_ms=reply.get("latency_ms"))
                self.request_interrupt(conn, reason="atd_barge_in", notify_client=True)
            elif reply.get("commit_turn") and not playing and not busy:
                self._dispatch_turn_commit(conn, turn_queue, latency_ms=reply.get("latency_ms"))
            return

        if backend == "smart_turn_v3":
            if self._assistant_playing or self._turn_busy():
                return
            if (self._last_turn_commit_at > 0.0
                    and TurnAudioBuffer.chunk_rms(payload) >= SMART_TURN_SPEECH_RMS):
                self._saw_post_commit_audio = True
            should_check = self._turn_buffer.note_smart_turn_chunk(payload)
            if not should_check:
                return
            reply = self.turn_client.check_eot(self._turn_buffer.snapshot())
            if not isinstance(reply, dict) or not reply.get("ok"):
                if getattr(self.turn_client, "fallback_active", False):
                    self._fallback_turn_detector(
                        getattr(self.turn_client, "fallback_reason", "") or "worker_failed"
                    )
                return
            obs.debug(logger, "turn.check_eot", "Smart Turn v3 pause checked",
                      backend=backend, latency_ms=reply.get("latency_ms"),
                      probability=reply.get("probability"),
                      action="commit_turn" if reply.get("commit_turn") else "hold")
            if reply.get("commit_turn"):
                self._dispatch_turn_commit(
                    conn, turn_queue,
                    latency_ms=reply.get("latency_ms"),
                    probability=reply.get("probability"),
                )

    def send_failure(self, conn, failure: VoiceFailure,
                     event_name: str = "client.error", **fields) -> None:
        """Tell the client what broke, with a stable code and a next step."""
        obs.error(logger, event_name, failure.message,
                  code=failure.code, stage=failure.stage,
                  detail=failure.detail, retryable=failure.retryable, **fields)
        self.send_json(conn, ERROR, failure.payload())

    def _record_turn_failure(self, turn: str, failure: VoiceFailure) -> None:
        if not self._managed_work():
            return
        work = self.work_checkpoint if self._finished_work_turn == turn else None
        try:
            self._call_session_work("session.turn_failed", turn=turn,
                                    failure=failure.payload(),
                                    work_id=work["id"] if work else "")
        except VoiceFailure as error:
            obs.warning(logger, "session_owner.event_failed",
                        "turn failure could not be saved", error=error.detail)

    @staticmethod
    def _recv_exact(conn: socket.socket, count: int) -> bytes:
        chunks = []
        while count:
            data = conn.recv(count)
            if not data:
                raise ConnectionError("client closed")
            chunks.append(data)
            count -= len(data)
        return b"".join(chunks)

    def read_message(self, conn) -> tuple[int, bytes] | None:
        try:
            header = self._recv_exact(conn, 5)
            kind, length = struct.unpack("<BI", header)
            if length > MAX_FRAME_BYTES:
                obs.warning(logger, "protocol.oversized_frame",
                            "rejecting oversized IPC frame",
                            kind=kind, length=length, max_bytes=MAX_FRAME_BYTES)
                if hasattr(conn, "shutdown"):
                    try:
                        conn.shutdown(socket.SHUT_RDWR)
                    except OSError:
                        pass
                return None
            return kind, self._recv_exact(conn, length)
        except (ConnectionError, OSError):
            # A reset/refused socket is a disconnect, not a server failure.
            # The session loop must reach its grant cleanup for this.
            return None

    def renew_session_service(self, activity: str) -> dict:
        """Ask the session owner to renew the grant; fail closed on all errors."""
        if not self.external_grant:
            return {"power": "standalone"}
        if not self.control_socket:
            return {"power": "unavailable", "reason": "missing control socket"}
        try:
            from fluxibri.api import ControlClient
            client = ControlClient(Path(self.control_socket), timeout=8.0)
            if activity == "turn_started":
                return client.call("session.renew",
                                   session_id=self.external_session_id)
            client.call("session.activity", session_id=self.external_session_id,
                        activity=activity)
            return client.call("session.get",
                               session_id=self.external_session_id)
        except Exception as error:
            obs.error(logger, "session_owner.unreachable",
                      "session owner did not renew the voice lease",
                      error=repr(error), activity=activity)
            return {"lifecycle": "failed", "power": "revoked",
                    "failure": {"code": "session_owner_unreachable",
                                "detail": repr(error)}}

    def _load_capsule(self) -> tuple[str, str]:
        """Fetch the shared household Context Capsule once per session from sessiond."""
        control_sock = getattr(self, "control_socket", "")
        if not control_sock:
            return self._capsule_rev, self._capsule_carrier
        try:
            from fluxibri.api import ControlClient

            capsule = ControlClient(Path(control_sock), timeout=2.0).call(
                "capsule.get",
                scope="household",
                include_private=False,
            )
        except Exception as error:
            obs.warning(logger, "capsule.load_failed",
                        "shared context capsule unavailable; continuing without capsule",
                        error=repr(error))
            return self._capsule_rev, self._capsule_carrier
        if not isinstance(capsule, dict) or not verify_capsule_integrity(capsule):
            obs.warning(logger, "capsule.integrity_failed",
                        "shared context capsule failed integrity check; ignoring")
            return self._capsule_rev, self._capsule_carrier
        new_rev = str(capsule.get("capsule_rev") or "")
        carrier = str(capsule.get("carrier_text") or "") if capsule.get("carrier_fact_ids") else ""
        if new_rev != self._capsule_rev or carrier != self._capsule_carrier:
            self._capsule_rev = new_rev
            self._capsule_carrier = carrier
        return self._capsule_rev, self._capsule_carrier

    def on_memory_changed(self, event: dict) -> None:
        """Refresh the cached Carrier capsule when sessiond broadcasts ``memory.changed``."""
        if not isinstance(event, dict):
            return
        new_rev = str(event.get("capsule_rev") or "")
        if new_rev and new_rev == self._capsule_rev:
            return
        self._load_capsule()

    def _system_prompt(self, pi_guard: bool = False) -> str:
        """The session's Carrier system prompt, keyed by ``(pi_guard, capsule_rev)``.

        Strictly clock-free so recomposing per turn never invalidates the
        model server's KV prefix cache (docs/models.md, prompt-cache lever).
        """
        key = (bool(pi_guard), self._capsule_rev)
        if key not in self._prompt_cache:
            prompt = compose_voice_system_prompt(
                os.environ.get("CHAIN_PERSONA"), include_pi_guard=bool(pi_guard))
            try:
                from fluxibri.edgeever_bridge import workspace_system_note
                ws_note = workspace_system_note()
            except Exception:
                ws_note = ""
            if ws_note:
                prompt += "\n\n" + ws_note
            if self._capsule_carrier:
                prompt += "\n\n" + self._capsule_carrier
            if self._inherited_context:
                prompt += "\n\n" + model_text("conversation.grounding") + "\n" + self._inherited_context
            self._prompt_cache[key] = prompt
        return self._prompt_cache[key]

    def _load_session_history(self) -> list:
        """Reload the durable turn record the session owner kept.

        Only a sessiond-owned runtime has records; standalone development
        starts empty.  A failed read is a warning, not a dead conversation:
        the live session can still serve, it just cannot remember earlier ones.
        """
        self._inherited_context = ""
        if not (self.external_grant and not self.legacy_grant
                and self.control_socket):
            return []
        try:
            from fluxibri.api import ControlClient
            client = ControlClient(Path(self.control_socket), timeout=5.0)
            record = client.call("session.history", session_id=self.external_session_id)
        except Exception as error:
            obs.warning(logger, "session_owner.history_failed",
                        "conversation history could not be loaded",
                        error=repr(error))
            return []
        if record.get("context_session"):
            from fluxibri.api import ApiError
            from harness.conversation import conversation_block
            from harness.memory_depth import LEAN

            try:
                inherited = client.call("session.context", session_id=self.external_session_id,
                                        inherited_only=True)
                self._inherited_context = conversation_block(inherited.get("turns", ()), LEAN.budget_tokens)
            except (ApiError, OSError) as error:
                obs.warning(logger, "session_owner.context_failed",
                            "inherited context could not be loaded", error=repr(error))
        history = []
        self.work_checkpoint = checkpoint(record.get("work_checkpoint"))
        completed = [turn for turn in record.get("turns", ()) if not turn.get("failure")]
        self._private_tool_history = any(turn.get("document") or turn.get("memory_only") for turn in completed)
        for turn in completed[-8:]:
            if turn.get("user"):
                history.append(("user", turn["user"]))
            if turn.get("assistant"):
                history.append(("assistant", turn["assistant"]))
        if history:
            obs.info(logger, "session.history_loaded",
                     "conversation history restored",
                     turns=len(history) // 2)
        return history

    # -- session ----------------------------------------------------------
    def serve_client(self, conn: socket.socket) -> None:
        if hasattr(conn, "setsockopt"):
            for opt in (socket.SO_SNDBUF, socket.SO_RCVBUF):
                try:
                    conn.setsockopt(socket.SOL_SOCKET, opt, 64 * 1024)
                except OSError:
                    pass
        session_id = self.external_session_id or obs.new_id("s")
        self.session_id = session_id
        with obs.bind(session_id=session_id, turn_id=None):
            started = time.monotonic()
            obs.info(logger, "session.open", "client connected",
                     socket=self.path)
            try:
                self._serve_session(conn, started)
            except (ConnectionError, OSError) as error:
                fields = {"error": repr(error),
                          "duration_ms": round(
                              (time.monotonic() - started) * 1000),
                          "turns": getattr(self, "turn_count", 0)}
                if not getattr(self, "turn_count", 0) and not getattr(
                        self, "_client_started", False):
                    obs.debug(logger, "session.probe", "readiness probe",
                              **fields)
                else:
                    obs.warning(logger, "session.disconnected",
                                "client connection lost", **fields)
            finally:
                self._stop_pi()
                turn_client, self.turn_client = self.turn_client, None
                if turn_client is not None:
                    try:
                        turn_client.close()
                    except Exception:
                        pass
                self._turn_buffer.clear()
                grant = getattr(self, "active_grant", None)
                if grant is not None:
                    try:
                        grant.end()
                    except Exception as error:
                        obs.error(logger, "grant.release_failed",
                                  "power grant could not be released",
                                  error=repr(error))
                self.active_grant = None
                obs.info(logger, "session.end", "session ended",
                         duration_ms=round((time.monotonic() - started) * 1000),
                         turns=getattr(self, "turn_count", 0))

    def _serve_session(self, conn, started: float) -> None:
        try:
            self.send_json(conn, ASSETS, {})
        except OSError:
            obs.debug(logger, "session.probe", "readiness probe, no start")
            return
        message = self.read_message(conn)
        if message is None:
            obs.debug(logger, "session.probe", "readiness probe, no start")
            return
        kind, payload = message
        if kind != START:
            obs.warning(logger, "protocol.expected_start",
                        "first client message was not START",
                        kind=kind, expected=START)
            self.send_failure(conn, VoiceFailure(
                "protocol_expected_start",
                fail("voice", "protocol_expected_start"),
                stage="protocol", detail="kind=0x%02x" % kind,
                hint=fail("voice", "protocol_expected_start", "tip")))
            return
        try:
            preferences = json.loads(payload)
            if not isinstance(preferences, dict):
                raise ValueError("START payload must be a JSON object")
        except ValueError as error:
            self.send_failure(conn, VoiceFailure(
                "protocol_expected_start", fail("voice", "protocol_expected_start"),
                stage="protocol", detail=str(error),
                hint=fail("voice", "protocol_expected_start", "tip")))
            return
        return_sources = preferences.get("answer_sources") is True
        return_previews = return_sources and preferences.get("answer_previews") is True
        self._source_previews = return_previews
        self._client_started = True
        obs.info(logger, "session.start", "client sent START",
                 payload_bytes=len(payload))

        external_grant_id = os.environ.get("CHAIN_EXTERNAL_GRANT_ID", "")
        if external_grant_id:
            gate_model = (
                os.environ.get("FLUXIBRI_GATE_MODEL", "").strip()
                or os.environ.get("GATE_MODEL", "").strip()
                or os.environ.get("HARU_GATE_MODEL", "").strip()
                or "voice:chain"
            )
            grant = Grant(os.environ.get("GATE_URL", ""), gate_model)
            grant.grant_id = external_grant_id
            grant.seconds_left = int(os.environ.get("CHAIN_EXTERNAL_GRANT_SECONDS", "0"))
        else:
            grant = Grant.from_env()
        # Only a standalone runtime owns a grant.  A session-service runtime
        # receives a renewal handle and must never release the lease itself.
        self.active_grant = grant if self.legacy_grant else None
        if external_grant_id:
            # Session service is the lease owner; announce its decision, then
            # continue through the shared handshake and turn loop.
            self.send_json(conn, GRANT_MSG, {
                "state": "granted", "seconds_left": grant.seconds_left,
                "grant_id": grant.grant_id})
            obs.info(logger, "grant.external", "using session-service grant",
                     grant_id=grant.grant_id,
                     seconds_left=grant.seconds_left)
        if grant is not None and self.legacy_grant:
            grant_started = time.monotonic()
            ok, reason = grant.start()
            obs.info(logger, "grant.start",
                     "power grant accepted" if ok else "power grant refused",
                     granted=ok, reason=reason,
                     grant_id=getattr(grant, "grant_id", ""),
                     duration_ms=round((time.monotonic() - grant_started) * 1000))
            if not ok:
                self.send_json(conn, GRANT_MSG, {"state": "refused",
                                                 "reason": reason})
                reason_lower = str(reason).lower()
                if "one voice" in reason_lower or "busy" in reason_lower:
                    failure = VoiceFailure(
                        "power_busy",
                        fail("voice", "power_busy"),
                        stage="power", detail=reason, retryable=True,
                        hint=fail("voice", "power_busy", "tip"))
                else:
                    failure = VoiceFailure(
                        "power_insufficient",
                        fail("voice", "power_insufficient"),
                        stage="power", detail=reason, retryable=True,
                        hint=fail("voice", "power_insufficient", "tip"))
                self.send_failure(conn, failure)
                return
            self.send_json(conn, GRANT_MSG, {
                "state": "granted",
                "seconds_left": grant.seconds_left})
        # One conversation, one memory - and the memory outlives this process:
        # the session owner keeps the completed turns as durable records.
        self.work_checkpoint = None
        self._work_choices = []
        self._private_tool_history = False
        self.history = self._load_session_history()
        self._private_tool_history |= self.harness == "chat" and bool(self.history)
        self._load_capsule()
        self._prompt_cache = {}
        self.turn_count = 0
        if self.harness == "pi":
            try:
                self._start_pi()
            except Exception as error:
                self.send_failure(conn, VoiceFailure(
                    "pi_unavailable",
                    fail("voice", "pi_unavailable"),
                    stage="brain", detail=repr(error), retryable=True,
                    hint=fail("voice", "pi_unavailable", "tip")),
                    event_name="pi.start_failed")
                return
        self.active_turn_detector = self.turn_detector_name
        self._turn_buffer.clear()
        self._last_turn_commit_at = 0.0
        self._saw_post_commit_audio = False
        if self.active_turn_detector != "dsp":
            self._ensure_turn_detector()
        self.send_json(conn, HELLO, {"frame_samples": FRAME_SAMPLES,
                                     "step_ms": STEP_MS,
                                     "session_id": self.session_id,
                                     "turn_detector": self.active_turn_detector})
        self._emit_cluster_snapshot(conn)
        obs.info(logger, "session.ready", "client may speak",
                 frame_samples=FRAME_SAMPLES, step_ms=STEP_MS,
                 turn_detector=self.active_turn_detector)

        def _finish_turn_status():
            if self._turn_interrupted:
                return
            cards = getattr(self, "_completed_sources", []) if return_sources else []
            fields = {}
            if cards:
                fields = ({"sources": cards} if return_previews
                          else {"source_text": format_answer_sources(cards)})
                if return_previews and (places := getattr(self, "_completed_map_places", [])):
                    fields["map_places"] = places
            self.send_status(conn, "done", **fields)

        if self.active_turn_detector == "dsp":
            while True:
                message = self.read_message(conn)
                if message is None:
                    obs.info(logger, "session.client_closed",
                             "client closed the socket")
                    break
                kind, payload = message
                if kind == UTTERANCE:
                    if not self.handle_utterance(conn, payload, grant):
                        break
                    _finish_turn_status()
                elif kind == AUDIO:
                    pass                # the client's turn machine owns VAD
                elif kind == INTERRUPT:
                    reason = self._parse_interrupt_reason(payload)
                    self.request_interrupt(conn, reason=reason, notify_client=False)
                elif kind == ERROR:
                    obs.warning(logger, "client.error_message",
                                "client reported an error",
                                payload=payload[:300].decode("utf-8", "replace"))
                    break
            return

        # Split socket reader vs turn worker thread so AUDIO (0x01) and
        # INTERRUPT (0x05) are still processed while brain/TTS are active.
        turn_queue: "queue.Queue[tuple[str, bytes] | None]" = queue.Queue(maxsize=4)
        session_stop = threading.Event()
        session_ctx = obs.context()

        def _drain_and_stop_turn_queue() -> None:
            drained = 0
            while True:
                try:
                    pending = turn_queue.get_nowait()
                except queue.Empty:
                    break
                if pending is not None:
                    drained += 1
                turn_queue.task_done()
            if drained:
                with self._queued_turns_lock:
                    self._queued_turns = max(0, self._queued_turns - drained)
                    if self._queued_turns == 0:
                        self._turn_active = False
            while True:
                try:
                    turn_queue.put_nowait(None)
                    return
                except queue.Full:
                    try:
                        pending = turn_queue.get_nowait()
                    except queue.Empty:
                        continue
                    if pending is not None:
                        with self._queued_turns_lock:
                            self._queued_turns = max(0, self._queued_turns - 1)
                            if self._queued_turns == 0:
                                self._turn_active = False
                    turn_queue.task_done()

        def _turn_worker() -> None:
            with obs.bind(**session_ctx):
                while True:
                    item = turn_queue.get()
                    if item is None:
                        turn_queue.task_done()
                        return
                    try:
                        if session_stop.is_set():
                            continue
                        _kind, raw_audio = item
                        keep = self.handle_utterance(conn, raw_audio, grant)
                        if not keep:
                            session_stop.set()
                            try:
                                conn.shutdown(socket.SHUT_RD)
                            except OSError:
                                pass
                            continue
                        _finish_turn_status()
                    except Exception as error:
                        obs.error(logger, "turn.worker_failed",
                                  "unhandled error in voice turn worker",
                                  error=repr(error))
                        session_stop.set()
                        try:
                            conn.shutdown(socket.SHUT_RD)
                        except OSError:
                            pass
                    finally:
                        with self._queued_turns_lock:
                            self._queued_turns = max(0, self._queued_turns - 1)
                            if self._queued_turns == 0:
                                self._turn_active = False
                        turn_queue.task_done()

        worker = threading.Thread(
            target=_turn_worker,
            name="fluxibri-voice-turn-worker",
            daemon=True,
        )
        worker.start()
        try:
            while not session_stop.is_set():
                message = self.read_message(conn)
                if message is None:
                    obs.info(logger, "session.client_closed",
                             "client closed the socket")
                    session_stop.set()
                    self.request_interrupt(conn, reason="client_closed", notify_client=False)
                    break
                kind, payload = message
                if kind == INTERRUPT:
                    reason = self._parse_interrupt_reason(payload)
                    self.request_interrupt(conn, reason=reason, notify_client=False)
                elif kind == AUDIO:
                    self._handle_turn_audio(conn, payload, turn_queue)
                elif kind == UTTERANCE:
                    if self._is_duplicate_utterance(time.monotonic()):
                        obs.info(logger, "turn.utterance_deduplicated",
                                 "dropped late client UTTERANCE after server turn_commit",
                                 backend=self.active_turn_detector)
                        continue
                    self._turn_buffer.clear()
                    self._enqueue_turn(turn_queue, payload)
                elif kind == ERROR:
                    obs.warning(logger, "client.error_message",
                                "client reported an error",
                                payload=payload[:300].decode("utf-8", "replace"))
                    session_stop.set()
                    self.request_interrupt(conn, reason="client_error", notify_client=False)
                    break
        finally:
            session_stop.set()
            _drain_and_stop_turn_queue()
            worker.join(timeout=30.0)
            if worker.is_alive():
                obs.warning(logger, "turn.worker_stop_timeout",
                            "turn worker did not exit cleanly on disconnect; aborting Pi",
                            backend=self.active_turn_detector)
                self._abort_pi_session()
                worker.join(timeout=5.0)

    def handle_utterance(self, conn, raw: bytes, grant) -> bool:
        """Ear -> brain -> mouth, one turn. False ends the session.

        A turn has its own correlation id.  Every stage records its outcome
        before the next begins, so an empty transcript and a dead ASR no
        longer look like the same silent second in the log.
        """
        self.turn_count = getattr(self, "turn_count", 0) + 1
        self.turn_tts_voice = None
        self._turn_tts_fallback = False
        self._turn_sources = None
        self._completed_sources = []
        self._completed_map_places = []
        self._document_followup = None
        self._turn_document_result = None
        self._cancel_event.clear()
        self._cancel_reason = ""
        self._turn_interrupted = False
        self._turn_active = True
        self._assistant_playing = False
        turn_id = obs.new_id("t")
        self.current_turn_id = turn_id
        try:
            return self._handle_utterance_body(conn, raw, grant, turn_id)
        finally:
            self._turn_active = False
            self._assistant_playing = False

    def _persist_interrupted_turn(self, turn_id: str, heard: str, interrupted: TurnInterrupted) -> None:
        partial = (interrupted.partial_text or "").strip()
        if partial:
            if heard:
                self.history.append(("user", heard))
                self.history.append(("assistant", partial))
            if self.external_grant and not self.legacy_grant:
                try:
                    from fluxibri.api import ControlClient
                    client = ControlClient(Path(self.control_socket), timeout=5.0)
                    client.call(
                        "session.answer", session_id=self.external_session_id,
                        answer=partial, turn=turn_id,
                    )
                    client.call(
                        "session.activity", session_id=self.external_session_id,
                        activity="listening",
                    )
                except Exception as error:
                    obs.warning(logger, "session_owner.event_failed",
                                "interrupted answer could not be persisted",
                                error=repr(error), turn_id=turn_id)
        elif heard and self.external_grant and not self.legacy_grant:
            failure = VoiceFailure(
                "turn_interrupted",
                "Turn interrupted.",
                stage=interrupted.stage,
                detail=interrupted.reason,
                retryable=True,
            )
            self._record_turn_failure(turn_id, failure)

    def _handle_utterance_body(self, conn, raw: bytes, grant, turn_id: str) -> bool:
        with obs.bind(turn_id=turn_id):
            started = time.monotonic()
            obs.info(logger, "turn.start", "user utterance received",
                     turn=self.turn_count, audio_bytes=len(raw),
                     audio_seconds=round(len(raw) / 4 / IN_RATE, 3))
            if self.external_grant and not self.legacy_grant:
                owner = self.renew_session_service("turn_started")
                if owner.get("power") != "granted" or owner.get("lifecycle") == "failed":
                    reason = (owner.get("failure") or {}).get("detail", "session owner unavailable")
                    self.send_json(conn, GRANT_MSG,
                                   {"state": "revoked", "reason": reason})
                    self.send_failure(conn, VoiceFailure(
                        "power_revoked" if owner.get("power") == "revoked"
                        else "session_owner_unreachable",
                        fail("voice", "power_lease_missing"),
                        stage="power", detail=reason, retryable=True))
                    return False
                self.send_json(conn, GRANT_MSG, {
                    "state": "granted", "seconds_left": owner.get("seconds_left", 0)})
                self.grant_seconds = int(owner.get("seconds_left", 0))
                if self.tts_profiles:
                    self.tts_tier = "quality" if owner.get("tts_tier") == "quality" else "economy"
            elif grant is not None and self.legacy_grant:
                ok, reason = grant.renew()
                obs.info(logger, "grant.renew", "power grant renewed"
                         if ok else "power grant revoked",
                         renewed=ok, reason=reason,
                         seconds_left=grant.seconds_left)
                if not ok:
                    self.send_json(conn, GRANT_MSG,
                                   {"state": "revoked", "reason": reason})
                    self.send_failure(conn, VoiceFailure(
                        "power_revoked",
                        fail("voice", "power_revoked"),
                        stage="power", detail=reason, retryable=True))
                    return False
                self.send_json(conn, GRANT_MSG, {
                    "state": "granted",
                    "seconds_left": grant.seconds_left})
                self.grant_seconds = grant.seconds_left

            self.send_status(conn, "transcribing")
            self._emit_cluster_snapshot(conn)
            asr_started = time.monotonic()
            prev_conn = getattr(self, "_active_conn", None)
            self._active_conn = conn
            try:
                heard = self.hear(raw)
            except VoiceFailure as failure:
                self.send_failure(
                    conn, failure, event_name="asr.failed",
                    duration_ms=round((time.monotonic() - asr_started) * 1000))
                return True
            except (OSError, ValueError, WorkerError) as error:
                failure = VoiceFailure(
                    "asr_failed",
                    fail("voice", "asr_unreachable"),
                    stage="asr", detail=repr(error), retryable=True,
                    hint=fail("voice", "asr_unreachable", "tip"))
                self.send_failure(
                    conn, failure, event_name="asr.failed",
                    duration_ms=round((time.monotonic() - asr_started) * 1000))
                return True
            finally:
                self._active_conn = prev_conn
            asr_ms = round((time.monotonic() - asr_started) * 1000)
            if not heard:
                # Not a critical failure, but an explicit outcome.  This is
                # the branch that used to look exactly like a dead model.
                obs.warning(logger, "asr.empty", "ASR heard no words",
                            duration_ms=asr_ms, audio_bytes=len(raw))
                self.send_json(conn, ERROR, {
                    "reason": "asr", "code": "asr_no_speech",
                    "message": t("voice.no_speech"),
                    "detail": "ASR returned an empty transcript",
                    "retryable": True,
                    "session_id": getattr(self, "session_id", ""),
                    "turn_id": turn_id,
                })
                return True
            if self._should_drop_duplicate(heard, time.monotonic()):
                obs.info(logger, "turn.dropped_echo",
                         "same sentence was already answered",
                         transcript=heard)
                return True
            self.send(conn, TRANSCRIPT, heard.encode("utf-8"))
            if self.external_grant and not self.legacy_grant:
                try:
                    from fluxibri.api import ControlClient
                    ControlClient(Path(self.control_socket), timeout=5.0).call(
                        "session.activity", session_id=self.external_session_id,
                        activity="thinking")
                    ControlClient(Path(self.control_socket), timeout=5.0).call(
                        "session.transcript", session_id=self.external_session_id,
                        transcript=heard, turn=turn_id)
                except Exception as error:
                    obs.warning(logger, "session_owner.event_failed",
                                "transcript could not be published to session owner",
                                error=repr(error), turn_id=turn_id)
            obs.info(logger, "asr.done", "speech transcribed",
                     duration_ms=asr_ms, chars=len(heard),
                     transcript=heard,
                     **asr_log_fields(getattr(self, "_last_asr_meta", {})))

            brain_started = time.monotonic()
            if self.external_grant and not self.legacy_grant:
                owner = self.renew_session_service("thinking")
                if owner.get("power") != "granted" or owner.get("lifecycle") == "failed":
                    reason = (owner.get("failure") or {}).get(
                        "detail", "session owner unavailable")
                    self.send_json(conn, GRANT_MSG,
                                   {"state": "revoked", "reason": reason})
                    self.send_failure(conn, VoiceFailure(
                        "power_revoked" if owner.get("power") == "revoked"
                        else "session_owner_unreachable",
                        fail("voice", "power_lease_missing"),
                        stage="power", detail=reason, retryable=True))
                    return False
            try:
                self._turn_sources = SourceCollector(
                    rich=rich_answer_requested(heard), previews=getattr(self, "_source_previews", False))
                if self._cancel_event.is_set():
                    raise TurnInterrupted(self._cancel_reason or "atd_barge_in", stage="asr")
                answer, first_audio = self.think_speak(conn, heard,
                                                       brain_started)
            except TurnInterrupted as interrupted:
                self._turn_interrupted = True
                self._persist_interrupted_turn(turn_id, heard, interrupted)
                self.send_status(conn, "done", state="done", interrupted=True)
                obs.info(logger, "turn.interrupted", "turn interrupted cleanly",
                         backend=self.active_turn_detector,
                         reason=interrupted.reason,
                         stage=interrupted.stage,
                         partial_chars=len((interrupted.partial_text or "").strip()),
                         duration_ms=round((time.monotonic() - started) * 1000))
                return True
            except ClientGone:
                obs.info(logger, "turn.client_gone",
                         "client left while the answer was being produced")
                return False
            except VoiceFailure as failure:
                self._record_turn_failure(turn_id, failure)
                self.send_failure(
                    conn, failure, event_name=failure.stage + ".failed",
                    duration_ms=round((time.monotonic() - brain_started) * 1000))
                return True
            except (OSError, ValueError, WorkerError) as error:
                failure = VoiceFailure(
                    "brain_failed",
                    fail("voice", "brain_unreachable"),
                    stage="brain", detail=repr(error), retryable=True,
                    hint=fail("voice", "brain_unreachable", "tip"))
                self._record_turn_failure(turn_id, failure)
                self.send_failure(
                    conn, failure, event_name="brain.failed",
                    duration_ms=round((time.monotonic() - brain_started) * 1000))
                return True
            brain_ms = round((time.monotonic() - brain_started) * 1000)
            if not answer:
                failure = VoiceFailure(
                    "brain_empty_answer", fail("voice", "brain_empty_answer"),
                    stage="brain", detail="assistant returned no speakable text",
                    retryable=True)
                self._record_turn_failure(turn_id, failure)
                self.send_failure(conn, failure, event_name="brain.failed")
                return True
            if answer:
                self._completed_sources = self._turn_sources.for_answer(answer)
                document = self._turn_document_result
                document_sources = documents.citations(answer, document)
                display_answer = documents.citation_text(answer, document_sources)
                if display_answer != answer:
                    self.send(conn, TEXT, display_answer[len(answer):].encode("utf-8"))
                if answer_map_allowed(heard):
                    self._completed_map_places = map_places(self._completed_sources, answer)
                if self.external_grant and not self.legacy_grant:
                    try:
                        from fluxibri.api import ControlClient
                        ControlClient(Path(self.control_socket), timeout=5.0).call(
                            "session.activity", session_id=self.external_session_id,
                            activity="speaking")
                        ControlClient(Path(self.control_socket), timeout=5.0).call(
                            "session.answer", session_id=self.external_session_id,
                            answer=display_answer, turn=turn_id,
                            **({"document": document["path"], "document_version": document["version"]}
                               if document else {}),
                            **({"sources": clean_sources(self._completed_sources)}
                               if self._completed_sources else {}))
                    except Exception as error:
                        obs.warning(logger, "session_owner.event_failed",
                                    "answer could not be published to session owner",
                                    error=repr(error), turn_id=turn_id)
                self._last_answered = (heard, time.monotonic())
                self.history.append(("user", heard))
                self.history.append(("assistant", answer))
            total_ms = round((time.monotonic() - started) * 1000)
            obs.info(logger, "turn.complete", "turn finished",
                     asr_ms=asr_ms, brain_ms=brain_ms,
                     first_audio_ms=(round(first_audio * 1000)
                                     if first_audio is not None else None),
                     total_ms=total_ms, transcript=heard, answer=answer)
            return True

    # -- tools --------------------------------------------------------------
    def _memory_for_tools(self):
        if self._memory is None:
            self._memory = _memory_store()
        return self._memory

    def run_tool(self, name: str, args: dict) -> str:
        """One household tool call through the shared executor."""
        # The old inline executor read these at call time; keep that contract
        # for callers that adjust the server after construction.
        self.toolbox.gate_url = self.gate_url
        self.toolbox.notes_dir = self.notes_dir
        heard = getattr(self, "_current_heard", "")
        if (name == "note_write" and not self.work_checkpoint
                and note_append_requested(intent_text(heard))):
            args = {**args, "operation": "append"}
        sources = getattr(self, "_turn_sources", None)
        with self._protect_tool_write(name):
            if sources is not None and not self.work_checkpoint and name in WEB_READ_TOOLS:
                result = self.toolbox.run_tool(name, args, heard=heard, sources=sources)
            else:
                turn = self.current_turn_id
                result = self.toolbox.run_tool(name, args, heard=heard)
                if name == "document_read" and turn == self.current_turn_id:
                    self._turn_document_result = self.toolbox.document_result
        if not is_tool_error(result):
            if name == "memory_save":
                self._load_capsule()
            finding = summarize_tool_finding(
                name, args, result,
                document_result=self._turn_document_result if name == "document_read" else None)
            if finding:
                self.send_activity(getattr(self, "_active_conn", None),
                                   kind="finding", tool=name, text=finding, finding=finding)
        return result

    # -- workers ----------------------------------------------------------
    def hear(self, raw: bytes) -> str:
        self._last_asr_meta = {}
        conn = getattr(self, "_active_conn", None)
        hotwords = load_hotwords()
        fallback = False
        if self.asr_mode == "local":
            started = time.monotonic()
            text = self.ear.transcribe(raw)   # the worker eats 48k float directly
            raw_meta = getattr(self.ear, "last_meta", None)
            meta = raw_meta if isinstance(raw_meta, dict) else {}
            duration_ms = round((time.monotonic() - started) * 1000)
            local_backend = str(meta.get("backend") or getattr(self.ear, "backend", "") or "local")
            local_model = str(meta.get("model") or getattr(self.ear, "model", "") or "")
            if text is not None:
                text = apply_hotwords(text, hotwords)
                self._last_asr_meta = meta
                obs.info(logger, "asr.local_done", "local ASR finished",
                         duration_ms=duration_ms, chars=len(text),
                         **asr_log_fields(meta))
                if text or not raw:
                    self.send_activity(
                        conn,
                        kind="asr",
                        mode="local",
                        backend=local_backend,
                        model=local_model,
                        fallback=False,
                        duration_ms=int(duration_ms),
                    )
                    return text
                # The audio client already selected an utterance, so let the
                # other recognizer try the same frames before reporting silence.
                fallback = True
                obs.info(logger, "asr.local_empty", "local ASR heard no words; trying Pi")
                self.send_activity(
                    conn,
                    kind="stage",
                    stage="asr_fallback",
                    detail="Local ASR heard no words; retrying on remote ASR",
                )
            else:
                fallback = True
                obs.warning(logger, "asr.local_unavailable",
                            "local ASR unavailable; falling back to Pi",
                            duration_ms=duration_ms, local_ear_retry_at=self.ear.retry_at)
                self.send_activity(
                    conn,
                    kind="stage",
                    stage="asr_fallback",
                    detail="Local ASR unavailable; using remote ASR",
                )
        started = time.monotonic()
        try:
            pcm = downsample_int16(pcm16_from_float32(raw), IN_RATE, ASR_RATE)
            body = post_bytes(self.asr_url, wav_bytes(pcm, ASR_RATE),
                              "audio/wav", 20.0)
        except urllib.error.HTTPError as error:
            detail = ""
            try:
                detail = error.read(500).decode("utf-8", "replace")
            except Exception:
                pass
            raise VoiceFailure(
                "asr_http_error", fail("voice", "asr_rejected"),
                stage="asr", detail="HTTP %s: %s" % (error.code, detail),
                retryable=True, hint=fail("voice", "asr_rejected", "tip"))
        except (urllib.error.URLError, OSError) as error:
            raise VoiceFailure(
                "asr_unreachable", fail("voice", "asr_offline"),
                stage="asr", detail=repr(error), retryable=True,
                hint=fail("voice", "asr_offline", "tip"))
        try:
            raw_obj = json.loads(body or b"{}")
            text, meta = parse_asr_payload(raw_obj)
        except ValueError as error:
            raise VoiceFailure(
                "asr_bad_response", fail("voice", "asr_invalid"),
                stage="asr", detail=repr(error), retryable=True,
                hint=fail("voice", "asr_invalid", "tip"))
        remote_duration_ms = round((time.monotonic() - started) * 1000)
        remote_backend = (
            str(raw_obj.get("backend") or "").strip()[:64]
            if isinstance(raw_obj, dict) else ""
        ) or "remote"
        remote_model = (
            str(raw_obj.get("model") or "").strip()[:120]
            if isinstance(raw_obj, dict) else ""
        ) or self._resolve_worker_model("asr", self.asr_url)
        text = apply_hotwords(text, hotwords)
        self._last_asr_meta = meta
        self.send_activity(
            conn,
            kind="asr",
            mode="remote",
            backend=remote_backend,
            model=remote_model,
            fallback=fallback,
            duration_ms=int(remote_duration_ms),
        )
        obs.info(logger, "asr.pi_done", "Pi ASR finished",
                 duration_ms=remote_duration_ms,
                 chars=len(text), url=self.asr_url,
                 **asr_log_fields(meta))
        return text

    def _strip_assistant_echo(self, heard: str) -> str:
        """Remove a spoken assistant question echoed into the next ASR turn.

        Half-duplex recording can start before playback has fully drained.
        Match the assistant's final sentence against the transcript prefix;
        never let that sentence become a user query or search term.
        """
        if not self.history or self.history[-1][0] != "assistant":
            return heard
        previous = self.history[-1][1]
        sentences = re.findall(r"[^.!?]*[.!?]+|[^.!?]+$", previous)
        for sentence in reversed(sentences):
            tokens = re.findall(r"[\wÄÖÜäöüß]+", sentence.lower())
            if len(tokens) < 4:
                continue
            pattern = r"^\s*" + r"[\W_]+".join(re.escape(token) for token in tokens) + r"[\W_]*"
            match = re.match(pattern, heard, flags=re.IGNORECASE)
            if match:
                return heard[match.end():].lstrip(" \t,.;:!?—-")
        return heard

    def _research_context(self, heard: str) -> str:
        """Resolve a short confirmation against the latest substantive request."""
        if generic_continuation(heard) or research_followup(heard):
            for role, words in reversed(self.history[-8:]):
                if role != "user" or continuation_topic(words) is not None:
                    continue
                # A continuation can carry a read-only research request.
                # Repeating it must not replay a write to notes or memory.
                if self._tool_for_turn(words.lower()) == "web_search":
                    return words
                break
        return heard

    def _managed_work(self) -> bool:
        return self.external_grant and not self.legacy_grant

    def _read_document_followup(self, question: str = "") -> dict:
        from fluxibri.api import ApiError, ControlClient
        from harness.memory_depth import LEAN

        if not self._managed_work():
            raise documents.DocumentError("no conversation owner")
        try:
            context = ControlClient(Path(self.control_socket), timeout=5.0).call(
                "session.context", session_id=self.external_session_id)
        except (ApiError, OSError) as error:
            raise documents.DocumentError("conversation unavailable") from error
        path, version = documents.previous_reference(context.get("turns", ()))
        return documents.extract(path, pages_limit=LEAN.document_pages,
                                 char_limit=LEAN.document_chars, version=version, query=question)

    def _call_session_work(self, method: str, *, turn: str = "", **params) -> dict:
        try:
            from fluxibri.api import ControlClient
            return ControlClient(Path(self.control_socket), timeout=5.0).call(
                method, session_id=self.external_session_id,
                turn=turn or self.current_turn_id, **params)
        except Exception as error:
            raise VoiceFailure("work_state_unavailable",
                               t("voice.work_unavailable"),
                               stage="brain", detail=str(error), retryable=True) from error

    def _save_work(self, value) -> None:
        with self._protect_tool_write("work_checkpoint"):
            saved = checkpoint(value)
            if value is not None and saved is None:
                raise VoiceFailure("work_state_unavailable",
                                   t("voice.work_save_failed"),
                                   stage="brain", retryable=True)
            if self._managed_work():
                result = self._call_session_work("session.work_checkpoint", checkpoint=saved)
                saved = checkpoint(result.get("work"))
                if value is not None and saved is None:
                    raise VoiceFailure("work_state_unavailable",
                                       t("voice.work_save_failed"),
                                       stage="brain", retryable=True)
                if saved is None:
                    self._active_work_turn = ""
                elif saved["stage"] == "requested":
                    self._active_work_turn = self.current_turn_id
            self.work_checkpoint = saved

    def _finish_work_turn(self) -> None:
        turn, self._active_work_turn = self._active_work_turn, ""
        if not turn:
            return
        self._finished_work_turn = turn
        if not self._managed_work():
            return

        def release():
            with self._tool_lock:
                try:
                    self._call_session_work("session.work_release", turn=turn)
                except VoiceFailure as error:
                    if turn == self.current_turn_id:
                        obs.warning(logger, "work.release_failed",
                                    "work claim could not be released", error=error.detail)

        if self._tool_lock.locked():
            threading.Thread(target=release, name="fluxibri-work-release", daemon=True).start()
        else:
            release()

    @staticmethod
    def _work_choice_question(choices: list) -> str:
        entries = []
        for index, choice in enumerate(choices, 1):
            request = " ".join(choice["request"].split())
            label = request[:90].rstrip(" .!?")
            entries.append("Nummer %d, %s." % (index, label))
        return ("Welchen Auftrag meinst du? " + " ".join(entries)
                + " Sag mir die Nummer oder das Thema.")

    def _resume_pi_work(self, heard: str):
        """Resolve a continuation with the session owner before running tools."""
        phrase = (" ".join(heard.casefold().split()).rstrip(".!? ")
                  .removeprefix("bitte ").removesuffix(" bitte").rstrip(", "))
        topic = continuation_topic(heard)
        generic = generic_continuation(heard)

        candidate_ids = []
        if self._work_choices and topic == "":
            return None, self._work_choice_question(self._work_choices)
        if self._work_choices and topic is None:
            choice = re.fullmatch(r"(?:(?:nummer|die|das) )?"
                                  r"(1|2|3|eins|zwei|drei|erste|zweite|dritte)s?", phrase)
            if choice:
                index = {"1": 1, "2": 2, "3": 3, "eins": 1, "zwei": 2, "drei": 3,
                         "erste": 1, "zweite": 2, "dritte": 3}[choice[1]]
                if index > len(self._work_choices):
                    return None, self._work_choice_question(self._work_choices)
                candidate_ids = [self._work_choices[index - 1]["id"]]
                topic = ""
            elif (0 < len(phrase.split()) <= 10 and "?" not in heard
                  and not self._tool_for_turn(phrase)):
                candidate_ids = [choice["id"] for choice in self._work_choices]
                topic = phrase

        if topic is None:
            self._work_choices = []
            return None, ""
        if not self._managed_work():
            candidates = [self.work_checkpoint] if self.work_checkpoint else []
            selection = recall_work(candidates, topic, current=self.work_checkpoint)
            if selection["status"] == "match":
                return selection["work"], ""
            if generic:
                return None, ""
            return None, speak("voice.work_no_state")

        if generic and not self.work_checkpoint:
            if any(role == "user" and continuation_topic(words) is None
                   for role, words in self.history[-8:]):
                return None, ""

        params = {"topic": topic}
        if candidate_ids:
            params["candidate_ids"] = candidate_ids
        result = self._call_session_work("session.work_recall", **params)
        status = result.get("status")
        work = checkpoint(result.get("work")) if status == "match" else None
        obs.info(logger, "work.recall", "work continuation checked",
                 status=status, named=bool(topic),
                 stage=work["stage"] if work else None)
        if work:
            self._work_choices = []
            self.work_checkpoint = work
            if work["stage"] != "saved":
                self._active_work_turn = self.current_turn_id
            pending = self._pending_note_receipt
            if pending and work["id"] == pending[0]:
                if not work["note"]:
                    self._record_note_receipt(work, pending[1])
                else:
                    self._pending_note_receipt = None
            return self.work_checkpoint, ""
        if status == "ambiguous":
            self._work_choices = result["choices"][:3]
            return None, self._work_choice_question(self._work_choices)
        if status == "busy":
            return None, speak("voice.work_running_elsewhere")
        if status != "missing":
            raise VoiceFailure("work_state_unavailable",
                               t("voice.work_unavailable"),
                               stage="brain", retryable=True)
        if candidate_ids:
            return None, self._work_choice_question(self._work_choices)
        self._work_choices = []
        return None, speak("voice.work_name_topic")

    def _record_note_receipt(self, work: dict, note: str) -> None:
        updated = {**work, "note": note}
        try:
            self._save_work(updated)
        except VoiceFailure as error:
            # The file already exists. In this runtime retain the receipt so
            # a failed state write cannot cause another artifact write.
            self._pending_note_receipt = (work["id"], note)
            self.work_checkpoint = checkpoint(updated)
            obs.warning(logger, "work.checkpoint_failed",
                        "note receipt could not be persisted", error=error.detail)
        else:
            self._pending_note_receipt = None

    def _speak_work_reply(self, conn, message: str, t_start: float):
        rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
        self.send_status(conn, "speaking")
        self.say(conn, message, rounds, [0], t_start)
        return rounds["text"], rounds["first_audio"]

    def _saved_note_message(self, note: str) -> str:
        path = Path(self.notes_dir) / note
        if Path(note).name != note or not path.is_file():
            return speak("work.note_missing")
        if is_short_draft(path):
            return speak("work.draft_saved")
        return speak("work.note_saved_named", note=note)

    def _speak_saved_note(self, conn, note: str, t_start: float):
        return self._speak_work_reply(conn, self._saved_note_message(note), t_start)

    @staticmethod
    def _direct_fetch_target(heard: str, planned_tools: tuple) -> str:
        return single_page_url(heard) if planned_tools[:1] == ("web_fetch",) else ""

    def _should_drop_duplicate(self, heard, now):
        """Reverb and queue backlogs hand the same sentence in several pieces
        (live: one question, four turns, 45 s each). A same-text repeat
        inside 10 s of having ANSWERED that text is an echo, not a re-ask.
        """
        last = getattr(self, "_last_answered", None)
        return bool(last) and heard == last[0] and (now - last[1]) < 10.0

    def _start_pi(self) -> None:
        """Start one isolated Pi RPC process after the voice grant is accepted."""
        import shutil
        import tempfile
        from harness.pi_adapter import PiRpcSession
        from harness.pi_tool_bridge import MAX_UNIX_SOCKET_BYTES, PiToolBridge, make_socket_dir

        runtime_root = Path(os.path.expanduser(
            os.environ.get("FLUXIBRI_PI_RUNTIME_DIR", "~/.fluxibri/runtime")))
        runtime_root.mkdir(parents=True, exist_ok=True, mode=0o700)
        os.chmod(runtime_root, 0o700)
        # A sessiond-owned conversation resumes Pi's own session record, so a
        # service restart loses neither our turns nor Pi's tool context.  The
        # working directory must stay stable: Pi looks sessions up per
        # project directory, not globally.  Standalone runs stay ephemeral.
        session_id = (self.external_session_id
                      if self.external_grant and not self.legacy_grant else "")
        state_dir = os.environ.get("FLUXIBRI_STATE_DIR", "")
        pi_session_dir = None
        pi_cwd = None
        if session_id and state_dir:
            pi_session_dir = Path(state_dir) / "sessions" / session_id / "pi"
            pi_cwd = pi_session_dir / "work"
            for directory in (pi_session_dir, pi_cwd):
                directory.mkdir(parents=True, exist_ok=True, mode=0o700)
                os.chmod(directory, 0o700)
        candidate_dir = Path(tempfile.mkdtemp(prefix="pi-", dir=str(runtime_root)))
        os.chmod(candidate_dir, 0o700)
        if len(str(candidate_dir / "tools.sock").encode("utf-8")) > MAX_UNIX_SOCKET_BYTES:
            shutil.rmtree(candidate_dir, ignore_errors=True)
            bridge_dir = make_socket_dir("flx-v-")
        else:
            bridge_dir = candidate_dir
        socket_path = bridge_dir / "tools.sock"
        bridge = PiToolBridge(socket_path, self._pi_tool_call)
        try:
            bridge.start()
            tool_names = VOICE_TOOL_NAMES
            prompt = self._system_prompt(pi_guard=True)
            session = PiRpcSession(
                gate_url=self.chat_url, job_class="interactive", model=self.model,
                tools=tool_names, system_prompt=prompt,
                binary=os.environ.get("FLUXIBRI_PI_BIN", "pi"),
                timeout=float(os.environ.get("CHAIN_PI_TIMEOUT", "180")),
                runtime_dir=runtime_root, tool_socket=socket_path,
                session_id=session_id, session_dir=pi_session_dir,
                cwd=str(pi_cwd) if pi_cwd is not None else None)
        except Exception:
            bridge.close()
            try:
                bridge_dir.rmdir()
            except OSError:
                pass
            raise
        with self._pi_lock:
            self.pi_tool_bridge = bridge
            self.pi_bridge_dir = bridge_dir
            self.pi_session = session
        obs.info(logger, "pi.session_started", "interactive Pi session started",
                 provider="fluxibri", model=self.model,
                 tool_count=len(tool_names), durable=bool(session_id))

    def _pi_tool_call(self, name: str, args: dict, heard: str, private_context: bool = False) -> str:
        # The private bridge can receive parallel calls in one model message.
        # Check each planned step after the previous result has been recorded.
        turn_id = self.current_turn_id
        access = self._tool_access
        with self._tool_lock:
            if turn_id != self.current_turn_id or (turn_id and turn_id == self._finished_work_turn):
                return model_text("voice.turn_ended")
            if access is not self._tool_access or access.closed:
                return model_text("voice.tool_unavailable")
            access.private_context |= private_context
            return self._run_pi_tool(name, args, heard, turn_id)

    def _run_pi_tool(self, name: str, args: dict, heard: str, turn_id: str) -> str:
        required = getattr(self, "_required_tool", "")
        work = self.work_checkpoint
        bindings = ({"url": self._direct_fetch_url}
                    if name == required == "web_fetch" and self._direct_fetch_url else None)
        try:
            args = self._tool_access.prepare(name, args, next_tool=required, work=work,
                                             durable=self._managed_work(), bindings=bindings)
        except ValueError as error:
            return str(error)
        self._private_tool_history = self._tool_access.private_context
        self._turn_tools = getattr(self, "_turn_tools", []) + [name]
        self._current_heard = work["request"] if work else (self._current_heard or heard)
        with obs.bind(session_id=self.session_id or None,
                      turn_id=turn_id or None), self._protect_tool_write(name):
            result = self.run_tool(name, args)
            if turn_id != self.current_turn_id:
                return model_text("voice.turn_ended")
            if work and not is_tool_error(result):
                try:
                    confirmed = confirm_step(work, name, args, result)
                except ValueError as error:
                    return wrap_tool_error(error)
                if confirmed["note"]:
                    self._record_note_receipt(work, confirmed["note"])
                else:
                    try:
                        self._save_work(confirmed)
                    except VoiceFailure as error:
                        obs.warning(logger, "work.checkpoint_failed",
                                    "work step could not be persisted", error=error.detail)
                        return model_text("voice.work_step_unsaved")
        succeeded = not is_tool_error(result)
        if succeeded:
            self._successful_tools.add(name)
            if name in ("power_status", "system_status"):
                self._simulated_power = self.toolbox.power_source in ("simulated", "development")
        if required and name == required and succeeded:
            # The hard demand is satisfied: release the rest of the tool list
            # so this turn can still chain a second step (search, then note).
            # The extension grants the matching extra round from the same
            # success signal (is_error on the bridge result).
            self._required_tool = getattr(self, "_followup_tool", "")
            self._followup_tool = ""
            obs.info(logger, "tool.required_released",
                     "required tool succeeded",
                     tool=name, next_tool=self._required_tool or None)
        if name in WEB_READ_TOOLS and succeeded:
            return with_source_instructions(result)
        return result

    def _stop_pi(self) -> None:
        with self._pi_lock:
            session, self.pi_session = self.pi_session, None
            bridge, self.pi_tool_bridge = self.pi_tool_bridge, None
            directory = getattr(self, "pi_bridge_dir", None)
            self.pi_bridge_dir = None
        if session is not None:
            try:
                session.close()
            except Exception as error:
                obs.warning(logger, "pi.close_failed",
                            "interactive Pi session close failed", error=repr(error))
        if bridge is not None:
            try:
                bridge.close()
            except Exception as error:
                obs.warning(logger, "pi.bridge_close_failed",
                            "Pi tool bridge close failed", error=repr(error))
        if directory is not None:
            try:
                directory.rmdir()
            except OSError:
                pass
        if session is not None:
            obs.info(logger, "pi.session_stopped", "interactive Pi session stopped")

    def _think_speak_pi(self, conn, heard: str, t_start: float):
        """Use Pi for dialogue/tool orchestration, then speak its final answer."""
        from harness.dossier import DossierError, write_dossier
        from harness.pi_adapter import PiAborted, PiError, PiTimeout

        def dossier_status(*, spoken=True):
            done, total = dossier_progress(self.work_checkpoint)
            return (speak if spoken else t)("work.dossier_progress", done=done, total=total)

        self._current_heard = heard
        if work_progress_requested(heard):
            work = self.work_checkpoint
            if not work:
                status = speak("work.no_confirmed")
            elif work["note"]:
                status = self._saved_note_message(work["note"])
            elif work["stage"] == "writing":
                status = dossier_status()
            elif work["evidence"]:
                status = speak("work.source_saved")
            else:
                status = speak("work.task_saved")
            return self._speak_work_reply(conn, status, t_start)
        work, reply = self._resume_pi_work(heard)
        if reply:
            return self._speak_work_reply(conn, reply, t_start)
        if work and tool_prohibitions(heard).intersection(remaining_steps(work)):
            return self._speak_work_reply(conn, speak("work.prohibited_step"), t_start)
        if work and not remaining_steps(work):
            return self._speak_saved_note(conn, work["note"], t_start)
        if not work and self.work_checkpoint:
            self._save_work(None)
        context = work["request"] if work else self._research_context(heard)
        self._current_heard = context
        document = getattr(self, "_document_followup", None)
        plan = plan_turn(
            context, calibration=load_calibration(), tools=() if document else VOICE_TOOL_NAMES,
            required_tool="" if document else self._tool_for_turn(context.lower()),
            capability_only=self.capability_only(heard.lower()),
            infer_work=context == heard,
            work_steps=remaining_steps(work) if work else None,
            permission_text=heard)
        if not work and plan.work_steps and self.current_turn_id:
            try:
                dossier_limits(context)
            except DossierLengthError as error:
                if error.reason == "inverted_range":
                    reply = speak("work.dossier_range_inverted")
                elif error.reason == "exceeds_max" and error.limit:
                    reply = speak("work.dossier_length_exceeds", requested=error.requested,
                                  limit=error.limit, unit=_spoken_length_unit(error.unit))
                else:
                    reply = speak("work.dossier_length_unsupported")
                return self._speak_work_reply(conn, reply, t_start)
            except ValueError:
                return self._speak_work_reply(conn, speak("work.dossier_length_unsupported"),
                                              t_start)
            self._save_work({"origin_turn": self.current_turn_id, "request": context,
                             "steps": plan.work_steps})
        tracking = self.work_checkpoint is not None
        tracked_dossier = tracking and "dossier" in self.work_checkpoint
        if tracking:
            self._active_work_turn = self.current_turn_id
        expected = set(plan.tools)
        forced = plan.tools[0] if plan.tools else ""
        self._required_tool = forced
        self._direct_fetch_url = "" if tracking else self._direct_fetch_target(context, plan.tools)
        self._tool_access = plan.access
        self._tool_access.private_context = bool(document or self._inherited_context or self._private_tool_history)
        self._private_tool_history = self._tool_access.private_context
        if document:
            self._tool_access.closed = True
        self._followup_tool = plan.tools[1] if len(plan.tools) > 1 else ""
        self._turn_tools = []
        self._successful_tools = set()
        self._simulated_power = False
        needs_research = tracked_dossier and forced in WEB_READ_TOOLS
        with self._pi_lock:
            if self.pi_session is None and (not tracked_dossier or needs_research):
                self._start_pi()
            active_pi_session = self.pi_session
        capability_only = plan.tools_disabled
        obs.info(logger, "brain.route", "tool route selected",
                 forced_tool=forced or None, capability_only=capability_only,
                 history_turns=len(self.history) // 2,
                 transcript=heard, harness="pi")
        requirement = plan.requirement
        obs.info(logger, "task.requirement", "task requirement classified",
                 **requirement.log_fields(), model=self.model)
        prompt = heard
        if work:
            prompt += "\n\n" + work_prompt(work)
        elif document:
            prompt = model_text("ask.document_grounding") + "\n\n" + documents.render(document) + "\n\n" + heard
        elif context != heard:
            prompt += "\n\n[Aktuelle Aufgabe aus dem Gespräch]\n" + context
        loaded_skills = skills_for_turn(context, requirement, forced_tool=forced)
        if loaded_skills.text:
            obs.info(logger, "skill.loaded", "task skills loaded",
                     skills=",".join(loaded_skills.names))
        instructions = turn_instructions(
            writing_note=tracking and not tracked_dossier,
            append_note=not work and note_append_requested(intent_text(heard)),
            skills=loaded_skills.text,
            asr_hint=asr_prompt_hint(getattr(self, "_last_asr_meta", {})))
        rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
        counter = [0]
        announced = set()
        model_started = time.monotonic()

        def clarify_power(text):
            if self._simulated_power:
                return "Die angezeigten Leistungswerte sind simuliert. " + text
            return text

        def speak_progress(text):
            try:
                self.say(conn, text, rounds, counter, t_start,
                         record=False, timeout_s=PROGRESS_TTS_TIMEOUT_S)
            except VoiceFailure as failure:
                if failure.stage != "tts":
                    raise
                obs.warning(logger, "tts.progress_failed",
                            "optional research announcement could not be spoken",
                            code=failure.code, detail=failure.detail)

        def confirm_saved_note():
            if not rounds["text"]:
                self.send_status(conn, "speaking")
                self.say(conn, self._saved_note_message(self.work_checkpoint["note"]),
                         rounds, counter, t_start)
            return rounds["text"], rounds["first_audio"]

        def finish_with_sources():
            sources = getattr(self, "_turn_sources", None)
            if not (plan.public_lookup and sources is not None and sources.cards):
                return None
            obs.info(logger, "answer.sources_only", "read sources delivered after the model reached its limit")
            return self._speak_work_reply(conn, speak("voice.sources_only"), t_start)

        def on_event(event):
            if event.get("type") == "fluxibri_route":
                warm = parse_warm_header(event.get("warm"))
                surplus_w = parse_surplus_header(event.get("surplus_w"))
                raw_tokens = event.get("tokens")
                tokens = int(raw_tokens) if type(raw_tokens) is int and raw_tokens >= 0 else None
                self._emit_response_route(
                    conn,
                    channel=str(event.get("channel") or ""),
                    model=str(event.get("model") or ""),
                    pool=str(event.get("pool") or ""),
                    tier=str(event.get("tier") or ""),
                    warm=warm,
                    surplus_w=surplus_w,
                    tokens=tokens,
                )
            elif event.get("type") == "tool_execution_start":
                tool = event.get("toolName", "")
                self.send_status(conn, "tool", tool=tool)
                if tool in WEB_READ_TOOLS and tool not in announced:
                    announced.add(tool)
                    speak_progress(speak("work.searching"))
            elif event.get("type") == "tool_execution_end":
                tool = event.get("toolName", "")
                if (tracking and tool == "note_write" and not event.get("isError")
                        and self.work_checkpoint["note"]):
                    confirm_saved_note()
                    return
                writing = (tracking and tool in WEB_READ_TOOLS
                           and not event.get("isError") and self.work_checkpoint["evidence"])
                self.send_status(conn, "writing" if writing else "processing")
                if event.get("isError"):
                    obs.warning(logger, "tool.execution_error",
                                "Pi reported a failed tool attempt",
                                tool=event.get("toolName", ""))

        try:
            if tracking and not work and self._managed_work() and forced in WEB_READ_TOOLS:
                announced.add(forced)
                preamble = (speak("work.reading_page") if forced == "web_fetch"
                            else speak("work.searching"))
                if not tracked_dossier and short_draft(self.work_checkpoint):
                    preamble += speak("work.short_draft")
                speak_progress(preamble)
            if work and work["evidence"]:
                self.send_status(conn, "writing")
                subject = (speak("work.page_ready") if work["steps"][0] == "web_fetch"
                           else speak("work.results_ready"))
                speak_progress(subject + speak("work.working_note"))
            pi_options = plan.pi_options()
            if instructions:
                pi_options["turn_instructions"] = instructions
            if tracking and plan.tools[-1:] == ("note_write",):
                pi_options["finish_after_tool"] = "note_write"
            if tracked_dossier:
                deadline = model_started + float(os.environ.get("CHAIN_PI_TIMEOUT", "180"))
                if needs_research:
                    pi_options.pop("followup_tool", None)
                    pi_options["finish_after_tool"] = forced
                    try:
                        with self._inflight_poller(conn):
                            active_pi_session.prompt(prompt, on_event=on_event, **pi_options)
                    except PiAborted:
                        if not self.work_checkpoint["evidence"]:
                            raise
                if remaining_steps(self.work_checkpoint) == ("note_write",):
                    self.send_status(conn, "writing")

                    def save_dossier(updated):
                        self._save_work(updated)
                        if not self.work_checkpoint["note"]:
                            done, total = dossier_progress(self.work_checkpoint)
                            self.send_status(conn, "writing", sections_done=done,
                                             sections_total=total)
                        return self.work_checkpoint

                    with self._inflight_poller(conn):
                        write_dossier(
                            self.work_checkpoint, save_dossier, gate_url=self.chat_url,
                            model=self.model, binary=os.environ.get("FLUXIBRI_PI_BIN", "pi"),
                            deadline=deadline, notes_dir=self.notes_dir,
                            live_event=lambda ev: self._forward_poller_event(conn, ev),
                        )
                    return confirm_saved_note()
                result = {"text": ""}
            else:
                with self._inflight_poller(conn):
                    result = active_pi_session.prompt(prompt, on_event=on_event, **pi_options)
        except DossierError as error:
            return self._speak_work_reply(conn, speak(str(error)) + " " + dossier_status(),
                                          t_start)
        except PiAborted:
            if self._cancel_event.is_set():
                raise TurnInterrupted(
                    self._cancel_reason or "atd_barge_in",
                    partial_text=rounds["text"],
                    first_audio=rounds["first_audio"],
                    stage="brain",
                )
            if tracking and self.work_checkpoint["note"]:
                return confirm_saved_note()
            raise VoiceFailure("brain_failed", t("voice.brain_failed.headline"),
                               stage="brain", detail="Pi run was aborted",
                               retryable=True, hint=t("work.check_gate_no_retry"))
        except PiTimeout as error:
            self._stop_pi()
            if tracking and self.work_checkpoint["note"]:
                return confirm_saved_note()
            message = t("work.timeout")
            if tracked_dossier and self.work_checkpoint["stage"] == "writing":
                message += " " + dossier_status(spoken=False)
            elif tracking:
                if self.work_checkpoint["evidence"]:
                    message += (t("work.page_read_suffix")
                                if self.work_checkpoint["steps"][0] == "web_fetch"
                                else t("work.evidence_saved"))
                message += t("work.note_not_saved")
            raise VoiceFailure("brain_timeout", message, stage="brain",
                               detail=str(error), retryable=True) from error
        except PiError as error:
            if getattr(self.pi_session, "closed", False) is True:
                self._stop_pi()
            if tracking and self.work_checkpoint["note"]:
                return confirm_saved_note()
            if error.error_type == "output_limit" and (receipt := finish_with_sources()):
                return receipt
            busy = _brain_busy_message(error.error_type, error.status)
            reply_failure = _BRAIN_REPLY_FAILURES.get(error.error_type)
            upstream_failure = (
                error.status in (502, 504)
                or error.error_type in ("upstream", "upstream_error")
            )
            if busy:
                code, message = "brain_busy", busy
            elif reply_failure:
                code, message = reply_failure
                obs.warning(logger, "brain.reply_rejected", "model reply rejected",
                            code=code, served_model=error.response.get("model"),
                            request_id=error.response.get("request_id"))
            elif error.status == 503:
                code = "brain_power_refused"
                message = t("voice.brain_power_refused.headline")
            elif upstream_failure:
                code = "brain_upstream_failed"
                message = t("voice.brain_upstream_failed.headline")
            else:
                code = "brain_failed"
                message = t("voice.brain_failed.headline")
            if tracked_dossier and self.work_checkpoint["stage"] == "writing":
                message += " " + dossier_status(spoken=False)
            elif tracking:
                if self.work_checkpoint["evidence"]:
                    message += t("work.evidence_saved")
                message += t("work.later")
            if busy or reply_failure:
                hint = t("work.retry")
            elif upstream_failure:
                hint = t("work.retry_worker")
            elif error.retry_after:
                hint = t("work.check_gate")
            else:
                hint = t("work.check_gate_no_retry")
            resp_meta = error.response if isinstance(getattr(error, "response", None), dict) else {}
            detail_parts = [f"status={error.status}", str(error)]
            if resp_meta.get("channel"):
                detail_parts.append(f"channel={resp_meta['channel']}")
            if resp_meta.get("request_id"):
                detail_parts.append(f"request_id={resp_meta['request_id']}")
            if error.retry_after:
                detail_parts.append(f"Retry-After={error.retry_after}")
            raise VoiceFailure(
                code, message,
                stage="brain", detail="; ".join(detail_parts),
                retryable=bool(reply_failure) or error.status in (0, 429, 502, 503, 504),
                hint=hint)
        if result.get("stop_reason") == "length" and not (
                tracking and self.work_checkpoint["note"]):
            if receipt := finish_with_sources():
                return receipt
            code, message = _BRAIN_REPLY_FAILURES["output_limit"]
            if tracking:
                message += t("work.later")
            raise VoiceFailure(code, message, stage="brain",
                               retryable=True, hint=fail("voice", "brain_output_limit", "tip"))
        answer = clean_answer(result["text"])
        if tracking and self.work_checkpoint["note"]:
            confirm_saved_note()
        missing = expected - self._successful_tools
        if missing:
            if missing.intersection(WEB_READ_TOOLS):
                answer = (speak("work.resume_unconfirmed") if dated_opening_request(context)
                          else speak("work.research_failed"))
                if "note_write" in missing:
                    answer += speak("work.note_not_written")
            elif "note_write" in missing:
                answer = speak("work.note_write_failed")
            else:
                answer = speak("work.action_failed")
            if tracking:
                answer += speak("work.later")
            obs.warning(logger, "answer.tools_incomplete",
                        "turn ended without all required tools", tools=sorted(missing))
        if answer and not rounds["text"]:
            if self._cancel_event.is_set():
                raise TurnInterrupted(
                    self._cancel_reason or "atd_barge_in",
                    partial_text=rounds["text"],
                    first_audio=rounds["first_audio"],
                    stage="brain",
                )
            _validate_voice_answer(answer)
            self.send_status(conn, "speaking")
            rounds["buf"] += clarify_power(strip_openui_for_speech(answer))
            self.pump_sentences(conn, rounds, counter, t_start, final=True)
        spoken = rounds["text"].strip()
        unbacked_claims = find_unbacked_work_claims(spoken, self._successful_tools)
        if unbacked_claims:
            # The model may describe an artifact it never wrote. Keep the
            # claim visible in the log; a spoken correction belongs to the
            # next turn, not a second voice over the answer.
            obs.warning(logger, "answer.claim_without_tool",
                        "answer claims a written artifact but no tool ran",
                        actions=",".join(unbacked_claims),
                        answer=spoken[:240])
        obs.info(logger, "brain.pi_done", "Pi turn finished",
                 duration_ms=round((time.monotonic() - model_started) * 1000),
                 tool=",".join(self._turn_tools) or None,
                 forced_tool=forced or None, answer_chars=len(rounds["text"]),
                 served_model=result.get("served_model") or None,
                 request_id=result.get("request_id") or None)
        return rounds["text"].strip(), rounds["first_audio"]

    def think_speak(self, conn, heard: str, t_start: float):
        """Dispatch the dialogue turn to the configured shared harness."""
        heard = self._strip_assistant_echo(heard)
        if documents.refers_to_document(heard) and not documents.document_path(heard):
            try:
                self._document_followup = self._read_document_followup(heard)
                self._turn_document_result = self._document_followup
            except documents.DocumentChanged:
                return self._speak_work_reply(conn, speak("voice.document_changed"), t_start)
            except documents.DocumentError:
                return self._speak_work_reply(conn, speak("voice.document_missing"), t_start)
        self._active_conn = conn
        self.send_status(conn, "thinking")
        if self.harness == "pi":
            try:
                return self._think_speak_pi(conn, heard, t_start)
            finally:
                self._active_conn = None
                self._tool_access.closed = True
                self._finish_work_turn()
        # Legacy OpenAI chat adapter remains available with CHAIN_HARNESS=chat.
        """Think out loud: tool rounds are request/response, the FINAL round
        streams SSE through the gate and every finished sentence goes
        straight to the mouth while the engine still has words coming.
        Measured effect (2026-12-01): first audio at ~2.2 s into the turn
        instead of ~5 s behind the whole answer. Returns (text, first_audio).
        """
        messages = [{"role": "system", "content": self._system_prompt()}]
        document = getattr(self, "_document_followup", None)
        for speaker, words in self.history[-8:]:
            messages.append({"role": speaker, "content": words})
        context = self._research_context(heard)
        self._current_heard = context
        plan = plan_turn(context, calibration=load_calibration(), tools=() if document else VOICE_TOOL_NAMES,
                         required_tool="" if document else self._tool_for_turn(context.lower()),
                         capability_only=self.capability_only(heard.lower()),
                         infer_work=context == heard, permission_text=heard)
        instructions = compose_residual_turn_block(
            writing_note=bool(plan.work_steps),
            append_note=note_append_requested(intent_text(heard)),
            asr_hint=asr_prompt_hint(getattr(self, "_last_asr_meta", {})),
            document_grounding=bool(document),
        )
        user_body = documents.render(document) + "\n\n" + heard if document else heard
        user_content = (instructions + "\n\n" + user_body) if instructions else user_body
        messages.append({"role": "user", "content": user_content})
        plan.access.private_context = bool(document or self._inherited_context or self._private_tool_history)
        allowed_tools = [tool for tool in TOOL_SCHEMAS
                         if tool["function"]["name"] in plan.access.allowed()]
        pending = list(plan.tools)
        forced = pending[0] if pending else ""
        direct_fetch_url = self._direct_fetch_target(context, plan.tools)
        capability_only = plan.tools_disabled or bool(document)
        staged = len(pending) > 1
        obs.info(logger, "brain.route", "tool route selected",
                 forced_tool=forced or None, capability_only=capability_only,
                 history_turns=len(self.history) // 2,
                 transcript=heard)
        if capability_only:
            body = suppress_thinking({
                "model": self.model, "messages": messages,
                "max_tokens": int(os.environ.get("CHAIN_MAX_TOKENS", "320")),
                "temperature": float(os.environ.get("CHAIN_TEMPERATURE", "0.0")),
                "stream": True,
            })
        else:
            body = suppress_thinking({
                "model": self.model, "messages": messages,
                "max_tokens": int(os.environ.get("CHAIN_MAX_TOKENS", "320")),
                "temperature": float(os.environ.get("CHAIN_TEMPERATURE", "0.0")),
                "stream": True,
                "tools": allowed_tools,
                "tool_choice": ({"type": "function", "function": {"name": forced}}
                                if forced else "auto"),
            })
        rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
        counter = [0]
        if forced:
            # The model sees the full conversation and proposes the query;
            # transcript-to-query rules cannot resolve references or reliably
            # distinguish an ASR correction from the requested topic.
            body["max_tokens"] = min(int(body["max_tokens"]), TOOL_CALL_MAX_TOKENS)
        released = False
        source_instructions_added = False
        for _round in range(4):
            preparing = plan.prepare and bool(pending) and len(pending) == len(plan.tools)
            body["model"] = SMALL_ROUTE if preparing else plan.model or self.model
            if "tools" in body:
                allowed = plan.access.allowed(next_tool=forced)
                body["tools"] = [tool for tool in allowed_tools
                                 if tool["function"]["name"] in allowed]
                if not body["tools"]:
                    del body["tools"]
                    body.pop("tool_choice", None)
            offered = {tool["function"]["name"] for tool in body.get("tools", [])}
            announced = []

            def announce_tool(call, announced=announced):
                name = (call.get("function") or {}).get("name", "")
                if name not in offered:
                    return
                self.send_status(conn, "tool", tool=name)
                if name in WEB_READ_TOOLS and not announced:
                    # Spoken once, after the model has committed to the real
                    # call. It is stage direction and stays out of the answer.
                    self.say(conn, speak("work.searching"), rounds, counter, t_start,
                             record=False)
                    announced.append(name)

            round_started = time.monotonic()
            obs.info(logger, "brain.round_start", "calling answer model",
                     round=_round + 1, model=self.model,
                     tools_enabled=bool(body.get("tools")),
                     forced_tool=forced or None)
            content, calls = self._stream_round(
                conn, body, rounds, counter, t_start, on_tool=announce_tool,
                required_tier="small" if preparing else plan.floor,
                hold_reply=staged and bool(pending))
            obs.info(logger, "brain.round_done", "answer model round finished",
                     round=_round + 1,
                     duration_ms=round((time.monotonic() - round_started) * 1000),
                     tool_calls=len(calls), answer_chars=len(rounds["text"]))
            if not calls:
                if staged and pending:
                    self.say(conn, speak("voice.dossier_unfinished"),
                             rounds, counter, t_start)
                return rounds["text"].strip(), rounds["first_audio"]
            messages.append({"role": "assistant", "content": content or None,
                             "tool_calls": calls})
            names = []
            web_was_used = False
            forced_ok = False
            for call in calls:
                function = call.get("function") or {}
                try:
                    args = json.loads(function.get("arguments") or "{}")
                except ValueError as error:
                    obs.warning(logger, "tool.bad_arguments",
                                "model emitted invalid tool JSON",
                                tool=function.get("name", ""),
                                arguments=function.get("arguments", "")[:500],
                                error=repr(error))
                    args = None
                name = function.get("name", "")
                names.append(name or "?")
                bindings = ({"url": direct_fetch_url}
                            if name == forced == "web_fetch" and direct_fetch_url else None)
                try:
                    args = plan.access.prepare(name, args, next_tool=forced, offered=offered,
                                               bindings=bindings)
                except ValueError as error:
                    result = str(error)
                else:
                    result = self.run_tool(name, args)
                    self._private_tool_history = plan.access.private_context
                    web_was_used = web_was_used or (
                        name in WEB_READ_TOOLS
                        and not is_tool_error(result))
                if forced and name == forced and not is_tool_error(result):
                    forced_ok = True
                messages.append({"role": "tool", "tool_call_id": call.get("id", ""),
                                 "content": result})
            if web_was_used and not source_instructions_added:
                # Attach source instructions to the trailing tool output rather than
                # mutating messages[0], preserving KV prefix-cache invariance.
                messages[-1]["content"] = (
                    str(messages[-1].get("content") or "") + "\n\n" + source_answer_prompt()
                )
                source_instructions_added = True
            obs.info(logger, "brain.tools_done", "tool round finished",
                     round=_round + 1, tools=names)
            if forced_ok and pending:
                pending.pop(0)
                if pending:
                    forced = pending[0]
                    body["tool_choice"] = {"type": "function", "function": {"name": forced}}
                    body["tools"] = allowed_tools
                    continue
                if staged:
                    forced = ""
                    released = True
            if forced_ok and not released:
                # The hard demand is satisfied. Keep the menu for exactly one
                # more round, free of tool_choice, so a dossier can be
                # searched AND written; after that it closes as before.
                released = True
                forced = ""
                body["tool_choice"] = "auto"
                body["tools"] = allowed_tools
                # One cap for both endings of the released round: a second
                # tool call (its JSON is content) or the final answer.
                body["max_tokens"] = min(
                    int(os.environ.get("CHAIN_MAX_TOKENS", "320")), FINAL_MAX_TOKENS)
                obs.info(logger, "tool.required_released",
                         "forced tool succeeded; one free tool round follows")
                continue
            # the tool menu CLOSES after its round: field-tested, a 9b left
            # in "auto" went note_list→note_write→note_write through an
            # internet question — 45 s of tool shopping on a voice channel.
            body.pop("tools", None)
            body.pop("tool_choice", None)
            body["max_tokens"] = min(
                int(os.environ.get("CHAIN_MAX_TOKENS", "320")), FINAL_MAX_TOKENS)
        return rounds["text"].strip(), rounds["first_audio"]

    def _stream_round(self, conn, body: dict, rounds: dict, counter: list, t_start,
                      on_tool=None, required_tier="", hold_reply=False):
        """One SSE round. A non-event reply (older engine behind the gate)
        degrades to the old one-shot path instead of breaking the voice.

        ``on_tool`` is called for each assembled call before execution. The
        network filler waits for that moment: in the field the model's tool
        round itself took ~9 s, so speaking "Ich schaue ..." before the call
        left the user listening to silence all over again.
        """
        headers = {"Content-Type": "application/json"}
        if required_tier:
            headers["X-Required-Tier"] = required_tier
        request = urllib.request.Request(
            self.chat_url, data=json.dumps(body).encode("utf-8"),
            headers=headers)
        model_started = time.monotonic()
        with self._inflight_poller(conn):
            try:
                response_context = urllib.request.urlopen(request, timeout=90.0)
            except urllib.error.HTTPError as error:
                error_type = error.headers.get("X-Fluxibri-Error-Type", "") if error.headers else ""
                if not error_type and error.headers:
                    error_type = error.headers.get("X-Fluxibri-Error-Code", "")
                if error_type in ("context_window", "context_unavailable"):
                    code, message = _BRAIN_REPLY_FAILURES[error_type]
                    raise VoiceFailure(code, message, stage="brain",
                                       retryable=error_type == "context_unavailable") from error
                busy = _brain_busy_message(error_type, error.code)
                if busy:
                    retry = error.headers.get("Retry-After", "") if error.headers else ""
                    detail = "HTTP %d" % error.code
                    if retry:
                        detail += "; Retry-After=" + retry
                    raise VoiceFailure("brain_busy", busy, stage="brain", detail=detail,
                                       retryable=True, hint=t("voice.retry_later"))
                detail = ""
                try:
                    detail = error.read(500).decode("utf-8", "replace")
                except Exception:
                    pass
                raise VoiceFailure(
                    "brain_http_error",
                    fail("voice", "brain_rejected"),
                    stage="brain", detail="HTTP %s: %s" % (error.code, detail),
                    retryable=error.code >= 500,
                    hint=fail("voice", "brain_rejected", "tip"))
            except (urllib.error.URLError, OSError) as error:
                raise VoiceFailure(
                    "brain_unreachable",
                    fail("voice", "gate_unreachable"),
                    stage="brain", detail=repr(error), retryable=True,
                    hint=fail("voice", "gate_unreachable", "tip"))
            with response_context as response:
                served_model = response.headers.get("X-Power-Model", "")
                served_channel = response.headers.get("X-Fluxibri-Channel", "")
                served_tier = response.headers.get("X-Power-Tier", "")
                warm = parse_warm_header(response.headers.get("X-Fluxibri-Warm"))
                surplus_w = parse_surplus_header(response.headers.get("X-Power-Surplus-W"))
                raw_tokens = response.headers.get("X-Power-Tokens", "")
                try:
                    tokens = int(raw_tokens) if str(raw_tokens).strip() else None
                except ValueError:
                    tokens = None
                if served_model or served_channel:
                    self._emit_response_route(
                        conn,
                        channel=served_channel,
                        model=served_model,
                        tier=served_tier,
                        warm=warm,
                        surplus_w=surplus_w,
                        tokens=tokens,
                    )
                obs.info(logger, "brain.http_connected", "answer model connected",
                         duration_ms=round((time.monotonic() - model_started) * 1000),
                         http_status=getattr(response, "status", None),
                         content_type=response.headers.get("Content-Type", ""))
                ctype = response.headers.get("Content-Type", "")
                if "text/event-stream" not in ctype:
                    try:
                        obj = json.loads(response.read() or b"{}")
                    except ValueError as error:
                        raise VoiceFailure(
                            "brain_bad_response",
                            fail("voice", "brain_invalid"),
                            stage="brain", detail=repr(error), retryable=True,
                            hint=fail("voice", "brain_invalid", "tip"))
                    if not isinstance(obj, dict) or not isinstance(obj.get("choices"), list):
                        raise VoiceFailure(
                            "brain_bad_response",
                            fail("voice", "brain_invalid"),
                            stage="brain", detail=repr(obj)[:1000], retryable=True,
                            hint=fail("voice", "brain_invalid", "tip"))
                    message = (obj.get("choices") or [{}])[0].get("message") or {}
                    text = clean_answer(extract_choice_text(obj))
                    calls = message.get("tool_calls") or []
                    # a tool-choice round may carry "Gerne, ich suche …" beside
                    # the real call. Speaking it before the filler produces two
                    # competing announcements; only the tool round is silent.
                    if text and not calls and not hold_reply:
                        _validate_voice_answer(text)
                        self.say(conn, text, rounds, counter, t_start)
                    for call in calls:
                        if on_tool:
                            on_tool(call)
                    obs.info(logger, "brain.stream_done", "answer response consumed",
                             duration_ms=round((time.monotonic() - model_started) * 1000),
                             content_chars=len(text), tool_calls=len(calls),
                             streaming=False)
                    return text, calls
                parts = []
                by_index = {}
                # Validate the completed reply before any audio. Tool markup can
                # follow a natural sentence or be split across stream chunks.
                for raw in response:
                    if self._cancel_event.is_set():
                        raise TurnInterrupted(
                            self._cancel_reason or "atd_barge_in",
                            partial_text=rounds["text"],
                            first_audio=rounds["first_audio"],
                            stage="brain",
                        )
                    line = raw.decode("utf-8", "replace").strip()
                    if not line.startswith("data:"):
                        continue
                    data = line[5:].strip()
                    if data == "[DONE]":
                        break
                    try:
                        obj = json.loads(data)
                    except ValueError:
                        obs.warning(logger, "brain.bad_stream_event",
                                    "answer model sent invalid SSE JSON",
                                    data=data[:500])
                        continue
                    if isinstance(obj, dict) and obj.get("error"):
                        error = obj.get("error")
                        message = (error.get("message") if isinstance(error, dict)
                                   else str(error))
                        raise VoiceFailure(
                            "brain_stream_error", fail("voice", "brain_aborted"),
                            stage="brain", detail=str(message)[:1000],
                            retryable=True,
                            hint=fail("voice", "brain_invalid", "tip"))
                    delta = ((obj.get("choices") or [{}])[0].get("delta")) or {}
                    frag = delta.get("content")
                    if frag:
                        parts.append(frag)
                    for call in delta.get("tool_calls") or []:
                        slot = by_index.setdefault(call.get("index", 0),
                                                   {"id": "", "type": "function",
                                                    "function": {"name": "", "arguments": ""}})
                        if call.get("id"):
                            slot["id"] = call["id"]
                        fn = call.get("function") or {}
                        if fn.get("name"):
                            slot["function"]["name"] += fn["name"]
                        if fn.get("arguments"):
                            slot["function"]["arguments"] += fn["arguments"]
                calls = [by_index[k] for k in sorted(by_index)]
                reply = strip_model_thought_tags("".join(parts))
                if calls:
                    # The tool wins. Any prose streamed beside its call was a
                    # preamble/announcement and must stay out of the mouth;
                    # on_tool supplies the one honest stage direction instead.
                    for call in calls:
                        if on_tool:
                            on_tool(call)
                elif not hold_reply:
                    _validate_voice_answer(reply)
                    rounds["buf"] += reply
                    self.pump_sentences(conn, rounds, counter, t_start, final=True)
        obs.info(logger, "brain.stream_done", "answer stream consumed",
                 duration_ms=round((time.monotonic() - model_started) * 1000),
                 content_chars=len(reply),
                 tool_calls=len(calls), streaming=True)
        return reply, calls

    SENTENCE_END = re.compile(r"(?<=[.!?…])[\"\"')\]]*\s+")

    def pump_sentences(self, conn, rounds, counter, t_start, final):
        """Speak every sentence followed by whitespace; keep the open tail."""
        pieces = self.SENTENCE_END.split(rounds["buf"])
        rest = pieces.pop()
        if final and rest.strip():
            pieces.append(rest)
            rest = ""
        for piece in pieces:
            self.say(conn, piece, rounds, counter, t_start)
        rounds["buf"] = rest

    @staticmethod
    def spoken_text(text: str) -> str:
        """What a mouth can say: no markdown, no OpenUI DSL, no emoji. (A reply of
        "🍅📝" once wedged the whole turn behind a TTS timeout.)"""
        text = strip_openui_for_speech(text)
        text = re.sub(r"[*_#`>|]", " ", text)
        text = "".join(ch for ch in text if ord(ch) < 0x2500 or ch == "€")
        return re.sub(r"\s+", " ", text).strip()

    def say(self, conn, sentence: str, rounds: dict, counter: list, t_start,
            record: bool = True, *, timeout_s: float = 30.0) -> None:
        if self._cancel_event.is_set():
            raise TurnInterrupted(
                self._cancel_reason or "atd_barge_in",
                partial_text=rounds["text"],
                first_audio=rounds["first_audio"],
                stage="tts",
            )
        text = self.spoken_text(sentence)
        speech = re.sub(r"\[(?:D[1-9][0-9]{0,2}|\d+(?:\s*,\s*\d+)*)\]", "", text)
        speech = re.sub(r"\s+([,.;!?])", r"\1", speech).strip()
        if not speech or not re.search(r"[0-9A-Za-zÄÖÜäöüß]", speech):
            return                                  # nothing a mouth can say
        prefix = b" " if rounds["text"] else b""
        # The mouth delivered it; the ANSWER must learn it too. rounds["text"]
        # feeds history, the echo window and the turn log. Stage directions
        # ("Ich schaue kurz im Netz.") must not become part of that answer:
        # otherwise the assistant remembers announcing a search as its reply.
        if record:
            if not rounds["text"] and self.harness != "pi":
                self.send_status(conn, "speaking")
            rounds["text"] = (rounds["text"] + " " + text) if rounds["text"] else text
            self.send(conn, TEXT, prefix + text.encode("utf-8"))
        rounds["said"] = True
        voice = self.tts_profiles.get(self.tts_tier)
        primary_url = (voice.get("url") if isinstance(voice, dict) else None) or self.tts_url
        tts_fallback = False
        try:
            float_bytes, rate = self._synthesize_speech(primary_url, speech, timeout_s)
        except VoiceFailure as failure:
            if self.tts_tier != "quality" or self.turn_tts_voice is not None:
                raise
            fallback_voice = self.tts_profiles.get("economy")
            fallback_url = (
                fallback_voice.get("url") if isinstance(fallback_voice, dict) else None
            ) or self.tts_url
            if not fallback_url or fallback_url == primary_url:
                raise
            obs.warning(logger, "tts.quality_unavailable",
                        "Quality voice did not produce audio; using economy for this turn",
                        code=failure.code)
            tts_fallback = True
            self._turn_tts_fallback = True
            self.send_activity(
                conn,
                kind="stage",
                stage="tts_fallback",
                detail="Quality voice unavailable; using economy voice",
            )
            self.tts_tier = "economy"
            voice = fallback_voice if isinstance(fallback_voice, dict) else None
            float_bytes, rate = self._synthesize_speech(fallback_url, speech, timeout_s)
        if record and self.turn_tts_voice is None:
            tts_model = (
                str(voice.get("model") or "")
                if isinstance(voice, dict)
                else self._resolve_worker_model("tts", self.tts_url)
            )
            self.turn_tts_voice = {"tier": self.tts_tier, "model": tts_model}
            self.send_activity(
                conn,
                kind="tts",
                tier=self.tts_tier,
                model=tts_model,
                fallback=bool(tts_fallback or getattr(self, "_turn_tts_fallback", False)),
            )
            if voice or tts_model:
                self.send_status(conn, "speaking", tts_voice=self.turn_tts_voice)
            if voice and self.external_grant and not self.legacy_grant:
                try:
                    from fluxibri.api import ControlClient
                    ControlClient(Path(self.control_socket), timeout=1.0).call(
                        "session.tts_voice", session_id=self.external_session_id, tier=self.tts_tier)
                except Exception as error:
                    obs.warning(logger, "session_owner.event_failed",
                                "speech worker could not be published", error=repr(error))
        stride = FRAME_SAMPLES * 4
        self._assistant_playing = True
        try:
            for offset in range(0, len(float_bytes), stride):
                if self._cancel_event.is_set():
                    raise TurnInterrupted(
                        self._cancel_reason or "atd_barge_in",
                        partial_text=rounds["text"],
                        first_audio=rounds["first_audio"],
                        stage="tts",
                    )
                chunk = float_bytes[offset:offset + stride]
                try:
                    self.send(conn, FRAME, struct.pack("<If", counter[0], STEP_MS) + chunk)
                except OSError:
                    raise ClientGone()                   # the room emptied; stop talking
                counter[0] += 1
                if rounds["first_audio"] is None:
                    rounds["first_audio"] = time.monotonic() - t_start
                    obs.info(logger, "tts.first_audio", "first audio frame sent",
                             frame=counter[0] - 1, chars=len(text),
                             first_audio_ms=round(rounds["first_audio"] * 1000))
                if self._cancel_event.wait(SEND_PACE):
                    raise TurnInterrupted(
                        self._cancel_reason or "atd_barge_in",
                        partial_text=rounds["text"],
                        first_audio=rounds["first_audio"],
                        stage="tts",
                    )
        finally:
            self._assistant_playing = False
        obs.debug(logger, "tts.sentence_done", "sentence sent to client",
                  chars=len(text), frames=counter[0], sample_rate=rate)

    def _synthesize_speech(self, url: str, speech: str, timeout_s: float) -> tuple[bytes, int]:
        tts_started = time.monotonic()
        try:
            raw = post_bytes(
                url,
                json.dumps({"text": speech, "voice": self.voice}).encode("utf-8"),
                "application/json", timeout_s)
        except urllib.error.HTTPError as error:
            detail = ""
            try:
                detail = error.read(500).decode("utf-8", "replace")
            except Exception:
                pass
            raise VoiceFailure(
                "tts_http_error", fail("voice", "tts_rejected"),
                stage="tts", detail="HTTP %s: %s" % (error.code, detail),
                retryable=True, hint=fail("voice", "tts_rejected", "tip"))
        except (urllib.error.URLError, OSError) as error:
            raise VoiceFailure(
                "tts_unreachable", fail("voice", "tts_offline"),
                stage="tts", detail=repr(error), retryable=True,
                hint=fail("voice", "tts_offline", "tip"))
        obs.debug(logger, "tts.response", "TTS audio received",
                  duration_ms=round((time.monotonic() - tts_started) * 1000),
                  chars=len(speech), wav_bytes=len(raw))
        try:
            pcm, rate = wav_pcm16(raw)
        except (WorkerError, EOFError, wave.Error) as error:
            raise VoiceFailure(
                "tts_bad_audio", fail("voice", "tts_unreadable"),
                stage="tts", detail=repr(error), retryable=True,
                hint=fail("voice", "tts_unreadable", "tip"))
        if rate <= 0:
            raise VoiceFailure(
                "tts_bad_audio", fail("voice", "tts_unreadable"),
                stage="tts", detail="invalid sample rate %r" % rate,
                retryable=True,
                hint=fail("voice", "tts_unreadable", "tip"))
        float_bytes = resample_to_48k(pcm, rate)
        if not float_bytes:
            raise VoiceFailure(
                "tts_empty_audio", fail("voice", "tts_empty"),
                stage="tts", detail="0 samples", retryable=True,
                hint=fail("voice", "tts_empty", "tip"))
        return float_bytes, rate


def _release_grant_on_signal(server, signum, frame):
    """A killed chain must not steal the household's one voice slot for the
    grant's whole life — its first deployment proved the need twice: the
    function had been lost in a refactor and the NameError leaked a grant."""
    try:
        if server.active_grant is not None:
            server.active_grant.end()
            obs.info(logger, "grant.released_on_signal",
                     "grant released during signal shutdown", signal=signum)
    finally:
        raise SystemExit(0)


def serve_forever(path: str) -> None:
    try:
        os.unlink(path)
    except FileNotFoundError:
        pass
    import atexit
    # whoever ends us (signal, exception, the friendlier SystemExit), the
    # socket file must not outlive the listener — a corpse in the path is
    # how a readiness check starts a war with pkill (2026-12-02)
    atexit.register(lambda: os.path.exists(path) and os.unlink(path))
    listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    listener.bind(path)
    os.chmod(path, 0o600)
    listener.listen(1)
    server = ChainServer(path)
    import signal as _signal
    import threading as _threading
    if _threading.current_thread() is _threading.main_thread():
        # a library caller running the server on a worker thread gets the
        # socket without the signal rights (ValueError guard, probe runs)
        for _sig in (_signal.SIGTERM, _signal.SIGINT):
            _signal.signal(_sig, lambda num, frame: _release_grant_on_signal(server, num, frame))
    obs.info(logger, "server.config", "voice chain configuration",
             socket=path, brain_url=server.chat_url, model=server.model,
             asr_mode=server.asr_mode, asr_url=server.asr_url,
             tts_url=server.tts_url, voice=server.voice,
             gate_url=server.gate_url or None,
             log_level=os.environ.get("FLUXIBRI_LOG_LEVEL", "INFO"),
             log_json=os.environ.get("FLUXIBRI_LOG_JSON") or None)
    obs.info(logger, "server.listening", "voice chain listening",
             socket=path, brain_model=server.model,
             chat_url=server.chat_url, asr_mode=server.asr_mode)

    def probe_dependency(name, url):
        """Report reachability without making startup depend on a worker."""
        started_probe = time.monotonic()
        try:
            parsed = urllib.parse.urlsplit(url)
            port = parsed.port or (443 if parsed.scheme == "https" else 80)
            with socket.create_connection((parsed.hostname, port), timeout=2.0):
                pass
            if name in ("asr", "tts") and parsed.scheme in ("http", "https") and parsed.netloc:
                health_url = urllib.parse.urlunsplit(
                    (parsed.scheme, parsed.netloc, "/health", "", "")
                )
                try:
                    with open_endpoint(health_url, timeout=1.5) as response:
                        if getattr(response, "status", 200) == 200:
                            data = json.loads(response.read(8192).decode("utf-8", "replace"))
                            if isinstance(data, dict) and isinstance(data.get("model"), str):
                                model_name = data["model"].strip()[:120]
                                server._worker_models[url] = model_name
                                server._worker_models[name] = model_name
                except Exception:
                    pass
            obs.info(logger, "dependency.reachable", "worker reachable",
                     dependency=name, url=url, host=parsed.hostname, port=port,
                     duration_ms=round((time.monotonic() - started_probe) * 1000))
        except (OSError, ValueError) as error:
            obs.warning(logger, "dependency.unreachable",
                        "worker not reachable at startup",
                        dependency=name, url=url, error=repr(error),
                        duration_ms=round((time.monotonic() - started_probe) * 1000))

    for dependency, url in (("brain", server.chat_url),
                            ("asr", server.asr_url),
                            ("tts", server.tts_url),
                            ("powergate", (server.gate_url + "/power")
                             if server.gate_url else "")):
        if url:
            threading.Thread(target=probe_dependency,
                             args=(dependency, url), daemon=True).start()
    try:
        if server.asr_mode == "local":
            # pay the cold-start (model load + warm-up) at boot, not inside the
            # user's first turn — measured 2.56 s vs 0.5 s when it was pre-paid
            threading.Thread(target=server.ear._ensure, daemon=True).start()
        while True:
            conn, _ = listener.accept()
            with conn:
                try:
                    server.serve_client(conn)
                except (ConnectionError, OSError) as error:
                    obs.warning(logger, "server.client_dropped",
                                "client connection failed",
                                error=repr(error))
                except Exception as error:
                    obs.error(logger, "server.internal_error",
                              "unhandled voice server error", error=repr(error))
                    logger.exception("unhandled voice server error")
            if os.environ.get("FLUXIBRI_SINGLE_SESSION") == "1":
                return
    finally:
        server.ear.close()
        try:
            listener.close()
        except OSError:
            pass
        try:
            os.unlink(path)
        except OSError:
            pass


def main(argv=None) -> None:
    parser = argparse.ArgumentParser(description="Fluxibri Voice runtime server.")
    parser.add_argument(
        "--turn-detector",
        choices=("dsp", *TURN_BACKENDS),
        default=None,
        help="Optional local turn-detector backend (default: dsp).",
    )
    parser.add_argument(
        "--turn-model-dir",
        default=None,
        help="Optional offline model directory for staged turn-detector weights.",
    )
    args = parser.parse_args(argv)
    if args.turn_detector is not None:
        os.environ["FLUXIBRI_TURN_DETECTOR"] = args.turn_detector
    if args.turn_model_dir is not None:
        os.environ["FLUXIBRI_TURN_MODEL_DIR"] = args.turn_model_dir
    obs.configure_logging("fluxibri_voice")
    path = os.environ.get("CHAIN_SOCKET") or os.environ.get("HARU_SOCKET") or \
        os.path.join(os.environ.get("TMPDIR", "/tmp"), "voice.sock")
    serve_forever(path)


if __name__ == "__main__":
    main()
