"""Tests for the topic-index 1-hop recall in harness.memory."""

import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

from memory import Memory
from memory_recall import expand_query


class TopicIndexTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.mkdtemp()
        self.m = Memory(self.dir)

    def test_topic_index_builds_from_live_facts(self):
        """The index includes terms from live facts only."""
        self.m.add_fact("Kaffee steht im Schrank", now=1.0)
        self.m.add_fact("Batterie ist geladen", now=2.0)
        idx = self.m._topic_index(self.m._load_facts(), 9999999999.0)
        # Both facts contribute their terms
        self.assertIn("kaffee", idx)
        self.assertIn("schrank", idx)
        self.assertIn("batterie", idx)

    def test_topic_index_skips_retired_facts(self):
        """Retired facts do not appear in the index."""
        # Force a retirement by adding a fact that supersedes the old one
        self.m.add_fact("Der Hafen ist offen", now=1.0)
        self.m.add_fact("Der Hafen ist jetzt geschlossen", now=2.0)  # same topic, different state
        idx = self.m._topic_index(self.m._load_facts(), 9999999999.0)
        # The old fact is retired, so 'offen' should not be in the index
        # (the new fact says 'geschlossen')
        self.assertNotIn("offen", idx)
        self.assertIn("geschlossen", idx)

    def test_topic_index_includes_journal_episodes(self):
        """Journal episodes contribute to the topic index."""
        self.m.append({"summary": "Antwort mit UniqueEpisodeTerm"})
        idx = self.m._topic_index(self.m._load_facts(), 9999999999.0)
        self.assertIn("uniqueepisodeterm", idx)

    def test_one_hop_expansion_finds_shared_context(self):
        """One-hop expansion pulls in facts that share a term with the query."""
        self.m.add_fact("Kaffee steht im linken Schrank", now=1.0)
        self.m.add_fact("Der Espresso ist im gleichen Schrank", now=2.0)

        # Direct query finds only the coffee fact
        direct = self.m.search("Kaffee", k=1, max_tokens=100)
        self.assertEqual(len(direct), 1)
        self.assertIn("Kaffee", direct[0])

        # One-hop expansion via 'schrank' finds the espresso fact too
        idx = self.m._topic_index(self.m._load_facts(), 9999999999.0)
        expanded = expand_query("Kaffee Schrank", idx)
        hits = self.m.search(expanded, k=2, max_tokens=200)
        self.assertEqual(len(hits), 2)
        self.assertTrue(any("Espresso" in h for h in hits))

    def test_expand_query_does_not_recurse(self):
        """One-hop expansion does not pull in second-order neighbors."""
        self.m.add_fact("Alpha steht bei Bravo", now=1.0)
        self.m.add_fact("Bravo steht bei Charlie", now=2.0)

        idx = self.m._topic_index(self.m._load_facts(), 9999999999.0)
        expanded = expand_query("Alpha", idx)

        # 'alpha' neighbors include 'bravo'
        self.assertIn("bravo", expanded.split())
        # But 'charlie' is only a neighbor of 'bravo', not of 'alpha', so it should not appear
        self.assertNotIn("charlie", expanded.split())

    def test_expand_query_is_deterministic(self):
        """The expanded query is deterministic for the same index."""
        self.m.add_fact("Wort eins und zwei", now=1.0)
        idx = self.m._topic_index(self.m._load_facts(), 9999999999.0)
        first = expand_query("eins", idx)
        second = expand_query("eins", idx)
        self.assertEqual(first, second)

    def test_expand_query_with_hops_zero_is_identity(self):
        """hops=0 returns the query unchanged."""
        self.m.add_fact("Test Fakt", now=1.0)
        idx = self.m._topic_index(self.m._load_facts(), 9999999999.0)
        self.assertEqual(expand_query("test", idx, hops=0), "test")

    def test_search_evidence_respects_budget_after_expansion(self):
        """The budget is never exceeded even after one-hop expansion."""
        for i in range(10):
            self.m.add_fact(f"Fakt {i} über Thema", now=i + 1.0)
        # A query that matches many facts, but with a tight budget
        hits = self.m.search("Thema", k=5, max_tokens=80)
        total_chars = sum(len(h) for h in hits)
        # 80 tokens ≈ 320 chars (CHARS_PER_TOKEN is 4), allow some slack for headings
        self.assertLess(total_chars, 400)


if __name__ == "__main__":
    unittest.main()