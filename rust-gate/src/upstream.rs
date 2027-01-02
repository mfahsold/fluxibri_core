//! Upstream HTTP transport plumbing: hop-by-hop header sanitization,
//! request sending, bounded body reading, buffered response emission,
//! and Powergate response header builders.

use crate::http_util::{bool_text, request_trace_id};
use crate::AppState;
use actix_web::{HttpRequest, HttpResponse};
use fluxibri_gate::config;
use fluxibri_gate::proxy;
use fluxibri_gate::routing::Route;
use reqwest::header::{HeaderMap, HeaderName, HeaderValue};
use serde_json::json;
use std::collections::HashSet;
use std::time::Duration;

pub(crate) const MAX_UNGATED_BODY_BYTES: usize = 16 * 1024 * 1024;
pub(crate) const MAX_UPSTREAM_BODY_BYTES: usize = 32 * 1024 * 1024;

#[derive(Debug)]
pub(crate) enum UpstreamError {
    Timeout(String),
    Other(String),
}

impl UpstreamError {
    pub(crate) fn message(self) -> String {
        match self {
            UpstreamError::Timeout(message) | UpstreamError::Other(message) => message,
        }
    }

    pub(crate) fn is_timeout(&self) -> bool {
        matches!(self, UpstreamError::Timeout(_))
    }
}

pub(crate) fn set_header(headers: &mut Vec<(String, String)>, key: &str, value: String) {
    if let Some(item) = headers
        .iter_mut()
        .find(|(name, _)| name.eq_ignore_ascii_case(key))
    {
        item.1 = value;
    } else {
        headers.push((key.to_string(), value));
    }
}

pub(crate) fn power_headers(
    route: &Route,
    job_class: &str,
    metered: bool,
    data: &AppState,
    request_id: &str,
    trace_id: Option<&str>,
) -> Vec<(String, String)> {
    let mut headers = Vec::new();
    if let Some(decision) = &route.decision {
        headers.push(("X-Power-Tier".into(), decision.tier.clone()));
        headers.push((
            "X-Power-Surplus-W".into(),
            format!("{}", decision.surplus_w as i64),
        ));
        headers.push(("X-Power-Model".into(), decision.model.clone()));
        headers.push(("X-Power-Job-Class".into(), job_class.to_string()));
        headers.push(("X-Power-Tokens".into(), decision.max_tokens.to_string()));
    } else if !route.pool.is_empty() {
        headers.push(("X-Power-Model".into(), route.served_model.clone()));
    }
    headers.push(("X-Fluxibri-Request".into(), request_id.to_string()));
    if let Some(trace) = trace_id {
        headers.push(("X-Fluxibri-Trace".into(), trace.to_string()));
    }
    if let Some(channel) = &route.channel {
        headers.push(("X-Fluxibri-Channel".into(), channel.name.clone()));
    }
    if let Some(warm) = route.warm {
        headers.push(("X-Fluxibri-Warm".into(), bool_text(warm)));
    }
    if metered && job_class == "background" && data.config.policy.background_energy_budget_wh > 0.0
    {
        if let Some(snapshot) = data
            .energy
            .snapshot(data.config.policy.background_energy_budget_wh)
        {
            if let Some(remaining) = snapshot.get("remaining_wh") {
                headers.push(("X-Power-Wh-Remaining".into(), remaining.to_string()));
            }
        }
    }
    headers
}

pub(crate) fn emit_buffered(
    id: &str,
    status: u16,
    upstream_headers: &[(String, String)],
    body: Vec<u8>,
    extra: &[(String, String)],
) -> HttpResponse {
    let mut headers = extra.to_vec();
    if !headers
        .iter()
        .any(|(key, _)| key.eq_ignore_ascii_case("X-Fluxibri-Request"))
    {
        headers.push(("X-Fluxibri-Request".into(), id.to_string()));
    }
    if proxy::is_model_loading(status, &body)
        && !headers
            .iter()
            .any(|(key, _)| key.eq_ignore_ascii_case("X-Fluxibri-Error-Code"))
    {
        headers.push(("X-Fluxibri-Error-Code".into(), "model_loading".into()));
    }
    let overridden: HashSet<String> = headers
        .iter()
        .map(|(key, _)| key.to_ascii_lowercase())
        .collect();
    let mut builder = HttpResponse::build(
        actix_web::http::StatusCode::from_u16(status)
            .unwrap_or(actix_web::http::StatusCode::BAD_GATEWAY),
    );
    for (key, value) in upstream_headers {
        let lower = key.to_ascii_lowercase();
        if overridden.contains(&lower)
            || matches!(
                lower.as_str(),
                "transfer-encoding" | "connection" | "content-length" | "x-fluxibri-trace"
            )
        {
            continue;
        }
        builder.append_header((key.as_str(), value.as_str()));
    }
    for (key, value) in &headers {
        builder.append_header((key.as_str(), value.as_str()));
    }
    builder.body(body)
}

