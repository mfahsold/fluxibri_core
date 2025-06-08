# fluxibri/context_builder/docling_loader.py
"""
Small wrapper around Docling extraction.

• If *docling>=3* is installed and provides ``DocumentProcessor`` it
  will be used.
• Otherwise the loader falls back to a minimal implementation that
  reads files as UTF‑8/ISO‑8859‑1 plain text. This keeps unit tests
  running without external dependencies.
"""

from __future__ import annotations
from pathlib import Path
import logging

_LOG = logging.getLogger(__name__)

# ------------------------------------------------------------------ #
# Attempt to import the real Docling API
try:
    from docling import DocumentProcessor  # type: ignore

    _HAS_DOCLING = True
except (ImportError, AttributeError):
    _HAS_DOCLING = False

    class DocumentProcessor:  # type: ignore
        """Dummy fallback that reads the file as text."""

        def __init__(self, *_args, **_kw):
            pass

        def parse(self, file_path: str):  # noqa: D401
            class _Result:  # minimal container
                def __init__(self, txt: str):
                    self.plain_text = txt

            try:
                data = Path(file_path).read_bytes()
                # naive decoding: first utf-8, otherwise latin-1
                try:
                    txt = data.decode("utf-8")
                except UnicodeDecodeError:
                    txt = data.decode("latin-1", errors="ignore")
                return _Result(txt)
            except Exception:
                return _Result("")


class DoclingLoader:
    """
    Universal document loader.

    • ``load_file(path) -> str`` returns plain text (empty if the file
      cannot be read).
    """

    def __init__(self, config: dict | None = None):
        self._processor = DocumentProcessor(config or {})

    # ------------------------------------------------------------------
    def load_file(self, path: str) -> str:
        try:
            result = self._processor.parse(path)
            return getattr(result, "plain_text", "")
        except Exception as exc:
            _LOG.warning("Failed to load %s: %s", path, exc)
            return ""

    # ------------------------------------------------------------------
    def split_into_chunks(self, text: str) -> list[str]:
        """Split ``text`` into logical chunks while keeping tables intact."""

        def _guess_delim(line: str) -> str | None:
            if line.count("|") >= 2:
                return "|"
            if line.count(",") >= 2:
                return ","
            return None

        def _cols(line: str, delim: str) -> list[str]:
            if delim == "|":
                stripped = line.strip().strip("|")
                return [c.strip() for c in stripped.split("|")]
            return [c.strip() for c in line.split(",")]

        chunks: list[str] = []
        text_buf: list[str] = []
        table_buf: list[str] = []
        table_delim: str | None = None
        table_cols: int | None = None

        def _flush_table():
            nonlocal table_buf, table_delim, table_cols
            if table_buf:
                if len(table_buf) > 1:
                    if text_buf:
                        chunks.append("\n".join(text_buf).strip())
                        text_buf.clear()
                    chunks.append("\n".join(table_buf).strip())
                else:
                    text_buf.extend(table_buf)
                table_buf = []
                table_delim = None
                table_cols = None

        def _flush_text():
            if text_buf:
                chunks.append("\n".join(text_buf).strip())
                text_buf.clear()

        lines = text.splitlines()
        for line in lines:
            delim = _guess_delim(line)
            if delim:
                cols = len(_cols(line, delim))
                if not table_buf:
                    table_buf.append(line)
                    table_delim = delim
                    table_cols = cols
                    continue

                if delim == table_delim and cols == table_cols:
                    table_buf.append(line)
                    continue

                _flush_table()
                table_buf.append(line)
                table_delim = delim
                table_cols = cols
                continue

            if table_buf:
                _flush_table()

            if line.strip():
                text_buf.append(line)
            else:
                _flush_text()

        if table_buf:
            _flush_table()

        if text_buf:
            _flush_text()

        return [c for c in chunks if c]
