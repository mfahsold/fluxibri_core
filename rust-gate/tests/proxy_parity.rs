//! Compare pure Rust proxy helpers with the production Python gate.
//! HTTP forwarding is covered by the Rust HTTP tests and remains experimental.

use fluxibri_gate::config::config_from_pairs;
use fluxibri_gate::policy::Signals;
use fluxibri_gate::proxy::{
    effective_trace_id, extract_json_usage, is_model_loading, is_supported_post_path,
    response_outcome, sanitize_trace_id, upstream_url, validate_chat_completions_body,
    SseInspector, MAX_SSE_INSPECT_LINE_BYTES, UNSUPPORTED_ENDPOINT_MESSAGE,
};
use fluxibri_gate::routing::{select_route, CHAT_COMPLETIONS_PATH};
use serde_json::{json, Value};
use std::io::Write;
use std::process::{Command, Stdio};

#[test]
fn upstream_url_and_response_outcomes_match_python() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let url_cases = vec![
        json!({"base": "http://127.0.0.1:8090/v1", "path": "/v1/chat/completions"}),
        json!({"base": "http://127.0.0.1:8090/v1/", "path": "/v1/models"}),
        json!({"base": "http://127.0.0.1:8090", "path": "/v1/models"}),
        json!({"base": "http://127.0.0.1:8090/v1", "path": "/v1/images/edits?x=1"}),
    ];
    let outcome_cases = vec![
        json!({"status": 200, "body": "{}"}),
        json!({"status": 503, "body": r#"{"detail":{"code":"model_loading"}}"#}),
        json!({"status": 503, "body": "{}"}),
        json!({"status": 400, "body": "{}"}),
        json!({"status": 500, "body": "not json"}),
        json!({"status": 503, "body": "not json"}),
    ];
    let script = r#"import json,sys
sys.path.insert(0, "powergate")
import server
data=json.load(sys.stdin)
urls=[server.upstream_url(case["base"], case["path"]) for case in data["urls"]]
outcomes=[{
    "loading": server.Handler.is_model_loading(case["status"], case["body"].encode()),
    "outcome": server.Handler.response_outcome(case["status"], case["body"].encode()),
} for case in data["outcomes"]]
print(json.dumps({"urls": urls, "outcomes": outcomes}))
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
        .write_all(
            serde_json::to_string(&json!({"urls": url_cases, "outcomes": outcome_cases}))
                .unwrap()
                .as_bytes(),
        )
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Value = serde_json::from_slice(&output.stdout).unwrap();
    let urls: Vec<String> = url_cases
        .iter()
        .map(|case| {
            upstream_url(
                case["base"].as_str().unwrap(),
                case["path"].as_str().unwrap(),
            )
        })
        .collect();
    assert_eq!(json!(urls), reference["urls"]);
    let outcomes: Vec<Value> = outcome_cases
        .iter()
        .map(|case| {
            let status = case["status"].as_u64().unwrap() as u16;
            let body = case["body"].as_str().unwrap().as_bytes();
            json!({
                "loading": is_model_loading(status, body),
                "outcome": response_outcome(status, body),
            })
        })
        .collect();
    assert_eq!(json!(outcomes), reference["outcomes"]);
}

#[test]
fn chat_completions_validation_matches_python() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let raw_cases: Vec<Vec<u8>> = vec![
        b"".to_vec(),
        b"{not valid json".to_vec(),
        vec![0xff, 0xfe],
        b"[]".to_vec(),
        b"null".to_vec(),
        b"\"text\"".to_vec(),
        b"42".to_vec(),
        br#"{"model":"x","messages":[{"content":NaN}]}"#.to_vec(),
        br#"{"model":"x"}"#.to_vec(),
        br#"{"model":"x","messages":null}"#.to_vec(),
        br#"{"model":"x","messages":"hi"}"#.to_vec(),
        br#"{"model":"x","messages":{}}"#.to_vec(),
        br#"{"model":"x","messages":[]}"#.to_vec(),
        br#"{"model":"x","messages":["hello"]}"#.to_vec(),
        br#"{"model":"x","messages":[null]}"#.to_vec(),
        br#"{"model":"x","messages":[{"role":"user","content":"ok"},123]}"#.to_vec(),
        br#"{"model":"x","messages":[{"role":"user","content":"hi"}]}"#.to_vec(),
        br#"{"messages":[{"role":"system","content":"s"},{"role":"user","content":"u"}]}"#
            .to_vec(),
    ];
    let hex_cases: Vec<String> = raw_cases
        .iter()
        .map(|bytes| bytes.iter().map(|b| format!("{b:02x}")).collect())
        .collect();
    let script = r#"import json,sys
sys.path.insert(0, "powergate")
import server
cases = json.load(sys.stdin)
out = []
for item in cases:
    payload, err = server.validate_chat_completions_body(bytes.fromhex(item))
    out.append({"ok": payload is not None, "error": err})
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
        .write_all(serde_json::to_string(&hex_cases).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python validation reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Value = serde_json::from_slice(&output.stdout).unwrap();
    let rust_results: Vec<Value> = raw_cases
        .iter()
        .map(|raw| match validate_chat_completions_body(raw) {
            Ok(_) => json!({"ok": true, "error": null}),
            Err(message) => json!({"ok": false, "error": message}),
        })
        .collect();
    assert_eq!(json!(rust_results), reference);
}

#[test]
fn unknown_model_routing_matches_python_across_modes() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    // Place "alpha" and "rocm" before "text" alphabetically to verify default_channel parity.
    let channels = json!({
        "alpha": {"base": "http://127.0.0.1:18080/v1", "capability": "text", "models": ["small-m"], "draw_w": 15.0},
        "rocm": {"base": "http://127.0.0.1:18088/v1", "capability": "text", "models": ["large-m"], "draw_w": 250.0},
        "text": {"base": "http://127.0.0.1:18090/v1", "capability": "text", "models": ["local-m"], "draw_w": 35.0},
    });
    let env_pairs = vec![
        ("POWERGATE_MODE".to_string(), "off".to_string()),
        ("CHANNELS_JSON".to_string(), channels.to_string()),
        ("MODEL_SMALL".to_string(), "alpha:small-m".to_string()),
        ("MODEL_LARGE".to_string(), "rocm:large-m".to_string()),
    ];
    let cfg = config_from_pairs(&env_pairs).unwrap();
    let scenarios = [
        ("mode_on_large", true, 1000.0, 100.0, 50.0, "nonexistent-model-xyz-99999"),
        ("mode_on_large_colon", true, 1000.0, 100.0, 50.0, "missing-chan:foo"),
        ("mode_off_dev_signal", true, 10000.0, 0.0, 0.0, "nonexistent-model-xyz-99999"),
        ("mode_on_small", true, 300.0, 100.0, 50.0, "nonexistent-model-xyz-99999"),
        ("mode_on_dark", true, 0.0, 120.0, 10.0, "nonexistent-model-xyz-99999"),
        ("bypass_unmetered", false, 0.0, 0.0, 0.0, "nonexistent-model-xyz-99999"),
    ];
    let script = r#"import json,sys
sys.path.insert(0, "powergate")
import config, policy, routing
data = json.load(sys.stdin)
settings = config.load(data["env"])
out = []
for sc in data["scenarios"]:
    sig = policy.Signals(pv_w=sc["pv_w"], load_w=sc["load_w"], battery_soc=sc["soc"])
    payload = {"model": sc["model"], "messages": [{"role": "user", "content": "hi"}]}
    route = routing.select_route(
        payload=payload, job_class="interactive", metered=sc["metered"],
        settings=settings, signals=sig, stale=False, path="/v1/chat/completions",
    )
    out.append({
        "label": sc["label"],
        "status": route.status,
        "refused": route.refused,
        "channel": route.channel.name if route.channel else None,
        "served_model": route.served_model,
        "tier": route.decision.tier if route.decision else None,
        "named_note": route.named_note,
    })
print(json.dumps(out))
"#;
    let py_input = json!({
        "env": {
            "POWERGATE_MODE": "off",
            "CHANNELS_JSON": channels.to_string(),
            "MODEL_SMALL": "alpha:small-m",
            "MODEL_LARGE": "rocm:large-m",
        },
        "scenarios": scenarios.iter().map(|(label, metered, pv, load, soc, model)| json!({
            "label": label, "metered": metered, "pv_w": pv, "load_w": load, "soc": soc, "model": model,
        })).collect::<Vec<_>>(),
    });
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
        .write_all(serde_json::to_string(&py_input).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python routing reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Value = serde_json::from_slice(&output.stdout).unwrap();
    let rust_results: Vec<Value> = scenarios
        .iter()
        .map(|(label, metered, pv, load, soc, model)| {
            let sig = Signals {
                pv_w: *pv,
                load_w: *load,
                battery_soc: *soc,
                ..Default::default()
            };
            let payload = json!({"model": model, "messages": [{"role": "user", "content": "hi"}]});
            let route = select_route(
                Some(&payload),
                "interactive",
                *metered,
                &cfg,
                Some(&sig),
                false,
                "",
                CHAT_COMPLETIONS_PATH,
                None,
            );
            json!({
                "label": label,
                "status": route.status,
                "refused": route.refused,
                "channel": route.channel_name(),
                "served_model": route.served_model,
                "tier": route.decision.as_ref().map(|d| d.tier.as_str()),
                "named_note": route.named_note,
            })
        })
        .collect();
    assert_eq!(json!(rust_results), reference);
    // Lock down the exact contract assertions:
    // - mode=on (large surplus) and mode=off (development signal) resolve identically to MODEL_LARGE.
    assert_eq!(rust_results[0]["channel"], "rocm");
    assert_eq!(rust_results[0]["served_model"], "large-m");
    assert_eq!(rust_results[2]["channel"], "rocm");
    assert_eq!(rust_results[2]["served_model"], "large-m");
    // - mode=on (small surplus) falls back to MODEL_SMALL.
    assert_eq!(rust_results[3]["channel"], "alpha");
    assert_eq!(rust_results[3]["served_model"], "small-m");
    // - mode=on (dark) refuses 503.
    assert_eq!(rust_results[4]["status"], 503);
    assert_eq!(rust_results[4]["refused"], true);
    // - X-Power-Bypass (!metered) passes through verbatim to the default "text" channel.
    assert_eq!(rust_results[5]["channel"], "text");
    assert_eq!(rust_results[5]["served_model"], "nonexistent-model-xyz-99999");
}

#[test]
fn supported_post_paths_and_message_match_python() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let paths = vec![
        "/v1/chat/completions",
        "/v1/images/generations",
        "/v1/images/edits",
        "/v1/images/sprite-sheet",
        "/v1/session",
        "/v1/session/renew",
        "/v1/session/end",
        "/v1/messages",
        "/v1/messages/count_tokens",
        "/v1/responses",
        "/v1/completions",
        "/v1/models",
        "/v1/session/other",
        "/unknown",
    ];
    let script = r#"import json, sys
sys.path.insert(0, "powergate")
import server
paths = json.load(sys.stdin)
print(json.dumps({
    "message": server.UNSUPPORTED_ENDPOINT_MESSAGE,
    "supported": [server.is_supported_post_path(p) for p in paths],
}))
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
        .write_all(serde_json::to_string(&paths).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python supported POST path reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Value = serde_json::from_slice(&output.stdout).unwrap();
    assert_eq!(reference["message"], UNSUPPORTED_ENDPOINT_MESSAGE);
    let rust_supported: Vec<bool> = paths.iter().map(|p| is_supported_post_path(p)).collect();
    assert_eq!(json!(rust_supported), reference["supported"]);
}

#[test]
fn trace_id_sanitization_matches_python() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let max_ok = "a".repeat(64);
    let too_long = "a".repeat(65);
    let cases: Vec<Option<String>> = vec![
        None,
        Some("".into()),
        Some("   \t  ".into()),
        Some("trace-1".into()),
        Some("  trace_01.AB-cd\t ".into()),
        Some(max_ok),
        Some(too_long),
        Some("has space".into()),
        Some("bad/slash".into()),
        Some("bad:colon".into()),
        Some("bad\r\nX-Inject: 1".into()),
        Some("bad\n".into()),
        Some("bad\x1f".into()),
        Some("bad!".into()),
        Some("tr\u{00e4}ce".into()),
        Some("prompt text with secret".into()),
    ];
    let script = r#"import json, sys
sys.path.insert(0, "powergate")
import server
cases = json.load(sys.stdin)
out = []
for raw in cases:
    out.append({
        "sanitized": server.sanitize_trace_id(raw),
        "effective": server.effective_trace_id(raw, "r_fallback"),
    })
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
        "Python trace_id reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Value = serde_json::from_slice(&output.stdout).unwrap();
    let rust_results: Vec<Value> = cases
        .iter()
        .map(|raw| {
            json!({
                "sanitized": sanitize_trace_id(raw.as_deref()),
                "effective": effective_trace_id(raw.as_deref(), "r_fallback"),
            })
        })
        .collect();
    assert_eq!(json!(rust_results), reference);
}

