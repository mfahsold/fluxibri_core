"""Vendor adapter for Unsloth Core on Apple MLX.

All third-party imports (Unsloth, mlx-vlm, PIL) stay in this module behind a
small duck-typed interface consumed by ``worker_contract.py`` and
``scripts/unsloth_train.py``. Fluxibri's HTTP contract, validation and
artifact rules remain vendor-neutral and testable without MLX installed.
"""

from __future__ import annotations

import base64
import io
from pathlib import Path
import threading
import time
from typing import Any, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple

from worker_contract import (
    Completion,
    ContextLengthError,
    DEFAULT_MAX_KV_SIZE,
    DEFAULT_MAX_SEQ_LENGTH,
    RequestError,
    StreamUpdate,
    UnsupportedContent,
    _convert_tool_call,
    flatten_messages,
    normalize_messages,
    normalize_tools,
    parse_tool_calls,
)


def decode_data_image(url: str):
    """Decode one inline data:image URL into a PIL image for MLX VLM input."""
    try:
        header, encoded = url.split(",", 1)
    except ValueError as error:
        raise UnsupportedContent("image data URL is malformed") from error
    if not header.lower().startswith("data:image/") or ";base64" not in header.lower():
        raise UnsupportedContent("image data URL must contain base64 image bytes")
    try:
        raw = base64.b64decode(encoded, validate=True)
    except (ValueError, TypeError) as error:
        raise UnsupportedContent("image data URL is not valid base64") from error
    try:
        from PIL import Image
        image = Image.open(io.BytesIO(raw))
        image.load()
    except Exception as error:  # noqa: BLE001 - optional image decoding boundary
        raise UnsupportedContent("image data URL is not a readable image") from error
    return image


def _template_messages(messages):
    flattened, image_urls = flatten_messages(messages)
    return flattened, [decode_data_image(url) for url in image_urls]


