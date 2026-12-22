import json
import tempfile
import unittest
from contextlib import redirect_stdout, redirect_stderr
from io import StringIO
from unittest.mock import patch

from harness.memory import Memory
from harness.memory_compiler import commit_review
from harness import solar_status


class SolarStatusTest(unittest.TestCase):
    def setUp(self):
        self.model = solar_status.load_model()
        self.power = {"reachable": True, "mode": "on", "source": "simulated", "age_s": 0,
                      "decision": {"allowed": True}, "vision": {"allowed": False},
                      "voice": {"allowed": False}}

    def test_text_and_vision_stay_separate(self):
        status = solar_status.summarize(self.power, self.model)
        self.assertEqual(status["state"], "simulated")
        self.assertTrue(status["text_allowed"])
        self.assertFalse(status["vision_allowed"])

    def test_unavailable_or_malformed_status_never_becomes_a_grant(self):
        for value in ({"reachable": False}, {}, dict(self.power, source="unexpected"),
                      dict(self.power, mode=None),
                      dict(self.power, age_s=float("nan")),
                      dict(self.power, decision={"allowed": 1}),
                      dict(self.power, error="stale")):
            with self.subTest(value=value):
                self.assertEqual(solar_status.summarize(value, self.model)["state"], "unknown")

    def test_missing_vision_is_unknown_not_inferred(self):
        self.power.pop("vision")
        self.assertIsNone(solar_status.summarize(self.power, self.model)["vision_allowed"])

    def test_record_is_reviewable_and_never_automatically_applies(self):
        with tempfile.TemporaryDirectory() as root:
            memory = Memory(root)
            status = solar_status.summarize(self.power, self.model)
            change = solar_status.record(memory, status, 1000, self.model)
            self.assertEqual(change["change"]["observed"], "simulated")
            self.assertEqual(change["change"]["expected_for_plant"], "exporter")
            self.assertEqual(memory.facts(), [])
            episode, = memory.journal_store.load()
            self.assertEqual(episode["job_model_patch"], change)
            self.assertEqual(change["proposal"]["evidence"]["quote"], episode["prompt"])
            ref = change["proposal"]["evidence"]["ref"]
            self.assertEqual(solar_status.saved_candidate(memory, ref), change["proposal"])
            with self.assertRaises(ValueError):
                solar_status.saved_candidate(memory, "../facts.jsonl")
            self.assertTrue(commit_review(memory, change["proposal"]))
            self.assertFalse(commit_review(memory, change["proposal"]))
            self.assertEqual(len(memory.facts()), 1)

    def test_failed_record_does_not_mutate_facts_and_can_retry(self):
        with tempfile.TemporaryDirectory() as root:
            memory = Memory(root)
            status = solar_status.summarize(self.power, self.model)
            with patch.object(memory, "append", side_effect=OSError("disk full")):
                with self.assertRaises(OSError):
                    solar_status.record(memory, status, 1000, self.model)
            self.assertEqual(memory.facts(), [])
            self.assertEqual(memory.journal_store.load(), [])
            self.assertIsNotNone(solar_status.record(memory, status, 1000, self.model))

    def test_recording_plant_source_creates_no_simulation_claim(self):
        status = solar_status.summarize(dict(self.power, source="exporter"), self.model)
        self.assertIsNone(solar_status.candidate(status, 1000, self.model))

    def test_cli_reports_storage_failure_without_approving(self):
        with patch.object(solar_status.PowerClient, "status", return_value=self.power), \
             patch.object(solar_status, "record", side_effect=OSError("disk full")), \
             patch("harness.memory_cli._approve") as approve, \
             redirect_stdout(StringIO()), redirect_stderr(StringIO()) as error:
            self.assertEqual(solar_status.main(["--review"]), 1)
            self.assertIn("retry", error.getvalue())
            approve.assert_not_called()

    def test_development_mode_is_a_dated_review_candidate(self):
        status = solar_status.summarize(dict(self.power, mode="off"), self.model)
        change = solar_status.candidate(status, 1000, self.model)
        self.assertEqual(change["change"]["observed"], "development")
        self.assertIn("bypassed", change["proposal"]["text"])

    def test_invalid_map_is_rejected(self):
        with tempfile.TemporaryDirectory() as root:
            path = solar_status.MODEL_PATH.__class__(root) / "map.json"
            path.write_text(json.dumps({"schema": 1, "job": "solar-status", "version": 1,
                                        "expected_plant_source": "unknown"}))
            with patch.object(solar_status, "MODEL_PATH", path):
                with self.assertRaises(ValueError):
                    solar_status.load_model()

    def test_synthetic_comparison_reports_scope_and_unmeasured_energy(self):
        comparison = solar_status.evaluate(self.model)
        self.assertEqual(comparison["cases"], 2)
        self.assertEqual(comparison["job"]["correct"], 2)
        self.assertEqual(comparison["tool"]["correct"], 2)
        self.assertIsNone(comparison["job"]["watt_hours"])


if __name__ == "__main__":
    unittest.main()
