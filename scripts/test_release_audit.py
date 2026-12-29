"""Release-audit tests with an injected SSH runner; no host is contacted."""

import contextlib
import io
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import release_audit
import reconcile_release


ROOT = Path(__file__).resolve().parents[1]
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


@unittest.skipUnless(shutil.which("git") and (ROOT / ".git").exists(),
                     "install readiness archives a Git checkout")
class InstallReadinessTest(unittest.TestCase):
    def test_only_a_successful_probe_stamps_the_checkout(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            ssh = root / "ssh"
            ssh.write_text(
                "#!/bin/sh\n"
                'for command; do :; done\n'
                'case "$command" in\n'
                "  'mktemp '*) echo /tmp/fluxibri-bundle.fixture ;;\n"
                "  'cat >'*) cat >/dev/null ;;\n"
                '  "timeout 90s "*) exit "$PROBE_STATUS" ;;\n'
                '  *deployed_at=*) touch "$DEPLOYED" ;;\n'
                "esac\n", encoding="utf-8")
            ssh.chmod(0o755)
            deployed = root / "stamped"
            for probe_status in ("1", "0"):
                with self.subTest(probe_status=probe_status):
                    result = subprocess.run(
                        ["bash", str(ROOT / "scripts/install_remote.sh"), "--device", "pi-worker",
                         "--host", "user@fixture.invalid", "--allow-dirty"],
                        env=dict(os.environ, PATH=str(root) + os.pathsep + os.environ["PATH"],
                                 PROBE_STATUS=probe_status, DEPLOYED=str(deployed)),
                        capture_output=True, text=True, timeout=15)
                    self.assertEqual(result.returncode, int(probe_status), result.stderr)
                    self.assertEqual(deployed.exists(), probe_status == "0")


class T14sDeploymentTest(unittest.TestCase):
    def test_declarative_worker_profiles_replace_retired_service_units(self):
        import json
        import worker_profile as wp

        t14s_dir = ROOT / "deploy" / "hosts" / "t14s"
        for retired in (
            "fluxibri-lfm3.service",
            "fluxibri-npu-8b.service",
            "fluxibri-qwen4.service",
            "fluxibri-dust.service",
            "workers/lfm3.json",
            "workers/npu-8b.json",
            "workers/qwen4.json",
            "workers/dust.json",
        ):
            self.assertFalse((t14s_dir / retired).exists(), f"{retired} should be retired")

        install = json.loads((t14s_dir / "install.json").read_text(encoding="utf-8"))
        self.assertNotIn("npu_env_flags", install)
        self.assertNotIn("worker_channels", install)
        self.assertIn(
            "deploy/templates/fluxibri-worker@.service:fluxibri-worker@.service",
            install["units"],
        )
        self.assertEqual(install["worker_profiles_dir"], "deploy/hosts/t14s/workers")
        self.assertEqual(sorted(install["worker_instances"]), ["3d", "cpu", "npu"])
        self.assertEqual(
            install["retired_units"],
            [
                "fluxibri-worker@lfm3.service",
                "fluxibri-worker@npu-8b.service",
                "fluxibri-worker@qwen4.service",
                "fluxibri-worker@dust.service",
            ],
        )

        workers_dir = ROOT / install["worker_profiles_dir"]
        profiles = {
            inst: wp.load_profile(workers_dir / f"{inst}.json")
            for inst in install["worker_instances"]
        }
        self.assertEqual(wp.find_port_collisions(list(profiles.values())), [])
        for inst, prof in profiles.items():
            self.assertEqual(prof["runtime"], "llama-cpp", inst)

        npu = profiles["npu"]
        npu_argv = wp.build_proxy_argv(npu)
        self.assertEqual(npu["port"], 8087)
        self.assertEqual(npu["backend_port"], 18087)
        self.assertEqual(npu["alias"], "qwen3.5-4b")
        self.assertEqual(npu["env"]["GGML_HEXAGON_DEVICES"], "3")
        self.assertIn("--device", npu_argv)
        self.assertIn("HTP0,HTP1,HTP2", npu_argv)
        self.assertTrue(npu["proxy_bin"].endswith("fluxibri-on-demand"))
        self.assertTrue(npu["model"].endswith("Qwen3.5-4B-Q4_0.gguf"))

        cpu = profiles["cpu"]
        self.assertEqual(cpu["port"], 8089)
        self.assertEqual(cpu["backend_port"], 18089)
        self.assertEqual(cpu["alias"], "qwen4-35b-a3b")

        model3d = profiles["3d"]
        self.assertEqual(model3d["port"], 8096)
        self.assertEqual(model3d["backend_port"], 18096)
        self.assertEqual(model3d["alias"], "dust-research-v1-9b")
        self.assertEqual(model3d["runtime"], "llama-cpp")

        # Path checks fail closed (exit 78 via fluxibri-worker@.service) when binary or model is missing.
        with tempfile.TemporaryDirectory() as work:
            proxy = Path(work) / "fluxibri-on-demand"
            binary = Path(work) / "llama-server"
            model = Path(work) / "Qwen3.5-4B-Q4_0.gguf"
            proxy.write_text("#!/bin/sh\n", encoding="utf-8")
            proxy.chmod(0o755)
            sample = dict(npu, proxy_bin=str(proxy), backend_bin=str(binary), model=str(model))
            with self.assertRaises(wp.ProfileError):
                wp.check_runtime_paths(sample)
            binary.write_text("#!/bin/sh\n", encoding="utf-8")
            binary.chmod(0o755)
            with self.assertRaises(wp.ProfileError):
                wp.check_runtime_paths(sample)
            model.write_bytes(b"GGUF")
            wp.check_runtime_paths(sample)

        template = (ROOT / "deploy" / "templates" / "fluxibri-worker@.service").read_text(encoding="utf-8")
        self.assertIn("RestartPreventExitStatus=78", template)

    @unittest.skipUnless(shutil.which("make") and shutil.which("bash"), "worker build needs Make and Bash")
    def test_make_and_shell_pass_linux_build_arguments_to_upstream(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            scripts = root / "scripts"
            scripts.mkdir()
            entry = scripts / "build_hexagon.sh"
            shutil.copyfile(ROOT / "scripts/build_hexagon.sh", entry)
            shutil.copyfile(ROOT / "Makefile", root / "Makefile")
            llama = root / "llama.cpp"
            (llama / ".git").mkdir(parents=True)
            upstream = llama / "scripts/snapdragon/build.py"
            upstream.parent.mkdir(parents=True)
            toolbin = root / "tools"
            toolbin.mkdir()
            for path, body in (
                    (upstream, 'printf "arg:%s\\n" "$@"'),
                    (toolbin / "docker", 'case "$1" in context) echo colima ;; info) echo 1.0 ;; *) exit 99 ;; esac'),
                    (toolbin / "colima", '[ "$1" = list ] && echo "default Running"')):
                path.write_text("#!/bin/sh\n" + body + "\n", encoding="utf-8")
                path.chmod(0o755)
            env = {"HOME": str(root), "LLAMA_DIR": str(llama),
                   "PATH": str(toolbin) + os.pathsep + os.defpath}
            for args, forwarded in (
                    (["make", "build-hexagon", "HOST=test@fixture.invalid", "PUSH=0"], ["--target", "linux"]),
                    (["make", "build-hexagon", "HOST=test@fixture.invalid"], ["--target", "lnx:test@fixture.invalid", "--push"]),
                    (["bash", str(entry), "--", "--hex-only"], ["--target", "linux", "--hex-only"])):
                with self.subTest(args=args):
                    output = subprocess.check_output(args, cwd=root, env=env, text=True, timeout=8)
                    self.assertEqual([line.removeprefix("arg:") for line in output.splitlines()
                                      if line.startswith("arg:")], forwarded)

            upstream.write_text("#!/bin/sh\necho 'fixture build failed' >&2\nexit 23\n", encoding="utf-8")
            failed = subprocess.run(["bash", str(entry)], cwd=root, env=env,
                                    capture_output=True, text=True, timeout=8)
            self.assertEqual(failed.returncode, 23)
            self.assertIn("build.py exit=23, tee exit=0", failed.stdout)
            self.assertTrue(any("fixture build failed" in path.read_text(encoding="utf-8")
                                for path in (root / ".run").glob("*.log")))

            upstream.write_text("#!/bin/sh\necho 'fixture build finished'\n", encoding="utf-8")
            tee = toolbin / "tee"
            tee.write_text("#!/bin/sh\ncat >/dev/null\nexit 74\n", encoding="utf-8")
            tee.chmod(0o755)
            failed = subprocess.run(["bash", str(entry)], cwd=root, env=env,
                                    capture_output=True, text=True, timeout=8)
            self.assertEqual(failed.returncode, 74)
            self.assertIn("build.py exit=0, tee exit=74", failed.stdout)


@unittest.skipUnless(shutil.which("git"), "release plans require Git")
class ReconcileTest(unittest.TestCase):
    def test_only_unchanged_files_from_the_previous_tree_are_removed(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            source, installed = root / "repo", root / "installed"
            source.mkdir()
            installed.mkdir()

            def git(*args):
                return subprocess.check_output(["git", "-C", str(source), *args],
                                               stderr=subprocess.DEVNULL, text=True).strip()

            git("init")
            for name in ("retired.py", "changed.md", "active.py"):
                (source / name).write_bytes(b"tracked\n")
                (installed / name).write_bytes(b"tracked\n")
            git("add", ".")
            git("-c", "user.name=Fluxibri", "-c", "user.email=fluxibri@example.test",
                "commit", "-m", "Register worker files")
            previous = git("rev-parse", "HEAD")
            (installed / "changed.md").write_bytes(b"operator data\n")
            (installed / ".env").write_bytes(b"local\n")
            git("rm", "retired.py", "changed.md")
            git("-c", "user.name=Fluxibri", "-c", "user.email=fluxibri@example.test",
                "commit", "-m", "Retire worker files")

            manifest = reconcile_release.plan(str(source), previous, "HEAD")
            self.assertEqual(reconcile_release.prune(installed, manifest), (1, 1))
            self.assertEqual(reconcile_release.prune(installed, manifest), (0, 1))
            self.assertFalse((installed / "retired.py").exists())
            self.assertEqual((installed / "changed.md").read_bytes(), b"operator data\n")
            self.assertTrue((installed / ".env").is_file())
            self.assertTrue((installed / "active.py").is_file())


if __name__ == "__main__":
    unittest.main()
