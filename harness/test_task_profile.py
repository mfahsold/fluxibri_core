"""The task prior: deterministic, explainable, conservative."""

from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri.task_profile import Requirement, exceeds, required_tier  # noqa: E402


class TaskProfileTest(unittest.TestCase):
    def test_short_conversation_stays_small(self):
        for text in ("Hallo Günther", "Wie viel Uhr ist es?",
                     "Schreib Milch in die Einkaufsnotiz",
                     "Wie viel Überschuss haben wir?"):
            with self.subTest(text=text):
                self.assertEqual(required_tier(text).tier, "small", text)

    def test_a_dossier_needs_the_large_model(self):
        result = required_tier(
            "Ich muss ein Dossier schreiben über Fusionskraftwerke in Europa. "
            "Was sind denn die wichtigsten und die neuesten Entwicklungen dabei?")
        self.assertEqual(result.tier, "large")
        self.assertIn("analysis", result.features)

    def test_long_multi_question_and_code_prompts_need_large(self):
        cases = {
            "lang": "x " * 300,
            "mehrere": "Wer ist das? Und warum?",
            "code": "Hier ist ein Traceback, bitte debugge das.",
            "mehrschritt": "Suche die Quelle und danach schreibe die Notiz.",
        }
        for name, text in cases.items():
            with self.subTest(name=name):
                self.assertEqual(required_tier(text).tier, "large", name)

    def test_a_long_output_wish_needs_large(self):
        self.assertEqual(required_tier("Fasse das zusammen", max_tokens=1024).tier,
                         "large")
        self.assertEqual(required_tier("Fasse das zusammen", max_tokens=256).tier,
                         "small")

    def test_explicit_wins_and_unknown_is_an_error(self):
        self.assertEqual(required_tier("Dossier über Fusion", explicit="small"),
                         Requirement("small", "explicit", ("explicit",)))
        self.assertEqual(required_tier("Hallo", explicit="large").tier, "large")
        with self.assertRaises(ValueError):
            required_tier("Hallo", explicit="irgendwas")

    def test_exceeds_orders_the_tiers_and_treats_idle_as_nothing(self):
        self.assertTrue(exceeds("large", "small"))
        self.assertTrue(exceeds("large", "idle"))
        self.assertFalse(exceeds("small", "large"))
        self.assertFalse(exceeds("small", "small"))
        with self.assertRaises(ValueError):
            exceeds("riesig", "large")

    def test_log_fields_name_every_feature(self):
        fields = required_tier("Dossier über Fusion").log_fields()
        self.assertEqual(fields["required_tier"], "large")
        self.assertEqual(fields["features"], "analysis")
        self.assertIsNone(required_tier("Hallo").log_fields()["features"])


if __name__ == "__main__":
    unittest.main()
