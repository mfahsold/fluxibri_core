#!/usr/bin/env python3
"""Drive the voice-chain server once and save the spoken reply as a wav.

This isolates the chain (ASR -> brain -> TTS) from the Swift/Cocoa/AudioUnit
turn machine that talks over the same socket. The reproduce steps for "is
there anything to hear at all": play the wav with afplay. Works against `python -m voice.fluxibri_voice`.

Standard library + numpy. The reference user-turn PCM is the slice of
voice/assets/voices/de.flac that the previous session
captured; it is real human speech and triggers the model in character.
Those private recordings live outside Git and can be absent on a fresh
machine; pass --turn with any 48 kHz mono float32 PCM capture instead.

    python3 scripts/voice_probe.py                  # uses defaults
    python3 scripts/voice_probe.py --seconds 15     # wait up to 15 s for reply
    afplay .run/voice_reply.wav                     # listen offline
"""

from __future__ import annotations

import argparse
import json
import os
import socket
import struct
import sys
import time
import wave
from pathlib import Path

# We read and write 32-bit little-endian float PCM with stdlib only.
# Without numpy, "RMS of N samples" = sqrt(sum(f_i ** 2) / N).

# Protocol kinds (mirror of voice/client/Shared/Connection.swift).
HELLO = 0x10
FRAME = 0x11
TEXT = 0x12
ASSETS_KIND = 0x13
ERROR_KIND = 0x14
READY = 0x15
TRANSCRIPT = 0x16
GRANT = 0x17
START = 0x02
UTTERANCE = 0x04

HERE = Path(__file__).resolve().parent
RUN = HERE.parent / ".run"
# the chain's socket (voice/talk.sh starts it there)
DEFAULT_SOCKET = Path(os.environ.get("CHAIN_SOCKET") or os.environ.get("HARU_SOCKET")
                      or os.path.join(os.environ.get("TMPDIR", "/tmp"), "voice.sock"))
DEFAULT_USER_PCM = Path("/tmp/voice_real.pcm")
DEFAULT_OUT_WAV = RUN / "voice_reply.wav"


def recvn(sock: socket.socket, n: int) -> bytes:
    """Read exactly n bytes or raise."""
    buf = bytearray()
    while len(buf) < n:
        chunk = sock.recv(min(65536, n - len(buf)))
        if not chunk:
            raise ConnectionError("server closed")
        buf.extend(chunk)
    return bytes(buf)


