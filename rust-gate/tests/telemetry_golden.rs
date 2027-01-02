//! Golden contract tests for Rust telemetry, timestamps, forecast estimates,
//! workstation example config, voice/vision policy freshness, pool member
//! validation, channel metadata, and default/io_host_group validation.

use fluxibri_gate::config;
use fluxibri_gate::forecast::estimate;
use fluxibri_gate::policy::{refusal_code, Policy, Signals};
use fluxibri_gate::telemetry::{sample_timestamp, signals_from};
use serde_json::{json, Value};

fn repo_root() -> std::path::PathBuf {
    std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap()
        .to_path_buf()
}

#[test]
fn telemetry_decoding_golden_contract() {
    let cases: Vec<(Value, Value)> = vec![
        (
            json!({"pv_w": 420.5, "load_w": 120, "battery_soc": 80, "battery_charge_w": 10, "price_cents": 25}),
            json!({"ok": {"pv_w": 420.5, "load_w": 120.0, "battery_soc": 80.0, "battery_charge_w": 10.0, "price_eur_kwh": 0.25}}),
        ),
        (
            json!({"generation_w": "350", "consumption_w": "90", "soc": 55, "eur_per_kwh": 0.22}),
            json!({"ok": {"pv_w": 350.0, "load_w": 90.0, "battery_soc": 55.0, "battery_charge_w": 0.0, "price_eur_kwh": 0.22}}),
        ),
        (json!({"solar_generation_w": 0, "price_eur_kwh": null}), json!({"err": true})),
        (
            json!({"pv_power_w": 1000, "house_load_w": 200, "battery_state_percent": 100}),
            json!({"ok": {"pv_w": 1000.0, "load_w": 200.0, "battery_soc": 100.0, "battery_charge_w": 0.0, "price_eur_kwh": null}}),
        ),
        (
            json!({"pv_w": 100}),
            json!({"ok": {"pv_w": 100.0, "load_w": 120.0, "battery_soc": 0.0, "battery_charge_w": 0.0, "price_eur_kwh": null}}),
        ),
        (json!({}), json!({"err": true})),
        (json!([]), json!({"err": true})),
        (json!({"pv_w": true}), json!({"err": true})),
        (json!({"pv_w": -1}), json!({"err": true})),
        (json!({"pv_w": 100, "load_w": -5}), json!({"err": true})),
        (json!({"pv_w": 100, "battery_soc": 101}), json!({"err": true})),
        (json!({"pv_w": 100, "battery_soc": "nan"}), json!({"err": true})),
        (json!({"pv_w": 100, "load_w": "bad"}), json!({"err": true})),
        // /energy v2 renewable grid fields, alias priority, negative surplus prices, and failures.
        (
            json!({"pv_w": 0, "grid_renewable_pct": 82.4, "grid_co2_g_kwh": 95.0, "surplus_price_eur_kwh": -0.05}),
            json!({"ok": {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 0.0, "battery_charge_w": 0.0, "price_eur_kwh": null, "grid_renewable_pct": 82.4, "grid_co2_g_kwh": 95.0, "surplus_price_eur_kwh": -0.05}}),
        ),
        (
            json!({"pv_w": 0, "renewable_share_pct": 78, "green_grid_pct": 40, "co2_g_kwh": 110, "carbon_intensity_g_kwh": 220, "spot_price_eur_kwh": -0.01}),
            json!({"ok": {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 0.0, "battery_charge_w": 0.0, "price_eur_kwh": null, "grid_renewable_pct": 78.0, "grid_co2_g_kwh": 110.0, "surplus_price_eur_kwh": -0.01}}),
        ),
        (
            json!({"pv_w": 0, "green_grid_pct": "100", "carbon_intensity_g_kwh": 0}),
            json!({"ok": {"pv_w": 0.0, "load_w": 120.0, "battery_soc": 0.0, "battery_charge_w": 0.0, "price_eur_kwh": null, "grid_renewable_pct": 100.0, "grid_co2_g_kwh": 0.0}}),
        ),
        (json!({"pv_w": 0, "grid_renewable_pct": -0.1}), json!({"err": true})),
        (json!({"pv_w": 0, "grid_renewable_pct": 100.1}), json!({"err": true})),
        (json!({"pv_w": 0, "grid_renewable_pct": "nan"}), json!({"err": true})),
        (json!({"pv_w": 0, "grid_renewable_pct": true}), json!({"err": true})),
        (json!({"pv_w": 0, "grid_co2_g_kwh": -0.1}), json!({"err": true})),
        (json!({"pv_w": 0, "co2_g_kwh": "inf"}), json!({"err": true})),
        (json!({"pv_w": 0, "surplus_price_eur_kwh": "nan"}), json!({"err": true})),
        (json!({"pv_w": 0, "spot_price_eur_kwh": false}), json!({"err": true})),
    ];
    for (payload, expected) in cases {
        let actual = match signals_from(&payload) {
            Ok(signals) => json!({"ok": signals}),
            Err(_) => json!({"err": true}),
        };
        assert_eq!(actual, expected, "payload {payload}");
    }
}

