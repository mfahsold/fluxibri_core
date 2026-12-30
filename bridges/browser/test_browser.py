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

from bridges.browser import (  # noqa: E402
    browser_backend,
    open_tab,
    read_page,
    resolve_obscura_binary,
)


_MOCK_OBSCURA_SCRIPT = """#!{python}
import base64
import hashlib
import json
import os
import signal
import socket
import struct
import sys
import threading
import time

mode = os.environ.get("MOCK_OBSCURA_MODE", "ok")
state_path = os.environ["MOCK_OBSCURA_STATE"]

if os.environ.get("MOCK_OBSCURA_IGNORE_SIGTERM") == "1":
    signal.signal(signal.SIGTERM, signal.SIG_IGN)

args = sys.argv[1:]
host = "127.0.0.1"
port = 0
i = 0
while i < len(args):
    if args[i] == "--host" and i + 1 < len(args):
        host = args[i + 1]
        i += 2
    elif args[i] == "--port" and i + 1 < len(args):
        port = int(args[i + 1])
        i += 2
    else:
        i += 1

state = {{
    "pid": os.getpid(),
    "argv": args,
    "had_cdp_token": "OBSCURA_CDP_TOKEN" in os.environ,
    "methods": [],
    "fetch_enable_params": [],
    "fetch_decisions": {{}},
}}


def save_state():
    tmp = state_path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as fh:
        json.dump(state, fh)
    os.replace(tmp, state_path)


save_state()

if mode == "exit_early":
    sys.exit(42)

if mode == "hang_never_listen":
    while True:
        time.sleep(0.2)


def ws_send(conn, text):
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


def ws_recv(conn):
    def recv_exact(n):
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
    if data is None or opcode == 0x8:
        return None
    if masked:
        data = bytes(b ^ mask[j % 4] for j, b in enumerate(data))
    return data.decode("utf-8")


srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
srv.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
srv.bind((host, port))
srv.listen(8)

stop_flag = False


def on_term(_sig, _frame):
    global stop_flag
    stop_flag = True
    try:
        srv.close()
    except OSError:
        pass
    sys.exit(0)


if os.environ.get("MOCK_OBSCURA_IGNORE_SIGTERM") != "1":
    signal.signal(signal.SIGTERM, on_term)


while not stop_flag:
    try:
        conn, _ = srv.accept()
    except OSError:
        break
    with conn:
        conn.settimeout(10.0)
        raw = b""
        while b"\\r\\n\\r\\n" not in raw:
            chunk = conn.recv(4096)
            if not chunk:
                break
            raw += chunk
        header_text = raw.decode("utf-8", "replace")
        first_line = header_text.splitlines()[0] if header_text else ""
        if "GET /json/version " in first_line:
            if mode == "redirect":
                resp = (
                    "HTTP/1.1 302 Found\\r\\n"
                    "Location: http://127.0.0.1:8091/power\\r\\n"
                    "Content-Length: 0\\r\\n"
                    "Connection: close\\r\\n\\r\\n"
                ).encode("ascii")
                conn.sendall(resp)
                continue
            if mode == "bad_host":
                ws_url = f"ws://192.168.1.50:{{port}}/devtools/browser"
            elif mode == "bad_port":
                other_port = port + 1 if port < 65535 else port - 1
                ws_url = f"ws://127.0.0.1:{{other_port}}/devtools/browser"
            elif mode == "oversized":
                body = b"x" * 70000
                resp = (
                    "HTTP/1.1 200 OK\\r\\n"
                    "Content-Type: application/json\\r\\n"
                    f"Content-Length: {{len(body)}}\\r\\n"
                    "Connection: close\\r\\n\\r\\n"
                ).encode("ascii") + body
                conn.sendall(resp)
                continue
            else:
                ws_url = f"ws://127.0.0.1:{{port}}/devtools/browser"
            body = json.dumps({{
                "Browser": "Obscura/0.3.0",
                "Protocol-Version": "1.3",
                "webSocketDebuggerUrl": ws_url,
            }}).encode("utf-8")
            resp = (
                "HTTP/1.1 200 OK\\r\\n"
                "Content-Type: application/json\\r\\n"
                f"Content-Length: {{len(body)}}\\r\\n"
                "Connection: close\\r\\n\\r\\n"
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
            "HTTP/1.1 101 Switching Protocols\\r\\n"
            "Upgrade: websocket\\r\\n"
            "Connection: Upgrade\\r\\n"
            f"Sec-WebSocket-Accept: {{accept}}\\r\\n\\r\\n"
        ).encode("ascii"))

        send_lock = threading.Lock()
        page_ready = threading.Event()
        decisions_done = threading.Event()

        def send_json(obj):
            with send_lock:
                ws_send(conn, json.dumps(obj))

        while True:
            msg_text = ws_recv(conn)
            if msg_text is None:
                break
            msg = json.loads(msg_text)
            method = msg.get("method")
            state["methods"].append(method)
            mid = msg["id"]
            params = msg.get("params") or {{}}
            if method == "Target.createTarget":
                send_json({{"id": mid, "result": {{"targetId": "obs-tab-1"}}}})
            elif method == "Target.attachToTarget":
                send_json({{"id": mid, "result": {{"sessionId": "obs-sess-1"}}}})
            elif method in (
                "Network.setBypassServiceWorker",
                "Page.bringToFront",
                "Page.createIsolatedWorld",
            ):
                send_json({{
                    "id": mid,
                    "error": {{"code": -32601, "message": f"'{{method}}' wasn't found"}},
                }})
            elif method == "Fetch.enable":
                state["fetch_enable_params"].append(params)
                send_json({{"id": mid, "result": {{}}}})
            elif method == "Page.navigate":
                send_json({{"id": mid, "result": {{"frameId": "frame-1", "loaderId": "ld-1"}}}})
                if mode == "redirect_ssrf":
                    send_json({{
                        "sessionId": "obs-sess-1",
                        "method": "Fetch.requestPaused",
                        "params": {{
                            "requestId": "req-doc-loopback",
                            "frameId": "frame-1",
                            "resourceType": "Document",
                            "request": {{"url": "http://127.0.0.1:8091/power"}},
                        }},
                    }})
                else:
                    for req_id, rtype, url in (
                        ("req-loopback", "Fetch", "http://127.0.0.1:8091/v1/chat/completions"),
                        ("req-lan", "Image", "http://192.168.1.50/secret.png"),
                        ("req-tailscale", "XHR", "http://100.64.0.10:8080/internal"),
                        ("req-public", "Script", "https://93.184.216.34/app.js"),
                    ):
                        send_json({{
                            "sessionId": "obs-sess-1",
                            "method": "Fetch.requestPaused",
                            "params": {{
                                "requestId": req_id,
                                "frameId": "frame-1",
                                "resourceType": rtype,
                                "request": {{"url": url}},
                            }},
                        }})

                    def finish_scripts():
                        decisions_done.wait(timeout=3.0)
                        time.sleep(0.06)
                        page_ready.set()
                        try:
                            send_json({{"sessionId": "obs-sess-1", "method": "Page.domContentEventFired", "params": {{}}}})
                            send_json({{"sessionId": "obs-sess-1", "method": "Page.loadEventFired", "params": {{}}}})
                        except OSError:
                            pass

                    threading.Thread(target=finish_scripts, daemon=True).start()
            elif method in ("Fetch.failRequest", "Fetch.continueRequest"):
                state["fetch_decisions"][params["requestId"]] = [method, params.get("errorReason")]
                send_json({{"id": mid, "result": {{}}}})
                if len(state["fetch_decisions"]) >= 4:
                    decisions_done.set()
            elif method == "Page.getFrameTree":
                send_json({{
                    "id": mid,
                    "result": {{"frameTree": {{"frame": {{"id": "frame-1", "loaderId": "ld-1"}}}}}},
                }})
            elif method == "Runtime.evaluate":
                if page_ready.is_set():
                    value = {{
                        "url": "https://93.184.216.34/obscura",
                        "title": "Obscura Page",
                        "text": "Rendered after scripts",
                        "ready": True,
                    }}
                else:
                    value = {{
                        "url": "https://93.184.216.34/obscura",
                        "title": "",
                        "text": "",
                        "ready": False,
                    }}
                send_json({{"id": mid, "result": {{"result": {{"value": value}}}}}})
            elif method == "Target.closeTarget":
                send_json({{"id": mid, "result": {{"success": True}}}})
                save_state()
            else:
                send_json({{"id": mid, "result": {{}}}})
        save_state()
"""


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
            "FLUXIBRI_BROWSER_BACKEND": "",
            "FLUXIBRI_OBSCURA_BIN": "",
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

    def _write_mock_obscura(self, name: str = "obscura") -> tuple[Path, Path]:
        bin_dir = self.home / "bin"
        bin_dir.mkdir(parents=True, exist_ok=True)
        script_path = bin_dir / name
        script_path.write_text(
            _MOCK_OBSCURA_SCRIPT.format(python=sys.executable),
            encoding="utf-8",
        )
        script_path.chmod(0o755)
        state_path = self.home / f"{name}-state.json"
        return script_path, state_path

    def test_browser_backend_defaults_to_chrome_and_rejects_unknown_values(self):
        self.assertEqual(browser_backend(), "chrome")
        for raw, expected in (("chrome", "chrome"), ("OBSCURA", "obscura"), (" Auto ", "auto")):
            with patch.dict(os.environ, {"FLUXIBRI_BROWSER_BACKEND": raw}):
                self.assertEqual(browser_backend(), expected)
        for invalid in ("firefox", "cloud", "webkit", "chrome;id"):
            with patch.dict(os.environ, {"FLUXIBRI_BROWSER_BACKEND": invalid}), \
                    patch("bridges.browser.subprocess.Popen") as popen, \
                    patch("bridges.browser.subprocess.run") as run:
                with self.subTest(backend=invalid), self.assertRaises(ValueError):
                    open_tab("https://example.com")
                popen.assert_not_called()
                run.assert_not_called()

    def test_resolve_obscura_binary_validates_paths_and_rejects_tricks(self):
        mock_bin, _ = self._write_mock_obscura()
        non_exec = self.home / "not-executable"
        non_exec.write_text("#!/bin/sh\n", encoding="utf-8")
        non_exec.chmod(0o644)
        subdir = self.home / "dir-not-file"
        subdir.mkdir(mode=0o755)

        for bad in (
            "./obscura",
            "../obscura",
            "obscura",
            "/usr/local/../bin/obscura",
            f"{mock_bin}; id",
            "$(which obscura)",
            "/bin/sh | sh",
            f"{mock_bin}\n--stealth",
            f"{mock_bin}\\extra",
        ):
            with self.subTest(bad=bad), patch.dict(os.environ, {"FLUXIBRI_OBSCURA_BIN": bad}):
                with self.assertRaises(ValueError):
                    resolve_obscura_binary()
            for backend in ("obscura", "auto"):
                with self.subTest(bad=bad, backend=backend), patch.dict(
                    os.environ,
                    {"FLUXIBRI_BROWSER_BACKEND": backend, "FLUXIBRI_OBSCURA_BIN": bad},
                ), patch("bridges.browser.subprocess.Popen") as popen, \
                        patch("bridges.browser.subprocess.run") as run:
                    with self.assertRaises(ValueError):
                        open_tab("https://example.com")
                    popen.assert_not_called()
                    run.assert_not_called()

        # Non-executable file, directory, and missing explicit path return None
        # without falling through to PATH.
        with patch.dict(os.environ, {"PATH": str(mock_bin.parent)}):
            for missing in (str(non_exec), str(subdir), str(self.home / "missing-obscura")):
                with self.subTest(missing=missing), patch.dict(
                    os.environ, {"FLUXIBRI_OBSCURA_BIN": missing}
                ):
                    self.assertIsNone(resolve_obscura_binary())

        # Valid explicit FLUXIBRI_OBSCURA_BIN resolves to verified executable path,
        # including Homebrew-style symlinks pointing to an executable file.
        symlink_bin = self.home / "obscura-link"
        symlink_bin.symlink_to(mock_bin)
        with patch.dict(os.environ, {"FLUXIBRI_OBSCURA_BIN": str(mock_bin)}):
            self.assertEqual(resolve_obscura_binary(), str(mock_bin.resolve()))
        with patch.dict(os.environ, {"FLUXIBRI_OBSCURA_BIN": str(symlink_bin)}):
            self.assertEqual(resolve_obscura_binary(), str(mock_bin.resolve()))

        # Valid PATH lookup works when FLUXIBRI_OBSCURA_BIN is unset.
        with patch.dict(os.environ, {"FLUXIBRI_OBSCURA_BIN": "", "PATH": str(mock_bin.parent)}):
            self.assertEqual(resolve_obscura_binary(), str(mock_bin.resolve()))

        # Relative PATH hijack (e.g. '.' in PATH) is rejected.
        with patch.dict(os.environ, {"FLUXIBRI_OBSCURA_BIN": ""}), \
                patch("bridges.browser.shutil.which", return_value="./obscura"):
            self.assertIsNone(resolve_obscura_binary())

    def test_obscura_backend_fails_closed_when_binary_missing(self):
        with patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BACKEND": "obscura",
            "FLUXIBRI_OBSCURA_BIN": "",
        }), patch("bridges.browser.shutil.which", side_effect=lambda name: None if name == "obscura" else name), \
                patch("bridges.browser.subprocess.Popen") as popen, \
                patch("bridges.browser.subprocess.run") as run:
            with self.assertRaisesRegex(FileNotFoundError, "Obscura binary not found"):
                open_tab("https://example.com")
        popen.assert_not_called()
        run.assert_not_called()

        with patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BACKEND": "obscura",
            "FLUXIBRI_OBSCURA_BIN": str(self.home / "does-not-exist"),
        }), patch("bridges.browser.subprocess.Popen") as popen, \
                patch("bridges.browser.subprocess.run") as run:
            with self.assertRaisesRegex(FileNotFoundError, "FLUXIBRI_OBSCURA_BIN"):
                open_tab("https://example.com")
        popen.assert_not_called()
        run.assert_not_called()

    def test_auto_backend_falls_back_to_chrome_when_obscura_absent(self):
        with patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BACKEND": "auto",
            "FLUXIBRI_OBSCURA_BIN": "",
        }), patch("bridges.browser.shutil.which", side_effect=lambda name: None if name == "obscura" else name), \
                patch("bridges.browser.subprocess.Popen") as popen, \
                patch("bridges.browser.subprocess.run") as run:
            run.return_value.returncode = 0
            run.return_value.stdout = json.dumps({
                "url": "https://example.com/fallback",
                "title": "Fallback Title",
                "text": "Chrome fallback body",
            })
            result = open_tab("https://example.com/fallback")
        self.assertEqual(result, {
            "url": "https://example.com/fallback",
            "title": "Fallback Title",
            "text": "Chrome fallback body",
        })
        popen.assert_not_called()
        request = json.loads(run.call_args.kwargs["input"])
        self.assertEqual(request, {
            "binary": "/chosen/chromium",
            "profile": str(self.profile.resolve()),
            "url": "https://example.com/fallback",
        })

    @unittest.skipUnless(shutil.which("node"), "Node.js 22+ required")
    def test_obscura_end_to_end_loopback_spawn_ssrf_blocking_v03_lifecycle_and_reap(self):
        mock_bin, state_path = self._write_mock_obscura()
        with patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BACKEND": "obscura",
            "FLUXIBRI_OBSCURA_BIN": str(mock_bin),
            "MOCK_OBSCURA_MODE": "ok",
            "MOCK_OBSCURA_STATE": str(state_path),
            "HTTP_PROXY": "http://127.0.0.1:1",
            "http_proxy": "http://127.0.0.1:1",
            "OBSCURA_CDP_TOKEN": "should-be-stripped-for-loopback",
        }):
            page = read_page("https://93.184.216.34/obscura")

        self.assertEqual(page, {
            "url": "https://93.184.216.34/obscura",
            "title": "Obscura Page",
            "text": "Rendered after scripts",
        })
        state = json.loads(state_path.read_text(encoding="utf-8"))
        argv = state["argv"]
        self.assertEqual(argv[:3], ["serve", "--host", "127.0.0.1"])
        self.assertEqual(argv[3], "--port")
        self.assertEqual(len(argv), 5)
        self.assertNotIn("0.0.0.0", argv)
        self.assertNotIn("--stealth", argv)
        port = int(argv[4])
        self.assertTrue(1 <= port <= 65535)
        self.assertFalse(state["had_cdp_token"])
        self.assertEqual(state["fetch_enable_params"], [{"patterns": [{"requestStage": "Request"}]}])
        self.assertEqual(state["fetch_decisions"]["req-loopback"], ["Fetch.failRequest", "BlockedByClient"])
        self.assertEqual(state["fetch_decisions"]["req-lan"], ["Fetch.failRequest", "BlockedByClient"])
        self.assertEqual(state["fetch_decisions"]["req-tailscale"], ["Fetch.failRequest", "BlockedByClient"])
        self.assertEqual(state["fetch_decisions"]["req-public"], ["Fetch.continueRequest", None])
        self.assertNotIn("Fetch.disable", state["methods"])
        self.assertIn("Target.closeTarget", state["methods"])
        with self.assertRaises(ProcessLookupError):
            os.kill(state["pid"], 0)

    @unittest.skipUnless(shutil.which("node"), "Node.js 22+ required")
    def test_auto_backend_prefers_verified_obscura_binary_on_path(self):
        mock_bin, state_path = self._write_mock_obscura()
        node_bin = shutil.which("node")
        assert node_bin is not None
        path_value = os.pathsep.join([str(mock_bin.parent), str(Path(node_bin).parent)])
        with patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BACKEND": "auto",
            "FLUXIBRI_OBSCURA_BIN": "",
            "PATH": path_value,
            "MOCK_OBSCURA_MODE": "ok",
            "MOCK_OBSCURA_STATE": str(state_path),
        }):
            page = open_tab("https://93.184.216.34/auto-obscura")
        self.assertEqual(page["text"], "Rendered after scripts")
        state = json.loads(state_path.read_text(encoding="utf-8"))
        with self.assertRaises(ProcessLookupError):
            os.kill(state["pid"], 0)

    @unittest.skipUnless(shutil.which("node"), "Node.js 22+ required")
    def test_obscura_terminates_and_reaps_even_on_read_error_and_sigterm_ignore(self):
        mock_bin, state_path = self._write_mock_obscura()
        with patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BACKEND": "obscura",
            "FLUXIBRI_OBSCURA_BIN": str(mock_bin),
            "MOCK_OBSCURA_MODE": "redirect_ssrf",
            "MOCK_OBSCURA_IGNORE_SIGTERM": "1",
            "MOCK_OBSCURA_STATE": str(state_path),
        }), patch("bridges.browser._OBSCURA_STOP_TIMEOUT_S", 0.2):
            with self.assertRaisesRegex(OSError, "non-public"):
                open_tab("https://93.184.216.34/redirect")

        state = json.loads(state_path.read_text(encoding="utf-8"))
        self.assertEqual(state["fetch_decisions"]["req-doc-loopback"], ["Fetch.failRequest", "BlockedByClient"])
        with self.assertRaises(ProcessLookupError):
            os.kill(state["pid"], 0)

    def test_obscura_readiness_fails_closed_and_reaps_on_redirect_bad_url_exit_and_timeout(self):
        mock_bin, state_path = self._write_mock_obscura()
        cases = (
            ("redirect", "redirect"),
            ("bad_host", "non-loopback"),
            ("bad_port", "non-loopback"),
            ("oversized", "size limit"),
            ("exit_early", "exit code 42"),
            ("hang_never_listen", "ready in time"),
        )
        for mode, pattern in cases:
            if state_path.exists():
                state_path.unlink()
            ready_timeout = 0.8 if mode == "hang_never_listen" else 5.0
            with self.subTest(mode=mode), patch.dict(os.environ, {
                "FLUXIBRI_BROWSER_BACKEND": "obscura",
                "FLUXIBRI_OBSCURA_BIN": str(mock_bin),
                "MOCK_OBSCURA_MODE": mode,
                "MOCK_OBSCURA_STATE": str(state_path),
            }), patch("bridges.browser._OBSCURA_READY_TIMEOUT_S", ready_timeout), \
                    patch("bridges.browser.shutil.which", side_effect=lambda name: name):
                with self.assertRaisesRegex(OSError, pattern):
                    open_tab("https://93.184.216.34/check")
            state = json.loads(state_path.read_text(encoding="utf-8"))
            with self.assertRaises(ProcessLookupError):
                os.kill(state["pid"], 0)

    @unittest.skipUnless(shutil.which("node"), "Node.js 22+ required")
    def test_read_tab_rejects_non_loopback_cdp_url(self):
        engine = Path(__file__).resolve().with_name("read-tab.mjs")
        run = subprocess.run(
            ["node", str(engine)],
            input=json.dumps({
                "cdpUrl": "ws://192.168.1.50:9222/devtools/browser",
                "url": "https://93.184.216.34/page",
            }),
            text=True,
            capture_output=True,
            timeout=10,
            check=False,
        )
        self.assertNotEqual(run.returncode, 0)
        self.assertIn("loopback 127.0.0.1", run.stderr)
