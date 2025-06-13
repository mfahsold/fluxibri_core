"""Simple embedding cache stored in Redis."""

from __future__ import annotations

import hashlib
import json
import logging

import redis
from fluxibri.common.settings import Settings


_LOG = logging.getLogger("retriever.embedding_cache")


class RedisEmbeddingCache:
    """Store embeddings using redis for quick reuse."""

    def __init__(self, *, prefix: str = "emb:") -> None:
        cfg = Settings()
        self._redis = redis.Redis(host=cfg.REDIS_HOST, port=cfg.REDIS_PORT)
        self._prefix = prefix

    def _key(self, text: str) -> str:
        digest = hashlib.sha1(text.encode("utf-8")).hexdigest()
        return f"{self._prefix}{digest}"

    def get(self, text: str):
        data = self._redis.get(self._key(text))
        if data:
            try:
                return json.loads(data)
            except Exception as exc:
                _LOG.warning("Failed to decode cached embedding: %s", exc)
                return None
        return None

    def set(self, text: str, vector) -> None:
        try:
            self._redis.set(self._key(text), json.dumps(vector))
        except Exception as exc:
            _LOG.warning("Failed to store embedding: %s", exc)
