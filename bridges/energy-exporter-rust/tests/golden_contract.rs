//! Golden contract tests for `fluxibri_energy_exporter` covering Fraunhofer
//! Energy-Charts, Bundesnetzagentur SMARD, aWATTar, local `evcc`, URL
//! validation/redaction, hybrid merges, and fail-closed cache timelines.

use fluxibri_energy_exporter::cache::{FetcherFn, GridEnergyCache, SourceKind, SourceSpec};
use fluxibri_energy_exporter::http_client::FetchError;
use fluxibri_energy_exporter::parsers::{
    merge_readings_default, parse_awattar, parse_energy_charts, parse_evcc, parse_smard_price,
    parse_smard_renewable_share,
};
use fluxibri_energy_exporter::url_util::{redact_url, validate_bind_host, validate_upstream_url};
use serde_json::{json, Value};
use std::sync::{Arc, Mutex};

const NOW: f64 = 1_767_000_000.0; // 2025-12-29T09:20:00Z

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
fn energy_charts_parser_golden_contract() {
    let cases: Vec<(Value, Option<Value>)> = vec![
        (
            json!({"unix_seconds": [NOW - 1800.0, NOW - 900.0, NOW, NOW + 900.0], "ren_share": [71.2, 78.5, 82.4, 91.0]}),
            Some(json!({"grid_renewable_pct": 82.4, "ts": 1767000000})),
        ),
        (
            json!({"unix_seconds": [NOW - 600.0, NOW], "share": [64.5, null]}),
            Some(json!({"grid_renewable_pct": 64.5, "ts": 1766999400})),
        ),
        (
            json!({"unix_seconds": [(NOW * 1000.0) as i64], "ren_share": [0.0]}),
            Some(json!({"grid_renewable_pct": 0.0, "ts": 1767000000})),
        ),
        (
            json!({"unix_seconds": ["2025-12-29T09:20:00Z"], "ren_share": [100.0]}),
            Some(json!({"grid_renewable_pct": 100.0, "ts": 1767000000})),
        ),
        (json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, -0.1]}), None),
        (json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, 100.1]}), None),
        (json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, true]}), None),
        (json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, "nan"]}), None),
        (json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0, "high"]}), None),
        (json!({"unix_seconds": [NOW - 901.0], "ren_share": [80.0]}), None),
        (json!({"unix_seconds": [NOW + 300.0], "ren_share": [80.0]}), None),
        (json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [50.0]}), None),
        (json!({}), None),
        (json!([]), None),
        (json!({"unix_seconds": [], "ren_share": []}), None),
        (json!({"unix_seconds": [NOW], "ren_share": [null]}), None),
    ];

    for (idx, (payload, expected)) in cases.iter().enumerate() {
        let rust_res = parse_energy_charts(payload, NOW, 900.0);
        if let Some(expected_ok) = expected {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("case {idx} Rust err '{e}', expected {expected_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, expected_ok),
                "case {idx} mismatch: Rust={rust_ok} vs expected={expected_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "case {idx} expected error, got {rust_res:?}"
            );
        }
    }
}

