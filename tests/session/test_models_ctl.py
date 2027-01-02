"""Unit and failure-path tests for fluxibri.models_ctl and model_selector ingestion."""

from __future__ import annotations

import contextlib
import io
import json
from pathlib import Path
import plistlib
import subprocess
import tempfile
import unittest
from unittest.mock import patch
import urllib.error

from fluxibri import config as user_config
from fluxibri import model_selector
from fluxibri import models_ctl


def _fake_http_response(payload, *, status=200, headers=None, content_type="application/json"):
    if isinstance(payload, (dict, list)):
        raw = json.dumps(payload).encode("utf-8")
    elif isinstance(payload, str):
        raw = payload.encode("utf-8")
    else:
        raw = bytes(payload)
    hdrs = {"Content-Type": content_type, **(headers or {})}

    class _Resp(io.BytesIO):
        def __init__(self):
            super().__init__(raw)
            self.status = status
            self.headers = hdrs

        def __enter__(self):
            return self

        def __exit__(self, *args):
            self.close()

    return _Resp()


def _http_error(url: str, code: int, payload: dict, headers=None):
    raw = json.dumps(payload).encode("utf-8")
    hdrs = {"Content-Type": "application/json", **(headers or {})}
    return urllib.error.HTTPError(url, code, f"HTTP {code}", hdrs, io.BytesIO(raw))


class FakeOpener:
    def __init__(self, handler):
        self.handler = handler
        self.requests = []

    def open(self, req, timeout=5.0):
        url = req.full_url if hasattr(req, "full_url") else str(req)
        method = req.get_method() if hasattr(req, "get_method") else "GET"
        data = req.data if hasattr(req, "data") else None
        self.requests.append((method, url, data))
        return self.handler(method, url, data, timeout)


def _sample_powergate_env() -> str:
    channels = {
        "text": {
            "base": "http://127.0.0.1:8090/v1",
            "capability": "text",
            "models": ["mlx-community/demo-12b"],
            "draw_w": 35.0,
            "max_inflight": 1,
            "context_window": 8192,
            "context_counter": "responses",
            "on_demand": True,
            "headers": {"Authorization": "Bearer super-secret-token-value"},
            "params": {"logit_bias": {"258882": -100}},
        },
        "vision": {
            "base": "http://127.0.0.1:8090/v1",
            "capability": "vision",
            "draw_w": 35.0,
            "max_inflight": 1,
            "on_demand": True,
        },
        "smolswarm": {
            "base": "http://127.0.0.1:8095/v1",
            "capability": "text",
            "models": ["smolswarm-9b"],
            "draw_w": 30.0,
            "max_inflight": 2,
            "context_window": 32768,
            "context_counter": "chat",
            "on_demand": True,
        },
        "edge": {
            "base": "http://192.0.2.10:8080/v1",
            "capability": "text",
            "models": ["qwen-edge"],
            "draw_w": 20.0,
            "max_inflight": 2,
            "context_window": 16384,
            "context_counter": "chat",
            "on_demand": True,
            "params": {"chat_template_kwargs": {"enable_thinking": False}},
        },
    }
    pools = {
        "aliases": {
            "fleet": [
                {"model": "text:mlx-community/demo-12b", "quality_rank": 0, "floor": "large"},
                {"model": "edge:qwen-edge", "quality_rank": 1, "floor": "small"},
            ]
        }
    }
    return (
        "# Household gate configuration comment\n"
        "POWERGATE_BIND=127.0.0.1\n"
        "POWERGATE_PORT=8091\n"
        "POWERGATE_MODE=on\n"
        "ENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n"
        "BYPASS_TOKEN=abcdefghijklmnop\n"
        f"CHANNELS_JSON={json.dumps(channels, separators=(',', ':'))}\n"
        "MODEL_SMALL=edge:qwen-edge\n"
        "MODEL_LARGE=mlx-community/demo-12b\n"
        "MODEL_VISION=vision:mlx-community/demo-12b\n"
        f"MODEL_POOLS_JSON={json.dumps(pools, separators=(',', ':'))}\n"
    )


def _sample_channels_payload(*, voice_busy=False, inflight=0, text_running=False, smol_running=False):
    return {
        "voice_busy": voice_busy,
        "aliases": ["swarm", "fleet"],
        "channels": [
            {
                "name": "text",
                "capability": "text",
                "energy_class": "burst",
                "base": "http://127.0.0.1:8090/v1",
                "host_group": "local",
                "draw_w": 35.0,
                "context_window": 8192,
                "max_inflight": 1,
                "inflight": inflight,
                "on_demand": True,
                "text_only": False,
                "backend_running": text_running,
                "models": ["mlx-community/demo-12b"],
                "circuit_open": False,
                "latency_ms": 1200.0,
            },
            {
                "name": "vision",
                "capability": "vision",
                "energy_class": "forward",
                "base": "http://127.0.0.1:8090/v1",
                "host_group": "local",
                "draw_w": 35.0,
                "max_inflight": 1,
                "inflight": 0,
                "on_demand": True,
                "text_only": False,
                "backend_running": text_running,
                "models": ["vision:mlx-community/demo-12b"],
                "circuit_open": False,
                "latency_ms": 2100.0,
            },
            {
                "name": "smolswarm",
                "capability": "text",
                "energy_class": "burst",
                "base": "http://127.0.0.1:8095/v1",
                "host_group": "local",
                "draw_w": 30.0,
                "context_window": 32768,
                "max_inflight": 2,
                "inflight": 0,
                "on_demand": True,
                "text_only": False,
                "backend_running": smol_running,
                "models": ["smolswarm-9b"],
                "circuit_open": False,
                "latency_ms": 950.0,
            },
            {
                "name": "edge",
                "capability": "text",
                "energy_class": "burst",
                "base": "http://192.0.2.10:8080/v1",
                "host_group": "192.0.2.10",
                "draw_w": 20.0,
                "context_window": 16384,
                "max_inflight": 2,
                "inflight": 0,
                "on_demand": True,
                "text_only": False,
                "backend_running": True,
                "models": ["qwen-edge"],
                "circuit_open": False,
                "latency_ms": 420.0,
            },
        ],
    }


def _sample_power_payload(mode="on", source="simulated"):
    return {
        "mode": mode,
        "source": source,
        "signals": {"pv_w": 900.0, "load_w": 200.0, "battery_soc": 80.0, "battery_charge_w": 0.0},
        "decision": {"allowed": True, "tier": "large", "surplus_w": 600.0},
    }


def _make_fake_hf_cache(root: Path) -> Path:
    hf = root / "hf_hub"
    # 1) Verified MLX pack with real safetensors weights.
    ok_snap = hf / "models--mlx-community--demo-12b" / "snapshots" / "rev1"
    ok_snap.mkdir(parents=True)
    (hf / "models--mlx-community--demo-12b" / "refs").mkdir(parents=True)
    (hf / "models--mlx-community--demo-12b" / "refs" / "main").write_text("rev1\n", encoding="utf-8")
    (ok_snap / "config.json").write_text('{"model_type": "gemma"}', encoding="utf-8")
    (ok_snap / "model.safetensors").write_bytes(b"SAFETENSORS_BYTES" * 16)

    # 2) Verified second MLX pack for swap target.
    swap_snap = hf / "models--mlx-community--next-8b" / "snapshots" / "rev2"
    swap_snap.mkdir(parents=True)
    (swap_snap / "config.json").write_text('{"model_type": "qwen"}', encoding="utf-8")
    (swap_snap / "model-00001.safetensors").write_bytes(b"WEIGHT_BYTES_DATA" * 32)

    # 3) Metadata-only stub (MUST be rejected!).
    stub_snap = hf / "models--org--metadata-stub" / "snapshots" / "rev0"
    stub_snap.mkdir(parents=True)
    (stub_snap / "config.json").write_text('{"model_type": "demo"}', encoding="utf-8")
    (stub_snap / "tokenizer.json").write_text("{}", encoding="utf-8")
    return hf


