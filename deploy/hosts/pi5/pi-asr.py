#!/usr/bin/env python3
"""Vosk German ASR worker on the Pi 5 — the ear of the split voice chain.

POST /asr   body: mono 16-bit WAV (any rate, read from the header)
     -> {"text": "..."}
GET  /health -> {"status":"ok","model":"vosk-de-0.21"}

Chosen by measurement on this board (2026-12-01, TTS-round-trip bench,
five household sentences): 0.61 s median for ~3 s of speech (5x realtime,
4.0% word difference) — faster and steadier than whisper-base int8 here
(4.5 s median). Vosk streams, so a live mic can feed it chunks; this
endpoint takes a finished utterance because the chain's client already
owns the turn boundary.
"""
import io
import json
import os
import sys
import wave
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

MODEL_DIR = "/opt/voice/asr/models/vosk-model-de-0.21"

_kaldi_noise = open(os.devnull, "w")
_real_stderr = sys.stderr
sys.stderr = _kaldi_noise          # kaldi logs its whole load on stderr
from vosk import KaldiRecognizer, Model
_MODEL = Model(MODEL_DIR)
sys.stderr = _real_stderr


def transcribe_wav(raw: bytes) -> str:
    with wave.open(io.BytesIO(raw), "rb") as handle:
        if handle.getnchannels() != 1 or handle.getsampwidth() != 2:
            raise ValueError("expected mono 16-bit WAV")
        rec = KaldiRecognizer(_MODEL, handle.getframerate())
        while True:
            data = handle.readframes(4000)
            if not data:
                break
            rec.AcceptWaveform(data)
        return json.loads(rec.FinalResult())["text"].strip()


class Handler(BaseHTTPRequestHandler):
    def _send(self, code, ctype, body):
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/health":
            self._send(200, "application/json", json.dumps(
                {"status": "ok", "model": "vosk-de-0.21"}).encode())
        else:
            self.send_error(404)

    def do_POST(self):
        if self.path != "/asr":
            return self.send_error(404)
        raw = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        try:
            text = transcribe_wav(raw)
        except Exception as error:      # a confused ear says so, never hushes
            return self._send(500, "application/json", json.dumps(
                {"error": {"type": "asr", "message": repr(error)}}).encode())
        self._send(200, "application/json", json.dumps({"text": text}).encode())

    def log_message(self, fmt, *args):
        sys.stderr.write("%s - %s\n" % (self.address_string(), fmt % args))


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8086), Handler).serve_forever()
