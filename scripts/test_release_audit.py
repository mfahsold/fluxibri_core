"""Release-audit tests with an injected SSH runner; no host is contacted."""

import contextlib
import io
import subprocess
import unittest
from unittest.mock import patch

import release_audit


PROFILES = [
    {"device": "jetson", "root": "/opt/fluxibri/src"},
    {"device": "t14s", "root": "$HOME/fluxibri_core"},
    {"device": "pi", "root": "$HOME/fluxibri_core"},
]


class AuditTest(unittest.TestCase):
    def runner(self, stamps):
        calls = []

        def run(host, command):
            calls.append((host, command))
            return stamps.get(host, (1, ""))

        run.calls = calls
        return run

    def test_one_row_per_profile_with_drift_named(self):
        runner = self.runner({
            "user@jetson": (0, "commit=abc1234 deployed_at=2026-12-09T16:00:00Z device=jetson"),
            "user@t14s": (0, "commit=def5678 deployed_at=2026-12-09T16:00:00Z device=t14s"),
        })
        rows = release_audit.audit(
            PROFILES, {"jetson": "user@jetson", "t14s": "user@t14s"}, "abc1234", runner)
        by_device = {row["device"]: row for row in rows}
        self.assertEqual(by_device["jetson"]["status"], "gleich")
        self.assertEqual(by_device["t14s"]["status"], "abweichend")
        self.assertEqual(by_device["pi"]["status"], "kein SSH-Target")
        self.assertEqual(by_device["t14s"]["commit"], "def5678")

    def test_root_is_expanded_remotely_not_here(self):
        runner = self.runner({})
        release_audit.audit([PROFILES[1]], {"t14s": "user@t14s"}, "abc", runner)
        self.assertEqual(runner.calls[0][1],
                         "cat $HOME/fluxibri_core/.fluxibri-release 2>/dev/null")

    def test_an_unreachable_host_is_not_a_matching_host(self):
        rows = release_audit.audit(PROFILES[:1], {"jetson": "user@jetson"}, "abc",
                                   self.runner({}))
        self.assertEqual(rows[0]["status"], "kein Stamp / nicht lesbar")

    def test_ssh_timeout_still_audits_other_targets_and_fails(self):
        reachable = self.runner({"user@t14s": (0, "commit=abc")})

        def runner(host, command):
            if host == "user@jetson":
                raise subprocess.TimeoutExpired("ssh", 15)
            return reachable(host, command)

        hosts = {"jetson": "user@jetson", "t14s": "user@t14s"}
        rows = release_audit.audit(PROFILES, hosts, "abc", runner)
        self.assertEqual([row["status"] for row in rows],
                         ["SSH fehlgeschlagen", "gleich", "kein SSH-Target"])
        with patch.object(release_audit, "local_head", return_value="abc"), \
                patch.object(release_audit, "load_hosts", return_value=hosts), \
                patch.object(release_audit, "audit", return_value=rows), \
                contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(release_audit.main([]), 1)

    def test_stamp_parsing_ignores_junk(self):
        self.assertEqual(
            release_audit.parse_stamp("commit=abc deployed_at=2026-12-09T16:00:00Z junk"),
            {"commit": "abc", "deployed_at": "2026-12-09T16:00:00Z"})

    def test_render_names_drift(self):
        rows = release_audit.audit(PROFILES[:1], {"jetson": "user@jetson"}, "new",
                                   self.runner({"user@jetson": (0, "commit=old")}))
        text = release_audit.render(rows, "new")
        self.assertIn("abweichend", text)
        self.assertIn("Drift: jetson", text)

    def test_profiles_are_the_install_manifests(self):
        devices = {profile.get("device") for profile in release_audit.load_profiles()}
        self.assertIn("t14s", devices)
        self.assertIn("jetson", devices)
        self.assertIn("pi", devices)


if __name__ == "__main__":
    unittest.main()
