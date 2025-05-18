#!/usr/bin/env python
# SPDX-License-Identifier: MIT
"""
TokenCompressor  v0.6
─────────────────────────────────────────────────────────────
* bullets  – concise bullets (default)
* triples  – <SUBJ>|<REL>|<OBJ>
"""
from __future__ import annotations

import argparse
import logging
import sys
from pathlib import Path
from typing import List

import requests

from orchestrator.settings import CFG
from core.prompts import build_prompt

_MODEL   = CFG.models["phi3"]
_URL     = f"http://127.0.0.1:{_MODEL['port']}/v1/chat/completions"
_MAXTOK  = 256
_HEADERS = {"Content-Type": "application/json"}
LOG      = logging.getLogger("ctx.compressor")

class TokenCompressor:
    def __init__(self, max_bytes: int = 4096, mode: str = "bullets") -> None:
        if mode not in {"bullets", "triples"}:
            raise ValueError("mode must be 'bullets' or 'triples'")
        self.max_bytes, self.mode = max_bytes, mode

    # public ---------------------------------------------------------
    def compress(self, chunks: List[str]) -> str:
        if not chunks:
            return ""

        prompt = self._prompt(chunks)
        try:
            out = self._llm(prompt)
        except Exception as exc:                          # noqa: BLE001
            LOG.warning("Phi-3 fallback (%s)", exc)
            out = self._fallback(chunks)

        return self._trim(out)

    # internals ------------------------------------------------------
    def _prompt(self, chunks: List[str]) -> str:
        joined = "\n\n".join(f"- {c.strip()}" for c in chunks)
        if self.mode == "triples":
            task = "Extrahiere Triples <SUBJ>|<REL>|<OBJ> – ≤25 Zeilen."
        else:
            task = "Fasse ultra-knapp zusammen (≤120 Wörter, Bullet-Points)."
        return f"{task}\n\n{joined}\n\n# Ausgabe:"

    def _llm(self, prompt: str) -> str:
        payload = {
            "model": _MODEL.get("name", "phi-3-mini"),
            "messages": build_prompt("compressor", [{"role": "user", "content": prompt}]),
            "stream": False,
            "max_tokens": _MAXTOK,
        }
        r = requests.post(_URL, json=payload, headers=_HEADERS,
                          timeout=CFG.small_timeout)
        r.raise_for_status()
        return r.json()["choices"][0]["message"]["content"].strip()

    # helpers --------------------------------------------------------
    def _trim(self, txt: str) -> str:
        enc = txt.encode("utf-8")
        return (
            enc[: self.max_bytes - 1].decode("utf-8", "ignore") + "…"
            if len(enc) > self.max_bytes
            else txt
        )

    def _fallback(self, chunks: List[str]) -> str:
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

# ───────────────────────── CLI Helper ─────────────────────────
def _cli() -> None:                    # pragma: no cover
    ap = argparse.ArgumentParser()
    ap.add_argument("file", nargs="*")
    ap.add_argument("--bytes", type=int, default=4096)
    ap.add_argument("--mode", choices=["bullets", "triples"], default="bullets")
    args = ap.parse_args()

    def _read(p: Path) -> str:
        return p.read_text(encoding="utf-8", errors="ignore")

    chunks = [_read(Path(f)) for f in args.file] or [sys.stdin.read()]
    print(TokenCompressor(args.bytes, args.mode).compress(chunks))

if __name__ == "__main__":
    _cli()
