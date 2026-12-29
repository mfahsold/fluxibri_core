//! Compare Rust telemetry, forecast and configuration parsing with the
//! production Python implementations. HTTP proxying is not covered here.

use fluxibri_gate::config;
use fluxibri_gate::forecast::estimate;
use fluxibri_gate::policy::{Policy, Signals};
use fluxibri_gate::telemetry::{sample_timestamp, signals_from};
use serde_json::{json, Value};
use std::io::Write;
use std::process::{Command, Stdio};

fn python(root: &std::path::Path, script: &str, input: &Value) -> Value {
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
        .write_all(serde_json::to_string(input).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    serde_json::from_slice(&output.stdout).unwrap()
}

fn repo_root() -> std::path::PathBuf {
    std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap()
        .to_path_buf()
}

#[test]
fn telemetry_decoding_matches_python() {
    let root = repo_root();
    let payloads = vec![
        json!({"pv_w": 420.5, "load_w": 120, "battery_soc": 80, "battery_charge_w": 10, "price_cents": 25}),
        json!({"generation_w": "350", "consumption_w": "90", "soc": 55, "eur_per_kwh": 0.22}),
        json!({"solar_generation_w": 0, "price_eur_kwh": null}),
        json!({"pv_power_w": 1000, "house_load_w": 200, "battery_state_percent": 100}),
        json!({"pv_w": 100}),
        json!({}),
        json!([]),
        json!({"pv_w": true}),
        json!({"pv_w": -1}),
        json!({"pv_w": 100, "load_w": -5}),
        json!({"pv_w": 100, "battery_soc": 101}),
        json!({"pv_w": 100, "battery_soc": "nan"}),
        json!({"pv_w": 100, "load_w": "bad"}),
        // /energy v2 renewable grid fields, alias priority, negative surplus prices, and failures.
        json!({"pv_w": 0, "grid_renewable_pct": 82.4, "grid_co2_g_kwh": 95.0, "surplus_price_eur_kwh": -0.05}),
        json!({"pv_w": 0, "renewable_share_pct": 78, "green_grid_pct": 40, "co2_g_kwh": 110, "carbon_intensity_g_kwh": 220, "spot_price_eur_kwh": -0.01}),
        json!({"pv_w": 0, "green_grid_pct": "100", "carbon_intensity_g_kwh": 0}),
        json!({"pv_w": 0, "grid_renewable_pct": -0.1}),
        json!({"pv_w": 0, "grid_renewable_pct": 100.1}),
        json!({"pv_w": 0, "grid_renewable_pct": "nan"}),
        json!({"pv_w": 0, "grid_renewable_pct": true}),
        json!({"pv_w": 0, "grid_co2_g_kwh": -0.1}),
        json!({"pv_w": 0, "co2_g_kwh": "inf"}),
        json!({"pv_w": 0, "surplus_price_eur_kwh": "nan"}),
        json!({"pv_w": 0, "spot_price_eur_kwh": false}),
    ];
    let script = r#"import json,sys
sys.path.insert(0, "powergate")
from telemetry import signals_from
out=[]
for payload in json.load(sys.stdin):
    try:
        out.append({"ok": signals_from(payload).to_dict()})
    except ValueError:
        out.append({"err": True})
print(json.dumps(out))
"#;
    let reference = python(&root, script, &json!(payloads));
    for (index, payload) in payloads.iter().enumerate() {
        let actual = match signals_from(payload) {
            Ok(signals) => json!({"ok": signals}),
            Err(_) => json!({"err": true}),
        };
        assert_eq!(actual, reference[index], "payload {payload}");
    }
}

#[test]
fn timestamp_decoding_matches_python() {
    let root = repo_root();
    let payloads = vec![
        json!({"ts": 1700000000}),
        json!({"ts": 1700000000000i64}),
        json!({"updated_at": "2023-11-14T22:13:20Z"}),
        json!({"time": "2023-11-14T23:13:20+01:00"}),
        json!({"timestamp": "2023-11-14T22:13:20.250Z"}),
        json!({"ts": "1700000000"}),
        json!({"ts": "2023-11-14T22:13:20"}),
        json!({"pv_w": 1}),
        json!({"ts": true}),
        json!({"ts": "not-a-time"}),
        json!({"ts": "inf"}),
    ];
    let script = r#"import json,sys
sys.path.insert(0, "powergate")
from telemetry import sample_timestamp
out=[]
for payload in json.load(sys.stdin):
    try:
        out.append({"ok": sample_timestamp(payload)})
    except ValueError:
        out.append({"err": True})
print(json.dumps(out))
"#;
    let reference = python(&root, script, &json!(payloads));
    for (index, payload) in payloads.iter().enumerate() {
        let actual = match sample_timestamp(payload) {
            Ok(value) => json!({"ok": value}),
            Err(_) => json!({"err": true}),
        };
        assert_eq!(actual, reference[index], "payload {payload}");
    }
}

#[test]
fn forecast_estimates_match_python() {
    let root = repo_root();
    let cases = vec![
        json!({"points": [], "now": 10.0, "threshold": 100.0}),
        json!({"points": [[0.0, 100.0], [10.0, 120.0]], "now": 20.0, "threshold": 150.0}),
        json!({"points": [[0.0, 100.0], [60.0, 160.0], [120.0, 220.0]], "now": 180.0, "threshold": 350.0}),
        json!({"points": [[0.0, 400.0], [60.0, 340.0], [120.0, 280.0]], "now": 120.0, "threshold": 200.0}),
        json!({"points": [[0.0, 200.0], [60.0, 200.0], [120.0, 200.0]], "now": 120.0, "threshold": 150.0}),
        json!({"points": [[0.0, 200.0], [60.0, 200.0], [120.0, 200.0]], "now": 120.0, "threshold": 300.0}),
        json!({"points": [[0.0, 250.0], [60.0, 220.0], [120.0, 180.0]], "now": 120.0, "threshold": null}),
    ];
    let script = r#"import json,sys
from powergate.forecast import estimate
out=[]
for case in json.load(sys.stdin):
    points=[tuple(p) for p in case["points"]]
    trend,start,length=estimate(points, now=case["now"], threshold=case["threshold"])
    out.append({"trend": trend, "start": start, "length": length})
print(json.dumps(out))
"#;
    let reference = python(&root, script, &json!(cases));
    for (index, case) in cases.iter().enumerate() {
        let points: Vec<(f64, f64)> = case["points"]
            .as_array()
            .unwrap()
            .iter()
            .map(|point| {
                let pair = point.as_array().unwrap();
                (pair[0].as_f64().unwrap(), pair[1].as_f64().unwrap())
            })
            .collect();
        let (trend, start, length) = estimate(
            &points,
            case["now"].as_f64().unwrap(),
            case["threshold"].as_f64(),
        );
        let actual = json!({"trend": trend, "start": start, "length": length});
        assert_eq!(actual, reference[index], "case {case}");
    }
}

#[test]
fn example_environment_config_matches_python() {
    let root = repo_root();
    let path = root.join("deploy/hosts/workstation/powergate.env.example");
    let pairs = config::parse_env_text(&std::fs::read_to_string(&path).unwrap()).unwrap();
    let cfg = config::config_from_pairs(&pairs).unwrap();

    let script = r#"import json,sys
from powergate import config
values=json.load(sys.stdin)
values["FLUXIBRI_NETWORK_CONFIG"]="/nonexistent/fluxibri-network-config"
s=config.load(values)
print(json.dumps({
  "bind": s.bind, "port": s.port, "mode": s.mode,
  "endpoint": s.endpoint, "timeout": s.timeout, "ttl": s.ttl,
  "stale_max": s.stale_max,
  "models": {"small": s.models["small"], "large": s.models["large"]},
  "voice_model": s.voice_model, "vision_model": s.vision_model,
  "channels": {
    name: {
      "base": c.base, "capability": c.capability, "timeout": c.timeout,
      "draw_w": c.draw_w, "models": list(c.models),
      "max_inflight": c.max_inflight, "on_demand": c.on_demand,
      "text_only": c.text_only,
      "context_window": c.context_window,
      "context_counter": c.context_counter,
      "context_margin_tokens": c.context_margin_tokens,
      "host_group": c.host_group,
      "physical_group": c.physical_group,
      "family": c.family,
      "accelerator": c.accelerator,
      "size_class": c.size_class,
    }
    for name, c in sorted(s.channels.items())
  },
  "burst_min_surplus_w": float(s.policy.burst_min_surplus_w),
  "routes": {k: list(v) for k, v in sorted(s.routes.items())},
  "pools": {tier: [m.model for m in s.model_pools.get(tier, ())]
            for tier in ("small", "large")},
  "aliases": sorted(s.model_aliases),
}))
"#;
    let values: serde_json::Map<String, Value> = pairs
        .iter()
        .map(|(key, value)| (key.clone(), Value::String(value.clone())))
        .collect();
    let reference = python(&root, script, &Value::Object(values));
    let channels: serde_json::Map<String, Value> = cfg
        .channels
        .iter()
        .map(|(name, channel)| {
            (
                name.clone(),
                json!({
                    "base": channel.base,
                    "capability": channel.capability,
                    "timeout": channel.timeout(),
                    "draw_w": channel.draw_w,
                    "models": channel.models,
                    "max_inflight": channel.max_inflight.unwrap_or(0),
                    "on_demand": channel.on_demand(),
                    "text_only": channel.text_only(),
                    "context_window": channel.context_window(),
                    "context_counter": channel.context_counter.clone().unwrap_or_default(),
                    "context_margin_tokens": channel.context_margin_tokens(),
                    "host_group": channel.host_group.clone().unwrap_or_default(),
                    "physical_group": channel.physical_group(),
                    "family": channel.family.clone().unwrap_or_default(),
                    "accelerator": channel.accelerator.clone().unwrap_or_default(),
                    "size_class": channel.size_class.clone().unwrap_or_default(),
                }),
            )
        })
        .collect();
    let routes: serde_json::Map<String, Value> = cfg
        .routes
        .iter()
        .map(|(model, (channel, served))| (model.clone(), json!([channel, served])))
        .collect();
    let pools: serde_json::Map<String, Value> = [
        (
            "small".to_string(),
            json!(cfg
                .model_pools
                .small
                .iter()
                .map(|member| member.model.clone())
                .collect::<Vec<_>>()),
        ),
        (
            "large".to_string(),
            json!(cfg
                .model_pools
                .large
                .iter()
                .map(|member| member.model.clone())
                .collect::<Vec<_>>()),
        ),
    ]
    .into_iter()
    .collect();
    let actual = json!({
        "bind": cfg.bind,
        "port": cfg.port,
        "mode": cfg.mode,
        "endpoint": cfg.energy_endpoint,
        "timeout": cfg.energy_timeout,
        "ttl": cfg.energy_ttl,
        "stale_max": cfg.energy_stale_max,
        "models": {
            "small": cfg.models.small,
            "large": cfg.models.large,
        },
        "voice_model": cfg.voice_model,
        "vision_model": cfg.vision_model,
        "channels": channels,
        "burst_min_surplus_w": cfg.policy.burst_min_surplus_w,
        "routes": routes,
        "pools": pools,
        "aliases": cfg.model_pools.aliases.keys().cloned().collect::<Vec<_>>(),
    });
    assert_eq!(actual, reference);
}

#[test]
fn policy_voice_vision_and_freshness_match_python() {
    let root = repo_root();
    let signals = vec![
        json!({"pv_w": 0, "load_w": 120, "battery_soc": 0, "battery_charge_w": 0, "price_eur_kwh": null}),
        json!({"pv_w": 500, "load_w": 120, "battery_soc": 40, "battery_charge_w": 0, "price_eur_kwh": null}),
        json!({"pv_w": 1000, "load_w": 120, "battery_soc": 80, "battery_charge_w": 0, "price_eur_kwh": 0.1}),
    ];
    let script = r#"import json,sys
from dataclasses import asdict
from powergate.policy import Signals, Policy, decide_voice, decide_vision, refusal_code
out=[]
p=Policy()
for raw in json.load(sys.stdin):
    s=Signals(**raw)
    voice=decide_voice(s,p,"voice-model")
    vision=decide_vision(s,p,"vision-model")
    out.append({
      "voice": asdict(voice),
      "vision": asdict(vision),
      "voice_stale": asdict(p.with_signal_freshness(voice, stale=True)),
      "vision_stale": asdict(p.with_signal_freshness(vision, stale=True)),
      "codes": [refusal_code(r) for r in [
        "stale power signal", "background job waits for batch surplus",
        "not enough surplus for vision", "no production, battery below floor",
        "something else"]],
    })
print(json.dumps(out))
"#;
    let reference = python(&root, script, &json!(signals));
    let policy = Policy::default();
    for (index, raw) in signals.iter().enumerate() {
        let parsed: Signals = serde_json::from_value(raw.clone()).unwrap();
        let voice = policy.decide_voice(&parsed, "voice-model");
        let vision = policy.decide_vision(&parsed, "vision-model");
        let actual = json!({
            "voice": voice,
            "vision": vision,
            "voice_stale": policy.with_signal_freshness(&voice, true),
            "vision_stale": policy.with_signal_freshness(&vision, true),
            "codes": [
                fluxibri_gate::policy::refusal_code("stale power signal"),
                fluxibri_gate::policy::refusal_code("background job waits for batch surplus"),
                fluxibri_gate::policy::refusal_code("not enough surplus for vision"),
                fluxibri_gate::policy::refusal_code("no production, battery below floor"),
                fluxibri_gate::policy::refusal_code("something else"),
            ],
        });
        assert_eq!(actual, reference[index], "signals {raw}");
    }
}

#[test]
fn pool_member_validation_matches_python() {
    let root = repo_root();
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
    let pool_cases: Vec<Value> = vec![
        json!({"aliases": {"fleet": [{"model": "edge:peer"}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": 0, "floor": "small", "role": "draft"}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": 2, "floor": "large", "role": "synth"}]}}),
        json!({"small": [{"model": "edge:peer"}], "aliases": {}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": ""}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": null}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": false}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "floor": "medium"}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "role": ""}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "role": "   "}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "role": " padded "}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "role": null}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": null}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": -1}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": true}]}}),
        json!({"aliases": {"fleet": [{"model": "edge:peer", "quality_rank": 1.5}]}}),
        json!({"aliases": null}),
        json!({"aliases": []}),
    ];
    let script = r#"import json, sys
