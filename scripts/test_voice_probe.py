"""Regression tests for the voice probe at the audio socket boundary."""

import contextlib
import io
from pathlib import Path
import re
import socket
import struct
import tempfile
import time
import unittest
import wave

from scripts import voice_probe as probe


class VoiceProbeTest(unittest.TestCase):
    def setUp(self):
        stack = contextlib.ExitStack()
        self.addCleanup(stack.close)
        self.wav = Path(stack.enter_context(tempfile.TemporaryDirectory())) / "reply.wav"
        self.sender, self.receiver = socket.socketpair()
        stack.enter_context(self.sender)
        stack.enter_context(self.receiver)
        stack.enter_context(contextlib.redirect_stdout(io.StringIO()))
        self.errors = stack.enter_context(contextlib.redirect_stderr(io.StringIO()))

    def send_audio(self, *values):
        payload = struct.pack("<If", 0, 100.0) + struct.pack("<%df" % len(values), *values)
        probe.send(self.sender, probe.FRAME, payload)

    def test_float_audio_becomes_playable_pcm_and_done_leaves_next_turn_unread(self):
        probe.send(self.sender, probe.STATUS, b'{"stage":"speaking"}')
        self.send_audio(-1.0, -0.5, 0.0, 0.5, 1.0)
        probe.send(self.sender, probe.STATUS, b'{"stage":"done"}')
        probe.send(self.sender, probe.TRANSCRIPT, b"following turn")

        self.assertEqual(probe.record_reply(self.receiver, self.wav, 1), 0)
        with wave.open(str(self.wav), "rb") as wav:
            self.assertEqual((wav.getframerate(), wav.getnchannels(), wav.getsampwidth()),
                             (48_000, 1, 2))
            self.assertEqual(wav.getnframes(), 5)
            self.assertEqual(struct.unpack("<5h", wav.readframes(5)),
                             (-32768, -16384, 0, 16384, 32767))
        self.assertEqual(probe.receive(self.receiver, time.monotonic() + 1),
                         (probe.TRANSCRIPT, b"following turn"))

    def test_disconnect_after_audio_leaves_a_diagnostic_wav_and_fails_the_probe(self):
        self.send_audio(0.5)
        self.sender.shutdown(socket.SHUT_WR)
        self.assertEqual(probe.record_reply(self.receiver, self.wav, 1), 4)
        self.assertIn("turn did not finish", self.errors.getvalue())
        with wave.open(str(self.wav), "rb") as wav:
            self.assertEqual(wav.getnframes(), 1)

    def test_reply_audio_cannot_pass_a_mismatched_expectation(self):
        for transcript, answer, error in (
            ("sechs", "siebenundvierzig", "Transcript did not contain 'siebenundvierzig'."),
            ("Siebenundvierzig", "Kannst du mir den Zettel mit siebenundvierzig zeigen?",
             "Answer did not match '(?:47|siebenundvierzig)[.!]?'."),
            ("Siebenundvierzig", "SIEBENUNDVIERZIG.", ""),
        ):
            with self.subTest(answer=answer):
                self.errors.truncate(0)
                self.errors.seek(0)
                probe.send(self.sender, probe.TRANSCRIPT, transcript.encode())
                probe.send(self.sender, probe.TEXT, answer.encode())
                self.send_audio(0.5)
                probe.send(self.sender, probe.STATUS, b'{"stage":"done"}')
                pattern = re.compile(r"(?:47|siebenundvierzig)[.!]?", re.IGNORECASE)
                self.assertEqual(probe.record_reply(
                    self.receiver, self.wav, 1, transcript_contains="siebenundvierzig",
                    answer_pattern=pattern), 6 if error else 0)
                self.assertEqual(self.errors.getvalue().strip(), error)

    def test_timing_out_after_partial_audio_cannot_pass(self):
        self.send_audio(0.5)
        self.assertEqual(probe.record_reply(self.receiver, self.wav, 0.05), 4)
        self.assertIn("turn did not finish", self.errors.getvalue())


if __name__ == "__main__":
    unittest.main()
