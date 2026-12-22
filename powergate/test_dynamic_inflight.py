"""Tests for dynamic max_inflight (parity with rust-gate/src/dynamic_inflight.rs)."""

import unittest
import sys, os
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from dynamic_inflight import dynamic_max_inflight, latency_bucket


class TestDynamicMaxInflight(unittest.TestCase):
    def test_no_data_keeps_base(self):
        self.assertEqual(dynamic_max_inflight(None, 2), 2)

    def test_base_zero_unbounded(self):
        self.assertEqual(dynamic_max_inflight(None, 0), 0)
        self.assertEqual(dynamic_max_inflight(100.0, 0), 0)
        self.assertEqual(dynamic_max_inflight(10000.0, 0), 0)

    def test_fast_increases(self):
        self.assertEqual(dynamic_max_inflight(100.0, 1), 2)
        self.assertEqual(dynamic_max_inflight(400.0, 2), 3)

    def test_fast_capped_at_4(self):
        self.assertEqual(dynamic_max_inflight(100.0, 4), 4)

    def test_medium_unchanged(self):
        self.assertEqual(dynamic_max_inflight(1000.0, 2), 2)

    def test_slow_decreases(self):
        self.assertEqual(dynamic_max_inflight(3000.0, 2), 1)

    def test_very_slow_minimum_one(self):
        self.assertEqual(dynamic_max_inflight(10000.0, 3), 1)

    def test_latency_bucket(self):
        self.assertEqual(latency_bucket(None), 1)
        self.assertEqual(latency_bucket(100.0), 0)
        self.assertEqual(latency_bucket(1000.0), 1)
        self.assertEqual(latency_bucket(3000.0), 2)
        self.assertEqual(latency_bucket(10000.0), 3)


if __name__ == "__main__":
    unittest.main()
