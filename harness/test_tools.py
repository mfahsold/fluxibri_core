from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(Path(__file__).resolve().parent))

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


class SearchTest(unittest.TestCase):
    """The one search stack: relevant feed kept, unrelated feed replaced."""

    class Response:
        def __init__(self, body):
            self.body = body

        def read(self):
            return self.body

        def __enter__(self):
            return self

        def __exit__(self, *exc):
            return False

    @staticmethod
    def feed(title, link, description="x"):
        return ("<rss><channel><item><title>%s</title><link>%s</link>"
                "<description>%s</description></item></channel></rss>"
                % (title, link, description)).encode()

    def search(self, query, bing, wiki=b'{"query": {"search": []}}'):
        from unittest import mock
        import fluxibri.tools as tools

        def fake_urlopen(request, timeout=None, context=None):
            return self.Response(wiki if "wikipedia" in request.full_url else bing)

        with mock.patch.object(tools, "searxng_url", return_value=""), \
                mock.patch.object(tools.urllib.request, "urlopen", fake_urlopen):
            return tools.web_search(query)

    def test_a_relevant_feed_is_kept_as_is(self):
        result = self.search("Wetter Hamburg",
                             self.feed("Wetter Hamburg", "https://wetter.test"))
        self.assertIn("Wetter Hamburg", result)
        self.assertNotIn("Wikipedia", result)

    def test_an_unrelated_feed_falls_back_to_wikipedia(self):
        import json
        wiki = json.dumps({"query": {"search": [
            {"title": "AfD", "snippet": "Partei in Deutschland"}]}}).encode()
        result = self.search("AfD Zuwachs Sachsen-Anhalt",
                             self.feed("AfD - Alternative", "https://afd.test"), wiki)
        self.assertIn("Wikipedia: AfD", result)
        self.assertIn("enzyklopäd", result)

    def searx(self, query, results, wiki=b'{"query": {"search": []}}'):
        import json
        from unittest import mock
        import fluxibri.tools as tools

        payload = json.dumps({"results": results}).encode()

        def fake_urlopen(request, timeout=None, context=None):
            if "wikipedia" in request.full_url:
                return self.Response(wiki)
            if "searx.test" in request.full_url:
                return self.Response(payload)
            raise AssertionError("unexpected URL: " + request.full_url)

        with mock.patch.object(tools, "searxng_url", return_value="http://searx.test"), \
                mock.patch.object(tools.urllib.request, "urlopen", fake_urlopen):
            return tools.web_search(query)

    def test_searxng_is_the_configured_door(self):
        result = self.searx("Wetter Hamburg", [
            {"title": "Wetter Hamburg", "url": "https://wetter.test",
             "content": "Regen", "engine": "bing"}])
        self.assertIn("1. Wetter Hamburg [bing]", result)
        self.assertIn("https://wetter.test", result)
        self.assertNotIn("Wikipedia", result)

    def test_the_environment_door_wins_even_when_empty(self):
        # A managed voice session passes its frozen snapshot; an empty value
        # means "no door" and must not read a config file changed later.
        import os
        from unittest import mock
        import fluxibri.tools as tools
        configured = {"runtime": {"searxng_url": "http://searx.test"}}
        with mock.patch.dict(os.environ, {"FLUXIBRI_SEARXNG_URL": ""}), \
                mock.patch("fluxibri.config.load", return_value=configured):
            self.assertEqual(tools.searxng_url(), "")
        with mock.patch.dict(os.environ, {"FLUXIBRI_SEARXNG_URL": "http://env.test/"}), \
                mock.patch("fluxibri.config.load", return_value=configured):
            self.assertEqual(tools.searxng_url(), "http://env.test")

    def test_result_limit_is_clamped(self):
        import fluxibri.tools as tools
        self.assertEqual(tools._result_limit("abc"), 5)
        self.assertEqual(tools._result_limit(-3), 1)
        self.assertEqual(tools._result_limit(99), 8)
        self.assertEqual(tools._result_limit("3"), 3)

    def test_searxng_duplicate_urls_are_kept_once(self):
        result = self.searx("Wetter Hamburg", [
            {"title": "Wetter Hamburg A", "url": "https://wetter.test/x",
             "content": "Regen"},
            {"title": "Wetter Hamburg B", "url": "https://wetter.test/x/",
             "content": "Regen"}])
        self.assertEqual(result.count("https://wetter.test/x"), 1)

    def test_malformed_searxng_json_falls_back_to_wikipedia(self):
        import json
        from unittest import mock
        import fluxibri.tools as tools

        wiki = json.dumps({"query": {"search": [
            {"title": "Fusionsenergie", "snippet": "Kernfusion"}]}}).encode()

        def fake_urlopen(request, timeout=None, context=None):
            if "wikipedia" in request.full_url:
                return self.Response(wiki)
            return self.Response(b'["not", "an", "object"]')

        with mock.patch.object(tools, "searxng_url",
                               return_value="http://searx.test"), \
                mock.patch.object(tools.urllib.request, "urlopen", fake_urlopen):
            result = tools.web_search("Fusionskraftwerk Europa")
        self.assertIn("Wikipedia: Fusionsenergie", result)

    def test_searxng_miss_keeps_web_results_and_adds_wikipedia(self):
        import json
        wiki = json.dumps({"query": {"search": [
            {"title": "Fusionsenergie", "snippet": "Kernfusion"}]}}).encode()
        result = self.searx("modernstes fusionskraftwerk europa", [
            {"title": "IKEA Möbel", "url": "https://ikea.test",
             "content": "Einrichtung"}], wiki)
        from fluxibri import tools
        self.assertTrue(result.startswith(tools.WIKIPEDIA_BACKGROUND_PREFIX))
        self.assertIn("Wikipedia: Fusionsenergie", result)
        self.assertIn("Web-Treffer (unbewertet)", result)
        self.assertIn("https://ikea.test", result)
        # The fresh web hit comes first so search_with_source reads it, not
        # the encyclopedia it already has.
        self.assertLess(result.index("https://ikea.test"),
                        result.index("https://de.wikipedia.org"))

    def test_ranking_adjectives_do_not_dilute_the_anchors(self):
        import fluxibri.tools as tools
        anchors = tools._search_anchors(
            "wichtigste und neueste Entwicklungen Fusionskraftwerke Europa")
        self.assertEqual(anchors, ["entwicklungen", "fusionskraftwerke", "europa"])

    def test_searxng_failure_falls_back_to_wikipedia(self):
        import json
        from unittest import mock
        import fluxibri.tools as tools

        wiki = json.dumps({"query": {"search": [
            {"title": "Fusionsenergie", "snippet": "Kernfusion"}]}}).encode()

        def fake_urlopen(request, timeout=None, context=None):
            if "wikipedia" in request.full_url:
                return self.Response(wiki)
            raise OSError("searx down")

        with mock.patch.object(tools, "searxng_url", return_value="http://searx.test"), \
                mock.patch.object(tools.urllib.request, "urlopen", fake_urlopen), \
                self.assertLogs("fluxibri.tools", level="WARNING"):
            result = tools.web_search("Fusionskraftwerk Europa")
        self.assertTrue(result.startswith(tools.WIKIPEDIA_BACKGROUND_PREFIX))
        self.assertIn("Wikipedia: Fusionsenergie", result)