pub(crate) fn build_upstream_headers(
    req: &HttpRequest,
    channel: &config::Channel,
    id: &str,
) -> HeaderMap {
    let mut map = HeaderMap::new();
    let skipped = [
        "host",
        "content-length",
        "connection",
        "keep-alive",
        "proxy-authenticate",
        "proxy-authorization",
        "proxy-connection",
        "te",
        "trailer",
        "trailers",
        "transfer-encoding",
        "upgrade",
        "x-required-tier",
        "x-power-bypass",
        "x-fluxibri-task",
        "x-request-id",
        "x-fluxibri-request",
        "x-fluxibri-trace",
    ];
    let mut connection_tokens: HashSet<String> = HashSet::new();
    for value in req.headers().get_all("connection") {
        if let Ok(text) = value.to_str() {
            for token in text.split(',') {
                let name = token.trim().to_ascii_lowercase();
                if !name.is_empty() {
                    connection_tokens.insert(name);
                }
            }
        }
    }
    let mut sent: HashSet<String> = HashSet::new();
    for (name, value) in req.headers() {
        let lower = name.as_str().to_ascii_lowercase();
        if skipped.contains(&lower.as_str()) || connection_tokens.contains(&lower) {
            continue;
        }
        if let (Ok(header_name), Ok(header_value)) = (
            HeaderName::from_bytes(name.as_str().as_bytes()),
            HeaderValue::from_bytes(value.as_bytes()),
        ) {
            map.append(header_name, header_value);
            sent.insert(lower);
        }
    }
    if let Some(headers) = &channel.headers {
        for (key, value) in headers {
            let lower = key.to_ascii_lowercase();
            if sent.contains(&lower)
                || lower == "x-request-id"
                || lower == "x-fluxibri-request"
                || lower == "x-fluxibri-trace"
            {
                continue;
            }
            if let (Ok(header_name), Ok(header_value)) = (
                HeaderName::from_bytes(key.as_bytes()),
                HeaderValue::from_str(value),
            ) {
                map.insert(header_name, header_value);
            }
        }
    }
    for (key, value) in [("X-Request-ID", id), ("X-Fluxibri-Request", id)] {
        if let (Ok(name), Ok(value)) = (
            HeaderName::from_bytes(key.as_bytes()),
            HeaderValue::from_str(value),
        ) {
            map.insert(name, value);
        }
    }
    if let Some(trace_id) = request_trace_id(req) {
        if let (Ok(name), Ok(value)) = (
            HeaderName::from_bytes(b"X-Fluxibri-Trace"),
            HeaderValue::from_str(&trace_id),
        ) {
            map.insert(name, value);
        }
    }
    map
}

#[allow(clippy::too_many_arguments)]
pub(crate) async fn send_upstream(
    data: &AppState,
    method: &str,
    channel: &config::Channel,
    req: &HttpRequest,
    id: &str,
    path_with_query: &str,
    body: Vec<u8>,
    timeout_s: f64,
) -> Result<reqwest::Response, UpstreamError> {
    let path_only = path_with_query
        .split('?')
        .next()
        .unwrap_or(path_with_query);
    if proxy::has_unsafe_path_syntax(path_only) {
        return Err(UpstreamError::Other(
            "invalid upstream request path".to_string(),
        ));
    }
    let joined = proxy::upstream_url(&channel.base, path_with_query);
    let url = fluxibri_gate::network::endpoint(&joined, &data.config.network_profile)
        .map_err(UpstreamError::Other)?;
    let method = reqwest::Method::from_bytes(method.as_bytes())
        .map_err(|error| UpstreamError::Other(error.to_string()))?;
    let timeout = Duration::from_secs_f64(timeout_s.max(0.001));
    data.client
        .request(method, url)
        .headers(build_upstream_headers(req, channel, id))
        .timeout(timeout)
        .body(body)
        .send()
        .await
        .map_err(|error| {
            let timed_out = error.is_timeout();
            let message = error.to_string();
            if timed_out {
                UpstreamError::Timeout(message)
            } else {
                UpstreamError::Other(message)
            }
        })
}

