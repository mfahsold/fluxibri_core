"""Tests for the solar-burst multi-model swarm."""

from pathlib import Path
import sys
import threading
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from fluxibri.answer_sources import SourceCollector
from fluxibri.task_profile import plan_turn, rich_answer_requested, tool_prohibitions
from fluxibri.tool_intent import ToolIntent
from harness.burst_swarm import (
    decompose_search_queries,
    model_family,
    run_burst_swarm,
    select_burst_plan,
    should_use_burst_swarm,
)


def _live_channels():
    return {
        "channels": [
            {"name": "jetson", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 20.0, "context_window": 8192, "max_inflight": 2, "backend_running": False,
             "models": ["qwen3.5-2b-unimerge"]},
            {"name": "rocm", "host_group": "fluxibri-server", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 250.0, "context_window": 16384, "max_inflight": 2, "backend_running": False,
             "models": ["qwen3.5-9b-unimerge"]},
            {"name": "text", "host_group": "local", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 35.0, "context_window": 8192, "max_inflight": 1, "backend_running": False,
             "models": ["mlx-community/gemma-4-12B-it-4bit"]},
            {"name": "t14s-cpu", "host_group": "t14s", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 35.0, "context_window": 8192, "max_inflight": 1, "backend_running": False,
             "models": ["qwen4-35b-a3b"]},
            {"name": "pi-worker", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 27.0, "context_window": 0, "max_inflight": 1, "backend_running": False,
             "models": ["qwen4-35b-a3b-tarkh"]},
            {"name": "smolswarm", "host_group": "local", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 35.0, "context_window": 32768, "max_inflight": 2, "backend_running": False,
             "models": ["smolswarm-9b"]},
            {"name": "t14s-npu", "host_group": "t14s", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 20.0, "context_window": 16384, "max_inflight": 1, "backend_running": True,
             "models": ["qwen3.5-9b"]},
            {"name": "t14s-lfm3", "capability": "text", "text_only": False, "circuit_open": False,
             "draw_w": 15.0, "context_window": 16384, "max_inflight": 1, "backend_running": False,
             "models": ["qwen3.5-4b"]},
        ]
    }


def _sunny_power(surplus_w=9900.0, allowed=True):
    return {"decision": {"allowed": allowed, "surplus_w": surplus_w, "tier": "large"}}


