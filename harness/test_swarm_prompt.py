"""The swarm prompt layer must keep the rules the team relies on.

A project SWARM.md replaces a bundled section instead of extending it. A
section that drops one operational rule leaves the members without it, and
the run stalls: the first test lost the landing procedure and a member sat
in a rejected push without saying so. These tests name the rules that must
survive.
"""

import re
import unittest
from pathlib import Path

PROMPT = Path(__file__).resolve().parents[1] / ".pi" / "SWARM.md"

SECTIONS = {
    "team", "board", "role: coordinator", "role: worker", "role: verifier",
    "wake", "wake: coordinator", "keep-going", "time-warning", "final",
}

PLACEHOLDERS = {
    "id", "role", "n", "others", "goal", "brief", "workspace", "branch",
    "own_branch", "example", "coordinator", "verifier", "workers", "minutes",
    "finish", "finish_now",
}

# Rules that a replaced section may not lose.
REQUIRED = {
    "team": [
        "git rebase {{branch}}",
        "git push . HEAD:{{branch}}",
        "If it is refused, someone landed first",
        "say so on the board",
        "stub it and say so on the board",
    ],
    "role: coordinator": [
        "swarm_finish",
        "a result of your own",
        "is not a blocker",
        "`swarm_wait` tool",
        "starts with the member's own name",
    ],
    "role: worker": [
        "land small commits on `{{branch}}` often",
        "@{{verifier}}",
        "A claim is not a pause",
    ],
    "role: verifier": [
        "kind result",
        "Sign-off:",
        "swarm_wait",
        "Do not check a partial state",
    ],
    "wake: coordinator": [
        "Sign-off:",
        "{{finish_now}}",
        "never a result of your own",
        "`swarm_wait` tool",
    ],
    "wake": [
        "swarm_wait",
    ],
}


def _sections(text):
    """Split the prompt into its `## name` sections."""
    found = {}
    name = None
    for line in text.splitlines():
        heading = re.match(r"^## (.+)$", line)
        if heading:
            name = heading.group(1).strip()
            found[name] = []
        elif name is not None:
            found[name].append(line)
    return {key: "\n".join(lines) for key, lines in found.items()}


class SwarmPromptTest(unittest.TestCase):
    def setUp(self):
        self.text = PROMPT.read_text(encoding="utf-8")
        self.sections = _sections(self.text)

    def test_sections_are_known(self):
        for name in self.sections:
            self.assertIn(name, SECTIONS, "unknown SWARM.md section: %s" % name)

    def test_placeholders_are_known(self):
        used = set(re.findall(r"\{\{\s*([\w-]+)\s*\}\}", self.text))
        self.assertEqual(set(), used - PLACEHOLDERS,
                         "unknown placeholder: %s" % ", ".join(sorted(used - PLACEHOLDERS)))

    def test_required_rules_survive(self):
        for name, rules in REQUIRED.items():
            self.assertIn(name, self.sections, "missing section: %s" % name)
            body = self.sections[name]
            for rule in rules:
                self.assertIn(rule, body,
                              "section %s lost the rule: %s" % (name, rule))

    def test_swarm_wait_is_a_tool_not_a_command(self):
        """Members ran `swarm_wait` in bash; the prompt must name it a tool."""
        for name in ("role: worker", "role: verifier", "wake",
                     "role: coordinator", "wake: coordinator"):
            body = self.sections[name]
            self.assertIn("`swarm_wait` tool", body,
                          "section %s does not name swarm_wait a tool" % name)
            self.assertNotIn("run it as a shell command.\n\n", body)

    def test_coordinator_does_not_end_the_run_early(self):
        """A load test ended the run while two members still worked."""
        coordinator = self.sections["role: coordinator"]
        self.assertIn("a member that is still working is not a blocker", coordinator)
        self.assertIn("ends the run with the work unfinished", coordinator)
        self.assertIn("never a result of your own", self.sections["wake: coordinator"])
    def test_every_brief_names_its_member(self):
        """A member whose brief never names it never woke up and never worked."""
        coordinator = self.sections["role: coordinator"]
        self.assertIn("starts with the member's own name", coordinator)
        self.assertIn("only when a post names it", coordinator)

    def test_a_post_is_not_repeated(self):
        """A member posted the same claim eight times in a row."""
        worker = self.sections["role: worker"]
        self.assertIn("Post a thing once", worker)

    def test_the_tools_are_named(self):
        """A member used swarm_wait to create a file: it thought it was a tool for work."""
        worker = self.sections["role: worker"]
        self.assertIn("`write` and `edit` for files", worker)
        self.assertIn("`bash` for commands", worker)
        self.assertIn("never does your work", worker)

    def test_a_claim_is_not_a_pause(self):
        """A member posted its claim, parked and never did the work."""
        self.assertIn("A claim is not a pause", self.sections["role: worker"])
        self.assertIn("a claim is not a pause", self.sections["wake"])

    def test_verifier_does_not_sign_off_a_partial_state(self):
        """A verifier checked the first commit while two pieces were missing."""
        verifier = self.sections["role: verifier"]
        self.assertIn("Do not check a partial state", verifier)
        self.assertIn("which piece is missing", verifier)

    def test_sign_off_prefix_agrees_on_both_sides(self):
        """The verifier writes the prefix the coordinator looks for."""
        verifier = self.sections["role: verifier"]
        coordinator = self.sections["wake: coordinator"]
        self.assertIn("Sign-off:", verifier)
        self.assertIn("Sign-off:", coordinator)
        # The coordinator reads the prefix, not the kind: a member that
        # posted a sign-off with the wrong kind still signed off.
        self.assertNotIn("kind result", coordinator)

    def test_fluxibri_rules_stay(self):
        team = self.sections["team"]
        self.assertIn("Powergate is the decision authority", team)
        self.assertIn("hosted fallback", team)

    def test_prompt_file_is_tracked(self):
        self.assertTrue(PROMPT.is_file(), "missing %s" % PROMPT)


if __name__ == "__main__":
    unittest.main()
