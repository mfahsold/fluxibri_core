"""Focused regression tests for P0/P1 voice runtime hardening fixes."""

from __future__ import annotations

import importlib.util
import io
import json
import os
from pathlib import Path
import queue
import socket
import struct
import sys
import tempfile
import threading
import time
import types
import unittest
from unittest import mock

from fluxibri.i18n import use_locale
from voice import asr_worker_process
from voice import fluxibri_voice as chain
from voice import gate as gate_module


def _frame(kind: int, payload: bytes = b"") -> bytes:
    return struct.pack("<BI", kind, len(payload)) + payload


def _shorts(values) -> bytes:
    return struct.pack("<%dh" % len(values), *values)


class _FakeHttpResponse:
    def __init__(self, payload: dict, status: int = 200):
        self.status = status
        self._body = json.dumps(payload).encode("utf-8")

    def read(self, limit: int = -1) -> bytes:
        return self._body[:limit] if limit and limit > 0 else self._body

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        return False


class _FakeTurnClient:
    def __init__(self, backend: str = "atd_nano"):
        self.backend = backend
        self.fallback_active = False
        self.fallback_reason = ""
        self.closed = False

    def ensure(self) -> bool:
        return True

    def reset(self) -> None:
        pass

    def step(self, pcm: bytes, assistant_playing: bool = False):
        return {"ok": True, "stop_playback": False, "commit_turn": False, "latency_ms": 1.0}

    def close(self) -> None:
        self.closed = True


