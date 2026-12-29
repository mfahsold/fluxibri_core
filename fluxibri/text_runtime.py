"""Run the shared Ask harness for a local session API client."""

from __future__ import annotations

import codecs
from collections import deque
from dataclasses import dataclass, field
import json
import os
from pathlib import Path
import select
import signal
import subprocess
import sys
import tempfile
import threading
from typing import Dict, Optional

from .presentation import strip_live_events
from .ui_strings import t


class AskDisconnected(ConnectionError):
    """The requesting client disconnected before the final Ask reply."""


@dataclass
class _ActiveAsk:
    process: subprocess.Popen
    session_id: str = ""
    request_id: str = ""
    cancelled: threading.Event = field(default_factory=threading.Event)
    stop_lock: threading.Lock = field(default_factory=threading.Lock)


def read_ask_receipt(path: Path, exit_code: int) -> tuple[int, dict]:
    try:
        receipt = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(receipt, dict):
            raise ValueError("Ask receipt must be an object")
    except (OSError, ValueError):
        return exit_code or 1, {
            "error": t("ask.result_receipt_failed"), "error_type": "result_receipt_unavailable",
        }
    return exit_code, receipt


def _cancelled_result(output: str = "") -> dict:
    return {
        "exit_code": 130,
        "cancelled": True,
        "output": strip_live_events(output) if output else "",
        "receipt": {
            "cancelled": True,
            "error": "Request cancelled.",
            "error_type": "cancelled",
        },
    }


class TextRuntime:
    def __init__(self, root: Path, socket_path: Path, state_dir: Path,
                 config_path: Optional[Path]):
        self.root = root
        self.environment = {
            "FLUXIBRI_SESSION_SOCKET": str(socket_path),
            "FLUXIBRI_STATE_DIR": str(state_dir),
            "FLUXIBRI_ASK_LIVE_EVENTS": "1",
        }
        if config_path is not None:
            self.environment["FLUXIBRI_CONFIG"] = str(config_path)
        self._lock = threading.Lock()
        self._active: Dict[int, _ActiveAsk] = {}
        self._next_token = 0
        self._pre_cancelled: deque[str] = deque(maxlen=64)
        self._closing = False

    def is_session_active(self, session_id: str) -> bool:
        if not session_id:
            return False
        with self._lock:
            return any(
                entry.session_id == session_id and entry.process.poll() is None
                for entry in self._active.values()
            )

    def ask(self, question, gate_url, *, progress, disconnected, resume="", context_session="",
            memory_only=False, request_id=""):
        with tempfile.TemporaryDirectory(prefix="fluxibri-text-") as directory:
            receipt = Path(directory) / "result.json"
            command = [sys.executable, "-u", str(self.root / "harness" / "ask.py"),
                       "--url", gate_url, "--progress", "--record-conversation", "--answer-previews",
                       "--result-receipt", str(receipt)]
            command += ["--resume", resume] if resume else ["--question-stdin"]
            if context_session:
                command += ["--context-session", context_session]
            if memory_only:
                command.append("--memory-only")
            clean_request_id = str(request_id or "").strip()
            with self._lock:
                if disconnected():
                    raise AskDisconnected()
                if self._closing:
                    raise ConnectionError("session service closed")
                if clean_request_id and clean_request_id in self._pre_cancelled:
                    self._pre_cancelled.remove(clean_request_id)
                    return _cancelled_result()
                process = subprocess.Popen(
                    command, cwd=self.root, env={**os.environ, **self.environment},
                    stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                    stderr=subprocess.STDOUT, start_new_session=True,
                )
                self._next_token += 1
                token = self._next_token
                active = _ActiveAsk(
                    process=process,
                    session_id=str(context_session or "").strip(),
                    request_id=clean_request_id,
                )
                self._active[token] = active
            try:
                with process.stdout as stream:
                    try:
                        with process.stdin as prompt:
                            prompt.write(question.encode("utf-8"))
                    except BrokenPipeError:
                        pass
                    output = self._read(stream.fileno(), progress, disconnected, active.cancelled)
                if active.cancelled.is_set():
                    self._stop_entry(active)
                    return _cancelled_result(output)
                exit_code, metadata = read_ask_receipt(receipt, process.wait())
                if active.cancelled.is_set():
                    return _cancelled_result(output)
                return {"exit_code": exit_code, "output": output, "receipt": metadata}
            finally:
                self._stop_entry(active)
                with self._lock:
                    self._active.pop(token, None)

    def cancel(self, *, session_id: str = "", request_id: str = "",
               kill_timeout: float = 2.0) -> dict:
        """Idempotently cancel matching in-flight Ask subprocess group(s)."""
        clean_req = str(request_id or "").strip()
        clean_sid = str(session_id or "").strip()
        with self._lock:
            targets = []
            for entry in self._active.values():
                if entry.process.poll() is not None:
                    continue
                if clean_req:
                    if entry.request_id != clean_req:
                        continue
                elif clean_sid:
                    if entry.session_id != clean_sid:
                        continue
                entry.cancelled.set()
                targets.append(entry)
            if not targets and clean_req and clean_req not in self._pre_cancelled:
                self._pre_cancelled.append(clean_req)
        stopped = 0
        for entry in targets:
            if self._stop_entry(entry, timeout=kill_timeout):
                stopped += 1
        return {"ok": True, "cancelled": stopped > 0}

    def _read(self, descriptor, progress, disconnected, cancelled: threading.Event):
        decoder = codecs.getincrementaldecoder("utf-8")(errors="replace")
        output = ""
        while not self._closing:
            if cancelled.is_set():
                return strip_live_events(output)
            if disconnected():
                raise AskDisconnected()
            if not select.select([descriptor], [], [], 0.2)[0]:
                continue
            data = os.read(descriptor, 8192)
            chunk = decoder.decode(data, final=not data)
            if chunk:
                progress(chunk)
                output = (output + chunk)[-65536:]
            if not data:
                return strip_live_events(output)
        raise ConnectionError("session service closed")

    @classmethod
    def _stop_entry(cls, entry: _ActiveAsk, *, timeout: float = 2.0) -> bool:
        with entry.stop_lock:
            if entry.process.poll() is not None:
                return False
            cls._stop(entry.process, timeout=timeout)
            return True

    @staticmethod
    def _stop(process, *, timeout: float = 2.0):
        if process.poll() is not None:
            return
        try:
            os.killpg(process.pid, signal.SIGTERM)
            process.wait(timeout=timeout)
        except ProcessLookupError:
            process.wait()
        except subprocess.TimeoutExpired:
            try:
                os.killpg(process.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            process.wait()

    def close(self):
        with self._lock:
            self._closing = True
            entries = tuple(self._active.values())
        for entry in entries:
            entry.cancelled.set()
            self._stop_entry(entry)
