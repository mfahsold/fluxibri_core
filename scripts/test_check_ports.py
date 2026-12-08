import tempfile
import unittest
from pathlib import Path

import check_ports


class PortCheckTest(unittest.TestCase):
    def test_table_rows_are_parsed(self):
        text = ("| `8091` | workstation | Powergate |\n"
                "| `8080` | Jetson | llama.cpp |\n")
        self.assertEqual(check_ports.documented_ports(text), {8091, 8080})

    def test_bound_ports_are_collected_from_units(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            unit = root / "deploy" / "hosts" / "x" / "svc.service"
            unit.parent.mkdir(parents=True)
            unit.write_text("ExecStart=server --host 0.0.0.0 --port 8080\n")
            self.assertEqual(set(check_ports.bound_ports(root)), {8080})

    def test_check_reports_an_undocumented_port(self):
        problems = check_ports.check({8091}, {8080: {"svc.service"}})
        self.assertEqual(len(problems), 1)
        self.assertIn("8080", problems[0])

    def test_check_accepts_a_documented_port(self):
        self.assertEqual(check_ports.check({8091}, {8091: {"gate.plist"}}), [])


if __name__ == "__main__":
    unittest.main()
