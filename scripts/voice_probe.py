#!/usr/bin/env python3
"""Send one recorded turn to a listening Fluxibri Voice socket.

Supply mono 48 kHz little-endian float32 PCM without a file header. The
probe uses the native client protocol, finishes on the server's "done"
stage and writes a playable 48 kHz mono signed 16-bit PCM WAV. It uses
the Python standard library and does not open a microphone or a speaker.
The transcript can be checked for a substring and the full reply against a
regular expression. Both checks ignore case. A mismatch exits with 6 and
keeps the diagnostic WAV.

    python3 scripts/voice_probe.py --socket /path/to/voice.sock --turn input.f32
    afplay .run/voice_reply.wav
"""

from __future__ import annotations

import argparse
import json
import math
import os
from pathlib import Path
import re
import socket
import struct
import sys
import time
import wave

# Wire format shared with voice/client/Shared/Connection.swift.
HELLO = 0x10
FRAME = 0x11
TEXT = 0x12
ASSETS_KIND = 0x13
ERROR_KIND = 0x14
TRANSCRIPT = 0x16
GRANT = 0x17
STATUS = 0x18
START = 0x02
UTTERANCE = 0x04
SAMPLE_RATE = 48_000
MAX_FRAME_BYTES = 8 * 1024 * 1024  # 8 MiB, matches voice/client/Shared/Connection.swift
MESSAGE_HEADER = struct.Struct("<BI")
FRAME_HEADER = struct.Struct("<If")

RUN = Path(__file__).resolve().parents[1] / ".run"
DEFAULT_SOCKET = Path(os.environ.get("CHAIN_SOCKET") or os.environ.get("HARU_SOCKET")
                      or os.path.join(os.environ.get("TMPDIR", "/tmp"), "voice.sock"))
DEFAULT_USER_PCM = Path("/tmp/voice_real.pcm")
DEFAULT_OUT_WAV = RUN / "voice_reply.wav"


def recvn(sock: socket.socket, n: int, deadline: float | None = None) -> bytes:
    """Read exactly n bytes, including when a message arrives in fragments."""
    buf = bytearray()
    while len(buf) < n:
        if deadline is not None:
            remaining = deadline - time.monotonic()
            if remaining <= 0:
                raise socket.timeout("deadline reached")
            sock.settimeout(remaining)
        chunk = sock.recv(min(65536, n - len(buf)))
        if not chunk:
            raise ConnectionError("server closed the socket")
        buf.extend(chunk)
    return bytes(buf)


def send(sock: socket.socket, kind: int, payload: bytes) -> None:
    if len(payload) > MAX_FRAME_BYTES:
        raise ValueError(
            "oversized outgoing frame: %d bytes (limit %d)" % (len(payload), MAX_FRAME_BYTES)
        )
    sock.sendall(MESSAGE_HEADER.pack(kind, len(payload)) + payload)


def receive(sock: socket.socket, deadline: float) -> tuple[int, bytes]:
    kind, length = MESSAGE_HEADER.unpack(recvn(sock, MESSAGE_HEADER.size, deadline))
    if length > MAX_FRAME_BYTES:
        raise ValueError(
            "oversized frame: %d bytes (limit %d)" % (length, MAX_FRAME_BYTES)
        )
    payload = recvn(sock, length, deadline)
    if kind == ERROR_KIND:
        raise ValueError("server error: " + payload.decode("utf-8", "replace"))
    return kind, payload


def open_conversation(sock: socket.socket, language: str) -> None:
    deadline = time.monotonic() + 30
    while True:
        kind, payload = receive(sock, deadline)
        if kind == ASSETS_KIND:
            break
    send(sock, START, json.dumps({"language": language}).encode())
    deadline = time.monotonic() + 60
    while True:
        kind, payload = receive(sock, deadline)
        if kind == HELLO:
            return
        if kind == GRANT:
            print("gate: " + payload.decode("utf-8", "replace"))


