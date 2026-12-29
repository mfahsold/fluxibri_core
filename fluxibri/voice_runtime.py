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
from typing import Any, Dict, List, Mapping, Optional

from .config import DEFAULT_TURN_DETECTOR, DEFAULT_VOICE_MODEL, TURN_DETECTORS


def voice_turn_settings(profile: Mapping[str, Any]) -> tuple[str, str, bool]:
    """Extract normalized ``(turn_detector, turn_model_dir, aec)`` from a profile snapshot."""
    voice_cfg = profile.get("voice") if isinstance(profile, Mapping) else {}
    audio_cfg = profile.get("audio") if isinstance(profile, Mapping) else {}
    raw_detector = str((voice_cfg or {}).get("turn_detector", DEFAULT_TURN_DETECTOR) or "").strip()
    turn_detector = raw_detector if raw_detector in TURN_DETECTORS else DEFAULT_TURN_DETECTOR
    turn_model_dir = str((voice_cfg or {}).get("turn_model_dir", "") or "").strip()
    audio_aec = bool((audio_cfg or {}).get("aec") is True)
    return turn_detector, turn_model_dir, audio_aec


def voice_turn_env(profile: Mapping[str, Any]) -> Dict[str, str]:
    """Environment variables shared by the voice server and native Swift client."""
    turn_detector, turn_model_dir, audio_aec = voice_turn_settings(profile)
    return {
        "FLUXIBRI_TURN_DETECTOR": turn_detector,
        "FLUXIBRI_TURN_MODEL_DIR": turn_model_dir,
        "FLUXIBRI_AUDIO_AEC": "1" if audio_aec else "0",
    }


def voice_server_turn_args(profile: Mapping[str, Any]) -> List[str]:
    """CLI flags passed to ``python -m voice.fluxibri_voice``."""
    turn_detector, turn_model_dir, _audio_aec = voice_turn_settings(profile)
    args = ["--turn-detector", turn_detector]
    if turn_model_dir:
        args.extend(["--turn-model-dir", turn_model_dir])
    return args


def voice_client_turn_args(profile: Mapping[str, Any]) -> List[str]:
    """Opt-in turn-detection and AEC flags for the native Swift voice CLI."""
    turn_detector, _turn_model_dir, audio_aec = voice_turn_settings(profile)
    args: List[str] = []
    if turn_detector != DEFAULT_TURN_DETECTOR:
        args.extend(["--turn-detector", turn_detector])
    if audio_aec:
        args.append("--aec")
    return args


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
        self._log_handle = None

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
        env.update(voice_turn_env(self.profile))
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
        try:
            self.process = subprocess.Popen(
                [interpreter, "-u", "-m", "voice.fluxibri_voice", *voice_server_turn_args(self.profile)],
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
        except BaseException:
            self.stop()
            raise

    def is_alive(self) -> bool:
        """The daemon owns and monitors the persistent voice-server process."""
        return self.process is not None and self.process.poll() is None

    def return_code(self) -> Optional[int]:
        return self.process.poll() if self.process is not None else None

    def stop(self) -> None:
        process, self.process = self.process, None
        if process is not None and process.poll() is None:
            pid = getattr(process, "pid", None)
            if isinstance(pid, int) and pid > 0:
                try:
                    os.killpg(pid, signal.SIGTERM)
                except (ProcessLookupError, PermissionError, OSError):
                    process.terminate()
            else:
                process.terminate()
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                if isinstance(pid, int) and pid > 0:
                    try:
                        os.killpg(pid, signal.SIGKILL)
                    except (ProcessLookupError, PermissionError, OSError):
                        process.kill()
                else:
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
