"""Optional Streamable-HTTP MCP bridge to a self-hosted EdgeEver workspace.

EdgeEver runs as a separate optional Docker service (AGPL-3.0). This module is
pure MIT-licensed Python stdlib talking strictly over HTTP/JSON-RPC to ``/mcp``
with a least-privilege notebook-scoped bearer token.

Also provides the revision-safe ``@fluxibri`` comment marker protocol so a user
and Fluxibri can iterate collaboratively on the same persistent note without
silently overwriting each other's edits (all updates pass ``expectedRevision``).
"""

from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import base64
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import tempfile
import time
from typing import Any, Callable, Dict, List, Optional, Sequence, Tuple
import urllib.error
import urllib.parse
import urllib.request

from .gate_http import local_opener, normalize_gate_url

DEFAULT_NOTEBOOK = "Fluxibri Workspace"
DEFAULT_CONFIG_PATH = Path.home() / ".fluxibri" / "edgeever.json"
DEFAULT_LOGIN_PATH = Path.home() / ".fluxibri" / "edgeever.login.json"
DEFAULT_LOGIN_USER = "admin"
KEYCHAIN_SERVICE = "fluxibri-edgeever"
DEFAULT_TIMEOUT_S = 15.0
MAX_UPLOAD_BYTES = 8 * 1024 * 1024
MAX_RESPONSE_BYTES = 4 * 1024 * 1024
_IMAGE_MIME_TYPES = {
    "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif", "image/svg+xml",
}

_KEYCHAIN_ACCT_RE = re.compile(r'"acct"<blob>="([^"]*)"')
_COMMENT_RE = re.compile(
    r"^(?P<indent>[ \t]*)(?P<bullet>[-*]\s+)?(?:\[\s\]\s*)?@fluxibri(?:\s*:\s*|\s+)(?P<text>.+?)\s*$",
    re.IGNORECASE,
)


class EdgeEverError(RuntimeError):
    """Raised when the optional EdgeEver MCP service cannot complete a call."""


@dataclass(frozen=True)
class EdgeEverConfig:
    url: str
    token: str
    notebook: str = DEFAULT_NOTEBOOK
    enabled: bool = True

    @property
    def base_url(self) -> str:
        return self.url.rstrip("/")

    @property
    def mcp_url(self) -> str:
        return self.base_url + "/mcp"


@dataclass(frozen=True)
class NoteComment:
    line_index: int
    indent: str
    bullet: str
    instruction: str
    raw_line: str


def default_edgeever_log(state_dir: Optional[Path] = None) -> Path:
    """Return the local JSONL telemetry path for EdgeEver bridge events."""
    override = str(os.environ.get("FLUXIBRI_EDGEEVER_LOG") or "").strip()
    if override:
        return Path(override).expanduser()
    base = Path(state_dir) if state_dir is not None else (Path.home() / ".fluxibri" / "state")
    return base / "edgeever-events.jsonl"


def _classify_error(error: BaseException) -> str:
    msg = str(error or "")
    match = re.search(r"\bHTTP\s+(\d{3})\b", msg)
    if match:
        return f"http_{match.group(1)}"
    lower = msg.lower()
    if "unreachable" in lower or "connection refused" in lower or "timed out" in lower:
        return "unreachable"
    if "powergate" in lower:
        return "powergate_error"
    if "expectedrevision" in lower or "revision" in lower or "conflict" in lower:
        return "revision_conflict"
    return type(error).__name__.lower()


def emit_edgeever_event(
    event: str,
    *,
    ok: bool,
    duration_ms: Optional[float] = None,
    error_type: str = "",
    handled: Optional[int] = None,
    source: str = "",
    log_path: Optional[Path] = None,
) -> None:
    """Append one redacted EdgeEver telemetry event (never logs secrets or note text)."""
    path = log_path or default_edgeever_log()
    record: Dict[str, Any] = {
        "ts": datetime.now(timezone.utc).isoformat(),
        "event": str(event),
        "ok": bool(ok),
    }
    if duration_ms is not None and duration_ms >= 0:
        record["duration_ms"] = int(round(duration_ms))
    if error_type:
        record["error_type"] = str(error_type)[:64]
    if handled is not None:
        record["handled"] = int(handled)
    if source:
        record["source"] = str(source)[:32]
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        flags = os.O_WRONLY | os.O_CREAT | os.O_APPEND
        fd = os.open(str(path), flags, 0o600)
        try:
            os.write(fd, (json.dumps(record, ensure_ascii=False) + "\n").encode("utf-8"))
        finally:
            os.close(fd)
    except OSError:
        return


def _has_macos_keychain() -> bool:
    return platform.system() == "Darwin" and shutil.which("security") is not None


def _quote_security_arg(value: str) -> str:
    cleaned = str(value).replace("\r", "").replace("\n", "")
    escaped = cleaned.replace("\\", "\\\\").replace('"', '\\"')
    return f'"{escaped}"'


def _write_login_file(username: str, password: str, path: Path) -> Path:
    path.parent.mkdir(parents=True, exist_ok=True)
    payload = json.dumps({"username": username, "password": password}, indent=2, ensure_ascii=False) + "\n"
    fd, tmp_name = tempfile.mkstemp(prefix=f".{path.name}.", suffix=".tmp", dir=str(path.parent))
    tmp = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as handle:
            os.fchmod(handle.fileno(), 0o600)
            handle.write(payload)
        os.replace(tmp, path)
    except BaseException:
        tmp.unlink(missing_ok=True)
        raise
    return path


def _read_login_file(path: Path) -> Optional[Tuple[str, str]]:
    if not path.is_file():
        return None
    try:
        raw = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    if not isinstance(raw, dict):
        return None
    password = str(raw.get("password") or "")
    if not password:
        return None
    username = str(raw.get("username") or DEFAULT_LOGIN_USER).strip() or DEFAULT_LOGIN_USER
    return username, password