class LocalEarHardeningTests(unittest.TestCase):
    def test_concurrent_ensure_and_transcribe_spawn_only_one_worker(self):
        ear = chain.LocalEar(timeout=2.0)
        spawn_count = 0
        spawn_lock = threading.Lock()
        first_spawn_entered = threading.Event()
        release_handshake = threading.Event()

        class FakeProc:
            pid = 12345

            def __init__(self):
                self.stdin = mock.Mock()
                self.stdout = mock.Mock()
                self.stderr = None
                self._alive = True

            def poll(self):
                return None if self._alive else 0

            def terminate(self):
                self._alive = False

            def kill(self):
                self._alive = False

            def wait(self, timeout=None):
                self._alive = False
                return 0

        def fake_popen(*_args, **_kwargs):
            nonlocal spawn_count
            with spawn_lock:
                spawn_count += 1
            first_spawn_entered.set()
            return FakeProc()

        line_calls = 0

        def fake_line(_seconds):
            nonlocal line_calls
            line_calls += 1
            if line_calls == 1:
                release_handshake.wait(timeout=2.0)
                return {"ok": True, "backend": "parakeet", "model": "demo-asr"}
            return {"text": "Hallo Fluxibri"}

        results = {}
        with mock.patch.object(chain.subprocess, "Popen", side_effect=fake_popen), \
                mock.patch.object(ear, "_line", side_effect=fake_line):
            t1 = threading.Thread(target=lambda: results.setdefault("ensure", ear._ensure()))
            t2 = threading.Thread(target=lambda: results.setdefault("text", ear.transcribe(b"\x00" * 16)))
            t1.start()
            self.assertTrue(first_spawn_entered.wait(timeout=2.0))
            t2.start()
            time.sleep(0.05)
            release_handshake.set()
            t1.join(timeout=2.0)
            t2.join(timeout=2.0)

        self.assertEqual(spawn_count, 1, "Concurrent _ensure/transcribe must not spawn duplicate workers")
        self.assertTrue(results.get("ensure"))
        self.assertEqual(results.get("text"), "Hallo Fluxibri")

    def test_repeated_worker_crash_uses_bounded_retry_without_recursion_error(self):
        ear = chain.LocalEar(timeout=0.5)
        spawns = []

        class CrashingProc:
            pid = 0  # avoid os.killpg in mock

            def __init__(self):
                self.stdin = mock.Mock()
                self.stdin.write.side_effect = BrokenPipeError("worker crashed after handshake")
                self.stdout = mock.Mock()
                self.stderr = None
                self._alive = True

            def poll(self):
                return None if self._alive else 1

            def terminate(self):
                self._alive = False

            def kill(self):
                self._alive = False

            def wait(self, timeout=None):
                self._alive = False
                return 1

        def fake_popen(*_args, **_kwargs):
            proc = CrashingProc()
            spawns.append(proc)
            return proc

        now_t = [100.0]
        with mock.patch.object(chain.subprocess, "Popen", side_effect=fake_popen), \
                mock.patch.object(ear, "_line", return_value={"ok": True}), \
                mock.patch.object(chain.time, "monotonic", side_effect=lambda: now_t[0]):
            # First failing turn: 1 initial attempt + 1 bounded retry = 2 spawns, then backoff.
            self.assertIsNone(ear.transcribe(b"\x00" * 16))
            self.assertEqual(len(spawns), 2)
            self.assertEqual(ear.retry_at, 100.0 + ear.RETRY_SECONDS)
            self.assertFalse(ear.dead)

            # During cooldown, no new worker is spawned.
            now_t[0] = 120.0
            self.assertIsNone(ear.transcribe(b"\x00" * 16))
            self.assertEqual(len(spawns), 2)

            # After cooldown expires, a second repeated crash marks ear permanently dead.
            now_t[0] = 200.0
            self.assertIsNone(ear.transcribe(b"\x00" * 16))
            self.assertEqual(len(spawns), 4)
            self.assertTrue(ear.dead)

            # Once dead, even past cooldown it never spawns again.
            now_t[0] = 500.0
            self.assertIsNone(ear.transcribe(b"\x00" * 16))
            self.assertEqual(len(spawns), 4)

    def test_close_prevents_respawn_and_serve_forever_cleans_up_single_session(self):
        with tempfile.TemporaryDirectory(dir="/tmp") as tmp:
            sock_path = os.path.join(tmp, "voice.sock")
            created_servers = []
            real_chain_server = chain.ChainServer

            class FakeConn:
                def __enter__(self):
                    return self

                def __exit__(self, *_exc):
                    return False

            class FakeListener:
                def __init__(self):
                    self.bound_path = None
                    self.closed = False

                def bind(self, path):
                    self.bound_path = path
                    Path(path).write_bytes(b"")

                def listen(self, _backlog):
                    pass

                def accept(self):
                    return FakeConn(), ""

                def close(self):
                    self.closed = True

            listener = FakeListener()

            def make_server(path, **kwargs):
                srv = real_chain_server(path, **kwargs)
                srv.asr_mode = "pi"
                srv.chat_url = ""
                srv.asr_url = ""
                srv.tts_url = ""
                srv.gate_url = ""
                srv.ear.close = mock.Mock(wraps=srv.ear.close)
                srv.serve_client = mock.Mock()
                created_servers.append(srv)
                return srv

            with mock.patch.dict(os.environ, {"FLUXIBRI_SINGLE_SESSION": "1"}), \
                    mock.patch.object(chain.socket, "socket", return_value=listener), \
                    mock.patch.object(chain, "ChainServer", side_effect=make_server):
                chain.serve_forever(sock_path)

            self.assertEqual(len(created_servers), 1)
            created_servers[0].ear.close.assert_called_once()
            self.assertTrue(created_servers[0].ear.dead)
            self.assertFalse(created_servers[0].ear._ensure())
            self.assertTrue(listener.closed)
            self.assertFalse(os.path.exists(sock_path))


