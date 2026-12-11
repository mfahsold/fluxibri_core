"""Placement: the constraints are hard, the optimum is exact, the plan stable."""

from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri.placement import Function, Node, fit, solve  # noqa: E402


class PlacementTest(unittest.TestCase):
    def test_ram_is_a_hard_constraint(self):
        # usable = 8 * 0.85 - 1 = 5.8 GB, so only one 4 GB function fits.
        plan = solve([Node("only", ram_gb=8.0)],
                     [Function("a", ram_gb=4.0), Function("b", ram_gb=4.0)])
        self.assertEqual(len(plan.assignment), 1)
        self.assertEqual(len(plan.unplaced), 1)

    def test_worker_budget_is_shared_by_the_functions_on_each_node(self):
        plan = solve([Node("a", ram_gb=8, worker_ram_gb=7), Node("b", ram_gb=8, worker_ram_gb=0)],
                     [Function("model", ram_gb=6, weight=2),
                      Function("helper", ram_gb=1), Function("extra", ram_gb=2)])
        self.assertEqual(dict(plan.assignment), {"model": "a", "helper": "a"})
        extra = next(v for v in plan.verdicts if v.function == "extra")
        self.assertTrue(all(c.blocker == "needs 2 GB RAM, 0 GB available" for c in extra.candidates))

    def test_worker_budget_must_fit_the_host(self):
        for budget in (-1, 9, float("nan"), float("inf"), True, "six"):
            with self.subTest(budget=budget), self.assertRaisesRegex(ValueError, "worker_ram_gb"):
                Node("a", ram_gb=8, worker_ram_gb=budget)

    def test_accelerator_need_chooses_the_matching_node(self):
        cpu = Node("cpu", ram_gb=16)
        cuda = Node("cuda", ram_gb=8, accelerators=frozenset({"cpu", "cuda"}))
        plan = solve([cpu, cuda], [Function("brain", needs=frozenset({"cuda"}))])
        self.assertEqual(plan.node_of("brain"), "cuda")

    def test_storage_class_is_respected(self):
        sd = Node("sd", ram_gb=16, storage="sd")
        nvme = Node("nvme", ram_gb=16, storage="nvme")
        plan = solve([sd, nvme], [Function("model", storage="nvme")])
        self.assertEqual(plan.node_of("model"), "nvme")

    def test_one_exclusive_worker_per_node(self):
        plan = solve([Node("one", ram_gb=32)],
                     [Function("a", exclusive=True), Function("b", exclusive=True)])
        self.assertEqual(len(plan.assignment), 1)

    def test_offline_nodes_are_not_used(self):
        plan = solve([Node("off", ram_gb=64, online=False)], [Function("x")])
        self.assertEqual(plan.assignment, ())
        self.assertEqual(plan.unplaced, ("x",))

    def test_qualified_latency_travels_with_the_workload(self):
        nodes = [Node("fast", 8, speed=40), Node("slow", 8, speed=10), Node("new", 8, speed=80)]
        functions = [Function("call", metric="task_latency", latency_s=(("slow", 0.3), ("fast", 1.2))),
                     Function("other", metric="task_latency", latency_s=(("fast", 0.5),))]
        plan = solve(nodes, functions)
        self.assertEqual(dict(plan.assignment), {"call": "slow", "other": "fast"})
        self.assertEqual(plan.verdicts[0].candidates[1].blocker, "no qualified latency for this task")
        self.assertAlmostEqual(plan.score, 1 / 0.3 + 2.0)

    def test_only_positive_finite_task_latency_is_admissible(self):
        for seconds in (0, -1, float("nan"), float("inf")):
            with self.assertRaises(ValueError):
                Function("test", metric="task_latency", latency_s=(("n", seconds),))

    def test_exact_beats_greedy(self):
        # Greedy by weight takes the 2.0 heavyweight first and can place only
        # one of the two 1.9 pair; the exact plan places all three.
        nodes = [Node("a", ram_gb=5.0), Node("b", ram_gb=5.0)]
        functions = [Function("heavy", ram_gb=3.0, weight=2.0),
                     Function("pair-1", ram_gb=1.5, weight=1.9),
                     Function("pair-2", ram_gb=1.5, weight=1.9)]
        plan = solve(nodes, functions)
        self.assertEqual(plan.unplaced, ())
        self.assertAlmostEqual(sum(f.weight for f in functions
                                   if f.name in dict(plan.assignment)), 5.8)

    def test_the_plan_is_deterministic_under_input_order(self):
        nodes = [Node("b", ram_gb=8, speed=10), Node("a", ram_gb=16)]
        functions = [Function("x"), Function("y", ram_gb=6)]
        self.assertEqual(solve(nodes, functions),
                         solve(list(reversed(nodes)), list(reversed(functions))))

    def test_fit_prefers_speed_for_talk_and_efficiency_for_batch(self):
        fast = Node("fast", ram_gb=8, speed=40, draw_w=15)
        slow = Node("slow", ram_gb=8, speed=5, draw_w=5)
        self.assertGreater(fit(Function("chat", latency="interactive"), fast),
                           fit(Function("chat", latency="interactive"), slow))
        # tokens per watt, not least draw: 2.67 vs 1.0
        self.assertGreater(fit(Function("batch", latency="background"), fast),
                           fit(Function("batch", latency="background"), slow))
        # Missing draw cannot beat even a modest known efficiency.
        measured = Node("measured", 8, speed=10.7, draw_w=35)
        unknown = Node("unknown", 8, speed=100)
        self.assertEqual(solve([unknown, measured], [Function("batch")]).node_of("batch"),
                         "measured")
        # without a measured speed, the lower draw wins
        quiet = Node("quiet", ram_gb=8, draw_w=5)
        loud = Node("loud", ram_gb=8, draw_w=15)
        self.assertGreater(fit(Function("batch", latency="background"), quiet),
                           fit(Function("batch", latency="background"), loud))

    def test_every_plan_explains_itself(self):
        plan = solve([Node("pi5", ram_gb=4, speed=12, draw_w=6)],
                     [Function("fits", ram_gb=1, latency="interactive"),
                      Function("big", ram_gb=7),
                      Function("cuda", needs=frozenset({"cuda"}))])
        verdicts = {verdict.function: verdict for verdict in plan.verdicts}
        self.assertEqual(verdicts["fits"].node, "pi5")
        # Interactive work values measured speed, so the number is the node's.
        self.assertEqual(verdicts["fits"].candidates[0].fit, 12.0)
        self.assertIn("manifest speed", verdicts["fits"].reason())
        self.assertIn("needs 7 GB RAM", verdicts["big"].reason())
        self.assertIn("needs cuda", verdicts["cuda"].reason())

    def test_competing_and_incompatible_nodes_are_both_explained(self):
        plan = solve([Node("one", ram_gb=32), Node("off", ram_gb=32, online=False)],
                     [Function("a", exclusive=True), Function("b", exclusive=True)])
        left, = [v for v in plan.verdicts if v.node is None]
        self.assertEqual({c.node: c.blocker for c in left.candidates},
                         {"one": "exclusive worker taken", "off": "offline"})

    def test_empty_inventory_and_zero_weight_have_distinct_reasons(self):
        self.assertIn("empty node inventory", solve([], [Function("a")]).reasons[-1])
        plan = solve([Node("one", ram_gb=8)], [Function("a", weight=0)])
        self.assertIn("plan objective", plan.reasons[-1])
        self.assertIsNone(plan.verdicts[0].candidates[0].blocker)

    def test_alternatives_release_the_functions_own_resources(self):
        plan = solve([Node("a", 8), Node("b", 8)],
                     [Function("anchor", needs=frozenset({"cpu"})),
                      Function("model", ram_gb=4, exclusive=True)])
        verdict = next(v for v in plan.verdicts if v.function == "model")
        selected, alternative = sorted(verdict.candidates, key=lambda c: c.node != verdict.node)
        self.assertEqual(selected.fit, alternative.fit)
        self.assertEqual((selected.used_nodes, alternative.used_nodes), (1, 2))
        self.assertIn("draw unknown", selected.basis)
        self.assertIn("fewer active nodes", verdict.reason())

    def test_equal_utility_and_equal_node_count_reveal_the_tie_break(self):
        plan = solve([Node("b", 8), Node("a", 8)], [Function("model")])
        verdict, = plan.verdicts
        self.assertEqual(verdict.node, "a")
        self.assertIn("deterministic tie-break", verdict.reason())
        self.assertTrue(all(c.utility == plan.score for c in verdict.candidates))


if __name__ == "__main__":
    unittest.main()
