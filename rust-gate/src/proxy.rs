//! Pure helpers for the experimental inference proxy.
//!
//! Mirrors the corresponding helpers in `powergate/server.py` so tests can
//! compare the join/outcome rules without sockets.

pub const MAX_REQUEST_BODY_BYTES: usize = 32 * 1024 * 1024;
pub const MODEL_LOADING_RETRY_S: u32 = 5;
pub const UNSUPPORTED_ENDPOINT_MESSAGE: &str =
    "Unsupported endpoint; Powergate serves /v1/chat/completions, /v1/models, /v1/images/*, and /v1/session*.";

/// True for the documented POST routes handled by Powergate.
pub fn is_supported_post_path(path: &str) -> bool {
    path == crate::routing::CHAT_COMPLETIONS_PATH
        || crate::routing::is_image_path(path)
        || matches!(path, "/v1/session" | "/v1/session/renew" | "/v1/session/end")
}

/// Validate a `POST /v1/chat/completions` JSON request body before routing,
/// acquiring a lease, or waking an upstream worker.
pub fn validate_chat_completions_body(body: &[u8]) -> Result<serde_json::Value, &'static str> {
    if body.is_empty() {
        return Err("chat completions request body must be a valid JSON object");
    }
    let payload: serde_json::Value = serde_json::from_slice(body)
        .map_err(|_| "chat completions request body must be a valid JSON object")?;
    let Some(object) = payload.as_object() else {
        return Err("chat completions request body must be a valid JSON object");
    };
    let Some(messages) = object.get("messages").and_then(serde_json::Value::as_array) else {
        return Err("chat completions request requires a non-empty messages array");
    };
    if messages.is_empty() {
        return Err("chat completions request requires a non-empty messages array");
    }
    if messages.iter().any(|item| !item.is_object()) {
        return Err("each entry in messages must be a JSON object");
    }
    Ok(payload)
}

/// Join the configured base and the client path without duplicating `/v1`.
pub fn upstream_url(base: &str, path: &str) -> String {
    // Configuration trims trailing slashes from channel bases; this matches
    // Python `powergate.server.upstream_url` exactly for the inputs it gets.
    if base.ends_with("/v1") && path.starts_with("/v1/") {
        format!("{}{}", base, &path[3..])
    } else {
        format!("{}{}", base, path)
    }
}

/// Recognize FastAPI-style loading notifications from a worker.
pub fn is_model_loading(status: u16, data: &[u8]) -> bool {
    if status != 503 || data.len() > 65536 {
        return false;
    }
    match serde_json::from_slice::<serde_json::Value>(data) {
        Ok(payload) => payload
            .get("detail")
            .and_then(|detail| detail.get("code"))
            .and_then(serde_json::Value::as_str)
            == Some("model_loading"),
        Err(_) => false,
    }
}

/// Classify an upstream answer for circuit and latency accounting.
pub fn response_outcome(status: u16, data: &[u8]) -> &'static str {
    if is_model_loading(status, data) {
        return "model_loading";
    }
    if (200..300).contains(&status) {
        return "complete";
    }
    if status >= 500 {
        return "upstream_error";
    }
    "client_error"
}

/// Feed an SSE chunk into line state; returns whether `data: [DONE]` was seen.
pub fn feed_sse_done(pending: &mut Vec<u8>, chunk: &[u8]) -> bool {
    pending.extend_from_slice(chunk);
    let mut saw_done = false;
    while let Some(position) = pending.iter().position(|byte| *byte == b'\n') {
        let line: Vec<u8> = pending.drain(..=position).collect();
        if line_is_done(&line[..line.len().saturating_sub(1)]) {
            saw_done = true;
        }
    }
    saw_done
}

/// Check the final unterminated line at EOF.
pub fn trailing_sse_done(pending: &[u8]) -> bool {
    line_is_done(pending)
}

