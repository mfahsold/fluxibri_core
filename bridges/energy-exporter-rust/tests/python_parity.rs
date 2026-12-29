//! Cross-language parity tests comparing `fluxibri_energy_exporter` (Rust) against
//! the stdlib reference `scripts/grid_energy_exporter.py` on shared golden JSON fixtures.

use fluxibri_energy_exporter::cache::{FetcherFn, GridEnergyCache, SourceKind, SourceSpec};
use fluxibri_energy_exporter::http_client::FetchError;
use fluxibri_energy_exporter::parsers::{
    merge_readings_default, parse_awattar, parse_energy_charts, parse_evcc, parse_smard_price,
    parse_smard_renewable_share,
};
use fluxibri_energy_exporter::url_util::{redact_url, validate_bind_host, validate_upstream_url};
use serde_json::{json, Value};
use std::io::Write;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::sync::{Arc, Mutex};

const NOW: f64 = 1_767_000_000.0; // 2025-12-29T09:20:00Z

fn repo_root() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap()
        .parent()
        .unwrap()
        .to_path_buf()
}

fn run_python(script: &str, input: &Value) -> Value {
    let mut child = Command::new("python3")
        .current_dir(repo_root())
        .arg("-c")
        .arg(script)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .expect("spawn python3");
    child
        .stdin
        .take()
        .unwrap()
        .write_all(serde_json::to_string(input).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    serde_json::from_slice(&output.stdout).expect("parse python JSON output")
}

fn json_approx_equal(a: &Value, b: &Value) -> bool {
    match (a, b) {
        (Value::Null, Value::Null) => true,
        (Value::Bool(x), Value::Bool(y)) => x == y,
        (Value::String(x), Value::String(y)) => x == y,
        (Value::Number(x), Value::Number(y)) => match (x.as_f64(), y.as_f64()) {
            (Some(fx), Some(fy)) => (fx - fy).abs() <= 1e-9,
            _ => x == y,
        },
        (Value::Array(xa), Value::Array(ya)) => {
            xa.len() == ya.len()
                && xa
                    .iter()
                    .zip(ya.iter())
                    .all(|(x, y)| json_approx_equal(x, y))
        }
        (Value::Object(xm), Value::Object(ym)) => {
            xm.len() == ym.len()
                && xm.iter().all(|(k, xv)| {
                    ym.get(k)
                        .is_some_and(|yv| json_approx_equal(xv, yv))
                })
        }
        _ => false,
    }
}

#[test]
fn energy_charts_parser_matches_python_on_golden_fixtures() {
    let cases = vec![
        json!({"unix_seconds": [NOW - 1800.0, NOW - 900.0, NOW, NOW + 900.0], "ren_share": [71.2, 78.5, 82.4, 91.0]}),
        json!({"unix_seconds": [NOW - 600.0, NOW], "share": [64.5, null]}),
        json!({"unix_seconds": [(NOW * 1000.0) as i64], "ren_share": [0.0]}),
        json!({"unix_seconds": ["2025-12-29T09:20:00Z"], "ren_share": [100.0]}),
        json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, -0.1]}),
        json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, 100.1]}),
        json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, true]}),
        json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, "nan"]}),
        json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, "high"]}),
        json!({"unix_seconds": [NOW - 901.0], "ren_share": [80.0]}),
        json!({"unix_seconds": [NOW + 300.0], "ren_share": [80.0]}),
        json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0]}),
        json!({}),
        json!([]),
        json!({"unix_seconds": [], "ren_share": []}),
        json!({"unix_seconds": [NOW], "ren_share": [null]}),
    ];

    let script = format!(
        r#"import json, sys
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
out = []
for payload in json.load(sys.stdin):
    try:
        out.append({{"ok": exp.parse_energy_charts(payload, now_s={NOW}, max_age_s=900.0)}})
    except ValueError as exc:
        out.append({{"err": str(exc)}})
print(json.dumps(out))
"#
    );
    let py_results = run_python(&script, &Value::Array(cases.clone()));
    let py_arr = py_results.as_array().unwrap();

    for (idx, (payload, py_res)) in cases.iter().zip(py_arr.iter()).enumerate() {
        let rust_res = parse_energy_charts(payload, NOW, 900.0);
        if let Some(py_ok) = py_res.get("ok") {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("case {idx} Rust err '{e}', Python ok {py_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, py_ok),
                "case {idx} mismatch: Rust={rust_ok} vs Python={py_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "case {idx} Rust succeeded ({rust_res:?}), Python errored ({py_res})"
            );
        }
    }
}