class UnslothEngine:
    """Thin model adapter over Unsloth Core's MLX FastLanguageModel API."""

    def __init__(self, model_id: str, *, max_seq_length: int = DEFAULT_MAX_SEQ_LENGTH,
                 max_kv_size: int = DEFAULT_MAX_KV_SIZE,
                 prefill_step_size: Optional[int] = None):
        # Import only the Apache-2.0 Core package here so module import and
        # contract tests do not need the model stack.
        from unsloth import FastLanguageModel
        from unsloth_zoo.mlx.generate import (
            GenerationDefaults,
            GenerationRequest,
            SamplingParams,
            generate_batch,
            stream_batch,
        )

        self.model_id = model_id
        self.max_seq_length = int(max_seq_length)
        self.max_kv_size = int(max_kv_size)
        self.prefill_step_size = (None if prefill_step_size is None
                                  else int(prefill_step_size))
        self._GenerationDefaults = GenerationDefaults
        self._GenerationRequest = GenerationRequest
        self._SamplingParams = SamplingParams
        self._generate_batch = generate_batch
        self._stream_batch = stream_batch
        self._lock = threading.Lock()
        self.model, self.tokenizer = FastLanguageModel.from_pretrained(
            model_name=model_id,
            max_seq_length=self.max_seq_length,
            load_in_4bit=True,
        )
        if not hasattr(self.model, "_tokenizer"):
            self.model._tokenizer = self.tokenizer
        self._pending_image_count = 0
        self.supports_vision = bool(
            hasattr(self.tokenizer, "image_processor")
            or getattr(self.model, "_is_vlm_model", False)
        )
        self._tool_parser = getattr(self.tokenizer, "tool_parser", None)
        self._tool_module = None
        try:
            from mlx_vlm.tools.registry import (
                _infer_tool_parser_from_processor,
                load_tool_module,
            )
            parser_name = _infer_tool_parser_from_processor(self.tokenizer)
            if parser_name:
                self._tool_module = load_tool_module(parser_name)
        except Exception:
            # Tool parsing is optional for models without a known parser; the
            # generic JSON fallback still handles common Python/JSON formats.
            self._tool_module = None
        self._parser_name = None
        if self._tool_module is not None:
            self._parser_name = getattr(self._tool_module, "__name__", "mlx_vlm").split(".")[-1]
        self.version = self._package_version("unsloth")

    @staticmethod
    def _package_version(name: str) -> str:
        try:
            from importlib.metadata import version
            return version(name)
        except Exception:
            return "unknown"

    def describe(self) -> Dict[str, Any]:
        return {
            "backend": "unsloth-core-mlx",
            "unsloth": self.version,
            "model": self.model_id,
            "max_seq_length": self.max_seq_length,
            "max_kv_size": self.max_kv_size,
            "prefill_step_size": self.prefill_step_size,
            "supports_vision": self.supports_vision,
            "tool_parser": self._parser_name,
        }

    @staticmethod
    def _template_args(chat_template_kwargs: Any) -> Dict[str, Any]:
        args: Dict[str, Any] = {}
        if chat_template_kwargs is not None:
            if not isinstance(chat_template_kwargs, Mapping):
                raise RequestError("chat_template_kwargs must be an object")
            args.update(chat_template_kwargs)
        return args

    def _render_prompt(self, normalized, normalized_tools, template_args) -> str:
        if normalized_tools:
            template_args = dict(template_args)
            template_args["tools"] = normalized_tools
        try:
            if self.supports_vision:
                from mlx_vlm.prompt_utils import apply_chat_template as vlm_template
                prompt = vlm_template(
                    self.tokenizer, getattr(self.model, "config", {}), normalized,
                    num_images=self._pending_image_count,
                    add_generation_prompt=True, **template_args,
                )
            else:
                prompt = self.tokenizer.apply_chat_template(
                    normalized, tokenize=False, add_generation_prompt=True, **template_args
                )
        except TypeError as error:
            if normalized_tools:
                raise RequestError(
                    "this model's chat template does not support tools: %s" % error,
                    status=400, code="unsupported_tools", error_type="invalid_request",
                ) from error
            raise RequestError("chat template failed: %s" % error) from error
        if not isinstance(prompt, str) or not prompt:
            raise RequestError("chat template produced an empty prompt", status=400)
        return prompt

    def _count_prompt(self, prompt: str) -> int:
        tokenizer = getattr(self.tokenizer, "tokenizer", self.tokenizer)
        try:
            return len(tokenizer.encode(prompt))
        except Exception:
            try:
                return len(self.tokenizer.encode(prompt))
            except Exception:
                return 0

    def _prepare(self, messages: Any, tools: Any, chat_template_kwargs: Any):
        normalized = normalize_messages(messages, allow_images=self.supports_vision)
        normalized_tools = normalize_tools(tools)
        template_args = self._template_args(chat_template_kwargs)
        template_messages, images = _template_messages(normalized)
        if images and not self.supports_vision:
            raise UnsupportedContent("this model does not support image input")
        if len(images) > 1:
            raise UnsupportedContent("only one image per request is supported")
        self._pending_image_count = len(images)
        try:
            prompt = self._render_prompt(template_messages, normalized_tools, template_args)
        finally:
            self._pending_image_count = 0
        prompt_tokens = self._count_prompt(prompt)
        if prompt_tokens and prompt_tokens > self.max_seq_length:
            raise ContextLengthError(prompt_tokens, self.max_seq_length)
        image = images[0] if images else None
        return normalized, normalized_tools, prompt, image

    def count_tokens(self, messages: Any, *, chat_template_kwargs: Any = None) -> int:
        normalized = normalize_messages(messages, allow_images=self.supports_vision)
        template_messages, images = _template_messages(normalized)
        if len(images) > 1:
            raise UnsupportedContent("only one image per request is supported")
        self._pending_image_count = len(images)
        try:
            prompt = self._render_prompt(template_messages, None,
                                         self._template_args(chat_template_kwargs))
        finally:
            self._pending_image_count = 0
        return self._count_prompt(prompt)

    def _sampling(self, *, max_tokens: int, temperature: float, top_p: float,
                  top_k: int, stop: Tuple[str, ...]):
        kwargs = dict(
            max_tokens=int(max_tokens),
            sampling=self._SamplingParams(
                temperature=float(temperature),
                top_p=float(top_p),
                top_k=int(top_k),
            ),
            stop_strings=tuple(stop),
        )
        if not self.supports_vision:
            # mlx-vlm 0.8.5's batched VLM generator has no KV-window control;
            # the text and vision paths still enforce max_seq_length / room.
            kwargs["max_kv_size"] = self.max_kv_size
        if self.prefill_step_size is not None:
            kwargs["prefill_step_size"] = self.prefill_step_size
        return self._GenerationDefaults(**kwargs)

    def _logit_processor(self, logit_bias: Optional[Mapping[int, float]]):
        if not logit_bias:
            return None
        import mlx.core as mx
        indices = mx.array([int(key) for key in logit_bias.keys()], dtype=mx.int32)
        values = [float(value) for value in logit_bias.values()]

        def processor(_, logits):
            return logits.at[:, indices].add(mx.array(values, dtype=logits.dtype))

        return processor

    def _completion(self, result: Any) -> Completion:
        text = result.text if isinstance(getattr(result, "text", None), str) else ""
        return Completion(
            text=text,
            finish_reason=str(getattr(result, "finish_reason", "stop") or "stop"),
            prompt_tokens=int(getattr(result, "prompt_token_count", 0) or 0),
            completion_tokens=len(getattr(result, "token_ids", ()) or ()),
        )

    def generate(self, messages: Any, *, max_tokens: int = 1024, temperature: float = 0.7,
                 top_p: float = 0.95, top_k: int = 0, stop: Tuple[str, ...] = (),
                 tools: Any = None, chat_template_kwargs: Any = None,
                 logit_bias: Optional[Mapping[int, float]] = None) -> Completion:
        with self._lock:
            _normalized, _tools, prompt, image = self._prepare(
                messages, tools, chat_template_kwargs)
            defaults = self._sampling(
                max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                top_k=top_k, stop=stop,
            )
            processor = self._logit_processor(logit_bias)
            request_kwargs: Dict[str, Any] = {"prompt": prompt}
            if image is not None:
                request_kwargs["image"] = image
            if processor is not None:
                request_kwargs["logits_processors"] = [processor]
            request = self._GenerationRequest(**request_kwargs)
            results = self._generate_batch(self.model, self.tokenizer, [request], defaults=defaults)
            if not results:
                raise RuntimeError("Unsloth MLX returned no generation result")
            return self._completion(results[0])

    def stream(self, messages: Any, *, max_tokens: int = 1024, temperature: float = 0.7,
               top_p: float = 0.95, top_k: int = 0, stop: Tuple[str, ...] = (),
               tools: Any = None, chat_template_kwargs: Any = None,
               logit_bias: Optional[Mapping[int, float]] = None) -> Iterable[StreamUpdate]:
        def run():
            with self._lock:
                _normalized, _tools, prompt, image = self._prepare(
                    messages, tools, chat_template_kwargs)
                defaults = self._sampling(
                    max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                    top_k=top_k, stop=stop,
                )
                processor = self._logit_processor(logit_bias)
                request_kwargs: Dict[str, Any] = {"prompt": prompt}
                if image is not None:
                    request_kwargs["image"] = image
                if processor is not None:
                    request_kwargs["logits_processors"] = [processor]
                request = self._GenerationRequest(**request_kwargs)
                for event in self._stream_batch(
                    self.model, self.tokenizer, [request], defaults=defaults
                ):
                    delta = getattr(event, "delta", "") or ""
                    if delta:
                        yield StreamUpdate(delta=delta)
                    result = getattr(event, "result", None)
                    if result is not None:
                        yield StreamUpdate(result=self._completion(result))
        return run()

    def parse_tool_calls(self, text: str, tools: Optional[Sequence[Mapping[str, Any]]]):
        if not tools:
            return text, []
        if self._tool_module is not None:
            try:
                from mlx_vlm.tools.extractor import process_tool_calls
                result = process_tool_calls(text, self._tool_module, list(tools))
                names = {
                    str(tool["function"]["name"])
                    for tool in tools
                    if isinstance(tool, Mapping) and isinstance(tool.get("function"), Mapping)
                    and isinstance(tool["function"].get("name"), str)
                }
                calls = []
                for call in result.calls:
                    converted = _convert_tool_call(call, names)
                    if converted is not None:
                        calls.append(converted)
                if calls:
                    return (result.remaining_text or "").strip(), calls
            except Exception:
                pass
        return parse_tool_calls(text, tools, None)

    @property
    def tool_parser(self):
        return self._tool_parser




