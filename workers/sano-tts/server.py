#!/usr/bin/env python3
"""Loopback-first Fluxibri TTS worker backed by an installed sanoTTS German voice."""

import argparse
from importlib.metadata import version
import json
from pathlib import Path
import sys


shared = Path(__file__).resolve().parent
if not (shared / "tts_worker.py").is_file():
    shared = shared.parent
sys.path.insert(0, str(shared))

from tts_worker import Server, VOICES, pcm16_wav


MODEL = "de-thorsten-nano"
SAMPLE_RATE = 24000
SPEAKER = "Thorsten"


class VoiceDirectoryError(ValueError):
    """An operator-facing local voice validation error without private paths."""


def local_asset(directory, name):
    if isinstance(name, str) and name and not Path(name).is_absolute():
        path = (directory / name).resolve()
        if path.is_relative_to(directory) and path.is_file():
            return path
    raise VoiceDirectoryError("The voice package must reference existing files inside its directory.")


def german_voice(voice_dir):
    directory = voice_dir.expanduser().resolve()
    try:
        metadata = json.loads(local_asset(directory, "meta.json").read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError):
        raise VoiceDirectoryError("The local voice metadata could not be read.") from None
    frontend = metadata.get("frontend") if isinstance(metadata, dict) else None
    if (not isinstance(frontend, dict) or metadata.get("key") != "de-nano"
            or metadata.get("language") != "de_DE" or metadata.get("runtime") != "snt_nano"
            or metadata.get("sample_rate") != SAMPLE_RATE or frontend.get("type") != "piper-espeak"
            or frontend.get("espeak_voice") != "de" or (directory / "manifest.json").exists()):
        raise VoiceDirectoryError("Choose the local 24 kHz German de-thorsten-nano voice package.")
    for key in ("front", "dsp_decoder", "offsets_header"):
        local_asset(directory, metadata.get(key))
    if metadata.get("dec"):
        local_asset(directory, metadata["dec"])
    local_asset(directory, frontend.get("phoneme_config"))
    return directory


class Sano:
    def __init__(self, voice_dir):
        directory = german_voice(voice_dir)
        from sanotts import Synthesizer

        self.engine = Synthesizer(voice_dir=directory)
        if self.engine.sample_rate != SAMPLE_RATE:
            raise VoiceDirectoryError("The German voice must produce 24 kHz audio.")
        self.health = {
            "status": "ok",
            "engine": "sanotts",
            "model": MODEL,
            "language": "de",
            "speaker": SPEAKER,
            "voices": list(VOICES),
            "voice_map": dict.fromkeys(VOICES, SPEAKER),
            "sample_rate": SAMPLE_RATE,
            "version": {"runtime": version("sanotts")},
        }

    def synth(self, text, _voice):
        result = self.engine.synthesize(text)
        if result.sample_rate != SAMPLE_RATE:
            raise ValueError("The German voice returned an unexpected sample rate.")
        return pcm16_wav(result.audio, result.sample_rate)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--voice-dir", required=True, type=Path)
    parser.add_argument("--bind", default="127.0.0.1")
    parser.add_argument("--port", required=True, type=int)
    args = parser.parse_args()
    try:
        engine = Sano(args.voice_dir)
        with Server((args.bind, args.port), engine, "sanoTTS") as server:
            print(f"sanoTTS is listening on port {server.server_port}.", flush=True)
            server.serve_forever()
    except VoiceDirectoryError as error:
        parser.exit(1, f"sanoTTS startup failed. {error}\n")
    except ImportError:
        parser.exit(1, 'sanoTTS startup failed. Install "sanotts[piper]==0.7.0".\n')
    except (OSError, ValueError, RuntimeError, TypeError, KeyError) as error:
        parser.exit(1, f"sanoTTS startup failed ({type(error).__name__}). Check the voice package and listener.\n")
    except KeyboardInterrupt:
        pass


if __name__ == "__main__":
    main()
