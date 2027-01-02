"""Metal-free unit tests for SingleSlotPrefixCache and UnslothEngine prefix caching."""

from __future__ import annotations

from dataclasses import dataclass
import email.parser
import io
import json
import os
from pathlib import Path
import sys
import threading
from types import ModuleType, SimpleNamespace
import unittest
from unittest import mock

WORKER_DIR = Path(__file__).resolve().parent
if str(WORKER_DIR) not in sys.path:
    sys.path.insert(0, str(WORKER_DIR))

import unsloth_mlx  # noqa: E402
import worker_contract as contract  # noqa: E402


# ---------------------------------------------------------------------------
# Minimal pure-Python doubles mirroring mlx_vlm KVCache / RotatingKVCache
# and unsloth_zoo.mlx.generate.BatchStream without requiring Metal or MLX.
# ---------------------------------------------------------------------------


class FakeMLXArray:
    """Minimal mutable buffer double verifying detached copy & mx.eval calls."""

    def __init__(self, data, dtype="float16"):
        if isinstance(data, FakeMLXArray):
            self.data = list(data.data)
            self.dtype = dtype if dtype is not None else data.dtype
        else:
            self.data = list(data)
            self.dtype = dtype

    def __eq__(self, other):
        if isinstance(other, FakeMLXArray):
            return self.data == other.data and self.dtype == other.dtype
        return NotImplemented


def _make_fake_mlx_module():
    mod = ModuleType("mlx.core")
    mod.clear_cache_calls = 0
    mod.eval_calls = 0
    mod.evaluated_arrays = []
    mod.array = FakeMLXArray

    def contiguous(arr):
        return FakeMLXArray(arr.data, dtype=arr.dtype)

    def clear_cache():
        mod.clear_cache_calls += 1

    def eval_fn(*arrays):
        mod.eval_calls += 1
        mod.evaluated_arrays.extend(arrays)

    mod.contiguous = contiguous
    mod.clear_cache = clear_cache
    mod.eval = eval_fn
    return mod


class FakeKVCache:
    """Mimics mlx_vlm.models.cache.KVCache with in-place mutation and snapshot contract."""

    def __init__(self):
        self.keys = None
        self.values = None
        self.offset = 0

    def append_tokens(self, tokens):
        if self.keys is None:
            self.keys = []
            self.values = []
        # In-place mutation: if a snapshot aliased this list, it would be corrupted.
        if self.offset < len(self.keys):
            del self.keys[self.offset:]
            del self.values[self.offset:]
        for tok in tokens:
            self.keys.append(int(tok))
            self.values.append(int(tok) * 10)
        self.offset = len(self.keys)

    @property
    def state(self):
        if self.keys is None:
            return None, None
        return self.keys[: self.offset], self.values[: self.offset]

    @state.setter
    def state(self, value):
        self.keys, self.values = value
        self.offset = 0 if self.keys is None else len(self.keys)

    @property
    def meta_state(self):
        return ""

    @meta_state.setter
    def meta_state(self, value):
        if value:
            raise ValueError("unexpected meta_state")

    def prefix_cache_snapshot(self):
        return {"state": self.state, "meta_state": self.meta_state}

    def prefix_cache_restore(self, snapshot):
        self.state = snapshot["state"]
        self.meta_state = snapshot["meta_state"]

    def is_trimmable(self):
        return True

    def trim(self, n):
        n = min(self.offset, int(n))
        self.offset -= n
        return n


class FakeRotatingKVCache:
    """Mimics mlx_vlm.models.cache.RotatingKVCache (e.g. Gemma 4 sliding layers)."""

    def __init__(self, max_size: int, keep: int = 0):
        self.keep = int(keep)
        self.max_size = int(max_size)
        self.keys = None
        self.values = None
        self.offset = 0
        self._idx = 0

    def append_tokens(self, tokens):
        if self.keys is None:
            self.keys = []
            self.values = []
        if self.offset < self.max_size and self._idx < len(self.keys):
            del self.keys[self._idx:]
            del self.values[self._idx:]
        for tok in tokens:
            if len(self.keys) < self.max_size:
                self.keys.append(int(tok))
                self.values.append(int(tok) * 10)
                self._idx = len(self.keys)
            else:
                if self._idx >= self.max_size:
                    self._idx = self.keep
                self.keys[self._idx] = int(tok)
                self.values[self._idx] = int(tok) * 10
                self._idx += 1
            self.offset += 1

    @property
    def meta_state(self):
        return tuple(map(str, (self.keep, self.max_size, self.offset, self._idx)))

    @meta_state.setter
    def meta_state(self, value):
        self.keep, self.max_size, self.offset, self._idx = map(int, value)

    def prefix_cache_snapshot(self):
        return {"state": (self.keys, self.values), "meta_state": self.meta_state}

    def prefix_cache_restore(self, snapshot):
        self.keys, self.values = snapshot["state"]
        self.meta_state = snapshot["meta_state"]

    def is_trimmable(self):
        return self.offset < self.max_size

    def trim(self, n):
        n = min(self.offset, int(n))
        self.offset -= n
        self._idx -= n
        return n


class FakeArrayKVCache:
    """KVCache holding FakeMLXArray payloads to verify mlx.core copy & eval behavior."""

    def __init__(self):
        self.keys = None
        self.values = None
        self.offset = 0

    def append_tokens(self, tokens):
        existing_k = [] if self.keys is None else list(self.keys.data[: self.offset])
        existing_v = [] if self.values is None else list(self.values.data[: self.offset])
        for tok in tokens:
            existing_k.append(int(tok))
            existing_v.append(int(tok) * 10)
        if self.keys is None:
            self.keys = FakeMLXArray(existing_k)
            self.values = FakeMLXArray(existing_v)
        else:
            # Mutate the underlying buffer list in place to detect aliasing bugs.
            self.keys.data[:] = existing_k
            self.values.data[:] = existing_v
        self.offset = len(existing_k)

    def prefix_cache_snapshot(self):
        return {
            "state": (self.keys, self.values),
            "meta_state": str(self.offset),
        }

    def prefix_cache_restore(self, snapshot):
        self.keys, self.values = snapshot["state"]
        self.offset = int(snapshot["meta_state"])

    def is_trimmable(self):
        return True

    def trim(self, n):
        n = min(self.offset, int(n))
        self.offset -= n
        return n