#[test]
fn smard_renewable_and_price_parsers_golden_contract() {
    let ren_cases: Vec<(Value, Value, Option<Value>)> = vec![
        // Valid quarter-hour with trailing nulls & future buckets
        (
            json!({"series": [[((NOW - 1800.0) * 1000.0) as i64, 2800.0], [((NOW - 900.0) * 1000.0) as i64, 3296.0], [(NOW * 1000.0) as i64, null], [((NOW + 900.0) * 1000.0) as i64, null]]}),
            json!({"series": [[((NOW - 1800.0) * 1000.0) as i64, 4000.0], [((NOW - 900.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, null], [((NOW + 900.0) * 1000.0) as i64, null]]}),
            Some(json!({"grid_renewable_pct": 82.4, "ts": 1766999100})),
        ),
        // Asymmetric trailing null + net-export clamp at 100%
        (
            json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 5200.0], [(NOW * 1000.0) as i64, 5300.0]]}),
            json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 4800.0], [(NOW * 1000.0) as i64, null]]}),
            Some(json!({"grid_renewable_pct": 100.0, "ts": 1766999100})),
        ),
        // Zero renewable generation = 0.0%
        (
            json!({"series": [[(NOW * 1000.0) as i64, 0.0]]}),
            json!({"series": [[(NOW * 1000.0) as i64, 4000.0]]}),
            Some(json!({"grid_renewable_pct": 0.0, "ts": 1767000000})),
        ),
        // Identical duplicate timestamp (int vs float) accepted
        (
            json!({"series": [[(NOW * 1000.0) as i64, 1000], [(NOW * 1000.0) as i64, 1000.0]]}),
            json!({"series": [[(NOW * 1000.0) as i64, 4000.0]]}),
            Some(json!({"grid_renewable_pct": 25.0, "ts": 1767000000})),
        ),
        // Conflicting duplicate timestamp rejected
        (
            json!({"series": [[(NOW * 1000.0) as i64, 1000.0], [(NOW * 1000.0) as i64, 2000.0]]}),
            json!({"series": [[(NOW * 1000.0) as i64, 4000.0]]}),
            None,
        ),
        // Zero total at latest slot (never fall back)
        (
            json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 3000.0], [(NOW * 1000.0) as i64, 3000.0]]}),
            json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, 0.0]]}),
            None,
        ),
        // Zero total behind trailing null renewable peer
        (
            json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 3000.0], [(NOW * 1000.0) as i64, null]]}),
            json!({"series": [[((NOW - 900.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, 0.0]]}),
            None,
        ),
        // Negative total & negative renewable
        (
            json!({"series": [[(NOW * 1000.0) as i64, 3000.0]]}),
            json!({"series": [[(NOW * 1000.0) as i64, -50.0]]}),
            None,
        ),
        (
            json!({"series": [[(NOW * 1000.0) as i64, -1.0]]}),
            json!({"series": [[(NOW * 1000.0) as i64, 4000.0]]}),
            None,
        ),
        // Stale, future-only, disjoint, bool, NaN string
        (
            json!({"series": [[((NOW - 901.0) * 1000.0) as i64, 3000.0], [(NOW * 1000.0) as i64, null]]}),
            json!({"series": [[((NOW - 901.0) * 1000.0) as i64, 4000.0], [(NOW * 1000.0) as i64, null]]}),
            None,
        ),
        (
            json!({"series": [[((NOW + 900.0) * 1000.0) as i64, 3000.0]]}),
            json!({"series": [[((NOW + 900.0) * 1000.0) as i64, 4000.0]]}),
            None,
        ),
        (
            json!({"series": [[((NOW - 600.0) * 1000.0) as i64, 3000.0]]}),
            json!({"series": [[((NOW - 300.0) * 1000.0) as i64, 4000.0]]}),
            None,
        ),
        (
            json!({"series": [[(NOW * 1000.0) as i64, true]]}),
            json!({"series": [[(NOW * 1000.0) as i64, 4000.0]]}),
            None,
        ),
        (
            json!({"series": [[(NOW * 1000.0) as i64, "nan"]]}),
            json!({"series": [[(NOW * 1000.0) as i64, 4000.0]]}),
            None,
        ),
    ];

    for (idx, (ren, tot, expected)) in ren_cases.iter().enumerate() {
        let rust_res = parse_smard_renewable_share(ren, tot, NOW, 900.0);
        if let Some(expected_ok) = expected {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("smard-ren case {idx} Rust err '{e}', expected {expected_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, expected_ok),
                "smard-ren case {idx}: Rust={rust_ok} vs expected={expected_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "smard-ren case {idx}: expected error, got {rust_res:?}"
            );
        }
    }

    let price_cases: Vec<(Value, Option<Value>)> = vec![
        (
            json!({"series": [[((NOW - 1800.0) * 1000.0) as i64, 42.3], [((NOW - 900.0) * 1000.0) as i64, -15.5], [(NOW * 1000.0) as i64, null], [((NOW + 3600.0) * 1000.0) as i64, 98.7]]}),
            Some(json!({"surplus_price_eur_kwh": -0.0155, "ts": 1766999100})),
        ),
        (
            json!({"series": [[(NOW * 1000.0) as i64, 42.3]]}),
            Some(json!({"surplus_price_eur_kwh": 0.0423, "ts": 1767000000})),
        ),
        (
            json!({"series": [[(NOW * 1000.0) as i64, -0.0]]}),
            Some(json!({"surplus_price_eur_kwh": 0.0, "ts": 1767000000})),
        ),
        (
            json!({"series": [[(NOW * 1000.0) as i64, 12.3455]]}),
            Some(json!({"surplus_price_eur_kwh": 0.012345, "ts": 1767000000})),
        ),
        (
            json!({"series": [[((NOW - 901.0) * 1000.0) as i64, -10.0], [(NOW * 1000.0) as i64, null]]}),
            None,
        ),
        (
            json!({"series": [[((NOW - 300.0) * 1000.0) as i64, 10.0], [(NOW * 1000.0) as i64, true]]}),
            None,
        ),
        (json!({"series": [[(NOW * 1000.0) as i64, "inf"]]}), None),
        (json!({}), None),
        (json!({"series": []}), None),
        (json!({"series": [[((NOW + 900.0) * 1000.0) as i64, 10.0]]}), None),
        (json!({"series": [[(NOW * 1000.0) as i64, null]]}), None),
    ];
    for (idx, (payload, expected)) in price_cases.iter().enumerate() {
        let rust_res = parse_smard_price(payload, NOW, 900.0);
        if let Some(expected_ok) = expected {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("smard-price case {idx} Rust err '{e}', expected {expected_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, expected_ok),
                "smard-price case {idx}: Rust={rust_ok} vs expected={expected_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "smard-price case {idx}: expected error, got {rust_res:?}"
            );
        }
    }
}

