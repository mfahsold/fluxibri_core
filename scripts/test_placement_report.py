"""The placement CLI on the shipped example; no host state is read."""

import json
from pathlib import Path
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

import placement_report  # noqa: E402


class PlacementReportTest(unittest.TestCase):
    def test_the_example_manifest_yields_a_complete_plan(self):
        nodes, functions = placement_report.load(
            ROOT / "deploy" / "placement.example.json")
        plan = placement_report.solve(nodes, functions)
        self.assertEqual(plan.unplaced, ())
        self.assertIn("large-text", dict(plan.assignment))
        self.assertIn("workstation", plan.used_nodes)
        text = placement_report.render(plan)
        self.assertIn("Zuordnung", text)
        self.assertIn("Nutzen", text)

    def test_a_malformed_manifest_is_an_error_not_a_guess(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "bad.json"
            path.write_text(json.dumps(["not", "an", "object"]), encoding="utf-8")
            with self.assertRaises(ValueError):
                placement_report.load(path)


if __name__ == "__main__":
    unittest.main()
