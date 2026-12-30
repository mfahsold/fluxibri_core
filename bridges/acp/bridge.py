#!/usr/bin/env python3
"""Agent Client Protocol (ACP) bridge for a local Fluxibri model behind the gate.

DeepAI Code speaks ACP over stdio to every provider that uses the acpRegistry
driver. This script is such an agent: it receives prompts, runs a small tool
loop against the configured Powergate's OpenAI-compatible endpoint, and
reports progress back as ACP session updates.

Standard library only, so it can be pointed at directly as the provider's
local command. All diagnostics go to stderr; stdout carries JSON-RPC only.
"""

from __future__ import annotations

import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import sys
import threading
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[2]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from fluxibri.api import ApiError, ControlClient
from fluxibri.config import default_gate_url, default_socket
from fluxibri.gate_http import local_opener
from fluxibri.memory_capsule import verify_capsule_integrity
from fluxibri.task_profile import plan_turn

DEFAULT_CAPSULE_CARRIER_BUDGET = 300

PROTOCOL_VERSION = 1
MAX_TOOL_RESULT_CHARS = 20000
DEFAULT_MAX_STEPS = 12
DEFAULT_MAX_TOKENS = 512
DEFAULT_CONTEXT_CHARS = 24000
DEFAULT_CONNECT_ATTEMPTS = 3
CONNECT_RETRY_SECONDS = 2.0
MAX_GATE_ERROR_BYTES = 16 * 1024
MAX_SSE_LINE_BYTES = 256 * 1024
MAX_RESPONSE_BYTES = 4 * 1024 * 1024

UNREACHABLE_HINT = (
    "Start the local Powergate with 'make setup' or 'bash install.sh' "
    "in the Fluxibri checkout."
)

SYSTEM_PROMPT = (
    "You are a careful coding assistant working directly in the user's "
    "workspace through a small tool set: read_file, write_file, list_dir and "
    "run_command. Read before you write. Keep changes minimal and explain "
    "briefly what you did. Paths may be absolute or relative to the session "
    "working directory. Use run_command for searches and tests. If a tool "
    "fails, report the failure instead of guessing."
)

TOOLS = [
    {
        "type": "function",
        "function": {
            "name": "read_file",
            "description": "Read a UTF-8 text file from the workspace.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string", "description": "File path."},
                    "start_line": {"type": "integer", "description": "1-based first line."},
                    "max_lines": {"type": "integer", "description": "Maximum number of lines."},
                },
                "required": ["path"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "write_file",
            "description": "Write a UTF-8 text file, creating or replacing it.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string", "description": "File path."},
                    "content": {"type": "string", "description": "Complete new content."},
                },
                "required": ["path", "content"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "list_dir",
            "description": "List the entries of a directory.",
            "parameters": {
                "type": "object",
                "properties": {
                    "path": {"type": "string", "description": "Directory path, defaults to ."},
                },
                "required": [],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "run_command",
            "description": "Run a shell command in the workspace and return its output.",
            "parameters": {
                "type": "object",
                "properties": {
                    "command": {"type": "string", "description": "Command line passed to sh -c."},
                    "cwd": {"type": "string", "description": "Optional working directory."},
                },
                "required": ["command"],
            },
        },
    },
]


def log(message):
    sys.stderr.write("[fluxibri-acp] " + message + "\n")
    sys.stderr.flush()


def derive_project_id(cwd):
    """Deterministic project scope ID: ``sha256(realpath(cwd))[:12]``."""
    resolved = os.path.realpath(str(cwd or os.getcwd()))
    return hashlib.sha256(resolved.encode("utf-8")).hexdigest()[:12]


def fetch_project_carrier(cwd, *, socket_path=None,
                          carrier_budget_tokens=DEFAULT_CAPSULE_CARRIER_BUDGET,
                          timeout=1.5):
    """Fetch a verified project-scoped Carrier from sessiond (``include_private=False``).

    Fails safely to ``("", "")`` when sessiond is unreachable, disabled, or
    returns an invalid capsule so ACP sessions continue on base ``SYSTEM_PROMPT``.
    """
    if os.environ.get("FLUXIBRI_NO_MEMORY", "").strip() == "1":
        return "", ""
    sock = Path(socket_path).expanduser() if socket_path else default_socket()
    project_id = derive_project_id(cwd)
    try:
        capsule = ControlClient(sock, timeout=timeout).call(
            "capsule.get",
            scope=f"project:{project_id}",
            include_private=False,
            carrier_budget_tokens=int(carrier_budget_tokens),
            residual_budget_tokens=0,
        )
    except (ApiError, OSError, ConnectionError):
        return "", ""
    if not isinstance(capsule, dict) or not verify_capsule_integrity(capsule):
        log("ignoring project capsule that failed integrity verification")
        return "", ""
    carrier_text = str(capsule.get("carrier_text") or "") if capsule.get("carrier_fact_ids") else ""
    return carrier_text, str(capsule.get("capsule_rev") or "")


