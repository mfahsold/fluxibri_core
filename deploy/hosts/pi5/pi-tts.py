#!/usr/bin/env python3
"""tiny-voca-de speaking worker on the Pi 5 (ONNX + optional Vocos, no GPU).

POST /tts {"text": "...", "voice": "DE-F"|"DE-M", "speed": 1.0}
     -> audio/wav 24 kHz mono
GET  /health -> {"status":"ok","model":"tiny-voca-de"}

Pinned to tiny-voca-de v0.1.2 (code) and the v0.1.1 release model, which
is still the newest speech model. Both ONNX and the optional v0.1.2 Vocos
post-filters carry the upstream AI-generated watermark. The default
post-filter is Vocos big: on the Pi 5 it removes the metallic 2–5 kHz edge
while staying about 24× realtime.

Protocol notes copied from marselnenaj/tiny-voca-de scripts/compare_de.py:
the exported graph takes tokens/stress/voice/speed/pitch_shift/pitch_range
and returns waveform plus per-token durations (durations unused here).
Sentence-splitting and phonemization are the repo's own, so a word can
never drift between the repo's numbers and this worker's audio.
"""
import io, json, math, os, re, socket, sys, threading, types, wave
from pathlib import Path

os.environ.setdefault("TINY_VOCA_FRONTEND", "de")
REPO = Path(os.environ.get("TINY_VOCA_HOME", "/opt/voice/tiny-voca-de"))
sys.path.insert(0, str(REPO / "src"))

import numpy as np
import onnxruntime as ort
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# tiny_voca.__init__ imports the torch training model. The ONNX worker only
# needs the text frontend, so expose the package directory as a namespace
# instead of executing that __init__. Vocos loads torch explicitly below
# when enabled; the plain ONNX path stays light.
_pkg = types.ModuleType("tiny_voca")
_pkg.__path__ = [str(REPO / "src" / "tiny_voca")]
_pkg.__package__ = "tiny_voca"
sys.modules["tiny_voca"] = _pkg
from tiny_voca.text import phonemize

# tiny_voca.infer imports torch even for its two text helpers.  The Pi runs
# the ONNX graph and does not need a multi-GB training runtime, so keep these
# two small, documented text rules here instead of importing infer.
_NOT_AN_END = re.compile(
    r"(?:(?:^|(?<=[\s(]))(?:ca|bzw|usw|vgl|ggf|evtl|inkl|exkl|zzgl|bspw|sog|"
    r"nr|str|tel|abs|hr|fr|dr|prof|st|mio|mrd|jh|jan|feb|mär|apr|jun|jul|"
    r"aug|sep|sept|okt|nov|dez|[a-zäöü])|\d)\.$", re.IGNORECASE)
_SENTENCE_END = re.compile(
    r"(?:(?<=[.!?…])|(?<=[.!?…][\"')\]“»]))\s+(?=[\"'(\[„»]?[A-ZÄÖÜ0-9])")


def finished(text):
    """Add a final full stop unless the text already ends in punctuation."""
    body = str(text).rstrip()
    if not body:
        return body
    last = body.split()[-1]
    if any(ch.isalnum() for ch in last):
        marked = last.rstrip("\"'”’)]»")[-1:] in tuple(".!?…,;:")
    else:
        marked = any(ch in ".!?…" for ch in last) or last in (",", ";", ":")
    return body if marked else body + "."


def sentences(text):
    """German sentence split matching tiny_voca.infer for our short replies."""
    parts, current = [], ""
    for piece in _SENTENCE_END.split(" ".join(str(text).split()).strip()):
        current = f"{current} {piece}" if current else piece
        if not _NOT_AN_END.search(current):
            parts.append(current)
            current = ""
    if current:
        parts.append(current)
    return [part for part in parts if any(ch.isalnum() for ch in part)]

