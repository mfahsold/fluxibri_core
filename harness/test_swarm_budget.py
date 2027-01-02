"""Unit tests for the Lean-checked fork-and-join swarm budget accounting."""

import unittest

from harness.swarm_budget import Limits, Reservation, State, finish, try_start, validate_fork_join


class SwarmBudgetTest(unittest.TestCase):
    def test_try_start_and_finish_enforce_slot_and_budget_bounds(self):
        limits = Limits(shards=2, slots=1, budget=5)
        state = State()

        # Reserve shard 0 (cost 2).
        s1 = try_start(limits, state, stage=0, cost=2)
        self.assertIsNotNone(s1)
        self.assertEqual(s1.reserved, 2)
        self.assertEqual(s1.spent, 0)

        # Second concurrent shard is blocked by slots=1.
        self.assertIsNone(try_start(limits, s1, stage=1, cost=2))

        # Finishing shard 0 transfers reserved -> spent and frees the slot.
        s2 = finish(s1, stage=0, success=True)
        self.assertIsNotNone(s2)
        self.assertEqual(s2.spent, 2)
        self.assertEqual(s2.reserved, 0)
        self.assertEqual(s2.succeeded, (0,))

        # Overspending budget (2 + 4 > 5) is refused fail-closed.
        self.assertIsNone(try_start(limits, s2, stage=1, cost=4))

        # Shard 1 within budget succeeds and unlocks join stage 2.
        s3 = try_start(limits, s2, stage=1, cost=2)
        s4 = finish(s3, stage=1, success=True)
        s5 = try_start(limits, s4, stage=2, cost=1)
        self.assertIsNotNone(s5)
        s6 = finish(s5, stage=2, success=True)
        self.assertEqual(s6.spent, 5)
        self.assertEqual(set(s6.succeeded), {0, 1, 2})
        self.assertEqual(s6.failed, ())

    def test_stale_signal_fails_closed(self):
        limits = Limits(shards=2, slots=2, budget=10)
        self.assertIsNone(try_start(limits, State(), stage=0, cost=1, fresh_signal=False))

    def test_join_requires_every_shard_to_succeed(self):
        limits = Limits(shards=2, slots=2, budget=10)
        s0 = State()
        # Cannot join before shards succeed.
        self.assertIsNone(try_start(limits, s0, stage=2, cost=1))

        # If shard 0 succeeds and shard 1 fails, join stays refused.
        s1 = finish(try_start(limits, s0, stage=0, cost=1), stage=0, success=True)
        s2 = finish(try_start(limits, s1, stage=1, cost=1), stage=1, success=False)
        self.assertEqual(s2.spent, 2)
        self.assertEqual(s2.succeeded, (0,))
        self.assertEqual(s2.failed, (1,))
        self.assertIsNone(try_start(limits, s2, stage=2, cost=1))

    def test_terminal_and_active_stages_cannot_restart_and_finish_is_idempotent(self):
        limits = Limits(shards=1, slots=2, budget=10)
        s1 = try_start(limits, State(), stage=0, cost=2)
        self.assertEqual(s1.active, (Reservation(0, 2),))
        # Already active stage cannot start twice.
        self.assertIsNone(try_start(limits, s1, stage=0, cost=2))
        s2 = finish(s1, stage=0, success=True)
        # Double finish returns None.
        self.assertIsNone(finish(s2, stage=0, success=True))
        # Completed stage cannot restart.
        self.assertIsNone(try_start(limits, s2, stage=0, cost=2))

    def test_validate_fork_join_checks_complete_admissibility(self):
        limits = Limits(shards=2, slots=1, budget=5)
        settled = validate_fork_join(limits, shard_costs=(2, 2), join_cost=1)
        self.assertIsNotNone(settled)
        self.assertEqual(settled.spent, 5)
        self.assertEqual(set(settled.succeeded), {0, 1, 2})

        # Fails closed on budget overrun, stale signal, zero shards, or mismatched shard_costs.
        self.assertIsNone(validate_fork_join(limits, shard_costs=(2, 2), join_cost=2))
        self.assertIsNone(validate_fork_join(limits, shard_costs=(2, 2), join_cost=1, fresh_signal=False))
        self.assertIsNone(validate_fork_join(Limits(shards=0, slots=1, budget=5), shard_costs=(), join_cost=1))
        self.assertIsNone(validate_fork_join(limits, shard_costs=(2,), join_cost=1))


if __name__ == "__main__":
    unittest.main()
