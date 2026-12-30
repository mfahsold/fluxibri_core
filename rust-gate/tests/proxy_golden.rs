//! Golden contract tests for pure Rust proxy helpers: upstream URL joining,
//! response outcomes, pre-proxy body validation, unknown-model routing,
//! supported POST paths, trace ID sanitization, and JSON/SSE usage extraction.

use fluxibri_gate::config::config_from_pairs;
use fluxibri_gate::policy::Signals;
use fluxibri_gate::proxy::{
    effective_trace_id, extract_json_usage, is_model_loading, is_supported_post_path,
    response_outcome, sanitize_trace_id, upstream_url, validate_chat_completions_body,
    SseInspector, MAX_SSE_INSPECT_LINE_BYTES, UNSUPPORTED_ENDPOINT_MESSAGE,
};
use fluxibri_gate::routing::{select_route, CHAT_COMPLETIONS_PATH};
use serde_json::{json, Value};

#[test]
fn upstream_url_and_response_outcomes_golden_contract() {
    let url_cases = [
        ("http://127.0.0.1:8090/v1", "/v1/chat/completions", "http://127.0.0.1:8090/v1/chat/completions"),
        ("http://127.0.0.1:8090/v1/", "/v1/models", "http://127.0.0.1:8090/v1//v1/models"),
        ("http://127.0.0.1:8090", "/v1/models", "http://127.0.0.1:8090/v1/models"),
        ("http://127.0.0.1:8090/v1", "/v1/images/edits?x=1", "http://127.0.0.1:8090/v1/images/edits?x=1"),
    ];
    for (base, path, expected) in url_cases {
        assert_eq!(upstream_url(base, path), expected);
    }

    let outcome_cases = [
        (200u16, "{}", false, "complete"),
        (503, r#"{"detail":{"code":"model_loading"}}"#, true, "model_loading"),
        (503, "{}", false, "upstream_error"),
        (400, "{}", false, "client_error"),
        (500, "not json", false, "upstream_error"),
        (503, "not json", false, "upstream_error"),
    ];
    for (status, body, expected_loading, expected_outcome) in outcome_cases {
        assert_eq!(is_model_loading(status, body.as_bytes()), expected_loading);
        assert_eq!(response_outcome(status, body.as_bytes()), expected_outcome);
    }
}

#[test]
fn chat_completions_validation_golden_contract() {
    let err_obj = "chat completions request body must be a valid JSON object";
    let err_arr = "chat completions request requires a non-empty messages array";
    let err_entry = "each entry in messages must be a JSON object";

    let raw_cases: Vec<(Vec<u8>, Option<&str>)> = vec![
        (b"".to_vec(), Some(err_obj)),
        (b"{not valid json".to_vec(), Some(err_obj)),
        (vec![0xff, 0xfe], Some(err_obj)),
        (b"[]".to_vec(), Some(err_obj)),
        (b"null".to_vec(), Some(err_obj)),
        (b"\"text\"".to_vec(), Some(err_obj)),
        (b"42".to_vec(), Some(err_obj)),
        (br#"{"model":"x","messages":[{"content":NaN}]}"#.to_vec(), Some(err_obj)),
        (br#"{"model":"x"}"#.to_vec(), Some(err_arr)),
        (br#"{"model":"x","messages":null}"#.to_vec(), Some(err_arr)),
        (br#"{"model":"x","messages":"hi"}"#.to_vec(), Some(err_arr)),
        (br#"{"model":"x","messages":{}}"#.to_vec(), Some(err_arr)),
        (br#"{"model":"x","messages":[]}"#.to_vec(), Some(err_arr)),
        (br#"{"model":"x","messages":["hello"]}"#.to_vec(), Some(err_entry)),
        (br#"{"model":"x","messages":[null]}"#.to_vec(), Some(err_entry)),
        (br#"{"model":"x","messages":[{"role":"user","content":"ok"},123]}"#.to_vec(), Some(err_entry)),
        (br#"{"model":"x","messages":[{"role":"user","content":"hi"}]}"#.to_vec(), None),
        (br#"{"messages":[{"role":"system","content":"s"},{"role":"user","content":"u"}]}"#.to_vec(), None),
    ];

    for (idx, (raw, expected_err)) in raw_cases.iter().enumerate() {
        match (validate_chat_completions_body(raw), expected_err) {
            (Ok(_), None) => {}
            (Err(msg), Some(exp)) => assert_eq!(msg, *exp, "case {idx}"),
            (res, exp) => panic!("case {idx} mismatch: got {res:?}, expected err={exp:?}"),
        }
    }
}

#[test]
fn unknown_model_routing_golden_contract_across_modes() {
    // Place "alpha" and "rocm" before "text" alphabetically to verify default_channel selection.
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
        (
            "mode_on_large",
            true,
            1000.0,
            100.0,
            50.0,
            "nonexistent-model-xyz-99999",
            json!({"label": "mode_on_large", "status": 200, "refused": false, "channel": "rocm", "served_model": "large-m", "tier": "large", "named_note": ""}),
        ),
        (
            "mode_on_large_colon",
            true,
            1000.0,
            100.0,
            50.0,
            "missing-chan:foo",
            json!({"label": "mode_on_large_colon", "status": 200, "refused": false, "channel": "rocm", "served_model": "large-m", "tier": "large", "named_note": ""}),
        ),
        (
            "mode_off_dev_signal",
            true,
            10000.0,
            0.0,
            0.0,
            "nonexistent-model-xyz-99999",
            json!({"label": "mode_off_dev_signal", "status": 200, "refused": false, "channel": "rocm", "served_model": "large-m", "tier": "large", "named_note": ""}),
        ),
        (
            "mode_on_small",
            true,
            300.0,
            100.0,
            50.0,
            "nonexistent-model-xyz-99999",
            json!({"label": "mode_on_small", "status": 200, "refused": false, "channel": "alpha", "served_model": "small-m", "tier": "small", "named_note": ""}),
        ),
        (
            "mode_on_dark",
            true,
            0.0,
            120.0,
            10.0,
            "nonexistent-model-xyz-99999",
            json!({"label": "mode_on_dark", "status": 503, "refused": true, "channel": null, "served_model": "", "tier": "idle", "named_note": ""}),
        ),
        (
            "bypass_unmetered",
            false,
            0.0,
            0.0,
            0.0,
            "nonexistent-model-xyz-99999",
            json!({"label": "bypass_unmetered", "status": 200, "refused": false, "channel": "text", "served_model": "nonexistent-model-xyz-99999", "tier": null, "named_note": ""}),
        ),
    ];

    for (label, metered, pv, load, soc, model, expected) in scenarios {
        let sig = Signals {
            pv_w: pv,
            load_w: load,
            battery_soc: soc,
            ..Default::default()
        };
        let payload = json!({"model": model, "messages": [{"role": "user", "content": "hi"}]});
        let route = select_route(
            Some(&payload),
            "interactive",
            metered,
            &cfg,
            Some(&sig),
            false,
            "",
            CHAT_COMPLETIONS_PATH,
            None,
        );
        let actual = json!({
            "label": label,
            "status": route.status,
            "refused": route.refused,
            "channel": route.channel_name(),
            "served_model": route.served_model,
            "tier": route.decision.as_ref().map(|d| d.tier.as_str()),
            "named_note": route.named_note,
        });
        assert_eq!(actual, expected, "routing mismatch for {label}");
    }
}

#[test]
fn supported_post_paths_and_message_golden_contract() {
    assert_eq!(
        UNSUPPORTED_ENDPOINT_MESSAGE,
        "Unsupported endpoint; Powergate serves /v1/chat/completions, /v1/models, /v1/images/*, and /v1/session*."
    );
    let cases = [
        ("/v1/chat/completions", true),
        ("/v1/images/generations", true),
        ("/v1/images/edits", true),
        ("/v1/images/sprite-sheet", true),
        ("/v1/session", true),
        ("/v1/session/renew", true),
        ("/v1/session/end", true),
        ("/v1/messages", false),
        ("/v1/messages/count_tokens", false),
        ("/v1/responses", false),
        ("/v1/completions", false),
        ("/v1/models", false),
        ("/v1/session/other", false),
        ("/unknown", false),
    ];
    for (path, expected) in cases {
        assert_eq!(is_supported_post_path(path), expected, "path {path}");
    }
}

#[test]
fn trace_id_sanitization_golden_contract() {
    let max_ok = "a".repeat(64);
    let too_long = "a".repeat(65);
    let cases: Vec<(Option<&str>, Option<&str>, &str)> = vec![
        (None, None, "r_fallback"),
        (Some(""), None, "r_fallback"),
        (Some("   \t  "), None, "r_fallback"),
        (Some("trace-1"), Some("trace-1"), "trace-1"),
        (Some("  trace_01.AB-cd\t "), Some("trace_01.AB-cd"), "trace_01.AB-cd"),
        (Some(&max_ok), Some(&max_ok), &max_ok),
        (Some(&too_long), None, "r_fallback"),
        (Some("has space"), None, "r_fallback"),
        (Some("bad/slash"), None, "r_fallback"),
        (Some("bad:colon"), None, "r_fallback"),
        (Some("bad\r\nX-Inject: 1"), None, "r_fallback"),
        (Some("bad\n"), None, "r_fallback"),
        (Some("bad\x1f"), None, "r_fallback"),
        (Some("bad!"), None, "r_fallback"),
        (Some("tr\u{00e4}ce"), None, "r_fallback"),
        (Some("prompt text with secret"), None, "r_fallback"),
    ];
    for (raw, expected_sanitized, expected_effective) in cases {
        assert_eq!(sanitize_trace_id(raw).as_deref(), expected_sanitized, "raw={raw:?}");
        assert_eq!(effective_trace_id(raw, "r_fallback"), expected_effective, "raw={raw:?}");
    }
}

#[test]
fn json_and_sse_usage_extraction_golden_contract() {
    let json_cases: Vec<(Vec<u8>, Option<u64>, Option<u64>)> = vec![
        (b"".to_vec(), None, None),
        (b"{}".to_vec(), None, None),
        (b"[]".to_vec(), None, None),
        (b"not json".to_vec(), None, None),
        (vec![0x89, b'P', b'N', b'G', 0x0d, 0x0a, 0x1a, 0x0a], None, None),
        (br#"{"usage":null}"#.to_vec(), None, None),
        (br#"{"usage":{"prompt_tokens":12,"completion_tokens":4,"total_tokens":16}}"#.to_vec(), Some(12), Some(4)),
        (br#"  {"usage":{"prompt_tokens":0,"completion_tokens":0}}  "#.to_vec(), Some(0), Some(0)),
        (br#"{"usage":{"prompt_tokens":18446744073709551615,"completion_tokens":1}}"#.to_vec(), Some(u64::MAX), Some(1)),
        (br#"{"usage":{"prompt_tokens":18446744073709551616,"completion_tokens":1}}"#.to_vec(), None, Some(1)),
        (br#"{"usage":{"prompt_tokens":-1,"completion_tokens":5}}"#.to_vec(), None, Some(5)),
        (br#"{"usage":{"prompt_tokens":12.0,"completion_tokens":4.5}}"#.to_vec(), None, None),
        (br#"{"usage":{"prompt_tokens":true,"completion_tokens":false}}"#.to_vec(), None, None),
        (br#"{"usage":{"prompt_tokens":"12","completion_tokens":null}}"#.to_vec(), None, None),
        (br#"{"usage":{"prompt_tokens":NaN,"completion_tokens":3}}"#.to_vec(), None, None),
        (br#"{"usage":{"prompt_tokens":42}}"#.to_vec(), Some(42), None),
        (br#"{"choices":[{"message":{"content":"secret prompt"}}],"usage":{"prompt_tokens":9,"completion_tokens":3}}"#.to_vec(), Some(9), Some(3)),
    ];
    for (idx, (raw, exp_prompt, exp_completion)) in json_cases.iter().enumerate() {
        let usage = extract_json_usage(raw);
        assert_eq!(usage.prompt_tokens, *exp_prompt, "json case {idx} prompt");
        assert_eq!(usage.completion_tokens, *exp_completion, "json case {idx} completion");
    }

    let mut huge_line = b"data: {\"choices\":[{\"delta\":{\"content\":\"".to_vec();
    huge_line.extend(std::iter::repeat_n(b'a', MAX_SSE_INSPECT_LINE_BYTES + 64));
    huge_line.extend_from_slice(b"\"}}]}\n\n");

    let sse_streams: Vec<(Vec<Vec<u8>>, Value)> = vec![
        (
            vec![
                b"data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}],\"usage\":null}\n\n".to_vec(),
                b"data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"choices\":[],\"usa".to_vec(),
                b"ge\":{\"prompt_tokens\":21,\"completion_tokens\":8,\"total_tokens\":29}}\n\n".to_vec(),
                b"data: [DO".to_vec(),
                b"NE]\n\n".to_vec(),
            ],
            json!({"saw_done": true, "saw_data": true, "prompt_tokens": 21, "completion_tokens": 8}),
        ),
        (
            vec![
                b"data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n".to_vec(),
                b"data: [DONE]\n\n".to_vec(),
            ],
            json!({"saw_done": true, "saw_data": true, "prompt_tokens": null, "completion_tokens": null}),
        ),
        (
            vec![
                huge_line,
                b"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":77,\"completion_tokens\":13}}\n\n".to_vec(),
                b"data: [DONE]".to_vec(),
            ],
            json!({"saw_done": true, "saw_data": true, "prompt_tokens": 77, "completion_tokens": 13}),
        ),
        (
            vec![
                b"data: {\"choices\":[{\"delta\":{\"content\":\"cut\"}}]}\n\n".to_vec(),
            ],
            json!({"saw_done": false, "saw_data": true, "prompt_tokens": null, "completion_tokens": null}),
        ),
    ];
    for (idx, (chunks, expected)) in sse_streams.iter().enumerate() {
        let mut insp = SseInspector::default();
        for chunk in chunks {
            insp.feed(chunk);
        }
        insp.finish();
        let actual = json!({
            "saw_done": insp.saw_done,
            "saw_data": insp.saw_data,
            "prompt_tokens": insp.usage.prompt_tokens,
            "completion_tokens": insp.usage.completion_tokens,
        });
        assert_eq!(actual, *expected, "sse stream case {idx}");
    }
}
