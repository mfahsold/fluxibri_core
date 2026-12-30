"""Replay admission and conserve energy across simulated work and failures."""

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from fluxibri.gate_config import Policy
from scripts.plant_sim import DAY_S, Plant, PolicyReplay


class PlantTest(unittest.TestCase):
    def test_household_appliances_recur_on_a_new_seeded_day(self):
        def morning_loads(seed):
            plant = Plant(seed=seed)
            samples = []
            for _ in range(2):
                plant.advance_weather_and_load(7 * 3600 + 4 * 60 - plant.t)
                samples.append(plant.house_w)
                plant.advance_weather_and_load(DAY_S - plant.t)
                self.assertLess(plant.house_w, 110)
            self.assertEqual(plant.day, 2)
            return samples

        first, second = morning_loads(7)
        self.assertGreater(first, 1800)
        self.assertGreater(second, 1800)
        self.assertNotEqual(first, second)
        self.assertEqual([first, second], morning_loads(7))

    def test_battery_dispatch_respects_conversion_loss_and_storage_limits(self):
        plant = Plant(battery_kwh=1, battery_target_soc=60, battery_floor_soc=25,
                      charge_efficiency=0.8, discharge_efficiency=0.9)
        plant.pv_w, plant.house_w = 1200, 100
        self.assertEqual(plant.soc_wh, 300)
        charge = plant.dispatch(3600)
        self.assertAlmostEqual(charge.charge_w, 375)
        self.assertAlmostEqual(charge.grid_export_w, 725)
        self.assertAlmostEqual(charge.stored_delta_wh, 300)
        plant.apply(charge)
        self.assertAlmostEqual(plant.soc_wh, 600)

        plant.pv_w, plant.house_w = 0, 450
        discharge = plant.dispatch(3600, inference_w=100)
        self.assertAlmostEqual(discharge.discharge_w, 315)
        self.assertAlmostEqual(discharge.grid_import_w, 235)
        plant.apply(discharge)
        self.assertAlmostEqual(plant.soc_wh, 250)
        self.assertAlmostEqual(plant.load_w, 235)

    def test_replay_closes_on_invalid_and_repeated_stale_samples(self):
        with PolicyReplay(Policy(), "background", 10) as replay:
            self.assertEqual(replay.evaluate(0, None).reason, "stale power signal")
            self.assertTrue(replay.evaluate(1, {"pv_w": 2000, "ts": 1}).allowed)
            self.assertTrue(replay.evaluate(11, None).allowed)
            self.assertFalse(replay.evaluate(12, {"pv_w": 2000, "ts": 1}).allowed)
            self.assertTrue(replay.evaluate(13, {"pv_w": 2000, "ts": 13}).allowed)
            self.assertFalse(replay.evaluate(14, {"pv_w": "broken"}).allowed)
            self.assertFalse(replay.evaluate(15, None).allowed)
            self.assertFalse(replay.evaluate(16, {"pv_w": 2000, "ts": 12}).allowed)
            self.assertTrue(replay.evaluate(17, {"pv_w": 2000}).allowed)


class ExperimentTest(unittest.TestCase):
    def run_simulator(self, *args):
        script = Path(__file__).with_name("plant_sim.py")
        result = subprocess.run([sys.executable, str(script), *args],
                                capture_output=True, text=True, check=True)
        return json.loads(result.stdout)

    def test_synthetic_trace_replays_identical_decisions_from_file(self):
        original = self.run_simulator("--replay", "--scenario", "transitions", "--details")
        trace = original["trace"]
        self.assertEqual([row["at_s"] for row in trace if row["allowed"]], [30, 120, 150, 210])
        self.assertEqual(trace[6]["reason"], "stale power signal")
        self.assertIsNone(trace[6]["signals"])
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "trace.jsonl"
            path.write_text("".join(json.dumps({"at_s": row["at_s"], "signals": row["signals"]})
                                    + "\n" for row in trace), encoding="utf-8")
            replay = self.run_simulator("--replay", "--trace", str(path), "--details")
        self.assertEqual(replay["trace"], trace)

    def test_closed_loop_power_continues_across_a_cloud_and_caps_at_the_floor(self):
        flags = ("--closed-loop", "--scenario", "transitions", "--details", "--start-soc", "5",
                 "--inference-seconds", "120")
        result = self.run_simulator(*flags, "--inference-w", "400")
        control = self.run_simulator(*flags, "--inference-w", "0")
        energy = result["energy_wh"]
        self.assertEqual(result["starts"], 2)
        self.assertEqual(result["completions"], 1)
        self.assertEqual(result["dispatch_blocks"]["busy"], 4)
        cloud = result["trace"][2]
        self.assertFalse(cloud["allowed"])
        self.assertEqual(cloud["flow"]["inference_w"], 400)
        self.assertEqual(energy["inference_wh"], 20)
        self.assertEqual(energy["ac_balance_error_wh"], 0)
        self.assertEqual(energy["battery_balance_error_wh"], 0)
        self.assertGreater(energy["battery_loss_wh"], 0)
        self.assertGreater(energy["grid_import_wh"], control["energy_wh"]["grid_import_wh"])
        self.assertLess(result["final_soc"], control["final_soc"])
        self.assertGreaterEqual(result["final_soc"], 5)

    def test_closed_loop_checks_configured_draw_before_start(self):
        result = self.run_simulator("--closed-loop", "--scenario", "transitions",
                                    "--inference-w", "2000")
        self.assertEqual(result["policy_allowed"], 4)
        self.assertEqual(result["dispatch_blocks"]["draw exceeds surplus"], 4)
        self.assertEqual(result["starts"], 0)
        self.assertEqual(result["energy_wh"]["inference_wh"], 0)


if __name__ == "__main__":
    unittest.main()
