"""Use the same submitted audio when the local ear has no words."""

import struct
from unittest import mock

from voice import fluxibri_voice as chain


def test_empty_local_transcript_retries_submitted_audio_on_pi():
    server = chain.ChainServer("/unused")
    server.asr_mode = "local"
    audio = struct.pack("<fff", 0.25, 0.25, 0.25)
    with mock.patch.object(server.ear, "transcribe", return_value="") as local, \
            mock.patch.object(chain, "post_bytes", return_value=b'{"text": "der Film"}') as pi:
        assert server.hear(audio) == "der Film"

    local.assert_called_once_with(audio)
    expected_wav = chain.wav_bytes(struct.pack("<h", 8191), chain.ASR_RATE)
    pi.assert_called_once_with(server.asr_url, expected_wav, "audio/wav", 20.0)


def test_nonempty_local_transcript_is_used_without_second_recognition():
    server = chain.ChainServer("/unused")
    server.asr_mode = "local"
    with mock.patch.object(server.ear, "transcribe", return_value="D-Movie"), \
            mock.patch.object(chain, "post_bytes") as pi:
        assert server.hear(struct.pack("<fff", 0.25, 0.25, 0.25)) == "D-Movie"
    pi.assert_not_called()


def test_zero_frame_local_turn_needs_no_remote_recognition():
    server = chain.ChainServer("/unused")
    server.asr_mode = "local"
    with mock.patch.object(server.ear, "transcribe", return_value=""), \
            mock.patch.object(chain, "post_bytes") as pi:
        assert server.hear(b"") == ""
    pi.assert_not_called()


def test_local_ear_kill_terminates_process_group_reaps_and_closes_pipes():
    import subprocess
    import sys

    ear = chain.LocalEar()
    proc = subprocess.Popen(
        [sys.executable, "-c", "import time; time.sleep(30)"],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
        start_new_session=True,
    )
    ear.proc = proc
    ear._kill()
    assert ear.proc is None
    assert proc.poll() is not None
    assert proc.stdin.closed
    assert proc.stdout.closed
