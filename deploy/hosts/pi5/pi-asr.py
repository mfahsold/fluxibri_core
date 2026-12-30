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

def transcribe_wav_meta(raw: bytes, recognizer) -> dict:
    with wave.open(io.BytesIO(raw), "rb") as handle:
        if handle.getnchannels() != 1 or handle.getsampwidth() != 2:
            raise ValueError("expected mono 16-bit WAV")
        rate = handle.getframerate()
        if rate <= 0:
            raise ValueError("expected positive sample rate")
        frames = handle.getnframes()
        rec = recognizer(rate)
        if hasattr(rec, "SetWords"):
            try:
                rec.SetWords(True)
            except Exception:
                pass
        while True:
            data = handle.readframes(4000)
            if not data:
                break
            rec.AcceptWaveform(data)
        payload = json.loads(rec.FinalResult())
    text = str(payload.get("text") or "").strip()
    out = {"text": text, "lang": "de"}
    if rate > 0 and frames >= 0:
        out["duration_s"] = round(frames / float(rate), 3)
    words = payload.get("result")
    if isinstance(words, list):
        confs = [w["conf"] for w in words
                 if isinstance(w, dict) and type(w.get("conf")) in (int, float)]
        if confs:
            out["confidence"] = round(sum(confs) / len(confs), 3)
    return out


def transcribe_wav(raw: bytes, recognizer) -> str:
    return transcribe_wav_meta(raw, recognizer)["text"]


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
        if hasattr(self.headers, "get_all"):
            lengths = self.headers.get_all("Content-Length") or []
            transfer = self.headers.get_all("Transfer-Encoding") or []
        else:
            raw_len = self.headers.get("Content-Length")
            lengths = [raw_len] if raw_len is not None else []
            raw_te = self.headers.get("Transfer-Encoding")
            transfer = [raw_te] if raw_te is not None else []
        if transfer or len(lengths) != 1:
            return self._error(400, "A single Content-Length without Transfer-Encoding is required.")
        try:
            size = int(lengths[0])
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
            result = transcribe_wav_meta(raw, self.server.recognizer)
        except (SocketTimeout, TimeoutError):
            return self._error(408, "The upload stalled.")
        except (ValueError, EOFError, wave.Error):
            return self._error(400, "Expected a complete mono 16-bit WAV.")
        except Exception as error:  # Vosk can fail after accepting valid audio.
            log.error("Speech recognition failed (%s).", type(error).__name__)
            return self._error(500, "The speech worker could not recognize the audio.")
        self._send(200, "application/json", json.dumps(result).encode())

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
        server.daemon_threads = True
        server.recognizer = lambda rate: KaldiRecognizer(model, rate)
        server.serve_forever()
