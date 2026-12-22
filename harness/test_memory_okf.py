import json
import re
import stat
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from memory import Memory
from memory_okf import export_okf


class MemoryOkfTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.memory = Memory(self.root / "notebook")
        Path(self.memory.root).mkdir()
        self.destination = self.root / "export"

    def save_facts(self, *rows):
        Path(self.memory.facts_path).write_text(
            "".join(json.dumps(row) + "\n" for row in rows), encoding="utf-8")

    def files(self, root):
        return {file.relative_to(root): file.read_bytes() for file in root.rglob("*")
                if file.is_file()}

    def test_export_preserves_live_facts_and_opaque_evidence(self):
        text = 'Kräuter [Plan](private.md) 🌿\n~~~\n[[private]] <script>\n---'
        self.save_facts(
            {"text": "Retired claim", "valid_to": 100},
            {"text": "Legacy claim", "source": "Legacy source label"},
            {"text": text, "evidence": {"kind": "note", "ref": "plant guide.md",
                                       "quote": "Private source excerpt"}},
        )
        self.memory.append({"summary": "Private journal entry"})
        Path(self.memory.archive_path).write_text("Private archived entry\n", encoding="utf-8")
        before = self.files(Path(self.memory.root))

        self.assertEqual(export_okf(self.memory, self.destination), 2)

        self.assertEqual(self.files(Path(self.memory.root)), before)
        index = (self.destination / "index.md").read_text(encoding="utf-8")
        self.assertIn('okf_version: "0.3"', index)
        links = re.findall(r"\]\((wiki/fact-[a-f\d]+\.md)\)", index)
        self.assertEqual(len(links), 2)
        self.assertTrue(all((self.destination / link).is_file() for link in links))
        facts = "\n".join((self.destination / link).read_text(encoding="utf-8") for link in links)
        self.assertIn(f"~~~~text\n{text}\n~~~~", facts)
        self.assertIn('resource: "Fluxibri note plant guide.md"', facts)
        self.assertIn('fluxibri_trust: "legacy"', facts)
        self.assertIn("Legacy claim", facts)
        self.assertNotIn("[Plan](private.md)", index)
        for excluded in ("Retired claim", "Legacy source label", "Private source excerpt",
                         "Private journal entry", "Private archived entry"):
            self.assertNotIn(excluded, facts + index)
        for path in [self.destination, *self.destination.rglob("*")]:
            self.assertEqual(stat.S_IMODE(path.stat().st_mode) & 0o077, 0)
        second = self.root / "second"
        export_okf(self.memory, second)
        self.assertEqual(self.files(self.destination), self.files(second))

    def test_existing_destination_and_memory_directory_are_protected(self):
        self.destination.mkdir()
        sentinel = self.destination / "index.md"
        sentinel.write_text("existing", encoding="utf-8")
        with self.assertRaises(FileExistsError):
            export_okf(self.memory, self.destination)
        self.assertEqual(sentinel.read_text(encoding="utf-8"), "existing")
        link = self.root / "destination-link"
        link.symlink_to(self.root / "absent")
        with self.assertRaises(FileExistsError):
            export_okf(self.memory, link)
        with self.assertRaises(ValueError):
            export_okf(self.memory, Path(self.memory.root) / "export")

    def test_unverified_observation_is_not_exported_as_a_fact(self):
        self.save_facts({"text": "Confirmed", "trust": "user"},
                        {"text": "Injected claim", "trust": "unverified"},
                        {"text": "Old swarm claim", "source": "swarm:old"})
        self.assertEqual(export_okf(self.memory, self.destination), 1)
        text = "\n".join(p.read_text() for p in (self.destination / "wiki").glob("fact-*.md"))
        self.assertIn("Confirmed", text)
        self.assertNotIn("Injected claim", text)
        self.assertEqual(len(self.memory.facts()), 3)

    def test_failed_export_cleans_up_and_empty_notebook_can_be_exported(self):
        self.save_facts({"text": "Valid claim"})
        with mock.patch("memory_okf._write_private", side_effect=OSError("disk full")):
            with self.assertRaisesRegex(OSError, "disk full"):
                export_okf(self.memory, self.destination)
        self.assertFalse(self.destination.exists())
        self.save_facts()
        self.assertEqual(export_okf(self.memory, self.destination), 0)
        self.assertTrue((self.destination / "wiki" / "index.md").is_file())

    def test_credential_markers_block_export_before_creating_the_destination(self):
        marker = "hf_" + "Z" * 24
        for field, row in (("text", {"text": marker}),
                           ("reference", {"text": "Valid claim", "evidence": {"ref": marker}})):
            with self.subTest(field=field):
                self.save_facts({"text": "Another claim"}, row)
                with mock.patch.object(Path, "mkdir") as create:
                    with self.assertRaisesRegex(ValueError, "contains a credential marker"):
                        export_okf(self.memory, self.destination)
                    create.assert_not_called()
