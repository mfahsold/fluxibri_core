"""Tests for Voice live request-processing and cluster/fleet status visibility."""

from __future__ import annotations

import contextlib
import io
import json
import os
import struct
import time
import unittest
from unittest import mock

from fluxibri.gate_http import (
    InflightPoller,
    parse_surplus_header,
    parse_warm_header,
    summarize_channels_cluster,
)
from fluxibri.presentation import LIVE_EVENT_PREFIX, summarize_tool_finding
from fluxibri.system_status import build_system_status
from fluxibri import tui
from harness import ask
from voice import asr_worker_process
from voice import fluxibri_voice as chain


def _shorts(values):
    return struct.pack("<%dh" % len(values), *values)


class _FakeHttpResponse:
    def __init__(self, body, *, status=200, headers=None):
        self.status = status
        self.headers = dict(headers or {})
        self._raw = body if isinstance(body, bytes) else json.dumps(body).encode("utf-8")

    def read(self, limit=-1):
        return self._raw if limit is None or limit < 0 else self._raw[:limit]

    def __enter__(self):
        return self

    def __exit__(self, *_exc):
        return False


class ClusterSummaryAndPollerTests(unittest.TestCase):
    def test_summarize_channels_cluster_counts_states_slots_and_active_channels(self):
        payload = {
            "channels": [
                {"name": "edge-a", "backend_running": True, "inflight": 0, "max_inflight": 2},
                {"name": "edge-b", "backend_running": True, "inflight": 1, "max_inflight": 2},
                {"name": "burst-a", "on_demand": True, "backend_running": False, "inflight": 0, "max_inflight": 1},
                {"name": "burst-b", "on_demand": True, "backend_running": False, "inflight": 1, "max_inflight": 1},
                {"name": "broken", "backend_running": False, "circuit_open": True, "inflight": 0, "max_inflight": 2},
            ],
            "active": [
                {"id": "r_1", "channel": "edge-b", "model": "demo-small", "phase": "generating", "warm": True},
                {"id": "r_2", "channel": "burst-b", "model": "demo-large", "phase": "waking", "warm": False},
            ],
        }
        summary = summarize_channels_cluster(payload)
        self.assertEqual(summary, {
            "kind": "cluster",
            "online": 2,
            "busy": 2,
            "standby": 1,
            "offline": 1,
            "inflight": 2,
            "total_slots": 6,
            "active_channels": ["burst-b", "edge-b"],
        })
        self.assertIsNone(summarize_channels_cluster({}))
        self.assertIsNone(summarize_channels_cluster({"channels": []}))
        self.assertIsNone(summarize_channels_cluster({"channels": ["bad"]}))

    def test_inflight_poller_emits_cluster_route_and_phase_transitions_passively(self):
        snapshots = iter([
            {
                "channels": [
                    {"name": "worker-a", "on_demand": True, "backend_running": False, "inflight": 1, "max_inflight": 1},
                    {"name": "worker-b", "backend_running": True, "inflight": 0, "max_inflight": 2},
                ],
                "active": [{
                    "id": "req-1",
                    "channel": "worker-a",
                    "model": "demo-large",
                    "pool": "agent",
                    "required_tier": "large",
                    "warm": False,
                    "phase": "waking",
                    "elapsed_ms": 120,
                    "surplus_w": 1250.0,
                    "rejected": ["worker-c"],
                }],
            },
            # Identical snapshot must not duplicate events
            {
                "channels": [
                    {"name": "worker-a", "on_demand": True, "backend_running": False, "inflight": 1, "max_inflight": 1},
                    {"name": "worker-b", "backend_running": True, "inflight": 0, "max_inflight": 2},
                ],
                "active": [{
                    "id": "req-1",
                    "channel": "worker-a",
                    "model": "demo-large",
                    "pool": "agent",
                    "required_tier": "large",
                    "warm": False,
                    "phase": "waking",
                    "elapsed_ms": 400,
                    "surplus_w": 1250.0,
                    "rejected": ["worker-c"],
                }],
            },
            # Phase advances to generating and channel becomes running
            {
                "channels": [
                    {"name": "worker-a", "on_demand": True, "backend_running": True, "inflight": 1, "max_inflight": 1},
                    {"name": "worker-b", "backend_running": True, "inflight": 0, "max_inflight": 2},
                ],
                "active": [{
                    "id": "req-1",
                    "channel": "worker-a",
                    "model": "demo-large",
                    "pool": "agent",
                    "required_tier": "large",
                    "warm": False,
                    "phase": "generating",
                    "elapsed_ms": 900,
                    "surplus_w": 1250.0,
                    "rejected": ["worker-c"],
                }],
            },
        ])
        events = []
        stage_lines = []
        poller = InflightPoller(
            "http://127.0.0.1:8091",
            emit=events.append,
            on_stage_text=stage_lines.append,
            fetch_fn=lambda: next(snapshots),
        )
        poller.poll_once()
        poller.poll_once()
        poller.poll_once()

        clusters = [e for e in events if e["kind"] == "cluster"]
        routes = [e for e in events if e["kind"] == "route"]
        stages = [e for e in events if e["kind"] == "stage"]
        self.assertEqual(len(clusters), 2)
        self.assertEqual(clusters[0]["online"], 1)
        self.assertEqual(clusters[0]["busy"], 1)
        self.assertEqual(clusters[1]["online"], 2)
        self.assertEqual(len(routes), 2)
        self.assertEqual(routes[0]["phase"], "waking")
        self.assertIs(routes[0]["warm"], False)
        self.assertEqual(routes[0]["pool"], "agent")
        self.assertEqual(routes[0]["surplus_w"], 1250.0)
        self.assertEqual(routes[0]["rejected"], ["worker-c"])
        self.assertIsNone(routes[0]["tokens"])
        self.assertEqual(routes[1]["phase"], "generating")
        self.assertEqual([s["stage"] for s in stages], ["waking", "thinking"])
        self.assertTrue(all(s.get("detail") for s in stages))
        self.assertEqual(len(stage_lines), 2)

    def test_header_parsers(self):
        self.assertIs(parse_warm_header("true"), True)
        self.assertIs(parse_warm_header("False"), False)
        self.assertIsNone(parse_warm_header(""))
        self.assertEqual(parse_surplus_header("950"), 950.0)
        self.assertIsNone(parse_surplus_header("nan"))
        self.assertIsNone(parse_surplus_header(True))


