"""Deterministic unit and failure-path tests for local Turn Detection.

Covers pure ATD-Nano 8-class state machine rules, Smart Turn v3 EOT slicing,
offline SHA-256 weight verification, bounded IPC worker timeout/crash fallback,
INTERRUPT (0x05) safe cancellation (TTS vs protected tool-write guard), and
AUDIO (0x01) turn-commit deduplication — all without requiring onnxruntime or
real model weights.
"""

from __future__ import annotations

import array
import hashlib
import io
import json
import os
from pathlib import Path
import socket
import struct
import sys
import tempfile
import textwrap
import threading
import time
import unittest
from unittest import mock

from voice import fluxibri_voice as chain
from voice import observability as obs
from voice import turn_worker_process as twp


def _frame(kind: int, payload: bytes) -> bytes:
    return struct.pack("<BI", kind, len(payload)) + payload


def _pcm16_tone(samples: int = twp.ATD_CHUNK_SAMPLES, amplitude: int = 8000) -> bytes:
    return array.array("h", [amplitude if (i % 8) < 4 else -amplitude for i in range(samples)]).tobytes()


def _pcm16_silence(samples: int = twp.ATD_CHUNK_SAMPLES) -> bytes:
    return b"\x00\x00" * samples


def _probs(**overrides: float) -> dict[str, float]:
    base = {name: 0.0 for name in twp.ATD_CLASSES}
    base.update(overrides)
    if sum(base.values()) == 0.0:
        base["silent"] = 1.0
    return base


