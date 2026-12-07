"""Lease decision tests: pure functions only, no network, no subprocess.

Covers the gate→lease contract (allowed/refused/unknown), the engine status
vocabulary (running vs stopped vs missing), and the fail-closed defaults.
The SSH and QEMU wrappers are covered end-to-end by the live proof in
deploy/hosts/omarchy/README.md, not here.
"""

import contextlib
import io
import os
import unittest

import omarchy_lease


def power(allowed, job_class="background", remaining=40.0, reason="x"):
    return {
        "decision": {
            "allowed": allowed,
            "job_class": job_class,
            "reason": reason,
        },
        "energy": {"remaining_wh": remaining},
    }


class LeaseAllowedTest(unittest.TestCase):
    def test_allowed_background(self):
        self.assertIs(omarchy_lease.lease_allowed(power(True)), True)

    def test_refused_background(self):
        self.assertIs(omarchy_lease.lease_allowed(power(False)), False)

    def test_interactive_decision_is_unknown_for_lease(self):
        # The lease reads ?class=background; an interactive answer must not
        # open it, even when it allows.
        self.assertIsNone(omarchy_lease.lease_allowed(power(True, "interactive")))

    def test_missing_payload_is_unknown(self):
        self.assertIsNone(omarchy_lease.lease_allowed(None))
        self.assertIsNone(omarchy_lease.lease_allowed({}))
        self.assertIsNone(omarchy_lease.lease_allowed({"decision": "no"}))

    def test_refusal_reason_reads_gate_text(self):
        body = power(False, reason="not enough surplus for a batch run")
        self.assertEqual(omarchy_lease._refusal_reason(body),
                         "not enough surplus for a batch run")

    def test_wh_remaining(self):
        self.assertEqual(omarchy_lease.wh_remaining(power(True, remaining=12.5)), 12.5)
        self.assertIsNone(omarchy_lease.wh_remaining({}))


class ModelStateTest(unittest.TestCase):
    def test_active_unit_is_running(self):
        node = {"unit": "active", "sub_state": "running"}
        self.assertEqual(omarchy_lease.model_state(node), "running")

    def test_sub_state_running_is_running(self):
        node = {"unit": "", "sub_state": "running"}
        self.assertEqual(omarchy_lease.model_state(node), "running")

    def test_activating_is_loading(self):
        node = {"unit": "activating", "sub_state": "activating"}
        self.assertEqual(omarchy_lease.model_state(node), "loading")

    def test_deactivating_is_stopping(self):
        node = {"unit": "deactivating", "sub_state": "deactivating"}
        self.assertEqual(omarchy_lease.model_state(node), "stopping")

    def test_failed(self):
        node = {"unit": "failed", "sub_state": "failed"}
        self.assertEqual(omarchy_lease.model_state(node), "failed")

    def test_inactive_is_stopped(self):
        node = {"unit": "inactive", "sub_state": "dead"}
        self.assertEqual(omarchy_lease.model_state(node), "stopped")

    def test_installing(self):
        node = {"unit": "installing", "sub_state": "installing"}
        self.assertEqual(omarchy_lease.model_state(node), "installing")

    def test_missing_node(self):
        self.assertEqual(omarchy_lease.model_state(None), "missing")

    def test_empty_node_is_stopped(self):
        self.assertEqual(omarchy_lease.model_state({}), "stopped")


class SshArgvTest(unittest.TestCase):
    def test_batch_mode_and_port(self):
        argv = omarchy_lease.ssh_argv("/home/operator/.fluxibri/id_omarchy", 2202,
                                      "operator", "127.0.0.1", "true")
        self.assertEqual(argv[0], "ssh")
        self.assertIn("BatchMode=yes", " ".join(argv))
        self.assertIn("operator@127.0.0.1", argv)
        self.assertEqual(argv[-1], "true")