class RpcError(Exception):
    def __init__(self, code, message, data=None):
        super().__init__(message)
        self.code = code
        self.message = message
        self.data = data


class Connection:
    """Newline-delimited JSON-RPC 2.0 over two file objects."""

    def __init__(self, reader, writer):
        self._reader = reader
        self._writer = writer
        self._write_lock = threading.Lock()
        self._id_lock = threading.Lock()
        self._next_id = 0
        self._waiters = {}
        self._waiters_lock = threading.Lock()
        self.handlers = {}
        self.prepare_handlers = {}
        self.notification_handler = None
        self.closed = threading.Event()

    def send(self, payload):
        data = json.dumps(payload, ensure_ascii=False)
        with self._write_lock:
            self._writer.write(data + "\n")
            self._writer.flush()

    def notify(self, method, params):
        self.send({"jsonrpc": "2.0", "method": method, "params": params})

    def request(self, method, params, timeout=None):
        with self._id_lock:
            self._next_id += 1
            request_id = self._next_id
        waiter = {"event": threading.Event(), "message": None}
        with self._waiters_lock:
            self._waiters[request_id] = waiter
        try:
            self.send({"jsonrpc": "2.0", "id": request_id, "method": method, "params": params})
            if not waiter["event"].wait(timeout):
                raise RpcError(-32001, "client did not answer " + method + " in time")
            message = waiter["message"]
        finally:
            with self._waiters_lock:
                self._waiters.pop(request_id, None)
        if message is None:
            raise RpcError(-32001, "client closed the connection")
        if "error" in message:
            error = message["error"] or {}
            raise RpcError(error.get("code", -32603), error.get("message", "client error"))
        return message.get("result")

    def serve_forever(self):
        while not self.closed.is_set():
            line = self._reader.readline()
            if not line:
                self.closed.set()
                break
            line = line.strip()
            if not line:
                continue
            try:
                message = json.loads(line)
            except ValueError:
                log("dropping malformed line")
                continue
            if not isinstance(message, dict) or message.get("jsonrpc") != "2.0":
                self._respond_error(None, -32600, "invalid JSON-RPC message")
                continue
            if "method" not in message:
                self._resolve(message)
            elif "id" in message and message["id"] is not None:
                request_id = message["id"]
                method = message.get("method")
                params = message.get("params", {})
                if type(request_id) not in (int, str) or not isinstance(method, str):
                    self._respond_error(None, -32600, "invalid JSON-RPC request")
                    continue
                if not isinstance(params, dict):
                    self._respond_error(request_id, -32602, "params must be an object")
                    continue
                prepare = self.prepare_handlers.get(method)
                try:
                    work = prepare(request_id, params) if prepare else None
                except RpcError as error:
                    self._respond_error(request_id, error.code, error.message, error.data)
                    continue
                threading.Thread(target=self._dispatch, args=(message, work), daemon=True).start()
            elif self.notification_handler is not None:
                params = message.get("params", {})
                if isinstance(params, dict):
                    self.notification_handler(message.get("method"), params)

    def _resolve(self, message):
        if type(message.get("id")) not in (int, str):
            return
        with self._waiters_lock:
            waiter = self._waiters.get(message.get("id"))
        if waiter is None:
            return
        waiter["message"] = message
        waiter["event"].set()

    def _dispatch(self, message, work=None):
        method = message["method"]
        params = message.get("params") or {}
        handler = self.handlers.get(method)
        if handler is None and work is None:
            self._respond_error(message["id"], -32601, "method not found: " + method)
            return
        try:
            result = work() if work is not None else handler(params)
        except RpcError as error:
            self._respond_error(message["id"], error.code, error.message, error.data)
        except Exception as error:  # noqa: BLE001 - report, never crash the agent
            log("handler for " + method + " failed: " + repr(error))
            self._respond_error(message["id"], -32603, str(error))
        else:
            self.send({"jsonrpc": "2.0", "id": message["id"], "result": result})

    def _respond_error(self, request_id, code, message, data=None):
        error = {"code": code, "message": message}
        if data is not None:
            error["data"] = data
        self.send({"jsonrpc": "2.0", "id": request_id, "error": error})

class ModelError(Exception):
    pass


class ModelUnavailable(ModelError):
    """The gate declined to dispatch the request."""

    def __init__(self, message, retry_after=None):
        super().__init__(message)
        self.retry_after = retry_after


def gate_refusal(detail, retry_after):
    """Read the gate's reason and retry delay from one bounded response."""
    try:
        payload = json.loads(detail)
    except ValueError:
        payload = {}
    if not isinstance(payload, dict):
        payload = {}
    power = payload.get("power")
    error = payload.get("error")
    power = power if isinstance(power, dict) else {}
    error = error if isinstance(error, dict) else {}
    reason = next((value.strip() for value in (power.get("reason"), error.get("message"))
                   if isinstance(value, str) and value.strip()), "local admission is unavailable")
    surplus = power.get("surplus_w")
    if type(surplus) in (int, float):
        reason = "%s (%s W surplus)" % (reason, surplus)
    cleaned_retry = retry_after.strip() if isinstance(retry_after, str) else ""
    if cleaned_retry and cleaned_retry.isascii() and cleaned_retry.isdigit() and int(cleaned_retry) > 0:
        resolved_retry = cleaned_retry
    else:
        seconds = power.get("retry_after_s")
        if type(seconds) is not int or seconds <= 0:
            seconds = error.get("retry_after_s")
        resolved_retry = str(seconds) if type(seconds) is int and seconds > 0 else None
    return ModelUnavailable(reason, resolved_retry)