#[test]
fn timestamp_decoding_golden_contract() {
    let cases: Vec<(Value, Value)> = vec![
        (json!({"ts": 1700000000}), json!({"ok": 1700000000.0})),
        (json!({"ts": 1700000000000i64}), json!({"ok": 1700000000.0})),
        (json!({"updated_at": "2023-11-14T22:13:20Z"}), json!({"ok": 1700000000.0})),
        (json!({"time": "2023-11-14T23:13:20+01:00"}), json!({"ok": 1700000000.0})),
        (json!({"timestamp": "2023-11-14T22:13:20.250Z"}), json!({"ok": 1700000000.25})),
        (json!({"ts": "1700000000"}), json!({"ok": 1700000000.0})),
        (json!({"ts": "2023-11-14T22:13:20"}), json!({"ok": 1700000000.0})),
        (json!({"pv_w": 1}), json!({"ok": null})),
        (json!({"ts": true}), json!({"err": true})),
        (json!({"ts": "not-a-time"}), json!({"err": true})),
        (json!({"ts": "inf"}), json!({"err": true})),
    ];
    for (payload, expected) in cases {
        let actual = match sample_timestamp(&payload) {
            Ok(value) => json!({"ok": value}),
            Err(_) => json!({"err": true}),
        };
        assert_eq!(actual, expected, "payload {payload}");
    }
}

#[test]
fn forecast_estimates_golden_contract() {
    type ForecastCase = (Vec<(f64, f64)>, f64, Option<f64>, Value);
    let cases: Vec<ForecastCase> = vec![
        (vec![], 10.0, Some(100.0), json!({"trend": {"w_per_min": null, "samples": 0, "window_s": 0}, "start": null, "length": null})),
        (vec![(0.0, 100.0), (10.0, 120.0)], 20.0, Some(150.0), json!({"trend": {"w_per_min": null, "samples": 2, "window_s": 0}, "start": null, "length": null})),
        (vec![(0.0, 100.0), (60.0, 160.0), (120.0, 220.0)], 180.0, Some(350.0), json!({"trend": {"w_per_min": 60.0, "samples": 3, "window_s": 120}, "start": 70.0, "length": null})),
        (vec![(0.0, 400.0), (60.0, 340.0), (120.0, 280.0)], 120.0, Some(200.0), json!({"trend": {"w_per_min": -60.0, "samples": 3, "window_s": 120}, "start": 0.0, "length": 80.0})),
        (vec![(0.0, 200.0), (60.0, 200.0), (120.0, 200.0)], 120.0, Some(150.0), json!({"trend": {"w_per_min": 0.0, "samples": 3, "window_s": 120}, "start": 0.0, "length": null})),
        (vec![(0.0, 200.0), (60.0, 200.0), (120.0, 200.0)], 120.0, Some(300.0), json!({"trend": {"w_per_min": 0.0, "samples": 3, "window_s": 120}, "start": null, "length": null})),
        (vec![(0.0, 250.0), (60.0, 220.0), (120.0, 180.0)], 120.0, None, json!({"trend": {"w_per_min": -35.0, "samples": 3, "window_s": 120}, "start": null, "length": null})),
    ];
    for (idx, (points, now, threshold, expected)) in cases.iter().enumerate() {
        let (trend, start, length) = estimate(points, *now, *threshold);
        let actual = json!({"trend": trend, "start": start, "length": length});
        assert_eq!(actual, *expected, "forecast case {idx}");
    }
}