def _make_fake_models_dir(root: Path) -> None:
    single = root / "models" / "pack-a" / "demo-a.gguf"
    single.parent.mkdir(parents=True, exist_ok=True)
    single.write_bytes(b"GGUF" + b"\x00" * 1024)

    split_dir = root / "models" / "split-pack"
    split_dir.mkdir(parents=True, exist_ok=True)
    (split_dir / "big-00001-of-00002.gguf").write_bytes(b"GGUF" + b"\x01" * 2048)
    (split_dir / "big-00002-of-00002.gguf").write_bytes(b"GGUF" + b"\x02" * 2048)

    bad = root / "models" / "corrupt" / "not-gguf.gguf"
    bad.parent.mkdir(parents=True, exist_ok=True)
    bad.write_bytes(b"NOPE" + b"\x00" * 64)


class LocalPackDiscoveryTests(unittest.TestCase):
    def test_discovers_verified_packs_and_rejects_metadata_stubs(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            _make_fake_models_dir(root)
            hf = _make_fake_hf_cache(root)
            packs = models_ctl.discover_local_packs(repo_root=root, hf_cache_dir=hf)
            ids = [p["id"] for p in packs]
            self.assertIn("models/pack-a/demo-a.gguf", ids)
            self.assertIn("models/split-pack/big-00001-of-00002.gguf", ids)
            self.assertNotIn("models/split-pack/big-00002-of-00002.gguf", ids)
            self.assertNotIn("models/corrupt/not-gguf.gguf", ids)
            self.assertIn("mlx-community/demo-12b", ids)
            self.assertIn("mlx-community/next-8b", ids)
            self.assertNotIn("org/metadata-stub", ids)
            self.assertTrue(all(p["verified_weights"] is True for p in packs))

            stub_dir = hf / "models--org--metadata-stub" / "snapshots" / "rev0"
            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.verify_pack_weights(stub_dir)
            self.assertEqual(ctx.exception.code, "metadata_only_stub")

    def test_resolve_local_pack_finds_nested_gguf_in_hf_snapshot(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            hf = root / "hf_hub"
            nested = hf / "models--org--nested-gguf" / "snapshots" / "rev1" / "Q4_K_M"
            nested.mkdir(parents=True)
            (hf / "models--org--nested-gguf" / "refs").mkdir(parents=True)
            (hf / "models--org--nested-gguf" / "refs" / "main").write_text("rev1\n", encoding="utf-8")
            shard2 = nested / "model-00002-of-00002.gguf"
            shard1 = nested / "model-00001-of-00002.gguf"
            shard2.write_bytes(b"GGUF" + b"\x02" * 256)
            shard1.write_bytes(b"GGUF" + b"\x01" * 256)

            pack_arg, pack_path = models_ctl._resolve_local_pack(
                "org/nested-gguf",
                "gguf",
                repo_root=root,
                hf_cache_dir=hf,
            )
            self.assertEqual(pack_path, shard1.resolve())
            self.assertEqual(pack_arg, str(shard1.resolve()))


class InventoryTests(unittest.TestCase):
    def test_inventory_is_passive_redacts_secrets_and_matches_contract(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            env_path.write_text(_sample_powergate_env(), encoding="utf-8")
            cfg_path = root / "config.json"
            cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")
            plist_dir = root / "LaunchAgents"
            plist_dir.mkdir()
            backup_dir = root / "backups"
            backup_dir.mkdir()
            hf = _make_fake_hf_cache(root)

            def handle(method, url, data, timeout):
                self.assertNotIn("/v1/models", url, "inventory must NEVER call /v1/models")
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload())
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload(text_running=True))
                raise AssertionError(f"unexpected URL: {url}")

            opener = FakeOpener(handle)
            inv = models_ctl.collect_inventory(
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=plist_dir,
                backup_dir=backup_dir,
                repo_root=user_config.repo_root(),
                hf_cache_dir=hf,
                opener=opener,
            )

            serialized = json.dumps(inv)
            self.assertNotIn("super-secret-token-value", serialized)
            self.assertNotIn("abcdefghijklmnop", serialized)
            self.assertTrue(inv["gate_reachable"])
            self.assertEqual(inv["gate_mode"], "on")
            self.assertEqual(inv["power_source"], "simulated")
            self.assertFalse(inv["busy"])
            self.assertEqual(inv["tiers"]["small"], "edge:qwen-edge")
            self.assertEqual(inv["tiers"]["large"], "mlx-community/demo-12b")
            self.assertEqual(inv["client_prefs"]["runtime_model"], "agent")
            self.assertEqual(inv["client_prefs"]["dossier_swarm_model"], "swarm")
            by_name = {c["name"]: c for c in inv["channels"]}
            self.assertEqual(by_name["text"]["local_worker_service"], "vision")
            self.assertEqual(by_name["text"]["remote_deploy_hint"], "")
            self.assertIs(by_name["edge"]["enable_thinking"], False)
            self.assertIn("fluxibri nodes deploy", by_name["edge"]["remote_deploy_hint"])
            self.assertIn("fleet", inv["aliases"])
            self.assertEqual(len(inv["local_workers"]), 3)
            self.assertEqual(set(inv["rollback_available"]), {"gate", "vision", "code", "unsloth"})

    def test_tunneled_remote_channels_and_explicit_default_channel_are_classified_accurately(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            channels = {
                "mac-text": {
                    "base": "http://127.0.0.1:8090/v1",
                    "capability": "text",
                    "default": True,
                    "models": ["mlx-community/demo-12b"],
                    "draw_w": 35.0,
                    "max_inflight": 1,
                    "context_window": 8192,
                    "context_counter": "responses",
                    "on_demand": True,
                },
                "gpu-text": {
                    "base": "http://127.0.0.1:8188/v1",
                    "capability": "text",
                    "host_group": "fluxibri-server",
                    "models": ["gpu-27b"],
                    "draw_w": 180.0,
                    "max_inflight": 2,
                    "on_demand": True,
                },
                "t14s-3d": {
                    "base": "http://127.0.0.1:8097/v1",
                    "capability": "model3d",
                    "host_group": "t14s",
                    "models": ["mesh-9b"],
                    "draw_w": 35.0,
                    "max_inflight": 1,
                },
                "pi-worker-cpu": {
                    "base": "http://127.0.0.1:8198/v1",
                    "capability": "text",
                    "host_group": "pi-worker",
                    "models": ["qwen-cpu"],
                    "draw_w": 12.0,
                    "max_inflight": 1,
                },
                "pi-voice": {
                    "base": "http://192.0.2.14:8085",
                    "capability": "voice",
                    "io_host_group": "pi",
                    "draw_w": 10.0,
                },
            }
            env_path.write_text(
                "POWERGATE_BIND=127.0.0.1\nPOWERGATE_PORT=8091\nPOWERGATE_MODE=on\n"
                "ENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n"
                f"CHANNELS_JSON={json.dumps(channels, separators=(',', ':'))}\n"
                "MODEL_SMALL=gpu-text:gpu-27b\nMODEL_LARGE=mlx-community/demo-12b\n"
                "VOICE_ALIAS=pi-voice:chain\n",
                encoding="utf-8",
            )
            cfg_path = root / "config.json"
            cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")
            live_payload = {
                "voice_busy": False,
                "aliases": ["swarm"],
                "channels": [
                    {"name": "mac-text", "capability": "text", "energy_class": "burst",
                     "base": "http://127.0.0.1:8090/v1", "host_group": "local",
                     "io_host_group": "", "default": True, "draw_w": 35.0, "max_inflight": 1,
                     "models": ["mlx-community/demo-12b"], "on_demand": True, "backend_running": False},
                    {"name": "gpu-text", "capability": "text", "energy_class": "burst",
                     "base": "http://127.0.0.1:8188/v1", "host_group": "fluxibri-server",
                     "io_host_group": "fluxibri-server", "default": False, "draw_w": 180.0,
                     "max_inflight": 2, "models": ["gpu-27b"], "on_demand": True, "backend_running": False},
                    {"name": "t14s-3d", "capability": "model3d", "energy_class": "burst",
                     "base": "http://127.0.0.1:8097/v1", "host_group": "t14s",
                     "io_host_group": "t14s", "default": False, "draw_w": 35.0,
                     "max_inflight": 1, "models": ["mesh-9b"], "on_demand": False, "backend_running": True},
                    {"name": "pi-worker-cpu", "capability": "text", "energy_class": "burst",
                     "base": "http://127.0.0.1:8198/v1", "host_group": "pi-worker",
                     "io_host_group": "pi-worker", "default": False, "draw_w": 12.0,
                     "max_inflight": 1, "models": ["qwen-cpu"], "on_demand": False, "backend_running": True},
                    {"name": "pi-voice", "capability": "voice", "energy_class": "continuous",
                     "base": "http://192.0.2.14:8085", "host_group": "local",
                     "io_host_group": "pi", "default": False, "draw_w": 10.0,
                     "max_inflight": None, "models": ["chain"], "on_demand": False, "backend_running": True},
                ],
            }
            opener = FakeOpener(
                lambda m, u, d, t: _fake_http_response(
                    live_payload if u.endswith("/channels") else _sample_power_payload()
                )
            )
            inv = models_ctl.collect_inventory(
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=root / "plists",
                backup_dir=root / "bak",
                repo_root=user_config.repo_root(),
                hf_cache_dir=root / "hf",
                opener=opener,
            )
            by_name = {c["name"]: c for c in inv["channels"]}
            self.assertEqual(by_name["mac-text"]["local_worker_service"], "vision")
            self.assertEqual(by_name["mac-text"]["remote_deploy_hint"], "")
            self.assertTrue(by_name["mac-text"]["default"])
            # Tunneled loopback channels must NOT be misclassified as local Mac workers!
            for ch_name, expected_dev in (
                ("gpu-text", "fluxibri-server"),
                ("t14s-3d", "t14s"),
                ("pi-worker-cpu", "pi-worker"),
                ("pi-voice", "pi"),
            ):
                with self.subTest(channel=ch_name):
                    self.assertEqual(by_name[ch_name]["local_worker_service"], "")
                    self.assertIn(f"fluxibri nodes deploy --device {expected_dev}",
                                  by_name[ch_name]["remote_deploy_hint"])

            # Bare default-channel model resolves via "default": True even without a channel named "text".
            found = models_ctl._find_channel_for_route("unlisted-bare-model", by_name)
            self.assertIsNotNone(found)
            self.assertEqual(found["name"], "mac-text")

            # Swapping the local worker updates bare MODEL_LARGE when "mac-text" is default=true.
            models_ctl._update_gate_for_local_swap(
                service="vision",
                port=8090,
                old_alias="mlx-community/demo-12b",
                new_alias="mlx-community/next-8b",
                max_kv_size=12288,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                opener=opener,
                runner=lambda cmd, **kw: subprocess.CompletedProcess(cmd, 0, "", ""),
                sleeper=lambda _s: None,
                monotonic=lambda: 0.0,
            )
            updated_text = env_path.read_text(encoding="utf-8")
            self.assertIn("MODEL_LARGE=mlx-community/next-8b", updated_text)
            self.assertIn('"context_window":12288', updated_text)

    def test_inventory_and_save_apply_omit_empty_and_null_pool_member_fields(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            # Alias member omits floor & quality_rank; Powergate populates "" / None internally.
            channels = {
                "text": {
                    "base": "http://127.0.0.1:8090/v1",
                    "capability": "text",
                    "models": ["mlx-community/demo-12b"],
                    "draw_w": 35.0,
                    "max_inflight": 1,
                },
                "edge": {
                    "base": "http://192.0.2.10:8080/v1",
                    "capability": "text",
                    "models": ["qwen-edge"],
                    "draw_w": 20.0,
                    "max_inflight": 2,
                },
            }
            pools = {
                "aliases": {
                    "fast": [
                        {"model": "edge:qwen-edge"},
                        {"model": "text:mlx-community/demo-12b", "quality_rank": 0},
                    ]
                }
            }
            env_path.write_text(
                "POWERGATE_BIND=127.0.0.1\nPOWERGATE_PORT=8091\nPOWERGATE_MODE=on\n"
                "ENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n"
                f"CHANNELS_JSON={json.dumps(channels, separators=(',', ':'))}\n"
                "MODEL_SMALL=edge:qwen-edge\nMODEL_LARGE=mlx-community/demo-12b\n"
                f"MODEL_POOLS_JSON={json.dumps(pools, separators=(',', ':'))}\n",
                encoding="utf-8",
            )
            cfg_path = root / "config.json"
            cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")
            opener = FakeOpener(
                lambda m, u, d, t: _fake_http_response(
                    _sample_channels_payload() if u.endswith("/channels") else _sample_power_payload()
                )
            )
            inv = models_ctl.collect_inventory(
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=root / "plists",
                backup_dir=root / "bak",
                repo_root=root,
                hf_cache_dir=root / "hf",
                opener=opener,
            )
            for alias_members in inv["aliases"].values():
                for member in alias_members:
                    self.assertNotEqual(member.get("floor"), "")
                    self.assertNotEqual(member.get("role"), "")
                    if "quality_rank" in member:
                        self.assertIsNotNone(member["quality_rank"])

            # Round-trip inventory aliases AND explicit empty/null sentinel inputs cleanly.
            dirty_aliases = {
                **inv["aliases"],
                "custom": [
                    {"model": "edge:qwen-edge", "floor": "", "role": "", "quality_rank": None, "text_only": False},
                ],
            }
            res = models_ctl.save_and_apply_routing(
                aliases=dirty_aliases,
                apply=False,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=root / "plists",
                backup_dir=root / "bak",
                repo_root=root,
                hf_cache_dir=root / "hf",
                opener=opener,
            )
            self.assertTrue(res["ok"])
            written_env = models_ctl.gate_config.read_env_file(str(env_path))
            written_pools = json.loads(written_env["MODEL_POOLS_JSON"])
            for members in written_pools["aliases"].values():
                for member in members:
                    self.assertNotIn("floor", {k for k, v in member.items() if v in ("", None)})
                    self.assertNotIn("role", {k for k, v in member.items() if v in ("", None)})
                    self.assertNotIn("quality_rank", {k for k, v in member.items() if v is None})

            # Non-empty invalid values must still be rejected fail-closed.
            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.save_and_apply_routing(
                    aliases={"bad": [{"model": "edge:qwen-edge", "floor": "huge"}]},
                    apply=False,
                    gate_url="http://127.0.0.1:8091",
                    env_path=env_path,
                    config_path=cfg_path,
                    opener=opener,
                )
            self.assertEqual(ctx.exception.code, "invalid_gate_config")


class BenchmarkAndSelectorTests(unittest.TestCase):
    def test_benchmark_streams_progress_separates_cold_start_and_feeds_selector(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench_path = Path(tmp) / "telemetry" / "benchmarks.jsonl"
            progress_events = []
            unload_calls = []
            loading_once = {"done": False}
            clock = {"now": 100.0}

            def monotonic():
                clock["now"] += 0.25
                return clock["now"]

            def handle(method, url, data, timeout):
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload(mode="off"))
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload(text_running=False, smol_running=False))
                if url.endswith("/_fluxibri/unload"):
                    unload_calls.append(url)
                    return _fake_http_response({"status": "unloaded", "on_demand": True})
                if url.endswith("/v1/chat/completions"):
                    body = json.loads(data.decode("utf-8"))
                    model = body["model"]
                    if model.startswith("text:") and not loading_once["done"]:
                        loading_once["done"] = True
                        raise _http_error(
                            url, 503,
                            {"error": {"type": "model_loading", "code": "model_loading", "loading": True, "retry_after_s": 2}},
                            headers={"Retry-After": "2", "X-Fluxibri-Error-Code": "model_loading"},
                        )
                    msg = body["messages"][0]["content"]
                    if body.get("stream"):
                        sse = (
                            'data: {"model":"served-m","choices":[{"delta":{"content":"Im Winter steht die Sonne tiefer. "}}]}\n\n'
                            'data: {"model":"served-m","choices":[{"delta":{"content":"Deshalb sinkt der Solarertrag."}}],"usage":{"completion_tokens":16}}\n\n'
                            "data: [DONE]\n\n"
                        )
                        return _fake_http_response(
                            sse,
                            content_type="text/event-stream",
                            headers={"X-Fluxibri-Channel": model.split(":")[0], "X-Power-Model": "served-m"},
                        )
                    if body.get("tools"):
                        resp = {
                            "model": "served-m",
                            "choices": [{
                                "finish_reason": "tool_calls",
                                "message": {
                                    "content": "",
                                    "tool_calls": [{"type": "function", "function": {"name": "power_status", "arguments": "{}"}}],
                                },
                            }],
                            "usage": {"completion_tokens": 12},
                        }
                    elif "order TEAL-" in msg:
                        resp = {"model": "served-m", "choices": [{"finish_reason": "stop", "message": {"content": "TEAL-41"}}], "usage": {"completion_tokens": 5}}
                    elif "1.800 Watt" in msg:
                        resp = {"model": "served-m", "choices": [{"finish_reason": "stop", "message": {"content": "5,4 kWh"}}], "usage": {"completion_tokens": 5}}
                    elif "retry_after_s" in msg:
                        resp = {"model": "served-m", "choices": [{"finish_reason": "stop", "message": {"content": '{"status": 503, "retry_after_s": 120}'}}], "usage": {"completion_tokens": 14}}
                    else:
                        resp = {"model": "served-m", "choices": [{"finish_reason": "stop", "message": {"content": "OK"}}], "usage": {"completion_tokens": 2}}
                    return _fake_http_response(
                        resp,
                        headers={"X-Fluxibri-Channel": model.split(":")[0], "X-Power-Model": "served-m"},
                    )
                raise AssertionError(f"unexpected URL: {url}")

            opener = FakeOpener(handle)
            res = models_ctl.run_benchmark(
                ["text:mlx-community/demo-12b", "smolswarm:smolswarm-9b"],
                profile="quick",
                compare_thinking=True,
                gate_url="http://127.0.0.1:8091",
                benchmarks_path=bench_path,
                progress_cb=lambda text, done, total: progress_events.append((text, done, total)),
                opener=opener,
                sleeper=lambda _s: None,
                monotonic=monotonic,
            )

            self.assertEqual(len(res["results"]), 4)
            self.assertTrue(all(r["status"] == "ok" for r in res["results"]))
            self.assertGreater(res["results"][0]["cold_start_ms"], 0.0)
            self.assertEqual(res["results"][1]["cold_start_ms"], 0.0)
            self.assertGreater(res["results"][0]["decode_tok_s"], 0.0)
            self.assertGreater(res["results"][0]["ttft_ms_p50"], 0.0)
            self.assertTrue(progress_events)
            # Switching from vision (:8090) to smolswarm (:8095) must unload :8090 first!
            self.assertEqual(unload_calls, ["http://127.0.0.1:8090/_fluxibri/unload"])

            # Verify thinking_off sent BOTH reasoning_budget_tokens=0 and enable_thinking=False.
            chat_bodies = [json.loads(d.decode("utf-8")) for m, u, d in opener.requests if u.endswith("/v1/chat/completions")]
            suppressed = [b for b in chat_bodies if b.get("reasoning_budget_tokens") == 0]
            self.assertTrue(suppressed)
            self.assertTrue(all(b["chat_template_kwargs"]["enable_thinking"] is False for b in suppressed))

            # Verify JSONL is mode 0600, content-free, and ingested by model_selector.
            self.assertEqual(bench_path.stat().st_mode & 0o777, 0o600)
            raw_jsonl = bench_path.read_text(encoding="utf-8")
            self.assertNotIn("TEAL-41", raw_jsonl)
            self.assertNotIn("Deshalb sinkt", raw_jsonl)
            evidence = model_selector.load_benchmark_evidence(bench_path)
            self.assertEqual(len(evidence), 2)
            self.assertTrue(all(ev.safety_passed is True for ev in evidence))
            self.assertIn("swarm", res["rankings"])
            self.assertIn("swarm", res["proposed_aliases"])

            hist = models_ctl.benchmark_history(benchmarks_path=bench_path, gate_url="http://127.0.0.1:8091", opener=opener)
            self.assertEqual(len(hist["runs"]), 4)
            self.assertIn("swarm", hist["rankings"])

    def test_benchmark_fails_closed_on_powergate_503_and_429_refusals(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench_path = Path(tmp) / "benchmarks.jsonl"

            def handle(method, url, data, timeout):
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload())
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload(text_running=True))
                body = json.loads(data.decode("utf-8"))
                if body["model"].startswith("text:"):
                    raise _http_error(
                        url, 503,
                        {"error": {"type": "power", "code": "insufficient_surplus", "message": "not enough surplus", "retry_after_s": 120}},
                        headers={"Retry-After": "120"},
                    )
                raise _http_error(
                    url, 429,
                    {"error": {"type": "capacity", "code": "capacity", "message": "all slots busy", "retry_after_s": 5}},
                    headers={"Retry-After": "5"},
                )

            opener = FakeOpener(handle)
            res = models_ctl.run_benchmark(
                ["text:mlx-community/demo-12b", "edge:qwen-edge"],
                profile="quick",
                gate_url="http://127.0.0.1:8091",
                benchmarks_path=bench_path,
                opener=opener,
                sleeper=lambda _s: None,
            )
            self.assertEqual([r["status"] for r in res["results"]], ["refused", "refused"])
            self.assertIn("insufficient_surplus", res["results"][0]["error"])
            self.assertIn("capacity", res["results"][1]["error"])
            # Refused warmup must not fire scored trials.
            chat_calls = [u for _, u, _ in opener.requests if u.endswith("/v1/chat/completions")]
            self.assertEqual(len(chat_calls), 2)

    def test_model_selector_ingests_legacy_benchmark_placement_trials(self):
        rows = [
            {"model": "edge:qwen-edge", "workload": "lookup", "index": 0, "mode": "default", "success": False, "seconds": 9.9},
            {"model": "edge:qwen-edge", "workload": "lookup", "index": 1, "mode": "default", "success": True, "seconds": 0.25},
            {"model": "edge:qwen-edge", "workload": "forced-status", "index": 1, "mode": "default", "success": True, "seconds": 0.35},
        ]
        ev = model_selector.evidence_from_benchmark_jsonl(rows, channels={"edge": {"draw_w": 20.0, "max_inflight": 2}})
        self.assertEqual(len(ev), 1)
        self.assertEqual(ev[0].total_passed, 2)
        self.assertEqual(ev[0].total_tasks, 2)
        self.assertEqual(ev[0].draw_w, 20.0)

    def test_benchmark_vision_profile_grades_four_colors(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench_path = Path(tmp) / "benchmarks.jsonl"
            answers = iter(("red", "red", "blue", "green", "black"))

            def handle(method, url, data, timeout):
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload())
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload(text_running=True))
                return _fake_http_response(
                    {
                        "model": "demo-vlm",
                        "choices": [{"finish_reason": "stop", "message": {"content": next(answers)}}],
                        "usage": {"completion_tokens": 2},
                    },
                    headers={"X-Fluxibri-Channel": "vision", "X-Power-Model": "demo-vlm"},
                )

            res = models_ctl.run_benchmark(
                ["vision:mlx-community/demo-12b"],
                profile="vision",
                gate_url="http://127.0.0.1:8091",
                benchmarks_path=bench_path,
                opener=FakeOpener(handle),
                sleeper=lambda _s: None,
            )
            self.assertEqual(len(res["results"]), 1)
            row = res["results"][0]
            self.assertEqual(row["passed"], 3)
            self.assertEqual(row["total"], 4)
            self.assertEqual(row["status"], "ok")
            # Vision routes are not valid Powergate text MODEL_POOLS_JSON aliases.
            self.assertEqual(res["proposed_aliases"], {})

    def test_proposed_aliases_excludes_vision_unmeasured_and_uncapped_channels(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench_path = Path(tmp) / "benchmarks.jsonl"
            rows = [
                {
                    "schema": 1, "kind": "benchmark_run", "route": "text:ok-model",
                    "passed": 4, "total": 4, "lat_p50_ms": 400.0, "draw_w": 35.0,
                    "max_inflight": 1, "decode_tok_s": 42.0, "status": "ok",
                    "supports_vision": False, "suite_scores": {"IFEval": "4/4"},
                },
                {
                    "schema": 1, "kind": "benchmark_run", "route": "vision:vlm",
                    "passed": 4, "total": 4, "lat_p50_ms": 500.0, "draw_w": 35.0,
                    "max_inflight": 1, "decode_tok_s": 25.0, "status": "ok",
                    "supports_vision": True, "suite_scores": {"Vision": "4/4"},
                },
                {
                    "schema": 1, "kind": "benchmark_run", "route": "unmeasured:m",
                    "passed": 4, "total": 4, "lat_p50_ms": 300.0, "draw_w": 0.0,
                    "max_inflight": 2, "decode_tok_s": 50.0, "status": "ok",
                    "supports_vision": False, "suite_scores": {"IFEval": "4/4"},
                },
                {
                    "schema": 1, "kind": "benchmark_run", "route": "uncapped:m",
                    "passed": 4, "total": 4, "lat_p50_ms": 300.0, "draw_w": 20.0,
                    "max_inflight": 0, "decode_tok_s": 50.0, "status": "ok",
                    "supports_vision": False, "suite_scores": {"IFEval": "4/4"},
                },
            ]
            bench_path.write_text("\n".join(json.dumps(r) for r in rows) + "\n", encoding="utf-8")
            channels_payload = {
                "channels": [
                    {"name": "text", "capability": "text", "draw_w": 35.0, "max_inflight": 1, "models": ["ok-model"]},
                    {"name": "vision", "capability": "vision", "draw_w": 35.0, "max_inflight": 1, "models": ["vlm"]},
                    {"name": "unmeasured", "capability": "text", "draw_w": 0.0, "max_inflight": 2, "models": ["m"]},
                    {"name": "uncapped", "capability": "text", "draw_w": 20.0, "max_inflight": None, "models": ["m"]},
                ]
            }
            opener = FakeOpener(lambda m, u, d, t: _fake_http_response(channels_payload))
            hist = models_ctl.benchmark_history(
                benchmarks_path=bench_path,
                gate_url="http://127.0.0.1:8091",
                opener=opener,
            )
            self.assertIn("swarm", hist["proposed_aliases"])
            proposed_models = [m["model"] for m in hist["proposed_aliases"]["swarm"]]
            self.assertEqual(proposed_models, ["text:ok-model"])

    def test_compare_thinking_aligns_ranking_decode_tok_s_with_latest_arm(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench_path = Path(tmp) / "benchmarks.jsonl"
            clock = {"now": 10.0}

            def monotonic():
                clock["now"] += 0.5
                return clock["now"]

            def handle(method, url, data, timeout):
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload(mode="off"))
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload(text_running=True))
                body = json.loads(data.decode("utf-8"))
                suppressed = body.get("reasoning_budget_tokens") == 0
                # Distinct token counts for default vs thinking_off arms so decode_tok_s differs.
                comp_tokens = 40 if suppressed else 10
                if body.get("stream"):
                    sse = (
                        'data: {"model":"m","choices":[{"delta":{"content":"Antwort."}}],'
                        f'"usage":{{"completion_tokens":{comp_tokens}}}}}\n\n'
                        "data: [DONE]\n\n"
                    )
                    return _fake_http_response(sse, content_type="text/event-stream")
                return _fake_http_response({
                    "model": "m",
                    "choices": [{"finish_reason": "stop", "message": {"content": "TEAL-41"}}],
                    "usage": {"completion_tokens": comp_tokens},
                })

            res = models_ctl.run_benchmark(
                ["edge:qwen-edge"],
                profile="quick",
                compare_thinking=True,
                gate_url="http://127.0.0.1:8091",
                benchmarks_path=bench_path,
                opener=FakeOpener(handle),
                sleeper=lambda _s: None,
                monotonic=monotonic,
            )
            by_arm = {r["thinking_mode"]: r for r in res["results"]}
            self.assertNotEqual(by_arm["default"]["decode_tok_s"], by_arm["thinking_off"]["decode_tok_s"])
            self.assertEqual(
                res["rankings"]["swarm"][0]["decode_tok_s"],
                by_arm["thinking_off"]["decode_tok_s"],
            )

    def test_benchmark_placement_record_row_creates_file_with_0600_mode(self):
        from scripts import benchmark_placement

        with tempfile.TemporaryDirectory() as tmp:
            out = Path(tmp) / "telemetry" / "placement.jsonl"
            benchmark_placement.record_row(
                out,
                {"workload": "lookup", "success": True, "seconds": 0.2, "answer": "secret"},
                role="small",
                candidate="edge:qwen-edge",
            )
            self.assertEqual(out.stat().st_mode & 0o777, 0o600)
            self.assertNotIn("secret", out.read_text(encoding="utf-8"))

    def test_benchmark_peer_busy_aborts_before_waking_second_mac_worker(self):
        with tempfile.TemporaryDirectory() as tmp:
            bench_path = Path(tmp) / "benchmarks.jsonl"

            def handle(method, url, data, timeout):
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload(mode="off"))
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload(text_running=True))
                if ":8090/_fluxibri/unload" in url:
                    raise _http_error(url, 409, {"status": "busy"})
                return _fake_http_response(
                    {"model": "m", "choices": [{"finish_reason": "stop", "message": {"content": "OK"}}], "usage": {"completion_tokens": 2}},
                    headers={"X-Fluxibri-Channel": "text", "X-Power-Model": "m"},
                )

            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.run_benchmark(
                    ["text:mlx-community/demo-12b", "smolswarm:smolswarm-9b"],
                    profile="quick",
                    gate_url="http://127.0.0.1:8091",
                    benchmarks_path=bench_path,
                    opener=FakeOpener(handle),
                    sleeper=lambda _s: None,
                )
            self.assertEqual(ctx.exception.code, "peer_busy")


