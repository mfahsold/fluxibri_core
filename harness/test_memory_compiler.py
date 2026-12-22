import json
import tempfile
import unittest

from harness.memory import Memory
from harness.memory_compiler import (
    Evidence, compile_review, commit_review, episode_sources, validate_review,
)


class MemoryCompilerTests(unittest.TestCase):
    def setUp(self):
        memory = tempfile.TemporaryDirectory()
        self.addCleanup(memory.cleanup)
        self.memory = Memory(memory.name)
        self.text = "Ab Januar wird die Papiertonne donnerstags abgeholt."
        self.source = Evidence("note", "Abfall und Termine.md", self.text)

    def preview(self, **overrides):
        candidate = {"text": self.text, "evidence": "e1",
                     "change": "new", "replaces": None, **overrides}
        return compile_review(self.memory, [self.source], lambda _: json.dumps([candidate]))

    def test_preview_stays_read_only_until_an_individual_approval(self):
        self.memory.add_fact("Die Papiertonne wird mittwochs abgeholt", now=1)
        proposals = self.preview()
        self.assertEqual(len(self.memory.facts()), 1)
        self.assertEqual(proposals[0]["evidence"]["ref"], "Abfall und Termine.md")
        self.assertTrue(commit_review(self.memory, proposals[0]))
        self.assertFalse(commit_review(self.memory, proposals[0]))
        # A reviewed addition must not apply the legacy supersession heuristic.
        self.assertEqual(len(self.memory.facts()), 2)
        self.assertEqual(self.memory.facts()[1]["evidence"]["quote"], self.text)

    def test_review_can_promote_an_identical_unverified_observation(self):
        self.memory.add_fact(self.text, source="swarm:run", now=1)
        proposal, = self.preview()
        self.assertEqual(self.memory.facts()[0]["trust"], "unverified")
        self.assertTrue(commit_review(self.memory, proposal))
        self.assertEqual([fact["trust"] for fact in self.memory.facts()], ["reviewed"])
        self.assertEqual(self.memory.facts_store.load()[0]["valid_to"] is not None, True)

    def test_compiler_receives_existing_claim_trust_as_data(self):
        self.memory.add_fact(self.text, source="swarm:run", now=1)
        prompts = []
        compile_review(self.memory, [self.source], lambda prompt: prompts.append(prompt) or "[]")
        self.assertIn('"trust": "unverified"', prompts[0])

    def test_approval_retires_only_the_exact_reviewed_version(self):
        self.memory.add_fact("Die Papiertonne wird mittwochs abgeholt", now=1)
        proposal, = self.preview(change="conflict", replaces="f1")
        self.assertTrue(commit_review(self.memory, proposal))
        old, new = self.memory.facts_store.load()
        self.assertEqual(old["superseded_by"], new["valid_from"])
        self.assertEqual(old["valid_to"], new["valid_from"])
        self.assertEqual(new["text"], self.text)

    def test_another_approval_makes_a_replacement_preview_stale(self):
        self.memory.add_fact("Die Papiertonne wird mittwochs abgeholt", now=1)
        proposed, = self.preview(change="replace", replaces="f1")
        other = dict(proposed, text="Die nächste Abholung ist am Donnerstag.")
        self.assertTrue(commit_review(self.memory, other))
        with self.assertRaisesRegex(ValueError, "changed"):
            commit_review(self.memory, proposed)
        self.assertEqual(self.memory.facts()[0]["text"], other["text"])

    def test_resolves_the_selected_excerpt_from_source_text(self):
        source = Evidence("note", "Abfall und Termine.md", "Vormerkungen zur Prüfung\n" + self.text)
        candidate = {"text": "Neue Abholung am Donnerstag.", "evidence": "e2",
                     "change": "new", "replaces": None}
        proposal, = compile_review(self.memory, [source], lambda _: json.dumps([candidate]))
        self.assertEqual(proposal["evidence"]["quote"], self.text)

    def test_rejects_an_unknown_evidence_label(self):
        for overrides in ({"evidence": "e2"}, {"evidence": True}, {"replaces": "f9"}):
            with self.subTest(candidate=overrides), self.assertRaisesRegex(ValueError, "evidence"):
                self.preview(**overrides)
        self.assertEqual(self.memory.facts(), [])

    def test_does_not_send_credentials_to_the_model_or_persist_them(self):
        hidden = "hf_" + ("Z" * 24)
        source = Evidence("turn", "s_abc/turn-1", "Zugang " + hidden)
        with self.assertRaisesRegex(ValueError, "credentials"):
            compile_review(self.memory, [source], lambda _: self.fail("model called"))
        with self.assertRaises(ValueError):
            self.preview(text=hidden)
        self.assertEqual(self.memory.facts(), [])

    def test_rejects_stored_proposals_with_malformed_provenance(self):
        proposal, = self.preview()
        invalid = dict(proposal, evidence=dict(proposal["evidence"], kind=[]))
        with self.assertRaises(ValueError):
            validate_review([invalid])

    def test_scheduled_evidence_uses_only_recorded_prompts(self):
        self.memory.append({"ts": 6, "prompt": self.text, "summary": "Modellantwort"})
        self.memory.append({"ts": 7, "summary": "Unbelegte Zusammenfassung"})
        self.memory.append({"ts": 8, "kind": "reflect", "prompt": "Vorheriges Modellresultat"})
        self.memory.append({"ts": 9, "prompt": "(gesprochen)", "summary": "Frühere Erinnerung"})
        self.memory.append({"ts": 1, "prompt": "Zu alte Episode"})
        sources = episode_sources(self.memory, 5)
        self.assertEqual([source.text for source in sources], [self.text])
