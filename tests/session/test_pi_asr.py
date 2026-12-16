"""Verify that the Pi recognizer checks the WAV body before decoding."""

import importlib.util
from pathlib import Path
import unittest
from unittest import mock


path = Path(__file__).resolve().parents[2] / "deploy/hosts/pi5/pi-asr.py"
spec = importlib.util.spec_from_file_location("pi_asr_worker", path)
asr = importlib.util.module_from_spec(spec)
spec.loader.exec_module(asr)


class SpeechRequestTests(unittest.TestCase):
    def test_bad_lengths_and_truncated_audio_do_not_reach_vosk(self):
        cases = (("-1", b"", 400), ("invalid", b"", 400),
                 (str(asr.MAX_WAV_BYTES + 1), b"", 413), ("20", b"incomplete", 400))
        for size, audio, status in cases:
            with self.subTest(size=size):
                handler = object.__new__(asr.Handler)
                handler.path = "/asr"
                handler.headers = {"Content-Length": size}
                handler.rfile = mock.Mock()
                handler.rfile.read.return_value = audio
                handler._send = mock.Mock()
                with mock.patch.object(asr, "transcribe_wav") as decode:
                    handler.do_POST()
                decode.assert_not_called()
                self.assertEqual(handler._send.call_args.args[0], status)
                self.assertTrue(handler.close_connection)
                if not audio:
                    handler.rfile.read.assert_not_called()
