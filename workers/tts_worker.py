"""HTTP and PCM WAV contracts shared by local speech synthesis workers."""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import io
import json
import logging
import threading
import wave


VOICES = ("DE-F", "DE-M")
MAX_BODY = 16 * 1024
MAX_TEXT = 1200
MAX_AUDIO_S = 120


def pcm16_wav(samples, sample_rate):
    import numpy

    if (samples.ndim != 1 or not 0 < samples.size <= MAX_AUDIO_S * sample_rate
            or not numpy.isfinite(samples).all()):
        raise ValueError("The speech worker did not produce bounded mono audio.")
    pcm = (samples.clip(-1, 1) * 32767).astype("<i2")
    with io.BytesIO() as data:
        with wave.open(data, "wb") as audio:
            audio.setparams((1, 2, sample_rate, 0, "NONE", "not compressed"))
            audio.writeframes(pcm.tobytes())
        return data.getvalue()


class Server(ThreadingHTTPServer):
    def __init__(self, address, engine, worker_name="Speech"):
        super().__init__(address, Handler)
        self.engine = engine
        self.worker_name = worker_name
        self.synth_slot = threading.Lock()


class Handler(BaseHTTPRequestHandler):
    def setup(self):
        super().setup()
        self.connection.settimeout(5)

    def log_message(self, _format, *args):
        pass

    def reply(self, status, body, content_type="application/json"):
        self.send_response(status)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def fail(self, status, message):
        self.reply(status, json.dumps({"error": {"type": "tts", "message": message}}).encode())

    def do_GET(self):
        if self.path != "/health":
            return self.fail(404, "Unknown speech endpoint.")
        self.reply(200, json.dumps(self.server.engine.health).encode())

    def do_POST(self):
        if self.path != "/tts":
            return self.fail(404, "Unknown speech endpoint.")
        try:
            size = int(self.headers.get("Content-Length", 0))
            if not 0 < size <= MAX_BODY:
                return self.fail(413, "The speech request has an invalid size.")
            payload = json.loads(self.rfile.read(size))
            text = payload.get("text", "").strip()
            voice = payload.get("voice", VOICES[0])
            if not 0 < len(text) <= MAX_TEXT or not any(c.isalnum() for c in text):
                raise ValueError("Invalid text")
            if voice not in VOICES or payload.get("speed", 1) != 1:
                return self.fail(400, "Choose DE-F or DE-M and use the standard speech speed.")
            supported = getattr(self.server.engine, "supported_voices", VOICES)
            if voice not in supported:
                return self.fail(400, "The requested voice is not supported by this worker.")
        except (AttributeError, OSError, TypeError, ValueError):
            return self.fail(400, "Supply a short text in a JSON speech request.")
        if not self.server.synth_slot.acquire(blocking=False):
            return self.fail(503, "The speech worker is busy.")
        try:
            audio = self.server.engine.synth(text, voice)
        except (ValueError, RuntimeError) as error:
            name = self.server.worker_name
            logging.error("%s synthesis failed (%s).", name, type(error).__name__)
            return self.fail(502, f"The {name} worker could not synthesize speech.")
        finally:
            self.server.synth_slot.release()
        self.reply(200, audio, "audio/wav")
