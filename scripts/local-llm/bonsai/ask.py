#!/usr/bin/env python3
"""Local Bonsai 2.5 27B CLI for Apple Silicon (MLX).

Default: Ternary Bonsai 2.5 27B from a text-only pack (no vision tower).
`--model 9b` uses the smaller multimodal Bonsai 2 9B pack.
`--model asm` uses the optional assembly micro tier (Qwen3-0.6B) served by
scripts/local-llm/asm/relay.py inside the Lima VM; see docs/models.md.
Model weights are read from $BONSAI_MODELS, defaulting to <repo>/models.
"""

import argparse
import json
import os
import sys
import time
import urllib.request
from pathlib import Path

REPO = Path(__file__).resolve().parents[3]
MODELS = Path(os.environ.get("BONSAI_MODELS", REPO / "models"))
ASM_BASE = os.environ.get("ASM_BASE_URL", "http://127.0.0.1:8099")
ASM_ALIAS = os.environ.get("ASM_ALIAS", "asm-qwen3-0.6b")


def options():
    parser = argparse.ArgumentParser(
        prog="bonsai",
        description="Bonsai 2.5 27B locally on Apple Silicon (default: text pack).",
    )
    parser.add_argument("prompt", nargs="*", help="question; without one an interactive chat starts")
    parser.add_argument("--model", choices=("27b", "9b", "asm"),
                        default=os.environ.get("BONSAI", "27b").lower(),
                        help="27b = Bonsai 2.5 text pack, 9b = smaller multimodal pack, "
                             "asm = Qwen3-0.6B micro tier (needs scripts/local-llm/asm/start.sh)")
    parser.add_argument("--image", help="image path; switches to the 9b pack")
    parser.add_argument("--think", action="store_true", help="enable explicit thinking")
    parser.add_argument("-n", "--tokens", type=int, default=1024, help="maximum answer tokens")
    parser.add_argument("--temp", type=float, help="temperature; 0 = deterministic")
    parser.add_argument("--quiet", action="store_true", help="no runtime statistics")
    args = parser.parse_args()
    if args.tokens < 1:
        parser.error("--tokens must be greater than 0")
    if args.image:
        args.model = "9b"
    return args


def sampling(pack, temperature):
    config = json.loads((pack / "generation_config.json").read_text())
    return {
        "temperature": config.get("temperature", 1.0) if temperature is None else temperature,
        "top_p": config.get("top_p", 0.95),
        "top_k": config.get("top_k", 20),
        "min_p": config.get("min_p", 0.0),
        "repetition_penalty": config.get("repetition_penalty"),
    }


class Bonsai27:
    """Bonsai 2.5 27B text pack via mlx-lm."""

    name = "Bonsai 2.5 27B"

    def __init__(self, think, settings):
        pack = MODELS / "bonsai-25-text"
        sys.path.insert(0, str(pack / "runtime"))
        from artifact import load_model
        from mlx_lm.generate import stream_generate
        from mlx_lm.sample_utils import make_logits_processors, make_sampler
        from mlx_lm.utils import load_tokenizer
        from jinja2.sandbox import ImmutableSandboxedEnvironment
        import transformers

        transformers.logging.set_verbosity_error()
        self.model, _ = load_model(pack)
        self.tokenizer = load_tokenizer(pack)
        self.stream_generate = stream_generate
        self.sampler = make_sampler(
            temp=settings["temperature"], top_p=settings["top_p"],
            top_k=settings["top_k"], min_p=settings["min_p"],
        )
        self.processors = make_logits_processors(
            repetition_penalty=settings["repetition_penalty"]
        )
        self.template = ImmutableSandboxedEnvironment(
            trim_blocks=True, lstrip_blocks=True
        ).from_string((pack / "chat_template.jinja").read_text())
        self.think = think

    def stream(self, messages, max_tokens, image=None):
        prompt = self.template.render(
            messages=messages, add_generation_prompt=True, enable_thinking=self.think,
        )
        for response in self.stream_generate(
            self.model, self.tokenizer, prompt, max_tokens=max_tokens,
            sampler=self.sampler, logits_processors=self.processors,
        ):
            yield response.text


class Bonsai9:
    """Bonsai 2 9B multimodal pack via mlx-vlm."""

    name = "Bonsai 2 9B"

    def __init__(self, think, settings):
        from mlx_vlm import load, stream_generate
        from mlx_vlm.prompt_utils import apply_chat_template

        pack = MODELS / "bonsai-9b-mlx"
        self.model, self.processor = load(pack)
        self.stream_generate = stream_generate
        self.apply_chat_template = apply_chat_template
        self.settings = settings
        self.think = think

    def stream(self, messages, max_tokens, image=None):
        prompt = self.apply_chat_template(
            self.processor, self.model.config, messages[-1]["content"],
            num_images=int(image is not None), enable_thinking=self.think,
        )
        settings = self.settings
        for response in self.stream_generate(
            self.model, self.processor, prompt, image=image,
            max_tokens=max_tokens, verbose=False,
            temperature=settings["temperature"], top_p=settings["top_p"],
            top_k=settings["top_k"], min_p=settings["min_p"],
        ):
            yield response.text if hasattr(response, "text") else str(response)


