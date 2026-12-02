#!/usr/bin/env python3
"""tiny-voca-de speaking worker on the Pi 5 (ONNX, no GPU, no torch).

POST /tts {"text": "...", "voice": "DE-F"|"DE-M", "speed": 1.0}
     -> audio/wav 24 kHz mono
GET  /health -> {"status":"ok","model":"tiny-voca-de"}

Protocol notes copied from marselnenaj/tiny-voca-de scripts/compare_de.py:
the exported graph takes tokens/stress/voice/speed/pitch_shift/pitch_range
and returns waveform plus per-token durations (durations unused here).
Sentence-splitting and phonemization are the repo's own, so a word can
never drift between the repo's numbers and this worker's audio.
"""
import io, json, os, sys, wave
from pathlib import Path

os.environ.setdefault("TINY_VOCA_FRONTEND", "de")
REPO = Path("/opt/voice/tiny-voca-de")
sys.path.insert(0, str(REPO / "src"))

import numpy as np
import onnxruntime as ort
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import threading

from tiny_voca.text import phonemize
from tiny_voca.infer import sentences, finished

CFG = json.loads((REPO / "tiny-voca-de.json").read_text(encoding="utf-8"))
SESSION = ort.InferenceSession(str(REPO / "tiny-voca-de.onnx"),
                               providers=["CPUExecutionProvider"])
VOICES = {name: i for i, name in enumerate(CFG["voices"])}
RATE = int(CFG["sample_rate"])
ONE = lambda v: np.array([v], np.float32)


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
    pcm = (np.clip(audio, -1.0, 1.0) * 32767).astype("<i2")
    buf = io.BytesIO()
    with wave.open(buf, "wb") as handle:
        handle.setnchannels(1); handle.setsampwidth(2)
        handle.setframerate(RATE); handle.writeframes(pcm.tobytes())
    return buf.getvalue()


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/health":
            body = json.dumps({"status": "ok", "model": "tiny-voca-de",
                               "voices": list(VOICES)}).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers(); self.wfile.write(body)
        else:
            self.send_error(404)

    def do_POST(self):
        if self.path != "/tts":
            return self.send_error(404)
        try:
            req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            wav = synth(req.get("text", ""), req.get("voice", "DE-F"),
                        float(req.get("speed", 1.0)))
        except Exception as error:  # never a silent 200
            body = json.dumps({"error": {"type": "tts", "message": repr(error)}}).encode()
            self.send_response(500)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers(); self.wfile.write(body)
            return
        self.send_response(200)
        self.send_header("Content-Type", "audio/wav")
        self.send_header("Content-Length", str(len(wav)))
        self.end_headers(); self.wfile.write(wav)

    def log_message(self, fmt, *args):
        sys.stderr.write("%s - %s\n" % (self.address_string(), fmt % args))


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8085), Handler).serve_forever()