class AsrWorkerMetadataTests(unittest.TestCase):
    def test_short_model_name_and_worker_json_output_include_backend_and_model(self):
        self.assertEqual(asr_worker_process.short_model_name("org/demo-asr-v3"), "demo-asr-v3")
        self.assertEqual(asr_worker_process.short_model_name("/local/models/demo-asr/"), "demo-asr")
        self.assertEqual(asr_worker_process.short_model_name(""), "")

        samples = struct.pack("<ffff", 0.1, -0.1, 0.2, -0.2)
        raw_in = struct.pack("<I", len(samples)) + samples
        fake_stdin = mock.Mock()
        fake_stdin.buffer = io.BytesIO(raw_in)
        fake_stdout = io.StringIO()
        fake_stderr = io.StringIO()

        with mock.patch.object(asr_worker_process, "BACKEND", "demo-backend"), \
                mock.patch.object(asr_worker_process, "REPO", "org/demo-asr-v3"), \
                mock.patch.object(asr_worker_process, "set_qos"), \
                mock.patch.object(asr_worker_process, "transcriber", return_value=lambda _pcm: "Hallo Welt"), \
                mock.patch.object(asr_worker_process.sys, "stdin", fake_stdin), \
                mock.patch.object(asr_worker_process.sys, "stdout", fake_stdout), \
                mock.patch.object(asr_worker_process.sys, "stderr", fake_stderr):
            rc = asr_worker_process.main()
        self.assertEqual(rc, 0)
        lines = [json.loads(line) for line in fake_stdout.getvalue().splitlines() if line.strip()]
        self.assertEqual(lines[0], {"ok": True, "backend": "demo-backend", "model": "demo-asr-v3"})
        self.assertEqual(lines[1]["text"], "Hallo Welt")
        self.assertEqual(lines[1]["backend"], "demo-backend")
        self.assertEqual(lines[1]["model"], "demo-asr-v3")