sys.path.insert(0, "powergate")
import config
data = json.load(sys.stdin)
out = []
for pools in data["cases"]:
    env = dict(data["base"], MODEL_POOLS_JSON=json.dumps(pools))
    try:
        s = config.load(env)
        aliases = {
            name: [
                {
                    "model": m.model,
                    "tools": list(m.tools),
                    "text_only": m.text_only,
                    "quality_rank": m.quality_rank,
                    "floor": m.floor,
                    "role": m.role,
                }
                for m in alias.members
            ]
            for name, alias in sorted(s.model_aliases.items())
        }
        out.append({"ok": True, "aliases": aliases})
    except config.ConfigError:
        out.append({"ok": False})
print(json.dumps(out))
"#;
    let base_env = json!({
        "POWERGATE_MODE": "off",
        "CHANNELS_JSON": channels.to_string(),
        "MODEL_SMALL": "text:tiny",
        "MODEL_LARGE": "edge:peer",
    });
    let reference = python(&root, script, &json!({"base": base_env, "cases": pool_cases}));
    for (idx, pools) in pool_cases.iter().enumerate() {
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
        assert_eq!(actual, reference[idx], "pool validation mismatch for case {idx}: {pools}");
    }
}

#[test]
fn channel_metadata_validation_matches_python() {
    let root = repo_root();
    let cases: Vec<Value> = vec![
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "gemma", "accelerator": "apple", "size_class": "large"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen3.5", "accelerator": "gpu", "size_class": "small"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "bailing_v1-a", "accelerator": "npu", "size_class": "medium"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "lfm", "accelerator": "cpu"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "llama"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": "npu"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": "small"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": ""}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "   "}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": " qwen"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen "}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen\n"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "Qwen"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwen/3"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": "qwén"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": null}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": 42}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "family": true}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": ""}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": " gpu"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": "GPU"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": "tpu"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": null}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "accelerator": 1}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": ""}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": " small"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": "Large"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": "xl"}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": null}),
        json!({"base": "http://127.0.0.1:8090/v1", "capability": "text", "size_class": false}),
    ];
    let script = r#"import json, sys
