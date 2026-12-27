//! Pure context-window translation and completion fitting — port of
//! `powergate/context_budget.py`. No I/O, no clock.

use serde_json::{json, Map, Value};

pub const CHAT_COUNT_PATH: &str = "/v1/chat/completions/input_tokens";
pub const RESPONSES_COUNT_PATH: &str = "/v1/responses/input_tokens";

fn truthy(value: &Value) -> bool {
    match value {
        Value::Null => false,
        Value::Bool(flag) => *flag,
        Value::Number(number) => number.as_f64().map_or(false, |value| value != 0.0),
        Value::String(text) => !text.is_empty(),
        Value::Array(items) => !items.is_empty(),
        Value::Object(object) => !object.is_empty(),
    }
}

/// Translate a finalized, tool-free chat body to the worker's count API.
pub fn count_request(mode: &str, payload: &Value) -> Option<(String, Value)> {
    let object = payload.as_object()?;
    let messages = object.get("messages")?.as_array()?;
    if messages.is_empty() {
        return None;
    }
    if object.get("tools").map_or(false, truthy) {
        return None;
    }
    let mut inputs = Vec::with_capacity(messages.len());
    for message in messages {
        let item = message.as_object()?;
        let role = item.get("role")?.as_str()?;
        if !matches!(role, "system" | "developer" | "user" | "assistant") {
            return None;
        }
        let content = match item.get("content")? {
            Value::String(text) => Value::String(text.clone()),
            Value::Array(parts) => {
                let mut converted = Vec::with_capacity(parts.len());
                for part in parts {
                    let part_object = part.as_object()?;
                    if part_object.get("type").and_then(Value::as_str) != Some("text") {
                        return None;
                    }
                    let text = part_object.get("text")?.as_str()?;
                    converted.push(json!({"type": "input_text", "text": text}));
                }
                Value::Array(converted)
            }
            _ => return None,
        };
        if item.get("tool_calls").map_or(false, truthy) {
            return None;
        }
        inputs.push(json!({"role": role, "content": content}));
    }
    let path = match mode {
        "chat" => CHAT_COUNT_PATH,
        "responses" => RESPONSES_COUNT_PATH,
        _ => return None,
    };
    if mode == "chat" {
        return Some((path.to_string(), payload.clone()));
    }
    let mut body = Map::new();
    body.insert("model".into(), object.get("model")?.clone());
    body.insert("input".into(), Value::Array(inputs));
    for field in [
        "chat_template_kwargs",
        "enable_thinking",
        "reasoning",
        "reasoning_budget_tokens",
    ] {
        if let Some(value) = object.get(field) {
            body.insert(field.into(), value.clone());
        }
    }
    Some((path.to_string(), Value::Object(body)))
}

/// Use one explicit cap for the count check and the following generation.
pub fn reserve_completion(payload: &mut Value, default: u32) -> i64 {
    let Some(object) = payload.as_object_mut() else {
        return i64::from(default);
    };
    let max_completion = object.remove("max_completion_tokens");
    let max_tokens = object.get("max_tokens").cloned();
    let mut explicit = Vec::new();
    for value in [max_completion.as_ref(), max_tokens.as_ref()]
        .into_iter()
        .flatten()
    {
        if let Some(cap) = value.as_i64() {
            if cap > 0 {
                explicit.push(cap);
            }
        }
    }
    let reserve = explicit
        .into_iter()
        .min()
        .unwrap_or_else(|| i64::from(default));
    object.insert("max_tokens".into(), json!(reserve));
    reserve
}