class ATDNanoStateMachineTests(unittest.TestCase):
    def test_wrong_chunk_size_raises_value_error(self):
        sm = twp.ATDNanoStateMachine()
        with self.assertRaises(ValueError):
            sm.step(b"\x00" * (twp.ATD_CHUNK_BYTES - 2), assistant_playing=False, probs=_probs(silent=1.0))
        with self.assertRaises(ValueError):
            sm.step(b"\x00" * (twp.ATD_CHUNK_BYTES + 2), assistant_playing=False, probs=_probs(silent=1.0))
        with self.assertRaises(ValueError):
            sm.step([0] * 100, assistant_playing=False, probs=_probs(silent=1.0))
        ok = sm.step(_pcm16_silence(), assistant_playing=False, probs=_probs(silent=1.0))
        self.assertFalse(ok["stop_playback"])
        self.assertFalse(ok["commit_turn"])

    def test_stop_playback_only_fires_when_assistant_playing(self):
        sm = twp.ATDNanoStateMachine()
        out = sm.decode_probs(_probs(taken=0.95, silent=0.05), assistant_playing=False)
        self.assertFalse(out["stop_playback"])
        sm.reset()
        out2 = sm.decode_probs(_probs(taken=0.95, silent=0.05), assistant_playing=True)
        self.assertTrue(out2["stop_playback"])

    def test_dampened_taken_threshold_and_sharp_spike_trigger(self):
        # Gradual drift to 0.42 stays below dampened 0.50 and below spike delta 0.25.
        sm = twp.ATDNanoStateMachine()
        r1 = sm.decode_probs(_probs(taken=0.25, silent=0.75), assistant_playing=True)
        r2 = sm.decode_probs(_probs(taken=0.42, silent=0.58), assistant_playing=True)
        self.assertFalse(r1["stop_playback"])
        self.assertFalse(r2["stop_playback"])

        # Sustained P(taken)=0.56 drives EMA >= 0.50 and fires stop_playback.
        sm.reset()
        fired = False
        for _ in range(4):
            out = sm.decode_probs(_probs(taken=0.56, silent=0.44), assistant_playing=True)
            if out["stop_playback"]:
                fired = True
                break
        self.assertTrue(fired)

        # Sharp spike from 0.05 -> 0.43 (delta=0.38 >= 0.25, raw >= 0.40) fires immediately.
        sm.reset()
        sm.decode_probs(_probs(taken=0.05, silent=0.95), assistant_playing=True)
        spike = sm.decode_probs(_probs(taken=0.43, silent=0.57), assistant_playing=True)
        self.assertTrue(spike["sharp_spike"])
        self.assertTrue(spike["stop_playback"])

    def test_backchannel_suppression_blocks_barge_in_after_two_backchannels(self):
        sm = twp.ATDNanoStateMachine()
        sm.decode_probs(_probs(backchannel=0.85, silent=0.15), assistant_playing=True)
        sm.decode_probs(_probs(backchannel=0.80, silent=0.20), assistant_playing=True)
        suppressed = sm.decode_probs(_probs(taken=0.92, silent=0.08), assistant_playing=True)
        self.assertTrue(suppressed["suppressed_backchannel"])
        self.assertFalse(suppressed["stop_playback"])

        # After one non-backchannel chunk, suppression clears on the next taken chunk.
        next_step = sm.decode_probs(_probs(taken=0.92, silent=0.08), assistant_playing=True)
        self.assertFalse(next_step["suppressed_backchannel"])
        self.assertTrue(next_step["stop_playback"])

    def test_three_chunk_cooldown_after_stop_playback(self):
        sm = twp.ATDNanoStateMachine()
        first = sm.decode_probs(_probs(taken=0.95, silent=0.05), assistant_playing=True)
        self.assertTrue(first["stop_playback"])
        self.assertEqual(first["cooldown_remaining"], 3)
        # Next 3 chunks (0.96 s) must be suppressed.
        for expected_rem in (2, 1, 0):
            out = sm.decode_probs(_probs(taken=0.95, silent=0.05), assistant_playing=True)
            self.assertFalse(out["stop_playback"])
            self.assertEqual(out["cooldown_remaining"], expected_rem)
        # 4th chunk after firing is eligible again.
        again = sm.decode_probs(_probs(taken=0.95, silent=0.05), assistant_playing=True)
        self.assertTrue(again["stop_playback"])

    def test_eot_requires_three_quiet_chunks_and_forces_at_seven(self):
        sm = twp.ATDNanoStateMachine()
        # User speaks first.
        self.assertFalse(sm.decode_probs(_probs(speaking=0.9, silent=0.1), assistant_playing=False)["commit_turn"])
        # Quiet chunks 1 and 2 must not commit even with high P(end).
        q1 = sm.decode_probs(_probs(end=0.9, silent=0.1), assistant_playing=False)
        q2 = sm.decode_probs(_probs(end=0.9, silent=0.1), assistant_playing=False)
        self.assertFalse(q1["commit_turn"])
        self.assertFalse(q2["commit_turn"])
        self.assertEqual(q2["quiet_chunks"], 2)
        # Quiet chunk 3 (0.96 s) commits with accumulated P(end) >= 1.2.
        q3 = sm.decode_probs(_probs(end=0.9, silent=0.1), assistant_playing=False)
        self.assertTrue(q3["commit_turn"])
        self.assertEqual(q3["sm_code"], 7)

        # Forced commit at 7 quiet chunks (2.24 s) even when P(end) stays tiny.
        sm.reset()
        sm.decode_probs(_probs(speaking=0.9, silent=0.1), assistant_playing=False)
        for idx in range(1, 7):
            out = sm.decode_probs(_probs(silent=0.95, end=0.05), assistant_playing=False)
            self.assertFalse(out["commit_turn"], "unexpected early commit at chunk %d" % idx)
        forced = sm.decode_probs(_probs(silent=0.95, end=0.05), assistant_playing=False)
        self.assertTrue(forced["commit_turn"])
        self.assertEqual(forced["quiet_chunks"], 7)
        self.assertEqual(forced["sm_code"], 8)

    def test_reset_clears_all_session_state(self):
        sm = twp.ATDNanoStateMachine()
        sm.decode_probs(_probs(taken=0.95, silent=0.05), assistant_playing=True)
        sm.decode_probs(_probs(backchannel=0.9, silent=0.1), assistant_playing=True)
        sm.decode_probs(_probs(backchannel=0.9, silent=0.1), assistant_playing=True)
        sm.reset()
        # Immediately fires again after reset (no leftover cooldown or backchannel suppression).
        out = sm.decode_probs(_probs(taken=0.95, silent=0.05), assistant_playing=True)
        self.assertTrue(out["stop_playback"])
        self.assertEqual(out["step_index"], 1)