def _parse_json_response(response, *, on_delta=None, cancel=None):
    """Read one bounded non-SSE JSON chat completion response."""
    raw = response.read(MAX_RESPONSE_BYTES + 1)
    if len(raw) > MAX_RESPONSE_BYTES:
        raise ModelError("model response exceeded size limit")
    try:
        payload = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, ValueError) as error:
        raise ModelError("model endpoint returned invalid JSON: " + str(error)) from error
    if not isinstance(payload, dict):
        raise ModelError("model endpoint returned invalid payload")
    choices = payload.get("choices") or []
    if not choices or not isinstance(choices[0], dict):
        raise ModelError("model endpoint returned no choices")
    choice = choices[0]
    message = choice.get("message") or {}
    if not isinstance(message, dict):
        raise ModelError("model endpoint returned invalid message")
    content = message.get("content") or ""
    if not isinstance(content, str):
        content = str(content)
    if content and on_delta is not None and not (cancel is not None and cancel.is_set()):
        on_delta(content)
    return {
        "content": content,
        "tool_calls": message.get("tool_calls") or [],
        "finish_reason": choice.get("finish_reason") or "stop",
    }


def _parse_sse_stream(response, *, on_delta=None, cancel=None):
    """Parse bounded OpenAI SSE chat completion chunks incrementally."""
    content_parts = []
    tool_calls_by_index = {}
    finish_reason = None
    total_bytes = 0
    done = False
    saw_event = False

    while True:
        if cancel is not None and cancel.is_set():
            return {"content": "".join(content_parts), "tool_calls": [], "finish_reason": "cancelled"}
        raw_line = response.readline(MAX_SSE_LINE_BYTES + 1)
        if not raw_line:
            break
        if len(raw_line) > MAX_SSE_LINE_BYTES:
            raise ModelError("model SSE line exceeded size limit")
        total_bytes += len(raw_line)
        if total_bytes > MAX_RESPONSE_BYTES:
            raise ModelError("model stream exceeded size limit")
        line = raw_line.rstrip(b"\r\n")
        if not line or line.startswith(b":"):
            continue
        if not line.startswith(b"data:"):
            continue
        data_bytes = line[5:].strip()
        if not data_bytes:
            continue
        if data_bytes == b"[DONE]":
            done = True
            break
        try:
            event = json.loads(data_bytes.decode("utf-8"))
        except (UnicodeDecodeError, ValueError) as error:
            raise ModelError("model endpoint emitted malformed SSE chunk: " + str(error)) from error
        if not isinstance(event, dict):
            raise ModelError("model endpoint emitted malformed SSE chunk")
        saw_event = True
        if event.get("error"):
            err = event["error"]
            detail = err.get("message") if isinstance(err, dict) else str(err)
            raise ModelError("model stream error: " + str(detail or "upstream error"))
        choices = event.get("choices") or []
        if not choices or not isinstance(choices[0], dict):
            continue
        choice = choices[0]
        delta = choice.get("delta")
        if not isinstance(delta, dict):
            delta = choice.get("message") if isinstance(choice.get("message"), dict) else {}
        chunk_text = delta.get("content")
        if isinstance(chunk_text, str) and chunk_text:
            content_parts.append(chunk_text)
            if on_delta is not None and not (cancel is not None and cancel.is_set()):
                on_delta(chunk_text)
        raw_calls = delta.get("tool_calls")
        if isinstance(raw_calls, list):
            for tc in raw_calls:
                if not isinstance(tc, dict):
                    continue
                idx = tc.get("index")
                tc_index = idx if type(idx) is int and idx >= 0 else len(tool_calls_by_index)
                entry = tool_calls_by_index.setdefault(
                    tc_index,
                    {"id": "", "type": "function", "function": {"name": "", "arguments": ""}},
                )
                if isinstance(tc.get("id"), str) and tc["id"]:
                    entry["id"] = tc["id"]
                if isinstance(tc.get("type"), str) and tc["type"]:
                    entry["type"] = tc["type"]
                fn = tc.get("function")
                if isinstance(fn, dict):
                    if isinstance(fn.get("name"), str) and fn["name"]:
                        entry["function"]["name"] += fn["name"]
                    if isinstance(fn.get("arguments"), str) and fn["arguments"]:
                        entry["function"]["arguments"] += fn["arguments"]
        if choice.get("finish_reason"):
            finish_reason = str(choice["finish_reason"])

    if cancel is not None and cancel.is_set():
        return {"content": "".join(content_parts), "tool_calls": [], "finish_reason": "cancelled"}
    if not done and finish_reason is None:
        raise ModelError("model stream ended unexpectedly before completion")
    if not saw_event and not done:
        raise ModelError("model stream ended unexpectedly before completion")
    tool_calls = [tool_calls_by_index[idx] for idx in sorted(tool_calls_by_index)]
    return {
        "content": "".join(content_parts),
        "tool_calls": tool_calls,
        "finish_reason": finish_reason or ("tool_calls" if tool_calls else "stop"),
    }