pub(crate) async fn open_upstream(
    data: &AppState,
    method: &str,
    channel: &config::Channel,
    req: &HttpRequest,
    id: &str,
    path_with_query: &str,
    body: Vec<u8>,
) -> Result<reqwest::Response, String> {
    send_upstream(
        data,
        method,
        channel,
        req,
        id,
        path_with_query,
        body,
        channel.timeout(),
    )
    .await
    .map_err(UpstreamError::message)
}

pub(crate) fn upstream_headers(response: &reqwest::Response) -> Vec<(String, String)> {
    response
        .headers()
        .iter()
        .filter_map(|(key, value)| {
            value
                .to_str()
                .ok()
                .map(|text| (key.as_str().to_string(), text.to_string()))
        })
        .collect()
}

pub(crate) fn upstream_error_body(channel: &config::Channel, detail: &str) -> Vec<u8> {
    json!({
        "error": {
            "type": "upstream",
            "message": format!("{}: {}", channel.name, detail),
        }
    })
    .to_string()
    .into_bytes()
}

pub(crate) async fn read_bounded_body(
    mut response: reqwest::Response,
    max_bytes: usize,
) -> Result<Vec<u8>, String> {
    let mut out = Vec::new();
    loop {
        match response.chunk().await {
            Ok(Some(chunk)) => {
                if out.len().saturating_add(chunk.len()) > max_bytes {
                    return Err(format!(
                        "upstream response exceeds {} MiB",
                        max_bytes / (1024 * 1024)
                    ));
                }
                out.extend_from_slice(&chunk);
            }
            Ok(None) => return Ok(out),
            Err(error) => return Err(error.to_string()),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::configure;
    use crate::test_support::state;
    use actix_web::{web, App};
    use std::collections::HashMap;

    #[actix_web::test]
    async fn read_bounded_body_rejects_oversized_response() {
        use std::io::{Read, Write};
        use std::net::TcpListener;

        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let port = listener.local_addr().unwrap().port();
        std::thread::spawn(move || {
            if let Ok((mut stream, _)) = listener.accept() {
                let mut buf = [0u8; 1024];
                let _ = stream.read(&mut buf);
                let body = vec![b'a'; 2048];
                let header = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n",
                    body.len()
                );
                let _ = stream.write_all(header.as_bytes());
                let _ = stream.write_all(&body);
                let _ = stream.flush();
            }
        });
        let client = reqwest::Client::builder().no_proxy().build().unwrap();
        let resp = client
            .get(format!("http://127.0.0.1:{port}/v1/models"))
            .send()
            .await
            .unwrap();
        let err = read_bounded_body(resp, 1024).await.unwrap_err();
        assert!(err.contains("exceeds"));
    }

    #[actix_web::test]
    async fn trace_header_is_sanitized_echoed_forwarded_and_never_spoofed() {
        use actix_web::test;

        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("UPSTREAM_BASE".into(), "http://127.0.0.1:18090/v1".into()),
        ])
        .unwrap();
        let app = test::init_service(
            App::new()
                .app_data(web::Data::new(state(cfg)))
                .configure(configure),
        )
        .await;

        // Valid X-Fluxibri-Trace (with OWS) is trimmed and echoed on responses.
        let ok_resp = test::call_service(
            &app,
            test::TestRequest::get()
                .uri("/healthz")
                .insert_header(("X-Request-ID", "req-1"))
                .insert_header(("X-Fluxibri-Trace", "  trace_42.run-1  "))
                .to_request(),
        )
        .await;
        assert_eq!(ok_resp.status().as_u16(), 200);
        assert_eq!(ok_resp.headers().get("X-Fluxibri-Request").unwrap(), "req-1");
        assert_eq!(
            ok_resp.headers().get("X-Fluxibri-Trace").unwrap(),
            "trace_42.run-1"
        );

        // Also echoed on error responses (404 unsupported endpoint / 400 bad body).
        let err_resp = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .insert_header(("X-Fluxibri-Trace", "err-trace.9"))
                .set_payload("{}")
                .to_request(),
        )
        .await;
        assert_eq!(err_resp.status().as_u16(), 400);
        assert_eq!(
            err_resp.headers().get("X-Fluxibri-Trace").unwrap(),
            "err-trace.9"
        );

        // Invalid or absent X-Fluxibri-Trace is ignored and never echoed.
        for bad in ["bad trace!", "too/many/slashes", &"x".repeat(65)] {
            let resp = test::call_service(
                &app,
                test::TestRequest::get()
                    .uri("/healthz")
                    .insert_header(("X-Fluxibri-Trace", bad))
                    .to_request(),
            )
            .await;
            assert_eq!(resp.status().as_u16(), 200);
            assert!(
                resp.headers().get("X-Fluxibri-Trace").is_none(),
                "invalid trace {bad:?} must not be echoed"
            );
        }

        // build_upstream_headers forwards valid trace, strips invalid trace & channel overrides.
        let mut channel_headers = HashMap::new();
        channel_headers.insert("X-Fluxibri-Trace".to_string(), "channel-spoof".to_string());
        let channel = config::Channel {
            name: "text".into(),
            base: "http://127.0.0.1:18090/v1".into(),
            capability: "text".into(),
            headers: Some(channel_headers),
            ..config::Channel::default()
        };
        let valid_req = test::TestRequest::post()
            .uri("/v1/chat/completions")
            .insert_header(("X-Fluxibri-Trace", "  caller-trace_7 "))
            .to_http_request();
        let forwarded = build_upstream_headers(&valid_req, &channel, "req-7");
        assert_eq!(
            forwarded.get("X-Fluxibri-Trace").and_then(|v| v.to_str().ok()),
            Some("caller-trace_7")
        );

        let invalid_req = test::TestRequest::post()
            .uri("/v1/chat/completions")
            .insert_header(("X-Fluxibri-Trace", "prompt leak with spaces"))
            .to_http_request();
        let stripped = build_upstream_headers(&invalid_req, &channel, "req-8");
        assert!(stripped.get("X-Fluxibri-Trace").is_none());

        // emit_buffered strips upstream-spoofed X-Fluxibri-Trace when caller sent none.
        let buffered = emit_buffered(
            "req-9",
            200,
            &[
                ("Content-Type".into(), "application/json".into()),
                ("X-Fluxibri-Trace".into(), "upstream-spoof".into()),
            ],
            br#"{"ok":true}"#.to_vec(),
            &[],
        );
        assert!(buffered.headers().get("X-Fluxibri-Trace").is_none());
    }

    #[test]
    fn build_upstream_headers_strips_hop_by_hop_headers() {
        use actix_web::test;
        let channel = config::Channel {
            name: "text".into(),
            base: "http://127.0.0.1:18090/v1".into(),
            capability: "text".into(),
            ..config::Channel::default()
        };
        let req = test::TestRequest::post()
            .uri("/v1/chat/completions")
            .insert_header(("Content-Type", "application/json"))
            .insert_header(("Transfer-Encoding", "chunked"))
            .insert_header(("Keep-Alive", "timeout=5"))
            .insert_header(("TE", "trailers"))
            .insert_header(("Trailer", "X-Checksum"))
            .insert_header(("Upgrade", "h2c"))
            .insert_header(("Connection", "keep-alive, X-Custom-Hop"))
            .insert_header(("X-Custom-Hop", "drop-me"))
            .insert_header(("X-App-Safe", "keep-me"))
            .to_http_request();
        let headers = build_upstream_headers(&req, &channel, "req-hop");
        for stripped in [
            "transfer-encoding",
            "keep-alive",
            "te",
            "trailer",
            "upgrade",
            "connection",
            "x-custom-hop",
        ] {
            assert!(
                headers.get(stripped).is_none(),
                "hop-by-hop header {stripped} must be stripped"
            );
        }
        assert_eq!(
            headers.get("content-type").and_then(|v| v.to_str().ok()),
            Some("application/json")
        );
        assert_eq!(
            headers.get("x-app-safe").and_then(|v| v.to_str().ok()),
            Some("keep-me")
        );
    }
}
