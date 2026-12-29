"""Tests for shared gate HTTP, thinking control, Pi retry, and host loaders."""

from __future__ import annotations

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import sys
import tempfile
import threading
import unittest
from unittest import mock
import urllib.error

from fluxibri.gate_http import (
    LOCAL_DISPLAY_HOST,
    InflightPoller,
    NoRedirect,
    channel_display_host,
    channel_is_tunneled,
    classify_channel_state,
    extract_choice_text,
    fetch_channels,
    fetch_cluster_summary,
    fetch_gate_json,
    local_opener,
    normalize_gate_url,
    parse_surplus_header,
    parse_warm_header,
    strip_think_tags,
    summarize_channels_cluster,
    suppress_thinking,
)
from harness.pi_adapter import PiError, PiTimeout, retry_pi_prompt

REPO = Path(__file__).resolve().parents[2]
if str(REPO / "scripts") not in sys.path:
    sys.path.insert(0, str(REPO / "scripts"))


class _StubGate:
    def __init__(self, routes):
        self.routes = routes

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_args):
                pass

            def do_GET(self):
                entry = routes.get(self.path)
                if entry is None:
                    self.send_response(404)
                    self.end_headers()
                    return
                status, body, headers = entry
                raw = body if isinstance(body, bytes) else json.dumps(body).encode("utf-8")
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(raw)))
                for key, value in (headers or {}).items():
                    self.send_header(key, value)
                self.end_headers()
                self.wfile.write(raw)

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def url(self) -> str:
        return f"http://127.0.0.1:{self.server.server_port}"

    def close(self) -> None:
        self.server.shutdown()
        self.server.server_close()