class SearchWithSourceTest(unittest.TestCase):
    """The shared search stack keeps useful material and drops noise."""

    def test_inflected_query_words_still_match_the_result(self):
        from unittest import mock
        import fluxibri.tools as tools

        feed = ("1. Modernste Fusionskraftwerke in Europa - Überblick — "
                "https://example.test/fusion")
        with mock.patch.object(tools, "web_search", return_value=feed), \
                mock.patch.object(tools, "web_fetch",
                                  return_value="ITER steht in Cadarache.") as fetch:
            out = tools.search_with_source("modernstes fusionskraftwerk europa")
        fetch.assert_called_once_with("https://example.test/fusion", 20000)
        self.assertNotIn("keine passenden treffer", out)
        self.assertIn("Quelle: https://example.test/fusion", out)

    def test_wikipedia_background_survives_the_relevance_gate(self):
        from unittest import mock
        import fluxibri.tools as tools

        background = (tools.WIKIPEDIA_BACKGROUND_PREFIX + "\n"
                      "1. Wikipedia: Kernfusionsreaktor — Es existieren noch "
                      "keine Fusionskraftwerke zur Stromerzeugung. — "
                      "https://de.wikipedia.org/wiki/Kernfusionsreaktor")
        with mock.patch.object(tools, "web_search", return_value=background), \
                mock.patch.object(tools, "web_fetch",
                                  return_value="Die Forschung konzentriert sich auf ITER."):
            out = tools.search_with_source("modernstes fusionskraftwerk europa")
        self.assertIn("Kernfusionsreaktor", out)
        self.assertIn("Quelle: https://de.wikipedia.org/wiki/Kernfusionsreaktor", out)
        self.assertNotIn("keine passenden treffer", out)

    def test_unmatched_result_without_background_still_fails_closed(self):
        from unittest import mock
        import fluxibri.tools as tools

        feed = "1. AfD - Alternative für Deutschland | https://www.afd.de/"
        with mock.patch.object(tools, "web_search", return_value=feed), \
                mock.patch.object(tools, "web_fetch") as fetch:
            out = tools.search_with_source("AfD Zuwachs Sachsen-Anhalt")
        fetch.assert_not_called()
        self.assertIn("keine passenden treffer", out)