class VoiceActivityTelemetryTests(unittest.TestCase):
    def _record_activities(self, server):
        activities = []
        server.send_json = lambda conn, kind, obj: (
            activities.append(obj) if kind == chain.ACTIVITY else None
        )
        return activities

    def test_hear_emits_local_asr_activity_and_fallback_to_remote_asr(self):
        server = chain.ChainServer("/unused")
        server.asr_mode = "local"
        server.asr_url = "http://127.0.0.1:8086/asr"
        server._active_conn = object()
        activities = self._record_activities(server)
        audio = struct.pack("<fff", 0.2, 0.2, 0.2)

        # 1) Local ASR succeeds
        def local_ok(_raw):
            server.ear.last_meta = {"backend": "parakeet", "model": "demo-local-asr"}
            return "Guten Morgen"

        with mock.patch.object(server.ear, "transcribe", side_effect=local_ok):
            heard = server.hear(audio)
        self.assertEqual(heard, "Guten Morgen")
        asr_events = [e for e in activities if e["kind"] == "asr"]
        self.assertEqual(len(asr_events), 1)
        self.assertEqual(asr_events[0]["mode"], "local")
        self.assertEqual(asr_events[0]["backend"], "parakeet")
        self.assertEqual(asr_events[0]["model"], "demo-local-asr")
        self.assertIs(asr_events[0]["fallback"], False)
        self.assertIsInstance(asr_events[0]["duration_ms"], int)

        # 2) Local ASR fails -> fallback stage notice + remote ASR with /health model
        activities.clear()
        with mock.patch.object(server.ear, "transcribe", return_value=None), \
                mock.patch.object(chain, "post_bytes", return_value=b'{"text": "Wie geht es"}'), \
                mock.patch.object(
                    chain, "open_endpoint",
                    return_value=_FakeHttpResponse({"status": "ok", "model": "remote-asr-demo"}),
                ):
            heard = server.hear(audio)
        self.assertEqual(heard, "Wie geht es")
        self.assertTrue(any(e["kind"] == "stage" and e["stage"] == "asr_fallback" for e in activities))
        remote_asr = [e for e in activities if e["kind"] == "asr"]
        self.assertEqual(len(remote_asr), 1)
        self.assertEqual(remote_asr[0]["mode"], "remote")
        self.assertEqual(remote_asr[0]["model"], "remote-asr-demo")
        self.assertIs(remote_asr[0]["fallback"], True)

    def test_say_emits_tts_activity_without_profiles_and_on_quality_fallback(self):
        wav = chain.wav_bytes(_shorts([800] * 24), 24000)

        # 1) Unconfigured tts_profiles -> discovers model from /health, emits ACTIVITY(kind="tts")
        server = chain.ChainServer("/unused")
        server.external_grant = False
        server.tts_profiles = {}
        server.tts_tier = "standard"
        server.tts_url = "http://127.0.0.1:8085/tts"
        server.send = mock.Mock()
        activities = []
        statuses = []

        def fake_send_json(conn, kind, obj):
            if kind == chain.ACTIVITY:
                activities.append(obj)
            elif kind == chain.STATUS:
                statuses.append(obj)

        server.send_json = fake_send_json
        rounds = {"text": "", "first_audio": None}
        with mock.patch.object(chain, "post_bytes", return_value=wav), \
                mock.patch.object(
                    chain, "open_endpoint",
                    return_value=_FakeHttpResponse({"status": "ok", "model": "demo-tts-worker"}),
                ):
            server.say(object(), "Hallo Welt.", rounds, [0], time.monotonic())
        tts_events = [e for e in activities if e["kind"] == "tts"]
        self.assertEqual(tts_events, [{
            "kind": "tts",
            "tier": "standard",
            "model": "demo-tts-worker",
            "fallback": False,
        }])
        self.assertTrue(any(s.get("tts_voice") == {"tier": "standard", "model": "demo-tts-worker"} for s in statuses))

        # 2) Unreachable /health -> model is "", never hardcoded, still emits ACTIVITY(kind="tts")
        server2 = chain.ChainServer("/unused")
        server2.external_grant = False
        server2.tts_profiles = {}
        server2.tts_tier = "standard"
        server2.tts_url = "http://127.0.0.1:1/tts"
        server2.send = mock.Mock()
        activities2 = self._record_activities(server2)
        rounds2 = {"text": "", "first_audio": None}
        with mock.patch.object(chain, "post_bytes", return_value=wav), \
                mock.patch.object(chain, "open_endpoint", side_effect=OSError("unreachable")):
            server2.say(object(), "Hallo.", rounds2, [0], time.monotonic())
        self.assertEqual(
            [e for e in activities2 if e["kind"] == "tts"],
            [{"kind": "tts", "tier": "standard", "model": "", "fallback": False}],
        )

        # 3) Quality -> economy fallback emits stage notice + tts(fallback=True)
        server3 = chain.ChainServer("/unused")
        server3.external_grant = False
        server3.tts_profiles = {
            "economy": {"url": "http://127.0.0.1:9/tts", "model": "econ-tts"},
            "quality": {"url": "http://127.0.0.1:10/tts", "model": "qual-tts"},
        }
        server3.tts_tier = "quality"
        server3.send = mock.Mock()
        activities3 = self._record_activities(server3)
        rounds3 = {"text": "", "first_audio": None}
        with mock.patch.object(chain, "post_bytes", side_effect=[b"bad-wav", wav]):
            server3.say(object(), "Hallo.", rounds3, [0], time.monotonic())
        self.assertTrue(any(e["kind"] == "stage" and e["stage"] == "tts_fallback" for e in activities3))
        self.assertEqual(
            [e for e in activities3 if e["kind"] == "tts"],
            [{"kind": "tts", "tier": "economy", "model": "econ-tts", "fallback": True}],
        )

    def test_session_start_and_pi_brain_emit_cluster_and_route_activities(self):
        channels_payload = {
            "channels": [
                {"name": "node-a", "backend_running": True, "inflight": 1, "max_inflight": 2},
                {"name": "node-b", "on_demand": True, "backend_running": False, "inflight": 0, "max_inflight": 1},
            ],
            "active": [{
                "id": "r_voice",
                "channel": "node-a",
                "model": "demo-voice-model",
                "pool": "agent",
                "required_tier": "small",
                "warm": True,
                "phase": "generating",
                "elapsed_ms": 50,
                "surplus_w": 640.0,
                "rejected": [],
            }],
        }

        server = chain.ChainServer("/unused")
        server.gate_url = "http://127.0.0.1:8091"
        server.harness = "pi"
        server.external_grant = False
        server.send = mock.Mock()
        server.say = lambda conn, text, rounds, counter, t_start, **_kw: rounds.__setitem__("text", text)
        activities = self._record_activities(server)

        # Session-start cluster snapshot
        with mock.patch("fluxibri.gate_http.fetch_channels", return_value=channels_payload):
            server._emit_cluster_snapshot(object())
        self.assertEqual(activities[0], {
            "kind": "cluster",
            "online": 1,
            "busy": 1,
            "standby": 1,
            "offline": 0,
            "inflight": 1,
            "total_slots": 3,
            "active_channels": ["node-a"],
        })

        # Pi turn wraps prompt with InflightPoller and forwards warm/surplus_w on fluxibri_route
        activities.clear()

        class FakePiSession:
            def prompt(self, _prompt, on_event=None, **_opts):
                deadline = time.monotonic() + 1.0
                while not any(e["kind"] == "cluster" for e in activities) and time.monotonic() < deadline:
                    time.sleep(0.02)
                on_event({
                    "type": "fluxibri_route",
                    "channel": "node-a",
                    "model": "demo-voice-model",
                    "tier": "small",
                    "warm": False,
                    "surplus_w": 640.0,
                    "tokens": 256,
                })
                # Second response event without warm/rejected must omit them rather than clobbering
                on_event({
                    "type": "fluxibri_route",
                    "channel": "node-a",
                    "model": "demo-voice-model",
                    "tier": "small",
                    "tokens": 128,
                })
                return {"text": "Antwort."}

        server.pi_session = FakePiSession()
        with mock.patch("fluxibri.gate_http.fetch_channels", return_value=channels_payload):
            answer, _ = server.think_speak(object(), "Hallo", time.monotonic())
        self.assertEqual(answer, "Antwort.")
        self.assertTrue(any(e["kind"] == "cluster" and e["active_channels"] == ["node-a"] for e in activities))
        routes = [e for e in activities if e["kind"] == "route"]
        explicit_route = next(r for r in routes if r.get("tokens") == 256)
        self.assertIs(explicit_route["warm"], False)
        self.assertEqual(explicit_route["surplus_w"], 640.0)
        self.assertNotIn("rejected", explicit_route)
        missing_warm_route = next(r for r in routes if r.get("tokens") == 128)
        self.assertNotIn("warm", missing_warm_route)
        self.assertNotIn("rejected", missing_warm_route)

        # Unreachable gate fails silently without raising
        activities.clear()
        with mock.patch("fluxibri.gate_http.fetch_channels", side_effect=OSError("refused")):
            server._emit_cluster_snapshot(object())
        self.assertEqual(activities, [])

    def test_chat_stream_round_forwards_warm_and_surplus_headers(self):
        fake_response = _FakeHttpResponse(
            {"choices": [{"message": {"content": "Kurz."}}]},
            status=200,
            headers={
                "Content-Type": "application/json",
                "X-Power-Model": "demo-model",
                "X-Fluxibri-Channel": "edge-node",
                "X-Power-Tier": "small",
                "X-Fluxibri-Warm": "false",
                "X-Power-Surplus-W": "420",
                "X-Power-Tokens": "512",
            },
        )
        server = chain.ChainServer("/unused")
        server.gate_url = ""
        server.chat_url = "http://127.0.0.1:8091/v1/chat/completions"
        server.harness = "chat"
        server.say = lambda conn, text, rounds, counter, t_start, **_kw: rounds.__setitem__("text", text)
        activities = self._record_activities(server)
        rounds = {"buf": "", "text": "", "said": False, "first_audio": None}
        with mock.patch.object(chain.urllib.request, "urlopen", return_value=fake_response):
            server._stream_round(object(), {"model": "agent", "messages": []}, rounds, [0], time.monotonic())
        routes = [e for e in activities if e["kind"] == "route"]
        self.assertEqual(len(routes), 1)
        self.assertEqual(routes[0], {
            "kind": "route",
            "channel": "edge-node",
            "model": "demo-model",
            "tier": "small",
            "warm": False,
            "surplus_w": 420.0,
            "phase": "generating",
            "tokens": 512,
        })
        self.assertNotIn("rejected", routes[0])

        # Missing X-Fluxibri-Warm omits warm & rejected so InflightPoller values stay intact
        activities.clear()
        no_warm_response = _FakeHttpResponse(
            {"choices": [{"message": {"content": "Kurz."}}]},
            status=200,
            headers={
                "Content-Type": "application/json",
                "X-Power-Model": "demo-model",
                "X-Fluxibri-Channel": "edge-node",
                "X-Power-Tier": "small",
            },
        )
        rounds2 = {"buf": "", "text": "", "said": False, "first_audio": None}
        with mock.patch.object(chain.urllib.request, "urlopen", return_value=no_warm_response):
            server._stream_round(object(), {"model": "agent", "messages": []}, rounds2, [0], time.monotonic())
        routes2 = [e for e in activities if e["kind"] == "route"]
        self.assertEqual(len(routes2), 1)
        self.assertNotIn("warm", routes2[0])
        self.assertNotIn("rejected", routes2[0])
        self.assertIsNone(routes2[0]["surplus_w"])


