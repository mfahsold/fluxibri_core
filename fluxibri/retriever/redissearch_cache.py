"""RediSearch-backed embedding cache."""

from __future__ import annotations

import hashlib
import logging
from typing import Iterable, List

import numpy as np
import redis
from redis.commands.search.field import TextField, VectorField
from redis.commands.search.indexDefinition import IndexDefinition, IndexType
from redis.commands.search.query import Query

from fluxibri.common.settings import Settings

_LOG = logging.getLogger("retriever.redissearch_cache")


class RedisSearchEmbeddingCache:
    """Store and query embeddings using RediSearch."""

    def __init__(self, *, index_name: str = "emb_idx", prefix: str = "emb:") -> None:
        cfg = Settings()
        host = getattr(cfg, "REDIS_RS_HOST", cfg.REDIS_HOST)
        port = getattr(cfg, "REDIS_RS_PORT", cfg.REDIS_PORT)
        self._redis = redis.Redis(host=host, port=port)
        self._search = self._redis.ft(index_name)
        self._prefix = prefix
        self._dim: int | None = None

    # ------------------------------------------------------------------
    def _ensure_index(self, dim: int) -> None:
        try:
            self._search.info()
            return
        except Exception:  # pragma: no cover - index missing
            pass
        schema = (
            TextField("text"),
            VectorField(
                "embedding",
                "FLAT",
                {
                    "TYPE": "FLOAT32",
                    "DIM": dim,
                    "DISTANCE_METRIC": "COSINE",
                },
            ),
        )
        definition = IndexDefinition(prefix=[self._prefix], index_type=IndexType.HASH)
        try:
            self._search.create_index(schema, definition=definition)
        except Exception as exc:  # pragma: no cover - runtime fails gracefully
            _LOG.warning("Failed to create RediSearch index: %s", exc)

    # ------------------------------------------------------------------
    def _key(self, text: str) -> str:
        digest = hashlib.sha1(text.encode("utf-8")).hexdigest()
        return f"{self._prefix}{digest}"

    # ------------------------------------------------------------------
    def get(self, text: str) -> List[float] | None:
        try:
            data = self._redis.hget(self._key(text), "embedding")
            if data:
                vec = np.frombuffer(data, dtype=np.float32)
                return vec.tolist()
        except Exception as exc:  # pragma: no cover - redis failure
            _LOG.warning("Failed to fetch embedding: %s", exc)
        return None

    # ------------------------------------------------------------------
    def set(self, text: str, vector: List[float]) -> None:
        arr = np.asarray(vector, dtype=np.float32)
        if self._dim is None:
            self._dim = len(arr)
            self._ensure_index(self._dim)
        try:
            self._redis.hset(
                self._key(text),
                mapping={"text": text, "embedding": arr.tobytes()},
            )
        except Exception as exc:  # pragma: no cover - redis failure
            _LOG.warning("Failed to store embedding: %s", exc)

    # ------------------------------------------------------------------
    def search(self, vector: List[float], top_k: int = 5) -> Iterable[str]:
        if self._dim is None:
            return []
        arr = np.asarray(vector, dtype=np.float32)
        q = (
            Query(f"*=>[KNN {top_k} @embedding $vec AS score]")
            .return_fields("text", "score")
            .dialect(2)
        )
        try:
            res = self._search.search(q, query_params={"vec": arr.tobytes()})
            return [d.text for d in res.docs]
        except Exception as exc:  # pragma: no cover - redis failure
            _LOG.warning("RediSearch query failed: %s", exc)
            return []
