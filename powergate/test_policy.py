"""Table-driven tests for the power budget. Run: python3 -m unittest discover -s powergate"""

import unittest

from policy import (
    Policy,
    Signals,
    decide,
    decide_vision,
    decide_voice,
    policy_from_json,
    refusal_code,
    surplus_w,
)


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
        self.assertEqual((d.allowed, d.model), (True, "mlx-community/gemma-4-12B-it-4bit"))

    def test_small_model_on_thin_surplus(self):
        d = decide(Signals(pv_w=350, load_w=120))
        self.assertEqual((d.allowed, d.model), (True, "qwen3.5-4b"))

    def test_denies_when_dark_and_battery_low(self):
        d = decide(Signals(pv_w=0, battery_soc=10))
        self.assertFalse(d.allowed)
        self.assertGreaterEqual(d.retry_after_s, 60)

    def test_operator_retry_policy_applies_at_the_low_production_boundary(self):
        policy = Policy(low_production_w=20, interactive_retry_after_s=75,
                        scarcity_retry_after_s=275)
        for pv, wait in ((19, 275), (20, 75)):
            self.assertEqual(decide(Signals(pv_w=pv), policy).retry_after_s, wait)
        self.assertEqual(decide_vision(Signals(), policy).retry_after_s, 75)
        self.assertEqual(decide_voice(Signals(), policy).retry_after_s, 275)
        self.assertEqual(decide_voice(Signals(pv_w=250), policy).retry_after_s, 75)
        for invalid in (Policy(low_production_w=-1), Policy(interactive_retry_after_s=0),
                        Policy(scarcity_retry_after_s=False)):
            self.assertTrue(invalid.validate())

    def test_battery_buffer_allows_small_at_night(self):
        d = decide(Signals(pv_w=0, battery_soc=85))
        self.assertTrue(d.allowed)
        self.assertEqual(d.model, "qwen3.5-4b")

    def test_cheap_grid_is_opt_in(self):
        s = Signals(pv_w=0, battery_soc=10, price_eur_kwh=0.10)
        self.assertFalse(decide(s).allowed)
        self.assertTrue(decide(s, Policy(allow_cheap_grid=True)).allowed)

    def test_battery_charging_is_not_available_surplus(self):
        d = decide(Signals(pv_w=500, load_w=120, battery_charge_w=300))
        self.assertFalse(d.allowed)


class RefusalCodeTest(unittest.TestCase):
    def test_documented_refusal_classes_have_stable_codes(self):
        cases = (
            ("not enough surplus", "insufficient_surplus"),
            ("not enough surplus for vision", "insufficient_surplus"),
            ("no production, battery below floor", "insufficient_surplus"),
            ("background job waits for batch surplus", "background_wait"),
            ("stale power signal", "stale_signal"),
            ("surplus 0 W does not cover a 300 W voice session", "insufficient_surplus"),
            ("some future policy wording", "power_deferred"),
        )
        for reason, expected in cases:
            with self.subTest(reason=reason):
                self.assertEqual(refusal_code(reason), expected)


if __name__ == "__main__":
    unittest.main()


class VisionTest(unittest.TestCase):
    def test_a_forward_pass_needs_only_the_vision_threshold(self):
        s = Signals(pv_w=400, load_w=100)  # surplus 300 with reserve 100 default
        d = decide_vision(s, Policy(reserve_w=100, vision_min_surplus_w=150), "qwen-vl")
        self.assertTrue(d.allowed)
        self.assertEqual(d.tier, "vision")
        self.assertEqual(d.model, "qwen-vl")

    def test_thin_surplus_refuses_vision_but_not_text(self):
        s = Signals(pv_w=360, load_w=100)  # surplus 160
        policy = Policy(reserve_w=100, small_threshold_w=200, vision_min_surplus_w=150)
        v = decide_vision(s, policy, "qwen-vl")
        t = decide(s, policy, {"small": "a", "large": "b"})
        self.assertTrue(v.allowed)   # 160 W covers one forward pass
        self.assertFalse(t.allowed)   # but not a decode burst at this floor


