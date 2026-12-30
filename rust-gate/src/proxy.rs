//! Pure HTTP proxy helpers for Fluxibri Powergate: upstream URL joining,
//! loading detection, response classification, body validation, and usage extraction.

pub const MAX_REQUEST_BODY_BYTES: usize = 32 * 1024 * 1024;
pub const MAX_TRACE_ID_LEN: usize = 64;
pub const MAX_SSE_INSPECT_LINE_BYTES: usize = 65_536;
pub const MODEL_LOADING_RETRY_S: u32 = 5;
pub const UNSUPPORTED_ENDPOINT_MESSAGE: &str =
    "Unsupported endpoint; Powergate serves /v1/chat/completions, /v1/models, /v1/images/*, and /v1/session*.";

/// Validate an optional caller-supplied `X-Fluxibri-Trace` header value.
/// Trims HTTP OWS (` ` / `\t`) and accepts only ASCII `[A-Za-z0-9._-]` up to 64 chars.
pub fn sanitize_trace_id(supplied: Option<&str>) -> Option<String> {
    let value = supplied?.trim_matches(|ch| matches!(ch, ' ' | '\t'));
    if value.is_empty()
        || value.len() > MAX_TRACE_ID_LEN
        || !value
            .chars()
            .all(|ch| ch.is_ascii_alphanumeric() || matches!(ch, '.' | '_' | '-'))
    {
        return None;
    }
    Some(value.to_string())
}

/// Resolve the `trace_id` logged on `gate.forward`: sanitized caller trace ID
/// when present and valid, otherwise the gate's own `request_id`.
pub fn effective_trace_id(supplied: Option<&str>, request_id: &str) -> String {
    sanitize_trace_id(supplied).unwrap_or_else(|| request_id.to_string())
}

/// Optional prompt-free token counts extracted from OpenAI JSON or SSE usage chunks.
#[derive(Debug, Default, Clone, Copy, PartialEq, Eq)]
pub struct TokenUsage {
    pub prompt_tokens: Option<u64>,
    pub completion_tokens: Option<u64>,
}

impl TokenUsage {
    pub fn is_empty(&self) -> bool {
        self.prompt_tokens.is_none() && self.completion_tokens.is_none()
    }

    pub fn merge(&mut self, other: TokenUsage) {
        if other.prompt_tokens.is_some() {
            self.prompt_tokens = other.prompt_tokens;
        }
        if other.completion_tokens.is_some() {
            self.completion_tokens = other.completion_tokens;
        }
    }
}

fn trim_ascii_bytes(mut bytes: &[u8]) -> &[u8] {
    while let Some(&first) = bytes.first() {
        if matches!(first, b' ' | b'\t' | b'\r' | b'\n' | 0x0c) {
            bytes = &bytes[1..];
        } else {
            break;
        }
    }
    while let Some(&last) = bytes.last() {
        if matches!(last, b' ' | b'\t' | b'\r' | b'\n' | 0x0c) {
            bytes = &bytes[..bytes.len() - 1];
        } else {
            break;
        }
    }
    bytes
}

/// Extract optional non-negative integer `usage.prompt_tokens` and
/// `usage.completion_tokens` from an OpenAI JSON object. Prompt-free.
pub fn extract_json_usage(data: &[u8]) -> TokenUsage {
    let trimmed = trim_ascii_bytes(data);
    if !trimmed.starts_with(b"{") || !trimmed.windows(7).any(|window| window == b"\"usage\"") {
        return TokenUsage::default();
    }
    let Ok(payload) = serde_json::from_slice::<serde_json::Value>(trimmed) else {
        return TokenUsage::default();
    };
    let Some(usage) = payload.get("usage").and_then(serde_json::Value::as_object) else {
        return TokenUsage::default();
    };
    TokenUsage {
        prompt_tokens: usage.get("prompt_tokens").and_then(serde_json::Value::as_u64),
        completion_tokens: usage
            .get("completion_tokens")
            .and_then(serde_json::Value::as_u64),
    }
}

fn sse_data_payload(raw: &[u8]) -> Option<&[u8]> {
    let trimmed = trim_ascii_bytes(raw);
    let rest = trimmed.strip_prefix(b"data:")?;
    Some(trim_ascii_bytes(rest))
}

/// Bounded line-by-line SSE inspector (<= 64 KiB, zero full-body buffering).
/// Detects `data: [DONE]`, non-empty data frames, and OpenAI `usage` chunks
/// without retaining any prompt or generated text.
#[derive(Debug, Default, Clone, PartialEq, Eq)]
pub struct SseInspector {
    pending: Vec<u8>,
    overflow: bool,
    pub saw_done: bool,
    pub saw_data: bool,
    pub usage: TokenUsage,
}

impl SseInspector {
    pub fn feed(&mut self, chunk: &[u8]) {
        for &byte in chunk {
            if byte == b'\n' {
                if !self.overflow {
                    self.inspect_line();
                }
                self.pending.clear();
                self.overflow = false;
            } else if !self.overflow {
                if self.pending.len() < MAX_SSE_INSPECT_LINE_BYTES {
                    self.pending.push(byte);
                } else {
                    if sse_data_payload(&self.pending).is_some_and(|payload| !payload.is_empty()) {
                        self.saw_data = true;
                    }
                    self.pending.clear();
                    self.overflow = true;
                }
            }
        }
    }

    pub fn finish(&mut self) {
        if !self.overflow && !self.pending.is_empty() {
            self.inspect_line();
        }
        self.pending.clear();
        self.overflow = false;
    }

    fn inspect_line(&mut self) {
        let Some(payload) = sse_data_payload(&self.pending) else {
            return;
        };
        if payload == b"[DONE]" {
            self.saw_done = true;
            return;
        }
        if !payload.is_empty() {
            self.saw_data = true;
            self.usage.merge(extract_json_usage(payload));
        }
    }
}

