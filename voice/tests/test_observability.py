"""Failure-path evidence: a stage failure must be visible and correlated.

These tests deliberately break one worker at a time.  The point is not only
that the code survives, but that a household member gets a useful sentence
and a developer can find the technical cause in the same session/turn.
"""

import datetime
import json
import logging
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from fluxibri.tools import search_query_for_request
from voice import fluxibri_voice as chain
from voice import observability as obs


class StructuredLoggingTests(unittest.TestCase):
    def test_text_log_carries_session_turn_and_fields(self):
        import io
        stream = io.StringIO()
        with mock.patch.dict("os.environ", {"FLUXIBRI_LOG_FORMAT": "text",
                                            "FLUXIBRI_LOG_LEVEL": "DEBUG"},
                             clear=False):
            obs._CONFIGURED = False
            obs.configure_logging("test", stream=stream)
            log = logging.getLogger("test.voice")
            with obs.bind(session_id="s_abc123", turn_id="t_000001"):
                obs.info(log, "asr.done", "ASR fertig", chars=42,
                         duration_ms=123)
        line = stream.getvalue()
        self.assertIn("session=s_abc123", line)
        self.assertIn("turn=t_000001", line)
        self.assertIn("[asr.done]", line)
        self.assertIn("chars=42", line)
        self.assertIn("duration_ms=123", line)

    def test_json_log_is_machine_readable_and_correlated(self):
        import io
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "voice.jsonl"
            with mock.patch.dict("os.environ", {
                    "FLUXIBRI_LOG_FORMAT": "text",
                    "FLUXIBRI_LOG_JSON": str(path),
                    "FLUXIBRI_LOG_LEVEL": "INFO"}, clear=False):
                obs._CONFIGURED = False
                obs.configure_logging("test", stream=io.StringIO())
                log = logging.getLogger("test.voice")
                with obs.bind(session_id="s_abc123", turn_id="t_000001"):
                    obs.warning(log, "asr.failed", "ASR nicht erreichbar",
                                code="asr_unreachable", duration_ms=20)
                for handler in logging.getLogger().handlers:
                    handler.flush()
            row = json.loads(path.read_text().splitlines()[0])
        self.assertEqual(row["session_id"], "s_abc123")
        self.assertEqual(row["turn_id"], "t_000001")
        self.assertEqual(row["event"], "asr.failed")
        self.assertEqual(row["code"], "asr_unreachable")
        self.assertEqual(row["duration_ms"], 20)
        self.assertEqual(row["level"], "warning")
        obs._CONFIGURED = False

    def test_context_does_not_leak_between_turns(self):
        with obs.bind(session_id="s_1", turn_id="t_1"):
            self.assertEqual(obs.context()["turn_id"], "t_1")
        with obs.bind(session_id="s_2", turn_id="t_2"):
            self.assertEqual(obs.context(), {"session_id": "s_2",
                                             "turn_id": "t_2"})


