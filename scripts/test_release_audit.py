"""Release-audit tests with an injected SSH runner; no host is contacted."""

import contextlib
import io
import os
from pathlib import Path
import shlex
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
    def test_hexagon_unit_checks_and_executes_the_configured_path(self):
        unit = (ROOT / "deploy/hosts/t14s/fluxibri-lfm3.service").read_text(encoding="utf-8")
        self.assertIn("EnvironmentFile=-%h/.fluxibri/t14s.env", unit)
        self.assertIn("FLUXIBRI_HEXAGON_BIN=%h/llama.cpp/bin/llama-server", unit)
        self.assertIn("FLUXIBRI_HEXAGON_4B_MODEL=%h/models/qwen3.5-4b-q4_0/Qwen3.5-4B-Q4_0.gguf", unit)
        self.assertNotIn("-npu-server.sh", unit)
        self.assertIn("fluxibri-on-demand", unit)
        self.assertIn("--port 8087", unit)
        self.assertIn("--backend-port 18087", unit)
        self.assertIn("--alias qwen3.5-4b", unit)
        self.assertIn("--device HTP0,HTP1,HTP2", unit)
        self.assertIn("-- ${FLUXIBRI_HEXAGON_BIN}", unit)
        self.assertIn("RestartPreventExitStatus=78", unit)
        pre = next(line.removeprefix("ExecStartPre=") for line in unit.replace("\\\n", " ").splitlines()
                   if line.startswith("ExecStartPre="))
        args = shlex.split(pre)
        args[-1] = args[-1].replace("%%", "%").replace(r"\\n", r"\n")
        with tempfile.TemporaryDirectory() as work:
            binary = Path(work) / "llama-server 10% $local"
            model = Path(work) / "Qwen3.5-4B-Q4_0.gguf"
            env = {
                "FLUXIBRI_HEXAGON_BIN": str(binary),
                "FLUXIBRI_HEXAGON_4B_MODEL": str(model),
                "PATH": os.defpath,
            }
            missing = subprocess.run(args, env=env, text=True, capture_output=True, timeout=3)
            self.assertEqual(missing.returncode, 78)
            self.assertIn(str(binary), missing.stderr)
            self.assertIn("~/.fluxibri/t14s.env", missing.stderr)
            binary.write_text('#!/bin/sh\nprintf "worker started\\n"\n', encoding="utf-8")
            binary.chmod(0o755)
            missing_model = subprocess.run(args, env=env, text=True, capture_output=True, timeout=3)
            self.assertEqual(missing_model.returncode, 78)
            self.assertIn(str(model), missing_model.stderr)
            model.write_bytes(b"GGUF")
            started = subprocess.run(args, env=env, text=True, capture_output=True, timeout=3)
            self.assertEqual(started.returncode, 0)

    def test_second_hexagon_unit_uses_an_on_demand_multi_session_lane(self):
        unit = (ROOT / "deploy/hosts/t14s/fluxibri-npu-8b.service").read_text(encoding="utf-8")
        self.assertIn("EnvironmentFile=-%h/.fluxibri/t14s.env", unit)
        self.assertIn("FLUXIBRI_HEXAGON_BIN=%h/llama.cpp/bin/llama-server", unit)
        self.assertIn("FLUXIBRI_HEXAGON_9B_MODEL=%h/models/qwen3.5-9b-q4_k_m/Qwen3.5-9B-Q4_K_M.gguf", unit)
        self.assertNotIn("-npu-server.sh", unit)
        self.assertIn("fluxibri-on-demand", unit)
        self.assertIn("--port 8098", unit)
        self.assertIn("--backend-port 18098", unit)
        self.assertIn("--idle-seconds 180", unit)
        self.assertIn("--alias qwen3.5-9b", unit)
        self.assertIn("--device HTP0,HTP1,HTP2,HTP3", unit)
        self.assertIn("--reasoning-budget 0", unit)
        self.assertIn("-- ${FLUXIBRI_HEXAGON_BIN}", unit)
        self.assertIn("RestartPreventExitStatus=78", unit)
        profile = (ROOT / "deploy/hosts/t14s/install.json").read_text(encoding="utf-8")
        self.assertIn("fluxibri-npu-8b.service", profile)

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