CFG = json.loads((REPO / "tiny-voca-de.json").read_text(encoding="utf-8"))
SESSION_OPTIONS = ort.SessionOptions()
# Let the shared Pi cores run Vosk and the Vocos filter between ONNX kernels.
SESSION_OPTIONS.add_session_config_entry("session.intra_op.allow_spinning", "0")
SESSION = ort.InferenceSession(str(REPO / "tiny-voca-de.onnx"),
                               sess_options=SESSION_OPTIONS,
                               providers=["CPUExecutionProvider"])
VOICES = {name: i for i, name in enumerate(CFG["voices"])}
RATE = int(CFG["sample_rate"])
ONE = lambda v: np.array([v], np.float32)

# Vocos is deliberately chosen by environment: "big" (default), "small",
# "off", or an absolute path to another release-compatible post-filter. It
# needs torch, so import it only when enabled. The filter runs on the joined
# sentence audio to avoid seams.
VOCOS_SETTING = os.environ.get("TINY_VOCA_VOCOS", "big").strip()
VOCOS_NAME = VOCOS_SETTING.lower()
if VOCOS_NAME in ("", "off", "none", "0", "false"):
    VOCOS_PATH = None
elif VOCOS_NAME in ("big", "small"):
    VOCOS_PATH = REPO / ("tiny-voca-de-vocos-%s.pt" % VOCOS_NAME)
else:
    VOCOS_PATH = Path(VOCOS_SETTING).expanduser()
VOCOS = None
VOCOS_LABEL = "off"
if VOCOS_PATH is not None:
    import torch
    from tiny_voca.vocos import load_vocos
    VOCOS = load_vocos(VOCOS_PATH, device="cpu")
    VOCOS_LABEL = VOCOS_NAME if VOCOS_NAME in ("big", "small") else VOCOS_PATH.name

