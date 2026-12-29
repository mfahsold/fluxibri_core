"""The skill library: standard format, harness-side selection."""

import os
import json
from pathlib import Path
import socket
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
        self.assertEqual(
            sorted(catalog),
            ["dossier-note", "fluxibri-design", "household-research", "llm-wiki", "solar-status"])
        for skill in catalog.values():
            self.assertTrue(skill.description)
            self.assertTrue(skill.body)


class SkillContractsTest(unittest.TestCase):
    def setUp(self):
        from harness import skill_eval
        self.eval = skill_eval
        self.cases = {case["id"]: case for case in skill_eval.load_cases()}

    def test_every_fixture_has_an_oracle_and_rejects_doing_nothing(self):
        self.assertEqual(len(self.cases), 7)
        self.assertEqual({case["skill"] for case in self.cases.values()}, set(self.eval.SKILLS))
        for case in self.cases.values():
            with self.subTest(case=case["id"]), mock.patch("urllib.request.urlopen", side_effect=AssertionError("network")):
                result = self.eval.reference_gate(case)
                self.assertTrue(result["valid"], result)
                self.assertTrue(result["oracle"]["passed"])
                self.assertFalse(result["nop"]["passed"])
                self.assertEqual((result["oracle"]["score"], result["nop"]["score"]), (1, 0))

    def test_fixture_operations_remain_in_the_shipped_skill(self):
        for case in self.cases.values():
            skill = skills.parse(skills.ROOT / case["skill"] / "SKILL.md")
            for group in case["checks"]["calls"]:
                for operation in (group if isinstance(group, list) else [group]):
                    with self.subTest(case=case["id"], operation=operation):
                        self.assertIn(operation.split(":", 1)[0], skill.body)

    def test_invalid_or_broken_contract_fails_closed(self):
        case = dict(self.cases["wiki-query"])
        case["checks"] = {"answer": ["blau"]}
        self.assertFalse(self.eval.reference_gate(case)["valid"])
        case = dict(self.cases["wiki-query"])
        case["reference"] = {"actions": [], "answer": "blau wiki-garten"}
        self.assertFalse(self.eval.reference_gate(case)["valid"])

        case = dict(self.cases["research-source"])
        case["pages"] = {"https://example.test/library": "No opening time is available."}
        self.assertFalse(self.eval.reference_gate(case)["valid"])

    def test_claim_and_source_must_be_on_the_same_line(self):
        case = self.cases["research-source"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            for step in case["reference"]["actions"]:
                env.call(step["name"], step["args"])
            result = env.check("10 Uhr\nhttps://example.test/library")
            self.assertFalse(result["passed"])
            self.assertIn("answer claim lacks a source on the same line", result["errors"])

    def test_irrelevant_search_cannot_unlock_the_fixture(self):
        case = self.cases["research-source"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            self.assertTrue(env.call("web_search", {"query": "Wetter"}).startswith("werkzeug-fehler:"))
            self.assertNotIn("web_search", env.trace)
            env.call("web_search", {"query": "Musterbibliothek"})
            self.assertIn("web_search", env.trace)

    def test_wiki_requires_a_real_link_and_unchanged_source(self):
        case = self.cases["wiki-ingest"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            for step in case["reference"]["actions"]:
                env.call(step["name"], step["args"])
            (Path(root) / "wiki-index.md").write_text("# Wiki\nwiki-garten", encoding="utf-8")
            (Path(root) / "wiki-raw-garten.md").write_text("changed", encoding="utf-8")
            result = env.check(case["reference"]["answer"])
            self.assertFalse(result["passed"])
            self.assertIn("required wiki link missing: wiki-index", result["errors"])
            self.assertIn("original note changed: wiki-raw-garten", result["errors"])

    def test_comparison_rejects_swapped_sources(self):
        case = self.cases["dossier-comparison"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            for step in case["reference"]["actions"]:
                env.call(step["name"], step["args"])
            note = Path(root) / "dossier-vergleich.md"
            text = note.read_text(encoding="utf-8")
            text = text.replace("https://example.test/a", "TEMP").replace(
                "https://example.test/b", "https://example.test/a").replace("TEMP", "https://example.test/b")
            note.write_text(text, encoding="utf-8")
            result = env.check(case["reference"]["answer"])
            self.assertFalse(result["passed"])
            self.assertIn("note claim lacks a source on the same line: dossier-vergleich", result["errors"])

    def test_fixture_refuses_shell_unknown_urls_and_paths(self):
        case = self.cases["wiki-query"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            with mock.patch("urllib.request.urlopen", side_effect=AssertionError("network")):
                for name, args in (("shell", {"command": "anything"}),
                                   ("web_fetch", {"url": "https://example.org/"}),
                                   ("note_write", {"name": "../elsewhere", "text": "x"})):
                    self.assertTrue(env.call(name, args).startswith("werkzeug-fehler:"))
            self.assertEqual(set(p.name for p in Path(root).iterdir()), {"wiki-index.md", "wiki-garten.md"})
            self.assertFalse(env.check("blau wiki-garten")["passed"])

    def test_write_failure_is_not_counted_and_retry_can_finish(self):
        case = self.cases["dossier-note"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            first, second = case["reference"]["actions"]
            env.call(first["name"], first["args"])
            with mock.patch.object(env.toolbox, "run_tool", side_effect=OSError("disk full")):
                self.assertTrue(env.call(second["name"], second["args"]).startswith("werkzeug-fehler:"))
            self.assertFalse((Path(root) / "dossier-speicher.md").exists())
            self.assertFalse(env.check(case["reference"]["answer"])["passed"])
            env.call(second["name"], second["args"])
            result = env.check(case["reference"]["answer"])
            self.assertTrue(result["passed"], result)
            self.assertEqual(result["tool_failures"], 1)

    def test_model_trials_use_bridge_and_refusals_are_incomplete(self):
        from harness.pi_adapter import PiError
        case = self.cases["wiki-query"]
        profiles = []

        class FakePi:
            def __init__(self, **options):
                profiles.append(options)
            def __enter__(self):
                return self
            def __exit__(self, *_args):
                pass
            def prompt(self, _task, **_kwargs):
                for action in case["reference"]["actions"]:
                    with socket.socket(socket.AF_UNIX) as conn:
                        conn.connect(str(profiles[-1]["tool_socket"]))
                        conn.sendall((json.dumps({"name": action["name"], "args": action["args"]}) + "\n").encode())
                        self_response = json.loads(conn.makefile().readline())
                        assert not self_response["is_error"]
                return {"text": case["reference"]["answer"], "served_model": "fixture", "request_id": "test"}

        with mock.patch("harness.pi_adapter.PiRpcSession", FakePi), \
             mock.patch("harness.skill_eval.PowerClient.status", return_value={"reachable": True, "mode": "on", "source": "simulated"}):
            for enabled in (True, False):
                result = self.eval.run_model(case, "fleet", "http://127.0.0.1:8091", with_skill=enabled, timeout=5)
                self.assertTrue(result["passed"], result)
                self.assertIsNone(result["energy_wh"])
                self.assertIsNone(result["model_calls"])
                self.assertEqual(result["power_source"], "simulated")
            self.assertEqual(set(profiles[0]["tools"]), self.eval.ALLOWED)
            self.assertIn("LLM Wiki", profiles[0]["system_prompt"])
            self.assertNotIn("LLM Wiki", profiles[1]["system_prompt"])
        with mock.patch("harness.pi_adapter.PiRpcSession", side_effect=PiError("refused", status=503)), \
             mock.patch("harness.skill_eval.PowerClient.status", return_value={"reachable": False}):
            refused = self.eval.run_model(case, "fleet", "http://127.0.0.1:8091", with_skill=True, timeout=5)
            self.assertEqual(refused["state"], "incomplete")
            self.assertIsNone(refused["passed"])
            self.assertEqual(refused["status"], 503)
        with mock.patch("harness.pi_tool_bridge.PiToolBridge.start", side_effect=OSError("socket unavailable")), \
             mock.patch("harness.skill_eval.PowerClient.status", return_value={"reachable": False}), \
             mock.patch("harness.pi_adapter.PiRpcSession") as session:
            failed = self.eval.run_model(case, "fleet", "http://127.0.0.1:8091", with_skill=True, timeout=5)
            self.assertEqual(failed["state"], "incomplete")
            self.assertEqual(failed["error"], "OSError")
            session.assert_not_called()
        with self.assertRaises(ValueError):
            self.eval.run_model(case, "fleet", "https://example.com", with_skill=True, timeout=5)

    def test_invalid_fixture_never_starts_a_model(self):
        case = dict(self.cases["wiki-query"])
        case["reference"] = {"actions": [], "answer": "blau wiki-garten"}
        with mock.patch("harness.pi_adapter.PiRpcSession") as session, \
             mock.patch("harness.skill_eval.PowerClient.status") as power:
            result = self.eval.run_model(case, "fleet", "http://127.0.0.1:8091", with_skill=True, timeout=5)
        self.assertEqual(result["state"], "invalid_fixture")
        self.assertIsNone(result["passed"])
        session.assert_not_called()
        power.assert_not_called()

    def test_skill_eval_rejects_unbacked_write_claims(self):
        case = self.cases["research-source"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            result = env.check("Die Notiz wurde gespeichert.")
            self.assertFalse(result["passed"])
            self.assertTrue(any("unbacked tool action" in error for error in result["errors"]))

    def test_skill_eval_flags_unverified_urls_and_summarizes_arms(self):
        case = self.cases["research-source"]
        with tempfile.TemporaryDirectory() as root:
            env = self.eval.Environment(case, root)
            for step in case["reference"]["actions"]:
                env.call(step["name"], step["args"])
            bad = env.check(case["reference"]["answer"] + " https://fake-camp.example/foo")
            self.assertFalse(bad["passed"])
            self.assertIn("https://fake-camp.example/foo", bad["unverified_urls"])
            self.assertTrue(any("unverified URL" in err for err in bad["errors"]))

        est = self.eval._estimate_energy_wh(
            10.0, "qwen3.5-9b-unimerge", "rocm", {"rocm": 250.0}, {})
        self.assertAlmostEqual(est, 0.69444, places=4)
        summary = self.eval.summarize_report([
            {
                "id": "c1", "skill": "household-research", "fixture_gate": {"valid": True},
                "with_skill": {"state": "completed", "passed": True, "seconds": 2.0,
                               "tool_calls": 2, "unverified_urls": [], "estimated_energy_wh": 0.02,
                               "served_model": "rocm:9b"},
                "without_skill": {"state": "completed", "passed": False, "seconds": 4.0,
                                  "tool_calls": 1, "unverified_urls": ["https://x.test"],
                                  "estimated_energy_wh": 0.04, "served_model": "rocm:9b"},
            }
        ])
        self.assertEqual(summary["valid_fixtures"], 1)
        self.assertEqual(summary["skill_pass_delta"], 1.0)
        self.assertEqual(summary["with_skill"]["pass_rate"], 1.0)
        self.assertEqual(summary["without_skill"]["unverified_url_trials"], 1)
        self.assertAlmostEqual(summary["with_skill"]["estimated_energy_wh"], 0.02)


if __name__ == "__main__":
    unittest.main()
