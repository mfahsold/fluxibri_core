from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri.tools import (  # noqa: E402
    FLUXIBRI_TOOL_NAMES, TOOL_SCHEMAS, FluxibriToolbox, load_tool_specs,
    safe_note_name,
)


class CatalogTest(unittest.TestCase):
    def test_specs_and_openai_schemas_come_from_one_file(self):
        specs = load_tool_specs()
        self.assertEqual(tuple(spec["name"] for spec in specs), FLUXIBRI_TOOL_NAMES)
        self.assertEqual([item["function"]["name"] for item in TOOL_SCHEMAS],
                         [spec["name"] for spec in specs])

    def test_every_spec_has_parameters(self):
        for spec in load_tool_specs():
            self.assertEqual(spec["parameters"].get("type"), "object", spec["name"])

    def test_every_tool_is_declared_read_only_or_repeat_safe(self):
        # A resumed session can replay the last tool call; a new tool must
        # say which side it is on instead of inheriting "probably fine".
        from fluxibri.tools import READ_ONLY_TOOLS, REPEAT_SAFE_TOOLS
        self.assertEqual(set(FLUXIBRI_TOOL_NAMES),
                         READ_ONLY_TOOLS | REPEAT_SAFE_TOOLS)
        self.assertEqual(READ_ONLY_TOOLS & REPEAT_SAFE_TOOLS, set())


class ToolboxTest(unittest.TestCase):
    def setUp(self):
        self.root = Path(tempfile.mkdtemp(prefix="fluxibri-tools-test-"))
        self.addCleanup(lambda: __import__("shutil").rmtree(self.root, ignore_errors=True))
        self.toolbox = FluxibriToolbox(notes_dir=str(self.root / "notes"))

    def test_note_round_trip_stays_inside_the_sandbox(self):
        written = self.toolbox.run_tool(
            "note_write", {"name": "../../Einkauf", "text": "Milch"})
        self.assertTrue(written.startswith("geschrieben: einkauf"))
        self.assertEqual(self.toolbox.run_tool("note_read", {"name": "einkauf"}), "Milch")
        self.assertTrue((self.root / "notes" / "einkauf.md").is_file())

    def test_unknown_tool_is_text_not_an_exception(self):
        self.assertEqual(self.toolbox.run_tool("shell", {}), "unbekanntes werkzeug: shell")

    def test_note_write_repeated_is_the_same_note(self):
        self.toolbox.run_tool("note_write", {"name": "plan", "text": "A"})
        self.toolbox.run_tool("note_write", {"name": "plan", "text": "A"})
        self.assertEqual(self.toolbox.run_tool("note_read", {"name": "plan"}), "A")

    def test_memory_save_repeated_leaves_one_live_fact(self):
        from memory import Memory
        store = Memory(str(self.root / "memory"))
        toolbox = FluxibriToolbox(memory=store)
        toolbox.run_tool("memory_save", {"text": "Der Hafen ist offen"})
        toolbox.run_tool("memory_save", {"text": "Der Hafen ist offen"})
        self.assertEqual(len(store.facts()), 1)

    def test_current_time_names_the_weekday(self):
        answer = self.toolbox.run_tool("current_time", {})
        self.assertTrue(any(day in answer for day in
                            ("Montag", "Dienstag", "Mittwoch", "Donnerstag",
                             "Freitag", "Samstag", "Sonntag")))

    def test_power_status_reads_the_gate(self):
        calls = []

        def fake_json(url, timeout):
            calls.append((url, timeout))
            return {"mode": "off",
                    "signals": {"pv_w": 4200, "load_w": 900, "battery_soc": 55},
                    "decision": {"allowed": True, "tier": "large",
                                 "model": "mlx-community/gemma-4-12B-it-4bit",
                                 "surplus_w": 3300, "reason": "powergate off"}}

        toolbox = FluxibriToolbox(gate_url="http://127.0.0.1:8091",
                                  get_json_fn=fake_json)
        answer = toolbox.run_tool("power_status", {})
        self.assertEqual(calls, [("http://127.0.0.1:8091/power", 8.0)])
        self.assertIn("Akku: 55 %", answer)
        self.assertIn("Testmodus: AKTIV", answer)

    def test_power_status_without_a_gate_says_so(self):
        self.assertEqual(FluxibriToolbox().run_tool("power_status", {}),
                         "kein Gate konfiguriert (GATE_URL leer)")

    def test_memory_tools_use_the_shared_store(self):
        class Memory:
            def __init__(self):
                self.facts = []

            def add_fact(self, text, source=""):
                self.facts.append((text, source))

            def recall(self, query, k=4, max_tokens=400):
                return [{"text": text} for text, _ in self.facts if query in text]

        memory = Memory()
        toolbox = FluxibriToolbox(memory=memory)
        self.assertEqual(toolbox.run_tool("memory_save", {"text": "Tomaten sind rot"}),
                         "gemerkt")
        self.assertEqual(memory.facts, [("Tomaten sind rot", "ask")])
        self.assertEqual(toolbox.run_tool("memory_search", {"query": "Tomaten"}),
                         "Tomaten sind rot")

    def test_grounding_rule_is_opt_in(self):
        toolbox = FluxibriToolbox(grounded_web=False)
        self.assertNotIn("[Antwortregel]", toolbox.run_tool("current_time", {}))


class NoteNameTest(unittest.TestCase):
    def test_names_are_flat_and_end_in_md(self):
        self.assertEqual(safe_note_name("../../Einkauf Liste"), "einkauf-liste.md")
        self.assertEqual(safe_note_name(""), "notiz.md")


if __name__ == "__main__":
    unittest.main()
