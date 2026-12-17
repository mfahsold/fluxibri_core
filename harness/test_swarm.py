"""The swarm tool: plan checking and reading a board back."""

import json
import tempfile
import unittest
from pathlib import Path

from harness.swarm import (SwarmError, SwarmPost, load_plan, read_run, run_folder)

PLAN = {
    "id": "demo",
    "goal": "Add calc.py and its tests",
    "members": [
        {"id": "impl", "role": "worker", "brief": "Own calc.py."},
        {"id": "tests", "role": "worker", "brief": "Own test_calc.py."},
        {"id": "verifier", "role": "verifier", "brief": "Check the branch."},
    ],
}


def write_plan(plan):
    handle = tempfile.NamedTemporaryFile("w", suffix=".json", delete=False)
    with handle:
        json.dump(plan, handle)
    return Path(handle.name)


class LoadPlanTest(unittest.TestCase):
    def test_accepts_a_plan_with_a_verifier(self):
        self.assertEqual("demo", load_plan(write_plan(PLAN))["id"])

    def test_rejects_a_plan_without_a_verifier(self):
        """Without a sign-off the run can never end."""
        plan = dict(PLAN, members=[m for m in PLAN["members"] if m["role"] != "verifier"])
        with self.assertRaises(SwarmError):
            load_plan(write_plan(plan))

    def test_rejects_duplicate_member_ids(self):
        plan = dict(PLAN, members=[PLAN["members"][0], PLAN["members"][0],
                                    PLAN["members"][2]])
        with self.assertRaises(SwarmError):
            load_plan(write_plan(plan))

    def test_rejects_an_unknown_role(self):
        plan = dict(PLAN, members=[dict(PLAN["members"][0], role="captain")])
        with self.assertRaises(SwarmError):
            load_plan(write_plan(plan))

    def test_rejects_a_member_without_a_brief(self):
        plan = dict(PLAN, members=[dict(PLAN["members"][0], brief="")])
        with self.assertRaises(SwarmError):
            load_plan(write_plan(plan))

    def test_rejects_a_plan_without_a_goal(self):
        with self.assertRaises(SwarmError):
            load_plan(write_plan(dict(PLAN, goal="")))

    def test_rejects_a_missing_file(self):
        with self.assertRaises(SwarmError):
            load_plan(Path("/nonexistent/plan.json"))


class BoardTest(unittest.TestCase):
    def setUp(self):
        self.folder = Path(tempfile.mkdtemp())
        self.run = run_folder(self.folder) / "demo-1"
        self.run.mkdir(parents=True)
        (self.run / "board.jsonl").write_text(
            "\n".join(json.dumps(record) for record in [
                {"seq": 1, "from": "coordinator", "to": ["impl"], "kind": "brief",
                 "text": "Own calc.py."},
                {"seq": 2, "from": "impl", "to": ["verifier"], "kind": "message",
                 "text": "landed 1234567"},
                {"seq": 3, "from": "verifier", "to": ["coordinator"], "kind": "result",
                 "text": "Sign-off: 1234567 - tests pass"},
            ]) + "\n", encoding="utf-8")
        (self.run / "results.json").write_text(json.dumps({
            "runId": "demo-1", "outcome": "done", "wallMs": 12000, "commit": "1234567" * 5,
            "goal": "Add calc.py",
            "members": {"impl": {"wakes": 1, "turns": 2, "toolErrors": 0, "posts": 1,
                                 "reads": 1, "input": 10, "output": 5},
                        "tests": {"wakes": 0, "turns": 0, "toolErrors": 0, "posts": 0,
                                  "reads": 0, "input": 0, "output": 0}},
        }), encoding="utf-8")

    def test_reads_the_posts(self):
        result = read_run(self.folder)
        self.assertEqual(3, len(result.posts))
        self.assertEqual("coordinator", result.posts[0].sender)

    def test_reads_the_outcome(self):
        result = read_run(self.folder)
        self.assertEqual("done", result.outcome)
        self.assertTrue(result.finished)
        self.assertAlmostEqual(12.0, result.wall_s)

    def test_recognises_the_sign_off(self):
        result = read_run(self.folder)
        self.assertTrue(result.signed_off)

    def test_a_result_without_the_prefix_is_no_sign_off(self):
        (self.run / "board.jsonl").write_text(json.dumps(
            {"seq": 1, "from": "verifier", "to": ["coordinator"], "kind": "result",
             "text": "Verified: everything looks fine"}) + "\n", encoding="utf-8")
        self.assertFalse(read_run(self.folder).signed_off)

    def test_a_message_is_no_sign_off(self):
        """Only the verifier signs off, whatever kind it used."""
        post = SwarmPost.from_record({"seq": 1, "from": "impl", "to": ["coordinator"],
                                      "kind": "message", "text": "Sign-off: 1234567"})
        self.assertFalse(post.is_sign_off)

    def test_the_kind_does_not_decide(self):
        """A verifier that posted the wrong kind still signed off."""
        post = SwarmPost.from_record({"seq": 1, "from": "verifier", "to": ["coordinator"],
                                      "kind": "message", "text": "Sign-off: 1234567"})
        self.assertTrue(post.is_sign_off)

    def test_names_the_members_that_never_posted(self):
        result = read_run(self.folder)
        self.assertEqual(["tests"], result.silent_members)

    def test_counts_the_tokens_of_a_member(self):
        result = read_run(self.folder)
        self.assertEqual(15, result.members["impl"].tokens)

    def test_a_missing_run_is_reported(self):
        with self.assertRaises(SwarmError):
            read_run(self.folder, "no-such-run")

    def test_a_folder_without_runs_is_reported(self):
        with self.assertRaises(SwarmError):
            read_run(Path(tempfile.mkdtemp()))


class SignOffTest(unittest.TestCase):
    def test_prefix_and_kind_and_sender_decide(self):
        post = SwarmPost.from_record({"seq": 1, "from": "verifier", "to": ["coordinator"],
                                      "kind": "result", "text": "Sign-off: abc - done"})
        self.assertTrue(post.is_sign_off)

    def test_another_sender_does_not_sign_off(self):
        post = SwarmPost.from_record({"seq": 1, "from": "impl", "to": ["coordinator"],
                                      "kind": "result", "text": "Sign-off: abc"})
        self.assertFalse(post.is_sign_off)


if __name__ == "__main__":
    unittest.main()
