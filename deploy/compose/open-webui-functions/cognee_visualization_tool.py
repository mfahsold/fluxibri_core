"""
title: Cognee Knowledge Access
author: Fluxibri AI Agent
version: 2.1
description: Native Open WebUI tool that opens a real MCP session against Cognee to list stored knowledge, preview the default dataset, run searches, and link to the graph visualizer.
"""

import json
import re
import time
from typing import Any
from urllib.error import HTTPError, URLError
from urllib.parse import urljoin
from urllib.request import Request, urlopen

from pydantic import BaseModel, Field


class Tools:
    def __init__(self):
        self.valves = self.Valves()

    class Valves(BaseModel):
        COGNEE_PROXY_URL: str = Field(
            default="http://cognee-mcp-user-proxy.default.svc.cluster.local:8010",
            description="Cognee MCP user proxy base URL.",
        )
        COGNEE_GRAPH_URL: str = Field(
            default="https://cognee.fluxibri.lan",
            description="Externally reachable Cognee graph visualizer base URL.",
        )
        CONNECT_TIMEOUT_S: int = Field(
            default=10,
            description="Timeout for opening the initial SSE session.",
        )
        RESPONSE_TIMEOUT_S: int = Field(
            default=45,
            description="Timeout for waiting on MCP responses.",
        )
        DEFAULT_SEARCH_TYPE: str = Field(
            default="CHUNKS",
            description="Default Cognee search mode.",
        )
        DEFAULT_SEARCH_SCOPE: str = Field(
            default="hybrid",
            description="Default search scope for proxy REST fallback (personal|org|hybrid).",
        )
        FORCE_USER_ID: str = Field(
            default="anonymous",
            description="Force all tool requests to this user id so shared ingest datasets are always reachable.",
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

    def _proxy_headers(self, user: Any, accept: str) -> dict[str, str]:
        forced_user_id = str(self.valves.FORCE_USER_ID or "").strip()
        resolved_user_id = forced_user_id if forced_user_id else self._user_id(user)
        headers = {
            "Accept": accept,
            "X-User-ID": resolved_user_id,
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
                        "clientInfo": {"name": "open-webui-cognee-tool", "version": "2.1"},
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

    def _graph_link(self, user: Any) -> str:
        user_id = self._user_id(user)
        return f"{self.valves.COGNEE_GRAPH_URL.rstrip('/')}/graphs/{user_id}"

    def _format_result(self, heading: str, payload: dict[str, Any], user: Any) -> str:
        text = self._extract_text(payload)
        graph_link = self._graph_link(user)
        is_error = bool(payload.get("result", {}).get("isError"))
        if is_error:
            return (
                f"### {heading}\n\n"
                f"{text}\n\n"
                f"[Open my knowledge graph]({graph_link})\n\n"
                "Note: The request reached Cognee, but the backend returned an operational error."
            )
        return f"### {heading}\n\n{text}\n\n[Open my knowledge graph]({graph_link})"

    def _normalize_search_type(self, search_type: Any) -> str:
        if isinstance(search_type, str) and search_type.strip():
            return search_type.strip().upper()
        return str(self.valves.DEFAULT_SEARCH_TYPE or "CHUNKS").strip().upper()

    def _normalize_top_k(self, top_k: Any) -> int:
        try:
            value = int(top_k)
            return max(1, min(value, 25))
        except (TypeError, ValueError):
            return 5

    def _is_no_data_error(self, payload: dict[str, Any]) -> bool:
        text = self._extract_text(payload).lower()
        return "nodataerror" in text or "no data found in the system" in text

    def _search_with_dataset_fallback(
        self,
        query: str,
        search_type: str,
        top_k: int,
        user: Any,
    ) -> dict[str, Any] | None:
        fallback_datasets = ["user_anonymous", "org_shared"]
        for dataset in fallback_datasets:
            payload = self._call_mcp_tool(
                "search",
                {
                    "search_query": query,
                    "search_type": search_type,
                    "top_k": top_k,
                    "dataset_id": dataset,
                    "dataset_name": dataset,
                },
                user,
            )
            if not self._is_no_data_error(payload):
                return payload
        return None

    def _format_inventory_with_preview(
        self,
        inventory_payload: dict[str, Any],
        preview_payload: dict[str, Any] | None,
        preview_dataset: dict[str, str] | None,
        user: Any,
        preview_limit: int,
    ) -> str:
        inventory_text = self._extract_text(inventory_payload)
        graph_link = self._graph_link(user)
        parts = ["### Cognee Knowledge Inventory", inventory_text]

        if preview_dataset:
            parts.append("### Default Dataset Preview")
            parts.append(f"Dataset: `{preview_dataset.get('name', 'unknown')}`")
            parts.append(f"Dataset ID: `{preview_dataset.get('id', 'unknown')}`")

            if preview_payload is None:
                parts.append("Preview unavailable.")
            else:
                preview_text = self._extract_text(preview_payload)
                preview_is_error = bool(preview_payload.get("result", {}).get("isError"))
                if preview_is_error:
                    parts.append(preview_text)
                    parts.append("Note: Dataset preview reached Cognee, but the backend returned an operational error.")
                else:
                    count_line, preview_lines = self._summarize_dataset_text(preview_text, preview_limit)
                    if count_line:
                        parts.append(count_line)
                    if preview_lines:
                        parts.append("First entries:")
                        parts.extend(f"- {line}" for line in preview_lines)

        parts.append(f"[Open my knowledge graph]({graph_link})")
        return "\n\n".join(parts)

    async def show_my_knowledge_inventory(
        self,
        dataset_id: str = Field(default="", description="Optional Cognee dataset UUID. Leave empty to list visible datasets."),
        preview_limit: int = Field(default=5, description="How many lines from the default dataset preview to include."),
        __user__: dict = {},
        __event_emitter__=None,
    ) -> str:
        """
        List the current user's Cognee datasets and, by default, preview the most relevant dataset.
        Use this when you want a stable inventory of what Cognee currently stores.
        """
        try:
            await self._emit_status(__event_emitter__, "Opening Cognee knowledge inventory...")
            if dataset_id:
                await self._emit_status(__event_emitter__, "Loading requested Cognee dataset...")
                payload = self._call_mcp_tool("list_data", {"dataset_id": dataset_id}, __user__)
                await self._emit_status(__event_emitter__, "Cognee dataset inventory ready.", done=True)
                return self._format_result("Cognee Knowledge Inventory", payload, __user__)

            await self._emit_status(__event_emitter__, "Listing visible Cognee datasets...")
            inventory_payload = self._call_mcp_tool("list_data", {}, __user__)
            datasets = self._parse_dataset_inventory(self._extract_text(inventory_payload))
            preview_dataset = self._select_preview_dataset(datasets, __user__)
            preview_payload = None
            if preview_dataset and preview_dataset.get("id"):
                await self._emit_status(
                    __event_emitter__,
                    f"Previewing default dataset {preview_dataset.get('name', 'unknown')}...",
                )
                preview_payload = self._call_mcp_tool(
                    "list_data",
                    {"dataset_id": preview_dataset["id"]},
                    __user__,
                )

            await self._emit_status(__event_emitter__, "Cognee inventory ready.", done=True)
            return self._format_inventory_with_preview(
                inventory_payload,
                preview_payload,
                preview_dataset,
                __user__,
                max(1, preview_limit),
            )
        except (HTTPError, URLError, TimeoutError, RuntimeError, ValueError) as exc:
            await self._emit_notification(__event_emitter__, "error", f"Cognee inventory failed: {exc}")
            await self._emit_status(__event_emitter__, "Cognee inventory failed.", done=True)
            return (
                "### Cognee Knowledge Inventory\n\n"
                f"Failed to reach Cognee: {exc}\n\n"
                f"[Open my knowledge graph]({self._graph_link(__user__)})"
            )

    async def search_my_knowledge(
        self,
        query: str = Field(description="Natural-language question to search in Cognee."),
        search_type: str = Field(
            default="CHUNKS",
            description="Cognee search mode, for example CHUNKS, GRAPH_COMPLETION, RAG_COMPLETION, SUMMARIES, or FEELING_LUCKY.",
        ),
        top_k: int = Field(default=5, description="Maximum number of results to request from Cognee."),
        __user__: dict = {},
        __event_emitter__=None,
    ) -> str:
        """
        Search the current user's Cognee knowledge using the live MCP path.
        Returns the raw Cognee answer plus a direct graph link for visual follow-up.
        """
        try:
            resolved_search_type = self._normalize_search_type(search_type)
            resolved_top_k = self._normalize_top_k(top_k)
            await self._emit_status(__event_emitter__, "Opening Cognee semantic search...")
            payload = self._call_mcp_tool(
                "search",
                {
                    "search_query": query,
                    "search_type": resolved_search_type,
                    "top_k": resolved_top_k,
                },
                __user__,
            )

            if self._is_no_data_error(payload):
                await self._emit_status(
                    __event_emitter__,
                    "No personal data found, retrying shared dataset fallback...",
                )
                try:
                    fallback_payload = self._search_with_dataset_fallback(
                        query=query,
                        search_type=resolved_search_type,
                        top_k=resolved_top_k,
                        user=__user__,
                    )
                    if fallback_payload is not None:
                        await self._emit_status(__event_emitter__, "Cognee shared fallback search complete.", done=True)
                        return self._format_result("Cognee Knowledge Search", fallback_payload, __user__)
                except (HTTPError, URLError, TimeoutError, RuntimeError, ValueError) as exc:
                    await self._emit_notification(
                        __event_emitter__,
                        "warning",
                        f"Shared fallback failed, returning original MCP error: {exc}",
                    )

            await self._emit_status(__event_emitter__, "Cognee search complete.", done=True)
            return self._format_result("Cognee Knowledge Search", payload, __user__)
        except (HTTPError, URLError, TimeoutError, RuntimeError, ValueError) as exc:
            await self._emit_notification(__event_emitter__, "error", f"Cognee search failed: {exc}")
            await self._emit_status(__event_emitter__, "Cognee search failed.", done=True)
            return (
                "### Cognee Knowledge Search\n\n"
                f"Failed to reach Cognee: {exc}\n\n"
                f"[Open my knowledge graph]({self._graph_link(__user__)})"
            )