#[test]
fn json_and_sse_usage_extraction_matches_python() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let json_cases: Vec<Vec<u8>> = vec![
        b"".to_vec(),
        b"{}".to_vec(),
        b"[]".to_vec(),
        b"not json".to_vec(),
        vec![0x89, b'P', b'N', b'G', 0x0d, 0x0a, 0x1a, 0x0a],
        br#"{"usage":null}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":12,"completion_tokens":4,"total_tokens":16}}"#.to_vec(),
        br#"  {"usage":{"prompt_tokens":0,"completion_tokens":0}}  "#.to_vec(),
        br#"{"usage":{"prompt_tokens":18446744073709551615,"completion_tokens":1}}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":18446744073709551616,"completion_tokens":1}}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":-1,"completion_tokens":5}}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":12.0,"completion_tokens":4.5}}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":true,"completion_tokens":false}}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":"12","completion_tokens":null}}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":NaN,"completion_tokens":3}}"#.to_vec(),
        br#"{"usage":{"prompt_tokens":42}}"#.to_vec(),
        br#"{"choices":[{"message":{"content":"secret prompt"}}],"usage":{"prompt_tokens":9,"completion_tokens":3}}"#.to_vec(),
    ];
    let mut huge_line = b"data: {\"choices\":[{\"delta\":{\"content\":\"".to_vec();
    huge_line.extend(std::iter::repeat_n(b'a', MAX_SSE_INSPECT_LINE_BYTES + 64));
    huge_line.extend_from_slice(b"\"}}]}\n\n");

    let sse_streams: Vec<Vec<Vec<u8>>> = vec![
        vec![
            b"data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}],\"usage\":null}\n\n".to_vec(),
            b"data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[],\"usa".to_vec(),
            b"ge\":{\"prompt_tokens\":21,\"completion_tokens\":8,\"total_tokens\":29}}\n\n".to_vec(),
            b"data: [DO".to_vec(),
            b"NE]\n\n".to_vec(),
        ],
        vec![
            b"data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n".to_vec(),
            b"data: [DONE]\n\n".to_vec(),
        ],
        vec![
            huge_line,
            b"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":77,\"completion_tokens\":13}}\n\n".to_vec(),
            b"data: [DONE]".to_vec(),
        ],
        vec![
            b"data: {\"choices\":[{\"delta\":{\"content\":\"cut\"}}]}\n\n".to_vec(),
        ],
    ];
    let py_input = json!({
        "json_cases": json_cases.iter().map(|bytes| {
            bytes.iter().map(|b| format!("{b:02x}")).collect::<String>()
        }).collect::<Vec<_>>(),
        "sse_streams": sse_streams.iter().map(|chunks| {
            chunks.iter().map(|bytes| {
                bytes.iter().map(|b| format!("{b:02x}")).collect::<String>()
            }).collect::<Vec<_>>()
        }).collect::<Vec<_>>(),
    });
    let script = r#"import json, sys
