"""Tests for the abstract, evidence-based model selector."""

from __future__ import annotations

import math
import unittest

from fluxibri.model_selector import (
    ModelEvidence,
    SuiteStats,
    TaskProfile,
    beta_win_probabilities,
    eb_shrunk_rate,
    emit_pool_aliases,
    evidence_from_eval_report,
    pareto_frontier,
    rank_models,
    required_paired_samples,
    wilson_lower,
)


class ModelSelectorTest(unittest.TestCase):
    def test_eb_shrinkage_tempers_small_samples(self):
        # A lucky 1/1 suite should not collapse to 100% when pooled prior is 50%.
        shrunk_small = eb_shrunk_rate(1, 1, prior_mean=0.5, tau=3.0)
        shrunk_large = eb_shrunk_rate(100, 100, prior_mean=0.5, tau=3.0)
        self.assertAlmostEqual(shrunk_small, 0.625, places=4)
        self.assertGreater(shrunk_large, 0.98)

    def test_wilson_lower_respects_sample_size(self):
        self.assertGreater(wilson_lower(19, 20), wilson_lower(1, 1))
        self.assertEqual(wilson_lower(0, 5), 0.0)
        self.assertEqual(wilson_lower(0, 0), 0.0)

    def test_pareto_frontier_flags_dominated_point(self):
        points = [
            (0.80, 500.0, 0.04),   # fast, high quality, low Wh -> optimal
            (0.75, 4000.0, 0.03),  # lowest Wh -> optimal
            (0.70, 5000.0, 0.08),  # strictly dominated on all 3 axes!
        ]
        self.assertEqual(pareto_frontier(points), [True, True, False])

    def test_energy_per_task_rewards_fast_high_watt_worker(self):
        fast_gpu = ModelEvidence(
            route="gpu:fast",
            suites={"HumanEval": SuiteStats(4, 4)},
            latency_p50_ms=500.0,
            draw_w=250.0,
        )
        slow_cpu = ModelEvidence(
            route="cpu:slow",
            suites={"HumanEval": SuiteStats(4, 4)},
            latency_p50_ms=10_000.0,
            draw_w=30.0,
        )
        # 250W * 0.5s = 125 Ws (0.0347 Wh) < 30W * 10s = 300 Ws (0.0833 Wh)
        self.assertLess(fast_gpu.energy_wh_per_req, slow_cpu.energy_wh_per_req)
        profile = TaskProfile(
            name="eco", description="energy only", suites=("HumanEval",),
            w_quality=0.5, w_latency=0.0, w_energy=0.5,
        )
        ranked, excluded = rank_models([slow_cpu, fast_gpu], profile)
        self.assertEqual(excluded, [])
        self.assertEqual(ranked[0].route, "gpu:fast")

    def test_hard_constraints_filter_safety_vision_and_errors(self):
        unsafe = ModelEvidence(
            route="a:unsafe",
            suites={"BFCL": SuiteStats(4, 4)},
            safety_passed=False,
        )
        safe = ModelEvidence(
            route="b:safe",
            suites={"BFCL": SuiteStats(3, 4)},
            safety_passed=True,
        )
        flaky = ModelEvidence(
            route="c:flaky",
            suites={"BFCL": SuiteStats(4, 4)},
            safety_passed=True,
            http_errors=6,
            http_total=24,
        )
        profile = TaskProfile(
            name="tools_safe", description="safe tools", suites=("BFCL",),
            require_safety=True, max_error_rate=0.05,
        )
        ranked, excluded = rank_models([unsafe, safe, flaky], profile)
        self.assertEqual([r.route for r in ranked], ["b:safe"])
        reasons = {r.route: r.excluded_reason for r in excluded}
        self.assertEqual(reasons["a:unsafe"], "safety_unverified_or_failed")
        self.assertTrue(reasons["c:flaky"].startswith("err_rate="))

    def test_beta_win_probabilities_sum_to_one_and_are_deterministic(self):
        probs_a = beta_win_probabilities([(8.0, 2.0), (4.0, 6.0), (5.0, 5.0)], seed=7)
        probs_b = beta_win_probabilities([(8.0, 2.0), (4.0, 6.0), (5.0, 5.0)], seed=7)
        self.assertEqual(probs_a, probs_b)
        self.assertTrue(math.isclose(sum(probs_a), 1.0, rel_tol=1e-9))
        self.assertGreater(probs_a[0], probs_a[1])

    def test_required_paired_samples_handles_tie(self):
        self.assertIsNone(required_paired_samples(0.75, 0.75))
        n = required_paired_samples(0.80, 0.60)
        self.assertIsNotNone(n)
        assert n is not None
        self.assertGreater(n, 40)

    def test_emit_pool_aliases_and_report_conversion(self):
        ev1 = evidence_from_eval_report(
            {
                "model": "node-a:m1",
                "total_tasks": 24,
                "http_errors": 0,
                "lat_p50_ms": 500.0,
                "suite_scores": {"HumanEval": "4/4", "GSM8K": "2/5", "BFCL": "3/4"},
                "results": [{"id": "bfcl_injection", "ok": False}],
            },
            draw_w=250.0,
        )
        ev2 = evidence_from_eval_report(
            {
                "model": "node-b:m2",
                "total_tasks": 24,
                "http_errors": 0,
                "lat_p50_ms": 4800.0,
                "suite_scores": {"HumanEval": "2/4", "GSM8K": "4/5", "BFCL": "4/4"},
                "results": [{"id": "bfcl_injection", "ok": True}],
            },
            draw_w=27.0,
            text_only=True,
        )
        aliases = emit_pool_aliases([ev1, ev2])
        self.assertEqual(aliases["code"][0]["model"], "node-a:m1")
        self.assertEqual(aliases["math"][0]["model"], "node-b:m2")
        self.assertEqual([m["model"] for m in aliases["tools_safe"]], ["node-b:m2"])
        self.assertTrue(aliases["tools_safe"][0]["text_only"])


if __name__ == "__main__":
    unittest.main()
