"""Voice runtime adapter: process boundary to the speech implementation.

The session service owns the session and its lease.  The runtime owns one
conversation with an audio endpoint.  It is started per session so a crash or
a stale lease cannot leak into the next conversation.
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import time
from typing import Optional

from .config import DEFAULT_VOICE_MODEL


def default_voice_log_path(root: Path) -> Path:
    override = os.environ.get("FLUXIBRI_VOICE_LOG", "").strip()
    if override:
        return Path(override).expanduser()
    if sys.platform == "darwin":
        mac_logs = Path.home() / "Library" / "Logs"
        if mac_logs.is_dir():
            return mac_logs / "fluxibri-voice.log"
    return Path(root) / "voice" / "voice-server.log"


class VoiceRuntime:
    def __init__(self, root: Path, socket_path: Path, profile: dict, grant_id: str = ""):
        self.root = Path(root)
        self.socket_path = Path(socket_path)
        self.profile = profile
        self.session_id = str(profile.get("session_id", ""))
        self.grant_id = grant_id
        self.process: Optional[subprocess.Popen] = None

    def start(self, timeout: float = 20.0) -> None:
        try:
            self.socket_path.unlink()
        except FileNotFoundError:
            pass
        env = dict(os.environ)
        env["PYTHONPATH"] = str(self.root) + (
            os.pathsep + env["PYTHONPATH"] if env.get("PYTHONPATH") else "")
        env["CHAIN_SOCKET"] = str(self.socket_path)
        runtime_config = self.profile.get("runtime", {})
        from .network import voice_runtime
        runtime_config = voice_runtime(runtime_config, str(runtime_config.get("gate_url", "")))
        env["GATE_URL"] = str(runtime_config.get("gate_url", ""))
        env["ASR_URL"] = str(runtime_config.get("asr_url", ""))
        env["TTS_URL"] = str(runtime_config.get("tts_url", ""))
        env["CHAIN_TTS_PROFILES"] = json.dumps(runtime_config.get("tts_profiles", {}))
        env["CHAT_URL"] = str(runtime_config.get("chat_url", ""))
        env["CHAIN_MODEL"] = str(runtime_config.get("model", DEFAULT_VOICE_MODEL))
        # Freeze the search door into this session's snapshot. Always set,
        # even empty: an empty value means "no door" and must not fall back to
        # a config file that changed after the session started.
        env["FLUXIBRI_SEARXNG_URL"] = str(runtime_config.get("searxng_url", ""))
        if "document_converter" in runtime_config:
            env["FLUXIBRI_DOCUMENT_CONVERTER"] = runtime_config["document_converter"]
        env["CHAIN_VOICE"] = str(self.profile["voice"].get("name", "DE-F"))
        env["CHAIN_ASR"] = str(self.profile["voice"].get("asr", "auto"))
        env["CHAIN_PERSONA"] = str(self.profile.get("persona", "default"))
        i18n_cfg = self.profile.get("i18n")
        if isinstance(i18n_cfg, dict):
            if i18n_cfg.get("ui"):
                env.setdefault("FLUXIBRI_UI_LOCALE", str(i18n_cfg["ui"]))
            if i18n_cfg.get("household"):
                env.setdefault("FLUXIBRI_HOUSEHOLD_LOCALE", str(i18n_cfg["household"]))
        env["FLUXIBRI_LOG_LEVEL"] = str(
            self.profile.get("logging", {}).get("level", "INFO"))
        if env["FLUXIBRI_LOG_LEVEL"] == "DEBUG":
            env["FLUXIBRI_DEBUG"] = "1"
        env["FLUXIBRI_SESSION_ID"] = self.session_id
        env["FLUXIBRI_STATE_DIR"] = str(self.profile.get("state_dir", ""))
        env["FLUXIBRI_SINGLE_SESSION"] = "1"
        env["FLUXIBRI_CONTROL_SOCKET"] = str(self.profile.get("control_socket", ""))
        env.setdefault("FLUXIBRI_LOG_JSON", str(self.root / "voice" / "voice-server.jsonl"))
        env.setdefault("FLUXIBRI_CLIENT_LOG", str(self.root / "voice" / "voice-client.jsonl"))
        # The session service owns acquire, renewal and release.  The voice
        # runtime receives the lease ID only as session identity metadata.
        env["CHAIN_EXTERNAL_GRANT_ID"] = self.grant_id
        env["CHAIN_EXTERNAL_GRANT_SECONDS"] = str(self.profile.get("grant_seconds", 0))
        log = default_voice_log_path(self.root)
        log.parent.mkdir(parents=True, exist_ok=True)
        self._log_handle = open(log, "ab", buffering=0)
        voice_python = self.root / "voice" / ".venv" / "bin" / "python"
        interpreter = str(voice_python) if voice_python.is_file() else sys.executable
        self.process = subprocess.Popen(
            [interpreter, "-u", "-m", "voice.fluxibri_voice"],
            cwd=str(self.root), env=env,
            stdout=self._log_handle, stderr=subprocess.STDOUT,
            start_new_session=True,
        )
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if self.process.poll() is not None:
                raise RuntimeError("voice runtime exited with %s" % self.process.returncode)
            if self.socket_path.exists():
                return
            time.sleep(0.05)
        raise TimeoutError("voice runtime did not open its audio socket")

    def is_alive(self) -> bool:
        """The daemon owns and monitors the persistent voice-server process."""
        return self.process is not None and self.process.poll() is None

    def return_code(self) -> Optional[int]:
        return self.process.poll() if self.process is not None else None

    def stop(self) -> None:
        process, self.process = self.process, None
        if process is not None and process.poll() is None:
            try:
                os.killpg(process.pid, signal.SIGTERM)
            except (ProcessLookupError, PermissionError):
                process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except (ProcessLookupError, PermissionError):
                    process.kill()
                process.wait(timeout=5)
        try:
            self.socket_path.unlink()
        except FileNotFoundError:
            pass
        handle = getattr(self, "_log_handle", None)
        if handle is not None:
            handle.close()
            self._log_handle = None
