//! Golden contract tests for pure context-budget helpers (`count_request`,
//! `reserve_completion`, and `fit_completion`).

use fluxibri_gate::context_budget::{count_request, fit_completion, reserve_completion};
use serde_json::{json, Value};

#[test]
fn context_translation_and_fitting_golden_contract() {
    let cases: Vec<(Value, Value)> = vec![
        (
            json!({
                "model": "served",
                "messages": [{"role": "user", "content": "Hallo"}],
            }),
            json!({
                "chat": {"path": "/v1/chat/completions/input_tokens", "body": {"model": "served", "messages": [{"role": "user", "content": "Hallo"}]}},
                "responses": {"path": "/v1/responses/input_tokens", "body": {"model": "served", "input": [{"role": "user", "content": "Hallo"}]}},
            }),
        ),
        (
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
                "chat": {
                    "path": "/v1/chat/completions/input_tokens",
                    "body": {
                        "model": "served",
                        "messages": [
                            {"role": "system", "content": "Regel"},
                            {"role": "user", "content": [{"type": "text", "text": "Hi"}]},
                            {"role": "assistant", "content": "Antwort"},
                        ],
                        "chat_template_kwargs": {"enable_thinking": false},
                        "reasoning": "low",
                    },
                },
                "responses": {
                    "path": "/v1/responses/input_tokens",
                    "body": {
                        "model": "served",
                        "input": [
                            {"role": "system", "content": "Regel"},
                            {"role": "user", "content": [{"type": "input_text", "text": "Hi"}]},
                            {"role": "assistant", "content": "Antwort"},
                        ],
                        "chat_template_kwargs": {"enable_thinking": false},
                        "reasoning": "low",
                    },
                },
            }),
        ),
        (
            json!({
                "model": "ling-3.0-tiny",
                "messages": [{"role": "user", "content": "Kurze Antwort"}],
                "chat_template_kwargs": {"enable_thinking": false},
                "enable_thinking": false,
                "reasoning": "none",
                "reasoning_budget_tokens": 0,
            }),
            json!({
                "chat": {
                    "path": "/v1/chat/completions/input_tokens",
                    "body": {
                        "model": "ling-3.0-tiny",
                        "messages": [{"role": "user", "content": "Kurze Antwort"}],
                        "chat_template_kwargs": {"enable_thinking": false},
                        "enable_thinking": false,
                        "reasoning": "none",
                        "reasoning_budget_tokens": 0,
                    },
                },
                "responses": {
                    "path": "/v1/responses/input_tokens",
                    "body": {
                        "model": "ling-3.0-tiny",
                        "input": [{"role": "user", "content": "Kurze Antwort"}],
                        "chat_template_kwargs": {"enable_thinking": false},
                        "enable_thinking": false,
                        "reasoning": "none",
                        "reasoning_budget_tokens": 0,
                    },
                },
            }),
        ),
        (
            json!({
                "model": "ling-3.0-tiny",
                "messages": [{"role": "user", "content": "Mit Denkpuffer"}],
                "reasoning_budget_tokens": 256,
            }),
            json!({
                "chat": {
                    "path": "/v1/chat/completions/input_tokens",
                    "body": {
                        "model": "ling-3.0-tiny",
                        "messages": [{"role": "user", "content": "Mit Denkpuffer"}],
                        "reasoning_budget_tokens": 256,
                    },
                },
                "responses": {
                    "path": "/v1/responses/input_tokens",
                    "body": {
                        "model": "ling-3.0-tiny",
                        "input": [{"role": "user", "content": "Mit Denkpuffer"}],
                        "reasoning_budget_tokens": 256,
                    },
                },
            }),
        ),
        (
            json!({
                "model": "ling-3.0-tiny",
                "messages": [{"role": "user", "content": "Null-Budget"}],
                "reasoning_budget_tokens": null,
            }),
            json!({
                "chat": {
                    "path": "/v1/chat/completions/input_tokens",
                    "body": {
                        "model": "ling-3.0-tiny",
                        "messages": [{"role": "user", "content": "Null-Budget"}],
                        "reasoning_budget_tokens": null,
                    },
                },
                "responses": {
                    "path": "/v1/responses/input_tokens",
                    "body": {
                        "model": "ling-3.0-tiny",
                        "input": [{"role": "user", "content": "Null-Budget"}],
                        "reasoning_budget_tokens": null,
                    },
                },
            }),
        ),
        (
            json!({
                "model": "served",
                "messages": [{"role": "user", "content": "Hi"}],
                "tools": [{"type": "function", "function": {"name": "lookup"}}],
            }),
            json!({"chat": null, "responses": null}),
        ),
        (
            json!({
                "model": "served",
                "messages": [{"role": "user", "content": "Hi"}],
                "tools": [],
            }),
            json!({
                "chat": {"path": "/v1/chat/completions/input_tokens", "body": {"model": "served", "messages": [{"role": "user", "content": "Hi"}], "tools": []}},
                "responses": {"path": "/v1/responses/input_tokens", "body": {"model": "served", "input": [{"role": "user", "content": "Hi"}]}},
            }),
        ),
        (json!({"model": "served", "messages": []}), json!({"chat": null, "responses": null})),
        (json!({"model": "served", "messages": [{"role": "tool", "content": "x"}]}), json!({"chat": null, "responses": null})),
        (json!({"model": "served", "messages": [{"role": "user", "content": 4}]}), json!({"chat": null, "responses": null})),
        (
            json!({"model": "served", "messages": [{"role": "user", "content": [
                {"type": "image_url", "image_url": {"url": "data:image/png;base64,AA"}}
            ]}]}),
            json!({"chat": null, "responses": null}),
        ),
        (
            json!({"model": "served", "messages": [{"role": "user", "content": "Hi", "tool_calls": [{}]}]}),
            json!({"chat": null, "responses": null}),
        ),
        (
            json!({"model": "served", "messages": [{"role": "user", "content": "Hi"}], "tool_calls": []}),
            json!({
                "chat": {"path": "/v1/chat/completions/input_tokens", "body": {"model": "served", "messages": [{"role": "user", "content": "Hi"}], "tool_calls": []}},
                "responses": {"path": "/v1/responses/input_tokens", "body": {"model": "served", "input": [{"role": "user", "content": "Hi"}]}},
            }),
        ),
    ];

    for (idx, (payload, expected)) in cases.iter().enumerate() {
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
        assert_eq!(Value::Object(row), *expected, "count_request mismatch on case {idx}");
    }

    let cap_cases: Vec<(Value, u32, i64, i64, Value)> = vec![
        (
            json!({"max_tokens": 300, "max_completion_tokens": 200}),
            512,
            200,
            150,
            json!({"reserved": 200, "after_reserve": {"max_tokens": 200}, "fitted": 150, "after_fit": {"max_tokens": 150}}),
        ),
        (
            json!({"max_tokens": 0, "max_completion_tokens": -1}),
            512,
            512,
            600,
            json!({"reserved": 512, "after_reserve": {"max_tokens": 512}, "fitted": 512, "after_fit": {"max_tokens": 512}}),
        ),
        (
            json!({"max_tokens": 300.0, "max_completion_tokens": true}),
            512,
            512,
            0,
            json!({"reserved": 512, "after_reserve": {"max_tokens": 512}, "fitted": 0, "after_fit": {"max_tokens": 512}}),
        ),
        (
            json!({"max_tokens": 80}),
            512,
            80,
            20,
            json!({"reserved": 80, "after_reserve": {"max_tokens": 80}, "fitted": 20, "after_fit": {"max_tokens": 20}}),
        ),
    ];

    for (idx, (initial, default_tokens, reserve, room, expected)) in cap_cases.into_iter().enumerate() {
        let mut payload = initial;
        let reserved = reserve_completion(&mut payload, default_tokens);
        let after_reserve = payload.clone();
        let fitted = fit_completion(&mut payload, reserve, room);
        let actual = json!({
            "reserved": reserved,
            "after_reserve": after_reserve,
            "fitted": fitted,
            "after_fit": payload,
        });
        assert_eq!(actual, expected, "completion cap mismatch on case {idx}");
    }
}
