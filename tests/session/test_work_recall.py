import unittest

from fluxibri.work_checkpoint import (FETCH_AND_WRITE, advance_work, checkpoint,
                                      confirm_dossier_text, confirm_step, dossier_limits,
                                      prepare_step, remaining_steps, work_prompt)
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
    def test_dossier_bounds_and_citations_follow_the_confirmed_source(self):
        self.assertEqual(dossier_limits("2.000–4,000 Wörter"), (15, 2000, 2700, "words"))
        with self.assertRaises(ValueError):
            dossier_limits("4.000 bis 2.000 Wörter")
        sections_16k, low_16k, high_16k, unit_16k = dossier_limits("16.000 Wörter")
        self.assertEqual((low_16k, high_16k, unit_16k), (16000, 17600, "words"))
        self.assertGreaterEqual(sections_16k, 16)
        with self.assertRaises(ValueError):
            dossier_limits("60.000 Wörter")

        work = checkpoint({"origin_turn": "turn", "request": "Bericht mit 500 bis 800 Wörtern",
                           "evidence": "Quelle: https://example.com/compost\nGelesener Beleg."},
                          "s_000000000001")
        outlined = confirm_dossier_text(work, '["Basis", "Praxis", "Grenzen", "Ergebnis"]')
        body = " ".join(f"Wort{index}" for index in range(130))
        with self.assertRaises(ValueError):
            confirm_dossier_text(outlined, body + " [Beleg](https://example.com/other).")
        accepted = confirm_dossier_text(
            outlined, body + " [Beleg](https://example.com/compost#soil).")
        self.assertEqual(len(accepted["dossier"]["sections"]), 1)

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
        for result in (
            "1. ITER — https://example.com/iter",
            "Suchtreffer (Seiten nicht gelesen):\n\nQuelle: https://example.com/\nVorschaubild.",
            "Quelle: https://example.com/",
            "Quelle: https://example.com/\nFehler: Quelle konnte nicht gelesen werden",
        ):
            with self.subTest(result=result), self.assertRaises(ValueError):
                confirm_step(work, "web_search", {"query": "ITER"}, result)
        work = confirm_step(work, "web_search", {"query": "ITER"},
                            "Quelle: https://example.com/\nITER ist ein Versuchskraftwerk."
                            "\n\nSuchtreffer (nicht verifiziert):\nEin weiterer Treffer."
                            "\n\n[Antwortregel]\nInterne Anleitung")
        self.assertEqual(remaining_steps(work), ("note_write",))
        prompt = work_prompt(work)
        self.assertIn("ITER ist ein Versuchskraftwerk.", prompt)
        self.assertNotIn("Interne Anleitung", prompt)
        self.assertNotIn("Ein weiterer Treffer.", prompt)
        with self.assertRaises(ValueError):
            prepare_step(work, "note_write", {"text": " "}, durable=True)
        first = prepare_step(work, "note_write", {"text": "ITER", "name": "first",
                                                  "operation": "append"}, durable=True)
        retry = prepare_step(work, "note_write", {"text": "ITER", "name": "second"}, durable=True)
        self.assertEqual(first, retry)
        self.assertEqual(first["operation"], "create")
        with self.assertRaises(ValueError):
            confirm_step(work, "note_write", first, "geschrieben: wrong.md")
        completed = confirm_step(work, "note_write", {"name": "iter"}, "geschrieben: iter.md")
        self.assertEqual(remaining_steps(completed), ())
        self.assertEqual(completed["note"], "iter.md")

    def test_explicit_fetch_pins_source_and_resumes_with_only_the_write(self):
        url = "https://stadt.example/Plan/Heute?query=Wert"
        request = f"Schreibe einen Bericht über den Plan anhand dieser Seite: {url}."
        owner = "s_000000000001"
        work = checkpoint({"origin_turn": "t1", "request": request, "steps": FETCH_AND_WRITE}, owner)
        self.assertEqual(remaining_steps(work), FETCH_AND_WRITE)
        supplied = {"url": "https://alternative.example/unpassend"}
        args = prepare_step(work, "web_fetch", supplied, durable=True)
        self.assertEqual(args, {"url": url})
        evidence = "Quelle: https://stadt.example/Plan/Aktuell\nDer Plan wurde veröffentlicht."
        with self.assertRaises(ValueError):
            confirm_step(work, "web_fetch", supplied, evidence)
        with self.assertRaises(ValueError):
            confirm_step(work, "web_fetch", args, "Quelle: " + url)
        fetched = confirm_step(work, "web_fetch", args, evidence)
        self.assertEqual(fetched["search_query"], url)
        with self.assertRaises(ValueError):
            advance_work(work, {**fetched, "search_query": supplied["url"]}, owner, "t1")
        fetched = advance_work(work, fetched, owner, "t1")
        recovered = checkpoint(fetched, owner)
        self.assertEqual(recovered["search_turn"], "t1")
        self.assertEqual(remaining_steps(recovered), ("note_write",))
        self.assertIn(evidence, work_prompt(recovered))
        self.assertIn("Der Seitenabruf ist abgeschlossen.", work_prompt(recovered))
        with self.assertRaises(ValueError):
            prepare_step(recovered, "web_fetch", args, durable=True)
        note = prepare_step(recovered, "note_write", {"text": "Der Plan."}, durable=True)
        completed = confirm_step(recovered, "note_write", note, "geschrieben: " + note["name"] + ".md")
        completed = advance_work(recovered, completed, "s_000000000002", "t2")
        self.assertEqual(remaining_steps(checkpoint(completed, owner)), ())
        self.assertEqual(completed["note_turn"], "t2")
