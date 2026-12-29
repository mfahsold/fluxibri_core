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
    def test_t14s_restart_drains_retired_and_active_workers_before_restarting_cdsprpcd(self):
        cmds = _run_dry("t14s", "--restart")

        reload_idx = cmds.index("systemctl --user daemon-reload")
        retired_indices = [
            next(
                i
                for i, c in enumerate(cmds)
                if f"systemctl --user stop {old}" in c
                and f"systemctl --user disable {old}" in c
            )
            for old in (
                "fluxibri-worker@lfm3.service",
                "fluxibri-worker@npu-8b.service",
                "fluxibri-worker@qwen4.service",
                "fluxibri-worker@dust.service",
            )
        ]
        stop_workers_cmd = (
            "systemctl --user stop "
            "fluxibri-worker@npu.service "
            "fluxibri-worker@cpu.service "
            "fluxibri-worker@3d.service"
        )
        stop_workers_idx = cmds.index(stop_workers_cmd)
        stop_cdsp_idx = cmds.index("systemctl --user stop fluxibri-cdsprpcd.service")
        start_cdsp_idx = cmds.index(
            "systemctl --user enable --now fluxibri-cdsprpcd.service"
        )
        worker_start_indices = [
            cmds.index(f"systemctl --user enable --now fluxibri-worker@{inst}.service")
            for inst in ("npu", "cpu", "3d")
        ]

        for r_idx in retired_indices:
            self.assertLess(reload_idx, r_idx)
            self.assertLess(r_idx, stop_workers_idx)
        for old_inst in ("lfm3", "npu-8b", "qwen4", "dust"):
            self.assertIn(f"rm -f $HOME/.config/fluxibri/workers/{old_inst}.json", cmds)
        self.assertLess(stop_workers_idx, stop_cdsp_idx)
        self.assertLess(stop_cdsp_idx, start_cdsp_idx)
        for idx in worker_start_indices:
            self.assertLess(start_cdsp_idx, idx)

        # Must never invoke `enable --now ... && restart` on cdsprpcd when draining,
        # because `--now` would trigger Wants= worker starts before `restart` stops it.
        for cmd in cmds:
            self.assertNotIn("systemctl --user restart fluxibri-cdsprpcd.service", cmd)
            self.assertNotIn("enable --now fluxibri-worker@.service", cmd)

    def test_t14s_without_restart_retires_legacy_units_without_stopping_active_ones(self):
        cmds = _run_dry("t14s")

        for cmd in cmds:
            self.assertNotIn("systemctl --user stop fluxibri-cdsprpcd.service", cmd)
            self.assertNotIn("systemctl --user stop fluxibri-worker@npu.service", cmd)
            self.assertNotIn("systemctl --user restart", cmd)

        cdsp_idx = cmds.index("systemctl --user enable --now fluxibri-cdsprpcd.service")
        for old in (
            "fluxibri-worker@lfm3.service",
            "fluxibri-worker@npu-8b.service",
            "fluxibri-worker@qwen4.service",
            "fluxibri-worker@dust.service",
        ):
            retire_idx = next(
                i for i, c in enumerate(cmds) if f"systemctl --user stop {old}" in c
            )
            self.assertLess(retire_idx, cdsp_idx)
        for inst in ("npu", "cpu", "3d"):
            inst_idx = cmds.index(
                f"systemctl --user enable --now fluxibri-worker@{inst}.service"
            )
            self.assertLess(cdsp_idx, inst_idx)

    def test_pi_worker_restart_retires_legacy_tarkh_unit_before_enabling_cpu_service(self):
        cmds = _run_dry("pi-worker", "--restart")

        retire_idx = next(
            i
            for i, c in enumerate(cmds)
            if "systemctl --user stop fluxibri-tarkh-qwen.service" in c
            and "systemctl --user disable fluxibri-tarkh-qwen.service" in c
        )
        rm_idx = cmds.index("rm -f $HOME/.config/systemd/user/fluxibri-tarkh-qwen.service")
        start_idx = cmds.index(
            "systemctl --user enable --now fluxibri-cpu.service "
            "&& systemctl --user restart fluxibri-cpu.service"
        )
        self.assertLess(retire_idx, rm_idx)
        self.assertLess(rm_idx, start_idx)
        # A daemon-reload happens after removing the legacy unit file.
        reload_indices = [i for i, c in enumerate(cmds) if c == "systemctl --user daemon-reload"]
        self.assertTrue(any(rm_idx < i < start_idx for i in reload_indices))

    def test_system_scope_restart_unchanged(self):
        cmds = _run_dry("jetson", "--restart")

        for cmd in cmds:
            self.assertNotIn("systemctl --user", cmd)
        self.assertIn(
            "sudo -n systemctl enable --now llama.service "
            "&& sudo -n systemctl restart llama.service",
            cmds,
        )

    def test_t14s_restart_fails_closed_if_retired_or_active_worker_drain_fails(self):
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
                "  *'systemctl --user stop fluxibri-worker@lfm3.service'*) exit \"${RETIRED_DRAIN_STATUS:-0}\" ;;\n"
                "  'systemctl --user stop fluxibri-worker@'*) exit \"${DRAIN_STATUS:-0}\" ;;\n"
                '  *deployed_at=*) touch "$DEPLOYED" ;;\n'
                "esac\n",
                encoding="utf-8",
            )
            ssh.chmod(0o755)

            # Failure path 1: if stopping a retired legacy NPU worker fails, cdsprpcd is never touched.
            retired_fail_log = root / "retired_fail.log"
            retired_fail_deployed = root / "retired_fail.stamped"
            retired_failed = subprocess.run(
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
                    SSH_LOG=str(retired_fail_log),
                    RETIRED_DRAIN_STATUS="1",
                    DRAIN_STATUS="0",
                    DEPLOYED=str(retired_fail_deployed),
                ),
                capture_output=True,
                text=True,
                timeout=15,
            )
            self.assertNotEqual(retired_failed.returncode, 0)
            self.assertFalse(retired_fail_deployed.exists())
            retired_fail_cmds = retired_fail_log.read_text(encoding="utf-8").splitlines()
            self.assertTrue(
                any("fluxibri-worker@lfm3.service" in c for c in retired_fail_cmds)
            )
            self.assertFalse(
                any(
                    "systemctl --user" in c and "fluxibri-cdsprpcd.service" in c
                    for c in retired_fail_cmds
                )
            )

            # Failure path 2: if draining active workers fails, cdsprpcd is never touched and stamp stays absent.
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
                    RETIRED_DRAIN_STATUS="0",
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
                    c.startswith("systemctl --user stop fluxibri-worker@npu.service")
                    for c in fail_cmds
                )
            )
            self.assertFalse(
                any(
                    "systemctl --user" in c and "fluxibri-cdsprpcd.service" in c
                    for c in fail_cmds
                )
            )

            # Happy path: retired drain -> active drain -> cdsprpcd stop/start -> new workers -> stamp.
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
                    RETIRED_DRAIN_STATUS="0",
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
            retire_lfm3_idx = next(
                i for i, c in enumerate(ok_cmds) if "fluxibri-worker@lfm3.service" in c
            )
            stop_workers_idx = ok_cmds.index(
                "systemctl --user stop "
                "fluxibri-worker@npu.service "
                "fluxibri-worker@cpu.service "
                "fluxibri-worker@3d.service"
            )
            stop_cdsp_idx = ok_cmds.index(
                "systemctl --user stop fluxibri-cdsprpcd.service"
            )
            start_cdsp_idx = ok_cmds.index(
                "systemctl --user enable --now fluxibri-cdsprpcd.service"
            )
            start_npu_idx = ok_cmds.index(
                "systemctl --user enable --now fluxibri-worker@npu.service"
            )
            self.assertLess(retire_lfm3_idx, stop_workers_idx)
            self.assertLess(stop_workers_idx, stop_cdsp_idx)
            self.assertLess(stop_cdsp_idx, start_cdsp_idx)
            self.assertLess(start_cdsp_idx, start_npu_idx)


if __name__ == "__main__":
    unittest.main()
