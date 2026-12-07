"""Small thread-safe event fan-out for session subscribers.

The stream is runtime state, not event sourcing.  Slow consumers may drop
events; a session is always available through the request/response API.
"""

from __future__ import annotations

import queue
import threading
import time
from typing import Any, Dict, Iterable, Optional


class EventBus:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._subscribers: Dict[int, queue.Queue] = {}
        self._next_id = 1

    def subscribe(self) -> tuple[int, queue.Queue]:
        with self._lock:
            token = self._next_id
            self._next_id += 1
            stream: queue.Queue = queue.Queue(maxsize=256)
            self._subscribers[token] = stream
            return token, stream

    def unsubscribe(self, token: int) -> None:
        with self._lock:
            self._subscribers.pop(token, None)

    def publish(self, name: str, payload: Optional[Dict[str, Any]] = None) -> Dict[str, Any]:
        event = {
            "event": name,
            "ts": time.time(),
            "data": payload or {},
        }
        with self._lock:
            subscribers = list(self._subscribers.values())
        for stream in subscribers:
            try:
                stream.put_nowait(event)
            except queue.Full:
                try:
                    stream.get_nowait()
                    stream.put_nowait(event)
                except (queue.Empty, queue.Full):
                    pass
        return event