class SearchQueryTests(unittest.TestCase):
    TODAY = datetime.date(2026, 12, 2)

    def test_stale_model_year_is_replaced(self):
        query = search_query_for_request(
            "Weihnachtsmärkte Hamburg 2024",
            "Wie viele Weihnachtsmärkte gibt es in Hamburg?", self.TODAY)
        self.assertEqual(query, "Weihnachtsmärkte Hamburg 2026")

    def test_current_year_is_added_to_relative_request(self):
        query = search_query_for_request(
            "Weihnachtsmärkte Hamburg",
            "Wie viele Weihnachtsmärkte gibt es in Hamburg?", self.TODAY)
        self.assertEqual(query, "Weihnachtsmärkte Hamburg 2026")

    def test_user_year_is_never_overwritten(self):
        heard = "Wie viele Weihnachtsmärkte gab es 2024 in Hamburg?"
        self.assertEqual(
            search_query_for_request(
                "Weihnachtsmärkte Hamburg 2024", heard, self.TODAY),
            "Weihnachtsmärkte Hamburg 2024")

    def test_persona_has_date_and_search_tool_preserves_user_time_context(self):
        expected = str(datetime.date.today().year)
        self.assertIn(expected, chain.PERSONA)
        description = chain.TOOL_SCHEMAS[0]["function"]["description"]
        self.assertIn("Gesprächskontext", description)
        self.assertIn("Zeiträume und Jahre", description)

    def test_evergreen_query_does_not_get_a_year(self):
        self.assertEqual(
            search_query_for_request(
                "Python tutorial", "Was ist Python?", self.TODAY),
            "Python tutorial")

    def test_user_small_talk_does_not_date_an_unrelated_query(self):
        # Field log 2026-12-09: "aktuell" in the request turned
        # "modernstes fusionskraftwerk europa" into "... europa 2026".
        self.assertEqual(
            search_query_for_request(
                "modernstes fusionskraftwerk europa",
                "Was ist denn das aktuell wichtigste Fusionskraftwerk?",
                self.TODAY),
            "modernstes fusionskraftwerk europa")

    def test_grounding_matrix_for_odd_requests(self):
        cases = {
            ("", "irgendwas"): "",
            ("Wetter Hamburg", "Mir ist heute kalt"): "Wetter Hamburg",
            ("Fusionskraftwerk Europa", "Was ist aktuell das modernste?"):
                "Fusionskraftwerk Europa",
            ("Weihnachtsmärkte Hamburg", "Wo sind die?"):
                "Weihnachtsmärkte Hamburg 2026",
            ("Weihnachtsmärkte Hamburg 2024", "Wo sind die?"):
                "Weihnachtsmärkte Hamburg 2026",
            ("Weihnachtsmärkte Hamburg 2024", "Was gab es 2024?"):
                "Weihnachtsmärkte Hamburg 2024",
            ("Python tutorial", "Das ist heute interessant"):
                "Python tutorial",
        }
        for (query, heard), expected in cases.items():
            with self.subTest(query=query, heard=heard):
                self.assertEqual(
                    search_query_for_request(query, heard, self.TODAY), expected)

    def test_model_invented_exact_date_is_stripped_when_user_said_morgen(self):
        query = search_query_for_request(
            "Weihnachtsmärkte Hamburg morgen 09.12.2026",
            "Okay, welche Weihnachtsmärkte haben denn morgen offen in Hamburg?",
            self.TODAY)
        self.assertNotIn("09.12.2026", query)
        self.assertEqual(query, "Weihnachtsmärkte Hamburg morgen 2026")

    def test_weather_query_does_not_get_a_year_appended(self):
        self.assertEqual(
            search_query_for_request(
                "Wetter Hamburg morgen",
                "Wie wird das Wetter morgen in Hamburg?",
                self.TODAY),
            "Wetter Hamburg morgen")


