import threading
import time
import unittest
from unittest import mock

from fluxibri.image_queue import ImageQueue, ImageQueueError


def response(status=200, *, admitted=True, category=None):
    body = {"data": [{"b64_json": "fixture"}]} if status == 200 else {
        "error": {"type": category, "message": "Fixture refusal"}}
    return {"status": status, "admitted": admitted, "payload": body, "retry_after": "1"}


class ImageQueueTest(unittest.TestCase):
    def setUp(self):
        self.queue = ImageQueue()
        self.addCleanup(self.queue.close)

    def enqueue(self, prompt="forest"):
        return self.queue.submit("http://localhost:8091", "generate", {
            "prompt": prompt, "width": 512, "height": 512})

    def status(self, job_id, expected):
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline:
            status = self.queue.status(job_id)
            if status["state"] == expected:
                return status
            time.sleep(.01)
        self.fail(f"Expected {expected}, got {status}")

    def test_fifo_retries_worker_refusal_before_dispatching_next_picture(self):
        requests = []

        def render(_gate, _operation, request):
            requests.append(request["prompt"])
            if len(requests) == 1:
                return response(429, admitted=False, category="capacity")
            return response()

        with mock.patch("fluxibri.image_runtime.render_image", side_effect=render):
            first = self.enqueue("first")["id"]
            waiting = self.status(first, "waiting_for_worker")
            second = self.enqueue("second")["id"]
            self.assertGreater(waiting["retry_at"], time.time())
            self.assertEqual(waiting["reason"], "Fixture refusal")
            self.assertEqual(self.queue.status(second)["position"], 2)
            with self.assertRaises(ImageQueueError) as error:
                self.queue.result(first)
            self.assertEqual(error.exception.code, "image_pending")
            self.status(second, "finished")
            self.assertEqual(requests, ["first", "first", "second"])
            self.assertEqual(self.queue.result(first)["status"], 200)
            self.assertEqual(self.queue.result(first), self.queue.result(first))

    def test_no_retry_after_dispatch_even_if_the_worker_sends_retry_after(self):
        with mock.patch("fluxibri.image_runtime.render_image", return_value=response(503, category="upstream")) as render:
            job = self.enqueue()["id"]
            self.status(job, "failed")
            self.assertEqual(self.queue.result(job)["status"], 503)
            self.assertEqual(render.call_count, 1)

    def test_can_cancel_waiting_picture_without_claiming_to_stop_admitted_render(self):
        entered, release = threading.Event(), threading.Event()
        self.addCleanup(release.set)

        def render(*_):
            entered.set()
            self.assertTrue(release.wait(4))
            return response()

        with mock.patch("fluxibri.image_runtime.render_image", side_effect=render) as renderer:
            active = self.enqueue()["id"]
            self.assertTrue(entered.wait(2))
            waiting = self.enqueue()["id"]
            self.assertEqual(self.queue.cancel(waiting)["state"], "cancelled")
            with self.assertRaises(ImageQueueError) as error:
                self.queue.cancel(active)
            self.assertEqual(error.exception.code, "image_busy")
            release.set()
            self.status(active, "finished")
            self.assertEqual(renderer.call_count, 1)

    def test_loading_worker_waits_for_worker_state_instead_of_failing(self):
        with mock.patch("fluxibri.image_runtime.render_image",
                        return_value=response(503, admitted=False,
                                              category="model_loading")) as render:
            job = self.enqueue()["id"]
            waiting = self.status(job, "waiting_for_worker")
            self.assertIn("retry_at", waiting)
            self.queue.cancel(job)
            self.assertEqual(render.call_count, 1)

    def test_power_refusal_preserves_request_until_retry_or_cancellation(self):
        with mock.patch("fluxibri.image_runtime.render_image",
                        return_value=response(503, admitted=False, category="power_busy")) as render:
            job = self.enqueue()["id"]
            self.assertIn("retry_at", self.status(job, "waiting_for_power"))
            self.queue.cancel(job)
            self.assertEqual(render.call_count, 1)
