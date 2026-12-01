"""Lease decision tests: pure functions only, no network, no subprocess.

Covers the gate→lease contract (allowed/refused/unknown), the engine status
vocabulary (running vs stopped vs missing), and the fail-closed defaults.
The SSH and QEMU wrappers are covered end-to-end by the live proof in
deploy/omarchy/README.md, not here.
"""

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
        argv = omarchy_lease.ssh_argv("/home/x/.fluxibri/id_omarchy", 2202,
                                      "codeai", "127.0.0.1", "true")
        self.assertEqual(argv[0], "ssh")
        self.assertIn("BatchMode=yes", " ".join(argv))
        self.assertIn("codeai@127.0.0.1", argv)
        self.assertEqual(argv[-1], "true")


class OneCycleTest(unittest.TestCase):
    def setUp(self):
        self.seen = []

        class Args:
            force_close = False
            gate_url = "http://127.0.0.1:8091"

        self.args = Args()
        self.original_fetch = omarchy_lease.fetch_power
        self.original_acquire = omarchy_lease.acquire
        self.original_release = omarchy_lease.release

    def tearDown(self):
        omarchy_lease.fetch_power = self.original_fetch
        omarchy_lease.acquire = self.original_acquire
        omarchy_lease.release = self.original_release

    def run_cycle(self, payload):
        omarchy_lease.fetch_power = lambda url, timeout=10.0: payload
        omarchy_lease.acquire = lambda a: self.seen.append("acquire") or True
        omarchy_lease.release = lambda a: self.seen.append("release")
        return omarchy_lease.one_cycle(self.args, 0)

    def test_allowed_acquires(self):
        running, streak = self.run_cycle(power(True))
        self.assertEqual(self.seen, ["acquire"])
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
        self.assertEqual(self.seen, ["acquire", "share"])
        self.assertTrue(running)
        self.assertEqual(streak, 0)

    def test_without_the_flag_offer_share_stays_silent(self):
        # no stubs on offer_share itself: the real function must decide that
        # a missing --share flag is none of its business (OfferShareTest
        # checks the same thing with the engine faked).
        running, _streak = self.run_cycle(power(True))
        self.assertEqual(self.seen, ["acquire"])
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


class HostHeadroomTest(unittest.TestCase):
    def test_reclaimable_is_measurable_on_macos(self):
        import shutil
        if not shutil.which("vm_stat"):
            self.skipTest("vm_stat is macOS-only")
        value = omarchy_lease.host_reclaimable_mib()
        self.assertIsNotNone(value)
        self.assertGreater(value, 0)
        self.assertLess(value, 512 * 1024)  # sanity: a Mac, not a potato
