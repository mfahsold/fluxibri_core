"""Pure, Lean-verified dynamic fleet arbitration and heuristic scheduler.

This module is intentionally pure (no I/O, no environment reads) so its
decision rules stay bit-for-bit aligned with ``verification/FleetDispatch.lean``.
Every non-master node exposes all capabilities its hardware can run, and this
scheduler dynamically arbitrates slots, host contention (exclusive image renders
and real-time voice I/O yield), power budgets, cold-start on-demand workers,
and observed latency as nodes join or drop out at runtime.
"""

from __future__ import annotations

from dataclasses import dataclass
import threading
import time
from typing import Dict, Optional, Sequence, Tuple


@dataclass(frozen=True)
class Worker:
    """One candidate channel snapshot for a single dispatch decision."""

    id: int
    host_group: int
    capability_ok: bool = True
    online: bool = True
    active_slots: int = 0
    max_slots: int = 1          # 0 = unbounded
    draw_w: int = 0             # integer power units (quarter-watts)
    additional_w: int = 0       # incremental power units if selected now
    on_demand: bool = False
    backend_running: bool = False
    host_image_busy: bool = False
    host_voice_yield: bool = False
    host_any_busy: bool = False
    quality_rank: int = 0       # lower = stronger tier / earlier alias position
    latency_bucket: int = 0     # heuristic EMA latency bucket (0 = fast / fresh)


@dataclass(frozen=True)
class DispatchRequest:
    """Resource and policy context for one admission decision."""

    is_image: bool = False
    metered: bool = False
    single: bool = False
    available_w: int = 0        # integer power units (quarter-watts)
    reserved_w: int = 0         # already reserved power units across the fleet
    any_active: bool = False    # any active backend or voice grant
    ordered: bool = False       # True = explicit alias priority; False = dynamic balance


def eligible(req: DispatchRequest, worker: Worker) -> bool:
    """Hard safety predicate — mirrors ``FleetDispatch.eligible`` in Lean 4."""
    if not worker.capability_ok or not worker.online:
        return False
    if worker.max_slots > 0 and worker.active_slots >= worker.max_slots:
        return False
    if req.is_image:
        if worker.host_any_busy:
            return False
    else:
        if worker.host_image_busy or worker.host_voice_yield:
            return False
    if req.metered:
        if req.single:
            if req.any_active:
                return False
        elif req.reserved_w + worker.additional_w > req.available_w:
            return False
    return True


def rejection_reason(req: DispatchRequest, worker: Worker) -> str:
    """Explain why an ineligible worker could not take the request."""
    if not worker.capability_ok:
        return "capability"
    if not worker.online:
        return "circuit"
    if req.is_image:
        if worker.host_any_busy:
            return "busy"
    else:
        if worker.host_image_busy or worker.host_voice_yield:
            return "busy"
    if worker.max_slots > 0 and worker.active_slots >= worker.max_slots:
        return "busy"
    if req.metered:
        if req.single:
            if req.any_active:
                return "power"
        elif req.reserved_w + worker.additional_w > req.available_w:
            return "power"
    return ""


def score(req: DispatchRequest, worker: Worker) -> Tuple[int, int, int, int, int, int, int, int]:
    """Total-order heuristic cost tuple — lower is better.

    Mirrors ``FleetDispatch.score`` in Lean 4 exactly:
    - Resident / warm workers precede sleeping ``on_demand`` workers so single
      requests do not cold-start an idle Pi while parallel swarm waves spill
      automatically onto ``on_demand`` nodes once resident nodes carry load.
    - ``load_pct`` spreads concurrent waves across physical nodes before
      stacking multiple inflight requests onto one host.
    - In ``ordered`` alias mode, idle nodes follow ``quality_rank`` then
      observed ``latency_bucket``.
    - In dynamic balance mode (``ordered = False``), ``latency_bucket`` adapts
      around slow/throttled nodes, then prefers already-awake boards and lower
      incremental/total watts for solar efficiency.
    """
    load_pct = 0 if worker.max_slots == 0 else (worker.active_slots * 1000) // worker.max_slots
    cold_flag = 1 if (worker.on_demand and not worker.backend_running
                       and worker.active_slots == 0) else 0
    sibling_busy = 2 if (worker.on_demand and worker.active_slots == 0
                         and worker.host_any_busy) else 0
    host_rank = sibling_busy + cold_flag
    if req.ordered:
        return (host_rank, load_pct, worker.quality_rank, worker.latency_bucket,
                0, 0, 0, worker.id)
    wake_flag = 0 if (worker.active_slots > 0 or worker.backend_running) else 1
    return (host_rank, load_pct, worker.latency_bucket, wake_flag,
            worker.additional_w, worker.draw_w, worker.quality_rank, worker.id)