class SplitReaderDisconnectTests(unittest.TestCase):
    def test_full_turn_queue_client_disconnect_does_not_deadlock_and_interrupts(self):
        server = chain.ChainServer("/unused", turn_detector="atd_nano")
        server.harness = "chat"
        server.external_grant = False
        server.turn_client = _FakeTurnClient("atd_nano")

        first_turn_started = threading.Event()
        interrupt_reasons = []
        pi_close_count = [0]

        class FakePi:
            def abort(self):
                interrupt_reasons.append("pi_abort")

            def close(self):
                pi_close_count[0] += 1

        server.pi_session = FakePi()
        orig_request_interrupt = server.request_interrupt

        def tracking_interrupt(conn, *, reason="atd_barge_in", notify_client=False):
            interrupt_reasons.append(reason)
            return orig_request_interrupt(conn, reason=reason, notify_client=notify_client)

        server.request_interrupt = tracking_interrupt

        def blocking_handle_utterance(conn, raw, grant):
            first_turn_started.set()
            # Block until cancelled by client_closed or INTERRUPT.
            server._cancel_event.wait(timeout=5.0)
            return True

        server.handle_utterance = blocking_handle_utterance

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

                # Send 1 active turn + 6 more UTTERANCE frames to overflow maxsize=4 queue,
                # plus an INTERRUPT to verify the reader is NOT blocked by a full queue.
                left.sendall(_frame(chain.UTTERANCE, b"\x00" * 16))
                self.assertTrue(first_turn_started.wait(timeout=2.0))
                burst = b"".join(_frame(chain.UTTERANCE, b"\x01" * 16) for _ in range(6))
                left.sendall(burst)
                # Close client while worker is blocked and queue is completely full.
                left.close()

            thread.join(timeout=3.0)
            self.assertFalse(thread.is_alive(), "serve_client deadlocked on full queue + client disconnect")

        self.assertIn("client_closed", interrupt_reasons)
        self.assertEqual(pi_close_count[0], 1)
        self.assertIsNone(server.pi_session)

    def test_enqueue_turn_is_non_blocking_when_queue_full(self):
        server = chain.ChainServer("/unused", turn_detector="atd_nano")
        q: "queue.Queue" = queue.Queue(maxsize=2)
        self.assertTrue(server._enqueue_turn(q, b"a"))
        self.assertTrue(server._enqueue_turn(q, b"b"))
        self.assertFalse(server._enqueue_turn(q, b"c"))
        self.assertEqual(server._queued_turns, 2)

    def test_interrupt_processed_immediately_even_when_turn_queue_is_full_and_stop_pi_is_race_safe(self):
        server = chain.ChainServer("/unused", turn_detector="atd_nano")
        server.harness = "chat"
        server.external_grant = False
        server.turn_client = _FakeTurnClient("atd_nano")

        turn_started = threading.Event()
        interrupted_seen = threading.Event()
        close_count = [0]
        close_lock = threading.Lock()

        class SlowClosePi:
            def abort(self):
                pass

            def close(self):
                time.sleep(0.02)
                with close_lock:
                    close_count[0] += 1

        server.pi_session = SlowClosePi()

        def blocking_turn(conn, raw, grant):
            turn_started.set()
            if server._cancel_event.wait(timeout=3.0) and server._cancel_reason == "urgent_barge_in":
                interrupted_seen.set()
            return True

        server.handle_utterance = blocking_turn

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

                # Fill worker + entire maxsize=4 queue + overflow, then immediately send INTERRUPT.
                left.sendall(_frame(chain.UTTERANCE, b"\x00" * 16))
                self.assertTrue(turn_started.wait(timeout=2.0))
                overflow_and_interrupt = (
                    b"".join(_frame(chain.UTTERANCE, b"\x01" * 16) for _ in range(6))
                    + _frame(chain.INTERRUPT, json.dumps({"reason": "urgent_barge_in"}).encode("utf-8"))
                )
                left.sendall(overflow_and_interrupt)
                self.assertTrue(
                    interrupted_seen.wait(timeout=2.0),
                    "INTERRUPT (0x05) was stalled by full turn_queue",
                )
                left.close()
            thread.join(timeout=3.0)
            self.assertFalse(thread.is_alive())

        # Concurrent _stop_pi() calls close pi_session exactly once.
        server.pi_session = SlowClosePi()
        close_count[0] = 0
        stoppers = [threading.Thread(target=server._stop_pi) for _ in range(4)]
        for t_stop in stoppers:
            t_stop.start()
        for t_stop in stoppers:
            t_stop.join(timeout=2.0)
        self.assertEqual(close_count[0], 1)
        self.assertIsNone(server.pi_session)