sys.path.insert(0, "powergate")
import server
data = json.load(sys.stdin)
json_out = []
for hex_raw in data["json_cases"]:
    p, c = server.extract_json_usage(bytes.fromhex(hex_raw))
    json_out.append({"prompt_tokens": p, "completion_tokens": c})
sse_out = []
for chunks in data["sse_streams"]:
    insp = server.SseInspector()
    for hex_chunk in chunks:
        insp.feed(bytes.fromhex(hex_chunk))
    insp.finish()
    sse_out.append({
        "saw_done": insp.saw_done,
        "saw_data": insp.saw_data,
        "prompt_tokens": insp.prompt_tokens,
        "completion_tokens": insp.completion_tokens,
    })
print(json.dumps({"json": json_out, "sse": sse_out}))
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
        .write_all(serde_json::to_string(&py_input).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python usage reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Value = serde_json::from_slice(&output.stdout).unwrap();
    let rust_json: Vec<Value> = json_cases
        .iter()
        .map(|raw| {
            let usage = extract_json_usage(raw);
            json!({
                "prompt_tokens": usage.prompt_tokens,
                "completion_tokens": usage.completion_tokens,
            })
        })
        .collect();
    assert_eq!(json!(rust_json), reference["json"]);
    let rust_sse: Vec<Value> = sse_streams
        .iter()
        .map(|chunks| {
            let mut insp = SseInspector::default();
            for chunk in chunks {
                insp.feed(chunk);
            }
            insp.finish();
            json!({
                "saw_done": insp.saw_done,
                "saw_data": insp.saw_data,
                "prompt_tokens": insp.usage.prompt_tokens,
                "completion_tokens": insp.usage.completion_tokens,
            })
        })
        .collect();
    assert_eq!(json!(rust_sse), reference["sse"]);
}
