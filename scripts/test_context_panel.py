"""Verify exact budget decisions without a running worker."""

import json
import unittest
from unittest.mock import Mock

from context_panel import Case, Passage, compare, count_with_worker, pack


def fixture():
    passages = (Passage("large", "page 1", "ab"), Passage("required", "page 2", "cd"))

    def messages(selected):
        return [{"role": "system", "content": "base"},
                {"role": "user", "content": ",".join(item.text for item in selected)}]

    return Case("fixture", passages, frozenset({"required"}), messages)


def worker_count(messages):
    # A model's template, separators and role markers cost tokens, too.
    return {"": 3, "ab": 9, "cd": 7, "ab,cd": 13}[messages[1]["content"]]


class PackingTests(unittest.TestCase):
    def test_exact_budget_skips_large_passage_and_keeps_later_required_one(self):
        result = compare(fixture(), worker_count, limit=7, repeats=2)
        self.assertEqual(result["estimated"]["retained"], ["large", "required"])
        self.assertEqual(result["estimated"]["headroom_tokens"], -6)
        self.assertFalse(result["estimated"]["fits"])
        self.assertEqual(result["exact"]["retained"], ["required"])
        self.assertEqual(result["exact"]["missing_required"], [])
        self.assertEqual(result["exact"]["headroom_tokens"], 0)
        self.assertTrue(result["exact"]["fits"])

    def test_mandatory_prompt_overflow_cannot_be_fixed_by_dropping_evidence(self):
        result = compare(fixture(), worker_count, limit=2, repeats=1)["exact"]
        self.assertEqual(result["retained"], [])
        self.assertEqual(result["missing_required"], ["required"])
        self.assertEqual(result["actual_input_tokens"], 3)
        self.assertFalse(result["fits"])

    def test_one_worker_count_is_enough_when_all_passages_fit(self):
        case = fixture()
        count = Mock(side_effect=worker_count)
        packed = pack(case, count, 13)
        self.assertEqual(packed.passages, case.passages)
        count.assert_called_once_with(case.messages(case.passages))


class WorkerCounterTests(unittest.TestCase):
    def test_uses_the_selected_workers_responses_endpoint(self):
        connection = Mock()
        response = connection.getresponse.return_value
        response.status = 200
        response.read.return_value = b'{"input_tokens": 9}'
        messages = fixture().messages(())
        self.assertEqual(count_with_worker(connection, "test-model", messages), 9)
        method, path, body, _ = connection.request.call_args.args
        self.assertEqual((method, path), ("POST", "/v1/responses/input_tokens"))
        self.assertEqual(json.loads(body), {"model": "test-model", "input": messages})

    def test_unsupported_worker_and_invalid_counts_are_errors(self):
        connection = Mock()
        response = connection.getresponse.return_value
        response.read.return_value = b'{"input_tokens": true}'
        for status, reason in [(404, "HTTP 404"), (200, "invalid input_tokens")]:
            with self.subTest(status=status), self.assertRaisesRegex(ValueError, reason):
                response.status = status
                count_with_worker(connection, "test-model", [])


if __name__ == "__main__":
    unittest.main()
