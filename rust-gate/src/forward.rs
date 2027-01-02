//! Request dispatch, ungated `/v1/models` forwarding, gated inference
//! validation, admission, slot reservation guards, SSE streaming, circuit
//! accounting, and pre-stream pool failover.

use crate::context_check::{
    best_fitted_candidate, check_context, narrow_candidates_for_context_retry, NarrowedCandidates,
    Rejection,
};
use crate::http_util::{
    attach_trace_header, bool_text, budget_block, bypass_matches, collect_signals,
    decision_refusal, gate_log, header_value, json_error, log_gate_request, parse_body, request_id,
    request_trace_id, response_with,
};
use crate::inventory::{augment_models_list, ActiveRequest, ActiveRequests};
use crate::upstream::{
    emit_buffered, open_upstream, power_headers, read_bounded_body, set_header,
    upstream_error_body, upstream_headers, MAX_UNGATED_BODY_BYTES, MAX_UPSTREAM_BODY_BYTES,
};
use crate::AppState;
use actix_web::{web, HttpRequest, HttpResponse};
use fluxibri_gate::circuits::Circuits;
use fluxibri_gate::config;
use fluxibri_gate::context_budget;
use fluxibri_gate::fleet::LatencyTracker;
use fluxibri_gate::meter::{ChannelLedger, EnergyMeter};
use fluxibri_gate::policy::surplus_w;
use fluxibri_gate::proxy;
use fluxibri_gate::reservations::Reservations;
use fluxibri_gate::routing::{
    is_image_path, pool_routes, select_route, Route, CHAT_COMPLETIONS_PATH, MODEL3D_TASK,
};
use fluxibri_gate::sampler::mono_now;
use futures_util::stream;
use serde_json::{json, Value};
use std::collections::{HashMap, HashSet};
use std::sync::Arc;
use std::time::Instant;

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

struct StreamState {
    response: reqwest::Response,
    sse: proxy::SseInspector,
    finished: bool,
    ctx: FinishContext,
    guard: Option<ReservationGuard>,
    channel_name: String,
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

fn unsupported_endpoint(id: &str) -> HttpResponse {
    response_with(
        id,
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
    )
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
    let response =
        match open_upstream(data, "GET", &channel, req, id, &full_path, body.to_vec()).await {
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

struct ValidatedInferenceRequest {
    path: String,
    full_path: String,
    task: Option<String>,
    job_class: String,
    payload: Option<Value>,
    required_tier: String,
    metered: bool,
    can_failover_pool: bool,
}

fn validate_inference_request(
    req: &HttpRequest,
    data: &AppState,
    body: &web::Bytes,
    id: &str,
) -> Result<ValidatedInferenceRequest, Box<HttpResponse>> {
    let path = req.path().to_string();
    let query = req.query_string().to_string();
    let full_path = if query.is_empty() {
        path.clone()
    } else {
        format!("{}?{}", path, query)
    };
    let task = header_value(req, "X-Fluxibri-Task");
    if task.is_some() && path != CHAT_COMPLETIONS_PATH {
        return Err(Box::new(json_error(
            id,
            400,
            "bad_request",
            "X-Fluxibri-Task requires POST chat completions",
            &[],
        )));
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
                return Err(Box::new(json_error(
                    id,
                    400,
                    "job_class",
                    &format!(
                        "X-Job-Class must be interactive or background, got '{}'",
                        value
                    ),
                    &[],
                )));
            }
            value
        }
        None => "interactive".to_string(),
    };
    let mut payload = parse_body(body);
    if is_image_path(&path) && !matches!(payload, Some(Value::Object(_))) {
        return Err(Box::new(json_error(
            id,
            400,
            "request_body",
            "image requests require a JSON object",
            &[],
        )));
    }
    if task.as_deref() == Some(MODEL3D_TASK) && !matches!(payload, Some(Value::Object(_))) {
        return Err(Box::new(json_error(
            id,
            400,
            "request_body",
            "model3d requests require a JSON object",
            &[],
        )));
    }
    if path == CHAT_COMPLETIONS_PATH {
        if let Some(task_value) = task.as_deref() {
            if task_value != MODEL3D_TASK {
                return Err(Box::new(json_error(
                    id,
                    400,
                    "bad_request",
                    "X-Fluxibri-Task is only supported for model3d chat completions",
                    &[],
                )));
            }
        }
        match proxy::validate_chat_completions_body(body) {
            Ok(validated) => payload = Some(validated),
            Err(message) => {
                return Err(Box::new(json_error(id, 400, "bad_request", message, &[])))
            }
        }
    }
    let required_tier = header_value(req, "X-Required-Tier").unwrap_or_default();
    let bypass = bypass_matches(req, &data.config);
    let metered = is_image_path(&path) || task.as_deref() == Some(MODEL3D_TASK) || !bypass;
    let can_failover_pool = !is_image_path(&path) && task.as_deref() != Some(MODEL3D_TASK);
    Ok(ValidatedInferenceRequest {
        path,
        full_path,
        task,
        job_class,
        payload,
        required_tier,
        metered,
        can_failover_pool,
    })
}

fn route_error_response(
    data: &AppState,
    route: &Route,
    id: &str,
    job_class: &str,
    metered: bool,
    payload: Option<&Value>,
    reading_error: &str,
) -> HttpResponse {
    log_gate_request(
        data,
        route,
        id,
        job_class,
        metered,
        payload,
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
            return decision_refusal(id, decision, reading_error);
        }
    }
    let extra: Vec<(&str, String)> = if route.status == 503 && route.retry_after_s > 0 {
        vec![("Retry-After", route.retry_after_s.to_string())]
    } else {
        Vec::new()
    };
    json_error(
        id,
        route.status,
        &route.error_type,
        &route.error_message,
        &extra,
    )
}