class GateHttpTest(unittest.TestCase):
    def test_normalize_gate_url_strips_v1_and_enforces_loopback(self):
        self.assertEqual(normalize_gate_url("http://127.0.0.1:8091/v1/"), "http://127.0.0.1:8091")
        self.assertEqual(normalize_gate_url("http://localhost:8091/v1", require_local=True), "http://localhost:8091")
        self.assertEqual(normalize_gate_url("http://[::1]:8091/v1", require_local=True), "http://[::1]:8091")
        with self.assertRaises(ValueError):
            normalize_gate_url("file:///tmp/gate")
        for bad in (
            "https://example.test:8091",
            "http://user@127.0.0.1:8091",
            "http://127.0.0.1:8091?x=1",
            "http://127.0.0.1:8091/other",
        ):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                normalize_gate_url(bad, require_local=True)

    def test_fetch_gate_json_and_channels_block_redirects_and_bad_shapes(self):
        stub = _StubGate({
            "/channels": (200, {"channels": [{"name": "text", "models": ["m1"]}], "aliases": ["fleet"]}, None),
            "/redirect": (302, {}, {"Location": "http://127.0.0.1:1/evil"}),
            "/list": (200, [1, 2, 3], None),
            "/huge": (200, b'{"x":"' + b"a" * 2048 + b'"}', None),
        })
        self.addCleanup(stub.close)
        inv = fetch_channels(stub.url + "/v1", timeout=2.0)
        self.assertEqual(inv["channels"][0]["name"], "text")
        self.assertEqual(inv["aliases"], ["fleet"])
        with self.assertRaises(urllib.error.HTTPError) as err:
            fetch_gate_json(stub.url, "/redirect", timeout=2.0)
        self.assertEqual(err.exception.code, 302)
        with self.assertRaises(ValueError):
            fetch_gate_json(stub.url, "/list", timeout=2.0)
        with self.assertRaises(ValueError):
            fetch_gate_json(stub.url, "/huge", timeout=2.0, max_bytes=128)
        self.assertTrue(any(isinstance(h, NoRedirect) for h in local_opener().handlers))

    def test_suppress_thinking_preserves_other_kwargs_and_toggles_cleanly(self):
        payload = {"model": "agent", "chat_template_kwargs": {"add_generation_prompt": True}}
        out = suppress_thinking(payload, enabled=False)
        self.assertIs(out, payload)
        self.assertEqual(payload["reasoning_budget_tokens"], 0)
        self.assertEqual(payload["chat_template_kwargs"], {
            "add_generation_prompt": True,
            "enable_thinking": False,
        })

        suppress_thinking(payload, enabled=True)
        self.assertNotIn("reasoning_budget_tokens", payload)
        self.assertEqual(payload["chat_template_kwargs"], {
            "add_generation_prompt": True,
            "enable_thinking": True,
        })

        # Non-zero caller reasoning_budget_tokens is preserved when enabling thinking.
        payload["reasoning_budget_tokens"] = 256
        suppress_thinking(payload, enabled=True)
        self.assertEqual(payload["reasoning_budget_tokens"], 256)

    def test_strip_think_tags_and_extract_choice_text(self):
        self.assertEqual(strip_think_tags("<think>secret</think>\nFinal answer."), "Final answer.")
        self.assertEqual(strip_think_tags("Start <THINK>inner</THINK> end"), "Start end")
        self.assertEqual(strip_think_tags("Visible <think>unclosed reasoning"), "Visible")
        self.assertEqual(strip_think_tags("<think>only reasoning"), "")
        reply = {"choices": [{"message": {"content": "<think>plan</think>  42  "}}]}
        self.assertEqual(extract_choice_text(reply), "42")
        self.assertEqual(extract_choice_text(reply, strip_think=False), "<think>plan</think>  42")
        parts_reply = {"choices": [{"message": {"content": [
            {"type": "text", "text": "<think>x</think>Hello "},
            {"type": "text", "text": "world"},
        ]}}]}
        self.assertEqual(extract_choice_text(parts_reply), "Hello world")
        self.assertEqual(extract_choice_text({}), "")

    def test_cluster_summary_and_passive_inflight_poller(self):
        payload = {
            "channels": [
                {"name": "edge", "backend_running": True, "inflight": 1, "max_inflight": 2},
                {"name": "burst", "on_demand": True, "backend_running": False, "inflight": 0, "max_inflight": 1},
            ],
            "active": [{
                "id": "r_1",
                "channel": "edge",
                "model": "demo-m",
                "pool": "agent",
                "required_tier": "small",
                "warm": True,
                "phase": "generating",
                "elapsed_ms": 40,
                "surplus_w": 500.0,
                "rejected": [],
            }],
        }
        stub = _StubGate({"/channels": (200, payload, None)})
        self.addCleanup(stub.close)
        summary = fetch_cluster_summary(stub.url + "/v1/chat/completions", timeout=2.0)
        self.assertEqual(summary, {
            "kind": "cluster",
            "online": 1,
            "busy": 1,
            "standby": 1,
            "offline": 0,
            "inflight": 1,
            "total_slots": 3,
            "active_channels": ["edge"],
        })
        self.assertEqual(classify_channel_state(payload["channels"][1]), "standby")
        self.assertIs(parse_warm_header("true"), True)
        self.assertEqual(parse_surplus_header("500"), 500.0)
        self.assertIsNone(summarize_channels_cluster({"channels": []}))

        events = []
        poller = InflightPoller(stub.url, emit=events.append, timeout_s=2.0)
        poller.poll_once()
        self.assertTrue(any(e["kind"] == "cluster" and e["online"] == 1 for e in events))
        self.assertTrue(any(e["kind"] == "route" and e["channel"] == "edge" and e["phase"] == "generating" for e in events))

    def test_channel_display_host_and_tunnel_detection(self):
        cases = [
            # Local Mac worker
            ({"name": "mac-text", "capability": "text", "base": "http://127.0.0.1:8090/v1",
              "host_group": "local", "io_host_group": ""}, LOCAL_DISPLAY_HOST, False),
            # Tunneled remote workers over loopback must NOT group under 127.0.0.1
            ({"name": "gpu-text", "capability": "text", "base": "http://127.0.0.1:8188/v1",
              "host_group": "fluxibri-server", "io_host_group": "fluxibri-server"}, "fluxibri-server", True),
            ({"name": "t14s-3d", "capability": "model3d", "base": "http://127.0.0.1:8097/v1",
              "host_group": "t14s", "io_host_group": "t14s"}, "t14s", True),
            ({"name": "pi-worker-cpu", "capability": "text", "base": "http://127.0.0.1:8198/v1",
              "host_group": "pi-worker", "io_host_group": "pi-worker"}, "pi-worker", True),
            # Direct remote worker with logical host_group hides raw IP
            ({"name": "jetson-text", "capability": "text", "base": "http://192.0.2.10:8080/v1",
              "host_group": "jetson", "io_host_group": "jetson"}, "jetson", False),
            # Voice keeps host_group=="local" for Mac exclusion, displays under io_host_group
            ({"name": "pi-voice", "capability": "voice", "base": "http://192.0.2.14:8085",
              "host_group": "local", "io_host_group": "pi"}, "pi", False),
            ({"name": "pi-voice-tun", "capability": "voice", "base": "http://127.0.0.1:18085",
              "host_group": "local", "io_host_group": "pi"}, "pi", True),
            # Legacy voice without explicit io_host_group falls back to URL hostname
            ({"name": "voice", "capability": "voice", "base": "http://pi.local:8085",
              "host_group": "local", "io_host_group": ""}, "pi.local", False),
            # Legacy fallback without host_group or io_host_group
            ({"name": "legacy-remote", "capability": "text", "base": "http://192.0.2.19:8080/v1"},
             "192.0.2.19", False),
            ({"name": "legacy-local", "capability": "text", "host": "127.0.0.1"},
             LOCAL_DISPLAY_HOST, False),
            ({}, "?", False),
        ]
        for ch, expected_host, expected_tunneled in cases:
            with self.subTest(ch=ch):
                self.assertEqual(channel_display_host(ch), expected_host)
                self.assertEqual(channel_is_tunneled(ch), expected_tunneled)