class OneCycleTest(unittest.TestCase):
    def setUp(self):
        self.seen = []

        class Args:
            force_close = False
            gate_url = "http://127.0.0.1:8091"
            tunnel_port = 11435
            share = False

        self.args = Args()
        self.original_fetch = omarchy_lease.fetch_power
        self.original_acquire = omarchy_lease.acquire
        self.original_release = omarchy_lease.release
        self.original_tunnel = omarchy_lease.tunnel_up

    def tearDown(self):
        omarchy_lease.fetch_power = self.original_fetch
        omarchy_lease.acquire = self.original_acquire
        omarchy_lease.release = self.original_release
        omarchy_lease.tunnel_up = self.original_tunnel

    def run_cycle(self, payload):
        omarchy_lease.fetch_power = lambda url, timeout=10.0: payload
        omarchy_lease.acquire = lambda a: self.seen.append("acquire") or True
        omarchy_lease.release = lambda a: self.seen.append("release")
        omarchy_lease.tunnel_up = lambda a: self.seen.append("tunnel") or True
        return omarchy_lease.one_cycle(self.args, 0)

    def test_allowed_acquires(self):
        running, streak = self.run_cycle(power(True))
        self.assertEqual(self.seen, ["acquire", "tunnel"])
        self.assertTrue(running)
        self.assertEqual(streak, 0)

    def test_first_refusal_keeps_lease(self):
        running, streak = self.run_cycle(power(False))
        self.assertEqual(self.seen, [])
        self.assertFalse(running)
        self.assertEqual(streak, 1)

    def test_gate_down_releases_immediately(self):
        running, streak = self.run_cycle(None)
        self.assertEqual(self.seen, ["release"])
        self.assertFalse(running)
        self.assertEqual(streak, 0)

    def test_force_close_releases_on_first_cycle(self):
        self.args.force_close = True
        running, streak = self.run_cycle(power(True))
        self.assertEqual(self.seen, ["release"])
        self.assertFalse(running)
        self.assertEqual(streak, 0)

    def test_interactive_answer_does_not_release_twice(self):
        # Decision for another class: unknown for the lease, counted like a
        # normal refusal — waits once, releases on the second.
        running, streak = self.run_cycle(power(True, "interactive"))
        self.assertEqual(self.seen, [])
        self.assertFalse(running)
        self.assertEqual(streak, 1)

    def test_a_allowed_cycle_offers_the_share_to_the_tailnet(self):
        self.args.share = True
        original = omarchy_lease.offer_share
        omarchy_lease.offer_share = lambda a: self.seen.append("share")
        self.addCleanup(setattr, omarchy_lease, "offer_share", original)
        running, streak = self.run_cycle(power(True))
        self.assertEqual(self.seen, ["acquire", "tunnel", "share"])
        self.assertTrue(running)
        self.assertEqual(streak, 0)

    def test_a_dead_tunnel_closes_the_lease(self):
        # model up but :11435 answering nothing would be a lying open lease
        omarchy_lease.fetch_power = lambda url, timeout=10.0: power(True)
        omarchy_lease.acquire = lambda a: self.seen.append("acquire") or True
        omarchy_lease.release = lambda a: self.seen.append("release")
        omarchy_lease.tunnel_up = lambda a: self.seen.append("tunnel") or False
        running, streak = omarchy_lease.one_cycle(self.args, 0)
        self.assertEqual(self.seen, ["acquire", "tunnel", "release"])
        self.assertFalse(running)

    def test_without_the_flag_offer_share_stays_silent(self):
        # no stubs on offer_share itself: the real function must decide that
        # a missing --share flag is none of its business (OfferShareTest
        # checks the same thing with the engine faked).
        running, _streak = self.run_cycle(power(True))
        self.assertEqual(self.seen, ["acquire", "tunnel"])
        self.assertTrue(running)


class OfferShareTest(unittest.TestCase):
    """omarchy's own distribution: once the model runs, `models share` it."""

    class Result:
        def __init__(self, returncode, stderr=""):
            self.returncode = returncode
            self.stderr = stderr

    def args(self, share):
        class Args:
            pass
        args = Args()
        args.share = share
        args.recipe = "qwen3-4b-llamacpp"
        return args

    def record_engine(self, result):
        calls = []
        def fake(args, *tail, **kwargs):
            calls.append(tail)
            return result
        original = omarchy_lease.engine_cmd
        omarchy_lease.engine_cmd = fake
        self.addCleanup(setattr, omarchy_lease, "engine_cmd", original)
        return calls

    def test_the_share_runs_once_per_session(self):
        calls = self.record_engine(self.Result(0))
        args = self.args(True)
        omarchy_lease.offer_share(args)
        omarchy_lease.offer_share(args)          # second poll in the same session
        self.assertEqual(calls, [("share", "qwen3-4b-llamacpp")])

    def test_without_the_flag_nothing_is_offered(self):
        calls = self.record_engine(self.Result(0))
        omarchy_lease.offer_share(self.args(False))
        self.assertEqual(calls, [])

    def test_a_missing_tailnet_is_a_log_line_not_a_failed_acquire(self):
        self.record_engine(self.Result(1, "tailscaled is not running"))
        omarchy_lease.offer_share(self.args(True))   # must not raise