fn check_background_budget(
    data: &AppState,
    route: &Route,
    id: &str,
    job_class: &str,
    metered: bool,
    payload: Option<&Value>,
) -> Option<HttpResponse> {
    if !metered || job_class != "background" || data.config.policy.background_energy_budget_wh <= 0.0
    {
        return None;
    }
    let channel_ref = route
        .channel
        .as_ref()
        .map(|channel| (channel.name.as_str(), channel));
    let (reason, retry) = budget_block(&data.config, &data.energy, channel_ref)?;
    let mut denied = route.clone();
    denied.status = 503;
    denied.error_type = "power_budget".into();
    denied.error_message = reason.clone();
    denied.retry_after_s = retry;
    log_gate_request(
        data,
        &denied,
        id,
        job_class,
        metered,
        payload,
        503,
        Some(&reason),
        retry,
        &[],
    );
    let builder = HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE);
    Some(response_with(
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
    ))
}

enum BlockedOutcome {
    RetryFitted,
    Respond(HttpResponse),
}

#[allow(clippy::too_many_arguments)]
fn handle_acquisition_blocked(
    data: &AppState,
    route: &Route,
    candidates: &[Route],
    kind: &str,
    wait: u32,
    single: bool,
    id: &str,
    job_class: &str,
    metered: bool,
    payload: &mut Option<Value>,
    context_tried: &mut Vec<(Route, Rejection)>,
    context_fitted: &mut bool,
    has_strictly_wider: bool,
) -> BlockedOutcome {
    if !context_tried.is_empty() {
        if !*context_fitted && !has_strictly_wider {
            if let Some((best_route, best_rejection, best_room)) =
                best_fitted_candidate(context_tried)
            {
                if let Some(value) = payload.as_mut() {
                    if value.is_object() {
                        context_budget::fit_completion(value, best_room, best_room);
                    }
                }
                *context_tried = vec![(best_route, best_rejection)];
                *context_fitted = true;
                return BlockedOutcome::RetryFitted;
            }
        }
        if let Some((_, rejection)) = context_tried.last() {
            return BlockedOutcome::Respond(rejection.response(id));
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
                data.reservations
                    .busy_blocker(candidates, &data.config, single);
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
        data,
        &denied,
        id,
        job_class,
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
    BlockedOutcome::Respond(json_error(id, status, error_type, &reason, &err_headers))
}

#[allow(clippy::too_many_arguments)]
fn log_context_rejection(
    data: &AppState,
    chosen: &Route,
    routed: &Value,
    rejection: &Rejection,
    id: &str,
    job_class: &str,
    metered: bool,
) {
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
    let extra: Vec<(&str, String)> = extra_owned
        .iter()
        .map(|(key, value)| (key.as_str(), value.clone()))
        .collect();
    log_gate_request(
        data,
        &denied,
        id,
        job_class,
        metered,
        Some(routed),
        rejection.status,
        Some(&rejection.message),
        denied.retry_after_s,
        &extra,
    );
}

fn sse_truncation_event(channel_name: &str) -> web::Bytes {
    let message = json!({
        "error": {
            "type": "upstream",
            "message": format!(
                "{}: stream ended before its completion marker",
                channel_name
            ),
        }
    })
    .to_string();
    web::Bytes::from(format!("\n\nevent: error\ndata: {}\n\n", message))
}

#[allow(clippy::too_many_arguments)]
fn build_sse_response(
    data: &AppState,
    response: reqwest::Response,
    status: u16,
    channel: &config::Channel,
    extra_headers: &[(String, String)],
    metered: bool,
    job_class: &str,
    started: Instant,
    attempt: Option<u64>,
    id: &str,
    effective_trace: &str,
    mut guard: ReservationGuard,
) -> HttpResponse {
    let mut stream_headers = extra_headers.to_vec();
    stream_headers.push(("Content-Type".into(), "text/event-stream".into()));
    stream_headers.push(("Cache-Control".into(), "no-cache".into()));
    let mut builder = HttpResponse::build(actix_web::http::StatusCode::from_u16(status).unwrap());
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
        job_class: job_class.to_string(),
        started,
        attempt,
        request_id: id.to_string(),
        trace_id: effective_trace.to_string(),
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
                    Some(sse_truncation_event(&state.channel_name))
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
                let chunk = sse_truncation_event(&state.channel_name);
                Some((Ok(chunk), state))
            }
        }
    });
    builder.streaming(body_stream)
}

