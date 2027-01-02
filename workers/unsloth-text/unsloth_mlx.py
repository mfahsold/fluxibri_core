"""Vendor adapter for Unsloth Core on Apple MLX.

All third-party imports (Unsloth, mlx-vlm, PIL) stay in this module behind a
small duck-typed interface consumed by ``worker_contract.py`` and
``scripts/unsloth_train.py``. Fluxibri's HTTP contract, validation and
artifact rules remain vendor-neutral and testable without MLX installed.
"""

from __future__ import annotations

import base64
import copy
import io
from numbers import Integral
import os
from pathlib import Path
import sys
import threading
import time
from typing import Any, Callable, Dict, Iterable, List, Mapping, Optional, Sequence, Tuple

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


PREFIX_CACHE_ENV = "FLUXIBRI_MLX_PREFIX_CACHE"
MIN_PREFIX_CACHE_TOKENS = 64
MIN_PREFIX_CACHE_CAP = 512
MAX_PREFIX_CACHE_CAP = 4096
_FALSE_ENV_VALUES = frozenset(("0", "false", "off", "no", "disabled"))


def prefix_cache_enabled_by_env(env: Optional[Mapping[str, str]] = None) -> bool:
    """Return False when FLUXIBRI_MLX_PREFIX_CACHE explicitly disables caching."""
    source = os.environ if env is None else env
    raw = source.get(PREFIX_CACHE_ENV, "")
    if not isinstance(raw, str):
        return True
    return raw.strip().lower() not in _FALSE_ENV_VALUES