if __name__ == "__main__":
    unittest.main()


class UseShapeTest(unittest.TestCase):
    """The engine takes `use TARGET [kind]` where the kind is only valid
    for the target "best" (error: "A kind goes with best"). A recipe is
    set up bare, without a kind — this regression keeps the line honest."""

    def test_use_sets_up_a_recipe_without_a_kind(self):
        class Args:
            recipe = "qwen3-4b-llamacpp"
            model_wait_s = 0.0
            ssh_id = "/x/id"
            ssh_port = 2202
            ssh_user = "operator"
            ssh_host = "127.0.0.1"
        args = Args()
        calls = []

        def fake_engine(a, *tail, **kw):
            calls.append(tail)
            class Result:
                returncode = 0
                stderr = ""
            return Result()

        for name, fake in (("qemu_pids", lambda: [4242]),
                           ("vm_reachable", lambda *a, **k: True),
                           ("engine_status", lambda a, recipe: None),
                           ("swap_free_mib", lambda: 4096),
                           ("engine_cmd", fake_engine)):
            original = getattr(omarchy_lease, name)
            setattr(omarchy_lease, name, fake)
            self.addCleanup(setattr, omarchy_lease, name, original)

        self.assertFalse(omarchy_lease.acquire(args))   # waits 0s, not running
        self.assertIn(("use", "qwen3-4b-llamacpp", "--detach"), calls)
        for tail in calls:
            self.assertNotIn("text", tail)


class SwapGuardTest(unittest.TestCase):
    """Reclaimable lies when swap is full: boot needs free swap, and an
    open lease on a drowning host gives the guest back (0.5 tok/s measured
    2026-12-01 through a healthy guest whose pages sat in used swap)."""

    def test_swap_usage_parses_like_sysctl_prints(self):
        line = ("total = 7168.00M  used = 6376.62M  free = 791.38M  "
                "(encrypted)")
        self.assertEqual(omarchy_lease.swap_free_mib(line), 791)

    def test_unmeasurable_swap_is_no_veto(self):
        self.assertIsNone(omarchy_lease.swap_free_mib("garbage"))
        self.assertIsNone(omarchy_lease.swap_free_mib(""))

    def setUp(self):
        self.seen = []
        for name, fake in (("qemu_pids", lambda: []),
                           ("host_reclaimable_mib", lambda: 4096),
                           ("boot_vm", lambda a: self.seen.append("boot") or True),
                           ("release", lambda a: self.seen.append("release"))):
            original = getattr(omarchy_lease, name)
            setattr(omarchy_lease, name, fake)
            self.addCleanup(setattr, omarchy_lease, name, original)

    def args(self):
        class Args:
            vm_mem = "13G"
            vm_script = "/x"
            recipe = "qwen3-4b-llamacpp"
            model_wait_s = 600.0
            ssh_id = "/x/id"
            ssh_port = 2202
            ssh_user = "operator"
            ssh_host = "127.0.0.1"
        return Args()

    def test_boot_is_refused_on_a_thrashing_host(self):
        original = omarchy_lease.swap_free_mib
        omarchy_lease.swap_free_mib = lambda: 900   # < boot 1024, > keep 512
        self.addCleanup(setattr, omarchy_lease, "swap_free_mib", original)
        self.assertFalse(omarchy_lease.acquire(self.args()))
        self.assertEqual(self.seen, [])   # no boot, no release: just refused

    def test_an_open_lease_is_given_back_below_the_keep_line(self):
        original = omarchy_lease.swap_free_mib
        omarchy_lease.swap_free_mib = lambda: 300   # < keep 512
        self.addCleanup(setattr, omarchy_lease, "swap_free_mib", original)
        self.assertFalse(omarchy_lease.acquire(self.args()))
        self.assertEqual(self.seen, ["release"])

    def test_a_healthy_host_boots_as_before(self):
        original = omarchy_lease.swap_free_mib
        omarchy_lease.swap_free_mib = lambda: 4096
        reachable = omarchy_lease.vm_reachable
        omarchy_lease.vm_reachable = lambda *a, **k: True
        status = omarchy_lease.engine_status
        omarchy_lease.engine_status = lambda a, r: {"unit": "active",
                                                    "sub_state": "running"}
        self.addCleanup(setattr, omarchy_lease, "swap_free_mib", original)
        self.addCleanup(setattr, omarchy_lease, "vm_reachable", reachable)
        self.addCleanup(setattr, omarchy_lease, "engine_status", status)
        self.assertTrue(omarchy_lease.acquire(self.args()))
        self.assertEqual(self.seen, ["boot"])