#[test]
fn example_environment_config_golden_contract() {
    let root = repo_root();
    let path = root.join("deploy/hosts/workstation/powergate.env.example");
    let pairs = config::parse_env_text(&std::fs::read_to_string(&path).unwrap()).unwrap();
    let cfg = config::config_from_pairs(&pairs).unwrap();

    assert_eq!(cfg.bind, "127.0.0.1");
    assert_eq!(cfg.port, 8091);
    assert_eq!(cfg.mode, "on");
    assert_eq!(cfg.energy_endpoint, "http://127.0.0.1:9100/energy");
    assert_eq!(cfg.energy_timeout, 3.0);
    assert_eq!(cfg.energy_ttl, 10.0);
    assert_eq!(cfg.energy_stale_max, 30.0);
    assert_eq!(cfg.models.small, "qwen3.5-2b-unimerge");
    assert_eq!(cfg.models.large, "qwen4-35b-a3b");
    assert_eq!(
        cfg.model_pools
            .large
            .iter()
            .map(|m| (m.model.as_str(), m.quality_rank))
            .collect::<Vec<_>>(),
        vec![
            ("mac-text:mlx-community/gemma-4-12B-it-4bit", Some(1)),
            ("t14s-cpu:qwen4-35b-a3b", Some(2)),
        ]
    );
    assert_eq!(cfg.voice_model, "chain");
    assert_eq!(cfg.vision_model, "ax-vision");
    assert_eq!(cfg.policy.burst_min_surplus_w, 500.0);
    assert_eq!(cfg.default_channel().map(|c| c.name.as_str()), Some("mac-text"));
    assert_eq!(
        cfg.channels.keys().cloned().collect::<Vec<_>>(),
        vec![
            "gpu-text",
            "jetson-text",
            "mac-code",
            "mac-image",
            "mac-pixelart",
            "mac-text",
            "mac-vision",
            "pi-vision",
            "pi-voice",
            "pi-worker-cpu",
            "t14s-3d",
            "t14s-cpu",
            "t14s-npu",
        ]
    );
    assert_eq!(cfg.channels["pi-voice"].physical_group(), "local");
    assert_eq!(cfg.channels["pi-voice"].io_host_group(), "pi");
    assert_eq!(cfg.channels["gpu-text"].physical_group(), "fluxibri-server");
    assert_eq!(cfg.channels["mac-text"].family.as_deref(), Some("gemma"));
    assert_eq!(cfg.channels["mac-text"].accelerator.as_deref(), Some("apple"));
    assert_eq!(cfg.channels["mac-text"].size_class.as_deref(), Some("large"));
    assert_eq!(
        cfg.model_pools.small.iter().map(|m| m.model.as_str()).collect::<Vec<_>>(),
        vec!["t14s-npu:qwen3.5-4b"]
    );
    assert_eq!(
        cfg.model_pools.aliases.keys().cloned().collect::<Vec<_>>(),
        vec!["code"]
    );
    assert_eq!(cfg.routes["qwen4-35b-a3b"], ("gpu-text".to_string(), "qwen4-35b-a3b".to_string()));
    assert_eq!(cfg.routes["ax-vision"], ("pi-vision".to_string(), "ax-vision".to_string()));
    assert_eq!(cfg.routes["chain"], ("pi-voice".to_string(), "chain".to_string()));
}