fn line_is_done(raw: &[u8]) -> bool {
    let text = String::from_utf8_lossy(raw);
    let trimmed = text.trim();
    if let Some(rest) = trimmed.strip_prefix("data:") {
        return rest.trim() == "[DONE]";
    }
    false
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn upstream_url_does_not_duplicate_v1() {
        assert_eq!(
            upstream_url("http://127.0.0.1:8090/v1", "/v1/chat/completions"),
            "http://127.0.0.1:8090/v1/chat/completions"
        );
        assert_eq!(
            upstream_url("http://127.0.0.1:8090/v1/", "/v1/models"),
            "http://127.0.0.1:8090/v1//v1/models"
        );
        assert_eq!(
            upstream_url("http://127.0.0.1:8090", "/v1/chat/completions"),
            "http://127.0.0.1:8090/v1/chat/completions"
        );
        assert_eq!(
            upstream_url("http://127.0.0.1:8090/v1", "/v1/images/edits?x=1"),
            "http://127.0.0.1:8090/v1/images/edits?x=1"
        );
    }

    #[test]
    fn loading_detection_is_bounded_and_exact() {
        assert!(is_model_loading(
            503,
            br#"{"detail":{"code":"model_loading"}}"#
        ));
        assert!(!is_model_loading(
            500,
            br#"{"detail":{"code":"model_loading"}}"#
        ));
        assert!(!is_model_loading(503, b"not json"));
        assert!(!is_model_loading(503, &[b' '; 70_000]));
    }

    #[test]
    fn response_outcomes_match_gate_rules() {
        assert_eq!(response_outcome(200, b"{}"), "complete");
        assert_eq!(
            response_outcome(503, br#"{"detail":{"code":"model_loading"}}"#),
            "model_loading"
        );
        assert_eq!(response_outcome(503, b"{}"), "upstream_error");
        assert_eq!(response_outcome(400, b"{}"), "client_error");
    }

    #[test]
    fn chat_completions_body_validation_rejects_malformed_or_empty_messages() {
        assert!(validate_chat_completions_body(
            br#"{"model":"x","messages":[{"role":"user","content":"hi"}]}"#
        )
        .is_ok());
        for bad in [
            b"".as_slice(),
            b"{not valid json".as_slice(),
            b"[]".as_slice(),
            b"null".as_slice(),
            b"\"hello\"".as_slice(),
        ] {
            assert_eq!(
                validate_chat_completions_body(bad),
                Err("chat completions request body must be a valid JSON object")
            );
        }
        for bad in [
            br#"{"model":"x"}"#.as_slice(),
            br#"{"model":"x","messages":null}"#.as_slice(),
            br#"{"model":"x","messages":"hi"}"#.as_slice(),
            br#"{"model":"x","messages":{}}"#.as_slice(),
            br#"{"model":"x","messages":[]}"#.as_slice(),
        ] {
            assert_eq!(
                validate_chat_completions_body(bad),
                Err("chat completions request requires a non-empty messages array")
            );
        }
        for bad in [
            br#"{"model":"x","messages":["hello"]}"#.as_slice(),
            br#"{"model":"x","messages":[null]}"#.as_slice(),
            br#"{"model":"x","messages":[{"role":"user","content":"ok"},42]}"#.as_slice(),
        ] {
            assert_eq!(
                validate_chat_completions_body(bad),
                Err("each entry in messages must be a JSON object")
            );
        }
    }

    #[test]
    fn sse_done_marker_is_detected_across_chunks() {
        let mut pending = Vec::new();
        assert!(!feed_sse_done(&mut pending, b"data: {\"x\":1}\n\n"));
        assert!(!feed_sse_done(&mut pending, b"data: [DO"));
        assert!(!pending.is_empty());
        assert!(feed_sse_done(&mut pending, b"NE]\n"));
        assert!(!trailing_sse_done(&pending));
        assert!(trailing_sse_done(b"data: [DONE]"));
        assert!(!trailing_sse_done(b"event: done"));
    }

    #[test]
    fn supported_post_paths_reject_unsupported_v1_endpoints() {
        for allowed in [
            "/v1/chat/completions",
            "/v1/images/generations",
            "/v1/images/edits",
            "/v1/images/sprite-sheet",
            "/v1/session",
            "/v1/session/renew",
            "/v1/session/end",
        ] {
            assert!(is_supported_post_path(allowed), "{allowed}");
        }
        for rejected in [
            "/v1/messages",
            "/v1/messages/count_tokens",
            "/v1/responses",
            "/v1/completions",
            "/v1/models",
            "/v1/session/unknown",
            "/unknown",
        ] {
            assert!(!is_supported_post_path(rejected), "{rejected}");
        }
    }
}
