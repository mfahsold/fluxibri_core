import tempfile
import unittest
from pathlib import Path

import check_ports


class PortCheckTest(unittest.TestCase):
    def test_table_rows_are_parsed(self):
        text = ("| `8091` | workstation | Powergate |\n"
                "| `8080` | Jetson | llama.cpp |\n"
                "    | `8082` | Pi 5 | Vision |\n")
        self.assertEqual(check_ports.documented_ports(text), {8091, 8080, 8082})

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

    def test_backend_ports_are_collected_too(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            unit = root / "deploy" / "hosts" / "x" / "svc.service"
            unit.parent.mkdir(parents=True)
            unit.write_text("ExecStart=on_demand.py --port 8082 --backend-port 18082\n")
            self.assertEqual(set(check_ports.bound_ports(root)), {8082, 18082})

    def test_manifest_check_rejects_missing_files_and_bad_units(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            host = root / "deploy" / "hosts" / "x"
            host.mkdir(parents=True)
            (host / "unit.service").write_text("[Service]\nExecStart=/bin/true\n")
            (root / "worker.py").write_text("pass\n")
            profile = host / "install.json"
            profile.write_text("""{
              "device": "x", "root": "$HOME/fluxibri_core", "scope": "system", "sudo": false,
              "probe": "true", "files": ["worker.py:/opt/fluxibri/worker.py"],
              "units": ["deploy/hosts/x/unit.service:unit.service"]
            }""")
            self.assertEqual(check_ports.manifest_problems(root), [])
            profile.write_text(profile.read_text().replace("worker.py:/", "missing.py:/"))
            problems = check_ports.manifest_problems(root)
            self.assertTrue(any("missing runtime file missing.py" in item for item in problems), problems)

    def test_manifest_check_validates_artifact_targets(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            host = root / "deploy" / "hosts" / "x"
            host.mkdir(parents=True)
            profile = host / "install.json"
            profile.write_text("""{
              "device": "x", "role": "Edge worker", "edgeever_priority": 25,
              "root": "$HOME/fluxibri_core", "scope": "user", "sudo": false,
              "probe": "true",
              "artifact_targets": {"model": {
                "runtime": "llama-cpp",
                "path": "$HOME/models/model.gguf",
                "service": "model.service"
              }}
            }""")
            self.assertEqual(check_ports.manifest_problems(root), [])
            profile.write_text(profile.read_text().replace("llama-cpp", "llama.cpp"))
            self.assertEqual(check_ports.manifest_problems(root), [])
            profile.write_text(profile.read_text().replace("$HOME/models/model.gguf", "relative/model.gguf"))
            problems = check_ports.manifest_problems(root)
            self.assertTrue(any("artifact_targets.model has an invalid path" in item
                                for item in problems), problems)

    def test_bound_ports_reads_declarative_worker_json_profiles(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            wdir = root / "deploy" / "hosts" / "x" / "workers"
            wdir.mkdir(parents=True)
            (wdir / "demo.json").write_text('{"name": "demo", "port": 8087, "backend_port": 18087}\n')
            self.assertEqual(set(check_ports.bound_ports(root)), {8087, 18087})

    def test_declarative_on_demand_policy_enforces_proxy_path_and_resident_units(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            # Generic host directory proves enforcement is driven by install.json, not host names.
            host = root / "deploy" / "hosts" / "edge-node"
            host.mkdir(parents=True)
            (host / "install.json").write_text("""{
              "device": "edge", "root": "$HOME/fluxibri_core", "scope": "system", "sudo": true,
              "probe": "true", "files": ["workers/on_demand.py:/opt/npu-vision/on_demand.py"],
              "units": ["deploy/hosts/edge-node/pi-asr.service:pi-asr.service"],
              "on_demand_policy": {
                "allowed_paths": ["/opt/npu-vision/fluxibri-on-demand", "/opt/npu-vision/on_demand.py"],
                "python_fallback_target": "/opt/npu-vision/on_demand.py",
                "resident_units": {"pi-asr.service": "pi-asr.py"}
              }
            }""")
            asr = host / "pi-asr.service"
            asr.write_text("[Service]\nExecStart=/opt/voice/asr/.venv/bin/python /opt/voice/pi-asr.py\n")
            worker = host / "npu-vision.service"
            worker.write_text("[Service]\nExecStart=/usr/bin/python3 /opt/npu-vision/on_demand.py --port 8082\n")
            self.assertEqual(check_ports.on_demand_problems(root), [])
            worker.write_text("[Service]\nExecStart=/usr/bin/python3 /opt/other/on_demand.py --port 8082\n")
            problems = check_ports.on_demand_problems(root)
            self.assertTrue(any("edge-node units must all use /opt/npu-vision/fluxibri-on-demand or /opt/npu-vision/on_demand.py" in item
                            for item in problems), problems)
            asr.write_text("[Service]\nExecStart=/usr/bin/python3 /opt/npu-vision/on_demand.py --port 8086\n")
            problems = check_ports.on_demand_problems(root)
            self.assertTrue(any("pi-asr.service must stay resident" in item for item in problems), problems)

    def test_manifest_check_validates_retired_units(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            host = root / "deploy" / "hosts" / "x"
            host.mkdir(parents=True)
            profile = host / "install.json"
            profile.write_text("""{
              "device": "x", "root": "$HOME/fluxibri_core", "scope": "user", "sudo": false,
              "probe": "true",
              "retired_units": ["fluxibri-worker@old.service", "legacy-cpu.service"]
            }""")
            self.assertEqual(check_ports.manifest_problems(root), [])
            profile.write_text(profile.read_text().replace("legacy-cpu.service", "bad;rm -rf /"))
            problems = check_ports.manifest_problems(root)
            self.assertTrue(any("retired_units must be a list" in item for item in problems), problems)

    def test_repository_profiles_and_pi_proxy_paths_are_consistent(self):
        root = Path(__file__).resolve().parents[1]
        self.assertEqual(check_ports.manifest_problems(root), [])
        self.assertEqual(check_ports.on_demand_problems(root), [])


if __name__ == "__main__":
    unittest.main()