class FakeWordTokenizer:
    """Deterministic whitespace tokenizer assigning stable integer IDs."""

    def __init__(self):
        self._vocab = {}

    def encode(self, text: str, add_special_tokens: bool = False):
        ids = []
        if add_special_tokens:
            ids.append(1)
        for piece in text.split():
            if piece not in self._vocab:
                self._vocab[piece] = 100 + len(self._vocab)
            ids.append(self._vocab[piece])
        return ids

    def apply_chat_template(self, messages, tokenize=False, add_generation_prompt=True, **kwargs):
        parts = []
        if kwargs.get("tools"):
            parts.append("<tools> " + " ".join(
                t["function"]["name"] for t in kwargs["tools"]
            ) + " </tools>")
        for msg in messages:
            parts.append(f"<{msg['role']}> {msg.get('content', '')} </{msg['role']}>")
        if add_generation_prompt:
            parts.append("<assistant>")
        return " ".join(parts)


@dataclass(frozen=True)
class FakeSamplingParams:
    temperature: float = 0.0
    top_p: float = 1.0
    top_k: int = 0


@dataclass(frozen=True)
class FakeGenerationDefaults:
    max_tokens: int = 256
    sampling: FakeSamplingParams = FakeSamplingParams()
    stop_strings: tuple = ()
    prefill_batch_size: int = 8
    completion_batch_size: int = 32
    max_kv_size: int = None
    prefill_step_size: int = None


@dataclass(frozen=True)
class FakeGenerationRequest:
    prompt: str = None
    image: object = None
    logits_processors: object = None
    prompt_cache_state: object = None
    prompt_progress: object = None


@dataclass(frozen=True)
class FakeGenerationResult:
    token_ids: list
    text: str
    finish_reason: str = "stop"
    prompt_token_count: int = 0
    cached_token_count: int = 0


@dataclass(frozen=True)
class FakeGenerationEvent:
    index: int = 0
    delta: str = ""
    result: object = None


class FakeBatchStream:
    """Faithful mock of unsloth_zoo.mlx.generate.BatchStream + RowPrefillBatch."""

    def __init__(self, model, tokenizer, *, defaults, recorder,
                 reply_deltas=("Ant", "wort."), fail_on=None,
                 add_special_tokens=False):
        if defaults.stop_strings:
            raise ValueError("BatchStream cannot apply stop_strings")
        if getattr(model, "_is_vlm_model", False) and defaults.max_kv_size is not None:
            raise ValueError("max_kv_size is not supported for batched vision generation")
        self.model = model
        self.tokenizer = tokenizer
        self.defaults = defaults
        self.recorder = recorder
        self.reply_deltas = tuple(reply_deltas)
        self.fail_on = fail_on
        self.add_special_tokens = add_special_tokens
        self.rows_in_flight = 0
        self._closed = False
        self._phase = "idle"
        self._request = None
        self._token_ids = []
        self._cache = None
        self._checkpoint_lengths = frozenset()
        self._prefix = 0
        self._done = 0
        self._delta_idx = 0
        self.recorder.append(("batch_stream_init", defaults))

    def __enter__(self):
        return self

    def __exit__(self, exc_type, exc, tb):
        self.close()

    def close(self):
        self._closed = True

    def add(self, request):
        if self.fail_on == "add":
            raise RuntimeError("simulated add failure")
        if request.prompt_cache_state is not None:
            if not getattr(self.model, "_is_vlm_model", False):
                raise ValueError("prompt_cache_state requires a vision BatchStream row")
            if self.defaults.prefill_batch_size != 1:
                raise ValueError("prompt_cache_state needs prefill_batch_size=1")
        token_ids = self.tokenizer.encode(
            request.prompt, add_special_tokens=self.add_special_tokens
        )
        state = request.prompt_cache_state
        cache, lengths = state.open(list(token_ids))
        cache = list(cache)
        prefix = cache[0].offset
        if prefix >= len(token_ids):
            raise ValueError("at least one trailing token must be prefilled")
        # Verify the restored prefix buffer matches token_ids[:prefix] (proving no corruption!).
        if prefix > 0:
            full_kv = cache[0]
            stored = (
                full_kv.keys.data[:prefix]
                if isinstance(full_kv.keys, FakeMLXArray)
                else full_kv.keys[:prefix]
            )
            if list(stored) != list(token_ids[:prefix]):
                raise AssertionError(
                    f"restored prefix cache corrupted: {stored[:5]} != {token_ids[:5]}"
                )
        self._request = request
        self._token_ids = list(token_ids)
        self._cache = cache
        self._checkpoint_lengths = frozenset(int(x) for x in lengths)
        self._prefix = prefix
        self._done = prefix
        self._phase = "prefill"
        self._delta_idx = 0
        self.rows_in_flight = 1
        self.recorder.append((
            "batch_stream_add",
            {
                "prompt_len": len(token_ids),
                "prefix": prefix,
                "checkpoint_lengths": tuple(sorted(self._checkpoint_lengths)),
            },
        ))
        return 0

    def iter_step(self):
        if self._phase == "prefill":
            if self.fail_on == "prefill":
                raise RuntimeError("simulated prefill failure")
            step_size = self.defaults.prefill_step_size or 512
            target_end = len(self._token_ids) - 1
            if self._done < target_end:
                end = min(self._done + step_size, target_end)
                if end not in self._checkpoint_lengths:
                    candidates = [
                        length for length in self._checkpoint_lengths
                        if self._done < length < end
                    ]
                    if candidates:
                        end = min(candidates)
                chunk = self._token_ids[self._done:end]
                for entry in self._cache:
                    entry.append_tokens(chunk)
                self._done = end
                if callable(self._request.prompt_progress):
                    self._request.prompt_progress(
                        self._done - self._prefix,
                        len(self._token_ids) - self._prefix,
                        self._prefix,
                    )
                if self._done in self._checkpoint_lengths:
                    self._request.prompt_cache_state.checkpoint(self._done, self._cache)
                return
            # Process the final trailing prompt token and transition to decode.
            for entry in self._cache:
                entry.append_tokens(self._token_ids[-1:])
            self._done = len(self._token_ids)
            self._phase = "decode"

        if self._phase == "decode":
            if self._delta_idx < len(self.reply_deltas):
                if self.fail_on == "midstream" and self._delta_idx == 1:
                    raise RuntimeError("simulated midstream failure")
                piece = self.reply_deltas[self._delta_idx]
                # Mutate the active cache during decode to prove snapshot isolation.
                for entry in self._cache:
                    entry.append_tokens([999000 + self._delta_idx])
                self._delta_idx += 1
                yield FakeGenerationEvent(delta=piece)
                if self._delta_idx < len(self.reply_deltas):
                    return
            full_text = "".join(self.reply_deltas)
            result = FakeGenerationResult(
                token_ids=[999000 + i for i in range(len(self.reply_deltas))],
                text=full_text,
                finish_reason="stop",
                prompt_token_count=len(self._token_ids),
                cached_token_count=self._prefix,
            )
            self._phase = "done"
            self.rows_in_flight = 0
            yield FakeGenerationEvent(result=result)


