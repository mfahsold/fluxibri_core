//! Golden contract tests for Rust text policy boundaries, burst thresholds,
//! green-grid CO2 veto rules, and POLICY_JSON validation.

use fluxibri_gate::network::sha256_hex;
use fluxibri_gate::policy::{Models, Policy, Signals};
use serde_json::{json, Value};

#[test]
fn text_policy_golden_boundaries() {
    let policy = Policy {
        allow_cheap_grid: true,
        ..Policy::default()
    };
    let models = Models {
        small: "small-fixture".into(),
        large: "large-fixture".into(),
    };
    let mut rust_results: Vec<Value> = Vec::new();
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
                    let d = policy.decide_with_models(&signals, job, &models);
                    let surplus = pv - policy.reserve_w;
                    if job == "background" {
                        assert_eq!(d.allowed, surplus >= policy.batch_threshold_w);
                        if d.allowed {
                            assert_eq!(d.tier, "large");
                            assert_eq!(d.max_tokens, policy.batch_max_tokens);
                        } else {
                            assert_eq!(d.retry_after_s, policy.background_retry_after_s);
                        }
                    } else if surplus >= policy.batch_threshold_w {
                        assert!(d.allowed && d.tier == "large" && d.max_tokens == policy.batch_max_tokens);
                    } else if surplus >= policy.large_threshold_w {
                        assert!(d.allowed && d.tier == "large" && d.max_tokens == policy.large_max_tokens);
                    } else if surplus >= policy.small_threshold_w
                        || soc >= policy.battery_buffer
                        || price.is_some_and(|p| p <= policy.cheap_price_eur_kwh)
                    {
                        assert!(d.allowed && d.tier == "small" && d.max_tokens == policy.small_max_tokens);
                    } else {
                        assert!(!d.allowed && d.tier == "idle" && d.max_tokens == 0);
                    }
                    rust_results.push(serde_json::to_value(&d).unwrap());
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
        rust_results.push(
            serde_json::to_value(policy.decide_with_models(&signals, "interactive", &models))
                .unwrap(),
        );
    }

    assert_eq!(rust_results.len(), 483);
    let allowed_count = rust_results
        .iter()
        .filter(|row| row["allowed"] == true)
        .count();
    assert_eq!(allowed_count, 298);
    let digest = sha256_hex(serde_json::to_string(&rust_results).unwrap().as_bytes());
    assert_eq!(
        digest,
        "76cd8dc1972996829a0b4d56fab4ba50599fbf06730f89a07cee134aa8a4d6d4"
    );
}

#[test]
fn burst_policy_json_validation_golden_contract() {
    let cases: &[(&str, Value)] = &[
        (r#"{}"#, json!({"ok": true, "burst_min_surplus_w": 500.0})),
        (r#"{"burst_min_surplus_w": 0}"#, json!({"ok": true, "burst_min_surplus_w": 0.0})),
        (r#"{"burst_min_surplus_w": 0.0}"#, json!({"ok": true, "burst_min_surplus_w": 0.0})),
        (r#"{"burst_min_surplus_w": 500}"#, json!({"ok": true, "burst_min_surplus_w": 500.0})),
        (r#"{"burst_min_surplus_w": 725.5}"#, json!({"ok": true, "burst_min_surplus_w": 725.5})),
        (r#"{"burst_min_surplus_w": -0.1}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": -500}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": null}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": "500"}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": true}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": false}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": []}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": {}}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": NaN}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": Infinity}"#, json!({"ok": false})),
        (r#"{"burst_min_surplus_w": -Infinity}"#, json!({"ok": false})),
    ];
    for (raw, expected) in cases {
        let actual = match serde_json::from_str::<Policy>(raw) {
            Ok(policy) if policy.validate().is_empty() => {
                json!({"ok": true, "burst_min_surplus_w": policy.burst_min_surplus_w})
            }
            _ => json!({"ok": false}),
        };
        assert_eq!(actual, *expected, "burst policy mismatch for {raw}");
    }
}

#[test]
fn green_grid_policy_decisions_and_json_validation_golden_contract() {
    let models = Models {
        small: "small-fixture".into(),
        large: "large-fixture".into(),
    };
    let mut rust_results: Vec<Value> = Vec::new();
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
                                        let d = policy.decide_with_models(&signals, job, &models);
                                        if job == "background" {
                                            assert!(!d.allowed, "background must never admit on green/cheap grid");
                                        }
                                        if d.reason == "green_grid" {
                                            assert!(allow_green_grid);
                                            assert!(co2.is_none_or(|v| v <= 150.0));
                                            assert!(
                                                ren.is_some_and(|v| v >= 75.0)
                                                    || sprice.is_some_and(|v| v <= 0.05)
                                            );
                                        }
                                        rust_results.push(serde_json::to_value(&d).unwrap());
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    assert_eq!(rust_results.len(), 2304);
    assert_eq!(
        rust_results.iter().filter(|r| r["allowed"] == true).count(),
        816
    );
    assert_eq!(
        rust_results
            .iter()
            .filter(|r| r["reason"] == "green_grid")
            .count(),
        128
    );
    let digest = sha256_hex(serde_json::to_string(&rust_results).unwrap().as_bytes());
    assert_eq!(
        digest,
        "367cda408682750d3ecfbc467bba5890c1eefc32d0c1017602cc6deb76aef19d"
    );

    // POLICY_JSON validation contract for all 4 green-grid fields.
    let json_cases: &[(&str, Value)] = &[
        (
            r#"{}"#,
            json!({"ok": true, "allow_green_grid": false, "min_ren": 75.0, "max_co2": 150.0, "max_price": 0.05}),
        ),
        (
            r#"{"allow_green_grid": true, "green_grid_min_renewable_pct": 0, "green_grid_max_co2_g_kwh": 0, "green_grid_max_price_eur_kwh": -0.05}"#,
            json!({"ok": true, "allow_green_grid": true, "min_ren": 0.0, "max_co2": 0.0, "max_price": -0.05}),
        ),
        (
            r#"{"allow_green_grid": false, "green_grid_min_renewable_pct": 100, "green_grid_max_co2_g_kwh": 250.5, "green_grid_max_price_eur_kwh": 0.12}"#,
            json!({"ok": true, "allow_green_grid": false, "min_ren": 100.0, "max_co2": 250.5, "max_price": 0.12}),
        ),
        (r#"{"allow_green_grid": "true"}"#, json!({"ok": false})),
        (r#"{"allow_green_grid": 1}"#, json!({"ok": false})),
        (r#"{"green_grid_min_renewable_pct": -0.1}"#, json!({"ok": false})),
        (r#"{"green_grid_min_renewable_pct": 100.1}"#, json!({"ok": false})),
        (r#"{"green_grid_min_renewable_pct": true}"#, json!({"ok": false})),
        (r#"{"green_grid_min_renewable_pct": NaN}"#, json!({"ok": false})),
        (r#"{"green_grid_max_co2_g_kwh": -0.1}"#, json!({"ok": false})),
        (r#"{"green_grid_max_co2_g_kwh": Infinity}"#, json!({"ok": false})),
        (r#"{"green_grid_max_price_eur_kwh": NaN}"#, json!({"ok": false})),
        (r#"{"green_grid_max_price_eur_kwh": -Infinity}"#, json!({"ok": false})),
        (r#"{"green_grid_max_price_eur_kwh": "0.05"}"#, json!({"ok": false})),
        (r#"{"green_grid_extra": 1}"#, json!({"ok": false})),
    ];
    for (raw, expected) in json_cases {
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
        assert_eq!(actual, *expected, "green-grid JSON validation mismatch for {raw}");
    }
}
