#!/usr/bin/env python3
"""Depth is a shape, not a second policy: the gate grants tokens, this maps
them to how much memory one turn may inject."""

import unittest

from memory_depth import DEEP, DEFAULT, LEAN, NORMAL, depth_for_grant


class DepthForGrantTest(unittest.TestCase):

    def test_each_reference_grant_has_a_shape(self):
        self.assertEqual(depth_for_grant(256), LEAN)
        self.assertEqual(depth_for_grant(512), NORMAL)
        self.assertEqual(depth_for_grant(1024), DEEP)

    def test_deeper_grants_are_larger_and_still_leave_room_for_the_task(self):
        self.assertLess(LEAN.budget_tokens, NORMAL.budget_tokens)
        self.assertLess(NORMAL.budget_tokens, DEEP.budget_tokens)
        self.assertLess(DEEP.budget_tokens, LEAN.budget_tokens * 4)
        self.assertLess(DEEP.fact_share, LEAN.fact_share)
        self.assertLess(LEAN.recall_k, DEEP.recall_k)

    def test_an_unknown_or_refused_grant_gets_the_default_and_never_crashes(self):
        for grant in (None, "", "many", 0, -5, {}, []):
            self.assertEqual(depth_for_grant(grant), DEFAULT)

    def test_a_raised_token_policy_moves_the_depths_with_it(self):
        self.assertEqual(depth_for_grant(2048), DEEP)
        self.assertEqual(depth_for_grant(600), NORMAL)
        self.assertEqual(depth_for_grant(100), LEAN)


if __name__ == "__main__":
    unittest.main()