class RoutingSaveApplyTests(unittest.TestCase):
    def test_invalid_gate_config_is_rejected_before_writing(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            original = _sample_powergate_env()
            env_path.write_text(original, encoding="utf-8")

            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.save_and_apply_routing(
                    tiers={"small": "nonexistent_channel:model"},
                    apply=False,
                    gate_url="http://127.0.0.1:8091",
                    env_path=env_path,
                    config_path=root / "config.json",
                )
            self.assertEqual(ctx.exception.code, "invalid_gate_config")
            self.assertEqual(env_path.read_text(encoding="utf-8"), original)
            self.assertFalse(env_path.with_name("powergate.env.bak").exists())

    def test_busy_gate_refuses_apply_without_restarting(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            original = _sample_powergate_env()
            env_path.write_text(original, encoding="utf-8")

            for busy_kwargs in ({"voice_busy": True}, {"inflight": 1}):
                opener = FakeOpener(
                    lambda m, u, d, t, bk=busy_kwargs: _fake_http_response(
                        _sample_channels_payload(**bk) if u.endswith("/channels") else _sample_power_payload()
                    )
                )
                commands = []
                with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                    models_ctl.save_and_apply_routing(
                        channel_updates={"text": {"enable_thinking": False}},
                        apply=True,
                        gate_url="http://127.0.0.1:8091",
                        env_path=env_path,
                        config_path=root / "config.json",
                        opener=opener,
                        runner=lambda cmd, **kw: commands.append(cmd),
                    )
                self.assertEqual(ctx.exception.code, "gate_busy")
                self.assertEqual(commands, [])
                self.assertEqual(env_path.read_text(encoding="utf-8"), original)

    def test_save_apply_success_and_auto_rollback_on_failed_restart(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            original = _sample_powergate_env()
            env_path.write_text(original, encoding="utf-8")
            cfg_path = root / "config.json"
            cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")

            # 1) Happy path
            opener = FakeOpener(
                lambda m, u, d, t: _fake_http_response(
                    _sample_channels_payload() if u.endswith("/channels") else _sample_power_payload()
                )
            )
            calls = []
            res = models_ctl.save_and_apply_routing(
                channel_updates={"text": {"enable_thinking": False}},
                client_prefs={"runtime_model": "fleet", "dossier_swarm_model": "fleet"},
                apply=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=root / "plists",
                backup_dir=root / "bak",
                hf_cache_dir=root / "hf",
                opener=opener,
                runner=lambda cmd, **kw: (calls.append(cmd), subprocess.CompletedProcess(cmd, 0, "", ""))[1],
                sleeper=lambda _s: None,
            )
            self.assertTrue(res["ok"])
            self.assertTrue(res["applied"])
            self.assertFalse(res["rolled_back"])
            self.assertIn("Wh ledger", res["warning"])
            self.assertTrue(env_path.with_name("powergate.env.bak").is_file())
            self.assertIn("# Household gate configuration comment", env_path.read_text(encoding="utf-8"))
            self.assertEqual(user_config.load(cfg_path)["runtime"]["model"], "fleet")
            self.assertTrue(any("kickstart" in c for c in calls))

            # 2) Failed kickstart -> auto-rollback to previous env
            before_fail = env_path.read_text(encoding="utf-8")
            before_cfg = cfg_path.read_text(encoding="utf-8")
            res_fail = models_ctl.save_and_apply_routing(
                channel_updates={"edge": {"enable_thinking": True}},
                client_prefs={"runtime_model": "edge:qwen-edge"},
                apply=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=root / "plists",
                backup_dir=root / "bak",
                hf_cache_dir=root / "hf",
                opener=opener,
                runner=lambda cmd, **kw: subprocess.CompletedProcess(cmd, 1, "", "launchctl failed"),
                sleeper=lambda _s: None,
            )
            self.assertFalse(res_fail["ok"])
            self.assertTrue(res_fail["rolled_back"])
            self.assertEqual(env_path.read_text(encoding="utf-8"), before_fail)
            self.assertEqual(cfg_path.read_text(encoding="utf-8"), before_cfg)

    def test_client_prefs_not_persisted_when_gate_validation_or_busy_check_fails(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            env_path.write_text(_sample_powergate_env(), encoding="utf-8")
            cfg_path = root / "config.json"
            cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")
            original_cfg = cfg_path.read_text(encoding="utf-8")

            # 1) Invalid gate config must leave config.json untouched.
            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.save_and_apply_routing(
                    tiers={"small": "nonexistent_channel:model"},
                    client_prefs={"runtime_model": "fleet"},
                    apply=False,
                    gate_url="http://127.0.0.1:8091",
                    env_path=env_path,
                    config_path=cfg_path,
                )
            self.assertEqual(ctx.exception.code, "invalid_gate_config")
            self.assertEqual(cfg_path.read_text(encoding="utf-8"), original_cfg)

            # 2) Busy gate must leave config.json untouched.
            busy_opener = FakeOpener(
                lambda m, u, d, t: _fake_http_response(
                    _sample_channels_payload(voice_busy=True) if u.endswith("/channels") else _sample_power_payload()
                )
            )
            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.save_and_apply_routing(
                    channel_updates={"text": {"enable_thinking": False}},
                    client_prefs={"runtime_model": "fleet"},
                    apply=True,
                    gate_url="http://127.0.0.1:8091",
                    env_path=env_path,
                    config_path=cfg_path,
                    opener=busy_opener,
                )
            self.assertEqual(ctx.exception.code, "gate_busy")
            self.assertEqual(cfg_path.read_text(encoding="utf-8"), original_cfg)

    def test_save_apply_aliases_auto_registers_primary_channel_model_and_gate_rollback(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            env_path = root / "powergate.env"
            # Minimal env where `text` omits explicit `models` list.
            minimal_channels = {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "draw_w": 35.0, "max_inflight": 1},
                "edge": {"base": "http://192.0.2.10:8080/v1", "capability": "text", "models": ["qwen-edge"], "draw_w": 20.0, "max_inflight": 2},
            }
            initial_env = (
                "POWERGATE_BIND=127.0.0.1\nPOWERGATE_PORT=8091\nPOWERGATE_MODE=on\n"
                "ENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n"
                f"CHANNELS_JSON={json.dumps(minimal_channels, separators=(',', ':'))}\n"
                "MODEL_SMALL=edge:qwen-edge\nMODEL_LARGE=mlx-community/demo-12b\n"
            )
            env_path.write_text(initial_env, encoding="utf-8")
            opener = FakeOpener(
                lambda m, u, d, t: _fake_http_response(
                    _sample_channels_payload() if u.endswith("/channels") else _sample_power_payload()
                )
            )
            res = models_ctl.save_and_apply_routing(
                aliases={
                    "swarm": [
                        {"model": "text:mlx-community/demo-12b", "quality_rank": 0},
                        {"model": "edge:qwen-edge", "quality_rank": 1},
                    ]
                },
                apply=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=root / "config.json",
                plist_dir=root / "plists",
                backup_dir=root / "bak",
                hf_cache_dir=root / "hf",
                opener=opener,
                runner=lambda cmd, **kw: subprocess.CompletedProcess(cmd, 0, "", ""),
                sleeper=lambda _s: None,
            )
            self.assertTrue(res["ok"])
            self.assertTrue(res["applied"])
            self.assertIn("MODEL_POOLS_JSON=", env_path.read_text(encoding="utf-8"))

            rb = models_ctl.rollback_target(
                target="gate",
                confirm=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=root / "config.json",
                plist_dir=root / "plists",
                backup_dir=root / "bak",
                hf_cache_dir=root / "hf",
                opener=opener,
                runner=lambda cmd, **kw: subprocess.CompletedProcess(cmd, 0, "", ""),
                sleeper=lambda _s: None,
            )
            self.assertTrue(rb["ok"])
            self.assertEqual(rb["restored"], "gate")
            self.assertEqual(env_path.read_text(encoding="utf-8"), initial_env)


class LocalUnloadSwapAndRollbackTests(unittest.TestCase):
    def test_unload_rejects_non_allowlisted_ports_and_surfaces_409_busy(self):
        with self.assertRaises(models_ctl.ModelsControlError) as ctx:
            models_ctl.unload_local_worker(port=8088, include_inventory=False)
        self.assertEqual(ctx.exception.code, "forbidden_port")

        def busy_handler(method, url, data, timeout):
            raise _http_error(url, 409, {"status": "busy", "on_demand": True})

        res = models_ctl.unload_local_worker(
            service="vision",
            opener=FakeOpener(busy_handler),
            include_inventory=False,
        )
        self.assertFalse(res["ok"])
        self.assertEqual(res["status"], "busy")

    def test_swap_requires_confirm_rejects_stubs_and_aborts_on_peer_409(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            hf = _make_fake_hf_cache(root)
            repo = user_config.repo_root()

            # 1) Requires confirm=True
            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.swap_local_worker(
                    service="vision",
                    pack_id="mlx-community/next-8b",
                    confirm=False,
                    repo_root=repo,
                    hf_cache_dir=hf,
                )
            self.assertEqual(ctx.exception.code, "confirmation_required")

            # 2) Rejects metadata-only HF stub
            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.swap_local_worker(
                    service="vision",
                    pack_id="org/metadata-stub",
                    confirm=True,
                    repo_root=repo,
                    hf_cache_dir=hf,
                )
            self.assertEqual(ctx.exception.code, "metadata_only_stub")

            # 3) Aborts when peer local worker returns 409 busy
            plist_dir = root / "LaunchAgents"
            plist_dir.mkdir()
            plist_path = plist_dir / "com.fluxibri.vision.plist"
            plist_path.write_text("ORIGINAL", encoding="utf-8")

            def peer_busy(method, url, data, timeout):
                if ":8095/_fluxibri/unload" in url:
                    raise _http_error(url, 409, {"status": "busy"})
                return _fake_http_response({"status": "unloaded"})

            with self.assertRaises(models_ctl.ModelsControlError) as ctx:
                models_ctl.swap_local_worker(
                    service="vision",
                    pack_id="mlx-community/next-8b",
                    confirm=True,
                    plist_dir=plist_dir,
                    backup_dir=root / "bak",
                    repo_root=repo,
                    hf_cache_dir=hf,
                    opener=FakeOpener(peer_busy),
                )
            self.assertEqual(ctx.exception.code, "peer_busy")
            self.assertEqual(plist_path.read_text(encoding="utf-8"), "ORIGINAL")

    def test_swap_success_rollback_on_readiness_failure_and_explicit_rollback(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            hf = _make_fake_hf_cache(root)
            repo = user_config.repo_root()
            plist_dir = root / "LaunchAgents"
            plist_dir.mkdir()
            backup_dir = root / "backups"
            backup_dir.mkdir()
            env_path = root / "powergate.env"
            env_path.write_text(_sample_powergate_env(), encoding="utf-8")
            cfg_path = root / "config.json"
            cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")

            # Seed an initial valid plist for vision.
            initial_plist = models_ctl._render_local_worker_plist(
                "vision",
                pack_value="mlx-community/demo-12b",
                alias="mlx-community/demo-12b",
                max_kv_size=8192,
                existing_plist=plist_dir / "com.fluxibri.vision.plist",
                repo_root=repo,
            )
            plist_path = plist_dir / "com.fluxibri.vision.plist"
            plist_path.write_text(initial_plist, encoding="utf-8")

            def ok_http(method, url, data, timeout):
                if url.endswith("/_fluxibri/unload"):
                    return _fake_http_response({"status": "unloaded"})
                if url.endswith("/healthz"):
                    return _fake_http_response({"status": "ok", "backend_running": False})
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload())
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload())
                raise AssertionError(url)

            def ok_runner(cmd, **kw):
                # launchctl print returns 1 so wait_for_unload finishes immediately.
                code = 1 if "print" in cmd else 0
                return subprocess.CompletedProcess(cmd, code, "", "")

            res = models_ctl.swap_local_worker(
                service="vision",
                pack_id="mlx-community/next-8b",
                alias="mlx-community/next-8b",
                max_kv_size=12288,
                update_gate_routing=True,
                confirm=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=plist_dir,
                backup_dir=backup_dir,
                repo_root=repo,
                hf_cache_dir=hf,
                opener=FakeOpener(ok_http),
                runner=ok_runner,
                sleeper=lambda _s: None,
            )
            self.assertTrue(res["ok"])
            self.assertTrue(res["swapped"])
            parsed = plistlib.loads(plist_path.read_bytes())
            self.assertIn("mlx-community/next-8b", parsed["ProgramArguments"])
            self.assertIn("12288", parsed["ProgramArguments"])
            self.assertEqual(parsed["EnvironmentVariables"]["HF_HUB_OFFLINE"], "1")
            self.assertIn("MODEL_LARGE=mlx-community/next-8b", env_path.read_text(encoding="utf-8"))

            # Explicit rollback of vision restores demo-12b plist.
            rb = models_ctl.rollback_target(
                target="vision",
                confirm=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=plist_dir,
                backup_dir=backup_dir,
                repo_root=repo,
                hf_cache_dir=hf,
                opener=FakeOpener(ok_http),
                runner=ok_runner,
                sleeper=lambda _s: None,
            )
            self.assertTrue(rb["ok"])
            self.assertEqual(rb["restored"], "vision")
            restored = plistlib.loads(plist_path.read_bytes())
            self.assertIn("mlx-community/demo-12b", restored["ProgramArguments"])

            # Failed readiness after swap automatically rolls back plist.
            def fail_boot_runner(cmd, **kw):
                return subprocess.CompletedProcess(cmd, 1, "", "bootstrap error")

            failed_swap = models_ctl.swap_local_worker(
                service="vision",
                pack_id="mlx-community/next-8b",
                confirm=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=plist_dir,
                backup_dir=backup_dir,
                repo_root=repo,
                hf_cache_dir=hf,
                opener=FakeOpener(ok_http),
                runner=fail_boot_runner,
                sleeper=lambda _s: None,
            )
            self.assertFalse(failed_swap["ok"])
            self.assertTrue(failed_swap["rolled_back"])
            after_auto_rb = plistlib.loads(plist_path.read_bytes())
            self.assertIn("mlx-community/demo-12b", after_auto_rb["ProgramArguments"])

    def test_code_worker_supports_legacy_smolswarm_plist_and_service_alias(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            _make_fake_models_dir(root)
            repo = user_config.repo_root()
            plist_dir = root / "LaunchAgents"
            plist_dir.mkdir()
            backup_dir = root / "backups"
            backup_dir.mkdir()
            env_path = root / "powergate.env"
            env_path.write_text(_sample_powergate_env(), encoding="utf-8")
            cfg_path = root / "config.json"
            cfg_path.write_text(json.dumps(user_config.default_config()), encoding="utf-8")

            # Stage the code plist template inside temp repo so models/ and template resolve together.
            tmpl_dst = root / "deploy" / "hosts" / "workstation" / "com.fluxibri.code.plist.template"
            tmpl_dst.parent.mkdir(parents=True, exist_ok=True)
            tmpl_dst.write_text(
                (repo / "deploy" / "hosts" / "workstation" / "com.fluxibri.code.plist.template").read_text(encoding="utf-8"),
                encoding="utf-8",
            )

            # Existing host still has legacy com.fluxibri.smolswarm.plist installed on :8095.
            legacy_plist = plist_dir / "com.fluxibri.smolswarm.plist"
            legacy_plist.write_text(
                models_ctl._render_local_worker_plist(
                    "code",
                    pack_value=str(root / "models" / "pack-a" / "demo-a.gguf"),
                    alias="smolswarm-9b",
                    max_kv_size=32768,
                    existing_plist=legacy_plist,
                    repo_root=root,
                    label_override="com.fluxibri.smolswarm",
                ),
                encoding="utf-8",
            )

            def ok_http(method, url, data, timeout):
                if url.endswith("/_fluxibri/unload"):
                    return _fake_http_response({"status": "unloaded"})
                if url.endswith("/healthz"):
                    return _fake_http_response({"status": "ok", "backend_running": False})
                if url.endswith("/power"):
                    return _fake_http_response(_sample_power_payload())
                if url.endswith("/channels"):
                    return _fake_http_response(_sample_channels_payload())
                raise AssertionError(url)

            def ok_runner(cmd, **kw):
                code = 1 if "print" in cmd else 0
                return subprocess.CompletedProcess(cmd, code, "", "")

            # Passive inventory discovers legacy com.fluxibri.smolswarm.plist under the canonical `code` service.
            inv = models_ctl.collect_inventory(
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=plist_dir,
                backup_dir=backup_dir,
                repo_root=root,
                hf_cache_dir=root / "hf",
                opener=FakeOpener(ok_http),
            )
            by_svc = {w["service"]: w for w in inv["local_workers"]}
            self.assertTrue(by_svc["code"]["installed"])
            self.assertEqual(by_svc["code"]["label"], "com.fluxibri.smolswarm")
            self.assertEqual(by_svc["code"]["active_alias"], "smolswarm-9b")

            # Legacy service alias "smolswarm" works for unload, swap, and rollback.
            unload_res = models_ctl.unload_local_worker(
                service="smolswarm",
                opener=FakeOpener(ok_http),
                include_inventory=False,
            )
            self.assertTrue(unload_res["ok"])

            swap_res = models_ctl.swap_local_worker(
                service="smolswarm",
                pack_id="models/split-pack/big-00001-of-00002.gguf",
                alias="next-gguf",
                max_kv_size=16384,
                confirm=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=plist_dir,
                backup_dir=backup_dir,
                repo_root=root,
                hf_cache_dir=root / "hf",
                opener=FakeOpener(ok_http),
                runner=ok_runner,
                sleeper=lambda _s: None,
            )
            self.assertTrue(swap_res["ok"])
            self.assertTrue(swap_res["swapped"])
            updated = plistlib.loads(legacy_plist.read_bytes())
            self.assertEqual(updated["Label"], "com.fluxibri.smolswarm")
            self.assertIn("next-gguf", updated["ProgramArguments"])

            rb = models_ctl.rollback_target(
                target="code",
                confirm=True,
                gate_url="http://127.0.0.1:8091",
                env_path=env_path,
                config_path=cfg_path,
                plist_dir=plist_dir,
                backup_dir=backup_dir,
                repo_root=root,
                hf_cache_dir=root / "hf",
                opener=FakeOpener(ok_http),
                runner=ok_runner,
                sleeper=lambda _s: None,
            )
            self.assertTrue(rb["ok"])
            self.assertEqual(rb["restored"], "code")
            restored = plistlib.loads(legacy_plist.read_bytes())
            self.assertIn("smolswarm-9b", restored["ProgramArguments"])


class CliSmokeTests(unittest.TestCase):
    def test_models_cli_list_json_and_rank(self):
        fake_inv = {
            "gate_reachable": True, "gate_mode": "on", "power_source": "simulated",
            "busy": False, "busy_reason": "", "tiers": {"small": "a:m", "large": "b:m", "vision": "", "voice": ""},
            "client_prefs": {"runtime_model": "agent", "dossier_swarm_model": "swarm"},
            "channels": [], "aliases": {}, "local_workers": [], "local_packs": [],
            "rollback_available": {"gate": False, "vision": False, "code": False, "unsloth": False},
            "summary": "Powergate on (simulated)",
        }
        with patch.object(models_ctl, "collect_inventory", return_value=fake_inv), \
                contextlib.redirect_stdout(io.StringIO()) as out:
            rc = models_ctl.main(["list", "--json"])
        self.assertEqual(rc, 0)
        self.assertEqual(json.loads(out.getvalue())["gate_mode"], "on")

    def test_resolve_hf_snapshot_rejects_traversal_and_symlink_escapes(self):
        import os

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            outside = root / "outside"
            outside.mkdir()
            model_dir = root / "models--example--pack"
            snaps = model_dir / "snapshots"
            refs = model_dir / "refs"
            snaps.mkdir(parents=True)
            refs.mkdir(parents=True)
            valid = snaps / "abc123"
            valid.mkdir()
            # refs/main traversal outside snapshots_dir must be ignored.
            (refs / "main").write_text("../../outside", encoding="utf-8")
            resolved = models_ctl._resolve_hf_snapshot(model_dir)
            self.assertEqual(resolved.resolve(), valid.resolve())

            # Symlink pointing outside snapshots_dir must not be resolved.
            os.symlink(outside, snaps / "evil")
            (refs / "main").write_text("evil", encoding="utf-8")
            resolved_symlink = models_ctl._resolve_hf_snapshot(model_dir)
            self.assertEqual(resolved_symlink.resolve(), valid.resolve())

    def test_gate_env_lock_creates_private_lock_and_serializes(self):
        with tempfile.TemporaryDirectory() as tmp:
            env_path = Path(tmp) / "powergate.env"
            with models_ctl._gate_env_lock(env_path):
                lock_file = env_path.with_name("powergate.env.lock")
                self.assertTrue(lock_file.is_file())
                self.assertEqual(lock_file.stat().st_mode & 0o777, 0o600)

    def test_models_ctl_facade_reexports_all_submodules_and_dynamic_cli_choices(self):
        from fluxibri import models_bench, models_common, models_inventory, models_launchd

        self.assertIs(models_ctl.ModelsControlError, models_common.ModelsControlError)
        self.assertIs(models_ctl.collect_inventory, models_inventory.collect_inventory)
        self.assertIs(models_ctl.discover_local_packs, models_inventory.discover_local_packs)
        self.assertIs(models_ctl.verify_pack_weights, models_inventory.verify_pack_weights)
        self.assertIs(models_ctl.run_benchmark, models_bench.run_benchmark)
        self.assertIs(models_ctl.benchmark_history, models_bench.benchmark_history)
        self.assertIs(models_ctl.save_and_apply_routing, models_launchd.save_and_apply_routing)
        self.assertIs(models_ctl.unload_local_worker, models_launchd.unload_local_worker)
        self.assertIs(models_ctl.swap_local_worker, models_launchd.swap_local_worker)
        self.assertIs(models_ctl.rollback_target, models_launchd.rollback_target)
        for name in models_ctl.__all__:
            self.assertTrue(hasattr(models_ctl, name), f"missing __all__ symbol: {name}")

        parser = models_ctl._build_parser()
        subparsers = next(
            action for action in parser._actions if getattr(action, "choices", None) and "swap" in action.choices
        )
        swap_action = next(a for a in subparsers.choices["swap"]._actions if a.dest == "service")
        unload_action = next(a for a in subparsers.choices["unload"]._actions if a.dest == "service")
        rb_action = next(a for a in subparsers.choices["rollback"]._actions if a.dest == "target")
        expected_swappable = (*models_ctl.SWAPPABLE_WORKERS, *models_ctl.LEGACY_SERVICE_ALIASES)
        self.assertEqual(tuple(swap_action.choices), expected_swappable)
        self.assertEqual(
            tuple(unload_action.choices),
            tuple(sorted((*models_ctl.LOCAL_SERVICE_PORTS, *models_ctl.LEGACY_SERVICE_ALIASES))),
        )
        self.assertEqual(tuple(rb_action.choices), ("gate", *expected_swappable))


if __name__ == "__main__":
    unittest.main()