#[test]
fn policy_voice_vision_and_freshness_golden_contract() {
    let cases: Vec<(Signals, Value)> = vec![
        (
            Signals { pv_w: 0.0, load_w: 120.0, battery_soc: 0.0, battery_charge_w: 0.0, price_eur_kwh: None, ..Default::default() },
            json!({
                "voice": {"allowed": false, "tier": "idle", "model": "voice-model", "max_tokens": 0, "reason": "surplus -220 W does not cover a 300 W voice session", "retry_after_s": 300, "surplus_w": -220.0, "seconds": 0, "job_class": "interactive"},
                "vision": {"allowed": false, "tier": "idle", "model": "vision-model", "max_tokens": 0, "reason": "not enough surplus for vision", "retry_after_s": 120, "surplus_w": -220.0, "seconds": 0, "job_class": "interactive"},
                "voice_stale": {"allowed": false, "tier": "idle", "model": "voice-model", "max_tokens": 0, "reason": "stale power signal", "retry_after_s": 120, "surplus_w": -220.0, "seconds": 0, "job_class": "interactive"},
                "vision_stale": {"allowed": false, "tier": "idle", "model": "vision-model", "max_tokens": 0, "reason": "stale power signal", "retry_after_s": 120, "surplus_w": -220.0, "seconds": 0, "job_class": "interactive"},
            }),
        ),
        (
            Signals { pv_w: 500.0, load_w: 120.0, battery_soc: 40.0, battery_charge_w: 0.0, price_eur_kwh: None, ..Default::default() },
            json!({
                "voice": {"allowed": false, "tier": "idle", "model": "voice-model", "max_tokens": 0, "reason": "surplus 280 W does not cover a 300 W voice session", "retry_after_s": 120, "surplus_w": 280.0, "seconds": 0, "job_class": "interactive"},
                "vision": {"allowed": true, "tier": "vision", "model": "vision-model", "max_tokens": 0, "reason": "surplus covers a vision turn", "retry_after_s": 0, "surplus_w": 280.0, "seconds": 0, "job_class": "interactive"},
                "voice_stale": {"allowed": false, "tier": "idle", "model": "voice-model", "max_tokens": 0, "reason": "stale power signal", "retry_after_s": 120, "surplus_w": 280.0, "seconds": 0, "job_class": "interactive"},
                "vision_stale": {"allowed": false, "tier": "idle", "model": "vision-model", "max_tokens": 0, "reason": "stale power signal", "retry_after_s": 120, "surplus_w": 280.0, "seconds": 0, "job_class": "interactive"},
            }),
        ),
        (
            Signals { pv_w: 1000.0, load_w: 120.0, battery_soc: 80.0, battery_charge_w: 0.0, price_eur_kwh: Some(0.1), ..Default::default() },
            json!({
                "voice": {"allowed": true, "tier": "voice", "model": "voice-model", "max_tokens": 0, "reason": "surplus covers a voice session", "retry_after_s": 0, "surplus_w": 780.0, "seconds": 600, "job_class": "interactive"},
                "vision": {"allowed": true, "tier": "vision", "model": "vision-model", "max_tokens": 0, "reason": "surplus covers a vision turn", "retry_after_s": 0, "surplus_w": 780.0, "seconds": 0, "job_class": "interactive"},
                "voice_stale": {"allowed": false, "tier": "idle", "model": "voice-model", "max_tokens": 0, "reason": "stale power signal", "retry_after_s": 120, "surplus_w": 780.0, "seconds": 0, "job_class": "interactive"},
                "vision_stale": {"allowed": false, "tier": "idle", "model": "vision-model", "max_tokens": 0, "reason": "stale power signal", "retry_after_s": 120, "surplus_w": 780.0, "seconds": 0, "job_class": "interactive"},
            }),
        ),
    ];
    let policy = Policy::default();
    for (idx, (parsed, expected)) in cases.iter().enumerate() {
        let voice = policy.decide_voice(parsed, "voice-model");
        let vision = policy.decide_vision(parsed, "vision-model");
        let actual = json!({
            "voice": voice,
            "vision": vision,
            "voice_stale": policy.with_signal_freshness(&voice, true),
            "vision_stale": policy.with_signal_freshness(&vision, true),
        });
        assert_eq!(actual, *expected, "voice/vision case {idx}");
    }
    assert_eq!(refusal_code("stale power signal"), "stale_signal");
    assert_eq!(refusal_code("background job waits for batch surplus"), "background_wait");
    assert_eq!(refusal_code("not enough surplus for vision"), "insufficient_surplus");
    assert_eq!(refusal_code("no production, battery below floor"), "insufficient_surplus");
    assert_eq!(refusal_code("something else"), "power_deferred");
}