class ExtractionTest(unittest.TestCase):
    def test_trafilatura_is_used_when_available(self):
        from unittest import mock
        import fluxibri.tools as tools

        fake = mock.Mock()
        fake.extract.return_value = "Sauberer Artikeltext."
        with mock.patch.object(tools, "trafilatura", fake):
            out = tools.extract_main_text(
                "<html><nav>Menü</nav><p>Text</p></html>",
                url="https://example.test/a", max_chars=500)
        self.assertEqual(out, "Sauberer Artikeltext.")
        kwargs = fake.extract.call_args.kwargs
        self.assertEqual(kwargs["url"], "https://example.test/a")
        self.assertEqual(kwargs["output_format"], "txt")

    def test_stdlib_fallback_drops_chrome(self):
        from unittest import mock
        import fluxibri.tools as tools

        html = ("<html><header>Kopf</header><nav>Menü</nav>"
                "<main>Der Artikel.</main><footer>Fuß</footer></html>")
        with mock.patch.object(tools, "trafilatura", None):
            out = tools.extract_main_text(html, max_chars=500)
        self.assertIn("Der Artikel.", out)
        for chrome in ("Kopf", "Menü", "Fuß"):
            self.assertNotIn(chrome, out)

    def test_negative_budget_is_empty_not_all_but_the_last_chars(self):
        import fluxibri.tools as tools
        self.assertEqual(tools.extract_main_text("<p>Hallo</p>", max_chars=-1), "")

    def test_trafilatura_failure_falls_back_to_the_stdlib_extractor(self):
        from unittest import mock
        import fluxibri.tools as tools

        fake = mock.Mock()
        fake.extract.side_effect = RuntimeError("boom")
        with mock.patch.object(tools, "trafilatura", fake):
            out = tools.extract_main_text("<main>Der Artikel.</main>")
        self.assertIn("Der Artikel.", out)


class WebFetchSafetyTest(unittest.TestCase):
    class Headers:
        def __init__(self, charset):
            self.charset = charset

        def get_content_charset(self):
            return self.charset

    class Response:
        def __init__(self, body, charset=None):
            self.body = body
            self.headers = WebFetchSafetyTest.Headers(charset)

        def read(self, _limit):
            return self.body

        def __enter__(self):
            return self

        def __exit__(self, *args):
            return False

    def test_private_loopback_and_file_targets_are_refused(self):
        from unittest import mock
        import fluxibri.tools as tools

        for url in ("http://127.0.0.1:8091/power", "http://192.0.2.10/",
                    "http://localhost:8080/", "file:///etc/passwd",
                    "http://user:pass@example.com/"):
            with self.subTest(url=url), \
                    mock.patch.object(tools, "_open_url") as opened:
                out = tools.web_fetch(url)
            opened.assert_not_called()
            self.assertTrue(out.startswith("Fehler:"), out)

    def test_public_target_uses_the_response_charset(self):
        from unittest import mock
        import fluxibri.tools as tools

        body = "Grüße aus Hamburg".encode("iso-8859-1")
        with mock.patch.object(
                tools, "_open_url",
                return_value=self.Response(body, "iso-8859-1")), \
                mock.patch.object(tools, "trafilatura", None):
            out = tools.web_fetch("http://8.8.8.8/")
        self.assertIn("Grüße", out)

    def test_unknown_charset_falls_back_to_utf8(self):
        from unittest import mock
        import fluxibri.tools as tools

        body = "Grüße".encode("utf-8")
        with mock.patch.object(
                tools, "_open_url",
                return_value=self.Response(body, "not-a-codec")), \
                mock.patch.object(tools, "trafilatura", None):
            out = tools.web_fetch("http://8.8.8.8/")
        self.assertIn("Grüße", out)

    def test_redirect_to_a_private_address_is_refused(self):
        import urllib.error
        import urllib.request
        import fluxibri.tools as tools

        handler = tools._PublicRedirectHandler()
        request = urllib.request.Request("http://8.8.8.8/")
        with self.assertRaises(urllib.error.URLError):
            handler.redirect_request(
                request, None, 302, "Found", {},
                "http://127.0.0.1:8091/power")

    def test_public_host_check_is_address_based(self):
        import fluxibri.tools as tools

        self.assertTrue(tools._is_public_host("8.8.8.8"))
        for host in ("127.0.0.1", "192.0.2.10", "::1", "localhost"):
            self.assertFalse(tools._is_public_host(host), host)