#[test]
fn smard_renewable_and_price_parsers_match_python_on_golden_fixtures() {
    let ren_cases = vec![
        // Valid quarter-hour with trailing nulls & future buckets
        json!([
            {"series": [[((NOW - 1800.0) * 1000.0) as i64, 2800.0], [((NOW - 900.0) * 1000.0) as i64, 3296.0], [(NOW * 1000.0) as i64, null], [((NOW + 900.0) * 1000.0) as i64, null]]},
            {"series": [[((NOW - 1800.0) * 1000.0) as i64, 4000.0], [((NOW - 900.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, null], [((NOW + 900.0) * 1000.0) as i64, null]]}
        ]),
        // Asymmetric trailing null + net-export clamp at 100%
        json!([
            {"series": [[((NOW - 900.0) * 1000.0) as i64, 5200.0], [(NOW * 1000.0) as i64, 5300.0]]},
            {"series": [[((NOW - 900.0) * 1000.0) as i64, 4800.0], [(NOW * 1000.0) as i64, null]]}
        ]),
        // Zero renewable generation = 0.0%
        json!([
            {"series": [[(NOW * 1000.0) as i64, 0.0]]},
            {"series": [[(NOW * 1000.0) as i64, 4000.0]]}
        ]),
        // Identical duplicate timestamp (int vs float) accepted
        json!([
            {"series": [[(NOW * 1000.0) as i64, 1000], [(NOW * 1000.0) as i64, 1000.0]]},
            {"series": [[(NOW * 1000.0) as i64, 4000.0]]}
        ]),
        // Conflicting duplicate timestamp rejected
        json!([
            {"series": [[(NOW * 1000.0) as i64, 1000.0], [(NOW * 1000.0) as i64, 2000.0]]},
            {"series": [[(NOW * 1000.0) as i64, 4000.0]]}
        ]),
        // Zero total at latest slot (never fall back)
        json!([
            {"series": [[((NOW - 900.0) * 1000.0) as i64, 3000.0], [(NOW * 1000.0) as i64, 3000.0]]},
            {"series": [[((NOW - 900.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, 0.0]]}
        ]),
        // Zero total behind trailing null renewable peer
        json!([
            {"series": [[((NOW - 900.0) * 1000.0) as i64, 3000.0], [(NOW * 1000.0) as i64, null]]},
            {"series": [[((NOW - 900.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, 0.0]]}
        ]),
        // Negative total & negative renewable
        json!([
            {"series": [[(NOW * 1000.0) as i64, 3000.0]]},
            {"series": [[(NOW * 1000.0) as i64, -50.0]]}
        ]),
        json!([
            {"series": [[(NOW * 1000.0) as i64, -1.0]]},
            {"series": [[(NOW * 1000.0) as i64, 4000.0]]}
        ]),
        // Stale, future-only, disjoint, all-null, bool, NaN string
        json!([
            {"series": [[((NOW - 901.0) * 1000.0) as i64, 3000.0], [(NOW * 1000.0) as i64, null]]},
            {"series": [[((NOW - 901.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, null]]}
        ]),
        json!([
            {"series": [[((NOW + 900.0) * 1000.0) as i64, 3000.0]]},
            {"series": [[((NOW + 900.0) * 1000.0) as i64, 4000.0]]}
        ]),
        json!([
            {"series": [[((NOW - 600.0) * 1000.0) as i64, 3000.0]]},
            {"series": [[((NOW - 300.0) * 1000.0) as i64, 4000.0]]}
        ]),
        json!([
            {"series": [[(NOW * 1000.0) as i64, true]]},
            {"series": [[(NOW * 1000.0) as i64, 4000.0]]}
        ]),
        json!([
            {"series": [[(NOW * 1000.0) as i64, "nan"]]},
            {"series": [[(NOW * 1000.0) as i64, 4000.0]]}
        ]),
    ];

    let ren_script = format!(
        r#"import json, sys
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
out = []
for ren, tot in json.load(sys.stdin):
    try:
        out.append({{"ok": exp.parse_smard_renewable_share(ren, tot, now_s={NOW}, max_age_s=900.0)}})
    except ValueError as exc:
        out.append({{"err": str(exc)}})
print(json.dumps(out))
"#
    );
    let py_ren = run_python(&ren_script, &Value::Array(ren_cases.clone()));
    for (idx, (pair, py_res)) in ren_cases
        .iter()
        .zip(py_ren.as_array().unwrap().iter())
        .enumerate()
    {
        let arr = pair.as_array().unwrap();
        let rust_res = parse_smard_renewable_share(&arr[0], &arr[1], NOW, 900.0);
        if let Some(py_ok) = py_res.get("ok") {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("smard-ren case {idx} Rust err '{e}', Py ok {py_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, py_ok),
                "smard-ren case {idx}: Rust={rust_ok} vs Py={py_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "smard-ren case {idx}: Rust ok ({rust_res:?}), Py err ({py_res})"
            );
        }
    }

    let price_cases = vec![
        json!({"series": [[((NOW - 1800.0) * 1000.0) as i64, 42.3], [((NOW - 900.0) * 1000.0) as i64, -15.5], [(NOW * 1000.0) as i64, null], [((NOW + 3600.0) * 1000.0) as i64, 98.7]]}),
        json!({"series": [[(NOW * 1000.0) as i64, 42.3]]}),
        json!({"series": [[(NOW * 1000.0) as i64, -0.0]]}),
        json!({"series": [[(NOW * 1000.0) as i64, 12.3455]]}),
        json!({"series": [[((NOW - 901.0) * 1000.0) as i64, -10.0], [(NOW * 1000.0) as i64, null]]}),
        json!({"series": [[((NOW - 300.0) * 1000.0) as i64, 10.0], [(NOW * 1000.0) as i64, true]]}),
        json!({"series": [[(NOW * 1000.0) as i64, "inf"]]}),
        json!({}),
        json!({"series": []}),
        json!({"series": [[((NOW + 900.0) * 1000.0) as i64, 10.0]]}),
        json!({"series": [[(NOW * 1000.0) as i64, null]]}),
    ];
    let price_script = format!(
        r#"import json, sys
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
out = []
for payload in json.load(sys.stdin):
    try:
        out.append({{"ok": exp.parse_smard_price(payload, now_s={NOW}, max_age_s=900.0)}})
    except ValueError as exc:
        out.append({{"err": str(exc)}})
print(json.dumps(out))
"#
    );
    let py_price = run_python(&price_script, &Value::Array(price_cases.clone()));
    for (idx, (payload, py_res)) in price_cases
        .iter()
        .zip(py_price.as_array().unwrap().iter())
        .enumerate()
    {
        let rust_res = parse_smard_price(payload, NOW, 900.0);
        if let Some(py_ok) = py_res.get("ok") {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("smard-price case {idx} Rust err '{e}', Py ok {py_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, py_ok),
                "smard-price case {idx}: Rust={rust_ok} vs Py={py_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "smard-price case {idx}: Rust ok ({rust_res:?}), Py err ({py_res})"
            );
        }
    }
}

#[test]
fn awattar_and_evcc_parsers_match_python_on_golden_fixtures() {
    let aw_cases = vec![
        json!({
            "object": "list",
            "data": [
                {"start_timestamp": ((NOW - 3600.0) * 1000.0) as i64, "end_timestamp": (NOW * 1000.0) as i64, "marketprice": 42.0, "unit": "Eur/MWh"},
                {"start_timestamp": (NOW * 1000.0) as i64, "end_timestamp": ((NOW + 3600.0) * 1000.0) as i64, "marketprice": -12.0, "unit": "Eur/MWh"}
            ]
        }),
        json!({"data": [{"start_timestamp": NOW - 60.0, "end_timestamp": NOW + 3540.0, "marketprice": -0.0}]}),
        json!({"data": [{"start_timestamp": ((NOW - 7200.0) * 1000.0) as i64, "end_timestamp": (NOW * 1000.0) as i64, "marketprice": 15.0}]}),
        json!({"data": [{"start_timestamp": ((NOW + 1.0) * 1000.0) as i64, "end_timestamp": ((NOW + 3600.0) * 1000.0) as i64, "marketprice": 15.0}]}),
        json!({"data": [{"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": 10.0, "unit": "ct/kWh"}]}),
        json!({"data": [{"start_timestamp": NOW + 10.0, "end_timestamp": NOW - 10.0, "marketprice": 10.0}]}),
        json!({"data": [{"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": true}]}),
        json!({"data": [
            {"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": 10.0},
            {"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": 20.0}
        ]}),
        json!({}),
        json!({"data": []}),
    ];
    let aw_script = format!(
        r#"import json, sys
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
out = []
for payload in json.load(sys.stdin):
    try:
        out.append({{"ok": exp.parse_awattar(payload, now_s={NOW}, max_age_s=900.0)}})
    except ValueError as exc:
        out.append({{"err": str(exc)}})
print(json.dumps(out))
"#
    );
    let py_aw = run_python(&aw_script, &Value::Array(aw_cases.clone()));
    for (idx, (payload, py_res)) in aw_cases
        .iter()
        .zip(py_aw.as_array().unwrap().iter())
        .enumerate()
    {
        let rust_res = parse_awattar(payload, NOW, 900.0);
        if let Some(py_ok) = py_res.get("ok") {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("awattar case {idx} Rust err '{e}', Py ok {py_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, py_ok),
                "awattar case {idx}: Rust={rust_ok} vs Py={py_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "awattar case {idx}: Rust ok ({rust_res:?}), Py err ({py_res})"
            );
        }
    }

    let evcc_cases = vec![
        json!({"pvPower": 640.0, "homePower": 180.0, "batterySoc": 72.5, "batteryPower": -210.0, "tariffGrid": 0.18, "tariffCo2": 95.0}),
        json!({"result": {"pvPower": 0.0, "homePower": 240.0, "batterySoc": 40.0, "batteryPower": 190.0, "tariffCo2": null, "updated": "2025-12-29T09:20:00Z"}}),
        json!({"pvPower": 100.0, "updated_at": "2025-12-29T10:20:00+01:00"}),
        json!({"pvPower": 100.0, "ts": NOW + 4.0}),
        json!({"pvPower": 100.0, "ts": NOW + 6.0}),
        json!({"pvPower": 100.0, "ts": NOW - 901.0}),
        json!({}),
        json!({"result": {}}),
        json!({"pvPower": -1.0}),
        json!({"batterySoc": 101.0}),
        json!({"tariffCo2": -5.0}),
        json!({"homePower": "nan"}),
    ];
    let evcc_script = format!(
        r#"import json, sys
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
out = []
for payload in json.load(sys.stdin):
    try:
        out.append({{"ok": exp.parse_evcc(payload, now_s={NOW}, max_age_s=900.0)}})
    except ValueError as exc:
        out.append({{"err": str(exc)}})
print(json.dumps(out))
"#
    );
    let py_evcc = run_python(&evcc_script, &Value::Array(evcc_cases.clone()));
    for (idx, (payload, py_res)) in evcc_cases
        .iter()
        .zip(py_evcc.as_array().unwrap().iter())
        .enumerate()
    {
        let rust_res = parse_evcc(payload, NOW, 900.0);
        if let Some(py_ok) = py_res.get("ok") {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("evcc case {idx} Rust err '{e}', Py ok {py_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, py_ok),
                "evcc case {idx}: Rust={rust_ok} vs Py={py_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "evcc case {idx}: Rust ok ({rust_res:?}), Py err ({py_res})"
            );
        }
    }
}

#[test]
fn url_redaction_bind_host_merge_and_hybrid_cache_match_python() {
    // 1. Host & URL validation + redaction parity.
    let hosts = json!([
        ["127.0.0.1", false],
        ["localhost", false],
        ["::1", false],
        ["0.0.0.0", false],
        ["0.0.0.0", true],
        ["::", false],
        ["192.0.2.10", false],
        ["example.com", false],
        ["example.com", true]
    ]);
    let urls = json!([
        "https://user:secret@api.example.org/signal?token=abc123#frag",
        "http://user:secret@127.0.0.1:9999/smard-ren?token=rensecret",
        "http://[::1]:9102/energy?a=1",
        "http://127.0.0.1:7070/api/state",
        "ftp://127.0.0.1/x"
    ]);
    let util_script = r#"import json, sys
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
data = json.load(sys.stdin)
host_out = []
for h, allow in data["hosts"]:
    try:
        host_out.append({"ok": exp.validate_bind_host(h, allow_non_loopback=allow)})
    except ValueError:
        host_out.append({"err": True})
url_out = []
for u in data["urls"]:
    try:
        valid = exp.validate_upstream_url(u)
        url_out.append({"ok": valid, "redacted": exp.redact_url(u)})
    except ValueError:
        url_out.append({"err": True, "redacted": exp.redact_url(u)})
print(json.dumps({"hosts": host_out, "urls": url_out}))
"#;
    let py_util = run_python(util_script, &json!({"hosts": hosts, "urls": urls}));
    for (idx, item) in hosts.as_array().unwrap().iter().enumerate() {
        let h = item[0].as_str().unwrap();
        let allow = item[1].as_bool().unwrap();
        let py_item = &py_util["hosts"][idx];
        let rust_res = validate_bind_host(h, allow);
        if let Some(py_ok) = py_item.get("ok").and_then(Value::as_str) {
            assert_eq!(rust_res.unwrap(), py_ok, "host case {idx}");
        } else {
            assert!(rust_res.is_err(), "host case {idx} expected err");
        }
    }
    for (idx, item) in urls.as_array().unwrap().iter().enumerate() {
        let u = item.as_str().unwrap();
        let py_item = &py_util["urls"][idx];
        let rust_valid = validate_upstream_url(u);
        if let Some(py_ok) = py_item.get("ok").and_then(Value::as_str) {
            assert_eq!(rust_valid.unwrap(), py_ok, "url valid case {idx}");
            assert_eq!(
                redact_url(u),
                py_item["redacted"].as_str().unwrap(),
                "url redact case {idx}"
            );
        } else {
            assert!(rust_valid.is_err(), "url valid case {idx} expected err");
        }
    }

    // 2. Hybrid merge parity (grid-only renter + hybrid evcc/ec/awattar).
    let evcc = parse_evcc(
        &json!({"pvPower": 520.0, "homePower": 140.0, "batterySoc": 61.0, "batteryPower": -80.0, "tariffGrid": 0.18, "tariffCo2": 95.0}),
        NOW,
        900.0,
    )
    .unwrap();
    let ec = parse_energy_charts(
        &json!({"unix_seconds": [NOW - 60.0], "ren_share": [82.4]}),
        NOW,
        900.0,
    )
    .unwrap();
    let aw = parse_awattar(
        &json!({"data": [{"start_timestamp": NOW - 60.0, "end_timestamp": NOW + 3540.0, "marketprice": -12.0}]}),
        NOW,
        900.0,
    )
    .unwrap();
    let rust_grid_only = merge_readings_default(&[ec.clone(), aw.clone()])
        .unwrap()
        .to_json();
    let rust_hybrid = merge_readings_default(&[evcc.clone(), ec.clone(), aw.clone()])
        .unwrap()
        .to_json();

    let merge_script = r#"import json, sys
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
data = json.load(sys.stdin)
print(json.dumps({
    "grid_only": exp.merge_readings(data["grid_only"]),
    "hybrid": exp.merge_readings(data["hybrid"]),
}))
"#;
    let py_merge = run_python(
        merge_script,
        &json!({
            "grid_only": [ec.to_json(), aw.to_json()],
            "hybrid": [evcc.to_json(), ec.to_json(), aw.to_json()]
        }),
    );
    assert!(json_approx_equal(&rust_grid_only, &py_merge["grid_only"]));
    assert!(json_approx_equal(&rust_hybrid, &py_merge["hybrid"]));

    // 3. Multi-step fail-closed cache timeline parity (CO2 veto + transient grace + stale + bad JSON).
    let steps = vec![
        (NOW, "ok"),
        (NOW + 400.0, "net_error"),
        (NOW + 901.0, "net_error"),
        (NOW + 910.0, "ok"),
        (NOW + 1220.0, "bad_json"),
    ];

    let now_cell = Arc::new(Mutex::new(NOW));
    let mode_cell = Arc::new(Mutex::new("ok".to_string()));
    let nf = now_cell.clone();
    let mf = mode_cell.clone();
    let fetcher: FetcherFn = Arc::new(move |url, _| {
        let t = *nf.lock().unwrap();
        if url.ends_with("/evcc") {
            match mf.lock().unwrap().as_str() {
                "net_error" => return Err(FetchError::Transport("down".into())),
                "bad_json" => return Err(FetchError::Data("malformed".into())),
                _ => {
                    return Ok(json!({
                        "pvPower": 0.0,
                        "homePower": 120.0,
                        "tariffCo2": 300.0
                    }));
                }
            }
        }
        if url.ends_with("/ec") {
            return Ok(json!({"unix_seconds": [t - 300.0, t], "ren_share": [80.0, 85.0]}));
        }
        Ok(json!({
            "data": [{
                "start_timestamp": ((NOW - 600.0) * 1000.0) as i64,
                "end_timestamp": ((NOW + 7200.0) * 1000.0) as i64,
                "marketprice": -20.0,
                "unit": "Eur/MWh"
            }]
        }))
    });

    let nclk = now_cell.clone();
    let rust_cache = GridEnergyCache::new(
        vec![
            SourceSpec::single(SourceKind::Evcc, "http://127.0.0.1:9999/evcc"),
            SourceSpec::single(SourceKind::EnergyCharts, "http://127.0.0.1:9999/ec"),
            SourceSpec::single(SourceKind::Awattar, "http://127.0.0.1:9999/aw"),
        ],
        300.0,
        900.0,
        5.0,
        120.0,
        fetcher,
        Arc::new(move || *nclk.lock().unwrap()),
    )
    .unwrap();

    let mut rust_trace = Vec::new();
    for &(t, mode) in &steps {
        *now_cell.lock().unwrap() = t;
        *mode_cell.lock().unwrap() = mode.to_string();
        let (snap, _err) = rust_cache.snapshot(None).unwrap();
        let health = rust_cache.health(None).unwrap();
        rust_trace.push(json!({
            "snapshot": snap.map(|s| s.to_json()),
            "health": health
        }));
    }

    let cache_script = format!(
        r#"import json, sys, urllib.error
sys.path.insert(0, "scripts")
import grid_energy_exporter as exp
clock = {{"now": {NOW}}}
mode = {{"evcc": "ok"}}
def fake_fetch(url, _timeout):
    if url.endswith("/evcc"):
        if mode["evcc"] == "net_error":
            raise urllib.error.URLError("down")
        if mode["evcc"] == "bad_json":
            raise json.JSONDecodeError("bad", "{{", 0)
        return {{"pvPower": 0.0, "homePower": 120.0, "tariffCo2": 300.0}}
    if url.endswith("/ec"):
        return {{"unix_seconds": [clock["now"] - 300.0, clock["now"]], "ren_share": [80.0, 85.0]}}
    return {{"data": [{{"start_timestamp": int(({NOW} - 600.0) * 1000), "end_timestamp": int(({NOW} + 7200.0) * 1000), "marketprice": -20.0, "unit": "Eur/MWh"}}]}}
cache = exp.GridEnergyCache(
    [
        exp.SourceSpec("evcc", "http://127.0.0.1:9999/evcc"),
        exp.SourceSpec("energy-charts", "http://127.0.0.1:9999/ec"),
        exp.SourceSpec("awattar", "http://127.0.0.1:9999/aw"),
    ],
    cache_s=300.0,
    max_age_s=900.0,
    fetcher=fake_fetch,
    clock=lambda: clock["now"],
)
out = []
for step in json.load(sys.stdin):
    clock["now"] = step[0]
    mode["evcc"] = step[1]
    snap, _err = cache.snapshot()
    out.append({{"snapshot": snap, "health": cache.health()}})
print(json.dumps(out))
"#
    );
    let step_json: Value = steps.iter().map(|(t, m)| json!([t, m])).collect();
    let py_trace = run_python(&cache_script, &step_json);
    for (idx, (r_step, p_step)) in rust_trace
        .iter()
        .zip(py_trace.as_array().unwrap().iter())
        .enumerate()
    {
        assert!(
            json_approx_equal(r_step, p_step),
            "cache timeline step {idx} mismatch:\nRust={r_step}\nPy  ={p_step}"
        );
    }
}