class VoiceSessionTest(unittest.TestCase):
    def test_quality_voice_requires_headroom_and_opt_in(self):
        policy = Policy(voice_draw_w=20, voice_quality_draw_w=80,
                        voice_quality_min_surplus_w=120)
        self.assertEqual(policy.voice_allocation(120, True), ("quality", 80))
        self.assertEqual(policy.voice_allocation(119.99, True), ("economy", 20))
        self.assertEqual(policy.voice_allocation(120, False), ("standard", 20))
        self.assertIsNone(policy.voice_allocation(19.99, True))
        self.assertEqual(Policy().voice_allocation(900, True), ("economy", 20))

    def test_invalid_quality_voice_policy_cannot_be_enabled(self):
        for policy in (Policy(voice_quality_draw_w=20),
                       Policy(voice_quality_draw_w=-1),
                       Policy(voice_quality_min_surplus_w=300),
                       Policy(voice_quality_draw_w=float("inf"))):
            with self.subTest(policy=policy):
                self.assertTrue(policy.validate())

    def test_grant_is_sized_to_the_policy_minutes(self):
        s = Signals(pv_w=600, load_w=100)
        d = decide_voice(s, Policy(reserve_w=100, voice_min_surplus_w=300,
                                   voice_draw_w=20, voice_max_minutes=5))
        self.assertTrue(d.allowed)
        self.assertEqual(d.seconds, 300)
        self.assertEqual(d.tier, "voice")

    def test_surplus_must_cover_the_sessions_own_draw(self):
        s = Signals(pv_w=350, load_w=100)  # surplus 250 > 20 W draw floor
        d = decide_voice(s, Policy(reserve_w=0, voice_min_surplus_w=300, voice_draw_w=400))
        self.assertFalse(d.allowed)
        self.assertIn("voice", d.reason)

    def test_battery_and_cheap_grid_never_fund_minutes_of_voice(self):
        dark = Signals(pv_w=0, load_w=100, battery_soc=95, price_eur_kwh=0.01)
        policy = Policy(reserve_w=0, battery_buffer=70, allow_cheap_grid=True)
        t = decide(dark, policy, {"small": "a", "large": "b"})
        v = decide_voice(dark, policy, "haru")
        self.assertTrue(t.allowed)   # text may ride the battery buffer
        self.assertFalse(v.allowed)  # a session may not


class BurstPolicyTest(unittest.TestCase):
    def test_burst_min_surplus_defaults_to_500_and_parses_from_json(self):
        self.assertEqual(Policy().burst_min_surplus_w, 500.0)
        for raw, expected in (
            ("{}", 500.0),
            ('{"burst_min_surplus_w": 0}', 0),
            ('{"burst_min_surplus_w": 0.0}', 0.0),
            ('{"burst_min_surplus_w": 725.5}', 725.5),
        ):
            with self.subTest(raw=raw):
                policy = policy_from_json(raw)
                self.assertEqual(policy.validate(), [])
                self.assertEqual(policy.burst_min_surplus_w, expected)

    def test_burst_min_surplus_rejects_negative_nonfinite_and_wrong_types(self):
        for bad in (
            Policy(burst_min_surplus_w=-0.1),
            Policy(burst_min_surplus_w=-500),
            Policy(burst_min_surplus_w=float("nan")),
            Policy(burst_min_surplus_w=float("inf")),
            Policy(burst_min_surplus_w=float("-inf")),
            Policy(burst_min_surplus_w=None),
            Policy(burst_min_surplus_w="500"),
            Policy(burst_min_surplus_w=True),
            Policy(burst_min_surplus_w=False),
        ):
            with self.subTest(policy=bad):
                problems = bad.validate()
                self.assertTrue(any("burst_min_surplus_w" in p for p in problems), problems)