/// True when a request path contains dot-segments, backslashes, control chars,
/// or percent-encoded dot/slash/backslash/NUL escapes that could traverse
/// upstream worker endpoints.
pub fn has_unsafe_path_syntax(path: &str) -> bool {
    if !path.starts_with('/') {
        return true;
    }
    if path
        .bytes()
        .any(|b| b == b'\\' || b == b'\0' || b < 0x20 || b == 0x7f)
    {
        return true;
    }
    if path
        .split('/')
        .any(|segment| segment == ".." || segment == ".")
    {
        return true;
    }
    let lower = path.to_ascii_lowercase();
    lower.contains("%2e")
        || lower.contains("%2f")
        || lower.contains("%5c")
        || lower.contains("%00")
}

/// True for the documented POST routes handled by Powergate.
pub fn is_supported_post_path(path: &str) -> bool {
    !has_unsafe_path_syntax(path)
        && (path == crate::routing::CHAT_COMPLETIONS_PATH
            || crate::routing::is_image_path(path)
            || matches!(path, "/v1/session" | "/v1/session/renew" | "/v1/session/end"))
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
    // Configuration trims trailing slashes from channel bases.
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
            "/v1/images/../../_fluxibri/unload",
            "/v1/images/other",
            "/v1/session/unknown",
            "/unknown",
        ] {
            assert!(!is_supported_post_path(rejected), "{rejected}");
        }
        for unsafe_path in [
            "/../slots",
            "/v1/images/../../_fluxibri/unload",
            "/v1/./models",
            "/v1/models\\..\\slots",
            "/v1/%2e%2e/slots",
            "/v1/%2E%2E/slots",
            "/v1/models%2f..%2fslots",
            "/v1/images/%5cunload",
            "/v1/models%00",
        ] {
            assert!(has_unsafe_path_syntax(unsafe_path), "{unsafe_path}");
        }
        for safe_path in [
            "/v1/models",
            "/v1/chat/completions",
            "/v1/images/generations",
            "/v1/images/edits",
            "/v1/images/sprite-sheet",
        ] {
            assert!(!has_unsafe_path_syntax(safe_path), "{safe_path}");
        }
    }

    #[test]
    fn trace_id_sanitization_and_fallback_are_strict() {
        assert_eq!(
            sanitize_trace_id(Some("  trace_01.ab-CD  ")),
            Some("trace_01.ab-CD".to_string())
        );
        let max_len = "a".repeat(MAX_TRACE_ID_LEN);
        assert_eq!(sanitize_trace_id(Some(&max_len)), Some(max_len));
        let too_long = "a".repeat(MAX_TRACE_ID_LEN + 1);
        assert_eq!(sanitize_trace_id(Some(&too_long)), None);
        for bad in [
            "",
            "   ",
            "has space",
            "bad/slash",
            "bad:colon",
            "bad\r\nX-Inject: 1",
            "bad\n",
            "bad!",
            "tr\u{00e4}ce",
        ] {
            assert_eq!(sanitize_trace_id(Some(bad)), None, "bad={bad:?}");
        }
        assert_eq!(sanitize_trace_id(None), None);
        assert_eq!(effective_trace_id(Some("caller-1"), "r_abcd1234"), "caller-1");
        assert_eq!(effective_trace_id(Some("invalid trace!"), "r_abcd1234"), "r_abcd1234");
        assert_eq!(effective_trace_id(None, "r_abcd1234"), "r_abcd1234");
    }

    #[test]
    fn json_and_sse_usage_extraction_is_bounded_and_prompt_free() {
        let usage = extract_json_usage(
            br#"{"id":"x","choices":[],"usage":{"prompt_tokens":18,"completion_tokens":7,"total_tokens":25}}"#,
        );
        assert_eq!(
            usage,
            TokenUsage {
                prompt_tokens: Some(18),
                completion_tokens: Some(7),
            }
        );
        assert_eq!(
            extract_json_usage(br#"{"usage":{"prompt_tokens":0,"completion_tokens":0}}"#),
            TokenUsage {
                prompt_tokens: Some(0),
                completion_tokens: Some(0),
            }
        );
        assert_eq!(
            extract_json_usage(br#"{"usage":{"prompt_tokens":-1,"completion_tokens":2.5}}"#),
            TokenUsage::default()
        );
        assert_eq!(
            extract_json_usage(br#"{"usage":{"prompt_tokens":true,"completion_tokens":"4"}}"#),
            TokenUsage::default()
        );
        assert_eq!(extract_json_usage(b"\x89PNG\r\n\x1a\n"), TokenUsage::default());

        // Streaming split across arbitrary chunk boundaries + oversized line skip.
        let mut inspector = SseInspector::default();
        inspector.feed(b"data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}],\"usage\":null}\n\n");
        let mut huge = b"data: {\"choices\":[{\"delta\":{\"content\":\"".to_vec();
        huge.extend(std::iter::repeat_n(b'x', MAX_SSE_INSPECT_LINE_BYTES + 128));
        huge.extend_from_slice(b"\"}}]}\n\n");
        inspector.feed(&huge);
        inspector.feed(b"data: {\"id\":\"c1\",\"choices\":[],\"usa");
        inspector.feed(b"ge\":{\"prompt_tokens\":44,\"completion_tokens\":12}}\n\n");
        inspector.feed(b"data: [DONE]\n\n");
        inspector.finish();
        assert!(inspector.saw_data);
        assert!(inspector.saw_done);
        assert_eq!(
            inspector.usage,
            TokenUsage {
                prompt_tokens: Some(44),
                completion_tokens: Some(12),
            }
        );
    }
}
