#!/usr/bin/env python3
"""A tiny exact transformer for studying KV-cache quantization.

This is not a product model and it never trains: the weights are seeded
random numbers, the vocabulary is a few dozen tokens, and one or two layers
are enough.  What makes it useful is that the *full* next-token distribution
is known exactly, so the effect of quantizing the KV cache is a number, not
a benchmark impression:

    KL(p_fp32 || p_quantized)  per token, in nats

Because KL >= 0 (Gibbs) and KL == 0 only when the distributions are equal,
the report can say exactly what a run proves: a non-zero mean is a
certificate that the cache changed the model's mind, and the growth with
context length is the part that short probes miss.

    python3 scripts/kv_lab.py                      # 512 tokens, 8-bit KV
    python3 scripts/kv_lab.py --tokens 1024 --bits 4
    python3 scripts/kv_lab.py --tokens 256 --bits 8 --json

A caveat from its first runs: with random weights the per-step KL is
stationary - there is no learned sensitivity for an error to compound in.
The lab shows the quantization mechanism exactly, but it cannot certify a
model's long-context quality; the 2K panel on the real model stays the
authority.

Standard library only; deterministic for a given seed.
"""

from __future__ import annotations

import argparse
import json
import math
import random
import sys
from typing import List, Optional, Tuple

CHECKPOINTS = (8, 24, 64, 128, 256, 512, 1024, 2048)


def softmax(values: List[float]) -> List[float]:
    top = max(values)
    exps = [math.exp(value - top) for value in values]
    total = sum(exps)
    return [value / total for value in exps]


def kl(p: List[float], q: List[float]) -> float:
    """KL(p || q) in nats; always >= 0 by Gibbs' inequality."""
    return sum(pi * math.log(pi / qi) for pi, qi in zip(p, q) if pi > 0)


def quantize(values: List[float], bits: int) -> Tuple[List[int], float]:
    """Symmetric round-to-nearest, one scale per vector (a KV block)."""
    qmax = (1 << (bits - 1)) - 1
    peak = max((abs(value) for value in values), default=0.0)
    scale = peak / qmax if peak > 0 else 1.0
    return [max(-qmax, min(qmax, round(value / scale))) for value in values], scale


def dequantize(codes: List[int], scale: float) -> List[float]:
    return [code * scale for code in codes]


def _dot(left: List[float], right: List[float]) -> float:
    return sum(a * b for a, b in zip(left, right))


class TinyModel:
    """Seeded weights, exact attention, an incremental KV cache."""

    def __init__(self, seed: int = 1, layers: int = 1, heads: int = 2,
                 d_head: int = 4, vocab: int = 24, ffn: int = 16):
        self.layers = layers
        self.heads = heads
        self.d_head = d_head
        self.d = heads * d_head
        self.vocab = vocab
        rng = random.Random(seed)

        def matrix(rows, cols, scale):
            return [[rng.gauss(0.0, scale) for _ in range(cols)]
                    for _ in range(rows)]

        scale = 1.0 / math.sqrt(self.d)
        self.embed = matrix(vocab, self.d, 1.0)
        self.wq = [matrix(self.d, self.d, scale) for _ in range(layers)]
        self.wk = [matrix(self.d, self.d, scale) for _ in range(layers)]
        self.wv = [matrix(self.d, self.d, scale) for _ in range(layers)]
        self.wo = [matrix(self.d, self.d, scale) for _ in range(layers)]
        self.w1 = [matrix(ffn, self.d, scale) for _ in range(layers)]
        self.w2 = [matrix(self.d, ffn, scale) for _ in range(layers)]
        self.gain = [1.0 + 0.1 * rng.gauss(0.0, 1.0) for _ in range(self.d)]
        self.head = matrix(vocab, self.d, scale)

    @staticmethod
    def _project(weights: List[List[float]], vector: List[float]) -> List[float]:
        return [_dot(row, vector) for row in weights]

    def new_cache(self) -> list:
        return [[] for _ in range(self.layers)]

    def step(self, token: int, cache: list, bits: int = 0) -> List[float]:
        """One token in, next-token distribution out; `bits` 0 = no quantization."""
        x = list(self.embed[token])
        for layer in range(self.layers):
            q = self._project(self.wq[layer], x)
            k = self._project(self.wk[layer], x)
            v = self._project(self.wv[layer], x)
            if bits:
                stored = []
                for start in range(0, self.d, self.d_head):
                    key = k[start:start + self.d_head]
                    value = v[start:start + self.d_head]
                    key_codes, key_scale = quantize(key, bits)
                    value_codes, value_scale = quantize(value, bits)
                    stored.append((dequantize(key_codes, key_scale),
                                   dequantize(value_codes, value_scale)))
                cache[layer].append(stored)
            else:
                stored = [(k[start:start + self.d_head], v[start:start + self.d_head])
                          for start in range(0, self.d, self.d_head)]
                cache[layer].append(stored)
            attended = [0.0] * self.d
            for head in range(self.heads):
                offset = head * self.d_head
                scores = [_dot(q[offset:offset + self.d_head], entry[head][0])
                          / math.sqrt(self.d_head) for entry in cache[layer]]
                weights = softmax(scores)
                for entry, weight in zip(cache[layer], weights):
                    for i, value in enumerate(entry[head][1]):
                        attended[offset + i] += weight * value
            projected = self._project(self.wo[layer], attended)
            x = [a + b for a, b in zip(x, projected)]
            hidden = [max(0.0, value) for value in self._project(self.w1[layer], x)]
            back = self._project(self.w2[layer], hidden)
            x = [a + b for a, b in zip(x, back)]
        normed = [value * gain / math.sqrt(sum(v * v for v in x) / len(x) + 1e-6)
                  for value, gain in zip(x, self.gain)]
        return softmax(self._project(self.head, normed))