#[test]
fn pool_member_validation_golden_contract() {
    let channels = json!({
        "text": {
            "base": "http://127.0.0.1:8090/v1",
            "capability": "text",
            "draw_w": 20.0,
            "max_inflight": 2,
            "models": ["tiny"],
        },
        "edge": {
            "base": "http://127.0.0.1:8095/v1",
            "capability": "text",
            "draw_w": 15.0,
            "max_inflight": 1,
            "models": ["peer"],
        },
    });
    let pool_cases: Vec<(Value, Value)> = vec![
        (
            json!({"aliases": {"fleet": [{"model": "edge:peer"}]}}),
            json!({"ok": true, "aliases": {"fleet": [{"model": "edge:peer", "tools": [], "text_only": false, "quality_rank": null, "floor": "", "role": "text"}]}}),
        ),
        (
            json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": 0, "floor": "small", "role": "draft"}]}}),
            json!({"ok": true, "aliases": {"fleet": [{"model": "edge:peer", "tools": [], "text_only": false, "quality_rank": 0, "floor": "small", "role": "draft"}]}}),
        ),
        (
            json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": 2, "floor": "large", "role": "synth"}]}}),
            json!({"ok": true, "aliases": {"fleet": [{"model": "edge:peer", "tools": [], "text_only": false, "quality_rank": 2, "floor": "large", "role": "synth"}]}}),
        ),
        (
            json!({"small": [{"model": "edge:peer"}], "aliases": {}}),
            json!({"ok": true, "aliases": {}}),
        ),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": ""}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": null}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": false}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": "medium"}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "role": ""}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "role": "   "}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "role": " padded "}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "role": null}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": null}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": -1}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": true}]}}), json!({"ok": false})),
        (json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": 1.5}]}}), json!({"ok": false})),
        (json!({"aliases": null}), json!({"ok": false})),
        (json!({"aliases": []}), json!({"ok": false})),
    ];
    for (idx, (pools, expected)) in pool_cases.iter().enumerate() {
        let pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels.to_string()),
            ("MODEL_SMALL".to_string(), "text:tiny".to_string()),
            ("MODEL_LARGE".to_string(), "edge:peer".to_string()),
            ("MODEL_POOLS_JSON".to_string(), pools.to_string()),
        ];
        let actual = match config::config_from_pairs(&pairs) {
            Ok(cfg) => {
                let aliases: serde_json::Map<String, Value> = cfg
                    .model_pools
                    .aliases
                    .iter()
                    .map(|(name, alias)| {
                        (
                            name.clone(),
                            json!(alias
                                .members
                                .iter()
                                .map(|m| json!({
                                    "model": m.model,
                                    "tools": m.tools,
                                    "text_only": m.text_only,
                                    "quality_rank": m.quality_rank,
                                    "floor": m.floor,
                                    "role": m.role,
                                }))
                                .collect::<Vec<_>>()),
                        )
                    })
                    .collect();
                json!({"ok": true, "aliases": aliases})
            }
            Err(_) => json!({"ok": false}),
        };
        assert_eq!(actual, *expected, "pool validation mismatch for case {idx}: {pools}");
    }
}

