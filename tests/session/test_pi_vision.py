"""Verify that the Axera worker (Python reference & Rust bare-metal) honors its HTTP contract."""

import base64
import http.client
import importlib.util
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
path = ROOT / "workers/pi-vision/npu_server.py"
spec = importlib.util.spec_from_file_location("pi_vision_worker", path)
vision = importlib.util.module_from_spec(spec)
spec.loader.exec_module(vision)

RUST_MANIFEST = ROOT / "workers" / "on-demand-rust" / "Cargo.toml"
RUST_BINARY = ROOT / "build" / "cargo.noindex" / "release" / "fluxibri-ax-vision"


def free_port():
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


def ensure_rust_ax_vision():
    if RUST_BINARY.is_file() and os.access(RUST_BINARY, os.X_OK):
        return RUST_BINARY
    if shutil.which("cargo") and RUST_MANIFEST.is_file():
        subprocess.run(
            ["cargo", "build", "--locked", "--release", "--bin", "fluxibri-ax-vision",
             "--manifest-path", str(RUST_MANIFEST)],
            check=True,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        if RUST_BINARY.is_file() and os.access(RUST_BINARY, os.X_OK):
            return RUST_BINARY
    return None


class VisionRequestTests(unittest.TestCase):
    def handler(self, content_length, raw=b"", path="/v1/chat/completions"):
        handler = object.__new__(vision.Handler)
        handler.path = path
        handler.headers = {"Content-Length": str(content_length)}
        handler.rfile = mock.Mock()
        handler.rfile.read.return_value = raw
        handler._json = mock.Mock()
        return handler

    def test_worker_rejects_an_oversized_request_before_reading_any_body(self):
        handler = self.handler(vision.MAX_REQUEST_BODY_BYTES + 1)

        handler.do_POST()

        handler.rfile.read.assert_not_called()
        self.assertEqual(handler._json.call_args.args[0], 413)
        self.assertTrue(handler.close_connection)

    def test_worker_checks_that_the_advertised_body_arrived(self):
        request = json.dumps({"messages": []}).encode()
        for extra in (0, 1):
            with self.subTest(extra=extra):
                length = len(request) + extra
                handler = self.handler(length, request)
                handler.do_POST()
                handler.rfile.read.assert_called_once_with(length)
                self.assertEqual(handler._json.call_args.args[0], 400 if extra else 200)

    def test_native_binary_respects_python_fallback_flag(self):
        with tempfile.TemporaryDirectory() as tmp:
            fake_dir = Path(tmp).resolve()
            script = fake_dir / "npu_server.py"
            binary = fake_dir / "fluxibri-ax-vision"
            script.write_text("# stub\n", encoding="utf-8")
            binary.write_text("#!/bin/sh\n", encoding="utf-8")
            binary.chmod(0o755)
            with mock.patch.dict(os.environ, {"FLUXIBRI_AX_VISION_PYTHON": ""}, clear=False):
                self.assertEqual(vision.native_binary(script), binary)
            with mock.patch.dict(os.environ, {"FLUXIBRI_AX_VISION_PYTHON": "1"}, clear=False):
                self.assertIsNone(vision.native_binary(script))

    def test_native_binary_skips_self_and_python_shebangs(self):
        with tempfile.TemporaryDirectory() as tmp:
            fake_dir = Path(tmp).resolve()
            # Installed as fluxibri-ax-vision itself (self-exec guard).
            self_installed = fake_dir / "fluxibri-ax-vision"
            self_installed.write_text("#!/usr/bin/env python3\n", encoding="utf-8")
            self_installed.chmod(0o755)
            with mock.patch.dict(os.environ, {"FLUXIBRI_AX_VISION_PYTHON": "", "FLUXIBRI_AX_VISION_BIN": ""}, clear=False):
                self.assertIsNone(vision.native_binary(self_installed))

            # Sibling fluxibri-ax-vision is a Python script, not a compiled Rust binary.
            script = fake_dir / "npu_server.py"
            script.write_text("#!/usr/bin/env python3\n", encoding="utf-8")
            with mock.patch.dict(os.environ, {"FLUXIBRI_AX_VISION_PYTHON": "", "FLUXIBRI_AX_VISION_BIN": ""}, clear=False):
                self.assertIsNone(vision.native_binary(script))

    def test_default_bind_is_loopback_and_unknown_post_returns_404(self):
        self.assertEqual(vision.DEFAULT_BIND, "127.0.0.1")
        handler = self.handler(2, b"{}", path="/_fluxibri/unload")
        handler.do_POST()
        handler.rfile.read.assert_not_called()
        self.assertEqual(handler._json.call_args.args[0], 404)

    def test_python_formats_classification_confidence_as_percentage(self):
        img_b64 = base64.b64encode(b"\xff\xd8\xff\xe0fake-jpeg").decode("ascii")
        request = json.dumps({
            "messages": [{
                "role": "user",
                "content": [
                    {"type": "image_url", "image_url": {"url": f"data:image/jpeg;base64,{img_b64}"}},
                ],
            }]
        }).encode()
        handler = self.handler(len(request), request)
        with mock.patch.object(vision, "detect", return_value=[]), \
                mock.patch.object(vision, "classify", return_value=[
                    {"label": "photovoltaic array", "confidence": 0.912},
                    {"label": "roof", "confidence": 0.42},
                ]):
            handler.do_POST()
        self.assertEqual(handler._json.call_args.args[0], 200)
        content = handler._json.call_args.args[1]["choices"][0]["message"]["content"]
        self.assertIn("Scene guess: photovoltaic array 91.2%, roof 42.0%.", content)


class VisionParityHttpTests(unittest.TestCase):
    def _spawn_worker(self, mode, base_dir, port):
        env = dict(
            os.environ,
            NPU_BASE=str(base_dir),
            NPU_BIND="127.0.0.1",
            NPU_PORT=str(port),
            NPU_MODEL_ID="ax-vision",
            NPU_CFG=str(base_dir / "axcl.json"),
        )
        if mode == "python":
            env["FLUXIBRI_AX_VISION_PYTHON"] = "1"
            cmd = [sys.executable, str(path)]
        else:
            binary = ensure_rust_ax_vision()
            if binary is None:
                self.skipTest("fluxibri-ax-vision binary not built")
            cmd = [str(binary)]
        proc = subprocess.Popen(cmd, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        self.addCleanup(self._stop_proc, proc)
        deadline = time.time() + 5.0
        while time.time() < deadline:
            try:
                conn = http.client.HTTPConnection("127.0.0.1", port, timeout=1)
                conn.request("GET", "/health")
                resp = conn.getresponse()
                resp.read()
                conn.close()
                if resp.status == 200:
                    return proc
            except OSError:
                time.sleep(0.05)
        stderr = proc.stderr.read().decode("utf-8", errors="replace") if proc.stderr else ""
        self.fail(f"{mode} worker failed readiness on :{port}: {stderr}")

    @staticmethod
    def _stop_proc(proc):
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=2)
        if proc.stderr:
            proc.stderr.close()

    @staticmethod
    def _request(port, method, target, body=None, headers=None):
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
        try:
            conn.request(method, target, body=body, headers=headers or {})
            resp = conn.getresponse()
            raw = resp.read()
            return resp.status, json.loads(raw.decode("utf-8"))
        finally:
            conn.close()

    def _prepare_axcl_stubs(self, root: Path, fail: bool = False):
        cv_demo = root / "cv_demo"
        cv_demo.mkdir(parents=True)
        (root / "axcl.json").write_text("{}\n", encoding="utf-8")
        (cv_demo / "yolov5s.axmodel").write_text("stub\n", encoding="utf-8")
        (cv_demo / "mobilenetv2.axmodel").write_text("stub\n", encoding="utf-8")

        det = cv_demo / "axcl_sample_yolov5s"
        cls = cv_demo / "axcl_sample_classification"
        if fail:
            det.write_text("#!/bin/sh\necho 'device busy' >&2\nexit 2\n", encoding="utf-8")
        else:
            det.write_text(
                "#!/bin/sh\n"
                "echo '0:  88%, [  10,  20, 110, 220], solar panel'\n"
                "echo '1:  73%, [  30,  40, 130, 240], inverter'\n",
                encoding="utf-8",
            )
        cls.write_text(
            "#!/bin/sh\n"
            "echo '0: 91.2%, photovoltaic array'\n"
            "echo '1: 42.0%, roof'\n",
            encoding="utf-8",
        )
        det.chmod(0o755)
        cls.chmod(0o755)

    def test_python_and_rust_workers_match_across_endpoints_and_failures(self):
        with tempfile.TemporaryDirectory() as ok_dir, tempfile.TemporaryDirectory() as fail_dir:
            ok_base = Path(ok_dir)
            fail_base = Path(fail_dir)
            self._prepare_axcl_stubs(ok_base, fail=False)
            self._prepare_axcl_stubs(fail_base, fail=True)

            results = {}
            for mode in ("python", "rust"):
                port = free_port()
                self._spawn_worker(mode, ok_base, port)

                h_code, h_body = self._request(port, "GET", "/health")
                hz_code, hz_body = self._request(port, "GET", "/healthz")
                m_code, m_body = self._request(port, "GET", "/v1/models")
                nf_code, nf_body = self._request(port, "GET", "/unknown")

                txt_payload = json.dumps({"messages": [{"role": "user", "content": "hi"}]}).encode()
                t_code, t_body = self._request(
                    port, "POST", "/v1/chat/completions", txt_payload,
                    {"Content-Type": "application/json", "Content-Length": str(len(txt_payload))}
                )

                img_b64 = base64.b64encode(b"\xff\xd8\xff\xe0fake-jpeg").decode("ascii")
                img_payload = json.dumps({
                    "messages": [{
                        "role": "user",
                        "content": [
                            {"type": "text", "text": "What is on the balcony?"},
                            {"type": "image_url", "image_url": {"url": f"data:image/jpeg;base64,{img_b64}"}},
                        ],
                    }]
                }).encode()
                i_code, i_body = self._request(
                    port, "POST", "/v1/chat/completions", img_payload,
                    {"Content-Type": "application/json", "Content-Length": str(len(img_payload))}
                )

                bad_payload = json.dumps({
                    "messages": [{
                        "role": "user",
                        "content": [{"type": "image_url", "image_url": {"url": "data:image/jpeg;base64,not!base64"}}],
                    }]
                }).encode()
                b_code, _ = self._request(
                    port, "POST", "/v1/chat/completions", bad_payload,
                    {"Content-Type": "application/json", "Content-Length": str(len(bad_payload))}
                )

                # Oversized Content-Length rejected with 413 without sending 32 MiB
                conn = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
                conn.putrequest("POST", "/v1/chat/completions")
                conn.putheader("Content-Type", "application/json")
                conn.putheader("Content-Length", str(vision.MAX_REQUEST_BODY_BYTES + 1))
                conn.endheaders()
                big_resp = conn.getresponse()
                big_body = json.loads(big_resp.read().decode("utf-8"))
                big_code = big_resp.status
                conn.close()

                f_port = free_port()
                self._spawn_worker(mode, fail_base, f_port)
                f_code, f_body = self._request(
                    f_port, "POST", "/v1/chat/completions", img_payload,
                    {"Content-Type": "application/json", "Content-Length": str(len(img_payload))}
                )
                self.assertEqual(f_code, 500)
                self.assertIn("npu run failed:", f_body["error"]["message"])

                results[mode] = (
                    (h_code, h_body),
                    (hz_code, hz_body),
                    (m_code, m_body),
                    (nf_code, nf_body),
                    (t_code, t_body),
                    (i_code, i_body),
                    b_code,
                    (big_code, big_body),
                )

            self.assertEqual(results["python"], results["rust"])
            self.assertIn(
                "Detected: solar panel 88% at [10, 20, 110, 220], inverter 73% at [30, 40, 130, 240].",
                results["rust"][5][1]["choices"][0]["message"]["content"],
            )
            self.assertIn(
                "Scene guess: photovoltaic array 91.2%, roof 42.0%.",
                results["rust"][5][1]["choices"][0]["message"]["content"],
            )


if __name__ == "__main__":
    unittest.main()
