"""Unit and integration tests for Lean-verified dynamic fleet dispatch."""

import json
import sys
import threading
import unittest
from pathlib import Path
from unittest import mock

POWERGATE_DIR = Path(__file__).resolve().parent
if str(POWERGATE_DIR) not in sys.path:
    sys.path.insert(0, str(POWERGATE_DIR))

import config  # noqa: E402
from fleet_scheduler import (  # noqa: E402
    DispatchRequest,
    LatencyTracker,
    Worker,
    auto_concurrency,
    eligible,
    select_worker,
)
from reservations import Reservations  # noqa: E402
from routing import Route, SWARM_ROUTE, pool_routes, select_route  # noqa: E402
import server  # noqa: E402


class DynamicFleetSchedulerTests(unittest.TestCase):
    def test_swarm_route_synthesizes_all_text_channels_dynamically(self):
        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 24, "max_inflight": 1, "models": ["gemma4-12b"]},
            "jetson": {"base": "http://10.0.0.10:8080/v1", "capability": "text",
                       "draw_w": 15, "max_inflight": 2, "models": ["gemma4-e2b"]},
            "pi-worker": {"base": "http://127.0.0.1:8198/v1", "capability": "text",
                          "draw_w": 10, "max_inflight": 1, "models": ["qwen4-35b"],
                          "host_group": "pi-2", "on_demand": True, "text_only": True},
            "image": {"base": "http://127.0.0.1:8094/v1", "capability": "image",
                      "draw_w": 30, "max_inflight": 1, "models": ["z-image"]},
        }
        settings = config.load({
            "POWERGATE_MODE": "off",
            "MODEL_SMALL": "jetson:gemma4-e2b",
            "MODEL_LARGE": "text:gemma4-12b",
            "CHANNELS_JSON": json.dumps(channels),
        })
        swarm_models = [m.model for m in settings.swarm_members()]
        self.assertEqual(set(swarm_models),
                         {"text:gemma4-12b", "jetson:gemma4-e2b", "pi-worker:qwen4-35b"})
        # Resident channels precede on-demand channels in default synthesis.
        self.assertEqual(swarm_models[-1], "pi-worker:qwen4-35b")

        plain = {"model": SWARM_ROUTE, "messages": [{"role": "user", "content": "hi"}]}
        route = select_route(payload=plain, job_class="interactive", metered=False, settings=settings)
        self.assertEqual(route.status, 200)
        self.assertEqual(route.pool, SWARM_ROUTE)
        candidates = pool_routes(route, plain, settings)
        self.assertEqual({c.channel.name for c in candidates}, {"text", "jetson", "pi-worker"})

        # Tool requests automatically exclude text_only channels while keeping capable nodes.
        with_tools = {
            "model": SWARM_ROUTE,
            "messages": [{"role": "user", "content": "check"}],
            "tools": [{"type": "function", "function": {"name": "ping", "parameters": {}}}],
        }
        tool_route = select_route(payload=with_tools, job_class="interactive", metered=False, settings=settings)
        tool_candidates = pool_routes(tool_route, with_tools, settings)
        self.assertEqual({c.channel.name for c in tool_candidates}, {"text", "jetson"})

    def test_voice_io_yield_protects_remote_board_without_blocking_master(self):
        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 24, "max_inflight": 1, "models": ["brain"]},
            "pi-cp": {"base": "http://127.0.0.1:8199/v1", "capability": "text",
                      "draw_w": 10, "max_inflight": 1, "models": ["qwen-pi"],
                      "host_group": "10.0.0.14"},
            "voice": {"base": "http://10.0.0.14:8085", "capability": "voice",
                      "draw_w": 8, "session_base": "http://10.0.0.14:8085"},
        }
        settings = config.load({
            "POWERGATE_MODE": "off",
            "MODEL_SMALL": "pi-cp:qwen-pi",
            "MODEL_LARGE": "text:brain",
            "VOICE_ALIAS": "voice:live",
            "CHANNELS_JSON": json.dumps(channels),
        })
        self.assertEqual(settings.channels["voice"].physical_group, "local")
        self.assertEqual(settings.channels["voice"].io_host_group, "10.0.0.14")

        res = Reservations()
        circuits = server.Circuits()
        pi_route = Route(capability="text", requested="swarm", channel=settings.channels["pi-cp"])
        mac_route = Route(capability="text", requested="swarm", channel=settings.channels["text"])

        # Idle: pi-cp is cheaper/eligible and wins dynamic dispatch.
        chosen, err = res.acquire([mac_route, pi_route], settings, circuits)
        self.assertIsNone(err)
        self.assertEqual(chosen.channel.name, "pi-cp")
        res.release(chosen.channel)

        # Start voice session hosted on 10.0.0.14: pi-cp yields automatically,
        # while the local Mac master stays available for the voice brain!
        voice_ch = settings.channels["voice"]
        grant, blocked = res.start_voice(
            "live", 60, settings.policy, None, voice_ch.physical_group,
            io_host_group=voice_ch.io_host_group,
        )
        self.assertIsNone(blocked)
        self.assertEqual(res.active_voice_io_group(), "10.0.0.14")

        chosen_pi, err_pi = res.acquire([pi_route], settings, circuits)
        self.assertIsNone(chosen_pi)
        self.assertEqual(err_pi, ("busy", 5))

        chosen_swarm, err_swarm = res.acquire([pi_route, mac_route], settings, circuits)
        self.assertIsNone(err_swarm)
        self.assertEqual(chosen_swarm.channel.name, "text")
        res.release(chosen_swarm.channel)

        # End voice session: pi-cp rejoins immediately.
        self.assertTrue(res.end_voice(grant.id))
        chosen_after, err_after = res.acquire([pi_route], settings, circuits)
        self.assertIsNone(err_after)
        self.assertEqual(chosen_after.channel.name, "pi-cp")
        res.release(chosen_after.channel)

    def test_latency_heuristic_steers_around_slow_node_and_decays(self):
        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 2, "models": ["m1"]},
            "node2": {"base": "http://10.0.0.2:8080/v1", "capability": "text",
                      "draw_w": 20, "max_inflight": 2, "models": ["m2"]},
        }
        settings = config.load({
            "POWERGATE_MODE": "off",
            "MODEL_SMALL": "node2:m2",
            "MODEL_LARGE": "text:m1",
            "CHANNELS_JSON": json.dumps(channels),
        })
        res = Reservations()
        circuits = server.Circuits()
        latencies = LatencyTracker(decay_after_s=10.0)
        r1 = Route(capability="text", requested="swarm", channel=settings.channels["text"])
        r2 = Route(capability="text", requested="swarm", channel=settings.channels["node2"])

        # Record slow latency on 'text' and fast latency on 'node2'.
        now = 1000.0
        latencies.record("text", 6.5, now=now)
        latencies.record("node2", 0.3, now=now)
        with mock.patch("fleet_scheduler.time.monotonic", return_value=now + 1.0):
            chosen, err = res.acquire([r1, r2], settings, circuits, latencies=latencies)
            self.assertIsNone(err)
            self.assertEqual(chosen.channel.name, "node2")
            res.release(chosen.channel)

        # After decay window passes, old latency expires and node recovers cleanly.
        with mock.patch("fleet_scheduler.time.monotonic", return_value=now + 20.0):
            self.assertIsNone(latencies.latency_ms("text"))
            chosen, err = res.acquire([r1, r2], settings, circuits, latencies=latencies)
            self.assertIsNone(err)
            self.assertEqual(chosen.channel.name, "text")
            res.release(chosen.channel)

    def test_on_demand_node_stays_cold_for_single_request_and_absorbs_burst(self):
        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 24, "max_inflight": 1, "models": ["main"]},
            "pi-cold": {"base": "http://127.0.0.1:8198/v1", "capability": "text",
                        "draw_w": 10, "max_inflight": 1, "models": ["pi"],
                        "host_group": "pi-2", "on_demand": True},
        }
        settings = config.load({
            "POWERGATE_MODE": "off",
            "MODEL_SMALL": "pi-cold:pi",
            "MODEL_LARGE": "text:main",
            "CHANNELS_JSON": json.dumps(channels),
        })
        res = Reservations()
        circuits = server.Circuits()
        r_main = Route(capability="text", requested="swarm", channel=settings.channels["text"])
        r_pi = Route(capability="text", requested="swarm", channel=settings.channels["pi-cold"])

        # First request prefers resident node despite higher watts (avoids cold start).
        first, err = res.acquire([r_pi, r_main], settings, circuits)
        self.assertIsNone(err)
        self.assertEqual(first.channel.name, "text")

        # Concurrent second request spills seamlessly onto the on-demand node.
        second, err2 = res.acquire([r_pi, r_main], settings, circuits)
        self.assertIsNone(err2)
        self.assertEqual(second.channel.name, "pi-cold")

        res.release(second.channel)
        res.release(first.channel)

    def test_dynamic_node_join_and_drop_auto_concurrency(self):
        base = [
            Worker(id=0, host_group=0, max_slots=2, active_slots=0),
            Worker(id=1, host_group=1, max_slots=1, active_slots=0),
        ]
        self.assertEqual(auto_concurrency(base, 16), 3)
        # New 2-slot node joins -> scales up monotonically.
        grown = base + [Worker(id=2, host_group=2, max_slots=2, active_slots=0)]
        self.assertEqual(auto_concurrency(grown, 16), 5)
        # One node drops offline, another yields to voice -> scales down gracefully, >= 1.
        degraded = [
            Worker(id=0, host_group=0, max_slots=2, active_slots=0, online=False),
            Worker(id=1, host_group=1, max_slots=1, active_slots=0, host_voice_yield=True),
            Worker(id=2, host_group=2, max_slots=2, active_slots=0),
        ]
        self.assertEqual(auto_concurrency(degraded, 16), 2)
        req = DispatchRequest()
        picked = select_worker(req, degraded)
        self.assertIsNotNone(picked)
        self.assertEqual(picked.id, 2)
        self.assertTrue(eligible(req, picked))



    def test_warm_on_demand_node_is_preferred_when_probe_reports_running(self):
        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 24, "max_inflight": 1, "models": ["main"]},
            "npu": {"base": "http://127.0.0.1:8198/v1", "capability": "text",
                    "draw_w": 15, "max_inflight": 1, "models": ["qwen3-8b"],
                    "host_group": "t14s", "on_demand": True},
        }
        settings = config.load({
            "POWERGATE_MODE": "off",
            "MODEL_SMALL": "npu:qwen3-8b",
            "MODEL_LARGE": "text:main",
            "CHANNELS_JSON": json.dumps(channels),
        })
        res = Reservations()
        circuits = server.Circuits()
        r_npu = Route(capability="text", requested="swarm", channel=settings.channels["npu"])
        r_main = Route(capability="text", requested="swarm", channel=settings.channels["text"])

        # Cold on-demand stays sleeping: resident node answers.
        chosen_cold, err = res.acquire(
            [r_npu, r_main], settings, circuits,
            warm={"http://127.0.0.1:8198/v1": False},
        )
        self.assertIsNone(err)
        self.assertEqual(chosen_cold.channel.name, "text")
        self.assertIsNotNone(res.last_score(chosen_cold.channel))
        res.release(chosen_cold.channel)

        # Warm on-demand is no longer penalized by cold_flag and wins on lower draw_w.
        chosen_warm, err = res.acquire(
            [r_npu, r_main], settings, circuits,
            warm={"http://127.0.0.1:8198/v1": True},
        )
        self.assertIsNone(err)
        self.assertEqual(chosen_warm.channel.name, "npu")
        res.release(chosen_warm.channel)

    def test_warm_probe_caches_and_fails_closed_on_error(self):
        from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

        state = {"hits": 0, "status": 200, "body": b'{"backend_running": true}'}

        class HealthStub(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                state["hits"] += 1
                self.send_response(state["status"])
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(state["body"])))
                self.end_headers()
                self.wfile.write(state["body"])

        httpd = ThreadingHTTPServer(("127.0.0.1", 0), HealthStub)
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(lambda: (httpd.shutdown(), httpd.server_close(), thread.join()))
        port = httpd.server_address[1]

        channels = {
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 20, "max_inflight": 1, "models": ["main"]},
            "od": {"base": f"http://127.0.0.1:{port}/v1", "capability": "text",
                   "draw_w": 15, "max_inflight": 1, "models": ["od-m"], "on_demand": True},
        }
        settings = config.load({
            "POWERGATE_MODE": "off",
            "MODEL_SMALL": "text:main",
            "MODEL_LARGE": "text:main",
            "CHANNELS_JSON": json.dumps(channels),
        })
        probe = server.WarmProbe(timeout=0.25, cache_s=0.08)
        self.assertTrue(probe.running(settings.channels["text"]))
        self.assertEqual(state["hits"], 0)

        self.assertTrue(probe.running(settings.channels["od"]))
        self.assertTrue(probe.running(settings.channels["od"]))
        self.assertEqual(state["hits"], 1)

        state["status"] = 503
        probe.cache.clear()
        self.assertFalse(probe.running(settings.channels["od"]))

    def test_wider_peer_draw_quality_rank_and_floor_filtering(self):
        from policy import Signals

        channels = {
            "jetson": {"base": "http://10.0.0.10:8080/v1", "capability": "text",
                       "draw_w": 20, "max_inflight": 1, "models": ["e2b"]},
            "npu8b": {"base": "http://10.0.0.20:8098/v1", "capability": "text",
                      "draw_w": 35, "max_inflight": 1, "models": ["qwen3-8b"]},
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text",
                     "draw_w": 35, "max_inflight": 1, "models": ["gemma-12b"]},
        }
        pools = {
            "small": [{"model": "npu8b:qwen3-8b", "quality_rank": 0}],
            "aliases": {
                "fleet": [
                    {"model": "jetson:e2b", "floor": "small", "quality_rank": 2},
                    {"model": "npu8b:qwen3-8b", "floor": "large", "quality_rank": 0},
                    {"model": "text:gemma-12b", "floor": "large", "quality_rank": 1},
                ]
            },
        }
        settings = config.load({
            "ENERGY_ENDPOINT": "http://127.0.0.1:9100/energy",
            "MODEL_SMALL": "jetson:e2b",
            "MODEL_LARGE": "text:gemma-12b",
            "CHANNELS_JSON": json.dumps(channels),
            "MODEL_POOLS_JSON": json.dumps(pools),
        })
        payload = {"model": "fleet", "messages": [{"role": "user", "content": "hi"}]}
        sunny = Signals(pv_w=1200, load_w=100, battery_soc=80)

        # X-Required-Tier: large skips floor="small" alias member and honors quality_rank.
        route = select_route(
            payload=payload, job_class="interactive", metered=True,
            settings=settings, signals=sunny, required_tier="large",
        )
        self.assertEqual(route.channel.name, "npu8b")
        self.assertEqual(route.named_note, "alias fleet: npu8b:qwen3-8b")
        candidates = pool_routes(route, payload, settings)
        self.assertEqual([c.channel.name for c in candidates], ["npu8b", "text"])

        # Wider draw_w peer in small pool is admitted when live surplus pays for 35W,
        # and refused with power failure when surplus only covers 22W and primary is busy.
        small_payload = {"model": "fluxibri-small", "messages": [{"role": "user", "content": "hi"}]}
        small_route = select_route(
            payload=small_payload, job_class="interactive", metered=True,
            settings=settings, signals=Signals(pv_w=330, load_w=100, battery_soc=50),
        )
        small_candidates = pool_routes(small_route, small_payload, settings)
        self.assertEqual([c.channel.name for c in small_candidates], ["jetson", "npu8b"])
        res = Reservations()
        circuits = server.Circuits()
        first, err = res.acquire(small_candidates, settings, circuits, available_w=45.0)
        self.assertIsNone(err)
        self.assertEqual(first.channel.name, "jetson")
        # Remaining surplus is 45 - 20 = 25W < 35W needed for npu8b -> power refusal!
        second, blocked = res.acquire(small_candidates, settings, circuits, available_w=45.0)
        self.assertIsNone(second)
        self.assertEqual(blocked, ("power", 5))
        # With 60W live surplus (60 - 20 = 40W >= 35W), wider peer is admitted!
        third, err3 = res.acquire(small_candidates, settings, circuits, available_w=60.0)
        self.assertIsNone(err3)
        self.assertEqual(third.channel.name, "npu8b")
        fields = Route(
            capability="text", requested="fluxibri-small",
            decision=third.decision, channel=third.channel, served_model=third.served_model,
            candidate_count=2, rejected=("jetson",), warm=True,
            score=res.last_score(third.channel),
        ).log_fields()
        self.assertEqual(fields["candidate_count"], 2)
        self.assertEqual(fields["rejected"], "jetson")
        self.assertTrue(fields["warm"])
        self.assertTrue(fields["score"])
        res.release(third.channel)
        res.release(first.channel)


if __name__ == "__main__":
    unittest.main()
