"""Small, optional Pi RPC adapter for Fluxibri harnesses.

Each process gets an isolated, private Pi agent directory. The model provider
always points at Powergate and carries an explicit job-class header. Retries
are disabled here because only Powergate knows when another model request is
allowed.
"""

from __future__ import annotations

from collections import deque
from base64 import b64encode
import json
import os
from pathlib import Path
import queue
import re
import selectors
import shutil
import subprocess
import tempfile
import threading
import time
from typing import Any, Callable, Iterable, Mapping, Optional, Tuple
import uuid

from fluxibri.gate_http import (
    normalize_gate_url,
    parse_surplus_header,
    parse_warm_header,
)
from fluxibri.gate_retry import retry_action
from fluxibri.model_output import TOOL_PROTOCOL_PATTERN, has_tool_protocol
from fluxibri.search_core import NO_READ_SOURCE, SEARCH_PREVIEWS_SEPARATOR
from fluxibri.tool_catalog import (
    PREPARATION_TOOLS,
    PRIVATE_RESULT_TOOLS,
    REPEAT_SAFE_TOOLS,
    WEB_READ_TOOLS,
)

try:
    from harness.turn_budget import (
        DEFAULT_CONSERVATIVE_CONTEXT_WINDOW,
        DEFAULT_KEEP_RECENT_TOOL_RESULTS,
        DEFAULT_PRUNE_TRIGGER_RATIO,
        PruneStats,
        TurnBudget,
        format_turn_meter,
        prune_stale_tool_outputs_with_stats,
    )
except ImportError:  # pragma: no cover - direct harness/ import path
    from turn_budget import (  # type: ignore[no-redef]
        DEFAULT_CONSERVATIVE_CONTEXT_WINDOW,
        DEFAULT_KEEP_RECENT_TOOL_RESULTS,
        DEFAULT_PRUNE_TRIGGER_RATIO,
        PruneStats,
        TurnBudget,
        format_turn_meter,
        prune_stale_tool_outputs_with_stats,
    )


ROOT = Path(__file__).resolve().parents[1]
DEFAULT_PI = "pi"
JOB_CLASSES = {"interactive", "background"}
# A deep grant (see harness/memory_depth.py) buys this many tool rounds;
# an interactive turn may work through three even on an ordinary grant.
INTERACTIVE_TOOL_ROUNDS = 3
DEEP_TOOL_ROUNDS = 4
DEEP_TOKENS = 1024


def prune_pi_messages(
    messages: Iterable[Any],
    *,
    context_window: Any = DEFAULT_CONSERVATIVE_CONTEXT_WINDOW,
    trigger_ratio: float = DEFAULT_PRUNE_TRIGGER_RATIO,
    keep_recent_tool_results: int = DEFAULT_KEEP_RECENT_TOOL_RESULTS,
) -> Tuple[list[Any], PruneStats]:
    """Deterministically prune stale Pi session tool outputs using the shared budget core."""
    return prune_stale_tool_outputs_with_stats(
        messages,
        context_window=context_window,
        trigger_ratio=trigger_ratio,
        keep_recent_tool_results=keep_recent_tool_results,
        private_tools=PRIVATE_RESULT_TOOLS,
        protected_tools=REPEAT_SAFE_TOOLS,
    )


def observe_pi_turn(
    messages: Iterable[Any],
    *,
    context_window: int = DEFAULT_CONSERVATIVE_CONTEXT_WINDOW,
    tool_round: int = 0,
    max_tool_rounds: int = 0,
    headers: Optional[Mapping[str, Any]] = None,
    pruned_count: int = 0,
    saved_tokens: int = 0,
) -> Tuple[TurnBudget, str]:
    """Observe a Pi turn's KV usage, tool progress, and Powergate verdict."""
    budget = TurnBudget.observe(
        messages,
        context_window=context_window,
        tool_round=tool_round,
        max_tool_rounds=max_tool_rounds,
        headers=headers,
        pruned_count=pruned_count,
        saved_tokens=saved_tokens,
    )
    return budget, format_turn_meter(budget)


class PiError(RuntimeError):
    def __init__(self, message: str, *, status: int = 0,
                 retry_after: str = "", response: Optional[dict] = None):
        super().__init__(message)
        self.status = status
        self.retry_after = retry_after
        self.response = response or {}
        self.error_code = str(self.response.get("error_code") or "")
        self.error_type = str(
            self.response.get("error_type") or self.error_code or "")

