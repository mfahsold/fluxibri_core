"""Unit tests for the generic worker profile runner and validator."""

from __future__ import annotations

import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
import worker_profile as wp  # noqa: E402


def _base_profile(**overrides):
    data = {
        "name": "rocm-gemma4-12b",
        "runtime": "llama-cpp",
        "proxy_bin": "/opt/fluxibri/fluxibri-on-demand",
        "backend_bin": "/opt/fluxibri/llama-server",
        "model": "/opt/fluxibri/models/gemma-4-12B-it-Q8_0.gguf",
        "alias": "gemma-4-12b",
        "host": "0.0.0.0",
        "port": 8088,
        "backend_host": "127.0.0.1",
        "backend_port": 18088,
        "idle_seconds": 900,
        "start_timeout": 180,
        "gpu_probe": {"pattern": "ROCm|HIP|Radeon", "retries": 2, "interval_s": 0.1},
        "args": ["--jinja", "--ctx-size", "32768", "--parallel", "2", "-ngl", "99"],
        "env": {"LD_LIBRARY_PATH": "/opt/fluxibri/lib:/opt/rocm/lib"},
    }
    data.update(overrides)
    return data


class WorkerProfileTests(unittest.TestCase):
    def test_valid_llama_and_tarkh_argv(self):
        llama = wp.validate_profile(_base_profile(
            release_urls=["http://127.0.0.1:8087/_fluxibri/unload"],
        ))
        argv = wp.build_proxy_argv(llama)
        self.assertEqual(argv[:5], [
            "/opt/fluxibri/fluxibri-on-demand", "--host", "0.0.0.0", "--port", "8088",
        ])
        self.assertIn("--release-url", argv)
        sep = argv.index("--")
        self.assertEqual(argv[sep + 1], "/opt/fluxibri/llama-server")
        self.assertIn("--model", argv[sep + 1:])

        tarkh = wp.validate_profile(_base_profile(
            name="pi-worker-tarkh",
            runtime="tarkh",
            port=8191,
            backend_port=8192,
            gpu_probe=None,
            args=["--compute-mode", "cpu", "--threads", "4"],
        ))
        t_argv = wp.build_backend_argv(tarkh)
        self.assertEqual(t_argv[1], "--serve")
        self.assertIn("--model", t_argv)

        mlx = wp.validate_profile(_base_profile(
            name="mac-unsloth",
            runtime="unsloth-mlx",
            port=8099,
            backend_port=8299,
            gpu_probe=None,
            args=[],
        ))
        mlx_argv = wp.build_backend_argv(mlx)
        self.assertIn("--model-name", mlx_argv)
        self.assertNotIn("--alias", mlx_argv)
        self.assertEqual(mlx_argv[mlx_argv.index("--model-name") + 1], mlx["alias"])

    def test_rejects_bad_paths_ports_release_urls_and_unknown_keys(self):
        with self.assertRaises(wp.ProfileError):
            wp.validate_profile(_base_profile(extra_key=True))
        with self.assertRaises(wp.ProfileError):
            wp.validate_profile(_base_profile(model="relative/model.gguf"))
        with self.assertRaises(wp.ProfileError):
            wp.validate_profile(_base_profile(backend_port=8088))
        with self.assertRaises(wp.ProfileError):
            wp.validate_profile(_base_profile(
                release_urls=["http://192.168.1.10:8087/_fluxibri/unload"],
            ))
        with self.assertRaises(wp.ProfileError):
            wp.validate_profile(_base_profile(env={"bad-key": "1"}))

    def test_detects_port_collisions_across_profiles(self):
        p1 = wp.validate_profile(_base_profile(name="a", port=8087, backend_port=18087))
        p2 = wp.validate_profile(_base_profile(name="b", port=8089, backend_port=8087))
        collisions = wp.find_port_collisions([p1, p2])
        self.assertEqual(len(collisions), 1)
        self.assertIn("8087", collisions[0])

    def test_gpu_probe_passes_and_fails_closed(self):
        profile = wp.validate_profile(_base_profile())
        ok_res = subprocess.CompletedProcess([], 0, stdout="ROCm0: RX 7900 XT", stderr="")
        wp.run_gpu_probe(profile, {}, runner=lambda *a, **k: ok_res, sleeper=lambda _: None)

        bad_res = subprocess.CompletedProcess([], 0, stdout="CPU only", stderr="")
        with self.assertRaises(wp.ProfileError):
            wp.run_gpu_probe(profile, {}, runner=lambda *a, **k: bad_res, sleeper=lambda _: None)

    def test_cli_validate_and_template_unit_contract(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "rocm.json"
            path.write_text(json.dumps(_base_profile()), encoding="utf-8")
            self.assertEqual(wp.main(["validate", str(path)]), 0)
        template = (ROOT / "deploy" / "templates" / "fluxibri-worker@.service").read_text("utf-8")
        self.assertIn("RestartPreventExitStatus=78 126 127", template)
        self.assertIn("scripts/worker_profile.py exec", template)


    def test_canonicalizes_legacy_runtime_aliases(self):
        self.assertEqual(wp.validate_profile(_base_profile(runtime="llama.cpp"))["runtime"], "llama-cpp")
        self.assertEqual(wp.validate_profile(_base_profile(runtime="dust"))["runtime"], "llama-cpp")
        self.assertEqual(wp.validate_profile(_base_profile(runtime="unsloth-core-mlx"))["runtime"], "unsloth-mlx")
        self.assertEqual(wp.validate_profile(_base_profile(runtime="tarkh"))["runtime"], "tarkh")
        with self.assertRaises(wp.ProfileError):
            wp.validate_profile(_base_profile(runtime="vllm"))

    def test_expands_tilde_and_validates_working_dir(self):
        p = wp.validate_profile(_base_profile(
            proxy_bin="~/bin/fluxibri-on-demand",
            working_dir="~/models",
        ))
        self.assertTrue(p["proxy_bin"].startswith("/"))
        self.assertNotIn("~", p["proxy_bin"])
        self.assertTrue(p["working_dir"].startswith("/"))
        with self.assertRaises(wp.ProfileError):
            wp.check_runtime_paths(wp.validate_profile(_base_profile(
                proxy_bin="/bin/sh",
                backend_bin="/bin/sh",
                require_model_file=False,
                working_dir="/nonexistent-fluxibri-dir-xyz",
            )))

if __name__ == "__main__":
    unittest.main()
