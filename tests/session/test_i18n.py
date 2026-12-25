"""Tests for configurable multilingual catalogs and localized tool/UI strings."""

from __future__ import annotations

import datetime
import json
import os
from pathlib import Path
import string
import tempfile
import unittest
from unittest import mock

from fluxibri import config, i18n, tools, ui_strings
from fluxibri.search_core import read_source_block
from fluxibri.ui_strings import fail, model_text, refusal, speak, t


def _placeholders(template: str) -> set[str]:
    names: set[str] = set()
    for _, field_name, _, _ in string.Formatter().parse(template):
        if field_name:
            names.add(field_name.split(".", 1)[0].split("[", 1)[0])
    return names


class MultilingualCatalogTests(unittest.TestCase):
    def tearDown(self) -> None:
        i18n.reload_catalogs()

    def test_builtin_locale_bundles_maintain_key_and_placeholder_parity(self) -> None:
        en = json.loads((i18n.REPO_LOCALES_DIR / "en.json").read_text(encoding="utf-8"))
        de = json.loads((i18n.REPO_LOCALES_DIR / "de.json").read_text(encoding="utf-8"))

        self.assertEqual(set(en["ui"]), set(ui_strings.STRINGS))
        self.assertEqual(set(en["spoken"]), set(ui_strings.SPOKEN))
        self.assertEqual(set(de["spoken"]), set(ui_strings.SPOKEN))
        self.assertEqual(set(en["model"]), set(ui_strings.MODEL_TEXT))
        self.assertEqual(set(de["model"]), set(ui_strings.MODEL_TEXT))
        self.assertTrue(set(de["ui"]).issubset(set(en["ui"])))

        for ns in ("spoken", "model"):
            for key, en_val in en[ns].items():
                de_val = de[ns][key]
                self.assertEqual(
                    _placeholders(en_val),
                    _placeholders(de_val),
                    f"placeholder mismatch in {ns}.{key}",
                )
        for key, de_val in de["ui"].items():
            self.assertEqual(
                _placeholders(en["ui"][key]),
                _placeholders(de_val),
                f"placeholder mismatch in ui.{key}",
            )

    def test_context_and_env_switch_ui_spoken_and_model_channels(self) -> None:
        self.assertEqual(t("power.headline.ready"), "Ready for questions")
        self.assertEqual(t("power.headline.ready", locale="de"), "Bereit für Fragen")

        with i18n.use_locale(ui="de", household="en"):
            self.assertEqual(t("error.gate.headline"), "Powergate ist nicht erreichbar.")
            self.assertEqual(fail("error", "gate"), "Powergate ist nicht erreichbar.")
            self.assertEqual(speak("work.note_saved"), "The note is saved.")
            self.assertEqual(
                model_text("tools.error.memory_empty"),
                "tool-error: There is no text to remember.",
            )
            # Unoverridden CLI strings cleanly fall back to English base catalog.
            self.assertEqual(t("model3d.title"), "3D design")

        with mock.patch.dict(
            os.environ,
            {"FLUXIBRI_UI_LOCALE": "de_DE.UTF-8", "FLUXIBRI_HOUSEHOLD_LOCALE": "en-US"},
        ):
            self.assertEqual(i18n.active_ui_locale(), "de-de")
            self.assertEqual(i18n.active_household_locale(), "en-us")
            self.assertEqual(t("power.headline.full"), "Hoher Solarüberschuss")
            self.assertEqual(speak("work.searching"), "I am checking the web.")
            self.assertTrue(refusal("power_unavailable").endswith("."))

    def test_user_locale_directory_supports_partial_overrides_and_new_languages(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            custom_dir = Path(tmp)
            (custom_dir / "fr.json").write_text(
                json.dumps(
                    {
                        "locale": "fr",
                        "ui": {"power.headline.ready": "Prêt pour vos questions"},
                        "spoken": {"work.note_saved": "La note est enregistrée."},
                        "model": {
                            "tool.error_prefix": "erreur-outil:",
                            "tools.error.memory_empty": "erreur-outil: Aucun texte à mémoriser.",
                        },
                    },
                    ensure_ascii=False,
                ),
                encoding="utf-8",
            )
            with mock.patch.dict(
                os.environ,
                {"FLUXIBRI_LOCALES_DIR": str(custom_dir), "FLUXIBRI_LOCALE": "fr-FR"},
            ):
                i18n.reload_catalogs()
                self.assertEqual(t("power.headline.ready"), "Prêt pour vos questions")
                self.assertEqual(speak("work.note_saved"), "La note est enregistrée.")
                err = model_text("tools.error.memory_empty")
                self.assertEqual(err, "erreur-outil: Aucun texte à mémoriser.")
                self.assertTrue(i18n.is_tool_error(err))
                self.assertEqual(i18n.wrap_tool_error("boom"), "erreur-outil: boom")
                # Missing French keys fall back automatically without KeyError.
                self.assertEqual(t("model3d.title"), "3D design")

    def test_config_validates_i18n_and_profile_language_and_resolves_snapshot(self) -> None:
        cfg = config.default_config()
        cfg["i18n"] = {"ui": "de", "household": "en"}
        cfg["profiles"]["household"]["language"] = "fr"
        config.validate(cfg)
        snap = config.resolve(cfg, overrides={"i18n.ui": "en", "i18n.household": "en"})
        self.assertEqual(snap["i18n"], {"ui": "en", "household": "en"})

        bad = config.default_config()
        bad["i18n"] = {"ui": "../bad", "household": "de"}
        with self.assertRaises(config.ConfigError):
            config.validate(bad)

    def test_tools_and_time_localize_cleanly_in_english_and_german(self) -> None:
        dt = datetime.datetime(2026, 12, 21, 9, 15)  # Monday morning
        with i18n.use_locale(household="de"):
            self.assertEqual(
                tools.format_current_time(dt),
                "Montag, 21.12.2026, 09:15 Uhr (Morgen)",
            )
            self.assertEqual(tools.web_fetch("ftp://example.com"), "Fehler: nur http(s)")

        with i18n.use_locale(household="en"):
            self.assertEqual(
                tools.format_current_time(dt),
                "Monday, 21.12.2026, 09:15 (morning)",
            )
            fetch_err = tools.web_fetch("ftp://example.com")
            self.assertEqual(fetch_err, "Error: http(s) only")
            self.assertTrue(i18n.is_source_error(fetch_err))

            toolbox = tools.FluxibriToolbox(
                web_fetch_fn=lambda _u: "Error: Target is not publicly reachable"
            )
            out = toolbox.run_tool("web_fetch", {"url": "https://example.test/page"})
            self.assertTrue(i18n.is_tool_error(out))
            self.assertTrue(out.startswith("tool-error:"))
            self.assertEqual(read_source_block(f"Source: https://example.test\n{fetch_err}"), "")
            self.assertEqual(
                read_source_block("Source: https://example.test/ok\nVerified body"),
                "Source: https://example.test/ok\nVerified body",
            )


if __name__ == "__main__":
    unittest.main()