def send(sock: socket.socket, kind: int, payload: bytes) -> None:
    """Send a single kind-prefixed framed message."""
    sock.sendall(struct.pack("<BI", kind, len(payload)) + payload)


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--socket", type=Path, default=DEFAULT_SOCKET)
    p.add_argument("--turn", type=Path, default=DEFAULT_USER_PCM,
                   help="48 kHz mono float32 user turn (a known speech clip)")
    p.add_argument("--out", type=Path, default=DEFAULT_OUT_WAV,
                   help="where to write the model's reply as 24 kHz mono float wav")
    p.add_argument("--seconds", type=float, default=30.0,
                   help="max wait for the model to finish speaking")
    p.add_argument("--language", default="de")
    args = p.parse_args(argv)

    if not args.socket.exists():
        print("server socket not found at %s — start it with:\n" % args.socket
              + "  fluxibri voice\n", file=sys.stderr)
        return 2

    if not args.turn.exists():
        print("user turn not found at %s — pass --turn with a 48 kHz "
              "mono float32 capture (private voice/assets/voices/de.flac "
              "is optional)" % args.turn, file=sys.stderr)
        return 2

    args.out.parent.mkdir(parents=True, exist_ok=True)

    sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    sock.connect(str(args.socket))
    sock.settimeout(args.seconds + 5)

    def recv_msg() -> tuple[int, bytes] | None:
        head = sock.recv(5)
        if not head:
            return None
        kind = head[0]
        n = struct.unpack("<I", head[1:5])[0]
        return kind, recvn(sock, n)

    # The current server sends ASSETS first and waits for START.  A gated
    # server sends its grant verdict after START; an ungated one goes
    # straight to HELLO.  Wait for what is deterministic, then open the
    # conversation instead of deadlocking on an optional grant frame.
    t0 = time.monotonic()
    got_assets = False
    while not got_assets:
        if time.monotonic() - t0 > 30:
            print("server did not announce assets in time", file=sys.stderr)
            return 3
        try:
            msg = recv_msg()
        except (socket.timeout, ConnectionError):
            print("server closed during greeting", file=sys.stderr)
            return 3
        if msg is None:
            print("server closed during greeting", file=sys.stderr)
            return 3
        kind, payload = msg
        if kind == ASSETS_KIND:
            try:
                data = json.loads(payload)
                print("assets: %s @ %s"
                      % (data.get("language", "?"), data.get("voice", "default")))
            except Exception:
                print("assets: <binary>")
            got_assets = True
        elif kind == ERROR_KIND:
            print("server error: %s" % payload.decode("utf-8", "replace"),
                  file=sys.stderr)
            return 3

    # Open conversation.
    send(sock, START, json.dumps({"language": args.language}).encode())
    print("\nconversation opened (waiting for HELLO once the prompt is warm)")

    # The server replies HELLO with frame_samples + step_ms, plus the very
    # first synthesised model frame, before it goes quiet waiting for the
    # user's turn audio. We eat the warm-up reply frames here.
    deadline_hello = time.monotonic() + 60
    got_hello = False
    while not got_hello and time.monotonic() < deadline_hello:
        try:
            msg = recv_msg()
        except (socket.timeout, ConnectionError):
            break
        if msg is None:
            break
        kind, payload = msg
        if kind == HELLO:
            try:
                hello = json.loads(payload)
                print("hello:  step %.0f ms, frame %d samples @ %d Hz"
                      % (hello.get("step_ms", 0),
                         hello.get("frame_samples", 0),
                         hello.get("sample_rate", 0)))
            except Exception:
                print("hello:  <binary %d bytes>" % len(payload))
            got_hello = True
        elif kind == GRANT:
            print("gate:   %s" % payload.decode("utf-8", "replace").strip())
        elif kind == FRAME:
            # The pre-roll that the model emits while the prompt runs. We
            # discard it: it is the prompt itself, not a reply to a user.
            continue
        elif kind == ERROR_KIND:
            print("server error during warm-up: %s"
                  % payload.decode("utf-8", "replace"), file=sys.stderr)
            return 3
    if not got_hello:
        print("did not see HELLO within 60 s", file=sys.stderr)
        return 3

    print("sending user turn")
    pcm_bytes = Path(args.turn).read_bytes()
    pcm_n = len(pcm_bytes) // 4  # 4 bytes per float32
    print("user turn: %d samples (%.1f s)" % (pcm_n, pcm_n / 48000.0))
    send(sock, UTTERANCE, pcm_bytes)

    transcript: str | None = None
    text_parts: list[str] = []
    reply_chunks: list[bytes] = []
    errors: list[str] = []
    sum_sq = 0.0
    total_n = 0

    deadline = time.monotonic() + args.seconds
    while time.monotonic() < deadline:
        try:
            msg = recv_msg()
        except (socket.timeout, ConnectionError):
            break
        if msg is None:
            break
        kind, payload = msg
        if kind == READY and not payload:
            # Some servers signal end-of-turn with an empty READY frame;
            # we keep listening until the deadline or socket close.
            continue
        if kind == TRANSCRIPT and transcript is None:
            transcript = payload.decode("utf-8", "replace")
        elif kind == TEXT:
            text_parts.append(payload.decode("utf-8", "replace"))
        elif kind == ERROR_KIND:
            detail = payload.decode("utf-8", "replace")
            errors.append(detail)
            print("server error: %s" % detail, file=sys.stderr)
        elif kind == FRAME:
            # The live wire frame has an 8-byte <If header ahead of the
            # 24 kHz float32 mono PCM. Skip the header for the wav.
            pcm_reply = payload[8:] if len(payload) > 8 else b""
            if pcm_reply:
                reply_chunks.append(pcm_reply)
                # RMS incrementally so we don't need to re-parse the bytes
                # for the print.
                unpacked = struct.unpack("<%df" % (len(pcm_reply) // 4), pcm_reply)
                for f in unpacked:
                    sum_sq += f * f
                total_n += len(unpacked)

    audio_bytes = b"".join(reply_chunks)
    duration_s = total_n / 24000.0
    rms = (sum_sq / total_n) ** 0.5 if total_n else 0.0
    text = "".join(text_parts)

    wave_write = wave.open(str(args.out), "wb")
    wave_write.setnchannels(1)
    wave_write.setsampwidth(4)
    wave_write.setframerate(24000)
    wave_write.writeframes(audio_bytes)
    wave_write.close()

    print()
    print("--- reply diagnostics ---")
    print("ASR:        %s" % (transcript or "(no transcript)"))
    print("frames:     %d" % len(reply_chunks))
    print("audio:      %d samples (%.1f s @ 24 kHz)" % (total_n, duration_s))
    print("rms:        %.4f (model noise floor ~0.001; <0.005 means silence)" % rms)
    print("model text: %s" % (text[:200] + ("..." if len(text) > 200 else "")))
    print("errors:     %d" % len(errors))
    print("wav:        %s (%.1f KB)" % (args.out, args.out.stat().st_size / 1024))

    if errors:
        return 4
    if total_n == 0:
        print("\nNO REPLY AUDIO — server emitted no speech frames. The 'no hear' issue")
        print("is upstream of the Swift client; the model + ASR + lead-silence are not")
        print("producing output for this turn. Try a longer --turn and re-run.")
        return 4
    if rms < 0.005:
        print("\nREPLY WAS SILENCE (RMS < 0.005). The model emitted token frames but no")
        print("audible speech; this matches what the synth `say` voice probe saw. The")
        print("real-voice de.flac reference should not land here. Re-run with the")
        print("reference turn in --turn.")
        return 5
    print("\nHEAR IT: afplay %s" % args.out)
    return 0


if __name__ == "__main__":
    sys.exit(main())
