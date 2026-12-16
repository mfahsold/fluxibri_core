import importlib.util
import json
import os
from pathlib import Path
import tempfile
import threading
from types import SimpleNamespace
import unittest
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.request import Request, urlopen


WORKER = Path(__file__).resolve().parents[2] / "workers" / "phonon-tts" / "server.py"
SPEC = importlib.util.spec_from_file_location("phonon_worker", WORKER)
phonon = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(phonon)


class PhononWorkerTest(unittest.TestCase):
    def test_normalization_language_cannot_override_checkpoint_language(self):
        english = SimpleNamespace(TTS=lambda *_args, **_kwargs: SimpleNamespace(languages=["en"]))
        with tempfile.TemporaryDirectory() as folder, patch.dict(os.environ), patch.dict(
                "sys.modules", {"ptts": english, "numpy": SimpleNamespace()}):
            root = Path(folder)
            for name in ("config.json", "tokenizer.json", "model.q8.gguf",
                         "default-voice.safetensors"):
                (root / name).touch()
            with self.assertRaisesRegex(ValueError, "does not speak de"):
                phonon.Phonon(root, "de", {})

    def test_worker_accepts_fluxibri_voice_payload_and_bounds_concurrency(self):
        calls = []

        def synth(text, voice):
            calls.append((text, voice))
            return b"fixture audio"

        engine = SimpleNamespace(synth=synth, health={"status": "ok", "language": "de"})
        with phonon.Server(("127.0.0.1", 0), engine) as server:
            worker = threading.Thread(target=server.serve_forever)
            worker.start()
            base = f"http://127.0.0.1:{server.server_port}"
            try:
                with urlopen(base + "/health", timeout=2) as response:
                    self.assertEqual(json.load(response), engine.health)
                request = Request(base + "/tts",
                                  json.dumps({"text": "Heute scheint die Sonne.", "voice": "DE-M"}).encode(),
                                  {"Content-Type": "application/json"})
                with urlopen(request, timeout=2) as response:
                    self.assertEqual(response.headers["Content-Type"], "audio/wav")
                    self.assertEqual(response.read(), b"fixture audio")
                with server.synth_slot, self.assertRaises(HTTPError) as error:
                    urlopen(request, timeout=2)
                self.assertEqual(error.exception.code, 503)
                error.exception.close()
                self.assertEqual(calls, [("Heute scheint die Sonne.", "DE-M")])
            finally:
                server.shutdown()
                worker.join()
