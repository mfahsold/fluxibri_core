"""User configuration and voice-runtime wiring tests for opt-in Turn Detection."""

from __future__ import annotations

import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

from fluxibri import config
from fluxibri.voice_client import audio_arguments
from fluxibri.voice_runtime import (
    VoiceRuntime,
    voice_client_turn_args,
    voice_server_turn_args,
    voice_turn_env,
)


class TurnDetectionConfigTests(unittest.TestCase):
    def test_defaults_keep_dsp_and_aec_off(self):
        cfg = config.default_config()
        snapshot = config.resolve(cfg)
        self.assertEqual(snapshot["voice"]["turn_detector"], "dsp")
        self.assertEqual(snapshot["voice"]["turn_model_dir"], "")
        self.assertIs(snapshot["audio"]["aec"], False)

    def test_valid_turn_detectors_and_aec_validate_and_resolve(self):
        for detector in ("dsp", "smart_turn_v3", "atd_nano"):
            for aec in (False, True):
                with self.subTest(detector=detector, aec=aec):
                    cfg = config.default_config()
                    cfg["profiles"]["household"]["voice"]["turn_detector"] = detector
                    cfg["profiles"]["household"]["voice"]["turn_model_dir"] = "/tmp/turn-models/" + detector
                    cfg["profiles"]["household"]["audio"]["aec"] = aec
                    config.validate(cfg)
                    snap = config.resolve(cfg)
                    self.assertEqual(snap["voice"]["turn_detector"], detector)
                    self.assertEqual(snap["voice"]["turn_model_dir"], "/tmp/turn-models/" + detector)
                    self.assertIs(snap["audio"]["aec"], aec)

    def test_invalid_turn_detector_rejected_fail_closed(self):
        for bad in ("", "whisper", "vad", "ATD_NANO", 123, True, None):
            with self.subTest(bad=bad):
                cfg = config.default_config()
                cfg["profiles"]["household"]["voice"]["turn_detector"] = bad
                with self.assertRaisesRegex(config.ConfigError, "turn_detector"):
                    config.validate(cfg)

    def test_invalid_turn_model_dir_rejected_fail_closed(self):
        for bad in (123, ["a"], "bad\0path", "line\nbreak"):
            with self.subTest(bad=bad):
                cfg = config.default_config()
                cfg["profiles"]["household"]["voice"]["turn_model_dir"] = bad
                with self.assertRaisesRegex(config.ConfigError, "turn_model_dir"):
                    config.validate(cfg)

    def test_invalid_audio_aec_rejected_fail_closed(self):
        for bad in ("true", "false", 1, 0, None, []):
            with self.subTest(bad=bad):
                cfg = config.default_config()
                cfg["profiles"]["household"]["audio"]["aec"] = bad
                with self.assertRaisesRegex(config.ConfigError, "audio.aec"):
                    config.validate(cfg)

    def test_existing_legacy_config_json_loads_with_zero_breaking_changes(self):
        legacy = {
            "schema": 1,
            "default_profile": "household",
            "profiles": {
                "household": {
                    "persona": "default",
                    "voice": {
                        "name": "DE-F",
                        "mode": "half_duplex",
                        "asr": "local",
                    },
                    "audio": {
                        "input": "",
                        "output": "",
                        "buffer_ms": 2.0,
                        "margin_ms": 15.0,
                    },
                },
                "guest": {
                    "persona": "short",
                    "voice": {
                        "name": "DE-M",
                        "mode": "half_duplex",
                        "asr": "pi",
                    },
                    "audio": {
                        "buffer_ms": 4.0,
                        "margin_ms": 20.0,
                    },
                },
            },
            "runtime": {
                "gate_url": "http://127.0.0.1:8091",
                "asr_url": "http://127.0.0.1:8086/asr",
                "tts_url": "http://127.0.0.1:8085/tts",
                "chat_url": "http://127.0.0.1:8091/v1/chat/completions",
                "model": "agent",
            },
        }
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "config.json"
            path.write_text(json.dumps(legacy), encoding="utf-8")
            loaded = config.load(path)
            home_snap = config.resolve(loaded, "household")
            guest_snap = config.resolve(loaded, "guest")
        self.assertEqual(home_snap["voice"]["turn_detector"], "dsp")
        self.assertEqual(home_snap["voice"]["turn_model_dir"], "")
        self.assertIs(home_snap["audio"]["aec"], False)
        self.assertEqual(guest_snap["voice"]["turn_detector"], "dsp")
        self.assertEqual(guest_snap["voice"]["turn_model_dir"], "")
        self.assertIs(guest_snap["audio"]["aec"], False)

    def test_session_overrides_allow_turn_detector_and_aec_not_model_dir(self):
        cfg = config.default_config()
        snap = config.resolve(cfg, overrides={"voice.turn_detector": "smart_turn_v3", "audio.aec": True})
        self.assertEqual(snap["voice"]["turn_detector"], "smart_turn_v3")
        self.assertIs(snap["audio"]["aec"], True)
        with self.assertRaisesRegex(config.ConfigError, "turn_detector"):
            config.resolve(cfg, overrides={"voice.turn_detector": "unknown"})
        with self.assertRaisesRegex(config.ConfigError, "unknown session override"):
            config.resolve(cfg, overrides={"voice.turn_model_dir": "/tmp/untrusted"})

    def test_default_turn_model_dir_helper(self):
        self.assertTrue(str(config.default_turn_model_dir("smart_turn_v3")).endswith("/.fluxibri/models/turn/smart_turn_v3"))
        self.assertTrue(str(config.default_turn_model_dir("atd_nano")).endswith("/.fluxibri/models/turn/atd_nano"))
        with self.assertRaises(config.ConfigError):
            config.default_turn_model_dir("dsp")