class VoiceFailureTests(unittest.TestCase):
    def setUp(self):
        self.server = chain.ChainServer("/unused")
        self.sent = []
        self.server.send_json = lambda conn, kind, body: self.sent.append((kind, body))
        self.server.send = lambda *args: None

    def test_numeric_source_marker_is_visible_and_omitted_from_speech(self):
        frames = []
        self.server.send = lambda _, kind, payload: frames.append((kind, payload))
        rounds = {"text": "", "said": False, "first_audio": None}
        audio = chain.wav_bytes(b"\x00\x40" * 32, 24000)
        with mock.patch.object(chain, "post_bytes", return_value=audio) as tts:
            self.server.say(None, "Der Markt ist offen [1].", rounds, [0], 0)
        self.assertEqual(rounds["text"], "Der Markt ist offen [1].")
        self.assertIn((chain.TEXT, b"Der Markt ist offen [1]."), frames)
        self.assertEqual(json.loads(tts.call_args.args[1])["text"], "Der Markt ist offen.")

    def error(self):
        errors = [body for kind, body in self.sent if kind == chain.ERROR]
        self.assertTrue(errors, "client received no ERROR frame")
        return errors[-1]

    def test_asr_failure_reaches_client_with_code_and_context(self):
        failure = chain.VoiceFailure(
            "asr_unreachable",
            "Die Spracherkennung ist nicht erreichbar.",
            stage="asr", detail="URLError(61)", retryable=True,
            hint="Prüfe den Pi.")
        with obs.bind(session_id="s_test", turn_id="t_test"), \
             mock.patch.object(self.server, "hear", side_effect=failure):
            keep = self.server.handle_utterance(object(), b"\0" * 192, None)
        self.assertTrue(keep)
        body = self.error()
        self.assertEqual(body["code"], "asr_unreachable")
        self.assertEqual(body["stage"], "asr")
        self.assertEqual(body["detail"], "URLError(61)")
        self.assertTrue(body["retryable"])
        self.assertTrue(body["session_id"].startswith("s_"))
        self.assertTrue(body["turn_id"].startswith("t_"))

    def test_empty_asr_is_a_named_outcome_not_silence(self):
        with mock.patch.object(self.server, "hear", return_value=""):
            keep = self.server.handle_utterance(object(), b"\0" * 192, None)
        self.assertTrue(keep)
        body = self.error()
        self.assertEqual(body["code"], "asr_no_speech")
        self.assertEqual(body["reason"], "asr")
        self.assertEqual(body["message"], "No speech detected.")

    def test_brain_failure_does_not_call_tts_or_end_session(self):
        failure = chain.VoiceFailure(
            "brain_unreachable", "Das Sprachmodell ist nicht erreichbar.",
            stage="brain", detail="URLError(61)", retryable=True)
        with mock.patch.object(self.server, "hear", return_value="Hallo"), \
             mock.patch.object(self.server, "think_speak", side_effect=failure), \
             mock.patch.object(self.server, "say") as say:
            keep = self.server.handle_utterance(object(), b"\0" * 192, None)
        self.assertTrue(keep)
        self.assertEqual(self.error()["code"], "brain_unreachable")
        say.assert_not_called()

    def test_unhandled_worker_exception_becomes_structured_error(self):
        with mock.patch.object(self.server, "hear", return_value="Hallo"), \
             mock.patch.object(self.server, "think_speak",
                               side_effect=OSError("connection refused")):
            keep = self.server.handle_utterance(object(), b"\0" * 192, None)
        self.assertTrue(keep)
        body = self.error()
        self.assertEqual(body["code"], "brain_failed")
        self.assertIn("connection refused", body["detail"])
        self.assertEqual(body["stage"], "brain")

    def test_refused_power_grant_names_the_reason(self):
        class Refused:
            seconds_left = 0
            grant_id = "g_x"
            def start(self):
                return False, "one voice session at a time"
            def end(self):
                pass
        self.server.read_message = lambda conn: (chain.START, b"{}")
        with mock.patch.object(chain.Grant, "from_env", return_value=Refused()):
            self.server.serve_client(object())
        body = self.error()
        self.assertEqual(body["code"], "power_busy")
        self.assertIn("one voice", body["detail"])
        self.assertIsNone(self.server.active_grant)

    def test_invalid_protocol_start_names_the_frame(self):
        self.server.read_message = lambda conn: (chain.AUDIO, b"{}")
        self.server.serve_client(object())
        body = self.error()
        self.assertEqual(body["code"], "protocol_expected_start")
        self.assertIn("0x01", body["detail"])

    def test_web_tool_failure_is_returned_as_tool_result(self):
        with mock.patch("fluxibri.tools.web_search",
                        side_effect=OSError("network down")):
            result = self.server.run_tool(
                "web_search", {"query": "Hamburg Nachrichten", "max_results": 3})
        self.assertTrue(result.startswith("werkzeug-fehler:"))
        self.assertIn("network down", result)

    def test_gate_refusal_is_structured(self):
        from voice import gate as gate_module
        refused = gate_module.Grant("http://gate.invalid", "voice:chain")
        with mock.patch.object(
                refused, "_post",
                return_value=(503, {"error": {"message": "night"}})), \
                self.assertLogs("fluxibri_voice.gate", level="WARNING") as logs:
            ok, reason = refused.start()
        self.assertFalse(ok)
        self.assertEqual(reason, "night")
        self.assertEqual(logs.records[0].event, "gate.refused")
        self.assertEqual(logs.records[0].fields["http_status"], 503)


class LoggingTransparencySourceTests(unittest.TestCase):
    def test_talk_does_not_swallow_client_failure(self):
        root = Path(chain.__file__).resolve().parent
        talk = (root / "talk.sh").read_text()
        self.assertNotIn('"$CLIENT" --socket "$SOCK" "$@" || true',
                         talk)
        self.assertIn("CLIENT_STATUS=$?", talk)
        self.assertIn("FLUXIBRI_LOG_JSON", talk)
        self.assertIn("trap 'exit 130' INT", talk)

    def test_client_shows_structured_server_errors(self):
        root = Path(chain.__file__).resolve().parent / "client"
        main = (root / "CLI" / "main.swift").read_text()
        diagnostics = (root / "Shared" / "Diagnostics.swift").read_text()
        self.assertIn("errorLine(body", main)
        self.assertIn("FEHLER", diagnostics)
        self.assertIn("server.error", main)
        self.assertIn("audio.utterance_captured", main)

    def test_client_frames_have_a_sanity_limit(self):
        root = Path(chain.__file__).resolve().parent / "client"
        connection = (root / "Shared" / "Connection.swift").read_text()
        self.assertIn("protocol_oversized_frame", connection)
        self.assertIn("socket_read_failed", connection)
        self.assertIn("socket_write_failed", connection)

    def test_client_argument_errors_are_explicit_not_usage_exit_2(self):
        main = (Path(chain.__file__).resolve().parent
                / "client" / "CLI" / "main.swift").read_text()
        self.assertIn("client_bad_arguments", main)
        self.assertIn("configError", main)
        self.assertIn("diagnostics.debugEnabled = options.debug", main)


if __name__ == "__main__":
    unittest.main()
