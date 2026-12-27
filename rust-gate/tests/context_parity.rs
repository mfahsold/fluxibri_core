//! Compare pure context-budget helpers with `powergate/context_budget.py`.

use fluxibri_gate::context_budget::{count_request, fit_completion, reserve_completion};
use serde_json::{json, Value};
use std::io::Write;
use std::process::{Command, Stdio};

#[test]
fn context_translation_and_fitting_match_python() {
    let root = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
        .parent()
        .unwrap();
    let payloads = vec![
        json!({
            "model": "served",
            "messages": [{"role": "user", "content": "Hallo"}],
        }),
        json!({
            "model": "served",
            "messages": [
                {"role": "system", "content": "Regel"},
                {"role": "user", "content": [{"type": "text", "text": "Hi"}]},
                {"role": "assistant", "content": "Antwort"},
            ],
            "chat_template_kwargs": {"enable_thinking": false},
            "reasoning": "low",
        }),
        json!({
            "model": "ling-3.0-tiny",
            "messages": [{"role": "user", "content": "Kurze Antwort"}],
            "chat_template_kwargs": {"enable_thinking": false},
            "enable_thinking": false,
            "reasoning": "none",
            "reasoning_budget_tokens": 0,
        }),
        json!({
            "model": "ling-3.0-tiny",
            "messages": [{"role": "user", "content": "Mit Denkpuffer"}],
            "reasoning_budget_tokens": 256,
        }),
        json!({
            "model": "ling-3.0-tiny",
            "messages": [{"role": "user", "content": "Null-Budget"}],
            "reasoning_budget_tokens": null,
        }),
        json!({
            "model": "served",
            "messages": [{"role": "user", "content": "Hi"}],
            "tools": [{"type": "function", "function": {"name": "lookup"}}],
        }),
        json!({
            "model": "served",
            "messages": [{"role": "user", "content": "Hi"}],
            "tools": [],
        }),
        json!({"model": "served", "messages": []}),
        json!({"model": "served", "messages": [{"role": "tool", "content": "x"}]}),
        json!({"model": "served", "messages": [{"role": "user", "content": 4}]}),
        json!({"model": "served", "messages": [{"role": "user", "content": [
            {"type": "image_url", "image_url": {"url": "data:image/png;base64,AA"}}
        ]}]}),
        json!({"model": "served", "messages": [{"role": "user", "content": "Hi", "tool_calls": [{}]}]}),
        json!({"model": "served", "messages": [{"role": "user", "content": "Hi"}], "tool_calls": []}),
    ];
    let scripts = r#"import json,sys
sys.path.insert(0, "powergate")
from context_budget import count_request, reserve_completion, fit_completion
data=json.load(sys.stdin)
out={"counts": []}
for payload in data["payloads"]:
    row={}
    for mode in ("chat", "responses"):
        translated=count_request(mode, dict(payload))
        row[mode]=None if translated is None else {"path": translated[0], "body": translated[1]}
    out["counts"].append(row)
out["caps"]=[] 
for case in data["caps"]:
    payload=json.loads(json.dumps(case["payload"]))
    reserved=reserve_completion(payload, case["default"])
    first=json.loads(json.dumps(payload))
    fitted=fit_completion(payload, case["reserve"], case["room"])
    out["caps"].append({"reserved": reserved, "after_reserve": first, "fitted": fitted, "after_fit": payload})
print(json.dumps(out))
"#;
    let caps = vec![
        json!({"payload": {"max_tokens": 300, "max_completion_tokens": 200}, "default": 512, "reserve": 200, "room": 150}),
        json!({"payload": {"max_tokens": 0, "max_completion_tokens": -1}, "default": 512, "reserve": 512, "room": 600}),
        json!({"payload": {"max_tokens": 300.0, "max_completion_tokens": true}, "default": 512, "reserve": 512, "room": 0}),
        json!({"payload": {"max_tokens": 80}, "default": 512, "reserve": 80, "room": 20}),
    ];
    let input = json!({"payloads": payloads, "caps": caps});
    let mut child = Command::new("python3")
        .current_dir(root)
        .arg("-c")
        .arg(scripts)
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .spawn()
        .unwrap();
    child
        .stdin
        .take()
        .unwrap()
        .write_all(serde_json::to_string(&input).unwrap().as_bytes())
        .unwrap();
    let output = child.wait_with_output().unwrap();
    assert!(
        output.status.success(),
        "Python reference failed: {}",
        String::from_utf8_lossy(&output.stderr)
    );
    let reference: Value = serde_json::from_slice(&output.stdout).unwrap();
    let counts: Vec<Value> = payloads
        .iter()
        .map(|payload| {
            let mut row = serde_json::Map::new();
            for mode in ["chat", "responses"] {
                row.insert(
                    mode.into(),
                    match count_request(mode, payload) {
                        Some((path, body)) => json!({"path": path, "body": body}),
                        None => Value::Null,
                    },
                );
            }
            Value::Object(row)
        })
        .collect();
    assert_eq!(json!(counts), reference["counts"]);
    let rust_caps: Vec<Value> = caps
        .iter()
        .map(|case| {
            let mut payload = case["payload"].clone();
            let reserved = reserve_completion(&mut payload, case["default"].as_u64().unwrap() as u32);
            let after_reserve = payload.clone();
            let fitted = fit_completion(
                &mut payload,
                case["reserve"].as_i64().unwrap(),
                case["room"].as_i64().unwrap(),
            );
            json!({
                "reserved": reserved,
                "after_reserve": after_reserve,
                "fitted": fitted,
                "after_fit": payload,
            })
        })
        .collect();
    assert_eq!(json!(rust_caps), reference["caps"]);
}
