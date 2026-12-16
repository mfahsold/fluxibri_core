"""The skill library: standard format, harness-side selection."""

import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest import mock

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

    def test_operator_overrides_merge_with_shipped_skills(self):
        user = self.root / ".fluxibri" / "skills"
        override = self.root / "experiment"
        write(user, "dossier-note", body="Operator Dossier.")
        write(user, "household-research", body="Operator research.")
        write(user, "unrelated-skill", body="Other guidance.")
        write(override, "household-research", body="Test research.")

        with mock.patch.object(Path, "home", return_value=self.root), \
                mock.patch.dict(os.environ, {"FLUXIBRI_SKILLS_DIR": str(override)}):
            dossier = skills.for_turn("Dossier über Fusion", required_tier("Dossier über Fusion"))
            research = skills.for_turn("Suche Quellen", required_tier("Suche Quellen"), "web_search")
            wiki = skills.for_turn("Pflege meine Wissensbasis")
            unrelated = skills.for_turn("unrelated-skill")

        self.assertEqual(dossier, skills.Loaded(("dossier-note",), "Operator Dossier."))
        self.assertEqual(research, skills.Loaded(("household-research",), "Test research."))
        self.assertEqual(wiki.names, ("llm-wiki",))
        self.assertEqual(unrelated, skills.Loaded())

    def test_invalid_or_oversized_overrides_do_not_displace_the_shipped_skill(self):
        user = self.root / ".fluxibri" / "skills"
        override = user / "dossier-note" / "SKILL.md"
        write(user, "dossier-note", body="x" * (skills.MAX_SKILL_FILE_BYTES + 1))
        shipped = skills.discover(skills.ROOT)["dossier-note"].body
        question = "Dossier über Fusion"

        with mock.patch.object(Path, "home", return_value=self.root), \
                mock.patch.dict(os.environ, {"FLUXIBRI_SKILLS_DIR": ""}):
            self.assertEqual(skills.for_turn(question, required_tier(question)).text, shipped)
            override.write_bytes(b"\xff invalid UTF-8")
            self.assertEqual(skills.for_turn(question, required_tier(question)).text, shipped)

    def test_discovery_skips_linked_subdirectories_and_skill_files(self):
        local = self.root / "local"
        outside = self.root / "shared"
        write(outside, "external")
        (local / "linked-file").mkdir(parents=True)
        (local / "linked-file" / "SKILL.md").symlink_to(outside / "external" / "SKILL.md")
        (local / "linked-directory").symlink_to(outside / "external", target_is_directory=True)
        (local / "cycle").symlink_to(local, target_is_directory=True)
        self.assertEqual(skills.discover(local), {})

    def test_a_turn_without_a_selected_skill_never_scans_the_library(self):
        with mock.patch.object(skills, "discover") as discover:
            self.assertEqual(skills.for_turn("Hallo"), skills.Loaded())
        discover.assert_not_called()

    def test_the_shipped_library_parses(self):
        catalog = skills.discover(skills.ROOT)
        self.assertEqual(sorted(catalog),
                         ["dossier-note", "household-research", "llm-wiki"])
        for skill in catalog.values():
            self.assertTrue(skill.description)
            self.assertTrue(skill.body)


if __name__ == "__main__":
    unittest.main()
