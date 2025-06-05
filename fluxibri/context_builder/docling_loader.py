# fluxibri/context_builder/docling_loader.py
"""
Kleiner Wrapper für Docling-Extraktion.

• Wenn das Paket *docling>=3* verfügbar ist und `DocumentProcessor`
  bereitstellt, wird es genutzt.
• Falls nicht, fällt der Loader auf eine Minimal-Implementierung
  zurück, die Dateien als UTF-8/ISO-8859-1 liest (reiner Text-Dump).
  Damit laufen Unit-Tests ohne externe Abhängigkeit weiter.
"""

from __future__ import annotations
from pathlib import Path

# ------------------------------------------------------------------ #
# Versuche, das echte Docling-API zu importieren
try:
    from docling import DocumentProcessor  # type: ignore

    _HAS_DOCLING = True
except (ImportError, AttributeError):
    _HAS_DOCLING = False

    class DocumentProcessor:  # type: ignore
        """Dummy-Fallback, liest Datei als Text."""

        def __init__(self, *_args, **_kw):
            pass

        def parse(self, file_path: str):  # noqa: D401
            class _Result:  # minimaler Container
                def __init__(self, txt: str):
                    self.plain_text = txt

            try:
                data = Path(file_path).read_bytes()
                # naive Dekodierung: erst utf-8, sonst latin-1
                try:
                    txt = data.decode("utf-8")
                except UnicodeDecodeError:
                    txt = data.decode("latin-1", errors="ignore")
                return _Result(txt)
            except Exception:
                return _Result("")


class DoclingLoader:
    """
    Universeller Dokument-Loader.

    • `load_file(path) -> str` gibt reinen Text zurück
      (leer, falls nicht lesbar).
    """

    def __init__(self, config: dict | None = None):
        self._processor = DocumentProcessor(config or {})

    # ------------------------------------------------------------------
    def load_file(self, path: str) -> str:
        try:
            result = self._processor.parse(path)
            return getattr(result, "plain_text", "")
        except Exception:
            return ""
