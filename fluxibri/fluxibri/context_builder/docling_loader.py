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


DEFAULT_CHUNK_CHARS = 512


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
    def split_into_chunks(self, text: str, max_chars: int = DEFAULT_CHUNK_CHARS) -> list[str]:
        """Split ``text`` into logical chunks while keeping tables intact.

        ``max_chars`` defines the maximum size of non-table chunks. Table blocks
        are never split to avoid corrupting the structure.
        """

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

        chunks: list[tuple[str, bool]] = []  # (text, is_table)
        text_buf: list[str] = []
        table_buf: list[str] = []
        table_delim: str | None = None
        table_cols: int | None = None

        def _flush_table():
            nonlocal table_buf, table_delim, table_cols
            if table_buf:
                if len(table_buf) > 1:
                    if text_buf:
                        chunks.append(("\n".join(text_buf).strip(), False))
                        text_buf.clear()
                    chunks.append(("\n".join(table_buf).strip(), True))
                else:
                    text_buf.extend(table_buf)
                table_buf = []
                table_delim = None
                table_cols = None

        def _flush_text():
            if text_buf:
                chunks.append(("\n".join(text_buf).strip(), False))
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

        def _split_text_chunk(chunk: str) -> list[str]:
            parts: list[str] = []
            text_part = chunk
            while len(text_part) > max_chars:
                split = text_part.rfind("\n", 0, max_chars)
                if split <= 0:
                    split = text_part.rfind(" ", 0, max_chars)
                if split <= 0:
                    split = max_chars
                parts.append(text_part[:split].strip())
                text_part = text_part[split:].lstrip()
            if text_part.strip():
                parts.append(text_part.strip())
            return parts

        final_chunks: list[str] = []
        for chunk, is_table in chunks:
            if not chunk:
                continue
            if is_table:
                final_chunks.append(chunk)
            else:
                final_chunks.extend(_split_text_chunk(chunk))

        return final_chunks
