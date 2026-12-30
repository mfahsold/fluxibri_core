from __future__ import annotations

import base64
import hashlib
import json
import os
from pathlib import Path
import shutil
import socket
import struct
import subprocess
import sys
from tempfile import TemporaryDirectory
import threading
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))

from bridges.browser import open_tab  # noqa: E402


def _ws_send_text(conn, text: str) -> None:
    payload = text.encode("utf-8")
    header = bytearray([0x81])
    length = len(payload)
    if length < 126:
        header.append(length)
    elif length < 65536:
        header.append(126)
        header.extend(struct.pack("!H", length))
    else:
        header.append(127)
        header.extend(struct.pack("!Q", length))
    conn.sendall(bytes(header) + payload)


def _ws_recv_text(conn) -> str | None:
    def recv_exact(n: int) -> bytes | None:
        buf = bytearray()
        while len(buf) < n:
            chunk = conn.recv(n - len(buf))
            if not chunk:
                return None
            buf.extend(chunk)
        return bytes(buf)

    head = recv_exact(2)
    if not head:
        return None
    opcode = head[0] & 0x0F
    masked = bool(head[1] & 0x80)
    length = head[1] & 0x7F
    if length == 126:
        ext = recv_exact(2)
        if not ext:
            return None
        length = struct.unpack("!H", ext)[0]
    elif length == 127:
        ext = recv_exact(8)
        if not ext:
            return None
        length = struct.unpack("!Q", ext)[0]
    mask = recv_exact(4) if masked else b""
    data = recv_exact(length)
    if data is None:
        return None
    if opcode == 0x8:
        return None
    if masked:
        data = bytes(b ^ mask[i % 4] for i, b in enumerate(data))
    return data.decode("utf-8")


