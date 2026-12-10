"""Properties of the pure retrieval core: total, deterministic, bounded."""

import math
from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri import search_core as core  # noqa: E402


class NormalizationTest(unittest.TestCase):
    def test_normalize_is_nfc_and_idempotent(self):
        raw = "  Cafe\u0301   mit   Milch\n"
        once = core.normalize_query(raw)
        self.assertEqual(once, "Café mit Milch")
        self.assertEqual(once, core.normalize_query(once))

    def test_fold_is_idempotent_and_folds_german(self):
        self.assertEqual(core.fold_text("ÄÖÜß"), "aeoeuess")
        for text in ("", "Fusionskraftwerk", "Übermorgen", "Straße"):
            folded = core.fold_text(text)
            self.assertEqual(folded, core.fold_text(folded), text)


class HitIdentityTest(unittest.TestCase):
    def test_canonical_url_ignores_case_port_fragment_and_trailing_slash(self):
        self.assertEqual(
            core.canonical_url("HTTPS://Example.COM:443/a/?b=1#x"),
            "https://example.com/a?b=1")
        self.assertEqual(
            core.canonical_url("http://example.com:80/a/"),
            "http://example.com/a")
        self.assertEqual(
            core.canonical_url("http://example.com:8092/x/"),
            "http://example.com:8092/x")
        # The default port depends on the scheme: :80 is not default for https.
        self.assertEqual(
            core.canonical_url("https://example.com:80/x"),
            "https://example.com:80/x")

    def test_dedupe_keeps_the_first_hit_and_is_stable(self):
        hits = [core.SearchHit("https://a/"), core.SearchHit("https://a"),
                core.SearchHit("https://b/")]
        first = tuple(hit.url for hit in core.dedupe_hits(hits))
        self.assertEqual(first, ("https://a/", "https://b/"))
        self.assertEqual(first, tuple(hit.url for hit in core.dedupe_hits(hits)))

    def test_malformed_urls_are_total(self):
        for url in ("", "not a url", "http://[::1", "http://x:bad/"):
            with self.subTest(url=url):
                self.assertIsInstance(core.canonical_url(url), str)


class Bm25Test(unittest.TestCase):
    def test_scores_are_permutation_equivariant(self):
        documents = ["alpha beta", "gamma delta", "beta gamma"]
        scores = core.bm25_scores("beta gamma", documents)
        order = (2, 0, 1)
        permuted = [documents[index] for index in order]
        permuted_scores = core.bm25_scores("beta gamma", permuted)
        for new, old in enumerate(order):
            self.assertAlmostEqual(scores[old], permuted_scores[new])

    def test_scores_are_finite_and_non_negative(self):
        documents = ["", "abc", "übergröße", "🎉 abc"]
        for query in ("", "a", "übergrößé", "x" * 10000, "🎉"):
            with self.subTest(query=query[:20]):
                scores = core.bm25_scores(query, documents)
                self.assertEqual(len(scores), len(documents))
                for score in scores:
                    self.assertTrue(math.isfinite(score))
                    self.assertGreaterEqual(score, 0.0)


class SelectionTest(unittest.TestCase):
    TEXT = ("\n\n".join(
        "Absatz %d über ein anderes Thema und noch etwas Text." % index
        for index in range(30))
        + "\n\nITER ist das modernste Fusionskraftwerk in Europa "
          "und steht in Cadarache.")

    def test_budget_is_never_exceeded(self):
        for budget in (0, 1, 10, 100, 1000, 3500):
            with self.subTest(budget=budget):
                out = core.select_passages(
                    self.TEXT, "modernstes Fusionskraftwerk Europa", budget)
                self.assertLessEqual(len(out), budget)

    def test_invalid_budgets_are_clamped_not_sliced_from_the_end(self):
        query = "modernstes Fusionskraftwerk Europa"
        self.assertEqual(core.select_passages(self.TEXT, query, -5), "")
        self.assertLessEqual(len(core.select_passages(self.TEXT, query, None)), 0)
        self.assertLessEqual(len(core.select_passages(self.TEXT, query, "10")), 10)

    def test_output_pieces_are_substrings_of_the_input(self):
        out = core.select_passages(self.TEXT, "Fusionskraftwerk Europa", 500)
        for piece in out.split("\n\n"):
            self.assertIn(piece, self.TEXT)

    def test_is_deterministic(self):
        first = core.select_passages(self.TEXT, "Fusionskraftwerk Europa", 500)
        for _ in range(5):
            self.assertEqual(
                first, core.select_passages(
                    self.TEXT, "Fusionskraftwerk Europa", 500))

    def test_total_on_odd_inputs(self):
        for text in ("", " ", "\x00", "🎉" * 100, "a\nb\nc", "ü" * 10000):
            for query in ("", "ü", "🎉", "a b", "Fusionskraftwerk"):
                with self.subTest(text=text[:10], query=query):
                    out = core.select_passages(text, query, 50)
                    self.assertIsInstance(out, str)
                    self.assertLessEqual(len(out), 50)


if __name__ == "__main__":
    unittest.main()