def compute_max_cached_tokens(max_kv_size: int) -> int:
    """Cap cached prefix length for 16 GB unified memory safety."""
    return min(MAX_PREFIX_CACHE_CAP, max(MIN_PREFIX_CACHE_CAP, int(max_kv_size) // 2))


def longest_common_prefix_length(a: Sequence[int], b: Sequence[int]) -> int:
    """Return the number of leading matching token IDs shared by ``a`` and ``b``."""
    limit = min(len(a), len(b))
    idx = 0
    while idx < limit and a[idx] == b[idx]:
        idx += 1
    return idx


_MLX_IMPORT_FAILED = False


def _try_import_mlx():
    global _MLX_IMPORT_FAILED
    existing = sys.modules.get("mlx.core")
    if existing is not None:
        return existing
    if _MLX_IMPORT_FAILED:
        return None
    try:
        import mlx.core as mx
        return mx
    except Exception:
        _MLX_IMPORT_FAILED = True
        return None


def _default_clear_mlx_cache() -> None:
    mx = _try_import_mlx()
    if mx is None:
        return
    clear = getattr(mx, "clear_cache", None)
    if callable(clear):
        try:
            clear()
        except Exception:
            pass


def _is_mlx_array(value: Any, mx: Any) -> bool:
    if mx is None:
        return False
    array_type = getattr(mx, "array", None)
    return isinstance(array_type, type) and isinstance(value, array_type)


def _clone_tree(value: Any, mx: Any) -> Any:
    """Recursively clone MLX arrays and mutable containers so snapshots stay isolated."""
    if _is_mlx_array(value, mx):
        copied = mx.array(value, dtype=value.dtype) if hasattr(value, "dtype") else mx.array(value)
        contiguous = getattr(mx, "contiguous", None)
        return contiguous(copied) if callable(contiguous) else copied
    if isinstance(value, tuple):
        return tuple(_clone_tree(item, mx) for item in value)
    if isinstance(value, list):
        return [_clone_tree(item, mx) for item in value]
    if isinstance(value, dict):
        return {key: _clone_tree(val, mx) for key, val in value.items()}
    if isinstance(value, bytearray):
        return bytearray(value)
    if isinstance(value, set):
        return {_clone_tree(item, mx) for item in value}
    return value


def _collect_mlx_arrays(value: Any, mx: Any, out: List[Any]) -> None:
    if mx is None:
        return
    if _is_mlx_array(value, mx):
        out.append(value)
    elif isinstance(value, (tuple, list)):
        for item in value:
            _collect_mlx_arrays(item, mx, out)
    elif isinstance(value, dict):
        for item in value.values():
            _collect_mlx_arrays(item, mx, out)


def _eval_mlx_arrays(arrays: Sequence[Any], mx: Any) -> None:
    if mx is None or not arrays:
        return
    eval_fn = getattr(mx, "eval", None)
    if callable(eval_fn):
        eval_fn(*arrays)


def _cache_entry_offset(entry: Any) -> Optional[int]:
    offset = getattr(entry, "offset", None)
    if isinstance(offset, Integral) and not isinstance(offset, bool):
        return int(offset)
    nested = getattr(entry, "caches", None)
    if isinstance(nested, (list, tuple)):
        return _cache_offset(nested)
    return None


def _cache_offset(entries: Sequence[Any]) -> Optional[int]:
    for entry in entries:
        found = _cache_entry_offset(entry)
        if found is not None:
            return found
    return None


def _capture_cache_snapshot(entries: Sequence[Any], mx: Any) -> List[Tuple[str, type, Any]]:
    """Detach and materialize a read-only snapshot of a live prompt cache."""
    snapshot: List[Tuple[str, type, Any]] = []
    arrays: List[Any] = []
    for entry in entries:
        snap_fn = getattr(entry, "prefix_cache_snapshot", None)
        restore_fn = getattr(entry, "prefix_cache_restore", None)
        if callable(snap_fn) and callable(restore_fn):
            payload = _clone_tree(snap_fn(), mx)
            _collect_mlx_arrays(payload, mx, arrays)
            snapshot.append(("snapshot", type(entry), payload))
        elif hasattr(entry, "state") and hasattr(entry, "meta_state"):
            payload = {
                "state": _clone_tree(entry.state, mx),
                "meta_state": _clone_tree(entry.meta_state, mx),
            }
            _collect_mlx_arrays(payload, mx, arrays)
            snapshot.append(("state", type(entry), payload))
        else:
            snapshot.append(("deepcopy", type(entry), copy.deepcopy(entry)))
    _eval_mlx_arrays(arrays, mx)
    return snapshot


def _instantiate_entry(entry_type: type) -> Any:
    try:
        return entry_type()
    except TypeError:
        return entry_type.__new__(entry_type)


def _restore_cache_snapshot(
    snapshot: Sequence[Tuple[str, type, Any]],
    make_cache_fn: Callable[[], List[Any]],
    mx: Any,
) -> List[Any]:
    """Restore a stored snapshot into fresh cache entries without aliasing stored arrays."""
    base_entries: Optional[List[Any]] = None
    try:
        candidate = list(make_cache_fn())
        if len(candidate) == len(snapshot) and all(
            type(fresh) is entry_type
            for fresh, (_kind, entry_type, _payload) in zip(candidate, snapshot)
        ):
            base_entries = candidate
    except Exception:
        base_entries = None

    restored: List[Any] = []
    arrays: List[Any] = []
    for index, (kind, entry_type, payload) in enumerate(snapshot):
        if kind == "deepcopy":
            restored.append(copy.deepcopy(payload))
            continue
        fresh = base_entries[index] if base_entries is not None else _instantiate_entry(entry_type)
        cloned = _clone_tree(payload, mx)
        _collect_mlx_arrays(cloned, mx, arrays)
        if kind == "snapshot":
            fresh.prefix_cache_restore(cloned)
        else:
            fresh.state = cloned["state"]
            fresh.meta_state = cloned["meta_state"]
        restored.append(fresh)
    _eval_mlx_arrays(arrays, mx)
    return restored


def _can_trim_entry(entry: Any, target_offset: int) -> bool:
    nested = getattr(entry, "caches", None)
    if isinstance(nested, (list, tuple)):
        return bool(nested) and all(_can_trim_entry(sub, target_offset) for sub in nested)
    is_trimmable = getattr(entry, "is_trimmable", None)
    trim = getattr(entry, "trim", None)
    if not callable(is_trimmable) or not callable(trim):
        return False
    offset = _cache_entry_offset(entry)
    if offset is None or offset < target_offset:
        return False
    if not bool(is_trimmable()):
        return False
    max_size = getattr(entry, "max_size", None)
    if isinstance(max_size, Integral) and not isinstance(max_size, bool):
        if offset >= int(max_size):
            return False
        idx = getattr(entry, "_idx", None)
        if isinstance(idx, Integral) and not isinstance(idx, bool) and int(idx) != offset:
            return False
    return True


def _try_trim_cache(entries: Sequence[Any], target_offset: int) -> bool:
    """Trim every entry in ``entries`` down to ``target_offset`` or return False."""
    if not entries or target_offset <= 0:
        return False
    if not all(_can_trim_entry(entry, target_offset) for entry in entries):
        return False
    for entry in entries:
        offset = _cache_entry_offset(entry)
        if offset is None:
            return False
        delta = offset - target_offset
        if delta < 0:
            return False
        if delta > 0:
            trimmed = entry.trim(delta)
            if trimmed != delta:
                return False
        if _cache_entry_offset(entry) != target_offset:
            return False
    return True


class _RowPromptCacheState:
    """Per-request ``prompt_cache_state`` adapter for ``unsloth_zoo.mlx.generate.BatchStream``."""

    def __init__(
        self,
        owner: "SingleSlotPrefixCache",
        *,
        prefix_boundary_hint: Optional[int] = None,
        expected_prompt_tokens: Optional[Tuple[int, ...]] = None,
    ) -> None:
        self._owner = owner
        self._prefix_boundary_hint = prefix_boundary_hint
        self._expected_prompt_tokens = expected_prompt_tokens
        self._token_ids: Tuple[int, ...] = ()
        self._opened = False
        self.opened_prefix_tokens: int = 0
        self.checkpointed_tokens: int = 0
        self.prompt_tokens: int = 0

    def open(self, token_ids: Sequence[int]) -> Tuple[List[Any], Tuple[int, ...]]:
        tokens = tuple(int(token) for token in token_ids)
        self._token_ids = tokens
        self.prompt_tokens = len(tokens)
        cache, checkpoint_lengths, reused_prefix = self._owner.open_request(
            tokens,
            prefix_boundary_hint=self._prefix_boundary_hint,
            expected_prompt_tokens=self._expected_prompt_tokens,
            record_history=not self._opened,
        )
        self._opened = True
        self.opened_prefix_tokens = reused_prefix
        return cache, checkpoint_lengths

    def checkpoint(self, token_count: int, cache: Sequence[Any]) -> None:
        if not self._token_ids:
            return
        stored = self._owner.checkpoint_request(self._token_ids, int(token_count), cache)
        if stored:
            self.checkpointed_tokens = int(token_count)


class SingleSlotPrefixCache:
    """Memory-bounded single-slot prefix cache for 16 GB Apple Silicon MLX workers.

    Stores at most one detached KV-cache prefix snapshot (e.g. a static Carrier
    system prompt or shared multi-turn conversation prefix), bounded to
    ``min(4096, max(512, max_kv_size // 2))`` tokens and ``>= 64`` tokens.
    """

    def __init__(
        self,
        make_cache_fn: Callable[[], List[Any]],
        *,
        max_kv_size: int = DEFAULT_MAX_KV_SIZE,
        max_cached_tokens: Optional[int] = None,
        min_prefix_tokens: int = MIN_PREFIX_CACHE_TOKENS,
        clear_cache_fn: Optional[Callable[[], None]] = None,
    ) -> None:
        self._make_cache_fn = make_cache_fn
        self.max_cached_tokens = (
            compute_max_cached_tokens(max_kv_size)
            if max_cached_tokens is None
            else max(1, int(max_cached_tokens))
        )
        self.min_prefix_tokens = max(1, int(min_prefix_tokens))
        self._clear_cache_fn = clear_cache_fn
        self._lock = threading.Lock()
        self._slot_tokens: Tuple[int, ...] = ()
        self._slot_snapshot: Optional[List[Tuple[str, type, Any]]] = None
        self._slot_trimmable: bool = False
        self._previous_tokens: Tuple[int, ...] = ()

    @property
    def cached_token_count(self) -> int:
        with self._lock:
            return len(self._slot_tokens) if self._slot_snapshot is not None else 0

    @property
    def cached_tokens(self) -> Tuple[int, ...]:
        with self._lock:
            return self._slot_tokens if self._slot_snapshot is not None else ()

    @property
    def has_snapshot(self) -> bool:
        with self._lock:
            return self._slot_snapshot is not None

    def _clear_mlx_cache(self) -> None:
        if callable(self._clear_cache_fn):
            self._clear_cache_fn()
        else:
            _default_clear_mlx_cache()

    def clear(self, *, reset_history: bool = True) -> None:
        """Drop any cached snapshot and release unused MLX buffers."""
        with self._lock:
            self._slot_snapshot = None
            self._slot_tokens = ()
            self._slot_trimmable = False
            if reset_history:
                self._previous_tokens = ()
        self._clear_mlx_cache()

    def bind_request(
        self,
        *,
        prefix_boundary_hint: Optional[int] = None,
        expected_prompt_tokens: Optional[Tuple[int, ...]] = None,
    ) -> _RowPromptCacheState:
        return _RowPromptCacheState(
            self,
            prefix_boundary_hint=prefix_boundary_hint,
            expected_prompt_tokens=expected_prompt_tokens,
        )

    @staticmethod
    def _resolve_boundary_hint(
        tokens: Tuple[int, ...],
        hint: Optional[int],
        expected_prompt_tokens: Optional[Tuple[int, ...]],
        max_usable: int,
    ) -> Optional[int]:
        if hint is None:
            return None
        resolved = int(hint)
        if expected_prompt_tokens:
            if len(tokens) == len(expected_prompt_tokens):
                if tokens[:resolved] != expected_prompt_tokens[:resolved]:
                    return None
            elif (
                len(tokens) > len(expected_prompt_tokens)
                and len(tokens) - len(expected_prompt_tokens) <= 2
                and tokens[len(tokens) - len(expected_prompt_tokens):] == expected_prompt_tokens
            ):
                resolved += len(tokens) - len(expected_prompt_tokens)
            else:
                return None
        if resolved <= 0:
            return None
        return min(resolved, max_usable)

    def _choose_checkpoint_target(
        self,
        *,
        tokens: Tuple[int, ...],
        prev_tokens: Tuple[int, ...],
        resolved_hint: Optional[int],
        reused_prefix: int,
        max_usable: int,
    ) -> Optional[int]:
        if max_usable < self.min_prefix_tokens:
            return None
        if resolved_hint is not None:
            capped_hint = min(resolved_hint, max_usable)
            if capped_hint >= self.min_prefix_tokens:
                return capped_hint if capped_hint > reused_prefix else None
        if prev_tokens:
            prev_lcp = min(longest_common_prefix_length(prev_tokens, tokens), max_usable)
            if prev_lcp >= self.min_prefix_tokens:
                return prev_lcp if prev_lcp > reused_prefix else None
        if reused_prefix == 0 and resolved_hint is None:
            return max_usable
        return None

    def open_request(
        self,
        token_ids: Sequence[int],
        *,
        prefix_boundary_hint: Optional[int] = None,
        expected_prompt_tokens: Optional[Tuple[int, ...]] = None,
        record_history: bool = True,
    ) -> Tuple[List[Any], Tuple[int, ...], int]:
        """Return ``(cache, checkpoint_lengths, reused_prefix_tokens)`` for one request."""
        tokens = tuple(int(token) for token in token_ids)
        n_tokens = len(tokens)
        if n_tokens <= 1:
            return list(self._make_cache_fn()), (), 0

        # Always leave at least one trailing token so prefill produces logits.
        max_usable = min(self.max_cached_tokens, n_tokens - 1)
        resolved_hint = self._resolve_boundary_hint(
            tokens, prefix_boundary_hint, expected_prompt_tokens, max_usable
        )

        evicted = False
        reused_cache: Optional[List[Any]] = None
        reused_prefix = 0
        with self._lock:
            prev_tokens = self._previous_tokens
            if record_history:
                self._previous_tokens = tokens

            slot_tokens = self._slot_tokens
            slot_snapshot = self._slot_snapshot
            slot_trimmable = self._slot_trimmable

            if slot_snapshot is not None and slot_tokens:
                slot_lcp = longest_common_prefix_length(slot_tokens, tokens)
                usable = min(slot_lcp, max_usable)
                can_restore = usable >= self.min_prefix_tokens and (
                    usable == len(slot_tokens)
                    or (usable < len(slot_tokens) and slot_trimmable)
                )
                if can_restore:
                    mx = _try_import_mlx()
                    candidate = _restore_cache_snapshot(
                        slot_snapshot, self._make_cache_fn, mx
                    )
                    if _cache_offset(candidate) == len(slot_tokens):
                        if usable == len(slot_tokens):
                            reused_cache = candidate
                            reused_prefix = usable
                        elif usable < len(slot_tokens) and _try_trim_cache(candidate, usable):
                            reused_cache = candidate
                            reused_prefix = usable
                    if reused_cache is None:
                        candidate = None

            checkpoint_target = self._choose_checkpoint_target(
                tokens=tokens,
                prev_tokens=prev_tokens,
                resolved_hint=resolved_hint,
                reused_prefix=reused_prefix,
                max_usable=max_usable,
            )
            checkpoint_lengths: Tuple[int, ...] = (
                (checkpoint_target,)
                if checkpoint_target is not None
                and reused_prefix < checkpoint_target <= max_usable
                else ()
            )

            # Evict a mismatched slot before cold prefill to avoid 2x peak KV RAM.
            if reused_cache is None and slot_snapshot is not None:
                if checkpoint_lengths or n_tokens >= self.min_prefix_tokens:
                    self._slot_snapshot = None
                    self._slot_tokens = ()
                    self._slot_trimmable = False
                    slot_snapshot = None
                    evicted = True

        if evicted:
            self._clear_mlx_cache()

        if reused_cache is not None:
            return reused_cache, checkpoint_lengths, reused_prefix
        return list(self._make_cache_fn()), checkpoint_lengths, 0

    def checkpoint_request(
        self,
        token_ids: Sequence[int],
        token_count: int,
        cache: Sequence[Any],
    ) -> bool:
        """Snapshot ``cache`` at ``token_count`` into the single slot."""
        tokens = tuple(int(token) for token in token_ids)
        count = int(token_count)
        if count < self.min_prefix_tokens or count > self.max_cached_tokens:
            return False
        if count >= len(tokens):
            return False
        live_offset = _cache_offset(cache)
        if live_offset is None or live_offset != count:
            return False

        mx = _try_import_mlx()
        new_tokens = tokens[:count]
        is_trimmable = bool(cache) and all(_can_trim_entry(entry, 0) for entry in cache)
        replaced = False
        with self._lock:
            if self._slot_snapshot is not None and self._slot_tokens == new_tokens:
                return False
            if self._slot_snapshot is not None:
                self._slot_snapshot = None
                self._slot_tokens = ()
                self._slot_trimmable = False
                replaced = True
        if replaced:
            self._clear_mlx_cache()

        snapshot = _capture_cache_snapshot(cache, mx)
        with self._lock:
            self._slot_snapshot = snapshot
            self._slot_tokens = new_tokens
            self._slot_trimmable = is_trimmable
        return True


class UnslothEngine:
    """Thin model adapter over Unsloth Core's MLX FastLanguageModel API."""

    def __init__(self, model_id: str, *, max_seq_length: int = DEFAULT_MAX_SEQ_LENGTH,
                 max_kv_size: int = DEFAULT_MAX_KV_SIZE,
                 prefill_step_size: Optional[int] = None):
        # Import only the Apache-2.0 Core package here so module import and
        # contract tests do not need the model stack.
        from unsloth import FastLanguageModel
        import unsloth_zoo.mlx.generate as unsloth_generate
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
        self._BatchStream = getattr(unsloth_generate, "BatchStream", None)
        self._row_prompt_cache_unavailable_reason = getattr(
            unsloth_generate, "row_prompt_cache_unavailable_reason", None
        )
        self._vlm_batch_adds_special_tokens = getattr(
            unsloth_generate, "vlm_batch_adds_special_tokens", None
        )
        self._keeps_what_it_prepared = getattr(
            unsloth_generate, "_keeps_what_it_prepared", None
        )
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
        self._prefix_cache_enabled = False
        self._prefix_cache_disabled_reason: Optional[str] = None
        self._prefix_cache_backend = "none"
        self._prefix_cache: Optional[SingleSlotPrefixCache] = None
        self._apc_manager: Any = None
        self._vlm_stream_generate: Any = None
        self._APCManager: Any = None
        self._APCCoordinator: Any = None
        self._prefix_cache_warned = False
        self._init_prefix_cache()
        sys.stderr.write(
            "[unsloth-text] prefix_cache enabled=%s backend=%s reason=%s\n"
            % (
                self._prefix_cache_enabled,
                self._prefix_cache_backend,
                self._prefix_cache_disabled_reason or "ok",
            )
        )
        sys.stderr.flush()

    def _init_vlm_apc_prefix_cache(self) -> bool:
        vlm_stream = getattr(self, "_vlm_stream_generate", None)
        apc_cls = getattr(self, "_APCManager", None)
        coord_cls = getattr(self, "_APCCoordinator", None)
        if vlm_stream is None or apc_cls is None or coord_cls is None:
            try:
                from mlx_vlm.apc import APCManager
                from mlx_vlm.apc_coordinator import APCCoordinator
                from mlx_vlm.generate import stream_generate
            except Exception as error:  # noqa: BLE001 - optional VLM APC seam
                self._prefix_cache_disabled_reason = "vlm_apc_unavailable:%s" % type(error).__name__
                return False
            vlm_stream = vlm_stream or stream_generate
            apc_cls = apc_cls or APCManager
            coord_cls = coord_cls or APCCoordinator
        block_size = 64
        num_blocks = max(16, min(64, compute_max_cached_tokens(self.max_kv_size) // block_size))
        overrides: Dict[str, Any] = {
            "checkpoint_entries": 2,
            "checkpoint_interval_tokens": 256,
            "memory_max_gb": 2.0,
            "memory_reserve_gb": 0.1,
        }
        try:
            manager = apc_cls(
                num_blocks=num_blocks,
                block_size=block_size,
                disk=None,
                overrides=overrides,
            )
            language_model = getattr(self.model, "language_model", self.model)
            coordinator = coord_cls(manager, language_model)
            if not getattr(coordinator, "enabled", False):
                self._prefix_cache_disabled_reason = "vlm_apc_unrestorable"
                return False
        except Exception as error:  # noqa: BLE001 - fail closed on APC init
            self._prefix_cache_disabled_reason = "vlm_apc_init_failed:%s" % type(error).__name__
            return False
        self._apc_manager = manager
        self._vlm_stream_generate = vlm_stream
        self._prefix_cache_backend = "mlx_vlm_apc"
        self._prefix_cache_enabled = True
        return True

    def _init_prefix_cache(self) -> None:
        self._prefix_cache_enabled = False
        self._prefix_cache_disabled_reason = None
        self._prefix_cache_backend = "none"
        self._prefix_cache = None
        self._apc_manager = None
        if not prefix_cache_enabled_by_env():
            self._prefix_cache_disabled_reason = "disabled_by_env"
            return
        if not bool(getattr(self.model, "_is_vlm_model", False)):
            self._prefix_cache_disabled_reason = "model_not_vlm"
            return
        keeps_fn = getattr(self, "_keeps_what_it_prepared", None)
        if callable(keeps_fn):
            try:
                if bool(keeps_fn(self.model)):
                    self._init_vlm_apc_prefix_cache()
                    return
            except Exception:
                pass
        if not callable(getattr(self, "_BatchStream", None)) or not callable(
            getattr(self, "_row_prompt_cache_unavailable_reason", None)
        ):
            self._prefix_cache_disabled_reason = "batch_stream_unavailable"
            return
        try:
            unavailable_reason = self._row_prompt_cache_unavailable_reason()
        except Exception as error:  # noqa: BLE001 - fail closed on capability probe
            self._prefix_cache_disabled_reason = "probe_failed:%s" % type(error).__name__
            return
        if unavailable_reason is not None:
            self._prefix_cache_disabled_reason = str(unavailable_reason)
            return
        self._prefix_cache = SingleSlotPrefixCache(
            self._make_prompt_cache,
            max_kv_size=self.max_kv_size,
        )
        self._prefix_cache_backend = "batch_stream"
        self._prefix_cache_enabled = True

    def _make_prompt_cache(self) -> List[Any]:
        language_model = getattr(self.model, "language_model", self.model)
        make_cache = getattr(language_model, "make_cache", None)
        if callable(make_cache):
            return list(make_cache())
        from mlx_vlm.models.cache import make_prompt_cache
        return list(make_prompt_cache(language_model))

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
            "prefix_cache": bool(getattr(self, "_prefix_cache_enabled", False)),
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

    def _prepare_full(self, messages: Any, tools: Any, chat_template_kwargs: Any):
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
        return normalized, normalized_tools, prompt, image, template_messages, template_args

    def _prepare(self, messages: Any, tools: Any, chat_template_kwargs: Any):
        normalized, normalized_tools, prompt, image, _template_messages, _template_args = (
            self._prepare_full(messages, tools, chat_template_kwargs)
        )
        return normalized, normalized_tools, prompt, image

    def _encode_prompt_tokens(self, prompt: str) -> Optional[Tuple[int, ...]]:
        tokenizer = getattr(self.tokenizer, "tokenizer", self.tokenizer)
        add_special = False
        adds_fn = getattr(self, "_vlm_batch_adds_special_tokens", None)
        if callable(adds_fn):
            try:
                add_special = bool(adds_fn(self.model, self.tokenizer))
            except Exception:
                add_special = False
        for target in (tokenizer, self.tokenizer):
            encode = getattr(target, "encode", None)
            if not callable(encode):
                continue
            try:
                ids = encode(prompt, add_special_tokens=add_special)
            except TypeError:
                try:
                    ids = encode(prompt)
                except Exception:
                    continue
            except Exception:
                continue
            if ids:
                return tuple(int(token) for token in ids)
        return None

    def _compute_prefix_boundary(
        self,
        template_messages: Sequence[Mapping[str, Any]],
        normalized_tools: Any,
        template_args: Mapping[str, Any],
        prompt: str,
    ) -> Tuple[Optional[int], Optional[Tuple[int, ...]]]:
        """Locate the stable Carrier/system or prior-turn token boundary before the last message."""
        if len(template_messages) < 2:
            return None, None
        last = template_messages[-1]
        if not isinstance(last, Mapping) or not isinstance(last.get("content"), str):
            return None, None
        lead = "@" if last["content"].startswith("~") else "~"
        sentinel = "%sFLUXIBRI_PREFIX_BOUNDARY_PROBE%s" % (lead, lead)
        while sentinel in prompt:
            sentinel += "_X"
        probe_messages = list(template_messages[:-1]) + [
            {**dict(last), "content": sentinel}
        ]
        try:
            probe_prompt = self._render_prompt(probe_messages, normalized_tools, template_args)
        except Exception:
            return None, None
        prompt_ids = self._encode_prompt_tokens(prompt)
        probe_ids = self._encode_prompt_tokens(probe_prompt)
        if not prompt_ids or not probe_ids:
            return None, None
        boundary = longest_common_prefix_length(prompt_ids, probe_ids)
        if boundary <= 0 or boundary >= len(prompt_ids):
            return None, prompt_ids
        return boundary, prompt_ids

    def _should_use_vlm_apc(self, *, image: Any, stop: Tuple[str, ...]) -> bool:
        if image is not None or stop:
            return False
        return (
            bool(getattr(self, "_prefix_cache_enabled", False))
            and getattr(self, "_prefix_cache_backend", "none") == "mlx_vlm_apc"
            and getattr(self, "_apc_manager", None) is not None
            and callable(getattr(self, "_vlm_stream_generate", None))
        )

    def _should_use_prefix_cache(self, *, image: Any, stop: Tuple[str, ...]) -> bool:
        if image is not None:
            return False
        if stop:
            return False
        if not getattr(self, "_prefix_cache_enabled", False):
            return False
        if getattr(self, "_prefix_cache_backend", "batch_stream") != "batch_stream":
            return False
        if getattr(self, "_prefix_cache", None) is None:
            return False
        return callable(getattr(self, "_BatchStream", None))

    def _clear_active_prefix_cache(self) -> None:
        if getattr(self, "_prefix_cache", None) is not None:
            self._prefix_cache.clear()
        apc = getattr(self, "_apc_manager", None)
        if apc is not None:
            clear_fn = getattr(apc, "clear", None)
            if callable(clear_fn):
                try:
                    clear_fn()
                except Exception:
                    pass
            _default_clear_mlx_cache()

    def _iter_vlm_apc(
        self,
        prompt: str,
        *,
        max_tokens: int,
        temperature: float,
        top_p: float,
        top_k: int,
        logit_bias: Optional[Mapping[int, float]] = None,
    ) -> Iterable[StreamUpdate]:
        processor = getattr(self.model, "_processor", None) or self.tokenizer
        kwargs: Dict[str, Any] = {
            "apc_manager": self._apc_manager,
            "max_tokens": int(max_tokens),
            "temperature": float(temperature),
            "top_p": float(top_p),
            "top_k": int(top_k),
            "max_kv_size": self.max_kv_size,
            "prefill_step_size": self.prefill_step_size or 512,
        }
        if logit_bias:
            kwargs["logit_bias"] = {int(key): float(val) for key, val in logit_bias.items()}
        parts: List[str] = []
        last_chunk: Any = None
        emitted_final = False
        for chunk in self._vlm_stream_generate(self.model, processor, prompt, **kwargs):
            last_chunk = chunk
            delta = getattr(chunk, "text", "") or ""
            if delta:
                parts.append(delta)
                yield StreamUpdate(delta=delta)
            finish_reason = getattr(chunk, "finish_reason", None)
            if finish_reason is not None:
                prompt_tokens = max(0, int(getattr(chunk, "prompt_tokens", 0) or 0))
                gen_tokens = max(0, int(getattr(chunk, "generation_tokens", 0) or 0))
                cached = max(0, int(getattr(chunk, "cached_tokens", 0) or 0))
                if prompt_tokens > 0:
                    cached = min(cached, prompt_tokens)
                emitted_final = True
                yield StreamUpdate(
                    result=Completion(
                        text="".join(parts),
                        finish_reason=str(finish_reason or "stop"),
                        prompt_tokens=prompt_tokens,
                        completion_tokens=gen_tokens,
                        cached_tokens=cached,
                    )
                )
        if not emitted_final and last_chunk is not None:
            prompt_tokens = max(0, int(getattr(last_chunk, "prompt_tokens", 0) or 0))
            gen_tokens = max(0, int(getattr(last_chunk, "generation_tokens", 0) or 0))
            cached = max(0, int(getattr(last_chunk, "cached_tokens", 0) or 0))
            if prompt_tokens > 0:
                cached = min(cached, prompt_tokens)
            yield StreamUpdate(
                result=Completion(
                    text="".join(parts),
                    finish_reason=str(getattr(last_chunk, "finish_reason", None) or "stop"),
                    prompt_tokens=prompt_tokens,
                    completion_tokens=gen_tokens,
                    cached_tokens=cached,
                )
            )
        if os.environ.get("FLUXIBRI_DEBUG_APC") == "1" and not getattr(self, "_apc_stats_logged", False):
            stats_fn = getattr(self._apc_manager, "stats_snapshot", None)
            if callable(stats_fn):
                try:
                    snap = stats_fn()
                    sys.stderr.write(
                        "[unsloth-text] apc_stats exact_stores=%s exact_hits=%s memory_skips=%s resident_mb=%.1f rejects=%s\n"
                        % (
                            snap.get("exact_stores"),
                            snap.get("exact_hits"),
                            snap.get("memory_skips"),
                            float(snap.get("resident_bytes", 0) or 0) / (1024 * 1024),
                            snap.get("reject_counts"),
                        )
                    )
                    sys.stderr.flush()
                    if int(snap.get("exact_hits", 0) or 0) > 0:
                        self._apc_stats_logged = True
                except Exception:
                    pass

    def _warn_prefix_cache_fallback(self, error: BaseException) -> None:
        if not getattr(self, "_prefix_cache_warned", False):
            self._prefix_cache_warned = True
            detail = " ".join(str(error).split())[:160]
            sys.stderr.write(
                "[unsloth-text] prefix cache error (%s: %s); clearing cache and falling back to uncached batch\n"
                % (type(error).__name__, detail or "no detail")
            )
            sys.stderr.flush()

    @staticmethod
    def _resolved_cached_tokens(
        result: Any,
        progress_cached: int,
        opened_prefix_tokens: int,
    ) -> int:
        cached = int(getattr(result, "cached_token_count", 0) or 0)
        if cached <= 0 and progress_cached > 0:
            cached = int(progress_cached)
        if cached <= 0 and opened_prefix_tokens > 0:
            cached = int(opened_prefix_tokens)
        prompt_tokens = int(getattr(result, "prompt_token_count", 0) or 0)
        if prompt_tokens > 0:
            cached = min(cached, prompt_tokens)
        return max(0, cached)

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
                  top_k: int, stop: Tuple[str, ...], for_batch_stream: bool = False):
        kwargs = dict(
            max_tokens=int(max_tokens),
            sampling=self._SamplingParams(
                temperature=float(temperature),
                top_p=float(top_p),
                top_k=int(top_k),
            ),
            stop_strings=() if for_batch_stream else tuple(stop),
        )
        if for_batch_stream:
            kwargs["prefill_batch_size"] = 1
            kwargs["completion_batch_size"] = 1
        is_vlm = self.supports_vision or bool(getattr(self.model, "_is_vlm_model", False))
        if not is_vlm:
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

    def _completion(self, result: Any, *, cached_tokens: Optional[int] = None) -> Completion:
        text = result.text if isinstance(getattr(result, "text", None), str) else ""
        prompt_tokens = max(0, int(getattr(result, "prompt_token_count", 0) or 0))
        if cached_tokens is None:
            resolved_cached = max(0, int(getattr(result, "cached_token_count", 0) or 0))
        else:
            resolved_cached = max(0, int(cached_tokens))
        if prompt_tokens > 0:
            resolved_cached = min(resolved_cached, prompt_tokens)
        return Completion(
            text=text,
            finish_reason=str(getattr(result, "finish_reason", "stop") or "stop"),
            prompt_tokens=prompt_tokens,
            completion_tokens=len(getattr(result, "token_ids", ()) or ()),
            cached_tokens=resolved_cached,
        )

    @staticmethod
    def _step_events(batch_stream: Any) -> Iterable[Any]:
        iter_step = getattr(batch_stream, "iter_step", None)
        if callable(iter_step):
            return iter_step()
        return batch_stream.step()

    def generate(self, messages: Any, *, max_tokens: int = 1024, temperature: float = 0.7,
                 top_p: float = 0.95, top_k: int = 0, stop: Tuple[str, ...] = (),
                 tools: Any = None, chat_template_kwargs: Any = None,
                 logit_bias: Optional[Mapping[int, float]] = None) -> Completion:
        with self._lock:
            (_normalized, normalized_tools, prompt, image,
             template_messages, template_args) = self._prepare_full(
                messages, tools, chat_template_kwargs)
            processor = self._logit_processor(logit_bias)
            if self._should_use_vlm_apc(image=image, stop=stop):
                try:
                    final_completion: Optional[Completion] = None
                    for update in self._iter_vlm_apc(
                        prompt,
                        max_tokens=max_tokens,
                        temperature=temperature,
                        top_p=top_p,
                        top_k=top_k,
                        logit_bias=logit_bias,
                    ):
                        if update.result is not None:
                            final_completion = update.result
                    if final_completion is None:
                        raise RuntimeError("mlx_vlm APC stream returned no completion")
                    return final_completion
                except Exception as error:  # noqa: BLE001 - fail safe to uncached path
                    self._clear_active_prefix_cache()
                    self._warn_prefix_cache_fallback(error)
            if self._should_use_prefix_cache(image=image, stop=stop):
                hint_len, expected_ids = self._compute_prefix_boundary(
                    template_messages, normalized_tools, template_args, prompt
                )
                row_state = self._prefix_cache.bind_request(
                    prefix_boundary_hint=hint_len,
                    expected_prompt_tokens=expected_ids,
                )
                observed_cached = [0]

                def on_progress(_processed: int, _total: int, cached: int) -> None:
                    if isinstance(cached, int) and cached > observed_cached[0]:
                        observed_cached[0] = cached

                stream_defaults = self._sampling(
                    max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                    top_k=top_k, stop=(), for_batch_stream=True,
                )
                request_kwargs: Dict[str, Any] = {
                    "prompt": prompt,
                    "prompt_cache_state": row_state,
                    "prompt_progress": on_progress,
                }
                if processor is not None:
                    request_kwargs["logits_processors"] = [processor]
                try:
                    request = self._GenerationRequest(**request_kwargs)
                    final_result = None
                    with self._BatchStream(
                        self.model, self.tokenizer, defaults=stream_defaults
                    ) as batch_stream:
                        batch_stream.add(request)
                        while batch_stream.rows_in_flight:
                            for event in self._step_events(batch_stream):
                                result = getattr(event, "result", None)
                                if result is not None:
                                    final_result = result
                    if final_result is None:
                        raise RuntimeError("Unsloth MLX BatchStream returned no generation result")
                    cached = self._resolved_cached_tokens(
                        final_result, observed_cached[0], row_state.opened_prefix_tokens
                    )
                    return self._completion(final_result, cached_tokens=cached)
                except Exception as error:  # noqa: BLE001 - fail safe to uncached path
                    self._prefix_cache.clear()
                    self._warn_prefix_cache_fallback(error)

            defaults = self._sampling(
                max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                top_k=top_k, stop=stop,
            )
            request_kwargs = {"prompt": prompt}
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
                (_normalized, normalized_tools, prompt, image,
                 template_messages, template_args) = self._prepare_full(
                    messages, tools, chat_template_kwargs)
                processor = self._logit_processor(logit_bias)
                if self._should_use_vlm_apc(image=image, stop=stop):
                    emitted_any = False
                    finished = False
                    try:
                        for update in self._iter_vlm_apc(
                            prompt,
                            max_tokens=max_tokens,
                            temperature=temperature,
                            top_p=top_p,
                            top_k=top_k,
                            logit_bias=logit_bias,
                        ):
                            if update.delta:
                                emitted_any = True
                            if update.result is not None:
                                emitted_any = True
                                finished = True
                            yield update
                        if finished:
                            return
                        if not emitted_any:
                            raise RuntimeError("mlx_vlm APC stream yielded no completion")
                        return
                    except Exception as error:  # noqa: BLE001 - fail safe to uncached path
                        self._clear_active_prefix_cache()
                        self._warn_prefix_cache_fallback(error)
                        if emitted_any:
                            raise
                if self._should_use_prefix_cache(image=image, stop=stop):
                    hint_len, expected_ids = self._compute_prefix_boundary(
                        template_messages, normalized_tools, template_args, prompt
                    )
                    row_state = self._prefix_cache.bind_request(
                        prefix_boundary_hint=hint_len,
                        expected_prompt_tokens=expected_ids,
                    )
                    observed_cached = [0]

                    def on_progress(_processed: int, _total: int, cached: int) -> None:
                        if isinstance(cached, int) and cached > observed_cached[0]:
                            observed_cached[0] = cached

                    stream_defaults = self._sampling(
                        max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                        top_k=top_k, stop=(), for_batch_stream=True,
                    )
                    request_kwargs: Dict[str, Any] = {
                        "prompt": prompt,
                        "prompt_cache_state": row_state,
                        "prompt_progress": on_progress,
                    }
                    if processor is not None:
                        request_kwargs["logits_processors"] = [processor]
                    emitted_any = False
                    finished = False
                    try:
                        request = self._GenerationRequest(**request_kwargs)
                        with self._BatchStream(
                            self.model, self.tokenizer, defaults=stream_defaults
                        ) as batch_stream:
                            batch_stream.add(request)
                            while batch_stream.rows_in_flight:
                                for event in self._step_events(batch_stream):
                                    delta = getattr(event, "delta", "") or ""
                                    if delta:
                                        emitted_any = True
                                        yield StreamUpdate(delta=delta)
                                    result = getattr(event, "result", None)
                                    if result is not None:
                                        emitted_any = True
                                        finished = True
                                        cached = self._resolved_cached_tokens(
                                            result, observed_cached[0],
                                            row_state.opened_prefix_tokens,
                                        )
                                        yield StreamUpdate(
                                            result=self._completion(result, cached_tokens=cached)
                                        )
                        if finished:
                            return
                        if not emitted_any:
                            raise RuntimeError("Unsloth MLX BatchStream yielded no completion")
                        return
                    except Exception as error:  # noqa: BLE001 - fail safe to uncached path
                        self._prefix_cache.clear()
                        self._warn_prefix_cache_fallback(error)
                        if emitted_any:
                            raise

                defaults = self._sampling(
                    max_tokens=max_tokens, temperature=temperature, top_p=top_p,
                    top_k=top_k, stop=stop,
                )
                request_kwargs = {"prompt": prompt}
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