class BrowserTests(unittest.TestCase):
    def setUp(self):
        test_dir = TemporaryDirectory()
        self.addCleanup(test_dir.cleanup)
        self.home = Path(test_dir.name)
        self.profile = self.home / "Fluxibri browser"
        env = patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BINARY": "/chosen/chromium",
            "FLUXIBRI_BROWSER_PROFILE_DIR": str(self.profile),
        })
        env.start()
        self.addCleanup(env.stop)

    def test_reads_back_a_page_in_the_dedicated_profile(self):
        with patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run") as run:
            run.return_value.returncode = 0
            run.return_value.stdout = json.dumps({
                "url": "https://example.com/final", "title": "Title", "text": "Visible body", "extra": 7,
            })
            self.assertEqual(open_tab("https://example.com/starting"), {
                "url": "https://example.com/final", "title": "Title", "text": "Visible body",
            })
        command = run.call_args.args[0]
        self.assertEqual(command[0], "node")
        self.assertTrue(command[1].endswith("read-tab.mjs"))
        request = json.loads(run.call_args.kwargs["input"])
        self.assertEqual(request, {"binary": "/chosen/chromium", "profile": str(self.profile.resolve()),
                                   "url": "https://example.com/starting"})
        self.assertEqual(self.profile.stat().st_mode & 0o777, 0o700)

    def test_rejects_non_web_urls_and_credentials_without_launching(self):
        with patch("bridges.browser.subprocess.run") as run:
            for url in (
                "file:///etc/hosts", "javascript:alert(1)", "--no-sandbox",
                "https://user@example.com", "https://example.com\n",
            ):
                with self.subTest(url=url), self.assertRaises(ValueError):
                    open_tab(url)
        run.assert_not_called()

    def test_never_attaches_the_users_regular_chrome_profile(self):
        normal = self.home / "Library" / "Application Support" / "Google" / "Chrome"
        normal.mkdir(parents=True)
        self.profile.symlink_to(normal)
        with patch("bridges.browser.Path.home", return_value=self.home), \
                patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run") as run:
            with self.assertRaisesRegex(ValueError, "separate"):
                open_tab("https://example.com")
        run.assert_not_called()

    def test_launch_timeout_is_reported_as_an_os_error(self):
        with patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run", side_effect=subprocess.TimeoutExpired("node", 27)):
            with self.assertRaisesRegex(OSError, "time"):
                open_tab("https://example.com")

    def test_blank_body_is_not_a_page_read(self):
        with patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run") as run:
            run.return_value.returncode = 0
            run.return_value.stdout = '{"url":"https://example.com","title":"Title","text":" "}'
            with self.assertRaisesRegex(OSError, "no readable page"):
                open_tab("https://example.com")

    @unittest.skipUnless(shutil.which("node"), "Node.js 22+ required")
    def test_read_tab_intercepts_all_resource_types_blocks_ssrf_and_keeps_fetch_enabled(self):
        cdp_path = "/devtools/browser/11111111-2222-3333-4444-555555555555"
        methods = []
        fetch_decisions = {}
        fetch_enable_params = []
        decisions_done = threading.Event()

        srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        srv.bind(("127.0.0.1", 0))
        srv.listen(4)
        port = srv.getsockname()[1]
        self.addCleanup(srv.close)

        def serve():
            srv.settimeout(10.0)
            for _ in range(2):
                try:
                    conn, _ = srv.accept()
                except OSError:
                    return
                with conn:
                    conn.settimeout(10.0)
                    raw = b""
                    while b"\r\n\r\n" not in raw:
                        chunk = conn.recv(4096)
                        if not chunk:
                            break
                        raw += chunk
                    header_text = raw.decode("utf-8", "replace")
                    first_line = header_text.splitlines()[0] if header_text else ""
                    if "GET /json/version " in first_line:
                        body = json.dumps({
                            "webSocketDebuggerUrl": f"ws://127.0.0.1:{port}{cdp_path}",
                        }).encode("utf-8")
                        resp = (
                            "HTTP/1.1 200 OK\r\n"
                            "Content-Type: application/json\r\n"
                            f"Content-Length: {len(body)}\r\n"
                            "Connection: close\r\n\r\n"
                        ).encode("ascii") + body
                        conn.sendall(resp)
                        continue
                    ws_key = ""
                    for line in header_text.splitlines():
                        if line.lower().startswith("sec-websocket-key:"):
                            ws_key = line.split(":", 1)[1].strip()
                    accept = base64.b64encode(
                        hashlib.sha1((ws_key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode()).digest()
                    ).decode("ascii")
                    conn.sendall((
                        "HTTP/1.1 101 Switching Protocols\r\n"
                        "Upgrade: websocket\r\n"
                        "Connection: Upgrade\r\n"
                        f"Sec-WebSocket-Accept: {accept}\r\n\r\n"
                    ).encode("ascii"))
                    while True:
                        msg_text = _ws_recv_text(conn)
                        if msg_text is None:
                            break
                        msg = json.loads(msg_text)
                        method = msg.get("method")
                        methods.append(method)
                        mid = msg["id"]
                        params = msg.get("params") or {}
                        if method == "Target.createTarget":
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {"targetId": "tab-1"}}))
                        elif method == "Target.attachToTarget":
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {"sessionId": "sess-1"}}))
                        elif method == "Fetch.enable":
                            fetch_enable_params.append(params)
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {}}))
                        elif method == "Page.navigate":
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {"frameId": "frame-1"}}))
                            # Emit subresource requests: loopback Powergate, LAN host, and public script.
                            for req_id, rtype, url in (
                                ("req-loopback", "Fetch", "http://127.0.0.1:8091/v1/chat/completions"),
                                ("req-lan", "Image", "http://192.168.1.50/secret.png"),
                                ("req-public", "Script", "https://93.184.216.34/app.js"),
                            ):
                                _ws_send_text(conn, json.dumps({
                                    "sessionId": "sess-1",
                                    "method": "Fetch.requestPaused",
                                    "params": {
                                        "requestId": req_id,
                                        "frameId": "frame-1",
                                        "resourceType": rtype,
                                        "request": {"url": url},
                                    },
                                }))
                        elif method in ("Fetch.failRequest", "Fetch.continueRequest"):
                            fetch_decisions[params["requestId"]] = (method, params.get("errorReason"))
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {}}))
                            if len(fetch_decisions) == 3:
                                decisions_done.set()
                        elif method == "Page.getFrameTree":
                            decisions_done.wait(timeout=3.0)
                            _ws_send_text(conn, json.dumps({
                                "id": mid,
                                "result": {"frameTree": {"frame": {"id": "frame-1", "loaderId": "ld-1"}}},
                            }))
                        elif method == "Page.createIsolatedWorld":
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {"executionContextId": 9}}))
                        elif method == "Runtime.evaluate":
                            _ws_send_text(conn, json.dumps({
                                "id": mid,
                                "result": {
                                    "result": {
                                        "value": {
                                            "url": "https://93.184.216.34/page",
                                            "title": "Public Page",
                                            "text": "Readable public body",
                                            "ready": True,
                                        }
                                    }
                                },
                            }))
                        elif method == "Target.closeTarget":
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {"success": True}}))
                        else:
                            _ws_send_text(conn, json.dumps({"id": mid, "result": {}}))

        thread = threading.Thread(target=serve, daemon=True)
        thread.start()
        self.addCleanup(thread.join, 3.0)

        self.profile.mkdir(parents=True, mode=0o700, exist_ok=True)
        (self.profile / "DevToolsActivePort").write_text(f"{port}\n{cdp_path}\n", encoding="utf-8")
        engine = Path(__file__).resolve().with_name("read-tab.mjs")
        run = subprocess.run(
            ["node", str(engine)],
            input=json.dumps({
                "binary": "/nonexistent-not-launched",
                "profile": str(self.profile),
                "url": "https://93.184.216.34/page",
            }),
            text=True,
            capture_output=True,
            timeout=15,
            check=False,
        )
        self.assertEqual(run.returncode, 0, run.stderr)
        output = json.loads(run.stdout)
        self.assertEqual(output["text"], "Readable public body")
        self.assertEqual(fetch_enable_params, [{"patterns": [{"requestStage": "Request"}]}])
        self.assertEqual(fetch_decisions["req-loopback"], ("Fetch.failRequest", "BlockedByClient"))
        self.assertEqual(fetch_decisions["req-lan"], ("Fetch.failRequest", "BlockedByClient"))
        self.assertEqual(fetch_decisions["req-public"], ("Fetch.continueRequest", None))
        self.assertNotIn("Fetch.disable", methods)
        self.assertIn("Target.closeTarget", methods)
