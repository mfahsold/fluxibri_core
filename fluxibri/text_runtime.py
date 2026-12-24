"""Run the shared Ask harness for a local session API client."""

from __future__ import annotations

import codecs
import json
import os
from pathlib import Path
import select
import signal
import subprocess
import sys
import tempfile
import threading
from typing import Optional

from .presentation import strip_live_events
from .ui_strings import t


class AskDisconnected(ConnectionError):
    """The requesting client disconnected before the final Ask reply."""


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
        self._children: set[subprocess.Popen] = set()
        self._closing = False

    def ask(self, question, gate_url, *, progress, disconnected, resume="", context_session="",
            memory_only=False):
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
            with self._lock:
                if disconnected():
                    raise AskDisconnected()
                if self._closing:
                    raise ConnectionError("session service closed")
                process = subprocess.Popen(
                    command, cwd=self.root, env={**os.environ, **self.environment},
                    stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                    stderr=subprocess.STDOUT, start_new_session=True,
                )
                self._children.add(process)
            try:
                with process.stdout as stream:
                    with process.stdin as prompt:
                        prompt.write(question.encode("utf-8"))
                    output = self._read(stream.fileno(), progress, disconnected)
                exit_code, metadata = read_ask_receipt(receipt, process.wait())
                return {"exit_code": exit_code, "output": output, "receipt": metadata}
            finally:
                self._stop(process)
                with self._lock:
                    self._children.discard(process)

    def _read(self, descriptor, progress, disconnected):
        decoder = codecs.getincrementaldecoder("utf-8")(errors="replace")
        output = ""
        while not self._closing:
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

    @staticmethod
    def _stop(process):
        if process.poll() is not None:
            return
        try:
            os.killpg(process.pid, signal.SIGTERM)
            process.wait(timeout=2)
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
            children = tuple(self._children)
        for process in children:
            self._stop(process)
