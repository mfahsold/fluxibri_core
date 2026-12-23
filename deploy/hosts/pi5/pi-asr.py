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
import logging
import os
import wave
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from socket import timeout as SocketTimeout

MODEL_DIR = "/opt/voice/asr/models/vosk-model-de-0.21"
MAX_WAV_BYTES = 4 * 1024 * 1024
REQUEST_IDLE_TIMEOUT_S = 5
log = logging.getLogger(__name__)

def transcribe_wav(raw: bytes, recognizer) -> str:
    with wave.open(io.BytesIO(raw), "rb") as handle:
        if handle.getnchannels() != 1 or handle.getsampwidth() != 2:
            raise ValueError("expected mono 16-bit WAV")
        rec = recognizer(handle.getframerate())
        while True:
            data = handle.readframes(4000)
            if not data:
                break
            rec.AcceptWaveform(data)
        return json.loads(rec.FinalResult())["text"].strip()


class Handler(BaseHTTPRequestHandler):
    def setup(self):
        super().setup()
        self.connection.settimeout(REQUEST_IDLE_TIMEOUT_S)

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
        try:
            size = int(self.headers.get("Content-Length", 0))
            if size <= 0:
                raise ValueError("invalid length")
        except ValueError:
            return self._error(400, "A WAV body is required.")
        if size > MAX_WAV_BYTES:
            return self._error(413, "The WAV body is too large.")
        try:
            raw = self.rfile.read(size)
            if len(raw) != size:
                raise ValueError("incomplete body")
            text = transcribe_wav(raw, self.server.recognizer)
        except (SocketTimeout, TimeoutError):
            return self._error(408, "The upload stalled.")
        except (ValueError, EOFError, wave.Error):
            return self._error(400, "Expected a complete mono 16-bit WAV.")
        except Exception as error:  # Vosk can fail after accepting valid audio.
            log.error("Speech recognition failed (%s).", type(error).__name__)
            return self._error(500, "The speech worker could not recognize the audio.")
        self._send(200, "application/json", json.dumps({"text": text}).encode())

    def _error(self, status, message):
        self.close_connection = True
        self._send(status, "application/json", json.dumps(
            {"error": {"type": "asr", "message": message}}).encode())


if __name__ == "__main__":
    from vosk import KaldiRecognizer, Model, SetLogLevel

    SetLogLevel(-1)
    model = Model(MODEL_DIR)
    port = int(os.environ.get("ASR_PORT", "8086"))
    bind = os.environ.get("ASR_BIND", "0.0.0.0")
    with ThreadingHTTPServer((bind, port), Handler) as server:
        server.recognizer = lambda rate: KaldiRecognizer(model, rate)
        server.serve_forever()
