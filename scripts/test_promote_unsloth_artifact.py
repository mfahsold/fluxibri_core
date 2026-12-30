import hashlib
import json
from pathlib import Path
import shlex
import tempfile
import unittest

import promote_unsloth_artifact as promote


class FakeRunner:
    def __init__(self, files=None, *, fail=None):
        self.files = dict(files or {})
        self.calls = []
        self.fail = set(fail or ())

    def _stat(self, path):
        data = self.files[path]
        return "%d\n%s  %s\n" % (len(data), hashlib.sha256(data).hexdigest(), path)

    def _check_fail(self, command):
        if any(marker in command for marker in self.fail):
            return type("Result", (), {"returncode": 1, "stdout": b"", "stderr": b"failed"})()
        return None

    def __call__(self, host, command, *, stdin_path=None, stdin_bytes=None, timeout=120.0):
        self.calls.append((host, command))
        failed = self._check_fail(command)
        if failed is not None:
            return failed
        if command.startswith("test -f "):
            paths = shlex.split(command[8:].replace("&& test -f ", " "))
            return type("Result", (), {"returncode": 0 if self.files.get(paths[0]) is not None else 1,
                                       "stdout": b"", "stderr": b""})()
        if command.startswith("stat -c %s "):
            path = command.split()[3]
            if path not in self.files:
                return type("Result", (), {"returncode": 1, "stdout": b"", "stderr": b"missing"})()
            return type("Result", (), {"returncode": 0, "stdout": self._stat(path).encode(),
                                       "stderr": b""})()
        if command.startswith("cp -p "):
            _, _, source, target = shlex.split(command)
            if source not in self.files:
                return type("Result", (), {"returncode": 1, "stdout": b"", "stderr": b"missing"})()
            self.files[target] = self.files[source]
            return type("Result", (), {"returncode": 0, "stdout": b"", "stderr": b""})()
        if command.startswith("tee "):
            target = shlex.split(command)[1]
            data = stdin_bytes if stdin_bytes is not None else b""
            self.files[target] = data
            return type("Result", (), {"returncode": 0, "stdout": data, "stderr": b""})()
        if command.startswith("cat > "):
            target = shlex.split(command)[2]
            if stdin_path is None:
                return type("Result", (), {"returncode": 1, "stdout": b"", "stderr": b"no input"})()
            self.files[target] = Path(stdin_path).read_bytes()
            return type("Result", (), {"returncode": 0, "stdout": b"", "stderr": b""})()
        if command.startswith("mv -f "):
            _, _, source, target = shlex.split(command)
            self.files[target] = self.files.pop(source)
            return type("Result", (), {"returncode": 0, "stdout": b"", "stderr": b""})()
        if command.startswith("chmod ") or command.startswith("rm -f "):
            if command.startswith("rm -f "):
                self.files.pop(shlex.split(command)[2], None)
            return type("Result", (), {"returncode": 0, "stdout": b"", "stderr": b""})()
        if command.startswith("cat "):
            target = shlex.split(command)[1]
            if target not in self.files:
                return type("Result", (), {"returncode": 1, "stdout": b"", "stderr": b"missing"})()
            return type("Result", (), {"returncode": 0, "stdout": self.files[target],
                                       "stderr": b""})()
        if command.startswith("systemctl "):
            return type("Result", (), {"returncode": 0, "stdout": b"", "stderr": b""})()
        return type("Result", (), {"returncode": 1, "stdout": b"", "stderr": b"unknown command"})()


def make_artifact(root: Path, content=b"new-model"):
    artifact = root / "artifact"
    (artifact / "gguf").mkdir(parents=True)
    model = artifact / "gguf" / "model-Q8_0.gguf"
    model.write_bytes(content)
    manifest = {
        "schema": 1, "kind": "fluxibri-unsloth-artifact",
        "backend": "unsloth-core-mlx",
        "artifacts": {
            "adapter": {"path": ".", "files": [
                {"name": "adapters.safetensors", "bytes": 1, "sha256": "a" * 64}]},
            "gguf": {"path": "gguf", "method": "q8_0", "files": [{
                "name": "gguf/model-Q8_0.gguf", "bytes": len(content),
                "sha256": hashlib.sha256(content).hexdigest(),
            }]},
        },
    }
    (artifact / "artifact.json").write_text(json.dumps(manifest), encoding="utf-8")
    return artifact, model, manifest