def _connection_refused(reason):
    """True only when the socket was refused, not when a reply timed out."""
    if isinstance(reason, ConnectionRefusedError):
        return True
    return getattr(reason, "errno", None) in (61, 111)


class ModelClient:
    def __init__(
        self,
        base_url,
        model,
        api_key="local",
        timeout=900,
        max_tokens=None,
        connect_attempts=DEFAULT_CONNECT_ATTEMPTS,
        connect_delay=CONNECT_RETRY_SECONDS,
    ):
        self.base_url = base_url.rstrip("/")
        self.model = model
        self.api_key = api_key
        self.timeout = timeout
        self.max_tokens = max_tokens
        self.connect_attempts = max(1, int(connect_attempts))
        self.connect_delay = max(0.0, float(connect_delay))
        self._opener = local_opener()

    def complete(self, messages, tools=None, *, on_delta=None, cancel=None):
        headers = {
            "content-type": "application/json",
            "accept": "text/event-stream, application/json",
            "authorization": "Bearer " + self.api_key,
        }
        model = self.model
        if model == "auto":
            question = next((message.get("content", "") for message in reversed(messages)
                             if message.get("role") == "user"), "")
            plan = plan_turn(question)
            model = plan.model or "agent"
            headers["X-Required-Tier"] = plan.floor
        body = {
            "model": model,
            "messages": messages,
            "temperature": 0.2,
            "stream": True,
        }
        if tools:
            body["tools"] = tools
            body["tool_choice"] = "auto"
        if self.max_tokens:
            body["max_tokens"] = self.max_tokens
        request = urllib.request.Request(
            self.base_url + "/chat/completions",
            data=json.dumps(body).encode("utf-8"),
            headers=headers,
            method="POST",
        )
        last_reason = None
        for attempt in range(self.connect_attempts):
            try:
                with self._opener.open(request, timeout=self.timeout) as response:
                    content_type = (response.headers.get("content-type") or "").split(";", 1)[0].strip().lower()
                    if content_type == "text/event-stream":
                        return _parse_sse_stream(response, on_delta=on_delta, cancel=cancel)
                    return _parse_json_response(response, on_delta=on_delta, cancel=cancel)
            except urllib.error.HTTPError as error:
                detail = ""
                try:
                    detail = error.read(MAX_GATE_ERROR_BYTES).decode("utf-8", "replace")
                except Exception:  # noqa: BLE001 - body is best effort
                    detail = ""
                retry_after = error.headers.get("retry-after") if error.headers else None
                if error.code in (429, 503):
                    raise gate_refusal(detail, retry_after)
                raise ModelError("model endpoint returned HTTP " + str(error.code) + ": " + detail[:400])
            except urllib.error.URLError as error:
                if not _connection_refused(error.reason):
                    raise ModelError("model endpoint unreachable: " + str(error.reason))
                last_reason = error.reason
                if attempt + 1 < self.connect_attempts:
                    time.sleep(self.connect_delay)
            except (http.client.HTTPException, OSError) as error:
                raise ModelError("model stream interrupted: " + str(error)) from error
        raise ModelError(
            "model endpoint "
            + self.base_url
            + " is not reachable ("
            + str(last_reason)
            + "). "
            + UNREACHABLE_HINT
        )

    def reset(self):
        """Ask a warm non-gate backend to forget conversation state without cold-waking workers."""
        root = self.base_url[:-3] if self.base_url.endswith("/v1") else self.base_url
        try:
            health_req = urllib.request.Request(root + "/healthz", method="GET")
            with self._opener.open(health_req, timeout=5) as resp:
                raw = resp.read(MAX_GATE_ERROR_BYTES + 1)
            if len(raw) <= MAX_GATE_ERROR_BYTES:
                info = json.loads(raw.decode("utf-8", "replace"))
                if isinstance(info, dict):
                    if "mode" in info or "image" in info:
                        return False
                    if info.get("on_demand") is True and not (
                        info.get("backend_running") is True or info.get("running") is True
                    ):
                        return False
        except urllib.error.HTTPError as error:
            try:
                error.read(MAX_GATE_ERROR_BYTES)
            except OSError:
                pass
            if error.code != 404:
                return False
        except Exception as error:  # noqa: BLE001 - reset probe is advisory
            log("reset probe failed: " + repr(error))
            return False

        request = urllib.request.Request(root + "/reset", method="GET")
        try:
            with self._opener.open(request, timeout=30) as response:
                response.read(MAX_GATE_ERROR_BYTES)
            return True
        except Exception as error:  # noqa: BLE001 - reset is advisory
            log("reset failed: " + repr(error))
            return False


