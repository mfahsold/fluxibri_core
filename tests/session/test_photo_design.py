import base64
import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from fluxibri.photo_design import PhotoDesignError, plan_photo_print


PNG = base64.b64encode(bytes.fromhex(
    "89504e470d0a1a0a0000000d49484452000000010000000108060000001f15c489"
    "0000000a49444154789c636000000002000148afa4710000000049454e44ae426082")).decode()
BRIEF = {"slogan": "Sonne tanken.", "artwork_prompt": "A sunny badge with bold orange and blue.",
         "layout": "headline_below", "ink": "dark"}


class PhotoDesignTest(unittest.TestCase):
    def setUp(self):
        owner = self
        self.requests = []
        self.status = 200
        self.response = {"choices": [{"message": {"content": json.dumps(BRIEF)},
                                     "finish_reason": "stop"}]}

        class Gate(BaseHTTPRequestHandler):
            def do_POST(self):
                owner.requests.append((self.path, json.loads(
                    self.rfile.read(int(self.headers["Content-Length"])))))
                self.send_response(owner.status)
                self.send_header("Content-Type", "application/json")
                if owner.status == 303:
                    self.send_header("Location", "/untrusted")
                self.end_headers()
                self.wfile.write(json.dumps(owner.response).encode())

            def do_GET(self):
                owner.requests.append((self.path, None))
                self.send_response(200)
                self.end_headers()

            def log_message(self, *_):
                pass

        self.gate = ThreadingHTTPServer(("127.0.0.1", 0), Gate)
        self.thread = threading.Thread(target=self.gate.serve_forever, daemon=True)
        self.thread.start()
        self.url = "http://127.0.0.1:%s/v1" % self.gate.server_port
        self.addCleanup(self.gate.server_close)
        self.addCleanup(self.thread.join, 1)
        self.addCleanup(self.gate.shutdown)

    def test_one_tool_free_vision_request_separates_style_from_system_prompt(self):
        style = "Comic in Blau, Slogan auf Deutsch"
        self.assertEqual(plan_photo_print(self.url, PNG, style), BRIEF)
        [(path, payload)] = self.requests
        self.assertEqual(path, "/v1/chat/completions")
        self.assertEqual(set(payload), {"messages", "temperature", "max_tokens", "stream"})
        system, user = payload["messages"]
        self.assertEqual(system["role"], "system")
        self.assertNotIn(style, system["content"])
        self.assertEqual(user["role"], "user")
        context, image = user["content"]
        self.assertEqual(json.loads(context["text"]), {"style": style})
        self.assertEqual(image["image_url"]["url"], "data:image/png;base64," + PNG)

    def test_only_a_valid_bounded_print_brief_is_returned(self):
        message = self.response["choices"][0]["message"]
        message["content"] = "```json\n" + json.dumps(BRIEF) + "\n```"
        self.assertEqual(plan_photo_print(self.url, PNG), BRIEF)
        for bad in (dict(BRIEF, layout="freeform"), dict(BRIEF, ink=["dark"]),
                    dict(BRIEF, extra="hidden"), dict(BRIEF, slogan="x" * 57),
                    dict(BRIEF, artwork_prompt="x" * 701),
                    dict(BRIEF, artwork_prompt="Sonne tanken. as bold lettering"),
                    dict(BRIEF, artwork_prompt="A sunny badge with a slogan banner"),
                    dict(BRIEF, artwork_prompt="A badge spelled Sonne tanken.")):
            with self.subTest(bad=bad):
                message["content"] = json.dumps(bad)
                with self.assertRaises(PhotoDesignError) as error:
                    plan_photo_print(self.url, PNG)
                self.assertEqual(error.exception.code, "design_invalid")

    def test_a_power_refusal_and_busy_worker_remain_distinguishable(self):
        for status, kind, expected in (
                (503, "power", "design_power"), (429, "capacity", "design_busy"),
                (503, "model_loading", "design_busy"),
                (503, "context_unavailable", "design_busy")):
            with self.subTest(kind=kind):
                self.status, self.response = status, {"error": {"type": kind}}
                with self.assertRaises(PhotoDesignError) as error:
                    plan_photo_print(self.url, PNG)
                self.assertEqual(error.exception.code, expected)

    def test_photo_cannot_be_proxied_or_redirected(self):
        with self.assertRaisesRegex(ValueError, "local Powergate"):
            plan_photo_print("https://example.test", PNG)
        with self.assertRaisesRegex(ValueError, "local PNG or JPEG up to 16 MiB"):
            plan_photo_print(self.url, "https://example.test/photo.png")
        from fluxibri.photo_design import SYSTEM_PROMPT
        self.assertNotIn("Lixity", SYSTEM_PROMPT)
        self.assertEqual(self.requests, [])
        self.status = 303
        with self.assertRaises(PhotoDesignError) as error:
            plan_photo_print(self.url, PNG)
        self.assertEqual(error.exception.code, "design_unavailable")
        self.assertEqual([path for path, _ in self.requests], ["/v1/chat/completions"])
