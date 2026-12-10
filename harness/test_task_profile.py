"""The task prior: deterministic, explainable, conservative."""

from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri.task_profile import Requirement, exceeds, plan_turn, required_tier  # noqa: E402
from fluxibri.tool_intent import ToolIntent  # noqa: E402


class TaskProfileTest(unittest.TestCase):
    def test_explicit_dossier_has_ordered_search_and_write(self):
        plan = plan_turn("Dossier zum aktuellen Stand der Kernfusion",
                         required_tool="note_write", tools=("web_search", "note_write"))
        self.assertEqual(plan.pi_options(), {
            "required_tier": "large", "required_tool": "web_search",
            "prepare_tool": "web_search", "followup_tool": "note_write", "tool_budget": 2,
        })
        self.assertEqual(plan.work_steps, ("web_search", "note_write"))

    def test_explicit_named_artifact_is_resumable_with_or_without_research(self):
        for request, steps in (
            ("Kannst du mir ein Dossier über Kernfusion erstellen?", ("note_write",)),
            ("Erstelle einen Bericht über Akku-Technik", ("note_write",)),
            ("Schreibe einen Leitfaden für die Einarbeitung.", ("note_write",)),
            ("Verfasse einen Vergleich zur aktuellen Wärmepumpenauswahl.", ("web_search", "note_write")),
            ("Verfasse einen Bericht über die neuesten Wärmepumpen.", ("web_search", "note_write")),
            ("Erstelle einen Bericht zum Stand heute beim ITER.", ("web_search", "note_write")),
            ("Schreib einen Bericht zum aktuellen Stand, ohne Websuche.", ("note_write",)),
        ):
            with self.subTest(request=request):
                plan = plan_turn(request, tools=("web_search", "note_write"),
                                 required_tool=ToolIntent()._tool_for_turn(request.lower()))
                self.assertEqual(plan.tools, steps)
                self.assertEqual(plan.work_steps, steps)
                self.assertEqual(plan.floor, "large")

    def test_artifact_rules_preserve_ordinary_questions_and_other_notes(self):
        for request in (
            "Was ist ein Bericht über aktuelle Entwicklungen?",
            "Kannst du erklären, was ein Bericht über neue Geräte ist?",
            "Recherchiere einen aktuellen Bericht zum ITER.",
            "Ich brauche ein Dossier über Fusion.",
            "Schreibe den Bericht über das aktuelle Wetter um.",
            "Notiere Milch.",
        ):
            with self.subTest(request=request):
                self.assertFalse(plan_turn(request, tools=("web_search", "note_write")).work_steps)
        self.assertFalse(plan_turn("Erstelle ein Dossier über Strom",
                                   tools=("note_write",), infer_work=False).work_steps)

    def test_explicit_exclusion_does_not_authorize_an_artifact_write(self):
        tools = ("web_search", "note_write")
        for request in ("Schreib mir keinen aktuellen Bericht zum ITER.",
                        "Schreibe einen Leitfaden für die Gäste und speichere ihn nicht."):
            with self.subTest(request=request):
                required = ToolIntent()._tool_for_turn(request.lower())
                plan = plan_turn(request, tools=tools, required_tool=required)
                self.assertEqual(plan.tools, ())
                self.assertTrue(plan.tools_disabled)

    def test_resume_uses_persisted_remaining_steps_and_required_floor(self):
        args = dict(tools=("web_search", "note_write"), required_tool="web_search")
        plan = plan_turn("Dossier zum aktuellen Stand des ITER", **args,
                         work_steps=["note_write"], explicit_tier="small")
        self.assertEqual(plan.tools, ("note_write",))
        self.assertEqual(plan.floor, "large")
        self.assertFalse(plan.prepare)
        self.assertTrue(plan_turn("Dossier zum aktuellen Stand des ITER", **args,
                                  work_steps=()).tools_disabled)
        with self.assertRaisesRegex(ValueError, "unavailable"):
            plan_turn("Fahre fort", tools=("web_search",), work_steps=("note_write",))
        with self.assertRaisesRegex(ValueError, "unsupported"):
            plan_turn("Fahre fort", tools=("memory_save",), work_steps=("memory_save",))

    def test_pinned_work_model_still_has_the_work_floor(self):
        plan = plan_turn("Erstelle ein Dossier zum aktuellen Stand des ITER",
                         operator_model="local-operator-model", tools=("web_search", "note_write"))
        self.assertEqual(plan.floor, "large")
        self.assertEqual(plan.model, "local-operator-model")
        self.assertFalse(plan.prepare)
        self.assertFalse(plan_turn("Hallo!", operator_model="local-operator-model").floor)

    def test_preparation_is_reusable_for_read_tools_but_not_mutations(self):
        args = dict(explicit_tier="large", tools=("note_read", "note_write"))
        self.assertTrue(plan_turn("Auswerten", required_tool="note_read", **args).prepare)
        self.assertFalse(plan_turn("Auswerten", required_tool="note_write", **args).prepare)
        self.assertFalse(plan_turn("Auswerten", required_tool="note_read",
                                   job_class="background", **args).prepare)

    def test_polite_analysis_request_does_not_disable_tools_as_small_talk(self):
        intent = ToolIntent()
        self.assertFalse(intent.capability_only("kannst du die ergebnisse vergleichen?"))
        self.assertTrue(intent.capability_only("kannst du im internet recherchieren?"))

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
