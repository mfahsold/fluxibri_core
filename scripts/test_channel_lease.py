"""Channel-lease tests: the gate decides, the host acts, the table limits."""

import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest import mock

import channel_lease as lease


def fake_gate(allowed=True, wanted=0, requests=0, surplus=900.0):
    power = {"decision": {"allowed": allowed, "surplus_w": surplus}}
    channels = {"channels": [{"name": "t14s-cpu", "wanted": wanted,
                              "energy": {"requests": requests}}]}

    def get(url):
        return power if url.endswith("/power") else channels

    return get


class Ssh:
    """Records the remote commands a poll would run."""

    def __init__(self, active=False):
        self.active = active
        self.calls = []

    def __call__(self, host, *command, dry=False):
        self.calls.append(command)
        action = command[2]
        if action == "is-active":
            return (0 if self.active else 3), ("active" if self.active else "inactive")
        if action == "start":
            self.active = True
            return 0, ""
        if action == "stop":
            self.active = False
            return 0, ""
        return 1, ""

    def actions(self):
        return [call[2] for call in self.calls if call[2] != "is-active"]


class LeaseTest(unittest.TestCase):
    def poll(self, ssh, state, now=100.0, **kwargs):
        options = dict(get=fake_gate(), ssh=ssh)
        options.update(kwargs)
        return lease.poll_once("http://gate", "host", "u.service", "t14s-cpu",
                              15.0, state, now=now, **options)

    def test_starts_only_on_unserved_demand(self):
        ssh, state = Ssh(), {}
        self.assertEqual(self.poll(ssh, state, get=fake_gate(wanted=0)), "")
        self.assertEqual(ssh.actions(), [])
        report = self.poll(ssh, state, get=fake_gate(wanted=1))
        self.assertIn("started", report)
        self.assertEqual(ssh.actions(), ["start"])
        # the same demand does not start it twice
        self.poll(ssh, state, get=fake_gate(wanted=1))
        self.assertEqual(ssh.actions(), ["start"])

    def test_a_denied_gate_never_starts_the_unit(self):
        ssh, state = Ssh(), {}
        report = self.poll(ssh, state, get=fake_gate(allowed=False, wanted=3))
        self.assertEqual(report, "")
        self.assertEqual(ssh.actions(), [])
        # demand is remembered: when the sun comes back, it may start
        report = self.poll(ssh, state, get=fake_gate(allowed=True, wanted=3))
        self.assertIn("started", report)

    def test_an_active_unit_is_stopped_after_the_idle_window(self):
        ssh = Ssh(active=True)
        state = {"channels": {"t14s-cpu": {"wanted_seen": 1, "served_seen": 5,
                                          "last_activity": 1000.0 - 16 * 60}}}
        report = self.poll(ssh, state, now=1000.0, get=fake_gate(requests=5))
        self.assertIn("stopped", report)
        self.assertEqual(ssh.actions(), ["stop"])

    def test_served_requests_reset_the_idle_window(self):
        ssh = Ssh(active=True)
        state = {"channels": {"t14s-cpu": {"wanted_seen": 1, "served_seen": 4,
                                          "last_activity": 1000.0 - 16 * 60}}}
        report = self.poll(ssh, state, now=1000.0, get=fake_gate(requests=5))
        self.assertEqual(report, "")
        self.assertEqual(ssh.actions(), [])
        self.assertEqual(state["channels"]["t14s-cpu"]["last_activity"], 1000.0)

    def test_the_unit_table_is_derived_from_worker_profiles(self):
        with self.assertRaises(SystemExit):
            lease.parse_args(["--unit", "rm.service"])
        with self.assertRaises(SystemExit):
            lease.parse_args(["--unit", "fluxibri-worker@qwen4.service"])
        with self.assertRaises(SystemExit):
            lease.parse_args(["--unit", "fluxibri-worker@npu-8b.service"])
        parsed = lease.parse_args(["--unit", "fluxibri-worker@cpu.service"])
        self.assertEqual(parsed.unit, "fluxibri-worker@cpu.service")
        self.assertEqual(lease.UNITS["fluxibri-worker@cpu.service"], "t14s-cpu")
        self.assertEqual(lease.UNIT_SPECS["fluxibri-worker@cpu.service"], ("t14s-cpu", "t14s"))
        self.assertEqual(lease.UNITS["fluxibri-worker@npu.service"], "t14s-npu")
        self.assertEqual(lease.UNITS["fluxibri-worker@3d.service"], "t14s-3d")

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            wdir = root / "deploy" / "hosts" / "lab" / "workers"
            wdir.mkdir(parents=True)
            (root / "deploy" / "hosts" / "lab" / "install.json").write_text(json.dumps({
                "device": "lab",
                "worker_channels": {"alpha": "lab-custom"},
            }), encoding="utf-8")
            (wdir / "alpha.json").write_text(json.dumps({"name": "alpha"}), encoding="utf-8")
            (wdir / "beta.json").write_text(json.dumps({"name": "beta"}), encoding="utf-8")
            discovered = lease.discover_unit_leases(root)
            self.assertEqual(discovered, {
                "fluxibri-worker@alpha.service": ("lab-custom", "lab"),
                "fluxibri-worker@beta.service": ("lab-beta", "lab"),
            })

    def test_gate_comes_from_shared_config_then_environment_then_flag(self):
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "config.json"
            configured = "http://127.0.0.1:19091"
            env_url = "http://127.0.0.1:19092"
            explicit = "http://127.0.0.1:19093"
            path.write_text(json.dumps({"runtime": {"gate_url": configured}}), encoding="utf-8")
            with mock.patch.dict(os.environ, {"FLUXIBRI_CONFIG": str(path)}, clear=True):
                self.assertEqual(lease.parse_args([]).gate, configured)
                os.environ["FLUXIBRI_URL"] = env_url + "/v1/"
                self.assertEqual(lease.parse_args([]).gate, env_url)
                self.assertEqual(lease.parse_args(["--gate", explicit]).gate, explicit)

    def test_dry_run_executes_nothing(self):
        import contextlib
        import io
        with mock.patch("channel_lease.subprocess.run") as run, \
                contextlib.redirect_stdout(io.StringIO()):
            code, output = lease.run_ssh(
                "host", "systemctl", "--user", "start", "u", dry=True)
        run.assert_not_called()
        self.assertEqual((code, output), (0, ""))

    def test_host_table_is_the_operator_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "hosts.json"
            path.write_text(json.dumps({"t14s": "user@box"}))
            with mock.patch.dict(os.environ,
                                 {"FLUXIBRI_HOSTS_FILE": str(path)}):
                self.assertEqual(lease.host_for("t14s"), "user@box")
                with self.assertRaises(SystemExit):
                    lease.host_for("pi")

    def test_state_roundtrips_atomically(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "state.json"
            lease.save_state(path, {"channels": {"t14s-cpu": {"wanted_seen": 2}}})
            self.assertEqual(lease.load_state(path),
                             {"channels": {"t14s-cpu": {"wanted_seen": 2}}})
            self.assertEqual(lease.load_state(Path(tmp) / "missing.json"), {})

    def test_starting_a_unit_refreshes_last_activity_so_next_poll_does_not_stop_it(self):
        ssh = Ssh(active=False)
        state = {"channels": {"t14s-cpu": {"wanted_seen": 0, "served_seen": 0,
                                           "last_activity": 100.0}}}
        report = self.poll(ssh, state, now=2000.0, get=fake_gate(wanted=1))
        self.assertIn("started", report)
        self.assertEqual(state["channels"]["t14s-cpu"]["last_activity"], 2000.0)
        # Immediately following poll must NOT stop the newly started unit.
        next_report = self.poll(ssh, state, now=2060.0, get=fake_gate(wanted=1))
        self.assertEqual(next_report, "")
        self.assertEqual(ssh.actions(), ["start"])

    def test_run_ssh_hardens_flags_and_validates_target(self):
        with mock.patch("channel_lease.subprocess.run",
                        return_value=mock.Mock(returncode=0, stdout="active\n")) as run:
            code, out = lease.run_ssh("user@box", "systemctl", "--user", "is-active", "u")
        self.assertEqual((code, out), (0, "active"))
        argv = run.call_args.args[0]
        self.assertIn("StrictHostKeyChecking=yes", argv)
        self.assertIn("--", argv)
        self.assertEqual(argv[argv.index("--") + 1], "user@box")
        with self.assertRaises(ValueError):
            lease.run_ssh("-oProxyCommand=evil", "true")


if __name__ == "__main__":
    unittest.main()
