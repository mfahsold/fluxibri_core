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
