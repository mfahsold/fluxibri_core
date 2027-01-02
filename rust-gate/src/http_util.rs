//! Shared HTTP request helpers, structured `gate.*` logging, JSON/refusal
//! response builders, and signal/budget admission primitives.

use crate::AppState;
use actix_web::http::header::{HeaderName as ActixHeaderName, HeaderValue as ActixHeaderValue};
use actix_web::{web, HttpRequest, HttpResponse};
use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::meter::{seconds_to_midnight, EnergyMeter};
use fluxibri_gate::policy::{refusal_code, Decision};
use fluxibri_gate::proxy;
use fluxibri_gate::routing::Route;
use fluxibri_gate::sampler::PowerReading;
use serde_json::{json, Value};

pub(crate) fn random_hex(bytes: usize) -> String {
    use std::fs::File;
    use std::io::Read;
    let mut buffer = vec![0u8; bytes];
    if File::open("/dev/urandom")
        .and_then(|mut file| file.read_exact(&mut buffer))
        .is_err()
    {
        let nanos = std::time::SystemTime::now()
            .duration_since(std::time::UNIX_EPOCH)
            .map_or(0, |duration| duration.as_nanos() as u64);
        for (index, byte) in buffer.iter_mut().enumerate() {
            *byte = (nanos.rotate_left((index * 8) as u32) as u8)
                ^ (index as u8).wrapping_mul(97)
                ^ (std::process::id() as u8);
        }
    }
    buffer.iter().map(|byte| format!("{byte:02x}")).collect()
}

pub(crate) fn request_id(req: &HttpRequest) -> String {
    let supplied = req
        .headers()
        .get("X-Request-ID")
        .and_then(|value| value.to_str().ok())
        .unwrap_or("")
        .trim();
    if !supplied.is_empty()
        && supplied.len() <= 64
        && supplied
            .chars()
            .all(|ch| ch.is_ascii_alphanumeric() || matches!(ch, '.' | '_' | '-'))
    {
        supplied.to_string()
    } else {
        format!("r_{}", random_hex(4))
    }
}

pub(crate) fn request_trace_id(req: &HttpRequest) -> Option<String> {
    let supplied = req
        .headers()
        .get("X-Fluxibri-Trace")
        .and_then(|value| value.to_str().ok());
    proxy::sanitize_trace_id(supplied)
}

pub(crate) fn attach_trace_header(mut response: HttpResponse, trace: Option<&str>) -> HttpResponse {
    if let Some(trace_id) = trace {
        if !response.headers().contains_key("X-Fluxibri-Trace") {
            if let Ok(value) = ActixHeaderValue::from_str(trace_id) {
                response
                    .headers_mut()
                    .insert(ActixHeaderName::from_static("x-fluxibri-trace"), value);
            }
        }
    }
    response
}

pub(crate) fn bypass_matches(req: &HttpRequest, config: &GateConfig) -> bool {
    let token = config.bypass.as_bytes();
    if token.is_empty() {
        return false;
    }
    let supplied = req
        .headers()
        .get("X-Power-Bypass")
        .map(|value| value.as_bytes())
        .unwrap_or(b"");
    if supplied.len() != token.len() {
        return false;
    }
    supplied
        .iter()
        .zip(token)
        .fold(0u8, |acc, (left, right)| acc | (left ^ right))
        == 0
}

pub(crate) fn header_value(req: &HttpRequest, name: &str) -> Option<String> {
    req.headers()
        .get(name)
        .and_then(|value| value.to_str().ok())
        .map(str::to_string)
}

pub(crate) fn parse_body(body: &web::Bytes) -> Option<Value> {
    if body.is_empty() {
        None
    } else {
        serde_json::from_slice::<Value>(body).ok()
    }
}

pub(crate) fn payload_string(payload: &Option<Value>, key: &str) -> String {
    payload
        .as_ref()
        .and_then(Value::as_object)
        .and_then(|object| object.get(key))
        .and_then(Value::as_str)
        .unwrap_or("")
        .to_string()
}