class SystemStatusPresentationTuiAndAskTests(unittest.TestCase):
    def test_system_status_preserves_channels_active_entries(self):
        channels_payload = {
            "channels": [
                {"name": "node-a", "capability": "text", "backend_running": True, "inflight": 1, "max_inflight": 2},
            ],
            "active": [{
                "id": "r_live1",
                "requested": "agent",
                "channel": "node-a",
                "model": "demo-m",
                "pool": "agent",
                "required_tier": "large",
                "warm": False,
                "phase": "waking",
                "elapsed_ms": 340,
                "rejected": ["node-b"],
                "surplus_w": 810.0,
            }],
        }
        snapshot = build_system_status(None, channels_payload)
        self.assertTrue(snapshot["cluster"]["ok"])
        self.assertEqual(len(snapshot["cluster"]["active"]), 1)
        self.assertEqual(snapshot["cluster"]["active"][0]["channel"], "node-a")
        self.assertEqual(snapshot["cluster"]["active"][0]["phase"], "waking")
        self.assertIs(snapshot["cluster"]["active"][0]["warm"], False)
        self.assertEqual(snapshot["cluster"]["active"][0]["surplus_w"], 810.0)

        broken = build_system_status(None, None, inventory_error="unreachable")
        self.assertEqual(broken["cluster"]["active"], [])

    def test_summarize_tool_finding_covers_system_status_and_workspace_tools(self):
        self.assertEqual(summarize_tool_finding("system_status", {}, "Energie: ok"), "System overview checked")
        self.assertIn("3", summarize_tool_finding(
            "workspace_list", {}, "EdgeEver-Notizbuch 'Fluxibri' (3 Treffer):\n- a: Eins\n- b: Zwei\n- c: Drei"))
        self.assertIn("Reiseplan", summarize_tool_finding(
            "workspace_read", {"memo_id": "m-1"}, "Notiz m-1: Reiseplan (Rev 2)\nURL: http://x\n\nInhalt"))
        write_finding = summarize_tool_finding(
            "workspace_write",
            {"title": "Packliste", "content": "Zelt Schlafsack Lampe"},
            "EdgeEver-Notiz erstellt: m-9 (Rev 1) · http://x/m-9",
        )
        self.assertIn("Packliste", write_finding)
        self.assertIn("3", write_finding)

    def test_tui_fetches_system_renders_fleet_banner_and_menu_shortcut(self):
        client = mock.Mock()
        client.workspace_status.return_value = {"power": {"reachable": True}}
        tui._fetch_status(client, profile="household")
        client.workspace_status.assert_called_once_with(
            recent_sessions=tui.RECENT_CONVERSATIONS,
            include_queue=True,
            include_system=True,
            profile="household",
        )

        system = build_system_status(None, {
            "channels": [
                {"name": "node-a", "capability": "text", "backend_running": True, "inflight": 1, "max_inflight": 2},
                {"name": "node-b", "capability": "text", "on_demand": True, "backend_running": False, "inflight": 0},
            ],
        })
        status = {
            "power": {
                "mode": "on",
                "signals": {"pv_w": 1200, "load_w": 300},
                "decision": {"allowed": True, "tier": "large", "surplus_w": 900, "reason": "large surplus"},
                "voice": {"allowed": True, "seconds": 300},
            },
            "system": system,
        }
        banner = tui._render_banner(status)
        self.assertIn("1/2 devices ready", banner)
        self.assertIn("1 running", banner)

        menu = tui._render_menu(status, {"pending": 0, "finished": 0}, [], "Fluxibri Voice", "", False)
        self.assertIn("[f]", menu)
        self.assertIn("Devices", menu)

    def test_ask_post_chat_and_finding_events_include_warm_surplus_and_text(self):
        fake_response = _FakeHttpResponse(
            {"choices": [{"message": {"content": "Fertig"}}]},
            status=200,
            headers={
                "Content-Type": "application/json",
                "X-Power-Model": "demo-m",
                "X-Fluxibri-Channel": "edge",
                "X-Power-Tier": "small",
                "X-Fluxibri-Warm": "false",
                "X-Power-Surplus-W": "777",
            },
        )
        seen_headers = {}
        with mock.patch.object(ask.urllib.request, "urlopen", return_value=fake_response):
            status, _payload, headers = ask.post_chat(
                "http://127.0.0.1:8091", "Hallo", on_headers=seen_headers.update
            )
        self.assertEqual(status, 200)
        self.assertEqual(headers["X-Fluxibri-Warm"], "false")
        self.assertEqual(headers["X-Power-Surplus-W"], "777")
        self.assertEqual(seen_headers["X-Fluxibri-Warm"], "false")
        self.assertEqual(seen_headers["X-Power-Surplus-W"], "777")

        # Finding event emitted in Ask Pi mode carries "text", "finding", and "summary"
        captured_err = io.StringIO()
        captured_bridge = {}

        class FakeToolBridge:
            def __init__(self, path, call):
                self.path = path
                captured_bridge["call"] = call

            def start(self):
                pass

            def close(self):
                pass

        class FakePiSession:
            def __init__(self, **_kwargs):
                pass

            def __enter__(self):
                return self

            def __exit__(self, *_exc):
                return False

            def prompt(self, _prompt, on_event=None, **_opts):
                captured_bridge["call"]("current_time", {}, "Wie spät?", False)
                return {"text": "Es ist Mittag."}

        with mock.patch.dict(os.environ, {"FLUXIBRI_ASK_LIVE_EVENTS": "1", "FLUXIBRI_EDGEEVER": "0"}), \
                mock.patch("pi_tool_bridge.PiToolBridge", FakeToolBridge), \
                mock.patch("pi_adapter.PiRpcSession", FakePiSession), \
                mock.patch.object(ask, "_InflightPoller", return_value=contextlib.nullcontext()), \
                contextlib.redirect_stdout(io.StringIO()), \
                contextlib.redirect_stderr(captured_err):
            rc = ask.main(["--runner", "pi", "--no-memory", "--progress", "Wie spät ist es?"])
        self.assertEqual(rc, 0)
        live = [
            json.loads(line[len(LIVE_EVENT_PREFIX):])
            for line in captured_err.getvalue().splitlines()
            if line.startswith(LIVE_EVENT_PREFIX)
        ]
        findings = [ev for ev in live if ev.get("kind") == "finding"]
        self.assertEqual(len(findings), 1)
        self.assertEqual(findings[0]["tool"], "current_time")
        self.assertTrue(findings[0]["text"])
        self.assertEqual(findings[0]["text"], findings[0]["finding"])
        self.assertEqual(findings[0]["text"], findings[0]["summary"])


if __name__ == "__main__":
    unittest.main()
