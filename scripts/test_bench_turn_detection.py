"""Deterministic tests for the German turn-detection qualification benchmark and setup flags."""

from __future__ import annotations

import contextlib
import hashlib
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest import mock
import wave

from scripts import bench_turn_detection as bench
from scripts import setup_voice
from voice import turn_worker_process as twp


class _FakeAtdAdapter:
    """Deterministic fake ATD-Nano adapter with configurable failure injection."""

    def __init__(self, *, premature_eot: bool = False, false_stop_bc: bool = False,
                 false_stop_st: bool = False, stop_delay_chunks: int = 2):
        self.premature_eot = premature_eot
        self.false_stop_bc = false_stop_bc
        self.false_stop_st = false_stop_st
        self.stop_delay_chunks = stop_delay_chunks
        self._step_idx = 0
        self._speech_chunks = 0
        self._quiet_after_speech = 0

    def reset(self):
        self._step_idx = 0
        self._speech_chunks = 0
        self._quiet_after_speech = 0

    def step(self, chunk: bytes, *, assistant_playing: bool):
        self._step_idx += 1
        rms = bench._chunk_rms(chunk)
        stop_playback = False
        commit_turn = False
        if assistant_playing:
            if rms > 0.095:
                self._speech_chunks += 1
                if self._speech_chunks == self.stop_delay_chunks:
                    stop_playback = True
            elif 0.035 < rms <= 0.095 and self.false_stop_bc:
                stop_playback = True
            elif 0.005 < rms <= 0.035 and self.false_stop_st:
                stop_playback = True
        else:
            if rms > 0.04:
                self._speech_chunks += 1
                self._quiet_after_speech = 0
            elif self._speech_chunks > 0:
                self._quiet_after_speech += 1
                if self.premature_eot and self._quiet_after_speech == 1:
                    commit_turn = True
                elif self._quiet_after_speech >= 4:
                    commit_turn = True
        return {"stop_playback": stop_playback, "commit_turn": commit_turn}


class _FakeSmartTurnAdapter:
    def __init__(self, *, commit_after_s: float = 3.0):
        self.commit_after_s = commit_after_s

    def reset(self):
        pass

    def check_eot(self, pcm16: bytes):
        secs = len(pcm16) / 2.0 / float(twp.SAMPLE_RATE)
        return {"commit_turn": secs >= self.commit_after_s, "probability": 0.9 if secs >= self.commit_after_s else 0.1}


