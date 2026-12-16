import importlib.util
import json
from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, call, patch


WORKER = Path(__file__).resolve().parents[2] / "workers" / "sano-tts" / "server.py"
SPEC = importlib.util.spec_from_file_location("sano_worker", WORKER)
sano = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(sano)


class SanoWorkerTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name).resolve()
        self.voice_dir = self.root / "voice"
        self.voice_dir.mkdir()
        self.metadata = {
            "key": "de-nano",
            "language": "de_DE",
            "runtime": "snt_nano",
            "sample_rate": 24000,
            "front": "front_q8.bin",
            "dsp_decoder": "dsp_decoder.npz",
            "offsets_header": "nano_q8_meta.h",
            "frontend": {"type": "piper-espeak", "espeak_voice": "de",
                         "phoneme_config": "piper-phoneme-config.json"},
        }
        for name in ("front_q8.bin", "dsp_decoder.npz", "nano_q8_meta.h",
                     "piper-phoneme-config.json"):
            (self.voice_dir / name).touch()
        self.write_metadata()

    def write_metadata(self):
        (self.voice_dir / "meta.json").write_text(json.dumps(self.metadata), encoding="utf-8")

    def test_existing_voice_aliases_both_use_the_explicit_local_speaker(self):
        samples = object()
        synthesize = Mock(return_value=SimpleNamespace(audio=samples, sample_rate=24000))
        engine = SimpleNamespace(sample_rate=24000, synthesize=synthesize)
        load = Mock(return_value=engine)
        with patch.dict(sys.modules, {"sanotts": SimpleNamespace(Synthesizer=load)}), patch.object(
                sano, "version", return_value="0.7.0"), patch.object(
                    sano, "pcm16_wav", return_value=b"WAV") as encode:
            worker = sano.Sano(self.voice_dir)
            load.assert_called_once_with(voice_dir=self.voice_dir)
            self.assertEqual(worker.health["voice_map"], {"DE-F": "Thorsten", "DE-M": "Thorsten"})
            self.assertEqual(worker.health["model"], "de-thorsten-nano")
            self.assertEqual(worker.health["sample_rate"], 24000)
            for alias in ("DE-F", "DE-M"):
                self.assertEqual(worker.synth("Hallo.", alias), b"WAV")
            self.assertEqual(synthesize.call_args_list, [call("Hallo."), call("Hallo.")])
            self.assertEqual(encode.call_args_list, [call(samples, 24000), call(samples, 24000)])

    def test_rejects_non_german_or_outside_pack_before_importing_runtime(self):
        load = Mock()
        with patch.dict(sys.modules, {"sanotts": SimpleNamespace(Synthesizer=load)}):
            self.metadata["language"] = "en_US"
            self.write_metadata()
            with self.assertRaisesRegex(sano.VoiceDirectoryError, "German"):
                sano.Sano(self.voice_dir)

            self.metadata["language"] = "de_DE"
            self.metadata["front"] = "../outside.bin"
            self.write_metadata()
            (self.root / "outside.bin").touch()
            with self.assertRaisesRegex(sano.VoiceDirectoryError, "inside"):
                sano.Sano(self.voice_dir)
            load.assert_not_called()

    def test_runtime_cannot_return_audio_at_another_sample_rate(self):
        engine = SimpleNamespace(sample_rate=24000,
                                 synthesize=Mock(return_value=SimpleNamespace(sample_rate=22050)))
        with patch.dict(sys.modules, {"sanotts": SimpleNamespace(Synthesizer=Mock(return_value=engine))}), patch.object(
                sano, "version", return_value="0.7.0"):
            worker = sano.Sano(self.voice_dir)
            with self.assertRaisesRegex(ValueError, "unexpected sample rate"):
                worker.synth("Hallo.", "DE-M")
