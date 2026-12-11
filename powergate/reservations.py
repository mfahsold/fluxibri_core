"""Atomic power reservations for model requests and the continuous voice lease."""

import secrets
import threading
import time
from dataclasses import dataclass


@dataclass
class VoiceGrant:
    id: str
    model: str
    draw_w: float
    deadline: float
    hard_end: float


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
        return sum(max(draws) for draws in self._active.values())

    def voice_status(self, draw_w, available_w):
        with self._lock:
            busy = self._live_voice(time.monotonic()) is not None
            return busy, self._board_draw() + draw_w <= available_w

    def start_voice(self, model, seconds, draw_w, available_w):
        with self._lock:
            now = time.monotonic()
            if self._live_voice(now):
                return None, "busy"
            if available_w is not None and self._board_draw() + draw_w > available_w:
                return None, "power"
            grant_id = secrets.token_urlsafe(16)
            self._voice = VoiceGrant(grant_id, model, draw_w, now + seconds, now + seconds)
            return grant_id, None

    def voice_info(self, grant_id):
        with self._lock:
            now = time.monotonic()
            grant = self._live_voice(now)
            if grant is None or grant.id != grant_id:
                return None, 0.0
            return grant.model, grant.deadline - now

    def renew_voice(self, grant_id, seconds, available_w):
        with self._lock:
            now = time.monotonic()
            grant = self._live_voice(now)
            if grant is None or grant.id != grant_id:
                return 0.0, "expired"
            if self._board_draw() + grant.draw_w > available_w:
                self._voice = None
                return 0.0, "power"
            grant.deadline = min(grant.hard_end, now + seconds)
            return grant.deadline - now, None

    def end_voice(self, grant_id):
        with self._lock:
            grant = self._live_voice(time.monotonic())
            if grant is None or grant.id != grant_id:
                return False
            self._voice = None
            return True

    def snapshot(self):
        with self._lock:
            occupied = {base: len(draws) for base, draws in self._active.items()}
            return occupied, self._live_voice(time.monotonic()) is not None

    def acquire(self, candidates, settings, circuits, available_w=None, single=False,
                attempt=None):
        """Reserve one eligible backend slot before sending a request."""
        with self._lock:
            voice = self._live_voice(time.monotonic())
            reserved = self._board_draw() + (voice.draw_w if voice else 0)
            ready = []
            failure = None
            for candidate in candidates:
                channel = candidate.channel
                active = self._active.get(channel.base, [])
                limit = settings.max_inflight(channel)
                if limit and len(active) >= limit:
                    failure = ("busy", 5)
                    continue
                additional = max(0, channel.draw_w - max(active, default=0))
                if (available_w is not None
                        and ((single and (self._active or voice))
                             or (not single and reserved + additional > available_w))):
                    failure = ("power", 5)
                    continue
                ready.append((len(active) / (limit or 1), candidate))
            for _, candidate in sorted(ready, key=lambda entry: entry[0]):
                channel = candidate.channel
                wait = circuits.blocked(channel.name, attempt=attempt)
                if wait:
                    failure = failure or ("circuit", wait)
                    continue
                self._active.setdefault(channel.base, []).append(channel.draw_w)
                return candidate, None
            return None, failure

    def release(self, channel):
        with self._lock:
            active = self._active[channel.base]
            active.remove(channel.draw_w)
            if not active:
                del self._active[channel.base]
