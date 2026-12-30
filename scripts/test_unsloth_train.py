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

    def test_dataset_directory_resolves_train_and_eval(self):
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp) / "dataset"
            directory.mkdir()
            (directory / "train.jsonl").write_text(json.dumps({"text": "Zug"}) + "\n",
                                                   encoding="utf-8")
            (directory / "eval.jsonl").write_text(json.dumps({"text": "Test"}) + "\n",
                                                  encoding="utf-8")
            train, evaluation = unsloth_train.resolve_dataset_paths(directory)
            self.assertEqual(train.name, "train.jsonl")
            self.assertEqual(evaluation.name, "eval.jsonl")
            self.assertEqual(unsloth_train.load_examples(directory)[0]["text"], "Zug")

    def test_artifact_manifest_records_hashes_and_node_runtimes(self):
        from types import SimpleNamespace
        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp)
            (output / "gguf").mkdir()
            (output / "adapters.safetensors").write_bytes(b"adapter-bytes")
            (output / "gguf" / "model-Q8_0.gguf").write_bytes(b"gguf-bytes")
            args = SimpleNamespace(max_steps=2, max_seq_length=256, lora_rank=8,
                                   lora_alpha=16, seed=3407, gguf_method="q8_0")
            path = unsloth_train.write_artifact_manifest(
                output, backend="unsloth-core-mlx", base_model="example/model",
                args=args, examples=3, eval_examples=1,
                gguf_files=[output / "gguf" / "model-Q8_0.gguf"])
            manifest = json.loads(path.read_text(encoding="utf-8"))
            self.assertEqual(manifest["kind"], "fluxibri-unsloth-artifact")
            names = [item["name"] for item in manifest["artifacts"]["adapter"]["files"]]
            self.assertIn("adapters.safetensors", names)
            self.assertEqual(manifest["artifacts"]["gguf"]["method"], "q8_0")
            self.assertIn("llama_cpp", manifest["serving"])
            self.assertEqual(
                manifest["serving"]["unsloth_core_mlx"]["model_argument"], ".")
            self.assertNotIn("adapter-bytes", path.read_text(encoding="utf-8"))

    def test_cli_accepts_llama_cpp_quant_methods(self):
        args = unsloth_train.parse_args([
            "--dataset", "train.jsonl", "--gguf-method", "q4_k_m",
            "--eval-dataset", "eval.jsonl", "--max-eval-examples", "2",
        ])
        self.assertEqual(args.gguf_method, "q4_k_m")
        self.assertEqual(args.eval_dataset, "eval.jsonl")
        with contextlib.redirect_stderr(io.StringIO()), contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(SystemExit):
                unsloth_train.parse_args(["--dataset", "train.jsonl",
                                          "--gguf-method", "Q4_K_M"])

    def test_cli_rejects_non_positive_limits(self):
        with contextlib.redirect_stderr(io.StringIO()), contextlib.redirect_stdout(io.StringIO()):
            with self.assertRaises(SystemExit):
                unsloth_train.parse_args(["--dataset", "x.jsonl", "--max-steps", "0"])
        args = unsloth_train.parse_args([
            "--dataset", "x.jsonl", "--max-steps", "4", "--lora-rank", "8",
        ])
        self.assertEqual(args.max_steps, 4)
        self.assertFalse(args.export_gguf)
        self.assertFalse(args.kv_invariant_targets)

    def test_kv_invariant_targets_flag_and_manifest(self):
        from types import ModuleType, SimpleNamespace
        import sys

        args = unsloth_train.parse_args([
            "--dataset", "train.jsonl", "--kv-invariant-targets",
        ])
        self.assertTrue(args.kv_invariant_targets)
        expected = ("q_proj", "o_proj", "gate_proj", "up_proj", "down_proj")
        self.assertEqual(unsloth_train.KV_INVARIANT_LORA_TARGETS, expected)
        self.assertNotIn("k_proj", unsloth_train.KV_INVARIANT_LORA_TARGETS)
        self.assertNotIn("v_proj", unsloth_train.KV_INVARIANT_LORA_TARGETS)
        self.assertEqual(
            unsloth_train.unsloth_mlx.resolve_lora_target_modules(True),
            list(expected),
        )
        self.assertIsNone(unsloth_train.unsloth_mlx.resolve_lora_target_modules(False))

        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp)
            (output / "adapters.safetensors").write_bytes(b"weights")
            m_args = SimpleNamespace(
                max_steps=2, max_seq_length=256, lora_rank=8, lora_alpha=16,
                seed=3407, gguf_method="q8_0", kv_invariant_targets=True,
            )
            path = unsloth_train.write_artifact_manifest(
                output, backend="unsloth-core-mlx", base_model="example/model",
                args=m_args, examples=2, eval_examples=0,
            )
            manifest = json.loads(path.read_text(encoding="utf-8"))
            self.assertTrue(manifest["training"]["kv_invariant_targets"])
            self.assertEqual(manifest["training"]["lora_target_modules"], list(expected))

            # Verify run_mlx_training passes target_modules strictly when kv_invariant_targets=True.
            peft_calls = []

            class FakeFastLanguageModel:
                @staticmethod
                def from_pretrained(**_kwargs):
                    return object(), object()

                @staticmethod
                def get_peft_model(model, **kwargs):
                    peft_calls.append(kwargs)
                    return model

            class FakeDataset:
                @staticmethod
                def from_list(rows):
                    return rows

            class FakeTrainer:
                def __init__(self, **_kwargs):
                    pass

                def train(self):
                    return {"train_loss": 0.1}

                def save_model(self, _out):
                    pass

            fake_unsloth = ModuleType("unsloth")
            fake_unsloth.FastLanguageModel = FakeFastLanguageModel
            fake_zoo = ModuleType("unsloth_zoo")
            fake_zoo_mlx = ModuleType("unsloth_zoo.mlx")
            fake_zoo_trainer = ModuleType("unsloth_zoo.mlx.trainer")
            fake_zoo_trainer.MLXTrainer = FakeTrainer
            fake_zoo_trainer.MLXTrainingConfig = lambda **kw: kw
            fake_datasets = ModuleType("datasets")
            fake_datasets.Dataset = FakeDataset

            fake_modules = {
                "unsloth": fake_unsloth,
                "unsloth_zoo": fake_zoo,
                "unsloth_zoo.mlx": fake_zoo_mlx,
                "unsloth_zoo.mlx.trainer": fake_zoo_trainer,
                "datasets": fake_datasets,
            }
            with mock.patch.dict(sys.modules, fake_modules):
                unsloth_train.unsloth_mlx.run_mlx_training(
                    model_id="example/model", output=output, examples=[{"text": "hi"}],
                    eval_examples=[], render_examples=lambda ex, _tok: ex,
                    max_seq_length=256, lora_rank=8, lora_alpha=16, use_rslora=False,
                    seed=3407, batch_size=1, gradient_accumulation=1, max_steps=1,
                    learning_rate=2e-4, logging_steps=1, export_gguf=False,
                    gguf_method="q8_0", kv_invariant_targets=True,
                )
                unsloth_train.unsloth_mlx.run_mlx_training(
                    model_id="example/model", output=output, examples=[{"text": "hi"}],
                    eval_examples=[], render_examples=lambda ex, _tok: ex,
                    max_seq_length=256, lora_rank=8, lora_alpha=16, use_rslora=False,
                    seed=3407, batch_size=1, gradient_accumulation=1, max_steps=1,
                    learning_rate=2e-4, logging_steps=1, export_gguf=False,
                    gguf_method="q8_0", kv_invariant_targets=False,
                )
            self.assertEqual(peft_calls[0]["target_modules"], list(expected))
            self.assertNotIn("target_modules", peft_calls[1])

            # Verify run_training forwards kv_invariant_targets and records it in summary & manifest.
            train_file = output / "train.jsonl"
            train_file.write_text(json.dumps({"text": "Hallo"}) + "\n", encoding="utf-8")
            run_out = output / "run-kv"
            captured = {}

            def fake_run_mlx(**kwargs):
                captured.update(kwargs)
                Path(kwargs["output"]).mkdir(parents=True, exist_ok=True)
                (Path(kwargs["output"]) / "adapters.safetensors").write_bytes(b"adapter")
                return {"metrics": {"train_loss": 0.25}, "gguf_files": [], "train_elapsed_s": 0.1}

            cli_args = unsloth_train.parse_args([
                "--dataset", str(train_file),
                "--output", str(run_out),
                "--max-steps", "1",
                "--kv-invariant-targets",
            ])
            with mock.patch.object(unsloth_train.unsloth_mlx, "run_mlx_training", side_effect=fake_run_mlx):
                summary = unsloth_train.run_training(cli_args)
            self.assertTrue(captured["kv_invariant_targets"])
            self.assertTrue(summary["kv_invariant_targets"])
            self.assertEqual(summary["lora_target_modules"], list(expected))
            saved_manifest = json.loads(Path(summary["artifact_manifest"]).read_text(encoding="utf-8"))
            self.assertTrue(saved_manifest["training"]["kv_invariant_targets"])
            self.assertEqual(saved_manifest["training"]["lora_target_modules"], list(expected))

if __name__ == "__main__":
    unittest.main()