class Asm:
    """Qwen3-0.6B micro tier via the OpenAI-compatible asm relay.

    The relay keeps one `asm-llm --chat` process alive; its KV cache is the
    conversation memory. Each turn sends only the newest user message.
    Sampling is fixed at relay start (greedy by default), so answers are
    deterministic — the relay ignores temperature on purpose.
    """

    name = "Qwen3-0.6B asm (micro)"

    def __init__(self, think, settings):
        self.base = ASM_BASE.rstrip("/")
        self.alias = ASM_ALIAS
        self._ping()

    def _ping(self):
        try:
            with urllib.request.urlopen(f"{self.base}/healthz", timeout=5):
                return
        except OSError as e:
            sys.exit(
                f"asm relay not reachable at {self.base} ({e}).\n"
                "Start it with: scripts/local-llm/asm/start.sh"
            )

    def reset(self):
        try:
            urllib.request.urlopen(f"{self.base}/reset", timeout=30).read()
        except OSError as e:
            print(f"asm relay reset failed: {e}", file=sys.stderr)

    def stream(self, messages, max_tokens, image=None):
        if image:
            sys.exit("--image is MLX-only (9b pack); the asm tier is text-only")
        # The relay-side KV cache holds the conversation; only the newest
        # user message needs to go over the wire.
        user_text = next(
            (m["content"] for m in reversed(messages) if m["role"] == "user"), "")
        body = json.dumps({
            "model": self.alias,
            "messages": [{"role": "user", "content": user_text}],
            "max_tokens": max_tokens,
            "stream": True,
        }).encode()
        req = urllib.request.Request(
            f"{self.base}/v1/chat/completions", data=body,
            headers={"Content-Type": "application/json"})
        with urllib.request.urlopen(req, timeout=300) as resp:
            for raw in resp:
                line = raw.decode("utf-8", errors="replace").strip()
                if not line.startswith("data: ") or line == "data: [DONE]":
                    continue
                chunk = json.loads(line[6:])
                delta = chunk["choices"][0]["delta"].get("content")
                if delta:
                    yield delta


def question(args):
    text = " ".join(args.prompt).strip()
    if not text and not sys.stdin.isatty():
        text = sys.stdin.read().strip()
    return text


def respond(engine, messages, args, show=True):
    start = time.perf_counter()
    pieces = []
    for piece in engine.stream(messages, args.tokens, args.image):
        pieces.append(piece)
        if show:
            sys.stdout.write(piece)
            sys.stdout.flush()
    if show:
        print()
    return "".join(pieces).strip(), time.perf_counter() - start, len(pieces)


def chat(engine, args):
    messages = []
    print(f"{engine.name} loaded. /reset clears the history, /exit quits.")
    while True:
        try:
            text = input("\nYou> ").strip()
        except (EOFError, KeyboardInterrupt):
            print()
            break
        if not text:
            continue
        if text in ("/exit", "/quit"):
            break
        if text == "/reset":
            messages.clear()
            if hasattr(engine, "reset"):
                engine.reset()
            print("History cleared.")
            continue
        messages.append({"role": "user", "content": text})
        print("\nBonsai> ", end="", flush=True)
        answer, elapsed, count = respond(engine, messages, args)
        if not answer:
            print("Empty answer; raise the token budget with --tokens")
            messages.pop()
            continue
        messages.append({"role": "assistant", "content": answer})
        stats(args, elapsed, count)


def stats(args, elapsed, count):
    if not args.quiet:
        print(f"[{count} tokens | {elapsed:.1f}s | {count / max(elapsed, 1e-9):.1f} tok/s]",
              file=sys.stderr)


def main():
    args = options()
    text = question(args)
    if args.model == "asm":
        start = time.perf_counter()
        engine = Asm(args.think, {"temperature": args.temp})
        load_time = time.perf_counter() - start
    else:
        engine_cls = Bonsai27 if args.model == "27b" else Bonsai9
        pack = MODELS / ("bonsai-25-text" if args.model == "27b" else "bonsai-9b-mlx")
        if not pack.is_dir():
            sys.exit(f"model pack missing: {pack}\nSee docs/models.md")
        start = time.perf_counter()
        engine = engine_cls(args.think, sampling(pack, args.temp))
        load_time = time.perf_counter() - start
    if not text:
        if args.image:
            sys.exit("--image needs a question")
        chat(engine, args)
        return
    messages = [{"role": "user", "content": text}]
    answer, elapsed, count = respond(engine, messages, args)
    if not answer:
        sys.exit("Empty answer; raise the token budget with --tokens")
    if not args.quiet:
        print(f"[{engine.name} | load {load_time:.1f}s | {count} tokens | "
              f"{elapsed:.1f}s | {count / max(elapsed, 1e-9):.1f} tok/s]", file=sys.stderr)


if __name__ == "__main__":
    main()