#[test]
fn awattar_and_evcc_parsers_golden_contract() {
    let aw_cases: Vec<(Value, Option<Value>)> = vec![
        (
            json!({
                "object": "list",
                "data": [
                    {"start_timestamp": ((NOW - 3600.0) * 1000.0) as i64, "end_timestamp": (NOW * 1000.0) as i64, "marketprice": 42.0, "unit": "Eur/MWh"},
                    {"start_timestamp": (NOW * 1000.0) as i64, "end_timestamp": ((NOW + 3600.0) * 1000.0) as i64, "marketprice": -12.0, "unit": "Eur/MWh"}
                ]
            }),
            Some(json!({"surplus_price_eur_kwh": -0.012, "ts": 1767000000})),
        ),
        (
            json!({"data": [{"start_timestamp": NOW - 60.0, "end_timestamp": NOW + 3540.0, "marketprice": -0.0}]}),
            Some(json!({"surplus_price_eur_kwh": 0.0, "ts": 1767000000})),
        ),
        (json!({"data": [{"start_timestamp": ((NOW - 7200.0) * 1000.0) as i64, "end_timestamp": (NOW * 1000.0) as i64, "marketprice": 15.0}]}), None),
        (json!({"data": [{"start_timestamp": ((NOW + 1.0) * 1000.0) as i64, "end_timestamp": ((NOW + 3600.0) * 1000.0) as i64, "marketprice": 15.0}]}), None),
        (json!({"data": [{"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": 10.0, "unit": "ct/kWh"}]}), None),
        (json!({"data": [{"start_timestamp": NOW + 10.0, "end_timestamp": NOW - 10.0, "marketprice": 10.0}]}), None),
        (json!({"data": [{"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": true}]}), None),
        (
            json!({"data": [
                {"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": 10.0},
                {"start_timestamp": NOW - 10.0, "end_timestamp": NOW + 10.0, "marketprice": 20.0}
            ]}),
            None,
        ),
        (json!({}), None),
        (json!({"data": []}), None),
    ];
    for (idx, (payload, expected)) in aw_cases.iter().enumerate() {
        let rust_res = parse_awattar(payload, NOW, 900.0);
        if let Some(expected_ok) = expected {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("awattar case {idx} Rust err '{e}', expected {expected_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, expected_ok),
                "awattar case {idx}: Rust={rust_ok} vs expected={expected_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "awattar case {idx}: expected error, got {rust_res:?}"
            );
        }
    }

    let evcc_cases: Vec<(Value, Option<Value>)> = vec![
        (
            json!({"pvPower": 640.0, "homePower": 180.0, "batterySoc": 72.5, "batteryPower": -210.0, "tariffGrid": 0.18, "tariffCo2": 95.0}),
            Some(json!({"pv_w": 640.0, "load_w": 180.0, "battery_soc": 72.5, "battery_charge_w": 210.0, "price_eur_kwh": 0.18, "grid_co2_g_kwh": 95.0, "ts": 1767000000})),
        ),
        (
            json!({"result": {"pvPower": 0.0, "homePower": 240.0, "batterySoc": 40.0, "batteryPower": 190.0, "tariffCo2": null, "updated": "2025-12-29T09:20:00Z"}}),
            Some(json!({"pv_w": 0.0, "load_w": 240.0, "battery_soc": 40.0, "battery_charge_w": 0.0, "ts": 1767000000})),
        ),
        (
            json!({"pvPower": 100.0, "updated_at": "2025-12-29T10:20:00+01:00"}),
            Some(json!({"pv_w": 100.0, "ts": 1767000000})),
        ),
        (
            json!({"pvPower": 100.0, "ts": NOW + 4.0}),
            Some(json!({"pv_w": 100.0, "ts": 1767000004})),
        ),
        (json!({"pvPower": 100.0, "ts": NOW + 6.0}), None),
        (json!({"pvPower": 100.0, "ts": NOW - 901.0}), None),
        (json!({}), None),
        (json!({"result": {}}), None),
        (json!({"pvPower": -1.0}), None),
        (json!({"batterySoc": 101.0}), None),
        (json!({"tariffCo2": -5.0}), None),
        (json!({"homePower": "nan"}), None),
    ];
    for (idx, (payload, expected)) in evcc_cases.iter().enumerate() {
        let rust_res = parse_evcc(payload, NOW, 900.0);
        if let Some(expected_ok) = expected {
            let rust_ok = rust_res
                .unwrap_or_else(|e| panic!("evcc case {idx} Rust err '{e}', expected {expected_ok}"))
                .to_json();
            assert!(
                json_approx_equal(&rust_ok, expected_ok),
                "evcc case {idx}: Rust={rust_ok} vs expected={expected_ok}"
            );
        } else {
            assert!(
                rust_res.is_err(),
                "evcc case {idx}: expected error, got {rust_res:?}"
            );
        }
    }
}