def _build_mock_engine(
    *,
    is_vlm: bool = True,
    max_kv_size: int = 8192,
    max_seq_length: int = 8192,
    prefill_step_size: int = 64,
    sliding_window: int = None,
    unavailable_reason=None,
    probe_error=None,
    fail_on=None,
    add_special_tokens: bool = False,
    clear_cache_fn=None,
):
    recorder = []
    tokenizer = FakeWordTokenizer()

    def make_cache():
        if sliding_window is not None:
            return [FakeKVCache(), FakeRotatingKVCache(max_size=sliding_window, keep=0)]
        return [FakeKVCache()]

    language_model = SimpleNamespace(make_cache=make_cache)
    model = SimpleNamespace(
        _is_vlm_model=is_vlm,
        language_model=language_model,
        config={},
    )

    engine = object.__new__(unsloth_mlx.UnslothEngine)
    engine.model_id = "fake-gemma-4-12b"
    engine.max_seq_length = max_seq_length
    engine.max_kv_size = max_kv_size
    engine.prefill_step_size = prefill_step_size
    engine.model = model
    engine.tokenizer = tokenizer
    engine.supports_vision = is_vlm
    engine._pending_image_count = 0
    engine._tool_parser = None
    engine._tool_module = None
    engine._parser_name = None
    engine.version = "test"
    engine._lock = threading.Lock()
    engine._GenerationDefaults = FakeGenerationDefaults
    engine._GenerationRequest = FakeGenerationRequest
    engine._SamplingParams = FakeSamplingParams

    def render_prompt(normalized, normalized_tools, template_args):
        kwargs = dict(template_args)
        if normalized_tools:
            kwargs["tools"] = normalized_tools
        return tokenizer.apply_chat_template(
            normalized, tokenize=False, add_generation_prompt=True, **kwargs
        )

    engine._render_prompt = render_prompt

    def fake_batch_stream(m, tok, *, defaults):
        return FakeBatchStream(
            m, tok, defaults=defaults, recorder=recorder,
            fail_on=fail_on, add_special_tokens=add_special_tokens,
        )

    def fake_generate_batch(_m, _tok, requests, *, defaults):
        recorder.append(("generate_batch", requests[0], defaults))
        ids = tokenizer.encode(requests[0].prompt, add_special_tokens=add_special_tokens)
        return [
            FakeGenerationResult(
                token_ids=[1, 2],
                text="Fallback.",
                finish_reason="stop",
                prompt_token_count=len(ids),
                cached_token_count=0,
            )
        ]

    def fake_stream_batch(_m, _tok, requests, *, defaults):
        recorder.append(("stream_batch", requests[0], defaults))
        ids = tokenizer.encode(requests[0].prompt, add_special_tokens=add_special_tokens)
        yield FakeGenerationEvent(delta="Fall")
        yield FakeGenerationEvent(delta="back.")
        yield FakeGenerationEvent(
            result=FakeGenerationResult(
                token_ids=[1, 2],
                text="Fallback.",
                finish_reason="stop",
                prompt_token_count=len(ids),
                cached_token_count=0,
            )
        )

    def unavailable_probe():
        if probe_error is not None:
            raise probe_error
        return unavailable_reason

    engine._BatchStream = fake_batch_stream
    engine._generate_batch = fake_generate_batch
    engine._stream_batch = fake_stream_batch
    engine._row_prompt_cache_unavailable_reason = unavailable_probe
    engine._vlm_batch_adds_special_tokens = lambda _m, _t: add_special_tokens
    engine._prefix_cache_warned = False
    engine._init_prefix_cache()
    if clear_cache_fn is not None and engine._prefix_cache is not None:
        engine._prefix_cache._clear_cache_fn = clear_cache_fn
    return engine, recorder


def _carrier_text(word_count: int = 90) -> str:
    return " ".join(f"carrier_fact_{i}" for i in range(word_count))


def _dispatch_post(engine, payload: dict):
    raw_body = json.dumps(payload).encode("utf-8")
    handler = object.__new__(contract.Handler)
    handler.server = SimpleNamespace(
        engine=engine,
        model_name="gemma-4-12b",
        max_request_bytes=contract.DEFAULT_MAX_REQUEST_BYTES,
        max_output_tokens=contract.DEFAULT_MAX_OUTPUT_TOKENS,
        quiet=True,
    )
    handler.path = "/v1/chat/completions"
    handler.command = "POST"
    handler.request_version = "HTTP/1.1"
    handler.requestline = "POST /v1/chat/completions HTTP/1.1"
    handler.client_address = ("127.0.0.1", 0)
    handler.close_connection = False
    handler.rfile = io.BytesIO(raw_body)
    handler.wfile = io.BytesIO()
    handler.headers = email.parser.HeaderParser().parsestr(
        f"Content-Type: application/json\r\nContent-Length: {len(raw_body)}\r\n"
    )
    handler.do_POST()
    raw_response = handler.wfile.getvalue()
    head, _, body = raw_response.partition(b"\r\n\r\n")
    status = int(head.splitlines()[0].decode("ascii").split()[1])
    return status, body


