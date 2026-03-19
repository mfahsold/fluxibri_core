"""
title: Fluxibri Knowledge Navigator Pipe
author: Fluxibri AI Agent
version: 1.0
required_open_webui_version: 0.8.0
description: Retrieval-first Pipe model for book-grounded answers from Cognee before calling the downstream LLM.
"""

from __future__ import annotations

import json
from typing import Any

import requests
from pydantic import BaseModel, Field


class Pipe:
    class Valves(BaseModel):
        COGNEE_PROXY_URL: str = Field(
            default="http://cognee-mcp-user-proxy.default.svc.cluster.local:8010",
            description="Cognee MCP user proxy base URL.",
        )
        LLM_BASE_URL: str = Field(
            default="http://litellm.llama-box-system.svc.cluster.local:4000/v1",
            description="OpenAI-compatible LiteLLM endpoint.",
        )
        LLM_API_KEY: str = Field(
            default="sk-no-key-required",
            description="API key for the downstream OpenAI-compatible endpoint.",
        )
        LLM_MODEL: str = Field(
            default="heavy",
            description="Downstream model used after retrieval.",
        )
        SEARCH_SCOPE: str = Field(
            default="hybrid",
            description="Cognee proxy search scope: personal, org, or hybrid.",
        )
        SEARCH_TYPE: str = Field(
            default="CHUNKS",
            description="Cognee search mode.",
        )
        TOP_K: int = Field(
            default=8,
            description="Maximum number of retrieval hits requested from Cognee.",
        )
        MAX_CONTEXT_RESULTS: int = Field(
            default=6,
            description="Maximum number of excerpts forwarded to the LLM.",
        )
        MAX_HISTORY_MESSAGES: int = Field(
            default=6,
            description="How many recent conversation messages to preserve.",
        )
        CONNECT_TIMEOUT_S: int = Field(
            default=10,
            description="HTTP connect timeout in seconds.",
        )
        RESPONSE_TIMEOUT_S: int = Field(
            default=90,
            description="HTTP read timeout in seconds.",
        )

    def __init__(self):
        self.type = "pipe"
        self.id = "fluxibri_knowledge_navigator_pipe"
        self.name = "Fluxibri Knowledge Navigator"
        self.valves = self.Valves()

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

    def _proxy_headers(self, user: Any) -> dict[str, str]:
        headers = {
            "Accept": "application/json",
            "Content-Type": "application/json",
            "X-User-ID": self._user_id(user),
            "X-User-Role": self._user_role(user),
        }
        groups = self._user_groups(user)
        if groups:
            headers["X-User-Groups"] = groups
        return headers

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

    def _message_has_image(self, message: dict[str, Any]) -> bool:
        content = message.get("content", "")
        if isinstance(content, list):
            for item in content:
                if isinstance(item, dict) and item.get("type") == "image_url":
                    return True
        return False

    def _message_text(self, message: dict[str, Any]) -> str:
        content = message.get("content", "")
        if isinstance(content, str):
            return content.strip()
        if isinstance(content, list):
            parts = []
            for item in content:
                if not isinstance(item, dict):
                    continue
                if item.get("type") == "text" and item.get("text"):
                    parts.append(str(item["text"]).strip())
            return "\n".join(part for part in parts if part).strip()
        return str(content).strip()

    def _last_user_message(self, body: dict[str, Any]) -> tuple[str, bool]:
        messages = body.get("messages") or []
        for message in reversed(messages):
            if message.get("role") != "user":
                continue
            has_image = self._message_has_image(message)
            content = self._message_text(message)
            if content or has_image:
                return content, has_image
        return "", False

    def _recent_user_context(self, body: dict[str, Any]) -> str:
        messages = body.get("messages") or []
        user_messages = []
        for message in messages:
            if message.get("role") != "user":
                continue
            content = self._message_text(message)
            if content:
                user_messages.append(content)
        return "\n".join(user_messages[-2:])

    def _normalized_top_k(self, body: dict[str, Any]) -> int:
        params = body.get("params") or {}
        candidate = params.get("top_k", self.valves.TOP_K)
        try:
            value = int(candidate)
        except (TypeError, ValueError):
            value = self.valves.TOP_K
        return max(1, min(value, 12))

    def _search_knowledge(self, query: str, body: dict[str, Any], user: Any) -> dict[str, Any]:
        timeout = (self.valves.CONNECT_TIMEOUT_S, self.valves.RESPONSE_TIMEOUT_S)
        params = body.get("params") or {}
        payload = {
            "search_query": query,
            "search_type": str(params.get("search_type") or self.valves.SEARCH_TYPE).strip().upper(),
            "top_k": self._normalized_top_k(body),
        }
        response = requests.post(
            f"{self.valves.COGNEE_PROXY_URL.rstrip('/')}/search",
            params={"scope": str(params.get("search_scope") or self.valves.SEARCH_SCOPE).strip().lower()},
            headers=self._proxy_headers(user),
            json=payload,
            timeout=timeout,
        )
        response.raise_for_status()
        return response.json()

    def _coerce_results(self, payload: dict[str, Any]) -> list[dict[str, Any]]:
        raw_results = payload.get("results") or []
        if not isinstance(raw_results, list):
            return []
        return [item for item in raw_results if isinstance(item, dict)][: self.valves.MAX_CONTEXT_RESULTS]

    def _extract_candidate_text(self, item: dict[str, Any], *keys: str) -> str:
        for key in keys:
            value = item.get(key)
            if isinstance(value, str) and value.strip():
                return value.strip()
        metadata = item.get("metadata")
        if isinstance(metadata, dict):
            for key in keys:
                value = metadata.get(key)
                if isinstance(value, str) and value.strip():
                    return value.strip()
        return ""

    def _build_context_blocks(self, results: list[dict[str, Any]]) -> list[str]:
        blocks = []
        for index, item in enumerate(results, start=1):
            excerpt = self._extract_candidate_text(
                item,
                "text",
                "content",
                "chunk",
                "snippet",
                "summary",
                "description",
                "value",
            )
            if not excerpt:
                excerpt = json.dumps(item, ensure_ascii=True)
            source = self._extract_candidate_text(item, "source", "title", "name", "document", "filename") or "unknown"
            dataset = self._extract_candidate_text(item, "dataset", "dataset_name") or str(item.get("dataset") or item.get("dataset_name") or "unknown")
            scope = self._extract_candidate_text(item, "scope") or str(item.get("scope") or "unknown")
            blocks.append(
                "\n".join(
                    [
                        f"[Q{index}] scope={scope}; dataset={dataset}; source={source}",
                        f"Excerpt: {excerpt}",
                    ]
                )
            )
        return blocks

    def _grounding_messages(self, body: dict[str, Any], context_blocks: list[str]) -> list[dict[str, str]]:
        messages = [
            {
                "role": "system",
                "content": (
                    "Du bist Fluxibri Knowledge Navigator. Antworte ausschliesslich auf Basis des bereitgestellten Buchkontexts. "
                    "Wenn der Kontext fuer die Frage nicht ausreicht, sage klar: 'Dazu finde ich in den aktuell durchsuchbaren Buechern keine belastbare Stelle.' "
                    "Erfinde nichts. Verweise auf Belegstellen mit den Kennungen [Q1], [Q2], ... direkt im Satz. "
                    "Falls mehrere Treffer widerspruechlich sind, benenne die Unsicherheit explizit."
                ),
            },
            {
                "role": "system",
                "content": "Buchkontext:\n\n" + "\n\n".join(context_blocks),
            },
        ]

        history = []
        for message in body.get("messages") or []:
            role = message.get("role")
            if role not in {"user", "assistant"}:
                continue
            content = self._message_text(message)
            if not content:
                continue
            history.append({"role": role, "content": content})

        messages.extend(history[-self.valves.MAX_HISTORY_MESSAGES :])
        return messages

    def _call_llm(self, messages: list[dict[str, str]]) -> str:
        response = requests.post(
            f"{self.valves.LLM_BASE_URL.rstrip('/')}/chat/completions",
            headers={
                "Authorization": f"Bearer {self.valves.LLM_API_KEY}",
                "Content-Type": "application/json",
            },
            json={
                "model": self.valves.LLM_MODEL,
                "messages": messages,
                "temperature": 0.1,
                "stream": False,
            },
            timeout=(self.valves.CONNECT_TIMEOUT_S, self.valves.RESPONSE_TIMEOUT_S),
        )
        response.raise_for_status()
        payload = response.json()
        choices = payload.get("choices") or []
        if not choices:
            raise RuntimeError("Downstream LLM returned no choices.")
        message = choices[0].get("message") or {}
        content = message.get("content")
        if isinstance(content, str) and content.strip():
            return content.strip()
        raise RuntimeError("Downstream LLM returned an empty response.")

    def _no_results_response(self) -> str:
        return (
            "Dazu finde ich in den aktuell durchsuchbaren Buechern keine belastbare Stelle. "
            "Bitte formuliere die Frage konkreter oder stelle sicher, dass das relevante Buch bereits ingestiert wurde."
        )

    def _image_not_supported_response(self) -> str:
        return (
            "Der Fluxibri Knowledge Navigator kann derzeit keine Bild-Eingaben verarbeiten. "
            "Dieses Modell ist auf Text-basierte Retrieval-Augaben spezialisiert. "
            "Bitte stellen Sie Ihre Frage als Text oder nutzen Sie ein Vision-Modell fuer Bildanalysen."
        )

    async def pipe(self, body: dict, __user__: dict | None = None, __event_emitter__=None) -> str:
        user = __user__ or {}
        last_user_message, has_image = self._last_user_message(body)
        
        if has_image:
            await self._emit_status(__event_emitter__, "Bild-Eingabe erkannt.", done=True)
            return self._image_not_supported_response()
        
        if not last_user_message:
            return "Ich habe keine Benutzerfrage erhalten."

        search_query = self._recent_user_context(body) or last_user_message

        try:
            await self._emit_status(__event_emitter__, "Suche in den ingestierten Buechern...")
            search_payload = self._search_knowledge(search_query, body, user)
            results = self._coerce_results(search_payload)

            if not results:
                await self._emit_status(__event_emitter__, "Keine belastbaren Buchtreffer gefunden.", done=True)
                return self._no_results_response()

            await self._emit_status(__event_emitter__, "Erzeuge belegte Antwort aus Buchtreffern...")
            context_blocks = self._build_context_blocks(results)
            messages = self._grounding_messages(body, context_blocks)
            answer = self._call_llm(messages)
            await self._emit_status(__event_emitter__, "Buchgestuetzte Antwort bereit.", done=True)
            return answer
        except requests.HTTPError as exc:
            status = exc.response.status_code if exc.response is not None else "unknown"
            detail = exc.response.text[:500] if exc.response is not None else str(exc)
            await self._emit_status(__event_emitter__, "Fehler bei der Buchsuche.", done=True)
            return f"Die Buchsuche ist fehlgeschlagen (HTTP {status}). Details: {detail}"
        except Exception as exc:
            await self._emit_status(__event_emitter__, "Fehler bei der Buchsuche.", done=True)
            return f"Die buchgestuetzte Antwort konnte nicht erzeugt werden: {exc}"