import unittest

from ask import friendly


class FriendlyTest(unittest.TestCase):
    """The refusals a person reads must be one honest sentence each."""

    def test_power_refusal_names_the_sun_and_the_wait(self):
        text = friendly(503, {"error": {"type": "power", "message": "not enough surplus"}},
                        {"Retry-After": "900"})
        self.assertIn("Sonnenstrom", text)
        self.assertIn("15 Minuten", text)

    def test_budget_refusal_is_not_a_sun_refusal(self):
        text = friendly(503, {"error": {"type": "power_budget",
                                        "message": "background energy budget spent for today"}},
                        {"Retry-After": "3600"})
        self.assertIn("Budget", text)
        self.assertNotIn("Sonnenstrom", text)

    def test_answer_is_the_content(self):
        text = friendly(200, {"choices": [{"message": {"content": "Hallo!"}}]}, {})
        self.assertEqual(text, "Hallo!")

    def test_session_and_busy(self):
        self.assertIn("Sprachanfrage", friendly(403, {"error": {"type": "session",
                                                                "message": "no voice channel"}}, {}))
        self.assertIn("schon jemand", friendly(429, {"error": {"type": "session",
                                                              "message": "x"}}, {"Retry-After": "30"}))

    def test_empty_content_says_so(self):
        text = friendly(200, {"choices": [{"message": {"content": ""}}]}, {})
        self.assertIn("leere Antwort", text)


if __name__ == "__main__":
    unittest.main()