/// Cap the answer allowance to the room the worker's window still has.
pub fn fit_completion(payload: &mut Value, reserve: i64, room: i64) -> i64 {
    let allowed = if reserve <= room { reserve } else { room };
    if allowed < 1 {
        return 0;
    }
    if let Some(object) = payload.as_object_mut() {
        object.insert("max_tokens".into(), json!(allowed));
    }
    allowed
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn translates_chat_and_responses_bodies() {
        let chat = json!({
            "model": "served",
            "messages": [
                {"role": "user", "content": [{"type": "text", "text": "Hi"}]},
                {"role": "assistant", "content": "Hello"},
            ],
            "chat_template_kwargs": {"enable_thinking": false},
        });
        let (path, body) = count_request("chat", &chat).unwrap();
        assert_eq!(path, CHAT_COUNT_PATH);
        assert_eq!(body["messages"][0]["content"][0]["type"], "text");
        let (path, body) = count_request("responses", &chat).unwrap();
        assert_eq!(path, RESPONSES_COUNT_PATH);
        assert_eq!(
            body,
            json!({
                "model": "served",
                "input": [
                    {"role": "user", "content": [{"type": "input_text", "text": "Hi"}]},
                    {"role": "assistant", "content": "Hello"},
                ],
                "chat_template_kwargs": {"enable_thinking": false},
            })
        );
    }

    #[test]
    fn forwards_reasoning_budget_tokens_and_thinking_controls() {
        for budget in [json!(0), json!(256), Value::Null] {
            let payload = json!({
                "model": "ling-3.0-tiny",
                "messages": [{"role": "user", "content": "Hi"}],
                "chat_template_kwargs": {"enable_thinking": false},
                "enable_thinking": false,
                "reasoning": "low",
                "reasoning_budget_tokens": budget,
            });
            let (chat_path, chat_body) = count_request("chat", &payload).unwrap();
            assert_eq!(chat_path, CHAT_COUNT_PATH);
            assert_eq!(chat_body["reasoning_budget_tokens"], budget);

            let (resp_path, resp_body) = count_request("responses", &payload).unwrap();
            assert_eq!(resp_path, RESPONSES_COUNT_PATH);
            assert_eq!(
                resp_body,
                json!({
                    "model": "ling-3.0-tiny",
                    "input": [{"role": "user", "content": "Hi"}],
                    "chat_template_kwargs": {"enable_thinking": false},
                    "enable_thinking": false,
                    "reasoning": "low",
                    "reasoning_budget_tokens": budget,
                })
            );
        }
        let plain = json!({
            "model": "ling-3.0-tiny",
            "messages": [{"role": "user", "content": "Hi"}],
        });
        let (_, resp_body) = count_request("responses", &plain).unwrap();
        assert!(resp_body.get("reasoning_budget_tokens").is_none());
    }

    #[test]
    fn rejects_tool_protocol_and_non_chat_messages() {
        let base = json!({
            "model": "m",
            "messages": [{"role": "user", "content": "Hi"}],
        });
        let mut with_tools = base.clone();
        with_tools["tools"] = json!([{"type": "function"}]);
        assert!(count_request("chat", &with_tools).is_none());
        let mut empty_tools = base.clone();
        empty_tools["tools"] = json!([]);
        assert!(count_request("chat", &empty_tools).is_some());
        for bad in [
            json!({"model": "m", "messages": []}),
            json!({"model": "m", "messages": [{"role": "tool", "content": "x"}]}),
            json!({"model": "m", "messages": [{"role": "user", "content": 3}]}),
            json!({"model": "m", "messages": [{"role": "user", "content": [{"type": "image_url"}]}]}),
            json!({"model": "m", "messages": [{"role": "user", "content": "x", "tool_calls": [{}]}]}),
        ] {
            assert!(count_request("chat", &bad).is_none(), "{bad}");
        }
        let mut empty_calls = base;
        empty_calls["messages"][0]["tool_calls"] = json!([]);
        assert!(count_request("chat", &empty_calls).is_some());
    }

    #[test]
    fn completion_caps_use_minimum_positive_integer_and_room() {
        let mut payload = json!({"max_completion_tokens": 200, "max_tokens": 300});
        assert_eq!(reserve_completion(&mut payload, 512), 200);
        assert_eq!(payload, json!({"max_tokens": 200}));
        let mut payload = json!({"max_tokens": 300.0});
        assert_eq!(reserve_completion(&mut payload, 512), 512);
        assert_eq!(payload, json!({"max_tokens": 512}));
        let mut payload = json!({"max_tokens": 100});
        assert_eq!(fit_completion(&mut payload, 512, 60), 60);
        assert_eq!(payload["max_tokens"], 60);
        assert_eq!(fit_completion(&mut payload, 512, 0), 0);
        assert_eq!(payload["max_tokens"], 60);
    }
}
