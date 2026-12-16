from contextlib import redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import threading
import unittest
from unittest.mock import patch

from scripts.swarm_panel import (CASES, MeterSample, SupplyMeter, main, measure_arm, measured_window,
                                qualification, read_held_out, run_arm, score_answer, score_receipt,
                                summarize)


WORKERS = ("north:small", "south:small")
BASELINE = "main:large"


class FixtureGate:
    def __init__(self, *, concurrent=False, rejected=()):
        self.barrier = threading.Barrier(2, timeout=2) if concurrent else None
        self.rejected = rejected
        self.prompts = {}

    def inventory(self, _baseline, _workers, _allow_unmetered):
        return "on"

    def call(self, model, stage, prompt, expected, _origin, _show_answers, *, receipt_source=None):
        self.prompts[stage] = (model, prompt)
        if self.barrier and stage.startswith("branch-"):
            self.barrier.wait()
        success = stage not in self.rejected
        return {"stage": stage, "success": success}, expected if success else None


def receipt_case():
    return {
        "id": "home-repairs", "group": "service-invoices",
        "sources": [
            {"text": "Dachwerk\nR-3\nZu zahlen 63,25 EUR\nZahlbar bis 2027-01-16",
             "expected": {"issuer": "Dachwerk", "receipt_id": "R-3", "amount_cents": 6325,
                          "currency": "EUR", "due": "2027-01-16"}},
            {"text": "Holzhaus\nM-8\nGesamt 45,99 EUR\nFällig 16.01.2027",
             "expected": {"issuer": "Holzhaus", "receipt_id": "M-8", "amount_cents": 4599,
                          "currency": "EUR", "due": "2027-01-16"}},
        ],
        "expected": {"total_cents": 10924, "currency": "EUR", "first_due": "2027-01-16",
                     "first_receipts": ["R-3", "M-8"]},
    }


def outcome(correct, seconds, *, on_time=None, energy=None):
    return {"success": correct, "seconds": seconds, "requests": 1,
            "correct_by_deadline": on_time, "supply_energy": energy}