class OversizedFrameRejectionTests(unittest.TestCase):
    def test_chain_server_rejects_oversized_frame_without_allocating(self):
        server = chain.ChainServer("/unused")
        left, right = socket.socketpair()
        with left, right:
            # Send a 5-byte header claiming 4 GiB payload (no payload bytes follow).
            left.sendall(struct.pack("<BI", chain.UTTERANCE, 0xFFFFFFFF))
            right.settimeout(1.0)
            self.assertIsNone(server.read_message(right))

    def test_asr_worker_rejects_oversized_frame_before_reading_payload(self):
        oversized = struct.pack("<I", asr_worker_process.MAX_FRAME_BYTES + 1)
        with self.assertRaises(ValueError):
            asr_worker_process.read_frame(io.BytesIO(oversized))

        fake_stdin = mock.Mock()
        fake_stdin.buffer = io.BytesIO(oversized)
        fake_stdout = io.StringIO()
        fake_stderr = io.StringIO()
        fake_numpy = types.ModuleType("numpy")
        fake_numpy.float32 = float
        fake_numpy.zeros = lambda n, dtype=None: [0.0] * n
        fake_numpy.frombuffer = lambda raw, dtype=None: raw

        with mock.patch.dict(sys.modules, {"numpy": fake_numpy}), \
                mock.patch.object(asr_worker_process, "set_qos"), \
                mock.patch.object(asr_worker_process, "transcriber", return_value=lambda _pcm: ""), \
                mock.patch.object(asr_worker_process.sys, "stdin", fake_stdin), \
                mock.patch.object(asr_worker_process.sys, "stdout", fake_stdout), \
                mock.patch.object(asr_worker_process.sys, "stderr", fake_stderr):
            rc = asr_worker_process.main()
        self.assertEqual(rc, 1)
        lines = [json.loads(line) for line in fake_stdout.getvalue().splitlines() if line.strip()]
        self.assertEqual(lines[-1]["error"], "frame_too_large")

    def test_voice_probe_rejects_oversized_incoming_and_outgoing_frames(self):
        probe_path = Path(__file__).resolve().parents[2] / "scripts" / "voice_probe.py"
        spec = importlib.util.spec_from_file_location("voice_probe_test_mod", probe_path)
        probe = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(probe)

        left, right = socket.socketpair()
        with left, right:
            left.sendall(struct.pack("<BI", probe.FRAME, probe.MAX_FRAME_BYTES + 1))
            with self.assertRaisesRegex(ValueError, "oversized frame"):
                probe.receive(right, time.monotonic() + 2.0)

        with self.assertRaisesRegex(ValueError, "oversized outgoing frame"):
            probe.send(mock.Mock(), probe.UTTERANCE, b"\x00" * (probe.MAX_FRAME_BYTES + 1))