class TunnelTest(unittest.TestCase):
    """The lease owns the port-forward while it is open — and only its own:
    a foreign listener stays untouched, a lease-owned pid comes down."""

    def test_argv_forwards_the_channel_port(self):
        argv = omarchy_lease.tunnel_argv("/x/id", 2202, "operator", "127.0.0.1")
        self.assertIn("-N", argv)
        self.assertIn("127.0.0.1:11435:127.0.0.1:11435", argv)
        self.assertIn("operator@127.0.0.1", argv)
        self.assertNotIn("true", argv)  # no remote command: -N only

    def test_an_existing_listener_is_left_alone(self):
        calls = []
        listening = omarchy_lease.port_listening
        popen = omarchy_lease.subprocess.Popen
        omarchy_lease.port_listening = lambda *a, **k: True
        omarchy_lease.subprocess.Popen = lambda *a, **k: calls.append(a)
        self.addCleanup(setattr, omarchy_lease, "port_listening", listening)
        self.addCleanup(setattr, omarchy_lease, "subprocess.Popen", popen)

        class Args:
            ssh_id = "/x/id"; ssh_port = 2202; ssh_user = "operator"
            ssh_host = "127.0.0.1"; tunnel_port = 11435
        self.assertTrue(omarchy_lease.tunnel_up(Args()))
        self.assertEqual(calls, [])   # nothing spawned beside one forward

    def test_down_kills_the_pid_from_the_pidfile(self):
        import tempfile
        handle, path = tempfile.mkstemp()
        os.write(handle, b"999999\n"); os.close(handle)
        original_file = omarchy_lease.TUNNEL_PIDFILE
        alive = omarchy_lease._pid_alive
        original_kill = os.kill
        killed = []

        def fake_kill(pid, sig):
            killed.append(pid)

        omarchy_lease.TUNNEL_PIDFILE = path
        omarchy_lease._pid_alive = lambda pid: True
        os.kill = fake_kill
        self.addCleanup(setattr, omarchy_lease, "TUNNEL_PIDFILE", original_file)
        self.addCleanup(setattr, omarchy_lease, "_pid_alive", alive)
        self.addCleanup(setattr, os, "kill", original_kill)
        self.assertTrue(omarchy_lease.tunnel_down())
        self.assertEqual(killed, [999999])
        self.assertFalse(os.path.exists(path))


class BootRefusalTest(unittest.TestCase):
    """A boot script that says no (launchd PATH without homebrew taught
    this the hard way) is one honest log line, not a service crash."""

    def test_refused_script_is_false_not_exception(self):
        class Result:
            returncode = 1
            stderr = "omarchy-vm: FEHLER \u2014 qemu-system-aarch64 nicht gefunden"
        original = omarchy_lease.subprocess.run
        omarchy_lease.subprocess.run = lambda *a, **k: Result()
        self.addCleanup(setattr, omarchy_lease.subprocess, "run", original)

        class Args:
            vm_mem = "13G"; vm_script = "/x/omarchy-vm.sh"
            ssh_id = "/x/id"; ssh_port = 2202; ssh_user = "operator"
            ssh_host = "127.0.0.1"
        with contextlib.redirect_stdout(io.StringIO()) as out:
            self.assertFalse(omarchy_lease.boot_vm(Args()))
        self.assertIn("boot script refused", out.getvalue())
        self.assertIn("nicht gefunden", out.getvalue())


class HostHeadroomTest(unittest.TestCase):
    def test_reclaimable_is_measurable_on_macos(self):
        import shutil
        if not shutil.which("vm_stat"):
            self.skipTest("vm_stat is macOS-only")
        value = omarchy_lease.host_reclaimable_mib()
        self.assertIsNotNone(value)
        self.assertGreater(value, 0)
        self.assertLess(value, 512 * 1024)  # sanity: a Mac, not a potato
