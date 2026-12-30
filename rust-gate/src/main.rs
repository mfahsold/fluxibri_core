//! Fluxibri Powergate — Rust decision authority
//!
//! Reads the plant exporter with freshness checks, evaluates solar and
//! renewable-grid policy, holds voice session grants, and proxies gated
//! inference with model-slot reservations, context counting, and SSE.
//!
//! Usage:
//!   fluxibri-gate --production [--env <path>] [--bind 127.0.0.1] [--port 8091]
//!   fluxibri-gate --experimental [--env <path>] [--bind 127.0.0.1] [--port 18091]
//!   fluxibri-gate --check [--env <path> | --env-file <path>] [--network <path>] [--env-only] [--json]
//!   fluxibri-gate --eval-policy
//!   fluxibri-gate --eval-fleet

use actix_web::http::header::{HeaderName as ActixHeaderName, HeaderValue as ActixHeaderValue};
use actix_web::{middleware, web, App, HttpRequest, HttpResponse, HttpServer};
use fluxibri_gate::circuits::Circuits;
use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::context_budget;
use fluxibri_gate::fleet::{
    auto_concurrency, select as select_worker, worker_free_slots, DispatchRequest, LatencyTracker,
    Worker,
};
use fluxibri_gate::meter::{seconds_to_midnight, ChannelLedger, EnergyMeter};
use fluxibri_gate::policy::{refusal_code, surplus_w, Decision, Models, Policy, Signals};
use fluxibri_gate::proxy;
use fluxibri_gate::reservations::Reservations;
use fluxibri_gate::routing::{
    is_image_path, pool_routes, select_route, Route, CHAT_COMPLETIONS_PATH, MODEL3D_TASK,
    SWARM_ROUTE,
};
use fluxibri_gate::sampler::{mono_now, PowerReading, Sampler};
use fluxibri_gate::telemetry;
use fluxibri_gate::warm_probe::WarmProbe;
use futures_util::stream;
use reqwest::header::{HeaderMap, HeaderName, HeaderValue};
use serde_json::{json, Value};
use std::collections::{HashMap, HashSet};
use std::env;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

const VOICE_POWER_BUSY: &str = "not enough surplus for voice alongside active model requests";
const VOICE_IMAGE_BUSY: &str = "a local image render is in progress";
const MAX_UNGATED_BODY_BYTES: usize = 16 * 1024 * 1024;
const MAX_UPSTREAM_BODY_BYTES: usize = 32 * 1024 * 1024;

#[derive(Clone)]
struct ActiveRequest {
    id: String,
    requested: String,
    channel: String,
    model: String,
    pool: String,
    required_tier: String,
    warm: bool,
    phase: &'static str,
    started: Instant,
    surplus_w: Option<f64>,
    rejected: Vec<String>,
}

#[derive(Default)]
struct ActiveRequests {
    next_key: AtomicU64,
    entries: Mutex<HashMap<u64, ActiveRequest>>,
}

impl ActiveRequests {
    fn insert(&self, req: ActiveRequest) -> u64 {
        let key = self.next_key.fetch_add(1, Ordering::Relaxed) + 1;
        self.entries.lock().unwrap().insert(key, req);
        key
    }

    fn set_phase(&self, key: u64, phase: &'static str) {
        if let Some(entry) = self.entries.lock().unwrap().get_mut(&key) {
            entry.phase = phase;
        }
    }

    fn remove(&self, key: u64) {
        self.entries.lock().unwrap().remove(&key);
    }

    fn snapshot(&self) -> Vec<Value> {
        let mut entries: Vec<ActiveRequest> =
            self.entries.lock().unwrap().values().cloned().collect();
        entries.sort_by_key(|entry| entry.started);
        entries
            .into_iter()
            .map(|entry| {
                let mut item = json!({
                    "id": entry.id,
                    "requested": entry.requested,
                    "channel": entry.channel,
                    "model": entry.model,
                    "pool": entry.pool,
                    "required_tier": entry.required_tier,
                    "warm": entry.warm,
                    "phase": entry.phase,
                    "elapsed_ms": entry.started.elapsed().as_millis() as u64,
                    "rejected": entry.rejected,
                });
                if let Some(surplus) = entry.surplus_w {
                    item["surplus_w"] = json!(surplus);
                }
                item
            })
            .collect()
    }
}

struct AppState {
    config: GateConfig,
    circuits: Arc<Circuits>,
    sampler: Arc<Sampler>,
    energy: Arc<EnergyMeter>,
    reservations: Arc<Reservations>,
    ledger: Arc<ChannelLedger>,
    latencies: Arc<LatencyTracker>,
    wanted: Arc<Mutex<HashMap<String, u64>>>,
    active: Arc<ActiveRequests>,
    client: reqwest::Client,
    warm_probe: Arc<WarmProbe>,
    production: bool,
}

fn random_hex(bytes: usize) -> String {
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

fn request_id(req: &HttpRequest) -> String {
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

fn request_trace_id(req: &HttpRequest) -> Option<String> {
    let supplied = req
        .headers()
        .get("X-Fluxibri-Trace")
        .and_then(|value| value.to_str().ok());
    proxy::sanitize_trace_id(supplied)
}

fn attach_trace_header(mut response: HttpResponse, trace: Option<&str>) -> HttpResponse {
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

fn bypass_matches(req: &HttpRequest, config: &GateConfig) -> bool {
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

fn gate_log(event: &str, fields: &[(String, String)]) {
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

fn bool_text(value: bool) -> String {
    if value { "true".into() } else { "false".into() }
}

fn grant_field(grant: &str) -> String {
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
fn log_gate_request(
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
        let stream = object.get("stream").and_then(Value::as_bool).unwrap_or(false);
        fields.push(("stream".into(), bool_text(stream)));
    }
    for (key, value) in extra {
        set_log_field(&mut fields, key, value.clone());
    }
    gate_log("gate.request", &fields);
}

fn response_with(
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

fn send_json(id: &str, status: u16, body: Value) -> HttpResponse {
    let builder = HttpResponse::build(actix_web::http::StatusCode::from_u16(status).unwrap());
    response_with(id, builder, body, &[])
}

fn decision_refusal(id: &str, decision: &Decision, error: &str) -> HttpResponse {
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

fn parse_body(body: &web::Bytes) -> Option<Value> {
    if body.is_empty() {
        None
    } else {
        serde_json::from_slice::<Value>(body).ok()
    }
}

fn payload_string(payload: &Option<Value>, key: &str) -> String {
    payload
        .as_ref()
        .and_then(Value::as_object)
        .and_then(|object| object.get(key))
        .and_then(Value::as_str)
        .unwrap_or("")
        .to_string()
}

async fn healthz(req: HttpRequest, data: web::Data<AppState>) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    attach_trace_header(
        send_json(
            &id,
            200,
            json!({
                "status": "ok",
                "mode": data.config.mode,
                "image": data.config.channel_for_capability("image").is_some(),
            }),
        ),
        trace.as_deref(),
    )
}

async fn collect_signals(state: &AppState) -> PowerReading {
    if state.config.mode == "off" {
        PowerReading::development()
    } else {
        state.sampler.snapshot().await
    }
}

fn budget_block(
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

fn code_or_null(decision: &Decision) -> Value {
    if decision.allowed {
        Value::Null
    } else {
        Value::String(refusal_code(&decision.reason).to_string())
    }
}

async fn power_payload(state: &AppState, wanted: &str) -> Value {
    let config = &state.config;
    let policy = &config.policy;
    let reading = collect_signals(state).await;
    let signals = &reading.signals;
    let stale = reading.stale;
    let mut decision = policy.decide_with_models(signals, wanted, &config.models);
    if wanted == "background" && decision.allowed && !stale {
        let routed = config.route_for(&decision.model);
        let channel = routed.as_ref().and_then(|(name, _)| {
            config
                .channels
                .get(name)
                .map(|channel| (name.as_str(), channel))
        });
        if let Some((reason, retry)) = budget_block(config, &state.energy, channel) {
            decision.allowed = false;
            decision.reason = reason;
            decision.retry_after_s = retry;
        }
    }
    decision = policy.with_signal_freshness(&decision, stale);
    let threshold = policy.solar_floor_w(wanted);
    let (trend, start_s, len_s) = state
        .sampler
        .forecast(if stale { None } else { Some(threshold) })
        .await;
    let age_s = reading
        .age
        .map(|age| format!("{age:.1}").parse::<f64>().unwrap_or(age));
    let burst_allowed = if config.mode == "off" {
        true
    } else {
        !stale
            && decision.allowed
            && policy.burst_min_surplus_w.is_finite()
            && policy.burst_min_surplus_w >= 0.0
            && surplus_w(signals, policy) >= policy.burst_min_surplus_w
    };
    let mut payload = json!({
        "mode": config.mode,
        "source": reading.source,
        "production_ready": state.production,
        "signals": signals,
        "decision": decision,
        "burst": {
            "allowed": burst_allowed,
            "min_surplus_w": policy.burst_min_surplus_w,
        },
        "trend": trend,
        "next_window_s": if decision.allowed { Value::Null } else { json!(start_s) },
        "window_len_s": len_s,
        "affordable_above_w": threshold,
        "energy": state.energy.snapshot(policy.background_energy_budget_wh),
        "age_s": age_s,
        "error": reading.error,
    });

    // Baseline voice eligibility without reserving a slot or choosing a tier.
    if let Some(voice_channel) = config.channel_for_capability("voice") {
        if !config.voice_model.is_empty() {
            let mut voice = policy.decide_voice(signals, &config.voice_model);
            let (busy, fits, image_busy) = state.reservations.voice_status(
                policy.voice_draw_w,
                surplus_w(signals, policy),
                &voice_channel.physical_group(),
            );
            voice = policy.with_signal_freshness(&voice, stale);
            if voice.allowed && (image_busy || !fits) {
                voice.allowed = false;
                voice.seconds = 0;
                voice.reason = if image_busy {
                    VOICE_IMAGE_BUSY.to_string()
                } else {
                    VOICE_POWER_BUSY.to_string()
                };
            }
            payload["voice"] = json!({
                "allowed": voice.allowed,
                "reason": voice.reason,
                "code": code_or_null(&voice),
                "seconds": voice.seconds,
                "surplus_w": voice.surplus_w,
                "busy": busy,
                "image_busy": image_busy,
                "retry_after_s": voice.retry_after_s,
            });
        }
    }
    if !config.vision_model.is_empty() {
        let mut vision = policy.decide_vision(signals, &config.vision_model);
        vision = policy.with_signal_freshness(&vision, stale);
        payload["vision"] = json!({
            "allowed": vision.allowed,
            "reason": vision.reason,
            "code": code_or_null(&vision),
            "model": vision.model,
            "surplus_w": vision.surplus_w,
            "min_surplus_w": policy.vision_min_surplus_w,
            "retry_after_s": vision.retry_after_s,
        });
    }
    payload
}

async fn power(
    req: HttpRequest,
    data: web::Data<AppState>,
    query: web::Query<HashMap<String, String>>,
) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    let wanted = query
        .get("class")
        .map(String::as_str)
        .unwrap_or("interactive");
    let response = if wanted != "interactive" && wanted != "background" {
        send_json(
            &id,
            400,
            json!({
                "error": {
                    "type": "job_class",
                    "message": "class must be interactive or background",
                }
            }),
        )
    } else {
        send_json(&id, 200, power_payload(&data, wanted).await)
    };
    attach_trace_header(response, trace.as_deref())
}

fn expired_session(id: &str, grant_id: &str) -> HttpResponse {
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.to_string()),
            ("action".into(), "renew".into()),
            ("grant".into(), grant_field(grant_id)),
            ("allowed".into(), "false".into()),
            ("reason".into(), "grant expired or unknown".into()),
            ("retry_after_s".into(), "30".into()),
        ],
    );
    send_json(
        id,
        410,
        json!({
            "error": {
                "type": "session",
                "message": "grant expired or unknown; the voice session must end with a spoken goodbye, then ask again",
            }
        }),
    )
}

fn revoked_session(id: &str, decision: &Decision, error: &str) -> HttpResponse {
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.to_string()),
            ("action".into(), "renew".into()),
            ("grant".into(), grant_field("-")),
            ("allowed".into(), "false".into()),
            ("surplus_w".into(), format!("{:.1}", decision.surplus_w)),
            ("reason".into(), format!("revoked: {}", decision.reason)),
            ("retry_after_s".into(), decision.retry_after_s.to_string()),
        ],
    );
    let mut power = serde_json::to_value(decision).unwrap_or_else(|_| json!({}));
    if let Some(object) = power.as_object_mut() {
        object.insert("error".into(), Value::String(error.to_string()));
    }
    send_json(
        id,
        410,
        json!({
            "error": {
                "type": "session",
                "message": format!("revoked: {}", decision.reason),
            },
            "power": power,
        }),
    )
}

async fn session_start(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let trace = request_trace_id(&req);
    attach_trace_header(session_start_inner(req, data, body).await, trace.as_deref())
}

async fn session_start_inner(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let id = request_id(&req);
    let payload = parse_body(&body);
    let object = payload.as_ref().and_then(Value::as_object);
    let capability = match object.and_then(|map| map.get("capability")) {
        None => "voice".to_string(),
        Some(Value::String(value)) => value.clone(),
        Some(value) => value.to_string(),
    };
    if capability != "voice" {
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), capability.clone()),
                ("allowed".into(), "false".into()),
                ("reason".into(), "only voice needs a session".into()),
            ],
        );
        return send_json(
            &id,
            400,
            json!({
                "error": {
                    "type": "session",
                    "message": format!("only voice needs a session; {capability} is gated per request"),
                }
            }),
        );
    }
    let adaptive_tts = match object.and_then(|map| map.get("adaptive_tts")) {
        None => false,
        Some(Value::Bool(value)) => *value,
        Some(_) => {
            return send_json(
                &id,
                400,
                json!({
                    "error": {
                        "type": "session",
                        "message": "adaptive_tts must be a boolean",
                    }
                }),
            )
        }
    };
    let config = &data.config;
    let Some(channel) = config.channel_for_capability("voice") else {
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), "voice".into()),
                ("allowed".into(), "false".into()),
                ("reason".into(), "no voice channel configured".into()),
                ("retry_after_s".into(), "3600".into()),
            ],
        );
        return response_with(
            &id,
            HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE),
            json!({"error": {"type": "session", "message": "no voice channel configured"}}),
            &[("Retry-After", "3600".to_string())],
        );
    };
    if config.voice_model.is_empty() {
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), "voice".into()),
                ("channel".into(), channel.name.clone()),
                ("allowed".into(), "false".into()),
                ("reason".into(), "no voice channel configured".into()),
                ("retry_after_s".into(), "3600".into()),
            ],
        );
        return response_with(
            &id,
            HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE),
            json!({"error": {"type": "session", "message": "no voice channel configured"}}),
            &[("Retry-After", "3600".to_string())],
        );
    }
    let policy = &config.policy;
    let bypass = bypass_matches(&req, config);
    let mut available: Option<f64> = None;
    let seconds = if !bypass {
        let reading = collect_signals(&data).await;
        let signals = &reading.signals;
        let mut verdict = policy.decide_voice(signals, &config.voice_model);
        verdict = policy.with_signal_freshness(&verdict, reading.stale);
        if !verdict.allowed {
            gate_log(
                "gate.session",
                &[
                    ("id".into(), id.clone()),
                    ("action".into(), "start".into()),
                    ("capability".into(), "voice".into()),
                    ("channel".into(), channel.name.clone()),
                    ("model".into(), config.voice_model.clone()),
                    ("allowed".into(), "false".into()),
                    ("surplus_w".into(), format!("{:.1}", verdict.surplus_w)),
                    ("reason".into(), verdict.reason.clone()),
                    ("retry_after_s".into(), verdict.retry_after_s.to_string()),
                ],
            );
            return decision_refusal(&id, &verdict, &reading.error);
        }
        let seconds = verdict.seconds;
        available = Some(surplus_w(signals, policy));
        seconds
    } else {
        policy.voice_max_minutes * 60
    };
    let (grant, blocked) = data.reservations.start_voice(
        &config.voice_model,
        seconds,
        policy,
        available,
        &channel.physical_group(),
        adaptive_tts,
        &channel.io_host_group(),
    );
    if blocked == Some("power") || blocked == Some("image") {
        let reason = if blocked == Some("image") {
            VOICE_IMAGE_BUSY
        } else {
            VOICE_POWER_BUSY
        };
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), "voice".into()),
                ("channel".into(), channel.name.clone()),
                ("model".into(), config.voice_model.clone()),
                ("allowed".into(), "false".into()),
                ("reason".into(), reason.to_string()),
                ("retry_after_s".into(), "5".into()),
            ],
        );
        return response_with(
            &id,
            HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE),
            json!({"error": {"type": "power_busy", "message": reason}}),
            &[
                ("Retry-After", "5".to_string()),
                ("X-Fluxibri-Error-Type", "power_busy".to_string()),
            ],
        );
    }
    if blocked == Some("busy") {
        gate_log(
            "gate.session",
            &[
                ("id".into(), id.clone()),
                ("action".into(), "start".into()),
                ("capability".into(), "voice".into()),
                ("channel".into(), channel.name.clone()),
                ("model".into(), config.voice_model.clone()),
                ("allowed".into(), "false".into()),
                ("reason".into(), "one voice session at a time".into()),
                ("retry_after_s".into(), "30".into()),
            ],
        );
        return response_with(
            &id,
            HttpResponse::build(actix_web::http::StatusCode::TOO_MANY_REQUESTS),
            json!({
                "error": {
                    "type": "session",
                    "message": "one voice session at a time; end the other first",
                }
            }),
            &[("Retry-After", "30".to_string())],
        );
    }
    let Some(grant) = grant else {
        return send_json(
            &id,
            503,
            json!({"error": {"type": "session", "message": "voice grant unavailable"}}),
        );
    };
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.clone()),
            ("action".into(), "start".into()),
            ("capability".into(), "voice".into()),
            ("grant".into(), grant_field(&grant.id)),
            ("channel".into(), channel.name.clone()),
            ("model".into(), config.voice_model.clone()),
            ("allowed".into(), "true".into()),
            ("seconds".into(), grant.seconds_left().to_string()),
            ("bypass".into(), bool_text(bypass || config.mode == "off")),
            ("tts_tier".into(), grant.tts_tier.clone()),
            ("draw_w".into(), format!("{:.1}", grant.draw_w)),
        ],
    );
    let session_base = channel
        .session_base
        .clone()
        .filter(|base| !base.is_empty())
        .unwrap_or_else(|| channel.base.clone());
    send_json(
        &id,
        200,
        json!({
            "ok": true,
            "grant_id": grant.id,
            "capability": "voice",
            "model": config.voice_model,
            "base_url": channel.base,
            "session_base": session_base,
            "seconds_left": grant.seconds_left(),
            "tts_tier": grant.tts_tier,
        }),
    )
}

async fn session_renew(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let trace = request_trace_id(&req);
    attach_trace_header(session_renew_inner(req, data, body).await, trace.as_deref())
}

async fn session_renew_inner(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let id = request_id(&req);
    let payload = parse_body(&body);
    let grant_id = payload_string(&payload, "grant_id");
    let Some(mut grant) = data.reservations.voice_grant(&grant_id) else {
        return expired_session(&id, &grant_id);
    };
    let config = &data.config;
    let policy = &config.policy;
    let bypass = bypass_matches(&req, config);
    if bypass {
        let (renewed, _) =
            data.reservations
                .renew_voice(&grant_id, policy.voice_max_minutes * 60, policy, None);
        let Some(renewed) = renewed else {
            return expired_session(&id, &grant_id);
        };
        grant = renewed;
    } else {
        let reading = collect_signals(&data).await;
        let signals = &reading.signals;
        let mut decision = policy.decide_voice(signals, &grant.model);
        decision = policy.with_signal_freshness(&decision, reading.stale);
        if !decision.allowed {
            data.reservations.end_voice(&grant_id);
            return revoked_session(&id, &decision, &reading.error);
        }
        let renewed = data.reservations.renew_voice(
            &grant_id,
            decision.seconds,
            policy,
            Some(surplus_w(signals, policy)),
        );
        if renewed.1 == Some("power") {
            decision.allowed = false;
            decision.tier = "idle".into();
            decision.seconds = 0;
            decision.reason = VOICE_POWER_BUSY.to_string();
            decision.retry_after_s = 5;
            return revoked_session(&id, &decision, &reading.error);
        }
        let Some(renewed) = renewed.0 else {
            return expired_session(&id, &grant_id);
        };
        grant = renewed;
    }
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.clone()),
            ("action".into(), "renew".into()),
            ("grant".into(), grant_field(&grant.id)),
            ("allowed".into(), "true".into()),
            ("seconds_left".into(), grant.seconds_left().to_string()),
            ("bypass".into(), bool_text(bypass || config.mode == "off")),
            ("tts_tier".into(), grant.tts_tier.clone()),
            ("draw_w".into(), format!("{:.1}", grant.draw_w)),
        ],
    );
    send_json(
        &id,
        200,
        json!({
            "ok": true,
            "seconds_left": grant.seconds_left(),
            "tts_tier": grant.tts_tier,
        }),
    )
}

async fn session_end(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    let payload = parse_body(&body);
    let grant_id = payload_string(&payload, "grant_id");
    let released = data.reservations.end_voice(&grant_id);
    gate_log(
        "gate.session",
        &[
            ("id".into(), id.clone()),
            ("action".into(), "end".into()),
            ("grant".into(), grant_field(&grant_id)),
            ("released".into(), bool_text(released)),
        ],
    );
    attach_trace_header(
        send_json(&id, 200, json!({"ok": true, "released": released})),
        trace.as_deref(),
    )
}

async fn session_status(
    req: HttpRequest,
    data: web::Data<AppState>,
    grant_id: web::Path<String>,
) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    let response = match data.reservations.voice_grant(&grant_id) {
        None => send_json(
            &id,
            410,
            json!({
                "error": {
                    "type": "grant",
                    "message": "no such grant or expired",
                }
            }),
        ),
        Some(grant) => send_json(
            &id,
            200,
            json!({
                "alive": true,
                "capability": "voice",
                "model": grant.model,
                "seconds_left": grant.seconds_left(),
                "tts_tier": grant.tts_tier,
            }),
        ),
    };
    attach_trace_header(response, trace.as_deref())
}

async fn warm_channel_states(data: &AppState) -> HashMap<String, bool> {
    let mut warm = HashMap::new();
    for channel in data.config.channels.values() {
        if channel.on_demand() && !warm.contains_key(&channel.base) {
            warm.insert(
                channel.base.clone(),
                data.warm_probe
                    .channel_running(&channel.base, channel.on_demand())
                    .await,
            );
        }
    }
    warm
}

