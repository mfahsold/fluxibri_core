"""Versioned local control protocol over a Unix domain socket.

Wire format: one JSON object per line. Audio uses its own binary socket.
"""

from __future__ import annotations

import json
import logging
import os
from pathlib import Path
import queue
import select
import socket
import socketserver
import struct
from typing import Any, Dict, Optional

from .service import SessionService

PROTOCOL_VERSION = 1
log = logging.getLogger("fluxibri.api")


class ApiError(Exception):
    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code = code
        self.message = message


class ControlServer(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    daemon_threads = True
    allow_reuse_addr = True
    # One household has several local clients at once (TUI, menu bar, voice
    # runtime, doctor, a resumed session): the socketserver default backlog of
    # 5 refused connections under an 8-thread load test.
    request_queue_size = 64

    def __init__(self, path: Path, service: SessionService):
        self.service = service
        self.socket_path = Path(path)
        self.socket_path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        super().__init__(str(path), ControlHandler)
        os.chmod(path, 0o600)


class ControlHandler(socketserver.StreamRequestHandler):
    def handle(self) -> None:
        while True:
            try:
                line = self.rfile.readline()
            except (ConnectionError, OSError):
                return
            if not line:
                return
            request_id: Any = None
            try:
                request = json.loads(line)
                if not isinstance(request, dict):
                    raise ApiError("bad_request", "request must be an object")
                request_id = request.get("id")
                method = request.get("method")
                params = request.get("params") or {}
                if not isinstance(method, str) or not isinstance(params, dict):
                    raise ApiError("bad_request", "method and params are required")
                if method not in ("system.hello", "system.capabilities"):
                    peer_uid = self._peer_uid()
                    if peer_uid is not None and peer_uid != os.getuid():
                        raise ApiError("forbidden", "control socket requires the owning user")
                if method == "session.subscribe":
                    self._reply(request_id, {"subscribed": True})
                    self._stream(params)
                    return
                if method == "session.attach":
                    result, error = self._attach(params)
                    self._reply(request_id, result if not error else error,
                                ok=error is None)
                    if error is None:
                        self._wait_for_detach(str(params.get("session_id", "")))
                    return
                result = self._dispatch(method, params)
                self._reply(request_id, result)
            except ApiError as error:
                self._reply(request_id, {"code": error.code, "message": error.message}, ok=False)
            except (KeyError, ValueError, TypeError) as error:
                self._reply(request_id, {"code": "bad_request", "message": str(error)}, ok=False)
            except (ConnectionError, OSError):
                return
            except Exception as error:
                log.exception("control request failed")
                self._reply(request_id, {"code": "internal_error", "message": str(error)}, ok=False)

    def _peer_uid(self) -> Optional[int]:
        try:
            if hasattr(socket, "SO_PEERCRED"):
                credentials = self.connection.getsockopt(
                    socket.SOL_SOCKET, socket.SO_PEERCRED, 256)
                if len(credentials) < 8:
                    raise ApiError("forbidden", "could not verify control-socket peer")
                return struct.unpack_from("ii", credentials)[1]
            if hasattr(socket, "LOCAL_PEERCRED"):
                # Darwin's LOCAL_PEERCRED is an xucred: version (uint32),
                # effective uid (uid_t), then supplementary groups. It is
                # queried at SOL_LOCAL, not SOL_SOCKET, and is not Linux's
                # pid/uid/gid SO_PEERCRED tuple.
                credentials = self.connection.getsockopt(
                    getattr(socket, "SOL_LOCAL", 0), socket.LOCAL_PEERCRED, 256)
                if len(credentials) < 8:
                    raise ApiError("forbidden", "could not verify control-socket peer")
                version = struct.unpack_from("I", credentials)[0]
                if version != 0:  # XUCRED_VERSION
                    raise ApiError("forbidden", "unsupported control-socket credentials")
                return struct.unpack_from("I", credentials, 4)[0]
        except ApiError:
            raise
        except (OSError, struct.error) as error:
            if hasattr(socket, "SO_PEERCRED") or hasattr(socket, "LOCAL_PEERCRED"):
                raise ApiError("forbidden", "could not verify control-socket peer") from error
            return None
        return None

    def _reply(self, request_id: Any, result: Any, ok: bool = True) -> None:
        payload = {"id": request_id, "ok": ok}
        payload["result" if ok else "error"] = result
        try:
            self.wfile.write(json.dumps(payload, ensure_ascii=False).encode("utf-8") + b"\n")
            self.wfile.flush()
        except (ConnectionError, OSError):
            return

    def _dispatch(self, method: str, params: Dict[str, Any]) -> Any:
        service = self.server.service  # type: ignore[attr-defined]
        if method == "system.hello":
            return {"protocol": PROTOCOL_VERSION, "service": "fluxibri-sessiond",
                    "pid": os.getpid(),
                    "capabilities": ["voice", "sessions", "profiles", "events", "diagnostics"]}
        if method == "system.capabilities":
            return {"voice": True, "text": False, "tasks": False,
                    "audio": True, "events": True, "text_work": True}
        if method == "config.effective":
            return service.effective_config(params.get("profile"))
        if method == "config.reload":
            service.reload_config()
            return {"reloaded": True}
        if method == "status.get":
            profile = service.effective_config(params.get("profile"))
            from .power import PowerClient
            power = PowerClient(str(profile["runtime"].get("gate_url", "")))
            return {"sessions": service.list_sessions(), "power": power.status()}
        if method == "session.create":
            return service.create_session(kind=str(params.get("kind", "voice")),
                                          profile=params.get("profile"),
                                          overrides=params.get("overrides") or {})
        if method == "session.start":
            return service.start(str(params["session_id"]))
        if method == "session.renew":
            return service.renew(str(params["session_id"]))
        if method == "session.activity":
            return service.set_activity(str(params["session_id"]), str(params["activity"]))
        if method == "session.transcript":
            return service.update_transcript(str(params["session_id"]),
                                             str(params.get("transcript", "")),
                                             str(params.get("turn", "")))
        if method == "session.answer":
            return service.update_answer(str(params["session_id"]),
                                         str(params.get("answer", "")),
                                         str(params.get("turn", "")))
        if method == "session.end":
            return service.end(str(params["session_id"]))
        if method == "session.get":
            return service.get(str(params["session_id"]))
        if method == "session.history":
            return service.history(str(params["session_id"]))
        if method == "session.work_checkpoint":
            work = service.update_work_checkpoint(str(params["session_id"]),
                                                  str(params.get("turn", "")),
                                                  params.get("checkpoint"))
            return {"work": work}
        if method == "session.work_recall":
            return service.recall_work(str(params["session_id"]), str(params.get("turn", "")),
                                       str(params.get("topic") or ""), params.get("candidate_ids"))
        if method == "session.work_release":
            service.release_work(str(params["session_id"]), str(params.get("turn", "")))
            return {}
        if method == "session.list":
            return {"sessions": service.list_sessions()}
        if method == "diagnostics.run":
            return {"sessions": service.list_sessions(),
                    "power": self._dispatch("status.get", {}).get("power")}
        raise ApiError("method_not_found", "unknown method %s" % method)

    def _attach(self, params: Dict[str, Any]):
        service = self.server.service  # type: ignore[attr-defined]
        session_id = str(params.get("session_id", ""))
        try:
            service.attach(session_id)
            return {"attached": True}, None
        except (KeyError, ValueError) as error:
            return None, {"code": "attach_failed", "message": str(error)}

    def _wait_for_detach(self, session_id: str) -> None:
        service = self.server.service  # type: ignore[attr-defined]
        try:
            while self.rfile.read(1):
                pass
        except (ConnectionError, OSError):
            pass
        finally:
            try:
                service.detach(session_id)
            except KeyError:
                pass

    def _stream(self, params: Dict[str, Any]) -> None:
        service = self.server.service  # type: ignore[attr-defined]
        token, stream = service.events.subscribe()
        session_id = params.get("session_id")
        try:
            while True:
                try:
                    event = stream.get(timeout=0.5)
                except queue.Empty:
                    readable, _, _ = select.select([self.connection], [], [], 0)
                    if readable and not self.connection.recv(1, socket.MSG_PEEK):
                        return
                    continue
                if session_id and event["data"].get("id") != session_id \
                        and event["data"].get("session_id") != session_id:
                    continue
                self.wfile.write(json.dumps(event, ensure_ascii=False).encode("utf-8") + b"\n")
                self.wfile.flush()
        except (ConnectionError, OSError, BrokenPipeError):
            pass
        finally:
            service.events.unsubscribe(token)


class ControlClient:
    """Small synchronous client used by CLI, TUI and tests."""

    def __init__(self, path: Path, timeout: float = 5.0):
        self.path = Path(path)
        self.timeout = timeout

    def call(self, method: str, **params: Any) -> Any:
        request = {"id": 1, "method": method, "params": params}
        with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
            client.settimeout(self.timeout)
            client.connect(str(self.path))
            client.sendall(json.dumps(request).encode("utf-8") + b"\n")
            data = b""
            while not data.endswith(b"\n"):
                chunk = client.recv(65536)
                if not chunk:
                    raise ConnectionError("session service closed the connection")
                data += chunk
        response = json.loads(data)
        if not response.get("ok"):
            error = response.get("error") or {}
            raise ApiError(error.get("code", "request_failed"),
                           error.get("message", "request failed"))
        return response.get("result")

    def attach(self, session_id: str):
        return _AttachedSession(self.path, session_id, self.timeout)

    def subscribe(self, session_id: Optional[str] = None):
        client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        client.settimeout(self.timeout)
        client.connect(str(self.path))
        request = {"id": 1, "method": "session.subscribe",
                   "params": {"session_id": session_id} if session_id else {}}
        client.sendall(json.dumps(request).encode("utf-8") + b"\n")
        stream = client.makefile("rb")
        ack = json.loads(stream.readline())
        if not ack.get("ok"):
            stream.close()
            client.close()
            raise ConnectionError("subscription failed")
        client.settimeout(None)
        try:
            for line in stream:
                yield json.loads(line)
        finally:
            stream.close()
            client.close()


class _AttachedSession:
    def __init__(self, path: Path, session_id: str, timeout: float):
        self.path = Path(path)
        self.session_id = session_id
        self.timeout = timeout
        self.socket = None

    def __enter__(self):
        client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        client.settimeout(self.timeout)
        client.connect(str(self.path))
        request = {"id": 1, "method": "session.attach",
                   "params": {"session_id": self.session_id}}
        client.sendall(json.dumps(request).encode("utf-8") + b"\n")
        stream = client.makefile("rb")
        try:
            response = json.loads(stream.readline())
        finally:
            stream.close()
        if not response.get("ok"):
            client.close()
            error = response.get("error") or {}
            raise ApiError(error.get("code", "attach_failed"),
                           error.get("message", "session attach failed"))
        client.settimeout(None)
        self.socket = client
        return self

    def __exit__(self, exc_type, exc_value, traceback):
        if self.socket is not None:
            self.socket.close()
            self.socket = None


def serve(path: Path, service: SessionService) -> None:
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    if path.exists():
        probe = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        try:
            probe.connect(str(path))
        except OSError:
            try:
                path.unlink()
            except FileNotFoundError:
                pass
        else:
            raise RuntimeError("session service already listens on %s" % path)
        finally:
            probe.close()
    server = ControlServer(path, service)
    os.chmod(path, 0o600)
    try:
        server.serve_forever(poll_interval=0.2)
    finally:
        server.server_close()
        try:
            path.unlink()
        except FileNotFoundError:
            pass
        service.shutdown()