class Agent:
    def __init__(self, connection, model_client, max_steps=DEFAULT_MAX_STEPS,
                 context_chars=DEFAULT_CONTEXT_CHARS,
                 reset_on_new_session=False,
                 session_socket=None):
        self.connection = connection
        self.model = model_client
        self.max_steps = max_steps
        self.context_chars = context_chars
        self.reset_on_new_session = reset_on_new_session
        self.session_socket = session_socket or os.environ.get("FLUXIBRI_SESSION_SOCKET") or None
        self.sessions = {}
        self.active_requests = {}
        self._session_lock = threading.Lock()
        self._counter = 0
        connection.handlers.update(
            {
                "initialize": self.initialize,
                "authenticate": lambda params: {},
                "session/new": self.session_new,
                "session/load": self.session_load,
                "session/set_mode": lambda params: {},
            }
        )
        connection.prepare_handlers["session/prompt"] = self.prepare_prompt
        connection.notification_handler = self.notification

    # -- protocol ---------------------------------------------------------

    def initialize(self, params):
        requested = params.get("protocolVersion", PROTOCOL_VERSION)
        return {
            "protocolVersion": min(int(requested or PROTOCOL_VERSION), PROTOCOL_VERSION),
            "agentCapabilities": {
                "loadSession": False,
                "promptCapabilities": {
                    "image": False,
                    "audio": False,
                    "embeddedContext": True,
                },
                "mcpCapabilities": {"http": False, "sse": False},
            },
            "authMethods": [],
            "agentInfo": {"name": "fluxibri-acp", "version": "0.1.0"},
        }

    def session_new(self, params):
        with self._session_lock:
            self._counter += 1
            session_id = "fluxibri-" + str(self._counter)
        cwd = params.get("cwd") or os.getcwd()
        project_id = derive_project_id(cwd)
        system_prompt = SYSTEM_PROMPT
        extra = params.get("systemPrompt")
        if isinstance(extra, str) and extra.strip():
            system_prompt = system_prompt + "\n\n" + extra.strip()
        elif isinstance(extra, dict) and isinstance(extra.get("text"), str):
            system_prompt = system_prompt + "\n\n" + extra["text"].strip()
        carrier_text, capsule_rev = fetch_project_carrier(
            cwd, socket_path=self.session_socket
        )
        if carrier_text:
            system_prompt = system_prompt + "\n\n" + carrier_text
        with self._session_lock:
            self.sessions[session_id] = {
                "cwd": cwd,
                "project_id": project_id,
                "capsule_rev": capsule_rev,
                "messages": [{"role": "system", "content": system_prompt}],
                "cancel": None,
            }
        log("session " + session_id + " opened in " + cwd)
        if self.reset_on_new_session and self.model.reset():
            log("backend conversation cleared for " + session_id)
        return {"sessionId": session_id}

    def session_load(self, params):
        raise RpcError(-32601, "session/load is not supported")

    def notification(self, method, params):
        with self._session_lock:
            cancel = None
            if method == "session/cancel" and isinstance(params.get("sessionId"), str):
                session = self.sessions.get(params["sessionId"])
                cancel = session and session["cancel"]
            elif method == "$/cancel_request":
                request_id = params.get("requestId", params.get("id"))
                if type(request_id) in (str, int):
                    cancel = self.active_requests.get(request_id)
            if cancel is not None:
                cancel.set()

    # -- prompt turn ------------------------------------------------------

    def prepare_prompt(self, request_id, params):
        """Claim a turn before the stdio loop reads a subsequent cancellation."""
        session_id = params.get("sessionId")
        if not isinstance(session_id, str) or not isinstance(params.get("prompt"), list):
            raise RpcError(-32602, "expected a session ID and prompt blocks")
        user_text = self._prompt_text(params.get("prompt") or [])
        if not user_text.strip():
            raise RpcError(-32602, "empty prompt")
        with self._session_lock:
            session = self.sessions.get(session_id)
            if session is None:
                raise RpcError(-32602, "unknown session")
            if session["cancel"] is not None or request_id in self.active_requests:
                raise RpcError(-32000, "a prompt is already running")
            cancel = threading.Event()
            session["cancel"] = cancel
            self.active_requests[request_id] = cancel
        return lambda: self.session_prompt(request_id, session_id, session, user_text, cancel)

    def session_prompt(self, request_id, session_id, session, user_text, cancel):
        turn = {**session, "messages": [*session["messages"], {"role": "user", "content": user_text}]}
        self._trim(turn["messages"])
        try:
            try:
                stopped = self._run_turn(session_id, turn, cancel)
            except ModelUnavailable as error:
                if cancel.is_set():
                    return {"stopReason": "cancelled"}
                hint = "Powergate paused the local request: " + str(error) + "."
                if error.retry_after:
                    hint += " Retry in " + str(error.retry_after) + " s."
                self._chunk(session_id, hint)
                return {"stopReason": "end_turn"}
            except ModelError as error:
                if cancel.is_set():
                    return {"stopReason": "cancelled"}
                self._chunk(session_id, "Model endpoint unavailable: " + str(error))
                return {"stopReason": "end_turn"}
            with self._session_lock:
                if stopped == "cancelled" or cancel.is_set():
                    return {"stopReason": "cancelled"}
                session["messages"] = turn["messages"]
            return {"stopReason": stopped}
        finally:
            with self._session_lock:
                session["cancel"] = None
                self.active_requests.pop(request_id, None)

    def _prompt_text(self, blocks):
        parts = []
        for block in blocks:
            if not isinstance(block, dict):
                continue
            kind = block.get("type")
            if kind == "text":
                parts.append(str(block.get("text", "")))
            elif kind == "resource_link":
                parts.append("[file] " + str(block.get("uri") or block.get("name") or ""))
            elif kind == "resource":
                resource = block.get("resource") or {}
                if isinstance(resource, dict) and isinstance(resource.get("text"), str):
                    parts.append(resource["text"])
        return "\n\n".join(part for part in parts if part)

    def _run_turn(self, session_id, session, cancel):
        messages = session["messages"]
        for step in range(self.max_steps):
            if cancel.is_set():
                return "cancelled"
            streamed = False

            def emit_delta(delta):
                nonlocal streamed
                if delta and not cancel.is_set():
                    streamed = True
                    self._chunk(session_id, delta)

            reply = self.model.complete(
                messages, tools=TOOLS, on_delta=emit_delta, cancel=cancel
            )
            if cancel.is_set():
                return "cancelled"
            content = reply["content"]
            tool_calls = self._normalise_tool_calls(reply["tool_calls"])
            if content and not streamed:
                self._chunk(session_id, content)
            assistant_message = {"role": "assistant", "content": content}
            if tool_calls:
                assistant_message["tool_calls"] = tool_calls
            messages.append(assistant_message)
            if not tool_calls:
                if reply["finish_reason"] == "length":
                    return "max_tokens"
                return "end_turn"
            for call in tool_calls:
                if cancel.is_set():
                    return "cancelled"
                result = self._run_tool(session_id, session, call)
                messages.append(
                    {
                        "role": "tool",
                        "tool_call_id": call.get("id"),
                        "content": result[:MAX_TOOL_RESULT_CHARS],
                    }
                )
            self._trim(messages)
        self._chunk(session_id, "Step limit reached (" + str(self.max_steps) + ").")
        return "max_turn_requests"

    def _trim(self, messages):
        """Evict the oldest completed turns, keeping tool replies with their calls."""
        sizes = [len(str(message.get("content") or "")) + sum(
            len(str((call.get("function") or {}).get("arguments") or ""))
            for call in message.get("tool_calls", ())) for message in messages]
        total, keep = sum(sizes), 1
        for index, message in enumerate(messages[2:], 2):
            if total <= self.context_chars:
                break
            if message["role"] == "user":
                total -= sum(sizes[keep:index])
                keep = index
        del messages[1:keep]

    def _normalise_tool_calls(self, raw):
        calls = []
        for call in raw:
            function = call.get("function") or {}
            arguments = function.get("arguments")
            if isinstance(arguments, str):
                try:
                    parsed = json.loads(arguments) if arguments.strip() else {}
                except ValueError:
                    parsed = {}
            elif isinstance(arguments, dict):
                parsed = arguments
            else:
                parsed = {}
            calls.append(
                {
                    "id": call.get("id") or "call-" + str(len(calls)),
                    "type": "function",
                    "function": {
                        "name": function.get("name") or "",
                        "arguments": json.dumps(parsed, ensure_ascii=False),
                    },
                }
            )
        return calls

    def _chunk(self, session_id, text):
        if not text:
            return
        self.connection.notify(
            "session/update",
            {
                "sessionId": session_id,
                "update": {
                    "sessionUpdate": "agent_message_chunk",
                    "content": {"type": "text", "text": text},
                },
            },
        )

    # -- tools ------------------------------------------------------------

    def _run_tool(self, session_id, session, call):
        function = call.get("function") or {}
        name = function.get("name") or ""
        try:
            arguments = json.loads(function.get("arguments") or "{}")
        except ValueError:
            arguments = {}
        if not isinstance(arguments, dict):
            arguments = {}
        tool_id = call.get("id") or "call"
        kind = {
            "read_file": "read",
            "list_dir": "read",
            "write_file": "edit",
            "run_command": "execute",
        }.get(name, "other")
        self._tool_event(session_id, tool_id, name, arguments, kind, "in_progress")
        try:
            if name == "read_file":
                result = self._read_file(session_id, arguments)
            elif name == "write_file":
                result = self._write_file(session_id, arguments, tool_id, name)
            elif name == "list_dir":
                result = self._terminal_call(
                    session_id, session, "ls", ["-la", "--", str(arguments.get("path") or ".")]
                )
            elif name == "run_command":
                command = str(arguments.get("command") or "")
                if not command:
                    raise RpcError(-32602, "command is required")
                allowed = self._permission(
                    session_id, tool_id, "Run: " + command[:120], "execute"
                )
                if not allowed:
                    result = "The user denied this command."
                else:
                    result = self._terminal_call(
                        session_id,
                        session,
                        "sh",
                        ["-c", command],
                        cwd=arguments.get("cwd"),
                    )
            else:
                raise RpcError(-32601, "unknown tool: " + name)
        except RpcError as error:
            result = "error: " + error.message
            self._tool_event(session_id, tool_id, name, arguments, kind, "failed")
        except Exception as error:  # noqa: BLE001 - surface tool failures to the model
            result = "error: " + repr(error)
            self._tool_event(session_id, tool_id, name, arguments, kind, "failed")
        else:
            self._tool_event(session_id, tool_id, name, arguments, kind, "completed")
        return result

    def _tool_event(self, session_id, tool_id, name, arguments, kind, status):
        if status == "in_progress":
            update = {
                "sessionUpdate": "tool_call",
                "toolCallId": tool_id,
                "title": name,
                "kind": kind,
                "status": "in_progress",
                "rawInput": arguments,
            }
        else:
            update = {
                "sessionUpdate": "tool_call_update",
                "toolCallId": tool_id,
                "status": status,
            }
        self.connection.notify("session/update", {"sessionId": session_id, "update": update})

    def _read_file(self, session_id, arguments):
        path = str(arguments.get("path") or "")
        if not path:
            raise RpcError(-32602, "path is required")
        params = {"sessionId": session_id, "path": path}
        if arguments.get("start_line"):
            params["line"] = int(arguments["start_line"])
        if arguments.get("max_lines"):
            params["limit"] = int(arguments["max_lines"])
        result = self.connection.request("fs/read_text_file", params) or {}
        return str(result.get("content") or "")

    def _write_file(self, session_id, arguments, tool_id, name):
        path = str(arguments.get("path") or "")
        content = str(arguments.get("content") or "")
        if not path:
            raise RpcError(-32602, "path is required")
        allowed = self._permission(session_id, tool_id, "Write " + path, "edit")
        if not allowed:
            return "The user denied this write."
        self.connection.request(
            "fs/write_text_file",
            {"sessionId": session_id, "path": path, "content": content},
        )
        return "wrote " + str(len(content)) + " bytes to " + path

    def _permission(self, session_id, tool_id, title, kind):
        options = [
            {"optionId": "allow", "name": "Allow once", "kind": "allow_once"},
            {"optionId": "reject", "name": "Reject", "kind": "reject_once"},
        ]
        try:
            response = self.connection.request(
                "session/request_permission",
                {
                    "sessionId": session_id,
                    "toolCall": {"toolCallId": tool_id, "title": title, "kind": kind},
                    "options": options,
                },
            )
        except RpcError as error:
            log("permission request failed, denying: " + error.message)
            return False
        except Exception as error:  # noqa: BLE001 - permission boundary must fail closed
            log("permission request failed, denying: " + repr(error))
            return False
        if not isinstance(response, dict):
            return False
        outcome = response.get("outcome")
        if not isinstance(outcome, dict) or outcome.get("outcome") != "selected":
            return False
        return outcome.get("optionId") == "allow"

    def _terminal_call(self, session_id, session, command, args, cwd=None):
        created = self.connection.request(
            "terminal/create",
            {
                "sessionId": session_id,
                "command": command,
                "args": args,
                "cwd": cwd or session.get("cwd"),
                "outputByteLimit": 200000,
            },
        ) or {}
        terminal_id = created.get("terminalId")
        if not terminal_id:
            raise RpcError(-32603, "client did not return a terminal id")
        try:
            exit_info = self.connection.request(
                "terminal/wait_for_exit",
                {"sessionId": session_id, "terminalId": terminal_id},
                timeout=1800,
            ) or {}
            output = self.connection.request(
                "terminal/output",
                {"sessionId": session_id, "terminalId": terminal_id},
            ) or {}
            text = str(output.get("output") or "")
            exit_code = exit_info.get("exitCode")
            if exit_info.get("signal"):
                text += "\n[signal " + str(exit_info["signal"]) + "]"
            elif exit_code not in (None, 0):
                text += "\n[exit " + str(exit_code) + "]"
            return text
        finally:
            try:
                self.connection.request(
                    "terminal/release",
                    {"sessionId": session_id, "terminalId": terminal_id},
                    timeout=30,
                )
            except RpcError:
                pass