class VoiceStateIntegrityAndLocaleTests(unittest.TestCase):
    def test_quality_tts_fallback_without_economy_profile_does_not_keyerror(self):
        wav = chain.wav_bytes(_shorts([800] * 24), 24000)

        # Case 1: quality profile fails, no "economy" key, distinct self.tts_url exists -> uses self.tts_url
        server = chain.ChainServer("/unused")
        server.external_grant = False
        server.tts_profiles = {"quality": {"url": "http://127.0.0.1:8185/tts", "model": "qual-tts"}}
        server.tts_url = "http://127.0.0.1:8186/tts"
        server.tts_tier = "quality"
        server.send = mock.Mock()
        server.send_status = mock.Mock()
        server.send_activity = mock.Mock()
        rounds = {"text": "", "first_audio": None}
        with mock.patch.object(chain, "post_bytes", side_effect=[b"bad-wav", wav]) as post, \
                mock.patch.object(server, "_resolve_worker_model", return_value="fallback-tts"):
            server.say(None, "Hallo.", rounds, [0], time.monotonic())
        self.assertEqual([c.args[0] for c in post.call_args_list], [
            "http://127.0.0.1:8185/tts", "http://127.0.0.1:8186/tts",
        ])
        self.assertEqual(server.tts_tier, "economy")

        # Case 2: quality profile fails, no "economy" key, and self.tts_url matches failed URL -> re-raises VoiceFailure
        server2 = chain.ChainServer("/unused")
        server2.external_grant = False
        server2.tts_profiles = {"quality": {"url": "http://127.0.0.1:8185/tts", "model": "qual-tts"}}
        server2.tts_url = "http://127.0.0.1:8185/tts"
        server2.tts_tier = "quality"
        server2.send = mock.Mock()
        with mock.patch.object(chain, "post_bytes", side_effect=[b"bad-wav"]):
            with self.assertRaises(chain.VoiceFailure):
                server2.say(None, "Hallo.", {"text": "", "first_audio": None}, [0], time.monotonic())

    def test_resolve_worker_model_does_not_cache_empty_on_transient_failure(self):
        server = chain.ChainServer("/unused")
        url = "http://127.0.0.1:8085/tts"
        with mock.patch.object(chain, "open_endpoint", side_effect=OSError("starting up")):
            self.assertEqual(server._resolve_worker_model("tts", url), "")
        self.assertNotIn(url, server._worker_models)

        with mock.patch.object(
            chain, "open_endpoint",
            return_value=_FakeHttpResponse({"status": "ok", "model": "recovered-tts"}),
        ) as probe:
            self.assertEqual(server._resolve_worker_model("tts", url), "recovered-tts")
            self.assertEqual(server._resolve_worker_model("tts", url), "recovered-tts")
        probe.assert_called_once()

    def test_grant_end_preserves_grant_id_on_failure_and_clears_on_200_or_404(self):
        grant = gate_module.Grant("http://127.0.0.1:8091", "voice:chain")
        grant.grant_id = "g-123"
        grant.seconds_left = 120

        # Transient network error (0) and 500 must preserve grant_id for retry.
        with mock.patch.object(grant, "_post", return_value=(0, {"error": {"message": "conn refused"}})):
            self.assertFalse(grant.end())
        self.assertEqual(grant.grant_id, "g-123")

        with mock.patch.object(grant, "_post", return_value=(503, {"error": {"message": "busy"}})):
            self.assertFalse(grant.end())
        self.assertEqual(grant.grant_id, "g-123")

        # Confirmed release (200) clears grant_id.
        with mock.patch.object(grant, "_post", return_value=(200, {"ok": True})):
            self.assertTrue(grant.end())
        self.assertEqual(grant.grant_id, "")
        self.assertEqual(grant.seconds_left, 0)

        # Already-ended grant (404) clears grant_id.
        grant.grant_id = "g-404"
        with mock.patch.object(grant, "_post", return_value=(404, {"error": {"message": "not found"}})):
            self.assertTrue(grant.end())
        self.assertEqual(grant.grant_id, "")

    def test_spoken_length_unit_and_search_announcement_respect_household_locale(self):
        with use_locale(household="en"):
            self.assertEqual(chain._spoken_length_unit("words"), "words")
            self.assertEqual(chain._spoken_length_unit("chars"), "characters")

            # Pi harness web_search announcement respects household=en
            spoken = []
            server = chain.ChainServer("/unused")
            server.harness = "pi"
            server.send_status = mock.Mock()
            server.say = lambda conn, text, rounds, counter, started, record=True, **_kw: spoken.append((text, record))

            class Session:
                def prompt(self_inner, prompt, on_event=None, **_opts):
                    on_event({"type": "tool_execution_start", "toolName": "web_search"})
                    server._successful_tools.add("web_search")
                    return {"text": "It will rain tomorrow."}

            server.pi_session = Session()
            server.think_speak(None, "Search the web for tomorrow's weather.", 0.0)
            self.assertEqual(spoken[0], ("I am checking the web.", False))

            # DossierLengthError exceeds_max uses English "words" under household=en
            server2 = chain.ChainServer("/unused")
            server2.harness = "pi"
            server2.current_turn_id = "t_en_limit"
            server2.send_status = mock.Mock()
            spoken2 = []
            server2._speak_work_reply = lambda conn, text, t_start: (spoken2.append(text) or (text, None))
            fake_plan = mock.Mock(
                work_steps=("dossier",),
                tools=("web_search", "note_write"),
                tools_disabled=False,
                access=mock.Mock(),
            )
            with mock.patch.object(chain, "plan_turn", return_value=fake_plan), \
                    mock.patch.object(
                        chain, "dossier_limits",
                        side_effect=chain.DossierLengthError(
                            "too long", reason="exceeds_max", requested=20000, limit=5000, unit="words"
                        ),
                    ):
                server2.think_speak(None, "Write a 20000 word dossier.", 0.0)
            self.assertEqual(len(spoken2), 1)
            self.assertIn("20000 words", spoken2[0])
            self.assertNotIn("Wörtern", spoken2[0])

            # Legacy chat harness web_search announcement respects household=en
            server3 = chain.ChainServer("/unused")
            server3.harness = "chat"
            server3.send_status = mock.Mock()
            spoken3 = []
            server3.say = lambda conn, text, rounds, counter, started, record=True, **_kw: spoken3.append((text, record))

            def fake_stream_round(conn, body, rounds, counter, t_start, on_tool=None, **_kw):
                if on_tool is not None and not spoken3:
                    on_tool({"function": {"name": "web_search"}})
                return "Done.", []

            server3._stream_round = fake_stream_round
            server3.think_speak(None, "Search the web for solar news.", 0.0)
            self.assertEqual(spoken3, [("I am checking the web.", False)])

        with use_locale(household="de"):
            self.assertEqual(chain._spoken_length_unit("words"), "Wörtern")
            self.assertEqual(chain._spoken_length_unit("chars"), "Zeichen")


if __name__ == "__main__":
    unittest.main()
