import contextlib
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

import unsloth_train


class TrainHelpersTest(unittest.TestCase):
    def test_jsonl_examples_validate_text_and_messages(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "train.jsonl"
            path.write_text("\n".join([
                json.dumps({"messages": [
                    {"role": "user", "content": "Hallo"},
                    {"role": "assistant", "content": "Hi"},
                ]}),
                json.dumps({"text": "Nur Text"}),
            ]) + "\n", encoding="utf-8")
            examples = unsloth_train.load_examples(path)
            self.assertEqual(len(examples), 2)
            self.assertEqual(examples[1]["text"], "Nur Text")

    def test_invalid_or_empty_dataset_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "bad.jsonl"
            path.write_text("{not json}\n", encoding="utf-8")
            with self.assertRaises(unsloth_train.TrainingInputError):
                unsloth_train.load_examples(path)
            empty = Path(tmp) / "empty.jsonl"
            empty.write_text("\n", encoding="utf-8")
            with self.assertRaises(unsloth_train.TrainingInputError):
                unsloth_train.load_examples(empty)
            bad = Path(tmp) / "shape.jsonl"
            bad.write_text(json.dumps({"messages": [{"role": "user"}]}) + "\n", encoding="utf-8")
            with self.assertRaises(unsloth_train.TrainingInputError):
                unsloth_train.load_examples(bad)

    def test_render_examples_uses_chat_template_and_keeps_text(self):
        class Tokenizer:
            def apply_chat_template(self, messages, tokenize=False, add_generation_prompt=False):
                self.seen = (messages, tokenize, add_generation_prompt)
                return "USER: " + messages[0]["content"]

        tokenizer = Tokenizer()
        rendered = unsloth_train.render_examples([
            {"messages": [{"role": "user", "content": "Hi"}]},
            {"text": "plain"},
        ], tokenizer)
        self.assertEqual(rendered, [{"text": "USER: Hi"}, {"text": "plain"}])
        self.assertEqual(tokenizer.seen, ([{"role": "user", "content": "Hi"}], False, False))

    def test_offline_environment_is_default_and_download_is_explicit(self):
        with mock.patch.dict(os.environ, {}, clear=True):
            unsloth_train.configure_environment(False)
            self.assertEqual(os.environ["HF_HUB_OFFLINE"], "1")
            self.assertEqual(os.environ["TRANSFORMERS_OFFLINE"], "1")
        with mock.patch.dict(os.environ, {}, clear=True):
            unsloth_train.configure_environment(True)
            self.assertNotIn("HF_HUB_OFFLINE", os.environ)
            self.assertNotIn("TRANSFORMERS_OFFLINE", os.environ)

    def test_cli_rejects_non_positive_limits(self):
        with contextlib.redirect_stderr(io.StringIO()), contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(SystemExit):
                unsloth_train.parse_args(["--dataset", "x.jsonl", "--max-steps", "0"])
        args = unsloth_train.parse_args([
            "--dataset", "x.jsonl", "--max-steps", "4", "--lora-rank", "8",
        ])
        self.assertEqual(args.max_steps, 4)
        self.assertFalse(args.export_gguf)

if __name__ == "__main__":
    unittest.main()