class PrefixCachePureHelpersTests(unittest.TestCase):
    def test_longest_common_prefix_length(self):
        self.assertEqual(unsloth_mlx.longest_common_prefix_length([], [1, 2]), 0)
        self.assertEqual(unsloth_mlx.longest_common_prefix_length([1, 2, 3], [1, 2, 4]), 2)
        self.assertEqual(unsloth_mlx.longest_common_prefix_length([5, 6], [5, 6, 7]), 2)
        self.assertEqual(unsloth_mlx.longest_common_prefix_length([1, 2], [9, 2]), 0)

    def test_compute_max_cached_tokens_bounds(self):
        self.assertEqual(unsloth_mlx.compute_max_cached_tokens(512), 512)
        self.assertEqual(unsloth_mlx.compute_max_cached_tokens(1024), 512)
        self.assertEqual(unsloth_mlx.compute_max_cached_tokens(2048), 1024)
        self.assertEqual(unsloth_mlx.compute_max_cached_tokens(4096), 2048)
        self.assertEqual(unsloth_mlx.compute_max_cached_tokens(8192), 4096)
        self.assertEqual(unsloth_mlx.compute_max_cached_tokens(32768), 4096)

    def test_prefix_cache_enabled_by_env(self):
        self.assertTrue(unsloth_mlx.prefix_cache_enabled_by_env({}))
        for truthy in ("", "1", "true", "on", "YES"):
            with self.subTest(val=truthy):
                self.assertTrue(
                    unsloth_mlx.prefix_cache_enabled_by_env(
                        {unsloth_mlx.PREFIX_CACHE_ENV: truthy}
                    )
                )
        for falsy in ("0", "false", "False", "off", "OFF", " 0 ", "no", "disabled"):
            with self.subTest(val=falsy):
                self.assertFalse(
                    unsloth_mlx.prefix_cache_enabled_by_env(
                        {unsloth_mlx.PREFIX_CACHE_ENV: falsy}
                    )
                )


class SingleSlotPrefixCacheTests(unittest.TestCase):
    def test_min_threshold_and_max_cached_tokens_cap(self):
        clears = []
        cache = unsloth_mlx.SingleSlotPrefixCache(
            lambda: [FakeKVCache()],
            max_kv_size=1024,  # max_cached_tokens = 512
            min_prefix_tokens=64,
            clear_cache_fn=lambda: clears.append(1),
        )
        self.assertEqual(cache.max_cached_tokens, 512)

        # Below minimum threshold (< 64): no checkpoint and no reuse.
        short_tokens = list(range(1, 65))  # 64 tokens -> max_usable = 63 < 64
        state_short = cache.bind_request()
        opened_cache, checkpoints = state_short.open(short_tokens)
        self.assertEqual(opened_cache[0].offset, 0)
        self.assertEqual(checkpoints, ())
        self.assertFalse(cache.has_snapshot)

        # Above max_cached_tokens cap: checkpoint and reuse strictly capped at 512.
        long_prefix = list(range(10, 710))  # 700 tokens
        turn1 = long_prefix + [9001, 9002]
        state1 = cache.bind_request(prefix_boundary_hint=700)
        c1, cp1 = state1.open(turn1)
        self.assertEqual(c1[0].offset, 0)
        self.assertEqual(cp1, (512,))
        c1[0].append_tokens(turn1[:512])
        state1.checkpoint(512, c1)
        self.assertEqual(cache.cached_token_count, 512)

        turn2 = long_prefix + [9003, 9004]
        state2 = cache.bind_request(prefix_boundary_hint=700)
        c2, cp2 = state2.open(turn2)
        self.assertEqual(c2[0].offset, 512)
        self.assertEqual(state2.opened_prefix_tokens, 512)
        self.assertEqual(cp2, ())

    def test_exact_same_prompt_leaves_at_least_one_trailing_token(self):
        cache = unsloth_mlx.SingleSlotPrefixCache(
            lambda: [FakeKVCache()],
            max_kv_size=2048,
            min_prefix_tokens=64,
            clear_cache_fn=lambda: None,
        )
        prompt = list(range(1, 101))  # 100 tokens
        s1 = cache.bind_request()
        c1, cp1 = s1.open(prompt)
        self.assertEqual(cp1, (99,))
        c1[0].append_tokens(prompt[:99])
        s1.checkpoint(99, c1)

        # Identical prompt reuses 99 tokens, leaving 1 token for logits.
        s2 = cache.bind_request()
        c2, cp2 = s2.open(prompt)
        self.assertEqual(c2[0].offset, 99)
        self.assertEqual(cp2, ())

        # Shorter prompt matching 80 tokens trims restored clone down to 79 (leaving 1 token!).
        shorter = prompt[:80]
        s3 = cache.bind_request()
        c3, cp3 = s3.open(shorter)
        self.assertEqual(c3[0].offset, 79)
        self.assertEqual(cp3, ())
        # Stored snapshot was not mutated by trimming the clone.
        self.assertEqual(cache.cached_token_count, 99)

    def test_single_slot_eviction_and_mlx_clear_cache_on_replacement_and_reset(self):
        fake_mlx = _make_fake_mlx_module()
        with mock.patch.dict(sys.modules, {"mlx": ModuleType("mlx"), "mlx.core": fake_mlx}):
            cache = unsloth_mlx.SingleSlotPrefixCache(
                lambda: [FakeArrayKVCache()],
                max_kv_size=2048,
                min_prefix_tokens=64,
            )
            prompt_a = list(range(1, 101))
            s1 = cache.bind_request(prefix_boundary_hint=80)
            c1, cp1 = s1.open(prompt_a)
            self.assertEqual(cp1, (80,))
            c1[0].append_tokens(prompt_a[:80])
            s1.checkpoint(80, c1)
            self.assertEqual(cache.cached_token_count, 80)
            self.assertGreater(fake_mlx.eval_calls, 0)
            self.assertEqual(fake_mlx.clear_cache_calls, 0)

            # Turn 2 reuses A and mutates its restored array in place; snapshot stays intact!
            prompt_a2 = prompt_a[:80] + list(range(500, 520))
            s2 = cache.bind_request(prefix_boundary_hint=80)
            c2, cp2 = s2.open(prompt_a2)
            self.assertEqual(c2[0].offset, 80)
            self.assertEqual(cp2, ())
            c2[0].append_tokens([77777, 88888])
            c2[0].keys.data[0] = -1  # Mutate restored array in place

            # Turn 3 still receives untouched Turn 1 snapshot!
            s3 = cache.bind_request(prefix_boundary_hint=80)
            c3, _ = s3.open(prompt_a2)
            self.assertEqual(c3[0].keys.data[:80], prompt_a[:80])

            # Different prefix B evicts slot A and calls mx.clear_cache().
            prompt_b = list(range(1000, 1100))
            s4 = cache.bind_request(prefix_boundary_hint=85)
            c4, cp4 = s4.open(prompt_b)
            self.assertEqual(c4[0].offset, 0)
            self.assertEqual(cp4, (85,))
            self.assertFalse(cache.has_snapshot)
            self.assertEqual(fake_mlx.clear_cache_calls, 1)

            c4[0].append_tokens(prompt_b[:85])
            s4.checkpoint(85, c4)
            self.assertEqual(cache.cached_tokens, tuple(prompt_b[:85]))

            # Explicit clear() drops snapshot and calls mx.clear_cache().
            cache.clear()
            self.assertFalse(cache.has_snapshot)
            self.assertEqual(cache.cached_token_count, 0)
            self.assertEqual(fake_mlx.clear_cache_calls, 2)

    def test_rotating_cache_untrimmable_prefix_fails_closed_then_recheckpoints(self):
        clears = []
        cache = unsloth_mlx.SingleSlotPrefixCache(
            lambda: [FakeKVCache(), FakeRotatingKVCache(max_size=100, keep=0)],
            max_kv_size=2048,
            min_prefix_tokens=64,
            clear_cache_fn=lambda: clears.append(1),
        )
        # Turn 1 checkpoints at 140 (> rotating max_size=100, so non-trimmable).
        p1 = list(range(1, 160))
        s1 = cache.bind_request()
        c1, cp1 = s1.open(p1)
        self.assertEqual(cp1, (158,))
        for entry in c1:
            entry.append_tokens(p1[:158])
        s1.checkpoint(158, c1)
        self.assertEqual(cache.cached_token_count, 158)

        # Turn 2 shares only 120 tokens (< 158). Rotating cache cannot trim back from 158 -> 120,
        # so it fails closed to cold prefill, evicts old slot, and checkpoints at LCP=120!
        p2 = p1[:120] + list(range(900, 940))
        s2 = cache.bind_request()
        c2, cp2 = s2.open(p2)
        self.assertEqual(c2[0].offset, 0)
        self.assertEqual(s2.opened_prefix_tokens, 0)
        self.assertEqual(cp2, (120,))
        self.assertEqual(len(clears), 1)
        for entry in c2:
            entry.append_tokens(p2[:120])
        s2.checkpoint(120, c2)

        # Turn 3 shares the 120-token prefix -> exact match works even on rotated cache!
        p3 = p1[:120] + list(range(950, 990))
        s3 = cache.bind_request()
        c3, cp3 = s3.open(p3)
        self.assertEqual(c3[0].offset, 120)
        self.assertEqual(c3[1].offset, 120)
        self.assertEqual(s3.opened_prefix_tokens, 120)
        self.assertEqual(cp3, ())


