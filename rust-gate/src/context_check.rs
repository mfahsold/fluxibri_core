//! Pre-flight worker context-window token counting, rejection payloads,
//! and overflow peer selection / completion-budget fitting.

use crate::http_util::{json_error, response_with};
use crate::upstream::send_upstream;
use crate::AppState;
use actix_web::{HttpRequest, HttpResponse};
use fluxibri_gate::config;
use fluxibri_gate::context_budget;
use fluxibri_gate::proxy;
use fluxibri_gate::routing::Route;
use serde_json::{json, Value};
use std::collections::HashSet;

const MAX_COUNT_REPLY_BYTES: usize = 4096;

#[derive(Clone, Debug)]
pub(crate) struct Rejection {
    pub(crate) status: u16,
    pub(crate) kind: String,
    pub(crate) message: String,
    pub(crate) details: serde_json::Map<String, Value>,
    pub(crate) headers: Vec<(String, String)>,
}

impl Rejection {
    pub(crate) fn answer_tokens(&self) -> i64 {
        self.details
            .get("answer_tokens")
            .and_then(Value::as_i64)
            .unwrap_or(0)
    }

    pub(crate) fn input_tokens(&self) -> Option<i64> {
        self.details.get("input_tokens").and_then(Value::as_i64)
    }

    pub(crate) fn response(&self, id: &str) -> HttpResponse {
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
    details.insert("context_window".into(), json!(channel.context_window()));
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

pub(crate) async fn check_context(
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

pub(crate) fn best_fitted_candidate(
    context_tried: &[(Route, Rejection)],
) -> Option<(Route, Rejection, i64)> {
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

pub(crate) enum NarrowedCandidates {
    Ready {
        candidates: Vec<Route>,
        has_strictly_wider: bool,
    },
    Respond(Box<HttpResponse>),
}

pub(crate) fn narrow_candidates_for_context_retry(
    mut candidates: Vec<Route>,
    context_tried: &[(Route, Rejection)],
    context_fitted: &mut bool,
    payload: &mut Option<Value>,
    id: &str,
) -> NarrowedCandidates {
    if context_tried.is_empty() {
        return NarrowedCandidates::Ready {
            candidates,
            has_strictly_wider: false,
        };
    }
    if *context_fitted {
        return NarrowedCandidates::Ready {
            candidates: vec![context_tried[0].0.clone()],
            has_strictly_wider: false,
        };
    }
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
    let has_strictly_wider = !wider.is_empty();
    candidates = if wider.is_empty() { untried } else { wider };
    if candidates.is_empty() {
        if let Some((best_route, _best_rejection, best_room)) = best_fitted_candidate(context_tried)
        {
            if let Some(value) = payload.as_mut() {
                if value.is_object() {
                    context_budget::fit_completion(value, best_room, best_room);
                }
            }
            *context_fitted = true;
            return NarrowedCandidates::Ready {
                candidates: vec![best_route],
                has_strictly_wider,
            };
        }
        if let Some((_, rejection)) = context_tried.last() {
            return NarrowedCandidates::Respond(Box::new(rejection.response(id)));
        }
        return NarrowedCandidates::Respond(Box::new(json_error(
            id,
            503,
            "context_unavailable",
            "the selected worker has no context window for this request",
            &[],
        )));
    }
    NarrowedCandidates::Ready {
        candidates,
        has_strictly_wider,
    }
}

#[cfg(test)]
mod tests {
    use crate::configure;
    use crate::test_support::{chat_policy_json, json_reply, state, StubServer};
    use actix_web::{web, App};
    use fluxibri_gate::config;
    use serde_json::{json, Value};
    use std::sync::{Arc, Mutex};
    use std::thread;
    use std::time::Duration;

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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#,
                )
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("X-Fluxibri-Channel").unwrap(),
            "text"
        );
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#,
                )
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
            (
                "MODEL_POOLS_JSON".into(),
                r#"{"small":[{"model":"edge:peer","tools":[]}]}"#.into(),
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
                    r#"{"model":"fluxibri-small","messages":[{"role":"user","content":"ping"}]}"#,
                )
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("X-Fluxibri-Channel").unwrap(),
            "edge"
        );
        let narrow_requests = narrow.requests();
        assert_eq!(
            narrow_requests
                .iter()
                .map(|r| r.path.as_str())
                .collect::<Vec<_>>(),
            vec!["/v1/responses/input_tokens"]
        );
        let count_body: Value = serde_json::from_slice(&narrow_requests[0].body).unwrap();
        assert_eq!(count_body["model"], "tiny");
        assert!(count_body["input"].is_array());
        let wide_requests = wide.requests();
        assert_eq!(
            wide_requests
                .iter()
                .map(|r| r.path.as_str())
                .collect::<Vec<_>>(),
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
            (
                "MODEL_POOLS_JSON".into(),
                r#"{"large":[{"model":"peer:big-b","tools":[]}]}"#.into(),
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
                .set_payload(r#"{"model":"agent","max_tokens":8192,"messages":[{"role":"user","content":"long synthesis"}]}"#)
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("X-Fluxibri-Channel").unwrap(),
            "text"
        );
        assert_eq!(response.headers().get("X-Power-Tokens").unwrap(), "692");
        let primary_requests = primary.requests();
        assert_eq!(
            primary_requests
                .iter()
                .map(|r| r.path.as_str())
                .collect::<Vec<_>>(),
            vec![
                "/v1/chat/completions/input_tokens",
                "/v1/chat/completions/input_tokens",
                "/v1/chat/completions",
            ]
        );
        let peer_requests = peer.requests();
        assert_eq!(
            peer_requests
                .iter()
                .map(|r| r.path.as_str())
                .collect::<Vec<_>>(),
            vec!["/v1/chat/completions/input_tokens"]
        );
        let forwarded: Value =
            serde_json::from_slice(primary_requests[2].body.as_slice()).unwrap();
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let request = || {
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#,
                )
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
        assert_eq!(
            response.headers().get("X-Fluxibri-Channel").unwrap(),
            "text"
        );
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let response = test::call_service(
            &app,
            test::TestRequest::post()
                .uri("/v1/chat/completions")
                .insert_header(("Content-Type", "application/json"))
                .set_payload(
                    r#"{"model":"text:tiny","messages":[{"role":"user","content":"ping"}]}"#,
                )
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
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
        assert_eq!(
            count_body["chat_template_kwargs"],
            json!({"enable_thinking": false})
        );
    }
}
