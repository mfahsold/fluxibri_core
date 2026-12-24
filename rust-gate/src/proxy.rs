//! Pure helpers for the experimental inference proxy.
//!
//! Mirrors the corresponding helpers in `powergate/server.py` so tests can
//! compare the join/outcome rules without sockets.

pub const MAX_REQUEST_BODY_BYTES: usize = 32 * 1024 * 1024;
pub const MODEL_LOADING_RETRY_S: u32 = 5;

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
}