def save_edgeever_login(
    username: str,
    password: str,
    *,
    login_path: Optional[Path] = None,
    use_keychain: Optional[bool] = None,
) -> str:
    """Persist EdgeEver web login credentials in macOS Keychain or a ``0600`` JSON fallback.

    Passes credentials to macOS ``security -i`` via stdin so the password never
    appears on argv, stdout, or logs. Returns ``"keychain"`` or the file path.
    """
    user = str(username or DEFAULT_LOGIN_USER).strip() or DEFAULT_LOGIN_USER
    pw = str(password or "")
    if not pw:
        raise EdgeEverError("EdgeEver login password must not be empty")
    want_keychain = _has_macos_keychain() if use_keychain is None else bool(use_keychain)
    if want_keychain:
        cmd = (
            f"add-generic-password -U -s {_quote_security_arg(KEYCHAIN_SERVICE)} "
            f"-a {_quote_security_arg(user)} -w {_quote_security_arg(pw)}\n"
        )
        res = subprocess.run(["security", "-i"], input=cmd, text=True, capture_output=True)
        if res.returncode != 0:
            raise EdgeEverError("Could not store EdgeEver login in macOS Keychain")
        return "keychain"
    target = login_path or DEFAULT_LOGIN_PATH
    _write_login_file(user, pw, target)
    return str(target)


def load_edgeever_login_meta(
    *,
    login_path: Optional[Path] = None,
    use_keychain: Optional[bool] = None,
) -> Dict[str, Any]:
    """Return login presence metadata (``has_login``, ``username``, ``store``) without reading the password."""
    want_keychain = _has_macos_keychain() if use_keychain is None else bool(use_keychain)
    if want_keychain:
        meta = subprocess.run(
            ["security", "find-generic-password", "-s", KEYCHAIN_SERVICE],
            text=True,
            capture_output=True,
        )
        if meta.returncode == 0:
            match = _KEYCHAIN_ACCT_RE.search(meta.stdout or "")
            user = match.group(1).strip() if match else DEFAULT_LOGIN_USER
            return {"has_login": True, "username": user or DEFAULT_LOGIN_USER, "store": "keychain"}
        if use_keychain is True:
            return {"has_login": False, "username": "", "store": ""}
    target = login_path or DEFAULT_LOGIN_PATH
    creds = _read_login_file(target)
    if creds is not None:
        return {"has_login": True, "username": creds[0], "store": str(target)}
    return {"has_login": False, "username": "", "store": ""}


def load_edgeever_login(
    *,
    login_path: Optional[Path] = None,
    use_keychain: Optional[bool] = None,
) -> Optional[Tuple[str, str]]:
    """Load ``(username, password)`` from macOS Keychain or ``0600`` JSON fallback."""
    want_keychain = _has_macos_keychain() if use_keychain is None else bool(use_keychain)
    if want_keychain:
        meta = subprocess.run(
            ["security", "find-generic-password", "-s", KEYCHAIN_SERVICE],
            text=True,
            capture_output=True,
        )
        if meta.returncode == 0:
            pw_res = subprocess.run(
                ["security", "find-generic-password", "-s", KEYCHAIN_SERVICE, "-w"],
                text=True,
                capture_output=True,
            )
            if pw_res.returncode == 0:
                match = _KEYCHAIN_ACCT_RE.search(meta.stdout or "")
                user = (match.group(1).strip() if match else "") or DEFAULT_LOGIN_USER
                pw = (pw_res.stdout or "").rstrip("\r\n")
                if pw:
                    return user, pw
        if use_keychain is True:
            return None
    return _read_login_file(login_path or DEFAULT_LOGIN_PATH)


def _copy_to_clipboard(secret: str) -> bool:
    candidates: List[List[str]] = []
    if platform.system() == "Darwin" and shutil.which("pbcopy"):
        candidates.append(["pbcopy"])
    if shutil.which("wl-copy"):
        candidates.append(["wl-copy"])
    if shutil.which("xclip"):
        candidates.append(["xclip", "-selection", "clipboard"])
    for cmd in candidates:
        try:
            res = subprocess.run(cmd, input=secret, text=True, capture_output=True)
            if res.returncode == 0:
                return True
        except OSError:
            continue
    return False


def memo_content(memo: Dict[str, Any]) -> str:
    """Read Markdown body from EdgeEver v2.43+ ``contentMarkdown`` (or legacy ``content``)."""
    if not isinstance(memo, dict):
        return ""
    raw = memo.get("contentMarkdown")
    if raw is None:
        raw = memo.get("content")
    return str(raw or "")


def _valid_http_url(raw: str) -> str:
    cleaned = str(raw or "").strip()
    parsed = urllib.parse.urlsplit(cleaned)
    if parsed.scheme not in ("http", "https") or not parsed.netloc:
        return ""
    return cleaned