class BurstSwarmTest(unittest.TestCase):
    def test_select_plan_picks_fast_draft_cross_family_verifier_and_high_context_synth(self):
        plan = select_burst_plan(_sunny_power(), _live_channels())
        self.assertIsNotNone(plan)
        self.assertEqual(plan.draft.channel, "rocm")
        self.assertEqual(plan.draft.family, "qwen")
        self.assertEqual(plan.verifier.channel, "text")
        self.assertEqual(plan.verifier.family, "gemma")
        self.assertNotEqual(plan.verifier.family, plan.draft.family)
        self.assertEqual(plan.synth.channel, "rocm")
        self.assertNotEqual(plan.synth.host_group, plan.verifier.host_group)
        self.assertTrue(all(w.channel not in ("jetson", "t14s-lfm3") for w in plan.candidates))

    def test_select_plan_skips_when_surplus_is_low_or_refused(self):
        self.assertIsNone(select_burst_plan(_sunny_power(surplus_w=120.0), _live_channels()))
        self.assertIsNone(select_burst_plan(_sunny_power(surplus_w=9900.0, allowed=False), _live_channels()))

    def test_model_family_distinguishes_major_families(self):
        self.assertEqual(model_family("mlx-community/gemma-4-12B-it-4bit"), "gemma")
        self.assertEqual(model_family("qwen3.5-9b-unimerge"), "qwen")
        self.assertEqual(model_family("smolswarm-9b"), "smol")

    def test_decompose_search_queries_builds_focused_subqueries(self):
        question = (
            'Wir wollen im August Wärmepumpen "Atlas" für Altbau vergleichen: '
            "Luft-Wasser, Erdwärme, Förderung, Stromverbrauch, Lautstärke und Wartung. "
            "Bitte erzeuge eine gute Übersicht mit Bildern aus deiner Recherche und Quellen."
        )
        queries = decompose_search_queries(question)
        self.assertGreaterEqual(len(queries), 2)
        self.assertLessEqual(len(queries), 3)
        joined = " | ".join(queries).lower()
        self.assertIn("wärmepumpen", joined)
        self.assertIn("förderung", joined)
        self.assertIn("wartung", joined)
        self.assertNotIn("atlas", joined)
        self.assertNotIn("bildern", joined)
        self.assertNotIn("quellen", joined)
        self.assertNotIn("campingplatz", joined)

    def test_personal_media_does_not_block_research_images(self):
        question = (
            'Wir wollen im August mit unserem T4 Camper "Bo" nach Südwestschweden fahren. '
            "Bitte erzeuge eine gute Reiseroute für 2 Wochen. "
            "Grerne mit Bildenr aus deiner Recherche und Kartneausschnitten."
        )
        self.assertNotIn("web_search", tool_prohibitions(question))
        req = ToolIntent()._tool_for_turn(question.lower(), has_context=False)
        plan = plan_turn(question, tools=("web_search", "web_fetch", "note_write"), required_tool=req)
        self.assertEqual(plan.tools, ("web_search",))
        self.assertEqual(plan.floor, "large")
        self.assertTrue(rich_answer_requested(question))
        # Genuine personal photos stay blocked.
        self.assertIn("web_search", tool_prohibitions("Zeige mir Bilder aus meiner Galerie."))
        self.assertIn("web_search", tool_prohibitions("Zeige mir Fotos von unserem Urlaub."))

    def test_should_use_burst_swarm_respects_privacy_and_opt_out(self):
        base = dict(
            plan_floor="large",
            features=("analysis",),
            tools=("web_search",),
            denied_tools=(),
        )
        self.assertTrue(should_use_burst_swarm(**base))
        self.assertTrue(should_use_burst_swarm(**{**base, "features": ("long_prompt",)}))
        self.assertFalse(should_use_burst_swarm(**{**base, "features": ("travel_planning",)}))
        self.assertFalse(should_use_burst_swarm(**{**base, "context_private": True}))
        self.assertFalse(should_use_burst_swarm(**{**base, "has_writes": True}))
        self.assertFalse(should_use_burst_swarm(**{**base, "operator_model": "rocm:qwen3.5-9b-unimerge"}))
        with mock.patch.dict("os.environ", {"FLUXIBRI_BURST_SWARM": "0"}):
            self.assertFalse(should_use_burst_swarm(**base))

    def test_run_burst_swarm_executes_all_three_stages(self):
        calls = []
        calls_lock = threading.Lock()
        events = []

        def fake_fetch(url):
            if url.endswith("/power"):
                return _sunny_power()
            if url.endswith("/channels"):
                return _live_channels()
            return {}

        def fake_search(query, collector):
            idx = collector.add(
                f"https://example.org/{abs(hash(query)) % 10000}",
                f"Geprüfte Infos zu {query} in Västra Götaland / Bohuslän.",
            )
            return f"Quelle: https://example.org/p{idx}\nBeleg [{idx}]\nBohuslän Westküste Schweden."

        def fake_post(_base, content, *, model="", **_kw):
            with calls_lock:
                calls.append(model)
            if model.startswith("rocm:") and "VERIFIZIERTE WEB-BELEGE" not in content:
                return 200, {"choices": [{"message": {"content": "Entwurf mit Luleå"}}]}, {
                    "X-Fluxibri-Channel": "rocm", "X-Power-Model": "qwen3.5-9b-unimerge",
                }
            if model.startswith("text:"):
                self.assertIn("Entwurf mit Luleå", content)
                return 200, {"choices": [{"message": {"content": "Fehler: Luleå liegt in Nordschweden."}}]}, {
                    "X-Fluxibri-Channel": "text", "X-Power-Model": "mlx-community/gemma-4-12B-it-4bit",
                }
            self.assertIn("Fehler: Luleå", content)
            return 200, {"choices": [{"message": {"content": "Korrigierte Route in Bohuslän [1]."}}]}, {
                "X-Fluxibri-Channel": "rocm", "X-Power-Model": "qwen3.5-9b-unimerge",
            }

        collector = SourceCollector(rich=True, previews=False)
        result = run_burst_swarm(
            "http://127.0.0.1:8091",
            "Plane eine 2-Wochen Camper-Reiseroute Südwestschweden mit Göteborg, Campingplatz und Kultur.",
            sources=collector,
            post_chat_fn=fake_post,
            search_fn=fake_search,
            fetch_json_fn=fake_fetch,
            emit_live=lambda **kw: events.append(kw),
        )
        self.assertIsNotNone(result)
        self.assertEqual(result.channel, "rocm")
        self.assertEqual(result.verified_by, "text:mlx-community/gemma-4-12B-it-4bit")
        self.assertFalse(result.verifier_skipped)
        self.assertGreaterEqual(result.evidence_count, 1)
        self.assertIn("Bohuslän", result.answer)
        self.assertEqual([w["stage"] for w in result.workers_used], ["draft", "verify", "synth"])
        self.assertEqual([e["stage"] for e in events], ["swarm_burst", "swarm_verify", "swarm_synth"])

    def test_run_burst_swarm_falls_back_gracefully_if_verifier_fails(self):
        def fake_fetch(url):
            return _sunny_power() if url.endswith("/power") else _live_channels()

        def fake_search(query, collector):
            idx = collector.add("https://example.org/westcoast", "Westküste Göteborg Bohuslän.")
            return f"Quelle: https://example.org/westcoast\nBeleg [{idx}]\nWestküste Göteborg."

        def fake_post(_base, _content, *, model="", **_kw):
            if model.startswith("text:"):
                return 503, {}, {}
            return 200, {"choices": [{"message": {"content": "Geprüfte Route [1]."}}]}, {
                "X-Fluxibri-Channel": model.split(":")[0],
                "X-Power-Model": model.split(":", 1)[1],
            }

        collector = SourceCollector(rich=True, previews=False)
        result = run_burst_swarm(
            "http://127.0.0.1:8091",
            "Camper Reiseroute Südwestschweden Göteborg Campingplatz Kultur",
            sources=collector,
            post_chat_fn=fake_post,
            search_fn=fake_search,
            fetch_json_fn=fake_fetch,
        )
        self.assertIsNotNone(result)
        self.assertTrue(result.verifier_skipped)
        self.assertEqual([w["stage"] for w in result.workers_used], ["draft", "synth"])




    def test_qualify_model_avoids_duplicate_channel_prefix(self):
        from harness.burst_swarm import _qualify_model
        self.assertEqual(_qualify_model("rocm", "rocm:qwen3.5-9b-unimerge"), "rocm:qwen3.5-9b-unimerge")
        self.assertEqual(_qualify_model("text", "mlx-community/gemma-4-12B-it-4bit"), "text:mlx-community/gemma-4-12B-it-4bit")

    def test_find_out_of_range_citations_flags_phantom_numbers(self):
        from fluxibri.answer_sources import find_out_of_range_citations
        self.assertEqual(find_out_of_range_citations("Fakten [1], Preis [4], Liste [2, 5].", 3), [4, 5])
        self.assertEqual(find_out_of_range_citations("Nur [1] und [2,3].", 3), [])
        self.assertEqual(find_out_of_range_citations("Unbelegt [1].", 0), [1])

    def test_decompose_search_queries_keeps_umlauts_and_drops_filler_words(self):
        question = (
            "Wir wollen bitte gerne mit unserem Team in Südwestschweden "
            "Göteborg, Natur, Kultur und Förderung vergleichen."
        )
        queries = decompose_search_queries(question)
        self.assertGreaterEqual(len(queries), 2)
        joined = " | ".join(queries)
        self.assertIn("Südwestschweden", joined)
        self.assertIn("Göteborg", joined)
        self.assertIn("Förderung", joined)
        self.assertNotIn("Suedwestschweden", joined)
        self.assertNotIn("wollen", joined.lower())
        self.assertNotIn("gerne", joined.lower())
        self.assertNotIn("unserem", joined.lower())
        self.assertNotIn("Sehenswürdigkeiten", joined)

    def test_select_plan_allows_text_only_worker_for_pure_text_burst(self):
        channels = {
            "channels": [
                {"name": "pi-worker", "host_group": "pi2", "capability": "text", "text_only": True,
                 "circuit_open": False, "draw_w": 27.0, "context_window": 0, "max_inflight": 1,
                 "backend_running": True, "models": ["qwen4-35b-a3b-tarkh"]},
                {"name": "text", "host_group": "local", "capability": "text", "text_only": False,
                 "circuit_open": False, "draw_w": 35.0, "context_window": 8192, "max_inflight": 1,
                 "backend_running": False, "models": ["mlx-community/gemma-4-12B-it-4bit"]},
            ]
        }
        plan = select_burst_plan(_sunny_power(), channels)
        self.assertIsNotNone(plan)
        self.assertIn("pi-worker", {plan.draft.channel, plan.synth.channel})
        self.assertEqual(plan.verifier.channel, "text")




    def test_source_url_rejects_empty_youtube_watch_link(self):
        from fluxibri.answer_sources import source_url
        self.assertEqual(source_url("https://www.youtube.com/watch?v="), "")
        self.assertEqual(source_url("https://www.youtube.com/watch?v=dQw4w9WgXcQ"), "https://www.youtube.com/watch?v=dQw4w9WgXcQ")



    def test_read_source_blocks_preserves_all_pages_and_dedupes_urls(self):
        from fluxibri.search_core import read_source_blocks
        from harness.burst_swarm import _format_evidence
        raw = (
            "Quelle: https://example.org/a/\nBeleg [1]\n" + ("Bohuslän " * 40) + "\n\n"
            "Quelle: https://example.org/b\nBeleg [2]\n" + ("Kosterhavet " * 40)
            + "\n\nSuchtreffer (nicht verifiziert):\n1. https://noise.invalid/"
        )
        blocks = read_source_blocks(raw, max_chars=2000)
        self.assertEqual(len(blocks), 2)
        self.assertIn("Beleg [1]", blocks[0])
        self.assertIn("Beleg [2]", blocks[1])
        dup_raw = "Quelle: https://EXAMPLE.org/a\nBeleg [1]\nAnderer Anfang aber gleiche Seite."
        merged = _format_evidence([("q1", raw), ("q2", dup_raw)], max_chars=4000)
        self.assertEqual(merged.count("Beleg [1]"), 1)
        self.assertIn("Beleg [2]", merged)

    def test_select_plan_supports_fast_same_gpu_verifier_opt_in(self):
        plan = select_burst_plan(_sunny_power(), _live_channels(), prefer_fast_verifier=True)
        self.assertIsNotNone(plan)
        self.assertEqual(plan.draft.channel, "rocm")
        self.assertEqual(plan.verifier.channel, "rocm")
        self.assertEqual(plan.synth.channel, "rocm")

    def test_decompose_search_queries_preserves_dates_years_and_non_travel_months(self):
        dated = decompose_search_queries("Welche Veranstaltungen gibt es am 27.12.2026 in Hamburg?")
        self.assertTrue(dated)
        self.assertIn("27.12.2026", dated[0])
        self.assertIn("Hamburg", dated[0])

        prose = decompose_search_queries("Konzertprogramm am 27. Dezember 2026 in Bremen vergleichen")
        self.assertTrue(prose)
        self.assertIn("27. Dezember 2026", prose[0])

        partial = decompose_search_queries("Was ist am 27.12. in Lübeck geöffnet?")
        self.assertTrue(partial)
        self.assertIn("27.12.", partial[0])

        monthly = decompose_search_queries("Welche Ausstellungen laufen im Dezember in Hamburg?")
        self.assertTrue(monthly)
        self.assertIn("Dezember", monthly[0])

        dated_travel = decompose_search_queries(
            "Camper Reiseroute Südwestschweden im August 2026 mit Göteborg und Natur."
        )
        self.assertTrue(dated_travel)
        self.assertIn("2026", dated_travel[0])
        self.assertIn("August", dated_travel[0])

    def test_run_burst_swarm_forwards_turn_instructions_and_keeps_source_three_for_verifier(self):
        seen_systems = []
        verifier_prompts = []

        def fake_fetch(url):
            return _sunny_power() if url.endswith("/power") else _live_channels()

        def fake_search(query, collector):
            blocks = []
            for idx, (slug, marker) in enumerate((
                ("s1", "ALPHA_SOURCE_ONE"),
                ("s2", "BETA_SOURCE_TWO"),
                ("s3", "GAMMA_SOURCE_THREE"),
            ), 1):
                url = f"https://example.org/{slug}"
                body = f"{marker} " + ("x" * 2400)
                num = collector.add(url, body)
                blocks.append(f"Quelle: {url}\nBeleg [{num}]\n{body}")
            return "\n\n".join(blocks)

        def fake_post(_base, content, *, model="", system_prompt=None, **_kw):
            seen_systems.append((model, system_prompt))
            if model.startswith("text:"):
                verifier_prompts.append(content)
                return 200, {"choices": [{"message": {"content": "Geprüft mit [3]."}}]}, {
                    "X-Fluxibri-Channel": "text", "X-Power-Model": "mlx-community/gemma-4-12B-it-4bit",
                }
            if "VERIFIZIERTE WEB-BELEGE" in content:
                return 200, {"choices": [{"message": {"content": "Antwort mit [3]."}}]}, {
                    "X-Fluxibri-Channel": "rocm", "X-Power-Model": "qwen3.5-9b-unimerge",
                }
            return 200, {"choices": [{"message": {"content": "Entwurf"}}]}, {
                "X-Fluxibri-Channel": "rocm", "X-Power-Model": "qwen3.5-9b-unimerge",
            }

        collector = SourceCollector(rich=False, previews=False)
        ti = "Morgen: Sonntag, 27.12.2026.\nKonfigurierter Installationsstandort: Hamburg."
        result = run_burst_swarm(
            "http://127.0.0.1:8091",
            "Vergleiche die Veranstaltungen morgen am 27.12.2026 in Hamburg.",
            sources=collector,
            post_chat_fn=fake_post,
            search_fn=fake_search,
            fetch_json_fn=fake_fetch,
            system_prompt="Systembasis",
            turn_instructions=ti,
        )
        self.assertIsNotNone(result)
        self.assertEqual(len(seen_systems), 3)
        for _model, sys_prompt in seen_systems:
            self.assertIsNotNone(sys_prompt)
            self.assertIn("Systembasis", sys_prompt)
            self.assertIn("Sonntag, 27.12.2026", sys_prompt)
            self.assertIn("Hamburg", sys_prompt)
        self.assertEqual(len(verifier_prompts), 1)
        # Source 3 starts past char 5000, so raising the verifier slice to 8000 keeps it intact.
        self.assertIn("GAMMA_SOURCE_THREE", verifier_prompts[0])


if __name__ == "__main__":
    unittest.main()