# Version info is read from the checked-out upstream repository and the
# release marker written by scripts/install_pi_tts.sh.  Keep /health cheap:
# no GitHub request in the serving path.
def _version():
    try:
        import tiny_voca
        code = getattr(tiny_voca, "__version__", "") or ""
    except Exception:
        code = ""
    marker = REPO / "fluxibri-tts-release.json"
    try:
        release = json.loads(marker.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        release = {}
    return {"code": code or release.get("code", "unknown"),
            "model": release.get("model", "unknown"),
            "model_sha256": release.get("model_sha256", ""),
            "vocos": VOCOS_LABEL}


VERSION = _version()


_infer_lock = threading.Lock()   # espeak-ng keeps global C state: two
                                 # concurrent /tts calls once wedged inference 30s

SPEAKABLE = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
SPEAKABLE += "äöüÄÖÜß0123456789 .,;:!?'-()/ "


def clean(text):
    return "".join(ch if ch in SPEAKABLE else " " for ch in str(text)).replace("  ", " ")


def synth(text, voice="DE-F", speed=1.0):
    with _infer_lock:
        return synth_locked(clean(text), voice, speed)


def synth_locked(text, voice, speed):
    index = VOICES.get(voice, 0)
    parts = []
    for sentence in sentences(finished(text)):
        phones = phonemize(sentence)
        feed = {"tokens": np.array([phones.ids], np.int64),
                "stress": np.array([phones.stress], np.int64),
                "voice": np.array([index], np.int64),
                "speed": ONE(speed), "pitch_shift": ONE(0.0),
                "pitch_range": ONE(1.0)}
        parts.append(SESSION.run(["audio"], feed)[0][0])
    audio = np.concatenate(parts) if parts else np.zeros(1, np.float32)
    if VOCOS is not None:
        with torch.inference_mode():
            audio = VOCOS(torch.from_numpy(audio)[None])[0].numpy()
    # The post-filter can overshoot full scale (measured 1.05 on one reply).
    # Scale the whole utterance instead of clipping it into distortion. The
    # plain ONNX path keeps its existing behaviour.
    if VOCOS is not None:
        peak = float(np.max(np.abs(audio))) if audio.size else 0.0
        if peak > 0.99:
            audio = audio * (0.99 / peak)
    pcm = (np.clip(audio, -1.0, 1.0) * 32767).astype("<i2")
    buf = io.BytesIO()
    with wave.open(buf, "wb") as handle:
        handle.setnchannels(1); handle.setsampwidth(2)
        handle.setframerate(RATE); handle.writeframes(pcm.tobytes())
    return buf.getvalue()


MAX_BODY_BYTES = 16 * 1024 * 1024
CLIENT_TIMEOUT_S = 30.0


class Handler(BaseHTTPRequestHandler):
    timeout = CLIENT_TIMEOUT_S

    def _send_json(self, status, payload):
        body = json.dumps(payload).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/health":
            self._send_json(200, {"status": "ok", "model": "tiny-voca-de",
                                  "voices": list(VOICES),
                                  "version": VERSION})
        else:
            self.send_error(404)

    def do_POST(self):
        if self.path != "/tts":
            return self.send_error(404)
        lengths = self.headers.get_all("Content-Length") or []
        if self.headers.get("Transfer-Encoding") is not None or len(lengths) != 1:
            self.close_connection = True
            return self._send_json(400, {"error": {"type": "request", "message": "missing or invalid Content-Length"}})
        try:
            length = int(lengths[0])
        except (KeyError, ValueError):
            self.close_connection = True
            return self._send_json(400, {"error": {"type": "request", "message": "invalid Content-Length"}})
        if length < 0:
            self.close_connection = True
            return self._send_json(400, {"error": {"type": "request", "message": "invalid Content-Length"}})
        if length > MAX_BODY_BYTES:
            self.close_connection = True
            return self._send_json(413, {"error": {"type": "request", "message": "request body exceeds 16 MiB"}})
        try:
            raw_body = self.rfile.read(length) if length else b""
        except (TimeoutError, socket.timeout):
            self.close_connection = True
            return self._send_json(408, {"error": {"type": "request", "message": "request body read timed out"}})
        if len(raw_body) != length:
            self.close_connection = True
            return self._send_json(400, {"error": {"type": "request", "message": "incomplete request body"}})
        try:
            req = json.loads(raw_body)
        except ValueError:
            return self._send_json(400, {"error": {"type": "request", "message": "invalid JSON body"}})
        if not isinstance(req, dict):
            return self._send_json(400, {"error": {"type": "request", "message": "JSON body must be an object"}})
        raw_speed = req.get("speed", 1.0)
        if isinstance(raw_speed, bool):
            return self._send_json(400, {"error": {"type": "request", "message": "invalid speed"}})
        try:
            speed = float(raw_speed)
        except (TypeError, ValueError):
            return self._send_json(400, {"error": {"type": "request", "message": "invalid speed"}})
        if not math.isfinite(speed) or speed <= 0.0:
            return self._send_json(400, {"error": {"type": "request", "message": "invalid speed"}})
        try:
            wav = synth(req.get("text", ""), req.get("voice", "DE-F"), speed)
        except Exception as error:  # never a silent 200
            sys.stderr.write("tts synthesis failed (%s)\n" % type(error).__name__)
            return self._send_json(500, {"error": {"type": "tts", "message": "speech synthesis failed"}})
        self.send_response(200)
        self.send_header("Content-Type", "audio/wav")
        self.send_header("Content-Length", str(len(wav)))
        self.end_headers(); self.wfile.write(wav)

    def log_message(self, fmt, *args):
        sys.stderr.write("%s - %s\n" % (self.address_string(), fmt % args))


if __name__ == "__main__":
    port = int(os.environ.get("TINY_VOCA_PORT", "8085"))
    bind = os.environ.get("TINY_VOCA_BIND", "0.0.0.0")
    server = ThreadingHTTPServer((bind, port), Handler)
    server.daemon_threads = True
    server.serve_forever()
