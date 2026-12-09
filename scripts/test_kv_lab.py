"""Property tests for the tiny KV lab; they pin mathematics, not model quality."""

import unittest

import kv_lab


class QuantizeTests(unittest.TestCase):
    def test_roundtrip_error_is_at_most_half_a_step(self):
        values = [0.3, -1.2, 0.05, 2.0]
        codes, scale = kv_lab.quantize(values, 8)
        restored = kv_lab.dequantize(codes, scale)
        for original, back in zip(values, restored):
            self.assertLessEqual(abs(original - back), scale / 2 + 1e-12)

    def test_zero_vector_keeps_a_usable_scale(self):
        codes, scale = kv_lab.quantize([0.0, 0.0], 8)
        self.assertEqual(codes, [0, 0])
        self.assertEqual(scale, 1.0)


class DistributionTests(unittest.TestCase):
    def test_softmax_is_a_distribution(self):
        p = kv_lab.softmax([0.1, 0.2, -0.4])
        self.assertAlmostEqual(sum(p), 1.0)
        self.assertTrue(all(value > 0 for value in p))

    def test_kl_is_non_negative_and_zero_only_for_equal(self):
        p = kv_lab.softmax([0.1, 0.2, -0.4])
        q = kv_lab.softmax([0.4, -0.1, 0.3])
        self.assertAlmostEqual(kv_lab.kl(p, p), 0.0)
        self.assertGreater(kv_lab.kl(p, q), 0.0)


class LabTests(unittest.TestCase):
    def test_the_lab_is_deterministic(self):
        self.assertEqual(kv_lab.evaluate(tokens=32, bits=4, seed=3),
                         kv_lab.evaluate(tokens=32, bits=4, seed=3))

    def test_more_bits_add_less_noise_in_this_pinned_case(self):
        # KL is not monotone in bits in general; this pins one seed only.
        coarse = kv_lab.evaluate(tokens=64, bits=4, seed=1)["mean_kl"]
        fine = kv_lab.evaluate(tokens=64, bits=8, seed=1)["mean_kl"]
        self.assertGreater(coarse, fine)

    def test_every_step_is_a_valid_kl(self):
        report = kv_lab.evaluate(tokens=64, bits=4, seed=1)
        self.assertGreaterEqual(report["mean_kl"], 0.0)
        self.assertGreaterEqual(report["max_kl"], report["mean_kl"])


if __name__ == "__main__":
    unittest.main()
