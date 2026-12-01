import contextlib
import io
import json
import os
import shutil
import tempfile
import unittest

import ask
from ask import friendly


class FriendlyTest(unittest.TestCase):
    """The refusals a person reads must be one honest sentence each."""

    def test_power_refusal_names_the_sun_and_the_wait(self):
        text = friendly(503, {"error": {"type": "power", "message": "not enough surplus"}},
                        {"Retry-After": "900"})
        self.assertIn("Sonnenstrom", text)
        self.assertIn("15 Minuten", text)

    def test_budget_refusal_is_not_a_sun_refusal(self):
        text = friendly(503, {"error": {"type": "power_budget",
                                        "message": "background energy budget spent for today"}},
                        {"Retry-After": "3600"})
        self.assertIn("Budget", text)
        self.assertNotIn("Sonnenstrom", text)

    def test_answer_is_the_content(self):
        text = friendly(200, {"choices": [{"message": {"content": "Hallo!"}}]}, {})
        self.assertEqual(text, "Hallo!")

    def test_session_and_busy(self):
        self.assertIn("Sprachanfrage", friendly(403, {"error": {"type": "session",
                                                                "message": "no voice channel"}}, {}))
        self.assertIn("schon jemand", friendly(429, {"error": {"type": "session",
                                                              "message": "x"}}, {"Retry-After": "30"}))

    def test_empty_content_says_so(self):
        text = friendly(200, {"choices": [{"message": {"content": ""}}]}, {})
        self.assertIn("leere Antwort", text)


class SharedMemoryTest(unittest.TestCase):
    """The front door uses the loop's memory: facts ride above the question,
    every answered question becomes one episode in the shared journal."""

    def setUp(self):
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir, True)
        self.seen = {}
        self.answer = "Es scheint Sonne auf den Speicher."

        def fake_post(base, question, timeout=90):
            self.seen["question"] = question
            return 200, {"choices": [{"message": {"content": self.answer}}]}, {}

        self.original_post = ask.post_chat
        ask.post_chat = fake_post
        self.addCleanup(setattr, ask, "post_chat", self.original_post)
        self.previous_env = os.environ.get("FLUXIBRI_MEMORY")
        os.environ["FLUXIBRI_MEMORY"] = self.dir
        self.addCleanup(self._restore_env)

    def _restore_env(self):
        if self.previous_env is None:
            os.environ.pop("FLUXIBRI_MEMORY", None)
        else:
            os.environ["FLUXIBRI_MEMORY"] = self.previous_env

    def ask(self, *argv):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = ask.main(["--url", "http://x", *argv])
        return code, out.getvalue()

    def journal(self):
        path = os.path.join(self.dir, "journal.jsonl")
        if not os.path.exists(path):
            return []
        return [json.loads(line) for line in
                open(path, encoding="utf-8").read().strip().splitlines()]

    def test_one_answered_question_becomes_one_episode(self):
        code, text = self.ask("Wie wird das Wetter?")
        self.assertEqual(code, 0)
        self.assertEqual(text.strip(), self.answer)
        rows = self.journal()
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["prompt"], "Wie wird das Wetter?")
        self.assertEqual(rows[0]["kind"], "ask")
        self.assertIn(rows[0]["summary"], self.answer)

    def test_a_live_fact_rides_above_the_question_verbatim(self):
        with open(os.path.join(self.dir, "facts.jsonl"), "w", encoding="utf-8") as handle:
            handle.write(json.dumps({"text": "Die Haustür ist blau",
                                     "valid_from": 1, "valid_to": None}) + "\n")
        self.ask("Wie ist die Tür?")
        self.assertIn("[global context]", self.seen["question"])
        self.assertIn("Haustür ist blau", self.seen["question"])
        self.assertTrue(self.seen["question"].endswith("Wie ist die Tür?"))

    def test_no_memory_means_nothing_was_asked_and_nothing_was_kept(self):
        self.ask("--no-memory", "Was ist?")
        self.assertEqual(self.seen["question"], "Was ist?")
        self.assertEqual(self.journal(), [])

    def test_a_refusal_is_not_a_memory_worth_having(self):
        def refuse(base, question, timeout=90):
            return 503, {"error": {"type": "power", "message": "no"}}, {"Retry-After": "60"}
        original = ask.post_chat
        ask.post_chat = refuse
        self.addCleanup(setattr, ask, "post_chat", original)
        code, text = self.ask("Und jetzt?")
        self.assertEqual(code, 1)
        self.assertIn("Sonnenstrom", text)
        self.assertEqual(self.journal(), [])


if __name__ == "__main__":
    unittest.main()