def _acp_env(suffix: str, *fallbacks: str) -> str:
    """Read ``FLUXIBRI_ACP_<suffix>`` with silent fallback to legacy ``BONSAI_<suffix>``."""
    for key in ("FLUXIBRI_ACP_" + suffix, "BONSAI_" + suffix, *fallbacks):
        value = os.environ.get(key)
        if value is not None and value != "":
            return value
    return ""


def parse_args(argv):
    parser = argparse.ArgumentParser(
        description="ACP agent that forwards prompts to a local Fluxibri model."
    )
    parser.add_argument(
        "--base-url",
        default=_acp_env("BASE_URL", "POWERGATE_BASE_URL")
        or default_gate_url() + "/v1",
        help="OpenAI-compatible Powergate endpoint; do not point at a worker.",
    )
    parser.add_argument(
        "--model",
        default=_acp_env("MODEL") or "auto",
        help="Model alias sent to the endpoint, or auto for task-based selection.",
    )
    parser.add_argument(
        "--api-key",
        default=os.environ.get("POWERGATE_API_KEY") or "local",
        help="Bearer token for the endpoint.",
    )
    parser.add_argument(
        "--max-steps",
        type=int,
        default=int(_acp_env("MAX_STEPS") or DEFAULT_MAX_STEPS),
        help="Tool loop budget per prompt turn.",
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=float(_acp_env("TIMEOUT") or 900),
        help="Seconds to wait for one model response.",
    )
    parser.add_argument(
        "--max-tokens",
        type=int,
        default=int(_acp_env("MAX_TOKENS") or DEFAULT_MAX_TOKENS),
        help="Token budget for one model reply.",
    )
    parser.add_argument(
        "--context-chars",
        type=int,
        default=int(
            _acp_env("CONTEXT_CHARS") or DEFAULT_CONTEXT_CHARS
        ),
        help="Character budget for the running conversation; lower it for "
             "prefill-bound backends.",
    )
    parser.add_argument(
        "--reset-on-new-session",
        action="store_true",
        default=_acp_env("RESET_ON_NEW_SESSION").lower()
        in ("1", "true", "yes"),
        help="Clear the backend conversation when a new ACP session opens.",
    )
    parser.add_argument(
        "--connect-attempts",
        type=int,
        default=int(
            _acp_env("CONNECT_ATTEMPTS") or DEFAULT_CONNECT_ATTEMPTS
        ),
        help="How often to retry while the endpoint refuses connections.",
    )
    parser.add_argument(
        "--session-socket",
        default=_acp_env("SESSION_SOCKET") or os.environ.get("FLUXIBRI_SESSION_SOCKET", ""),
        help="Optional sessiond Unix socket path for project-scoped Context Capsule binding.",
    )
    parser.add_argument(
        "--self-test",
        action="store_true",
        help="Ask the endpoint for a one-word answer and exit.",
    )
    parser.add_argument(
        "--check",
        action="store_true",
        help="Print the resolved endpoint and budgets, then exit.",
    )
    arguments, _unknown = parser.parse_known_args(argv)
    return arguments


