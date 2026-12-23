"""Bounded Photo Booth queue, independent of the background task scheduler."""

from dataclasses import dataclass
import secrets
import threading
import time
from typing import Optional

from . import image_runtime
from .ui_strings import t

MAX_WAIT = 3600
RESULT_TTL = 600
MAX_PENDING = 8
MAX_RESULTS = 4
TERMINAL = frozenset({"finished", "failed", "cancelled"})
POWER_WAIT = frozenset({"power", "power_busy", "power_budget"})
WORKER_WAIT = frozenset({"capacity", "upstream", "model_loading", "context_unavailable"})
RETRYABLE_REFUSALS = POWER_WAIT | WORKER_WAIT


class ImageQueueError(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code
        self.message = message


@dataclass
class Render:
    id: str
    gate_url: str
    operation: str
    request: dict
    wait_until: float
    state: str = "queued"
    ready_at: float = 0.0
    retry_at: Optional[float] = None
    reason: str = ""
    response: Optional[dict] = None
    finished_at: float = 0.0


class ImageQueue:
    """One dispatching image lane. Powergate alone admits each attempt."""

    def __init__(self):
        self._changed = threading.Condition()
        self._jobs: dict[str, Render] = {}
        self._closed = False
        self._worker = None

    def _active(self):
        return [job for job in self._jobs.values() if job.state not in TERMINAL]

    def _prune(self):
        retention = time.monotonic() - RESULT_TTL
        finished = sorted((job for job in self._jobs.values() if job.state in TERMINAL),
                          key=lambda job: job.finished_at)
        excess = max(0, len(finished) - MAX_RESULTS)
        for index, job in enumerate(finished):
            if index < excess or job.finished_at < retention:
                self._jobs.pop(job.id)

    def _get(self, job_id):
        self._prune()
        if not isinstance(job_id, str) or job_id not in self._jobs:
            raise ImageQueueError("image_unknown", t("image.queue.missing"))
        return self._jobs[job_id]

    def _public(self, job):
        status = {"id": job.id, "state": job.state}
        if job.reason:
            status["reason"] = job.reason
        if job.retry_at is not None:
            status["retry_at"] = job.retry_at
        if job.state == "queued":
            waiting = [entry for entry in self._active() if entry.state != "rendering"]
            status["position"] = waiting.index(job) + 1
        return status

    def submit(self, gate_url, operation, request):
        request = dict(image_runtime.image_request(operation, request))
        with self._changed:
            if self._closed:
                raise ImageQueueError("image_unavailable", t("image.queue.closed"))
            self._prune()
            if len(self._active()) >= MAX_PENDING:
                raise ImageQueueError("image_queue_full", t("image.queue.full"))
            job = Render("img-" + secrets.token_hex(12), gate_url, operation, request,
                         time.monotonic() + MAX_WAIT)
            self._jobs[job.id] = job
            if self._worker is None:
                self._worker = threading.Thread(target=self._run, name="image-queue", daemon=True)
                self._worker.start()
            self._changed.notify_all()
            return self._public(job)

    def status(self, job_id):
        with self._changed:
            return self._public(self._get(job_id))

    def counts(self):
        with self._changed:
            self._prune()
            counts = {}
            for job in self._jobs.values():
                counts[job.state] = counts.get(job.state, 0) + 1
            return counts

    def result(self, job_id):
        with self._changed:
            job = self._get(job_id)
            if job.response is not None:
                return job.response
            if job.state in TERMINAL:
                raise ImageQueueError("image_" + job.state, job.reason)
            raise ImageQueueError("image_pending", t("image.queue.pending"))

    def cancel(self, job_id):
        with self._changed:
            job = self._get(job_id)
            if job.state == "rendering":
                raise ImageQueueError("image_busy", t("image.queue.active"))
            if job.state not in TERMINAL:
                self._finish(job, "cancelled", t("image.queue.cancelled"))
                self._changed.notify_all()
            return self._public(job)

    def close(self):
        with self._changed:
            self._closed = True
            self._changed.notify_all()

    def _finish(self, job, state, reason="", response=None):
        job.state = state
        job.reason = reason
        job.retry_at = None
        job.request = {}
        job.response = response
        job.finished_at = time.monotonic()
        self._prune()

    def _next(self):
        while not self._closed:
            self._prune()
            active = self._active()
            if not active:
                return None
            job = active[0]
            now = time.monotonic()
            if now >= job.wait_until:
                self._finish(job, "failed", t("image.queue.wait_expired"))
                continue
            if job.ready_at > now:
                self._changed.wait(min(job.ready_at, job.wait_until) - now)
                continue
            job.state = "rendering"
            job.reason = ""
            job.retry_at = None
            return job
        return None

    def _run(self):
        while True:
            with self._changed:
                job = self._next()
                if job is None:
                    self._worker = None
                    return
            try:
                response = image_runtime.render_image(job.gate_url, job.operation, job.request)
            except (OSError, ValueError, TypeError):
                # An interrupted upstream response can still have produced an image.
                with self._changed:
                    self._finish(job, "failed", t("image.queue.transport"))
            else:
                with self._changed:
                    self._settle(job, response)

    def _settle(self, job, response):
        status = response["status"]
        if status == 200:
            self._finish(job, "finished", response=response)
            return
        payload = response.get("payload")
        error = payload.get("error") if isinstance(payload, dict) else None
        error = error if isinstance(error, dict) else {}
        reason = error.get("message")
        reason = reason[:400] if isinstance(reason, str) and reason else t("image.queue.transport")
        category = error.get("type")
        delay = response.get("retry_after", "")
        if (status in (429, 503) and not response.get("admitted") and isinstance(category, str)
                and category in RETRYABLE_REFUSALS
                and isinstance(delay, str) and delay.isascii() and delay.isdecimal() and len(delay) <= 8):
            seconds = min(MAX_WAIT, max(1, int(delay)))
            job.state = "waiting_for_power" if category in POWER_WAIT else "waiting_for_worker"
            job.reason = reason
            job.ready_at = min(job.wait_until, time.monotonic() + seconds)
            job.retry_at = time.time() + max(0.0, job.ready_at - time.monotonic())
            return
        self._finish(job, "failed", reason, response)
