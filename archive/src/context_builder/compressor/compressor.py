#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""
TokenCompressor · v1.2
──────────────────────────────────────────────────────────────
• bullets   – LLM-knappe Bullet-Summaries  (≤ 120 Wörter)
• triples   – <SUBJ>|<REL>|<OBJ>  Extraction
• code      – Code-Snippet Heuristik  (max 8 Blöcke)
• adaptive  – erkennt Code/Text und wählt Modus automatisch
• Fallback  – rein heuristisch ohne LLM
"""

from __future__ import annotations

import argparse
import logging
import mimetypes
import sys
from pathlib import Path
from typing import List, Optional

import requests

from core.prompts import build_prompt
from orchestrator.settings import CFG

# ───────── Runtime-Config ─────────
_MODEL   = CFG.models["phi3"]
_URL     = f"http://127.0.0.1:{_MODEL['port']}/v1/chat/completions"
_MAXTOK  = 256
_LOG     = logging.getLogger("ctx.compressor")

_HEADERS = {"Content-Type": "application/json"}
CODE_EXT = {".py", ".js", ".ts", ".cpp", ".c", ".h", ".java", ".go", ".rs"}

# ──────────────────────────────────
def _is_code(text: str, file_path: Optional[str] = None) -> bool:
    """Sehr simple Heuristik – reicht für 95 % der Fälle."""
    if file_path and Path(file_path).suffix.lower() in CODE_EXT:
        return True
    kw = ("def ", "class ", "{", "};", ";", "import ", "public ", "private ")
    short_lines = sum(any(k in ln for k in kw) for ln in text.splitlines())
    return short_lines > max(3, len(text.splitlines()) // 6)


class TokenCompressor:
    def __init__(
        self,
        max_bytes: int = 4096,
        *,
        mode: str = "adaptive",
        content_type: str = "auto",
    ) -> None:
        self.max_bytes   = max_bytes
        self.mode        = mode
        self.content_type = content_type  # "text" | "code" | "auto"

    # ───────── Public API ─────────
    def compress(self, chunks: List[str], *, file_path: str | None = None) -> str:
        if not chunks:
            return ""

        ctype = (
            self.content_type
            if self.content_type != "auto"
            else ("code" if _is_code(" ".join(chunks), file_path) else "text")
        )

        try:
            if self.mode == "triples":
                out = self._compress_triples(chunks)
            elif self.mode == "code" or (self.mode == "adaptive" and ctype == "code"):
                out = self._compress_code(chunks)
            else:  # bullets (+ fallback)
                out = self._compress_bullets(chunks)
        except Exception as exc:
            _LOG.warning("LLM-Kompression fehlgeschlagen (%s) – heuristischer Fallback", exc)
            out = self._fallback(chunks)

        return self._trim(out)

    # ───────── LLM-gestützte Modi ─────────
    def _compress_bullets(self, chunks: List[str]) -> str:
        prompt = (
            "Fasse den folgenden Kontext ultra-kompakt (≤ 120 Wörter) in Bullet-Points "
            "zusammen. Kontext:\n\n"
            + "\n\n".join(chunks)
            + "\n\n# Ausgabe (Bullets):"
        )
        return self._llm(prompt)

    def _compress_triples(self, chunks: List[str]) -> str:
        prompt = (
            "Extrahiere max. 25 Triples <SUBJ>|<REL>|<OBJ> aus dem Kontext.\n\n"
            + "\n\n".join(chunks)
            + "\n\n# Triples:"
        )
        return self._llm(prompt)

    def _compress_code(self, chunks: List[str]) -> str:
        # heuristisch: nimm schlicht die 8 längsten nicht-leeren Snippets
        snippets = sorted((c.strip() for c in chunks if c.strip()), key=len, reverse=True)[:8]
        return "\n\n".join(snippets)

    # ───────── Low-Level Helper ─────────
    def _llm(self, prompt: str) -> str:
        payload = {
            "model": _MODEL.get("name", "phi-3-mini"),
            "messages": build_prompt("compressor", [{"role": "user", "content": prompt}]),
            "stream": False,
            "max_tokens": _MAXTOK,
        }
        r = requests.post(_URL, json=payload, headers=_HEADERS, timeout=CFG.small_timeout)
        r.raise_for_status()
        return r.json()["choices"][0]["message"]["content"].strip()

    def _trim(self, txt: str) -> str:
        b = txt.encode()
        return (b[: self.max_bytes - 1].decode("utf-8", "ignore") + "…") if len(b) > self.max_bytes else txt

    def _fallback(self, chunks: List[str]) -> str:
        buf, size = [], 0
        for c in chunks:
            snip = " ".join(c.split())[:120]
            need = len(snip.encode()) + 2
            if size + need > self.max_bytes:
                break
            buf.append(snip)
            size += need
        return "• " + "\n• ".join(buf)


# legacy shim
_COMPRESSOR = TokenCompressor()
compress = _COMPRESSOR.compress

# ───────── CLI Helper ─────────
def _cli() -> None:  # pragma: no cover
    ap = argparse.ArgumentParser()
    ap.add_argument("file", nargs="*")
    ap.add_argument("--bytes", type=int, default=4096)
    ap.add_argument("--mode", choices=["adaptive", "bullets", "triples", "code"], default="adaptive")
    ap.add_argument("--content-type", choices=["auto", "text", "code"], default="auto")
    args = ap.parse_args()

    def read(p: Path) -> str:
        return p.read_text(encoding="utf-8", errors="ignore")

    chunks = [read(Path(f)) for f in args.file] or [sys.stdin.read()]
    print(TokenCompressor(args.bytes, args.mode, args.content_type).compress(chunks))


if __name__ == "__main__":
    _cli()
