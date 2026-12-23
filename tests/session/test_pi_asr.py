"""Verify that the Pi recognizer checks the WAV body before decoding."""

import importlib.util
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock
import urllib.request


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

    def test_main_imports_os_and_binds_the_configured_port(self):
        with tempfile.TemporaryDirectory() as directory:
            stub = Path(directory) / "vosk.py"
            stub.write_text(
                "class KaldiRecognizer:\n"
                "    def __init__(self, *args): pass\n"
                "class Model:\n"
                "    def __init__(self, *args): pass\n"
                "def SetLogLevel(*args): pass\n",
                encoding="utf-8",
            )
            with socket.socket() as probe:
                probe.bind(("127.0.0.1", 0))
                port = probe.getsockname()[1]
            environment = {
                **os.environ,
                "PYTHONPATH": directory,
                "ASR_PORT": str(port),
                "ASR_BIND": "127.0.0.1",
            }
            process = subprocess.Popen(
                [sys.executable, str(path)],
                env=environment,
                stdout=subprocess.DEVNULL,
                stderr=subprocess.PIPE,
                text=True,
            )
            self.addCleanup(self._stop, process)
            deadline = time.monotonic() + 10.0
            body = None
            while time.monotonic() < deadline:
                if process.poll() is not None:
                    self.fail("pi-asr exited before binding: " + process.stderr.read())
                try:
                    with urllib.request.urlopen(
                        "http://127.0.0.1:%d/health" % port, timeout=0.5
                    ) as response:
                        body = json.loads(response.read())
                        break
                except OSError:
                    time.sleep(0.05)
            self.assertEqual(body, {"status": "ok", "model": "vosk-de-0.21"})

    @staticmethod
    def _stop(process):
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)
        if process.stderr is not None:
            process.stderr.close()