class PiTimeout(PiError):
    """A Pi run or command did not settle before its deadline."""


class PiAborted(PiError):
    """An extension or caller stopped the Pi run."""


class PiProtocolError(PiError):
    """Pi's RPC stream cannot be reused after a transport or protocol failure."""


def _gate_base(url: str) -> str:
    value = str(url or "").strip().rstrip("/")
    for suffix in ("/chat/completions",):
        if value.endswith(suffix):
            value = value[:-len(suffix)]
    return normalize_gate_url(value) + "/v1"


def retry_pi_prompt(
    run_attempt: Callable[[float], dict],
    *,
    deadline: float,
    on_retry: Optional[Callable[[dict, PiError, float], None]] = None,
    now: Callable[[], float] = time.monotonic,
    sleep: Callable[[float], None] = time.sleep,
) -> dict:
    """Run one Pi prompt attempt with bounded transient and model-loading retries."""
    transient = 0
    loading_started: Optional[float] = None
    while True:
        remaining = deadline - now()
        if remaining <= 0:
            raise PiTimeout("prompt deadline reached")
        try:
            return run_attempt(remaining)
        except PiError as error:
            payload = {
                "error": {
                    "type": error.error_type,
                    "code": error.error_code,
                    "loading": error.error_type == "model_loading",
                }
            }
            headers = {"Retry-After": error.retry_after} if error.retry_after else {}
            action = retry_action(
                error.status,
                payload,
                headers,
                attempt=transient,
                loading_started=loading_started,
                now=now(),
            )
            if action is None:
                raise
            delay = action["delay"]
            if delay >= (deadline - now() - 1.0):
                raise
            loading_started = action["loading_started"]
            transient += 1
            if on_retry is not None:
                on_retry(action, error, delay)
            sleep(delay)


def _write_private(path: Path, text: str) -> None:
    path.write_text(text, encoding="utf-8")
    path.chmod(0o600)


