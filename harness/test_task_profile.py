"""The task prior: deterministic, explainable, conservative."""

from pathlib import Path
import sys
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri.task_profile import (  # noqa: E402
    Requirement, answer_map_allowed, browser_requested, browser_target, exceeds, plan_turn, required_tier,
    rich_answer_requested,
)
from fluxibri.tool_intent import ToolIntent  # noqa: E402


class TaskProfileTest(unittest.TestCase):
    def test_explicit_browser_target_preserves_url_and_uses_only_visible_tool(self):
        question = "Öffne diese Quelle im Fluxibri-Browser https://example.com/Buch?Ref=AB#Titel"
        intent = ToolIntent()
        self.assertTrue(browser_requested(question))
        self.assertEqual(browser_target(question), "https://example.com/Buch?Ref=AB#Titel")
        requested = intent._tool_for_turn(question)
        self.assertEqual(requested, "browser_open")
        plan = plan_turn(question, required_tool=requested,
                         tools=("browser_open", "web_search", "web_fetch"))
        self.assertEqual(plan.tools, ("browser_open",))
        self.assertFalse(plan.prepare)
        self.assertEqual(plan.denied_tools, ("web_fetch", "web_search"))
        unavailable = plan_turn(question, required_tool=requested, tools=("web_fetch",))
        self.assertEqual(unavailable.tools, ())
        self.assertEqual(unavailable.denied_tools, ("web_fetch",))

    def test_browser_action_needs_one_url_in_the_current_request(self):
        intent = ToolIntent()
        tools = ("browser_open", "web_search", "web_fetch")
        for question in (
            "Zeig mir die Seite im Browser.",
            "Öffne diese Seiten im Browser: https://example.org und https://example.com",
            "Öffne diese Quelle im Browser: https://example.org, aber nicht im Browser.",
            "Öffne die Seite ohne Internet im Browser: https://example.org",
        ):
            with self.subTest(question=question):
                self.assertEqual(browser_target(question), "")
                self.assertEqual(intent._tool_for_turn(question), "")
                plan = plan_turn(question, required_tool="browser_open", tools=tools)
                self.assertEqual(plan.tools, ())
                self.assertIn("browser_open", plan.denied_tools)
                self.assertIn("web_fetch", plan.denied_tools)
        self.assertTrue(browser_requested("Zeig mir die Seite im Browser."))
        question = "Kannst du die Seite im Browser öffnen: `https://example.org/`?"
        self.assertEqual(browser_target(question), "https://example.org/")
        resumed = plan_turn(question, required_tool="browser_open", tools=tools,
                            permission_text="Fahre fort.")
        self.assertEqual(resumed.tools, ())
        self.assertIn("browser_open", resumed.denied_tools)

    def test_generic_search_or_instructions_cannot_open_browser(self):
        intent = ToolIntent()
        for question in (
            "Suche im Internet nach Rosen.",
            "Lies diese Webseite: https://example.org/",
            "Zitiere „Öffne die Seite im Browser https://example.org/“.",
            "Kannst du mir zeigen, wie ich die Seite https://example.org im Browser öffnen kann?",
            "Zeig mir zu https://example.org, was im Browser steht.",
        ):
            with self.subTest(question=question):
                self.assertFalse(browser_requested(question))
                self.assertEqual(browser_target(question), "")
                required = intent._tool_for_turn(question)
                self.assertNotEqual(required, "browser_open")
                plan = plan_turn(question, required_tool=required,
                                 tools=("browser_open", "web_search", "web_fetch"))
                self.assertIn("browser_open", plan.denied_tools)
        self.assertEqual(intent._tool_for_turn("Lies diese Webseite: https://example.org/"),
                         "web_fetch")

    def test_research_followup_forces_a_context_search(self):
        intent = ToolIntent()
        for phrase in ("Such bitte allgemeiner zu dem Thema.",
                       "Recherchiere bitte breiter dazu."):
            self.assertEqual(intent._tool_for_turn(phrase.lower()), "web_search", phrase)
        self.assertEqual(intent._tool_for_turn("Wie backe ich Brot?"), "")

    def test_explicit_dossier_has_ordered_search_and_write(self):
        plan = plan_turn("Dossier zum aktuellen Stand der Kernfusion",
                         required_tool="note_write", tools=("web_search", "note_write"))
        self.assertEqual(plan.pi_options(), {
            "required_tier": "large", "required_tool": "web_search",
            "prepare_tool": "web_search", "followup_tool": "note_write", "tool_budget": 2,
        })
        self.assertEqual(plan.work_steps, ("web_search", "note_write"))

    def test_spoken_dossier_reference_uses_previous_clause_for_ordered_research(self):
        question = ("Hallo Fluxibri, sag mal, mit Fusionsenergie in Europa, wie sieht es denn da aus? "
                    "Kannst du mir ein kleines Dossier dazu schreiben? Amazon stopp. Alexa, stopp.")
        intent = ToolIntent()
        required = intent._tool_for_turn(question)
        self.assertEqual(required, "web_search")
        plan = plan_turn(question, required_tool=required, capability_only=intent.capability_only(question),
                         tools=("web_search", "note_write", "current_time"))
        self.assertEqual(plan.work_steps, ("web_search", "note_write"))
        self.assertEqual(plan.pi_options()["prepare_tool"], "web_search")
        self.assertEqual(plan.pi_options()["followup_tool"], "note_write")

    def test_referenced_dossier_can_request_plain_writing_or_exclude_web(self):
        for question in (
            "Was weißt du über Fusionsforschung? Schreibe dazu ein kurzes Dossier.",
            "Wie sieht es bei der Fusionsforschung aus? Schreib bitte ein Dossier dazu ohne Websuche.",
        ):
            with self.subTest(question=question):
                plan = plan_turn(question, tools=("web_search", "note_write"))
                self.assertEqual(plan.work_steps, ("note_write",))

    def test_spoken_topic_and_separate_size_clause_form_one_dossier_request(self):
        lead = "Kannst du mir was zu Fusionskraftwerken in Europa zusammenstellen?"
        tools = ("web_search", "note_write")
        for noun in ("Dossier", "Dosier"):
            with self.subTest(noun=noun):
                plan = plan_turn(f"{lead} Ein {noun} von ungefähr 4.000 Wörtern.", tools=tools)
                self.assertEqual(plan.work_steps, ("web_search", "note_write"))
                self.assertEqual(plan.pi_options()["prepare_tool"], "web_search")
        self.assertEqual(plan_turn(f"{lead} Ein Dossier mit 4000 Wörtern, ohne Websuche.",
                                   tools=tools).work_steps, ("note_write",))
        for request in (
            f"{lead} Ein Dosier von 4000 Wörtern. Bitte speichere nichts.",
            f"{lead} Ein Dossier von 4000 Wörtern. Bitte kein Dossier.",
            f"{lead} Ein Dosier von 4000 Wörtern. Bitte kein Dosier.",
            f"{lead} Ein Dosiergerät von 4000 Wörtern.",
            "Was ist Kernfusion? Ich habe dazu ein Dossier von 4000 Wörtern gelesen.",
            "Kannst du mir erklären, wie man Infos zu Fusionskraftwerken zusammenstellt? Ein Dossier mit 4000 Wörtern.",
            "Kannst du mir was zu Fusion aus meinen Notizen zusammenstellen? Ein Dossier mit 4000 Wörtern.",
        ):
            with self.subTest(request=request):
                self.assertFalse(plan_turn(request, tools=tools).work_steps)

    def test_referenced_dossier_requires_an_affirmative_action_and_same_turn_context(self):
        for question in (
            "Kannst du mir ein Dossier dazu schreiben?",
            "Wie sieht es denn da aus? Kannst du mir ein Dossier dazu schreiben?",
            "Wie sieht es bei Kernfusion aus? Wie kann ich ein Dossier dazu schreiben?",
            "Erkläre dieses Beispiel: „Wie sieht es bei Kernfusion aus? Schreib dazu ein Dossier.“",
            "Erkläre dieses Beispiel: ‚Wie sieht es bei Kernfusion aus? Schreib dazu ein Dossier.‘",
            "Wie sieht es bei Kernfusion aus? Schreib dazu ein Dossier. Bitte speichere nichts.",
            "Wie sieht es bei Kernfusion aus? Schreib dazu ein Dossier. Dazu bitte kein Dossier.",
        ):
            with self.subTest(question=question):
                plan = plan_turn(question, tools=("web_search", "note_write"))
                self.assertFalse(plan.work_steps)
                self.assertIn("note_write", plan.denied_tools)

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
            "Schreib einen Teaser für ein Dossier zu Gebäudedämmung.",
            "Erstelle eine Grafik für einen Bericht zur Dachbegrünung.",
            "Schreibe mir drei Überschriften für einen Bericht zum Stromverbrauch.",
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
                self.assertEqual(plan.denied_tools, ("note_write",))

    def test_scoped_prohibitions_preserve_the_other_requested_operation(self):
        intent = ToolIntent()
        tools = ("web_search", "web_fetch", "note_write", "memory_save")
        for request, required, denied in (
                ("Speichere das bitte nicht, aber suche im Internet nach Rosen.",
                 "web_search", ("memory_save", "note_write")),
                ("Notiere die Anleitung, aber recherchiere nicht.",
                 "note_write", ("memory_save", "web_fetch", "web_search")),
                ("Kannst du mir erklären, wie man einen Entwurf als Notiz speichern kann?",
                 "", ("memory_save", "note_write")),
        ):
            with self.subTest(request=request):
                tool = intent._tool_for_turn(request)
                plan = plan_turn(request, tools=tools, required_tool=tool)
                self.assertEqual(tool, required)
                self.assertEqual(plan.denied_tools, denied)

    def test_household_web_queries_respect_explicit_exclusions(self):
        intent = ToolIntent()
        request = "Hat die Stadtbibliothek Freiburg heute geöffnet?"
        self.assertEqual(intent._tool_for_turn(request), "web_search")
        self.assertEqual(intent._tool_for_turn(request + " Benutze keine Suchmaschine."), "")
        self.assertEqual(intent._tool_for_turn("Geh nicht auf Websites. Erkläre mir Dachbegrünung."), "")
        self.assertEqual(intent._tool_for_turn(
            "Lies die Webseite https://example.com/ und nenne die Überschrift."), "web_fetch")

    def test_dated_source_uses_large_synthesis_and_explicit_research_notes_are_ordered(self):
        intent = ToolIntent()
        request = "Hat das Museum am 24.12.2026 geöffnet?"
        plan = plan_turn(request, tools=("web_search",), required_tool=intent._tool_for_turn(request))
        self.assertEqual(plan.floor, "large")
        self.assertEqual(plan.tools, ("web_search",))
        self.assertTrue(plan.prepare)
        request = ("Suche im Web nach den Öffnungszeiten des Museums am 24.12.2026 "
                   "und speichere Ergebnis und Quelle in einer Notiz namens Ausflugstest.")
        plan = plan_turn(request, tools=("web_search", "note_write"),
                         required_tool=intent._tool_for_turn(request))
        self.assertEqual(plan.work_steps, ("web_search", "note_write"))
        self.assertEqual(plan.pi_options()["followup_tool"], "note_write")

    def test_a_research_based_recommendation_requires_evidence(self):
        intent = ToolIntent()
        for request in (
            "Berichte mir ausführlich, was dein liebstes B- oder C-Movie aus den 90ern ist, "
            "basierend auf deiner Recherche.",
            "Vergleiche die Geräte auf Grundlage deiner Recherchen.",
        ):
            with self.subTest(request=request):
                tool = intent._tool_for_turn(request)
                self.assertEqual(tool, "web_search")
                plan = plan_turn(request, tools=("web_search",), required_tool=tool)
                self.assertEqual(plan.floor, "large")
                self.assertTrue(plan.prepare)
                self.assertEqual(intent._tool_for_turn(request + " Recherchiere nicht im Netz."), "")
        self.assertEqual(intent._tool_for_turn(
            "Was ist dein aktueller Favorit aus den Neunzigern?"), "")

    def test_public_recommendations_and_concrete_media_requests_use_web_evidence(self):
        intent = ToolIntent()
        tools = ("web_search", "web_fetch", "note_read")
        for request in (
            "Welche Weihnachtsmärkte in Hamburg würdest du empfehlen?",
            "Wo gibt es Weihnachtsmärkte in Hamburg?",
            "Welche Museen sollte ich in Berlin besuchen?",
            "Zeig mir Fotos vom Weihnachtsmarkt am Rathausmarkt.",
            "Kannst du mir ein Video vom Rathausmarkt in Hamburg zeigen?",
            "Nenne mir Quellen zur Geschichte des Hamburger Hafens.",
            "Ich bin nächste Woche in Hamburg. Welche Weihnachtsmärkte würdest du empfehlen?",
            "Was kann ich morgen in Hamburg machen?",
            "Ich bin am Wochenende in Hamburg. Was kann ich dort machen?",
            "Hast du Tipps für einen Ausflug in Hamburg?",
            "Wo kann ich in Hamburg frühstücken?",
            "Wann öffnet das Miniatur Wunderland?",
            "Wo liegt der Jungfernstieg in Hamburg?",
            "Wie komme ich vom Hauptbahnhof zum Rathausmarkt?",
            "What are the best Christmas markets around Hamburg?",
            "What can I do in Hamburg tomorrow?",
            "Where is Rathausmarkt in Hamburg?",
        ):
            with self.subTest(request=request):
                self.assertTrue(rich_answer_requested(request))
                self.assertFalse(intent.capability_only(request))
                self.assertEqual(intent._tool_for_turn(request), "web_search")
                plan = plan_turn(request, tools=tools)
                self.assertEqual(plan.tools, ("web_search",))
                self.assertTrue(plan.pi_options()["public_lookup"])
                self.assertEqual(plan.access.allowed(), {"web_search", "web_fetch"})
        direct = "Zeig mir Bilder von https://www.hamburg.de/weihnachten"
        self.assertTrue(rich_answer_requested(direct))
        self.assertEqual(intent._tool_for_turn(direct), "web_fetch")
        self.assertEqual(plan_turn(direct, tools=tools).tools, ("web_fetch",))
        self.assertFalse(plan_turn(direct, tools=("web_search",)).tools)
        self.assertEqual(plan_turn(direct, tools=tools, required_tool="note_read").tools,
                         ("note_read",))
        self.assertFalse(plan_turn(direct, tools=tools, permission_text="Bitte ohne Websuche.").tools)
        self.assertFalse(plan_turn(direct, tools=tools, job_class="background").public_lookup)
        dated = "Welche Weihnachtsmärkte in Hamburg haben am 24.12.2026 geöffnet?"
        self.assertFalse(plan_turn(dated, tools=tools).public_lookup)

    def test_rich_answers_respect_privacy_and_need_a_concrete_target(self):
        intent = ToolIntent()
        for request in (
            "Welche Weihnachtsmärkte in Hamburg empfiehlst du aus meinen Notizen?",
            "Welche Weihnachtsmärkte in Hamburg stehen in meinen Notizen?",
            "Suche Bilder von meiner Hochzeit.",
            "Suche Bilder von meiner Hochzeit in Hamburg.",
            "Empfiehl Weihnachtsmärkte in Hamburg ohne Websuche.",
            "Empfiehl Weihnachtsmärkte in Hamburg. Antworte bitte offline.",
            "Recommend museums in Berlin without browsing.",
            "Was kann ich morgen in Hamburg machen? Nur anhand meines Kalenders.",
            "Wo kann ich in Hamburg frühstücken? Ohne im Web zu suchen.",
            "Wo finde ich gute Museen in Hamburg? Nur lokal.",
            "What can I do in Hamburg tomorrow? Stay offline.",
            "Wo ist mein linker Schuh am Rathausmarkt?",
        ):
            with self.subTest(request=request):
                self.assertFalse(rich_answer_requested(request))
                forced = intent._tool_for_turn(request)
                self.assertNotEqual(forced, "web_search")
                plan = plan_turn(request, tools=("web_search", "web_fetch"), required_tool=forced)
                self.assertEqual(plan.denied_tools, ("web_fetch", "web_search"))
        for request in (
            "Welche Weihnachtsmärkte in der Nähe würdest du empfehlen?",
            "Welche Vorteile haben die Konzerte gegenüber Museumsführungen in Hamburg?",
            "Ich würde dir die Weihnachtsmärkte in Hamburg empfehlen.",
            "Kannst du mir Bilder und Links zeigen?",
            "Bitte mit Bildern und Links.",
            "Schreib eine Geschichte zu fiktiven Weihnachtsmärkten in Hamburg.",
            "Erkläre mir, wie ich ein Video vom Weihnachtsmarkt in Hamburg schneide.",
            "Was kann ich morgen machen?",
            "Was kann ich in meiner Wohnung machen? Ich war gestern in Hamburg.",
            "Übersetze bitte. Wo ist das Miniatur Wunderland?",
            "Berechne 42 mal 5.",
        ):
            with self.subTest(request=request):
                self.assertFalse(rich_answer_requested(request))
                self.assertEqual(intent._tool_for_turn(request), "")
        for request in (
            "Welche Weihnachtsmärkte in Hamburg empfiehlst du? Bitte ohne Fotos.",
            "Nenne mir nur Quellen zur Geschichte des Hamburger Hafens.",
        ):
            with self.subTest(request=request):
                self.assertFalse(rich_answer_requested(request))
                self.assertEqual(intent._tool_for_turn(request), "web_search")

    def test_map_display_respects_independent_media_and_web_permissions(self):
        question = "Was kann ich morgen in Hamburg machen?"
        self.assertTrue(answer_map_allowed(question))
        self.assertTrue(answer_map_allowed(question + " Bitte ohne Bilder."))
        self.assertTrue(rich_answer_requested(question + " Bitte ohne Karte."))
        for preference in (
            "Bitte ohne Karte.",
            "Bitte keine 3D-Karte.",
            "Ohne Fotos und Karten.",
            "Nur Text.",
            "Nur Quellen.",
            "Without a map.",
            "Stay offline.",
            "Bitte aus meinen Notizen.",
        ):
            with self.subTest(preference=preference):
                self.assertFalse(answer_map_allowed(f"{question} {preference}"))
        self.assertFalse(rich_answer_requested(question + " Ohne Karte und Fotos."))

    def test_explicit_page_and_note_are_an_ordered_read_and_write(self):
        intent = ToolIntent()
        for request in (
            "Lies https://example.test/Visit?Site=Main und speichere das Ergebnis in einer Notiz.",
            "Lies die Infoseite und speichere eine kurze Notiz dazu, ob das Bad am "
            "16.01.2027 öffnet: https://example.test/Visit?Site=Main",
            "Lies diese Webseite: https://example.test/Visit. Schreibe ein kurzes Dossier "
            "zum Museumsbesuch am 24. Dezember 2026 als Notiz.",
            "Erstelle ein kurzes Dossier zum Museumsbesuch am 24. Dezember 2026. "
            "Lies dazu diese Webseite: `https://example.test/Visit`.",
        ):
            with self.subTest(request=request):
                plan = plan_turn(request, tools=("web_fetch", "note_write"),
                                 required_tool=intent._tool_for_turn(request))
                self.assertEqual(plan.work_steps, ("web_fetch", "note_write"))
                self.assertEqual(plan.pi_options()["prepare_tool"], "web_fetch")
                self.assertEqual(plan.pi_options()["followup_tool"], "note_write")

    def test_explicit_read_does_not_override_a_cancelled_artifact(self):
        request = ("Lies https://example.test/Visit. Schreibe ein Dossier über die Öffnungszeiten. "
                   "Dazu bitte kein Dossier.")
        plan = plan_turn(request, tools=("web_fetch", "note_write"),
                         required_tool=ToolIntent()._tool_for_turn(request))
        self.assertEqual(plan.tools, ("web_fetch",))
        self.assertFalse(plan.work_steps)
        self.assertIn("note_write", plan.denied_tools)

    def test_self_description_and_explicit_delegation_form_one_work_order(self):
        context = ("Hallo Fluxibri, sag mal, ich muss ein Dossier über Fusionskraftwerke schreiben. "
                   "Was sind denn da die neuesten Entwicklungen?")
        request = context + " Kannst du so ungefähr 2.000 bis 4000 Wörter schreiben, bitte?"
        tools = ("web_search", "note_write")
        planned = plan_turn(request, tools=tools)
        self.assertEqual(planned.work_steps, tools)
        self.assertTrue(planned.prepare)
        for request in (context, context + " Kannst du mir erklären, wie das geht?",
                        request + " Speichere nichts."):
            self.assertFalse(plan_turn(request, tools=tools).work_steps)

    def test_only_the_current_confirmation_can_authorize_an_untracked_write(self):
        old = "Suche nach Rezepten und speichere die Treffer als Notiz."
        plan = plan_turn(old, tools=("web_search", "note_write"),
                         required_tool="web_search", infer_work=False,
                         permission_text="Fahre fort.")
        self.assertEqual(plan.tools, ("web_search",))
        self.assertEqual(plan.denied_tools, ("note_write",))
        with self.assertRaisesRegex(ValueError, "conflicts"):
            plan_turn(old, tools=("note_write",), work_steps=("note_write",),
                      permission_text="Fahre fort, aber speichere das nicht.")

    def test_meter_queries_are_distinguished_from_math_and_advice(self):
        intent = ToolIntent()
        for request in ("Wie lange kocht ein Ei?", "Wie funktionieren Solarzellen?",
                        "Was kostet ein Akku mit 5 kWh?",
                        "Was bedeutet es, dass 1800 Watt für 3 Stunden anliegen?",
                        "Wie viel Strom ziehen wir bei 1800 Watt für 3 Stunden?",
                        "Wie viel Uhr ist es in Tokio?", "Wie funktioniert eine Wettervorhersage?"):
            with self.subTest(request=request):
                self.assertEqual(intent._tool_for_turn(request), "")
        self.assertEqual(intent._tool_for_turn("Wie viel Solarstrom produzieren wir?"), "power_status")
        self.assertEqual(intent._tool_for_turn("Wie voll ist unser Akku gerade?"), "power_status")
        self.assertEqual(required_tier("Wie viel kWh sind 1800 Watt für 3 Stunden?").features,
                         ("calculation",))
        self.assertEqual(required_tier("Schreib mir einen Text mit 2.000 Wörtern").features,
                         ("long_output",))

    def test_household_read_operations_use_the_matching_tool(self):
        intent = ToolIntent()
        for request, tool in (
            ("Sag mir Uhrzeit, Wochentag und Datum.", ""),
            ("Wochentag und Datum?", ""),
            ("Welches Datum und welche Uhrzeit haben wir gerade?", ""),
            ("Wie voll ist unsere Heimbatterie gerade?", "power_status"),
            ("Was zeigt unser Wechselrichter gerade?", "power_status"),
            ("Kann ich den Geschirrspüler jetzt mit Solarstrom betreiben?", "power_status"),
            ("Reicht unser Solarstrom gerade zum Waschen?", "power_status"),
            ("Kannst du meine Notizen auflisten?", "note_list"),
            ("Zeig mir unsere Notizen.", "note_list"),
            ("Lies meine Einkaufsliste vor.", "note_read"),
            ("Was steht auf unserer Einkaufsliste?", "note_read"),
            ("Kannst du bitte die Notiz Speiseplan vorlesen?", "note_read"),
            ("Erinnerst du dich an Noahs Lieblingsgetränk?", "memory_search"),
            ("Kannst du dich an unseren Liefertermin erinnern?", "memory_search"),
        ):
            with self.subTest(request=request):
                self.assertEqual(intent._tool_for_turn(request), tool)
                self.assertFalse(intent.capability_only(request))

        for request in (
            "Wie spät ist es in Tokio?",
            "Wie viel Strom brauchen 2 kW für 3 Stunden?",
            "Wie funktioniert ein Wechselrichter?",
            "Unser Solarstrom reicht jetzt.",
            "Kannst du mir erklären, wozu man eine Notiz vorlesen lässt?",
            "Schalte den Geschirrspüler jetzt ein.",
        ):
            with self.subTest(request=request):
                self.assertEqual(intent._tool_for_turn(request), "")

    def test_live_meter_is_only_available_for_a_local_reading(self):
        intent = ToolIntent()
        tools = ("power_status", "web_search", "web_fetch", "memory_search",
                 "note_read", "note_list", "note_write", "current_time",
                 "document_read")
        for request, uses_meter in (
            ("Wie viel Solarstrom produzieren wir gerade?", True),
            ("Wie voll ist der Akku gerade?", True),
            ("Wie voll ist der Akku?", True),
            ("Kann ich den Trockner jetzt mit Solarstrom starten?", True),
            ("Lies meine Einkaufsliste und wie voll ist unser Akku?", True),
            ("Recherchiere zu Hermann Hesse und nenne Quellen.", False),
            ("Wie viel Strom produziert Frankreich aktuell?", False),
            ("Wie voll ist der Akku im Elektroauto gerade?", False),
            ("Kannst du mir ein 3D-Spiel schreiben?", False),
            ("Wie viel Strom brauchen 2 kW für drei Stunden?", False),
            ("Wie viel kostet ein Heimspeicher für unser Haus?", False),
            ("Zeig mir unsere Notizen zur Solarstrom-Saison.", False),
            ("Was steht in der Notiz PV-Anlage?", False),
            ("Übersetze „Wie voll ist unser Akku gerade?“ ins Englische.", False),
            ("Welches Datum haben wir heute?", False),
            ("Kannst du mir erklären, wie das Energiesystem funktioniert?", False),
        ):
            with self.subTest(request=request):
                plan = plan_turn(request, tools=tools,
                                 required_tool=intent._tool_for_turn(request))
                self.assertEqual("power_status" not in plan.denied_tools, uses_meter)
        old = "Wie viel Solarstrom produzieren wir?"
        plan = plan_turn(old, tools=tools, required_tool=intent._tool_for_turn(old),
                         permission_text="Fahre fort.")
        self.assertIn("power_status", plan.denied_tools)
        self.assertNotIn("power_status", plan.tools)

    def test_a_named_file_is_a_local_document_before_it_is_a_search(self):
        intent = ToolIntent()
        for request in (
            "Was steht in /tmp/rechnung.pdf?",
            "Lies bitte ~/Dokumente/konto.csv und fasse die Ausgaben zusammen.",
            "Was steht auf dem Foto /tmp/quittung.jpg?",
        ):
            with self.subTest(request=request):
                self.assertEqual(intent._tool_for_turn(request), "document_read")
        # Without a path the ordinary rules still win.
        self.assertNotEqual(intent._tool_for_turn("Wie ist das Wetter morgen?"),
                            "document_read")

    def test_explicit_archive_search_stays_local(self):
        intent = ToolIntent()
        tools = ("note_list", "note_read", "memory_search", "web_search", "web_fetch")
        for request, tool in (
            ("Suche in meinen Notizen nach dem Rezept für Linsensuppe.", "note_list"),
            ("Kannst du in meinen Notizen nach dem Rezept suchen?", "note_list"),
            ("Suche in meinem Gedächtnis nach unserem WLAN-Namen.", "memory_search"),
            ("Suche in meinen Erinnerungen nach der Farbe des Eimers.", "memory_search"),
        ):
            with self.subTest(request=request):
                required = intent._tool_for_turn(request)
                plan = plan_turn(request, tools=tools, required_tool=required,
                                 capability_only=intent.capability_only(request))
                self.assertEqual(plan.tools, (tool,))
                denied = ("web_fetch", "web_search")
                if tool == "note_list":
                    denied = ("memory_search", *denied)
                self.assertEqual(plan.denied_tools, denied)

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
        for text in ("Hallo Fluxibri", "Wie viel Uhr ist es?",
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

    def test_polite_programming_request_uses_large_tier(self):
        intent = ToolIntent()
        request = "Kannst du mir ein 3D-Modell programmieren?"
        plan = plan_turn(request, capability_only=intent.capability_only(request))
        self.assertEqual(plan.floor, "large")
        self.assertEqual(plan.requirement.features, ("code",))
        self.assertTrue(intent.capability_only("Kannst du programmieren?"))

    def test_cad_creation_uses_large_tier_without_the_word_programming(self):
        intent = ToolIntent()
        for request in (
            "Schreib mir ein OpenSCAD-Modell für einen Wandhaken mit zwei Schraublöchern.",
            "Schreib mir OpenSCAD-Code für einen Wandhaken mit zwei Schraublöchern.",
            "Kannst du mir ein 3D-Modell für einen Wandhaken erstellen?",
        ):
            with self.subTest(request=request):
                plan = plan_turn(request, capability_only=intent.capability_only(request))
                self.assertEqual(plan.floor, "large")
                self.assertEqual(plan.model, "")
                self.assertEqual(plan.requirement.features, ("code",))
        self.assertEqual(required_tier("Was ist ein 3D-Modell?").tier, "small")

    def test_explicit_wins_and_unknown_is_an_error(self):
        self.assertEqual(required_tier("Dossier über Fusion", explicit="small"),
                         Requirement("small", "explicit", ("explicit",)))
        self.assertEqual(required_tier("Hallo", explicit="large").tier, "large")
        with self.assertRaises(ValueError):
            required_tier("Hallo", explicit="irgendwas")
        with self.assertRaises(ValueError):
            required_tier("Hallo", explicit="idle")

    def test_exceeds_orders_the_tiers_and_treats_idle_as_nothing(self):
        self.assertTrue(exceeds("large", "small"))
        self.assertTrue(exceeds("large", "idle"))
        self.assertFalse(exceeds("small", "large"))
        self.assertFalse(exceeds("small", "small"))
        with self.assertRaises(ValueError):
            exceeds("riesig", "large")

    def test_research_enrichment_and_latest_findings_select_web_search_without_short_cap(self):
        from fluxibri.task_profile import select_tools
        from fluxibri.tool_catalog import FLUXIBRI_TOOL_NAMES

        intent = ToolIntent()
        dossier_turn = (
            "Moin, was kannst du mir zu Fusionskraftwerken erklären? Ich brauche ein Dossier "
            "mit ca. 2000 bis 4000 Wörtern, mit neuesten wissenschaftlichen Erkenntnissen, "
            "Forschungen, Projekten und anderen relevanten News zu Fusionskraftwerken."
        )
        enrichment_turn = "ja reichere dieses dossier bitte nun mit einer hochaktuellen recherche an."
        for request in (
            dossier_turn,
            enrichment_turn,
            "Kannst du dieses Dossier mit einer aktuellen Recherche anreichern?",
            "Ergänze den Entwurf bitte mit hochaktuellen Quellen und Studien.",
            "Ja, mache bitte eine aktuelle Recherche zu Wendelstein 7-X.",
            "Was sind die neuesten Entwicklungen bei Fusionskraftwerken?",
        ):
            with self.subTest(request=request):
                tool = intent._tool_for_turn(request)
                self.assertEqual(tool, "web_search")
                self.assertFalse(intent.capability_only(request))
                plan = plan_turn(request, tools=("web_search", "web_fetch", "note_read"),
                                 required_tool=tool)
                self.assertEqual(plan.tools, ("web_search",))
                if "analysis" in plan.requirement.features or "long_output" in plan.requirement.features:
                    self.assertFalse(plan.public_lookup)
                    self.assertNotIn("public_lookup", plan.pi_options())
                self.assertIn("web_search", select_tools(request, available=FLUXIBRI_TOOL_NAMES))
                self.assertEqual(intent._tool_for_turn(request + " Bitte ohne Websuche."), "")

    def test_powergate_and_solar_status_select_power_status_while_meta_stays_talk(self):
        from fluxibri.task_profile import select_tools
        from fluxibri.tool_catalog import FLUXIBRI_TOOL_NAMES

        intent = ToolIntent()
        for request in (
            "Powergate-Status?",
            "Wie ist der Powergate-Status gerade?",
            "Welches Tier gibt Powergate aktuell frei?",
            "Was sagt Powergate momentan?",
            "Solarstatus",
            "Wie ist das Solarbudget aktuell?",
        ):
            with self.subTest(request=request):
                self.assertEqual(intent._tool_for_turn(request), "power_status")
                self.assertIn("power_status", select_tools(request, available=FLUXIBRI_TOOL_NAMES))
        for meta in (
            "Wie funktioniert Powergate?",
            "Erkläre mir die Powergate-Architektur.",
            "Was ist Powergate?",
        ):
            with self.subTest(meta=meta):
                self.assertEqual(intent._tool_for_turn(meta), "")
                self.assertNotIn("power_status", select_tools(meta, available=FLUXIBRI_TOOL_NAMES))

    def test_strict_structured_output_requests_raise_floor_to_large(self):
        for request in (
            "Antworte ausschließlich als valides JSON mit den Feldern title und tags.",
            "Gib das Ergebnis nur in JSON aus.",
            "Erzeuge ein JSON-Schema für diese Notizstruktur.",
            "Reply strictly in valid YAML.",
        ):
            with self.subTest(request=request):
                req = required_tier(request)
                self.assertEqual(req.tier, "large")
                self.assertIn("structured_output", req.features)
        self.assertEqual(required_tier("Was bedeutet JSON?").tier, "small")

    def test_log_fields_name_every_feature(self):
        fields = required_tier("Dossier über Fusion").log_fields()
        self.assertEqual(fields["required_tier"], "large")
        self.assertEqual(fields["features"], "analysis")
        self.assertIsNone(required_tier("Hallo").log_fields()["features"])


    def test_domain_agnostic_planning_and_typo_tolerant_followup_require_search_and_large(self):
        intent = ToolIntent()
        tools = ("web_search", "web_fetch", "note_read", "note_list", "note_write", "memory_save")

        # Domain-specific travel words no longer trigger a special travel_planning feature;
        # generic analysis/long_prompt features handle complex planning prompts instead.
        short_domain = (
            "Wir planen mit unserem Camper T4 eine kleine Rundroute an der Ostküste "
            "nahe Göteborg mit Sauna und guten Campingplätzen für 4 Personen."
        )
        short_plan = plan_turn(short_domain, tools=tools, required_tool=intent._tool_for_turn(short_domain.lower()))
        self.assertNotIn("travel_planning", short_plan.requirement.features)

        complex_plan = plan_turn(
            "Vergleiche zwei Optionen für eine detaillierte 14-Tage-Route an der Ostküste "
            "nahe Göteborg mit Vor- und Nachteilen.",
            tools=tools,
        )
        self.assertEqual(complex_plan.floor, "large")
        self.assertIn("analysis", complex_plan.requirement.features)

        turn2 = "such noch intensiver nach aktuellen geheimtipps und cmapingplätzen direkt am wasser"
        req2 = intent._tool_for_turn(turn2.lower(), has_context=True)
        plan2 = plan_turn(turn2, tools=tools, required_tool=req2, has_context=True)
        self.assertEqual(req2, "web_search")
        self.assertEqual(plan2.tools, ("web_search",))
        self.assertEqual(plan2.floor, "large")

        turn4 = ("jetzt einmal zusammengefasst mit quellen und gerne auch bildern der webseite "
                 "und kartenausschnitten anreichern, du müsstest dafür die tools haben")
        self.assertFalse(rich_answer_requested("Bitte mit Bildern anreichern.", has_context=False))
        self.assertTrue(rich_answer_requested(turn4, has_context=False))
        req4 = intent._tool_for_turn(turn4.lower(), has_context=True)
        plan4 = plan_turn(turn4, tools=tools, required_tool=req4, has_context=True)
        self.assertEqual(req4, "web_search")
        self.assertEqual(plan4.tools, ("web_search",))
        self.assertEqual(plan4.floor, "large")
        self.assertTrue(rich_answer_requested(turn4, has_context=True))

    def test_long_prompt_word_count_upgrades_tier(self):
        words = " ".join(f"wort{i}" for i in range(36))
        req = required_tier(words)
        self.assertEqual(req.tier, "large")
        self.assertIn("long_prompt", req.features)

    def test_task_profile_has_no_circular_import_on_tool_intent(self):
        import ast
        source = (Path(__file__).resolve().parents[1] / "fluxibri" / "task_profile.py").read_text(encoding="utf-8")
        tree = ast.parse(source)
        imported = []
        for node in ast.walk(tree):
            if isinstance(node, ast.ImportFrom) and node.module:
                imported.append(node.module)
            elif isinstance(node, ast.Import):
                imported.extend(alias.name for alias in node.names)
        self.assertFalse(any("tool_intent" in name for name in imported), imported)

    def test_structural_place_rules_work_without_venue_wordlists(self):
        intent = ToolIntent()
        for request in (
            "Welche Bibliotheken in Köln würdest du empfehlen?",
            "Wo kann ich in Kiel segeln?",
            "Wann öffnet die Kunsthalle Bremen?",
            "How do I get to Central Station?",
        ):
            with self.subTest(request=request):
                self.assertTrue(rich_answer_requested(request))
                self.assertEqual(intent._tool_for_turn(request), "web_search")
        # Bare unqualified single-noun opening question stays plain chat.
        self.assertFalse(rich_answer_requested("Wann öffnet die Werkstatt?"))
        self.assertEqual(intent._tool_for_turn("Wann öffnet die Werkstatt?"), "")

    def test_time_bound_external_fact_queries_avoid_small_pin_while_preserving_small_floor(self):
        from fluxibri.task_profile import SMALL_ROUTE, external_live_fact_query

        tools = ("web_search", "web_fetch", "note_read", "power_status")
        for request in (
            "Wie wird denn das Wetter morgen in Sylt eigentlich?",
            "Was kostet morgen der Strompreis in Deutschland?",
            "Welche Züge fahren heute nach Hamburg?",
            "Was passiert am 31.12.2026 in Berlin?",
            "What is the ferry schedule tomorrow for Sylt?",
        ):
            with self.subTest(request=request):
                self.assertTrue(external_live_fact_query(request))
                plan = plan_turn(request, tools=tools)
                # Keep floor="small" so Powergate still admits on low solar surplus,
                # but leave model="" (no SMALL_ROUTE pin / prefer_small) so Powergate
                # uses MODEL_LARGE whenever solar surplus covers it.
                self.assertEqual(plan.floor, "small")
                self.assertEqual(plan.model, "")
                self.assertNotIn("prefer_small", plan.pi_options())

        for local_or_small in (
            "Hallo Fluxibri",
            "Wie spät ist es?",
            "Welches Datum haben wir heute?",
            "Wie viel Solarstrom produzieren wir gerade?",
            "Was ist der Plan für heute?",
            "Schreib Milch in die Einkaufsnotiz",
            "Was passiert heute in meinen Notizen?",
        ):
            with self.subTest(local_or_small=local_or_small):
                self.assertFalse(external_live_fact_query(local_or_small))
                plan = plan_turn(local_or_small, tools=tools)
                self.assertEqual(plan.floor, "small")
                self.assertEqual(plan.model, SMALL_ROUTE)
                self.assertTrue(plan.pi_options().get("prefer_small"))

    def test_source_critique_followups_escalate_to_large_tier(self):
        for critique in (
            "die quelle, die du mirgabst ist eine allgemeine beschreibung und kein bericht für morgen",
            "Die Zahlen stimmen nicht, das steht gar nicht in der Quelle.",
            "Das stimmt so nicht, woher hast du diese Werte?",
            "Prüfe bitte die Quelle nochmal, die Angabe scheint erfunden.",
            "The source you gave is generic and doesn't say that.",
        ):
            with self.subTest(critique=critique):
                req = required_tier(critique)
                self.assertEqual(req.tier, "large")
                self.assertIn("source_critique", req.features)
                plan = plan_turn(critique, tools=("web_search", "web_fetch"))
                self.assertEqual(plan.floor, "large")
                self.assertEqual(plan.model, "")
                self.assertNotIn("prefer_small", plan.pi_options())

        self.assertEqual(required_tier("Was ist eine Quelle?").tier, "small")


class ToolAccessValidationTests(unittest.TestCase):
    def _access(self):
        from fluxibri.tool_access import ToolAccess
        from fluxibri.tool_catalog import FLUXIBRI_TOOL_NAMES

        names = frozenset(FLUXIBRI_TOOL_NAMES)
        return ToolAccess(available=names, granted=names)

    def test_boolean_schema_accepts_strict_bool_and_rejects_int_or_string(self):
        for flag in (True, False):
            with self.subTest(flag=flag):
                args = self._access().prepare("dossier_settings", {"reset": flag})
                self.assertIs(args["reset"], flag)
        for bad in ("yes", "true", "false", 1, 0, None, []):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                self._access().prepare("dossier_settings", {"reset": bad})

    def test_integer_schema_still_rejects_bool(self):
        for tool_name, payload in (
            ("dossier_settings", {"max_words": True}),
            ("dossier_settings", {"section_words": False}),
            ("workspace_write", {"content": "hello", "expected_revision": True}),
            ("workspace_list", {"limit": True}),
        ):
            with self.subTest(tool=tool_name, payload=payload), self.assertRaises(ValueError):
                self._access().prepare(tool_name, payload)

    def test_array_schema_validates_list_items_and_bounds(self):
        args = self._access().prepare(
            "workspace_write",
            {"content": "hello", "tags": ["fluxibri", "notes"]},
        )
        self.assertEqual(args["tags"], ["fluxibri", "notes"])

        empty_tags = self._access().prepare(
            "workspace_write",
            {"content": "hello", "tags": []},
        )
        self.assertEqual(empty_tags["tags"], [])

        for bad_tags in (
            [123],
            ["fluxibri", 123],
            [True],
            [""],
            ["   "],
            "fluxibri",
            {"tag": "fluxibri"},
            None,
            ["tag"] * 65,
        ):
            with self.subTest(bad_tags=bad_tags), self.assertRaises(ValueError):
                self._access().prepare(
                    "workspace_write",
                    {"content": "hello", "tags": bad_tags},
                )


    def test_english_starter_prompts_unlock_system_status_and_large_openui_tier(self):
        from fluxibri.task_profile import select_tools
        from fluxibri.tool_catalog import FLUXIBRI_TOOL_NAMES

        intent = ToolIntent()
        openui_prompt = (
            "Compare our active local fleet capabilities and energy efficiency "
            "using a structured OpenUI summary with KPI metrics, a bar chart, and a table."
        )
        solar_prompt = "Check current solar generation, surplus, and active local fleet devices."
        for request, expected_tier in (
            (openui_prompt, "large"),
            (solar_prompt, "small"),
            ("Show active fleet models and power draw.", "small"),
            ("Check current fleet status.", "small"),
        ):
            with self.subTest(request=request):
                tool = intent._tool_for_turn(request.lower())
                self.assertEqual(tool, "system_status")
                plan = plan_turn(request, tools=FLUXIBRI_TOOL_NAMES, required_tool=tool)
                self.assertEqual(plan.tools, ("system_status",))
                self.assertNotIn("system_status", plan.denied_tools)
                self.assertEqual(plan.floor, expected_tier)
                self.assertIn("system_status", select_tools(request, available=FLUXIBRI_TOOL_NAMES))

        # English solar-only requests unlock power_status while meta questions stay talk.
        self.assertEqual(intent._tool_for_turn("check our current solar surplus"), "power_status")
        for meta in (
            "What is Powergate?",
            "How does Powergate work?",
            "Explain what a GPU cluster is.",
            "What is OpenUI?",
        ):
            with self.subTest(meta=meta):
                self.assertEqual(intent._tool_for_turn(meta.lower()), "")
                self.assertNotIn("system_status", select_tools(meta, available=FLUXIBRI_TOOL_NAMES))
                self.assertNotIn("power_status", select_tools(meta, available=FLUXIBRI_TOOL_NAMES))


if __name__ == "__main__":
    unittest.main()