class SmartTurnV3PureTests(unittest.TestCase):
    def test_prepare_audio_slices_trailing_eight_seconds_and_rejects_odd_bytes(self):
        ten_seconds = _pcm16_silence(twp.SAMPLE_RATE * 10)
        trimmed, seconds = twp.prepare_smart_turn_audio(ten_seconds)
        self.assertEqual(len(trimmed), twp.SMART_TURN_MAX_BYTES)
        self.assertAlmostEqual(seconds, 8.0, places=3)
        with self.assertRaises(ValueError):
            twp.prepare_smart_turn_audio(b"\x00\x01\x02")

    def test_adapter_check_eot_with_injected_scorer(self):
        seen_lengths = []
        adapter = twp.SmartTurnV3Adapter(
            scorer=lambda pcm: (seen_lengths.append(len(pcm)) or 0.82),
            threshold=0.50,
        )
        result = adapter.check_eot(_pcm16_tone(twp.SAMPLE_RATE * 2))
        self.assertTrue(result["commit_turn"])
        self.assertAlmostEqual(result["probability"], 0.82, places=3)
        self.assertAlmostEqual(result["audio_seconds"], 2.0, places=3)
        self.assertEqual(seen_lengths, [twp.SAMPLE_RATE * 2 * 2])


class ModelVerificationTests(unittest.TestCase):
    def test_valid_dir_with_sha256_json_and_bundle_config(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            onnx = root / "atd_nano.onnx"
            data = b"ONNX-WEIGHTS-FIXTURE-PAYLOAD"
            onnx.write_bytes(data)
            digest = hashlib.sha256(data).hexdigest()
            (root / "sha256.json").write_text(json.dumps({"atd_nano.onnx": digest}), encoding="utf-8")
            (root / "bundle_config.json").write_text(
                json.dumps({"taken_threshold": 0.55}), encoding="utf-8"
            )
            info = twp.verify_turn_model_dir(root, "atd_nano")
            self.assertTrue(info["ok"])
            self.assertEqual(info["onnx_sha256"], digest)
            self.assertEqual(info["manifest"], "sha256.json")
            cfg = twp.ATDNanoConfig.from_bundle_config(info["bundle_config"])
            self.assertEqual(cfg.taken_threshold, 0.55)

    def test_valid_dir_with_sha256sums_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            onnx = root / "smart-turn-v3.2-cpu.onnx"
            data = b"SMART-TURN-V3-INT8-FIXTURE"
            onnx.write_bytes(data)
            digest = hashlib.sha256(data).hexdigest()
            (root / "SHA256SUMS").write_text(f"{digest}  smart-turn-v3.2-cpu.onnx\n", encoding="utf-8")
            info = twp.verify_turn_model_dir(root, "smart_turn_v3")
            self.assertTrue(info["ok"])
            self.assertEqual(info["manifest"], "SHA256SUMS")

    def test_missing_truncated_corrupt_and_sha256_mismatch_fail_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            with self.assertRaises(twp.ModelVerificationError) as ctx:
                twp.verify_turn_model_dir(root / "nonexistent", "atd_nano")
            self.assertEqual(ctx.exception.code, "model_dir_missing")

            with self.assertRaises(twp.ModelVerificationError) as ctx:
                twp.verify_turn_model_dir(root, "atd_nano")
            self.assertEqual(ctx.exception.code, "onnx_missing")

            onnx = root / "atd_nano.onnx"
            onnx.write_bytes(b"")
            with self.assertRaises(twp.ModelVerificationError) as ctx:
                twp.verify_turn_model_dir(root, "atd_nano")
            self.assertEqual(ctx.exception.code, "onnx_empty")

            onnx.write_bytes(b"1234")
            with self.assertRaises(twp.ModelVerificationError) as ctx:
                twp.verify_turn_model_dir(root, "atd_nano")
            self.assertEqual(ctx.exception.code, "onnx_truncated")

            onnx.write_bytes(b"VALID-LENGTH-ONNX-DATA")
            (root / "sha256.json").write_text(json.dumps({"atd_nano.onnx": "0" * 64}), encoding="utf-8")
            with self.assertRaises(twp.ModelVerificationError) as ctx:
                twp.verify_turn_model_dir(root, "atd_nano")
            self.assertEqual(ctx.exception.code, "sha256_mismatch")

            # Manifest path traversal must be rejected fail-closed.
            (root / "sha256.json").write_text(json.dumps({"../escape.onnx": "a" * 64}), encoding="utf-8")
            with self.assertRaises(twp.ModelVerificationError) as ctx:
                twp.verify_turn_model_dir(root, "atd_nano")
            self.assertEqual(ctx.exception.code, "manifest_invalid")


class TurnWorkerSupervisorTests(unittest.TestCase):
    def _write_stub(self, directory: Path, body: str) -> Path:
        script = directory / "stub_turn_worker.py"
        script.write_text(textwrap.dedent(body), encoding="utf-8")
        return script

    def test_worker_ipc_round_trip_and_offline_env(self):
        with tempfile.TemporaryDirectory() as tmp:
            stub = self._write_stub(
                Path(tmp),
                """
                import json, os, struct, sys
                assert os.environ.get("HF_HUB_OFFLINE") == "1"
                print(json.dumps({"ok": True, "backend": "atd_nano"}), flush=True)
                stdin = sys.stdin.buffer
                while True:
                    raw = stdin.read(4)
                    if not raw:
                        break
                    hlen = struct.unpack("<I", raw)[0]
                    hdr = json.loads(stdin.read(hlen).decode("utf-8"))
                    alen = struct.unpack("<I", stdin.read(4))[0]
                    audio = stdin.read(alen) if alen else b""
                    if hdr["op"] == "health":
                        reply = {"ok": True, "ready": True}
                    elif hdr["op"] == "reset":
                        reply = {"ok": True, "reset": True}
                    elif hdr["op"] == "step":
                        reply = {"ok": True, "stop_playback": bool(hdr.get("assistant_playing")), "commit_turn": False, "bytes": len(audio)}
                    else:
                        reply = {"ok": False, "code": "unknown_op"}
                    print(json.dumps(reply), flush=True)
                """,
            )
            client = twp.TurnDetectorClient(
                "atd_nano",
                command=[sys.executable, str(stub)],
                verify_before_spawn=False,
                step_timeout_s=0.18,
            )
            self.addCleanup(client.close)
            self.assertTrue(client.ensure())
            self.assertTrue(client.health()["ready"])
            self.assertTrue(client.reset())
            res = client.step(_pcm16_silence(), assistant_playing=True)
            self.assertTrue(res["stop_playback"])
            self.assertEqual(res["bytes"], twp.ATD_CHUNK_BYTES)
            self.assertFalse(client.fallback_active)

    def test_worker_timeout_triggers_dsp_fallback(self):
        with tempfile.TemporaryDirectory() as tmp:
            stub = self._write_stub(
                Path(tmp),
                """
                import json, struct, sys, time
                print(json.dumps({"ok": True, "backend": "atd_nano"}), flush=True)
                stdin = sys.stdin.buffer
                raw = stdin.read(4)
                if raw:
                    hlen = struct.unpack("<I", raw)[0]
                    stdin.read(hlen)
                    alen = struct.unpack("<I", stdin.read(4))[0]
                    stdin.read(alen)
                    time.sleep(2.0)
                """,
            )
            client = twp.TurnDetectorClient(
                "atd_nano",
                command=[sys.executable, str(stub)],
                verify_before_spawn=False,
                step_timeout_s=0.05,
                max_consecutive_timeouts=1,
                cooldown_s=60.0,
            )
            self.addCleanup(client.close)
            self.assertTrue(client.ensure())
            result = client.step(_pcm16_silence(), assistant_playing=True)
            self.assertIsNone(result)
            self.assertTrue(client.fallback_active)
            self.assertEqual(client.fallback_reason, "step_timeout")

    def test_worker_crash_triggers_dsp_fallback(self):
        with tempfile.TemporaryDirectory() as tmp:
            stub = self._write_stub(
                Path(tmp),
                """
                import json, sys
                print(json.dumps({"ok": True, "backend": "smart_turn_v3"}), flush=True)
                sys.exit(42)
                """,
            )
            client = twp.TurnDetectorClient(
                "smart_turn_v3",
                command=[sys.executable, str(stub)],
                verify_before_spawn=False,
                step_timeout_s=0.15,
            )
            self.addCleanup(client.close)
            self.assertTrue(client.ensure())
            time.sleep(0.05)
            result = client.check_eot(_pcm16_tone())
            self.assertIsNone(result)
            self.assertTrue(client.fallback_active)
            self.assertEqual(client.fallback_reason, "worker_crashed")

    def test_missing_weights_fall_back_before_spawn(self):
        with tempfile.TemporaryDirectory() as tmp:
            client = twp.TurnDetectorClient("atd_nano", model_dir=Path(tmp) / "missing")
            self.assertFalse(client.ensure())
            self.assertTrue(client.fallback_active)
            self.assertEqual(client.fallback_reason, "model_dir_missing")
            self.assertIsNone(client.proc)


class FakeTurnClient:
    """In-process deterministic TurnDetectorClient double for socket tests."""

    def __init__(self, backend: str, *, step_fn=None, eot_fn=None, ready: bool = True, fail_reason: str = ""):
        self.backend = backend
        self._step_fn = step_fn
        self._eot_fn = eot_fn
        self._ready = ready
        self.fallback_active = not ready
        self.fallback_reason = fail_reason
        self.resets = 0
        self.closed = False
        self.steps = []
        self.eot_calls = []

    def ensure(self) -> bool:
        return self._ready

    def reset(self) -> bool:
        self.resets += 1
        return True

    def step(self, pcm16: bytes, *, assistant_playing: bool = False):
        self.steps.append((len(pcm16), assistant_playing))
        if self._step_fn is None:
            return {"ok": True, "stop_playback": False, "commit_turn": False, "latency_ms": 5.0}
        return self._step_fn(pcm16, assistant_playing)

    def check_eot(self, pcm16: bytes):
        self.eot_calls.append(len(pcm16))
        if self._eot_fn is None:
            return {"ok": True, "commit_turn": False, "probability": 0.1, "latency_ms": 8.0}
        return self._eot_fn(pcm16)

    def close(self) -> None:
        self.closed = True


class VoiceTurnCancellationAndStreamingTests(unittest.TestCase):
    def test_turn_audio_buffer_is_capped_at_twenty_seconds(self):
        buf = chain.TurnAudioBuffer()
        one_sec = _pcm16_tone(twp.SAMPLE_RATE)
        for _ in range(30):
            buf.append(one_sec)
        self.assertEqual(len(buf), chain.TURN_BUFFER_MAX_BYTES)

    def test_interrupt_stops_tts_frame_pacing_and_persists_honestly(self):
        server = chain.ChainServer("/unused", turn_detector="atd_nano")
        server.harness = "chat"
        server.external_grant = False
        server.turn_client = FakeTurnClient("atd_nano")

        # Synthesize 2 seconds of 48 kHz mono WAV (~20 frames at 100 ms each) so we can barge in mid-playback.
        two_seconds_wav = chain.wav_bytes(_pcm16_tone(48_000 * 2), 48_000)
        first_frame_sent = threading.Event()
        frames_seen = []

        server.hear = lambda raw: "Erzähl mir etwas langes."

        def fake_think(conn, heard, t_start):
            rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
            with mock.patch.object(chain, "post_bytes", return_value=two_seconds_wav):
                server.say(conn, "Dies ist eine lange Antwort für den Haushalt.", rounds, [0], t_start)
            return rounds["text"], rounds["first_audio"]

        server.think_speak = fake_think

        left, right = socket.socketpair()
        with left, right:
            left.settimeout(3.0)
            thread = threading.Thread(
                target=lambda: server.serve_client(right),
                daemon=True,
            )
            received = []

            done_received = threading.Event()

            def _drain_client():
                while (msg := server.read_message(left)) is not None:
                    received.append(msg)
                    if msg[0] == chain.FRAME:
                        frames_seen.append(len(msg[1]))
                        if len(frames_seen) == 2:
                            first_frame_sent.set()
                    elif msg[0] == chain.STATUS and json.loads(msg[1]).get("stage") == "done":
                        done_received.set()

            with mock.patch.dict(os.environ, {"CHAIN_EXTERNAL_GRANT_ID": ""}), \
                    mock.patch.object(chain.Grant, "from_env", return_value=None):
                thread.start()
                # Handshake: ASSETS -> START -> HELLO
                self.assertEqual(server.read_message(left)[0], chain.ASSETS)
                left.sendall(_frame(chain.START, b"{}"))
                hello_kind, hello_payload = server.read_message(left)
                self.assertEqual(hello_kind, chain.HELLO)
                self.assertEqual(json.loads(hello_payload)["turn_detector"], "atd_nano")

                reader = threading.Thread(target=_drain_client, daemon=True)
                reader.start()

                # Send an utterance, wait until 2 TTS frames arrive, then send INTERRUPT (0x05).
                left.sendall(_frame(chain.UTTERANCE, b"\x00\x00\x00\x00" * 64))
                self.assertTrue(first_frame_sent.wait(timeout=2.0), "TTS never started pacing")
                left.sendall(_frame(chain.INTERRUPT, json.dumps({"reason": "user_barge_in"}).encode("utf-8")))
                self.assertTrue(done_received.wait(timeout=2.0), "Interrupted done status never arrived")
                left.shutdown(socket.SHUT_WR)
                reader.join(timeout=3.0)
            thread.join(timeout=3.0)

        statuses = [json.loads(p) for k, p in received if k == chain.STATUS]
        done_statuses = [s for s in statuses if s.get("stage") == "done"]
        self.assertEqual(len(done_statuses), 1)
        self.assertTrue(done_statuses[0].get("interrupted"))
        self.assertEqual(done_statuses[0].get("state"), "done")
        # TTS pacing must have stopped early (fewer than the full 20 frames).
        self.assertLess(len(frames_seen), 15)
        # Interrupted spoken partial text is recorded honestly in session history.
        self.assertEqual(len(server.history), 2)
        self.assertEqual(server.history[0], ("user", "Erzähl mir etwas langes."))
        self.assertIn("lange Antwort", server.history[1][1])

    def test_atd_barge_in_sends_interrupt_to_client_during_playback(self):
        server = chain.ChainServer("/unused", turn_detector="atd_nano")
        server.harness = "chat"
        server.external_grant = False
        server.turn_client = FakeTurnClient(
            "atd_nano",
            step_fn=lambda pcm, playing: {
                "ok": True,
                "stop_playback": bool(playing),
                "commit_turn": False,
                "latency_ms": 4.2,
            },
        )
        two_seconds_wav = chain.wav_bytes(_pcm16_tone(48_000 * 2), 48_000)
        playing_started = threading.Event()
        server.hear = lambda raw: "Hallo"

        def fake_think(conn, heard, t_start):
            rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
            with mock.patch.object(chain, "post_bytes", return_value=two_seconds_wav):
                server.say(conn, "Ich antworte sehr ausführlich.", rounds, [0], t_start)
            return rounds["text"], rounds["first_audio"]

        server.think_speak = fake_think

        left, right = socket.socketpair()
        with left, right:
            left.settimeout(3.0)
            thread = threading.Thread(target=lambda: server.serve_client(right), daemon=True)
            received = []

            done_received = threading.Event()

            def _drain_client():
                while (msg := server.read_message(left)) is not None:
                    received.append(msg)
                    if msg[0] == chain.FRAME:
                        playing_started.set()
                    elif msg[0] == chain.STATUS and json.loads(msg[1]).get("stage") == "done":
                        done_received.set()

            with mock.patch.dict(os.environ, {"CHAIN_EXTERNAL_GRANT_ID": ""}), \
                    mock.patch.object(chain.Grant, "from_env", return_value=None):
                thread.start()
                self.assertEqual(server.read_message(left)[0], chain.ASSETS)
                left.sendall(_frame(chain.START, b"{}"))
                self.assertEqual(server.read_message(left)[0], chain.HELLO)
                reader = threading.Thread(target=_drain_client, daemon=True)
                reader.start()
                left.sendall(_frame(chain.UTTERANCE, b"\x00\x00\x00\x00" * 64))
                self.assertTrue(playing_started.wait(timeout=2.0))
                # Send one 320 ms 16 kHz Int16 AUDIO chunk while assistant is playing.
                left.sendall(_frame(chain.AUDIO, _pcm16_tone()))
                self.assertTrue(done_received.wait(timeout=2.0), "Interrupted done status never arrived")
                left.shutdown(socket.SHUT_WR)
                reader.join(timeout=3.0)
            thread.join(timeout=3.0)

        interrupts = [json.loads(p) for k, p in received if k == chain.INTERRUPT]
        self.assertEqual(interrupts, [{"reason": "atd_barge_in"}])
        done_statuses = [json.loads(p) for k, p in received if k == chain.STATUS and json.loads(p).get("stage") == "done"]
        self.assertEqual(len(done_statuses), 1)
        self.assertTrue(done_statuses[0].get("interrupted"))

    def test_interrupt_never_aborts_mid_protected_tool_write(self):
        server = chain.ChainServer("/unused", turn_detector="atd_nano")
        write_started = threading.Event()
        allow_write_finish = threading.Event()
        events = []

        class RecordingPi:
            def abort(self):
                events.append("pi_abort")

        server.pi_session = RecordingPi()

        def slow_note_write(name, args, **_kwargs):
            events.append("tool_start")
            write_started.set()
            self.assertTrue(allow_write_finish.wait(timeout=2.0))
            events.append("tool_confirmed")
            return "geschrieben: einkauf.md"

        server.toolbox.run_tool = slow_note_write

        worker = threading.Thread(
            target=lambda: server.run_tool("note_write", {"name": "einkauf", "text": "Milch"}),
            daemon=True,
        )
        worker.start()
        self.assertTrue(write_started.wait(timeout=2.0))

        # Request interrupt right in the middle of note_write.
        aborted_immediately = server.request_interrupt(None, reason="atd_barge_in")
        self.assertFalse(aborted_immediately)
        self.assertEqual(events, ["tool_start"])  # Pi abort MUST NOT have fired yet!

        # Let note_write complete and confirm; deferred abort fires immediately after!
        allow_write_finish.set()
        worker.join(timeout=2.0)
        self.assertEqual(events, ["tool_start", "tool_confirmed", "pi_abort"])

    def test_audio_turn_commit_dispatches_once_and_deduplicates_late_utterance(self):
        server = chain.ChainServer("/unused", turn_detector="smart_turn_v3")
        server.harness = "chat"
        server.external_grant = False
        server.turn_client = FakeTurnClient(
            "smart_turn_v3",
            eot_fn=lambda pcm: {"ok": True, "commit_turn": True, "probability": 0.91, "latency_ms": 11.5},
        )
        heard_calls = []
        server.hear = lambda raw: (heard_calls.append(len(raw)) or "Wie spät ist es?")
        server.think_speak = lambda conn, heard, t_start: ("Es ist zwölf Uhr.", None)

        left, right = socket.socketpair()
        with left, right:
            left.settimeout(3.0)
            thread = threading.Thread(target=lambda: server.serve_client(right), daemon=True)
            with mock.patch.dict(os.environ, {"CHAIN_EXTERNAL_GRANT_ID": ""}), \
                    mock.patch.object(chain.Grant, "from_env", return_value=None):
                thread.start()
                self.assertEqual(server.read_message(left)[0], chain.ASSETS)
                left.sendall(_frame(chain.START, b"{}"))
                self.assertEqual(server.read_message(left)[0], chain.HELLO)
                # Stream 1 speech chunk + 1 quiet pause chunk -> triggers smart_turn_v3 check_eot -> turn_commit!
                # Immediately send a late client UTTERANCE (0x04) for the same speech -> must be deduplicated!
                left.sendall(
                    _frame(chain.AUDIO, _pcm16_tone())
                    + _frame(chain.AUDIO, _pcm16_silence())
                    + _frame(chain.UTTERANCE, b"\x00\x00\x00\x00" * 64)
                )
                received = []
                while (msg := server.read_message(left)) is not None:
                    received.append(msg)
                    if msg[0] == chain.STATUS and json.loads(msg[1]).get("stage") == "done":
                        left.shutdown(socket.SHUT_WR)
                        break
                while (msg := server.read_message(left)) is not None:
                    received.append(msg)
            thread.join(timeout=3.0)

        statuses = [json.loads(p) for k, p in received if k == chain.STATUS]
        commit_statuses = [s for s in statuses if s.get("state") == "turn_commit"]
        self.assertEqual(len(commit_statuses), 1)
        self.assertEqual(commit_statuses[0].get("stage"), "turn_commit")
        # ASR ran exactly once (late UTTERANCE was deduplicated!).
        self.assertEqual(len(heard_calls), 1)
        # Buffered 2 * 5120 16 kHz Int16 samples resampled to 48 kHz float32 (3x samples * 4 bytes).
        self.assertEqual(heard_calls[0], 2 * twp.ATD_CHUNK_SAMPLES * 3 * 4)

    def test_atd_nano_post_commit_silence_keeps_late_utterance_deduplicated(self):
        server = chain.ChainServer("/unused", turn_detector="atd_nano")
        server.harness = "chat"
        server.external_grant = False
        step_counter = [0]

        def step_fn(pcm, playing):
            step_counter[0] += 1
            return {
                "ok": True,
                "stop_playback": False,
                "commit_turn": step_counter[0] == 2,
                "latency_ms": 3.0,
            }

        server.turn_client = FakeTurnClient("atd_nano", step_fn=step_fn)
        heard_calls = []
        server.hear = lambda raw: (heard_calls.append(len(raw)) or "Wie viel Strom haben wir?")
        server.think_speak = lambda conn, heard, t_start: ("Aktuell genug Überschuss.", None)

        left, right = socket.socketpair()
        with left, right:
            left.settimeout(3.0)
            thread = threading.Thread(target=lambda: server.serve_client(right), daemon=True)
            with mock.patch.dict(os.environ, {"CHAIN_EXTERNAL_GRANT_ID": ""}), \
                    mock.patch.object(chain.Grant, "from_env", return_value=None):
                thread.start()
                self.assertEqual(server.read_message(left)[0], chain.ASSETS)
                left.sendall(_frame(chain.START, b"{}"))
                self.assertEqual(server.read_message(left)[0], chain.HELLO)
                # Chunk 1 (speech) + chunk 2 (triggers commit_turn) + silence chunks while
                # turn executes/finishes + late client UTTERANCE -> must still deduplicate!
                left.sendall(
                    _frame(chain.AUDIO, _pcm16_tone())
                    + _frame(chain.AUDIO, _pcm16_silence())
                    + _frame(chain.AUDIO, _pcm16_silence())
                    + _frame(chain.AUDIO, _pcm16_silence())
                    + _frame(chain.UTTERANCE, b"\x00\x00\x00\x00" * 64)
                )
                received = []
                while (msg := server.read_message(left)) is not None:
                    received.append(msg)
                    if msg[0] == chain.STATUS and json.loads(msg[1]).get("stage") == "done":
                        left.shutdown(socket.SHUT_WR)
                        break
                while (msg := server.read_message(left)) is not None:
                    received.append(msg)
            thread.join(timeout=3.0)

        commit_statuses = [
            json.loads(p) for k, p in received
            if k == chain.STATUS and json.loads(p).get("state") == "turn_commit"
        ]
        self.assertEqual(len(commit_statuses), 1)
        self.assertEqual(len(heard_calls), 1)

    def test_missing_weights_fall_back_to_dsp_and_utterance_works(self):
        with tempfile.TemporaryDirectory() as tmp:
            server = chain.ChainServer(
                "/unused",
                turn_detector="smart_turn_v3",
                turn_model_dir=str(Path(tmp) / "missing_weights"),
            )
            server.harness = "chat"
            server.external_grant = False
            server.hear = lambda raw: "Hallo"
            server.think_speak = lambda conn, heard, t_start: ("Hallo zurück.", None)

            left, right = socket.socketpair()
            with left, right:
                left.settimeout(3.0)
                left.sendall(_frame(chain.START, b"{}") + _frame(chain.UTTERANCE, b"\x00\x00\x00\x00" * 16))
                left.shutdown(socket.SHUT_WR)
                with mock.patch.dict(os.environ, {"CHAIN_EXTERNAL_GRANT_ID": ""}), \
                        mock.patch.object(chain.Grant, "from_env", return_value=None):
                    server.serve_client(right)
                right.shutdown(socket.SHUT_WR)
                received = []
                while (msg := server.read_message(left)) is not None:
                    received.append(msg)

            hello = next(json.loads(p) for k, p in received if k == chain.HELLO)
            self.assertEqual(hello["turn_detector"], "dsp")
            self.assertEqual(server.active_turn_detector, "dsp")
            transcripts = [p.decode("utf-8") for k, p in received if k == chain.TRANSCRIPT]
            self.assertEqual(transcripts, ["Hallo"])

    def test_turn_diagnostics_never_log_audio_or_transcripts(self):
        stream = io.StringIO()
        obs._CONFIGURED = False
        with mock.patch.dict(os.environ, {"FLUXIBRI_LOG_FORMAT": "json", "FLUXIBRI_LOG_LEVEL": "DEBUG"}):
            obs.configure_logging("fluxibri_voice", stream=stream)
            server = chain.ChainServer("/unused", turn_detector="smart_turn_v3", turn_model_dir="/nonexistent/dir")
            server._ensure_turn_detector()
        obs._CONFIGURED = False
        rows = [json.loads(line) for line in stream.getvalue().splitlines() if line.strip()]
        turn_rows = [row for row in rows if str(row.get("event", "")).startswith("turn.")]
        self.assertTrue(turn_rows)
        for row in turn_rows:
            self.assertNotIn("transcript", row)
            self.assertNotIn("audio", row)
            self.assertNotIn("pcm", row)


if __name__ == "__main__":
    unittest.main()
