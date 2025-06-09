"""Memvid-based context retriever.

This optional backend stores embeddings inside a single MP4 file.
If the ``memvid`` package is not available, the retriever acts as a
no-op returning empty results.
"""

from __future__ import annotations

from pathlib import Path
from typing import Any, List
import logging

from fluxibri.common.settings import Settings
from .docling_loader import DoclingLoader
from fluxibri.energy.manager import get_energy_status

try:
    from memvid import MemvidEncoder, MemvidRetriever
except Exception as exc:  # pragma: no cover - optional dependency missing
    MemvidEncoder = None  # type: ignore
    MemvidRetriever = None  # type: ignore
    _LOG.warning("memvid package unavailable: %s", exc)

_LOG = logging.getLogger(__name__)


class MemvidStore:
    """Wrapper that builds and queries a Memvid index when available."""

    def __init__(self, data_dir: str | None = None, video_path: str | None = None):
        cfg = Settings()
        self._data_dir = Path(data_dir or cfg.CTX_DOC_DIR)
        self._video_path = Path(video_path or cfg.CTX_PERSIST_PATH.with_suffix(".mp4"))
        self._docling = DoclingLoader()
        self._retriever = None

        if MemvidRetriever is not None:
            if self._video_path.exists():
                self._retriever = MemvidRetriever(
                    str(self._video_path), str(self._video_path.with_suffix(".json"))
                )
                if self._needs_rebuild() and get_energy_status() == "performance":
                    self._build_index()
            else:
                if get_energy_status() == "performance":
                    self._build_index()
                else:
                    _LOG.info("Memvid index missing; waiting for performance mode")

    # ------------------------------------------------------------------
    def _build_index(self) -> None:
        if MemvidEncoder is None:
            return
        _LOG.info("Building memvid index...")
        chunks: List[str] = []
        for file in self._data_dir.rglob("*"):
            if not file.is_file():
                continue
            raw = self._docling.load_file(str(file))
            if not raw:
                continue
            chunks.extend(self._docling.split_into_chunks(raw))
        if not chunks:
            return
        enc = MemvidEncoder()
        enc.add_chunks(chunks)
        enc.build_video(str(self._video_path), str(self._video_path.with_suffix(".json")))
        self._retriever = MemvidRetriever(
            str(self._video_path), str(self._video_path.with_suffix(".json"))
        )
        _LOG.info("Memvid index built with %d chunks", len(chunks))

    # ------------------------------------------------------------------
    def _needs_rebuild(self) -> bool:
        if not self._video_path.exists():
            return True
        ts = self._video_path.stat().st_mtime
        for file in self._data_dir.rglob("*"):
            if file.is_file() and file.stat().st_mtime > ts:
                return True
        return False

    # ------------------------------------------------------------------
    def search(self, query: str, top_k: int = 5) -> List[Any]:
        if self._retriever is None:
            _LOG.info("Memvid backend inactive; returning empty result")
            return []
        try:
            res = self._retriever.search(query, top_k=top_k)
            _LOG.debug("memvid results: %d", len(res))
            return res
        except Exception:
            _LOG.warning("Memvid search failed", exc_info=True)
            return []
