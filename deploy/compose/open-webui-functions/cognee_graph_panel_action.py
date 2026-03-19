"""
title: Cognee Knowledge Actions
author: Fluxibri AI Agent
version: 1.1
required_open_webui_version: 0.8.0
icon_url: data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMjQiIGhlaWdodD0iMjQiIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbD0ibm9uZSIgeG1sbnM9Imh0dHA6Ly93d3cudzMub3JnLzIwMDAvc3ZnIj48cGF0aCBkPSJNMTIgM0w0IDE3aDE2TDEyIDNaIiBzdHJva2U9ImN1cnJlbnRDb2xvciIgc3Ryb2tlLXdpZHRoPSIyIiBzdHJva2UtbGluZWNhcD0icm91bmQiIHN0cm9rZS1saW5lam9pbj0icm91bmQiLz48cGF0aCBkPSJNMTIgMTF2NCBNMTIgMTlhLjAxLjAxIDAgMSAwIDAtLjAyYS4wMS4wMSAwIDAgMCAwIC4wMloiIHN0cm9rZT0iY3VycmVudENvbG9yIiBzdHJva2Utd2lkdGg9IjIiIHN0cm9rZS1saW5lY2FwPSJyb3VuZCIvPjwvc3ZnPg==
description: Native Fluxibri action bundle for deterministic Cognee access. Includes a knowledge snapshot card and an inline graph panel for the current user.
"""

import json
import re
import time
from html import escape
from typing import Any
from urllib.error import HTTPError, URLError
from urllib.parse import urljoin
from urllib.request import Request, urlopen

from fastapi.responses import HTMLResponse
from pydantic import BaseModel, Field