def record_reply(sock: socket.socket, output: Path, seconds: float, *,
                 transcript_contains: str = "", answer_pattern: re.Pattern[str] | None = None) -> int:
    deadline = time.monotonic() + seconds
    text_parts = []
    transcript = ""
    frames = samples = 0
    sum_sq = 0.0
    problem = ""
    with wave.open(str(output), "wb") as wav:
        wav.setparams((1, 2, SAMPLE_RATE, 0, "NONE", "not compressed"))
        try:
            while True:
                kind, payload = receive(sock, deadline)
                if kind == STATUS and json.loads(payload)["stage"] == "done":
                    break
                if kind == TRANSCRIPT:
                    transcript = payload.decode("utf-8", "replace")
                elif kind == TEXT:
                    text_parts.append(payload.decode("utf-8", "replace"))
                elif kind == FRAME:
                    audio = payload[FRAME_HEADER.size:]
                    if len(payload) < FRAME_HEADER.size or len(audio) % 4:
                        raise ValueError("invalid float32 audio frame")
                    floats = struct.unpack("<%df" % (len(audio) // 4), audio)
                    pcm = bytearray()
                    for value in floats:
                        if not math.isfinite(value):
                            raise ValueError("non-finite sample in audio frame")
                        sample = max(-32768, min(32767, round(value * 32768)))
                        pcm.extend(struct.pack("<h", sample))
                        sum_sq += value * value
                    wav.writeframesraw(pcm)
                    frames += 1
                    samples += len(floats)
        except (OSError, ValueError, KeyError) as error:
            problem = "turn did not finish: %s" % error

    rms = math.sqrt(sum_sq / samples) if samples else 0.0
    print("ASR:        %s" % (transcript or "(no transcript)"))
    print("frames:     %d" % frames)
    print("audio:      %d samples (%.3f s @ %d Hz)" % (samples, samples / SAMPLE_RATE, SAMPLE_RATE))
    print("rms:        %.4f" % rms)
    answer = "".join(text_parts)
    print("model text: %s" % answer)
    print("wav:        %s" % output)
    if problem:
        print(problem, file=sys.stderr)
        return 4
    if not samples:
        print("Turn completed without reply audio.", file=sys.stderr)
        return 4
    if rms < 0.005:
        print("Reply audio is below the probe's RMS threshold (0.005).", file=sys.stderr)
        return 5
    if transcript_contains.casefold() not in transcript.casefold():
        print("Transcript did not contain %r." % transcript_contains, file=sys.stderr)
        return 6
    if answer_pattern is not None and not answer_pattern.fullmatch(answer.strip()):
        print("Answer did not match %r." % answer_pattern.pattern, file=sys.stderr)
        return 6
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--socket", type=Path, default=DEFAULT_SOCKET, help="listening voice-chain audio socket")
    parser.add_argument("--turn", type=Path, default=DEFAULT_USER_PCM, help="48 kHz mono raw float32 speech")
    parser.add_argument("--out", type=Path, default=DEFAULT_OUT_WAV, help="48 kHz mono 16-bit PCM reply WAV")
    parser.add_argument("--seconds", type=float, default=30.0, help="deadline for the submitted turn")
    parser.add_argument("--language", default="de")
    parser.add_argument("--transcript-contains", default="", help="require this text in the ASR transcript")
    parser.add_argument("--answer-matches", help="match the full reply against a case-insensitive regex")
    args = parser.parse_args(argv)
    if not math.isfinite(args.seconds) or args.seconds <= 0:
        parser.error("--seconds must be a positive finite duration")
    try:
        answer_pattern = (re.compile(args.answer_matches, re.IGNORECASE)
                          if args.answer_matches is not None else None)
    except re.error as error:
        parser.error("--answer-matches: %s" % error)
    if not args.turn.is_file():
        print("Supply a raw speech recording with --turn.", file=sys.stderr)
        return 2
    pcm = args.turn.read_bytes()
    if not pcm or len(pcm) % 4:
        print("Input must contain whole float32 samples.", file=sys.stderr)
        return 2
    if len(pcm) > MAX_FRAME_BYTES:
        print(
            "Input exceeds maximum frame size (%d > %d bytes)." % (len(pcm), MAX_FRAME_BYTES),
            file=sys.stderr,
        )
        return 2
    if not args.socket.exists():
        print("Listening audio socket not found: %s" % args.socket, file=sys.stderr)
        return 2
    args.out.parent.mkdir(parents=True, exist_ok=True)
    with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as sock:
        try:
            sock.connect(str(args.socket))
            open_conversation(sock, args.language)
            print("user turn: %d samples" % (len(pcm) // 4))
            send(sock, UTTERANCE, pcm)
        except (OSError, ValueError) as error:
            print("Could not start voice turn: %s" % error, file=sys.stderr)
            return 3
        return record_reply(sock, args.out, args.seconds,
                            transcript_contains=args.transcript_contains,
                            answer_pattern=answer_pattern)


if __name__ == "__main__":
    sys.exit(main())