def check(arguments):
    """Validate the bridge's own configuration before a session starts."""
    problems = []
    parsed = urllib.parse.urlparse(arguments.base_url)
    if parsed.scheme not in ("http", "https") or not parsed.netloc:
        problems.append("--base-url must be an http(s) URL, got %r" % arguments.base_url)
    if arguments.max_tokens < 1:
        problems.append("--max-tokens must be >= 1")
    if arguments.connect_attempts < 1:
        problems.append("--connect-attempts must be >= 1")
    if arguments.max_steps < 1:
        problems.append("--max-steps must be >= 1")
    if arguments.timeout <= 0:
        problems.append("--timeout must be > 0")
    if problems:
        sys.stderr.write("configuration is not valid:\n")
        for problem in problems:
            sys.stderr.write("  - " + problem + "\n")
        return 2
    sys.stdout.write(
        "acp bridge config ok\n"
        "  endpoint        %s\n"
        "  model           %s\n"
        "  max tokens      %d\n"
        "  max steps       %d\n"
        "  timeout         %gs\n"
        "  connect tries   %d (every %gs)\n"
        % (arguments.base_url, arguments.model, arguments.max_tokens,
           arguments.max_steps, arguments.timeout, arguments.connect_attempts,
           CONNECT_RETRY_SECONDS)
    )
    return 0


def main(argv=None):
    arguments = parse_args(sys.argv[1:] if argv is None else argv)
    if arguments.check:
        return check(arguments)
    client = ModelClient(
        arguments.base_url,
        arguments.model,
        arguments.api_key,
        arguments.timeout,
        max_tokens=arguments.max_tokens,
        connect_attempts=arguments.connect_attempts,
    )
    if arguments.self_test:
        try:
            reply = client.complete(
                [{"role": "user", "content": "Reply with the single word: ok"}]
            )
        except ModelError as error:
            sys.stderr.write("self-test failed: " + str(error) + "\n")
            return 1
        sys.stdout.write(reply["content"].strip() + "\n")
        return 0
    connection = Connection(sys.stdin, sys.stdout)
    Agent(connection, client, max_steps=arguments.max_steps,
          context_chars=arguments.context_chars,
          reset_on_new_session=arguments.reset_on_new_session,
          session_socket=arguments.session_socket or None)
    log("ready: " + arguments.base_url + " model=" + arguments.model)
    connection.serve_forever()
    return 0


if __name__ == "__main__":
    sys.exit(main())
