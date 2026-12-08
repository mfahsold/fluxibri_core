"""Parser tests for memory_report; no host state is read."""

import unittest

import memory_report as report


MEMINFO = """\
MemTotal:       16384000 kB
MemFree:         2048000 kB
MemAvailable:    8192000 kB
Buffers:          102400 kB
Cached:          4194304 kB
SReclaimable:     524288 kB
Mlocked:           65536 kB
HugePages_Total:       0
"""

STATUS = """\
Name:\tllama-server
VmHWM:\t  3145728 kB
VmRSS:\t  2097152 kB
VmSwap:\t       0 kB
VmLck:\t   524288 kB
"""

CGROUP_V2 = "0::/user.slice/user-1000.slice/session-3.scope\n"

CGROUP_V1 = """\
8:memory:/docker/abc123
0::/user.slice/user-1000.slice/session-3.scope
"""

CGROUP_STAT = """\
anon 1073741824
file 536870912
slab_reclaimable 1048576
unevictable 0
"""

VM_STAT = """\
Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                              1024.
Pages active:                            2048.
Pages inactive:                           512.
Pages speculative:                        128.
Pages wired down:                         256.
Pages purgeable:                           64.
File-backed pages:                       4096.
Anonymous pages:                         3072.
"""


class MeminfoTests(unittest.TestCase):
    def test_kilobytes_become_bytes_and_unknown_keys_survive(self):
        values = report.parse_meminfo(MEMINFO)
        self.assertEqual(values["MemTotal"], 16384000 * 1024)
        self.assertEqual(values["MemAvailable"], 8192000 * 1024)
        self.assertEqual(values["SReclaimable"], 524288 * 1024)
        self.assertEqual(values["Mlocked"], 65536 * 1024)
        # A unitless field is a count, not kilobytes.
        self.assertEqual(values["HugePages_Total"], 0)


class StatusTests(unittest.TestCase):
    def test_only_vm_lines_are_parsed(self):
        values = report.parse_status(STATUS)
        self.assertEqual(values["VmRSS"], 2097152 * 1024)
        self.assertEqual(values["VmHWM"], 3145728 * 1024)
        self.assertEqual(values["VmLck"], 524288 * 1024)
        self.assertEqual(values["VmSwap"], 0)
        self.assertNotIn("Name", values)


class CgroupTests(unittest.TestCase):
    def test_v2_is_the_memory_controller_by_definition(self):
        entry = report.parse_cgroup(CGROUP_V2)
        self.assertEqual(entry, {"version": 2,
                                 "path": "/user.slice/user-1000.slice/session-3.scope"})

    def test_v1_memory_line_wins_over_the_v2_line(self):
        entry = report.parse_cgroup(CGROUP_V1)
        self.assertEqual(entry, {"version": 1, "path": "/docker/abc123"})

    def test_missing_controller_is_missing_not_zero(self):
        self.assertIsNone(report.parse_cgroup("1:name=systemd:/init.scope\n"))

    def test_stat_is_plain_key_values(self):
        values = report.parse_cgroup_stat(CGROUP_STAT)
        self.assertEqual(values["anon"], 1073741824)
        self.assertEqual(values["file"], 536870912)


class VmStatTests(unittest.TestCase):
    def test_page_size_comes_from_the_header_and_pages_become_bytes(self):
        values = report.parse_vm_stat(VM_STAT)
        self.assertEqual(values["pages free"], 1024 * 16384)
        self.assertEqual(values["pages wired down"], 256 * 16384)
        self.assertEqual(values["file-backed pages"], 4096 * 16384)


class RenderTests(unittest.TestCase):
    def test_unavailable_numbers_are_named_not_invented(self):
        text = report.render({
            "host": "example",
            "system": {"platform": "darwin", "total": 16 * 1024 ** 3,
                       "available": 8 * 1024 ** 3,
                       "available_source": "approx: free + inactive + speculative",
                       "page_cache": 4 * 1024 ** 3,
                       "page_cache_source": "file-backed pages",
                       "pinned": None, "pinned_source": "wired pages (system)"},
            "processes": [{"pid": 42, "name": "demo", "rss": 1024,
                           "peak": None, "swap": None, "pinned": None,
                           "cgroup": None}],
        })
        self.assertIn("available 8.0 GiB", text)
        self.assertIn("pinned n/a", text)
        self.assertIn("cgroup   n/a", text)


if __name__ == "__main__":
    unittest.main()
