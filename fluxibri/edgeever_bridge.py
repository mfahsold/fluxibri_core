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
import json
import os
from pathlib import Path
import re
from typing import Any, Callable, Dict, List, Optional, Sequence, Tuple
import urllib.error
import urllib.parse
import urllib.request

DEFAULT_NOTEBOOK = "Fluxibri Workspace"
DEFAULT_CONFIG_PATH = Path.home() / ".fluxibri" / "edgeever.json"
DEFAULT_TIMEOUT_S = 15.0

_COMMENT_RE = re.compile(
    r"^(?P<indent>[ \t]*)(?P<bullet>[-*]\s+)?\[\s\]\s*@fluxibri\s*:\s*(?P<text>.+?)\s*$",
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


def load_edgeever_config(path: Optional[Path] = None) -> Optional[EdgeEverConfig]:
    """Load EdgeEver settings from env vars or ``~/.fluxibri/edgeever.json``."""
    env_url = str(os.environ.get("EDGEEVER_URL") or "").strip()
    env_token = str(os.environ.get("EDGEEVER_TOKEN") or "").strip()
    env_notebook = str(os.environ.get("EDGEEVER_NOTEBOOK") or "").strip()
    env_enabled = os.environ.get("FLUXIBRI_EDGEEVER")
    if env_enabled is not None and env_enabled.strip() == "0":
        return None
    if env_url and env_token:
        return EdgeEverConfig(
            url=env_url,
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
    url = str(raw.get("url") or "").strip()
    token = str(raw.get("token") or "").strip()
    notebook = str(raw.get("notebook") or env_notebook or DEFAULT_NOTEBOOK).strip()
    if not url or not token:
        return None
    return EdgeEverConfig(url=url, token=token, notebook=notebook, enabled=True)


def parse_fluxibri_comments(markdown: str) -> List[NoteComment]:
    """Find open ``[ ] @fluxibri: ...`` comment items inside a Markdown note."""
    comments: List[NoteComment] = []
    for idx, line in enumerate(str(markdown or "").splitlines()):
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
        body = json.dumps(payload).encode("utf-8")
        req = urllib.request.Request(url, data=body, headers=headers, method="POST")
        try:
            with urllib.request.urlopen(req, timeout=timeout_s) as resp:
                resp_headers = {k.lower(): v for k, v in resp.headers.items()}
                raw = resp.read().decode("utf-8")
                return raw, resp_headers.get("content-type", ""), resp_headers
        except urllib.error.HTTPError as error:
            detail = ""
            try:
                detail = error.read().decode("utf-8")[:300]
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
        for item in self.list_notebooks():
            item_name = str(item.get("name") or item.get("title") or "").strip().casefold()
            if item_name == target:
                return str(item.get("id") or "")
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
            "content": str(content or ""),
        }
        if notebook_id:
            args["notebookId"] = notebook_id
        if tags:
            args["tags"] = list(tags)
        data = self.call_tool("create_memo", args)
        if isinstance(data, dict) and isinstance(data.get("memo"), dict):
            return data["memo"]
        return data if isinstance(data, dict) else {"result": data}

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
            "content": str(content or ""),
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
        args: Dict[str, Any] = {
            "title": str(title or "").strip()[:200] or "Fluxibri Table",
            "fields": list(fields),
            "trackHistory": bool(track_history),
        }
        if notebook_id:
            args["notebookId"] = notebook_id
        data = self.call_tool("create_table_memo", args)
        if isinstance(data, dict) and isinstance(data.get("memo"), dict):
            return data["memo"]
        return data if isinstance(data, dict) else {}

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
    content = str(memo.get("content") or "")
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
