"""Dynamic max_inflight — adjust the configured inflight limit by measured latency.

Pure logic, no I/O: mirrors rust-gate/src/dynamic_inflight.rs bit for bit.
``base == 0`` means unbounded (0); the dynamic limit is only applied when
a concrete base limit is configured.
"""

from typing import Optional

FAST_MS = 500.0
MEDIUM_MS = 2000.0
SLOW_MS = 5000.0


def dynamic_max_inflight(latency_ms: Optional[float], base: int) -> int:
    """Return the effective max_inflight for a channel.

    - No latency data: keep the configured base.
    - Latency < 500ms: allow one more concurrent request (cap 4).
    - 500ms <= latency < 2000ms: keep the base.
    - 2000ms <= latency < 5000ms: reduce by one (minimum 1).
    - Latency >= 5000ms: only one request.
    - base == 0 (unbounded): stays unbounded (0).
    """
    if base <= 0:
        return 0
    if latency_ms is None:
        return base
    if latency_ms < FAST_MS:
        return min(base + 1, 4)
    if latency_ms < MEDIUM_MS:
        return base
    if latency_ms < SLOW_MS:
        return max(base - 1, 1)
    return 1


def latency_bucket(latency_ms: Optional[float]) -> int:
    """Coarse bucket for dynamic inflight decisions (mirrors the Rust port)."""
    if latency_ms is None:
        return 1
    if latency_ms < FAST_MS:
        return 0
    if latency_ms < MEDIUM_MS:
        return 1
    if latency_ms < SLOW_MS:
        return 2
    return 3