class Action:
    actions = [
        {
            "id": "snapshot",
            "name": "Knowledge Snapshot",
            "icon_url": "data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMjQiIGhlaWdodD0iMjQiIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbD0ibm9uZSIgeG1sbnM9Imh0dHA6Ly93d3cudzMub3JnLzIwMDAvc3ZnIj48cmVjdCB4PSI0IiB5PSI1IiB3aWR0aD0iMTYiIGhlaWdodD0iMTQiIHJ4PSIyIiBzdHJva2U9ImN1cnJlbnRDb2xvciIgc3Ryb2tlLXdpZHRoPSIyIi8+PHBhdGggZD0iTTggOWg4TTEyIDEzSDgiIHN0cm9rZT0iY3VycmVudENvbG9yIiBzdHJva2Utd2lkdGg9IjIiIHN0cm9rZS1saW5lY2FwPSJyb3VuZCIvPjwvc3ZnPg==",
        },
        {
            "id": "graph",
            "name": "Knowledge Graph",
            "icon_url": "data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMjQiIGhlaWdodD0iMjQiIHZpZXdCb3g9IjAgMCAyNCAyNCIgZmlsbD0ibm9uZSIgeG1sbnM9Imh0dHA6Ly93d3cudzMub3JnLzIwMDAvc3ZnIj48Y2lyY2xlIGN4PSI3IiBjeT0iNyIgcj0iMi41IiBzdHJva2U9ImN1cnJlbnRDb2xvciIgc3Ryb2tlLXdpZHRoPSIyIi8+PGNpcmNsZSBjeD0iMTciIGN5PSI3IiByPSIyLjUiIHN0cm9rZT0iY3VycmVudENvbG9yIiBzdHJva2Utd2lkdGg9IjIiLz48Y2lyY2xlIGN4PSIxMiIgY3k9IjE3IiByPSIyLjUiIHN0cm9rZT0iY3VycmVudENvbG9yIiBzdHJva2Utd2lkdGg9IjIiLz48cGF0aCBkPSJNOS4zIDE2bDYuNC02IE04LjkgOGg2LjIiIHN0cm9rZT0iY3VycmVudENvbG9yIiBzdHJva2Utd2lkdGg9IjIiIHN0cm9rZS1saW5lY2FwPSJyb3VuZCIvPjwvc3ZnPg==",
        },
    ]

    def __init__(self):
        self.valves = self.Valves()

    class Valves(BaseModel):
        COGNEE_PROXY_URL: str = Field(
            default="http://cognee-mcp-user-proxy.default.svc.cluster.local:8010",
            description="Cognee MCP user proxy base URL.",
        )
        COGNEE_GRAPH_URL: str = Field(
            default="https://cognee.fluxibri.lan",
            description="Base URL of the externally reachable Cognee graph visualizer.",
        )
        CONNECT_TIMEOUT_S: int = Field(
            default=10,
            description="Timeout for opening the initial SSE session.",
        )
        RESPONSE_TIMEOUT_S: int = Field(
            default=45,
            description="Timeout for waiting on MCP responses.",
        )
        IFRAME_HEIGHT_PX: int = Field(
            default=620,
            description="Preferred iframe height for the embedded graph panel.",
        )
        SNAPSHOT_PREVIEW_LINES: int = Field(
            default=6,
            description="How many preview lines to show in the knowledge snapshot card.",
        )

    def _user_value(self, user: Any, *keys: str) -> str:
        for key in keys:
            if isinstance(user, dict):
                value = user.get(key)
            else:
                value = getattr(user, key, None)
            if value:
                return str(value)
        return ""

    def _user_id(self, user: Any) -> str:
        return self._user_value(user, "id", "user_id", "sub", "email") or "anonymous"

    def _user_role(self, user: Any) -> str:
        return self._user_value(user, "role") or "user"

    def _user_groups(self, user: Any) -> str:
        if isinstance(user, dict):
            groups = user.get("groups") or user.get("group") or []
        else:
            groups = getattr(user, "groups", None) or getattr(user, "group", None) or []
        if isinstance(groups, str):
            return groups
        if isinstance(groups, list):
            return ",".join(str(item) for item in groups if item)
        return ""

    def _graph_url(self, user: Any) -> str:
        return f"{self.valves.COGNEE_GRAPH_URL.rstrip('/')}/graphs/{self._user_id(user)}"

    def _proxy_headers(self, user: Any, accept: str) -> dict[str, str]:
        headers = {
            "Accept": accept,
            "X-User-ID": self._user_id(user),
            "X-User-Role": self._user_role(user),
        }
        groups = self._user_groups(user)
        if groups:
            headers["X-User-Groups"] = groups
        return headers

    def _open_sse_session(self, user: Any):
        request = Request(
            self.valves.COGNEE_PROXY_URL.rstrip("/") + "/sse",
            headers=self._proxy_headers(user, "text/event-stream"),
            method="GET",
        )
        response = urlopen(request, timeout=self.valves.CONNECT_TIMEOUT_S)
        event_name = ""
        deadline = time.time() + self.valves.RESPONSE_TIMEOUT_S

        while time.time() < deadline:
            raw = response.readline()
            if not raw:
                raise RuntimeError("Cognee SSE stream ended before returning a session endpoint.")

            line = raw.decode("utf-8", errors="replace").strip()
            if not line or line.startswith(":"):
                continue
            if line.startswith("event:"):
                event_name = line.split(":", 1)[1].strip()
                continue
            if line.startswith("data:") and event_name == "endpoint":
                endpoint_path = line.split(":", 1)[1].strip()
                return response, endpoint_path

        raise TimeoutError("Timed out while waiting for the Cognee MCP session endpoint.")

    def _post_json(self, url: str, payload: dict[str, Any], user: Any) -> None:
        data = json.dumps(payload).encode("utf-8")
        headers = self._proxy_headers(user, "application/json")
        headers["Content-Type"] = "application/json"
        request = Request(url, data=data, headers=headers, method="POST")
        with urlopen(request, timeout=self.valves.CONNECT_TIMEOUT_S) as response:
            response.read()

    def _await_rpc_result(self, response, target_id: int) -> dict[str, Any]:
        event_name = ""
        deadline = time.time() + self.valves.RESPONSE_TIMEOUT_S

        while time.time() < deadline:
            raw = response.readline()
            if not raw:
                raise RuntimeError("Cognee SSE stream ended before returning the requested message.")

            line = raw.decode("utf-8", errors="replace").strip()
            if not line or line.startswith(":"):
                continue
            if line.startswith("event:"):
                event_name = line.split(":", 1)[1].strip()
                continue
            if not line.startswith("data:") or event_name != "message":
                continue

            payload = json.loads(line.split(":", 1)[1].strip())
            if payload.get("id") == target_id:
                return payload

        raise TimeoutError("Timed out while waiting for the Cognee MCP response.")

    def _call_mcp_tool(self, tool_name: str, arguments: dict[str, Any], user: Any) -> dict[str, Any]:
        response, endpoint_path = self._open_sse_session(user)
        try:
            messages_url = urljoin(self.valves.COGNEE_PROXY_URL.rstrip("/") + "/", endpoint_path.lstrip("/"))
            self._post_json(
                messages_url,
                {
                    "jsonrpc": "2.0",
                    "id": 1,
                    "method": "initialize",
                    "params": {
                        "protocolVersion": "2024-11-05",
                        "capabilities": {},
                        "clientInfo": {"name": "open-webui-cognee-action", "version": "1.1"},
                    },
                },
                user,
            )
            self._await_rpc_result(response, 1)

            self._post_json(
                messages_url,
                {"jsonrpc": "2.0", "method": "notifications/initialized", "params": {}},
                user,
            )

            self._post_json(
                messages_url,
                {
                    "jsonrpc": "2.0",
                    "id": 2,
                    "method": "tools/call",
                    "params": {"name": tool_name, "arguments": arguments},
                },
                user,
            )
            return self._await_rpc_result(response, 2)
        finally:
            try:
                response.close()
            except Exception:
                pass

    def _extract_text(self, payload: dict[str, Any]) -> str:
        result = payload.get("result", {})
        content = result.get("content", [])
        texts = []
        for item in content:
            if isinstance(item, dict) and item.get("type") == "text":
                text = str(item.get("text", "")).strip()
                if text:
                    texts.append(text)
        if texts:
            return "\n\n".join(texts)
        if "error" in payload:
            return str(payload["error"])
        return json.dumps(payload, ensure_ascii=True, indent=2)

    def _parse_dataset_inventory(self, text: str) -> list[dict[str, str]]:
        datasets: list[dict[str, str]] = []
        current: dict[str, str] | None = None

        for raw_line in text.splitlines():
            line = raw_line.strip()
            if not line or set(line) == {"="}:
                continue

            if re.match(r"^\d+\.\s+", line):
                if current and current.get("id"):
                    datasets.append(current)

                name = re.sub(r"^\d+\.\s+", "", line).strip()
                if name.startswith("📁"):
                    name = name[1:].strip()
                current = {"name": name}
                continue

            if current is None:
                continue

            lower = line.lower()
            if lower.startswith("dataset id:"):
                current["id"] = line.split(":", 1)[1].strip()
            elif lower.startswith("created:"):
                current["created"] = line.split(":", 1)[1].strip()

        if current and current.get("id"):
            datasets.append(current)

        return datasets

    def _select_preview_dataset(self, datasets: list[dict[str, str]], user: Any) -> dict[str, str] | None:
        if not datasets:
            return None

        preferred_name = f"user_{self._user_id(user)}"
        for candidate in datasets:
            if candidate.get("name") == preferred_name:
                return candidate

        for candidate in datasets:
            if candidate.get("name") == "user_anonymous":
                return candidate

        return datasets[0]

    def _summarize_dataset_text(self, text: str, preview_limit: int) -> tuple[str, list[str]]:
        count_line = ""
        preview_lines: list[str] = []
        started = False

        for raw_line in text.splitlines():
            line = raw_line.strip()
            if not line:
                continue

            lower = line.lower()
            if lower.startswith("data items:"):
                count_line = line
                started = True
                continue

            if not started:
                continue

            if lower.startswith("dataset id:") or lower.startswith("created:"):
                continue

            if line.startswith("[Open my knowledge graph]"):
                break

            preview_lines.append(line)
            if len(preview_lines) >= preview_limit:
                break

        return count_line, preview_lines

    async def _emit_status(self, event_emitter, description: str, done: bool = False) -> None:
        if not event_emitter:
            return
        await event_emitter(
            {
                "type": "status",
                "data": {
                    "description": description,
                    "done": done,
                    "hidden": False,
                },
            }
        )

    async def _emit_notification(self, event_emitter, level: str, content: str) -> None:
        if not event_emitter:
            return
        await event_emitter(
            {
                "type": "notification",
                "data": {
                    "type": level,
                    "content": content,
                },
            }
        )

    def _shell_html(self, title: str, intro: str, body_html: str, cta_label: str, cta_url: str) -> str:
        safe_title = escape(title)
        safe_intro = escape(intro)
        safe_cta_label = escape(cta_label)
        safe_cta_url = escape(cta_url, quote=True)
        return f"""<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{safe_title}</title>
  <style>
    :root {{
      color-scheme: dark;
      --panel-bg: #08111f;
      --panel-card: linear-gradient(180deg, rgba(11, 20, 37, 0.96), rgba(8, 17, 31, 0.98));
      --panel-border: rgba(147, 197, 253, 0.18);
      --panel-text: #e6eef8;
      --panel-muted: #9db2c8;
      --panel-accent: #7dd3fc;
      --panel-accent-2: #bfdbfe;
      --panel-shadow: 0 24px 60px rgba(2, 8, 23, 0.45);
      --panel-radius: 18px;
    }}
    * {{ box-sizing: border-box; }}
    body {{
      margin: 0;
      padding: 18px;
      background:
        radial-gradient(circle at top left, rgba(125, 211, 252, 0.16), transparent 34%),
        radial-gradient(circle at top right, rgba(191, 219, 254, 0.14), transparent 28%),
        var(--panel-bg);
      color: var(--panel-text);
      font: 15px/1.5 "Segoe UI", "Helvetica Neue", sans-serif;
    }}
    .shell {{
      max-width: 1120px;
      margin: 0 auto;
      display: grid;
      gap: 14px;
    }}
    .hero, .card {{
      background: var(--panel-card);
      border: 1px solid var(--panel-border);
      border-radius: var(--panel-radius);
      box-shadow: var(--panel-shadow);
    }}
    .hero {{
      padding: 18px 20px;
      display: grid;
      gap: 10px;
    }}
    .eyebrow {{
      text-transform: uppercase;
      letter-spacing: 0.12em;
      font-size: 11px;
      color: var(--panel-accent);
      margin: 0;
    }}
    h1 {{
      margin: 0;
      font-size: clamp(24px, 4vw, 34px);
      line-height: 1.1;
      letter-spacing: -0.03em;
    }}
    p {{
      margin: 0;
      color: var(--panel-muted);
    }}
    .toolbar {{
      display: flex;
      flex-wrap: wrap;
      gap: 10px;
      align-items: center;
    }}
    .pill {{
      display: inline-flex;
      align-items: center;
      gap: 8px;
      padding: 8px 12px;
      border-radius: 999px;
      border: 1px solid rgba(191, 219, 254, 0.14);
      background: rgba(15, 23, 42, 0.55);
      color: var(--panel-text);
      font-size: 13px;
    }}
    .cta {{
      display: inline-flex;
      align-items: center;
      justify-content: center;
      min-height: 42px;
      padding: 0 16px;
      border-radius: 999px;
      color: #08111f;
      background: linear-gradient(135deg, var(--panel-accent), var(--panel-accent-2));
      text-decoration: none;
      font-weight: 600;
    }}
    .card {{
      overflow: hidden;
      padding: 18px 20px;
    }}
    .grid {{
      display: grid;
      gap: 12px;
      grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
    }}
    .dataset {{
      padding: 14px;
      border-radius: 14px;
      border: 1px solid rgba(191, 219, 254, 0.14);
      background: rgba(15, 23, 42, 0.55);
    }}
    .dataset strong {{
      display: block;
      margin-bottom: 6px;
      font-size: 15px;
    }}
    .dataset code, code {{
      font-family: ui-monospace, "SFMono-Regular", monospace;
      font-size: 12px;
      color: var(--panel-accent-2);
      word-break: break-all;
    }}
    ul {{
      margin: 10px 0 0;
      padding-left: 18px;
      color: var(--panel-muted);
    }}
    li + li {{
      margin-top: 6px;
    }}
    iframe {{
      width: 100%;
      height: {max(360, int(self.valves.IFRAME_HEIGHT_PX))}px;
      border: 0;
      background: #050b16;
      border-radius: 14px;
    }}
  </style>
</head>
<body>
  <div class="shell">
    <section class="hero">
      <p class="eyebrow">Fluxibri Knowledge Surface</p>
      <h1>{safe_title}</h1>
      <p>{safe_intro}</p>
      <div class="toolbar">
        <span class="pill">User-scoped Cognee view</span>
        <span class="pill">Native Open WebUI action</span>
        <a class="cta" href="{safe_cta_url}" target="_blank" rel="noreferrer">{safe_cta_label}</a>
      </div>
    </section>
    {body_html}
  </div>
</body>
</html>"""

    def _graph_panel_html(self, user: Any) -> str:
        graph_url = self._graph_url(user)
        user_name = self._user_value(user, "name", "username", "email") or "current user"
        body_html = f"""
<section class="card">
  <iframe src="{escape(graph_url, quote=True)}" loading="lazy" referrerpolicy="strict-origin-when-cross-origin"></iframe>
  <p style="margin-top:12px;">If the embedded panel is blocked by browser or iframe policy, use the dedicated graph tab instead.</p>
</section>"""
        return self._shell_html(
            title="Cognee Knowledge Graph",
            intro=f"Visual graph panel for {user_name}. This view stays inside the chat, while the full graph remains available in a dedicated tab.",
            body_html=body_html,
            cta_label="Open full graph",
            cta_url=graph_url,
        )

    def _snapshot_html(self, user: Any, datasets: list[dict[str, str]], preview_dataset: dict[str, str] | None, preview_text: str) -> str:
        graph_url = self._graph_url(user)
        cards = []
        for dataset in datasets:
            cards.append(
                f"""
<article class="dataset">
  <strong>{escape(dataset.get('name', 'unknown'))}</strong>
  <div><code>{escape(dataset.get('id', 'unknown'))}</code></div>
  <p>{escape(dataset.get('created', 'unknown creation time'))}</p>
</article>"""
            )

        count_line, preview_lines = self._summarize_dataset_text(
            preview_text,
            max(1, int(self.valves.SNAPSHOT_PREVIEW_LINES)),
        )

        preview_bits = []
        if preview_dataset:
            preview_bits.append(
                f"<p><strong>Preview dataset:</strong> {escape(preview_dataset.get('name', 'unknown'))}</p>"
            )
            preview_bits.append(
                f"<p><code>{escape(preview_dataset.get('id', 'unknown'))}</code></p>"
            )
        if count_line:
            preview_bits.append(f"<p>{escape(count_line)}</p>")
        if preview_lines:
            preview_bits.append(
                "<ul>" + "".join(f"<li>{escape(line)}</li>" for line in preview_lines) + "</ul>"
            )

        body_html = f"""
<section class="card">
  <h2 style="margin:0 0 12px;">Visible datasets</h2>
  <div class="grid">{''.join(cards) or '<p>No Cognee datasets are currently visible.</p>'}</div>
</section>
<section class="card">
  <h2 style="margin:0 0 12px;">Default dataset preview</h2>
  {''.join(preview_bits) or '<p>No preview data available.</p>'}
</section>"""

        return self._shell_html(
            title="Cognee Knowledge Snapshot",
            intro="Deterministic snapshot of the current users visible Cognee datasets plus a default dataset preview. This bypasses LLM tool-choice ambiguity and gives the user a stable knowledge entry point.",
            body_html=body_html,
            cta_label="Open graph workspace",
            cta_url=graph_url,
        )

    def _error_html(self, title: str, message: str, user: Any) -> str:
        body_html = f"""
<section class="card">
  <p>{escape(message)}</p>
</section>"""
        return self._shell_html(
            title=title,
            intro="The request reached the Fluxibri Open WebUI action layer, but Cognee returned an operational error.",
            body_html=body_html,
            cta_label="Open graph workspace",
            cta_url=self._graph_url(user),
        )

    async def action(self, body: dict, __user__=None, __id__=None, __event_emitter__=None):
        user = __user__ or {}
        sub_action = __id__ if __id__ not in (None, "cognee_graph_panel") else "graph"

        try:
            if sub_action == "snapshot":
                await self._emit_status(__event_emitter__, "Building Cognee knowledge snapshot...")
                inventory_payload = self._call_mcp_tool("list_data", {}, user)
                inventory_text = self._extract_text(inventory_payload)
                datasets = self._parse_dataset_inventory(inventory_text)
                preview_dataset = self._select_preview_dataset(datasets, user)
                preview_text = ""
                if preview_dataset and preview_dataset.get("id"):
                    await self._emit_status(
                        __event_emitter__,
                        f"Previewing dataset {preview_dataset.get('name', 'unknown')}...",
                    )
                    preview_payload = self._call_mcp_tool(
                        "list_data",
                        {"dataset_id": preview_dataset["id"]},
                        user,
                    )
                    preview_text = self._extract_text(preview_payload)

                await self._emit_notification(__event_emitter__, "success", "Cognee knowledge snapshot is ready.")
                await self._emit_status(__event_emitter__, "Knowledge snapshot ready.", done=True)
                return HTMLResponse(
                    content=self._snapshot_html(user, datasets, preview_dataset, preview_text),
                    headers={"Content-Disposition": "inline"},
                )

            await self._emit_status(__event_emitter__, "Opening Cognee graph panel...")
            await self._emit_notification(__event_emitter__, "success", "Cognee graph panel is ready in the chat.")
            await self._emit_status(__event_emitter__, "Cognee graph panel ready.", done=True)
            return HTMLResponse(
                content=self._graph_panel_html(user),
                headers={"Content-Disposition": "inline"},
            )
        except (HTTPError, URLError, TimeoutError, RuntimeError, ValueError) as exc:
            await self._emit_notification(__event_emitter__, "error", f"Cognee action failed: {exc}")
            await self._emit_status(__event_emitter__, "Cognee action failed.", done=True)
            return HTMLResponse(
                content=self._error_html("Cognee Action Error", str(exc), user),
                headers={"Content-Disposition": "inline"},
            )