async fn channel_inventory(data: &AppState) -> Value {
    let now = mono_now();
    let warm = warm_channel_states(data).await;
    let ledger = data.ledger.snapshot();
    let (occupied, voice_busy) = data.reservations.snapshot();
    let voice_io_group = data.reservations.active_voice_io_group();
    let image_busy_groups = data.reservations.image_busy_groups();
    let circuits = &data.circuits;
    let default_channel_name = data
        .config
        .default_channel()
        .map(|channel| channel.name.as_str())
        .unwrap_or("");
    let channels: Vec<Value> = data
        .config
        .channels
        .values()
        .map(|c| {
            let mut names: Vec<String> = data
                .config
                .routes
                .iter()
                .filter(|(_, (chan, _))| chan == &c.name)
                .map(|(model, _)| model.clone())
                .collect();
            names.extend(c.models.iter().cloned());
            names.sort();
            names.dedup();
            let latency = data.latencies.latency_ms(&c.name, Some(now));
            let base_limit = data.config.max_inflight(c);
            let max_inflight = if base_limit == 0 {
                Value::Null
            } else {
                json!(base_limit)
            };
            let voice_yield = !voice_io_group.is_empty()
                && c.capability == "text"
                && c.physical_group() == voice_io_group;
            let io_group = c.io_host_group();
            let mut entry = json!({
                "name": c.name,
                "capability": c.capability,
                "energy_class": c.energy_class(),
                "base": c.base,
                "host_group": c.physical_group(),
                "timeout_s": c.timeout(),
                "draw_w": c.draw_w,
                "io_host_group": io_group,
                "default": c.name == default_channel_name,
                "on_demand": c.on_demand(),
                "text_only": c.text_only(),
                "backend_running": warm.get(&c.base).copied().unwrap_or(!c.on_demand()),
                "models": names,
                "energy": ledger.get(&c.name).cloned().unwrap_or(Value::Null),
                "inflight": occupied.get(&c.base).copied().unwrap_or(0),
                "max_inflight": max_inflight,
                "wanted": data.wanted.lock().unwrap().get(&c.name).copied().unwrap_or(0),
                "circuit_open": circuits.wait_seconds(&c.name, now) > 0,
                "circuit_failures": circuits.failures(&c.name),
                "last_outcome": circuits.last_outcome(&c.name),
                "last_status": circuits.last_status(&c.name),
                "latency_ms": latency,
                "voice_yield": voice_yield,
            });
            if c.context_window() > 0 {
                entry["context_window"] = json!(c.context_window());
            }
            if let Some(family) = c.family.as_deref().filter(|value| !value.is_empty()) {
                entry["family"] = json!(family);
            }
            if let Some(accelerator) = c.accelerator.as_deref().filter(|value| !value.is_empty()) {
                entry["accelerator"] = json!(accelerator);
            }
            if let Some(size_class) = c.size_class.as_deref().filter(|value| !value.is_empty()) {
                entry["size_class"] = json!(size_class);
            }
            entry
        })
        .collect();

    let swarm_members = data.config.swarm_members();
    let mut host_ids: HashMap<String, i32> = HashMap::new();
    let mut swarm_workers = Vec::new();
    for (index, member) in swarm_members.iter().enumerate() {
        let Some((channel_name, _served)) = data.config.route_for(&member.model) else {
            continue;
        };
        let Some(channel) = data.config.channels.get(&channel_name) else {
            continue;
        };
        let host_group = channel.physical_group();
        let next_id = host_ids.len() as i32;
        let host_id = *host_ids.entry(host_group.clone()).or_insert(next_id);
        let base_slots = data.config.max_inflight(channel);
        let observed_down = matches!(
            circuits.last_outcome(&channel.name).as_deref(),
            Some("upstream_error" | "upstream_truncated")
        );
        let active_slots = occupied.get(&channel.base).copied().unwrap_or(0) as i32;
        let max_slots = base_slots as i32;
        swarm_workers.push(Worker {
            id: index as i32,
            host_group: host_id,
            capability_ok: channel.capability == "text",
            online: circuits.wait_seconds(&channel.name, now) == 0 && !observed_down,
            active_slots,
            max_slots,
            on_demand: channel.on_demand(),
            backend_running: warm.get(&channel.base).copied().unwrap_or(!channel.on_demand()),
            host_image_busy: image_busy_groups.contains(&host_group),
            host_voice_yield: !voice_io_group.is_empty() && host_group == voice_io_group,
            ..Worker::default()
        });
    }
    let mut aliases = vec![SWARM_ROUTE.to_string()];
    aliases.extend(
        data.config
            .model_pools
            .aliases
            .keys()
            .filter(|name| name.as_str() != SWARM_ROUTE)
            .cloned(),
    );
    let active = data.active.snapshot();
    json!({
        "channels": channels,
        "active": active,
        "voice_busy": voice_busy,
        "energy": ledger,
        "aliases": aliases,
        "swarm": {
            "route": SWARM_ROUTE,
            "nodes": swarm_workers.len(),
            "online_nodes": swarm_workers.iter().filter(|worker| {
                worker.online && !worker.host_image_busy && !worker.host_voice_yield
            }).count(),
            "resident_slots": swarm_workers.iter().map(|worker| {
                worker_free_slots(worker, false) as i64
            }).sum::<i64>(),
            "total_slots": swarm_workers.iter().map(|worker| {
                worker_free_slots(worker, true) as i64
            }).sum::<i64>(),
            "auto_workers": auto_concurrency(&swarm_workers, 16, true),
            "members": swarm_members.iter().map(|member| member.model.clone()).collect::<Vec<_>>(),
        },
    })
}

async fn channels(req: HttpRequest, data: web::Data<AppState>) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    attach_trace_header(
        send_json(&id, 200, channel_inventory(&data).await),
        trace.as_deref(),
    )
}

async fn network(req: HttpRequest, data: web::Data<AppState>) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    attach_trace_header(
        send_json(&id, 200, data.config.network_profile.active()),
        trace.as_deref(),
    )
}

fn header_value(req: &HttpRequest, name: &str) -> Option<String> {
    req.headers()
        .get(name)
        .and_then(|value| value.to_str().ok())
        .map(str::to_string)
}

struct ReservationGuard {
    reservations: Arc<Reservations>,
    active: Arc<ActiveRequests>,
    circuits: Arc<Circuits>,
    active_key: u64,
    channel_name: String,
    probe_attempt: Option<u64>,
    base: String,
    draw_w: f64,
}

impl ReservationGuard {
    fn disarm_probe(&mut self) {
        self.probe_attempt = None;
    }
}

impl Drop for ReservationGuard {
    fn drop(&mut self) {
        if let Some(attempt) = self.probe_attempt.take() {
            self.circuits.cancel_probe(&self.channel_name, attempt);
        }
        self.active.remove(self.active_key);
        self.reservations.release(&self.base, self.draw_w);
    }
}

#[allow(clippy::too_many_arguments)]
fn build_forward_log_fields(
    request_id: &str,
    trace_id: &str,
    channel: &str,
    status: u16,
    streaming: bool,
    outcome: &str,
    first_data_ms: Option<f64>,
    duration_ms: i64,
    usage: proxy::TokenUsage,
) -> Vec<(String, String)> {
    let mut fields = vec![
        ("id".to_string(), request_id.to_string()),
        ("trace_id".to_string(), trace_id.to_string()),
        ("channel".to_string(), channel.to_string()),
        ("status".to_string(), status.to_string()),
        ("stream".to_string(), bool_text(streaming)),
        ("outcome".to_string(), outcome.to_string()),
    ];
    if let Some(first_data) = first_data_ms {
        fields.push((
            "first_data_ms".to_string(),
            format!("{}", first_data.round() as i64),
        ));
    }
    fields.push(("duration_ms".to_string(), duration_ms.to_string()));
    if let Some(prompt_tokens) = usage.prompt_tokens {
        fields.push(("prompt_tokens".to_string(), prompt_tokens.to_string()));
    }
    if let Some(completion_tokens) = usage.completion_tokens {
        fields.push((
            "completion_tokens".to_string(),
            completion_tokens.to_string(),
        ));
    }
    fields
}

struct FinishContext {
    circuits: Arc<Circuits>,
    energy: Arc<EnergyMeter>,
    ledger: Arc<ChannelLedger>,
    latencies: Arc<LatencyTracker>,
    channel: config::Channel,
    metered: bool,
    job_class: String,
    started: Instant,
    attempt: Option<u64>,
    request_id: String,
    trace_id: String,
    streaming: bool,
    first_data_ms: Option<f64>,
    status: u16,
    usage: proxy::TokenUsage,
    done: bool,
}

impl FinishContext {
    fn finish(&mut self, outcome: &str) {
        if self.done {
            return;
        }
        self.done = true;
        let seconds = self.started.elapsed().as_secs_f64();
        if outcome == "model_loading" {
            self.circuits
                .record_loading(&self.channel.name, self.attempt);
        } else if outcome == "client_closed" || outcome == "context_unavailable" {
            if let Some(attempt) = self.attempt {
                self.circuits.cancel_probe(&self.channel.name, attempt);
            }
        } else {
            let ok = matches!(outcome, "complete" | "context_window" | "client_error");
            self.circuits.record_with(
                &self.channel.name,
                ok,
                self.attempt,
                Some(outcome),
                Some(self.status as u32),
                mono_now(),
            );
            if outcome == "complete" {
                self.latencies
                    .record(&self.channel.name, seconds, Some(mono_now()));
            }
        }
        if self.metered {
            self.ledger
                .charge(&self.channel.name, self.channel.draw_w, seconds);
            if self.job_class == "background" {
                self.energy
                    .charge(self.channel.draw_w * seconds / 3600.0);
            }
        }
        let fields = build_forward_log_fields(
            &self.request_id,
            &self.trace_id,
            &self.channel.name,
            self.status,
            self.streaming,
            outcome,
            self.first_data_ms,
            (seconds * 1000.0).round() as i64,
            self.usage,
        );
        gate_log("gate.forward", &fields);
    }
}

impl Drop for FinishContext {
    fn drop(&mut self) {
        self.finish("client_closed");
    }
}

#[allow(clippy::too_many_arguments)]
fn finish_forward(
    data: &AppState,
    channel: &config::Channel,
    metered: bool,
    job_class: &str,
    started: Instant,
    attempt: Option<u64>,
    request_id: &str,
    trace_id: &str,
    streaming: bool,
    first_data_ms: Option<f64>,
    status: u16,
    outcome: &str,
    usage: proxy::TokenUsage,
) {
    let mut context = FinishContext {
        circuits: data.circuits.clone(),
        energy: data.energy.clone(),
        ledger: data.ledger.clone(),
        latencies: data.latencies.clone(),
        channel: channel.clone(),
        metered,
        job_class: job_class.to_string(),
        started,
        attempt,
        request_id: request_id.to_string(),
        trace_id: trace_id.to_string(),
        streaming,
        first_data_ms,
        status,
        usage,
        done: false,
    };
    context.finish(outcome);
}

