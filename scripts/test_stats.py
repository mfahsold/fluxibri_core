"""Statistics tests on synthetic logs; no host state is read."""

import json
from pathlib import Path
import tempfile
import unittest

import stats

GATE_LOG = """\
2026-12-09T10:00:00Z gate.request capability=text requested=lfm3-1.7b model=lfm3-1.7b channel=t14s-lfm3 tier=large allowed=true surplus_w=9900.0 reason="surplus covers a batch run" named="named model kept" id=r_1 job_class=interactive bypass=false max_tokens=1024 messages=2 tools=0 stream=false
2026-12-09T10:00:01Z gate.forward id=r_1 channel=t14s-lfm3 status=200 stream=false duration_ms=1200
2026-12-09T10:01:00Z gate.request capability=text requested=x model=gemma4-e2b channel=jetson tier=small allowed=false surplus_w=-220.0 reason="no production, battery below floor" retry_after_s=300 id=r_2 job_class=interactive bypass=false
2026-12-09T10:02:00Z gate.session id=r_3 action=start capability=voice grant=g_1 channel=voice model=chain allowed=true seconds=600
2026-12-09T10:02:30Z gate.session id=r_4 action=renew grant=g_1 allowed=true seconds_left=590
2026-12-09T10:03:00Z gate.session id=r_5 action=end grant=g_1 released=true
2026-12-09T10:04:00Z gate.request capability=text requested=big model=big channel=dear tier=small allowed=true named="named channel above the granted watts" id=r_6 job_class=interactive bypass=false
"""

VOICE_LOG = """\
{"ts":"2026-12-09T10:00:05+00:00","event":"turn.complete","asr_ms":1000,"brain_ms":4000,"total_ms":6000,"first_audio_ms":1500}
{"ts":"2026-12-09T10:00:06+00:00","event":"tool.complete","tool":"web_search","duration_ms":700,"error":null}
{"ts":"2026-12-09T10:00:07+00:00","event":"tool.complete","tool":"note_write","duration_ms":20,"error":"boom"}
{"ts":"2026-12-09T10:00:08+00:00","event":"brain.failed"}
{"ts":"2026-12-09T10:00:09+00:00","event":"task.requirement","turn_id":"t_v","required_tier":"large","granted_tier":"large","features":"analysis","switched_model":"big"}
{"ts":"2026-12-09T10:00:10+00:00","event":"brain.pi_done","turn_id":"t_v","served_model":"big","request_id":"r_v"}
{"kaputt": 1
"""

RECORDS = [
    {"conversation": {"id": "s_1", "updated_at": 100.0, "turns": [1, 2]},
     "lease": {"lifecycle": "closed"}},
    {"id": "s_2", "kind": "voice", "updated_at": 200.0,
     "turns": [1, 2, 3], "lifecycle": "failed"},
]


class StatsTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = Path(self.tmp.name)
        self.gate = root / "gate.log"
        self.gate.write_text(GATE_LOG, encoding="utf-8")
        self.voice = root / "voice.jsonl"
        self.voice.write_text(VOICE_LOG, encoding="utf-8")

    def report(self, cutoff=None, records=RECORDS, url="", labels_path=None):
        return stats.summarize([self.gate], [self.voice], records,
                               cutoff=cutoff, url=url, labels_path=labels_path)

    def test_gate_lines_aggregate_with_quoted_reasons(self):
        report = self.report()
        requests = report["requests"]
        self.assertEqual(requests["total"], 3)
        self.assertEqual(requests["allowed"], 2)
        self.assertEqual(requests["refused"], 1)
        self.assertEqual(requests["by_channel"],
                         {"t14s-lfm3": 1, "jetson": 1, "dear": 1})
        self.assertEqual(requests["refused_reasons"],
                         {"no production, battery below floor": 1})
        self.assertEqual(requests["named_kept"], 1)
        self.assertEqual(requests["named_rejected"], 1)
        upstream = report["upstream"]
        self.assertEqual(upstream["count"], 1)
        self.assertEqual(upstream["statuses"], {"200": 1})
        self.assertEqual(upstream["latency_ms"], {"t14s-lfm3": [1200.0]})

    def test_voice_lines_aggregate_turns_tools_and_failures(self):
        report = self.report()
        self.assertEqual(report["voice_sessions"],
                         {"started": 1, "renewed": 1, "ended": 1, "refused": 0})
        self.assertEqual(report["turns"]["count"], 1)
        self.assertEqual(report["turns"]["brain_ms"], [4000.0])
        self.assertEqual(report["tools"]["by_name"],
                         {"web_search": 1, "note_write": 1})
        self.assertEqual(report["tools"]["errors"], 1)
        self.assertEqual(report["failures"], {"brain.failed": 1})

    def test_routing_and_feedback_join_into_the_report(self):
        labels = Path(self.tmp.name) / "feedback.jsonl"
        labels.write_text(json.dumps({"turn_id": "t_v", "label": "bad"}) + "\n",
                          encoding="utf-8")
        routing = self.report(labels_path=labels)["routing"]
        self.assertEqual(routing["turns"], 1)
        self.assertEqual(routing["switched"], 1)
        self.assertEqual(routing["served_models"], {"big": 1})
        self.assertEqual(routing["feedback"]["bad"], 1)
        self.assertEqual(routing["feedback"]["by_bucket"]["analysis"],
                         {"good": 0, "bad": 1})

    def test_records_count_both_formats(self):
        conversations = self.report()["conversations"]
        self.assertEqual(conversations["count"], 2)
        self.assertEqual(conversations["by_lifecycle"],
                         {"closed": 1, "failed": 1})
        self.assertEqual(conversations["turns"], [2, 3])

    def test_window_filters_old_lines(self):
        cutoff = stats.parse_ts("2026-12-09T10:03:30Z")
        report = self.report(cutoff=cutoff)
        self.assertEqual(report["requests"]["total"], 1)  # only the 10:04 line
        self.assertEqual(report["voice_sessions"]["started"], 0)
        self.assertEqual(report["turns"]["count"], 0)

    def test_percentiles_and_empty_samples(self):
        self.assertEqual(stats.percentile([10, 20, 30, 40], 50), 25.0)
        self.assertAlmostEqual(stats.percentile([10, 20, 30, 40], 95), 38.5)
        self.assertEqual(stats.percentile([7], 95), 7.0)
        self.assertIsNone(stats.percentile([], 50))

    def test_since_accepts_durations_and_iso(self):
        cutoff = stats.since_cutoff("24h")
        self.assertAlmostEqual(cutoff, stats.time.time() - 86400, delta=5)
        self.assertEqual(stats.since_cutoff("2026-12-09T10:00:00Z"),
                         stats.parse_ts("2026-12-09T10:00:00Z"))
        self.assertIsNone(stats.since_cutoff(""))

    def test_render_names_what_it_knows(self):
        text = stats.render(self.report())
        self.assertIn("Gate-Anfragen", text)
        self.assertIn("Turns", text)
        self.assertIn("Gespräche", text)
        self.assertNotIn("surplus covers a batch run", text)  # only refusals

    def test_an_unreachable_gate_is_named_not_invented(self):
        self.assertEqual(stats.live_gate("http://127.0.0.1:1"),
                         {"reachable": False})

    def test_energy_is_estimated_from_serving_time_and_live_draw(self):
        from unittest import mock
        live = {"reachable": True, "voice_busy": 0,
                "channels": [{"name": "t14s-lfm3", "draw_w": 15.0,
                              "energy": {}, "wanted": 0}]}
        with mock.patch.object(stats, "live_gate", return_value=live):
            report = self.report(url="http://gate")
        # 15 W over the logged 1.2 s of serving = 0.005 Wh
        self.assertEqual(report["upstream"]["estimated_wh"], {"t14s-lfm3": 0.005})
        text = stats.render(report)
        self.assertIn("Energie (geschätzt)", text)
        self.assertIn("0.005 Wh", text)

    def test_without_a_live_gate_no_energy_is_invented(self):
        report = self.report()
        self.assertEqual(report["upstream"]["estimated_wh"], {})
        self.assertNotIn("Energie (geschätzt)", stats.render(report))

    def test_missing_sources_are_empty_not_errors(self):
        report = stats.summarize([Path(self.tmp.name) / "missing.log"], [], [])
        self.assertEqual(report["requests"]["total"], 0)
        self.assertEqual(report["sources"]["gate_log"], [])


if __name__ == "__main__":
    unittest.main()
