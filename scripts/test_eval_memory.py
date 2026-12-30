"""Unit tests for the 40-case bilingual memory evaluation suite and prefix-cache benchmark."""

from __future__ import annotations

import contextlib
import io
import json
from pathlib import Path
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))
SCRIPTS = ROOT / "scripts"
if str(SCRIPTS) not in sys.path:
    sys.path.insert(0, str(SCRIPTS))

import eval_memory  # noqa: E402
from fluxibri.memory_store import MemoryStore  # noqa: E402


class _FakeHTTPResponse:
    def __init__(self, body: bytes, headers: dict[str, str], status: int = 200) -> None:
        self._buf = io.BytesIO(body)
        self.headers = headers
        self.status = status

    def read(self, n: int = -1) -> bytes:
        return self._buf.read(n)

    def readline(self, n: int = -1) -> bytes:
        return self._buf.readline(n)

    def __enter__(self) -> "_FakeHTTPResponse":
        return self

    def __exit__(self, *_exc: object) -> None:
        self._buf.close()


class _FakePrefixOpener:
    """Deterministic Powergate mock separating legacy vs Carrier/Residual cache hits."""

    def __init__(self) -> None:
        self.seen_system_prompts: set[str] = set()
        self.clock = 100.0
        self.chat_requests: list[dict] = []

    def monotonic(self) -> float:
        return self.clock

    def open(self, req, timeout: float = 5.0):  # noqa: ARG002
        url = req if isinstance(req, str) else req.full_url
        if url.endswith("/power"):
            body = json.dumps({
                "mode": "on",
                "source": "simulated",
                "decision": {"allowed": True, "tier": "large", "surplus_w": 2400.0},
            }).encode("utf-8")
            return _FakeHTTPResponse(body, {"Content-Type": "application/json"})
        if url.endswith("/channels"):
            body = json.dumps({
                "channels": [
                    {"name": "gpu-text", "capability": "text", "host_group": "gpu-node", "base": "http://127.0.0.1:8088/v1"},
                ]
            }).encode("utf-8")
            return _FakeHTTPResponse(body, {"Content-Type": "application/json"})
        if url.endswith("/v1/chat/completions"):
            payload = json.loads(req.data.decode("utf-8"))
            self.chat_requests.append(payload)
            sys_prompt = payload["messages"][0]["content"]
            hit = sys_prompt in self.seen_system_prompts
            self.seen_system_prompts.add(sys_prompt)
            # Advance synthetic clock: cache hit = 20 ms TTFT, cache miss = 350 ms TTFT.
            self.clock += 0.020 if hit else 0.350
            cached = 1200 if hit else 0
            sse = (
                f'data: {json.dumps({"model": "test-model", "choices": [{"delta": {"content": "OK"}}]})}\n\n'
                f'data: {json.dumps({"model": "test-model", "choices": [], "usage": {"prompt_tokens": 1350, "prompt_tokens_details": {"cached_tokens": cached}}})}\n\n'
                "data: [DONE]\n\n"
            ).encode("utf-8")
            return _FakeHTTPResponse(
                sse,
                {
                    "Content-Type": "text/event-stream",
                    "X-Fluxibri-Channel": "gpu-text",
                    "X-Power-Model": "test-model",
                    "X-Power-Surplus-W": "2400.0",
                },
            )
        raise AssertionError(f"Unexpected URL: {url}")


