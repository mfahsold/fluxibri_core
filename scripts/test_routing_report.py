"""The shared routing evidence and its calibration report on synthetic logs."""

import json
from pathlib import Path
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

import routing_report  # noqa: E402
from fluxibri import calibration, routing_evidence  # noqa: E402
from fluxibri.task_profile import required_tier  # noqa: E402

VOICE = "\n".join([
    json.dumps({"event": "task.requirement", "turn_id": "t_1",
                "required_tier": "large", "granted_tier": "large",
                "features": "analysis", "switched_model": "big"}),
    json.dumps({"event": "brain.pi_done", "turn_id": "t_1",
                "served_model": "big", "request_id": "r_1"}),
    json.dumps({"event": "task.requirement", "turn_id": "t_2",
                "required_tier": "small", "granted_tier": "small",
                "features": None, "switched_model": None}),
    json.dumps({"event": "brain.pi_done", "turn_id": "t_2",
                "served_model": "small", "request_id": "r_2"}),
    json.dumps({"event": "task.requirement", "turn_id": "t_3",
                "required_tier": "large", "granted_tier": "large",
                "features": "analysis", "switched_model": "big"}),
    "not json",
])

FEEDBACK = "\n".join([
    json.dumps({"turn_id": "t_1", "label": "bad"}),
    json.dumps({"turn_id": "t_2", "label": "good"}),
    json.dumps({"turn_id": "t_3", "label": "good"}),
])


class RoutingEvidenceTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.voice = self.root / "voice.jsonl"
        self.voice.write_text(VOICE, encoding="utf-8")
        self.feedback = self.root / "feedback.jsonl"
        self.feedback.write_text(FEEDBACK, encoding="utf-8")
        self.turns = routing_evidence.turn_rows(
            routing_evidence.read_rows([self.voice]))
        self.labels = routing_evidence.read_labels(self.feedback)

    def table(self, **kwargs):
        return routing_report.build_table(
            routing_evidence.collect(self.turns, self.labels), **kwargs)

    def test_turns_merge_requirement_served_model_and_request_id(self):
        self.assertEqual(sorted(self.turns), ["t_1", "t_2", "t_3"])
        self.assertEqual(self.turns["t_1"]["served_model"], "big")
        self.assertEqual(self.turns["t_1"]["request_id"], "r_1")
        self.assertEqual(self.turns["t_1"]["features"], ["analysis"])

    def test_served_tier_is_inferred_from_grant_and_switch(self):
        self.assertEqual(routing_evidence.served_tier(self.turns["t_1"]), "large")
        self.assertEqual(routing_evidence.served_tier(self.turns["t_2"]), "small")
        self.assertEqual(routing_evidence.served_tier({"granted_tier": ""}),
                         "")

    def test_labels_group_by_feature_bucket(self):
        buckets = routing_evidence.collect(self.turns, self.labels)
        self.assertEqual(buckets["analysis"]["large"], {"n": 1, "bad": 1})
        self.assertEqual(buckets["short_conversation"]["small"],
                         {"n": 1, "bad": 0})

    def test_summary_is_the_compact_view_stats_renders(self):
        summary = routing_evidence.summary(
            {**self.turns, "t_empty": {}}, self.labels)
        self.assertEqual(summary["turns"], 3)
        self.assertEqual(summary["switched"], 2)
        self.assertEqual(summary["limited"], 0)
        self.assertEqual(summary["served_models"], {"big": 1, "small": 1})
        self.assertEqual(summary["feedback"]["good"], 2)
        self.assertEqual(summary["feedback"]["bad"], 1)
        self.assertEqual(summary["feedback"]["by_bucket"]["analysis"],
                         {"good": 1, "bad": 1})
        self.assertEqual(summary["feedback"]["by_bucket"]["short_conversation"],
                         {"good": 1, "bad": 0})

    def test_a_bucket_moves_only_with_enough_evidence(self):
        decided = self.table(alpha=1.0, min_samples=1)["buckets"]
        self.assertEqual(decided["analysis"]["tier"], "large")
        self.assertEqual(decided["short_conversation"]["tier"], "small")
        # With the default minimum, one turn is not evidence.
        self.assertEqual(self.table()["buckets"]["short_conversation"]["tier"], "")

    def test_the_measured_table_only_promotes_with_verified_counts(self):
        table = {"schema": 1, "buckets": {
            "analysis": {"tier": "small", "n_small": 200, "bad_small": 0},
            "short_conversation": {"tier": "large", "n_large": 100, "bad_large": 0,
                                   "n_small": 100, "bad_small": 30}}}
        self.assertEqual(calibration.choose_tier(required_tier("Dossier über Fusion"), table).tier, "large")
        chosen = calibration.choose_tier(required_tier("Hallo"), table)
        self.assertEqual(chosen.tier, "large")
        self.assertEqual(chosen.reason, "calibrated")
        table["buckets"]["short_conversation"].update(bad_large=20, ucb_large=0.01)
        self.assertEqual(calibration.choose_tier(required_tier("Hallo"), table).tier, "small")
        table["buckets"]["short_conversation"].update(bad_large=0, n_small=0, bad_small=0)
        self.assertEqual(calibration.choose_tier(required_tier("Hallo"), table).tier, "small")
        # No table, no override.
        self.assertEqual(calibration.choose_tier(
            required_tier("Dossier über Fusion"), {}).tier, "large")

    def test_an_unusable_table_is_ignored(self):
        path = self.root / "broken.json"
        path.write_text('{"schema": 99, "buckets": {}}', encoding="utf-8")
        self.assertEqual(calibration.load(path), {})
        path.write_text("not json", encoding="utf-8")
        self.assertEqual(calibration.load(path), {})

    def test_wilson_bound_is_honest_at_the_edges(self):
        self.assertEqual(calibration.wilson_upper(0, 0), 1.0)
        self.assertLess(calibration.wilson_upper(0, 100), 0.1)
        self.assertEqual(calibration.wilson_upper(100, 100), 1.0)
        self.assertLess(calibration.wilson_upper(0, 100),
                        calibration.wilson_upper(0, 5))

    def test_render_names_counts_not_content(self):
        text = routing_report.render(self.table(alpha=1.0, min_samples=1))
        self.assertIn("analysis", text)
        self.assertIn("Routing-Kalibrierung", text)

    def test_ask_done_events_aggregate_swarm_guard_and_channel_telemetry(self):
        rows = [
            {"event": "ask.done", "turn_id": "a_1", "features": ["travel_planning", "analysis"],
             "required_tier": "large", "served_model": "qwen3.5-9b-unimerge",
             "served_channel": "rocm", "served_tier": "large", "elapsed_ms": 4200,
             "swarm_burst": {"worker_count": 3, "verified_by": "text:gemma-4-12b",
                             "verifier_skipped": False, "evidence_count": 6},
             "unverified_urls_count": 2, "workspace_note": True},
            {"event": "ask.done", "turn_id": "a_2", "features": ["short"],
             "required_tier": "small", "served_model": "qwen3.5-2b-unimerge",
             "served_channel": "jetson", "served_tier": "small", "elapsed_ms": 1800,
             "unverified_urls_count": 0, "workspace_note": False},
        ]
        turns = routing_evidence.turn_rows(rows)
        summary = routing_evidence.summary(turns, {"a_1": "good"})
        self.assertEqual(summary["turns"], 2)
        self.assertEqual(summary["served_channels"], {"rocm": 1, "jetson": 1})
        self.assertEqual(summary["elapsed_ms_p50"], 3000.0)
        self.assertEqual(summary["swarm_burst"], {
            "runs": 1, "verified": 1, "verifier_skipped": 0, "evidence_total": 6})
        self.assertEqual(summary["unverified_urls"], {"turns": 1, "total": 2})
        self.assertEqual(summary["workspace_notes"], 1)
        self.assertEqual(routing_evidence.served_tier(turns["a_1"]), "large")

    def test_append_ask_event_honors_opt_out_and_writes_jsonl(self):
        import os
        from unittest import mock
        log_path = self.root / "ask-events.jsonl"
        with mock.patch.dict(os.environ, {"FLUXIBRI_ASK_LOG": "0"}):
            self.assertIsNone(routing_evidence.append_ask_event({"turn_id": "x"}, state_dir=self.root))
        with mock.patch.dict(os.environ, {"FLUXIBRI_ASK_LOG": str(log_path)}):
            written = routing_evidence.append_ask_event(
                {"turn_id": "a_9", "served_channel": "rocm", "elapsed_ms": 512},
                state_dir=self.root)
        self.assertEqual(written, log_path)
        parsed = list(routing_evidence.read_rows([log_path]))
        self.assertEqual(len(parsed), 1)
        self.assertEqual(parsed[0]["event"], "ask.done")
        self.assertEqual(parsed[0]["turn_id"], "a_9")


if __name__ == "__main__":
    unittest.main()