#[test]
fn url_redaction_bind_host_merge_and_hybrid_cache_golden_contract() {
    // 1. Host & URL validation + redaction contract.
    let hosts: &[(&str, bool, Option<&str>)] = &[
        ("127.0.0.1", false, Some("127.0.0.1")),
        ("localhost", false, Some("127.0.0.1")),
        ("::1", false, Some("::1")),
        ("0.0.0.0", false, None),
        ("0.0.0.0", true, Some("0.0.0.0")),
        ("::", false, None),
        ("192.0.2.10", false, None),
        ("example.com", false, None),
        ("example.com", true, Some("example.com")),
    ];
    for (idx, &(host, allow, expected)) in hosts.iter().enumerate() {
        let rust_res = validate_bind_host(host, allow);
        if let Some(expected_ok) = expected {
            assert_eq!(rust_res.unwrap(), expected_ok, "host case {idx}");
        } else {
            assert!(rust_res.is_err(), "host case {idx} expected err");
        }
    }

    let urls: &[(&str, Option<&str>, &str)] = &[
        (
            "https://user:secret@api.example.org/signal?token=abc123#frag",
            Some("https://user:secret@api.example.org/signal?token=abc123#frag"),
            "https://api.example.org/signal?<redacted>",
        ),
        (
            "http://user:secret@127.0.0.1:9999/smard-ren?token=rensecret",
            Some("http://user:secret@127.0.0.1:9999/smard-ren?token=rensecret"),
            "http://127.0.0.1:9999/smard-ren?<redacted>",
        ),
        (
            "http://[::1]:9102/energy?a=1",
            Some("http://[::1]:9102/energy?a=1"),
            "http://[::1]:9102/energy?<redacted>",
        ),
        (
            "http://127.0.0.1:7070/api/state",
            Some("http://127.0.0.1:7070/api/state"),
            "http://127.0.0.1:7070/api/state",
        ),
        ("ftp://127.0.0.1/x", None, "<invalid-url>"),
    ];
    for (idx, &(url, expected_valid, expected_redacted)) in urls.iter().enumerate() {
        let rust_valid = validate_upstream_url(url);
        if let Some(expected_ok) = expected_valid {
            assert_eq!(rust_valid.unwrap(), expected_ok, "url valid case {idx}");
        } else {
            assert!(rust_valid.is_err(), "url valid case {idx} expected err");
        }
        assert_eq!(redact_url(url), expected_redacted, "url redact case {idx}");
    }

    // 2. Hybrid merge contract (grid-only renter + hybrid evcc/ec/awattar).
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

    assert!(json_approx_equal(
        &rust_grid_only,
        &json!({
            "pv_w": 0.0,
            "load_w": 120.0,
            "battery_soc": 0.0,
            "battery_charge_w": 0.0,
            "grid_renewable_pct": 82.4,
            "surplus_price_eur_kwh": -0.012,
            "ts": 1767000000
        })
    ));
    assert!(json_approx_equal(
        &rust_hybrid,
        &json!({
            "pv_w": 520.0,
            "load_w": 140.0,
            "battery_soc": 61.0,
            "battery_charge_w": 80.0,
            "grid_renewable_pct": 82.4,
            "grid_co2_g_kwh": 95.0,
            "surplus_price_eur_kwh": -0.012,
            "price_eur_kwh": 0.18,
            "ts": 1767000000
        })
    ));

    // 3. Multi-step fail-closed cache timeline (CO2 veto + transient grace + stale + bad JSON).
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

    let expected_trace = [
        json!({
            "snapshot": {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 0.0, "battery_charge_w": 0.0, "grid_renewable_pct": 85.0, "grid_co2_g_kwh": 300.0, "surplus_price_eur_kwh": -0.02, "ts": 1767000000},
            "health": {"ok": true, "sources": ["evcc", "energy-charts", "awattar"], "source_states": {"evcc": "fresh", "energy-charts": "fresh", "awattar": "fresh"}, "has_fresh_snapshot": true, "snapshot_age_s": 0.0}
        }),
        json!({
            "snapshot": {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 0.0, "battery_charge_w": 0.0, "grid_renewable_pct": 85.0, "grid_co2_g_kwh": 300.0, "surplus_price_eur_kwh": -0.02, "ts": 1767000400},
            "health": {"ok": true, "sources": ["evcc", "energy-charts", "awattar"], "source_states": {"evcc": "cached", "energy-charts": "fresh", "awattar": "fresh"}, "has_fresh_snapshot": true, "snapshot_age_s": 0.0}
        }),
        json!({
            "snapshot": null,
            "health": {"ok": true, "sources": ["evcc", "energy-charts", "awattar"], "source_states": {"evcc": "error", "energy-charts": "fresh", "awattar": "fresh"}, "has_fresh_snapshot": false, "snapshot_age_s": null}
        }),
        json!({
            "snapshot": {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 0.0, "battery_charge_w": 0.0, "grid_renewable_pct": 85.0, "grid_co2_g_kwh": 300.0, "surplus_price_eur_kwh": -0.02, "ts": 1767000910},
            "health": {"ok": true, "sources": ["evcc", "energy-charts", "awattar"], "source_states": {"evcc": "fresh", "energy-charts": "fresh", "awattar": "fresh"}, "has_fresh_snapshot": true, "snapshot_age_s": 0.0}
        }),
        json!({
            "snapshot": null,
            "health": {"ok": true, "sources": ["evcc", "energy-charts", "awattar"], "source_states": {"evcc": "error", "energy-charts": "fresh", "awattar": "fresh"}, "has_fresh_snapshot": false, "snapshot_age_s": null}
        }),
    ];

    for (idx, (&(t, mode), expected_step)) in steps.iter().zip(expected_trace.iter()).enumerate() {
        *now_cell.lock().unwrap() = t;
        *mode_cell.lock().unwrap() = mode.to_string();
        let (snap, _err) = rust_cache.snapshot(None).unwrap();
        let health = rust_cache.health(None).unwrap();
        let actual_step = json!({
            "snapshot": snap.map(|s| s.to_json()),
            "health": health
        });
        assert!(
            json_approx_equal(&actual_step, expected_step),
            "cache timeline step {idx} mismatch:\nRust    ={actual_step}\nExpected={expected_step}"
        );
    }
}