class MemoryEvalSuiteTest(unittest.TestCase):
    def test_fixture_has_exact_40_cases_and_20_de_20_en_balance(self):
        fixture = eval_memory.load_fixture()
        cases = fixture["cases"]
        self.assertEqual(len(cases), 40)
        de = sum(1 for c in cases if c["language"] == "de")
        en = sum(1 for c in cases if c["language"] == "en")
        self.assertEqual(de, 20)
        self.assertEqual(en, 20)
        for cat in eval_memory.CATEGORIES:
            self.assertEqual(sum(1 for c in cases if c["category"] == cat), 8)

    def test_offline_40_case_gate_passes_fast_and_deterministically(self):
        report = eval_memory.run_eval_suite()
        self.assertTrue(report["ok"], f"Failed cases: {report['failed_ids']}")
        self.assertEqual(report["passed"], 40)
        self.assertEqual(report["total"], 40)
        self.assertEqual(report["languages"], {"de": 20, "en": 20})
        self.assertLess(report["elapsed_ms"], 5000.0)
        for cat in eval_memory.CATEGORIES:
            self.assertTrue(report["categories"][cat]["ok"])
            self.assertEqual(report["categories"][cat]["passed"], 8)

    def test_cli_gate_and_json_exit_codes(self):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            rc = eval_memory.main(["--gate", "--json"])
        self.assertEqual(rc, 0)
        parsed = json.loads(out.getvalue())
        self.assertTrue(parsed["ok"])
        self.assertEqual(parsed["passed"], 40)

        # Inject a failing case and verify --gate exits 1 cleanly.
        with tempfile.TemporaryDirectory() as tmp:
            bad_fixture = Path(tmp) / "bad.json"
            data = eval_memory.load_fixture()
            data["cases"][0]["forward_expect"] = "NONEXISTENT_SENTINEL_TOKEN"
            # Also break B01 so a 100%-gated category fails unambiguously.
            for item in data["cases"]:
                if item["id"] == "B01":
                    item["expect_current"] = "NONEXISTENT_TARIFF"
            bad_fixture.write_text(json.dumps(data), encoding="utf-8")
            fail_out = io.StringIO()
            with contextlib.redirect_stdout(fail_out):
                fail_rc = eval_memory.main(["--fixture", str(bad_fixture), "--gate", "--json"])
            self.assertEqual(fail_rc, 1)
            fail_report = json.loads(fail_out.getvalue())
            self.assertFalse(fail_report["ok"])
            self.assertIn("B01", fail_report["failed_ids"])

    def test_evaluate_store_gate_detects_inconsistent_fts(self):
        with tempfile.TemporaryDirectory() as tmp:
            store = MemoryStore(Path(tmp) / "m.db")
            try:
                store.add_fact("Gate listens on port 8091.", valid_from=10.0)
                ok_res = eval_memory.evaluate_store_gate(store)
                self.assertTrue(ok_res["ok"])
                # Delete FTS row directly to inject inconsistency.
                store._connect().execute("DELETE FROM facts_fts_word")
                bad_res = eval_memory.evaluate_store_gate(store)
                self.assertFalse(bad_res["ok"])
                self.assertIn("FTS5", bad_res["reason"])
            finally:
                store.close()

    def test_prefix_cache_ab_benchmark_measures_invariance_and_hit_ratio(self):
        fake = _FakePrefixOpener()
        report = eval_memory.run_prefix_cache_benchmark(
            gate_url="http://127.0.0.1:8091",
            model="fleet",
            turns=10,
            opener=fake,
            monotonic=fake.monotonic,
        )
        self.assertTrue(report["ok"])
        self.assertEqual(report["host"], "gpu-node")
        self.assertEqual(report["channel"], "gpu-text")
        self.assertEqual(report["served_model"], "test-model")
        self.assertEqual(report["power_mode"], "on")
        self.assertEqual(report["power_source"], "simulated")
        self.assertEqual(report["surplus_w"], 2400.0)

        legacy = report["arms"]["legacy"]
        carrier = report["arms"]["carrier_residual"]
        self.assertFalse(legacy["carrier_invariant"])
        self.assertEqual(legacy["unique_system_hashes"], 10)
        self.assertEqual(legacy["warm_cached_tokens_p50"], 0)
        self.assertEqual(legacy["warm_prefix_cache_hit_ratio_p50"], 0.0)

        self.assertTrue(carrier["carrier_invariant"])
        self.assertEqual(carrier["unique_system_hashes"], 1)
        self.assertEqual(carrier["warm_cached_tokens_p50"], 1200)
        self.assertGreater(carrier["warm_prefix_cache_hit_ratio_p50"], 0.9)
        self.assertGreater(report["warm_ttft_speedup_x"], 10.0)

        summary = eval_memory.format_prefix_bench_summary(report)
        self.assertIn("Carrier/Residual arm", summary)
        self.assertIn("gpu-node", summary)

    def test_prefix_cache_benchmark_fails_closed_on_power_refusal(self):
        import urllib.error

        class _RefusingOpener:
            def open(self, req, timeout: float = 5.0):  # noqa: ARG002
                url = req if isinstance(req, str) else req.full_url
                if url.endswith("/power"):
                    body = json.dumps({
                        "mode": "on",
                        "source": "exporter",
                        "decision": {"allowed": False, "tier": "none", "surplus_w": 0.0},
                    }).encode("utf-8")
                    return _FakeHTTPResponse(body, {"Content-Type": "application/json"})
                if url.endswith("/channels"):
                    return _FakeHTTPResponse(b'{"channels":[]}', {"Content-Type": "application/json"})
                raise urllib.error.HTTPError(
                    url,
                    503,
                    "Service Unavailable",
                    {"X-Fluxibri-Error-Code": "power_insufficient"},
                    io.BytesIO(b'{"error":{"code":"power_insufficient"}}'),
                )

        report = eval_memory.run_prefix_cache_benchmark(
            gate_url="http://127.0.0.1:8091",
            model="fleet",
            turns=2,
            opener=_RefusingOpener(),
            monotonic=lambda: 100.0,
        )
        self.assertFalse(report["ok"])
        self.assertEqual(report["power_source"], "exporter")
        self.assertFalse(report["arms"]["legacy"]["ok"])
        self.assertFalse(report["arms"]["carrier_residual"]["ok"])
        self.assertEqual(report["arms"]["carrier_residual"]["turns"][0]["status"], 503)
        self.assertEqual(report["arms"]["carrier_residual"]["turns"][0]["error"], "power_insufficient")


if __name__ == "__main__":
    unittest.main()
