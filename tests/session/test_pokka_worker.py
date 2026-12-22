import importlib.util
import json
import os
from pathlib import Path
import sys
import tempfile
import threading
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch
from urllib.error import HTTPError
from urllib.request import Request, urlopen

WORKER = Path(__file__).resolve().parents[2] / "workers" / "pokka-tts" / "server.py"
SPEC = importlib.util.spec_from_file_location("pokka_worker", WORKER)
pokka = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(pokka)


class PokkaWorkerTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        (self.root / "assets").mkdir()
        (self.root / "voices/presets").mkdir(parents=True)
        for name in ("model.safetensors", "tokenizer-v5.json", "voices/presets/de.safetensors"):
            (self.root / name).touch()
        (self.root / "config.json").write_text(json.dumps({
            "model_type": "pokka", "version": "pokka-mini-1.0-q8", "voices_dir": "voices"}))
        (self.root / "voices/voices.json").write_text(json.dumps({"voices": [{
            "id": "de", "lang": "de", "gender": "M", "preset_file": "presets/de.safetensors"}]}))
        self.samples = object()
        self.voice = object()
        self.engine = SimpleNamespace(SAMPLE_RATE=24000, backend="cpu",
                                      list_voices=Mock(return_value=["de"]),
                                      load_voice=Mock(return_value=self.voice),
                                      generate=Mock(return_value=(self.samples, {"chunks": [{"hit_cap": False}]})))
        self.load = Mock(return_value=self.engine)

    def test_local_initialization_and_german_male_audio(self):
        def load(*args, **kwargs):
            self.assertEqual(os.environ.get("HF_HUB_OFFLINE"), "1")
            self.assertEqual(os.environ.get("HF_HUB_DISABLE_TELEMETRY"), "1")
            return self.load(*args, **kwargs)
        with patch.dict(os.environ, {}), patch.dict(sys.modules, {"pokka": SimpleNamespace(
                PokkaTTS=SimpleNamespace(from_pretrained=load))}), patch.object(
                    pokka, "version", return_value="1.0.4"), patch.object(
                        pokka, "pcm16_wav", return_value=b"WAV") as encode:
            worker = pokka.Pokka(self.root, "cpu")
            self.load.assert_called_once_with(str(self.root), backend="cpu")
            self.engine.load_voice.assert_called_once_with(str(self.root / "voices/presets/de.safetensors"))
            self.assertEqual(worker.health["voices"], ["DE-M"])
            self.assertEqual(worker.synth("Guten Morgen.", "DE-M"), b"WAV")
            self.engine.generate.assert_called_once_with("Guten Morgen.", lang="de", voice=self.voice)
            encode.assert_called_once_with(self.samples, 24000)
            with self.assertRaises(ValueError):
                worker.synth("Guten Morgen.", "DE-F")

    def test_missing_unsafe_or_incompatible_bundle_never_loads_runtime(self):
        with patch.dict(sys.modules, {"pokka": SimpleNamespace(
                PokkaTTS=SimpleNamespace(from_pretrained=self.load))}), patch.object(
                    pokka, "version", return_value="1.0.4"):
            with self.assertRaises(OSError):
                pokka.Pokka(self.root / "missing-repo-name", "cpu")
            (self.root / "voices/presets/de.safetensors").unlink()
            with self.assertRaises(ValueError):
                pokka.Pokka(self.root, "cpu")
            self.load.assert_not_called()

    def test_partial_or_malformed_synthesis_fails_closed(self):
        with patch.dict(sys.modules, {"pokka": SimpleNamespace(
                PokkaTTS=SimpleNamespace(from_pretrained=self.load))}), patch.object(
                    pokka, "version", return_value="1.0.4"), patch.object(pokka, "pcm16_wav") as encode:
            worker = pokka.Pokka(self.root, "cpu")
            for info in ({"chunks": [{"hit_cap": True}]}, {"chunks": []}, {}, None):
                self.engine.generate.return_value = (self.samples, info)
                with self.subTest(info=info), self.assertRaises(ValueError):
                    worker.synth("Guten Morgen.", "DE-M")
            encode.assert_not_called()

    def test_missing_optional_runtime_fails_before_import(self):
        with patch.object(pokka, "version", side_effect=pokka.PackageNotFoundError("pokka-tts")), \
             patch.dict(sys.modules, {"pokka": SimpleNamespace(
                 PokkaTTS=SimpleNamespace(from_pretrained=self.load))}):
            with self.assertRaisesRegex(ValueError, "runtime is not installed"):
                pokka.Pokka(self.root, "cpu")
            self.load.assert_not_called()

    def test_http_contract_rejects_unavailable_female_voice(self):
        engine = SimpleNamespace(synth=Mock(return_value=b"WAV"), supported_voices=("DE-M",),
                                 health={"status": "ok", "voices": ["DE-M"]})
        with pokka.Server(("127.0.0.1", 0), engine) as server:
            thread = threading.Thread(target=server.serve_forever)
            thread.start()
            try:
                base = f"http://127.0.0.1:{server.server_port}"
                def request(voice):
                    return Request(base + "/tts", json.dumps({"text": "Guten Morgen", "voice": voice}).encode(),
                                   {"Content-Type": "application/json"})
                with urlopen(request("DE-M"), timeout=2) as response:
                    self.assertEqual(response.read(), b"WAV")
                with self.assertRaises(HTTPError) as error:
                    urlopen(request("DE-F"), timeout=2)
                self.assertEqual(error.exception.code, 400)
                error.exception.close()
                no_voice = Request(base + "/tts", json.dumps({"text": "Guten Morgen"}).encode(),
                                   {"Content-Type": "application/json"})
                with self.assertRaises(HTTPError) as error:
                    urlopen(no_voice, timeout=2)
                self.assertEqual(error.exception.code, 400)
                error.exception.close()
                engine.synth.assert_called_once_with("Guten Morgen", "DE-M")
            finally:
                server.shutdown()
                thread.join()