class BenchTurnDetectionTests(unittest.TestCase):
    def test_synthetic_corpus_covers_all_five_categories_chunk_aligned(self):
        clips = bench.generate_synthetic_german_corpus(seed=7)
        self.assertEqual(len(clips), 20)
        categories = {clip.category for clip in clips}
        self.assertEqual(categories, set(bench.CLIP_CATEGORIES))
        for clip in clips:
            self.assertEqual(len(clip.pcm16) % twp.ATD_CHUNK_BYTES, 0)
            self.assertGreater(len(clip.pcm16), 0)

    def test_passing_atd_adapter_satisfies_all_qualification_gates(self):
        clips = bench.generate_synthetic_german_corpus(seed=7)
        report = bench.evaluate_corpus(clips, _FakeAtdAdapter(), backend="atd_nano")
        self.assertTrue(report["qualified"])
        metrics = report["metrics"]
        self.assertEqual(metrics["premature_eot"], 0.0)
        self.assertEqual(metrics["false_stop_backchannel"], 0.0)
        self.assertEqual(metrics["false_stop_side_talk"], 0.0)
        self.assertEqual(metrics["true_stop_le_1s"], 1.0)
        self.assertGreaterEqual(metrics["step_p50_ms"], 0.0)
        self.assertLess(metrics["step_p95_ms"], 200.0)
        self.assertGreater(metrics["rss_mb"], 0.0)

    def test_each_qualification_gate_failure_disqualifies_backend(self):
        clips = bench.generate_synthetic_german_corpus(seed=7)

        premature = bench.evaluate_corpus(clips, _FakeAtdAdapter(premature_eot=True), backend="atd_nano")
        self.assertFalse(premature["qualified"])
        self.assertFalse(premature["gates"]["checks"]["premature_eot"])
        self.assertGreaterEqual(premature["metrics"]["premature_eot"], 0.05)

        bc_fail = bench.evaluate_corpus(clips, _FakeAtdAdapter(false_stop_bc=True), backend="atd_nano")
        self.assertFalse(bc_fail["qualified"])
        self.assertFalse(bc_fail["gates"]["checks"]["false_stop_backchannel"])
        self.assertGreaterEqual(bc_fail["metrics"]["false_stop_backchannel"], 0.15)

        st_fail = bench.evaluate_corpus(clips, _FakeAtdAdapter(false_stop_st=True), backend="atd_nano")
        self.assertFalse(st_fail["qualified"])
        self.assertFalse(st_fail["gates"]["checks"]["false_stop_side_talk"])
        self.assertGreaterEqual(st_fail["metrics"]["false_stop_side_talk"], 0.10)

        # Boundary strictness: exact threshold (e.g. 0.10, 0.15, 0.05, 200.0) must FAIL strict '<'.
        boundary = bench.evaluate_gates({
            "false_stop_side_talk": 0.10,
            "false_stop_backchannel": 0.15,
            "premature_eot": 0.05,
            "step_p95_ms": 200.0,
        })
        self.assertFalse(boundary["qualified"])
        self.assertEqual(set(boundary["checks"].values()), {False})

    def test_smart_turn_v3_evaluation_and_0600_content_free_report(self):
        clips = bench.generate_synthetic_german_corpus(seed=7)
        report = bench.evaluate_corpus(clips, _FakeSmartTurnAdapter(commit_after_s=3.2), backend="smart_turn_v3")
        self.assertTrue(report["qualified"])
        self.assertIsNone(report["metrics"]["true_stop_le_1s"])
        self.assertEqual(report["metrics"]["false_stop_side_talk"], 0.0)
        self.assertEqual(report["metrics"]["false_stop_backchannel"], 0.0)

        with tempfile.TemporaryDirectory() as tmp:
            out_path = Path(tmp) / "reports" / "turn_qual.json"
            payload = {**report, "transcript": "MUST-BE-STRIPPED", "model_dir": "/secret/path"}
            bench.write_report(out_path, payload)
            self.assertEqual(out_path.stat().st_mode & 0o777, 0o600)
            loaded = json.loads(out_path.read_text(encoding="utf-8"))
            self.assertNotIn("transcript", loaded)
            self.assertNotIn("model_dir", loaded)
            self.assertEqual(loaded["backend"], "smart_turn_v3")
            self.assertTrue(loaded["qualified"])

    def test_load_wav_corpus_valid_and_rejects_bad_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            wav_path = root / "q1.wav"
            with wave.open(str(wav_path), "wb") as handle:
                handle.setnchannels(1)
                handle.setsampwidth(2)
                handle.setframerate(twp.SAMPLE_RATE)
                handle.writeframes(b"\x00\x00" * twp.ATD_CHUNK_SAMPLES)
            (root / "manifest.json").write_text(
                json.dumps([{"id": "q1", "category": "complete_question", "wav": "q1.wav", "speech_end_s": 0.32}]),
                encoding="utf-8",
            )
            clips = bench.load_wav_corpus(root)
            self.assertEqual(len(clips), 1)
            self.assertEqual(clips[0].clip_id, "q1")

            (root / "manifest.json").write_text(
                json.dumps([{"id": "bad", "category": "complete_question", "wav": "../escape.wav"}]),
                encoding="utf-8",
            )
            with self.assertRaises(ValueError):
                bench.load_wav_corpus(root)

    def test_cli_main_returns_exit_code_matching_gate_verdict(self):
        with tempfile.TemporaryDirectory() as tmp:
            out_path = Path(tmp) / "report.json"
            with mock.patch.object(bench, "_load_real_adapter", return_value=_FakeAtdAdapter()), \
                    contextlib.redirect_stdout(io.StringIO()) as stdout, \
                    contextlib.redirect_stderr(io.StringIO()):
                rc = bench.main(["--backend", "atd_nano", "--synthetic", "--output", str(out_path)])
            self.assertEqual(rc, 0)
            self.assertTrue(json.loads(stdout.getvalue())["qualified"])
            self.assertEqual(out_path.stat().st_mode & 0o777, 0o600)

            with mock.patch.object(bench, "_load_real_adapter", return_value=_FakeAtdAdapter(false_stop_st=True)), \
                    contextlib.redirect_stdout(io.StringIO()) as stdout, \
                    contextlib.redirect_stderr(io.StringIO()):
                rc_fail = bench.main(["--backend", "atd_nano", "--synthetic"])
            self.assertEqual(rc_fail, 1)
            self.assertFalse(json.loads(stdout.getvalue())["qualified"])


class SetupVoiceTurnFlagTests(unittest.TestCase):
    def test_verify_turn_models_pass_and_fail(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            onnx = root / "smart-turn-v3.2-cpu.onnx"
            data = b"SMART-TURN-V3-BYTES"
            onnx.write_bytes(data)
            digest = hashlib.sha256(data).hexdigest()
            (root / "sha256.json").write_text(json.dumps({onnx.name: digest}), encoding="utf-8")

            with contextlib.redirect_stdout(io.StringIO()) as stdout:
                rc = setup_voice.main([
                    "--verify-turn-models",
                    "--turn-backend", "smart_turn_v3",
                    "--turn-model-dir", str(root),
                ])
            self.assertEqual(rc, 0)
            parsed = json.loads(stdout.getvalue())
            self.assertTrue(parsed["ok"])

            with contextlib.redirect_stdout(io.StringIO()) as stdout:
                rc_missing = setup_voice.main([
                    "--verify-turn-models",
                    "--turn-backend", "atd_nano",
                    "--turn-model-dir", str(Path(tmp) / "missing"),
                ])
            self.assertEqual(rc_missing, 1)
            self.assertFalse(json.loads(stdout.getvalue())["ok"])

    def test_with_turn_detector_is_idempotent_and_never_downloads_weights(self):
        calls = []

        def fake_subproc_run(cmd, **_kwargs):
            class Res:
                returncode = 0
            return Res()

        with mock.patch.object(setup_voice, "run", side_effect=lambda cmd, dry=False: (calls.append(cmd) or 0)), \
                mock.patch.object(setup_voice.subprocess, "run", side_effect=fake_subproc_run), \
                mock.patch.object(Path, "exists", return_value=True), \
                contextlib.redirect_stdout(io.StringIO()):
            # Already importable -> idempotent no-op (zero pip installs!).
            rc = setup_voice.main(["--with-turn-detector"])
            self.assertEqual(rc, 0)
            self.assertEqual(calls, [])

            # --dry-run prints pinned onnxruntime install command cleanly.
            rc_dry = setup_voice.main(["--with-turn-detector", "--dry-run"])
            self.assertEqual(rc_dry, 0)
            joined = " ".join(" ".join(str(x) for x in c) for c in calls)
            self.assertIn("onnxruntime==", joined)


if __name__ == "__main__":
    unittest.main()
