"""Session domain and configuration tests; no host services or models."""

import json
from pathlib import Path
import tempfile
import threading
import time
import unittest
from unittest import mock

from fluxibri import config
from fluxibri.api import ApiError, ControlClient, ControlServer
from fluxibri.domain import Failure, Lifecycle, PowerState, VoiceActivity
from fluxibri.power import PowerAdmission, PowerClient
from fluxibri.service import SessionService
from fluxibri.ui_strings import t
from fluxibri.voice_client import _wait_for_client, audio_arguments, run_session


class ConfigTests(unittest.TestCase):
    def test_audio_client_receives_session_socket_and_selected_devices(self):
        args = audio_arguments({
            "profile": {"audio": {"input": "ISY mic", "output": "HomePod",
                                    "buffer_ms": 4, "margin_ms": 17},
                        "voice": {"mode": "full_duplex"}},
            "metadata": {"audio_socket": "/run/session.sock"},
        })
        self.assertEqual(args, ["--socket", "/run/session.sock", "--buffer-ms", "4",
                                "--margin-ms", "17", "--input", "ISY mic",
                                "--output", "HomePod", "--full-duplex"])

    def test_defaults_and_profile_resolution(self):
        data = config.default_config()
        snapshot = config.resolve(data)
        self.assertEqual(snapshot["profile"], "household")
        self.assertEqual(snapshot["voice"]["name"], "DE-F")
        self.assertEqual(snapshot["voice"]["mode"], "half_duplex")

    def test_overrides_are_whitelisted_and_validated(self):
        data = config.default_config()
        result = config.resolve(data, overrides={
            "voice.name": "DE-M", "audio.input": "ISY IMI 3000"})
        self.assertEqual(result["voice"]["name"], "DE-M")
        self.assertEqual(result["audio"]["input"], "ISY IMI 3000")
        with self.assertRaises(config.ConfigError):
            config.resolve(data, overrides={"powergate.threshold": 0})
        with self.assertRaises(config.ConfigError):
            config.resolve(data, overrides={"voice.mode": "mystery"})

    def test_config_file_is_validated(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "config.json"
            path.write_text(json.dumps({"schema": 99}))
            with self.assertRaises(config.ConfigError):
                config.load(path)

    def test_malformed_nested_sections_raise_config_error(self):
        for section, value in (("voice", "bad"), ("audio", [])):
            with self.subTest(section=section):
                data = config.default_config()
                data["profiles"]["household"][section] = value
                with self.assertRaisesRegex(config.ConfigError, section):
                    config.validate(data)
        data = config.default_config()
        data["runtime"] = []
        with self.assertRaisesRegex(config.ConfigError, "runtime"):
            config.validate(data)

    def test_audio_tuning_rejects_bool_nan_and_infinity(self):
        for value in (True, float("nan"), float("inf"), -1, 1001):
            with self.subTest(value=value):
                data = config.default_config()
                data["profiles"]["household"]["audio"]["buffer_ms"] = value
                with self.assertRaisesRegex(config.ConfigError, "buffer_ms"):
                    config.validate(data)

    def test_chat_endpoint_must_match_powergate_origin_and_route(self):
        for endpoint in (
                "http://192.0.2.4:8090/v1/chat/completions",
                "http://127.0.0.1:8091/other/chat/completions",
                "http://user:pass@127.0.0.1:8091/v1/chat/completions",
                "http://127.0.0.1:8091/v1/chat/completions?bypass=1",
                "http://127.0.0.1:8091/v1/chat/completions/"):
            with self.subTest(endpoint=endpoint):
                data = config.default_config()
                data["runtime"]["chat_url"] = endpoint
                with self.assertRaisesRegex(config.ConfigError, "chat_url"):
                    config.validate(data)

    def test_asr_and_tts_must_be_local_workers_not_public_fallbacks(self):
        for key in ("asr_url", "tts_url"):
            with self.subTest(key=key):
                data = config.default_config()
                data["runtime"][key] = "https://example.com/worker"
                with self.assertRaisesRegex(config.ConfigError, key):
                    config.validate(data)
        data = config.default_config()
        data["runtime"]["asr_url"] = "http://asr.local:8086/asr"
        data["runtime"]["tts_url"] = "http://tts.local:8085/tts"
        data["runtime"]["searxng_url"] = "http://searx.local:8092"
        config.validate(data)
        data["runtime"]["searxng_url"] = "https://example.com/search"
        with self.assertRaisesRegex(config.ConfigError, "searxng_url"):
            config.validate(data)

    def test_powergate_must_be_local_and_use_its_known_route(self):
        for endpoint in (
                "http://192.0.2.4:8091",
                "http://worker.internal:8091",
                "http://127.0.0.1:8091/worker",
                "http://127.0.0.1:/"):
            with self.subTest(endpoint=endpoint):
                data = config.default_config()
                data["runtime"]["gate_url"] = endpoint
                data["runtime"]["chat_url"] = endpoint.rstrip("/") + "/v1/chat/completions"
                with self.assertRaises(config.ConfigError):
                    config.validate(data)

    def test_runtime_cannot_be_overridden_per_session(self):
        for key in ("runtime.chat_url", "runtime.gate_url", "runtime.model"):
            with self.subTest(key=key):
                with self.assertRaisesRegex(config.ConfigError, "unknown session override"):
                    config.resolve(config.default_config(), overrides={key: "http://worker"})

    def test_effective_config_removes_service_owned_socket_placeholder(self):
        data = config.default_config()
        data["runtime"]["control_socket"] = ""
        self.assertNotIn("control_socket", config.resolve(data)["runtime"])
        data["runtime"]["control_socket"] = "/tmp/untrusted.sock"
        with self.assertRaisesRegex(config.ConfigError, "service-managed"):
            config.validate(data)
        self.assertNotIn("control_socket", config.resolve(data)["runtime"])
        with self.assertRaisesRegex(config.ConfigError, "absolute service path"):
            config.resolve({**data, "runtime": {**data["runtime"],
                                                 "control_socket": "relative.sock"}})

    def test_voice_selectors_are_limited_to_worker_values(self):
        for value in ("", "DE-F", "DE-M", 1):
            with self.subTest(value=value):
                data = config.default_config()
                data["profiles"]["household"]["voice"]["name"] = value
                if value in ("DE-F", "DE-M"):
                    config.validate(data)
                else:
                    with self.assertRaisesRegex(config.ConfigError, "voice.name"):
                        config.validate(data)

    def test_legacy_voice_selectors_must_remain_at_safe_defaults(self):
        data = config.default_config()
        data["profiles"]["household"]["voice"].update(
            {"brain": "worker:direct", "tts": "somewhere"})
        with self.assertRaisesRegex(config.ConfigError, "voice.brain"):
            config.validate(data)
        data = config.default_config()
        data["profiles"]["household"]["voice"].update(
            {"brain": "voice:chain", "tts": "pi"})
        snapshot = config.resolve(data)
        self.assertNotIn("brain", snapshot["voice"])
        self.assertNotIn("tts", snapshot["voice"])

    def test_auto_asr_is_normalized_to_the_actual_local_first_behavior(self):
        data = config.default_config()
        data["profiles"]["household"]["voice"]["asr"] = "auto"
        self.assertEqual(config.resolve(data)["voice"]["asr"], "local")

    def test_unknown_profile_fails_explicitly(self):
        with self.assertRaises(config.ConfigError):
            config.resolve(config.default_config(), "missing")

    def test_optional_installation_location_is_validated_and_resolved(self):
        base = config.default_config()
        self.assertIsNone(config.configured_location(base))
        empty_loc = {**base, "location": {"city": "", "lat": None, "lon": None, "timezone": ""}}
        config.validate(empty_loc)
        self.assertIsNone(config.configured_location(empty_loc))

        city_only = {**base, "location": {"city": "Freiburg"}}
        config.validate(city_only)
        self.assertEqual(
            config.configured_location(city_only),
            {"city": "Freiburg", "lat": None, "lon": None, "timezone": ""},
        )
        full = {
            **base,
            "location": {"city": "Freiburg", "lat": 47.9990, "lon": 7.8421, "timezone": "Europe/Berlin"},
        }
        resolved = config.resolve(full)
        self.assertEqual(resolved["location"]["city"], "Freiburg")
        self.assertEqual(config.configured_location(resolved)["timezone"], "Europe/Berlin")

        for bad in (
            {"city": "Freiburg", "extra": 1},
            {"lat": 48.0},
            {"lon": 7.8},
            {"lat": 91.0, "lon": 7.8},
            {"lat": 48.0, "lon": -181.0},
            {"lat": True, "lon": 7.8},
            {"lat": float("nan"), "lon": 7.8},
            {"city": "Freiburg", "timezone": "Europe/Berlin; rm -rf"},
            {"city": 123},
        ):
            with self.subTest(bad=bad):
                with self.assertRaises(config.ConfigError):
                    config.validate({**base, "location": bad})


class PowerClientTests(unittest.TestCase):
    def test_release_requires_the_gate_to_confirm_this_grant(self):
        client = PowerClient("http://127.0.0.1:8091")
        for reply, released in [
            ((200, {"ok": True, "released": True}), True),
            ((200, {"ok": True, "released": False}), False),
            ((200, {}), False),
            ((200, []), False),
            ((503, {"released": True}), False),
        ]:
            with self.subTest(reply=reply), mock.patch.object(client, "_post", return_value=reply) as post:
                self.assertIs(client.release("grant-1"), released)
                post.assert_called_once_with("/v1/session/end", {"grant_id": "grant-1"})


class VoiceClientWaitTest(unittest.TestCase):
    class Process:
        def __init__(self, outcomes):
            self.outcomes = list(outcomes)
            self.calls = []
            self.terminated = False

        def wait(self, timeout=None):
            self.calls.append(timeout)
            outcome = self.outcomes.pop(0)
            if isinstance(outcome, BaseException):
                raise outcome
            return outcome

        def terminate(self):
            self.terminated = True

    def test_ctrl_c_returns_130_after_reaping(self):
        process = self.Process([KeyboardInterrupt(), 0])
        self.assertEqual(_wait_for_client(process), 130)
        self.assertEqual(process.calls, [None, 5])

    def test_a_child_that_ignores_the_interrupt_is_terminated(self):
        import subprocess
        process = self.Process([KeyboardInterrupt(),
                                subprocess.TimeoutExpired("client", 5), 0])
        self.assertEqual(_wait_for_client(process), 130)
        self.assertTrue(process.terminated)

    def test_a_normal_exit_is_returned_unchanged(self):
        self.assertEqual(_wait_for_client(self.Process([7])), 7)

    def test_unconfirmed_session_end_is_reported_without_hiding_audio_failure(self):
        client = mock.MagicMock()
        created = {"id": "voice-fixture"}
        active = {**created, "lifecycle": "active", "metadata": {"audio_socket": "fixture.sock"}}
        for audio_status, expected in ((0, 1), (7, 7), (130, 130)):
            with self.subTest(audio_status=audio_status):
                client.call.side_effect = [created, active, ConnectionError("socket closed")]
                with mock.patch("fluxibri.voice_client.AUDIO_CLIENT"), \
                        mock.patch("fluxibri.voice_client.subprocess.Popen", return_value=self.Process([audio_status])), \
                        mock.patch("sys.stderr") as stderr:
                    self.assertEqual(run_session(client), expected)
                self.assertIn("socket closed", stderr.write.call_args_list[0].args[0])


class FakePower:
    def __init__(self, grant=PowerAdmission("grant-1", 600),
                 renew=PowerAdmission("grant-1", 590), release=True):
        self.grant = grant
        self.renew_result = renew
        self.release_result = release
        self.acquire_calls = 0
        self.renew_calls = []
        self.release_calls = []

    def acquire(self):
        self.acquire_calls += 1
        return self.grant

    def renew(self, grant_id):
        self.renew_calls.append(grant_id)
        return self.renew_result

    def release(self, grant_id):
        self.release_calls.append(grant_id)
        return self.release_result

    def status(self):
        return {"reachable": True}


class FakeRuntime:
    def __init__(self, root, socket_path, profile, grant_id):
        self.socket_path = Path(socket_path)
        self.profile = profile
        self.grant_id = grant_id
        self.started = False
        self.stopped = False
        self.alive = False
        self.code = 0

    def start(self):
        self.started = True
        self.alive = True
        self.socket_path.touch()

    def stop(self):
        self.stopped = True
        self.alive = False
        self.socket_path.unlink(missing_ok=True)

    def is_alive(self):
        return self.alive

    def return_code(self):
        return self.code


class ServiceTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        # LIFO: registered first, removed last - after every service the test
        # added through _service_on_same_state has shut down.
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.powers = []
        self.runtimes = []

        def power_factory(profile):
            power = FakePower()
            self.powers.append(power)
            return power

        def runtime_factory(root, socket_path, profile, grant_id):
            runtime = FakeRuntime(root, socket_path, profile, grant_id)
            self.runtimes.append(runtime)
            return runtime

        self.service = SessionService(
            self.root, runtime_dir=self.root / "runtime",
            runtime_factory=runtime_factory, power_factory=power_factory)

    def tearDown(self):
        self.service.shutdown()

    def test_grant_owner_lifecycle_and_single_cleanup(self):
        session = self.service.create_session()
        started = self.service.start(session["id"])
        self.assertEqual(started["lifecycle"], Lifecycle.ACTIVE.value)
        self.assertEqual(started["power"], PowerState.GRANTED.value)
        self.assertTrue(self.runtimes[0].started)
        self.assertEqual(self.runtimes[0].grant_id, "grant-1")
        ended = self.service.end(session["id"])
        self.assertEqual(ended["lifecycle"], Lifecycle.CLOSED.value)
        self.assertEqual(ended["power"], PowerState.RELEASED.value)
        self.assertEqual(ended["seconds_left"], 0)
        self.assertEqual(self.service.end(session["id"])["power"], PowerState.RELEASED.value)
        self.assertTrue(self.runtimes[0].stopped)
        self.assertEqual(self.powers[0].release_calls, ["grant-1"])

    def test_unconfirmed_release_stays_unknown_after_end_and_runtime_exit(self):
        for exit_mode in ("end", "runtime_exit"):
            with self.subTest(exit_mode=exit_mode):
                sid = self.service.create_session()["id"]
                self.service.start(sid)
                power = self.powers[-1]
                power.release_result = False
                runtime = self.runtimes[-1]
                with self.assertLogs("fluxibri.session", level="WARNING") as report:
                    if exit_mode == "end":
                        self.service.end(sid)
                    else:
                        runtime.stop()
                        deadline = time.monotonic() + 2.0
                        while time.monotonic() < deadline:
                            if self.service.get(sid)["lifecycle"] == Lifecycle.CLOSED.value:
                                break
                            time.sleep(0.01)
                self.assertTrue(any("confirm" in entry for entry in report.output))
                state = self.service.get(sid)
                self.assertEqual(state["lifecycle"], Lifecycle.CLOSED.value)
                self.assertEqual(state["power"], PowerState.UNKNOWN.value)
                self.assertEqual(state["seconds_left"], 0)
                self.assertTrue(runtime.stopped)
                self.assertEqual(self.service.end(sid)["power"], PowerState.UNKNOWN.value)
                self.assertEqual(power.release_calls, ["grant-1"])

    def test_expired_lease_stops_runtime_and_releases_grant(self):
        power = FakePower(grant=PowerAdmission("grant-short", 1))
        self.service.power_factory = lambda profile: power
        session = self.service.create_session()
        self.service.start(session["id"])
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline:
            state = self.service.get(session["id"])
            if state["lifecycle"] == Lifecycle.FAILED.value:
                break
            time.sleep(0.05)
        # The watcher publishes the failed state before it reaps the runtime
        # and releases the grant; wait for the whole cleanup, not just the
        # state, so the assertion is about behaviour and not about timing.
        deadline = time.monotonic() + 4
        while time.monotonic() < deadline and not (
                self.runtimes[0].stopped and power.release_calls):
            time.sleep(0.05)
        self.assertEqual(state["power"], PowerState.REVOKED.value)
        self.assertEqual(state["failure"]["code"], "power_lease_expired")
        self.assertTrue(self.runtimes[0].stopped)
        self.assertEqual(power.release_calls, ["grant-short"])

    def test_idle_listening_voice_session_releases_powergate_grant(self):
        power = FakePower(grant=PowerAdmission("grant-idle-long", 7200))
        self.service.power_factory = lambda profile: power
        with mock.patch.dict("os.environ", {"FLUXIBRI_VOICE_IDLE_SECONDS": "0.35"}):
            session = self.service.create_session()
            started = self.service.start(session["id"])
            self.assertEqual(started["lifecycle"], Lifecycle.ACTIVE.value)
            deadline = time.monotonic() + 4.0
            state = started
            while time.monotonic() < deadline:
                state = self.service.get(session["id"])
                if state["lifecycle"] == Lifecycle.CLOSED.value and power.release_calls:
                    break
                time.sleep(0.05)
        self.assertEqual(state["lifecycle"], Lifecycle.CLOSED.value)
        self.assertEqual(state["power"], PowerState.RELEASED.value)
        self.assertEqual(state["seconds_left"], 0)
        self.assertTrue(self.runtimes[0].stopped)
        self.assertEqual(power.release_calls, ["grant-idle-long"])

    def test_runtime_start_failure_releases_grant(self):
        power = FakePower()
        self.service.power_factory = lambda profile: power

        class BrokenRuntime(FakeRuntime):
            def start(self):
                raise OSError("cannot start")

        broken_runtime = BrokenRuntime(self.root, self.root / "broken.sock", {}, "grant-1")
        self.service.runtime_factory = lambda *args: broken_runtime
        session = self.service.create_session()
        state = self.service.start(session["id"])
        self.assertEqual(state["lifecycle"], Lifecycle.FAILED.value)
        self.assertEqual(state["failure"]["code"], "voice_runtime_start_failed")
        self.assertTrue(broken_runtime.stopped)
        self.assertEqual(power.release_calls, ["grant-1"])

    def test_scheduler_tasks_are_not_created_as_conversations(self):
        with self.assertRaises(ValueError):
            self.service.create_session(kind="task")

    def test_unavailable_powergate_is_not_reported_as_low_sun(self):
        power = FakePower(grant=PowerAdmission(
            code="power_unavailable", reason="connection refused"))
        self.service.power_factory = lambda profile: power
        session = self.service.create_session()
        state = self.service.start(session["id"])
        self.assertEqual(state["lifecycle"], Lifecycle.FAILED.value)
        self.assertEqual(state["failure"]["code"], "power_unavailable")
        self.assertEqual(state["failure"]["message"], t("refusal.power_unavailable.headline"))
        self.assertFalse(self.runtimes)

    def test_refusal_fails_closed_and_never_starts_runtime(self):
        power = FakePower(grant=PowerAdmission(code="power_insufficient", reason="no surplus"))
        self.service.power_factory = lambda profile: power
        session = self.service.create_session()
        state = self.service.start(session["id"])
        self.assertEqual(state["lifecycle"], Lifecycle.FAILED.value)
        self.assertEqual(state["power"], PowerState.REFUSED.value)
        self.assertEqual(state["failure"]["code"], "power_insufficient")
        self.assertFalse(self.runtimes)

    def test_running_requests_and_voice_sessions_have_distinct_refusals(self):
        power = PowerClient("http://127.0.0.1:8091")
        self.service.power_factory = lambda profile: power
        for status, error_type, code, wording in (
            (503, "power_busy", "power_contention", t("refusal.power_contention.headline")),
            (429, "session", "power_busy", t("refusal.power_busy.headline")),
        ):
            with self.subTest(status=status), mock.patch.object(
                    power, "_post", return_value=(status, {"error": {"type": error_type}})):
                session = self.service.create_session()
                state = self.service.start(session["id"])
                self.assertEqual(state["lifecycle"], Lifecycle.FAILED.value)
                self.assertEqual(state["failure"]["code"], code)
                self.assertEqual(state["failure"]["message"], wording)
        self.assertFalse(self.runtimes)

    def test_renewal_is_delegated_and_revocation_is_terminal_for_turns(self):
        session = self.service.create_session()
        self.service.start(session["id"])
        state = self.service.renew(session["id"])
        self.assertEqual(state["seconds_left"], 590)
        self.assertEqual(state["turn"], 1)
        self.service.set_activity(session["id"], "thinking")
        self.powers[0].renew_result = PowerAdmission(reason="surplus fell")
        state = self.service.renew(session["id"])
        self.assertEqual(state["power"], PowerState.REVOKED.value)
        self.assertEqual(state["lifecycle"], Lifecycle.FAILED.value)
        self.assertEqual(state["activity"], VoiceActivity.IDLE.value)
        # Renewal refusal is returned to the voice client before the service
        # reaps the worker; a hung worker is still stopped after the grace.
        deadline = time.monotonic() + 3.0
        while not self.runtimes[0].stopped and time.monotonic() < deadline:
            time.sleep(0.02)
        self.assertTrue(self.runtimes[0].stopped)
        self.assertEqual(self.powers[0].release_calls, ["grant-1"])
        after = self.service.renew(session["id"])
        self.assertEqual(after["power"], PowerState.REVOKED.value)
        self.assertEqual(len(self.powers[0].renew_calls), 2)

    def test_speech_selection_comes_from_renewal_and_output_from_runtime(self):
        config = self.service.effective_config()["runtime"]
        config["tts_profiles"] = {
            "economy": {"url": "http://127.0.0.1:8186/tts", "model": "sanoTTS"},
            "quality": {"url": "http://127.0.0.1:8185/tts", "model": "Phonon-40M"},
        }
        self.service._config["runtime"] = config
        power = PowerClient("http://127.0.0.1:8091", adaptive_tts=True)
        self.service.power_factory = lambda profile: power
        session_id = self.service.create_session()["id"]
        with mock.patch.object(power, "_post", side_effect=[
                (200, {"grant_id": "id", "seconds_left": 300, "tts_tier": "quality"}),
                (200, {"seconds_left": 298, "tts_tier": "economy"}),
                (200, {"released": True})]) as request:
            session = self.service.start(session_id)
            self.assertEqual(session["tts_tier"], "quality")
            self.assertIsNone(session["tts_voice"])
            self.service.set_voice_output(session_id, "quality")
            session = self.service.renew(session_id)
            self.assertEqual(session["tts_tier"], "economy")
            self.assertEqual(session["tts_voice"], {"tier": "quality", "model": "Phonon-40M"})
            self.service.set_voice_output(session_id, "economy")
            session = self.service.set_voice_output(session_id, "quality")
            self.assertEqual(session["tts_voice"], {"tier": "economy", "model": "sanoTTS"})
            request.assert_any_call("/v1/session", {"capability": "voice", "adaptive_tts": True})
            request.assert_any_call("/v1/session/renew", {"grant_id": "id"})
            self.service.end(session_id)

    def test_transcript_and_answer_update_the_session_view(self):
        session = self.service.create_session()
        self.service.start(session["id"])
        state = self.service.update_transcript(session["id"], "Wie spät ist es?", "t-1")
        self.assertEqual(state["transcript"], "Wie spät ist es?")
        self.service.set_activity(session["id"], "speaking")
        state = self.service.update_answer(session["id"], "Es ist Mittag.", "t-1")
        self.assertEqual(state["answer"], "Es ist Mittag.")
        self.assertEqual(state["activity"], VoiceActivity.SPEAKING.value)

    def test_resource_snapshot_is_session_specific(self):
        session = self.service.create_session(overrides={"voice.name": "DE-M"})
        self.assertEqual(session["profile"]["voice"]["name"], "DE-M")
        self.assertEqual(session["profile"]["profile"], "household")

    def test_source_links_survive_a_restart_without_preview_bytes(self):
        session_id = self.service.create_session(kind="text")["id"]
        self.service.update_transcript(session_id, "Which market should I visit?", "t-1")
        source = {"url": "https://example.org/market", "title": "Market guide",
                  "number": 1, "excerpt": "Open until 9 p.m.",
                  "video_url": "https://example.org/market-video", "image_data": "transient"}
        self.service.update_answer(session_id, "The market closes at 9 [1].", "t-1",
                                   sources=[source, {"url": "http://127.0.0.1/"}])
        service, _, _ = self._service_on_same_state()
        expected = {key: value for key, value in source.items() if key != "image_data"}
        self.assertEqual(service.history(session_id)["turns"][0]["sources"], [expected])

    def test_an_explicit_map_opt_out_survives_a_restart(self):
        session_id = self.service.create_session(kind="text")["id"]
        self.service.update_transcript(session_id, "Welchen Markt empfiehlst du? Ohne Karte.", "t-1")
        self.service.update_answer(session_id, "Den Jungfernstieg [1].", "t-1", sources=[
            {"url": "https://example.org/market", "number": 1, "place": "Jungfernstieg, 20354 Hamburg"}])
        service, _, _ = self._service_on_same_state()
        answer = service.history(session_id)["turns"][0]
        self.assertNotIn("map_places", answer)
        self.assertEqual(answer["sources"][0]["url"], "https://example.org/market")

    def test_named_places_in_an_article_remain_available_after_a_restart(self):
        session_id = self.service.create_session(kind="text")["id"]
        self.service.update_transcript(session_id, "Welche Märkte empfiehlst du?", "t-1")
        self.service.update_answer(session_id, "Rathausmarkt und Jungfernstieg [1].", "t-1", sources=[
            {"url": "https://example.org/markets", "number": 1,
             "places": ["Rathausmarkt, Hamburg", "Jungfernstieg, Hamburg"]}])
        service, _, _ = self._service_on_same_state()
        answer = service.history(session_id)["turns"][0]
        self.assertEqual(answer["map_places"], ["Rathausmarkt, Hamburg", "Jungfernstieg, Hamburg"])

    def _service_on_same_state(self):
        powers, runtimes = [], []

        def power_factory(profile):
            power = FakePower()
            powers.append(power)
            return power

        def runtime_factory(root, socket_path, profile, grant_id):
            runtime = FakeRuntime(root, socket_path, profile, grant_id)
            runtimes.append(runtime)
            return runtime

        service = SessionService(
            self.root, runtime_dir=self.root / "runtime",
            runtime_factory=runtime_factory, power_factory=power_factory)
        self.addCleanup(service.shutdown)
        return service, powers, runtimes

    def test_turns_and_records_survive_a_restart_but_not_the_lease(self):
        session = self.service.create_session()
        self.service.start(session["id"])
        self.service.update_transcript(session["id"], "Wie spät ist es?", "t-1")
        self.service.update_answer(session["id"], "Es ist Mittag.", "t-1")

        restarted, powers, runtimes = self._service_on_same_state()
        state = restarted.get(session["id"])
        self.assertEqual(state["lifecycle"], Lifecycle.FAILED.value)
        self.assertEqual(state["power"], PowerState.UNKNOWN.value)
        self.assertEqual(state["failure"]["code"], "session_owner_restarted")
        self.assertEqual(state["history_turns"], 1)
        turns = restarted.history(session["id"])["turns"]
        self.assertEqual((turns[0]["user"], turns[0]["assistant"]),
                         ("Wie spät ist es?", "Es ist Mittag."))
        self.assertFalse(powers)
        self.assertFalse(runtimes)

        record = self.root / "state" / "sessions" / (session["id"] + ".json")
        self.assertEqual(record.stat().st_mode & 0o777, 0o600)
        raw = record.read_text(encoding="utf-8")
        self.assertNotIn("grant-1", raw)
        self.assertNotIn("audio_socket", raw)

    def test_recovery_ignores_a_crafted_lease(self):
        directory = self.root / "state" / "sessions"
        directory.mkdir(parents=True, exist_ok=True)
        session_id = "s_001122334455"
        (directory / (session_id + ".json")).write_text(json.dumps({
            "schema": 1, "id": session_id, "kind": "voice",
            "profile": {"profile": "household"},
            "lifecycle": "active", "power": "granted", "activity": "listening",
            "grant_id": "stolen-grant", "seconds_left": 300,
            "created_at": 1.0, "updated_at": 2.0,
            "metadata": {"audio_socket": "/tmp/stale.sock", "started_at": 1.0},
            "turns": [],
        }), encoding="utf-8")

        service, powers, runtimes = self._service_on_same_state()
        state = service.get(session_id)
        self.assertEqual(state["power"], PowerState.UNKNOWN.value)
        self.assertEqual(state["lifecycle"], Lifecycle.FAILED.value)
        self.assertEqual(state["metadata"], {})
        self.assertFalse(powers)
        self.assertFalse(runtimes)

    def test_interrupted_work_checkpoint_survives_without_restoring_power(self):
        sid = self.service.create_session()["id"]
        self.service.start(sid)
        self.service.update_transcript(sid, "Dossier zum aktuellen Stand", "t1")
        work = self.service.update_work_checkpoint(sid, "t1", {
            "origin_turn": "t1", "request": "Dossier zum aktuellen Stand",
        })
        self.service.update_work_checkpoint(sid, "t1", {
            **work, "evidence": "Quelle: https://example.com/report\nEin gelesener Beispielbericht.",
        })
        self.service.update_transcript(sid, "Fahre fort.", "t2")
        with self.assertRaises(ValueError):
            self.service.update_work_checkpoint(sid, "t1", None)
        recovered, powers, _ = self._service_on_same_state()
        history = recovered.history(sid)
        self.assertEqual(history["unanswered"]["turn_id"], "t2")
        self.assertEqual(history["unanswered"]["user"], "Fahre fort.")
        self.assertEqual(history["turns"], [])
        self.assertEqual(history["work_checkpoint"]["origin_turn"], "t1")
        self.assertIn("example.com/report", history["work_checkpoint"]["evidence"])
        self.assertEqual(recovered.get(sid)["power"], PowerState.UNKNOWN.value)
        self.assertFalse(powers)

    def test_failed_voice_turn_is_durable_and_cannot_replace_the_next_transcript(self):
        sid = self.service.create_session(kind="voice")["id"]
        self.service.start(sid)
        request = "Schreibe ein Dossier über Kernfusion."
        self.service.update_transcript(sid, request, "t1")
        work = self.service.update_work_checkpoint(sid, "t1", {
            "origin_turn": "t1", "request": request, "steps": ["note_write"],
        })
        failure = Failure("brain_timeout", "The answer timed out.", "brain",
                          retryable=True, detail="A private worker path")
        self.assertTrue(self.service.fail_turn(sid, "t1", failure, work["id"]))
        self.assertFalse(self.service.fail_turn(sid, "t1", failure, work["id"]))
        self.assertEqual(self.service.get(sid)["lifecycle"], "active")
        self.assertEqual(self.service.get(sid)["power"], "granted")
        self.service.update_transcript(sid, "Wie spät ist es?", "t2")
        self.assertFalse(self.service.fail_turn(sid, "t1", failure))
        self.service.update_answer(sid, "Es ist elf Uhr.", "t2")
        self.service.end(sid)
        recovered, _, _ = self._service_on_same_state()
        history = recovered.history(sid)
        from fluxibri.presentation import format_work_status
        failed, answered = history["turns"]
        self.assertEqual(failed["user"], request)
        self.assertEqual(failed["failure"], failure.public())
        self.assertEqual(failed["work_id"], work["id"])
        self.assertEqual(history["work_checkpoint"]["id"], work["id"])
        self.assertEqual(history["work_status"]["kind"], "work")
        self.assertEqual(history["work_status_text"],
                         format_work_status(history["work_checkpoint"]))
        self.assertIn("Work progress:", history["work_status_text"])
        self.assertNotIn("unanswered", history)
        self.assertEqual(answered["assistant"], "Es ist elf Uhr.")

    def test_dossier_progress_follows_origin_across_sessions(self):
        original = self.service.create_session(kind="text")["id"]
        state = self.service.start(original)
        self.assertEqual(state["power"], PowerState.UNKNOWN.value)
        self.assertFalse(state["lease_id"])
        self.assertFalse(state["metadata"].get("audio_socket"))
        self.assertFalse(self.powers)
        request = "Erstelle ein Dossier zu Fusionskraftwerken in Europa."
        self.service.update_transcript(original, request, "t1")
        requested = self.service.update_work_checkpoint(original, "t1", {
            "origin_turn": "t1", "request": request,
        })
        with self.assertRaises(ValueError):
            self.service.update_work_checkpoint(original, "t1", {
                **requested, "evidence": "https://example.com/report", "note": "report.md",
            })
        with self.assertRaises(ValueError):
            self.service.update_work_checkpoint(original, "t1", {
                **requested, "evidence": "Suchtreffer (Seiten nicht gelesen): https://example.com/report",
            })
        researched = self.service.update_work_checkpoint(original, "t1", {
            **requested, "evidence": "Quelle: https://example.com/report\nGeladener Beispielbericht.",
        })
        self.assertEqual(researched["stage"], "researched")
        self.assertEqual(researched["search_turn"], "t1")

        later = self.service.create_session()["id"]
        self.service.start(later)
        self.service.update_transcript(later, "Mach beim Dossier zu Fusionskraftwerken weiter.", "t2")
        self.assertEqual(self.service.recall_work(later, "t2", "Fusionskraftwerke")["status"],
                         "busy")
        self.service.release_work(original, "t0")
        self.assertEqual(self.service.recall_work(later, "t2", "Fusionskraftwerke")["status"],
                         "busy")
        self.service.release_work(original, "t1")
        selected = self.service.recall_work(later, "t2", "Fusionskraftwerke")["work"]
        self.assertEqual(selected, researched)
        self.service.update_transcript(original, "Ein anderes Thema.", "t3")
        self.service.update_work_checkpoint(original, "t3", None)
        self.assertNotIn("work_checkpoint", self.service.history(original))
        with self.assertRaises(ValueError):
            self.service.update_work_checkpoint(original, "t3", {
                **selected, "note": "wrong.md",
            })
        saved = self.service.update_work_checkpoint(later, "t2", {**selected, "note": "report.md"})
        self.assertEqual(saved["stage"], "saved")
        self.assertEqual(saved["session_id"], original)
        self.assertEqual(saved["note_session_id"], later)

        recovered, powers, _ = self._service_on_same_state()
        self.assertEqual(recovered.history(later)["work_checkpoint"], saved)
        self.assertEqual(recovered.history(later)["notes"], [{"turn_id": "t2", "file": "report.md"}])
        self.assertEqual(recovered.history(original)["notes"], [{"turn_id": "t1", "file": "report.md"}])
        self.assertFalse(powers)
        recovered.start(original)
        recovered.update_transcript(original, "Fahre fort.", "t4")
        recalled = recovered.recall_work(original, "t4", "")["work"]
        self.assertEqual(recalled, saved)

    def test_write_only_work_can_finish_without_fabricated_research(self):
        sid = self.service.create_session(kind="text")["id"]
        self.service.start(sid)
        turn = "report-turn"
        request = "Schreibe einen Bericht zur Dachbegrünung."
        self.service.update_transcript(sid, request, turn)
        work = self.service.update_work_checkpoint(sid, turn, {
            "origin_turn": turn, "request": request, "steps": ["note_write"],
        })
        with self.assertRaises(ValueError):
            self.service.update_work_checkpoint(sid, turn, {
                **work, "steps": ["web_search", "note_write"],
            })
        completed = self.service.update_work_checkpoint(sid, turn, {**work, "note": "report.md"})
        self.assertEqual(completed["stage"], "saved")
        self.assertEqual(completed["steps"], ("note_write",))
        self.assertEqual(completed["note_turn"], turn)
        self.assertFalse(completed["search_turn"])

    def test_legacy_checkpoint_keeps_its_provenance_after_upgrade(self):
        sid = self.service.create_session()["id"]
        file = self.service.store.record_path(sid)
        data = json.loads(file.read_text(encoding="utf-8"))
        data["conversation"]["work_checkpoint"] = {
            "origin_turn": "t-old", "request": "Dossier zum ITER",
            "evidence": "Quelle: https://example.com/iter", "note": "iter.md",
        }
        file.write_text(json.dumps(data), encoding="utf-8")
        recovered, _, _ = self._service_on_same_state()
        work = recovered.history(sid)["work_checkpoint"]
        self.assertEqual(work["id"], sid + "/t-old")
        self.assertEqual(work["stage"], "saved")
        self.assertEqual(work["note"], "iter.md")

    def test_unfinished_legacy_snippet_is_researched_again_after_restart(self):
        sid = self.service.create_session()["id"]
        file = self.service.store.record_path(sid)
        data = json.loads(file.read_text(encoding="utf-8"))
        data["conversation"]["work_checkpoint"] = {
            "origin_turn": "t-old", "request": "Dossier zum ITER",
            "evidence": "1. Ein Treffer – https://example.com/iter", "search_turn": "t-old",
        }
        file.write_text(json.dumps(data), encoding="utf-8")
        recovered, _, _ = self._service_on_same_state()
        work = recovered.history(sid)["work_checkpoint"]
        self.assertEqual(work["id"], sid + "/t-old")
        self.assertEqual(work["stage"], "requested")
        self.assertFalse(work["evidence"])
        self.assertFalse(work["search_turn"])

    def test_retry_after_a_failed_note_receipt_keeps_one_durable_note(self):
        from unittest.mock import patch
        from fluxibri.tools import FluxibriToolbox
        from fluxibri.work_checkpoint import confirm_step, prepare_step

        sid = self.service.create_session(kind="text")["id"]
        self.service.start(sid)
        self.service.update_transcript(sid, "Erstelle einen Bericht zur Dachbegrünung.", "t1")
        work = self.service.update_work_checkpoint(sid, "t1", {
            "origin_turn": "t1", "request": "Erstelle einen Bericht zur Dachbegrünung.",
            "steps": ["note_write"],
        })
        notes = self.service.state_dir / "test-notes"
        toolbox = FluxibriToolbox(notes_dir=str(notes))
        first = prepare_step(work, "note_write", {"name": "eins", "text": "Erster Text."}, durable=True)
        output = toolbox.run_tool("note_write", first)
        first_path = notes / (first["name"] + ".md")
        first_content = first_path.read_bytes()
        with patch.object(self.service.store, "save", return_value=False), self.assertRaises(ValueError):
            self.service.update_work_checkpoint(sid, "t1", confirm_step(work, "note_write", first, output))
        self.assertEqual(self.service.history(sid)["work_checkpoint"]["stage"], "requested")

        recovered, _, _ = self._service_on_same_state()
        later = recovered.create_session(kind="text")["id"]
        recovered.start(later)
        recovered.update_transcript(later, "Fahre fort.", "t2")
        work = recovered.recall_work(later, "t2", "Dachbegrünung")["work"]
        retried = prepare_step(work, "note_write", {
            "name": "zwei", "text": "Fertiger Text.", "operation": "append",
        }, durable=True)
        self.assertEqual(retried["name"], first["name"])
        output = toolbox.run_tool("note_write", retried)
        complete = recovered.update_work_checkpoint(later, "t2", confirm_step(
            work, "note_write", retried, output))
        self.assertEqual(list(notes.iterdir()), [notes / complete["note"]])
        self.assertEqual((notes / complete["note"]).read_bytes(), first_content)
        self.assertEqual(first_content, b"Erster Text.")
        self.assertEqual(complete["note_session_id"], later)

    def test_a_closed_conversation_can_be_resumed_with_a_new_lease(self):
        session = self.service.create_session()
        self.service.start(session["id"])
        self.service.update_transcript(session["id"], "Erste Frage", "t-1")
        self.service.update_answer(session["id"], "Erste Antwort", "t-1")
        self.service.end(session["id"])

        restarted, powers, runtimes = self._service_on_same_state()
        resumed = restarted.start(session["id"])
        self.assertEqual(resumed["lifecycle"], Lifecycle.ACTIVE.value)
        self.assertEqual(resumed["power"], PowerState.GRANTED.value)
        self.assertEqual(
            restarted.history(session["id"])["turns"][0]["user"], "Erste Frage")
        self.assertTrue(runtimes and runtimes[0].started)
        self.assertEqual(powers[0].acquire_calls, 1)

    def test_a_record_cannot_escape_its_directory(self):
        directory = self.root / "state" / "sessions"
        directory.mkdir(parents=True, exist_ok=True)
        (directory / "s_aaaaaaaaaaaa.json").write_text(json.dumps({
            "id": "../../escape", "kind": "voice", "profile": {}}),
            encoding="utf-8")
        service, _powers, _runtimes = self._service_on_same_state()
        self.assertEqual(service.list_sessions(), [])
        self.assertFalse((self.root / "escape.json").exists())

    def test_activity_updates_do_not_rewrite_the_record(self):
        session = self.service.create_session()
        self.service.start(session["id"])
        path = self.root / "state" / "sessions" / (session["id"] + ".json")
        first = path.read_bytes()
        stamp = path.stat().st_mtime_ns
        self.service.set_activity(session["id"], "thinking")
        self.service.set_activity(session["id"], "speaking")
        self.assertEqual(path.read_bytes(), first)
        self.assertEqual(path.stat().st_mtime_ns, stamp)
        # A durable change still writes.
        self.service.update_transcript(session["id"], "Frage", "t-1")
        self.assertNotEqual(path.read_bytes(), first)

    def test_the_last_completed_turn_is_part_of_the_session_view(self):
        session = self.service.create_session()
        self.service.start(session["id"])
        self.service.update_transcript(session["id"], "Frage", "t1")
        state = self.service.update_answer(session["id"], "Antwort", "t1")
        self.assertEqual(state["last_turn"],
                         {"turn_id": "t1", "user": "Frage", "assistant": "Antwort"})
        # A turn boundary clears transcript/answer but not the record.
        self.service.renew(session["id"])
        state = self.service.get(session["id"])
        self.assertEqual(state["transcript"], "")
        self.assertEqual(state["last_turn"]["user"], "Frage")

    def test_resume_keeps_the_conversation_and_replaces_the_lease(self):
        session = self.service.create_session()
        first = self.service.start(session["id"])
        lease_one = first["lease_id"]
        self.service.end(session["id"])
        second = self.service.start(session["id"])
        self.assertEqual(second["id"], session["id"])
        self.assertNotEqual(lease_one, second["lease_id"])

    def test_a_second_start_does_not_open_a_second_lease(self):
        session = self.service.create_session()
        self.service.start(session["id"])
        again = self.service.start(session["id"])
        self.assertEqual(again["lifecycle"], Lifecycle.ACTIVE.value)
        self.assertEqual(len(self.runtimes), 1)
        self.assertEqual(len(self.powers), 1)

    def test_a_flat_legacy_record_is_migrated_on_read(self):
        directory = self.root / "state" / "sessions"
        directory.mkdir(parents=True, exist_ok=True)
        session_id = "s_aabbccddeeff"
        (directory / (session_id + ".json")).write_text(json.dumps({
            "schema": 1, "id": session_id, "kind": "voice",
            "profile": {"profile": "household"},
            "lifecycle": "closed", "power": "released", "activity": "idle",
            "turn": 2, "transcript": "Frage", "answer": "Antwort",
            "created_at": 1.0, "updated_at": 2.0, "metadata": {},
            "turns": [{"turn_id": "t1", "user": "Frage",
                       "assistant": "Antwort", "at": 2.0}],
        }), encoding="utf-8")
        service, _powers, _runtimes = self._service_on_same_state()
        state = service.get(session_id)
        self.assertEqual(state["lifecycle"], Lifecycle.CLOSED.value)
        self.assertEqual(state["history_turns"], 1)
        self.assertEqual(service.history(session_id)["turns"][0]["assistant"],
                         "Antwort")

    def test_record_retention_keeps_the_newest_terminal_sessions(self):
        from unittest.mock import patch
        with patch("fluxibri.store.MAX_SESSION_RECORDS", 3):
            for _ in range(5):
                session = self.service.create_session()
                self.service.end(session["id"])
        records = list((self.root / "state" / "sessions").glob("s_*.json"))
        self.assertEqual(len(records), 3)


def _unix_tempdir():
    # macOS default TMPDIR (/var/folders/...) can exceed the 104-byte AF_UNIX sun_path limit.
    base = "/tmp" if Path("/tmp").is_dir() else None
    return tempfile.TemporaryDirectory(prefix="flx-", dir=base)


class ApiTests(unittest.TestCase):
    def test_storage_failures_do_not_acknowledge_work_or_look_like_a_disconnect(self):
        import errno
        import os

        with _unix_tempdir() as tmp:
            root = Path(tmp)
            path = root / "session.sock"
            with mock.patch.dict("os.environ", {"FLUXIBRI_TASKS_DIR": str(root / "tasks")}):
                service = SessionService(root, runtime_dir=root / "runtime")
            with ControlServer(path, service) as server:
                thread = threading.Thread(target=server.serve_forever,
                                          kwargs={"poll_interval": 0.01}, daemon=True)
                thread.start()
                try:
                    client = ControlClient(path)
                    disk_full = OSError(errno.ENOSPC, "disk full", "/private/task-path")
                    with self.subTest(operation="task.create"):
                        with mock.patch("fluxibri.tasks.os.fsync", side_effect=disk_full), \
                                self.assertLogs("fluxibri.api", level="ERROR"), \
                                self.assertRaises(ApiError) as error:
                            client.call("task.create", prompt="Compare heating costs.")
                        self.assertEqual(error.exception.code, "internal_error")
                        self.assertIn(os.strerror(errno.ENOSPC), error.exception.message)
                        self.assertNotIn("/private/task-path", error.exception.message)
                        self.assertEqual(client.call("task.list")["pending"], [])
                        task = client.call("task.create", prompt="Compare heating costs.")
                        self.assertEqual(task["id"], "001")
                        self.assertEqual(len(client.call("task.list")["pending"]), 1)

                    with self.subTest(operation="session.create"):
                        with mock.patch("fluxibri.store.os.replace", side_effect=disk_full), \
                                self.assertLogs("fluxibri.session", level="WARNING"), \
                                self.assertRaises(ApiError) as error:
                            client.call("session.create", kind="text")
                        self.assertEqual(error.exception.code, "conversation_save_failed")
                        self.assertEqual(client.call("session.list")["sessions"], [])
                        self.assertEqual(list(service.store.sessions_dir.glob("*.tmp")), [])
                        session = client.call("session.create", kind="text")
                        self.assertEqual([row["id"] for row in client.call("session.list")["sessions"]],
                                         [session["id"]])
                        self.assertEqual([record.id for record in service.store.load()], [session["id"]])
                finally:
                    server.shutdown()
                    thread.join(timeout=1)
                    service.shutdown()

    def test_local_api_handshake_config_and_session_lifecycle(self):
        with _unix_tempdir() as tmp:
            root = Path(tmp)
            path = root / "custom.sock"
            service_config = config.default_config()
            service_config["runtime"]["control_socket"] = str(path)
            power = FakePower()
            runtimes = []

            def power_factory(profile):
                return power

            def runtime_factory(*args):
                runtime = FakeRuntime(*args)
                runtimes.append(runtime)
                return runtime

            service = SessionService(
                root, config=service_config, runtime_dir=root / "runtime",
                power_factory=power_factory, runtime_factory=runtime_factory)
            path.parent.mkdir(parents=True, exist_ok=True)
            server = ControlServer(path, service)
            path.chmod(0o600)
            server_thread = threading.Thread(target=server.serve_forever,
                                             kwargs={"poll_interval": 0.01}, daemon=True)
            server_thread.start()
            deadline = time.monotonic() + 3
            while not path.exists() and time.monotonic() < deadline:
                time.sleep(0.01)
            try:
                client = ControlClient(path)
                hello = client.call("system.hello")
                self.assertEqual(hello["protocol"], 1)
                self.assertIn("sessions", hello["capabilities"])
                with mock.patch.object(service.text_runtime, "ask", return_value={"exit_code": 0}) as ask:
                    client.call("session.ask", question="Welcher Plan gilt morgen?",
                                clarification_reply="Berlin")
                    self.assertEqual(ask.call_args.args[0], "Welcher Plan gilt morgen?\nBerlin")
                    with self.assertRaisesRegex(ApiError, "clarification"):
                        client.call("session.ask", question="Was ist der Plan?",
                                    clarification_reply="   ")
                    self.assertEqual(ask.call_count, 1)
                effective = client.call("config.effective")
                self.assertEqual(effective["voice"]["name"], "DE-F")
                with mock.patch.object(PowerClient, "status", return_value={"reachable": True}):
                    status = client.call("status.get")
                self.assertEqual(status["persona_name"], "Fluxibri Voice")
                session = client.call("session.create", kind="voice")
                active = client.call("session.start", session_id=session["id"])
                self.assertEqual(active["lifecycle"], "active")
                self.assertEqual(runtimes[0].profile["control_socket"], str(path))
                for turn, topic in (("t1", "Strompreise"), ("t2", "Balkonkraftwerke")):
                    request = "Dossier zu " + topic
                    client.call("session.transcript", session_id=session["id"],
                                turn=turn, transcript=request)
                    client.call("session.work_checkpoint", session_id=session["id"], turn=turn,
                                checkpoint={"origin_turn": turn, "request": request})
                client.call("session.work_checkpoint", session_id=session["id"], turn="t2",
                            checkpoint=None)
                client.call("session.transcript", session_id=session["id"], turn="t3",
                            transcript="Fahre gerne fort.")
                recall = client.call("session.work_recall", session_id=session["id"], turn="t3")
                self.assertEqual(recall["status"], "ambiguous")
                self.assertEqual(len(recall["choices"]), 2)
                self.assertEqual(set(recall["choices"][0]), {"id", "request", "stage"})
                selected = client.call("session.work_recall", session_id=session["id"], turn="t3",
                                       candidate_ids=[recall["choices"][0]["id"]])["work"]
                self.assertEqual(selected["id"], recall["choices"][0]["id"])
                ended = client.call("session.end", session_id=session["id"])
                self.assertEqual(ended["lifecycle"], "closed")
                self.assertEqual(power.release_calls, ["grant-1"])
            finally:
                server.shutdown()
                server.server_close()
                server_thread.join(timeout=1)
                service.shutdown()

    def test_attachment_disconnect_ends_session_and_releases_grant(self):
        with _unix_tempdir() as tmp:
            root = Path(tmp)
            path = root / "session.sock"
            power = FakePower()
            service = SessionService(
                root, runtime_dir=root / "runtime",
                power_factory=lambda profile: power,
                runtime_factory=lambda *args: FakeRuntime(*args))
            server = ControlServer(path, service)
            thread = threading.Thread(target=server.serve_forever,
                                      kwargs={"poll_interval": 0.01}, daemon=True)
            thread.start()
            deadline = time.monotonic() + 3
            while not path.exists() and time.monotonic() < deadline:
                time.sleep(0.01)
            try:
                client = ControlClient(path)
                created = client.call("session.create")
                session = client.call("session.start", session_id=created["id"])
                with client.attach(session["id"]):
                    self.assertEqual(service._attached[session["id"]], 1)
                    self.assertEqual(client.call("session.get", session_id=session["id"])[
                        "lifecycle"], Lifecycle.ACTIVE.value)
                deadline = time.monotonic() + 3
                while time.monotonic() < deadline:
                    if client.call("session.get", session_id=session["id"])[
                            "lifecycle"] == Lifecycle.CLOSED.value:
                        break
                    time.sleep(0.01)
                self.assertEqual(client.call("session.get", session_id=session["id"])[
                    "lifecycle"], Lifecycle.CLOSED.value)
                self.assertEqual(power.release_calls, ["grant-1"])
            finally:
                server.shutdown()
                server.server_close()
                thread.join(timeout=1)
                service.shutdown()

    def test_a_malformed_control_line_is_an_error_not_a_crash(self):
        import socket
        with _unix_tempdir() as tmp:
            root = Path(tmp)
            path = root / "session.sock"
            service = SessionService(root, runtime_dir=root / "runtime")
            server = ControlServer(path, service)
            thread = threading.Thread(target=server.serve_forever,
                                      kwargs={"poll_interval": 0.01}, daemon=True)
            thread.start()
            deadline = time.monotonic() + 3
            while not path.exists() and time.monotonic() < deadline:
                time.sleep(0.01)
            try:
                with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
                    client.connect(str(path))
                    client.sendall(b"das ist kein json\n")
                    reply = json.loads(client.recv(4096))
                self.assertFalse(reply["ok"])
                self.assertEqual(reply["error"]["code"], "bad_request")
            finally:
                server.shutdown()
                server.server_close()
                thread.join(timeout=1)
                service.shutdown()

    def test_control_socket_is_owner_only(self):
        from fluxibri.api import ControlServer
        with _unix_tempdir() as tmp:
            root = Path(tmp)
            root.mkdir(parents=True, exist_ok=True)
            nested = root / "private" / "socket"
            server = ControlServer(nested, SessionService(
                root, runtime_dir=root / "runtime"))
            try:
                import os
                self.assertEqual((root / "private").stat().st_mode & 0o777, 0o700)
                self.assertEqual(nested.stat().st_mode & 0o777, 0o600)
            finally:
                server.server_close()

    def test_socket_setup_preserves_a_file_or_symlink_at_the_configured_path(self):
        from fluxibri.api import serve

        with _unix_tempdir() as tmp:
            path = Path(tmp) / "existing.json"
            path.write_text('{"keep": true}')
            linked = path.with_name("session.sock")
            linked.symlink_to(path)
            for entry in (path, linked):
                with self.subTest(entry=entry), self.assertRaisesRegex(RuntimeError, "path is occupied"):
                    serve(entry, mock.Mock())
                self.assertEqual(entry.read_text(), '{"keep": true}')
            self.assertTrue(linked.is_symlink())

    def test_socket_setup_cleans_up_its_own_stale_socket(self):
        import socket
        from fluxibri.api import serve

        with _unix_tempdir() as tmp:
            path = Path(tmp) / "session.sock"
            with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as stale:
                stale.bind(str(path))
            service = mock.Mock()
            with mock.patch.object(ControlServer, "serve_forever") as running:
                serve(path, service)
            running.assert_called_once()
            service.shutdown.assert_called_once()
            self.assertFalse(path.exists())

    def test_socket_setup_does_not_change_existing_parent_permissions(self):
        import os
        if os.name != "posix":
            self.skipTest("Unix socket permissions require POSIX")
        with _unix_tempdir() as tmp:
            root = Path(tmp)
            root.chmod(0o755)
            server = ControlServer(root / "socket", SessionService(
                root, runtime_dir=root / "runtime"))
            try:
                self.assertEqual(root.stat().st_mode & 0o777, 0o755)
                self.assertEqual((root / "socket").stat().st_mode & 0o777, 0o600)
            finally:
                server.server_close()

    def test_peer_credentials_match_current_uid(self):
        import os
        import socket
        from fluxibri.api import ControlHandler

        if not (hasattr(socket, "SO_PEERCRED") or
                hasattr(socket, "LOCAL_PEERCRED")):
            self.skipTest("peer credential socket option unavailable")
        server_socket, client_socket = socket.socketpair(socket.AF_UNIX,
                                                          socket.SOCK_STREAM)
        try:
            class Connection:
                connection = server_socket

            self.assertEqual(ControlHandler._peer_uid(Connection()), os.getuid())
        finally:
            server_socket.close()
            client_socket.close()


if __name__ == "__main__":
    unittest.main()
