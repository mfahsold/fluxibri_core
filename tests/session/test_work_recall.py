import unittest

from fluxibri.work_checkpoint import (checkpoint, confirm_step, prepare_step, remaining_steps,
                                      work_prompt)
from fluxibri.work_recall import continuation_topic, recall_work


WORK = [
    {"id": "fusion", "session_id": "one", "stage": "researched",
     "request": "Erstelle ein aktuelles Dossier über Fusionskraftwerke in Europa."},
    {"id": "battery", "session_id": "two", "stage": "requested",
     "request": "Recherchiere Batteriespeicher für Mehrfamilienhäuser."},
    {"id": "parking", "session_id": "three", "stage": "researched",
     "request": "Schreibe einen Bericht zum Ladepunkt in einer Tiefgarage."},
    {"id": "heat", "session_id": "four", "stage": "saved",
     "request": "Schreibe ein Dossier zu Luftwärmepumpen in Köln."},
    {"id": "wind", "session_id": "five", "stage": "researched",
     "request": "Erstelle einen Bericht über Windkraft in Deutschland."},
]


class WorkRecallTests(unittest.TestCase):
    def test_followup_intent_is_shared_across_artifact_names(self):
        cases = (
            ("Fahre gerne fort.", ""),
            ("Setze den Bericht bitte fort.", ""),
            ("Mach mit dem ITER-Dossier weiter.", "iter"),
            ("Setze den Bericht über ITER gerne fort.", "iter"),
            ("Nimm die Analyse zur Dachbegrünung wieder auf.", "dachbegrünung"),
            ("Fahre bei der Recherche zu Akkus fort.", "akkus"),
            ("Schreibe einen Bericht über Akkus.", None),
            ("Was enthält das Dossier über ITER?", None),
        )
        for request, topic in cases:
            with self.subTest(request=request):
                self.assertEqual(continuation_topic(request), topic)

    def test_topic_across_sessions(self):
        cases = (
            ("Fusionskraftwerken in Europa", "fusion"),
            ("Batteriespeicher fuer Mehrfamilienhaeuser", "battery"),
            ("Ladepunkten in Tiefgaragen", "parking"),
            ("Waermepumpen in Koeln", "heat"),
            ("Windkraft in Deutschland", "wind"),
        )
        for topic, wanted in cases:
            with self.subTest(topic=topic):
                result = recall_work(WORK, topic, current=WORK[0])
                self.assertEqual(result["status"], "match")
                self.assertEqual(result["work"]["id"], wanted)

    def test_bare_continuation_has_no_implicit_recency_tiebreak(self):
        self.assertEqual(recall_work(WORK, "", current=WORK[1]),
                         {"status": "match", "work": WORK[1]})
        self.assertEqual(recall_work([WORK[3], WORK[4]], ""),
                         {"status": "match", "work": WORK[4]})
        self.assertEqual(recall_work([WORK[3]], ""),
                         {"status": "match", "work": WORK[3]})
        result = recall_work(WORK, "")
        self.assertEqual(result["status"], "ambiguous")
        self.assertEqual(result["choices"], WORK[:3])

    def test_shared_topic_stays_ambiguous_until_qualified(self):
        france = {"id": "france", "session_id": "six", "stage": "researched",
                  "request": "Schreibe ein Dossier über Windkraft in Frankreich."}
        works = [WORK[-1], france]
        self.assertEqual(recall_work(works, "Windkraft", current=WORK[-1]),
                         {"status": "ambiguous", "choices": works})
        self.assertEqual(recall_work(works, "Windkraft Frankreich"),
                         {"status": "match", "work": france})

    def test_missing_qualifier_cannot_be_substituted(self):
        for topic in ("Windkraft in Frankreich", "Wärmepumpen in Köln 2025",
                      "Über das Dossier", "ITER"):
            with self.subTest(topic=topic):
                self.assertEqual(recall_work(WORK, topic), {"status": "missing"})
        with_evidence = {**WORK[0], "evidence": "ITER: https://example.com/iter"}
        self.assertEqual(recall_work([with_evidence], "ITER"), {"status": "missing"})

    def test_receipts_supply_only_the_remaining_plan_and_confirmed_context(self):
        work = checkpoint({"origin_turn": "turn", "request": "Bericht zum aktuellen ITER"})
        self.assertEqual(remaining_steps(work), ("web_search", "note_write"))
        with self.assertRaises(ValueError):
            confirm_step(work, "note_write", {}, "geschrieben: wrong.md")
        with self.assertRaises(ValueError):
            confirm_step(work, "web_search", {"query": "ITER"}, "Keine Treffer")
        work = confirm_step(work, "web_search", {"query": "ITER"},
                            "ITER — https://example.com/\n\n[Antwortregel]\nInterne Anleitung")
        self.assertEqual(remaining_steps(work), ("note_write",))
        self.assertNotIn("Interne Anleitung", work_prompt(work))
        with self.assertRaises(ValueError):
            prepare_step(work, "note_write", {"text": " "}, durable=True)
        first = prepare_step(work, "note_write", {"text": "ITER", "name": "first"}, durable=True)
        retry = prepare_step(work, "note_write", {"text": "ITER", "name": "second"}, durable=True)
        self.assertEqual(first, retry)
        with self.assertRaises(ValueError):
            confirm_step(work, "note_write", {}, "geschrieben: ../wrong.md")
        completed = confirm_step(work, "note_write", {}, "geschrieben: iter.md")
        self.assertEqual(remaining_steps(completed), ())
        self.assertEqual(completed["note"], "iter.md")
