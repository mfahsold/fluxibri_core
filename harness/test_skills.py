"""The skill library: standard format, harness-side selection."""

from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri import skills  # noqa: E402
from fluxibri.task_profile import required_tier  # noqa: E402


def write(root, name, description="Nutze das.", body="Tun."):
    directory = Path(root) / name
    directory.mkdir(parents=True)
    (directory / "SKILL.md").write_text(
        "---\nname: %s\ndescription: %s\n---\n\n%s\n" % (name, description, body),
        encoding="utf-8")


class SkillsTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)

    def test_discovery_reads_the_standard_frontmatter(self):
        write(self.root, "alpha", "Erster Skill.", "Alpha-Body.")
        catalog = skills.discover(self.root)
        self.assertEqual(sorted(catalog), ["alpha"])
        self.assertEqual(catalog["alpha"].body, "Alpha-Body.")

    def test_a_skill_without_a_description_is_not_advertised(self):
        write(self.root, "broken", "", "Body.")
        self.assertEqual(skills.discover(self.root), {})

    def test_selection_follows_tier_search_and_wiki_intent(self):
        requirement = required_tier("Dossier über Fusion")
        self.assertIn("dossier-note",
                      skills.choose("Dossier über Fusion", requirement))
        self.assertIn("household-research",
                      skills.choose("Suche das Wetter", required_tier("x"),
                                    "web_search"))
        self.assertIn("llm-wiki",
                      skills.choose("Pflege meine Wissensbasis", required_tier("x")))
        self.assertEqual(skills.choose("Hallo", required_tier("Hallo")), ())

    def test_selection_is_deduplicated_and_capped(self):
        text = "Dossier über Fusion, suche Quellen, pflege das Wiki"
        chosen = skills.choose(text, required_tier(text))
        self.assertEqual(len(chosen), 2)
        self.assertEqual(len(set(chosen)), 2)

    def test_large_code_request_does_not_load_dossier_instructions(self):
        text = "Schreib mir ein OpenSCAD-Modell für eine Wand-Montageplatte."
        requirement = required_tier(text)
        self.assertEqual(requirement.tier, "large")
        self.assertEqual(skills.choose(text, requirement), ())

    def test_research_skill_follows_the_tool_plan_even_for_current_preferences(self):
        question = "Was ist dein aktuelles Lieblingsrezept?"
        self.assertEqual(skills.choose(question, required_tier(question)), ())
        question = "Was ist dein Lieblingsrezept basierend auf deiner Recherche?"
        self.assertIn("household-research",
                      skills.choose(question, required_tier(question), "web_search"))

    def test_for_turn_loads_only_existing_bodies(self):
        write(self.root, "dossier-note", "Dossier.", "Dossier-Body.")
        loaded = skills.for_turn("Dossier über Fusion",
                                 required_tier("Dossier über Fusion"),
                                 root=self.root)
        self.assertEqual(loaded.names, ("dossier-note",))
        self.assertEqual(loaded.text, "Dossier-Body.")

    def test_a_missing_library_is_empty_not_fatal(self):
        self.assertEqual(
            skills.for_turn("Dossier", required_tier("Dossier"),
                            root=self.root / "missing"),
            skills.Loaded())

    def test_the_shipped_library_parses(self):
        catalog = skills.discover()
        self.assertEqual(sorted(catalog),
                         ["dossier-note", "household-research", "llm-wiki"])
        for skill in catalog.values():
            self.assertTrue(skill.description)
            self.assertTrue(skill.body)


if __name__ == "__main__":
    unittest.main()
