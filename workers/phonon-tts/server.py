#!/usr/bin/env python3
"""Loopback-first Fluxibri TTS worker backed by an installed Phonon checkpoint."""

import argparse
from importlib.metadata import version
import os
from pathlib import Path
import sys


shared = Path(__file__).resolve().parent
if not (shared / "tts_worker.py").is_file():
    shared = shared.parent
sys.path.insert(0, str(shared))

from tts_worker import Server, VOICES, pcm16_wav


class Phonon:
    def __init__(self, checkpoint, language, voices):
        os.environ["HF_HUB_OFFLINE"] = "1"
        import ptts

        model_dir = checkpoint.expanduser().resolve(strict=True)
        for filename in ("config.json", "tokenizer.json", "model.q8.gguf",
                         "default-voice.safetensors"):
            if not (model_dir / filename).is_file():
                raise ValueError(f"Local checkpoint is missing {filename}.")
        self.engine = ptts.TTS(str(model_dir), lang=language, quant="q8", device="cpu")
        if language not in self.engine.languages:
            raise ValueError(f"The checkpoint does not speak {language}.")
        for name, file in voices.items():
            path = file.expanduser().resolve(strict=True)
            if not path.is_file():
                raise ValueError(f"The {name} voice must be a local file.")
            self.engine.add_voice(name, str(path))
        self.voices = voices
        self.sample_rate = self.engine.sample_rate
        self.health = {"status": "ok", "engine": "phonon", "model": model_dir.name,
                       "language": language, "voices": list(VOICES),
                       "version": {"runtime": version("ptts"), "quant": "q8"}}

    def synth(self, text, voice):
        samples = self.engine.synth(text, voice=voice if voice in self.voices else None)
        return pcm16_wav(samples, self.sample_rate)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--model-dir", required=True, type=Path)
    parser.add_argument("--bind", default="127.0.0.1")
    parser.add_argument("--port", required=True, type=int)
    parser.add_argument("--language", default="de")
    parser.add_argument("--female-voice", type=Path)
    parser.add_argument("--male-voice", type=Path)
    args = parser.parse_args()
    voices = {name: path for name, path in zip(VOICES, (args.female_voice, args.male_voice))
              if path is not None}
    try:
        engine = Phonon(args.model_dir, args.language, voices)
        with Server((args.bind, args.port), engine, "Phonon") as server:
            print(f"Phonon is listening on port {server.server_port}.", flush=True)
            server.serve_forever()
    except (OSError, ValueError, RuntimeError) as error:
        parser.exit(1, f"Phonon startup failed: {error}\n")
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