#[test]
fn channel_metadata_validation_golden_contract() {
    let cases: Vec<(Value, Value)> = vec![
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text"}), json!({"ok": true, "family": "", "accelerator": "", "size_class": ""})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "gemma", "accelerator": "apple", "size_class": "large"}), json!({"ok": true, "family": "gemma", "accelerator": "apple", "size_class": "large"})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen3.5", "accelerator": "gpu", "size_class": "small"}), json!({"ok": true, "family": "qwen3.5", "accelerator": "gpu", "size_class": "small"})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "bailing_v1-a", "accelerator": "npu", "size_class": "medium"}), json!({"ok": true, "family": "bailing_v1-a", "accelerator": "npu", "size_class": "medium"})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "lfm", "accelerator": "cpu"}), json!({"ok": true, "family": "lfm", "accelerator": "cpu", "size_class": ""})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "llama"}), json!({"ok": true, "family": "llama", "accelerator": "", "size_class": ""})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": "npu"}), json!({"ok": true, "family": "", "accelerator": "npu", "size_class": ""})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": "small"}), json!({"ok": true, "family": "", "accelerator": "", "size_class": "small"})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": ""}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "   "}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": " qwen"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen "}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen\n"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "Qwen"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen/3"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwén"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": null}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": 42}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": true}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": ""}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": " gpu"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": "GPU"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": "tpu"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": null}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": 1}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": ""}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": " small"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": "Large"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": "xl"}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": null}), json!({"ok": false})),
        (json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": false}), json!({"ok": false})),
    ];
    for (idx, (entry, expected)) in cases.iter().enumerate() {
        let pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), json!({"text": entry}).to_string()),
        ];
        let actual = match config::config_from_pairs(&pairs) {
            Ok(cfg) => {
                let c = &cfg.channels["text"];
                json!({
                    "ok": true,
                    "family": c.family.clone().unwrap_or_default(),
                    "accelerator": c.accelerator.clone().unwrap_or_default(),
                    "size_class": c.size_class.clone().unwrap_or_default(),
                })
            }
            Err(_) => json!({"ok": false}),
        };
        assert_eq!(actual, *expected, "channel metadata mismatch for case {idx}: {entry}");
    }
}

