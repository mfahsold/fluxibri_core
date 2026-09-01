#!/usr/bin/env python3

import json
import unittest

import pytest

pytestmark = pytest.mark.cluster

try:
    from services.cognee_mcp_user_proxy import (
        _merge_search_responses,
        _normalize_scope,
        _replace_search_dataset,
        _resolve_search_scopes,
        _search_dataset_for_scope,
    )
except ImportError as exc:  # pragma: no cover - offline collection guard
    pytest.skip(f"proxy deps missing: {exc}", allow_module_level=True)


class ProxySearchScopeTests(unittest.TestCase):
    def test_normalize_scope_defaults_to_hybrid(self):
        self.assertEqual(_normalize_scope(None), "hybrid")
        self.assertEqual(_normalize_scope(""), "hybrid")
        self.assertEqual(_normalize_scope("unknown"), "hybrid")

    def test_resolve_scopes(self):
        self.assertEqual(_resolve_search_scopes("personal"), ["personal"])
        self.assertEqual(_resolve_search_scopes("org"), ["org"])
        self.assertEqual(_resolve_search_scopes("hybrid"), ["personal", "org"])

    def test_dataset_mapping(self):
        self.assertEqual(_search_dataset_for_scope("personal", "alice"), "user_alice")
        self.assertEqual(_search_dataset_for_scope("org", "alice"), "org_shared")

    def test_replace_search_dataset(self):
        body = json.dumps({"query": "q", "dataset_name": "x"}).encode("utf-8")
        updated = _replace_search_dataset(body, "user_alice")
        payload = json.loads(updated.decode("utf-8"))
        self.assertEqual(payload["dataset_name"], "user_alice")
        self.assertEqual(payload["dataset_id"], "user_alice")

    def test_merge_hybrid_responses(self):
        personal_payload = json.dumps({"results": [{"id": "p1"}]}).encode("utf-8")
        org_payload = json.dumps({"results": [{"id": "o1"}]}).encode("utf-8")
        responses = [
            ("personal", 200, personal_payload, {"content-type": "application/json"}),
            ("org", 200, org_payload, {"content-type": "application/json"}),
        ]

        status, content, content_type = _merge_search_responses(responses)
        merged = json.loads(content.decode("utf-8"))

        self.assertEqual(status, 200)
        self.assertEqual(content_type, "application/json")
        self.assertEqual(merged["scope"], "hybrid")
        self.assertEqual(merged["datasets"], ["personal", "org"])
        self.assertEqual(len(merged["results"]), 2)
        self.assertEqual(
            {item["scope"] for item in merged["results"]}, {"personal", "org"}
        )


if __name__ == "__main__":
    unittest.main()
