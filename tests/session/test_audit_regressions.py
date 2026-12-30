"""Focused regression tests for P0/P1 audit fixes across workers, scripts, and core."""

from __future__ import annotations

import importlib.util
import io
import json
from pathlib import Path
import subprocess
import sys
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]


class AuditRegressionsTest(unittest.TestCase):
    def test_worker_discovery_exits_cleanly_without_name_error(self):
        script = ROOT / "workers" / "discovery.py"
        res = subprocess.run(
            [sys.executable, str(script)],
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        )
        self.assertEqual(res.returncode, 1)
        self.assertNotIn("NameError", res.stderr)
        self.assertIn("--subnet", res.stdout)

    def test_measure_gate_parses_urls_and_handles_missing_rss(self):
        spec = importlib.util.spec_from_file_location(
            "measure_gate_test_mod", ROOT / "scripts" / "measure_gate.py"
        )
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)

        self.assertEqual(
            mod.parse_target("http://192.0.2.10:8091/"),
            ("http", "192.0.2.10", 8091, ""),
        )
        self.assertEqual(
            mod.parse_target("https://example.test/api/"),
            ("https", "example.test", 443, "/api"),
        )
        self.assertEqual(
            mod.format_summary(None, None, "http://127.0.0.1:8091"),
            "pid=None rss=n/a url=http://127.0.0.1:8091",
        )
        self.assertEqual(
            mod.format_summary(42, 6.25, "http://127.0.0.1:8091"),
            "pid=42 rss=6.2MB url=http://127.0.0.1:8091",
        )

    def test_work_checkpoint_source_address_accepts_german_and_english_headers(self):
        from fluxibri.work_checkpoint import _source_address

        self.assertEqual(
            _source_address("Quelle: https://example.org/de\nBody text."),
            "https://example.org/de",
        )
        self.assertEqual(
            _source_address("Source: https://example.org/en\nBody text."),
            "https://example.org/en",
        )

    def test_skill_eval_detects_english_and_german_tool_errors(self):
        import tempfile
        from harness import skill_eval

        case = {
            "id": "t1",
            "skill": "household-research",
            "task": "Check note",
            "notes": {},
            "pages": {},
            "checks": {},
        }
        with tempfile.TemporaryDirectory() as tmp:
            env = skill_eval.Environment(case, tmp)
            with mock.patch.object(env.toolbox, "run_tool", return_value="tool-error: boom"):
                env.call("note_list", {})
            self.assertIn("tool error", env.failures)
            env.failures.clear()
            with mock.patch.object(env.toolbox, "run_tool", return_value="werkzeug-fehler: kaputt"):
                env.call("note_list", {})
            self.assertIn("tool error", env.failures)

    def test_edgeever_urllib_post_uses_local_opener_and_bounds_response(self):
        from fluxibri import edgeever_bridge

        class OversizedResp(io.BytesIO):
            headers = {"Content-Type": "application/json"}

            def __enter__(self):
                return self

            def __exit__(self, *args):
                return False

        fake_opener = mock.Mock()
        fake_opener.open.return_value = OversizedResp(b"x" * (edgeever_bridge.MAX_RESPONSE_BYTES + 10))
        with mock.patch.object(edgeever_bridge, "local_opener", return_value=fake_opener):
            with self.assertRaisesRegex(edgeever_bridge.EdgeEverError, "size limit"):
                edgeever_bridge.EdgeEverClient._urllib_post(
                    "http://127.0.0.1:8787/mcp", {"jsonrpc": "2.0"}, {}, 5.0
                )
        fake_opener.open.assert_called_once()

    def test_public_repo_brand_hygiene_across_strings_profiles_and_asr_hints(self):
        from fluxibri import asr_context, photo_design, print_profile, ui_strings

        locale_en = json.loads((ROOT / "locales" / "en.json").read_text(encoding="utf-8"))
        forbidden = ("lixity", "pxltshirt", "pxltshirt-print")
        for label, text in (
            ("ui_strings.photo.shirt", ui_strings.STRINGS["photo.shirt"]),
            ("locales/en.json photo.shirt", locale_en["ui"]["photo.shirt"]),
            ("photo_design.SYSTEM_PROMPT", photo_design.SYSTEM_PROMPT),
            ("print_profile.PRINT_PROFILE", print_profile.PRINT_PROFILE),
            ("asr_context.DEFAULT_HOTWORDS", " ".join(asr_context.DEFAULT_HOTWORDS)),
        ):
            lowered = text.casefold()
            for brand in forbidden:
                self.assertNotIn(brand, lowered, f"{brand!r} leaked in {label}")
        self.assertEqual(
            asr_context.apply_hotwords("frag fluxibri und powergate nach deskdive und tailscale"),
            "frag Fluxibri und Powergate nach DeskDive und Tailscale",
        )


if __name__ == "__main__":
    unittest.main()