sys.path.insert(0, "powergate")
import config
out = []
for entry in json.load(sys.stdin):
    env = {
        "POWERGATE_MODE": "off",
        "CHANNELS_JSON": json.dumps({"text": entry}),
    }
    try:
        s = config.load(env)
        c = s.channels["text"]
        out.append({
            "ok": True,
            "family": c.family,
            "accelerator": c.accelerator,
            "size_class": c.size_class,
        })
    except config.ConfigError:
        out.append({"ok": False})
print(json.dumps(out))
"#;
    let reference = python(&root, script, &json!(cases));
    for (idx, entry) in cases.iter().enumerate() {
        let channels = json!({"text": entry}).to_string();
        let pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels),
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
        assert_eq!(
            actual, reference[idx],
            "channel metadata parity mismatch for case {idx}: {entry}"
        );
    }
}

#[test]
fn channel_default_and_io_host_group_validation_matches_python() {
    let root = repo_root();
    let cases: Vec<Value> = vec![
        // Explicit default on mac-text + explicit io_host_group on pi-voice.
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
        // Explicit default overrides legacy "text" name.
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8088/v1", "capability": "text", "models": ["legacy-m"]},
                "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": true, "models": ["mac-m"]},
            },
            "small": "text:legacy-m",
            "large": "mac-m",
        }),
        // Legacy "text" config without explicit default stays valid.
        json!({
            "channels": {
                "alpha": {"base": "http://127.0.0.1:8088/v1", "capability": "text", "models": ["alpha-m"]},
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "models": ["legacy-m"]},
            },
            "small": "alpha:alpha-m",
            "large": "legacy-m",
        }),
        // Sole non-"text" text channel with explicit default=false stays valid.
        json!({
            "channels": {
                "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": false, "models": ["mac-m"]},
            },
            "small": "mac-m",
            "large": "mac-m",
        }),
        // Explicit io_host_group="local" clears remote I/O group; tunneled voice keeps physical_group="local".
        json!({
            "channels": {
                "mac-text": {"base": "http://192.0.2.20:8080/v1", "capability": "text", "io_host_group": "local", "models": ["mac-m"]},
                "pi-voice": {"base": "http://127.0.0.1:18085", "capability": "voice", "io_host_group": "pi"},
            },
            "small": "mac-m",
            "large": "mac-m",
            "voice": "pi-voice:chain",
        }),
        // Multiple text channels without "text" or default=true -> reject.
        json!({
            "channels": {
                "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"},
                "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text"},
            },
        }),
        // Two text channels with default=true -> reject.
        json!({
            "channels": {
                "mac-text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": true},
                "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text", "default": true},
            },
        }),
        // default=true on vision -> reject.
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"},
                "vision": {"base": "http://127.0.0.1:8082/v1", "capability": "vision", "default": true},
            },
            "vision": "vision:vl",
        }),
        // default=false on voice -> reject.
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text"},
                "voice": {"base": "http://192.0.2.14:8085", "capability": "voice", "default": false},
            },
            "voice": "voice:chain",
        }),
        // Non-boolean default -> reject.
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": null},
            },
        }),
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": "true"},
            },
        }),
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "default": 1},
            },
        }),
        // Invalid io_host_group values -> reject.
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": ""},
            },
        }),
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": "Bad Group"},
            },
        }),
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": "-leading"},
            },
        }),
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": null},
            },
        }),
        json!({
            "channels": {
                "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "io_host_group": 123},
            },
        }),
    ];
    let script = r#"import json, sys
sys.path.insert(0, "powergate")
import config
out = []
for case in json.load(sys.stdin):
    env = {
        "POWERGATE_MODE": "off",
        "CHANNELS_JSON": json.dumps(case["channels"]),
    }
    if case.get("small"):
        env["MODEL_SMALL"] = case["small"]
    if case.get("large"):
        env["MODEL_LARGE"] = case["large"]
    if case.get("vision"):
        env["MODEL_VISION"] = case["vision"]
    if case.get("voice"):
        env["VOICE_ALIAS"] = case["voice"]
    try:
        s = config.load(env)
        out.append({
            "ok": True,
            "default_channel": s.default_channel().name,
            "unknown_route": list(s.route_for("unconfigured-model")),
            "swarm": [m.model for m in s.swarm_members()],
            "groups": {
                name: [c.physical_group, c.io_host_group, c.default]
                for name, c in sorted(s.channels.items())
            },
        })
    except config.ConfigError:
        out.append({"ok": False})
print(json.dumps(out))
"#;
    let reference = python(&root, script, &json!(cases));
    for (idx, case) in cases.iter().enumerate() {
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
        assert_eq!(
            actual, reference[idx],
            "channel default/io_host_group parity mismatch for case {idx}: {case}"
        );
    }
}
