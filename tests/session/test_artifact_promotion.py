import unittest

from fluxibri import artifact_promotion as promotion


def sha(char):
    return char * 64


def sample_manifest(*, adapter=None, gguf=None, backend="unsloth-core-mlx"):
    artifacts = {"adapter": {"path": ".", "files": adapter or [
        {"name": "adapters.safetensors", "bytes": 10, "sha256": sha("a")},
        {"name": "adapter_config.json", "bytes": 5, "sha256": sha("b")},
    ]}}
    if gguf is not None:
        artifacts["gguf"] = {"path": "gguf", "method": "q8_0", "files": gguf}
    return {"schema": 1, "kind": promotion.KIND, "backend": backend,
            "artifacts": artifacts}


class ArtifactPromotionPolicyTest(unittest.TestCase):
    def test_manifest_validation_rejects_unsafe_or_broken_entries(self):
        self.assertEqual(promotion.validate_manifest(sample_manifest()), [])
        cases = [
            {"schema": 1, "kind": promotion.KIND, "backend": "x", "artifacts": {
                "adapter": {"files": [{"name": "../escape", "bytes": 1, "sha256": sha("a")}]}}},
            {"schema": 1, "kind": promotion.KIND, "backend": "x", "artifacts": {
                "adapter": {"files": [{"name": "a", "bytes": 1, "sha256": "short"}]}}},
            {"schema": 2, "kind": promotion.KIND, "backend": "x", "artifacts": {
                "adapter": {"files": []}}},
            {"schema": 1, "kind": "other", "backend": "x", "artifacts": {
                "adapter": {"files": []}}},
            "not a dict",
        ]
        for manifest in cases:
            with self.subTest(manifest=manifest):
                self.assertTrue(promotion.validate_manifest(manifest))

    def test_select_artifact_for_llama_cpp_requires_unambiguous_gguf(self):
        gguf = [{"name": "gguf/model-Q8_0.gguf", "bytes": 20, "sha256": sha("c")},
                {"name": "gguf/model-Q4_K_M.gguf", "bytes": 10, "sha256": sha("d")}]
        manifest = sample_manifest(gguf=gguf)
        ambiguous = promotion.select_artifact(manifest, "llama.cpp")
        self.assertEqual(ambiguous["code"], "artifact_ambiguous")
        chosen = promotion.select_artifact(manifest, "llama.cpp", "model-Q4_K_M.gguf")
        self.assertEqual(chosen["status"], "ok")
        self.assertEqual(chosen["primary"], "gguf/model-Q4_K_M.gguf")
        self.assertEqual(promotion.select_artifact(manifest, "llama.cpp", "missing.gguf")["code"],
                         "artifact_not_found")
        self.assertEqual(promotion.select_artifact(sample_manifest(), "llama.cpp")["code"],
                         "no_gguf_artifact")
        # A torch-trained manifest can still export a valid llama.cpp GGUF.
        other = sample_manifest(gguf=gguf[:1], backend="unsloth-core-torch")
        self.assertEqual(promotion.select_artifact(other, "llama.cpp")["status"], "ok")

    def test_normalize_runtime_maps_canonical_and_legacy_spellings(self):
        self.assertEqual(promotion.CANONICAL_RUNTIMES, ("llama-cpp", "unsloth-mlx", "tarkh"))
        for raw, expected in (
            ("llama-cpp", "llama-cpp"),
            ("llama.cpp", "llama-cpp"),
            ("dust", "llama-cpp"),
            ("unsloth-mlx", "unsloth-mlx"),
            ("unsloth-core-mlx", "unsloth-mlx"),
            ("tarkh", "tarkh"),
            ("vllm", ""),
            ("", ""),
            (None, ""),
        ):
            with self.subTest(raw=raw):
                self.assertEqual(promotion.normalize_runtime(raw), expected)

    def test_select_artifact_accepts_canonical_and_legacy_runtime_names(self):
        gguf = [{"name": "gguf/model-Q8_0.gguf", "bytes": 20, "sha256": sha("c")}]
        manifest = sample_manifest(gguf=gguf, backend="unsloth-mlx")
        mlx = promotion.select_artifact(manifest, "unsloth-mlx")
        self.assertEqual(mlx["status"], "ok")
        self.assertEqual(mlx["runtime"], "unsloth-mlx")
        mlx_legacy = promotion.select_artifact(manifest, "unsloth-core-mlx")
        self.assertEqual(mlx_legacy["status"], "ok")
        self.assertEqual(mlx_legacy["runtime"], "unsloth-mlx")
        llama = promotion.select_artifact(manifest, "llama-cpp")
        self.assertEqual(llama["status"], "ok")
        self.assertEqual(llama["runtime"], "llama-cpp")
        self.assertEqual(promotion.select_artifact(manifest, "tarkh")["code"],
                         "unsupported_runtime")

    def test_select_artifact_for_mlx_requires_complete_adapter(self):
        manifest = sample_manifest()
        selected = promotion.select_artifact(manifest, "unsloth-core-mlx")
        self.assertEqual(selected["status"], "ok")
        self.assertEqual(selected["primary"], "adapters.safetensors")
        broken = sample_manifest(adapter=[
            {"name": "adapters.safetensors", "bytes": 10, "sha256": sha("a")}])
        self.assertEqual(promotion.select_artifact(broken, "unsloth-core-mlx")["code"],
                         "artifact_incomplete")
        mismatch = sample_manifest(backend="other")
        self.assertEqual(promotion.select_artifact(mismatch, "unsloth-core-mlx")["code"],
                         "runtime_mismatch")
        self.assertEqual(promotion.select_artifact(manifest, "vllm")["code"],
                         "unsupported_runtime")

    def test_verify_files_reports_missing_size_and_hash(self):
        entries = promotion.select_artifact(sample_manifest(gguf=[
            {"name": "gguf/a.gguf", "bytes": 4, "sha256": sha("e")}]), "llama.cpp")["files"]
        self.assertTrue(promotion.verify_files(
            entries, {"gguf/a.gguf": {"bytes": 4, "sha256": sha("e")}})["ok"])
        missing = promotion.verify_files(entries, {})
        self.assertEqual(missing["mismatches"][0]["reason"], "missing")
        wrong_size = promotion.verify_files(
            entries, {"gguf/a.gguf": {"bytes": 5, "sha256": sha("e")}})
        self.assertEqual(wrong_size["mismatches"][0]["reason"], "bytes")
        wrong_hash = promotion.verify_files(
            entries, {"gguf/a.gguf": {"bytes": 4, "sha256": sha("f")}})
        self.assertEqual(wrong_hash["mismatches"][0]["reason"], "sha256")

    def test_promotion_and_rollback_decisions_fail_closed(self):
        args = dict(manifest_valid=True, artifact_selected=True, target_supported=True,
                    artifact_verified=True, confirm=True, remote_exists=True, backup_ok=True)
        self.assertEqual(promotion.decide_promotion(**args), "promote")
        self.assertEqual(promotion.decide_promotion(
            **{**args, "manifest_valid": False}), "refuse_invalid_manifest")
        self.assertEqual(promotion.decide_promotion(
            **{**args, "artifact_selected": False}), "refuse_no_artifact")
        self.assertEqual(promotion.decide_promotion(
            **{**args, "target_supported": False}), "refuse_unsupported_target")
        self.assertEqual(promotion.decide_promotion(
            **{**args, "artifact_verified": False}), "refuse_hash_mismatch")
        self.assertEqual(promotion.decide_promotion(
            **{**args, "confirm": False}), "refuse_unconfirmed")
        self.assertEqual(promotion.decide_promotion(
            **{**args, "backup_ok": False}), "refuse_backup_failed")
        self.assertEqual(promotion.decide_promotion(
            **{**args, "remote_exists": False, "backup_ok": False}), "promote")
        rollback = dict(backup_available=True, backup_verified=True,
                        target_supported=True, confirm=True)
        self.assertEqual(promotion.decide_rollback(**rollback), "rollback")
        self.assertEqual(promotion.decide_rollback(
            **{**rollback, "backup_available": False}), "refuse_no_backup")
        self.assertEqual(promotion.decide_rollback(
            **{**rollback, "backup_verified": False}), "refuse_backup_mismatch")
        self.assertEqual(promotion.decide_rollback(
            **{**rollback, "target_supported": False}), "refuse_unsupported_target")
        self.assertEqual(promotion.decide_rollback(
            **{**rollback, "confirm": False}), "refuse_unconfirmed")


if __name__ == "__main__":
    unittest.main()
