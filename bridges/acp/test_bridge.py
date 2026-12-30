#!/usr/bin/env python3
"""Protocol tests for the ACP bridge, with no real model and no real client.

The bridge is started as a subprocess, a tiny HTTP server plays the model (and
the power gate's 503), and the test acts as the ACP client: it answers the
agent's fs and terminal requests the way DeepAI Code would.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import queue
import socket
import subprocess
import sys
import threading
import tempfile
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest import mock

import bridge

HERE = os.path.dirname(os.path.abspath(__file__))
BRIDGE = os.path.join(HERE, "bridge.py")


class ModelStub:
    """Minimal OpenAI-compatible endpoint with scripted replies."""

    def __init__(self, script):
        self.script = list(script)
        self.requests = []
        stub = self

        class Handler(BaseHTTPRequestHandler):
            def do_POST(self):
                length = int(self.headers.get("content-length") or 0)
                body = json.loads(self.rfile.read(length) or b"{}")
                stub.requests.append(body)
                if not stub.script:
                    self.send_error(500, "script exhausted")
                    return
                reply = stub.script.pop(0)
                if callable(reply):
                    reply = reply()
                if isinstance(reply, dict) and "__sse__" in reply:
                    self.send_response(reply.get("status", 200))
                    self.send_header("content-type", "text/event-stream")
                    for key, value in (reply.get("headers") or {}).items():
                        self.send_header(key, value)
                    self.end_headers()
                    for chunk in reply["__sse__"]:
                        if callable(chunk):
                            chunk = chunk()
                        if chunk is None:
                            break
                        data = chunk.encode("utf-8") if isinstance(chunk, str) else chunk
                        self.wfile.write(data)
                        self.wfile.flush()
                    if reply.get("drop"):
                        self.close_connection = True
                    return
                if isinstance(reply, tuple):
                    status, headers, payload = reply
                    self.send_response(status)
                    for key, value in headers.items():
                        self.send_header(key, value)
                    self.send_header("content-type", "application/json")
                    self.end_headers()
                    self.wfile.write(json.dumps(payload).encode("utf-8"))
                    return
                self.send_response(200)
                self.send_header("content-type", "application/json")
                self.end_headers()
                self.wfile.write(json.dumps(reply).encode("utf-8"))

            def log_message(self, format, *args):
                pass

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    @property
    def base_url(self):
        host, port = self.server.server_address
        return "http://" + str(host) + ":" + str(port) + "/v1"

    def close(self):
        self.server.shutdown()
        self.server.server_close()


def assistant(content=None, tool_calls=None, finish_reason="stop"):
    message = {"role": "assistant", "content": content}
    if tool_calls:
        message["tool_calls"] = tool_calls
    return {"choices": [{"message": message, "finish_reason": finish_reason}]}


def tool_call(call_id, name, arguments):
    return {
        "id": call_id,
        "type": "function",
        "function": {"name": name, "arguments": json.dumps(arguments)},
    }


def sse_reply(events, *, done=True, drop=False):
    chunks = []
    for event in events:
        if isinstance(event, str):
            chunks.append(event)
        else:
            chunks.append("data: " + json.dumps(event) + "\n\n")
    if done:
        chunks.append("data: [DONE]\n\n")
    return {"__sse__": chunks, "drop": drop}


def sse_delta(content=None, tool_calls=None, finish_reason=None):
    delta = {}
    if content is not None:
        delta["content"] = content
    if tool_calls is not None:
        delta["tool_calls"] = tool_calls
    return {"choices": [{"index": 0, "delta": delta, "finish_reason": finish_reason}]}


class AcpClient:
    """Spawns the bridge and speaks JSON-RPC to it like DeepAI Code does."""

    def __init__(self, base_url, extra_args=None, permission_error=None):
        args = [sys.executable, BRIDGE, "--base-url", base_url]
        args.extend(extra_args or [])
        self.process = subprocess.Popen(
            args,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            bufsize=1,
        )
        self.permission_error = permission_error
        self.lines = queue.Queue()
        self.requests = []
        self.notifications = []
        self.next_id = 0
        self.reader = threading.Thread(target=self._read, daemon=True)
        self.reader.start()

    def _read(self):
        for line in self.process.stdout:
            self.lines.put(line)
        self.lines.put(None)

    def _write(self, message):
        self.process.stdin.write(json.dumps(message) + "\n")
        self.process.stdin.flush()

    def send_request(self, method, params, timeout=30):
        self.next_id += 1
        request_id = self.next_id
        self._write({"jsonrpc": "2.0", "id": request_id, "method": method, "params": params})
        deadline = time.time() + timeout
        while time.time() < deadline:
            message = self._next_message(deadline)
            if message is None:
                break
            if "method" in message:
                self._handle_client_request(message)
                continue
            if message.get("id") == request_id:
                if "error" in message:
                    raise AssertionError("agent error: " + json.dumps(message["error"]))
                return message.get("result")
        raise AssertionError("no reply to " + method)

    def _next_message(self, deadline):
        try:
            line = self.lines.get(timeout=max(0.1, deadline - time.time()))
        except queue.Empty:
            return None
        if line is None:
            return None
        return json.loads(line)

    def _handle_client_request(self, message):
        method = message["method"]
        params = message.get("params") or {}
        if message.get("id") is None:
            self.notifications.append({"method": method, "params": params})
            return
        self.requests.append({"method": method, "params": params})
        result = None
        if method == "fs/read_text_file":
            result = {"content": "line one\nline two\n"}
        elif method == "fs/write_text_file":
            result = {}
        elif method == "session/request_permission":
            if self.permission_error is not None:
                self._write({
                    "jsonrpc": "2.0",
                    "id": message["id"],
                    "error": self.permission_error,
                })
                return
            result = {"outcome": {"outcome": "selected", "optionId": "allow"}}
        elif method == "terminal/create":
            result = {"terminalId": "t1"}
        elif method == "terminal/wait_for_exit":
            result = {"exitCode": 0, "signal": None}
        elif method == "terminal/output":
            result = {"output": "total 0\n", "truncated": False}
        elif method == "terminal/release":
            result = {}
        else:
            result = {}
        self._write({"jsonrpc": "2.0", "id": message["id"], "result": result})

    def drain_notifications(self, timeout=1.0):
        """Collect session updates, answering any client request on the way."""
        deadline = time.time() + timeout
        while True:
            message = self._next_message(deadline)
            if message is None:
                break
            if "method" in message:
                self._handle_client_request(message)
        collected = list(self.notifications)
        self.notifications.clear()
        return collected

    def close(self):
        for stream in (self.process.stdin, self.process.stdout, self.process.stderr):
            try:
                stream.close()
            except Exception:
                pass
        try:
            self.process.wait(timeout=5)
        except subprocess.TimeoutExpired:
            self.process.kill()


class BridgeTest(unittest.TestCase):
    def test_default_endpoint_is_workstation_powergate(self):
        with tempfile.TemporaryDirectory() as work, \
                mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(Path(work) / "absent.json")},
                                clear=True):
            args = bridge.parse_args([])
            self.assertEqual(args.base_url, "http://127.0.0.1:8091/v1")

    def test_endpoint_follows_shared_config_and_explicit_editor_overrides(self):
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "config.json"
            path.write_text('{"runtime":{"gate_url":"http://127.0.0.1:18091"}}',
                            encoding="utf-8")
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(path)}, clear=True):
                self.assertEqual(bridge.parse_args([]).base_url, "http://127.0.0.1:18091/v1")
                os.environ["FLUXIBRI_URL"] = "http://127.0.0.1:18092/v1/"
                self.assertEqual(bridge.parse_args([]).base_url, "http://127.0.0.1:18092/v1")
                os.environ["POWERGATE_BASE_URL"] = "http://127.0.0.1:18093/v1"
                self.assertEqual(bridge.parse_args([]).base_url, "http://127.0.0.1:18093/v1")
                os.environ["BONSAI_BASE_URL"] = "http://127.0.0.1:18094/v1"
                self.assertEqual(bridge.parse_args([]).base_url, "http://127.0.0.1:18094/v1")
                os.environ["FLUXIBRI_ACP_BASE_URL"] = "http://127.0.0.1:18095/v1"
                self.assertEqual(bridge.parse_args([]).base_url, "http://127.0.0.1:18095/v1")
                self.assertEqual(bridge.parse_args(["--base-url", "http://127.0.0.1:18096/v1"]).base_url,
                                 "http://127.0.0.1:18096/v1")

    def test_fluxibri_acp_env_vars_and_legacy_bonsai_fallback(self):
        legacy_env = {
            "BONSAI_BASE_URL": "http://127.0.0.1:18100/v1",
            "BONSAI_MODEL": "fleet",
            "BONSAI_MAX_STEPS": "7",
            "BONSAI_TIMEOUT": "123.5",
            "BONSAI_MAX_TOKENS": "256",
            "BONSAI_CONTEXT_CHARS": "8000",
            "BONSAI_RESET_ON_NEW_SESSION": "true",
            "BONSAI_CONNECT_ATTEMPTS": "5",
        }
        with mock.patch.dict(os.environ, legacy_env, clear=True):
            args = bridge.parse_args([])
        self.assertEqual(args.base_url, "http://127.0.0.1:18100/v1")
        self.assertEqual(args.model, "fleet")
        self.assertEqual(args.max_steps, 7)
        self.assertEqual(args.timeout, 123.5)
        self.assertEqual(args.max_tokens, 256)
        self.assertEqual(args.context_chars, 8000)
        self.assertTrue(args.reset_on_new_session)
        self.assertEqual(args.connect_attempts, 5)

        new_env = {
            **legacy_env,
            "FLUXIBRI_ACP_BASE_URL": "http://127.0.0.1:18200/v1",
            "FLUXIBRI_ACP_MODEL": "code",
            "FLUXIBRI_ACP_MAX_STEPS": "9",
            "FLUXIBRI_ACP_TIMEOUT": "321.0",
            "FLUXIBRI_ACP_MAX_TOKENS": "1024",
            "FLUXIBRI_ACP_CONTEXT_CHARS": "16000",
            "FLUXIBRI_ACP_RESET_ON_NEW_SESSION": "0",
            "FLUXIBRI_ACP_CONNECT_ATTEMPTS": "2",
        }
        with mock.patch.dict(os.environ, new_env, clear=True):
            args = bridge.parse_args([])
        self.assertEqual(args.base_url, "http://127.0.0.1:18200/v1")
        self.assertEqual(args.model, "code")
        self.assertEqual(args.max_steps, 9)
        self.assertEqual(args.timeout, 321.0)
        self.assertEqual(args.max_tokens, 1024)
        self.assertEqual(args.context_chars, 16000)
        self.assertFalse(args.reset_on_new_session)
        self.assertEqual(args.connect_attempts, 2)

    def test_log_tag_uses_fluxibri_acp(self):
        import io
        stderr = io.StringIO()
        with mock.patch("sys.stderr", stderr):
            bridge.log("ready")
        self.assertEqual(stderr.getvalue(), "[fluxibri-acp] ready\n")

    def test_agent_initialize_and_session_new_use_fluxibri_identity(self):
        import io
        connection = bridge.Connection(io.StringIO(), io.StringIO())
        agent = bridge.Agent(connection, None)
        init = agent.initialize({"protocolVersion": 1})
        self.assertEqual(init["agentInfo"]["name"], "fluxibri-acp")
        stderr = io.StringIO()
        with mock.patch("sys.stderr", stderr):
            first = agent.session_new({"cwd": "/tmp"})
            second = agent.session_new({"cwd": "/tmp"})
        self.assertEqual(first["sessionId"], "fluxibri-1")
        self.assertEqual(second["sessionId"], "fluxibri-2")
        self.assertIn("[fluxibri-acp] session fluxibri-1 opened", stderr.getvalue())

    def start(self, script, extra_args=None, permission_error=None):
        stub = ModelStub(script)
        self.addCleanup(stub.close)
        client = AcpClient(stub.base_url, extra_args, permission_error=permission_error)
        self.addCleanup(client.close)
        return stub, client

    def handshake(self, client):
        init = client.send_request("initialize", {"protocolVersion": 1})
        self.assertEqual(init["protocolVersion"], 1)
        self.assertEqual(init["agentInfo"]["name"], "fluxibri-acp")
        self.assertFalse(init["agentCapabilities"]["loadSession"])
        session = client.send_request("session/new", {"cwd": os.getcwd(), "mcpServers": []})
        self.assertTrue(session["sessionId"].startswith("fluxibri-"))
        return session["sessionId"]

    def test_handshake_and_plain_answer(self):
        stub, client = self.start([assistant("Hallo von Fluxibri.")])
        session_id = self.handshake(client)
        result = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Hi"}]},
        )
        self.assertEqual(result["stopReason"], "end_turn")
        self.assertEqual(stub.requests[0]["model"], "fluxibri-small")
        self.assertEqual(stub.requests[0]["messages"][-1]["content"], "Hi")
        chunks = client.drain_notifications(0.5)
        self.assertTrue(any("Hallo" in json.dumps(c) for c in chunks))

    def test_request_cancellation_is_scoped_and_drops_the_uncommitted_turn(self):
        started = threading.Event()
        release = threading.Event()

        def late_answer():
            started.set()
            release.wait(5)
            return assistant("Discard this late answer.")

        stub, client = self.start([late_answer, assistant("Independent answer."), assistant("Next answer.")])
        first = self.handshake(client)
        second = client.send_request("session/new", {"cwd": os.getcwd()})["sessionId"]

        def prompt(request_id, session_id, text):
            client._write({"jsonrpc": "2.0", "id": request_id, "method": "session/prompt",
                           "params": {"sessionId": session_id, "prompt": [{"type": "text", "text": text}]}})

        prompt(80, first, "A cancelled question")
        try:
            self.assertTrue(started.wait(5))
            prompt(81, first, "An overlapping question")
            client._write({"jsonrpc": "2.0", "method": "$/cancel_request", "params": {"requestId": 80}})
            prompt(82, second, "An independent question")
        finally:
            release.set()
        replies = {}
        deadline = time.time() + 5
        while len(replies) < 3 and time.time() < deadline:
            message = client._next_message(deadline)
            if message and "method" in message:
                client._handle_client_request(message)
            elif message:
                replies[message["id"]] = message
        self.assertEqual(replies[80]["result"]["stopReason"], "cancelled")
        self.assertEqual(replies[81]["error"]["code"], -32000)
        self.assertEqual(replies[82]["result"]["stopReason"], "end_turn")
        self.assertNotIn("Discard this late answer.", json.dumps(client.notifications))
        self.assertEqual(client.send_request("session/prompt", {
            "sessionId": first, "prompt": [{"type": "text", "text": "A fresh question"}],
        })["stopReason"], "end_turn")
        self.assertNotIn("A cancelled question", json.dumps(stub.requests[-1]["messages"]))

    def test_context_limit_keeps_call_and_tool_response_in_the_same_turn(self):
        connection = bridge.Connection(None, None)
        agent = bridge.Agent(connection, None, context_chars=15)
        messages = [{"role": "system", "content": "System"},
                    {"role": "user", "content": "An old question"},
                    {"role": "assistant", "content": "", "tool_calls": [{"id": "test"}]},
                    {"role": "tool", "content": "An old tool result"},
                    {"role": "user", "content": "New"}]
        agent._trim(messages)
        self.assertEqual([message["role"] for message in messages], ["system", "user"])

    def test_tool_call_reads_through_the_client(self):
        stub, client = self.start(
            [
                assistant(
                    tool_calls=[tool_call("c1", "read_file", {"path": "notes.txt"})]
                ),
                assistant("Die Datei enthält zwei Zeilen."),
            ]
        )
        session_id = self.handshake(client)
        result = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Lies notes.txt"}]},
        )
        self.assertEqual(result["stopReason"], "end_turn")
        reads = [r for r in client.requests if r["method"] == "fs/read_text_file"]
        self.assertEqual(len(reads), 1)
        self.assertEqual(reads[0]["params"]["path"], "notes.txt")
        second_request = stub.requests[1]
        tool_messages = [m for m in second_request["messages"] if m["role"] == "tool"]
        self.assertEqual(tool_messages[0]["tool_call_id"], "c1")
        self.assertIn("line one", tool_messages[0]["content"])

    def test_run_command_goes_through_permission_and_terminal(self):
        stub, client = self.start(
            [
                assistant(
                    tool_calls=[
                        tool_call("c9", "run_command", {"command": "echo hi"})
                    ]
                ),
                assistant("Der Befehl lief."),
            ]
        )
        session_id = self.handshake(client)
        result = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Führe echo hi aus"}]},
        )
        self.assertEqual(result["stopReason"], "end_turn")
        methods = [r["method"] for r in client.requests]
        self.assertIn("session/request_permission", methods)
        self.assertIn("terminal/create", methods)
        self.assertIn("terminal/wait_for_exit", methods)
        create = next(r for r in client.requests if r["method"] == "terminal/create")
        self.assertEqual(create["params"]["command"], "sh")
        self.assertEqual(create["params"]["args"][-1], "echo hi")

    def test_permission_rpc_error_fails_closed_for_command_and_write(self):
        stub, client = self.start(
            [
                assistant(
                    tool_calls=[
                        tool_call("c10", "run_command", {"command": "rm -rf /tmp/never"}),
                        tool_call("c11", "write_file", {"path": "out.txt", "content": "nope"}),
                    ]
                ),
                assistant("Abgelehnt."),
            ],
            permission_error={"code": -32601, "message": "permission handler unavailable"},
        )
        session_id = self.handshake(client)
        result = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Führe aus"}]},
        )
        self.assertEqual(result["stopReason"], "end_turn")
        methods = [r["method"] for r in client.requests]
        self.assertEqual(methods.count("session/request_permission"), 2)
        self.assertNotIn("terminal/create", methods)
        self.assertNotIn("fs/write_text_file", methods)
        tool_messages = [m for m in stub.requests[1]["messages"] if m["role"] == "tool"]
        self.assertEqual([m["content"] for m in tool_messages], [
            "The user denied this command.",
            "The user denied this write.",
        ])

    def test_list_dir_uses_option_terminator(self):
        stub, client = self.start(
            [
                assistant(tool_calls=[tool_call("c12", "list_dir", {"path": "-weird"})]),
                assistant("Fertig."),
            ]
        )
        session_id = self.handshake(client)
        result = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Liste -weird"}]},
        )
        self.assertEqual(result["stopReason"], "end_turn")
        create = next(r for r in client.requests if r["method"] == "terminal/create")
        self.assertEqual(create["params"]["command"], "ls")
        self.assertEqual(create["params"]["args"], ["-la", "--", "-weird"])

    def test_thinking_loop_is_bounded(self):
        endless = [
            assistant(tool_calls=[tool_call("c" + str(i), "list_dir", {"path": "."})])
            for i in range(6)
        ]
        stub, client = self.start(endless, extra_args=["--max-steps", "2"])
        session_id = self.handshake(client)
        result = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "loop"}]},
        )
        self.assertEqual(result["stopReason"], "max_turn_requests")
        self.assertEqual(len(stub.requests), 2)

    def test_gate_503_becomes_a_readable_answer(self):
        refusal = {
            "error": {"type": "power_budget", "message": "stale power signal"},
            "extra": "A diagnostic field before the power decision. " * 20,
            "power": {
                "allowed": False,
                "tier": "idle",
                "reason": "no production, battery below floor",
                "retry_after_s": 300,
                "surplus_w": -220.0,
            },
        }
        stub, client = self.start([(503, {"retry-after": "42"}, refusal)])
        session_id = self.handshake(client)
        result = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Hi"}]},
        )
        self.assertEqual(result["stopReason"], "end_turn")
        chunks = client.drain_notifications(0.5)
        text = json.dumps(chunks)
        self.assertIn("no production, battery below floor", text)
        self.assertIn("-220.0", text)
        self.assertIn("42", text)

    def test_gate_429_returns_structured_retry_guidance(self):
        refusal = {
            "error": {"type": "capacity", "message": "all local slots busy"},
            "power": {
                "allowed": False,
                "reason": "local capacity busy",
                "retry_after_s": 19,
            },
        }
        stub, client = self.start([
            (429, {"Retry-After": "12"}, refusal),
            (429, {}, refusal),
        ])
        session_id = self.handshake(client)
        r1 = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Hi"}]},
        )
        self.assertEqual(r1["stopReason"], "end_turn")
        text1 = json.dumps(client.drain_notifications(0.5))
        self.assertIn("Powergate paused the local request", text1)
        self.assertIn("local capacity busy", text1)
        self.assertIn("Retry in 12 s", text1)
        self.assertNotIn("HTTP 429", text1)

        r2 = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Hi again"}]},
        )
        self.assertEqual(r2["stopReason"], "end_turn")
        text2 = json.dumps(client.drain_notifications(0.5))
        self.assertIn("Retry in 19 s", text2)

    def test_true_sse_streaming_emits_incremental_chunks_and_tool_calls(self):
        stream = sse_reply([
            sse_delta(content="Hallo "),
            sse_delta(content="aus "),
            sse_delta(content="dem Stream."),
            sse_delta(finish_reason="stop"),
        ])
        tool_stream = sse_reply([
            sse_delta(tool_calls=[{
                "index": 0, "id": "call_s1", "type": "function",
                "function": {"name": "read_file", "arguments": '{"path":'},
            }]),
            sse_delta(tool_calls=[{
                "index": 0,
                "function": {"arguments": '"notes.txt"}'},
            }]),
            sse_delta(finish_reason="tool_calls"),
        ])
        final_stream = sse_reply([
            sse_delta(content="Gelesen."),
            sse_delta(finish_reason="stop"),
        ])
        stub, client = self.start([stream, tool_stream, final_stream])
        session_id = self.handshake(client)

        res1 = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Stream bitte"}]},
        )
        self.assertEqual(res1["stopReason"], "end_turn")
        self.assertTrue(stub.requests[0]["stream"])
        chunks = [
            n["params"]["update"]["content"]["text"]
            for n in client.drain_notifications(0.5)
            if n["params"]["update"].get("sessionUpdate") == "agent_message_chunk"
        ]
        self.assertEqual(chunks, ["Hallo ", "aus ", "dem Stream."])

        res2 = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Lies notes.txt"}]},
        )
        self.assertEqual(res2["stopReason"], "end_turn")
        reads = [r for r in client.requests if r["method"] == "fs/read_text_file"]
        self.assertEqual(len(reads), 1)
        self.assertEqual(reads[0]["params"]["path"], "notes.txt")
        chunks2 = [
            n["params"]["update"]["content"]["text"]
            for n in client.drain_notifications(0.5)
            if n["params"]["update"].get("sessionUpdate") == "agent_message_chunk"
        ]
        self.assertEqual(chunks2, ["Gelesen."])

    def test_malformed_sse_chunk_fails_closed_without_committing_turn(self):
        bad_stream = sse_reply([
            sse_delta(content="Teil "),
            "data: {not-valid-json\n\n",
        ], done=False)
        stub, client = self.start([bad_stream, assistant("Nachfolgeantwort.")])
        session_id = self.handshake(client)
        res = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Kaputter Chunk"}]},
        )
        self.assertEqual(res["stopReason"], "end_turn")
        text = json.dumps(client.drain_notifications(0.5))
        self.assertIn("malformed SSE chunk", text)

        res2 = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Frische Frage"}]},
        )
        self.assertEqual(res2["stopReason"], "end_turn")
        self.assertNotIn("Kaputter Chunk", json.dumps(stub.requests[1]["messages"]))

    def test_mid_stream_drop_fails_closed_without_committing_turn(self):
        dropped_stream = sse_reply([
            sse_delta(content="Unvollständig "),
        ], done=False, drop=True)
        stub, client = self.start([dropped_stream, assistant("Erholt.")])
        session_id = self.handshake(client)
        res = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Abbruchtest"}]},
        )
        self.assertEqual(res["stopReason"], "end_turn")
        text = json.dumps(client.drain_notifications(0.5))
        self.assertIn("ended unexpectedly", text)

        res2 = client.send_request(
            "session/prompt",
            {"sessionId": session_id, "prompt": [{"type": "text", "text": "Danach"}]},
        )
        self.assertEqual(res2["stopReason"], "end_turn")
        self.assertNotIn("Abbruchtest", json.dumps(stub.requests[1]["messages"]))

    def test_parse_sse_stream_unit_bounds_and_errors(self):
        import io

        oversized = io.BytesIO(b"data: " + b"x" * (bridge.MAX_SSE_LINE_BYTES + 16) + b"\n")
        with self.assertRaisesRegex(bridge.ModelError, "SSE line exceeded size limit"):
            bridge._parse_sse_stream(oversized)

        in_band_err = io.BytesIO(b'data: {"error": {"message": "backend fault"}}\n\n')
        with self.assertRaisesRegex(bridge.ModelError, "backend fault"):
            bridge._parse_sse_stream(in_band_err)

        empty_drop = io.BytesIO(b"")
        with self.assertRaisesRegex(bridge.ModelError, "ended unexpectedly"):
            bridge._parse_sse_stream(empty_drop)

        refusal_429 = bridge.gate_refusal('{"error":{"message":"busy","retry_after_s":7}}', " 15 ")
        self.assertEqual(refusal_429.retry_after, "15")
        refusal_fallback = bridge.gate_refusal('{"error":{"message":"busy","retry_after_s":7}}', "invalid")
        self.assertEqual(refusal_fallback.retry_after, "7")

    def test_dead_endpoint_says_how_to_start_it(self):
        with socket.socket() as probe:
            probe.bind(("127.0.0.1", 0))
            port = probe.getsockname()[1]
        result = subprocess.run(
            [sys.executable, BRIDGE, "--self-test",
             "--connect-attempts", "1",
             "--base-url", "http://127.0.0.1:%d/v1" % port],
            capture_output=True, text=True, timeout=60,
        )
        self.assertEqual(result.returncode, 1)
        self.assertIn("is not reachable", result.stderr)
        self.assertIn("make setup", result.stderr)
        self.assertIn("bash install.sh", result.stderr)

    def test_reset_does_not_cold_wake_gate_or_on_demand_proxy(self):
        from http.server import BaseHTTPRequestHandler, HTTPServer
        seen_paths = []
        health_payload = {"status": "ok", "on_demand": True, "backend_running": False}

        class ProbeHandler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def do_GET(self):
                seen_paths.append(self.path)
                body = json.dumps(health_payload).encode() if self.path == "/healthz" else b"{}"
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        srv = HTTPServer(("127.0.0.1", 0), ProbeHandler)
        t = threading.Thread(target=srv.serve_forever, daemon=True)
        t.start()
        self.addCleanup(lambda: (srv.shutdown(), srv.server_close(), t.join(timeout=2)))
        client = bridge.ModelClient(f"http://127.0.0.1:{srv.server_address[1]}/v1", "fleet")

        # Cold on-demand proxy must not receive GET /reset.
        self.assertFalse(client.reset())
        self.assertEqual(seen_paths, ["/healthz"])

        # Powergate (/healthz includes mode) must not receive GET /reset.
        seen_paths.clear()
        health_payload.clear()
        health_payload.update({"status": "ok", "mode": "on", "image": False})
        self.assertFalse(client.reset())
        self.assertEqual(seen_paths, ["/healthz"])

        # Warm direct non-gate backend may receive GET /reset.
        seen_paths.clear()
        health_payload.clear()
        health_payload.update({"status": "ok"})
        self.assertTrue(client.reset())
        self.assertEqual(seen_paths, ["/healthz", "/reset"])


if __name__ == "__main__":
    unittest.main()
