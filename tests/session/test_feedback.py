"""The explicit label channel: one turn, one verdict, no content copied."""

import json
from pathlib import Path
import tempfile
import unittest

from fluxibri import feedback


class FeedbackTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="fluxibri-feedback-"))
        self.addCleanup(
            lambda: __import__("shutil").rmtree(self.root, ignore_errors=True))
        sessions = self.root / "sessions"
        sessions.mkdir()
        (sessions / "s_1.json").write_text(json.dumps({
            "conversation": {
                "id": "s_1", "updated_at": 10.0,
                "turns": [
                    {"turn_id": "t_1", "user": "alt", "assistant": "alt", "at": 1.0},
                    {"turn_id": "t_2", "user": "frage", "assistant": "antwort", "at": 2.0},
                ]},
            "lease": {"lifecycle": "closed"},
        }), encoding="utf-8")

    def test_last_turn_is_the_newest_record_and_its_last_turn(self):
        self.assertEqual(feedback.last_turn(self.root)["turn_id"], "t_2")

    def test_a_label_appends_one_row_without_content(self):
        row = feedback.record("schlecht", self.root, now=123.0)
        self.assertEqual(row, {"turn_id": "t_2", "session_id": "s_1",
                               "label": "bad", "at": 123.0})
        rows = [json.loads(line) for line in
                (self.root / "feedback.jsonl").read_text(encoding="utf-8").splitlines()]
        self.assertEqual(rows, [row])
        self.assertNotIn("frage", json.dumps(row))
        self.assertNotIn("antwort", json.dumps(row))

    def test_the_flat_legacy_record_is_readable(self):
        flat = self.root / "flat"
        (flat / "sessions").mkdir(parents=True)
        (flat / "sessions" / "s_2.json").write_text(json.dumps({
            "id": "s_2", "updated_at": 20.0,
            "turns": [{"turn_id": "t_9", "user": "u", "assistant": "a"}],
        }), encoding="utf-8")
        self.assertEqual(feedback.last_turn(flat)["turn_id"], "t_9")

    def test_an_unknown_label_is_an_error(self):
        with self.assertRaises(ValueError):
            feedback.record("vielleicht", self.root)

    def test_no_completed_turn_means_nothing_to_label(self):
        empty = self.root / "empty"
        empty.mkdir()
        with self.assertRaises(ValueError):
            feedback.record("gut", empty)


if __name__ == "__main__":
    unittest.main()
