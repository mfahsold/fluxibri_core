#!/usr/bin/env python3
"""Optional loopback-first Pokka TTS worker using a preinstalled local bundle.

Requires pokka-tts 1.0.4 (Python 3.12+) and the separately provisioned
Pokka 1.0 Q8 or Mini Q8 bundle. No model or voice downloads occur here.
Only the bundled German male ``de`` preset is exposed as ``DE-M``.
"""

import argparse
from importlib.metadata import PackageNotFoundError, version
import json
import os
from pathlib import Path
import sys

shared = Path(__file__).resolve().parent
if not (shared / "tts_worker.py").is_file():
    shared = shared.parent
sys.path.insert(0, str(shared))

from tts_worker import Server, pcm16_wav

SUPPORTED_VERSION = "1.0.4"
SAMPLE_RATE = 24000


class Pokka:
    supported_voices = ("DE-M",)

    def __init__(self, bundle, backend):
        if backend not in ("cpu", "metal", "wgpu", "cuda"):
            raise ValueError("An explicit supported Pokka backend is required.")
        # Passing a nonexistent path to upstream is interpreted as a Hub ID.
        # Validate all required local paths before importing the optional runtime.
        root = Path(bundle).expanduser().resolve(strict=True)
        if not root.is_dir():
            raise ValueError("The Pokka bundle must be a local directory.")
        for name in ("config.json", "model.safetensors", "tokenizer-v5.json",
                     "voices/voices.json", "voices/presets/de.safetensors"):
            path = root / name
            if not path.is_file() or not path.resolve().is_relative_to(root):
                raise ValueError("The Pokka bundle is incomplete or leaves its directory.")
        if not (root / "assets").is_dir() or not (root / "assets").resolve().is_relative_to(root):
            raise ValueError("The Pokka frontend assets must be local.")
        config = json.loads((root / "config.json").read_text(encoding="utf-8"))
        registry = json.loads((root / "voices/voices.json").read_text(encoding="utf-8"))
        if (not isinstance(config, dict) or config.get("model_type") != "pokka"
                or config.get("version") not in ("pokka-1.0-q8", "pokka-mini-1.0-q8")
                or config.get("voices_dir") != "voices"):
            raise ValueError("The Pokka bundle is not a supported 1.0 Q8 release.")
        voices = registry.get("voices", []) if isinstance(registry, dict) else []
        if not any(isinstance(v, dict) and v.get("id") == "de" and v.get("lang") == "de"
                   and v.get("gender") == "M" and v.get("preset_file") == "presets/de.safetensors"
                   for v in voices):
            raise ValueError("The bundle does not provide the German male preset.")
        try:
            runtime_version = version("pokka-tts")
        except PackageNotFoundError as error:
            raise ValueError("The optional pokka-tts 1.0.4 runtime is not installed.") from error
        if runtime_version != SUPPORTED_VERSION:
            raise ValueError("Unsupported pokka-tts version; expected 1.0.4.")
        os.environ["HF_HUB_OFFLINE"] = "1"
        os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"
        from pokka import PokkaTTS

        self.engine = PokkaTTS.from_pretrained(str(root), backend=backend)
        if (self.engine.SAMPLE_RATE != SAMPLE_RATE or "de" not in self.engine.list_voices()
                or self.engine.backend != backend):
            raise ValueError("The loaded model lacks the required voice, sample rate or backend.")
        # Resolve the configured local preset once; do not allow request text
        # or a working-directory filename to select a different voice.
        self.voice = self.engine.load_voice(str(root / "voices/presets/de.safetensors"))
        self.health = {"status": "ok", "engine": "pokka", "model": config["version"],
                       "language": "de", "voices": list(self.supported_voices),
                       "voice_map": {"DE-M": "de (Thorsten)"}, "sample_rate": SAMPLE_RATE,
                       "backend": self.engine.backend, "version": {"runtime": SUPPORTED_VERSION}}

    def synth(self, text, voice):
        if voice not in self.supported_voices:
            raise ValueError("The requested German voice is unavailable.")
        samples, info = self.engine.generate(text, lang="de", voice=self.voice)
        if not isinstance(info, dict) or not isinstance(info.get("chunks"), list):
            raise ValueError("The speech worker did not report complete synthesis metadata.")
        if any(not isinstance(chunk, dict) or chunk.get("hit_cap") is not False
               for chunk in info["chunks"]) or not info["chunks"]:
            raise ValueError("The speech output was truncated by the model.")
        return pcm16_wav(samples, SAMPLE_RATE)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model-dir", required=True, type=Path)
    parser.add_argument("--backend", choices=("cpu", "metal", "wgpu", "cuda"), default="cpu")
    parser.add_argument("--bind", default="127.0.0.1")
    parser.add_argument("--port", required=True, type=int)
    args = parser.parse_args()
    try:
        engine = Pokka(args.model_dir, args.backend)
        with Server((args.bind, args.port), engine, "Pokka") as server:
            print(f"Pokka is listening on port {server.server_port}.", flush=True)
            server.serve_forever()
    except (ImportError, OSError, ValueError, RuntimeError) as error:
        parser.exit(1, f"Pokka startup failed: {error}\n")
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
