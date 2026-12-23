import contextlib
import io
import json
import os
from pathlib import Path
import tempfile
import unittest

import unsloth_dataset


def _write_session(state: Path, session_id: str, kind: str, turns):
    directory = state / "sessions"
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / (session_id + ".json")
    path.write_text(json.dumps({"conversation": {
        "id": session_id, "kind": kind, "profile": {}, "turns": turns,
    }}), encoding="utf-8")


def _write_feedback(state: Path, rows):
    (state / "feedback.jsonl").write_text(
        "\n".join(json.dumps(row) for row in rows) + "\n", encoding="utf-8")


class DatasetExportTest(unittest.TestCase):
    def make_state(self, root: Path):
        state = root / "state"
        _write_session(state, "s_aaaaaaaaaaaa", "voice", [
            {"turn_id": "t_1", "user": "Geheime Frage eins",
             "assistant": "Geheime Antwort eins", "at": 1},
            {"turn_id": "t_2", "user": "Schlechte Frage",
             "assistant": "Schlechte Antwort", "at": 2},
            {"turn_id": "t_3", "user": "Unlabeled Frage",
             "assistant": "Unlabeled Antwort", "at": 3},
            {"turn_id": "t_4", "user": "Erinnerung", "assistant": "Erinnerung Antwort",
             "memory_only": True, "at": 4},
            {"turn_id": "t_5", "user": "Fehler", "assistant": "",
             "failure": {"code": "x", "message": "y", "stage": "text"}, "at": 5},
        ])
        _write_session(state, "s_bbbbbbbbbbbb", "text", [
            {"turn_id": "t_6", "user": "Hallo", "assistant": "Welt", "at": 6},
        ])
        _write_feedback(state, [
            {"session_id": "s_aaaaaaaaaaaa", "turn_id": "t_1", "label": "good", "at": 1},
            {"session_id": "s_aaaaaaaaaaaa", "turn_id": "t_2", "label": "bad", "at": 2},
            {"session_id": "s_aaaaaaaaaaaa", "turn_id": "t_4", "label": "good", "at": 4},
            {"session_id": "s_bbbbbbbbbbbb", "turn_id": "t_6", "label": "good", "at": 6},
        ])
        return state

    def test_good_labels_only_and_manifest_keeps_content_private(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            state = self.make_state(root)
            output = root / "training"
            manifest = unsloth_dataset.export_dataset(
                state, output, labels="good", eval_ratio=0.0)
            self.assertEqual(manifest["examples"], {"train": 2, "eval": 0})
            self.assertEqual(manifest["stats"]["skipped"]["bad_label"], 1)
            self.assertEqual(manifest["stats"]["skipped"]["memory_only"], 1)
            self.assertEqual(manifest["stats"]["skipped"]["failure"], 1)
            self.assertEqual(manifest["stats"]["skipped"]["label_filter"], 1)
            rows = [json.loads(line) for line in
                    (output / "train.jsonl").read_text(encoding="utf-8").splitlines()]
            self.assertEqual(len(rows), 2)
            self.assertFalse((output / "eval.jsonl").exists())
            manifest_text = (output / "manifest.json").read_text(encoding="utf-8")
            self.assertNotIn("Geheime", manifest_text)
            self.assertNotIn("Welt", manifest_text)
            self.assertEqual(output.stat().st_mode & 0o777, 0o700)
            self.assertEqual((output / "train.jsonl").stat().st_mode & 0o777, 0o600)
            self.assertEqual((output / "manifest.json").stat().st_mode & 0o777, 0o600)
            self.assertEqual(len(manifest["files"][0]["sha256"]), 64)

    def test_all_labels_include_unlabeled_and_context_turns(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            state = root / "state"
            _write_session(state, "s_cccccccccccc", "text", [
                {"turn_id": "t_1", "user": "Wie spät?", "assistant": "Mittag", "at": 1},
                {"turn_id": "t_2", "user": "Und morgen?", "assistant": "Regen", "at": 2},
                {"turn_id": "t_3", "user": "Falsch?", "assistant": "Nein", "at": 3},
                {"turn_id": "t_4", "user": "Neu?", "assistant": "Ja", "at": 4},
            ])
            _write_feedback(state, [
                {"session_id": "s_cccccccccccc", "turn_id": "t_1", "label": "good", "at": 1},
                {"session_id": "s_cccccccccccc", "turn_id": "t_3", "label": "bad", "at": 3},
            ])
            output = root / "all"
            manifest = unsloth_dataset.export_dataset(
                state, output, labels="all", context_turns=1, eval_ratio=0.5)
            self.assertEqual(manifest["examples"]["train"] + manifest["examples"]["eval"], 3)
            rows_by_user = {}
            for name in ("train.jsonl", "eval.jsonl"):
                path = output / name
                if path.is_file():
                    for line in path.read_text(encoding="utf-8").splitlines():
                        messages = json.loads(line)["messages"]
                        rows_by_user[messages[-2]["content"]] = messages
            self.assertEqual(len(rows_by_user["Und morgen?"]), 4)
            self.assertEqual(rows_by_user["Und morgen?"][0]["content"], "Wie spät?")
            self.assertEqual(len(rows_by_user["Neu?"]), 2)
            self.assertNotIn("Falsch?", rows_by_user)

    def test_memory_only_and_duplicates_can_be_included_or_skipped(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            state = root / "state"
            turn = {"turn_id": "t_1", "user": "Gleich", "assistant": "Text",
                    "memory_only": True, "at": 1}
            _write_session(state, "s_dddddddddddd", "text", [turn])
            _write_session(state, "s_eeeeeeeeeeee", "text", [
                dict(turn, turn_id="t_2")])
            _write_feedback(state, [
                {"session_id": "s_dddddddddddd", "turn_id": "t_1", "label": "good", "at": 1},
                {"session_id": "s_eeeeeeeeeeee", "turn_id": "t_2", "label": "good", "at": 2},
            ])
            output = root / "dedup"
            manifest = unsloth_dataset.export_dataset(
                state, output, labels="good", include_memory_only=True, eval_ratio=0.0)
            self.assertEqual(manifest["examples"]["train"], 1)
            self.assertEqual(manifest["stats"]["skipped"]["duplicate"], 1)

    def test_output_stays_outside_git_and_overwrite_is_explicit(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            state = self.make_state(root)
            inside = unsloth_dataset.REPO / "models" / "forbidden-training-output"
            with self.assertRaises(unsloth_dataset.DatasetError):
                unsloth_dataset.export_dataset(state, inside, eval_ratio=0.0)
            self.assertFalse(inside.exists())
            output = root / "out"
            output.mkdir()
            (output / "keep.txt").write_text("x", encoding="utf-8")
            with self.assertRaises(unsloth_dataset.DatasetError):
                unsloth_dataset.export_dataset(state, output, eval_ratio=0.0)
            (output / "eval.jsonl").write_text("stale\n", encoding="utf-8")
            unsloth_dataset.export_dataset(
                state, output, eval_ratio=0.0, overwrite=True)
            self.assertFalse((output / "eval.jsonl").exists())

    def test_cli_prints_counts_only_and_refuses_empty_selection(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            state = self.make_state(root)
            output = root / "cli-out"
            stdout = io.StringIO()
            with contextlib.redirect_stdout(stdout):
                code = unsloth_dataset.main([
                    "--state-dir", str(state), "--output", str(output),
                    "--labels", "good", "--eval-ratio", "0",
                ])
            self.assertEqual(code, 0)
            self.assertIn('"train": 2', stdout.getvalue())
            self.assertNotIn("Geheime", stdout.getvalue())
            empty = root / "empty-state"
            _write_session(empty, "s_ffffffffffff", "text", [
                {"turn_id": "t_1", "user": "Nur", "assistant": "Unlabeled", "at": 1}])
            stderr = io.StringIO()
            with contextlib.redirect_stderr(stderr):
                code = unsloth_dataset.main([
                    "--state-dir", str(empty), "--output", str(root / "none")])
            self.assertEqual(code, 2)
            self.assertIn("no eligible turns", stderr.getvalue())
            self.assertNotIn("Unlabeled", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