class UnslothEnginePrefixCacheTests(unittest.TestCase):
    def test_turn1_checkpoints_and_turn2_reuses_without_mutating_snapshot_generate_and_stream(self):
        carrier = _carrier_text(90)
        for mode in ("generate", "stream"):
            with self.subTest(mode=mode), mock.patch.dict(os.environ, {}, clear=False):
                os.environ.pop(unsloth_mlx.PREFIX_CACHE_ENV, None)
                engine, recorder = _build_mock_engine(
                    is_vlm=True, sliding_window=64, prefill_step_size=32
                )
                self.assertTrue(engine._prefix_cache_enabled)
                self.assertTrue(engine.describe()["prefix_cache"])

                def call_turn(question: str):
                    msgs = [
                        {"role": "system", "content": carrier},
                        {"role": "user", "content": f"[Turn Clock] 09:0{question} Question {question}?"},
                    ]
                    if mode == "generate":
                        return engine.generate(msgs, max_tokens=16, temperature=0.0)
                    updates = list(engine.stream(msgs, max_tokens=16, temperature=0.0))
                    finals = [u.result for u in updates if u.result is not None]
                    self.assertEqual(len(finals), 1)
                    return finals[0]

                # Turn 1: cold miss, checkpoints at Carrier system boundary.
                r1 = call_turn("1")
                self.assertEqual(r1.text, "Antwort.")
                self.assertEqual(r1.cached_tokens, 0)
                self.assertGreater(engine._prefix_cache.cached_token_count, 85)
                cached_boundary = engine._prefix_cache.cached_token_count

                # Turn 2: reuses exact Carrier prefix despite rotated sliding window
                # and despite Turn 1 having mutated its live cache during decode.
                r2 = call_turn("2")
                self.assertEqual(r2.text, "Antwort.")
                self.assertEqual(r2.cached_tokens, cached_boundary)
                self.assertLess(r2.cached_tokens, r2.prompt_tokens)

                # Turn 3: proves Turn 2 decoding did not corrupt Turn 1's snapshot,
                # and changing residual timestamp digits (09:13 vs 09:02) still hits!
                r3 = call_turn("3_later_clock")
                self.assertEqual(r3.cached_tokens, cached_boundary)

                # Verify BatchStream received prefill_batch_size=1 and no fallback occurred.
                self.assertFalse(any(tag in ("generate_batch", "stream_batch") for tag, *_ in recorder))
                inits = [defaults for tag, defaults in recorder if tag == "batch_stream_init"]
                self.assertEqual(len(inits), 3)
                for defaults in inits:
                    self.assertEqual(defaults.prefill_batch_size, 1)
                    self.assertIsNone(defaults.max_kv_size)

    def test_multiturn_conversation_reuses_and_advances_single_slot(self):
        carrier = _carrier_text(80)
        clears = []
        engine, _ = _build_mock_engine(
            is_vlm=True, sliding_window=64, clear_cache_fn=lambda: clears.append(1)
        )
        m1 = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "First question with details alpha beta gamma"},
        ]
        r1 = engine.generate(m1, max_tokens=16, temperature=0.0)
        self.assertEqual(r1.cached_tokens, 0)
        slot1 = engine._prefix_cache.cached_token_count
        self.assertGreater(slot1, 75)

        m2 = m1 + [
            {"role": "assistant", "content": "First answer with context delta epsilon"},
            {"role": "user", "content": "Second question follow up"},
        ]
        r2 = engine.generate(m2, max_tokens=16, temperature=0.0)
        self.assertEqual(r2.cached_tokens, slot1)
        slot2 = engine._prefix_cache.cached_token_count
        self.assertGreater(slot2, slot1)
        # Replacing the single slot triggered mx.clear_cache().
        self.assertEqual(len(clears), 1)

        m3 = m2 + [
            {"role": "assistant", "content": "Second answer"},
            {"role": "user", "content": "Third question"},
        ]
        r3 = engine.generate(m3, max_tokens=16, temperature=0.0)
        self.assertEqual(r3.cached_tokens, slot2)

    def test_legacy_changing_system_prompt_misses_and_evicts_cleanly(self):
        carrier = _carrier_text(80)
        clears = []
        engine, _ = _build_mock_engine(
            is_vlm=True, clear_cache_fn=lambda: clears.append(1)
        )
        r1 = engine.generate(
            [
                {"role": "system", "content": f"Time 09:01 {carrier}"},
                {"role": "user", "content": "Q1"},
            ],
            max_tokens=16,
        )
        r2 = engine.generate(
            [
                {"role": "system", "content": f"Time 09:04 {carrier}"},
                {"role": "user", "content": "Q2"},
            ],
            max_tokens=16,
        )
        self.assertEqual(r1.cached_tokens, 0)
        self.assertEqual(r2.cached_tokens, 0)
        self.assertGreaterEqual(len(clears), 1)

    def test_bos_prepended_by_processor_still_aligns_system_boundary(self):
        carrier = _carrier_text(80)
        engine, _ = _build_mock_engine(is_vlm=True, add_special_tokens=True)
        msgs1 = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "Question one"},
        ]
        msgs2 = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "Question two"},
        ]
        r1 = engine.generate(msgs1, max_tokens=16)
        r2 = engine.generate(msgs2, max_tokens=16)
        self.assertEqual(r1.cached_tokens, 0)
        self.assertGreater(r2.cached_tokens, 80)

    def test_kill_switch_env_disables_prefix_cache(self):
        carrier = _carrier_text(80)
        for flag in ("0", "false", "off"):
            with self.subTest(flag=flag), mock.patch.dict(
                os.environ, {unsloth_mlx.PREFIX_CACHE_ENV: flag}
            ):
                engine, recorder = _build_mock_engine(is_vlm=True)
                self.assertFalse(engine._prefix_cache_enabled)
                self.assertIsNone(engine._prefix_cache)
                self.assertEqual(engine._prefix_cache_disabled_reason, "disabled_by_env")
                msgs = [
                    {"role": "system", "content": carrier},
                    {"role": "user", "content": "Hello"},
                ]
                r_gen = engine.generate(msgs, max_tokens=16)
                self.assertEqual(r_gen.cached_tokens, 0)
                self.assertEqual(r_gen.text, "Fallback.")
                updates = list(engine.stream(msgs, max_tokens=16))
                self.assertEqual(updates[-1].result.cached_tokens, 0)
                self.assertFalse(any(tag == "batch_stream_init" for tag, *_ in recorder))

    def test_unavailable_reason_and_probe_error_fail_closed(self):
        carrier = _carrier_text(80)
        cases = (
            ("reason_string", {"unavailable_reason": "mlx-vlm too old"}),
            ("probe_exception", {"probe_error": RuntimeError("probe boom")}),
            ("non_vlm_model", {"is_vlm": False}),
        )
        for label, kwargs in cases:
            with self.subTest(label=label):
                engine, recorder = _build_mock_engine(**kwargs)
                self.assertFalse(engine._prefix_cache_enabled)
                self.assertIsNone(engine._prefix_cache)
                msgs = [
                    {"role": "system", "content": carrier},
                    {"role": "user", "content": "Hello"},
                ]
                res = engine.generate(msgs, max_tokens=16)
                self.assertEqual(res.cached_tokens, 0)
                self.assertEqual(res.text, "Fallback.")
                self.assertFalse(any(tag == "batch_stream_init" for tag, *_ in recorder))

    def test_image_requests_bypass_prefix_cache_untouched(self):
        carrier = _carrier_text(80)
        engine, recorder = _build_mock_engine(is_vlm=True)
        self.assertTrue(engine._prefix_cache_enabled)

        # Warm the cache with a text turn first.
        text_msgs = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "Text turn one"},
        ]
        engine.generate(text_msgs, max_tokens=16)
        warm_count = engine._prefix_cache.cached_token_count
        self.assertGreater(warm_count, 75)

        # Image request must bypass BatchStream/prefix cache completely.
        img_msgs = [
            {"role": "system", "content": carrier},
            {
                "role": "user",
                "content": [
                    {"type": "text", "text": "Describe image"},
                    {"type": "image_url", "image_url": {"url": "data:image/png;base64,AA=="}},
                ],
            },
        ]
        fake_pil = object()
        with mock.patch.object(unsloth_mlx, "decode_data_image", return_value=fake_pil):
            res = engine.generate(img_msgs, max_tokens=16)
            self.assertEqual(res.text, "Fallback.")
            self.assertEqual(res.cached_tokens, 0)
            stream_updates = list(engine.stream(img_msgs, max_tokens=16))
            self.assertEqual(stream_updates[-1].result.cached_tokens, 0)

        gen_calls = [entry[1] for entry in recorder if entry[0] == "generate_batch"]
        stream_calls = [entry[1] for entry in recorder if entry[0] == "stream_batch"]
        self.assertEqual(len(gen_calls), 1)
        self.assertIs(gen_calls[0].image, fake_pil)
        self.assertIsNone(gen_calls[0].prompt_cache_state)
        self.assertEqual(len(stream_calls), 1)
        self.assertIs(stream_calls[0].image, fake_pil)
        # Warm text prefix slot remained untouched and reusable on next text turn.
        self.assertEqual(engine._prefix_cache.cached_token_count, warm_count)

    def test_runtime_cache_error_clears_cache_warns_once_and_falls_back(self):
        carrier = _carrier_text(80)
        for fail_point in ("add", "prefill"):
            for mode in ("generate", "stream"):
                with self.subTest(fail_point=fail_point, mode=mode):
                    clears = []
                    engine, recorder = _build_mock_engine(
                        is_vlm=True, fail_on=fail_point,
                        clear_cache_fn=lambda: clears.append(1),
                    )
                    # Seed a dummy snapshot to prove it gets evicted on runtime error.
                    engine._prefix_cache._slot_tokens = (1, 2, 3)
                    engine._prefix_cache._slot_snapshot = [("deepcopy", FakeKVCache, FakeKVCache())]

                    stderr_buf = io.StringIO()
                    msgs = [
                        {"role": "system", "content": carrier},
                        {"role": "user", "content": "Trigger failure"},
                    ]
                    with mock.patch.object(sys, "stderr", stderr_buf):
                        if mode == "generate":
                            r1 = engine.generate(msgs, max_tokens=16)
                            r2 = engine.generate(msgs, max_tokens=16)
                        else:
                            r1 = list(engine.stream(msgs, max_tokens=16))[-1].result
                            r2 = list(engine.stream(msgs, max_tokens=16))[-1].result

                    self.assertEqual(r1.text, "Fallback.")
                    self.assertEqual(r1.cached_tokens, 0)
                    self.assertEqual(r2.text, "Fallback.")
                    self.assertFalse(engine._prefix_cache.has_snapshot)
                    self.assertGreaterEqual(len(clears), 2)
                    # Single content-free warning logged once across repeated failures.
                    warning_lines = stderr_buf.getvalue().strip().splitlines()
                    self.assertEqual(len(warning_lines), 1)
                    self.assertIn("prefix cache error", warning_lines[0])
                    self.assertNotIn("carrier_fact", warning_lines[0])

    def test_midstream_error_after_delta_clears_cache_and_propagates(self):
        carrier = _carrier_text(80)
        clears = []
        engine, _ = _build_mock_engine(
            is_vlm=True, fail_on="midstream",
            clear_cache_fn=lambda: clears.append(1),
        )
        msgs = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "Midstream boom"},
        ]
        stderr_buf = io.StringIO()
        emitted = []
        with mock.patch.object(sys, "stderr", stderr_buf):
            with self.assertRaises(RuntimeError):
                for update in engine.stream(msgs, max_tokens=16):
                    if update.delta:
                        emitted.append(update.delta)
        self.assertEqual(emitted, ["Ant"])
        self.assertFalse(engine._prefix_cache.has_snapshot)
        self.assertGreaterEqual(len(clears), 1)

    def test_stop_strings_bypass_batch_stream_cleanly(self):
        carrier = _carrier_text(80)
        engine, recorder = _build_mock_engine(is_vlm=True)
        msgs = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "Stop test"},
        ]
        res = engine.generate(msgs, max_tokens=16, stop=("END",))
        self.assertEqual(res.text, "Fallback.")
        self.assertEqual(res.cached_tokens, 0)
        self.assertFalse(any(tag == "batch_stream_init" for tag, *_ in recorder))

    def test_http_json_and_sse_wire_serialization_across_turns(self):
        carrier = _carrier_text(90)
        engine, _ = _build_mock_engine(is_vlm=True, sliding_window=64)

        # Turn 1 (JSON): cold cache -> cached_tokens == 0
        status1, body1 = _dispatch_post(
            engine,
            {
                "model": "gemma-4-12b",
                "messages": [
                    {"role": "system", "content": carrier},
                    {"role": "user", "content": "Question alpha"},
                ],
                "stream": False,
                "max_tokens": 16,
            },
        )
        self.assertEqual(status1, 200)
        parsed1 = json.loads(body1)
        self.assertEqual(parsed1["usage"]["prompt_tokens_details"]["cached_tokens"], 0)

        # Turn 2 (JSON): warm Carrier hit -> cached_tokens > 0
        status2, body2 = _dispatch_post(
            engine,
            {
                "model": "gemma-4-12b",
                "messages": [
                    {"role": "system", "content": carrier},
                    {"role": "user", "content": "Question beta"},
                ],
                "stream": False,
                "max_tokens": 16,
            },
        )
        self.assertEqual(status2, 200)
        parsed2 = json.loads(body2)
        cached2 = parsed2["usage"]["prompt_tokens_details"]["cached_tokens"]
        self.assertGreater(cached2, 85)
        self.assertLess(cached2, parsed2["usage"]["prompt_tokens"])

        # Turn 3 (SSE with stream_options.include_usage=True): warm Carrier hit in final usage chunk
        status3, body3 = _dispatch_post(
            engine,
            {
                "model": "gemma-4-12b",
                "messages": [
                    {"role": "system", "content": carrier},
                    {"role": "user", "content": "Question gamma"},
                ],
                "stream": True,
                "stream_options": {"include_usage": True},
                "max_tokens": 16,
            },
        )
        self.assertEqual(status3, 200)
        lines = [
            line for line in body3.decode("utf-8").splitlines()
            if line.startswith("data: ")
        ]
        self.assertEqual(lines[-1], "data: [DONE]")
        chunks = [json.loads(line[6:]) for line in lines[:-1]]
        usage_chunk = chunks[-1]
        self.assertEqual(usage_chunk["choices"], [])
        self.assertEqual(
            usage_chunk["usage"]["prompt_tokens_details"]["cached_tokens"], cached2
        )

    def test_bos_shift_detected_when_batch_stream_prepends_leading_token(self):
        carrier = _carrier_text(80)
        # Engine encodes without special tokens, while BatchStream prepends BOS (token 1).
        engine, _ = _build_mock_engine(is_vlm=True, add_special_tokens=True)
        engine._vlm_batch_adds_special_tokens = lambda _m, _t: False
        msgs1 = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "Shift turn one"},
        ]
        msgs2 = [
            {"role": "system", "content": carrier},
            {"role": "user", "content": "Shift turn two"},
        ]
        r1 = engine.generate(msgs1, max_tokens=16)
        r2 = engine.generate(msgs2, max_tokens=16)
        self.assertEqual(r1.cached_tokens, 0)
        self.assertGreater(r2.cached_tokens, 80)

    def test_prompt_progress_fallback_when_result_omits_cached_token_count(self):
        carrier = _carrier_text(80)
        engine, _ = _build_mock_engine(is_vlm=True)
        orig_bs = engine._BatchStream

        class NoCachedFieldBatchStream:
            def __init__(self, m, tok, *, defaults):
                self._inner = orig_bs(m, tok, defaults=defaults)

            def __enter__(self):
                self._inner.__enter__()
                return self

            def __exit__(self, *exc):
                return self._inner.__exit__(*exc)

            @property
            def rows_in_flight(self):
                return self._inner.rows_in_flight

            def add(self, req):
                return self._inner.add(req)

            def iter_step(self):
                for ev in self._inner.iter_step():
                    if ev.result is not None:
                        stripped = SimpleNamespace(
                            token_ids=ev.result.token_ids,
                            text=ev.result.text,
                            finish_reason=ev.result.finish_reason,
                            prompt_token_count=ev.result.prompt_token_count,
                        )
                        yield FakeGenerationEvent(delta=ev.delta, result=stripped)
                    else:
                        yield ev

        engine._BatchStream = NoCachedFieldBatchStream
        r1 = engine.generate(
            [
                {"role": "system", "content": carrier},
                {"role": "user", "content": "Progress turn one"},
            ],
            max_tokens=16,
        )
        r2 = engine.generate(
            [
                {"role": "system", "content": carrier},
                {"role": "user", "content": "Progress turn two"},
            ],
            max_tokens=16,
        )
        self.assertEqual(r1.cached_tokens, 0)
        self.assertGreater(r2.cached_tokens, 80)

    def test_row_state_open_is_idempotent_for_reopen_calls(self):
        cache = unsloth_mlx.SingleSlotPrefixCache(
            lambda: [FakeKVCache()],
            max_kv_size=2048,
            min_prefix_tokens=64,
            clear_cache_fn=lambda: None,
        )
        p1 = list(range(1, 101))
        row1 = cache.bind_request(prefix_boundary_hint=80)
        c1, cp1 = row1.open(p1)
        # Second open() on the same row state (e.g. BatchStream._reopen) stays consistent.
        c1_again, cp1_again = row1.open(p1)
        self.assertEqual(cp1, (80,))
        self.assertEqual(cp1_again, (80,))
        self.assertEqual(c1[0].offset, 0)
        self.assertEqual(c1_again[0].offset, 0)

    def test_stateful_vlm_uses_native_mlx_vlm_apc_backend_and_clears_on_error(self):
        engine, recorder = _build_mock_engine(is_vlm=True)
        cleared = []

        class FakeAPCManager:
            def __init__(self, **kwargs):
                self.kwargs = kwargs
                self.seen_prefix = 0

            def clear(self):
                cleared.append(1)
                self.seen_prefix = 0

        class FakeCoordinator:
            def __init__(self, manager, model):
                self.enabled = True

        apc_calls = []

        def fake_vlm_stream(_model, _proc, prompt, **kwargs):
            apc_calls.append(kwargs)
            mgr = kwargs["apc_manager"]
            cached = mgr.seen_prefix
            mgr.seen_prefix = 96
            yield SimpleNamespace(text="Ok", prompt_tokens=110, generation_tokens=1, cached_tokens=cached, finish_reason=None)
            yield SimpleNamespace(text="!", prompt_tokens=110, generation_tokens=2, cached_tokens=cached, finish_reason="stop")

        engine._keeps_what_it_prepared = lambda _m: True
        engine._APCManager = FakeAPCManager
        engine._APCCoordinator = FakeCoordinator
        engine._vlm_stream_generate = fake_vlm_stream
        engine._init_prefix_cache()

        self.assertTrue(engine._prefix_cache_enabled)
        self.assertEqual(engine._prefix_cache_backend, "mlx_vlm_apc")
        self.assertIsNone(engine._apc_manager.kwargs["disk"])

        r1 = engine.generate([{"role": "system", "content": _carrier_text()}, {"role": "user", "content": "One"}], max_tokens=16)
        r2 = engine.generate([{"role": "system", "content": _carrier_text()}, {"role": "user", "content": "Two"}], max_tokens=16)
        self.assertEqual(r1.text, "Ok!")
        self.assertEqual(r1.cached_tokens, 0)
        self.assertEqual(r2.cached_tokens, 96)
        self.assertEqual(len(apc_calls), 2)
        self.assertEqual(len(recorder), 0)

        # Error before emitting tokens clears APC and falls back cleanly to uncached batch.
        def failing_vlm_stream(_model, _proc, _prompt, **_kwargs):
            raise RuntimeError("boom")
            yield  # pragma: no cover

        engine._vlm_stream_generate = failing_vlm_stream
        r3 = engine.generate([{"role": "system", "content": _carrier_text()}, {"role": "user", "content": "Three"}], max_tokens=16)
        self.assertEqual(r3.text, "Fallback.")
        self.assertEqual(len(cleared), 1)
        self.assertEqual(recorder[-1][0], "generate_batch")


if __name__ == "__main__":
    unittest.main()