class RetryPiPromptTest(unittest.TestCase):
    def test_retries_transient_error_then_succeeds(self):
        clock = [100.0]
        sleeps = []
        retries = []
        attempts = [0]

        def attempt(remaining):
            attempts[0] += 1
            self.assertGreater(remaining, 0)
            if attempts[0] == 1:
                raise PiError("busy", status=503, retry_after="3",
                              response={"error_type": "capacity"})
            return {"text": "ok"}

        result = retry_pi_prompt(
            attempt,
            deadline=200.0,
            on_retry=lambda action, err, delay: retries.append((action["loading"], err.status, delay)),
            now=lambda: clock[0],
            sleep=lambda s: (sleeps.append(s), clock.__setitem__(0, clock[0] + s)),
        )
        self.assertEqual(result, {"text": "ok"})
        self.assertEqual(attempts[0], 2)
        self.assertEqual(sleeps, [3.0])
        self.assertEqual(retries, [(False, 503, 3.0)])

    def test_stops_when_deadline_expired_or_non_retryable(self):
        with self.assertRaises(PiTimeout):
            retry_pi_prompt(lambda _r: {"text": "never"}, deadline=10.0, now=lambda: 10.0)
        with self.assertRaises(PiError):
            retry_pi_prompt(
                lambda _r: (_ for _ in ()).throw(PiError("bad", status=400)),
                deadline=100.0,
                now=lambda: 10.0,
            )


class SkillEvalChannelDrawsTest(unittest.TestCase):
    def test_fetch_channel_draws_reads_plural_models_array(self):
        from harness.skill_eval import _fetch_channel_draws

        stub = _StubGate({
            "/channels": (200, {"channels": [
                {"name": "rocm", "draw_w": 250.0, "models": ["m-fast", "m-alt"]},
                {"name": "legacy", "draw_w": 15.0, "model": "m-single"},
            ]}, None),
        })
        self.addCleanup(stub.close)
        by_channel, by_model = _fetch_channel_draws(stub.url)
        self.assertEqual(by_channel, {"rocm": 250.0, "legacy": 15.0})
        self.assertEqual(by_model, {"m-fast": 250.0, "m-alt": 250.0, "m-single": 15.0})


class SharedHostsHelperTest(unittest.TestCase):
    def test_load_hosts_and_profiles(self):
        import _hosts

        with tempfile.TemporaryDirectory() as tmp:
            hosts_file = Path(tmp) / "hosts.json"
            hosts_file.write_text(json.dumps({"pi": "op@pi.local", "empty": "  "}), encoding="utf-8")
            with mock.patch.dict(os.environ, {"FLUXIBRI_HOSTS_FILE": str(hosts_file)}, clear=False):
                self.assertEqual(_hosts.load_hosts(), {"pi": "op@pi.local"})
            self.assertEqual(_hosts.validate_ssh_target("op@node.local"), "op@node.local")
            with self.assertRaises(ValueError):
                _hosts.validate_ssh_target("op@node; rm -rf /")
        profiles = _hosts.load_profiles(REPO)
        self.assertIn("jetson", profiles)
        self.assertIn("t14s", profiles)


class SelectModelsAndProbeTest(unittest.TestCase):
    def test_select_models_derives_pool_exclusions_from_channels(self):
        import select_models

        stub = _StubGate({
            "/channels": (200, {
                "channels": [{"name": "node-a", "capability": "text", "draw_w": 20.0, "models": ["m1"]}],
                "aliases": ["fleet", "custom-pool"],
            }, None),
        })
        self.addCleanup(stub.close)
        channels, aliases = select_models._fetch_channels(stub.url + "/channels")
        self.assertIn("node-a", channels)
        self.assertIn("custom-pool", aliases)
        with tempfile.TemporaryDirectory() as tmp:
            p1 = Path(tmp) / "r1.json"
            p2 = Path(tmp) / "r2.json"
            p1.write_text(json.dumps({"model": "custom-pool", "suite_scores": {"BFCL": "1/1"}}), encoding="utf-8")
            p2.write_text(json.dumps({"model": "node-a:m1", "suite_scores": {"BFCL": "1/1"}}), encoding="utf-8")
            candidates = select_models._load_candidates([p1, p2], channels, include_pools=False, pool_routes=aliases)
            self.assertEqual([c.route for c in candidates], ["node-a:m1"])

    def test_probe_channel_discovers_default_model_from_channels(self):
        import probe_channel

        stub = _StubGate({
            "/channels": (200, {"channels": [
                {"name": "eye", "capability": "vision", "models": ["v1"]},
                {"name": "edge", "capability": "text", "models": ["m-edge"]},
            ]}, None),
        })
        self.addCleanup(stub.close)
        self.assertEqual(probe_channel.discover_default_model(stub.url + "/v1/chat/completions"), "edge:m-edge")


if __name__ == "__main__":
    unittest.main()
