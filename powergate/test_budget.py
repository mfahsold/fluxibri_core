"""Table-driven tests for the power budget. Run: python3 -m unittest discover -s powergate"""

import unittest

from budget import Signals, Policy, decide, surplus_w


class SurplusTest(unittest.TestCase):
    def test_subtracts_house_battery_and_reserve(self):
        s = Signals(pv_w=600, load_w=150, battery_charge_w=50)
        self.assertEqual(surplus_w(s, Policy(reserve_w=100)), 300)


class DecideTest(unittest.TestCase):
    def test_batch_when_far_above_threshold(self):
        d = decide(Signals(pv_w=1400, load_w=150))
        self.assertTrue(d.allowed)
        self.assertEqual(d.max_tokens, Policy().batch_max_tokens)

    def test_large_model_in_the_middle_band(self):
        d = decide(Signals(pv_w=700, load_w=120))
        self.assertEqual((d.allowed, d.model), (True, "bonsai-27b"))

    def test_small_model_on_thin_surplus(self):
        d = decide(Signals(pv_w=350, load_w=120))
        self.assertEqual((d.allowed, d.model), (True, "bonsai-9b"))

    def test_denies_when_dark_and_battery_low(self):
        d = decide(Signals(pv_w=0, battery_soc=10))
        self.assertFalse(d.allowed)
        self.assertGreaterEqual(d.retry_after_s, 60)

    def test_battery_buffer_allows_small_at_night(self):
        d = decide(Signals(pv_w=0, battery_soc=85))
        self.assertTrue(d.allowed)
        self.assertEqual(d.model, "bonsai-9b")

    def test_cheap_grid_is_opt_in(self):
        s = Signals(pv_w=0, battery_soc=10, price_eur_kwh=0.10)
        self.assertFalse(decide(s).allowed)
        self.assertTrue(decide(s, Policy(allow_cheap_grid=True)).allowed)

    def test_battery_charging_is_not_available_surplus(self):
        d = decide(Signals(pv_w=500, load_w=120, battery_charge_w=300))
        self.assertFalse(d.allowed)


if __name__ == "__main__":
    unittest.main()
