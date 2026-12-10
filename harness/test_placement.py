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
        # without a measured speed, the lower draw wins
        quiet = Node("quiet", ram_gb=8, draw_w=5)
        loud = Node("loud", ram_gb=8, draw_w=15)
        self.assertGreater(fit(Function("batch", latency="background"), quiet),
                           fit(Function("batch", latency="background"), loud))


if __name__ == "__main__":
    unittest.main()