def evaluate(tokens: int = 512, bits: int = 8, seed: int = 1,
             layers: int = 1, heads: int = 2, d_head: int = 4,
             vocab: int = 24) -> dict:
    """Run one token stream through the same model twice: FP cache vs quantized.

    Returns per-checkpoint mean KL over the last 8 tokens at that length, the
    overall mean, and the largest single-token KL.
    """
    model = TinyModel(seed=seed, layers=layers, heads=heads, d_head=d_head,
                      vocab=vocab)
    stream_rng = random.Random(seed + 1)
    stream = [stream_rng.randrange(vocab) for _ in range(tokens)]
    exact, cached = model.new_cache(), model.new_cache()
    per_step = []
    for token in stream:
        p = model.step(token, exact, bits=0)
        q = model.step(token, cached, bits=bits)
        per_step.append(kl(p, q))
    at = {}
    for checkpoint in CHECKPOINTS:
        if checkpoint <= tokens:
            window = per_step[max(0, checkpoint - 8):checkpoint]
            at[checkpoint] = sum(window) / len(window)
    return {
        "tokens": tokens, "bits": bits, "seed": seed, "layers": layers,
        "mean_kl": sum(per_step) / len(per_step),
        "max_kl": max(per_step),
        "mean_kl_at": at,
    }


def main(argv: Optional[List[str]] = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tokens", type=int, default=512)
    parser.add_argument("--bits", type=int, default=8, choices=(2, 3, 4, 5, 6, 8))
    parser.add_argument("--seed", type=int, default=1)
    parser.add_argument("--layers", type=int, default=1)
    parser.add_argument("--json", action="store_true")
    args = parser.parse_args(argv)
    report = evaluate(tokens=args.tokens, bits=args.bits, seed=args.seed,
                      layers=args.layers)
    if args.json:
        print(json.dumps(report, ensure_ascii=False, indent=2))
        return 0
    print("tiny transformer · %d layer(s) · %d-bit KV · %d tokens · seed %d"
          % (report["layers"], report["bits"], report["tokens"], report["seed"]))
    print("  mean KL %.6f nats · max %.6f" % (report["mean_kl"], report["max_kl"]))
    print("  %-8s %s" % ("context", "mean KL (last 8 tokens)"))
    for checkpoint, value in report["mean_kl_at"].items():
        print("  %-8d %.6f" % (checkpoint, value))
    print("  KL >= 0 always; a non-zero value proves the cache changed the "
          "distribution, growth with context is the point.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