fn power_headers(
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
    if metered && job_class == "background" && data.config.policy.background_energy_budget_wh > 0.0 {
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

fn json_error(
    id: &str,
    status: u16,
    error_type: &str,
    message: &str,
    extra: &[(&str, String)],
) -> HttpResponse {
    let builder = HttpResponse::build(
        actix_web::http::StatusCode::from_u16(status).unwrap_or(actix_web::http::StatusCode::BAD_REQUEST),
    );
    response_with(
        id,
        builder,
        json!({"error": {"type": error_type, "message": message}}),
        extra,
    )
}

fn emit_buffered(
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
        actix_web::http::StatusCode::from_u16(status).unwrap_or(actix_web::http::StatusCode::BAD_GATEWAY),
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

fn build_upstream_headers(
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
    for (key, value) in [
        ("X-Request-ID", id),
        ("X-Fluxibri-Request", id),
    ] {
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

#[derive(Debug)]
enum UpstreamError {
    Timeout(String),
    Other(String),
}

impl UpstreamError {
    fn message(self) -> String {
        match self {
            UpstreamError::Timeout(message) | UpstreamError::Other(message) => message,
        }
    }

    fn is_timeout(&self) -> bool {
        matches!(self, UpstreamError::Timeout(_))
    }
}

#[allow(clippy::too_many_arguments)]
async fn send_upstream(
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

async fn open_upstream(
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

fn upstream_headers(response: &reqwest::Response) -> Vec<(String, String)> {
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

fn upstream_error_body(channel: &config::Channel, detail: &str) -> Vec<u8> {
    json!({
        "error": {
            "type": "upstream",
            "message": format!("{}: {}", channel.name, detail),
        }
    })
    .to_string()
    .into_bytes()
}

async fn read_bounded_body(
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

async fn proxy_ungated(
    req: &HttpRequest,
    data: &web::Data<AppState>,
    id: &str,
    body: &web::Bytes,
) -> HttpResponse {
    let path = req.path().to_string();
    let query = req.query_string().to_string();
    let full_path = if query.is_empty() {
        path.clone()
    } else {
        format!("{}?{}", path, query)
    };
    let required = header_value(req, "X-Required-Tier").unwrap_or_default();
    let route = select_route(
        None,
        "interactive",
        false,
        &data.config,
        None,
        false,
        &required,
        &path,
        None,
    );
    if route.status >= 400 {
        if route.refused {
            if let Some(decision) = &route.decision {
                return decision_refusal(id, decision, "");
            }
        }
        let extra: Vec<(&str, String)> = if route.status == 503 && route.retry_after_s > 0 {
            vec![("Retry-After", route.retry_after_s.to_string())]
        } else {
            Vec::new()
        };
        return json_error(
            id,
            route.status,
            &route.error_type,
            &route.error_message,
            &extra,
        );
    }
    let Some(channel) = route.channel.clone() else {
        return json_error(
            id,
            503,
            "upstream",
            "no route for the requested path",
            &[("Retry-After", "5".to_string())],
        );
    };
    if path == "/v1/models" && channel.on_demand() {
        let running = data
            .warm_probe
            .channel_running(&channel.base, channel.on_demand())
            .await;
        if !running {
            let (headers, bytes) = augment_models_list(
                &data.config,
                vec![("Content-Type".into(), "application/json".into())],
                br#"{"object":"list","data":[]}"#.to_vec(),
            );
            return emit_buffered(
                id,
                200,
                &headers,
                bytes,
                &[("X-Fluxibri-Request".into(), id.to_string())],
            );
        }
    }
    let response = match open_upstream(
        data,
        "GET",
        &channel,
        req,
        id,
        &full_path,
        body.to_vec(),
    )
    .await
    {
        Ok(response) => response,
        Err(detail) => {
            return emit_buffered(
                id,
                502,
                &[("Content-Type".into(), "application/json".into())],
                upstream_error_body(&channel, &detail),
                &[("X-Fluxibri-Request".into(), id.to_string())],
            );
        }
    };
    let status = response.status().as_u16();
    let headers = upstream_headers(&response);
    let bytes = match read_bounded_body(response, MAX_UNGATED_BODY_BYTES).await {
        Ok(bytes) => bytes,
        Err(error) => {
            return emit_buffered(
                id,
                502,
                &[("Content-Type".into(), "application/json".into())],
                upstream_error_body(&channel, &error),
                &[("X-Fluxibri-Request".into(), id.to_string())],
            );
        }
    };
    let (headers, bytes) = if path == "/v1/models" && status == 200 {
        augment_models_list(&data.config, headers, bytes)
    } else {
        (headers, bytes)
    };
    emit_buffered(
        id,
        status,
        &headers,
        bytes,
        &[("X-Fluxibri-Request".into(), id.to_string())],
    )
}

fn augment_models_list(
    config: &config::GateConfig,
    headers: Vec<(String, String)>,
    bytes: Vec<u8>,
) -> (Vec<(String, String)>, Vec<u8>) {
    let Ok(mut payload) = serde_json::from_slice::<Value>(&bytes) else {
        return (headers, bytes);
    };
    let Some(list) = payload.get_mut("data").and_then(Value::as_array_mut) else {
        return (headers, bytes);
    };
    let mut seen: std::collections::BTreeSet<String> = list
        .iter()
        .filter_map(|item| item.get("id").and_then(Value::as_str).map(str::to_string))
        .collect();
    let mut push_model = |id: String, owned_by: &str, ch: Option<&config::Channel>| {
        if !id.is_empty() && seen.insert(id.clone()) {
            let mut entry = json!({
                "id": id,
                "object": "model",
                "owned_by": owned_by,
            });
            if let Some(channel) = ch {
                if let Some(family) = channel.family.as_deref().filter(|v| !v.is_empty()) {
                    entry["family"] = json!(family);
                }
                if let Some(accelerator) = channel.accelerator.as_deref().filter(|v| !v.is_empty()) {
                    entry["accelerator"] = json!(accelerator);
                }
                if let Some(size_class) = channel.size_class.as_deref().filter(|v| !v.is_empty()) {
                    entry["size_class"] = json!(size_class);
                }
            }
            list.push(entry);
        }
    };
    let mut alias_names: Vec<&str> = config
        .model_pools
        .aliases
        .keys()
        .map(String::as_str)
        .collect();
    alias_names.sort_unstable();
    for alias in alias_names {
        push_model(alias.to_string(), "fluxibri-pool", None);
    }
    push_model("swarm".to_string(), "fluxibri-pool", None);
    let mut channel_names: Vec<&str> = config.channels.keys().map(String::as_str).collect();
    channel_names.sort_unstable();
    for name in channel_names {
        if let Some(ch) = config.channels.get(name) {
            if matches!(ch.capability.as_str(), "text" | "vision") {
                let mut channel_models: Vec<String> = ch.models.clone();
                let mut extra_routed: std::collections::BTreeSet<String> =
                    std::collections::BTreeSet::new();
                for (chan, served) in config.routes.values() {
                    if chan == &ch.name
                        && !served.is_empty()
                        && !channel_models.iter().any(|model| model == served)
                    {
                        extra_routed.insert(served.clone());
                    }
                }
                channel_models.extend(extra_routed);
                for model in channel_models {
                    push_model(format!("{}:{}", ch.name, model), "fluxibri-channel", Some(ch));
                }
            }
        }
    }
    let Ok(encoded) = serde_json::to_vec(&payload) else {
        return (headers, bytes);
    };
    let filtered_headers: Vec<(String, String)> = headers
        .into_iter()
        .filter(|(k, _)| !k.eq_ignore_ascii_case("content-length"))
        .collect();
    (filtered_headers, encoded)
}

struct StreamState {
    response: reqwest::Response,
    sse: proxy::SseInspector,
    finished: bool,
    ctx: FinishContext,
    guard: Option<ReservationGuard>,
    channel_name: String,
}

const MAX_COUNT_REPLY_BYTES: usize = 4096;

#[derive(Clone, Debug)]
struct Rejection {
    status: u16,
    kind: String,
    message: String,
    details: serde_json::Map<String, Value>,
    headers: Vec<(String, String)>,
}

impl Rejection {
    fn answer_tokens(&self) -> i64 {
        self.details
            .get("answer_tokens")
            .and_then(Value::as_i64)
            .unwrap_or(0)
    }

    fn input_tokens(&self) -> Option<i64> {
        self.details.get("input_tokens").and_then(Value::as_i64)
    }

    fn response(&self, id: &str) -> HttpResponse {
        let mut error = serde_json::Map::new();
        error.insert("type".into(), Value::String(self.kind.clone()));
        error.insert("message".into(), Value::String(self.message.clone()));
        for (key, value) in &self.details {
            error.insert(key.clone(), value.clone());
        }
        let mut extra: Vec<(&str, String)> = self
            .headers
            .iter()
            .map(|(key, value)| (key.as_str(), value.clone()))
            .collect();
        extra.push(("X-Fluxibri-Error-Type", self.kind.clone()));
        let status = actix_web::http::StatusCode::from_u16(self.status)
            .unwrap_or(actix_web::http::StatusCode::SERVICE_UNAVAILABLE);
        response_with(
            id,
            HttpResponse::build(status),
            json!({"error": Value::Object(error)}),
            &extra,
        )
    }
}

fn context_window_details(
    prompt: i64,
    answer: i64,
    channel: &config::Channel,
) -> serde_json::Map<String, Value> {
    let mut details = serde_json::Map::new();
    details.insert("input_tokens".into(), json!(prompt));
    details.insert("answer_tokens".into(), json!(answer));
    details.insert(
        "context_window".into(),
        json!(channel.context_window()),
    );
    if channel.context_margin_tokens() > 0 {
        details.insert(
            "context_margin_tokens".into(),
            json!(channel.context_margin_tokens()),
        );
    }
    details
}

fn count_failure_rejection(
    channel: &config::Channel,
    timeout_s: f64,
    timed_out: bool,
) -> Rejection {
    if channel.on_demand() && timed_out {
        let retry = proxy::MODEL_LOADING_RETRY_S;
        let mut details = serde_json::Map::new();
        details.insert("code".into(), json!("model_loading"));
        details.insert("loading".into(), json!(true));
        details.insert("retry_after_s".into(), json!(retry));
        details.insert("channel".into(), json!(channel.name));
        details.insert("timeout_s".into(), json!(timeout_s));
        return Rejection {
            status: 503,
            kind: "model_loading".into(),
            message: "The selected on-demand worker is loading its model; the request was not sent yet. Retry after the delay.".into(),
            details,
            headers: vec![
                ("Retry-After".into(), retry.to_string()),
                ("X-Fluxibri-Error-Code".into(), "model_loading".into()),
            ],
        };
    }
    let message = if channel.on_demand() {
        "The selected on-demand worker could not start or verify its input token count; the request was not sent."
    } else {
        "The selected worker could not verify its input token count; the request was not sent."
    };
    let mut details = serde_json::Map::new();
    details.insert("code".into(), json!("context_unavailable"));
    details.insert("channel".into(), json!(channel.name));
    Rejection {
        status: 503,
        kind: "context_unavailable".into(),
        message: message.into(),
        details,
        headers: vec![
            (
                "Retry-After".into(),
                proxy::MODEL_LOADING_RETRY_S.to_string(),
            ),
            ("X-Fluxibri-Error-Code".into(), "context_unavailable".into()),
        ],
    }
}

async fn read_count_reply(mut response: reqwest::Response) -> Result<Vec<u8>, bool> {
    let mut raw = Vec::new();
    loop {
        match response.chunk().await {
            Ok(Some(chunk)) => {
                let remaining = (MAX_COUNT_REPLY_BYTES + 1).saturating_sub(raw.len());
                let take = chunk.len().min(remaining);
                raw.extend_from_slice(&chunk[..take]);
                if raw.len() > MAX_COUNT_REPLY_BYTES || take < chunk.len() {
                    break;
                }
            }
            Ok(None) => break,
            Err(error) => return Err(error.is_timeout()),
        }
    }
    Ok(raw)
}

async fn check_context(
    data: &AppState,
    req: &HttpRequest,
    id: &str,
    payload: &mut Value,
    channel: &config::Channel,
) -> Result<(), Rejection> {
    let mode = channel.context_counter.as_deref().unwrap_or("");
    let Some((count_path, mut count_payload)) = context_budget::count_request(mode, payload) else {
        return Ok(());
    };
    let reserved = context_budget::reserve_completion(payload, data.config.policy.large_max_tokens);
    if mode == "chat" {
        // Python's chat count request shares the mutable payload, so the
        // reserved max_tokens is present in the count body as well.
        count_payload = payload.clone();
    }
    let count_body = serde_json::to_vec(&count_payload).unwrap_or_else(|_| b"{}".to_vec());
    let timeout = channel
        .timeout()
        .min(data.config.context_count_timeout_s);
    let response = match send_upstream(
        data,
        "POST",
        channel,
        req,
        id,
        &count_path,
        count_body,
        timeout,
    )
    .await
    {
        Ok(response) => response,
        Err(error) => {
            return Err(count_failure_rejection(
                channel,
                timeout,
                error.is_timeout(),
            ))
        }
    };
    if !response.status().is_success() {
        return Err(count_failure_rejection(channel, timeout, false));
    }
    let raw = match read_count_reply(response).await {
        Ok(raw) => raw,
        Err(timed_out) => return Err(count_failure_rejection(channel, timeout, timed_out)),
    };
    if raw.len() > MAX_COUNT_REPLY_BYTES {
        return Err(count_failure_rejection(channel, timeout, false));
    }
    let prompt = serde_json::from_slice::<Value>(&raw)
        .ok()
        .and_then(|value| {
            value
                .as_object()
                .and_then(|object| object.get("input_tokens"))
                .and_then(Value::as_i64)
        })
        .filter(|prompt| *prompt >= 1);
    let Some(prompt) = prompt else {
        return Err(count_failure_rejection(channel, timeout, false));
    };
    let margin = i64::from(channel.context_margin_tokens());
    let room = i64::from(channel.context_window()) - prompt - margin;
    if room < 1 {
        return Err(Rejection {
            status: 413,
            kind: "context_window".into(),
            message: "The prompt and answer allowance exceed the worker's context window.".into(),
            details: context_window_details(prompt, 0, channel),
            headers: Vec::new(),
        });
    }
    if reserved > room {
        return Err(Rejection {
            status: 413,
            kind: "context_window".into(),
            message: "The prompt and answer allowance exceed the worker's context window.".into(),
            details: context_window_details(prompt, reserved, channel),
            headers: Vec::new(),
        });
    }
    Ok(())
}

fn room_left(previous: &Route, rejection: &Rejection) -> Option<i64> {
    let prompt = rejection.input_tokens()?;
    let channel = previous.channel.as_ref()?;
    let room = i64::from(channel.context_window())
        - prompt
        - i64::from(channel.context_margin_tokens());
    if room >= 1 {
        Some(room)
    } else {
        None
    }
}

fn best_fitted_candidate(context_tried: &[(Route, Rejection)]) -> Option<(Route, Rejection, i64)> {
    let mut best: Option<(u32, Route, Rejection, i64)> = None;
    for (previous, rejection) in context_tried {
        let Some(room) = room_left(previous, rejection) else {
            continue;
        };
        let key = previous
            .channel
            .as_ref()
            .map(|channel| channel.context_window())
            .unwrap_or(0);
        if best.as_ref().is_none_or(|(best_key, ..)| key > *best_key) {
            best = Some((key, previous.clone(), rejection.clone(), room));
        }
    }
    best.map(|(_, route, rejection, room)| (route, rejection, room))
}

fn set_header(headers: &mut Vec<(String, String)>, key: &str, value: String) {
    if let Some(item) = headers
        .iter_mut()
        .find(|(name, _)| name.eq_ignore_ascii_case(key))
    {
        item.1 = value;
    } else {
        headers.push((key.to_string(), value));
    }
}

fn log_gate_failover(id: &str, failed_channel: &str, reason: &str, status: u16, attempt: usize) {
    gate_log(
        "gate.failover",
        &[
            ("id".into(), id.to_string()),
            ("failed_channel".into(), failed_channel.to_string()),
            ("reason".into(), reason.to_string()),
            ("status".into(), status.to_string()),
            ("attempt".into(), attempt.to_string()),
        ],
    );
}

async fn proxy_inference(
    req: &HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
    id: &str,
    trace: Option<&str>,
) -> HttpResponse {
    let effective_trace = proxy::effective_trace_id(trace, id);
    let path = req.path().to_string();
    let query = req.query_string().to_string();
    let full_path = if query.is_empty() {
        path.clone()
    } else {
        format!("{}?{}", path, query)
    };
    let task = header_value(req, "X-Fluxibri-Task");
    if task.is_some() && path != CHAT_COMPLETIONS_PATH {
        return json_error(
            id,
            400,
            "bad_request",
            "X-Fluxibri-Task requires POST chat completions",
            &[],
        );
    }
    let job_class = match header_value(req, "X-Job-Class") {
        Some(raw) => {
            let value = raw.trim().to_lowercase();
            let value = if value.is_empty() {
                "interactive".to_string()
            } else {
                value
            };
            if value != "interactive" && value != "background" {
                return json_error(
                    id,
                    400,
                    "job_class",
                    &format!(
                        "X-Job-Class must be interactive or background, got '{}'",
                        value
                    ),
                    &[],
                );
            }
            value
        }
        None => "interactive".to_string(),
    };
    let mut payload = parse_body(&body);
    if is_image_path(&path) && !matches!(payload, Some(Value::Object(_))) {
        return json_error(id, 400, "request_body", "image requests require a JSON object", &[]);
    }
    if task.as_deref() == Some(MODEL3D_TASK) && !matches!(payload, Some(Value::Object(_))) {
        return json_error(
            id,
            400,
            "request_body",
            "model3d requests require a JSON object",
            &[],
        );
    }
    if path == CHAT_COMPLETIONS_PATH {
        if let Some(task_value) = task.as_deref() {
            if task_value != MODEL3D_TASK {
                return json_error(
                    id,
                    400,
                    "bad_request",
                    "X-Fluxibri-Task is only supported for model3d chat completions",
                    &[],
                );
            }
        }
        match proxy::validate_chat_completions_body(&body) {
            Ok(validated) => payload = Some(validated),
            Err(message) => return json_error(id, 400, "bad_request", message, &[]),
        }
    }
    let required_tier = header_value(req, "X-Required-Tier").unwrap_or_default();
    let bypass = bypass_matches(req, &data.config);
    let metered: bool =
        is_image_path(&path) || task.as_deref() == Some(MODEL3D_TASK) || !bypass;

    let mut context_tried: Vec<(Route, Rejection)> = Vec::new();
    let mut context_fitted = false;
    let mut failed_bases: HashSet<String> = HashSet::new();
    let can_failover_pool = !is_image_path(&path) && task.as_deref() != Some(MODEL3D_TASK);

    loop {
        let (signals, stale, reading_error) = if metered {
            let reading = collect_signals(&data).await;
            (Some(reading.signals), reading.stale, reading.error)
        } else {
            (None, false, String::new())
        };
        let route = select_route(
            payload.as_ref(),
            &job_class,
            metered,
            &data.config,
            signals.as_ref(),
            stale,
            &required_tier,
            &path,
            task.as_deref(),
        );
        if route.status >= 400 {
            log_gate_request(
                &data,
                &route,
                id,
                &job_class,
                metered,
                payload.as_ref(),
                route.status,
                if route.error_message.is_empty() {
                    None
                } else {
                    Some(route.error_message.as_str())
                },
                route.retry_after_s,
                &[],
            );
            if route.refused {
                if let Some(decision) = &route.decision {
                    return decision_refusal(id, decision, &reading_error);
                }
            }
            let extra: Vec<(&str, String)> = if route.status == 503 && route.retry_after_s > 0 {
                vec![("Retry-After", route.retry_after_s.to_string())]
            } else {
                Vec::new()
            };
            return json_error(
                id,
                route.status,
                &route.error_type,
                &route.error_message,
                &extra,
            );
        }
        if metered
            && job_class == "background"
            && data.config.policy.background_energy_budget_wh > 0.0
        {
            let channel_ref = route
                .channel
                .as_ref()
                .map(|channel| (channel.name.as_str(), channel));
            if let Some((reason, retry)) = budget_block(&data.config, &data.energy, channel_ref) {
                let mut denied = route.clone();
                denied.status = 503;
                denied.error_type = "power_budget".into();
                denied.error_message = reason.clone();
                denied.retry_after_s = retry;
                log_gate_request(
                    &data,
                    &denied,
                    id,
                    &job_class,
                    metered,
                    payload.as_ref(),
                    503,
                    Some(&reason),
                    retry,
                    &[],
                );
                let builder =
                    HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE);
                return response_with(
                    id,
                    builder,
                    json!({
                        "error": {
                            "type": "power_budget",
                            "message": reason,
                            "budget_wh": data.config.policy.background_energy_budget_wh,
                        }
                    }),
                    &[("Retry-After", retry.to_string())],
                );
            }
        }

        let mut candidates = pool_routes(&route, payload.as_ref(), &data.config, &path);
        if !failed_bases.is_empty() {
            candidates.retain(|candidate| {
                candidate
                    .channel
                    .as_ref()
                    .is_some_and(|channel| !failed_bases.contains(&channel.base))
            });
        }
        let mut has_strictly_wider = false;
        if !context_tried.is_empty() && context_fitted {
            candidates = vec![context_tried[0].0.clone()];
        } else if !context_tried.is_empty() && !context_fitted {
            let tried_bases: HashSet<String> = context_tried
                .iter()
                .filter_map(|(previous, _)| {
                    previous
                        .channel
                        .as_ref()
                        .map(|channel| channel.base.clone())
                })
                .collect();
            let max_tried_window = context_tried
                .iter()
                .filter_map(|(previous, _)| {
                    previous
                        .channel
                        .as_ref()
                        .map(|channel| channel.context_window())
                })
                .max()
                .unwrap_or(0);
            let reserved_tokens = context_tried
                .last()
                .map(|(_, rejection)| rejection.answer_tokens())
                .unwrap_or(0);
            let untried: Vec<Route> = candidates
                .into_iter()
                .filter(|candidate| match &candidate.channel {
                    Some(channel) => {
                        channel.context_window() > 0
                            && !tried_bases.contains(&channel.base)
                            && i64::from(channel.context_window())
                                - i64::from(channel.context_margin_tokens())
                                > reserved_tokens
                    }
                    None => false,
                })
                .collect();
            let wider: Vec<Route> = untried
                .iter()
                .filter(|candidate| {
                    candidate.channel.as_ref().is_some_and(|channel| {
                        i64::from(channel.context_window()) > i64::from(max_tried_window)
                    })
                })
                .cloned()
                .collect();
            has_strictly_wider = !wider.is_empty();
            candidates = if wider.is_empty() { untried } else { wider };
            if candidates.is_empty() {
                if let Some((best_route, _best_rejection, best_room)) =
                    best_fitted_candidate(&context_tried)
                {
                    if let Some(value) = payload.as_mut() {
                        if value.is_object() {
                            context_budget::fit_completion(value, best_room, best_room);
                        }
                    }
                    candidates = vec![best_route];
                    context_fitted = true;
                } else if let Some((_, rejection)) = context_tried.last() {
                    return rejection.response(id);
                } else {
                    return json_error(
                        id,
                        503,
                        "context_unavailable",
                        "the selected worker has no context window for this request",
                        &[],
                    );
                }
            }
        }

        let available = if metered {
            signals
                .as_ref()
                .map(|signals| surplus_w(signals, &data.config.policy))
        } else {
            None
        };
        let single = metered
            && route
                .decision
                .as_ref()
                .is_some_and(|decision| decision.tier == "small")
            && available.unwrap_or(0.0) < data.config.policy.small_threshold_w;
        let started = Instant::now();
        let attempt = Some(mono_now().to_bits());
        let ordered = !route.pool.is_empty()
            && data.config.model_pools.aliases.contains_key(&route.pool);
        let mut warm = HashMap::new();
        if candidates.iter().any(|candidate| {
            candidate
                .channel
                .as_ref()
                .is_some_and(|channel| channel.on_demand())
        }) {
            for candidate in &candidates {
                let Some(channel) = candidate.channel.as_ref() else {
                    continue;
                };
                if channel.on_demand() && !warm.contains_key(&channel.base) {
                    let running = data
                        .warm_probe
                        .channel_running(&channel.base, channel.on_demand())
                        .await;
                    warm.insert(channel.base.clone(), running);
                }
            }
        }
        let warm_ref = if warm.is_empty() { None } else { Some(&warm) };
        let (chosen, blocked) = data.reservations.acquire(
            &candidates,
            &data.config,
            &data.circuits,
            available,
            single,
            attempt,
            ordered,
            Some(&data.latencies),
            warm_ref,
        );
        if let Some((kind, wait)) = blocked {
            if !context_tried.is_empty() {
                if !context_fitted && !has_strictly_wider {
                    if let Some((best_route, best_rejection, best_room)) =
                        best_fitted_candidate(&context_tried)
                    {
                        if let Some(value) = payload.as_mut() {
                            if value.is_object() {
                                context_budget::fit_completion(value, best_room, best_room);
                            }
                        }
                        context_tried = vec![(best_route, best_rejection)];
                        context_fitted = true;
                        continue;
                    }
                }
                if let Some((_, rejection)) = context_tried.last() {
                    return rejection.response(id);
                }
            }
            let route_channel = route.channel.as_ref().map(|channel| channel.name.clone());
            let mut busy_detail: Option<(&'static str, Option<String>)> = None;
            let (status, error_type, reason) = match kind {
                "circuit" => {
                    let name = route_channel.unwrap_or_default();
                    *data.wanted.lock().unwrap().entry(name.clone()).or_insert(0) += 1;
                    (
                        503,
                        "upstream",
                        format!("channel '{}' is cooling down after upstream errors", name),
                    )
                }
                "busy" => {
                    let (blocker, grant_prefix) =
                        data.reservations.busy_blocker(&candidates, &data.config, single);
                    let message = match blocker {
                        "voice_lease" => "local host is reserved by an active voice session",
                        "image_exclusive" => "host is reserved by an active image render",
                        "voice_yield" => "worker host is reserved for active speech I/O",
                        _ => "all eligible model slots are busy",
                    };
                    busy_detail = Some((blocker, grant_prefix));
                    (429, "capacity", message.to_string())
                }
                _ => (
                    503,
                    "power_busy",
                    "not enough surplus for this model alongside active work".to_string(),
                ),
            };
            let mut denied = route.clone();
            denied.status = status;
            denied.error_type = error_type.into();
            denied.error_message = reason.clone();
            denied.retry_after_s = wait;
            denied.candidate_count = Some(candidates.len());
            denied.rejected = Some(
                candidates
                    .iter()
                    .filter_map(|candidate| candidate.channel_name().map(str::to_string))
                    .collect(),
            );
            denied.warm = None;
            let mut extra = Vec::new();
            if kind == "circuit" {
                extra.push(("circuit", "open".to_string()));
            }
            if let Some((blocker, ref grant_prefix)) = busy_detail {
                extra.push(("blocker", blocker.to_string()));
                if let Some(prefix) = grant_prefix {
                    extra.push(("voice_grant", prefix.clone()));
                }
            }
            log_gate_request(
                &data,
                &denied,
                id,
                &job_class,
                metered,
                payload.as_ref(),
                status,
                Some(&reason),
                wait,
                &extra,
            );
            let mut err_headers = vec![
                ("Retry-After", wait.to_string()),
                ("X-Fluxibri-Error-Type", error_type.to_string()),
            ];
            if let Some((blocker, _)) = busy_detail {
                err_headers.push(("X-Fluxibri-Blocker", blocker.to_string()));
            }
            return json_error(id, status, error_type, &reason, &err_headers);
        }
        let Some(mut chosen) = chosen else {
            return json_error(
                id,
                503,
                "capacity",
                "all eligible model slots are busy",
                &[
                    ("Retry-After", "5".to_string()),
                    ("X-Fluxibri-Error-Type", "capacity".to_string()),
                ],
            );
        };
        let Some(channel) = chosen.channel.clone() else {
            return json_error(id, 503, "upstream", "no channel for selected route", &[]);
        };
        chosen.candidate_count = Some(candidates.len());
        chosen.rejected = Some(
            candidates
                .iter()
                .filter_map(|candidate| candidate.channel_name())
                .filter(|name| *name != channel.name)
                .map(str::to_string)
                .collect(),
        );
        chosen.warm = Some(!channel.on_demand() || warm.get(&channel.base).copied().unwrap_or(false));
        chosen.score = data.reservations.last_score(&channel.base);
        let has_pool_fallback = can_failover_pool
            && candidates.iter().any(|candidate| {
                candidate
                    .channel
                    .as_ref()
                    .is_some_and(|other| other.base != channel.base)
            });
        let is_warm = chosen.warm.unwrap_or(true);
        let active_key = data.active.insert(ActiveRequest {
            id: id.to_string(),
            requested: chosen.requested.clone(),
            channel: channel.name.clone(),
            model: chosen.served_model.clone(),
            pool: chosen.pool.clone(),
            required_tier: chosen.required_tier.clone(),
            warm: is_warm,
            phase: if is_warm { "generating" } else { "waking" },
            started,
            surplus_w: chosen.decision.as_ref().map(|d| d.surplus_w),
            rejected: chosen.rejected.clone().unwrap_or_default(),
        });
        let mut guard = ReservationGuard {
            reservations: data.reservations.clone(),
            active: data.active.clone(),
            circuits: data.circuits.clone(),
            active_key,
            channel_name: channel.name.clone(),
            probe_attempt: attempt,
            base: channel.base.clone(),
            draw_w: channel.draw_w,
        };
        let mut extra_headers = power_headers(&chosen, &job_class, metered, &data, id, trace);
        if !failed_bases.is_empty() {
            set_header(
                &mut extra_headers,
                "X-Fluxibri-Failover-Count",
                failed_bases.len().to_string(),
            );
        }

        let mut routed_payload: Option<Value> = None;
        if let Some(original) = payload.as_ref().filter(|value| value.is_object()) {
            let mut routed = chosen.upstream_payload(original);
            let counted =
                channel.context_window() > 0 && path == CHAT_COMPLETIONS_PATH;
            if counted {
                if let Err(rejection) =
                    check_context(&data, req, id, &mut routed, &channel).await
                {
                    let mut denied = chosen.clone();
                    denied.status = rejection.status;
                    denied.error_type = rejection.kind.clone();
                    denied.error_message = rejection.message.clone();
                    denied.retry_after_s = rejection
                        .details
                        .get("retry_after_s")
                        .and_then(Value::as_u64)
                        .map(|value| value as u32)
                        .unwrap_or(denied.retry_after_s);
                    let mut extra: Vec<(&str, String)> = Vec::new();
                    let extra_owned: Vec<(String, String)> = rejection
                        .details
                        .iter()
                        .filter(|(key, _)| key.as_str() != "channel" && key.as_str() != "retry_after_s")
                        .map(|(key, value)| {
                            let text = match value {
                                Value::String(text) => text.clone(),
                                Value::Bool(flag) => bool_text(*flag),
                                other => other.to_string(),
                            };
                            (key.clone(), text)
                        })
                        .collect();
                    for (key, value) in &extra_owned {
                        extra.push((key.as_str(), value.clone()));
                    }
                    log_gate_request(
                        &data,
                        &denied,
                        id,
                        &job_class,
                        metered,
                        Some(&routed),
                        rejection.status,
                        Some(&rejection.message),
                        denied.retry_after_s,
                        &extra,
                    );
                    guard.disarm_probe();
                    finish_forward(
                        &data,
                        &channel,
                        metered,
                        &job_class,
                        started,
                        attempt,
                        id,
                        &effective_trace,
                        false,
                        None,
                        rejection.status,
                        &rejection.kind,
                        proxy::TokenUsage::default(),
                    );
                    drop(guard);
                    if !context_fitted && rejection.kind == "context_window" {
                        context_tried.push((chosen.clone(), rejection));
                        continue;
                    }
                    if (rejection.kind == "context_unavailable" || rejection.kind == "model_loading")
                        && has_pool_fallback
                    {
                        failed_bases.insert(channel.base.clone());
                        log_gate_failover(
                            id,
                            &channel.name,
                            &rejection.kind,
                            rejection.status,
                            failed_bases.len(),
                        );
                        continue;
                    }
                    return rejection.response(id);
                }
                if chosen.decision.is_some() {
                    if let Some(effective) = routed.get("max_tokens").and_then(Value::as_i64) {
                        set_header(
                            &mut extra_headers,
                            "X-Power-Tokens",
                            effective.to_string(),
                        );
                    }
                }
            }
            routed_payload = Some(routed);
        }
        log_gate_request(
            &data,
            &chosen,
            id,
            &job_class,
            metered,
            routed_payload.as_ref().or(payload.as_ref()),
            200,
            None,
            0,
            &[],
        );
        let forwarded_body = match routed_payload.as_ref() {
            Some(value) => serde_json::to_vec(value).unwrap_or_else(|_| body.to_vec()),
            None => body.to_vec(),
        };
        let response = match open_upstream(
            &data,
            "POST",
            &channel,
            req,
            id,
            &full_path,
            forwarded_body,
        )
        .await
        {
            Ok(response) => response,
            Err(detail) => {
                guard.disarm_probe();
                finish_forward(
                    &data,
                    &channel,
                    metered,
                    &job_class,
                    started,
                    attempt,
                    id,
                    &effective_trace,
                    false,
                    None,
                    502,
                    "upstream_error",
                    proxy::TokenUsage::default(),
                );
                drop(guard);
                if has_pool_fallback {
                    failed_bases.insert(channel.base.clone());
                    log_gate_failover(id, &channel.name, "connect_error", 502, failed_bases.len());
                    continue;
                }
                return emit_buffered(
                    id,
                    502,
                    &[("Content-Type".into(), "application/json".into())],
                    upstream_error_body(&channel, &detail),
                    &extra_headers,
                );
            }
        };
        data.active.set_phase(active_key, "generating");
        let status = response.status().as_u16();
        let headers = upstream_headers(&response);
        let is_stream = routed_payload
            .as_ref()
            .and_then(Value::as_object)
            .and_then(|object| object.get("stream"))
            .and_then(Value::as_bool)
            == Some(true)
            && path.starts_with("/v1/chat");
        let content_type = response
            .headers()
            .get(reqwest::header::CONTENT_TYPE)
            .and_then(|value| value.to_str().ok())
            .unwrap_or("")
            .to_string();
        let is_event_stream = content_type
            .split(';')
            .next()
            .unwrap_or("")
            .trim()
            .eq_ignore_ascii_case("text/event-stream");
        if is_stream && status < 400 && is_event_stream {
            let mut stream_headers = extra_headers.clone();
            stream_headers.push(("Content-Type".into(), "text/event-stream".into()));
            stream_headers.push(("Cache-Control".into(), "no-cache".into()));
            let mut builder =
                HttpResponse::build(actix_web::http::StatusCode::from_u16(status).unwrap());
            for (key, value) in &stream_headers {
                builder.insert_header((key.as_str(), value.as_str()));
            }
            let ctx = FinishContext {
                circuits: data.circuits.clone(),
                energy: data.energy.clone(),
                ledger: data.ledger.clone(),
                latencies: data.latencies.clone(),
                channel: channel.clone(),
                metered,
                job_class: job_class.clone(),
                started,
                attempt,
                request_id: id.to_string(),
                trace_id: effective_trace.clone(),
                streaming: true,
                first_data_ms: None,
                status,
                usage: proxy::TokenUsage::default(),
                done: false,
            };
            guard.disarm_probe();
            let state = StreamState {
                response,
                sse: proxy::SseInspector::default(),
                finished: false,
                ctx,
                guard: Some(guard),
                channel_name: channel.name.clone(),
            };
            let body_stream = stream::unfold(state, |mut state| async move {
                if state.finished {
                    return None;
                }
                match state.response.chunk().await {
                    Ok(Some(chunk)) => {
                        if !chunk.is_empty() && state.ctx.first_data_ms.is_none() {
                            state.ctx.first_data_ms =
                                Some(state.ctx.started.elapsed().as_secs_f64() * 1000.0);
                        }
                        state.sse.feed(&chunk);
                        state.ctx.usage = state.sse.usage;
                        Some((
                            Ok::<web::Bytes, actix_web::Error>(web::Bytes::from(chunk.to_vec())),
                            state,
                        ))
                    }
                    Ok(None) => {
                        state.sse.finish();
                        state.ctx.usage = state.sse.usage;
                        state.finished = true;
                        let outcome = if state.sse.saw_done {
                            "complete"
                        } else {
                            "upstream_truncated"
                        };
                        let chunk = if outcome == "upstream_truncated" {
                            let message = json!({
                                "error": {
                                    "type": "upstream",
                                    "message": format!(
                                        "{}: stream ended before its completion marker",
                                        state.channel_name
                                    ),
                                }
                            })
                            .to_string();
                            Some(web::Bytes::from(format!(
                                "\n\nevent: error\ndata: {}\n\n",
                                message
                            )))
                        } else {
                            None
                        };
                        state.ctx.finish(outcome);
                        state.guard.take();
                        chunk.map(|bytes| (Ok(bytes), state))
                    }
                    Err(_) => {
                        state.finished = true;
                        state.ctx.finish("upstream_error");
                        state.guard.take();
                        let message = json!({
                            "error": {
                                "type": "upstream",
                                "message": format!(
                                    "{}: stream ended before its completion marker",
                                    state.channel_name
                                ),
                            }
                        })
                        .to_string();
                        Some((
                            Ok(web::Bytes::from(format!(
                                "\n\nevent: error\ndata: {}\n\n",
                                message
                            ))),
                            state,
                        ))
                    }
                }
            });
            return builder.streaming(body_stream);
        }
        let bytes = match read_bounded_body(response, MAX_UPSTREAM_BODY_BYTES).await {
            Ok(bytes) => bytes,
            Err(error) => {
                guard.disarm_probe();
                finish_forward(
                    &data,
                    &channel,
                    metered,
                    &job_class,
                    started,
                    attempt,
                    id,
                    &effective_trace,
                    false,
                    None,
                    502,
                    "upstream_error",
                    proxy::TokenUsage::default(),
                );
                drop(guard);
                if has_pool_fallback {
                    failed_bases.insert(channel.base.clone());
                    log_gate_failover(id, &channel.name, "read_error", 502, failed_bases.len());
                    continue;
                }
                return emit_buffered(
                    id,
                    502,
                    &[("Content-Type".into(), "application/json".into())],
                    upstream_error_body(&channel, &error),
                    &extra_headers,
                );
            }
        };
        let outcome = proxy::response_outcome(status, &bytes);
        let usage = if (200..300).contains(&status) {
            proxy::extract_json_usage(&bytes)
        } else {
            proxy::TokenUsage::default()
        };
        guard.disarm_probe();
        finish_forward(
            &data,
            &channel,
            metered,
            &job_class,
            started,
            attempt,
            id,
            &effective_trace,
            false,
            None,
            status,
            outcome,
            usage,
        );
        drop(guard);
        if (((502..=504).contains(&status) && outcome == "upstream_error")
            || (status == 503 && outcome == "model_loading"))
            && has_pool_fallback
        {
            let reason = if outcome == "model_loading" {
                "model_loading"
            } else {
                "http_5xx"
            };
            failed_bases.insert(channel.base.clone());
            log_gate_failover(id, &channel.name, reason, status, failed_bases.len());
            continue;
        }
        return emit_buffered(id, status, &headers, bytes, &extra_headers);
    }
}

async fn proxy_fallback(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
) -> HttpResponse {
    let trace = request_trace_id(&req);
    attach_trace_header(
        proxy_fallback_inner(req, data, body, trace.as_deref()).await,
        trace.as_deref(),
    )
}

async fn proxy_fallback_inner(
    req: HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
    trace: Option<&str>,
) -> HttpResponse {
    let id = request_id(&req);
    let path = req.path();
    if proxy::has_unsafe_path_syntax(path) {
        return json_error(&id, 400, "bad_request", "invalid request path", &[]);
    }
    let method = req.method().as_str().to_string();
    if method == "GET" {
        if header_value(&req, "X-Fluxibri-Task").is_some() {
            return json_error(
                &id,
                400,
                "request_body",
                "X-Fluxibri-Task requires POST chat completions",
                &[],
            );
        }
        if is_image_path(path) {
            return json_error(&id, 405, "bad_request", "use POST", &[]);
        }
        if path != "/v1/models" {
            return response_with(
                &id,
                HttpResponse::build(actix_web::http::StatusCode::NOT_FOUND),
                json!({
                    "error": {
                        "type": "unsupported_endpoint",
                        "code": "unsupported_endpoint",
                        "message": proxy::UNSUPPORTED_ENDPOINT_MESSAGE,
                    }
                }),
                &[
                    ("X-Fluxibri-Error-Type", "unsupported_endpoint".to_string()),
                    ("X-Fluxibri-Error-Code", "unsupported_endpoint".to_string()),
                ],
            );
        }
        return proxy_ungated(&req, &data, &id, &body).await;
    }
    if method == "POST" {
        if !proxy::is_supported_post_path(path) {
            return response_with(
                &id,
                HttpResponse::build(actix_web::http::StatusCode::NOT_FOUND),
                json!({
                    "error": {
                        "type": "unsupported_endpoint",
                        "code": "unsupported_endpoint",
                        "message": proxy::UNSUPPORTED_ENDPOINT_MESSAGE,
                    }
                }),
                &[
                    ("X-Fluxibri-Error-Type", "unsupported_endpoint".to_string()),
                    ("X-Fluxibri-Error-Code", "unsupported_endpoint".to_string()),
                ],
            );
        }
        return proxy_inference(&req, data, body, &id, trace).await;
    }
    json_error(&id, 405, "bad_request", "method not allowed", &[])
}

#[derive(Debug, Default)]
struct Args {
    experimental: bool,
    production: bool,
    check: bool,
    eval_policy: bool,
    eval_fleet: bool,
    env_path: Option<String>,
    network_path: Option<String>,
    env_only: bool,
    json: bool,
    port: Option<u16>,
    bind: Option<String>,
}

fn invalid(message: impl Into<String>) -> std::io::Error {
    std::io::Error::new(std::io::ErrorKind::InvalidInput, message.into())
}

fn parse_args(args: impl IntoIterator<Item = String>) -> std::io::Result<Args> {
    let mut result = Args::default();
    let mut args = args.into_iter();
    while let Some(arg) = args.next() {
        match arg.as_str() {
            "--experimental" => result.experimental = true,
            "--production" => result.production = true,
            "--check" => result.check = true,
            "--eval-policy" => result.eval_policy = true,
            "--eval-fleet" => result.eval_fleet = true,
            "--env-only" => result.env_only = true,
            "--json" => result.json = true,
            "--env" | "--env-file" => {
                result.env_path = Some(
                    args.next()
                        .filter(|v| !v.starts_with("--") && !v.is_empty())
                        .ok_or_else(|| invalid("--env requires a path"))?,
                )
            }
            "--network" => {
                result.network_path = Some(
                    args.next()
                        .filter(|v| !v.starts_with("--") && !v.is_empty())
                        .ok_or_else(|| invalid("--network requires a path"))?,
                )
            }
            "--bind" => {
                result.bind = Some(
                    args.next()
                        .filter(|v| !v.starts_with("--") && !v.trim().is_empty())
                        .ok_or_else(|| invalid("--bind requires an address"))?,
                )
            }
            "--port" => {
                let value = args
                    .next()
                    .ok_or_else(|| invalid("--port requires a port"))?;
                result.port = Some(
                    value
                        .parse::<u16>()
                        .ok()
                        .filter(|v| *v != 0)
                        .ok_or_else(|| invalid("invalid --port"))?,
                );
            }
            _ => return Err(invalid("unknown argument")),
        }
    }
    let modes = [
        result.experimental,
        result.production,
        result.check,
        result.eval_policy,
        result.eval_fleet,
    ]
    .into_iter()
    .filter(|flag| *flag)
    .count();
    if modes != 1 {
        return Err(invalid(
            "pass exactly one mode: --production, --experimental, --check, --eval-policy, or --eval-fleet",
        ));
    }
    if (result.json || result.env_only) && !result.check {
        return Err(invalid("--json and --env-only require --check"));
    }
    if (result.bind.is_some() || result.port.is_some())
        && !(result.production || result.experimental)
    {
        return Err(invalid("--bind and --port require --production or --experimental"));
    }
    if (result.env_path.is_some() || result.network_path.is_some())
        && (result.eval_policy || result.eval_fleet)
    {
        return Err(invalid(
            "--env and --network cannot be used with --eval-policy or --eval-fleet",
        ));
    }
    Ok(result)
}

fn validate_isolation(config: &GateConfig, production: bool) -> std::io::Result<()> {
    if !production && config.port == 8091 {
        return Err(invalid(
            "experimental mode cannot use the production port 8091",
        ));
    }
    if !config::is_loopback_bind(&config.bind) {
        return Err(invalid(
            "Rust gate requires a loopback --bind address",
        ));
    }
    Ok(())
}

fn load_config_pairs(args: &Args, stdin_text: Option<&str>) -> Result<(Vec<(String, String)>, Option<std::path::PathBuf>), String> {
    let mut pairs = if let Some(path) = &args.env_path {
        if path == "-" {
            let text = match stdin_text {
                Some(t) => t.to_string(),
                None => {
                    use std::io::Read;
                    let mut buf = String::new();
                    std::io::stdin()
                        .read_to_string(&mut buf)
                        .map_err(|e| format!("cannot read stdin env: {e}"))?;
                    buf
                }
            };
            config::parse_env_text(&text)
                .map_err(|e| format!("cannot parse env from stdin: {e}"))?
        } else {
            config::load_env_file(path)
                .map_err(|e| format!("cannot read --env file: {e}"))?
        }
    } else {
        Vec::new()
    };
    if !args.env_only {
        pairs.extend(config::env_pairs()?);
    }
    let env_file_path = args
        .env_path
        .as_deref()
        .filter(|path| *path != "-")
        .map(std::path::PathBuf::from);
    Ok((pairs, env_file_path))
}

fn run_check(args: &Args, stdin_text: Option<&str>) -> (i32, String, String) {
    let loaded = load_config_pairs(args, stdin_text).and_then(|(pairs, env_file_path)| {
        let network_override = args.network_path.as_deref().map(std::path::Path::new);
        config::config_from_pairs_with_options(&pairs, env_file_path.as_deref(), network_override)
    });
    match loaded {
        Ok(cfg) => {
            if args.json {
                let out = serde_json::to_string(&cfg.to_check_json()).unwrap_or_default();
                (0, format!("{out}\n"), String::new())
            } else {
                (0, format!("{}\n", cfg.describe()), String::new())
            }
        }
        Err(problem) => {
            if args.json {
                let out = serde_json::to_string(&json!({
                    "ok": false,
                    "problems": [problem],
                }))
                .unwrap_or_default();
                (1, format!("{out}\n"), String::new())
            } else {
                (1, String::new(), format!("powergate config error: {problem}\n"))
            }
        }
    }
}

fn decision_rank(decision: &Decision, policy: &Policy) -> i32 {
    if !decision.allowed {
        return 0;
    }
    if decision.tier == "small" && decision.max_tokens == policy.small_max_tokens {
        return 1;
    }
    if decision.tier == "large" && decision.max_tokens == policy.large_max_tokens {
        return 2;
    }
    if decision.tier == "large" && decision.max_tokens == policy.batch_max_tokens {
        return 3;
    }
    -1
}

fn eval_policy_row(row: &Value) -> Value {
    let Some(obj) = row.as_object() else {
        return json!({"ok": false, "problems": ["input row must be a JSON object"], "warnings": []});
    };
    let policy: Policy = if let Some(raw_json) = obj.get("policy_json").and_then(Value::as_str) {
        if raw_json.trim().is_empty() {
            Policy::default()
        } else {
            match serde_json::from_str::<Policy>(raw_json) {
                Ok(p) => p,
                Err(err) => {
                    return json!({"ok": false, "problems": [format!("invalid policy_json: {err}")], "warnings": []});
                }
            }
        }
    } else if let Some(policy_val) = obj.get("policy") {
        if policy_val.is_null() {
            Policy::default()
        } else {
            match serde_json::from_value::<Policy>(policy_val.clone()) {
                Ok(p) => p,
                Err(err) => {
                    return json!({"ok": false, "problems": [format!("invalid policy: {err}")], "warnings": []});
                }
            }
        }
    } else {
        Policy::default()
    };
    let policy_problems = policy.validate();
    if !policy_problems.is_empty() {
        return json!({"ok": false, "problems": policy_problems, "warnings": []});
    }

    let models: Models = if let Some(models_val) = obj.get("models") {
        if models_val.is_null() {
            Models::default()
        } else {
            match serde_json::from_value::<Models>(models_val.clone()) {
                Ok(m) => m,
                Err(err) => {
                    return json!({"ok": false, "problems": [format!("invalid models: {err}")], "warnings": []});
                }
            }
        }
    } else {
        Models::default()
    };

    let stale = obj.get("stale").and_then(Value::as_bool).unwrap_or(false);
    let job_class = obj
        .get("job_class")
        .and_then(Value::as_str)
        .unwrap_or("interactive");
    let mut problems: Vec<String> = Vec::new();
    let mut warnings: Vec<String> = Vec::new();
    let mut sample_ts: Option<f64> = None;

    let signals: Signals = if let Some(payload) = obj.get("payload") {
        let decoded = match telemetry::signals_from(payload) {
            Ok(s) => s,
            Err(err) => {
                return json!({"ok": false, "problems": [err], "warnings": warnings});
            }
        };
        sample_ts = match telemetry::sample_timestamp(payload) {
            Ok(ts) => ts,
            Err(err) => {
                return json!({"ok": false, "problems": [err], "warnings": warnings});
            }
        };
        if let Some(map) = payload.as_object() {
            let mut keys: Vec<&String> = map.keys().collect();
            keys.sort();
            let mut unused = Vec::new();
            for key in keys {
                if telemetry::is_measurement_key(key) && map[key].is_string() {
                    warnings.push(format!("{key} is a string; send a JSON number"));
                }
                if !telemetry::is_known_key(key) {
                    unused.push(key.as_str());
                }
            }
            if !unused.is_empty() {
                warnings.push(format!("unused keys: {}", unused.join(", ")));
            }
        }
        if let (Some(stamp), Some(now_s)) = (sample_ts, obj.get("now_s").and_then(Value::as_f64)) {
            let age = now_s - stamp;
            if let Some(max_age) = obj.get("max_age_s").and_then(Value::as_f64) {
                if age > max_age {
                    problems.push(format!(
                        "snapshot is {age:.0}s old; ENERGY_STALE_MAX is {max_age}s"
                    ));
                }
            }
            if let Some(skew) = obj.get("clock_skew_s").and_then(Value::as_f64) {
                if age < -skew {
                    problems.push(format!(
                        "snapshot is dated {:.0}s in the future; ENERGY_TTL is {skew}s",
                        -age
                    ));
                }
            }
        }
        decoded
    } else if let Some(sig_val) = obj.get("signals") {
        match serde_json::from_value::<Signals>(sig_val.clone()) {
            Ok(s) => s,
            Err(err) => {
                return json!({"ok": false, "problems": [format!("invalid signals: {err}")], "warnings": []});
            }
        }
    } else {
        Signals::default()
    };

    let interactive = policy.with_signal_freshness(
        &policy.decide_with_models(&signals, "interactive", &models),
        stale,
    );
    let background = policy.with_signal_freshness(
        &policy.decide_with_models(&signals, "background", &models),
        stale,
    );
    let vision = policy.with_signal_freshness(&policy.decide_vision(&signals, "vision"), stale);
    let voice = policy.with_signal_freshness(&policy.decide_voice(&signals, "voice"), stale);
    let decision = if job_class == "background" {
        &background
    } else {
        &interactive
    };
    let rank = [
        decision_rank(&interactive, &policy),
        decision_rank(&background, &policy),
        i32::from(vision.allowed),
        i32::from(voice.allowed),
    ];
    let surplus = surplus_w(&signals, &policy);
    json!({
        "ok": problems.is_empty(),
        "signals": signals,
        "sample_timestamp": sample_ts,
        "surplus_w": surplus,
        "decision": decision,
        "interactive": interactive,
        "background": background,
        "vision": vision,
        "voice": voice,
        "rank": rank,
        "policy": policy,
        "problems": problems,
        "warnings": warnings,
    })
}

fn run_eval_policy() -> i32 {
    use std::io::{BufRead, Write};
    let stdin = std::io::stdin();
    let stdout = std::io::stdout();
    let mut out = stdout.lock();
    for line in stdin.lock().lines() {
        let line = match line {
            Ok(l) => l,
            Err(err) => {
                eprintln!("eval-policy read error: {err}");
                return 1;
            }
        };
        if line.trim().is_empty() {
            continue;
        }
        let response = match serde_json::from_str::<Value>(&line) {
            Ok(val) => eval_policy_row(&val),
            Err(err) => json!({
                "ok": false,
                "problems": [format!("invalid JSON input: {err}")],
                "warnings": [],
            }),
        };
        if writeln!(out, "{response}").is_err() || out.flush().is_err() {
            return 1;
        }
    }
    0
}

#[derive(serde::Deserialize)]
struct FleetEvalInput {
    request: DispatchRequest,
    workers: Vec<Worker>,
    #[serde(alias = "maxCap", alias = "max_cap")]
    max_cap: i32,
    #[serde(alias = "includeOnDemand", alias = "include_on_demand")]
    include_on_demand: bool,
}

fn eval_fleet_row(row: &Value) -> Result<Value, String> {
    let input: FleetEvalInput =
        serde_json::from_value(row.clone()).map_err(|err| format!("invalid fleet input: {err}"))?;
    let selected = select_worker(&input.request, &input.workers).map(|idx| input.workers[idx].id);
    let auto_workers =
        auto_concurrency(&input.workers, input.max_cap, input.include_on_demand);
    Ok(json!({
        "selected": selected,
        "autoWorkers": auto_workers,
    }))
}

fn run_eval_fleet() -> i32 {
    use std::io::{BufRead, Write};
    let stdin = std::io::stdin();
    let stdout = std::io::stdout();
    let mut out = stdout.lock();
    for line in stdin.lock().lines() {
        let line = match line {
            Ok(l) => l,
            Err(err) => {
                eprintln!("eval-fleet read error: {err}");
                return 1;
            }
        };
        if line.trim().is_empty() {
            continue;
        }
        let parsed: Value = match serde_json::from_str(&line) {
            Ok(val) => val,
            Err(err) => {
                eprintln!("eval-fleet invalid JSON: {err}");
                return 1;
            }
        };
        let response = match eval_fleet_row(&parsed) {
            Ok(res) => res,
            Err(err) => {
                eprintln!("eval-fleet error: {err}");
                return 1;
            }
        };
        if writeln!(out, "{response}").is_err() || out.flush().is_err() {
            return 1;
        }
    }
    0
}

fn configure(cfg: &mut web::ServiceConfig) {
    cfg.app_data(web::PayloadConfig::new(proxy::MAX_REQUEST_BODY_BYTES))
        .route("/healthz", web::get().to(healthz))
        .route("/power", web::get().to(power))
        .route("/channels", web::get().to(channels))
        .route("/network", web::get().to(network))
        .route("/v1/session", web::post().to(session_start))
        .route("/v1/session/renew", web::post().to(session_renew))
        .route("/v1/session/end", web::post().to(session_end))
        .route("/v1/session/{grant_id}", web::get().to(session_status))
        .default_service(web::to(proxy_fallback));
}

async fn serve(args: Args) -> std::io::Result<()> {
    // Load config from --env file (powergate.env style), env vars win.
    let (pairs, env_file_path) = load_config_pairs(&args, None).map_err(invalid)?;
    let has_explicit_port = args.port.is_some()
        || pairs.iter().any(|(key, _)| key == "POWERGATE_PORT");
    let network_override = args.network_path.as_deref().map(std::path::Path::new);
    let mut config =
        config::config_from_pairs_with_options(&pairs, env_file_path.as_deref(), network_override)
            .map_err(invalid)?;
    if let Some(port) = args.port {
        config.port = port;
    } else if args.experimental && !has_explicit_port {
        config.port = 18091;
    }
    if let Some(bind) = args.bind {
        config.bind = bind;
    }
    validate_isolation(&config, args.production)?;

    let circuits = Arc::new(Circuits::new(3, 30.0));
    let sampler = Arc::new(Sampler::new(
        config.energy_endpoint.clone(),
        config.energy_timeout,
        config.energy_ttl,
        config.energy_stale_max,
        config.policy.clone(),
    ));
    let client = reqwest::Client::builder()
        .no_proxy()
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .unwrap_or_else(|_| reqwest::Client::new());
    let state = web::Data::new(AppState {
        config,
        circuits,
        sampler,
        energy: Arc::new(EnergyMeter::default()),
        reservations: Arc::new(Reservations::new()),
        ledger: Arc::new(ChannelLedger::default()),
        latencies: Arc::new(LatencyTracker::default()),
        wanted: Arc::new(Mutex::new(HashMap::new())),
        active: Arc::new(ActiveRequests::default()),
        client,
        warm_probe: Arc::new(WarmProbe::new()),
        production: args.production,
    });

    let bind = state.config.bind.clone();
    let port = state.config.port;
    let backlog = state.config.listen_backlog;
    if args.production {
        eprintln!("Fluxibri Powergate (Rust) listening on {}:{}", bind, port);
    } else {
        eprintln!(
            "Isolated test mode: real energy admission, voice session grants, and gated inference proxy on non-production port."
        );
        println!("Experimental Rust gate listening on {}:{}", bind, port);
    }

    HttpServer::new(move || {
        App::new()
            .app_data(state.clone())
            .wrap(middleware::Logger::default())
            .configure(configure)
    })
    .backlog(backlog)
    .bind((bind, port))?
    .run()
    .await
}

fn main() -> std::process::ExitCode {
    let args = match parse_args(env::args().skip(1)) {
        Ok(args) => args,
        Err(err) => {
            eprintln!("fluxibri-gate: {err}");
            return std::process::ExitCode::from(2);
        }
    };
    if args.check {
        let (code, stdout_text, stderr_text) = run_check(&args, None);
        if !stdout_text.is_empty() {
            print!("{stdout_text}");
        }
        if !stderr_text.is_empty() {
            eprint!("{stderr_text}");
        }
        return std::process::ExitCode::from(code as u8);
    }
    if args.eval_policy {
        return std::process::ExitCode::from(run_eval_policy() as u8);
    }
    if args.eval_fleet {
        return std::process::ExitCode::from(run_eval_fleet() as u8);
    }
    match actix_web::rt::System::new().block_on(serve(args)) {
        Ok(()) => std::process::ExitCode::SUCCESS,
        Err(err) => {
            eprintln!("fluxibri-gate: {err}");
            std::process::ExitCode::FAILURE
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use fluxibri_gate::telemetry::signals_from;
    use std::sync::atomic::AtomicBool;
    use std::thread;

    fn args(values: &[&str]) -> std::io::Result<Args> {
        parse_args(values.iter().map(|value| value.to_string()))
    }

    fn state(config: GateConfig) -> AppState {
        let sampler = Arc::new(Sampler::with_fetcher(
            config.energy_endpoint.clone(),
            config.energy_timeout,
            config.energy_ttl,
            config.energy_stale_max,
            config.policy.clone(),
            Box::new(fluxibri_gate::sampler::HttpFetcher::new()),
        ));
        let client = reqwest::Client::builder()
            .no_proxy()
            .redirect(reqwest::redirect::Policy::none())
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());
        AppState {
            config,
            circuits: Arc::new(Circuits::new(3, 30.0)),
            sampler,
            energy: Arc::new(EnergyMeter::default()),
            reservations: Arc::new(Reservations::new()),
            ledger: Arc::new(ChannelLedger::default()),
            latencies: Arc::new(LatencyTracker::default()),
            wanted: Arc::new(Mutex::new(HashMap::new())),
            active: Arc::new(ActiveRequests::default()),
            client,
            warm_probe: Arc::new(WarmProbe::new()),
            production: false,
        }
    }

    #[test]
    fn startup_requires_an_explicit_mode_flag() {
        assert!(args(&[]).is_err());
        assert!(args(&["--experimental"]).is_ok());
        assert!(args(&["--production"]).is_ok());
        assert!(args(&["--experimental", "--production"]).is_err());
    }

    #[test]
    fn validates_cli_and_honours_bind_and_port() {
        let parsed = args(&["--experimental", "--bind", "127.0.0.2", "--port", "8123"]).unwrap();
        assert_eq!(parsed.bind.as_deref(), Some("127.0.0.2"));
        assert_eq!(parsed.port, Some(8123));
        let production = args(&["--production", "--bind", "127.0.0.1", "--port", "8091"]).unwrap();
        assert!(production.production);
        assert_eq!(production.port, Some(8091));
        for invalid in [
            vec!["--experimental", "--port", "0"],
            vec!["--experimental", "--port", "65536"],
            vec!["--experimental", "--bind"],
            vec!["--experimental", "--env"],
            vec!["--experimental", "--unexpected"],
        ] {
            assert!(args(&invalid).is_err());
        }
    }

    #[test]
    fn env_file_loads_sibling_network_profile_and_rewrites_channels() {
        let directory = std::env::temp_dir().join(format!("fluxibri-rust-env-{}", random_hex(4)));
        std::fs::create_dir_all(&directory).unwrap();
        let env_path = directory.join("powergate.env");
        let network_path = directory.join("network.json");
        std::fs::write(
            &network_path,
            r#"{"mode":"tailscale","hosts":{"pi.local":"100.80.32.11"}}"#,
        )
        .unwrap();
        std::fs::write(
            &env_path,
            "POWERGATE_MODE=off\nCHANNELS_JSON={\"text\":{\"base\":\"http://pi.local:8080/v1\",\"capability\":\"text\"}}\n",
        )
        .unwrap();
        let pairs = config::load_env_file(env_path.to_str().unwrap()).unwrap();
        let cfg = config::config_from_pairs_with_env_file(&pairs, Some(&env_path)).unwrap();
        assert_eq!(cfg.network_profile.mode, "tailscale");
        assert_eq!(cfg.channels["text"].base, "http://100.80.32.11:8080/v1");
        let _ = std::fs::remove_dir_all(&directory);
    }

    #[test]
    fn explicit_missing_env_file_is_an_error() {
        let parsed = args(&["--experimental", "--env", "/nonexistent/fluxibri-env"]).unwrap();
        assert!(config::load_env_file(parsed.env_path.as_deref().unwrap()).is_err());
    }

    #[test]
    fn isolates_experimental_port_and_requires_loopback_in_both_modes() {
        let mut cfg = GateConfig::default();
        assert_eq!(cfg.port, 8091);
        assert!(validate_isolation(&cfg, false).is_err());
        assert!(validate_isolation(&cfg, true).is_ok());
        cfg.port = 18091;
        assert!(validate_isolation(&cfg, false).is_ok());
        assert!(validate_isolation(&cfg, true).is_ok());
        cfg.bind = "0.0.0.0".into();
        assert!(validate_isolation(&cfg, true).is_err());
        assert!(validate_isolation(&cfg, false).is_err());
        cfg.bind = "127.0.0.2".into();
        assert!(validate_isolation(&cfg, false).is_ok());
        assert!(validate_isolation(&cfg, true).is_ok());
    }

    #[test]
    fn cli_submodes_are_mutually_exclusive_and_validate_cleanly() {
        assert!(args(&["--check"]).is_ok());
        assert!(args(&["--check", "--env", "-", "--env-only", "--json"]).is_ok());
        assert!(args(&["--check", "--env-file", "/tmp/x.env", "--network", "/tmp/n.json"]).is_ok());
        assert!(args(&["--eval-policy"]).is_ok());
        assert!(args(&["--eval-fleet"]).is_ok());
        for bad in [
            vec!["--check", "--production"],
            vec!["--check", "--experimental"],
            vec!["--check", "--eval-policy"],
            vec!["--eval-policy", "--eval-fleet"],
            vec!["--production", "--json"],
            vec!["--production", "--env-only"],
            vec!["--check", "--port", "8091"],
            vec!["--check", "--bind", "127.0.0.1"],
            vec!["--eval-policy", "--env", "-"],
            vec!["--eval-fleet", "--network", "/tmp/n.json"],
        ] {
            assert!(args(&bad).is_err(), "expected CLI rejection for {bad:?}");
        }

        // Valid --check --json --env-only from stdin text.
        let parsed = args(&["--check", "--env", "-", "--env-only", "--json"]).unwrap();
        let (code, stdout, stderr) = run_check(
            &parsed,
            Some("POWERGATE_MODE=off\nUPSTREAM_BASE=http://127.0.0.1:8090/v1\n"),
        );
        assert_eq!(code, 0, "stderr={stderr}");
        assert!(stderr.is_empty());
        let data: Value = serde_json::from_str(&stdout).unwrap();
        assert_eq!(data["ok"], true);
        assert_eq!(data["mode"], "off");
        assert_eq!(data["port"], 8091);
        assert_eq!(data["default_channel"], "text");
        assert_eq!(data["upstream"], "http://127.0.0.1:8090/v1");
        assert_eq!(data["network_profile"]["mode"], "lan");

        // Invalid config fails closed with exit 1 and JSON problems list.
        let (bad_code, bad_stdout, _) = run_check(
            &parsed,
            Some("POWERGATE_PORT=free\nENERGY_ENDPOINT=http://127.0.0.1:9123/energy\n"),
        );
        assert_eq!(bad_code, 1);
        let bad_data: Value = serde_json::from_str(&bad_stdout).unwrap();
        assert_eq!(bad_data["ok"], false);
        assert!(bad_data["problems"][0]
            .as_str()
            .unwrap()
            .contains("POWERGATE_PORT must be a number"));

        // Human summary mode.
        let human_args = args(&["--check", "--env", "-", "--env-only"]).unwrap();
        let (h_code, h_out, _) = run_check(&human_args, Some("POWERGATE_MODE=off\n"));
        assert_eq!(h_code, 0);
        assert!(h_out.contains("powergate config ok"));
        assert!(h_out.contains("127.0.0.1:8091"));
    }

    #[test]
    fn eval_policy_and_eval_fleet_rows_return_exact_contract() {
        let row = eval_policy_row(&json!({
            "payload": {"pv_w": 1000, "load_w": 100, "battery_soc": 50, "extra_key": 1},
            "job_class": "interactive",
        }));
        assert_eq!(row["ok"], true);
        assert_eq!(row["surplus_w"], 800.0);
        assert_eq!(row["decision"]["allowed"], true);
        assert_eq!(row["decision"]["tier"], "large");
        assert_eq!(row["rank"], json!([2, 0, 1, 1]));
        assert_eq!(row["warnings"], json!(["unused keys: extra_key"]));

        let stale = eval_policy_row(&json!({
            "signals": {"pv_w": 2000.0, "load_w": 100.0, "battery_soc": 80.0},
            "stale": true,
        }));
        assert_eq!(stale["ok"], true);
        assert_eq!(stale["rank"], json!([0, 0, 0, 0]));
        assert_eq!(stale["decision"]["reason"], "stale power signal");

        let fleet_out = eval_fleet_row(&json!({
            "request": {"isImage": false, "metered": true, "single": false, "availableW": 200, "reservedW": 0, "anyActive": false, "ordered": true},
            "workers": [
                {"id": 0, "hostGroup": 0, "capabilityOk": true, "online": true, "activeSlots": 0, "maxSlots": 2, "drawW": 80, "additionalW": 80, "onDemand": false, "backendRunning": true, "hostImageBusy": false, "hostVoiceYield": false, "hostAnyBusy": false, "qualityRank": 0, "latencyBucket": 0},
                {"id": 1, "hostGroup": 1, "capabilityOk": true, "online": true, "activeSlots": 0, "maxSlots": 1, "drawW": 100, "additionalW": 100, "onDemand": true, "backendRunning": false, "hostImageBusy": false, "hostVoiceYield": false, "hostAnyBusy": false, "qualityRank": 1, "latencyBucket": 1},
            ],
            "maxCap": 8,
            "includeOnDemand": false,
        }))
        .unwrap();
        assert_eq!(fleet_out, json!({"selected": 0, "autoWorkers": 2}));
    }

    #[tokio::test]
    async fn power_in_mode_off_uses_the_development_signal_and_real_policy() {
        let cfg = config::config_from_pairs(&[("POWERGATE_MODE".into(), "off".into())]).unwrap();
        let state = state(cfg);
        let body = power_payload(&state, "interactive").await;
        assert_eq!(body["source"], "development");
        assert_eq!(body["signals"]["pv_w"], 10_000.0);
        assert_eq!(body["signals"]["load_w"], 0.0);
        assert_eq!(body["decision"]["allowed"], true);
        assert_eq!(body["decision"]["tier"], "large");
        assert_eq!(body["age_s"], 0.0);
        assert_eq!(body["error"], "");
        assert_eq!(body["production_ready"], false);
    }

    #[tokio::test]
    async fn production_mode_reports_ready_and_experimental_does_not() {
        let cfg = config::config_from_pairs(&[("POWERGATE_MODE".into(), "off".into())]).unwrap();
        let mut data = state(cfg);
        let experimental = power_payload(&data, "interactive").await;
        assert_eq!(experimental["production_ready"], false);
        data.production = true;
        let production = power_payload(&data, "interactive").await;
        assert_eq!(production["production_ready"], true);
    }

    #[tokio::test]
    async fn stale_signal_fails_closed_on_power() {
        let cfg = config::config_from_pairs(&[(
            "ENERGY_ENDPOINT".into(),
            "http://127.0.0.1:1/energy".into(),
        )])
        .unwrap();
        let state = state(cfg);
        let body = power_payload(&state, "interactive").await;
        assert_eq!(body["source"], "unknown");
        assert_eq!(body["decision"]["allowed"], false);
        assert_eq!(body["decision"]["reason"], "stale power signal");
        assert_eq!(body["next_window_s"], Value::Null);
    }

    #[test]
    fn telemetry_bridge_parses_the_canonical_plant_fields() {
        let signals = signals_from(&json!({"pv_w": 600.0, "load_w": 100.0})).unwrap();
        assert_eq!(signals.pv_w, 600.0);
    }

    fn voice_config(extra: &[(&str, &str)]) -> GateConfig {
        let channels = r#"{"text":{"base":"http://127.0.0.1:1/v1","capability":"text"},"voice":{"base":"http://127.0.0.1:2","capability":"voice","session_base":"http://127.0.0.1:1/v1","draw_w":20}}"#;
        let mut pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels.to_string()),
            ("MODEL_SMALL".to_string(), "text:small".to_string()),
            ("MODEL_LARGE".to_string(), "text:large".to_string()),
            ("VOICE_ALIAS".to_string(), "voice:chain".to_string()),
        ];
        for (key, value) in extra {
            pairs.push((key.to_string(), value.to_string()));
        }
        config::config_from_pairs(&pairs).unwrap()
    }

    #[actix_web::test]
    async fn voice_session_http_lifecycle_grants_renews_and_releases() {
        use actix_web::{http::header, test};
        let data = web::Data::new(state(voice_config(&[])));
        let app = test::init_service(App::new().app_data(data.clone()).configure(configure)).await;

        let start = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session")
                .insert_header(("X-Request-ID", "voice-test"))
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"capability":"voice"}"#)
                .to_request(),
        )
        .await;
        assert_eq!(start.status().as_u16(), 200);
        assert_eq!(
            start.headers().get("X-Fluxibri-Request").unwrap(),
            "voice-test"
        );
        let body: Value = test::read_body_json(start).await;
        assert_eq!(body["ok"], true);
        assert_eq!(body["capability"], "voice");
        assert_eq!(body["model"], "chain");
        assert_eq!(body["base_url"], "http://127.0.0.1:2");
        assert_eq!(body["session_base"], "http://127.0.0.1:1/v1");
        assert_eq!(body["tts_tier"], "standard");
        let seconds = body["seconds_left"].as_i64().unwrap();
        assert!((595..=600).contains(&seconds), "seconds_left was {seconds}");
        let grant = body["grant_id"].as_str().unwrap().to_string();

        let status = test::call_service(
            &app,
            test::TestRequest::get()
                .uri(&format!("/v1/session/{grant}"))
                .to_request(),
        )
        .await;
        assert_eq!(status.status().as_u16(), 200);
        let body: Value = test::read_body_json(status).await;
        assert_eq!(body["alive"], true);
        assert_eq!(body["model"], "chain");

        let second = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session")
                .set_payload(r#"{"capability":"voice"}"#)
                .to_request(),
        )
        .await;
        assert_eq!(second.status().as_u16(), 429);
        assert_eq!(second.headers().get(header::RETRY_AFTER).unwrap(), "30");
        let body: Value = test::read_body_json(second).await;
        assert_eq!(
            body["error"]["message"],
            "one voice session at a time; end the other first"
        );

        let power =
            test::call_service(&app, test::TestRequest::get().uri("/power").to_request()).await;
        let power: Value = test::read_body_json(power).await;
        assert_eq!(power["voice"]["busy"], true);
        assert_eq!(power["voice"]["allowed"], true);

        let renew = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session/renew")
                .set_payload(json!({"grant_id": grant}).to_string())
                .to_request(),
        )
        .await;
        assert_eq!(renew.status().as_u16(), 200);
        let body: Value = test::read_body_json(renew).await;
        assert_eq!(body["ok"], true);
        assert_eq!(body["tts_tier"], "standard");

        let end = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session/end")
                .set_payload(json!({"grant_id": grant}).to_string())
                .to_request(),
        )
        .await;
        assert_eq!(end.status().as_u16(), 200);
        let body: Value = test::read_body_json(end).await;
        assert_eq!(body["released"], true);

        let status = test::call_service(
            &app,
            test::TestRequest::get()
                .uri(&format!("/v1/session/{grant}"))
                .to_request(),
        )
        .await;
        assert_eq!(status.status().as_u16(), 410);
        let body: Value = test::read_body_json(status).await;
        assert_eq!(body["error"]["type"], "grant");
    }

    #[actix_web::test]
    async fn voice_session_rejects_bad_requests_and_stale_power() {
        use actix_web::test;
        let data = web::Data::new(state(voice_config(&[])));
        let app = test::init_service(App::new().app_data(data).configure(configure)).await;
        for (payload, message) in [
            (
                r#"{"capability":"text"}"#,
                "only voice needs a session; text is gated per request",
            ),
            (
                r#"{"capability":"voice","adaptive_tts":"yes"}"#,
                "adaptive_tts must be a boolean",
            ),
        ] {
            let response = test::call_service(
                &app,
                test::TestRequest::post()
                    .uri("/v1/session")
                    .set_payload(payload)
                    .to_request(),
            )
            .await;
            assert_eq!(response.status().as_u16(), 400);
            let body: Value = test::read_body_json(response).await;
            assert_eq!(body["error"]["message"], message);
        }

        let stale = voice_config(&[
            ("POWERGATE_MODE", "on"),
            ("ENERGY_ENDPOINT", "http://127.0.0.1:1/energy"),
        ]);
        let data = web::Data::new(state(stale));
        let app = test::init_service(App::new().app_data(data).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/session")
                .set_payload(r#"{"capability":"voice"}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 503);
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Code").unwrap(),
            "stale_signal"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "power"
        );
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["error"]["code"], "stale_signal");
        assert_eq!(body["power"]["reason"], "stale power signal");
        assert_eq!(body["power"]["allowed"], false);
    }

    #[derive(Clone, Debug)]
    struct Captured {
        method: String,
        path: String,
        headers: HashMap<String, String>,
        body: Vec<u8>,
    }

    struct StubReply {
        status: u16,
        headers: Vec<(String, String)>,
        body: Vec<u8>,
    }

    struct StubServer {
        base: String,
        requests: Arc<Mutex<Vec<Captured>>>,
        stop: Arc<AtomicBool>,
        handle: Option<thread::JoinHandle<()>>,
    }

    impl StubServer {
        fn start<F>(handler: F) -> Self
        where
            F: Fn(&Captured) -> StubReply + Send + Sync + 'static,
        {
            use std::net::TcpListener;
            use std::sync::atomic::Ordering as AtomicOrdering;
            use std::thread;

            let listener = TcpListener::bind("127.0.0.1:0").unwrap();
            listener.set_nonblocking(true).unwrap();
            let address = listener.local_addr().unwrap();
            let requests = Arc::new(Mutex::new(Vec::new()));
            let stop = Arc::new(AtomicBool::new(false));
            let handler = Arc::new(handler);
            let thread_requests = requests.clone();
            let thread_stop = stop.clone();
            let handle = thread::spawn(move || {
                while !thread_stop.load(AtomicOrdering::Relaxed) {
                    match listener.accept() {
                        Ok((stream, _)) => {
                            let handler = handler.clone();
                            let requests = thread_requests.clone();
                            thread::spawn(move || {
                                handle_stub_connection(stream, handler, requests);
                            });
                        }
                        Err(error) if error.kind() == std::io::ErrorKind::WouldBlock => {
                            thread::sleep(Duration::from_millis(5));
                        }
                        Err(_) => break,
                    }
                }
            });
            StubServer {
                base: format!("http://127.0.0.1:{}", address.port()),
                requests,
                stop,
                handle: Some(handle),
            }
        }

        fn url(&self) -> String {
            self.base.clone()
        }

        fn requests(&self) -> Vec<Captured> {
            self.requests.lock().unwrap().clone()
        }
    }

    impl Drop for StubServer {
        fn drop(&mut self) {
            use std::sync::atomic::Ordering as AtomicOrdering;
            self.stop.store(true, AtomicOrdering::Relaxed);
            if let Some(handle) = self.handle.take() {
                let _ = handle.join();
            }
        }
    }

    fn handle_stub_connection<F>(
        mut stream: std::net::TcpStream,
        handler: Arc<F>,
        requests: Arc<Mutex<Vec<Captured>>>,
    ) where
        F: Fn(&Captured) -> StubReply + Send + Sync + 'static,
    {
        use std::io::{Read, Write};

        // On Unix an accepted socket inherits O_NONBLOCK from the listener;
        // reset it so the stub handler waits for the request deterministically.
        let _ = stream.set_nonblocking(false);
        let _ = stream.set_read_timeout(Some(Duration::from_secs(5)));
        let mut raw = Vec::new();
        let mut buffer = [0u8; 4096];
        let header_end = loop {
            match stream.read(&mut buffer) {
                Ok(0) => return,
                Ok(count) => {
                    raw.extend_from_slice(&buffer[..count]);
                    if let Some(position) = raw.windows(4).position(|window| window == b"\r\n\r\n") {
                        break position + 4;
                    }
                }
                Err(_) => return,
            }
        };
        let head = String::from_utf8_lossy(&raw[..header_end]).to_string();
        let mut lines = head.split("\r\n");
        let request_line = match lines.next() {
            Some(line) => line,
            None => return,
        };
        let mut parts = request_line.split_whitespace();
        let method = parts.next().unwrap_or("").to_string();
        let path = parts.next().unwrap_or("").to_string();
        let mut headers = HashMap::new();
        let mut content_length = 0usize;
        for line in lines {
            if let Some((key, value)) = line.split_once(':') {
                let key = key.trim().to_ascii_lowercase();
                let value = value.trim().to_string();
                if key == "content-length" {
                    content_length = value.parse().unwrap_or(0);
                }
                headers.insert(key, value);
            }
        }
        let body_start = header_end;
        while raw.len() < body_start + content_length {
            match stream.read(&mut buffer) {
                Ok(0) => break,
                Ok(count) => raw.extend_from_slice(&buffer[..count]),
                Err(_) => break,
            }
        }
        let body = if raw.len() >= body_start + content_length {
            raw[body_start..body_start + content_length].to_vec()
        } else {
            raw[body_start..].to_vec()
        };
        let captured = Captured {
            method,
            path,
            headers,
            body,
        };
        requests.lock().unwrap().push(captured.clone());
        let reply = handler(&captured);
        let reason = match reply.status {
            200 => "OK",
            400 => "Bad Request",
            429 => "Too Many Requests",
            500 => "Internal Server Error",
            502 => "Bad Gateway",
            503 => "Service Unavailable",
            _ => "OK",
        };
        let mut head = format!(
            "HTTP/1.1 {} {}\r\nContent-Length: {}\r\nConnection: close\r\n",
            reply.status,
            reason,
            reply.body.len()
        );
        for (key, value) in &reply.headers {
            head.push_str(&format!("{}: {}\r\n", key, value));
        }
        head.push_str("\r\n");
        let _ = stream.write_all(head.as_bytes());
        let _ = stream.write_all(&reply.body);
        let _ = stream.flush();
    }

    fn json_reply(status: u16, body: Value) -> StubReply {
        StubReply {
            status,
            headers: vec![("Content-Type".into(), "application/json".into())],
            body: serde_json::to_vec(&body).unwrap(),
        }
    }

    fn proxy_config(extra: &[(&str, &str)], channel_base: &str) -> GateConfig {
        let channels = json!({
            "text": {
                "base": channel_base,
                "capability": "text",
                "draw_w": 20,
                "max_inflight": 1,
                "models": ["tiny"],
            }
        });
        let mut pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels.to_string()),
            ("MODEL_SMALL".to_string(), "text:tiny".to_string()),
            ("MODEL_LARGE".to_string(), "text:tiny".to_string()),
        ];
        for (key, value) in extra {
            pairs.push((key.to_string(), value.to_string()));
        }
        config::config_from_pairs(&pairs).unwrap()
    }

    #[actix_web::test]
    async fn inference_proxy_rewrites_headers_body_and_releases_the_slot() {
        use actix_web::test;
        let stub = StubServer::start(|_| StubReply {
            status: 200,
            headers: vec![
                ("Content-Type".into(), "application/json".into()),
                ("X-Fluxibri-Request".into(), "spoofed".into()),
            ],
            body: br#"{"ok":true}"#.to_vec(),
        });
        let stub_url = stub.url();
        let channels = json!({
            "text": {
                "base": stub_url + "/v1",
                "capability": "text",
                "draw_w": 20,
                "max_inflight": 1,
                "models": ["tiny"],
                "params": {"temperature": 0.25},
                "headers": {"Authorization": "Bearer configured"},
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let request = test::TestRequest::post()
            .uri("/v1/chat/completions")
            .insert_header(("Content-Type", "application/json"))
            .insert_header(("X-Request-ID", "proxy-1"))
            .set_payload(r#"{"model":"tiny","max_tokens":9000,"messages":[{"role":"user","content":"hi"}]}"#)
            .to_request();
        let response = test::call_service(&app, request).await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(response.headers().get("X-Power-Tier").unwrap(), "large");
        assert_eq!(response.headers().get("X-Power-Model").unwrap(), "tiny");
        assert_eq!(response.headers().get("X-Power-Job-Class").unwrap(), "interactive");
        assert_eq!(response.headers().get("X-Power-Tokens").unwrap(), "8192");
        assert_eq!(response.headers().get("X-Fluxibri-Channel").unwrap(), "text");
        assert_eq!(response.headers().get("X-Fluxibri-Request").unwrap(), "proxy-1");
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["ok"], true);

        let sent = stub.requests();
        assert_eq!(sent.len(), 1);
        assert_eq!(sent[0].path, "/v1/chat/completions");
        assert_eq!(sent[0].headers["authorization"], "Bearer configured");
        assert_eq!(sent[0].headers["x-request-id"], "proxy-1");
        assert_eq!(sent[0].headers["x-fluxibri-request"], "proxy-1");
        let forwarded: Value = serde_json::from_slice(&sent[0].body).unwrap();
        assert_eq!(forwarded["model"], "tiny");
        assert_eq!(forwarded["max_tokens"], 8192);
        assert_eq!(forwarded["temperature"], 0.25);

        let caller_request = test::TestRequest::post()
            .uri("/v1/chat/completions")
            .insert_header(("Content-Type", "application/json"))
            .insert_header(("Authorization", "Bearer caller"))
            .set_payload(r#"{"model":"tiny","messages":[{"role":"user","content":"hi"}]}"#)
            .to_request();
        let response = test::call_service(&app, caller_request).await;
        assert_eq!(response.status().as_u16(), 200);
        let sent = stub.requests();
        assert_eq!(sent.len(), 2);
        assert_eq!(sent[1].headers["authorization"], "Bearer caller");

        let channels = test::call_service(
            &app,
            test::TestRequest::get().uri("/channels").to_request(),
        )
        .await;
        let inventory: Value = test::read_body_json(channels).await;
        let channel = &inventory["channels"][0];
        assert_eq!(channel["inflight"], 0);
        assert_eq!(channel["last_outcome"], "complete");
        assert_eq!(channel["last_status"], 200);
        assert!(channel["latency_ms"].as_f64().is_some());
        assert_eq!(channel["energy"]["requests"], 2);
        assert_eq!(channel["models"], json!(["tiny"]));
        assert!(inventory["aliases"].as_array().unwrap().contains(&json!("swarm")));
        assert_eq!(inventory["swarm"]["nodes"], 1);
        assert_eq!(inventory["swarm"]["members"], json!(["text:tiny"]));
    }

    #[actix_web::test]
    async fn inference_proxy_refuses_a_stale_signal_without_calling_upstream() {
        use actix_web::test;
        let stub = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let stub_url = stub.url();
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "on".into()),
            ("ENERGY_ENDPOINT".into(), "http://127.0.0.1:1/energy".into()),
            ("ENERGY_TIMEOUT".into(), "0.1".into()),
            ("CHANNELS_JSON".into(), json!({
                "text": {"base": stub_url + "/v1", "capability": "text", "draw_w": 20,
                         "models": ["tiny"]}
            }).to_string()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"tiny","messages":[{"role":"user","content":"hi"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 503);
        assert_eq!(response.headers().get("X-Fluxibri-Error-Type").unwrap(), "power");
        assert_eq!(response.headers().get("X-Fluxibri-Error-Code").unwrap(), "stale_signal");
        assert!(response.headers().get("Retry-After").is_some());
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["error"]["code"], "stale_signal");
        assert_eq!(body["power"]["allowed"], false);
        assert!(stub.requests().is_empty());
    }

    #[actix_web::test]
    async fn inference_proxy_reports_capacity_when_the_only_slot_is_busy() {
        use actix_web::test;
        let stub = StubServer::start(|_| {
            std::thread::sleep(Duration::from_millis(250));
            json_reply(200, json!({"choices": [{"message": {"content": "pong"}}]}))
        });
        let stub_url = stub.url();
        let cfg = proxy_config(&[], &(stub_url + "/v1"));
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let request = || {
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"tiny","messages":[{"role":"user","content":"hi"}]}"#)
                .to_request()
        };
        let (first, second) = tokio::join!(
            test::call_service(&app, request()),
            test::call_service(&app, request())
        );
        let statuses = [first.status().as_u16(), second.status().as_u16()];
        let mut sorted = statuses;
        sorted.sort();
        assert_eq!(sorted, [200, 429]);
        let busy = if first.status().as_u16() == 429 { first } else { second };
        assert_eq!(busy.headers().get("Retry-After").unwrap(), "5");
        assert_eq!(busy.headers().get("X-Fluxibri-Error-Type").unwrap(), "capacity");
        let body: Value = test::read_body_json(busy).await;
        assert_eq!(body["error"]["type"], "capacity");
        assert_eq!(body["error"]["message"], "all eligible model slots are busy");
        assert_eq!(stub.requests().len(), 1);
    }

    #[actix_web::test]
    async fn inference_proxy_streams_sse_and_marks_truncation() {
        use actix_web::test;
        let sse_body = b"data: {\"choices\":[{\"delta\":{\"content\":\"mor\"}}]}\n\ndata: [DONE]\n\n".to_vec();
        let stub = StubServer::start(move |_| StubReply {
            status: 200,
            headers: vec![("Content-Type".into(), "text/event-stream".into())],
            body: sse_body.clone(),
        });
        let stub_url = stub.url();
        let cfg = proxy_config(&[], &(stub_url + "/v1"));
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"tiny","stream":true,"messages":[{"role":"user","content":"hi"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("Content-Type").unwrap(),
            "text/event-stream"
        );
        assert_eq!(response.headers().get("X-Fluxibri-Channel").unwrap(), "text");
        let body = test::read_body(response).await;
        assert!(String::from_utf8_lossy(&body).contains("data: [DONE]"));
        let channels = test::call_service(
            &app,
            test::TestRequest::get().uri("/channels").to_request(),
        )
        .await;
        let inventory: Value = test::read_body_json(channels).await;
        assert_eq!(inventory["channels"][0]["last_outcome"], "complete");

        let truncated = StubServer::start(|_| StubReply {
            status: 200,
            headers: vec![("Content-Type".into(), "text/event-stream".into())],
            body: b"data: {\"choices\":[]}\n\n".to_vec(),
        });
        let truncated_url = truncated.url();
        let cfg = proxy_config(&[], &(truncated_url + "/v1"));
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"tiny","stream":true,"messages":[{"role":"user","content":"hi"}]}"#)
                .to_request(),
        )
        .await;
        let body = test::read_body(response).await;
        let text = String::from_utf8_lossy(&body);
        assert!(text.contains("event: error"));
        assert!(text.contains("stream ended before its completion marker"));
        let channels = test::call_service(
            &app,
            test::TestRequest::get().uri("/channels").to_request(),
        )
        .await;
        let inventory: Value = test::read_body_json(channels).await;
        assert_eq!(inventory["channels"][0]["last_outcome"], "upstream_truncated");
        assert_eq!(inventory["channels"][0]["inflight"], 0);
    }

    #[actix_web::test]
    async fn inference_proxy_exposes_model_loading_without_opening_the_circuit() {
        use actix_web::test;
        let stub = StubServer::start(|_| StubReply {
            status: 503,
            headers: vec![
                ("Content-Type".into(), "application/json".into()),
                ("Retry-After".into(), "1".into()),
            ],
            body: br#"{"detail":{"code":"model_loading"}}"#.to_vec(),
        });
        let stub_url = stub.url();
        let cfg = proxy_config(&[], &(stub_url + "/v1"));
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"tiny","messages":[{"role":"user","content":"hi"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 503);
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Code").unwrap(),
            "model_loading"
        );
        assert_eq!(response.headers().get("Retry-After").unwrap(), "1");
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["detail"]["code"], "model_loading");
        let channels = test::call_service(
            &app,
            test::TestRequest::get().uri("/channels").to_request(),
        )
        .await;
        let inventory: Value = test::read_body_json(channels).await;
        assert_eq!(inventory["channels"][0]["last_outcome"], "model_loading");
        assert_eq!(inventory["channels"][0]["last_status"], 503);
        assert_eq!(inventory["channels"][0]["circuit_failures"], 0);
        assert_eq!(inventory["channels"][0]["circuit_open"], false);
    }

    #[actix_web::test]
    async fn get_models_is_forwarded_to_the_text_channel() {
        use actix_web::test;
        let stub = StubServer::start(|_| {
            json_reply(
                200,
                json!({"object": "list", "data": [{"id": "tiny", "object": "model"}]}),
            )
        });
        let stub_url = stub.url();
        let cfg = proxy_config(&[], &(stub_url + "/v1"));
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::get()
                .uri("/v1/models")
                .insert_header(("X-Request-ID", "models-1"))
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(response.headers().get("X-Fluxibri-Request").unwrap(), "models-1");
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["data"][0]["id"], "tiny");
        let sent = stub.requests();
        assert_eq!(sent.len(), 1);
        assert_eq!(sent[0].method, "GET");
        assert_eq!(sent[0].path, "/v1/models");
    }

    #[actix_web::test]
    async fn background_budget_refuses_after_the_ledger_is_spent() {
        use actix_web::test;
        let stub = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let stub_url = stub.url();
        let channels = json!({
            "text": {"base": stub_url + "/v1", "capability": "text",
                     "draw_w": 3600, "max_inflight": 1, "models": ["tiny"]},
        });
        let policy = json!({"background_energy_budget_wh": 0.000001});
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), policy.to_string()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let request = || {
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .insert_header(("X-Job-Class", "background"))
                .set_payload(r#"{"model":"tiny","messages":[{"role":"user","content":"hi"}]}"#)
                .to_request()
        };
        let first = test::call_service(&app, request()).await;
        assert_eq!(first.status().as_u16(), 200);
        assert!(first.headers().get("X-Power-Wh-Remaining").is_some());
        let second = test::call_service(&app, request()).await;
        assert_eq!(second.status().as_u16(), 503);
        assert!(second.headers().get("Retry-After").is_some());
        let body: Value = test::read_body_json(second).await;
        assert_eq!(body["error"]["type"], "power_budget");
        assert!(body["error"]["message"]
            .as_str()
            .unwrap()
            .contains("background energy budget spent for today"));
        assert_eq!(body["error"]["budget_wh"], 0.000001);
    }


    fn chat_policy_json() -> String {
        json!({
            "reserve_w": 0.0,
            "small_threshold_w": 100.0,
            "large_threshold_w": 400.0,
            "batch_threshold_w": 900.0,
            "small_max_tokens": 256,
            "large_max_tokens": 512,
            "batch_max_tokens": 1024,
        })
        .to_string()
    }

    fn context_stub(count_tokens: i64, first_delay_ms: u64) -> StubServer {
        let calls = Arc::new(Mutex::new(0usize));
        StubServer::start(move |request| {
            if request.path.ends_with("/input_tokens") {
                let mut count = calls.lock().unwrap();
                *count += 1;
                let delay = if *count == 1 { first_delay_ms } else { 0 };
                drop(count);
                if delay > 0 {
                    thread::sleep(Duration::from_millis(delay));
                }
                json_reply(200, json!({"input_tokens": count_tokens}))
            } else {
                json_reply(
                    200,
                    json!({"choices": [{"index": 0, "message": {"role": "assistant", "content": "pong"}}]}),
                )
            }
        })
    }

    #[actix_web::test]
    async fn context_count_fits_completion_to_remaining_window_room() {
        use actix_web::test;
        let stub = context_stub(600, 0);
        let channels = json!({
            "text": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 20,
                "max_inflight": 1,
                "models": ["tiny"],
                "context_window": 800,
                "context_counter": "chat",
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(response.headers().get("X-Fluxibri-Channel").unwrap(), "text");
        assert_eq!(response.headers().get("X-Power-Tokens").unwrap(), "200");
        let requests = stub.requests();
        assert_eq!(
            requests.iter().map(|r| r.path.as_str()).collect::<Vec<_>>(),
            vec![
                "/v1/chat/completions/input_tokens",
                "/v1/chat/completions/input_tokens",
                "/v1/chat/completions",
            ]
        );
        let first_count: Value = serde_json::from_slice(&requests[0].body).unwrap();
        let second_count: Value = serde_json::from_slice(&requests[1].body).unwrap();
        assert_eq!(first_count["max_tokens"], 1024);
        assert_eq!(second_count["max_tokens"], 200);
        let forwarded: Value = serde_json::from_slice(&requests[2].body).unwrap();
        assert_eq!(forwarded["model"], "tiny");
        assert_eq!(forwarded["max_tokens"], 200);
    }

    #[actix_web::test]
    async fn context_count_refuses_when_prompt_fills_the_window() {
        use actix_web::test;
        let stub = context_stub(800, 0);
        let channels = json!({
            "text": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 20,
                "max_inflight": 1,
                "models": ["tiny"],
                "context_window": 800,
                "context_counter": "chat",
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 413);
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "context_window"
        );
        let body: Value = test::read_body_json(response).await;
        assert_eq!(
            body["error"],
            json!({
                "type": "context_window",
                "message": "The prompt and answer allowance exceed the worker's context window.",
                "input_tokens": 800,
                "answer_tokens": 0,
                "context_window": 800,
            })
        );
        let requests = stub.requests();
        assert_eq!(
            requests.iter().map(|r| r.path.as_str()).collect::<Vec<_>>(),
            vec!["/v1/chat/completions/input_tokens"]
        );
    }

    #[actix_web::test]
    async fn context_overflow_recounts_on_an_eligible_peer() {
        use actix_web::test;
        let narrow = context_stub(600, 0);
        let wide = context_stub(610, 0);
        let channels = json!({
            "text": {
                "base": narrow.url() + "/v1",
                "capability": "text",
                "draw_w": 15,
                "max_inflight": 1,
                "models": ["tiny"],
                "context_window": 768,
                "context_counter": "responses",
            },
            "edge": {
                "base": wide.url() + "/v1",
                "capability": "text",
                "draw_w": 15,
                "max_inflight": 1,
                "models": ["peer"],
                "context_window": 1024,
                "context_counter": "chat",
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
            ("MODEL_POOLS_JSON".into(), r#"{"small":[{"model":"edge:peer","tools":[]}]}"#.into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"fluxibri-small","messages":[{"role":"user","content":"ping"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(response.headers().get("X-Fluxibri-Channel").unwrap(), "edge");
        let narrow_requests = narrow.requests();
        assert_eq!(
            narrow_requests.iter().map(|r| r.path.as_str()).collect::<Vec<_>>(),
            vec!["/v1/responses/input_tokens"]
        );
        let count_body: Value = serde_json::from_slice(&narrow_requests[0].body).unwrap();
        assert_eq!(count_body["model"], "tiny");
        assert!(count_body["input"].is_array());
        let wide_requests = wide.requests();
        assert_eq!(
            wide_requests.iter().map(|r| r.path.as_str()).collect::<Vec<_>>(),
            vec![
                "/v1/chat/completions/input_tokens",
                "/v1/chat/completions",
            ]
        );
        let forwarded: Value = serde_json::from_slice(&wide_requests[1].body).unwrap();
        assert_eq!(forwarded["max_tokens"], 256);
    }

    #[actix_web::test]
    async fn context_overflow_across_equal_windows_fits_on_the_counted_worker() {
        use actix_web::test;
        let primary = context_stub(7500, 0);
        let peer = context_stub(7400, 0);
        let channels = json!({
            "text": {
                "base": primary.url() + "/v1",
                "capability": "text",
                "draw_w": 15,
                "max_inflight": 1,
                "models": ["big-a"],
                "context_window": 8192,
                "context_counter": "chat",
            },
            "peer": {
                "base": peer.url() + "/v1",
                "capability": "text",
                "draw_w": 15,
                "max_inflight": 1,
                "models": ["big-b"],
                "context_window": 8192,
                "context_counter": "chat",
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "text:big-a".into()),
            ("MODEL_LARGE".into(), "text:big-a".into()),
            ("MODEL_POOLS_JSON".into(), r#"{"large":[{"model":"peer:big-b","tools":[]}]}"#.into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"agent","max_tokens":8192,"messages":[{"role":"user","content":"long synthesis"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(response.headers().get("X-Fluxibri-Channel").unwrap(), "text");
        assert_eq!(response.headers().get("X-Power-Tokens").unwrap(), "692");
        let primary_requests = primary.requests();
        assert_eq!(
            primary_requests.iter().map(|r| r.path.as_str()).collect::<Vec<_>>(),
            vec![
                "/v1/chat/completions/input_tokens",
                "/v1/chat/completions/input_tokens",
                "/v1/chat/completions",
            ]
        );
        let peer_requests = peer.requests();
        assert_eq!(
            peer_requests.iter().map(|r| r.path.as_str()).collect::<Vec<_>>(),
            vec!["/v1/chat/completions/input_tokens"]
        );
        let forwarded: Value = serde_json::from_slice(primary_requests[2].body.as_slice()).unwrap();
        assert_eq!(forwarded["max_tokens"], 692);
    }

    #[actix_web::test]
    async fn on_demand_context_timeout_reports_model_loading_and_recovers() {
        use actix_web::test;
        let stub = context_stub(100, 250);
        let channels = json!({
            "text": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 20,
                "max_inflight": 1,
                "models": ["tiny"],
                "context_window": 800,
                "context_counter": "chat",
                "on_demand": true,
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("POWERGATE_CONTEXT_COUNT_TIMEOUT_S".into(), "0.1".into()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let request = || {
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#)
                .to_request()
        };
        let response = test::call_service(&app, request()).await;
        assert_eq!(response.status().as_u16(), 503);
        assert_eq!(response.headers().get("Retry-After").unwrap(), "5");
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "model_loading"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Code").unwrap(),
            "model_loading"
        );
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["error"]["type"], "model_loading");
        assert_eq!(body["error"]["code"], "model_loading");
        assert_eq!(body["error"]["loading"], true);
        assert_eq!(body["error"]["retry_after_s"], 5);
        assert_eq!(body["error"]["channel"], "text");
        assert_eq!(body["error"]["timeout_s"], 0.1);
        let channels = test::call_service(
            &app,
            test::TestRequest::get().uri("/channels").to_request(),
        )
        .await;
        let inventory: Value = test::read_body_json(channels).await;
        assert_eq!(inventory["channels"][0]["last_outcome"], "model_loading");
        assert_eq!(inventory["channels"][0]["circuit_failures"], 0);
        assert_eq!(inventory["channels"][0]["circuit_open"], false);
        assert!(!stub
            .requests()
            .iter()
            .any(|entry| entry.path == "/v1/chat/completions"));

        thread::sleep(Duration::from_millis(300));
        let response = test::call_service(&app, request()).await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(response.headers().get("X-Fluxibri-Channel").unwrap(), "text");
        assert_eq!(response.headers().get("X-Power-Tokens").unwrap(), "700");
    }

    #[actix_web::test]
    async fn resident_context_count_timeout_reports_context_unavailable() {
        use actix_web::test;
        let stub = context_stub(100, 250);
        let channels = json!({
            "text": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 20,
                "max_inflight": 1,
                "models": ["tiny"],
                "context_window": 800,
                "context_counter": "chat",
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("POWERGATE_CONTEXT_COUNT_TIMEOUT_S".into(), "0.1".into()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 503);
        assert_eq!(response.headers().get("Retry-After").unwrap(), "5");
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "context_unavailable"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Code").unwrap(),
            "context_unavailable"
        );
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["error"]["type"], "context_unavailable");
        assert_eq!(body["error"]["code"], "context_unavailable");
        assert_eq!(body["error"]["channel"], "text");
        assert!(stub
            .requests()
            .iter()
            .all(|entry| entry.path.ends_with("/input_tokens")));
    }


    #[actix_web::test]
    async fn healthz_channels_network_and_image_get_match_gate_shapes() {
        use actix_web::test;
        let stub = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let stub_url = stub.url();
        let cfg = proxy_config(&[], &(stub_url + "/v1"));
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let health = test::call_service(
            &app,
            test::TestRequest::get().uri("/healthz").to_request(),
        )
        .await;
        assert_eq!(health.status().as_u16(), 200);
        assert!(health
            .headers()
            .get("X-Fluxibri-Request")
            .unwrap()
            .to_str()
            .unwrap()
            .starts_with("r_"));
        let channels = test::call_service(
            &app,
            test::TestRequest::get().uri("/channels").to_request(),
        )
        .await;
        assert_eq!(channels.status().as_u16(), 200);
        assert!(channels.headers().get("X-Fluxibri-Request").is_some());
        let network = test::call_service(
            &app,
            test::TestRequest::get()
                .uri("/network")
                .insert_header(("X-Request-ID", "net-1"))
                .to_request(),
        )
        .await;
        assert_eq!(network.status().as_u16(), 200);
        assert_eq!(network.headers().get("X-Fluxibri-Request").unwrap(), "net-1");
        let network_body: Value = test::read_body_json(network).await;
        assert_eq!(network_body["mode"], "lan");
        assert!(network_body["revision"].is_string());
        let image_get = test::call_service(
            &app,
            test::TestRequest::get()
                .uri("/v1/images/generations")
                .to_request(),
        )
        .await;
        assert_eq!(image_get.status().as_u16(), 405);
        let body: Value = test::read_body_json(image_get).await;
        assert_eq!(body["error"]["type"], "bad_request");
        assert_eq!(body["error"]["message"], "use POST");
    }

    #[actix_web::test]
    async fn pool_fails_over_on_pre_stream_upstream_502() {
        use actix_web::test;
        let broken = StubServer::start(|_| {
            json_reply(
                502,
                json!({"error": {"type": "upstream", "message": "on-demand backend failed to start: backend exited with status signal"}}),
            )
        });
        let sse_body =
            b"data: {\"choices\":[{\"delta\":{\"content\":\"recovered\"}}]}\n\ndata: [DONE]\n\n"
                .to_vec();
        let healthy = StubServer::start(move |_| StubReply {
            status: 200,
            headers: vec![("Content-Type".into(), "text/event-stream".into())],
            body: sse_body.clone(),
        });
        let channels = json!({
            "broken": {
                "base": broken.url() + "/v1",
                "capability": "text",
                "draw_w": 8,
                "max_inflight": 1,
                "models": ["npu-9b"],
            },
            "text": {
                "base": healthy.url() + "/v1",
                "capability": "text",
                "draw_w": 25,
                "max_inflight": 1,
                "models": ["mac-12b"],
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "broken:npu-9b".into()),
            ("MODEL_LARGE".into(), "broken:npu-9b".into()),
            (
                "MODEL_POOLS_JSON".into(),
                r#"{"large":[{"model":"text:mac-12b"}]}"#.into(),
            ),
        ])
        .unwrap();
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    r#"{"model":"agent","stream":true,"messages":[{"role":"user","content":"write dossier"}]}"#,
                )
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("X-Fluxibri-Channel").unwrap(),
            "text"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Failover-Count").unwrap(),
            "1"
        );
        let body = test::read_body(response).await;
        assert!(String::from_utf8_lossy(&body).contains("recovered"));
        assert_eq!(broken.requests().len(), 1);
        assert_eq!(healthy.requests().len(), 1);
    }

    #[actix_web::test]
    async fn image_blocked_by_active_voice_lease_reports_voice_lease_blocker() {
        use actix_web::test;
        let stub = StubServer::start(|_| json_reply(200, json!({"data": []})));
        let channels = json!({
            "voice": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 20,
                "max_inflight": 1,
                "models": ["chain"],
                "host_group": "local",
            },
            "image": {
                "base": stub.url() + "/v1",
                "capability": "image",
                "draw_w": 35,
                "max_inflight": 1,
                "models": ["flux2-klein-4b"],
                "host_group": "local",
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "voice:chain".into()),
            ("MODEL_LARGE".into(), "voice:chain".into()),
            ("MODEL_IMAGE".into(), "image:flux2-klein-4b".into()),
        ])
        .unwrap();
        let app_state = web::Data::new(state(cfg));
        let (grant, denied) = app_state.reservations.start_voice(
            "chain",
            300,
            &app_state.config.policy,
            None,
            "local",
            false,
            "",
        );
        assert!(grant.is_some() && denied.is_none());
        let app = test::init_service(App::new().app_data(app_state).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/images/generations")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"image:flux2-klein-4b","prompt":"bird"}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 429);
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "capacity"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Blocker").unwrap(),
            "voice_lease"
        );
        let body: Value = test::read_body_json(response).await;
        assert_eq!(
            body["error"]["message"],
            "local host is reserved by an active voice session"
        );
        assert_eq!(stub.requests().len(), 0);
    }

    #[actix_web::test]
    async fn pool_fails_over_on_upstream_model_loading() {
        use actix_web::test;
        let loading = StubServer::start(|_| {
            json_reply(
                503,
                json!({"error": {"code": "model_loading", "message": "loading model"}}),
            )
        });
        let warm = StubServer::start(|_| {
            json_reply(
                200,
                json!({
                    "id": "cmpl-warm",
                    "object": "chat.completion",
                    "choices": [{"index": 0, "message": {"role": "assistant", "content": "ok"}}]
                }),
            )
        });
        let channels = json!({
            "cold": {"base": loading.url() + "/v1", "capability": "text", "draw_w": 10.0, "max_inflight": 1, "models": ["m1"]},
            "text": {"base": warm.url() + "/v1", "capability": "text", "draw_w": 20.0, "max_inflight": 1, "models": ["m2"]},
        });
        let pools = json!({"aliases": {"swarm": [{"model": "cold:m1"}, {"model": "text:m2"}]}});
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "cold:m1".into()),
            ("MODEL_LARGE".into(), "text:m2".into()),
            ("MODEL_POOLS_JSON".into(), pools.to_string()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(r#"{"model":"swarm","messages":[{"role":"user","content":"hi"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("X-Fluxibri-Failover-Count").unwrap(),
            "1"
        );
        assert_eq!(loading.requests().len(), 1);
        assert_eq!(warm.requests().len(), 1);
    }

    #[actix_web::test]
    async fn get_models_augments_aliases_and_channel_models() {
        use actix_web::test;
        let stub = StubServer::start(|_| {
            json_reply(
                200,
                json!({"object": "list", "data": [{"id": "tiny", "object": "model"}]}),
            )
        });
        let channels = json!({
            "text": {"base": stub.url() + "/v1", "capability": "text", "draw_w": 10.0, "max_inflight": 1, "models": ["tiny"]},
            "rocm": {"base": "http://127.0.0.1:19999/v1", "capability": "text", "draw_w": 250.0, "max_inflight": 2, "models": ["qwen3.5-9b-unimerge"]},
        });
        let pools = json!({"aliases": {"fleet": [{"model": "rocm:qwen3.5-9b-unimerge"}]}});
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "rocm:qwen3.5-9b-unimerge".into()),
            ("MODEL_POOLS_JSON".into(), pools.to_string()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::get().uri("/v1/models").to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        let body: Value = test::read_body_json(response).await;
        let ids: Vec<&str> = body["data"]
            .as_array()
            .unwrap()
            .iter()
            .filter_map(|item| item["id"].as_str())
            .collect();
        assert_eq!(ids[0], "tiny");
        assert!(ids.contains(&"fleet"));
        assert!(ids.contains(&"swarm"));
        assert!(ids.contains(&"rocm:qwen3.5-9b-unimerge"));
        assert!(ids.contains(&"text:tiny"));
    }

    #[actix_web::test]
    async fn get_models_preserves_malformed_and_non_200_responses() {
        use actix_web::test;
        let reply_state = Arc::new(Mutex::new((
            200u16,
            "application/json".to_string(),
            br#"{"object":"list","data":[{"id":"tiny","object":"model"}]}"#.to_vec(),
        )));
        let shared = reply_state.clone();
        let stub = StubServer::start(move |_| {
            let (status, ctype, body) = shared.lock().unwrap().clone();
            StubReply {
                status,
                headers: vec![("Content-Type".into(), ctype)],
                body,
            }
        });
        let channels = json!({
            "text": {"base": stub.url() + "/v1", "capability": "text", "draw_w": 15.0, "max_inflight": 1, "models": ["tiny"]},
            "vision": {"base": "http://127.0.0.1:18092/v1", "capability": "vision", "draw_w": 25.0, "max_inflight": 1, "models": ["vl-4b"]},
            "image": {"base": "http://127.0.0.1:18094/v1", "capability": "image", "draw_w": 45.0, "max_inflight": 1, "models": ["flux"]},
            "voice": {"base": "http://192.0.2.14:8085", "capability": "voice", "draw_w": 8.0, "session_base": "http://192.0.2.14:8085", "models": ["chain"]},
            "mesh": {"base": "http://127.0.0.1:18097/v1", "capability": "model3d", "draw_w": 45.0, "max_inflight": 1, "models": ["mesh-v1"]},
        });
        let pools = json!({"aliases": {"fleet": [{"model": "text:tiny"}], "alpha": [{"model": "text:tiny"}]}});
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
            ("MODEL_VISION".into(), "vision:vl-4b".into()),
            ("VOICE_ALIAS".into(), "voice:chain".into()),
            ("MODEL_POOLS_JSON".into(), pools.to_string()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;

        for uri in ["/v1/models", "/v1/models?verbose=1"] {
            let response = test::call_service(&app, test::TestRequest::get().uri(uri).to_request()).await;
            assert_eq!(response.status().as_u16(), 200);
            let body: Value = test::read_body_json(response).await;
            let ids: Vec<&str> = body["data"]
                .as_array()
                .unwrap()
                .iter()
                .filter_map(|item| item["id"].as_str())
                .collect();
            assert_eq!(
                ids,
                vec!["tiny", "alpha", "fleet", "swarm", "text:tiny", "vision:vl-4b"]
            );
        }

        for (ctype, raw) in [
            ("text/html", b"<html>bad gateway page</html>".to_vec()),
            ("application/octet-stream", vec![0xff, 0xfe, 0x00]),
            ("application/json", br#"{"object":"list"}"#.to_vec()),
        ] {
            *reply_state.lock().unwrap() = (200, ctype.into(), raw.clone());
            let response = test::call_service(
                &app,
                test::TestRequest::get().uri("/v1/models").to_request(),
            )
            .await;
            assert_eq!(response.status().as_u16(), 200);
            assert_eq!(test::read_body(response).await.as_ref(), raw.as_slice());
        }

        *reply_state.lock().unwrap() = (
            500,
            "application/json".into(),
            br#"{"object":"list","data":[]}"#.to_vec(),
        );
        let response = test::call_service(
            &app,
            test::TestRequest::get().uri("/v1/models").to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 500);
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body, json!({"object": "list", "data": []}));
    }

    #[actix_web::test]
    async fn responses_context_count_forwards_reasoning_budget_tokens() {
        use actix_web::test;
        let stub = context_stub(120, 0);
        let channels = json!({
            "text": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 20.0,
                "max_inflight": 1,
                "models": ["ling-3.0-tiny"],
                "context_window": 1024,
                "context_counter": "responses",
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "text:ling-3.0-tiny".into()),
            ("MODEL_LARGE".into(), "text:ling-3.0-tiny".into()),
        ])
        .unwrap();
        let app = test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure)).await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    json!({
                        "model": "text:ling-3.0-tiny",
                        "messages": [{"role": "user", "content": "ping"}],
                        "chat_template_kwargs": {"enable_thinking": false},
                        "enable_thinking": false,
                        "reasoning_budget_tokens": 0,
                    })
                    .to_string(),
                )
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        let sent = stub.requests();
        let count_req = sent
            .iter()
            .find(|req| req.path == "/v1/responses/input_tokens")
            .expect("expected responses input_tokens request");
        let count_body: Value = serde_json::from_slice(&count_req.body).unwrap();
        assert_eq!(count_body["reasoning_budget_tokens"], 0);
        assert_eq!(count_body["enable_thinking"], false);
        assert_eq!(count_body["chat_template_kwargs"], json!({"enable_thinking": false}));
    }

    #[test]
    fn augment_models_list_golden_contract() {
        let channels = json!({
            "text": {"base": "http://127.0.0.1:8090/v1", "capability": "text", "draw_w": 20.0, "max_inflight": 1, "models": ["tiny"]},
            "remote": {"base": "http://192.0.2.14:8080/v1", "capability": "text", "draw_w": 15.0, "max_inflight": 2, "models": ["fast-2b"]},
            "vision": {"base": "http://127.0.0.1:8092/v1", "capability": "vision", "draw_w": 25.0, "max_inflight": 1, "models": ["vl-4b"]},
            "voice": {"base": "http://192.0.2.14:8085", "capability": "voice", "draw_w": 8.0, "session_base": "http://192.0.2.14:8085", "models": ["chain"]},
            "image": {"base": "http://127.0.0.1:8094/v1", "capability": "image", "draw_w": 45.0, "max_inflight": 1, "models": ["flux"]},
            "mesh": {"base": "http://127.0.0.1:8097/v1", "capability": "model3d", "draw_w": 45.0, "max_inflight": 1, "models": ["mesh-v1"]},
        });
        let pools = json!({
            "aliases": {
                "zeta": [{"model": "remote:fast-2b"}],
                "alpha": [{"model": "text:tiny"}],
                "fleet": [{"model": "remote:fast-2b"}, {"model": "text:tiny"}],
            }
        });
        let env_pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels.to_string()),
            ("MODEL_SMALL".to_string(), "text:tiny".to_string()),
            ("MODEL_LARGE".to_string(), "remote:fast-2b".to_string()),
            ("MODEL_VISION".to_string(), "vision:vl-4b".to_string()),
            ("VOICE_ALIAS".to_string(), "voice:chain".to_string()),
            ("MODEL_POOLS_JSON".to_string(), pools.to_string()),
        ];
        let cfg = config::config_from_pairs(&env_pairs).unwrap();
        let headers = vec![
            ("Content-Type".to_string(), "application/json".to_string()),
            ("Content-Length".to_string(), "999".to_string()),
            ("X-Upstream".to_string(), "ok".to_string()),
        ];
        let rewritten_headers = json!([["Content-Type", "application/json"], ["X-Upstream", "ok"]]);
        let unchanged_headers = json!([["Content-Type", "application/json"], ["Content-Length", "999"], ["X-Upstream", "ok"]]);
        let cases: Vec<(Vec<u8>, Value)> = vec![
            (
                br#"{"object":"list","data":[{"id":"tiny","object":"model"},{"id":"fleet","object":"model","owned_by":"upstream"}]}"#.to_vec(),
                json!({
                    "headers": rewritten_headers,
                    "json": {
                        "object": "list",
                        "data": [
                            {"id": "tiny", "object": "model"},
                            {"id": "fleet", "object": "model", "owned_by": "upstream"},
                            {"id": "alpha", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "zeta", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "swarm", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "remote:fast-2b", "object": "model", "owned_by": "fluxibri-channel"},
                            {"id": "text:tiny", "object": "model", "owned_by": "fluxibri-channel"},
                            {"id": "vision:vl-4b", "object": "model", "owned_by": "fluxibri-channel"},
                        ],
                    },
                }),
            ),
            (
                br#"{"object":"list","data":["weird",{"id":42},{"object":"model"},{"id":"tiny"}]}"#.to_vec(),
                json!({
                    "headers": rewritten_headers,
                    "json": {
                        "object": "list",
                        "data": [
                            "weird",
                            {"id": 42},
                            {"object": "model"},
                            {"id": "tiny"},
                            {"id": "alpha", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "fleet", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "zeta", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "swarm", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "remote:fast-2b", "object": "model", "owned_by": "fluxibri-channel"},
                            {"id": "text:tiny", "object": "model", "owned_by": "fluxibri-channel"},
                            {"id": "vision:vl-4b", "object": "model", "owned_by": "fluxibri-channel"},
                        ],
                    },
                }),
            ),
            (
                br#"{"object":"list","data":[]}"#.to_vec(),
                json!({
                    "headers": rewritten_headers,
                    "json": {
                        "object": "list",
                        "data": [
                            {"id": "alpha", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "fleet", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "zeta", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "swarm", "object": "model", "owned_by": "fluxibri-pool"},
                            {"id": "remote:fast-2b", "object": "model", "owned_by": "fluxibri-channel"},
                            {"id": "text:tiny", "object": "model", "owned_by": "fluxibri-channel"},
                            {"id": "vision:vl-4b", "object": "model", "owned_by": "fluxibri-channel"},
                        ],
                    },
                }),
            ),
            (vec![0xff, 0xfe, 0x00], json!({"headers": unchanged_headers, "raw": [255, 254, 0]})),
            (b"not json".to_vec(), json!({"headers": unchanged_headers, "raw": b"not json".to_vec()})),
            (b"[]".to_vec(), json!({"headers": unchanged_headers, "json": []})),
            (br#"{"object":"list"}"#.to_vec(), json!({"headers": unchanged_headers, "json": {"object": "list"}})),
            (br#"{"object":"list","data":"bad"}"#.to_vec(), json!({"headers": unchanged_headers, "json": {"object": "list", "data": "bad"}})),
            (
                br#"{"object":"list","data":[],"x":NaN}"#.to_vec(),
                json!({"headers": unchanged_headers, "raw": br#"{"object":"list","data":[],"x":NaN}"#.to_vec()}),
            ),
        ];

        for (idx, (raw, expected)) in cases.iter().enumerate() {
            let (rust_h, rust_b) = augment_models_list(&cfg, headers.clone(), raw.clone());
            let rust_val = match serde_json::from_slice::<Value>(&rust_b) {
                Ok(parsed) => json!({
                    "headers": rust_h.iter().map(|(k, v)| json!([k, v])).collect::<Vec<_>>(),
                    "json": parsed,
                }),
                Err(_) => json!({
                    "headers": rust_h.iter().map(|(k, v)| json!([k, v])).collect::<Vec<_>>(),
                    "raw": rust_b,
                }),
            };
            assert_eq!(rust_val, *expected, "augment_models_list mismatch on case {idx}");
        }
    }

    #[actix_web::test]
    async fn channels_io_host_group_golden_contract() {
        let channels = json!({
            "text": {"base": "http://127.0.0.1:18090/v1", "capability": "text", "draw_w": 20.0, "max_inflight": 1, "models": ["local-m"]},
            "remote": {"base": "http://192.0.2.14:8080/v1", "capability": "text", "draw_w": 15.0, "max_inflight": 1, "models": ["remote-m"]},
            "voice": {"base": "http://192.0.2.14:8085", "capability": "voice", "draw_w": 8.0, "session_base": "http://192.0.2.14:8085"},
            "tunneled": {"base": "http://127.0.0.1:18080/v1", "capability": "text", "draw_w": 12.0, "max_inflight": 1, "models": ["tun-m"], "host_group": "edge-box"},
            "remote-local": {"base": "http://192.0.2.15:8080/v1", "capability": "text", "draw_w": 12.0, "max_inflight": 1, "models": ["rl-m"], "host_group": "local"},
        });
        let env_pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels.to_string()),
            ("MODEL_SMALL".to_string(), "text:local-m".to_string()),
            ("MODEL_LARGE".to_string(), "remote:remote-m".to_string()),
            ("VOICE_ALIAS".to_string(), "voice:chain".to_string()),
        ];
        let cfg = config::config_from_pairs(&env_pairs).unwrap();
        let rust_inv = channel_inventory(&state(cfg)).await;
        let by_name: HashMap<&str, (&str, &str, bool)> = rust_inv["channels"]
            .as_array()
            .unwrap()
            .iter()
            .map(|row| {
                (
                    row["name"].as_str().unwrap(),
                    (
                        row["host_group"].as_str().unwrap(),
                        row["io_host_group"].as_str().unwrap(),
                        row["default"].as_bool().unwrap(),
                    ),
                )
            })
            .collect();
        assert_eq!(by_name.len(), 5);
        assert_eq!(by_name["text"], ("local", "", true));
        assert_eq!(by_name["remote"], ("192.0.2.14", "192.0.2.14", false));
        assert_eq!(by_name["voice"], ("local", "192.0.2.14", false));
        assert_eq!(by_name["tunneled"], ("edge-box", "edge-box", false));
        assert_eq!(by_name["remote-local"], ("local", "192.0.2.15", false));
    }

    #[actix_web::test]
    async fn channel_inventory_unit_exposes_default_and_explicit_io_host_group() {
        let channels = json!({
            "mac-text": {"base": "http://127.0.0.1:18090/v1", "capability": "text", "default": true, "draw_w": 35.0, "max_inflight": 1, "models": ["mac-m"]},
            "gpu-text": {"base": "http://127.0.0.1:8188/v1", "capability": "text", "host_group": "fluxibri-server", "draw_w": 180.0, "max_inflight": 2, "models": ["gpu-m"]},
            "pi-voice": {"base": "http://192.0.2.14:8085", "capability": "voice", "io_host_group": "pi", "draw_w": 8.0, "session_base": "http://192.0.2.14:8085"},
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("MODEL_SMALL".into(), "gpu-text:gpu-m".into()),
            ("MODEL_LARGE".into(), "mac-m".into()),
            ("VOICE_ALIAS".into(), "pi-voice:chain".into()),
        ])
        .unwrap();
        let inv = channel_inventory(&state(cfg)).await;
        let by_name: HashMap<&str, (&str, &str, bool)> = inv["channels"]
            .as_array()
            .unwrap()
            .iter()
            .map(|row| {
                (
                    row["name"].as_str().unwrap(),
                    (
                        row["host_group"].as_str().unwrap(),
                        row["io_host_group"].as_str().unwrap(),
                        row["default"].as_bool().unwrap(),
                    ),
                )
            })
            .collect();
        assert_eq!(by_name.len(), 3);
        assert_eq!(by_name["mac-text"], ("local", "", true));
        assert_eq!(by_name["gpu-text"], ("fluxibri-server", "fluxibri-server", false));
        assert_eq!(by_name["pi-voice"], ("local", "pi", false));
    }

    #[actix_web::test]
    async fn channels_metadata_golden_contract() {
        let channels = json!({
            "text": {
                "base": "http://127.0.0.1:18090/v1",
                "capability": "text",
                "draw_w": 35.0,
                "max_inflight": 1,
                "models": ["gemma-12b"],
                "family": "gemma",
                "accelerator": "apple",
                "size_class": "large",
            },
            "partial": {
                "base": "http://192.0.2.21:8080/v1",
                "capability": "text",
                "draw_w": 20.0,
                "max_inflight": 1,
                "models": ["qwen-9b"],
                "family": "qwen",
                "accelerator": "npu",
            },
            "bare": {
                "base": "http://192.0.2.22:8080/v1",
                "capability": "text",
                "draw_w": 15.0,
                "max_inflight": 1,
                "models": ["plain"],
            },
        });
        let env_pairs = vec![
            ("POWERGATE_MODE".to_string(), "off".to_string()),
            ("CHANNELS_JSON".to_string(), channels.to_string()),
            ("MODEL_SMALL".to_string(), "bare:plain".to_string()),
            ("MODEL_LARGE".to_string(), "text:gemma-12b".to_string()),
        ];
        let cfg = config::config_from_pairs(&env_pairs).unwrap();
        let rust_inv = channel_inventory(&state(cfg)).await;
        let by_name: HashMap<&str, &serde_json::Map<String, Value>> = rust_inv["channels"]
            .as_array()
            .unwrap()
            .iter()
            .map(|row| (row["name"].as_str().unwrap(), row.as_object().unwrap()))
            .collect();
        assert_eq!(by_name.len(), 3);
        assert_eq!(by_name["text"].get("family"), Some(&json!("gemma")));
        assert_eq!(by_name["text"].get("accelerator"), Some(&json!("apple")));
        assert_eq!(by_name["text"].get("size_class"), Some(&json!("large")));
        assert_eq!(by_name["partial"].get("family"), Some(&json!("qwen")));
        assert_eq!(by_name["partial"].get("accelerator"), Some(&json!("npu")));
        assert!(!by_name["partial"].contains_key("size_class"));
        for field in ["family", "accelerator", "size_class"] {
            assert!(!by_name["bare"].contains_key(field));
        }
    }

    #[actix_web::test]
    async fn power_burst_verdict_golden_contract() {
        type BurstScenario<'a> = (
            &'a str,
            &'a str,
            &'a str,
            &'a str,
            Result<Value, &'static str>,
            bool,
            bool,
            f64,
        );
        let scenarios: Vec<BurstScenario<'_>> = vec![
            (
                "exact_threshold",
                "on",
                "",
                "interactive",
                Ok(json!({"pv_w": 700.0, "load_w": 100.0, "battery_soc": 50.0})),
                true,
                true,
                500.0,
            ),
            (
                "below_threshold_large_allowed",
                "on",
                "",
                "interactive",
                Ok(json!({"pv_w": 699.9, "load_w": 100.0, "battery_soc": 50.0})),
                true,
                false,
                500.0,
            ),
            (
                "battery_buffer_only",
                "on",
                "",
                "interactive",
                Ok(json!({"pv_w": 0.0, "load_w": 100.0, "battery_soc": 85.0})),
                true,
                false,
                500.0,
            ),
            (
                "background_refused_above_burst_floor",
                "on",
                "",
                "background",
                Ok(json!({"pv_w": 800.0, "load_w": 100.0, "battery_soc": 50.0})),
                false,
                false,
                500.0,
            ),
            (
                "zero_floor_still_fails_closed_when_decision_refused",
                "on",
                r#"{"burst_min_surplus_w": 0}"#,
                "interactive",
                Ok(json!({"pv_w": 200.0, "load_w": 100.0, "battery_soc": 0.0})),
                false,
                false,
                0.0,
            ),
            (
                "stale_signal_fails_closed",
                "on",
                "",
                "interactive",
                Err("connection refused"),
                false,
                false,
                500.0,
            ),
            (
                "mode_off_allows_burst_above_any_threshold",
                "off",
                r#"{"burst_min_surplus_w": 20000}"#,
                "interactive",
                Ok(json!({"pv_w": 0.0, "load_w": 100.0, "battery_soc": 0.0})),
                true,
                true,
                20000.0,
            ),
        ];

        for (label, mode, policy_json, class, snap, expect_decision, expect_burst, expect_min) in
            scenarios
        {
            let mut env_pairs = vec![
                ("POWERGATE_MODE".to_string(), mode.to_string()),
                ("ENERGY_TTL".to_string(), "0".to_string()),
                ("POLICY_JSON".to_string(), policy_json.to_string()),
            ];
            if mode == "on" {
                env_pairs.push((
                    "ENERGY_ENDPOINT".to_string(),
                    "http://127.0.0.1:9100/energy".to_string(),
                ));
            }
            let cfg = config::config_from_pairs(&env_pairs).unwrap();
            let payload = Arc::new(Mutex::new(match snap {
                Ok(val) => Ok(serde_json::to_vec(&val).unwrap()),
                Err(msg) => Err(msg.to_string()),
            }));
            let (st, _) = state_with_static_fetcher(cfg, payload);
            let rust_power = power_payload(&st, class).await;
            assert_eq!(
                rust_power["burst"],
                json!({"allowed": expect_burst, "min_surplus_w": expect_min}),
                "burst mismatch for {label}"
            );
            assert_eq!(
                rust_power["decision"]["allowed"], expect_decision,
                "decision.allowed mismatch for {label}"
            );
        }
    }

    #[actix_web::test]
    async fn get_models_is_passive_on_cold_on_demand_and_forwards_when_warm() {
        use actix_web::test;
        let running = Arc::new(AtomicBool::new(false));
        let running_ref = running.clone();
        let stub = StubServer::start(move |req| {
            if req.path == "/healthz" {
                json_reply(
                    200,
                    json!({
                        "status": "ok",
                        "on_demand": true,
                        "backend_running": running_ref.load(std::sync::atomic::Ordering::SeqCst),
                    }),
                )
            } else {
                json_reply(
                    200,
                    json!({
                        "object": "list",
                        "data": [{"id": "live-warm-model", "object": "model", "owned_by": "fluxibri"}],
                    }),
                )
            }
        });
        let channels = json!({
            "text": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 35.0,
                "max_inflight": 1,
                "on_demand": true,
                "family": "gemma",
                "accelerator": "apple",
                "size_class": "large",
            },
            "rocm": {
                "base": "http://127.0.0.1:19998/v1",
                "capability": "text",
                "draw_w": 250.0,
                "max_inflight": 2,
                "on_demand": true,
                "models": ["qwen3.5-9b"],
                "family": "qwen",
                "accelerator": "gpu",
                "size_class": "medium",
            },
        });
        let pools = json!({"aliases": {"fleet": [{"model": "rocm:qwen3.5-9b"}]}});
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("POLICY_JSON".into(), chat_policy_json()),
            ("MODEL_SMALL".into(), "rocm:qwen3.5-9b".into()),
            ("MODEL_LARGE".into(), "text:gemma-4-12b".into()),
            ("MODEL_POOLS_JSON".into(), pools.to_string()),
        ])
        .unwrap();
        let mut st = state(cfg);
        st.warm_probe = Arc::new(WarmProbe::with_timing(
            Duration::from_millis(250),
            Duration::from_millis(50),
        ));
        let app = test::init_service(App::new().app_data(web::Data::new(st)).configure(configure)).await;

        let resp = test::call_service(
            &app,
            test::TestRequest::get()
                .uri("/v1/models")
                .insert_header(("X-Request-ID", "cold-models"))
                .to_request(),
        )
        .await;
        assert_eq!(resp.status().as_u16(), 200);
        assert_eq!(resp.headers().get("X-Fluxibri-Request").unwrap(), "cold-models");
        let body: Value = test::read_body_json(resp).await;
        assert_eq!(body["object"], "list");
        let sent_paths: Vec<String> = stub.requests().into_iter().map(|r| r.path).collect();
        assert_eq!(sent_paths, vec!["/healthz"]);
        let by_id: HashMap<String, Value> = body["data"]
            .as_array()
            .unwrap()
            .iter()
            .filter_map(|item| {
                item.get("id")
                    .and_then(Value::as_str)
                    .map(|id| (id.to_string(), item.clone()))
            })
            .collect();
        assert!(!by_id.contains_key("live-warm-model"));
        assert_eq!(by_id["fleet"]["owned_by"], "fluxibri-pool");
        assert_eq!(by_id["swarm"]["owned_by"], "fluxibri-pool");
        assert_eq!(
            by_id["rocm:qwen3.5-9b"],
            json!({
                "id": "rocm:qwen3.5-9b",
                "object": "model",
                "owned_by": "fluxibri-channel",
                "family": "qwen",
                "accelerator": "gpu",
                "size_class": "medium",
            })
        );
        assert_eq!(
            by_id["text:gemma-4-12b"],
            json!({
                "id": "text:gemma-4-12b",
                "object": "model",
                "owned_by": "fluxibri-channel",
                "family": "gemma",
                "accelerator": "apple",
                "size_class": "large",
            })
        );

        running.store(true, std::sync::atomic::Ordering::SeqCst);
        tokio::time::sleep(Duration::from_millis(80)).await;
        let warm_resp = test::call_service(
            &app,
            test::TestRequest::get().uri("/v1/models").to_request(),
        )
        .await;
        assert_eq!(warm_resp.status().as_u16(), 200);
        let warm_body: Value = test::read_body_json(warm_resp).await;
        let warm_ids: Vec<&str> = warm_body["data"]
            .as_array()
            .unwrap()
            .iter()
            .filter_map(|item| item["id"].as_str())
            .collect();
        assert_eq!(warm_ids[0], "live-warm-model");
        assert!(warm_ids.contains(&"fleet"));
        assert!(warm_ids.contains(&"text:gemma-4-12b"));
        assert!(stub.requests().iter().any(|r| r.path == "/v1/models"));
    }

    #[actix_web::test]
    async fn chat_completions_pre_proxy_validation_never_wakes_upstream() {
        use actix_web::test;
        let stub = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let plant = StubServer::start(|_| {
            json_reply(200, json!({"pv_w": 0.0, "load_w": 120.0, "battery_soc": 10.0}))
        });
        let channels = json!({
            "text": {
                "base": stub.url() + "/v1",
                "capability": "text",
                "draw_w": 35.0,
                "max_inflight": 1,
                "on_demand": true,
                "models": ["gemma-12b"],
            }
        });
        for mode in ["on", "off"] {
            let mut pairs = vec![
                ("POWERGATE_MODE".into(), mode.into()),
                ("CHANNELS_JSON".into(), channels.to_string()),
                ("POLICY_JSON".into(), chat_policy_json()),
                ("MODEL_SMALL".into(), "text:gemma-12b".into()),
                ("MODEL_LARGE".into(), "text:gemma-12b".into()),
            ];
            if mode == "on" {
                pairs.push(("ENERGY_ENDPOINT".into(), plant.url() + "/energy"));
            }
            let cfg = config::config_from_pairs(&pairs).unwrap();
            let app = test::init_service(
                App::new()
                    .app_data(web::Data::new(state(cfg)))
                    .configure(configure),
            )
            .await;
            for (raw, snippet) in [
                (b"".as_slice(), "valid JSON object"),
                (b"{not valid json".as_slice(), "valid JSON object"),
                (b"[]".as_slice(), "valid JSON object"),
                (b"null".as_slice(), "valid JSON object"),
                (br#"{"model":"x"}"#.as_slice(), "non-empty messages array"),
                (br#"{"model":"x","messages":null}"#.as_slice(), "non-empty messages array"),
                (br#"{"model":"x","messages":"hi"}"#.as_slice(), "non-empty messages array"),
                (br#"{"model":"x","messages":[]}"#.as_slice(), "non-empty messages array"),
                (br#"{"model":"x","messages":["hello"]}"#.as_slice(), "must be a JSON object"),
                (br#"{"model":"x","messages":[null]}"#.as_slice(), "must be a JSON object"),
                (
                    br#"{"model":"x","messages":[{"role":"user","content":"ok"},42]}"#.as_slice(),
                    "must be a JSON object",
                ),
            ] {
                let resp = test::call_service(
                    &app,
                    test::TestRequest::post()
                        .uri("/v1/chat/completions")
                        .insert_header(("Content-Type", "application/json"))
                        .set_payload(raw.to_vec())
                        .to_request(),
                )
                .await;
                assert_eq!(resp.status().as_u16(), 400, "mode={mode}");
                let body: Value = test::read_body_json(resp).await;
                assert_eq!(body["error"]["type"], "bad_request");
                assert!(
                    body["error"]["message"]
                        .as_str()
                        .unwrap_or("")
                        .contains(snippet),
                    "mode={mode} body={body}"
                );
            }
        }
        assert!(stub.requests().is_empty(), "bad chat requests must never touch upstream");
        assert!(plant.requests().is_empty(), "bad chat requests must fail before sampling energy");
    }

    #[actix_web::test]
    async fn edge_cases_http_golden_contract() {
        use actix_web::test;

        let cold_text = StubServer::start(|req| {
            if req.path == "/healthz" {
                json_reply(200, json!({"status": "ok", "on_demand": true, "backend_running": false}))
            } else {
                json_reply(200, json!({"choices": [{"message": {"content": "from-text"}}]}))
            }
        });
        let rocm = StubServer::start(|_| {
            json_reply(200, json!({"choices": [{"message": {"content": "from-rocm"}}]}))
        });
        let plant = StubServer::start(|_| {
            json_reply(200, json!({"pv_w": 1500.0, "load_w": 100.0, "battery_soc": 50.0}))
        });
        let channels = json!({
            "rocm": {
                "base": rocm.url() + "/v1",
                "capability": "text",
                "draw_w": 250.0,
                "max_inflight": 1,
                "models": ["rocm-large"],
                "family": "qwen",
                "accelerator": "gpu",
                "size_class": "medium",
            },
            "text": {
                "base": cold_text.url() + "/v1",
                "capability": "text",
                "draw_w": 35.0,
                "max_inflight": 1,
                "on_demand": true,
                "family": "gemma",
                "accelerator": "apple",
                "size_class": "large",
            },
        });
        let pools = json!({"aliases": {"fleet": [{"model": "rocm:rocm-large"}]}});
        let expected_models = json!({
            "object": "list",
            "data": [
                {"id": "fleet", "object": "model", "owned_by": "fluxibri-pool"},
                {"id": "swarm", "object": "model", "owned_by": "fluxibri-pool"},
                {
                    "id": "rocm:rocm-large",
                    "object": "model",
                    "owned_by": "fluxibri-channel",
                    "family": "qwen",
                    "accelerator": "gpu",
                    "size_class": "medium",
                },
                {
                    "id": "text:text-small",
                    "object": "model",
                    "owned_by": "fluxibri-channel",
                    "family": "gemma",
                    "accelerator": "apple",
                    "size_class": "large",
                },
            ],
        });

        for mode in ["on", "off"] {
            let mut env_pairs = vec![
                ("POWERGATE_MODE".to_string(), mode.to_string()),
                ("BYPASS_TOKEN".to_string(), "bypass-secret-1234".to_string()),
                ("CHANNELS_JSON".to_string(), channels.to_string()),
                ("MODEL_SMALL".to_string(), "text:text-small".to_string()),
                ("MODEL_LARGE".to_string(), "rocm:rocm-large".to_string()),
                ("MODEL_POOLS_JSON".to_string(), pools.to_string()),
                ("POLICY_JSON".to_string(), chat_policy_json()),
            ];
            if mode == "on" {
                env_pairs.push(("ENERGY_ENDPOINT".to_string(), plant.url() + "/energy"));
                env_pairs.push(("ENERGY_TTL".to_string(), "0".to_string()));
            }
            let cfg = config::config_from_pairs(&env_pairs).unwrap();
            let app = test::init_service(
                App::new()
                    .app_data(web::Data::new(state(cfg)))
                    .configure(configure),
            )
            .await;

            // 1. Passive GET /v1/models (0 cold wakes on cold_text).
            let r_models = test::call_service(
                &app,
                test::TestRequest::get().uri("/v1/models").to_request(),
            )
            .await;
            assert_eq!(r_models.status().as_u16(), 200);
            let r_models_json: Value = test::read_body_json(r_models).await;
            assert_eq!(r_models_json, expected_models, "/v1/models mismatch in mode={mode}");

            // 2. Pre-proxy validation for malformed JSON and empty messages.
            for (raw, expected_msg) in [
                (
                    b"{not valid json".as_slice(),
                    "chat completions request body must be a valid JSON object",
                ),
                (
                    br#"{"model":"x","messages":[]}"#.as_slice(),
                    "chat completions request requires a non-empty messages array",
                ),
            ] {
                let r_bad = test::call_service(
                    &app,
                    test::TestRequest::post()
                        .uri("/v1/chat/completions")
                        .insert_header(("Content-Type", "application/json"))
                        .set_payload(raw.to_vec())
                        .to_request(),
                )
                .await;
                assert_eq!(r_bad.status().as_u16(), 400);
                let r_body: Value = test::read_body_json(r_bad).await;
                assert_eq!(
                    r_body,
                    json!({"error": {"type": "bad_request", "message": expected_msg}})
                );
            }

            // 2b. Pre-proxy unsupported POST path (404 unsupported_endpoint, 0 cold wakes).
            for unsupported_path in ["/v1/messages", "/v1/messages/count_tokens", "/v1/responses"] {
                let req_body = json!({"model": "text:text-small", "messages": [{"role": "user", "content": "hi"}]})
                    .to_string();
                let r_404 = test::call_service(
                    &app,
                    test::TestRequest::post()
                        .uri(unsupported_path)
                        .insert_header(("Content-Type", "application/json"))
                        .set_payload(req_body)
                        .to_request(),
                )
                .await;
                assert_eq!(r_404.status().as_u16(), 404);
                assert_eq!(
                    r_404.headers().get("X-Fluxibri-Error-Type").unwrap().to_str().unwrap(),
                    "unsupported_endpoint"
                );
                assert_eq!(
                    r_404.headers().get("X-Fluxibri-Error-Code").unwrap().to_str().unwrap(),
                    "unsupported_endpoint"
                );
                let r_body: Value = test::read_body_json(r_404).await;
                assert_eq!(
                    r_body,
                    json!({
                        "error": {
                            "type": "unsupported_endpoint",
                            "code": "unsupported_endpoint",
                            "message": proxy::UNSUPPORTED_ENDPOINT_MESSAGE,
                        }
                    })
                );
            }

            // 3. Unknown model routing in mode=on and mode=off resolves to rocm:rocm-large.
            let unknown_body = json!({
                "model": "nonexistent-model-xyz-99999",
                "messages": [{"role": "user", "content": "hi"}],
            })
            .to_string();
            let r_unk = test::call_service(
                &app,
                test::TestRequest::post()
                    .uri("/v1/chat/completions")
                    .insert_header(("Content-Type", "application/json"))
                    .set_payload(unknown_body)
                    .to_request(),
            )
            .await;
            assert_eq!(r_unk.status().as_u16(), 200);
            let r_ch = r_unk
                .headers()
                .get("X-Fluxibri-Channel")
                .unwrap()
                .to_str()
                .unwrap()
                .to_string();
            let r_mod = r_unk
                .headers()
                .get("X-Power-Model")
                .unwrap()
                .to_str()
                .unwrap()
                .to_string();
            assert_eq!((r_ch, r_mod), ("rocm".to_string(), "rocm-large".to_string()));
        }
        assert!(
            cold_text.requests().iter().all(|req| req.path == "/healthz"),
            "cold on-demand text channel must never receive /v1/models or bad chat requests: {:?}",
            cold_text.requests().iter().map(|r| &r.path).collect::<Vec<_>>()
        );
    }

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

    struct StaticFetcher {
        payload: Arc<Mutex<Result<Vec<u8>, String>>>,
        calls: Arc<std::sync::atomic::AtomicUsize>,
    }

    impl fluxibri_gate::sampler::Fetcher for StaticFetcher {
        fn fetch<'a>(
            &'a self,
            _url: &'a str,
            _timeout_s: f64,
        ) -> fluxibri_gate::sampler::FetchFuture<'a> {
            self.calls.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
            let reply = self.payload.lock().unwrap().clone();
            Box::pin(async move { reply })
        }
    }

    fn state_with_static_fetcher(
        config: GateConfig,
        payload: Arc<Mutex<Result<Vec<u8>, String>>>,
    ) -> (AppState, Arc<std::sync::atomic::AtomicUsize>) {
        let calls = Arc::new(std::sync::atomic::AtomicUsize::new(0));
        let mut st = state(config.clone());
        st.sampler = Arc::new(Sampler::with_fetcher(
            config.energy_endpoint,
            config.energy_timeout,
            config.energy_ttl,
            config.energy_stale_max,
            config.policy,
            Box::new(StaticFetcher {
                payload,
                calls: calls.clone(),
            }),
        ));
        (st, calls)
    }

    #[actix_web::test]
    async fn green_grid_power_echoes_v2_signals_enforces_co2_veto_and_fails_closed_stale() {
        let payload = Arc::new(Mutex::new(Ok(serde_json::to_vec(&json!({
            "pv_w": 0.0,
            "load_w": 120.0,
            "battery_soc": 10.0,
        }))
        .unwrap())));
        let channels = json!({
            "text": {"base": "http://127.0.0.1:18090/v1", "capability": "text"},
            "vision": {"base": "http://127.0.0.1:18082/v1", "capability": "vision"},
            "voice": {"base": "http://127.0.0.1:18092/v1", "capability": "voice"},
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "on".into()),
            ("ENERGY_ENDPOINT".into(), "http://127.0.0.1:9100/energy".into()),
            ("ENERGY_TTL".into(), "0".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("MODEL_VISION".into(), "vision:vl".into()),
            ("VOICE_ALIAS".into(), "voice:v".into()),
            ("POLICY_JSON".into(), r#"{"allow_green_grid": true}"#.into()),
        ])
        .unwrap();
        let (st, _) = state_with_static_fetcher(cfg, payload.clone());

        // v1 snapshot omits the 3 optional v2 keys in /power["signals"].
        let v1 = power_payload(&st, "interactive").await;
        assert!(v1["signals"].get("grid_renewable_pct").is_none());
        assert!(v1["signals"].get("grid_co2_g_kwh").is_none());
        assert!(v1["signals"].get("surplus_price_eur_kwh").is_none());
        assert_eq!(v1["decision"]["allowed"], false);

        // Clean negative spot price + low CO2 admits interactive small ("green_grid"),
        // leaving vision, voice, burst, and background refused.
        *payload.lock().unwrap() = Ok(serde_json::to_vec(&json!({
            "pv_w": 0.0,
            "load_w": 120.0,
            "battery_soc": 10.0,
            "spot_price_eur_kwh": -0.05,
            "co2_g_kwh": 90.0,
        }))
        .unwrap());
        let clean = power_payload(&st, "interactive").await;
        assert_eq!(clean["signals"]["surplus_price_eur_kwh"], -0.05);
        assert_eq!(clean["signals"]["grid_co2_g_kwh"], 90.0);
        assert!(clean["signals"].get("grid_renewable_pct").is_none());
        assert_eq!(clean["decision"]["allowed"], true);
        assert_eq!(clean["decision"]["tier"], "small");
        assert_eq!(clean["decision"]["reason"], "green_grid");
        assert_eq!(clean["burst"]["allowed"], false);
        assert_eq!(clean["vision"]["allowed"], false);
        assert_eq!(clean["voice"]["allowed"], false);
        let bg = power_payload(&st, "background").await;
        assert_eq!(bg["decision"]["allowed"], false);

        // CO2 veto overrides negative spot price and high renewable share.
        *payload.lock().unwrap() = Ok(serde_json::to_vec(&json!({
            "pv_w": 0.0,
            "load_w": 120.0,
            "battery_soc": 10.0,
            "renewable_share_pct": 95.0,
            "surplus_price_eur_kwh": -0.05,
            "carbon_intensity_g_kwh": 200.0,
        }))
        .unwrap());
        let dirty = power_payload(&st, "interactive").await;
        assert_eq!(dirty["decision"]["allowed"], false);

        // Invalid /energy v2 reading (out-of-range grid_renewable_pct) invalidates snapshot -> stale_signal.
        *payload.lock().unwrap() = Ok(serde_json::to_vec(&json!({
            "pv_w": 0.0,
            "load_w": 120.0,
            "grid_renewable_pct": 105.0,
        }))
        .unwrap());
        let stale = power_payload(&st, "interactive").await;
        assert_eq!(stale["decision"]["allowed"], false);
        assert_eq!(
            refusal_code(stale["decision"]["reason"].as_str().unwrap()),
            "stale_signal"
        );

        // Default allow_green_grid=false refuses clean renewable signal.
        let default_cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "on".into()),
            ("ENERGY_ENDPOINT".into(), "http://127.0.0.1:9100/energy".into()),
            ("ENERGY_TTL".into(), "0".into()),
        ])
        .unwrap();
        let clean_payload = Arc::new(Mutex::new(Ok(serde_json::to_vec(&json!({
            "pv_w": 0.0,
            "load_w": 120.0,
            "grid_renewable_pct": 95.0,
            "grid_co2_g_kwh": 30.0,
            "surplus_price_eur_kwh": -0.05,
        }))
        .unwrap())));
        let (default_st, _) = state_with_static_fetcher(default_cfg, clean_payload);
        let refused = power_payload(&default_st, "interactive").await;
        assert_eq!(refused["decision"]["allowed"], false);
    }

    #[actix_web::test]
    async fn unsupported_post_paths_return_404_pre_proxy_without_waking_workers() {
        use actix_web::test;

        let upstream = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let plant_payload = Arc::new(Mutex::new(Ok(serde_json::to_vec(&json!({
            "pv_w": 1500.0,
            "load_w": 100.0,
        }))
        .unwrap())));
        let channels = json!({
            "text": {
                "base": upstream.url() + "/v1",
                "capability": "text",
                "draw_w": 35.0,
                "max_inflight": 1,
                "on_demand": true,
                "models": ["gemma-12b"],
            }
        });
        for mode in ["on", "off"] {
            let mut pairs = vec![
                ("POWERGATE_MODE".into(), mode.into()),
                ("BYPASS_TOKEN".into(), "bypass-secret-1234".into()),
                ("CHANNELS_JSON".into(), channels.to_string()),
                ("POLICY_JSON".into(), chat_policy_json()),
                ("MODEL_SMALL".into(), "text:gemma-12b".into()),
                ("MODEL_LARGE".into(), "text:gemma-12b".into()),
            ];
            if mode == "on" {
                pairs.push(("ENERGY_ENDPOINT".into(), "http://127.0.0.1:9100/energy".into()));
            }
            let cfg = config::config_from_pairs(&pairs).unwrap();
            let (st, energy_calls) = state_with_static_fetcher(cfg, plant_payload.clone());
            let app = test::init_service(
                App::new()
                    .app_data(web::Data::new(st))
                    .configure(configure),
            )
            .await;

            for path in [
                "/v1/messages",
                "/v1/messages/count_tokens",
                "/v1/responses",
                "/v1/responses?stream=true",
                "/v1/completions",
                "/v1/models",
            ] {
                let resp = test::call_service(
                    &app,
                    test::TestRequest::post()
                        .uri(path)
                        .insert_header(("Content-Type", "application/json"))
                        .insert_header(("X-Power-Bypass", "bypass-secret-1234"))
                        .insert_header(("X-Request-ID", "unsupported-check"))
                        .set_payload(
                            json!({"model": "text:gemma-12b", "messages": [{"role": "user", "content": "hi"}]})
                                .to_string(),
                        )
                        .to_request(),
                )
                .await;
                assert_eq!(resp.status().as_u16(), 404, "mode={mode} path={path}");
                assert_eq!(
                    resp.headers().get("X-Fluxibri-Error-Type").unwrap(),
                    "unsupported_endpoint"
                );
                assert_eq!(
                    resp.headers().get("X-Fluxibri-Error-Code").unwrap(),
                    "unsupported_endpoint"
                );
                assert_eq!(
                    resp.headers().get("X-Fluxibri-Request").unwrap(),
                    "unsupported-check"
                );
                let body: Value = test::read_body_json(resp).await;
                assert_eq!(
                    body,
                    json!({
                        "error": {
                            "type": "unsupported_endpoint",
                            "code": "unsupported_endpoint",
                            "message": proxy::UNSUPPORTED_ENDPOINT_MESSAGE,
                        }
                    })
                );
            }
            assert_eq!(
                energy_calls.load(std::sync::atomic::Ordering::SeqCst),
                0,
                "unsupported POST paths must fail before sampling energy"
            );
        }
        assert!(
            upstream.requests().is_empty(),
            "unsupported POST paths must never wake or contact upstream workers"
        );
    }

    #[test]
    fn forward_log_fields_include_trace_id_and_optional_tokens() {
        let with_usage = build_forward_log_fields(
            "r_1234abcd",
            "trace.abc-1",
            "mac-text",
            200,
            true,
            "complete",
            Some(42.4),
            1250,
            proxy::TokenUsage {
                prompt_tokens: Some(120),
                completion_tokens: Some(35),
            },
        );
        let map: HashMap<String, String> = with_usage.into_iter().collect();
        assert_eq!(map.get("id").map(String::as_str), Some("r_1234abcd"));
        assert_eq!(map.get("trace_id").map(String::as_str), Some("trace.abc-1"));
        assert_eq!(map.get("prompt_tokens").map(String::as_str), Some("120"));
        assert_eq!(map.get("completion_tokens").map(String::as_str), Some("35"));
        assert_eq!(map.get("first_data_ms").map(String::as_str), Some("42"));
        assert_eq!(map.get("duration_ms").map(String::as_str), Some("1250"));

        let fallback = proxy::effective_trace_id(None, "r_deadbeef");
        let without_usage = build_forward_log_fields(
            "r_deadbeef",
            &fallback,
            "mac-text",
            200,
            false,
            "complete",
            None,
            100,
            proxy::TokenUsage::default(),
        );
        let map2: HashMap<String, String> = without_usage.into_iter().collect();
        assert_eq!(map2.get("trace_id").map(String::as_str), Some("r_deadbeef"));
        assert!(!map2.contains_key("prompt_tokens"));
        assert!(!map2.contains_key("completion_tokens"));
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
    fn reservation_guard_drop_cancels_unfinished_half_open_probe() {
        let circuits = Arc::new(Circuits::new(2, 30.0));
        let reservations = Arc::new(Reservations::new());
        let active = Arc::new(ActiveRequests::default());
        circuits.record("text", false, None, 0.0);
        circuits.record("text", false, None, 1.0);
        assert_eq!(circuits.blocked("text", Some(77), 35.0), 0);
        assert!(circuits.wait_seconds("text", 35.0) > 0);

        let key = active.insert(ActiveRequest {
            id: "probe-1".into(),
            requested: "agent".into(),
            channel: "text".into(),
            model: "m".into(),
            pool: "large".into(),
            required_tier: String::new(),
            warm: false,
            phase: "waking",
            started: Instant::now(),
            surplus_w: None,
            rejected: Vec::new(),
        });
        let guard = ReservationGuard {
            reservations: reservations.clone(),
            active: active.clone(),
            circuits: circuits.clone(),
            active_key: key,
            channel_name: "text".into(),
            probe_attempt: Some(77),
            base: "http://127.0.0.1:8090/v1".into(),
            draw_w: 35.0,
        };
        // Dropping guard simulates client disconnect mid-await before FinishContext exists.
        drop(guard);
        assert_eq!(circuits.wait_seconds("text", 35.0), 0);
        assert_eq!(circuits.blocked("text", Some(78), 35.0), 0);
        assert!(active.snapshot().is_empty());

        // Once disarmed on handoff to FinishContext, dropping guard does NOT cancel probe 78.
        let mut handed_off = ReservationGuard {
            reservations,
            active,
            circuits: circuits.clone(),
            active_key: 999,
            channel_name: "text".into(),
            probe_attempt: Some(78),
            base: "http://127.0.0.1:8090/v1".into(),
            draw_w: 35.0,
        };
        handed_off.disarm_probe();
        drop(handed_off);
        assert!(circuits.wait_seconds("text", 35.0) > 0);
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

    #[test]
    fn active_requests_do_not_collide_on_duplicate_request_id() {
        let active = ActiveRequests::default();
        let mk = |channel: &str| ActiveRequest {
            id: "dup-id".into(),
            requested: "agent".into(),
            channel: channel.into(),
            model: "m".into(),
            pool: "large".into(),
            required_tier: String::new(),
            warm: true,
            phase: "waking",
            started: Instant::now(),
            surplus_w: None,
            rejected: Vec::new(),
        };
        let k1 = active.insert(mk("ch-a"));
        let k2 = active.insert(mk("ch-b"));
        assert_ne!(k1, k2);
        active.set_phase(k1, "generating");
        assert_eq!(active.snapshot().len(), 2);
        active.remove(k1);
        let remaining = active.snapshot();
        assert_eq!(remaining.len(), 1);
        assert_eq!(remaining[0]["channel"], "ch-b");
        assert_eq!(remaining[0]["phase"], "waking");
    }

    #[actix_web::test]
    async fn path_traversal_and_unknown_get_paths_never_touch_upstream() {
        use actix_web::test;
        let upstream = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let channels = json!({
            "text": {
                "base": upstream.url() + "/v1",
                "capability": "text",
                "default": true,
                "on_demand": true,
                "draw_w": 20.0,
                "max_inflight": 1,
                "models": ["m"]
            },
            "img": {
                "base": upstream.url() + "/v1",
                "capability": "image",
                "on_demand": true,
                "draw_w": 45.0,
                "max_inflight": 1,
                "models": ["flux"]
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("MODEL_SMALL".into(), "text:m".into()),
            ("MODEL_LARGE".into(), "text:m".into()),
        ])
        .unwrap();
        let app = test::init_service(
            App::new()
                .app_data(web::Data::new(state(cfg)))
                .configure(configure),
        )
        .await;

        for (method, uri, expected_status) in [
            ("POST", "/v1/images/../../_fluxibri/unload", 400u16),
            ("POST", "/v1/images/%2e%2e/%2e%2e/_fluxibri/unload", 400u16),
            ("POST", "/v1/images/other", 404u16),
            ("GET", "/../slots", 400u16),
            ("GET", "/v1/%2e%2e/slots", 400u16),
            ("GET", "/v1/models%2f..%2fslots", 400u16),
            ("GET", "/v1/models%5c..%5cslots", 400u16),
            ("GET", "/favicon.ico", 404u16),
            ("GET", "/v1/slots", 404u16),
        ] {
            let req = if method == "POST" {
                test::TestRequest::post()
                    .uri(uri)
                    .insert_header(("Content-Type", "application/json"))
                    .set_payload("{}")
                    .to_request()
            } else {
                test::TestRequest::get().uri(uri).to_request()
            };
            let resp = test::call_service(&app, req).await;
            assert_eq!(
                resp.status().as_u16(),
                expected_status,
                "method={method} uri={uri}"
            );
        }
        assert!(
            upstream.requests().is_empty(),
            "traversal/unknown paths must never contact upstream: {:?}",
            upstream.requests()
        );
    }

    #[actix_web::test]
    async fn channels_reports_authoritative_max_inflight_regardless_of_latency() {
        use actix_web::test;
        let channels = json!({
            "fast-one": {
                "base": "http://127.0.0.1:18090/v1",
                "capability": "text",
                "default": true,
                "draw_w": 35.0,
                "max_inflight": 1,
                "models": ["m1"]
            },
            "slow-two": {
                "base": "http://127.0.0.1:18095/v1",
                "capability": "text",
                "draw_w": 40.0,
                "max_inflight": 2,
                "models": ["m2"]
            }
        });
        let cfg = config::config_from_pairs(&[
            ("POWERGATE_MODE".into(), "off".into()),
            ("CHANNELS_JSON".into(), channels.to_string()),
            ("MODEL_SMALL".into(), "fast-one:m1".into()),
            ("MODEL_LARGE".into(), "slow-two:m2".into()),
        ])
        .unwrap();
        let app_state = web::Data::new(state(cfg));
        // Record a fast 100ms sample on 1-slot channel and slow 6000ms sample on 2-slot channel.
        let now = mono_now();
        app_state.latencies.record("fast-one", 0.1, Some(now));
        app_state.latencies.record("slow-two", 6.0, Some(now));
        let app = test::init_service(App::new().app_data(app_state).configure(configure)).await;
        let resp = test::call_service(
            &app,
            test::TestRequest::get().uri("/channels").to_request(),
        )
        .await;
        assert_eq!(resp.status().as_u16(), 200);
        let body: Value = test::read_body_json(resp).await;
        let list = body["channels"].as_array().unwrap();
        let fast = list.iter().find(|c| c["name"] == "fast-one").unwrap();
        let slow = list.iter().find(|c| c["name"] == "slow-two").unwrap();
        assert_eq!(fast["max_inflight"], json!(1));
        assert_eq!(slow["max_inflight"], json!(2));
        assert_eq!(body["swarm"]["total_slots"], json!(3));
    }

    #[actix_web::test]
    async fn duplicate_model_across_text_channels_visible_and_routable_by_channel() {
        use actix_web::test;

        let stub_a = StubServer::start(|req| {
            if req.path == "/v1/models" {
                json_reply(200, json!({"object": "list", "data": []}))
            } else {
                json_reply(
                    200,
                    json!({"choices": [{"message": {"content": "from-chan-a"}}]}),
                )
            }
        });
        let stub_b = StubServer::start(|_| {
            json_reply(
                200,
                json!({"choices": [{"message": {"content": "from-chan-b"}}]}),
            )
        });
        let channels = json!({
            "chan-a": {
                "base": stub_a.url() + "/v1",
                "capability": "text",
                "default": true,
                "draw_w": 35.0,
                "max_inflight": 1,
                "models": ["shared-model"]
            },
            "chan-b": {
                "base": stub_b.url() + "/v1",
                "capability": "text",
                "draw_w": 30.0,
                "max_inflight": 1,
                "models": ["shared-model"]
            }
        });
        let plant_payload = Arc::new(Mutex::new(Ok(serde_json::to_vec(&json!({
            "pv_w": 1500.0,
            "load_w": 100.0,
            "battery_soc": 80.0,
        }))
        .unwrap())));

        for mode in ["off", "on"] {
            let mut pairs = vec![
                ("POWERGATE_MODE".into(), mode.into()),
                ("CHANNELS_JSON".into(), channels.to_string()),
                ("POLICY_JSON".into(), chat_policy_json()),
                ("MODEL_SMALL".into(), "chan-a:shared-model".into()),
                ("MODEL_LARGE".into(), "chan-a:shared-model".into()),
            ];
            if mode == "on" {
                pairs.push(("ENERGY_ENDPOINT".into(), "http://127.0.0.1:9100/energy".into()));
                pairs.push(("ENERGY_TTL".into(), "0".into()));
            }
            let cfg = config::config_from_pairs(&pairs).unwrap();
            let app_state = if mode == "on" {
                state_with_static_fetcher(cfg, plant_payload.clone()).0
            } else {
                state(cfg)
            };
            let app = test::init_service(
                App::new()
                    .app_data(web::Data::new(app_state))
                    .configure(configure),
            )
            .await;

            // Both channels must advertise ["shared-model"] in GET /channels.
            let inv_resp = test::call_service(
                &app,
                test::TestRequest::get().uri("/channels").to_request(),
            )
            .await;
            assert_eq!(inv_resp.status().as_u16(), 200, "mode={mode}");
            let inv: Value = test::read_body_json(inv_resp).await;
            let list = inv["channels"].as_array().unwrap();
            let chan_a = list.iter().find(|c| c["name"] == "chan-a").unwrap();
            let chan_b = list.iter().find(|c| c["name"] == "chan-b").unwrap();
            assert_eq!(chan_a["models"], json!(["shared-model"]), "mode={mode}");
            assert_eq!(chan_b["models"], json!(["shared-model"]), "mode={mode}");

            // GET /v1/models advertises both qualified channel:model IDs.
            let models_resp = test::call_service(
                &app,
                test::TestRequest::get().uri("/v1/models").to_request(),
            )
            .await;
            assert_eq!(models_resp.status().as_u16(), 200, "mode={mode}");
            let models_body: Value = test::read_body_json(models_resp).await;
            let ids: Vec<&str> = models_body["data"]
                .as_array()
                .unwrap()
                .iter()
                .filter_map(|item| item["id"].as_str())
                .collect();
            assert!(ids.contains(&"chan-a:shared-model"), "mode={mode} ids={ids:?}");
            assert!(ids.contains(&"chan-b:shared-model"), "mode={mode} ids={ids:?}");

            // Qualified routing reaches each channel cleanly, while unqualified preserves precedence.
            for (requested, expected_channel, expected_content) in [
                ("chan-a:shared-model", "chan-a", "from-chan-a"),
                ("chan-b:shared-model", "chan-b", "from-chan-b"),
                ("shared-model", "chan-a", "from-chan-a"),
            ] {
                let resp = test::call_service(
                    &app,
                    test::TestRequest::post()
                        .uri("/v1/chat/completions")
                        .insert_header(("Content-Type", "application/json"))
                        .set_payload(
                            json!({
                                "model": requested,
                                "messages": [{"role": "user", "content": "ping"}],
                            })
                            .to_string(),
                        )
                        .to_request(),
                )
                .await;
                assert_eq!(
                    resp.status().as_u16(),
                    200,
                    "mode={mode} requested={requested}"
                );
                assert_eq!(
                    resp.headers().get("X-Fluxibri-Channel").unwrap(),
                    expected_channel,
                    "mode={mode} requested={requested}"
                );
                assert_eq!(
                    resp.headers().get("X-Power-Model").unwrap(),
                    requested,
                    "mode={mode} requested={requested}"
                );
                let body: Value = test::read_body_json(resp).await;
                assert_eq!(
                    body["choices"][0]["message"]["content"],
                    expected_content,
                    "mode={mode} requested={requested}"
                );
            }
        }

        // Confirm upstream payloads received the bare served model name on both channels.
        let a_chat_models: Vec<String> = stub_a
            .requests()
            .into_iter()
            .filter(|r| r.path == "/v1/chat/completions")
            .map(|r| {
                serde_json::from_slice::<Value>(&r.body).unwrap()["model"]
                    .as_str()
                    .unwrap()
                    .to_string()
            })
            .collect();
        let b_chat_models: Vec<String> = stub_b
            .requests()
            .into_iter()
            .filter(|r| r.path == "/v1/chat/completions")
            .map(|r| {
                serde_json::from_slice::<Value>(&r.body).unwrap()["model"]
                    .as_str()
                    .unwrap()
                    .to_string()
            })
            .collect();
        assert_eq!(a_chat_models, vec!["shared-model"; 4]);
        assert_eq!(b_chat_models, vec!["shared-model"; 2]);
    }
}
