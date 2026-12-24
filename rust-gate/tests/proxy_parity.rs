//! Compare pure Rust proxy helpers with the production Python gate.
//! HTTP forwarding is covered by the Rust HTTP tests and remains experimental.

use fluxibri_gate::proxy::{is_model_loading, response_outcome, upstream_url};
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
