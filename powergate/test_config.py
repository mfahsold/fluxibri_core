#!/usr/bin/env python3
"""Configuration tests: env files, precedence, and every validation message.

The gate used to accept nonsense silently (a port above 65535, thresholds in
the wrong order, an empty endpoint) and only fail later. These tests pin the
messages an operator actually reads.
"""

import os
import tempfile
import unittest

import config


def write_env(text):
    handle = tempfile.NamedTemporaryFile("w", suffix=".env", delete=False, encoding="utf-8")
    with handle:
        handle.write(text)
    return handle.name


BASE = {
    "POWERGATE_MODE": "on",
    "ENERGY_ENDPOINT": "http://127.0.0.1:9100/energy",
}


class EnvFileTest(unittest.TestCase):
    def test_parses_comments_quotes_export_and_crlf(self):
        path = write_env(
            "# comment\n"
            "\n"
            "export ENERGY_TTL=12\r\n"
            'POLICY_JSON={"reserve_w": 0}\n'
            "ENERGY_ENDPOINT=http://box:9100/energy\n"
        )
        self.addCleanup(os.unlink, path)
        values = config.read_env_file(path)
        self.assertEqual(values["ENERGY_TTL"], "12")
        self.assertEqual(values["POLICY_JSON"], '{"reserve_w": 0}')
        self.assertEqual(values["ENERGY_ENDPOINT"], "http://box:9100/energy")

    def test_a_bad_line_is_reported_with_its_number(self):
        path = write_env("GOOD=1\nthis line has no equals\n")
        self.addCleanup(os.unlink, path)
        with self.assertRaises(config.ConfigError) as caught:
            config.read_env_file(path)
        self.assertIn(":2:", str(caught.exception))

    def test_the_environment_wins_over_the_file(self):
        path = write_env("ENERGY_TTL=99\n")
        self.addCleanup(os.unlink, path)
        environ = dict(BASE)
        for key, value in config.read_env_file(path).items():
            environ.setdefault(key, value)
        environ["ENERGY_TTL"] = "5"           # what a shell override looks like
        self.assertEqual(config.load(environ).ttl, 5.0)


class ValidationTest(unittest.TestCase):
    def load(self, **overrides):
        environ = dict(BASE)
        environ.update({key: str(value) for key, value in overrides.items()})
        return config.load(environ)

    def problems(self, **overrides):
        with self.assertRaises(config.ConfigError) as caught:
            self.load(**overrides)
        return caught.exception.problems

    def test_valid_configuration_is_described(self):
        settings = self.load()
        self.assertEqual(settings.mode, "on")
        self.assertEqual(settings.port, 8090)
        text = config.describe(settings)
        self.assertIn("powergate config ok", text)
        self.assertIn("http://127.0.0.1:9100/energy", text)
        self.assertIn("bypass          disabled", text)

    def test_gating_on_without_an_endpoint_is_an_error(self):
        environ = {"POWERGATE_MODE": "on"}
        with self.assertRaises(config.ConfigError) as caught:
            config.load(environ)
        self.assertIn("ENERGY_ENDPOINT is required", str(caught.exception))

    def test_bypass_mode_needs_no_endpoint(self):
        settings = config.load({"POWERGATE_MODE": "off"})
        self.assertEqual(settings.mode, "off")
        self.assertIn("gating bypassed", config.describe(settings))

    def test_every_problem_is_reported_at_once(self):
        problems = self.problems(POWERGATE_PORT="99999",
                                 ENERGY_TTL="30", ENERGY_STALE_MAX="10")
        self.assertEqual(len(problems), 2)
        self.assertTrue(any("65535" in p for p in problems))
        self.assertTrue(any("must not exceed" in p for p in problems))

    def test_a_non_numeric_port_does_not_crash_the_check(self):
        problems = self.problems(POWERGATE_PORT="eighty")
        self.assertTrue(any("POWERGATE_PORT must be a number" in p for p in problems))

    def test_threshold_order_is_explained(self):
        problems = self.problems(
            POLICY_JSON='{"small_threshold_w": 900, "large_threshold_w": 100}')
        self.assertTrue(any("must ascend" in p for p in problems))

    def test_unknown_policy_keys_are_rejected(self):
        problems = self.problems(POLICY_JSON='{"reserve_w": 10, "resevre_w": 10}')
        self.assertTrue(any("unknown policy keys: resevre_w" in p for p in problems))

    def test_token_caps_are_sanity_checked(self):
        problems = self.problems(POLICY_JSON='{"large_max_tokens": 999999}')
        self.assertTrue(any("between 1 and 4096" in p for p in problems))

    def test_a_short_bypass_token_is_an_error_and_a_medium_one_a_warning(self):
        self.assertTrue(any("at least 12" in p for p in self.problems(BYPASS_TOKEN="short")))
        settings = self.load(BYPASS_TOKEN="fifteen-chars-x")
        self.assertEqual(settings.bypass, "fifteen-chars-x")
        self.assertTrue(any("shorter than 16" in w for w in settings.warnings))

    def test_the_bypass_token_is_never_printed(self):
        settings = self.load(BYPASS_TOKEN="a-very-long-operator-secret")
        self.assertNotIn("a-very-long-operator-secret", config.describe(settings))
        self.assertIn("set (%d chars)" % len(settings.bypass), config.describe(settings))


if __name__ == "__main__":
    unittest.main()