fn log_text(value: &str, limit: usize) -> String {
    let mut text: String = value.chars().take(limit).collect();
    if value.chars().count() > limit {
        text.push_str("...");
    }
    let mut out = String::new();
    for ch in text.chars() {
        if ch.is_control() {
            out.push_str(&format!("\\u{:04x}", ch as u32));
        } else {
            out.push(ch);
        }
    }
    out
}

pub(crate) fn gate_log(event: &str, fields: &[(String, String)]) {
    let mut parts = Vec::with_capacity(fields.len());
    for (key, raw) in fields {
        let text = log_text(raw, 512);
        let value = if text.is_empty()
            || text
                .chars()
                .any(|ch| ch.is_whitespace() || ch == '=' || ch == '"')
        {
            format!("\"{}\"", text.replace('"', "'"))
        } else {
            text
        };
        parts.push(format!("{key}={value}"));
    }
    eprintln!(
        "{} {} {}",
        chrono::Utc::now().format("%Y-%m-%dT%H:%M:%SZ"),
        event,
        parts.join(" ")
    );
}

pub(crate) fn bool_text(value: bool) -> String {
    if value { "true".into() } else { "false".into() }
}

pub(crate) fn grant_field(grant: &str) -> String {
    if grant == "-" {
        "-".into()
    } else {
        fluxibri_gate::network::sha256_hex(grant.as_bytes())[..16].to_string()
    }
}

fn set_log_field(fields: &mut Vec<(String, String)>, key: &str, value: String) {
    if let Some(existing) = fields.iter_mut().find(|(name, _)| name == key) {
        existing.1 = value;
    } else {
        fields.push((key.to_string(), value));
    }
}

#[allow(clippy::too_many_arguments)]
pub(crate) fn log_gate_request(
    data: &AppState,
    route: &Route,
    id: &str,
    job_class: &str,
    metered: bool,
    payload: Option<&Value>,
    status: u16,
    error_message: Option<&str>,
    retry_after_s: u32,
    extra: &[(&str, String)],
) {
    let decision = route.decision.as_ref();
    let reason = if status >= 400 && !route.refused {
        error_message.unwrap_or(route.error_message.as_str())
    } else if let Some(decision) = decision {
        decision.reason.as_str()
    } else {
        "gating bypassed"
    };
    let mut fields: Vec<(String, String)> = vec![
        ("capability".into(), route.capability.clone()),
        (
            "requested".into(),
            if route.requested.is_empty() {
                "-".into()
            } else {
                route.requested.clone()
            },
        ),
        (
            "model".into(),
            if !route.served_model.is_empty() {
                route.served_model.clone()
            } else if let Some(decision) = decision {
                decision.model.clone()
            } else {
                "-".into()
            },
        ),
    ];
    if let Some(channel) = &route.channel {
        fields.push(("channel".into(), channel.name.clone()));
    }
    fields.push((
        "tier".into(),
        decision.map_or_else(|| "-".into(), |decision| decision.tier.clone()),
    ));
    if !route.required_tier.is_empty() {
        fields.push(("required".into(), route.required_tier.clone()));
    }
    fields.push(("allowed".into(), bool_text(status < 400)));
    if let Some(decision) = decision {
        fields.push(("surplus_w".into(), format!("{:.1}", decision.surplus_w)));
    }
    fields.push(("reason".into(), reason.to_string()));
    if status >= 400 {
        fields.push(("retry_after_s".into(), retry_after_s.to_string()));
    }
    if !route.named_note.is_empty() {
        fields.push(("named".into(), route.named_note.clone()));
    }
    if !route.pool.is_empty() {
        fields.push(("pool".into(), route.pool.clone()));
    }
    if route.pool_peer {
        fields.push(("pool_peer".into(), "true".into()));
    }
    if let Some(count) = route.candidate_count {
        fields.push(("candidate_count".into(), count.to_string()));
    }
    if let Some(rejected) = route.rejected.as_ref().filter(|items| !items.is_empty()) {
        fields.push(("rejected".into(), rejected.join(",")));
    }
    if let Some(warm) = route.warm {
        fields.push(("warm".into(), bool_text(warm)));
    }
    if let Some(score) = route.score.as_ref().filter(|text| !text.is_empty()) {
        fields.push(("score".into(), score.clone()));
    }
    fields.push(("id".into(), id.to_string()));
    fields.push(("job_class".into(), job_class.to_string()));
    fields.push(("bypass".into(), bool_text(!metered)));
    fields.push(("mode".into(), data.config.mode.clone()));
    if let Some(Value::Object(object)) = payload {
        let images = fluxibri_gate::routing::image_parts(payload);
        if images > 0 {
            fields.push(("image_parts".into(), images.to_string()));
        }
        if let Some(value) = object.get("max_tokens") {
            if let Some(number) = value.as_i64() {
                fields.push(("max_tokens".into(), number.to_string()));
            }
        }
        if let Some(messages) = object.get("messages").and_then(Value::as_array) {
            fields.push(("messages".into(), messages.len().to_string()));
        }
        if let Some(tools) = object.get("tools").and_then(Value::as_array) {
            fields.push(("tools".into(), tools.len().to_string()));
        }
        let stream = object
            .get("stream")
            .and_then(Value::as_bool)
            .unwrap_or(false);
        fields.push(("stream".into(), bool_text(stream)));
    }
    for (key, value) in extra {
        set_log_field(&mut fields, key, value.clone());
    }
    gate_log("gate.request", &fields);
}

