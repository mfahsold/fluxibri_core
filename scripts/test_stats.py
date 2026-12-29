"""Statistics tests on synthetic logs; no host state is read."""

import contextlib
import io
import json
import time
import os
from datetime import datetime, timezone
from pathlib import Path
import tempfile
import unittest
from unittest import mock

import stats
from fluxibri.config import DEFAULT_GATE_URL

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
                         {"started": 1, "renewed": 1, "ended": 1, "refused": 0, "unconfirmed": 0})
        self.assertEqual(report["turns"]["count"], 1)
        self.assertEqual(report["turns"]["brain_ms"], [4000.0])
        self.assertEqual(report["tools"]["by_name"],
                         {"web_search": 1, "note_write": 1})
        self.assertEqual(report["tools"]["errors"], 1)
        self.assertEqual(report["failures"], {"brain.failed": 1})

    def test_pool_peer_is_reported_as_automatic_routing(self):
        self.gate.write_text(
            '2026-12-10T10:00:00Z gate.request channel=peer allowed=true mode=off requested=agent '
            'pool=small pool_peer=true named="configured small model preferred"\n',
            encoding="utf-8")
        requests = self.report()["requests"]
        self.assertEqual(requests["pool_peers"], {"peer": 1})
        self.assertEqual(requests["named_rejected"], 0)
        self.assertEqual(requests["by_route_request"], {"automatic": 1})
        self.assertEqual(requests["by_mode"], {"off": 1})

    def test_incomplete_stream_is_distinct_from_its_http_status(self):
        self.gate.write_text(
            '2026-12-10T10:00:00Z gate.forward channel=peer status=200 stream=true '
            'outcome=upstream_truncated first_data_ms=24 duration_ms=63\n',
            encoding="utf-8")
        upstream = self.report()["upstream"]
        self.assertEqual(upstream["outcomes"], {"upstream_truncated": 1})
        self.assertEqual(upstream["first_data_ms"], {"peer": [24]})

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

    def test_bad_timestamps_and_durations_do_not_corrupt_a_report(self):
        self.gate.write_text(
            'not-a-date gate.request allowed=true\n'
            '2026-12-10T10:00:00Z gate.forward channel=peer status=200 duration_ms=broken first_data_ms=nan\n'
            '2026-12-10T10:00:01Z gate.forward channel=peer status=200 duration_ms=35 first_data_ms=0\n',
            encoding="utf-8")
        self.voice.write_text(json.dumps({"ts": "2026-12-10T10:00:00Z", "event": "turn.complete",
                                          "brain_ms": "invalid", "total_ms": -1}) + "\n", encoding="utf-8")
        report = self.report(cutoff=stats.parse_ts("2026-12-10T09:00:00Z"))
        self.assertEqual(report["requests"]["total"], 0)
        self.assertEqual(report["upstream"]["count"], 2)
        self.assertEqual(report["upstream"]["latency_ms"], {"peer": [35.0]})
        self.assertEqual(report["upstream"]["first_data_ms"], {"peer": [0.0]})
        self.assertEqual(report["turns"]["brain_ms"], [])
        self.assertEqual(report["turns"]["total_ms"], [])

    def test_missing_verdicts_and_failed_release_are_not_reported_as_success(self):
        self.gate.write_text(
            '2026-12-10T10:00:00Z gate.request capability=text\n'
            '2026-12-10T10:00:01Z gate.session action=start\n'
            '2026-12-10T10:00:02Z gate.session action=renew allowed=maybe\n'
            '2026-12-10T10:00:03Z gate.session action=end released=false\n'
            '2026-12-10T10:00:04Z gate.session action=end released=true\n',
            encoding="utf-8")
        report = self.report()
        self.assertEqual(report["requests"]["unknown"], 1)
        self.assertEqual(report["requests"]["refused"], 0)
        self.assertEqual(report["voice_sessions"],
                         {"started": 0, "renewed": 0, "ended": 1, "refused": 0, "unconfirmed": 3})
        self.assertIsNone(stats._duration(True))
        self.assertIsNone(stats._duration(False))
        self.assertEqual(stats._duration(1), 1.0)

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

    def test_invalid_since_fails_before_reading_or_sampling(self):
        for value in ("yesterday-ish", "", "9" * 400 + "d"):
            with self.subTest(value=value), \
                    mock.patch.object(stats, "sample_power") as sample, \
                    mock.patch.object(stats, "summarize") as summarize, \
                    contextlib.redirect_stderr(io.StringIO()), \
                    self.assertRaises(SystemExit) as caught:
                stats.main(["--since", value, "--sample-power"])
            self.assertEqual(caught.exception.code, 2)
            sample.assert_not_called()
            summarize.assert_not_called()

    def test_render_names_what_it_knows(self):
        text = stats.render(self.report())
        self.assertIn("Gate requests", text)
        self.assertIn("Turns", text)
        self.assertIn("Conversations", text)
        self.assertNotIn("surplus covers a batch run", text)  # only refusals

    def test_an_unreachable_gate_is_named_not_invented(self):
        self.assertEqual(stats.live_gate("http://127.0.0.1:1"),
                         {"reachable": False})

    def test_invalid_live_channels_recover_on_next_sample(self):
        payloads = [[], {"channels": "invalid"},
                    {"channels": [None, {"name": []},
                                  {"name": "worker", "draw_w": 20,
                                   "energy": {"used_wh": 1}, "wanted": 2},
                                  {"name": "partial", "draw_w": "invalid",
                                   "energy": [], "wanted": "invalid"}]}]
        with mock.patch.object(stats.urllib.request, "urlopen") as opener:
            response = opener.return_value.__enter__.return_value
            response.read.side_effect = [json.dumps(payload).encode() for payload in payloads]
            self.assertEqual(stats.live_gate("http://gate"),
                             {"reachable": False, "reason": "invalid_response"})
            self.assertEqual(stats.live_gate("http://gate"),
                             {"reachable": False, "reason": "invalid_response"})
            recovered = stats.live_gate("http://gate")
        self.assertTrue(recovered["reachable"])
        self.assertEqual(recovered["invalid_channels"], 2)
        self.assertEqual(recovered["channels"][0], {
            "name": "worker", "draw_w": 20.0, "energy": {"used_wh": 1}, "wanted": 2})
        self.assertEqual(recovered["channels"][1], {
            "name": "partial", "draw_w": None, "energy": None, "wanted": None})
        with mock.patch.object(stats, "live_gate", return_value=recovered):
            self.assertIn("worker 2", stats.render(self.report(url="http://gate")))
        with mock.patch.object(stats, "live_gate", return_value={
                "reachable": False, "reason": "invalid_response"}):
            self.assertIn("gate reply invalid", stats.render(self.report(url="http://gate")))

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
        self.assertIn("energy (estimated)", text)
        self.assertIn("0.005 Wh", text)

    def test_without_a_live_gate_no_energy_is_invented(self):
        report = self.report()
        self.assertEqual(report["upstream"]["estimated_wh"], {})
        self.assertNotIn("energy (estimated)", stats.render(report))

    def test_sampling_uses_configured_gate_and_plain_reports_stay_offline(self):
        state = Path(self.tmp.name)
        config = state / "config.json"
        configured = "http://127.0.0.1:19091"
        config.write_text(json.dumps({"runtime": {"gate_url": configured}}), encoding="utf-8")
        with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(config)}, clear=True), \
                mock.patch.object(stats, "sample_power") as sample, \
                mock.patch.object(stats, "live_gate") as live, \
                contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(stats.main(["--sample-power", "--state-dir", str(state)]), 0)
            sample.assert_called_once_with(configured, state)
            self.assertEqual(stats.main(["--json", "--state-dir", str(state)]), 0)
            live.assert_not_called()

    def test_missing_sources_are_empty_not_errors(self):
        report = stats.summarize([Path(self.tmp.name) / "missing.log"], [], [])
        self.assertEqual(report["requests"]["total"], 0)
        self.assertEqual(report["sources"]["gate_log"], [])

    def test_power_samples_filter_payloads_and_mark_unmeasured_modes(self):
        state = Path(self.tmp.name)
        now = datetime(2026, 12, 10, 12, tzinfo=timezone.utc)
        signals = {"pv_w": 500, "load_w": 120, "battery_soc": 50,
                   "battery_charge_w": 0, "source_url": "private"}
        decision = {"allowed": True, "surplus_w": 280, "tier": "small",
                    "reason": "unpersisted raw text"}
        live = {"mode": "on", "source": "exporter", "signals": signals, "decision": decision,
                "age_s": 1, "voice": {"allowed": False, "busy": False}}
        off = dict(live, mode="off")
        stale = dict(live, error="exporter failure at private LAN endpoint")
        background = dict(live, decision=dict(decision, allowed=False, tier="idle"))
        with mock.patch.object(stats.http.client, "HTTPConnection") as connection:
            response = connection.return_value.getresponse.return_value.__enter__.return_value
            response.status = 200
            response.read.side_effect = [json.dumps(payload) for payload in
                                         (off, stale, live, background)]
            for _ in range(3):
                stats.sample_power(DEFAULT_GATE_URL, state, now)

        calls = connection.return_value.request.call_args_list
        self.assertEqual(calls, [mock.call("GET", "/power?class=interactive")] * 3 +
                         [mock.call("GET", "/power?class=background")])
        path = state / "power-samples" / "2026-12-10.jsonl"
        data = path.read_text(encoding="utf-8")
        self.assertEqual(path.stat().st_mode & 0o777, 0o600)
        self.assertNotIn("private", data)
        self.assertNotIn("raw text", data)
        off_row, stale_row, live_row = map(json.loads, data.splitlines())
        self.assertEqual(off_row["interactive"], {"status": "gate_off"})
        self.assertEqual(stale_row["interactive"], {"status": "exporter_error"})
        self.assertEqual(live_row["interactive"]["surplus_w"], 280)
        self.assertEqual(live_row["interactive"]["signals"]["pv_w"], 500)
        self.assertEqual(stats.power_summary(state, None), {
            "samples": {"gate_off": 1, "exporter_error": 1, "exporter_reported": 1},
            "available": {"interactive": 1, "voice": 1, "background": 1},
            "allowed": {"interactive": 1, "voice": 0, "background": 0},
        })

    def test_simulation_is_logged_separately_from_metered_availability(self):
        state = Path(self.tmp.name)
        simulated = {"mode": "on", "source": "simulated", "age_s": 0,
                     "signals": {"pv_w": 500, "load_w": 120, "battery_soc": 50,
                                 "battery_charge_w": 0},
                     "decision": {"allowed": True}, "voice": {"allowed": True}}
        exporter = dict(simulated, source="exporter", decision={"allowed": False})
        with mock.patch.object(stats.http.client, "HTTPConnection") as connection:
            response = connection.return_value.getresponse.return_value.__enter__.return_value
            response.status = 200
            response.read.side_effect = [json.dumps(payload) for payload in
                                         (simulated, simulated, exporter, simulated)]
            demo = stats.sample_power(DEFAULT_GATE_URL, state)
            stats.sample_power(DEFAULT_GATE_URL, state)

        self.assertEqual(demo["interactive"]["status"], "simulated")
        self.assertEqual(demo["background"]["status"], "simulated")
        self.assertTrue(demo["interactive"]["allowed"])
        self.assertEqual(stats.power_summary(state, None), {
            "samples": {"simulated": 1, "exporter_reported": 1},
            "available": {"interactive": 1, "voice": 1},
            "allowed": {"interactive": 0, "voice": 1},
        })

    def test_unknown_power_source_is_not_counted_as_metered(self):
        state = Path(self.tmp.name)
        unknown = {"mode": "on", "age_s": 0,
                   "signals": {"pv_w": 500, "load_w": 120, "battery_soc": 50,
                               "battery_charge_w": 0},
                   "decision": {"allowed": True}}
        with mock.patch.object(stats.http.client, "HTTPConnection") as connection:
            response = connection.return_value.getresponse.return_value.__enter__.return_value
            response.status = 200
            response.read.return_value = json.dumps(unknown)
            sample = stats.sample_power(DEFAULT_GATE_URL, state)
        self.assertEqual(sample["interactive"]["status"], "unknown_source")
        self.assertNotIn("background", sample)
        self.assertEqual(stats.power_summary(state, None), {
            "samples": {"unknown_source": 1}, "available": {}, "allowed": {},
        })

    def test_power_sample_prunes_only_old_day_files_and_records_unreachable_gate(self):
        state = Path(self.tmp.name)
        directory = state / "power-samples"
        directory.mkdir()
        old = directory / "2026-11-10.jsonl"
        kept = directory / "2026-11-11.jsonl"
        other = directory / "notes.jsonl"
        for path in (old, kept, other):
            path.touch()
        now = datetime(2026, 12, 10, 12, tzinfo=timezone.utc)
        with mock.patch.object(stats.http.client, "HTTPConnection") as connection:
            connection.return_value.request.side_effect = ConnectionRefusedError
            row = stats.sample_power(DEFAULT_GATE_URL, state, now)
        self.assertEqual(row["interactive"], {"status": "gate_unreachable"})
        self.assertFalse(old.exists())
        self.assertTrue(kept.exists())
        self.assertTrue(other.exists())
        self.assertEqual(stats.power_summary(state, now.timestamp() + 1)["samples"], {})

    def test_power_sample_accepts_only_loopback(self):
        with self.assertRaisesRegex(ValueError, "loopback"):
            stats.sample_power("http://192.0.2.1:8091", Path(self.tmp.name))

    def test_session_records_use_the_state_root(self):
        state = Path(self.tmp.name)
        directory = state / "sessions"
        directory.mkdir()
        (directory / "s_1.json").write_text(json.dumps(RECORDS[0]), encoding="utf-8")
        self.assertEqual(stats.session_records(state), RECORDS[:1])
        self.assertEqual(stats.session_records(str(directory)), RECORDS[:1])

    def test_bad_session_records_and_live_draw_do_not_break_report(self):
        state = Path(self.tmp.name)
        directory = state / "sessions"
        directory.mkdir()
        (directory / "s_bad.json").write_text("[]", encoding="utf-8")
        (directory / "s_partial.json").write_text(
            json.dumps({"updated_at": "broken", "turns": 4}), encoding="utf-8")
        rows = stats.session_records(state)
        self.assertEqual(len(rows), 1)
        with mock.patch.object(stats, "live_gate", return_value={
                "reachable": True, "channels": [None, {"name": "peer", "draw_w": "invalid"}]}):
            report = self.report(cutoff=1, records=rows, url="http://gate")
        self.assertEqual(report["conversations"]["count"], 0)
        self.assertEqual(report["upstream"]["estimated_wh"], {})

    def test_partial_or_malformed_power_samples_do_not_count_as_available(self):
        state = Path(self.tmp.name)
        directory = state / "power-samples"
        directory.mkdir()
        path = directory / "2026-12-10.jsonl"
        timestamp = "2026-12-10T12:00:00+00:00"
        rows = [{"ts": timestamp, "interactive": None},
                {"ts": timestamp, "interactive": {"status": ["oops"]}},
                {"ts": timestamp, "interactive": {"status": "gate_off", "allowed": True}},
                {"ts": timestamp, "interactive": {"status": "exporter_reported", "voice": 1},
                 "background": None}]
        path.write_text("\n".join(map(json.dumps, rows)), encoding="utf-8")
        self.assertEqual(stats.power_summary(state, None), {
            "samples": {"gate_off": 1, "exporter_reported": 1},
            "allowed": {}, "available": {},
        })

    def test_ask_log_joins_burst_guard_and_workspace_note_telemetry(self):
        ask_log = Path(self.tmp.name) / "ask-events.jsonl"
        ask_log.write_text(json.dumps({
            "ts": "2026-12-09T10:02:00Z", "event": "ask.done", "turn_id": "a_1",
            "features": ["travel_planning"], "required_tier": "large",
            "served_model": "qwen3.5-9b-unimerge", "served_channel": "rocm",
            "served_tier": "large", "elapsed_ms": 3600,
            "swarm_burst": {"verified_by": "text:gemma-4-12b", "verifier_skipped": False, "evidence_count": 4},
            "unverified_urls_count": 1, "workspace_note": True,
        }) + "\n", encoding="utf-8")
        report = stats.summarize([self.gate], [self.voice], RECORDS, ask_paths=[ask_log])
        self.assertEqual(report["sources"]["ask_log"], [str(ask_log)])
        text = stats.render(report)
        self.assertIn("swarm burst", text)
        self.assertIn("unverified URLs", text)
        self.assertIn("workspace notes", text)
        self.assertIn("ask log 1", text)



    def test_ask_log_renders_swarm_stages_phantom_citations_and_tools(self):
        ask_log = Path(self.tmp.name) / "ask-events.jsonl"
        ask_log.write_text(json.dumps({
            "ts": "2026-12-09T10:03:00Z", "event": "ask.done", "turn_id": "a_2",
            "features": ["travel_planning"], "required_tier": "large",
            "served_model": "qwen3.5-9b-unimerge", "served_channel": "rocm",
            "served_tier": "large", "elapsed_ms": 12400,
            "tools_ran": ["web_search"],
            "out_of_range_citations": [4],
            "swarm_burst": {
                "verified_by": "rocm:qwen3.5-9b-unimerge", "verifier_skipped": False,
                "evidence_count": 3,
                "stages": [
                    {"stage": "draft", "channel": "rocm", "duration_ms": 4000},
                    {"stage": "verify", "channel": "rocm", "duration_ms": 3400},
                    {"stage": "synth", "channel": "rocm", "duration_ms": 5000},
                ],
            },
        }) + "\n", encoding="utf-8")
        report = stats.summarize([self.gate], [self.voice], RECORDS, ask_paths=[ask_log])
        text = stats.render(report)
        self.assertIn("swarm stages", text)
        self.assertIn("verify p50 3400 ms (rocm)", text)
        self.assertIn("phantom citations  1 turns · 1 numbers", text)
        self.assertIn("ask tools          web_search 1", text)


    def test_edgeever_telemetry_summarized_and_rendered(self):
        ee_log = Path(self.tmp.name) / "edgeever-events.jsonl"
        now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
        rows = [
            {"ts": now, "event": "edgeever.status", "ok": True, "duration_ms": 18, "source": "cli"},
            {"ts": now, "event": "edgeever.export", "ok": True, "duration_ms": 210, "source": "burst_swarm"},
            {"ts": now, "event": "edgeever.export", "ok": False, "duration_ms": 95, "error_type": "http_403", "source": "burst_swarm"},
            {"ts": now, "event": "edgeever.resolve", "ok": True, "duration_ms": 1400, "handled": 2, "source": "cli"},
            {"ts": now, "event": "edgeever.login_copy", "ok": True, "source": "cli"},
        ]
        ee_log.write_text("\n".join(json.dumps(r) for r in rows) + "\n", encoding="utf-8")
        report = stats.summarize([self.gate], [self.voice], RECORDS, edgeever_paths=[ee_log])
        ee = report["edgeever"]
        self.assertEqual(ee["events"], 5)
        self.assertEqual(ee["exports_ok"], 1)
        self.assertEqual(ee["exports_err"], 1)
        self.assertEqual(ee["resolves_ok"], 1)
        self.assertEqual(ee["comments_handled"], 2)
        self.assertEqual(ee["status_checks"], 1)
        self.assertEqual(ee["status_unreachable"], 0)
        self.assertEqual(ee["login_copies"], 1)
        self.assertEqual(ee["errors"], {"http_403": 1})
        self.assertEqual(ee["duration_ms_p50"], 152.5)
        rendered = stats.render(report)
        self.assertIn("EdgeEver", rendered)
        self.assertIn("Export 1/2", rendered)
        self.assertIn("http_403 1", rendered)
        self.assertIn("EdgeEver log 1", rendered)

    def test_gate_forward_token_counts_aggregate_and_stay_backwards_compatible(self):
        # Legacy gate logs without token fields emit zero counts and no tokens line.
        legacy = self.report()
        self.assertEqual(legacy["upstream"]["tokens"], {
            "prompt": 0, "completion": 0, "total": 0,
            "requests_with_usage": 0, "by_channel": {},
        })
        self.assertNotIn("    tokens", stats.render(legacy))

        # Modern logs with optional trace_id and prompt/completion tokens aggregate cleanly.
        self.gate.write_text(
            "2026-12-10T10:00:00Z gate.forward id=r_1 trace_id=tr-1 channel=mac-text "
            "status=200 stream=true outcome=complete first_data_ms=30 duration_ms=500 "
            "prompt_tokens=120 completion_tokens=45\n"
            "2026-12-10T10:00:01Z gate.forward id=r_2 trace_id=r_2 channel=mac-text "
            "status=200 stream=false outcome=complete duration_ms=200 "
            "prompt_tokens=80 completion_tokens=20\n"
            "2026-12-10T10:00:02Z gate.forward id=r_3 trace_id=tr-2 channel=rocm "
            "status=200 stream=true outcome=complete duration_ms=900 "
            "prompt_tokens=300 completion_tokens=100\n"
            "2026-12-10T10:00:03Z gate.forward id=r_4 trace_id=r_4 channel=rocm "
            "status=200 stream=false outcome=complete duration_ms=150\n"
            "2026-12-10T10:00:04Z gate.forward id=r_5 trace_id=r_5 channel=rocm "
            "status=200 stream=false outcome=complete duration_ms=100 "
            "prompt_tokens=bad completion_tokens=-5\n",
            encoding="utf-8",
        )
        report = self.report()
        self.assertEqual(report["upstream"]["tokens"], {
            "prompt": 500,
            "completion": 165,
            "total": 665,
            "requests_with_usage": 3,
            "by_channel": {
                "mac-text": {"prompt": 200, "completion": 65, "total": 265, "requests": 2},
                "rocm": {"prompt": 300, "completion": 100, "total": 400, "requests": 1},
            },
        })
        rendered = stats.render(report)
        self.assertIn("665 total (500 prompt · 165 completion · 3 req)", rendered)
        self.assertIn("mac-text 265 (200/65)", rendered)
        self.assertIn("rocm 400 (300/100)", rendered)


if __name__ == "__main__":
    unittest.main()
