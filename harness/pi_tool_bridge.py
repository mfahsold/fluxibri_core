"""Private Unix-socket bridge for Pi tools implemented by the voice runtime."""

from __future__ import annotations

import json
import os
from pathlib import Path
import socket
import tempfile
import threading
from typing import Callable, Optional


from fluxibri.tool_catalog import ALLOWED_TOOLS, FLUXIBRI_TOOL_NAMES as TOOL_NAMES


MAX_REQUEST = 128 * 1024
MAX_RESPONSE = 1024 * 1024
DEFAULT_TOOL_TIMEOUT_S = 60.0
# macOS sockaddr_un.sun_path holds 104 bytes including the trailing NUL (108 on
# Linux). Keep socket directories well below that ceiling even when TMPDIR
# points into a deep per-user or sandbox hierarchy.
MAX_UNIX_SOCKET_BYTES = 103
_SHORT_TMP_THRESHOLD = 48


def short_socket_root() -> Optional[str]:
    """Return a short temp root when default TMPDIR risks exceeding sun_path."""
    default_tmp = tempfile.gettempdir()
    if len(default_tmp.encode("utf-8")) <= _SHORT_TMP_THRESHOLD:
        return None
    if os.name == "posix" and Path("/tmp").is_dir():
        return "/tmp"
    return None


def make_socket_dir(prefix: str = "flx-") -> Path:
    """Create a 0700 temporary directory guaranteed short enough for AF_UNIX."""
    path = Path(tempfile.mkdtemp(prefix=prefix, dir=short_socket_root()))
    os.chmod(path, 0o700)
    return path


class PiToolBridge:
    def __init__(self, path: Path, call: Callable[[str, dict, str, bool], str]):
        self.path = Path(path)
        self.call = call
        self.listener: Optional[socket.socket] = None
        self.thread: Optional[threading.Thread] = None
        self.closed = threading.Event()

    def start(self) -> None:
        raw_path = str(self.path)
        if len(raw_path.encode("utf-8")) > MAX_UNIX_SOCKET_BYTES:
            raise OSError(
                "AF_UNIX socket path exceeds %d-byte sun_path limit: %s"
                % (MAX_UNIX_SOCKET_BYTES, raw_path)
            )
        self.path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
        try:
            self.path.unlink()
        except FileNotFoundError:
            pass
        listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        listener.bind(raw_path)
        os.chmod(self.path, 0o600)
        listener.listen(8)
        listener.settimeout(0.5)
        self.listener = listener
        self.thread = threading.Thread(target=self._serve, daemon=True,
                                       name="fluxibri-pi-tools")
        self.thread.start()

    @staticmethod
    def _read_line(conn: socket.socket) -> bytes:
        data = bytearray()
        while len(data) <= MAX_REQUEST:
            chunk = conn.recv(min(4096, MAX_REQUEST + 1 - len(data)))
            if not chunk:
                raise ValueError("tool request ended before the line delimiter")
            data.extend(chunk)
            if b"\n" in chunk:
                return bytes(data).split(b"\n", 1)[0]
        raise ValueError("tool request exceeds size limit")

    def _serve(self) -> None:
        while not self.closed.is_set():
            listener = self.listener
            if listener is None:
                return
            try:
                conn, _ = listener.accept()
            except socket.timeout:
                continue
            except OSError:
                return
            threading.Thread(target=self._handle, args=(conn,), daemon=True,
                             name="fluxibri-pi-tool-call").start()

    def _handle(self, conn: socket.socket) -> None:
        with conn:
            try:
                conn.settimeout(DEFAULT_TOOL_TIMEOUT_S)
                payload = json.loads(self._read_line(conn).decode("utf-8"))
                if not isinstance(payload, dict):
                    raise ValueError("tool request must be an object")
                name = str(payload.get("name", ""))
                args = payload.get("args", {})
                heard = str(payload.get("heard", ""))[:4000]
                private_context = payload.get("private_context", False)
                if name not in ALLOWED_TOOLS:
                    raise ValueError("tool is not allowed")
                if not isinstance(args, dict):
                    raise ValueError("tool arguments must be an object")
                if type(private_context) is not bool:
                    raise ValueError("private context flag must be a boolean")
                result = self.call(name, args, heard, private_context)
                text = str(result)
                from fluxibri.i18n import is_tool_error, wrap_tool_error
                response = {"result": text,
                            "is_error": is_tool_error(text)}
            except Exception as error:
                from fluxibri.i18n import wrap_tool_error
                response = {"result": wrap_tool_error(error),
                            "is_error": True}
            try:
                encoded = json.dumps(response, ensure_ascii=False).encode("utf-8")
                if len(encoded) > MAX_RESPONSE:
                    encoded = b'{"result":"werkzeug-fehler: tool result exceeds size limit","is_error":true}'
                conn.sendall(encoded + b"\n")
            except OSError:
                pass

    def close(self) -> None:
        if self.closed.is_set():
            return
        self.closed.set()
        listener, self.listener = self.listener, None
        if listener is not None:
            try:
                listener.close()
            except OSError:
                pass
        thread, self.thread = self.thread, None
        if thread is not None and thread.is_alive():
            thread.join(timeout=1.0)
        try:
            self.path.unlink()
        except FileNotFoundError:
            pass