class SwarmPanelTest(unittest.TestCase):
    def test_scoring_checks_types_and_rejects_missing_or_invented_fields(self):
        expected = {"count": 1}
        self.assertEqual(score_answer('{\"count\": 1}', expected), ("", expected))
        self.assertEqual(score_answer('```json\n{\"count\": 1}\n```', expected), ("", expected))
        for answer in ('{\"count\": true}', '{\"count\": 1, \"extra\": 2}', '{}',
                       '{\"count\": 2, \"count\": 1}'):
            with self.subTest(answer=answer):
                self.assertIsNone(score_answer(answer, expected)[1])

    def test_parallel_branches_overlap_and_join_receives_only_validated_parts(self):
        gate = FixtureGate(concurrent=True)
        report = run_arm("receipts", "parallel", BASELINE, WORKERS, gate)
        self.assertTrue(report["success"])
        self.assertEqual(report["requests"], 3)
        self.assertEqual(gate.prompts["branch-1"][0], WORKERS[0])
        self.assertEqual(gate.prompts["branch-2"][0], WORKERS[1])
        route, prompt = gate.prompts["join"]
        self.assertEqual(route, BASELINE)
        self.assertIn('"id": "N-24"', prompt)
        self.assertIn('"id": "S-31"', prompt)
        self.assertNotIn("N-13", prompt)
        self.assertNotIn(str(CASES["receipts"].expected["total_eur"]), prompt)

    def test_failed_branch_prevents_join_and_independent_jobs_never_join(self):
        refused = FixtureGate(rejected={"branch-1"})
        report = run_arm("opening", "sequential", BASELINE, WORKERS, refused)
        self.assertFalse(report["success"])
        self.assertEqual(report["requests"], 2)
        self.assertNotIn("join", refused.prompts)
        independent = FixtureGate(concurrent=True)
        report = run_arm("independent", "parallel", BASELINE, WORKERS, independent)
        self.assertTrue(report["success"])
        self.assertEqual(report["requests"], 2)
        self.assertNotIn("join", independent.prompts)

    def test_baseline_split_control_keeps_all_steps_on_one_model(self):
        gate = FixtureGate()
        report = run_arm("inventory", "same-model", BASELINE, WORKERS, gate)
        self.assertTrue(report["success"])
        self.assertEqual(list(gate.prompts), ["branch-1", "branch-2", "join"])
        self.assertTrue(all(model == BASELINE for model, _ in gate.prompts.values()))

    def test_code_join_uses_exact_branch_values_and_makes_no_third_request(self):
        for case in CASES:
            with self.subTest(case=case):
                gate = FixtureGate(concurrent=True)
                report = run_arm(case, "code-join", BASELINE, WORKERS, gate, show_answers=True)
                self.assertEqual(report["stages"][-1]["answer"], CASES[case].expected)
                self.assertEqual(report["requests"], 2)
                self.assertNotIn("join", gate.prompts)
        failed = FixtureGate(rejected={"branch-2"})
        report = run_arm("receipts", "code-join", BASELINE, WORKERS, failed)
        self.assertFalse(report["success"])
        self.assertEqual(len(report["stages"]), 2)

    def test_matched_time_comparison_uses_only_successful_pairs(self):
        def result(ok, seconds):
            return {"success": ok, "seconds": seconds, "requests": 1}

        report = summarize([
            {"single": result(True, 4), "sequential": result(True, 5), "parallel": result(True, 2)},
            {"single": result(True, 5), "sequential": result(True, 6), "parallel": result(False, 1)},
        ])
        self.assertEqual(report["arms"]["parallel"], {"trials": 2, "passed": 1, "requests": 2})
        self.assertEqual(report["matched"]["single_to_parallel"], {"pairs": 1, "median_seconds_saved": 2})
        self.assertEqual(report["matched"]["sequential_to_parallel"], {"pairs": 1, "median_seconds_saved": 3})

    def test_deadline_grades_the_whole_task_and_counts_failed_attempt_costs(self):
        with patch("scripts.swarm_panel.time.monotonic", side_effect=[20, 23]):
            late = run_arm("receipts", "single", BASELINE, WORKERS, FixtureGate(), deadline=2)
        self.assertTrue(late["success"])
        self.assertFalse(late["correct_by_deadline"])

        report = summarize([
            {"single": outcome(True, 1, on_time=True), "parallel": outcome(False, 3, on_time=False)},
            {"single": late, "parallel": outcome(True, 4, on_time=True)},
        ])
        self.assertEqual(report["matched"]["single_to_parallel"]["pairs"], 0)
        self.assertEqual(report["end_to_end"]["single"]["seconds_per_success"], 4)
        self.assertEqual(report["end_to_end"]["parallel"]["correct_by_deadline"], 1)

    def test_held_out_cli_runs_all_arms_and_uses_independent_reference(self):
        case = receipt_case()
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "held-out.local.json"
            path.write_text(json.dumps([case]), encoding="utf-8")
            output = io.StringIO()
            with patch("scripts.swarm_panel.PanelGate", return_value=FixtureGate()), redirect_stdout(output):
                result = main(["--baseline", BASELINE, "--worker", WORKERS[0], "--worker", WORKERS[1],
                               "--held-out", str(path), "--deadline", "20"])
            self.assertEqual(result, 0)
            lines = [json.loads(line) for line in output.getvalue().splitlines()]
            self.assertEqual(lines[0]["configuration"]["max_tokens"], 512)
            self.assertEqual({line["arm"]: line["requests"] for line in lines[1:-1]},
                             {"single": 1, "sequential": 3, "parallel": 3, "code-join": 2})
            evidence = lines[-1]["qualification"]["arms"]["code-join"]
            self.assertEqual(evidence["groups"], 1)
            self.assertFalse(evidence["quality_threshold_met"])
            self.assertIsNone(evidence["supply_energy"]["total_joules"])

            case["expected"]["total_cents"] -= 1
            path.write_text(json.dumps([case]), encoding="utf-8")
            group, definition = read_held_out(path)[case["id"]]
            row = run_arm(case["id"], "code-join", BASELINE, WORKERS, FixtureGate(),
                          case=definition, show_answers=True)
            self.assertEqual(group, case["group"])
            self.assertFalse(row["success"])
            self.assertEqual(row["stages"][-1]["answer"]["total_cents"], 10924)
            self.assertEqual(row["stages"][-1]["answer"]["first_receipts"], ["R-3", "M-8"])

            other = {**case, "id": "same-work", "group": "different-label"}
            path.write_text(json.dumps([case, other]), encoding="utf-8")
            with self.assertRaisesRegex(ValueError, "duplicate source pair"):
                read_held_out(path)

    def test_held_out_branch_checks_quoted_evidence_as_well_as_correct_fields(self):
        branch = receipt_case()["sources"][0]
        fields = branch["expected"]
        evidence = {"issuer": "Dachwerk", "receipt_id": "R-3", "amount_cents": "63,25 EUR",
                    "currency": "63,25 EUR", "due": "Zahlbar bis 2027-01-16"}
        self.assertEqual(score_receipt(json.dumps({**fields, "evidence": evidence}),
                                       fields, branch["text"]), ("", fields))
        evidence["due"] = "Due 2027-01-16"
        self.assertEqual(score_receipt(json.dumps({**fields, "evidence": evidence}),
                                       fields, branch["text"]), ("invalid evidence for receipt", None))

    def test_wilson_qualification_counts_each_group_once_and_uses_late_attempts(self):
        good = {"parallel": outcome(True, 1, on_time=True)}
        late = {"parallel": outcome(True, 3, on_time=False)}
        results = {"receipt-a": [good] * 35, "receipt-b": [late]}
        groups = {"receipt-a": "layout-1", "receipt-b": "layout-1"}
        report = qualification(results, groups, 2, "on")["arms"]["parallel"]
        self.assertEqual(report["groups"], 1)
        self.assertEqual(report["failed_groups"], 1)
        self.assertFalse(report["quality_threshold_met"])

        results = {str(index): [good] for index in range(35)}
        groups = {name: name for name in results}
        self.assertTrue(qualification(results, groups, 2, "on")["arms"]["parallel"]["quality_threshold_met"])
        self.assertFalse(qualification(results, groups, 2, "off")["arms"]["parallel"]["quality_threshold_met"])

    def test_supply_counter_is_fresh_monotone_and_includes_failed_attempts(self):
        first = MeterSample("complete rig AC", "m1", 1, 200)
        middle = MeterSample("complete rig AC", "m1", 2, 220)
        last = MeterSample("complete rig AC", "m1", 4, 250)
        row1 = outcome(True, 1, on_time=True, energy=measured_window(first, middle))
        row2 = outcome(False, 2, on_time=False, energy=measured_window(middle, last))
        trials = [{"parallel": row1}, {"parallel": row2}]
        energy = summarize(trials)["end_to_end"]["parallel"]["supply_energy"]
        self.assertEqual(energy, {"boundary": "complete rig AC", "meter_id": "m1",
                                  "total_joules": 50, "joules_per_success": 50})
        row2["energy_error"] = "Worker completion is unknown."
        self.assertIsNone(summarize(trials)["end_to_end"]["parallel"]["supply_energy"]["total_joules"])

        with self.assertRaises(ValueError):
            measured_window(first, MeterSample(first.boundary, first.meter_id, 2, 100))
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "meter.local.json"
            path.write_text('{"boundary": "complete rig AC", "meter_id": "m1",'
                            ' "sampled_at_unix_s": 1, "joules_total": 200}', encoding="utf-8")
            meter = SupplyMeter(path, 2)
            with patch("scripts.swarm_panel.time.time", return_value=2):
                self.assertEqual(meter.sample(), first)
            with patch("scripts.swarm_panel.time.time", return_value=4):
                with self.assertRaisesRegex(ValueError, "invalid or stale"):
                    meter.sample()

    def test_energy_window_reports_unknown_worker_completion(self):
        class FakeMeter:
            def sample(self):
                return MeterSample("complete rig AC", "m1", 1, 200)

            def after(self, _completed_at):
                return MeterSample("complete rig AC", "m1", 3, 250)

        row = measure_arm(FakeMeter(), 0, lambda: {
            "success": False, "seconds": 2, "requests": 1,
            "stages": [{"worker_completion_unknown": True}],
        })
        self.assertEqual(row["supply_energy"]["joules"], 50)
        self.assertIn("unknown", row["energy_error"])


if __name__ == "__main__":
    unittest.main()
