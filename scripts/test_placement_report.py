"""The placement CLI on the shipped example; no host state is read."""

from contextlib import redirect_stdout
import io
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
        self.assertEqual(plan.node_of("forced-status-tools"), "edge-gpu")
        self.assertEqual(len(plan.used_nodes), 2)
        text = placement_report.render(plan)
        self.assertIn("Assignment", text)
        self.assertIn("Utility", text)
        self.assertIn("large-text -> workstation: fit 10.70", text)

    def test_cli_explains_the_same_alternatives_in_text_and_json(self):
        manifest = str(ROOT / "deploy" / "placement.example.json")
        output = io.StringIO()
        with redirect_stdout(output):
            self.assertEqual(placement_report.main([manifest, "--explain"]), 0)
        self.assertIn("tiny-node: fit 0.00 (service placement, no task-performance score)", output.getvalue())
        output = io.StringIO()
        with redirect_stdout(output):
            self.assertEqual(placement_report.main([manifest, "--json"]), 0)
        data = json.loads(output.getvalue())
        verdict = next(v for v in data["verdicts"] if v["function"] == "search-door")
        candidate = next(c for c in verdict["candidates"] if c["node"] == "tiny-node")
        self.assertEqual(candidate["fit"], 0)
        self.assertEqual(candidate["used_nodes"], 3)
        self.assertEqual(dict(data["assignment"])["search-door"], verdict["node"])

    def test_manifest_uses_domain_defaults_and_overrides_one_node_budget(self):
        manifest = {"nodes": [{"name": "a"}, {"name": "b", "ram_gb": 8, "worker_ram_gb": 2}],
                    "functions": [{"name": "service"}]}
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "manifest.json"
            path.write_text(json.dumps(manifest), encoding="utf-8")
            nodes, functions = placement_report.load(path)
        self.assertEqual(nodes[0], placement_report.Node("a"))
        self.assertEqual(nodes[1].usable_ram_gb, 2)
        self.assertEqual(functions, [placement_report.Function("service")])

    def test_a_malformed_manifest_is_an_error_not_a_guess(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "bad.json"
            path.write_text(json.dumps(["not", "an", "object"]), encoding="utf-8")
            with self.assertRaises(ValueError):
                placement_report.load(path)


if __name__ == "__main__":
    unittest.main()
