"""Tests for scripts/install_remote.sh drain ordering and failure semantics."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
INSTALL_SCRIPT = ROOT / "scripts" / "install_remote.sh"
HOST = "user@fixture.invalid"


def _run_dry(device: str, *extra_args: str) -> list[str]:
    result = subprocess.run(
        [
            "bash",
            str(INSTALL_SCRIPT),
            "--device",
            device,
            "--host",
            HOST,
            "--allow-dirty",
            "--dry-run",
            *extra_args,
        ],
        capture_output=True,
        text=True,
        timeout=15,
    )
    if result.returncode != 0:
        raise AssertionError(
            f"install_remote.sh failed ({result.returncode}): {result.stderr}"
        )
    prefix = f"+ ssh {HOST} "
    return [
        line.removeprefix(prefix)
        for line in result.stdout.splitlines()
        if line.startswith(prefix)
    ]


@unittest.skipUnless(
    shutil.which("git") and shutil.which("bash") and (ROOT / ".git").exists(),
    "install_remote.sh tests require git and bash",
)
class InstallRemoteDrainOrderTest(unittest.TestCase):
    def test_t14s_restart_drains_workers_before_restarting_cdsprpcd(self):
        cmds = _run_dry("t14s", "--restart")

        reload_idx = cmds.index("systemctl --user daemon-reload")
        stop_workers_cmd = (
            "systemctl --user stop "
            "fluxibri-worker@lfm3.service "
            "fluxibri-worker@npu-8b.service "
            "fluxibri-worker@qwen4.service "
            "fluxibri-worker@dust.service"
        )
        stop_workers_idx = cmds.index(stop_workers_cmd)
        stop_cdsp_idx = cmds.index("systemctl --user stop fluxibri-cdsprpcd.service")
        start_cdsp_idx = cmds.index(
            "systemctl --user enable --now fluxibri-cdsprpcd.service"
        )
        worker_start_indices = [
            cmds.index(f"systemctl --user enable --now fluxibri-worker@{inst}.service")
            for inst in ("lfm3", "npu-8b", "qwen4", "dust")
        ]

        self.assertLess(reload_idx, stop_workers_idx)
        self.assertLess(stop_workers_idx, stop_cdsp_idx)
        self.assertLess(stop_cdsp_idx, start_cdsp_idx)
        for idx in worker_start_indices:
            self.assertLess(start_cdsp_idx, idx)

        # Must never invoke `enable --now ... && restart` on cdsprpcd when draining,
        # because `--now` would trigger Wants= worker starts before `restart` stops it.
        for cmd in cmds:
            self.assertNotIn("systemctl --user restart fluxibri-cdsprpcd.service", cmd)
            self.assertNotIn("enable --now fluxibri-worker@.service", cmd)

    def test_t14s_without_restart_preserves_enable_now_without_stop(self):
        cmds = _run_dry("t14s")

        for cmd in cmds:
            self.assertNotIn("systemctl --user stop", cmd)
            self.assertNotIn("systemctl --user restart", cmd)

        cdsp_idx = cmds.index("systemctl --user enable --now fluxibri-cdsprpcd.service")
        for inst in ("lfm3", "npu-8b", "qwen4", "dust"):
            inst_idx = cmds.index(
                f"systemctl --user enable --now fluxibri-worker@{inst}.service"
            )
            self.assertLess(cdsp_idx, inst_idx)

    def test_pi_worker_restart_without_worker_instances_unchanged(self):
        cmds = _run_dry("pi-worker", "--restart")

        for cmd in cmds:
            self.assertNotIn("systemctl --user stop", cmd)
        self.assertIn(
            "systemctl --user enable --now fluxibri-tarkh-qwen.service "
            "&& systemctl --user restart fluxibri-tarkh-qwen.service",
            cmds,
        )

    def test_system_scope_restart_unchanged(self):
        cmds = _run_dry("jetson", "--restart")

        for cmd in cmds:
            self.assertNotIn("systemctl --user", cmd)
        self.assertIn(
            "sudo -n systemctl enable --now llama.service "
            "&& sudo -n systemctl restart llama.service",
            cmds,
        )

    def test_t14s_restart_fails_closed_if_worker_drain_fails_and_orders_live_ssh(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            ssh = root / "ssh"
            ssh.write_text(
                "#!/bin/sh\n"
                'for command; do :; done\n'
                'printf "%s\\n" "$command" >> "$SSH_LOG"\n'
                'case "$command" in\n'
                "  'mktemp '*) echo /tmp/fluxibri-bundle.fixture ;;\n"
                "  'cat >'*) cat >/dev/null ;;\n"
                "  'systemctl --user stop fluxibri-worker@'*) exit \"$DRAIN_STATUS\" ;;\n"
                '  *deployed_at=*) touch "$DEPLOYED" ;;\n'
                "esac\n",
                encoding="utf-8",
            )
            ssh.chmod(0o755)

            # Failure path: if draining workers fails, cdsprpcd is never touched and stamp stays absent.
            fail_log = root / "fail.log"
            fail_deployed = root / "fail.stamped"
            failed = subprocess.run(
                [
                    "bash",
                    str(INSTALL_SCRIPT),
                    "--device",
                    "t14s",
                    "--host",
                    HOST,
                    "--allow-dirty",
                    "--restart",
                ],
                env=dict(
                    os.environ,
                    PATH=str(root) + os.pathsep + os.environ["PATH"],
                    FLUXIBRI_SKIP_CROSS_BUILD="1",
                    SSH_LOG=str(fail_log),
                    DRAIN_STATUS="1",
                    DEPLOYED=str(fail_deployed),
                ),
                capture_output=True,
                text=True,
                timeout=15,
            )
            self.assertNotEqual(failed.returncode, 0)
            self.assertFalse(fail_deployed.exists())
            fail_cmds = fail_log.read_text(encoding="utf-8").splitlines()
            self.assertTrue(
                any(
                    c.startswith("systemctl --user stop fluxibri-worker@lfm3.service")
                    for c in fail_cmds
                )
            )
            self.assertFalse(
                any(
                    "systemctl --user" in c and "fluxibri-cdsprpcd.service" in c
                    for c in fail_cmds
                )
            )

            # Happy path: drain completes, then cdsprpcd stops/starts, then workers start, then stamp writes.
            ok_log = root / "ok.log"
            ok_deployed = root / "ok.stamped"
            ok = subprocess.run(
                [
                    "bash",
                    str(INSTALL_SCRIPT),
                    "--device",
                    "t14s",
                    "--host",
                    HOST,
                    "--allow-dirty",
                    "--restart",
                ],
                env=dict(
                    os.environ,
                    PATH=str(root) + os.pathsep + os.environ["PATH"],
                    FLUXIBRI_SKIP_CROSS_BUILD="1",
                    SSH_LOG=str(ok_log),
                    DRAIN_STATUS="0",
                    DEPLOYED=str(ok_deployed),
                ),
                capture_output=True,
                text=True,
                timeout=15,
            )
            self.assertEqual(ok.returncode, 0, ok.stderr)
            self.assertTrue(ok_deployed.exists())
            ok_cmds = ok_log.read_text(encoding="utf-8").splitlines()
            stop_workers_idx = ok_cmds.index(
                "systemctl --user stop "
                "fluxibri-worker@lfm3.service "
                "fluxibri-worker@npu-8b.service "
                "fluxibri-worker@qwen4.service "
                "fluxibri-worker@dust.service"
            )
            stop_cdsp_idx = ok_cmds.index(
                "systemctl --user stop fluxibri-cdsprpcd.service"
            )
            start_cdsp_idx = ok_cmds.index(
                "systemctl --user enable --now fluxibri-cdsprpcd.service"
            )
            start_lfm3_idx = ok_cmds.index(
                "systemctl --user enable --now fluxibri-worker@lfm3.service"
            )
            self.assertLess(stop_workers_idx, stop_cdsp_idx)
            self.assertLess(stop_cdsp_idx, start_cdsp_idx)
            self.assertLess(start_cdsp_idx, start_lfm3_idx)


if __name__ == "__main__":
    unittest.main()