KV_INVARIANT_LORA_TARGETS: Tuple[str, ...] = (
    "q_proj",
    "o_proj",
    "gate_proj",
    "up_proj",
    "down_proj",
)


def resolve_lora_target_modules(kv_invariant_targets: bool = False) -> Optional[List[str]]:
    """Return KV-invariant LoRA target modules when opted in, else None (backend default)."""
    if kv_invariant_targets:
        return list(KV_INVARIANT_LORA_TARGETS)
    return None


def run_mlx_training(*, model_id: str, output: Path, examples, eval_examples,
                     render_examples, max_seq_length: int, lora_rank: int,
                     lora_alpha: int, use_rslora: bool, seed: int,
                     batch_size: int, gradient_accumulation: int,
                     max_steps: int, learning_rate: float, logging_steps: int,
                     export_gguf: bool, gguf_method: str,
                     kv_invariant_targets: bool = False) -> Dict[str, Any]:
    """Run the Unsloth Core MLX trainer/export path for our CLI wrapper."""
    from unsloth import FastLanguageModel
    from unsloth_zoo.mlx.trainer import MLXTrainer, MLXTrainingConfig
    from datasets import Dataset

    started = time.monotonic()
    model, tokenizer = FastLanguageModel.from_pretrained(
        model_name=model_id,
        max_seq_length=max_seq_length,
        load_in_4bit=True,
    )
    peft_kwargs: Dict[str, Any] = dict(
        r=lora_rank,
        lora_alpha=lora_alpha,
        use_rslora=bool(use_rslora),
        lora_dropout=0.0,
        bias="none",
        use_gradient_checkpointing="mlx",
        random_state=seed,
        max_seq_length=max_seq_length,
    )
    target_modules = resolve_lora_target_modules(kv_invariant_targets)
    if target_modules is not None:
        peft_kwargs["target_modules"] = target_modules
    model = FastLanguageModel.get_peft_model(model, **peft_kwargs)
    rendered = render_examples(examples, tokenizer)
    dataset = Dataset.from_list(rendered)
    eval_dataset = None
    if eval_examples:
        eval_dataset = Dataset.from_list(render_examples(eval_examples, tokenizer))
    config_kwargs = dict(
        per_device_train_batch_size=batch_size,
        gradient_accumulation_steps=gradient_accumulation,
        max_steps=max_steps,
        learning_rate=learning_rate,
        logging_steps=max(1, logging_steps),
        seed=seed,
        max_seq_length=max_seq_length,
        dataset_text_field="text",
        output_dir=str(output),
        report_to="none",
    )
    if eval_dataset is not None:
        config_kwargs["eval_steps"] = max(1, logging_steps)
    config = MLXTrainingConfig(**config_kwargs)
    trainer = MLXTrainer(
        model=model,
        tokenizer=tokenizer,
        train_dataset=dataset,
        eval_dataset=eval_dataset,
        dataset_text_field="text",
        max_seq_length=max_seq_length,
        args=config,
    )
    metrics = trainer.train()
    trainer.save_model(str(output))
    train_elapsed = time.monotonic() - started
    gguf_files = []
    gguf_elapsed = None
    if export_gguf:
        started_gguf = time.monotonic()
        gguf_dir = Path(output) / "gguf"
        gguf_dir.mkdir(parents=True, exist_ok=True)
        model.save_pretrained_gguf(
            str(gguf_dir), tokenizer, quantization_method=gguf_method)
        gguf_files = sorted(path for path in gguf_dir.glob("*.gguf"))
        gguf_elapsed = time.monotonic() - started_gguf
    return {
        "metrics": metrics,
        "gguf_files": gguf_files,
        "gguf_elapsed_s": gguf_elapsed,
        "train_elapsed_s": train_elapsed,
    }