def load_edgeever_config(path: Optional[Path] = None) -> Optional[EdgeEverConfig]:
    """Load EdgeEver settings from env vars or ``~/.fluxibri/edgeever.json``."""
    env_url = str(os.environ.get("EDGEEVER_URL") or "").strip()
    env_token = str(os.environ.get("EDGEEVER_TOKEN") or "").strip()
    env_notebook = str(os.environ.get("EDGEEVER_NOTEBOOK") or "").strip()
    env_enabled = os.environ.get("FLUXIBRI_EDGEEVER")
    if env_enabled is not None and env_enabled.strip() == "0":
        return None
    if env_url and env_token:
        valid_env_url = _valid_http_url(env_url)
        if not valid_env_url:
            return None
        return EdgeEverConfig(
            url=valid_env_url,
            token=env_token,
            notebook=env_notebook or DEFAULT_NOTEBOOK,
            enabled=True,
        )
    cfg_path = path or DEFAULT_CONFIG_PATH
    if not cfg_path.is_file():
        return None
    try:
        raw = json.loads(cfg_path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return None
    if not isinstance(raw, dict) or raw.get("enabled") is False:
        return None
    url = _valid_http_url(raw.get("url") or "")
    token = str(raw.get("token") or "").strip()
    notebook = str(raw.get("notebook") or env_notebook or DEFAULT_NOTEBOOK).strip()
    if not url or not token:
        return None
    return EdgeEverConfig(url=url, token=token, notebook=notebook, enabled=True)


def parse_fluxibri_comments(markdown: str) -> List[NoteComment]:
    """Find open ``[ ] @fluxibri: ...`` or standalone ``@fluxibri ...`` comment lines."""
    comments: List[NoteComment] = []
    in_fence = False
    for idx, line in enumerate(str(markdown or "").splitlines()):
        if line.lstrip().startswith("```"):
            in_fence = not in_fence
            continue
        if in_fence:
            continue
        match = _COMMENT_RE.match(line)
        if not match:
            continue
        comments.append(
            NoteComment(
                line_index=idx,
                indent=match.group("indent") or "",
                bullet=match.group("bullet") or "",
                instruction=match.group("text").strip(),
                raw_line=line,
            )
        )
    return comments


def resolve_fluxibri_comment(
    markdown: str,
    comment: NoteComment,
    *,
    resolution: str = "",
) -> str:
    """Mark one open ``@fluxibri`` item done without touching unrelated lines."""
    lines = str(markdown or "").splitlines()
    if not (0 <= comment.line_index < len(lines)):
        return str(markdown or "")
    current = lines[comment.line_index]
    if current != comment.raw_line:
        # Line moved or changed; match by exact text instead of clobbering.
        try:
            target_idx = lines.index(comment.raw_line)
        except ValueError:
            return str(markdown or "")
    else:
        target_idx = comment.line_index
    suffix = f" — {resolution.strip()}" if resolution.strip() else ""
    lines[target_idx] = (
        f"{comment.indent}{comment.bullet}[x] @fluxibri: {comment.instruction}{suffix}"
    )
    trailing_nl = "\n" if str(markdown or "").endswith("\n") else ""
    return "\n".join(lines) + trailing_nl


def _parse_mcp_response(raw_body: str, content_type: str = "") -> Dict[str, Any]:
    """Decode either JSON or Streamable-HTTP SSE ``data:`` JSON-RPC responses."""
    text = str(raw_body or "").strip()
    if not text:
        return {}
    if "text/event-stream" in str(content_type or "").lower() or text.startswith("event:") or text.startswith("data:"):
        last_payload: Optional[Dict[str, Any]] = None
        for line in text.splitlines():
            if not line.startswith("data:"):
                continue
            chunk = line[5:].strip()
            if not chunk or chunk == "[DONE]":
                continue
            try:
                parsed = json.loads(chunk)
            except ValueError:
                continue
            if isinstance(parsed, dict):
                last_payload = parsed
        if last_payload is None:
            raise EdgeEverError("MCP SSE response contained no JSON payload")
        return last_payload
    try:
        parsed = json.loads(text)
    except ValueError as error:
        raise EdgeEverError(f"invalid MCP JSON response: {error}") from error
    if not isinstance(parsed, dict):
        raise EdgeEverError("MCP response must be a JSON object")
    return parsed


def _unwrap_tool_result(rpc_payload: Dict[str, Any]) -> Any:
    if "error" in rpc_payload and rpc_payload["error"]:
        err = rpc_payload["error"]
        msg = err.get("message") if isinstance(err, dict) else str(err)
        raise EdgeEverError(f"MCP error: {msg}")
    result = rpc_payload.get("result")
    if not isinstance(result, dict):
        return result
    if result.get("isError"):
        content = result.get("content") or []
        msg = next(
            (str(item.get("text") or "") for item in content if isinstance(item, dict) and item.get("text")),
            "MCP tool returned an error",
        )
        raise EdgeEverError(msg)
    if "structuredContent" in result and result["structuredContent"] is not None:
        return result["structuredContent"]
    content = result.get("content") or []
    for item in content:
        if isinstance(item, dict) and item.get("type") == "text":
            raw = str(item.get("text") or "").strip()
            if not raw:
                continue
            try:
                return json.loads(raw)
            except ValueError:
                return {"text": raw}
    return result


class EdgeEverClient:
    """Minimal Streamable-HTTP MCP client for EdgeEver."""

    def __init__(
        self,
        config: EdgeEverConfig,
        *,
        timeout_s: float = DEFAULT_TIMEOUT_S,
        transport: Optional[Callable[[str, Dict[str, Any], Dict[str, str], float], Tuple[str, str, Dict[str, str]]]] = None,
    ) -> None:
        self.config = config
        self.timeout_s = timeout_s
        self._transport = transport or self._urllib_post
        self._session_id = ""
        self._next_id = 1
        self._initialized = False
        self._notebook_id_cache: Dict[str, str] = {}

    @classmethod
    def from_env(cls, path: Optional[Path] = None, *, timeout_s: float = DEFAULT_TIMEOUT_S) -> Optional["EdgeEverClient"]:
        cfg = load_edgeever_config(path)
        return cls(cfg, timeout_s=timeout_s) if cfg is not None else None

    @staticmethod
    def _urllib_post(
        url: str,
        payload: Dict[str, Any],
        headers: Dict[str, str],
        timeout_s: float,
    ) -> Tuple[str, str, Dict[str, str]]:
        if not _valid_http_url(url):
            raise EdgeEverError(f"unsupported EdgeEver URL scheme: {url!r}")
        body = json.dumps(payload).encode("utf-8")
        req = urllib.request.Request(url, data=body, headers=headers, method="POST")
        try:
            with local_opener().open(req, timeout=timeout_s) as resp:
                resp_headers = {k.lower(): v for k, v in resp.headers.items()}
                raw_bytes = resp.read(MAX_RESPONSE_BYTES + 1)
                if len(raw_bytes) > MAX_RESPONSE_BYTES:
                    raise EdgeEverError("EdgeEver response exceeded size limit")
                raw = raw_bytes.decode("utf-8")
                return raw, resp_headers.get("content-type", ""), resp_headers
        except urllib.error.HTTPError as error:
            detail = ""
            try:
                detail = error.read(4096).decode("utf-8", "replace")[:300]
            except OSError:
                pass
            raise EdgeEverError(f"EdgeEver HTTP {error.code}: {detail}") from error
        except (OSError, urllib.error.URLError) as error:
            raise EdgeEverError(f"EdgeEver unreachable: {error}") from error

    def _rpc(self, method: str, params: Optional[Dict[str, Any]] = None) -> Dict[str, Any]:
        req_id = self._next_id
        self._next_id += 1
        headers = {
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
            "Authorization": f"Bearer {self.config.token}",
        }
        if self._session_id:
            headers["Mcp-Session-Id"] = self._session_id
        payload: Dict[str, Any] = {"jsonrpc": "2.0", "id": req_id, "method": method}
        if params is not None:
            payload["params"] = params
        raw, content_type, resp_headers = self._transport(
            self.config.mcp_url, payload, headers, self.timeout_s
        )
        sid = resp_headers.get("mcp-session-id")
        if sid:
            self._session_id = sid
        return _parse_mcp_response(raw, content_type)

    def ensure_initialized(self) -> None:
        if self._initialized:
            return
        self._rpc(
            "initialize",
            {
                "protocolVersion": "2025-03-26",
                "capabilities": {},
                "clientInfo": {"name": "fluxibri-core", "version": "1.0"},
            },
        )
        self._initialized = True

    def call_tool(self, name: str, arguments: Optional[Dict[str, Any]] = None) -> Any:
        self.ensure_initialized()
        rpc = self._rpc("tools/call", {"name": name, "arguments": arguments or {}})
        return _unwrap_tool_result(rpc)

    def note_url(self, memo_id: str) -> str:
        safe_id = urllib.parse.quote(str(memo_id or "").strip(), safe="")
        return f"{self.config.base_url}/memos/{safe_id}" if safe_id else self.config.base_url

    def list_notebooks(self) -> List[Dict[str, Any]]:
        data = self.call_tool("list_notebooks", {})
        if isinstance(data, list):
            return [item for item in data if isinstance(item, dict)]
        if isinstance(data, dict):
            for key in ("notebooks", "items", "data"):
                items = data.get(key)
                if isinstance(items, list):
                    return [item for item in items if isinstance(item, dict)]
        return []

    def find_notebook_id(self, name: Optional[str] = None) -> str:
        target = (name or self.config.notebook or "").strip().casefold()
        if not target:
            return ""
        cached = self._notebook_id_cache.get(target)
        if cached:
            return cached
        for item in self.list_notebooks():
            item_name = str(item.get("name") or item.get("title") or "").strip().casefold()
            if item_name == target:
                notebook_id = str(item.get("id") or "")
                if notebook_id:
                    self._notebook_id_cache[target] = notebook_id
                return notebook_id
        return ""

    def create_memo(
        self,
        title: str,
        content: str,
        *,
        notebook_id: str = "",
        tags: Sequence[str] = (),
    ) -> Dict[str, Any]:
        args: Dict[str, Any] = {
            "title": str(title or "").strip()[:200] or "Fluxibri Note",
            "contentMarkdown": str(content or ""),
        }
        if notebook_id:
            args["notebookId"] = notebook_id
        if tags:
            args["tags"] = list(tags)
        data = self.call_tool("create_memo", args)
        if isinstance(data, dict) and isinstance(data.get("memo"), dict):
            return data["memo"]
        return data if isinstance(data, dict) else {"result": data}

    def list_memos(
        self,
        *,
        query: str = "",
        notebook_id: str = "",
        limit: int = 15,
    ) -> List[Dict[str, Any]]:
        safe_limit = max(1, min(int(limit or 15), 50))
        cleaned_query = str(query or "").strip()
        if cleaned_query:
            args: Dict[str, Any] = {"query": cleaned_query, "limit": safe_limit}
            if notebook_id:
                args["notebookId"] = notebook_id
            data = self.call_tool("search_memos", args)
        else:
            args = {"limit": safe_limit}
            if notebook_id:
                args["notebookId"] = notebook_id
            data = self.call_tool("list_memos", args)
        if isinstance(data, list):
            return [item for item in data if isinstance(item, dict)]
        if isinstance(data, dict):
            for key in ("memos", "items", "results", "data"):
                items = data.get(key)
                if isinstance(items, list):
                    return [item for item in items if isinstance(item, dict)]
        return []

    def get_memo(self, memo_id: str) -> Dict[str, Any]:
        data = self.call_tool("get_memo", {"memoId": str(memo_id)})
        if isinstance(data, dict) and isinstance(data.get("memo"), dict):
            return data["memo"]
        return data if isinstance(data, dict) else {}

    def update_memo(
        self,
        memo_id: str,
        content: str,
        *,
        expected_revision: int,
        title: Optional[str] = None,
    ) -> Dict[str, Any]:
        args: Dict[str, Any] = {
            "memoId": str(memo_id),
            "contentMarkdown": str(content or ""),
            "expectedRevision": int(expected_revision),
        }
        if title is not None:
            args["title"] = str(title).strip()[:200]
        data = self.call_tool("update_memo", args)
        if isinstance(data, dict) and isinstance(data.get("memo"), dict):
            return data["memo"]
        return data if isinstance(data, dict) else {}

    def create_table_memo(
        self,
        title: str,
        fields: Sequence[Dict[str, Any]],
        *,
        notebook_id: str = "",
        track_history: bool = True,
    ) -> Dict[str, Any]:
        # EdgeEver v2.43+ MCP schema rejects unknown properties such as trackHistory.
        _ = track_history
        args: Dict[str, Any] = {
            "title": str(title or "").strip()[:200] or "Fluxibri Table",
            "fields": list(fields),
        }
        if notebook_id:
            args["notebookId"] = notebook_id
        data = self.call_tool("create_table_memo", args)
        if isinstance(data, dict) and isinstance(data.get("memo"), dict):
            return data["memo"]
        return data if isinstance(data, dict) else {}

    def upload_image(
        self,
        memo_id: str,
        data: bytes,
        *,
        filename: str = "image.png",
        mime_type: str = "image/png",
        alt: str = "",
    ) -> Dict[str, Any]:
        if not data or len(data) > MAX_UPLOAD_BYTES:
            raise EdgeEverError(f"image size out of bounds (1..{MAX_UPLOAD_BYTES} bytes)")
        clean_mime = str(mime_type or "image/png").strip().lower()
        if clean_mime not in _IMAGE_MIME_TYPES:
            raise EdgeEverError(f"unsupported image mime type: {clean_mime}")
        args: Dict[str, Any] = {
            "memoId": str(memo_id),
            "filename": str(filename or "image.png")[:120],
            "mimeType": clean_mime,
            "dataBase64": base64.b64encode(data).decode("ascii"),
        }
        if alt:
            args["alt"] = str(alt)[:200]
        res = self.call_tool("upload_memo_image", args)
        return res if isinstance(res, dict) else {}

    def upload_attachment(
        self,
        memo_id: str,
        data: bytes,
        *,
        filename: str,
        mime_type: str = "application/octet-stream",
        label: str = "",
    ) -> Dict[str, Any]:
        if not data or len(data) > MAX_UPLOAD_BYTES:
            raise EdgeEverError(f"attachment size out of bounds (1..{MAX_UPLOAD_BYTES} bytes)")
        args: Dict[str, Any] = {
            "memoId": str(memo_id),
            "filename": str(filename or "attachment.bin")[:120],
            "mimeType": str(mime_type or "application/octet-stream").strip()[:100],
            "dataBase64": base64.b64encode(data).decode("ascii"),
        }
        if label:
            args["label"] = str(label)[:200]
        res = self.call_tool("upload_memo_attachment", args)
        return res if isinstance(res, dict) else {}

    def open_table_row_memo(self, memo_id: str, record_id: str) -> Dict[str, Any]:
        data = self.call_tool(
            "open_table_row_memo",
            {"memoId": str(memo_id), "recordId": str(record_id)},
        )
        return data if isinstance(data, dict) else {}


def process_note_comments(
    client: EdgeEverClient,
    memo_id: str,
    *,
    resolver_fn: Callable[[str, NoteComment], Tuple[str, str]],
    max_comments: int = 10,
) -> Dict[str, Any]:
    """Resolve open ``[ ] @fluxibri: ...`` markers using optimistic concurrency.

    ``resolver_fn(current_markdown, comment)`` returns
    ``(updated_markdown, short_resolution_note)``.
    """
    memo = client.get_memo(memo_id)
    content = memo_content(memo)
    revision = int(memo.get("revision") or 0)
    comments = parse_fluxibri_comments(content)[:max_comments]
    if not comments:
        return {"memo_id": memo_id, "revision": revision, "handled": 0, "skipped": 0}
    updated = content
    handled = 0
    for comment in comments:
        next_markdown, note = resolver_fn(updated, comment)
        updated = resolve_fluxibri_comment(next_markdown, comment, resolution=note)
        handled += 1
    saved = client.update_memo(memo_id, updated, expected_revision=revision)
    return {
        "memo_id": memo_id,
        "revision": int(saved.get("revision") or revision + 1),
        "handled": handled,
        "url": client.note_url(memo_id),
    }


def process_notebook_comments(
    client: EdgeEverClient,
    *,
    resolver_fn: Callable[[str, NoteComment], Tuple[str, str]],
    max_comments_per_note: int = 5,
    limit: int = 50,
) -> Dict[str, Any]:
    """Scan all notes in the configured EdgeEver notebook and resolve open ``@fluxibri`` markers."""
    notebook_id = client.find_notebook_id()
    memos = client.list_memos(notebook_id=notebook_id, limit=limit)
    notes_updated = 0
    total_handled = 0
    updated: List[Dict[str, Any]] = []
    for summary in memos:
        mid = str(summary.get("id") or "").strip()
        if not mid:
            continue
        memo = client.get_memo(mid)
        if not parse_fluxibri_comments(memo_content(memo)):
            continue
        res = process_note_comments(
            client, mid, resolver_fn=resolver_fn, max_comments=max_comments_per_note,
        )
        handled = int(res.get("handled") or 0)
        if handled > 0:
            notes_updated += 1
            total_handled += handled
            updated.append(res)
    return {
        "notebook": client.config.notebook,
        "notes_scanned": len(memos),
        "notes_updated": notes_updated,
        "handled": total_handled,
        "updated": updated,
    }


def _extract_memo_id(url: str) -> str:
    """Extract memo ID from an EdgeEver ``/memos/<id>`` URL."""
    parsed = urllib.parse.urlsplit(str(url or "").strip())
    parts = [seg for seg in parsed.path.split("/") if seg]
    if len(parts) >= 2 and parts[-2] == "memos":
        return urllib.parse.unquote(parts[-1])
    return ""


def format_workspace_receipt(action: str, memo_id: str, revision: int, url: str) -> str:
    """Render the single-line receipt shared by tools.py and ask.py."""
    verb = "aktualisiert" if action == "updated" else "erstellt"
    return f"EdgeEver-Notiz {verb}: {memo_id} (Rev {int(revision)}) · {url}"


_RECEIPT_RE = re.compile(
    r"^EdgeEver-Notiz (?:erstellt|aktualisiert):\s*(\S+)\s+\(Rev\s+(\d+)\)\s+·\s+(https?://\S+)"
)


def parse_workspace_receipt(text: str) -> Optional[Dict[str, Any]]:
    """Parse a workspace_write receipt line into metadata for UI/telemetry."""
    first_line = str(text or "").splitlines()[0].strip() if str(text or "").strip() else ""
    match = _RECEIPT_RE.match(first_line)
    if not match:
        return None
    memo_id, rev_str, url = match.group(1), match.group(2), match.group(3)
    return {"id": memo_id, "memo_id": memo_id, "revision": int(rev_str), "url": url}


def export_markdown_to_edgeever(
    title: str,
    markdown: str,
    *,
    tags: Sequence[str] = ("fluxibri",),
    client: Optional[EdgeEverClient] = None,
    source: str = "dossier",
) -> Optional[Dict[str, Any]]:
    """Mirror a Markdown artifact into the optional EdgeEver notebook (fail-safe)."""
    active = client if client is not None else EdgeEverClient.from_env()
    if active is None or not str(markdown or "").strip():
        return None
    t0 = time.monotonic()
    try:
        notebook_id = active.find_notebook_id()
        clean_title = str(title or "").strip()[:200] or "Fluxibri Dossier"
        memo = active.create_memo(
            clean_title,
            markdown,
            notebook_id=notebook_id,
            tags=list(tags),
        )
        memo_id = str(memo.get("id") or "")
        emit_edgeever_event(
            "edgeever.export",
            ok=True,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            source=source,
        )
        return {
            "id": memo_id,
            "memo_id": memo_id,
            "title": str(memo.get("title") or clean_title),
            "url": active.note_url(memo_id),
            "notebook": active.config.notebook,
            "revision": int(memo.get("revision") or 1),
        }
    except (EdgeEverError, OSError, ValueError) as error:
        emit_edgeever_event(
            "edgeever.export",
            ok=False,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            error_type=_classify_error(error),
            source=source,
        )
        return None


def workspace_system_note() -> str:
    """Shared system awareness note for Ask and Voice when EdgeEver is connected."""
    cfg = load_edgeever_config()
    if cfg is None:
        return ""
    return (
        f"Optionales EdgeEver-Notizbuch aktiv ('{cfg.notebook}'): Du kannst dort Notizen suchen, lesen und bearbeiten; "
        "Dossiers und 3D-Modelle werden automatisch dorthin gespiegelt, und offene `@fluxibri`-Kommentare lassen sich im Workspace abarbeiten. "
        "Erwähne EdgeEver nur, wenn es zur Frage passt, und behaupte eine gespeicherte Notiz nur nach erfolgreichem Werkzeugaufruf."
    )


def export_image_to_edgeever(
    title: str,
    image_bytes: bytes,
    *,
    mime_type: str = "image/png",
    prompt: str = "",
    filename: str = "fluxibri-image.png",
    tags: Sequence[str] = ("fluxibri", "image"),
    client: Optional[EdgeEverClient] = None,
    source: str = "image",
) -> Optional[Dict[str, Any]]:
    """Create an EdgeEver note and attach a generated image (fail-safe)."""
    active = client if client is not None else EdgeEverClient.from_env()
    if active is None or not image_bytes:
        return None
    t0 = time.monotonic()
    try:
        notebook_id = active.find_notebook_id()
        clean_title = str(title or "").strip()[:200] or "Fluxibri Bild"
        body_lines = [f"# {clean_title}"]
        if prompt:
            body_lines.extend(["", f"**Prompt:** {str(prompt).strip()[:1000]}"])
        memo = active.create_memo(
            clean_title,
            "\n".join(body_lines) + "\n",
            notebook_id=notebook_id,
            tags=list(tags),
        )
        memo_id = str(memo.get("id") or "")
        if memo_id:
            active.upload_image(
                memo_id,
                image_bytes,
                filename=filename,
                mime_type=mime_type,
                alt=clean_title,
            )
        emit_edgeever_event(
            "edgeever.export",
            ok=True,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            source=source,
        )
        return {
            "id": memo_id,
            "memo_id": memo_id,
            "title": str(memo.get("title") or clean_title),
            "url": active.note_url(memo_id),
            "notebook": active.config.notebook,
            "revision": int(memo.get("revision") or 1),
        }
    except (EdgeEverError, OSError, ValueError) as error:
        emit_edgeever_event(
            "edgeever.export",
            ok=False,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            error_type=_classify_error(error),
            source=source,
        )
        return None


def export_model3d_to_edgeever(
    task: Dict[str, Any],
    asset_dir: Path,
    *,
    client: Optional[EdgeEverClient] = None,
    source: str = "model3d",
) -> Optional[Dict[str, Any]]:
    """Mirror a finished 3D design (spec, preview image, GLB/source) into EdgeEver (fail-safe)."""
    active = client if client is not None else EdgeEverClient.from_env()
    if active is None:
        return None
    t0 = time.monotonic()
    try:
        prompt = str(task.get("prompt") or "").strip()
        task_id = str(task.get("id") or "model3d")
        title = (f"3D: {prompt[:70]}" if prompt else f"3D: {task_id}").strip()
        model_name = str(task.get("model") or "").strip()
        lines = [
            f"# {title}",
            "",
            f"- **Task-ID:** `{task_id}`",
        ]
        if model_name:
            lines.append(f"- **Modell:** `{model_name}`")
        if prompt:
            lines.extend(["", "## Beschreibung", prompt[:2000]])
        notebook_id = active.find_notebook_id()
        memo = active.create_memo(
            title,
            "\n".join(lines) + "\n",
            notebook_id=notebook_id,
            tags=("fluxibri", "3d"),
        )
        memo_id = str(memo.get("id") or "")
        if memo_id:
            asset = Path(asset_dir)
            preview_path = asset / "preview.png"
            if preview_path.is_file() and preview_path.stat().st_size <= MAX_UPLOAD_BYTES:
                active.upload_image(
                    memo_id, preview_path.read_bytes(),
                    filename="preview.png", mime_type="image/png", alt=title,
                )
            glb_path = asset / "model.glb"
            if glb_path.is_file() and glb_path.stat().st_size <= MAX_UPLOAD_BYTES:
                active.upload_attachment(
                    memo_id, glb_path.read_bytes(),
                    filename="model.glb", mime_type="model/gltf-binary", label="3D-Modell (GLB)",
                )
            source_path = asset.parent / "source.py"
            if source_path.is_file() and source_path.stat().st_size <= 256 * 1024:
                active.upload_attachment(
                    memo_id, source_path.read_bytes(),
                    filename="source.py", mime_type="text/x-python", label="CAD-Quelle (Python)",
                )
        emit_edgeever_event(
            "edgeever.export",
            ok=True,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            source=source,
        )
        return {
            "id": memo_id,
            "memo_id": memo_id,
            "title": str(memo.get("title") or title),
            "url": active.note_url(memo_id),
            "notebook": active.config.notebook,
            "revision": int(memo.get("revision") or 1),
        }
    except (EdgeEverError, OSError, ValueError) as error:
        emit_edgeever_event(
            "edgeever.export",
            ok=False,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            error_type=_classify_error(error),
            source=source,
        )
        return None


def check_health(base_url: str, *, timeout_s: float = 2.0) -> bool:
    """Return True if EdgeEver ``/api/health`` answers HTTP 200."""
    target = str(base_url or "").rstrip("/") + "/api/health"
    if not _valid_http_url(target):
        return False
    try:
        with local_opener().open(target, timeout=timeout_s) as resp:
            resp.read(4096)
            return 200 <= getattr(resp, "status", 0) < 300
    except (OSError, urllib.error.URLError):
        return False


def _resolve_comment_via_powergate(
    current_markdown: str,
    comment: NoteComment,
    *,
    gate_url: str = "",
    timeout_s: float = 90.0,
) -> Tuple[str, str]:
    """Resolve one ``@fluxibri:`` note comment through local Powergate."""
    base = normalize_gate_url(gate_url or None, require_local=True)
    prompt = (
        "Du bearbeitest eine kollaborative Markdown-Notiz.\n"
        f"Nutzer-Kommentar: {comment.instruction}\n\n"
        "Aktuelle Notiz:\n"
        f"{current_markdown[:12000]}\n\n"
        "Antworte auf Deutsch als JSON-Objekt mit genau zwei Schlüsseln: "
        '{"updated_markdown": "...", "note": "kurze Zusammenfassung (max 120 Zeichen)"}. '
        "Behalte alle unveränderten Abschnitte bei, lasse bestehende @fluxibri-Checkboxen unverändert, "
        "schreibe niemals eine neue Zeile die mit @fluxibri beginnt, und erfinde keine unsicheren Fakten."
    )
    body = json.dumps({
        "model": "agent",
        "messages": [
            {"role": "system", "content": "Antworte ausschließlich als gültiges JSON-Objekt."},
            {"role": "user", "content": prompt},
        ],
        "max_tokens": 2048,
        "temperature": 0.2,
    }).encode("utf-8")
    req = urllib.request.Request(
        base + "/v1/chat/completions",
        data=body,
        headers={
            "Content-Type": "application/json",
            "X-Required-Tier": "large",
        },
        method="POST",
    )
    try:
        with local_opener().open(req, timeout=timeout_s) as resp:
            raw_bytes = resp.read(MAX_RESPONSE_BYTES + 1)
            if len(raw_bytes) > MAX_RESPONSE_BYTES:
                raise EdgeEverError("Powergate response exceeded size limit")
            data = json.loads(raw_bytes.decode("utf-8"))
    except (OSError, urllib.error.URLError, ValueError) as error:
        raise EdgeEverError(f"Powergate resolve failed: {error}") from error
    raw = str((((data.get("choices") or [{}])[0].get("message") or {}).get("content")) or "").strip()
    if raw.startswith("```"):
        raw = re.sub(r"^```(?:json)?\s*|\s*```$", "", raw, flags=re.IGNORECASE).strip()
    try:
        parsed = json.loads(raw)
    except ValueError:
        note = raw.replace("\n", " ").strip()[:120] or "erledigt"
        return current_markdown, note
    if not isinstance(parsed, dict):
        return current_markdown, "erledigt"
    updated = parsed.get("updated_markdown")
    note = str(parsed.get("note") or "erledigt").replace("\n", " ").strip()[:140]
    if isinstance(updated, str) and updated.strip():
        existing_lines = set(str(current_markdown or "").splitlines())
        cleaned_lines = []
        for ln in updated.splitlines():
            if ln not in existing_lines and _COMMENT_RE.match(ln):
                m = _COMMENT_RE.match(ln)
                cleaned_lines.append(f"{m.group('indent') or ''}{m.group('bullet') or ''}{m.group('text').strip()}")
            else:
                cleaned_lines.append(ln)
        updated = "\n".join(cleaned_lines) + ("\n" if updated.endswith("\n") else "")
        from fluxibri.answer_sources import find_unverified_urls
        flagged = find_unverified_urls(
            updated,
            allowed_text="\n".join([current_markdown, comment.instruction]),
        )
        if flagged:
            warn = f" (note: check {len(flagged)} unverified URL(s))"
            note = (note[: max(0, 140 - len(warn))] + warn).strip()
        return updated, note
    return current_markdown, note


def main(argv: Optional[Sequence[str]] = None) -> int:
    import argparse

    parser = argparse.ArgumentParser(description="Fluxibri EdgeEver MCP bridge CLI")
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("status", help="Check EdgeEver configuration and health (no secrets printed)")
    login = sub.add_parser("login", help="Inspect stored EdgeEver login or copy password to clipboard")
    login.add_argument("--copy", action="store_true", help="Copy password straight to clipboard without printing it")
    login.add_argument("--json", action="store_true", help="Emit JSON metadata (never includes password)")
    res = sub.add_parser("resolve", help="Process open [ ] @fluxibri: comments on a note")
    res.add_argument("--memo", default="", help="EdgeEver memo ID")
    res.add_argument("--url", default="", help="EdgeEver memo URL (/memos/<id>)")
    res.add_argument("--gate", default="", help="Local Powergate URL")
    args = parser.parse_args(argv)

    cfg = load_edgeever_config()
    if args.command == "status":
        login_meta = load_edgeever_login_meta()
        if cfg is None:
            print(json.dumps({
                "configured": False,
                "reachable": False,
                "url": "",
                "notebook": DEFAULT_NOTEBOOK,
                "has_login": login_meta["has_login"],
                "username": login_meta["username"],
                "login_store": login_meta["store"],
            }))
            return 0
        t0 = time.monotonic()
        reachable = check_health(cfg.base_url)
        elapsed_ms = (time.monotonic() - t0) * 1000.0
        emit_edgeever_event(
            "edgeever.status",
            ok=reachable,
            duration_ms=elapsed_ms,
            error_type="" if reachable else "unreachable",
            source="cli",
        )
        print(json.dumps({
            "configured": True,
            "reachable": reachable,
            "url": cfg.base_url,
            "notebook": cfg.notebook,
            "has_login": login_meta["has_login"],
            "username": login_meta["username"],
            "login_store": login_meta["store"],
        }))
        return 0

    if args.command == "login":
        meta = load_edgeever_login_meta()
        copied = False
        if not meta["has_login"]:
            if args.json:
                print(json.dumps({"ok": False, "has_login": False, "username": "", "store": "", "copied": False}))
            else:
                print("No EdgeEver login saved. Run `fluxibri workspace install`.")
            return 1
        if args.copy:
            creds = load_edgeever_login()
            if creds is None:
                emit_edgeever_event("edgeever.login_copy", ok=False, error_type="login_missing", source="cli")
                if args.json:
                    print(json.dumps({"ok": False, "has_login": False, "username": "", "store": "", "copied": False}))
                else:
                    print("The EdgeEver password could not be read from secure storage.")
                return 1
            copied = _copy_to_clipboard(creds[1])
            emit_edgeever_event(
                "edgeever.login_copy",
                ok=copied,
                error_type="" if copied else "clipboard_unavailable",
                source="cli",
            )
            if not copied and not args.json:
                print("Clipboard unavailable. Use the Login button in Fluxibri.app.")
                return 1
        if args.json:
            print(json.dumps({
                "ok": True if (not args.copy or copied) else False,
                "has_login": True,
                "username": meta["username"],
                "store": meta["store"],
                "copied": copied,
            }))
        else:
            store_label = "macOS Keychain" if meta["store"] == "keychain" else meta["store"]
            print(f"Username: {meta['username']}")
            print(f"Storage:  {store_label}")
            if copied:
                print("Password copied to clipboard (not displayed).")
            else:
                print("Copy password: `fluxibri workspace login --copy` or 'Copy login' in Fluxibri.app.")
        return 0 if (not args.copy or copied) else 1

    if cfg is None:
        emit_edgeever_event("edgeever.resolve", ok=False, error_type="not_configured", source="cli")
        print(json.dumps({"ok": False, "error": "EdgeEver is not configured (~/.fluxibri/edgeever.json missing)."}))
        return 1
    memo_id = str(args.memo or "").strip() or _extract_memo_id(args.url)
    client = EdgeEverClient(cfg)
    t0 = time.monotonic()
    try:
        resolver = lambda md, comment: _resolve_comment_via_powergate(
            md, comment, gate_url=args.gate
        )
        if memo_id:
            result = process_note_comments(client, memo_id, resolver_fn=resolver)
        else:
            # EdgeEver SPA keeps window.location at "/" — scan the configured notebook.
            result = process_notebook_comments(client, resolver_fn=resolver)
        emit_edgeever_event(
            "edgeever.resolve",
            ok=True,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            handled=int(result.get("handled") or 0),
            source="cli",
        )
        print(json.dumps({"ok": True, **result}, ensure_ascii=False))
        return 0
    except EdgeEverError as error:
        emit_edgeever_event(
            "edgeever.resolve",
            ok=False,
            duration_ms=(time.monotonic() - t0) * 1000.0,
            error_type=_classify_error(error),
            source="cli",
        )
        print(json.dumps({"ok": False, "error": str(error)[:240]}, ensure_ascii=False))
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
