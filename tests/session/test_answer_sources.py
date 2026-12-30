import base64
import json
from pathlib import Path
import socket
from types import SimpleNamespace
import unittest
from unittest import mock

from fluxibri.answer_sources import (
    source_url,
    FetchedText, MAX_IMAGE_BYTES, SourceCollector, _bounded_image, answer_cards, clean_sources, image_preview,
    map_places,
)
from fluxibri.tools import FluxibriToolbox, search_with_source


class AnswerSourcesTests(unittest.TestCase):
    def test_map_places_use_only_cited_publisher_addresses(self):
        collector = SourceCollector(previews=False)
        first = 'https://city.example/town-hall'
        second = 'https://city.example/waterfront'
        collector.add(first, 'Market in the square', FetchedText('Market in the square', first,
            '<title>Weihnachtsmarkt Rathausmarkt</title><main>'
            '<a class="map-link">Vor dem Hamburger Rathaus, 20095 Hamburg</a></main>'))
        collector.add(second, 'Market at the waterfront', FetchedText('Market at the waterfront', second,
            '<main><address>Jungfernstieg, 20354 Hamburg</address></main>'))
        self.assertEqual(map_places(collector.cards, 'Two places [1, 2].'),
                         ['Rathausmarkt, 20095 Hamburg', 'Jungfernstieg, 20354 Hamburg'])
        self.assertEqual(map_places(clean_sources(collector.cards), 'The waterfront [2].'),
                         ['Jungfernstieg, 20354 Hamburg'])
        self.assertEqual(map_places(collector.cards, 'A model-generated address without a source.'), [])

    def test_roundup_uses_named_locations_in_the_cited_text(self):
        page = "https://news.example/markets"
        collector = SourceCollector(previews=False)
        markup = ('<meta property="og:title" content="Wintermärkte in Hamburg: Ein Überblick">'
                  '<main><p><strong>Wo:</strong> Rathausmarkt<br>Termin: Dezember</p>'
                  '<p><strong>Ort:</strong> Jungfernstieg</p>'
                  '<p><strong>Wo:</strong> Gänsemarkt</p></main>')
        collector.add(page, "Three market sites", FetchedText("Three market sites", page, markup))
        pins = map_places(clean_sources(collector.cards),
                          "Besuche den Rathausmarkt und den Jungfernstieg [1].")
        self.assertEqual(pins, ["Rathausmarkt, Hamburg", "Jungfernstieg, Hamburg"])
        self.assertEqual(map_places(collector.cards, "Gänsemarkt [2]. Rathausmarkt [1]."),
                         ["Rathausmarkt, Hamburg"])
        self.assertEqual(map_places(collector.cards, "Hauptbahnhof [1]."), [])

    def test_media_follows_the_citation_and_reading_links_are_preserved(self):
        cards = [{"number": 1, "url": "https://city.example/market", "image_url": "photo",
                  "image_data": "preview"},
                 {"number": 2, "url": "https://city.example/concert", "video_url": "video"}]
        self.assertEqual(answer_cards(cards, "Ich empfehle den Markt [1]."),
                         [cards[0], {"number": 2, "url": cards[1]["url"]}])

    def test_rich_search_keeps_only_read_relevant_pages_with_stable_numbers(self):
        urls = tuple(f"https://city.example/events/{name}" for name in ("sponsor", "town-hall", "waterfront"))
        search = mock.Mock(return_value="\n".join(f"{i}. Harbor winter market — {url}"
                                                  for i, url in enumerate(urls, 1)))
        markup = ("<title>Town Hall Market</title><nav><img src='/logo.png' alt='City logo'></nav>"
                  "<main><picture><source srcset='/small.webp 500w, /big.webp 1000w'>"
                  "<img alt='Food stalls outside Town Hall' src='/big.webp'></picture>"
                  "<h1>Harbor winter market</h1><p>Town Hall Market opens November 23.</p></main>")
        fetch = mock.Mock(side_effect=(
            "Tractors and agricultural equipment.",
            FetchedText("Harbor winter market. Navigation boilerplate.", urls[1], markup),
            FetchedText("Harbor winter market on the waterfront.", urls[2],
                        '<meta property="og:type" content="video.other">'
                        '<main><p>Harbor winter market on the waterfront.</p></main>'),
        ))
        collector = SourceCollector(rich=True)
        with mock.patch("fluxibri.tools.image_preview", return_value="cHJldmlldw==") as preview:
            answer = search_with_source("Harbor winter market", search_fn=search,
                                        fetch_fn=fetch, sources=collector)
            preview.assert_not_called()
            cards = collector.for_answer("Town Hall [1]. Waterfront [2].")
        self.assertIn(f"Quelle: {urls[1]}\nBeleg [1]", answer)
        self.assertIn(f"Quelle: {urls[2]}\nBeleg [2]", answer)
        self.assertIn("opens November 23", answer)
        self.assertIn("Begleitmedien dieser Quelle: Foto", answer)
        self.assertIn("Begleitmedien dieser Quelle: Video", answer)
        self.assertNotIn("Navigation boilerplate", answer)
        self.assertEqual(fetch.call_count, 3)
        self.assertEqual(preview.call_count, 1)
        self.assertEqual(cards[0]["image_url"], "https://city.example/small.webp")
        self.assertEqual(cards[0]["image_data"], "cHJldmlldw==")
        self.assertEqual(cards[1]["video_url"], urls[2])
        self.assertEqual(collector.add(urls[1] + "#hours", "Second excerpt"), 1)

    def test_unread_search_previews_never_become_source_cards(self):
        page = "https://city.example/schedule"
        toolbox = FluxibriToolbox(search_with_source_fn=lambda *_: f"1. Harbor market — {page}")
        collector = SourceCollector(rich=True)
        self.assertTrue(toolbox.run_tool("web_search", {"query": "Harbor market"},
                                         sources=collector).startswith("werkzeug-fehler:"))
        self.assertEqual(collector.cards, [])

    def test_title_only_shell_is_skipped_and_third_relevant_page_can_supply_media(self):
        urls = tuple(f"https://city.example/events/{index}" for index in range(3))
        previews = "\n".join(f"{i}. Harbor winter market — {url}"
                                for i, url in enumerate(urls, 1))
        shell = '<html><head><title>Harbor winter market</title></head><body></body></html>'
        fetch = mock.Mock(side_effect=(
            FetchedText("Harbor winter market", urls[0], shell),
            "Harbor winter market: town hall hours.",
            FetchedText("Harbor winter market: skating times.", urls[2],
                        '<meta property="og:image" content="/rinks.png">'
                        '<main><p>Harbor winter market: skating times.</p></main>'),
        ))
        collector = SourceCollector(rich=True, previews=False)
        search_with_source("Harbor winter market", search_fn=lambda *_: previews,
                           fetch_fn=fetch, sources=collector)
        self.assertEqual(fetch.call_count, 3)
        self.assertEqual([card["url"] for card in collector.cards], list(urls[1:]))
        self.assertIn("image_url", collector.cards[1])

    def test_rich_read_keeps_opening_hours_in_their_own_sections(self):
        url = "https://city.example/markets"
        response = FetchedText("Two winter markets", url,
                               "<main><h1>Winter markets</h1><h2>Town Hall</h2>"
                               "<p>Open 11 to 21.</p><h2>Waterfront</h2>"
                               "<p>Food stalls open until 23.</p></main>")
        result = search_with_source("Winter markets Town Hall Waterfront",
                                    search_fn=lambda *_: f"1. Winter markets Town Hall Waterfront — {url}",
                                    fetch_fn=lambda *_: response,
                                    sources=SourceCollector(rich=True, previews=False))
        self.assertIn("Town Hall\nOpen 11 to 21.\n\nWaterfront\nFood stalls open until 23.", result)

    def test_two_link_only_results_allow_a_third_candidate_within_the_fetch_limit(self):
        urls = tuple(f"https://city.example/events/{i}" for i in range(4))
        previews = "\n".join(f"{i}. Harbor winter market — {url}"
                                for i, url in enumerate(urls, 1))
        fetch = mock.Mock(side_effect=(
            "Harbor winter market: town hall hours.",
            "Harbor winter market: waterfront opening times.",
            FetchedText("Harbor winter market: skating times.", urls[2],
                        '<meta property="og:image" content="/rinks.png">'
                        '<main><p>Harbor winter market: skating times.</p></main>'),
        ))
        collector = SourceCollector(rich=True, previews=False)
        search_with_source("Harbor winter market", search_fn=lambda *_: previews,
                           fetch_fn=fetch, sources=collector)
        self.assertEqual(fetch.call_count, 3)
        self.assertEqual([card["url"] for card in collector.cards], list(urls[:3]))
        self.assertIn("image_url", collector.cards[2])

    def test_display_rejects_unsafe_urls_and_never_persists_preview_bytes(self):
        values = [
            {"url": "http://0177.0.0.1/"},
            {"url": "https://city.example/schedule", "number": 2, "title": "Town\u202e Hall",
             "video_url": "https://me:password@video.example", "image_data": "volatile"},
            {"url": "https://city.example/schedule#open"},
        ]
        self.assertEqual(clean_sources(values), [
            {"url": "https://city.example/schedule", "number": 2,
             "title": "Town Hall", "excerpt": ""},
        ])

    def test_previews_decline_cross_origin_and_mixed_public_private_dns(self):
        page = "https://city.example/schedule"
        with mock.patch("fluxibri.answer_sources.socket.getaddrinfo") as resolve, \
                mock.patch("fluxibri.answer_sources.socket.create_connection") as connect:
            self.assertEqual(image_preview(page, "https://cdn.example/a.png", None, user_agent="test"), "")
            resolve.assert_not_called()
            resolve.return_value = [(None, None, None, None, ("8.8.8.8", 443)),
                                    (None, None, None, None, ("127.0.0.1", 443))]
            self.assertEqual(image_preview(page, "https://city.example/a.png", None, user_agent="test"), "")
            connect.assert_not_called()

    def test_publisher_cdn_still_requires_an_exclusively_public_address(self):
        page = "https://www.city.example/schedule"
        with mock.patch("fluxibri.answer_sources.socket.getaddrinfo") as resolve, \
                mock.patch("fluxibri.answer_sources.socket.create_connection") as connect:
            resolve.return_value = [(None, None, None, None, ("127.0.0.1", 443))]
            self.assertEqual(image_preview(page, "https://photos.city.example/a.png", None,
                                           user_agent="test"), "")
            resolve.assert_called_once_with("photos.city.example", 443, type=socket.SOCK_STREAM)
            connect.assert_not_called()
            resolve.reset_mock()
            self.assertEqual(image_preview(page, "https://photos.city.example.other/a.png", None,
                                           user_agent="test"), "")
            resolve.assert_not_called()

    def test_preview_budget_counts_no_result_and_keeps_all_three_links(self):
        collector = SourceCollector(rich=True)
        preview = mock.Mock(return_value="")
        for index in range(3):
            page = f"https://city.example/event/{index}"
            response = FetchedText("Event information", page, '<meta property="og:image" content="/cover.png">')
            collector.add(page, response, response, get_preview=preview)
        preview.assert_not_called()
        cards = collector.for_answer("All three options [1, 2, 3].")
        self.assertEqual(preview.call_count, 2)
        self.assertEqual([card["number"] for card in cards], [1, 2, 3])
        self.assertTrue(all(card.get("image_url") and not card.get("image_data") for card in cards))

    def test_links_only_mode_collects_rich_metadata_without_image_download(self):
        collector = SourceCollector(rich=True, previews=False)
        preview = mock.Mock()
        page = "https://city.example/event"
        response = FetchedText("Event information", page, '<meta property="og:image" content="/cover.png">')
        collector.add(page, response, response, get_preview=preview)
        preview.assert_not_called()
        self.assertEqual(collector.cards[0]["image_url"], "https://city.example/cover.png")

    def test_preview_payload_is_limited_and_raster_only(self):
        png = b"\x89PNG\r\n\x1a\n\0\0\0\rIHDR\0\0\0\x80\0\0\0\x70"
        response = SimpleNamespace(status=200, headers={"Content-Type": "image/png"},
                                   read=mock.Mock(return_value=png))
        self.assertEqual(base64.b64decode(_bounded_image(response)), png)
        response.read.assert_called_once_with(MAX_IMAGE_BYTES + 1)
        response.read.reset_mock()
        for headers in ({"Content-Type": "image/svg+xml"},
                        {"Content-Type": "image/png", "Content-Length": str(MAX_IMAGE_BYTES + 1)}):
            response.headers = headers
            self.assertEqual(_bounded_image(response), "")
        response.read.assert_not_called()


    def test_source_url_matches_shared_client_fixture(self):
        fixture = Path(__file__).resolve().parents[2] / "tests/parity/source_url_cases.json"
        cases = json.loads(fixture.read_text(encoding="utf-8"))
        for case in cases:
            with self.subTest(url=case["url"]):
                self.assertEqual(bool(source_url(case["url"])), case["allowed"])

    def test_collector_accepts_round_two_sources_and_keeps_cited_cards(self):
        collector = SourceCollector(previews=False)
        for idx in range(1, 4):
            num = collector.add(f"https://overview.example/page-{idx}", f"Overview {idx}")
            self.assertEqual(num, idx)
        # Round 2 follow-up sources must not be silently dropped after 3 Round-1 hits.
        num4 = collector.add("https://detail.example/station", "Sonntag 27.12.: 6 °C",
                             title="Station Nord Detail")
        num5 = collector.add("https://official.example/station", "Messwert 24 km/h",
                             title="Offizielle Quelle")
        self.assertEqual(num4, 4)
        self.assertEqual(num5, 5)
        self.assertEqual(len(collector.cards), 5)

        cards = collector.for_answer("Für den 27.12. liegen 6 °C [4] und 24 km/h vor [5].")
        self.assertEqual(len(cards), 3)
        numbers = [card["number"] for card in cards]
        self.assertEqual(numbers[:2], [4, 5])
        card4 = next(card for card in cards if card["number"] == 4)
        self.assertEqual(card4["title"], "Station Nord Detail")
        # Cleaning preserves Round-2 stable numbers without renumbering [4] -> [1].
        cleaned = clean_sources(cards)
        self.assertIn(4, [card["number"] for card in cleaned])
        self.assertIn(5, [card["number"] for card in cleaned])

    def test_uncited_cards_are_suppressed_on_ungrounded_refusal(self):
        collector = SourceCollector(previews=False)
        collector.add("https://overview.example/dezember-2026.html", "Monatsausblick")
        collector.add("https://magazin.example/artikel/dezember", "Magazin")
        collector.add("https://portal.example/region/trend/", "Trend")
        refusal = (
            "Konkrete Werte für morgen konnte ich so leider nicht belegen. "
            "Die Suche liefert nur Übersichtsseiten ohne konkrete Angaben für deinen Standort. "
            "Sag mir gern deinen Ort, dann suche ich noch einmal gezielter nach."
        )
        self.assertEqual(collector.for_answer(refusal), [])
        # A normal non-refusal answer still keeps its reading links.
        self.assertEqual(len(collector.for_answer("Im Dezember gelten verkürzte Zeiten.")), 3)
        # An answer with an explicit citation keeps cited cards even if it notes a partial gap.
        partial = "Für den Standort liegen 6 °C vor [3]; weitere Werte konnte ich nicht belegen."
        cards = collector.for_answer(partial)
        self.assertEqual(len(cards), 3)
        self.assertIn(3, [card["number"] for card in cards])


