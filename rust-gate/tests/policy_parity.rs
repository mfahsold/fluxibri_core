//! Compare the incremental Rust text policy with the production Python policy.
//! This does not test exporter freshness, routing, or the HTTP gate.

use fluxibri_gate::policy::{Models, Policy, Signals};
use serde_json::{json, Value};
use std::io::Write;
use std::process::{Command, Stdio};

#[test]
fn text_policy_matches_python_across_boundaries() {
    let policy = Policy {
        allow_cheap_grid: true,
        ..Policy::default()
    };
    let models = Models {
        small: "small-fixture".into(),
        large: "large-fixture".into(),
    };
    let mut cases = Vec::new();
    let mut rust_results = Vec::new();
    for pv in [
        0.0, 49.9, 50.0, 199.9, 200.0, 549.9, 550.0, 999.9, 1000.0, 1000.05, 1000.15, 1300.0,
    ] {
        for soc in [0.0, 30.0, 69.9, 70.0, 100.0] {
            for price in [None, Some(-0.02), Some(0.15), Some(0.16)] {
                for job in ["interactive", "background"] {
                    let signals = Signals {
                        pv_w: pv,
                        load_w: 0.0,
                        battery_soc: soc,
                        battery_charge_w: 0.0,
                        price_eur_kwh: price,
                        ..Default::default()
                    };
                    cases.push(json!({"signals": signals, "job": job}));
                    rust_results.push(
                        serde_json::to_value(policy.decide_with_models(&signals, job, &models))
                            .unwrap(),
                    );
                }
            }
        }
    }
    for (pv, load, charge) in [
        (500.0, 120.0, 12.5),
        (0.0, 120.0, 4.0),
        (600.15, 110.0, 20.0),
    ] {
        let signals = Signals {
            pv_w: pv,
            load_w: load,
            battery_soc: 30.0,
            battery_charge_w: charge,
            price_eur_kwh: None,
            ..Default::default()
        };
        cases.push(json!({"signals": signals, "job": "interactive"}));
        rust_results.push(
            serde_json::to_value(policy.decide_with_models(&signals, "interactive", &models))
                .unwrap(),
        );
    }
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let python = "import json,sys\nfrom dataclasses import asdict\nfrom powergate.policy import Signals,Policy,decide\ncases=json.load(sys.stdin)\np=Policy(allow_cheap_grid=True)\nmodels={'small':'small-fixture','large':'large-fixture'}\nprint(json.dumps([asdict(decide(Signals(**c['signals']),p,models,c['job'])) for c in cases]))\n";
    let mut child = Command::new("python3")
        .current_dir(root)
        .arg("-c")
        .arg(python)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child
        .stdin
        .take()
        .unwrap()
        .write_all(serde_json::to_string(&cases).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Vec<Value> = serde_json::from_slice(&output.stdout).unwrap();
    assert_eq!(reference.len(), rust_results.len());
    for (index, (actual, expected)) in rust_results.iter().zip(&reference).enumerate() {
        assert_eq!(actual, expected, "policy mismatch for {}", cases[index]);
    }
}

#[test]
fn burst_policy_json_validation_matches_python() {
    let cases = vec![
        r#"{}"#,
        r#"{"burst_min_surplus_w": 0}"#,
        r#"{"burst_min_surplus_w": 0.0}"#,
        r#"{"burst_min_surplus_w": 500}"#,
        r#"{"burst_min_surplus_w": 725.5}"#,
        r#"{"burst_min_surplus_w": -0.1}"#,
        r#"{"burst_min_surplus_w": -500}"#,
        r#"{"burst_min_surplus_w": null}"#,
        r#"{"burst_min_surplus_w": "500"}"#,
        r#"{"burst_min_surplus_w": true}"#,
        r#"{"burst_min_surplus_w": false}"#,
        r#"{"burst_min_surplus_w": []}"#,
        r#"{"burst_min_surplus_w": {}}"#,
        r#"{"burst_min_surplus_w": NaN}"#,
        r#"{"burst_min_surplus_w": Infinity}"#,
        r#"{"burst_min_surplus_w": -Infinity}"#,
    ];
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let script = r#"import json, sys
from powergate.policy import policy_from_json
out = []
for raw in json.load(sys.stdin):
    try:
        policy = policy_from_json(raw)
        if policy.validate():
            out.append({"ok": False})
        else:
            out.append({"ok": True, "burst_min_surplus_w": float(policy.burst_min_surplus_w)})
    except (ValueError, json.JSONDecodeError):
        out.append({"ok": False})
print(json.dumps(out))
"#;
    let mut child = Command::new("python3")
        .current_dir(root)
        .arg("-c")
        .arg(script)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child
        .stdin
        .take()
        .unwrap()
        .write_all(serde_json::to_string(&cases).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Vec<Value> = serde_json::from_slice(&output.stdout).unwrap();
    assert_eq!(reference.len(), cases.len());
    for (idx, raw) in cases.iter().enumerate() {
        let actual = match serde_json::from_str::<Policy>(raw) {
            Ok(policy) if policy.validate().is_empty() => {
                json!({"ok": true, "burst_min_surplus_w": policy.burst_min_surplus_w})
            }
            _ => json!({"ok": false}),
        };
        assert_eq!(actual, reference[idx], "burst policy mismatch for {raw}");
    }
}

#[test]
fn green_grid_policy_decisions_and_json_validation_match_python() {
    let models = Models {
        small: "small-fixture".into(),
        large: "large-fixture".into(),
    };
    let mut cases = Vec::new();
    let mut rust_results = Vec::new();
    for allow_green_grid in [false, true] {
        for allow_cheap_grid in [false, true] {
            let policy = Policy {
                allow_green_grid,
                allow_cheap_grid,
                ..Policy::default()
            };
            for pv in [0.0, 220.0] {
                for soc in [10.0, 75.0] {
                    for ren in [None, Some(74.9), Some(75.0)] {
                        for co2 in [None, Some(150.0), Some(150.1)] {
                            for sprice in [None, Some(-0.05), Some(0.05), Some(0.06)] {
                                for price in [None, Some(0.10)] {
                                    for job in ["interactive", "background"] {
                                        let signals = Signals {
                                            pv_w: pv,
                                            load_w: 120.0,
                                            battery_soc: soc,
                                            battery_charge_w: 0.0,
                                            price_eur_kwh: price,
                                            grid_renewable_pct: ren,
                                            grid_co2_g_kwh: co2,
                                            surplus_price_eur_kwh: sprice,
                                        };
                                        cases.push(json!({
                                            "allow_green_grid": allow_green_grid,
                                            "allow_cheap_grid": allow_cheap_grid,
                                            "signals": signals,
                                            "job": job,
                                        }));
                                        rust_results.push(
                                            serde_json::to_value(
                                                policy.decide_with_models(&signals, job, &models),
                                            )
                                            .unwrap(),
                                        );
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let script = r#"import json, sys
from dataclasses import asdict
from powergate.policy import Signals, Policy, decide
models = {"small": "small-fixture", "large": "large-fixture"}
out = []
for c in json.load(sys.stdin):
    p = Policy(allow_green_grid=c["allow_green_grid"], allow_cheap_grid=c["allow_cheap_grid"])
    out.append(asdict(decide(Signals(**c["signals"]), p, models, c["job"])))
print(json.dumps(out))
"#;
    let mut child = Command::new("python3")
        .current_dir(root)
        .arg("-c")
        .arg(script)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child
        .stdin
        .take()
        .unwrap()
        .write_all(serde_json::to_string(&cases).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python green-grid reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Vec<Value> = serde_json::from_slice(&output.stdout).unwrap();
    assert_eq!(reference.len(), rust_results.len());
    for (index, (actual, expected)) in rust_results.iter().zip(&reference).enumerate() {
        assert_eq!(actual, expected, "green-grid parity mismatch for {}", cases[index]);
    }

    // POLICY_JSON validation parity for all 4 green-grid fields.
    let json_cases = vec![
        r#"{}"#,
        r#"{"allow_green_grid": true, "green_grid_min_renewable_pct": 0, "green_grid_max_co2_g_kwh": 0, "green_grid_max_price_eur_kwh": -0.05}"#,
        r#"{"allow_green_grid": false, "green_grid_min_renewable_pct": 100, "green_grid_max_co2_g_kwh": 250.5, "green_grid_max_price_eur_kwh": 0.12}"#,
        r#"{"allow_green_grid": "true"}"#,
        r#"{"allow_green_grid": 1}"#,
        r#"{"green_grid_min_renewable_pct": -0.1}"#,
        r#"{"green_grid_min_renewable_pct": 100.1}"#,
        r#"{"green_grid_min_renewable_pct": true}"#,
        r#"{"green_grid_min_renewable_pct": NaN}"#,
        r#"{"green_grid_max_co2_g_kwh": -0.1}"#,
        r#"{"green_grid_max_co2_g_kwh": Infinity}"#,
        r#"{"green_grid_max_price_eur_kwh": NaN}"#,
        r#"{"green_grid_max_price_eur_kwh": -Infinity}"#,
        r#"{"green_grid_max_price_eur_kwh": "0.05"}"#,
        r#"{"green_grid_extra": 1}"#,
    ];
    let val_script = r#"import json, sys
from powergate.policy import policy_from_json
out = []
for raw in json.load(sys.stdin):
    try:
        p = policy_from_json(raw)
        if p.validate():
            out.append({"ok": False})
        else:
            out.append({
                "ok": True,
                "allow_green_grid": p.allow_green_grid,
                "min_ren": float(p.green_grid_min_renewable_pct),
                "max_co2": float(p.green_grid_max_co2_g_kwh),
                "max_price": float(p.green_grid_max_price_eur_kwh),
            })
    except (ValueError, json.JSONDecodeError):
        out.append({"ok": False})
print(json.dumps(out))
"#;
    let mut child = Command::new("python3")
        .current_dir(root)
        .arg("-c")
        .arg(val_script)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child
        .stdin
        .take()
        .unwrap()
        .write_all(serde_json::to_string(&json_cases).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python validation reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let val_ref: Vec<Value> = serde_json::from_slice(&output.stdout).unwrap();
    for (idx, raw) in json_cases.iter().enumerate() {
        let actual = match serde_json::from_str::<Policy>(raw) {
            Ok(p) if p.validate().is_empty() => json!({
                "ok": true,
                "allow_green_grid": p.allow_green_grid,
                "min_ren": p.green_grid_min_renewable_pct,
                "max_co2": p.green_grid_max_co2_g_kwh,
                "max_price": p.green_grid_max_price_eur_kwh,
            }),
            _ => json!({"ok": false}),
        };
        assert_eq!(actual, val_ref[idx], "green-grid JSON validation mismatch for {raw}");
    }
}
