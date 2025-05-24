#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
TokenCompressor  v1.1 (Modular & Content-Aware)
─────────────────────────────────────────────────────────────
* bullets  – concise bullets (default, für Text)
* triples  – <SUBJ>|<REL>|<OBJ>
* code     – relevante Schnipsel für Code-Chunks
* adaptive – erkennt Content-Type und passt Kompression an
* Optionale LLM-Kompression via Phi-3 Mini
"""

from __future__ import annotations

import argparse
import logging
import sys
from pathlib import Path
from typing import List, Optional

import requests
import mimetypes

from orchestrator.settings import CFG
from core.prompts import build_prompt

_MODEL   = CFG.models["phi3"]
_URL     = f"http://127.0.0.1:{_MODEL['port']}/v1/chat/completions"
_MAXTOK  = 256
_HEADERS = {"Content-Type": "application/json"}
LOG      = logging.getLogger("ctx.compressor")

def detect_content_type(text: str, file_path: Optional[str]=None) -> str:
    """Very simple heuristic: detect if text is code or plain text."""
    if file_path:
        mtype, _ = mimetypes.guess_type(file_path)
        if mtype and 'python' in mtype or file_path.endswith(('.py', '.js', '.ts', '.cpp', '.c', '.h', '.java', '.go', '.rs')):
            return "code"
    # Heuristic: many short lines, curly braces, semicolons, keywords
    code_keywords = ["def ", "class ", "return ", "if ", "else:", "public ", "private ", "{", "};", "import "]
    lines = text.splitlines()
    if sum(any(k in l for k in code_keywords) for l in lines) > max(3, len(lines)//6):
        return "code"
    return "text"

class TokenCompressor:
    def __init__(self, max_bytes: int = 4096, mode: str = "adaptive", content_type: str = "auto") -> None:
        """
        mode: "bullets", "triples", "code", "adaptive"
        content_type: "text", "code", or "auto" (auto-detect)
        """
        self.max_bytes = max_bytes
        self.mode = mode
        self.content_type = content_type

    def compress(self, chunks: List[str], file_path: Optional[str]=None) -> str:
        if not chunks:
            return ""
        # Content-Type Detection
        ctype = self.content_type
        if ctype == "auto":
            ctype = detect_content_type(" ".join(chunks), file_path)

        if self.mode == "adaptive":
            if ctype == "code":
                return self._compress_code(chunks)
            # fallback to bullets for text
            return self._compress_bullets(chunks)
        elif self.mode == "code":
            return self._compress_code(chunks)
        elif self.mode == "triples":
            return self._compress_triples(chunks)
        else:  # bullets
            return self._compress_bullets(chunks)

    def _compress_bullets(self, chunks: List[str]) -> str:
        """Compress text chunks into concise bullet-points using LLM if possible, fallback otherwise."""
        prompt = self._prompt_bullets(chunks)
        try:
            out = self._llm(prompt)
        except Exception as exc:
            LOG.warning("LLM Kompression bullets failed (%s) – fallback.", exc)
            out = self._fallback(chunks)
        return self._trim(out)

    def _compress_triples(self, chunks: List[str]) -> str:
        """Compress text chunks into triples using LLM if possible, fallback otherwise."""
        prompt = self._prompt_triples(chunks)
        try:
            out = self._llm(prompt)
        except Exception as exc:
            LOG.warning("LLM Kompression triples failed (%s) – fallback.", exc)
            out = self._fallback(chunks)
        return self._trim(out)

    def _compress_code(self, chunks: List[str]) -> str:
        """For code: extract max. 5-10 most relevant snippets (heuristic, can be LLM-based later)."""
        # TODO: LLM-basiertes Code-Summary/Explanation als Option
        snippets = [c.strip() for c in chunks if c.strip()]
        out = "\n\n".join(snippets[:8])
        return self._trim(out)

    # -------------- Prompts --------------
    def _prompt_bullets(self, chunks: List[str]) -> str:
        joined = "\n\n".join(f"- {c.strip()}" for c in chunks)
        task = "Fasse ultra-knapp zusammen (≤120 Wörter, Bullet-Points)."
        return f"{task}\n\n{joined}\n\n# Ausgabe:"

    def _prompt_triples(self, chunks: List[str]) -> str:
        joined = "\n\n".join(f"- {c.strip()}" for c in chunks)
        task = "Extrahiere Triples <SUBJ>|<REL>|<OBJ> – ≤25 Zeilen."
        return f"{task}\n\n{joined}\n\n# Ausgabe:"

    # -------------- LLM-Request --------------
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

    # -------------- Helpers --------------
    def _trim(self, txt: str) -> str:
        enc = txt.encode("utf-8")
        return (
            enc[: self.max_bytes - 1].decode("utf-8", "ignore") + "…"
            if len(enc) > self.max_bytes
            else txt
        )

    def _fallback(self, chunks: List[str]) -> str:
        """Fallback: Nimm so viel wie passt, kürze zu Bullets."""
        buf, size = [], 0
        for c in chunks:
            snip = " ".join(c.split())[:120]
            need = len(snip.encode()) + 2
            if size + need > self.max_bytes:
                break
            buf.append(snip)
            size += need
        return "\n• ".join(buf)

# Legacy-Shim für alten Import-Namen
_COMPRESSOR = TokenCompressor()
compress = _COMPRESSOR.compress

# ───────────── CLI Helper ─────────────
def _cli() -> None:                    # pragma: no cover
    ap = argparse.ArgumentParser()
    ap.add_argument("file", nargs="*")
    ap.add_argument("--bytes", type=int, default=4096)
    ap.add_argument("--mode", choices=["adaptive", "bullets", "triples", "code"], default="adaptive")
    ap.add_argument("--content-type", choices=["auto", "text", "code"], default="auto")
    args = ap.parse_args()

    def _read(p: Path) -> str:
        return p.read_text(encoding="utf-8", errors="ignore")

    chunks = [_read(Path(f)) for f in args.file] or [sys.stdin.read()]
    print(TokenCompressor(args.bytes, args.mode, args.content_type).compress(chunks))

if __name__ == "__main__":
    _cli()