#[test]
fn channel_default_and_io_host_group_validation_golden_contract() {
    let cases: Vec<(Value, Value)> = vec![
        (
            json!({
                "channels": {
                    "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text", "host_group": "fluxibri-server", "draw_w": 180.0, "max_inflight": 2, "models": ["gpu-m"]},
                    "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": true, "draw_w": 35.0, "max_inflight": 1, "models": ["mac-m"]},
                    "pi-voice": {"base": "http://192.0.2.14:8085", "capability": "voice", "io_host_group": "pi", "draw_w": 8.0},
                },
                "small": "gpu-text:gpu-m",
                "large": "mac-m",
                "voice": "pi-voice:chain",
            }),
            json!({
                "ok": true,
                "default_channel": "mac-text",
                "unknown_route": ["mac-text", "unconfigured-model"],
                "swarm": ["mac-text:mac-m", "gpu-text:gpu-m"],
                "groups": {"gpu-text": ["fluxibri-server", "fluxibri-server", false], "mac-text": ["local", "", true], "pi-voice": ["local", "pi", false]},
            }),
        ),
        (
            json!({
                "channels": {
                    "text": {"base": "http://127.0.0.1:8088/v1", "capability": "text", "models": ["legacy-m"]},
                    "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": true, "models": ["mac-m"]},
                },
                "small": "text:legacy-m",
                "large": "mac-m",
            }),
            json!({
                "ok": true,
                "default_channel": "mac-text",
                "unknown_route": ["mac-text", "unconfigured-model"],
                "swarm": ["mac-text:mac-m", "text:legacy-m"],
                "groups": {"mac-text": ["local", "", true], "text": ["local", "", false]},
            }),
        ),
        (
            json!({
                "channels": {
                    "alpha": {"base": "http://127.0.0.1:8088/v1", "capability": "text", "models": ["alpha-m"]},
                    "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "models": ["legacy-m"]},
                },
                "small": "alpha:alpha-m",
                "large": "legacy-m",
            }),
            json!({
                "ok": true,
                "default_channel": "text",
                "unknown_route": ["text", "unconfigured-model"],
                "swarm": ["text:legacy-m", "alpha:alpha-m"],
                "groups": {"alpha": ["local", "", false], "text": ["local", "", false]},
            }),
        ),
        (
            json!({
                "channels": {
                    "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": false, "models": ["mac-m"]},
                },
                "small": "mac-m",
                "large": "mac-m",
            }),
            json!({
                "ok": true,
                "default_channel": "mac-text",
                "unknown_route": ["mac-text", "unconfigured-model"],
                "swarm": ["mac-text:mac-m"],
                "groups": {"mac-text": ["local", "", false]},
            }),
        ),
        (
            json!({
                "channels": {
                    "mac-text": {"base": "http://192.0.2.20:8080/v1", "capability": "text", "io_host_group": "local", "models": ["mac-m"]},
                    "pi-voice": {"base": "http://127.0.0.1:18085", "capability": "voice", "io_host_group": "pi"},
                },
                "small": "mac-m",
                "large": "mac-m",
                "voice": "pi-voice:chain",
            }),
            json!({
                "ok": true,
                "default_channel": "mac-text",
                "unknown_route": ["mac-text", "unconfigured-model"],
                "swarm": ["mac-text:mac-m"],
                "groups": {"mac-text": ["192.0.2.20", "", false], "pi-voice": ["local", "pi", false]},
            }),
        ),
        (json!({"channels": {"mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"}, "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text"}}}), json!({"ok": false})),
        (json!({"channels": {"mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": true}, "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text", "default": true}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"}, "vision": {"base": "http://127.0.0.1:8082/v1", "capability": "vision", "default": true}}, "vision": "vision:vl"}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"}, "voice": {"base": "http://192.0.2.14:8085", "capability": "voice", "default": false}}, "voice": "voice:chain"}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": null}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": "true"}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": 1}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": ""}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": "Bad Group"}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": "-leading"}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": null}}}), json!({"ok": false})),
        (json!({"channels": {"text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": 123}}}), json!({"ok": false})),
    ];

    for (idx, (case, expected)) in cases.iter().enumerate() {
        let mut pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), case["channels"].to_string()),
        ];
        for (field, key) in [
            ("small", "MODEL_SMALL"),
            ("large", "MODEL_LARGE"),
            ("vision", "MODEL_VISION"),
            ("voice", "VOICE_ALIAS"),
        ] {
            if let Some(val) = case.get(field).and_then(Value::as_str) {
                pairs.push((key.to_string(), val.to_string()));
            }
        }
        let actual = match config::config_from_pairs(&pairs) {
            Ok(cfg) => {
                let unknown = cfg.route_for("unconfigured-model").unwrap();
                let groups: serde_json::Map<String, Value> = cfg
                    .channels
                    .iter()
                    .map(|(name, c)| {
                        (
                            name.clone(),
                            json!([c.physical_group(), c.io_host_group(), c.is_default()]),
                        )
                    })
                    .collect();
                json!({
                    "ok": true,
                    "default_channel": cfg.default_channel().unwrap().name,
                    "unknown_route": [unknown.0, unknown.1],
                    "swarm": cfg.swarm_members().into_iter().map(|m| m.model).collect::<Vec<_>>(),
                    "groups": groups,
                })
            }
            Err(_) => json!({"ok": false}),
        };
        assert_eq!(actual, *expected, "channel default/io_host_group mismatch for case {idx}: {case}");
    }
}