pub(crate) fn response_with(
    id: &str,
    mut builder: actix_web::HttpResponseBuilder,
    body: Value,
    extra: &[(&str, String)],
) -> HttpResponse {
    builder.insert_header(("X-Fluxibri-Request", id.to_string()));
    for (key, value) in extra {
        builder.insert_header((*key, value.clone()));
    }
    builder.json(body)
}

pub(crate) fn send_json(id: &str, status: u16, body: Value) -> HttpResponse {
    let builder = HttpResponse::build(actix_web::http::StatusCode::from_u16(status).unwrap());
    response_with(id, builder, body, &[])
}

pub(crate) fn json_error(
    id: &str,
    status: u16,
    error_type: &str,
    message: &str,
    extra: &[(&str, String)],
) -> HttpResponse {
    let builder = HttpResponse::build(
        actix_web::http::StatusCode::from_u16(status)
            .unwrap_or(actix_web::http::StatusCode::BAD_REQUEST),
    );
    response_with(
        id,
        builder,
        json!({"error": {"type": error_type, "message": message}}),
        extra,
    )
}

pub(crate) fn decision_refusal(id: &str, decision: &Decision, error: &str) -> HttpResponse {
    let code = refusal_code(&decision.reason);
    let mut power = serde_json::to_value(decision).unwrap_or_else(|_| json!({}));
    if let Some(object) = power.as_object_mut() {
        object.insert("code".into(), Value::String(code.to_string()));
        object.insert("error".into(), Value::String(error.to_string()));
    }
    let builder = HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE);
    response_with(
        id,
        builder,
        json!({
            "error": {
                "type": "power",
                "code": code,
                "message": decision.reason,
                "retry_after_s": decision.retry_after_s,
            },
            "power": power,
        }),
        &[
            ("Retry-After", decision.retry_after_s.to_string()),
            ("X-Fluxibri-Error-Type", "power".to_string()),
            ("X-Fluxibri-Error-Code", code.to_string()),
        ],
    )
}

pub(crate) async fn collect_signals(state: &AppState) -> PowerReading {
    if state.config.mode == "off" {
        PowerReading::development()
    } else {
        state.sampler.snapshot().await
    }
}

pub(crate) fn budget_block(
    config: &GateConfig,
    energy: &EnergyMeter,
    channel: Option<(&str, &config::Channel)>,
) -> Option<(String, u32)> {
    let budget = config.policy.background_energy_budget_wh;
    if budget <= 0.0 {
        return None;
    }
    match channel {
        Some((_, channel)) if channel.draw_w > 0.0 => {
            if energy.exhausted(budget) {
                return Some((
                    "background energy budget spent for today".to_string(),
                    seconds_to_midnight(),
                ));
            }
            None
        }
        Some((name, _)) => Some((
            format!("channel '{name}' has no measured draw_w: its energy cannot be accounted for"),
            3600,
        )),
        None => Some((
            "channel '(none)' has no measured draw_w: its energy cannot be accounted for"
                .to_string(),
            3600,
        )),
    }
}