def select_worker(req: DispatchRequest, workers: Sequence[Worker]) -> Optional[Worker]:
    """Choose the globally optimal eligible worker, or ``None`` if none fit."""
    best: Optional[Worker] = None
    best_key: Optional[Tuple[int, ...]] = None
    for worker in workers:
        if not eligible(req, worker):
            continue
        key = score(req, worker)
        if best is None or key < best_key:
            best = worker
            best_key = key
    return best


def worker_free_slots(worker: Worker, *, include_on_demand: bool = True) -> int:
    """Available parallel slots contributed by one dynamic fleet worker."""
    if not worker.capability_ok or not worker.online:
        return 0
    if worker.host_image_busy or worker.host_voice_yield:
        return 0
    if worker.on_demand and not include_on_demand:
        return 0
    if worker.max_slots == 0:
        return 1
    return max(0, worker.max_slots - worker.active_slots)


def auto_concurrency(workers: Sequence[Worker], max_cap: int, *,
                     include_on_demand: bool = True) -> int:
    """Compute bounded dynamic swarm concurrency from the live worker pool.

    Always returns a value in ``[1, max_cap]`` when ``max_cap >= 1`` (and ``0``
    when ``max_cap <= 0``), scaling up monotonically as nodes join and scaling
    down smoothly when nodes leave or yield to real-time voice/image work.
    """
    if max_cap <= 0:
        return 0
    total = sum(worker_free_slots(w, include_on_demand=include_on_demand) for w in workers)
    return min(max_cap, max(1, total))


def quarter_watts(watts: Optional[float]) -> int:
    """Convert non-negative watts to exact quarter-watt integers for Lean parity."""
    if watts is None or watts <= 0:
        return 0
    return int(round(float(watts) * 4.0))


def latency_bucket_from_ms(latency_ms: Optional[float]) -> int:
    """Map an observed EWMA latency (ms) to a coarse, stable heuristic bucket."""
    if latency_ms is None or latency_ms <= 0:
        return 0
    if latency_ms < 500.0:
        return 0
    if latency_ms < 2000.0:
        return 1
    if latency_ms < 5000.0:
        return 2
    if latency_ms < 12000.0:
        return 3
    return 4


class LatencyTracker:
    """Thread-safe EWMA latency tracker with decay so recovered nodes rejoin."""

    def __init__(self, *, alpha: float = 0.35, decay_after_s: float = 300.0):
        self._alpha = alpha
        self._decay_after_s = decay_after_s
        self._lock = threading.Lock()
        self._samples: Dict[str, Tuple[float, float]] = {}

    def record(self, channel_name: str, elapsed_s: float, *, now: Optional[float] = None) -> None:
        if elapsed_s < 0:
            return
        ts = time.monotonic() if now is None else now
        ms = elapsed_s * 1000.0
        with self._lock:
            prev = self._samples.get(channel_name)
            if prev is None or (ts - prev[1]) > self._decay_after_s:
                ewma = ms
            else:
                ewma = self._alpha * ms + (1.0 - self._alpha) * prev[0]
            self._samples[channel_name] = (ewma, ts)

    def latency_ms(self, channel_name: str, *, now: Optional[float] = None) -> Optional[float]:
        ts = time.monotonic() if now is None else now
        with self._lock:
            sample = self._samples.get(channel_name)
            if sample is None or (ts - sample[1]) > self._decay_after_s:
                return None
            return round(sample[0], 1)

    def bucket(self, channel_name: str, *, now: Optional[float] = None) -> int:
        return latency_bucket_from_ms(self.latency_ms(channel_name, now=now))
