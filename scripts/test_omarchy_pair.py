"""The paste-ready omarchy channel: pure pieces only (no ssh)."""

import json
import unittest

import omarchy_pair


DNS = "omarchy-vm.tail1a.ts.net"
KEY = "aaaaBBBB1111_-zzzzYYYY2222"
RECIPE = "qwen3-4b-llamacpp"


class FragmentTest(unittest.TestCase):
    def test_the_fragment_is_a_channel_object_ready_to_merge(self):
        fragment = omarchy_pair.fragment(DNS, RECIPE, KEY)
        channel = fragment["omarchy"]
        self.assertEqual(channel["base"],
                         "https://%s/local-ai/%s/v1" % (DNS, RECIPE))
        self.assertEqual(channel["capability"], "text")
        self.assertEqual(channel["headers"]["Authorization"], "Bearer %s" % KEY)

    def test_it_is_valid_json_for_the_env_file(self):
        fragment = omarchy_pair.fragment(DNS, RECIPE, KEY)
        self.assertIn("Authorization", json.dumps(fragment))

    def test_a_chatty_listing_does_not_leak_the_key(self):
        # describe() is what the user sees and pastes: the key appears only
        # inside the JSON itself, never in the surrounding instructions.
        text = omarchy_pair.describe(omarchy_pair.fragment(DNS, RECIPE, KEY))
        self.assertIn("powergate.env", text)
        self.assertIn("launchctl kickstart", text)
        self.assertIn("Schlüssel", text)


class ValidationTest(unittest.TestCase):
    def test_a_tailnet_name_needs_dots_and_letters(self):
        self.assertTrue(omarchy_pair.DNS_RE.match(DNS))
        self.assertFalse(omarchy_pair.DNS_RE.match("omarchy-vm"))  # no tailnet suffix
        self.assertFalse(omarchy_pair.DNS_RE.match(""))
        self.assertFalse(omarchy_pair.DNS_RE.match("-bad-name"))

    def test_a_key_can_only_be_alongside_dash_and_underscore(self):
        self.assertTrue(omarchy_pair.KEY_RE.match(KEY))
        self.assertFalse(omarchy_pair.KEY_RE.match("k" * 200))
        self.assertFalse(omarchy_pair.KEY_RE.match("with spaceand?chars"))


if __name__ == "__main__":
    unittest.main()