class PromotionScriptTest(unittest.TestCase):
    def test_target_profiles_expose_known_gguf_targets(self):
        profiles = promote.load_profiles()
        rows = promote.target_specs(profiles)
        names = {(row.device, row.name, row.runtime) for row in rows}
        self.assertIn(("jetson", "qwen3.5-4b", "llama-cpp"), names)
        self.assertIn(("t14s", "qwen3.5-4b", "llama-cpp"), names)
        target = promote.resolve_target(
            "t14s:qwen3.5-4b", profiles, {"t14s": "user@example"})
        self.assertEqual(target.service, "fluxibri-worker@npu.service")
        self.assertEqual(target.scope, "user")
        self.assertIn("$HOME", target.path)
        with self.assertRaises(promote.PromotionError):
            promote.resolve_target("missing", profiles, {})

    def test_cli_lists_targets_and_verifies_without_remote_host(self):
        import contextlib
        import io
        stdout = io.StringIO()
        with contextlib.redirect_stdout(stdout):
            self.assertEqual(promote.main(["--list-targets"]), 0)
        listed = json.loads(stdout.getvalue())
        names = {row["target"] for row in listed}
        self.assertIn("jetson:qwen3.5-4b", names)
        self.assertNotIn("cess", "".join(row["target"] for row in listed))
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            artifact, _, _ = make_artifact(root)
            stdout = io.StringIO()
            with contextlib.redirect_stdout(stdout):
                code = promote.main([
                    "--artifact", str(artifact), "--target", "jetson:qwen3.5-4b",
                    "--verify-only", "--record-dir", str(root / "records"),
                ])
            self.assertEqual(code, 0)
            result = json.loads(stdout.getvalue())
            self.assertEqual(result["code"], "local_verified")

    def test_shell_path_expands_home_safely(self):
        self.assertEqual(promote._shell_path("/opt/model.gguf"), "/opt/model.gguf")
        self.assertTrue(promote._shell_path("$HOME/models/a b.gguf").startswith("$HOME/"))
        self.assertIn("'models/a b.gguf'", promote._shell_path("$HOME/models/a b.gguf"))

    def test_verify_only_checks_local_hash_and_refuses_mismatch(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            artifact, model, _ = make_artifact(root)
            target = promote.Target("lab", "model", "llama.cpp", "/models/model.gguf",
                                    "model.service", "user", False, "host")
            result = promote.promote(
                artifact=artifact, target=target, verify_only=True,
                record_dir=root / "records")
            self.assertEqual(result["status"], "ok")
            self.assertEqual(result["code"], "local_verified")
            model.write_bytes(b"tampered")
            refused = promote.promote(
                artifact=artifact, target=target, verify_only=True,
                record_dir=root / "records")
            self.assertEqual(refused["status"], "refused")
            self.assertEqual(refused["code"], "hash_mismatch")

    def test_promotion_backs_up_and_verifies_remote_then_rolls_back(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            artifact, model, manifest = make_artifact(root)
            remote = "/models/model.gguf"
            runner = FakeRunner({remote: b"old-model"})
            target = promote.Target("lab", "model", "llama.cpp", remote,
                                    "model.service", "user", False, "host")
            result = promote.promote(
                artifact=artifact, target=target, confirm=True, restart=True,
                record_dir=root / "records", runner=runner)
            self.assertEqual(result["status"], "ok", result)
            self.assertTrue(result["backup"])
            self.assertEqual(runner.files[remote], b"new-model")
            self.assertEqual(runner.files[remote + ".fluxibri-previous"], b"old-model")
            sidecar = json.loads(runner.files[remote + ".fluxibri-previous.json"])
            self.assertEqual(sidecar["bytes"], len(b"old-model"))
            self.assertEqual(sidecar["sha256"],
                             hashlib.sha256(b"old-model").hexdigest())
            self.assertTrue(any("systemctl --user restart model.service" in command
                                for _, command in runner.calls))
            promote._record(root / "records", result)
            records = (root / "records" / "promotions.jsonl").read_text(encoding="utf-8")
            self.assertIn("promoted", records)
            self.assertNotIn("new-model", records)

            rollback = promote._remote_rollback(
                target, runner, restart=True, confirm=True)
            self.assertEqual(rollback["code"], "rolled_back")
            self.assertEqual(runner.files[remote], b"old-model")
            tampered = FakeRunner({**runner.files,
                                   remote + ".fluxibri-previous.json": b'{"bytes": 1, "sha256": "bad"}'})
            refused = promote._remote_rollback(
                target, tampered, restart=False, confirm=True)
            self.assertEqual(refused["code"], "refuse_backup_mismatch")

    def test_refusals_do_not_touch_remote_without_confirm_or_backup(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            artifact, _, _ = make_artifact(root)
            remote = "/models/model.gguf"
            target = promote.Target("lab", "model", "llama.cpp", remote,
                                    "model.service", "user", False, "host")
            runner = FakeRunner({remote: b"old"})
            unconfirmed = promote.promote(
                artifact=artifact, target=target, record_dir=root / "records", runner=runner)
            self.assertEqual(unconfirmed["code"], "refuse_unconfirmed")
            self.assertEqual(runner.calls, [])
            broken_backup = FakeRunner({remote: b"old"}, fail={"cp -p"})
            refused = promote.promote(
                artifact=artifact, target=target, confirm=True,
                record_dir=root / "records", runner=broken_backup)
            self.assertEqual(refused["code"], "refuse_backup_failed")
            self.assertEqual(broken_backup.files[remote], b"old")

    def test_qualification_failure_rolls_back_previous_model(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            artifact, _, _ = make_artifact(root)
            remote = "/models/model.gguf"
            runner = FakeRunner({remote: b"old-model"})
            target = promote.Target("lab", "model", "llama.cpp", remote,
                                    "model.service", "user", False, "host")

            def fail_qualification(*_args):
                raise promote.PromotionError("contract mismatch")

            result = promote.promote(
                artifact=artifact, target=target, confirm=True, restart=True,
                qualify_base="http://127.0.0.1:1", qualify_model="model",
                record_dir=root / "records", runner=runner,
                qualify_fn=fail_qualification)
            self.assertEqual(result["status"], "rolled_back")
            self.assertEqual(result["code"], "qualification_failed")
            self.assertEqual(runner.files[remote], b"old-model")

    def test_canonical_llama_cpp_target_and_failed_rollback_status(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            artifact, _, _ = make_artifact(root)
            remote = "/models/model.gguf"
            runner = FakeRunner({remote: b"old-model"})
            target = promote.Target("lab", "model", "llama-cpp", remote,
                                    "model.service", "user", False, "host")
            result = promote.promote(
                artifact=artifact, target=target, confirm=True, restart=False,
                record_dir=root / "records", runner=runner)
            self.assertEqual(result["status"], "ok", result)

            # If rollback fails after qualification failure, status must be "failed", not "rolled_back".
            def fail_qualify(*_args):
                raise promote.PromotionError("contract mismatch")

            broken_rollback_runner = FakeRunner({remote: b"old-model"})

            def flaky_runner(host, command, **kwargs):
                if ".fluxibri-previous.json" in command and command.startswith("cat "):
                    import subprocess
                    return subprocess.CompletedProcess([], 0, stdout=b'{"bytes": 999, "sha256": "bad"}', stderr=b"")
                return broken_rollback_runner(host, command, **kwargs)

            outcome = promote.promote(
                artifact=artifact, target=target, confirm=True, restart=False,
                qualify_base="http://127.0.0.1:1", qualify_model="model",
                record_dir=root / "records", runner=flaky_runner,
                qualify_fn=fail_qualify)
            self.assertEqual(outcome["status"], "failed")
            self.assertEqual(outcome["code"], "qualification_failed")
            self.assertEqual(outcome["rollback"]["status"], "refused")

    def test_cli_rollback_does_not_require_artifact(self):
        import contextlib
        import io
        stdout = io.StringIO()
        with contextlib.redirect_stdout(stdout):
            code = promote.main(["--rollback", "--target", "jetson:qwen3.5-4b"])
        self.assertEqual(code, 2)
        payload = json.loads(stdout.getvalue())
        self.assertEqual(payload["status"], "refused")
        self.assertEqual(payload["code"], "refuse_unconfirmed")


if __name__ == "__main__":
    unittest.main()
