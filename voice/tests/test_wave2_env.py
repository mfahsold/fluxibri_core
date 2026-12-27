"""Focused tests for FLUXIBRI_* primary env vars with silent legacy HARU_* fallback."""

import os
import unittest
from unittest import mock

from voice import asr_worker_process
from voice.gate import Grant


class VoiceEnvDeprecationTest(unittest.TestCase):
    def test_gate_model_prefers_fluxibri_then_gate_then_legacy_haru(self):
        with mock.patch.dict(os.environ, {"GATE_URL": "http://127.0.0.1:8091"}, clear=True):
            self.assertEqual(Grant.from_env().model, "voice:chain")
        with mock.patch.dict(os.environ, {
            "GATE_URL": "http://127.0.0.1:8091",
            "HARU_GATE_MODEL": "voice:legacy",
        }, clear=True):
            self.assertEqual(Grant.from_env().model, "voice:legacy")
        with mock.patch.dict(os.environ, {
            "GATE_URL": "http://127.0.0.1:8091",
            "HARU_GATE_MODEL": "voice:legacy",
            "GATE_MODEL": "voice:standard",
        }, clear=True):
            self.assertEqual(Grant.from_env().model, "voice:standard")
        with mock.patch.dict(os.environ, {
            "GATE_URL": "http://127.0.0.1:8091",
            "HARU_GATE_MODEL": "voice:legacy",
            "GATE_MODEL": "voice:standard",
            "FLUXIBRI_GATE_MODEL": "voice:primary",
        }, clear=True):
            self.assertEqual(Grant.from_env().model, "voice:primary")

    def test_asr_env_prefers_fluxibri_and_falls_back_to_legacy_haru(self):
        with mock.patch.dict(os.environ, {}, clear=True):
            self.assertEqual(asr_worker_process._asr_env("BACKEND", "parakeet"), "parakeet")
            self.assertEqual(asr_worker_process._asr_env("LANG"), "")
        with mock.patch.dict(os.environ, {
            "HARU_ASR_BACKEND": "qwen3",
            "HARU_ASR_LANG": "de",
            "HARU_ASR_CPU": "1",
        }, clear=True):
            self.assertEqual(asr_worker_process._asr_env("BACKEND", "parakeet"), "qwen3")
            self.assertEqual(asr_worker_process._asr_env("LANG"), "de")
            self.assertEqual(asr_worker_process._asr_env("CPU"), "1")
        with mock.patch.dict(os.environ, {
            "HARU_ASR_BACKEND": "qwen3",
            "FLUXIBRI_ASR_BACKEND": "parakeet",
            "HARU_ASR_CPU": "1",
            "FLUXIBRI_ASR_CPU": "0",
        }, clear=True):
            self.assertEqual(asr_worker_process._asr_env("BACKEND", "parakeet"), "parakeet")
            self.assertEqual(asr_worker_process._asr_env("CPU"), "0")


if __name__ == "__main__":
    unittest.main()