class VoiceRuntimeTurnWiringTests(unittest.TestCase):
    def test_runtime_and_client_argument_helpers(self):
        default_profile = config.resolve(config.default_config())
        self.assertEqual(voice_turn_env(default_profile), {
            "FLUXIBRI_TURN_DETECTOR": "dsp",
            "FLUXIBRI_TURN_MODEL_DIR": "",
            "FLUXIBRI_AUDIO_AEC": "0",
        })
        self.assertEqual(voice_server_turn_args(default_profile), ["--turn-detector", "dsp"])
        self.assertEqual(voice_client_turn_args(default_profile), [])

        custom_cfg = config.default_config()
        custom_cfg["profiles"]["household"]["voice"]["turn_detector"] = "atd_nano"
        custom_cfg["profiles"]["household"]["voice"]["turn_model_dir"] = "/opt/models/atd_nano"
        custom_cfg["profiles"]["household"]["audio"]["aec"] = True
        custom_profile = config.resolve(custom_cfg)
        self.assertEqual(voice_turn_env(custom_profile), {
            "FLUXIBRI_TURN_DETECTOR": "atd_nano",
            "FLUXIBRI_TURN_MODEL_DIR": "/opt/models/atd_nano",
            "FLUXIBRI_AUDIO_AEC": "1",
        })
        self.assertEqual(voice_server_turn_args(custom_profile), [
            "--turn-detector", "atd_nano",
            "--turn-model-dir", "/opt/models/atd_nano",
        ])
        self.assertEqual(voice_client_turn_args(custom_profile), [
            "--turn-detector", "atd_nano",
            "--aec",
        ])

        cli_args = audio_arguments({
            "profile": custom_profile,
            "metadata": {"audio_socket": "/tmp/voice.sock"},
        })
        self.assertIn("--turn-detector", cli_args)
        self.assertIn("atd_nano", cli_args)
        self.assertIn("--aec", cli_args)

    def test_voice_runtime_start_passes_turn_env_and_cli_flags(self):
        cfg = config.default_config()
        cfg["profiles"]["household"]["voice"]["turn_detector"] = "smart_turn_v3"
        cfg["profiles"]["household"]["voice"]["turn_model_dir"] = "/tmp/turn/smart_turn_v3"
        cfg["profiles"]["household"]["audio"]["aec"] = True
        profile = config.resolve(cfg)
        profile["session_id"] = "s_test123"
        profile["state_dir"] = "/tmp/state"
        profile["control_socket"] = "/tmp/control.sock"

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            sock = root / "voice.sock"
            captured = {}

            class FakeProc:
                def poll(self):
                    return None

            def fake_popen(cmd, *, cwd, env, stdout, stderr, start_new_session):
                captured["cmd"] = cmd
                captured["env"] = env
                sock.write_text("", encoding="utf-8")
                return FakeProc()

            runtime = VoiceRuntime(root, sock, profile, grant_id="g_test")
            with mock.patch("fluxibri.network.voice_runtime", return_value=profile["runtime"]), \
                    mock.patch("fluxibri.voice_runtime.subprocess.Popen", side_effect=fake_popen), \
                    mock.patch.dict(os.environ, {"FLUXIBRI_VOICE_LOG": str(root / "voice.log")}):
                runtime.start(timeout=2.0)
            runtime._log_handle.close()

        self.assertEqual(captured["env"]["FLUXIBRI_TURN_DETECTOR"], "smart_turn_v3")
        self.assertEqual(captured["env"]["FLUXIBRI_TURN_MODEL_DIR"], "/tmp/turn/smart_turn_v3")
        self.assertEqual(captured["env"]["FLUXIBRI_AUDIO_AEC"], "1")
        self.assertIn("--turn-detector", captured["cmd"])
        self.assertIn("smart_turn_v3", captured["cmd"])
        self.assertIn("--turn-model-dir", captured["cmd"])
        self.assertIn("/tmp/turn/smart_turn_v3", captured["cmd"])


if __name__ == "__main__":
    unittest.main()