class PassageSelectionTest(unittest.TestCase):
    def test_relevant_paragraph_survives_and_boilerplate_does_not(self):
        import fluxibri.tools as tools

        text = "\n\n".join([
            "Cookie-Hinweis: Diese Seite verwendet Cookies und Werbung.",
            "Impressum und Datenschutz. Kontakt und Haftung.",
            "Das modernste Fusionskraftwerk Europas: ITER in Cadarache "
            "ist der größte Tokamak und ein internationales Projekt.",
            "Weitere Cookie-Einstellungen und Partnerangebote.",
        ])
        out = tools.select_passages(text, "modernstes Fusionskraftwerk Europa",
                                    max_chars=200)
        self.assertIn("ITER", out)
        self.assertNotIn("Cookie", out)

    def test_single_newline_paragraphs_are_separated(self):
        import fluxibri.tools as tools
        lines = ["Füllzeile %d über etwas anderes." % index for index in range(20)]
        lines.insert(10, "ITER ist das modernste Fusionskraftwerk in Europa.")
        out = tools.select_passages("\n".join(lines),
                                    "modernstes Fusionskraftwerk Europa",
                                    max_chars=120)
        self.assertIn("ITER", out)

    def test_short_text_is_returned_unchanged(self):
        import fluxibri.tools as tools
        self.assertEqual(tools.select_passages("kurz", "egal", max_chars=100),
                         "kurz")

    def test_no_matching_term_degrades_to_the_opening(self):
        import fluxibri.tools as tools
        out = tools.select_passages("Erster Absatz.\n\nZweiter Absatz.",
                                    "qqqq", max_chars=15)
        self.assertTrue(out.startswith("Erster"))

    def test_search_with_source_reads_more_and_selects_the_answer(self):
        from unittest import mock
        import fluxibri.tools as tools

        long_page = "\n\n".join([
            "Navigationsleiste und Cookie-Banner. " * 20,
            "Der relevante Absatz über ITER und Fusionskraftwerke in Europa.",
            "Fußzeile und Werbung. " * 20,
        ])
        with mock.patch.object(
                tools, "web_search",
                return_value="1. Modernstes Fusionskraftwerk in Europa — "
                             "https://example.test/fusion"), \
                mock.patch.object(tools, "web_fetch",
                                  return_value=long_page) as fetch:
            out = tools.search_with_source("modernstes Fusionskraftwerk Europa")
        fetch.assert_called_once_with("https://example.test/fusion", 20000)
        self.assertIn("ITER", out)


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

    def test_a_failed_note_write_leaves_the_old_note_intact(self):
        # Hot-reload discipline: a new version is validated first, then
        # swapped in; a crash must never truncate the running one.
        import os
        from unittest import mock
        import fluxibri.tools as tools
        self.toolbox.run_tool("note_write", {"name": "plan", "text": "alt"})
        with mock.patch.object(tools.os, "replace", side_effect=OSError("voll")):
            result = self.toolbox.run_tool(
                "note_write", {"name": "plan", "text": "neu"})
        self.assertIn("werkzeug-fehler", result)
        self.assertEqual(self.toolbox.run_tool("note_read", {"name": "plan"}), "alt")
        leftovers = [name for name in os.listdir(self.root / "notes")
                     if name.startswith(".note-")]
        self.assertEqual(leftovers, [])

    def test_memory_save_repeated_leaves_one_live_fact(self):
        from memory import Memory
        store = Memory(str(self.root / "memory"))
        toolbox = FluxibriToolbox(memory=store)
        toolbox.run_tool("memory_save", {"text": "Der Hafen ist offen"})
        toolbox.run_tool("memory_save", {"text": "Der Hafen ist offen"})
        self.assertEqual(len(store.facts()), 1)
        self.assertEqual(toolbox.run_tool("memory_search", {"query": "Hafen"}),
                         "Der Hafen ist offen")
        self.assertEqual(toolbox.run_tool("memory_search", {"query": "Wüste"}),
                         "nichts gefunden")
        toolbox.run_tool("memory_save", {"kind": "episode", "text": "Besuch im Planetarium"})
        self.assertIn("Besuch im Planetarium",
                      toolbox.run_tool("memory_search", {"query": "Planetarium"}))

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

            def search(self, query, k=4, max_tokens=400):
                return [text for text, _ in self.facts if query in text]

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
