import json
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))

from bridges.browser import open_tab  # noqa: E402


class BrowserTests(unittest.TestCase):
    def setUp(self):
        test_dir = TemporaryDirectory()
        self.addCleanup(test_dir.cleanup)
        self.home = Path(test_dir.name)
        self.profile = self.home / "Fluxibri browser"
        env = patch.dict(os.environ, {
            "FLUXIBRI_BROWSER_BINARY": "/chosen/chromium",
            "FLUXIBRI_BROWSER_PROFILE_DIR": str(self.profile),
        })
        env.start()
        self.addCleanup(env.stop)

    def test_reads_back_a_page_in_the_dedicated_profile(self):
        with patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run") as run:
            run.return_value.returncode = 0
            run.return_value.stdout = json.dumps({
                "url": "https://example.com/final", "title": "Title", "text": "Visible body", "extra": 7,
            })
            self.assertEqual(open_tab("https://example.com/starting"), {
                "url": "https://example.com/final", "title": "Title", "text": "Visible body",
            })
        command = run.call_args.args[0]
        self.assertEqual(command[0], "node")
        self.assertTrue(command[1].endswith("read-tab.mjs"))
        request = json.loads(run.call_args.kwargs["input"])
        self.assertEqual(request, {"binary": "/chosen/chromium", "profile": str(self.profile.resolve()),
                                   "url": "https://example.com/starting"})
        self.assertEqual(self.profile.stat().st_mode & 0o777, 0o700)

    def test_rejects_non_web_urls_and_credentials_without_launching(self):
        with patch("bridges.browser.subprocess.run") as run:
            for url in (
                "file:///etc/hosts", "javascript:alert(1)", "--no-sandbox",
                "https://user@example.com", "https://example.com\n",
            ):
                with self.subTest(url=url), self.assertRaises(ValueError):
                    open_tab(url)
        run.assert_not_called()

    def test_never_attaches_the_users_regular_chrome_profile(self):
        normal = self.home / "Library" / "Application Support" / "Google" / "Chrome"
        normal.mkdir(parents=True)
        self.profile.symlink_to(normal)
        with patch("bridges.browser.Path.home", return_value=self.home), \
                patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run") as run:
            with self.assertRaisesRegex(ValueError, "separate"):
                open_tab("https://example.com")
        run.assert_not_called()

    def test_launch_timeout_is_reported_as_an_os_error(self):
        with patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run", side_effect=subprocess.TimeoutExpired("node", 27)):
            with self.assertRaisesRegex(OSError, "time"):
                open_tab("https://example.com")

    def test_blank_body_is_not_a_page_read(self):
        with patch("bridges.browser.shutil.which", side_effect=lambda name: name), \
                patch("bridges.browser.subprocess.run") as run:
            run.return_value.returncode = 0
            run.return_value.stdout = '{"url":"https://example.com","title":"Title","text":" "}'
            with self.assertRaisesRegex(OSError, "no readable page"):
                open_tab("https://example.com")
