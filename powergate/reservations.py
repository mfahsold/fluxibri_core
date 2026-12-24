"""Atomic power reservations for model requests and the continuous voice lease."""

import math
import secrets
import threading
import time
from dataclasses import dataclass, replace

if __package__:
    from .config import LOCAL_HOST_GROUP
    from .fleet_scheduler import (
        DispatchRequest,
        Worker,
        quarter_watts,
        rejection_reason,
        score as worker_score,
        select_worker,
    )
else:
    from config import LOCAL_HOST_GROUP
    from fleet_scheduler import (
        DispatchRequest,
        Worker,
        quarter_watts,
        rejection_reason,
        score as worker_score,
        select_worker,
    )


@dataclass(frozen=True)
class VoiceGrant:
    id: str
    model: str
    draw_w: float
    deadline: float
    hard_end: float
    host_group: str
    adaptive_tts: bool
    tts_tier: str
    io_host_group: str = ""

    @property
    def seconds_left(self):
        return max(0, int(self.deadline - time.monotonic()))


@dataclass
class ActiveBackend:
    host_group: str
    image: bool
    draws: list


class Reservations:
    def __init__(self):
        self._lock = threading.Lock()
        self._active = {}
        self._voice = None
        self._scores = {}

    def _live_voice(self, now):
        if self._voice and self._voice.deadline <= now:
            self._voice = None
        return self._voice

    def _board_draw(self):
        # A backend reserves its board draw once, even with multiple slots.
        return sum(max(backend.draws) for backend in self._active.values())

    def _image_busy(self, host_group):
        return any(backend.image and backend.host_group == host_group
                   for backend in self._active.values())

    def voice_status(self, draw_w, available_w, host_group=LOCAL_HOST_GROUP):
        with self._lock:
            busy = self._live_voice(time.monotonic()) is not None
            return busy, self._board_draw() + draw_w <= available_w, self._image_busy(host_group)

    def _voice_allocation(self, policy, available_w, adaptive_tts):
        remaining_w = None if available_w is None else available_w - self._board_draw()
        return policy.voice_allocation(remaining_w, adaptive_tts)

    def start_voice(self, model, seconds, policy, available_w, host_group=LOCAL_HOST_GROUP,
                    *, adaptive_tts=False, io_host_group=""):
        with self._lock:
            now = time.monotonic()
            if self._live_voice(now):
                return None, "busy"
            if self._image_busy(host_group):
                return None, "image"
            allocation = self._voice_allocation(policy, available_w, adaptive_tts)
            if allocation is None:
                return None, "power"
            tier, draw_w = allocation
            end = now + seconds
            self._voice = VoiceGrant(secrets.token_urlsafe(16), model, draw_w, end, end,
                                     host_group, adaptive_tts, tier, io_host_group or "")
            return self._voice, None

    def voice_grant(self, grant_id):
        with self._lock:
            grant = self._live_voice(time.monotonic())
            return grant if grant and grant.id == grant_id else None

    def renew_voice(self, grant_id, seconds, policy, available_w):
        with self._lock:
            now = time.monotonic()
            grant = self._live_voice(now)
            if grant is None or grant.id != grant_id:
                return None, "expired"
            allocation = self._voice_allocation(policy, available_w, grant.adaptive_tts)
            if allocation is None:
                self._voice = None
                return None, "power"
            tier, draw_w = allocation
            self._voice = replace(grant, draw_w=draw_w, tts_tier=tier,
                                  deadline=min(grant.hard_end, now + seconds))
            return self._voice, None

    def end_voice(self, grant_id):
        with self._lock:
            grant = self._live_voice(time.monotonic())
            if grant is None or grant.id != grant_id:
                return False
            self._voice = None
            return True

    def snapshot(self):
        with self._lock:
            occupied = {base: len(backend.draws) for base, backend in self._active.items()}
            return occupied, self._live_voice(time.monotonic()) is not None

    def active_voice_io_group(self):
        with self._lock:
            voice = self._live_voice(time.monotonic())
            return voice.io_host_group if voice else ""

    def image_busy_groups(self):
        with self._lock:
            return {backend.host_group for backend in self._active.values() if backend.image}

    def acquire(self, candidates, settings, circuits, available_w=None, single=False,
                attempt=None, ordered=False, latencies=None, warm=None):
        """Reserve one eligible backend slot via the Lean-verified fleet scheduler.

        Delegates eligibility and optimality to ``fleet_scheduler.select_worker``
        so slot limits, image exclusivity, dynamic voice I/O yield, circuit
        health, cold-start avoidance, latency heuristics and solar budgets obey
        the formal theorems in ``verification/FleetDispatch.lean``.
        """
        if not candidates:
            return None, None
        with self._lock:
            voice = self._live_voice(time.monotonic())
            reserved = self._board_draw() + (voice.draw_w if voice else 0.0)
            metered = available_w is not None
            if metered:
                if available_w < 0:
                    available_q = 0
                    reserved_q = max(1, int(math.ceil(reserved * 4.0)) + 1)
                else:
                    available_q = int(math.floor(available_w * 4.0))
                    reserved_q = int(math.ceil(reserved * 4.0))
            else:
                available_q = 0
                reserved_q = 0

            is_image = candidates[0].channel.capability == "image"
            req = DispatchRequest(
                is_image=is_image,
                metered=metered,
                single=bool(single),
                available_w=available_q,
                reserved_w=reserved_q,
                any_active=bool(self._active or voice),
                ordered=bool(ordered),
            )

            host_ids = {}
            workers = []
            circuit_waits = {}
            has_peek = hasattr(circuits, "wait_seconds")
            for index, candidate in enumerate(candidates):
                channel = candidate.channel
                host_group = channel.physical_group
                host_id = host_ids.setdefault(host_group, len(host_ids))
                backend = self._active.get(channel.base)
                draws = backend.draws if backend else ()
                limit = settings.max_inflight(channel)
                additional = max(0.0, channel.draw_w - max(draws, default=0.0))
                host_image_busy = self._image_busy(host_group)
                host_any_busy = (
                    (voice is not None and voice.host_group == host_group)
                    or any(b.host_group == host_group for b in self._active.values())
                )
                host_voice_yield = bool(
                    voice is not None
                    and voice.io_host_group
                    and host_group == voice.io_host_group
                )
                wait = circuits.wait_seconds(channel.name) if has_peek else 0
                if wait:
                    circuit_waits[index] = wait
                latency_bucket = latencies.bucket(channel.name) if latencies is not None else 0
                if warm is not None and channel.base in warm:
                    backend_running = warm[channel.base]
                else:
                    backend_running = (not channel.on_demand) or bool(draws)
                explicit_rank = getattr(candidate, "quality_rank", None)
                quality_rank = index if explicit_rank is None else int(explicit_rank)
                workers.append(Worker(
                    id=index,
                    host_group=host_id,
                    capability_ok=True,
                    online=(wait == 0),
                    active_slots=len(draws),
                    max_slots=limit,
                    draw_w=quarter_watts(channel.draw_w),
                    additional_w=int(math.ceil(additional * 4.0)),
                    on_demand=channel.on_demand,
                    backend_running=backend_running,
                    host_image_busy=host_image_busy,
                    host_voice_yield=host_voice_yield,
                    host_any_busy=host_any_busy,
                    quality_rank=quality_rank,
                    latency_bucket=latency_bucket,
                ))

            # Select optimal eligible worker; if a concurrent half-open probe
            # raced between peek and claim, mark that worker offline and retry.
            remaining = list(workers)
            while True:
                chosen_worker = select_worker(req, remaining)
                if chosen_worker is None:
                    break
                candidate = candidates[chosen_worker.id]
                channel = candidate.channel
                wait = circuits.blocked(channel.name, attempt=attempt)
                if not wait:
                    if channel.base in self._active:
                        self._active[channel.base].draws.append(channel.draw_w)
                    else:
                        self._active[channel.base] = ActiveBackend(
                            channel.physical_group, channel.capability == "image", [channel.draw_w])
                    self._scores[channel.base] = ",".join(
                        str(v) for v in worker_score(req, chosen_worker)
                    )
                    return candidate, None
                circuit_waits[chosen_worker.id] = wait
                remaining = [
                    replace(w, online=False) if w.id == chosen_worker.id else w
                    for w in remaining
                ]

            # All candidates ineligible: preserve resource vs. circuit error priority.
            resource_failure = None
            circuit_failure = None
            for worker in remaining:
                reason = rejection_reason(req, worker)
                if reason in ("busy", "power"):
                    resource_failure = (reason, 5)
                elif reason == "circuit" and circuit_failure is None:
                    circuit_failure = ("circuit", circuit_waits.get(worker.id, 5))
            return None, resource_failure or circuit_failure

    def release(self, channel):
        with self._lock:
            backend = self._active[channel.base]
            backend.draws.remove(channel.draw_w)
            if not backend.draws:
                del self._active[channel.base]

    def last_score(self, channel):
        with self._lock:
            return self._scores.get(channel.base)
