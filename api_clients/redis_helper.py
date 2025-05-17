"""
Lightweight JSON helper for Redis (≥6.2, GETDEL).
"""

from __future__ import annotations
import json
from typing import Any, Dict, Iterator, List, Optional
import redis


class RedisHelper:
    def __init__(self, url: str) -> None:
        self._r: redis.Redis = redis.Redis.from_url(url, decode_responses=True)

    # ── passthrough ──
    @property
    def client(self) -> redis.Redis:
        return self._r

    # ── Pub/Sub ──
    def publish(self, channel: str, obj: Dict[str, Any]) -> None:
        self._r.publish(channel, json.dumps(obj))

    def iter_pubsub(self, channel: str) -> Iterator[Dict[str, Any]]:
        ps = self._r.pubsub()
        ps.subscribe(channel)
        for msg in ps.listen():
            if msg.get("type") == "message":
                yield json.loads(msg["data"])

    # ── KV ──
    def push_json(self, key: str, obj: Dict[str, Any] | str) -> None:
        self._r.set(key, obj if isinstance(obj, str) else json.dumps(obj))

    def pop_json(self, key: str) -> Optional[Dict[str, Any]]:
        raw = self._r.getdel(key)          # type: ignore[attr-defined]
        return json.loads(raw) if raw else None

    def pop_json_multi(self, keys: List[str]) -> Dict[str, Any]:
        if not keys:
            return {}
        with self._r.pipeline() as pipe:
            for k in keys:
                pipe.getdel(k)             # type: ignore[attr-defined]
            raw = pipe.execute()
        return {k: json.loads(v) for k, v in zip(keys, raw) if v is not None}