class PresentationThoughtStripTests(unittest.TestCase):
    def test_strip_model_thought_tags_and_clean_answer_handle_gemma_and_think(self):
        from fluxibri.presentation import clean_answer, strip_model_thought_tags

        cases = (
            ("<|channel>thought\n<channel|>Hallo Welt", "Hallo Welt"),
            ("<|channel>thought\nKurz ueberlegt.\n<channel|>\nDie Antwort ist 42.", "Die Antwort ist 42."),
            ("<|channel>thought\nUnclosed leading thought", ""),
            ("<channel|>Direkter Text", "Direkter Text"),
            ("<think>internal</think>\nFinal.", "Final."),
            ("Start <|channel>thought\nhidden<channel|> end", "Start end"),
            ("Unveraenderter Text.", "Unveraenderter Text."),
        )
        for raw, expected in cases:
            with self.subTest(raw=raw):
                self.assertEqual(strip_model_thought_tags(raw), expected)
                self.assertEqual(clean_answer(raw), expected)

    def test_draft_stream_filter_strips_gemma_channel_thought_and_halts_on_calls(self):
        from fluxibri.presentation import DraftStreamFilter

        filt = DraftStreamFilter(min_interval_s=0.0)
        self.assertIsNone(filt.feed("<|chan"))
        self.assertIsNone(filt.feed("nel>thought\n"))
        self.assertTrue(filt.in_thinking)
        self.assertIsNone(filt.feed("Geheim"))
        self.assertIsNone(filt.feed("<channel|>"))
        self.assertFalse(filt.in_thinking)
        self.assertEqual(filt.feed("Hallo ", force=True), "Hallo")
        self.assertEqual(filt.feed("Welt!", force=True), "Hallo Welt!")

        # Gemma call protocol suppresses further draft updates.
        call_filter = DraftStreamFilter(min_interval_s=0.0)
        self.assertIsNone(call_filter.feed("<|channel>thought\n<channel|>", force=True))
        self.assertIsNone(call_filter.feed("<|call:web_search{query:<|\"|>x<|\"|>}|>", force=True))
        self.assertIsNone(call_filter.feed("mehr text", force=True))

    def test_explain_http_reply_and_answer_with_sources_strip_gemma_thoughts(self):
        from fluxibri.presentation import answer_with_sources, explain_http_reply

        payload = {
            "choices": [{
                "message": {
                    "content": "<|channel>thought\n<channel|>\nDie Sonne scheint.",
                }
            }]
        }
        self.assertEqual(explain_http_reply(200, payload), "Die Sonne scheint.")
        rendered = answer_with_sources(
            "<|channel>thought\n<channel|>Die Sonne scheint [1].",
            [{"number": 1, "title": "Wetter", "url": "https://example.test/wetter"}],
        )
        self.assertTrue(rendered.startswith("Die Sonne scheint [1]."))
        self.assertNotIn("<|channel>", rendered)
        # Without thought tags, trailing line breaks remain untouched.
        self.assertEqual(answer_with_sources("Zeile 1\n", []), "Zeile 1\n")


if __name__ == "__main__":
    unittest.main()