class PiProfile:
    """Materialize one throwaway Pi profile without touching user settings."""

    def __init__(self, *, gate_url: str, job_class: str, model: str,
                 tools: Iterable[str] = (), extension: Optional[Path] = None,
                 system_prompt: str = "", binary: str = DEFAULT_PI,
                 runtime_dir: Optional[Path] = None,
                 tool_socket: Optional[Path] = None,
                 provider: Optional[str] = None,
                 load_fluxibri_tools: bool = True,
                 session_id: str = "",
                 session_dir: Optional[Path] = None,
                 context_window: int = DEFAULT_CONSERVATIVE_CONTEXT_WINDOW):
        if job_class not in JOB_CLASSES:
            raise ValueError("job_class must be interactive or background")
        expected_provider = "fluxibri" if job_class == "interactive" else "fluxibri-background"
        self.provider = provider or expected_provider
        self.job_class = job_class
        self.model = str(model or "agent")
        self.binary = binary
        self.context_window = (
            context_window
            if isinstance(context_window, int) and not isinstance(context_window, bool) and context_window > 0
            else DEFAULT_CONSERVATIVE_CONTEXT_WINDOW
        )
        # A durable session resumes Pi's own conversation record.  Without an
        # id the process stays ephemeral, as background tasks want.
        self.session_id = str(session_id or "")
        self.session_dir = Path(session_dir) if session_dir else None
        parent = Path(runtime_dir).expanduser() if runtime_dir else None
        if parent is not None:
            parent.mkdir(parents=True, exist_ok=True, mode=0o700)
            parent.chmod(0o700)
        self.directory = Path(tempfile.mkdtemp(prefix="fluxibri-pi-", dir=str(parent) if parent else None))
        self.directory.chmod(0o700)
        self.tool_socket = Path(tool_socket) if tool_socket else None
        self.extension = (Path(extension).resolve() if extension else
                          ROOT / "harness" / "pi" / "fluxibri-tools.ts"
                          if load_fluxibri_tools else None)
        self.system_prompt = system_prompt
        self._closed = False

        template_path = ROOT / "deploy" / "harness" / "pi" / "models.json.example"
        try:
            config = json.loads(template_path.read_text(encoding="utf-8"))
        except (OSError, ValueError) as error:
            self.close()
            raise PiError("Fluxibri Pi provider profile is unreadable: %s" % error)
        profiles = config.get("providers", {})
        selected = profiles.get(self.provider)
        if not selected or selected.get("headers", {}).get("X-Job-Class") != job_class:
            self.close()
            raise ValueError("Pi provider must explicitly declare X-Job-Class: " + job_class)
        for profile in profiles.values():
            profile["baseUrl"] = _gate_base(gate_url)
            ids = {item.get("id") for item in profile.get("models", [])}
            if self.model not in ids:
                profile.setdefault("models", []).append({
                    "id": self.model, "name": "Fluxibri route: " + self.model,
                })
        _write_private(self.directory / "models.json",
                       json.dumps(config, ensure_ascii=False, indent=2) + "\n")

        settings = {
            "defaultProvider": self.provider,
            "defaultModel": self.model,
            "defaultThinkingLevel": "off",
            "defaultTools": list(tools),
            "defaultProjectTrust": "never",
            "retry": {"enabled": False, "maxRetries": 0,
                      "provider": {"maxRetries": 0}},
            "compaction": {"enabled": False},
            "enableAnalytics": False,
            "quietStartup": True,
            "tuiMode": "regular",
        }
        _write_private(self.directory / "settings.json",
                       json.dumps(settings, ensure_ascii=False) + "\n")

    def command(self, *, rpc: bool = True, tools: Optional[Iterable[str]] = None,
                session_file: Optional[Path] = None, extra_args: Iterable[str] = ()) -> list[str]:
        command = [self.binary, "--agent-dir", str(self.directory),
                   "--provider", self.provider, "--model", self.model,
                   "--thinking", "off"]
        if session_file is not None:
            command.extend(("--session", str(session_file), "--session-dir", str(session_file.parent)))
        elif self.session_id:
            command.extend(("--session-id", self.session_id))
            if self.session_dir is not None:
                command.extend(("--session-dir", str(self.session_dir)))
        else:
            command.append("--no-session")
        command.extend(("--no-extensions",
                        "--no-mcp", "--no-skills", "--no-prompt-templates",
                        "--no-themes", "--no-context-files"))
        if rpc:
            command.extend(("--mode", "rpc"))
        if tools:
            command.extend(("--tools", ",".join(tools)))
        else:
            command.append("--no-tools")
        if self.extension is not None and self.extension.is_file():
            # Explicit extension paths still load with --no-extensions.
            command.extend(("--extension", str(self.extension)))
        if self.system_prompt:
            command.extend(("--system-prompt", self.system_prompt))
        command.extend(extra_args)
        return command

    def environment(self) -> dict:
        env = dict(os.environ)
        env["PI_OFFLINE"] = "1"
        env["FLUXIBRI_PI_TOOL_PROTOCOL_PATTERN"] = TOOL_PROTOCOL_PATTERN
        env["FLUXIBRI_PI_SEARCH_PREVIEWS_SEPARATOR"] = SEARCH_PREVIEWS_SEPARATOR
        env["FLUXIBRI_PI_WEB_READ_TOOLS"] = ",".join(sorted(WEB_READ_TOOLS))
        env["FLUXIBRI_PI_NO_READ_SOURCE"] = NO_READ_SOURCE
        # A deep grant may buy extra tool rounds; the extension reads the
        # grant per turn from X-Power-Tokens. Voice keeps its own budget.
        env["FLUXIBRI_PI_DEEP_TURNS"] = "1" if self.job_class == "interactive" else "0"
        env["FLUXIBRI_PI_DEEP_BUDGET"] = str(DEEP_TOOL_ROUNDS)
        env["FLUXIBRI_PI_DEEP_TOKENS"] = str(DEEP_TOKENS)
        env["FLUXIBRI_PI_CONTEXT_WINDOW"] = str(self.context_window)
        if self.tool_socket:
            env["FLUXIBRI_PI_TOOLS_SOCKET"] = str(self.tool_socket)
        else:
            env.pop("FLUXIBRI_PI_TOOLS_SOCKET", None)
        env.pop("PI_CODING_AGENT_DIR", None)
        return env

    def close(self) -> None:
        if not self._closed:
            self._closed = True
            shutil.rmtree(self.directory, ignore_errors=True)


