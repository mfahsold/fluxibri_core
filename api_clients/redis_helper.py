"""
Kleine Hilfs­klasse für JSON-basierte Pub/Sub- und KV-Operationen auf Redis.
Voraussetzung: Redis ≥ 6.2, da `GETDEL` genutzt wird.
"""

from __future__ import annotations

import json
from typing import Any, Dict, Iterator, List, Optional

import redis


class RedisHelper:
    def __init__(self, url: str) -> None:
        # decode_responses=True → Strings statt Bytes
        self._r: redis.Redis = redis.Redis.from_url(url, decode_responses=True)

    # ------------------------------------------------------------------
    # Pub / Sub
    # ------------------------------------------------------------------
    def publish(self, channel: str, obj: Dict[str, Any]) -> None:
        """Objekt als JSON serialisieren und in `channel` veröffentlichen."""
        self._r.publish(channel, json.dumps(obj))

    def iter_pubsub(self, channel: str) -> Iterator[Dict[str, Any]]:
        """
        Blockierender Generator: liefert decodierte JSON-Nachrichten,
        sobald etwas auf `channel` publiziert wird.
        """
        pubsub = self._r.pubsub()
        pubsub.subscribe(channel)
        for msg in pubsub.listen():
            if msg.get("type") == "message":
                yield json.loads(msg["data"])

    # ------------------------------------------------------------------
    # Key-Value-Helpers
    # ------------------------------------------------------------------
    def push_json(self, key: str, obj: Dict[str, Any]) -> None:
        """Setzt `key` → `obj` (als JSON)."""
        self._r.set(key, json.dumps(obj))

    def pop_json(self, key: str) -> Optional[Dict[str, Any]]:
        """
        Atomares *GET + DEL* für einen einzelnen Key.
        Erfordert Redis ≥ 6.2 (`GETDEL`-Befehl).
        """
        raw = self._r.getdel(key)  # type: ignore[attr-defined]
        return json.loads(raw) if raw else None

    def pop_json_multi(self, keys: List[str]) -> Dict[str, Any]:
        """
        Atomar mehrere Keys holen und löschen.
        Gibt nur die existierenden Keys als Dict zurück.
        """
        if not keys:
            return {}

        with self._r.pipeline() as pipe:
            # Mehrere GETDEL in einem RTT
            for k in keys:
                pipe.getdel(k)  # type: ignore[attr-defined]
            raw_values = pipe.execute()

        return {
            k: json.loads(v)           # decode JSON
            for k, v in zip(keys, raw_values)
            if v is not None           # nur vorhandene Keys
        }
