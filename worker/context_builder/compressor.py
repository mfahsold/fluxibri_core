#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
TokenCompressor v0.4
--------------------
* bullets  – knapper Fließtext (Default, rückwärtskompatibel)
* triples  – HyperRAG-Schema  ‹SUBJ | REL | OBJ›
CLI-Aufruf:
    python -m worker.context_builder.compressor <file1> [file2 …]
               --bytes 4096 --mode triples
"""
from __future__ import annotations
import argparse, logging, sys
from pathlib import Path
from typing import List

import requests
from orchestrator.settings import CFG

# ── Runtime-Konfig ────────────────────────────────────────────────
_MODEL   = CFG.models["phi3"]
_URL     = f"http://127.0.0.1:{_MODEL['port']}/v1/chat/completions"
_MAX_TOK = 256
_HEADERS = {"Content-Type": "application/json"}
LOG = logging.getLogger("context.token_compressor")

# ──────────────────────────────────────────────────────────────────
class TokenCompressor:
    def __init__(self,
                 max_bytes: int = 4_096,
                 mode: str = "bullets") -> None:
        if mode not in {"bullets", "triples"}:
            raise ValueError("mode must be 'bullets' or 'triples'")
        self.max_bytes, self.mode = max_bytes, mode

    # ---------- Public API ----------------------------------------
    def compress(self, chunks: List[str]) -> str:
        if not chunks:
            return ""

        prompt = self._build_prompt(chunks)
        try:
            summary = self._query_llm(prompt)
        except Exception as exc:                     # noqa: BLE001
            LOG.warning("Phi-3 request failed – %s → fallback", exc)
            summary = self._fallback(chunks)
        return self._trim(summary)

    # ---------- Internals -----------------------------------------
    def _build_prompt(self, chunks: List[str]) -> str:
        joined = "\n\n".join(f"- {c.strip()}" for c in chunks)

        if self.mode == "triples":          # HyperRAG-Schema
            task = (
                "Extrahiere die wichtigsten Fakten als strukturierte Triples "
                "<SUBJ> | <REL> | <OBJ>. Maximal 25 Triples, keine Nebensätze."
            )
        else:                               # Bullet-Points
            task = (
                "Fasse extrem knapp zusammen. Nur zentrale Konzepte, APIs, "
                "Funktionen. ≤120 Wörter, Bullet-Points."
            )
        return f"{task}\n\n{joined}\n\n# Ausgabe:"

    def _query_llm(self, prompt: str) -> str:
        payload = {
            "model": _MODEL.get('name', 'phi3'),
            "messages": [{"role": "user", "content": prompt}],
            "stream": False,
            "max_tokens": _MAX_TOK,
        }
        r = requests.post(_URL, json=payload,
                          headers=_HEADERS, timeout=CFG.small_timeout)
        r.raise_for_status()
        return r.json()["choices"][0]["message"]["content"].strip()

    # --- helpers ---------------------------------------------------
    def _trim(self, text: str) -> str:
        enc = text.encode("utf-8")
        return (enc[: self.max_bytes-1].decode("utf-8", "ignore") + "…"
                if len(enc) > self.max_bytes else text)

    def _fallback(self, chunks: List[str]) -> str:
        buf, size = [], 0
        for c in chunks:
            snip = " ".join(c.split())[:120]
            need = len(snip.encode("utf-8")) + 2     # „• “
            if size + need > self.max_bytes:
                break
            buf.append(snip); size += need
        return "\n• ".join(buf)

# --------------- Legacy-Shim --------------------------------------
_COMP = TokenCompressor()               # default bullets
def compress(chunks: List[str]) -> str:  # noqa: D401
    return _COMP.compress(chunks)

# --------------- CLI runner (dev test) ----------------------------
def _cli() -> None:                      # pragma: no cover
    ap = argparse.ArgumentParser()
    ap.add_argument("file", nargs="*",
                    help="Dateien mit Roh-Text; 0=STDIN")
    ap.add_argument("--bytes", type=int, default=4096,
                    help="Maximale Rückgabegröße in Bytes")
    ap.add_argument("--mode", choices=["bullets", "triples"],
                    default="bullets")
    args = ap.parse_args()

    def _read(p: str) -> str:
        return Path(p).read_text(encoding="utf-8", errors="ignore")

    chunks = [_read(f) for f in args.file] or [sys.stdin.read()]
    comp = TokenCompressor(max_bytes=args.bytes, mode=args.mode)
    print(comp.compress(chunks))

if __name__ == "__main__": _cli()