class PiRpcSession:
    """One Pi RPC process; multiple prompts preserve conversation context."""

    def __init__(self, *, gate_url: str, job_class: str = "interactive",
                 model: str = "agent", tools: Iterable[str] = (),
                 extension: Optional[Path] = None, system_prompt: str = "",
                 binary: str = DEFAULT_PI, timeout: float = 600.0,
                 runtime_dir: Optional[Path] = None,
                 tool_socket: Optional[Path] = None,
                 cwd: Optional[str] = None,
                 provider: Optional[str] = None,
                 load_fluxibri_tools: bool = True,
                 session_id: str = "",
                 session_dir: Optional[Path] = None,
                 context_window: int = DEFAULT_CONSERVATIVE_CONTEXT_WINDOW):
        self.timeout = float(timeout)
        self.tools = tuple(tools)
        self.context_window = (
            context_window
            if isinstance(context_window, int) and not isinstance(context_window, bool) and context_window > 0
            else DEFAULT_CONSERVATIVE_CONTEXT_WINDOW
        )
        self.profile = PiProfile(
            gate_url=gate_url, job_class=job_class, model=model, tools=self.tools,
            extension=extension, system_prompt=system_prompt, binary=binary,
            runtime_dir=runtime_dir, tool_socket=tool_socket, provider=provider,
            load_fluxibri_tools=load_fluxibri_tools,
            session_id=session_id, session_dir=session_dir,
            context_window=self.context_window)
        self.process: Optional[subprocess.Popen] = None
        self._records: "queue.Queue[object]" = queue.Queue()
        self._stderr = deque(maxlen=80)
        self._write_lock = threading.Lock()
        self._counter = 0
        self._closed = False
        self.cwd = cwd or None
        self._prompt_lock = threading.Lock()
        self._session_messages: list[dict[str, Any]] = []
        self.last_turn_budget: Optional[TurnBudget] = None
        self._start()

    def _start(self) -> None:
        command = self.profile.command(tools=self.tools)
        try:
            self.process = subprocess.Popen(
                command, cwd=self.cwd or str(self.profile.directory), env=self.profile.environment(),
                stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                bufsize=0)
        except OSError as error:
            self.profile.close()
            raise PiError("Pi could not start: %s" % error)
        self._stdout_thread = threading.Thread(
            target=self._read_stdout, daemon=True, name="fluxibri-pi-stdout")
        self._stderr_thread = threading.Thread(
            target=self._read_stderr, daemon=True, name="fluxibri-pi-stderr")
        self._stdout_thread.start()
        self._stderr_thread.start()
        try:
            response = self._send_command("set_auto_retry", enabled=False)
            if not response.get("success"):
                raise PiError("Pi refused to disable retries: %s" % response.get("error"))
        except Exception:
            self.close()
            raise

    def _read_stdout(self) -> None:
        process = self.process
        if process is None or process.stdout is None:
            return
        try:
            while True:
                raw = process.stdout.readline()
                if not raw:
                    break
                try:
                    record = json.loads(raw.decode("utf-8"))
                    if not isinstance(record, dict):
                        raise ValueError("RPC record must be an object")
                except ValueError:
                    self._records.put({"type": "adapter_error",
                                       "message": "Pi emitted invalid RPC JSON"})
                    break
                self._records.put(record)
        finally:
            self._records.put(None)

    def _read_stderr(self) -> None:
        process = self.process
        if process is None or process.stderr is None:
            return
        for raw in iter(process.stderr.readline, b""):
            text = raw.decode("utf-8", "replace").strip()
            if text:
                self._stderr.append(text[:1000])

    @property
    def closed(self) -> bool:
        return self._closed

    def _timeout_error(self) -> PiTimeout:
        return PiTimeout("Pi RPC timed out after %g seconds" % self.timeout)

    def _send(self, record: dict, deadline: float) -> None:
        process = self.process
        if process is None or process.poll() is not None or process.stdin is None:
            raise PiProtocolError("Pi process exited: %s" % self._stderr_text())
        data = (json.dumps(record, ensure_ascii=False, separators=(",", ":")) + "\n").encode("utf-8")
        remaining_data = memoryview(data)
        with self._write_lock, selectors.DefaultSelector() as selector:
            try:
                fd = process.stdin.fileno()
                os.set_blocking(fd, False)
                selector.register(fd, selectors.EVENT_WRITE)
                while remaining_data:
                    remaining = deadline - time.monotonic()
                    if remaining <= 0 or not selector.select(remaining):
                        raise self._timeout_error()
                    try:
                        written = os.write(fd, remaining_data)
                    except BlockingIOError:
                        continue
                    remaining_data = remaining_data[written:]
            except (OSError, ValueError) as error:
                raise PiProtocolError("Pi RPC stdin closed: %s" % error) from error

    def _next(self, deadline: float) -> dict:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise self._timeout_error()
        try:
            record = self._records.get(timeout=remaining)
        except queue.Empty:
            raise self._timeout_error() from None
        if record is None:
            raise PiProtocolError("Pi process exited: %s" % self._stderr_text())
        if record.get("type") == "adapter_error":
            raise PiProtocolError(record.get("message", "Pi RPC protocol error"))
        return record

    def _send_command(self, command: str, **fields: Any) -> dict:
        self._counter += 1
        request_id = "fluxibri-%d-%s" % (self._counter, uuid.uuid4().hex[:6])
        deadline = time.monotonic() + min(self.timeout, 30.0)
        try:
            self._send({"id": request_id, "type": command, **fields}, deadline)
            while True:
                record = self._next(deadline)
                if record.get("type") == "response" and record.get("id") == request_id:
                    return record
        except (PiProtocolError, PiTimeout):
            self.close()
            raise

    @staticmethod
    def _assistant_text(message: Any) -> str:
        if not isinstance(message, dict) or message.get("role") != "assistant":
            return ""
        content = message.get("content") or []
        if isinstance(content, str):
            return content
        if not isinstance(content, list):
            return ""
        return "".join(str(item.get("text", "")) for item in content
                       if isinstance(item, dict) and item.get("type") == "text")

    def prompt(self, message: str, *, on_event: Optional[Callable[[dict], None]] = None,
               required_tool: str = "", disable_tools: bool = False,
               required_tier: str = "", tool_budget: int = 0,
               prepare_tool: str = "", followup_tool: str = "",
               prefer_small: bool = False, denied_tools: Iterable[str] = (),
               public_lookup: bool = False,
               finish_after_tool: str = "", turn_instructions: str = "",
               private_context: bool = False) -> dict:
        with self._prompt_lock:
            try:
                return self._prompt(message, on_event=on_event,
                                    required_tool=required_tool,
                                    disable_tools=disable_tools,
                                    required_tier=required_tier,
                                    tool_budget=tool_budget, prepare_tool=prepare_tool,
                                    followup_tool=followup_tool, prefer_small=prefer_small,
                                    denied_tools=denied_tools,
                                    public_lookup=public_lookup,
                                    finish_after_tool=finish_after_tool,
                                    turn_instructions=turn_instructions,
                                    private_context=private_context)
            except (PiProtocolError, PiTimeout):
                self.close()
                raise

    def set_model(self, provider: str, model_id: str) -> dict:
        """Switch this session's model; the conversation stays.

        The RPC command is Pi's own contract. A failed switch is an error, not
        a silent stay on the old model.
        """
        with self._prompt_lock:
            response = self._send_command("set_model", provider=provider,
                                          modelId=model_id)
        if not response.get("success"):
            raise PiError("Pi could not switch to %s/%s: %s"
                          % (provider, model_id, response.get("error")))
        return response.get("data") or {}

    def new_session(self) -> None:
        """Clear an isolated writer's conversation without restarting Pi."""
        with self._prompt_lock:
            response = self._send_command("new_session")
        if not response.get("success") or (response.get("data") or {}).get("cancelled"):
            raise PiError("Pi could not start a fresh session")
        self._session_messages.clear()
        self.last_turn_budget = None

    def abort(self, timeout: float = 2.0) -> bool:
        """Request an asynchronous abort of the active Pi prompt.

        Safe to call from another thread while ``prompt()`` holds
        ``_prompt_lock``. Returns ``True`` when the RPC ``abort`` frame was
        written to Pi's stdin and ``False`` if the session is already closed
        or the pipe could not accept the command within ``timeout``.
        """
        if self._closed:
            return False
        self._counter += 1
        request_id = "fluxibri-abort-%d-%s" % (self._counter, uuid.uuid4().hex[:6])
        deadline = time.monotonic() + max(0.05, float(timeout))
        try:
            self._send({"id": request_id, "type": "abort"}, deadline)
            return True
        except (PiProtocolError, PiTimeout, OSError):
            return False

    def _prompt(self, message: str, *, on_event: Optional[Callable[[dict], None]] = None,
                required_tool: str = "", disable_tools: bool = False,
                required_tier: str = "", tool_budget: int = 0,
                prepare_tool: str = "", followup_tool: str = "",
                prefer_small: bool = False, denied_tools: Iterable[str] = (),
                public_lookup: bool = False,
                finish_after_tool: str = "", turn_instructions: str = "",
                private_context: bool = False) -> dict:
        if self._closed:
            raise PiError("Pi session is closed")
        self._counter += 1
        request_id = "fluxibri-prompt-%d-%s" % (self._counter, uuid.uuid4().hex[:6])
        text = str(message)
        bundled_extension = self.profile.extension == ROOT / "harness" / "pi" / "fluxibri-tools.ts"
        if bundled_extension:
            text = "[fluxibri-prompt-id:%s]\n[fluxibri-end-plan]\n%s" % (request_id, text)
            if turn_instructions:
                encoded = b64encode(turn_instructions.encode("utf-8")).decode("ascii")
                text = "[fluxibri-turn-instructions:%s]\n%s" % (encoded, text)
            if private_context:
                text = "[fluxibri-private-context]\n" + text
        tier = str(required_tier or "").strip().lower()
        if tier and tier not in ("small", "large"):
            raise ValueError("required_tier must be small or large")
        if required_tool and disable_tools:
            raise ValueError("required_tool and disable_tools are mutually exclusive")
        if any(name and not re.fullmatch(r"[a-z_]+", name)
               for name in (required_tool, prepare_tool, followup_tool)):
            raise ValueError("invalid tool name")
        if isinstance(denied_tools, (str, bytes)):
            raise ValueError("denied_tools must be a sequence of tool names")
        denied = tuple(denied_tools)
        if any(not isinstance(name, str) or not re.fullmatch(r"[a-z_]+", name)
               for name in denied):
            raise ValueError("invalid denied tool name")
        if any(name in denied for name in (required_tool, prepare_tool, followup_tool)):
            raise ValueError("a planned tool is denied")
        if prepare_tool and (prepare_tool != required_tool
                             or prepare_tool not in PREPARATION_TOOLS or tier != "large"):
            raise ValueError("preparation requires an initial read-only tool and a large floor")
        if followup_tool and not required_tool:
            raise ValueError("a follow-up tool requires an initial tool")
        if public_lookup:
            if required_tool not in WEB_READ_TOOLS or followup_tool or finish_after_tool:
                raise ValueError("public lookup requires a single initial web read")
            text = "[fluxibri-public-lookup]\n" + text
        if finish_after_tool and finish_after_tool != (followup_tool or required_tool):
            raise ValueError("early completion requires the final planned tool")
        if finish_after_tool:
            text = "[fluxibri-finish-after-tool:%s]\n%s" % (finish_after_tool, text)
        if prepare_tool:
            text = "[fluxibri-prepare-tool:%s]\n%s" % (prepare_tool, text)
        if followup_tool:
            text = "[fluxibri-followup-tool:%s]\n%s" % (followup_tool, text)
        if prefer_small and tier == "small":
            text = "[fluxibri-prefer-small]\n" + text
        if required_tool:
            text = "[fluxibri-required-tool:%s]\n%s" % (required_tool, text)
        elif disable_tools:
            text = "[fluxibri-no-tools]\n%s" % text
        if denied and not disable_tools:
            text = "[fluxibri-denied-tools:%s]\n%s" % (",".join(denied), text)
        if tier:
            # The extension turns this into X-Required-Tier for the gate and
            # hides the marker from the model.
            text = "[fluxibri-required-tier:%s]\n%s" % (tier, text)
        # `ask` runs multi-step work and defaults to three rounds; the
        # extension's own deep grant can widen a turn beyond that.
        budget = int(tool_budget or 0) or (
            INTERACTIVE_TOOL_ROUNDS if self.profile.job_class == "interactive" else 0)
        if budget:
            if not 1 <= budget <= 8:
                raise ValueError("tool_budget must be between 1 and 8")
            # A per-turn budget: a dossier needs search AND note, small talk
            # keeps the voice default of one round.
            text = "[fluxibri-tool-budget:%d]\n%s" % (budget, text)
        deadline = time.monotonic() + self.timeout
        raw_user_message = str(message)
        working_messages: list[dict[str, Any]] = []
        if self.profile.system_prompt:
            working_messages.append({"role": "system", "content": self.profile.system_prompt})
        working_messages.extend(self._session_messages)
        working_messages.append({"role": "user", "content": raw_user_message})
        working_messages, prune_stats = prune_pi_messages(
            working_messages, context_window=self.context_window
        )
        total_pruned = prune_stats.pruned_count
        total_saved = prune_stats.saved_tokens
        tool_rounds = 0
        effective_max_rounds = budget or (1 if self.tools else 0)
        self._send({"id": request_id, "type": "prompt", "message": text}, deadline)
        accepted = False
        settled = False
        aborted = False
        final_messages = []
        error_message = ""
        response = {}
        while True:
            record = self._next(deadline)
            if (record.get("type") == "extension_ui_request"
                    and record.get("method") == "setStatus"
                    and record.get("statusKey") == "fluxibri-provider-response"):
                try:
                    provider = json.loads(record.get("statusText"))
                    if not isinstance(provider, dict):
                        raise ValueError("Provider response must be an object")
                except (TypeError, ValueError) as error:
                    raise PiProtocolError("Pi emitted a malformed provider response") from error
                if provider.get("prompt_id") == request_id:
                    status = provider.get("status")
                    if "status" in provider and status is None:
                        # A tool loop can make another request in this prompt.
                        # Its transport failure must not inherit the earlier response.
                        response = {}
                    elif type(status) is int and 100 <= status <= 599:
                        response = provider
                        turn_budget, turn_meter = observe_pi_turn(
                            working_messages,
                            context_window=self.context_window,
                            tool_round=tool_rounds,
                            max_tool_rounds=effective_max_rounds,
                            headers=provider,
                            pruned_count=total_pruned,
                            saved_tokens=total_saved,
                        )
                        granted = turn_budget.power_tokens
                        if (self.profile.job_class == "interactive"
                                and granted >= DEEP_TOKENS
                                and effective_max_rounds > 0
                                and effective_max_rounds < DEEP_TOOL_ROUNDS):
                            effective_max_rounds = DEEP_TOOL_ROUNDS
                            turn_budget, turn_meter = observe_pi_turn(
                                working_messages,
                                context_window=self.context_window,
                                tool_round=tool_rounds,
                                max_tool_rounds=effective_max_rounds,
                                headers=provider,
                                pruned_count=total_pruned,
                                saved_tokens=total_saved,
                            )
                        self.last_turn_budget = turn_budget
                        if 200 <= status < 300 and on_event is not None:
                            try:
                                route_event: dict[str, Any] = {
                                    "type": "fluxibri_route",
                                    "model": str(provider.get("model") or ""),
                                    "channel": str(provider.get("channel") or ""),
                                    "tier": str(provider.get("tier") or ""),
                                    "tokens": granted,
                                    "request_id": str(provider.get("request_id") or ""),
                                    "turn_budget": turn_budget.to_dict(),
                                    "turn_meter": turn_meter,
                                }
                                warm = parse_warm_header(provider.get("warm"))
                                if warm is not None:
                                    route_event["warm"] = warm
                                surplus_w = parse_surplus_header(provider.get("surplus_w"))
                                if surplus_w is not None:
                                    route_event["surplus_w"] = surplus_w
                                on_event(route_event)
                            except BaseException:
                                self.close()
                                raise
                    else:
                        raise PiProtocolError("Pi provider response has an invalid HTTP status")
                continue
            if record.get("type") == "response" and record.get("id") == request_id:
                if not record.get("success"):
                    raise PiError("Pi rejected prompt: %s" % record.get("error", "unknown error"))
                accepted = True
                data = record.get("data")
                if isinstance(data, dict) and data.get("disposition") == "handled":
                    return {"text": "", "status": 200, "retry_after": "",
                            "error": "Pi extension handled prompt without a response"}
                if settled:
                    break
                continue
            if record.get("type") == "tool_execution_end":
                tool_rounds += 1
                tool_name = str(record.get("toolName") or "")
                tool_result = record.get("result")
                tool_content = (
                    tool_result.get("content")
                    if isinstance(tool_result, Mapping) and "content" in tool_result
                    else tool_result
                )
                tool_msg: dict[str, Any] = {
                    "role": "toolResult",
                    "toolName": tool_name,
                    "content": tool_content if tool_content is not None else "",
                }
                if tool_name in PRIVATE_RESULT_TOOLS:
                    tool_msg["private_result"] = True
                working_messages.append(tool_msg)
                working_messages, step_stats = prune_pi_messages(
                    working_messages, context_window=self.context_window
                )
                total_pruned += step_stats.pruned_count
                total_saved += step_stats.saved_tokens
            if record.get("type") == "message_end":
                msg = record.get("message") or {}
                if not isinstance(msg, dict):
                    raise PiProtocolError("Pi emitted an invalid message")
                if msg.get("role") == "assistant":
                    final_messages.append(msg)
                    if msg.get("stopReason") == "error":
                        error_message = str(msg.get("errorMessage") or msg.get("content") or "Pi model request failed")
            if record.get("type") == "agent_settled":
                settled = True
                aborted = bool(record.get("aborted"))
            if on_event is not None:
                try:
                    on_event(record)
                except BaseException:
                    self.close()
                    raise
            if accepted and settled:
                break
        text = ""
        stop_reason = ""
        for msg in reversed(final_messages):
            if msg.get("stopReason") not in ("error", "aborted", "toolUse"):
                text = self._assistant_text(msg).strip()
                if text:
                    stop_reason = str(msg.get("stopReason") or "")
                    break
        if aborted:
            raise PiAborted("Pi run was aborted")
        status = response.get("status", 0)
        if bundled_extension and not response and (error_message or text):
            raise PiError(error_message or "Pi did not report the Powergate response",
                          response={"error_type": "provider_receipt_unavailable"})
        retry_after = str(response.get("retry_after") or "")
        if error_message or status >= 400 or not text:
            if not error_message and status < 400 and final_messages:
                if final_messages[-1].get("stopReason") == "length":
                    response["error_type"] = "output_limit"
                elif not response.get("error_type"):
                    response["error_type"] = "empty_assistant"
            message_text = error_message or (
                "Pi model request returned HTTP %d" % status if status >= 400
                else "Pi returned no final assistant text")
            raise PiError(message_text, status=status, retry_after=retry_after,
                          response=response)
        if has_tool_protocol(text):
            response["error_type"] = "tool_protocol_output"
            raise PiError("Pi returned tool protocol in assistant text", status=status,
                          response=response)
        working_messages.append({"role": "assistant", "content": text})
        committed = (
            working_messages[1:]
            if self.profile.system_prompt and working_messages and working_messages[0].get("role") == "system"
            else working_messages
        )
        self._session_messages, _commit_stats = prune_pi_messages(
            committed, context_window=self.context_window
        )
        final_budget, final_meter = observe_pi_turn(
            working_messages,
            context_window=self.context_window,
            tool_round=tool_rounds,
            max_tool_rounds=effective_max_rounds,
            headers=response,
            pruned_count=total_pruned,
            saved_tokens=total_saved,
        )
        self.last_turn_budget = final_budget
        return {"text": text, "status": status or 200, "stop_reason": stop_reason,
                "retry_after": retry_after, "error": "",
                # The return channel from the gate: what was actually served,
                # on which worker channel and tier, and the request id.
                "served_model": str(response.get("model") or ""),
                "served_channel": str(response.get("channel") or ""),
                "served_tier": str(response.get("tier") or ""),
                "request_id": str(response.get("request_id") or ""),
                "turn_budget": final_budget.to_dict(),
                "turn_meter": final_meter}

    def _stderr_text(self) -> str:
        return " | ".join(self._stderr)[-3000:]

    def close(self) -> None:
        if self._closed:
            return
        self._closed = True
        process, self.process = self.process, None
        if process is not None:
            if process.stdin is not None:
                try:
                    process.stdin.close()
                except OSError:
                    pass
            try:
                process.wait(timeout=5)
            except subprocess.TimeoutExpired:
                process.terminate()
                try:
                    process.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=3)
            for thread_name in ("_stdout_thread", "_stderr_thread"):
                thread = getattr(self, thread_name, None)
                if thread is not None and thread.is_alive():
                    thread.join(timeout=1.0)
            for stream in (process.stdout, process.stderr):
                if stream is not None:
                    try:
                        stream.close()
                    except OSError:
                        pass
        self.profile.close()

    def __enter__(self) -> "PiRpcSession":
        return self

    def __exit__(self, *_exc: object) -> None:
        self.close()