async fn probe_candidate_warm_states(
    data: &AppState,
    candidates: &[Route],
) -> HashMap<String, bool> {
    let mut warm = HashMap::new();
    for candidate in candidates {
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
    warm
}

async fn proxy_inference(
    req: &HttpRequest,
    data: web::Data<AppState>,
    body: web::Bytes,
    id: &str,
    trace: Option<&str>,
) -> HttpResponse {
    let effective_trace = proxy::effective_trace_id(trace, id);
    let ValidatedInferenceRequest {
        path,
        full_path,
        task,
        job_class,
        mut payload,
        required_tier,
        metered,
        can_failover_pool,
    } = match validate_inference_request(req, &data, &body, id) {
        Ok(validated) => validated,
        Err(response) => return *response,
    };

    let mut context_tried: Vec<(Route, Rejection)> = Vec::new();
    let mut context_fitted = false;
    let mut failed_bases: HashSet<String> = HashSet::new();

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
            return route_error_response(
                &data,
                &route,
                id,
                &job_class,
                metered,
                payload.as_ref(),
                &reading_error,
            );
        }
        if let Some(response) =
            check_background_budget(&data, &route, id, &job_class, metered, payload.as_ref())
        {
            return response;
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
        let (candidates, has_strictly_wider) = match narrow_candidates_for_context_retry(
            candidates,
            &context_tried,
            &mut context_fitted,
            &mut payload,
            id,
        ) {
            NarrowedCandidates::Ready {
                candidates,
                has_strictly_wider,
            } => (candidates, has_strictly_wider),
            NarrowedCandidates::Respond(response) => return *response,
        };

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
        let ordered =
            !route.pool.is_empty() && data.config.model_pools.aliases.contains_key(&route.pool);
        let warm = probe_candidate_warm_states(&data, &candidates).await;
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
            match handle_acquisition_blocked(
                &data,
                &route,
                &candidates,
                kind,
                wait,
                single,
                id,
                &job_class,
                metered,
                &mut payload,
                &mut context_tried,
                &mut context_fitted,
                has_strictly_wider,
            ) {
                BlockedOutcome::RetryFitted => continue,
                BlockedOutcome::Respond(response) => return response,
            }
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
        chosen.warm =
            Some(!channel.on_demand() || warm.get(&channel.base).copied().unwrap_or(false));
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
            let counted = channel.context_window() > 0 && path == CHAT_COMPLETIONS_PATH;
            if counted {
                if let Err(rejection) = check_context(&data, req, id, &mut routed, &channel).await {
                    log_context_rejection(
                        &data, &chosen, &routed, &rejection, id, &job_class, metered,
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
                    if (rejection.kind == "context_unavailable"
                        || rejection.kind == "model_loading")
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
                        set_header(&mut extra_headers, "X-Power-Tokens", effective.to_string());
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
            return build_sse_response(
                &data,
                response,
                status,
                &channel,
                &extra_headers,
                metered,
                &job_class,
                started,
                attempt,
                id,
                &effective_trace,
                guard,
            );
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

pub(crate) async fn proxy_fallback(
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
            return unsupported_endpoint(&id);
        }
        return proxy_ungated(&req, &data, &id, &body).await;
    }
    if method == "POST" {
        if !proxy::is_supported_post_path(path) {
            return unsupported_endpoint(&id);
        }
        return proxy_inference(&req, data, body, &id, trace).await;
    }
    json_error(&id, 405, "bad_request", "method not allowed", &[])
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::configure;
    use crate::test_support::{
        chat_policy_json, json_reply, proxy_config, state, state_with_static_fetcher, StubReply,
        StubServer,
    };
    use actix_web::App;
    use std::sync::Mutex;
    use std::time::Duration;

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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let request = test::TestRequest::post()
            .uri("/v1/chat/completions")
            .insert_header(("Content-Type", "application/json"))
            .insert_header(("X-Request-ID", "proxy-1"))
            .set_payload(
                r#"{"model":"tiny","max_tokens":9000,"messages":[{"role":"user","content":"hi"}]}"#,
            )
            .to_request();
        let response = test::call_service(&app, request).await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(response.headers().get("X-Power-Tier").unwrap(), "large");
        assert_eq!(response.headers().get("X-Power-Model").unwrap(), "tiny");
        assert_eq!(
            response.headers().get("X-Power-Job-Class").unwrap(),
            "interactive"
        );
        assert_eq!(response.headers().get("X-Power-Tokens").unwrap(), "8192");
        assert_eq!(
            response.headers().get("X-Fluxibri-Channel").unwrap(),
            "text"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Request").unwrap(),
            "proxy-1"
        );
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
        assert!(inventory["aliases"]
            .as_array()
            .unwrap()
            .contains(&json!("swarm")));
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
            (
                "CHANNELS_JSON".into(),
                json!({
                    "text": {"base": stub_url + "/v1", "capability": "text", "draw_w": 20,
                             "models": ["tiny"]}
                })
                .to_string(),
            ),
            ("MODEL_SMALL".into(), "text:tiny".into()),
            ("MODEL_LARGE".into(), "text:tiny".into()),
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
                .set_payload(r#"{"model":"tiny","messages":[{"role":"user","content":"hi"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 503);
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "power"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Error-Code").unwrap(),
            "stale_signal"
        );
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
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
        let busy = if first.status().as_u16() == 429 {
            first
        } else {
            second
        };
        assert_eq!(busy.headers().get("Retry-After").unwrap(), "5");
        assert_eq!(
            busy.headers().get("X-Fluxibri-Error-Type").unwrap(),
            "capacity"
        );
        let body: Value = test::read_body_json(busy).await;
        assert_eq!(body["error"]["type"], "capacity");
        assert_eq!(body["error"]["message"], "all eligible model slots are busy");
        assert_eq!(stub.requests().len(), 1);
    }

    #[actix_web::test]
    async fn inference_proxy_streams_sse_and_marks_truncation() {
        use actix_web::test;
        let sse_body =
            b"data: {\"choices\":[{\"delta\":{\"content\":\"mor\"}}]}\n\ndata: [DONE]\n\n".to_vec();
        let stub = StubServer::start(move |_| StubReply {
            status: 200,
            headers: vec![("Content-Type".into(), "text/event-stream".into())],
            body: sse_body.clone(),
        });
        let stub_url = stub.url();
        let cfg = proxy_config(&[], &(stub_url + "/v1"));
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    r#"{"model":"tiny","stream":true,"messages":[{"role":"user","content":"hi"}]}"#,
                )
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("Content-Type").unwrap(),
            "text/event-stream"
        );
        assert_eq!(
            response.headers().get("X-Fluxibri-Channel").unwrap(),
            "text"
        );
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    r#"{"model":"tiny","stream":true,"messages":[{"role":"user","content":"hi"}]}"#,
                )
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
        assert_eq!(
            inventory["channels"][0]["last_outcome"],
            "upstream_truncated"
        );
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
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
    async fn chat_completions_pre_proxy_validation_never_wakes_upstream() {
        use actix_web::test;
        let stub = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let plant = StubServer::start(|_| {
            json_reply(
                200,
                json!({"pv_w": 0.0, "load_w": 120.0, "battery_soc": 10.0}),
            )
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
                (
                    br#"{"model":"x","messages":null}"#.as_slice(),
                    "non-empty messages array",
                ),
                (
                    br#"{"model":"x","messages":"hi"}"#.as_slice(),
                    "non-empty messages array",
                ),
                (
                    br#"{"model":"x","messages":[]}"#.as_slice(),
                    "non-empty messages array",
                ),
                (
                    br#"{"model":"x","messages":["hello"]}"#.as_slice(),
                    "must be a JSON object",
                ),
                (
                    br#"{"model":"x","messages":[null]}"#.as_slice(),
                    "must be a JSON object",
                ),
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
        assert!(
            stub.requests().is_empty(),
            "bad chat requests must never touch upstream"
        );
        assert!(
            plant.requests().is_empty(),
            "bad chat requests must fail before sampling energy"
        );
    }

    #[actix_web::test]
    async fn edge_cases_http_golden_contract() {
        use actix_web::test;

        let cold_text = StubServer::start(|req| {
            if req.path == "/healthz" {
                json_reply(
                    200,
                    json!({"status": "ok", "on_demand": true, "backend_running": false}),
                )
            } else {
                json_reply(
                    200,
                    json!({"choices": [{"message": {"content": "from-text"}}]}),
                )
            }
        });
        let rocm = StubServer::start(|_| {
            json_reply(
                200,
                json!({"choices": [{"message": {"content": "from-rocm"}}]}),
            )
        });
        let plant = StubServer::start(|_| {
            json_reply(
                200,
                json!({"pv_w": 1500.0, "load_w": 100.0, "battery_soc": 50.0}),
            )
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
            assert_eq!(
                r_models_json, expected_models,
                "/v1/models mismatch in mode={mode}"
            );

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
            for unsupported_path in [
                "/v1/messages",
                "/v1/messages/count_tokens",
                "/v1/responses",
            ] {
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
                    r_404
                        .headers()
                        .get("X-Fluxibri-Error-Type")
                        .unwrap()
                        .to_str()
                        .unwrap(),
                    "unsupported_endpoint"
                );
                assert_eq!(
                    r_404
                        .headers()
                        .get("X-Fluxibri-Error-Code")
                        .unwrap()
                        .to_str()
                        .unwrap(),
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
            assert_eq!(
                (r_ch, r_mod),
                ("rocm".to_string(), "rocm-large".to_string())
            );
        }
        assert!(
            cold_text.requests().iter().all(|req| req.path == "/healthz"),
            "cold on-demand text channel must never receive /v1/models or bad chat requests: {:?}",
            cold_text
                .requests()
                .iter()
                .map(|r| &r.path)
                .collect::<Vec<_>>()
        );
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
                pairs.push((
                    "ENERGY_ENDPOINT".into(),
                    "http://127.0.0.1:9100/energy".into(),
                ));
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
                pairs.push((
                    "ENERGY_ENDPOINT".into(),
                    "http://127.0.0.1:9100/energy".into(),
                ));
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
            assert!(
                ids.contains(&"chan-a:shared-model"),
                "mode={mode} ids={ids:?}"
            );
            assert!(
                ids.contains(&"chan-b:shared-model"),
                "mode={mode} ids={ids:?}"
            );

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
                    body["choices"][0]["message"]["content"], expected_content,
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
