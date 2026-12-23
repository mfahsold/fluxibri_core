#!/usr/bin/env python3
"""Train a small LoRA/QLoRA adapter with Unsloth Core on Apple MLX.

Run this script with the isolated worker environment:

    workers/unsloth-text/start.sh prepare
    workers/unsloth-text/.venv/bin/python scripts/unsloth_train.py \
        --model mlx-community/Llama-3.2-1B-Instruct-4bit \
        --dataset local-train.jsonl \
        --output models/unsloth-adapters/demo \
        --max-steps 4

The JSONL input is local operator data. Each line is either
``{"messages": [{"role": "...", "content": "..."}, ...]}`` or
``{"text": "..."}``. Rendering uses the model's own chat template when
``messages`` is present. No network is used unless ``--allow-download`` is
explicitly passed, and no weights or adapters are written into Git.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import time
from typing import Any, Dict, List, Mapping, Optional, Sequence

REPO = Path(__file__).resolve().parents[1]
DEFAULT_MODEL = "mlx-community/Llama-3.2-1B-Instruct-4bit"


class TrainingInputError(ValueError):
    """A local dataset or command-line input error."""


def resolve_dataset_paths(path: Path):
    """Resolve a JSONL file or a dataset directory from unsloth_dataset.py."""
    path = Path(path)
    if path.is_dir():
        train = path / "train.jsonl"
        if not train.is_file():
            raise TrainingInputError("dataset directory has no train.jsonl: %s" % path)
        evaluation = path / "eval.jsonl"
        return train, (evaluation if evaluation.is_file() else None)
    return path, None


def load_examples(path: Path, limit: int = 0) -> List[Dict[str, Any]]:
    """Read and validate JSONL examples without importing ML libraries."""
    path, _ = resolve_dataset_paths(Path(path))
    if not path.is_file():
        raise TrainingInputError("dataset not found: %s" % path)
    examples: List[Dict[str, Any]] = []
    with path.open("r", encoding="utf-8") as handle:
        for line_number, line in enumerate(handle, 1):
            line = line.strip()
            if not line:
                continue
            try:
                value = json.loads(line)
            except ValueError as error:
                raise TrainingInputError("line %d is not valid JSON" % line_number) from error
            if not isinstance(value, dict):
                raise TrainingInputError("line %d must be a JSON object" % line_number)
            if isinstance(value.get("text"), str) and value["text"].strip():
                examples.append({"text": value["text"].strip()})
            elif isinstance(value.get("messages"), list) and value["messages"]:
                messages = value["messages"]
                if not all(isinstance(item, dict) and isinstance(item.get("role"), str)
                           and isinstance(item.get("content"), str) for item in messages):
                    raise TrainingInputError(
                        "line %d messages need string role and content" % line_number)
                examples.append({"messages": messages})
            else:
                raise TrainingInputError(
                    "line %d needs non-empty text or messages" % line_number)
            if limit and len(examples) >= limit:
                break
    if not examples:
        raise TrainingInputError("dataset contains no examples")
    return examples


def render_examples(examples: Sequence[Mapping[str, Any]], tokenizer) -> List[Dict[str, str]]:
    """Render chat examples through the tokenizer template; leave text as-is."""
    rendered: List[Dict[str, str]] = []
    for example in examples:
        if "text" in example:
            rendered.append({"text": str(example["text"])})
            continue
        messages = example["messages"]
        try:
            prompt = tokenizer.apply_chat_template(
                list(messages), tokenize=False, add_generation_prompt=False)
        except TypeError:
            prompt = tokenizer.apply_chat_template(list(messages), tokenize=False)
        if not isinstance(prompt, str) or not prompt.strip():
            raise TrainingInputError("chat template produced an empty example")
        rendered.append({"text": prompt})
    return rendered


def configure_environment(allow_download: bool = False):
    if not allow_download:
        os.environ.setdefault("HF_HUB_OFFLINE", "1")
        os.environ.setdefault("TRANSFORMERS_OFFLINE", "1")
    os.environ.setdefault("HF_HUB_DISABLE_TELEMETRY", "1")
    os.environ.setdefault("TOKENIZERS_PARALLELISM", "false")
    os.environ.setdefault(
        "UNSLOTH_COMPILE_LOCATION",
        str(Path.home() / ".cache" / "fluxibri" / "unsloth-compiled"),
    )


def _file_summary(path: Path) -> Dict[str, Any]:
    if not path.is_file():
        return {"exists": False}
    digest = hashlib.sha256()
    size = 0
    with path.open("rb") as handle:
        while True:
            chunk = handle.read(1024 * 1024)
            if not chunk:
                break
            size += len(chunk)
            digest.update(chunk)
    return {"exists": True, "bytes": size, "sha256": digest.hexdigest()}


def write_artifact_manifest(output: Path, *, backend: str, base_model: str,
                            args, examples: int, eval_examples: int,
                            gguf_files: Sequence[Path] = ()) -> Path:
    """Write a content-free manifest for node promotion outside Git."""
    output = Path(output)
    artifact_files = []
    for path in sorted(output.rglob("*")):
        if not path.is_file():
            continue
        relative = path.relative_to(output).as_posix()
        if relative == "artifact.json" or relative.startswith(".") or ".tmp" in relative:
            continue
        if relative.startswith("gguf/"):
            continue
        summary = _file_summary(path)
        artifact_files.append({"name": relative, "bytes": summary["bytes"],
                               "sha256": summary["sha256"]})
    manifest = {
        "schema": 1,
        "kind": "fluxibri-unsloth-artifact",
        "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "backend": backend,
        "base_model": base_model,
        "training": {
            "examples": int(examples),
            "eval_examples": int(eval_examples),
            "max_steps": int(args.max_steps),
            "max_seq_length": int(args.max_seq_length),
            "lora_rank": int(args.lora_rank),
            "lora_alpha": int(args.lora_alpha),
            "seed": int(args.seed),
        },
        "artifacts": {
            "adapter": {"path": ".", "files": artifact_files},
        },
        "serving": {
            "unsloth_core_mlx": {
                "runtime": "workers/unsloth-text/server.py",
                "model_argument": ".",
                "note": "pass the artifact directory as UNSLOTH_MODEL or --model",
            },
        },
    }
    gguf_entries = []
    for path in sorted(gguf_files):
        path = Path(path)
        summary = _file_summary(path)
        try:
            name = path.relative_to(output).as_posix()
        except ValueError:
            name = path.name
        gguf_entries.append({"name": name, "bytes": summary["bytes"],
                             "sha256": summary["sha256"]})
    if gguf_entries:
        manifest["artifacts"]["gguf"] = {
            "path": "gguf",
            "method": args.gguf_method,
            "files": gguf_entries,
        }
        manifest["serving"]["llama_cpp"] = {
            "runtime": "llama.cpp",
            "files": [entry["name"] for entry in gguf_entries],
            "example_targets": ["jetson-cuda", "t14s-hexagon", "t14s-cpu"],
            "notes": "copy to a node's configured model path and qualify it before switching; Powergate channel contracts stay unchanged",
        }
    path = output / "artifact.json"
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(descriptor, "w", encoding="utf-8") as handle:
        json.dump(manifest, handle, ensure_ascii=False, indent=2, sort_keys=True)
        handle.write("\n")
    os.chmod(path, 0o600)
    return path


def run_training(args) -> Dict[str, Any]:
    """Import Unsloth Core and run the small MLX trainer; return a report."""
    train_path, detected_eval = resolve_dataset_paths(Path(args.dataset).expanduser())
    examples = load_examples(train_path, limit=args.max_examples)
    eval_path = None
    if getattr(args, "eval_dataset", None):
        eval_path, _ = resolve_dataset_paths(Path(args.eval_dataset).expanduser())
    elif detected_eval is not None:
        eval_path = detected_eval
    eval_examples = (load_examples(eval_path, limit=getattr(args, "max_eval_examples", 0))
                     if eval_path is not None else [])
    configure_environment(bool(args.allow_download))
    if args.output is None:
        stamp = time.strftime("%Y%m%d-%H%M%S", time.gmtime())
        output = REPO / "models" / "unsloth-adapters" / ("run-" + stamp)
    else:
        output = Path(args.output).expanduser()
        if not output.is_absolute():
            output = (Path.cwd() / output).resolve()
    if not args.overwrite and output.exists() and any(output.iterdir()):
        raise TrainingInputError("output directory already exists and is not empty: %s" % output)

    started = time.monotonic()
    from unsloth import FastLanguageModel
    from unsloth_zoo.mlx.trainer import MLXTrainer, MLXTrainingConfig
    from datasets import Dataset

    model, tokenizer = FastLanguageModel.from_pretrained(
        model_name=args.model,
        max_seq_length=args.max_seq_length,
        load_in_4bit=True,
    )
    model = FastLanguageModel.get_peft_model(
        model,
        r=args.lora_rank,
        lora_alpha=args.lora_alpha,
        use_rslora=bool(args.use_rslora),
        lora_dropout=0.0,
        bias="none",
        use_gradient_checkpointing="mlx",
        random_state=args.seed,
        max_seq_length=args.max_seq_length,
    )
    rendered = render_examples(examples, tokenizer)
    dataset = Dataset.from_list(rendered)
    eval_dataset = None
    if eval_examples:
        eval_dataset = Dataset.from_list(render_examples(eval_examples, tokenizer))
    config_kwargs = dict(
        per_device_train_batch_size=args.batch_size,
        gradient_accumulation_steps=args.gradient_accumulation,
        max_steps=args.max_steps,
        learning_rate=args.learning_rate,
        logging_steps=max(1, args.logging_steps),
        seed=args.seed,
        max_seq_length=args.max_seq_length,
        dataset_text_field="text",
        output_dir=str(output),
        report_to="none",
    )
    if eval_dataset is not None:
        config_kwargs["eval_steps"] = max(1, args.logging_steps)
    config = MLXTrainingConfig(**config_kwargs)
    trainer = MLXTrainer(
        model=model,
        tokenizer=tokenizer,
        train_dataset=dataset,
        eval_dataset=eval_dataset,
        dataset_text_field="text",
        max_seq_length=args.max_seq_length,
        args=config,
    )
    metrics = trainer.train()
    trainer.save_model(str(output))
    elapsed = time.monotonic() - started
    adapter = output / "adapters.safetensors"
    summary = {
        "backend": "unsloth-core-mlx",
        "model": args.model,
        "output": str(output),
        "elapsed_s": round(elapsed, 3),
        "examples": len(examples),
        "eval_examples": len(eval_examples),
        "max_steps": args.max_steps,
        "adapter": _file_summary(adapter),
        "metrics": metrics if isinstance(metrics, dict) else {"result": str(metrics)},
    }
    # Keep report JSON-safe, free of training text and local host names.
    if isinstance(summary["metrics"], dict):
        allowed = (
            "train_loss", "train_runtime", "train_steps", "total_train_steps",
            "trained_tokens", "train_samples_per_second", "train_tokens_per_second",
            "distributed_peak_memory_gb", "compile_enabled", "compile_policy_mode",
            "compile_scope", "distributed_world_size",
        )
        summary["metrics"] = {
            key: summary["metrics"][key]
            for key in allowed
            if key in summary["metrics"]
            and isinstance(summary["metrics"][key], (int, float, str, bool, type(None)))
        }
    gguf_files: List[Path] = []
    if args.export_gguf:
        started_gguf = time.monotonic()
        gguf_dir = output / "gguf"
        gguf_dir.mkdir(parents=True, exist_ok=True)
        model.save_pretrained_gguf(
            str(gguf_dir), tokenizer, quantization_method=args.gguf_method)
        gguf_files = sorted(path for path in gguf_dir.glob("*.gguf"))
        summary["gguf"] = {
            "elapsed_s": round(time.monotonic() - started_gguf, 3),
            "method": args.gguf_method,
            "files": [{"name": path.name, "bytes": path.stat().st_size} for path in gguf_files],
        }
    manifest = write_artifact_manifest(
        output, backend="unsloth-core-mlx", base_model=args.model,
        args=args, examples=len(examples), eval_examples=len(eval_examples),
        gguf_files=gguf_files,
    )
    summary["artifact_manifest"] = str(manifest)
    return summary


def parse_args(argv: Optional[Sequence[str]] = None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--model", default=os.environ.get("UNSLOTH_MODEL", DEFAULT_MODEL))
    parser.add_argument("--dataset", required=True,
                        help="local JSONL file or dataset directory from unsloth_dataset.py")
    parser.add_argument("--eval-dataset", default=None,
                        help="optional eval JSONL file (auto-detected as eval.jsonl in a dataset directory)")
    parser.add_argument("--max-eval-examples", type=int, default=0)
    parser.add_argument("--output", default=None,
                        help="adapter output directory (default models/unsloth-adapters/run-*)")
    parser.add_argument("--max-steps", type=int, default=4)
    parser.add_argument("--max-examples", type=int, default=0)
    parser.add_argument("--batch-size", type=int, default=1)
    parser.add_argument("--gradient-accumulation", type=int, default=1)
    parser.add_argument("--learning-rate", type=float, default=2e-4)
    parser.add_argument("--max-seq-length", type=int, default=512)
    parser.add_argument("--lora-rank", type=int, default=8)
    parser.add_argument("--lora-alpha", type=int, default=16)
    parser.add_argument("--use-rslora", action="store_true")
    parser.add_argument("--seed", type=int, default=3407)
    parser.add_argument("--logging-steps", type=int, default=1)
    parser.add_argument("--allow-download", action="store_true",
                        help="allow a missing model to download from Hugging Face")
    parser.add_argument("--overwrite", action="store_true")
    parser.add_argument("--export-gguf", action="store_true",
                        help="also run Unsloth's llama.cpp GGUF export (may build llama.cpp)")
    parser.add_argument("--gguf-method", default="fast_quantized",
                        help="Unsloth/llama.cpp quantization method, e.g. fast_quantized (Q8_0), "
                             "quantized (Q4_K_M), q4_k_m, q5_k_m, q8_0, not_quantized")
    args = parser.parse_args(argv)
    for name in ("max_steps", "batch_size", "gradient_accumulation", "max_seq_length",
                 "lora_rank", "lora_alpha", "logging_steps"):
        if getattr(args, name) <= 0:
            parser.error("--%s must be positive" % name.replace("_", "-"))
    if args.learning_rate <= 0:
        parser.error("--learning-rate must be positive")
    if args.max_eval_examples < 0:
        parser.error("--max-eval-examples must be non-negative")
    if not re.fullmatch(r"[a-z0-9_]+", str(args.gguf_method)):
        parser.error("--gguf-method must contain only lowercase letters, digits and underscores")
    return args


def main(argv: Optional[Sequence[str]] = None):
    args = parse_args(argv)
    try:
        result = run_training(args)
    except TrainingInputError as error:
        print("unsloth_train: %s" % error, file=sys.stderr)
        return 2
    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
