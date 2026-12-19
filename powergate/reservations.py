"""Atomic power reservations for model requests and the continuous voice lease."""

import secrets
import threading
import time
from dataclasses import dataclass, replace

from config import LOCAL_HOST_GROUP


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
                    *, adaptive_tts=False):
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
                                     host_group, adaptive_tts, tier)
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

    def acquire(self, candidates, settings, circuits, available_w=None, single=False,
                attempt=None, ordered=False):
        """Reserve one eligible backend slot before sending a request.

        With ``ordered`` the candidates are tried in the given order and the
        first free one wins: that is an alias, a list of workers of different
        strength. Without it work is distributed across eligible workers:
        least loaded first, then prefer an already-active backend (no extra
        board draw), then lower draw. This keeps the energy cost low while
        using free capacity for speed.
        """
        with self._lock:
            voice = self._live_voice(time.monotonic())
            reserved = self._board_draw() + (voice.draw_w if voice else 0)
            ready = []
            failure = None
            for index, candidate in enumerate(candidates):
                channel = candidate.channel
                host_group = channel.physical_group
                if channel.capability == "image":
                    if ((voice and voice.host_group == host_group)
                            or any(backend.host_group == host_group for backend in self._active.values())):
                        failure = ("busy", 5)
                        continue
                elif self._image_busy(host_group):
                    failure = ("busy", 5)
                    continue
                backend = self._active.get(channel.base)
                draws = backend.draws if backend else ()
                limit = settings.max_inflight(channel)
                if limit and len(draws) >= limit:
                    failure = ("busy", 5)
                    continue
                additional = max(0, channel.draw_w - max(draws, default=0))
                if (available_w is not None
                        and ((single and (self._active or voice))
                             or (not single and reserved + additional > available_w))):
                    failure = ("power", 5)
                    continue
                if ordered:
                    key = (index,)
                else:
                    load = len(draws) / (limit or 1)
                    # Distribute first (speed), then avoid waking an idle board
                    # and prefer the cheaper worker (energy).
                    key = (load, 0 if draws else 1, additional, channel.draw_w, index)
                ready.append((key, candidate))
            for _, candidate in sorted(ready, key=lambda entry: entry[0]):
                channel = candidate.channel
                wait = circuits.blocked(channel.name, attempt=attempt)
                if wait:
                    failure = failure or ("circuit", wait)
                    continue
                if channel.base in self._active:
                    self._active[channel.base].draws.append(channel.draw_w)
                else:
                    self._active[channel.base] = ActiveBackend(
                        channel.physical_group, channel.capability == "image", [channel.draw_w])
                return candidate, None
            return None, failure

    def release(self, channel):
        with self._lock:
            backend = self._active[channel.base]
            backend.draws.remove(channel.draw_w)
            if not backend.draws:
                del self._active[channel.base]
