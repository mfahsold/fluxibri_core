//! Passive inspection endpoints (`/healthz`, `/power`, `/channels`, `/network`),
//! `/v1/models` list augmentation, and active in-flight request summaries.

use crate::http_util::{
    attach_trace_header, budget_block, collect_signals, request_id, request_trace_id, send_json,
};
use crate::voice_api::{VOICE_IMAGE_BUSY, VOICE_POWER_BUSY};
use crate::AppState;
use actix_web::{web, HttpRequest, HttpResponse};
use fluxibri_gate::config;
use fluxibri_gate::fleet::{auto_concurrency, worker_free_slots, Worker};
use fluxibri_gate::policy::{refusal_code, surplus_w, Decision};
use fluxibri_gate::routing::SWARM_ROUTE;
use fluxibri_gate::sampler::mono_now;
use serde_json::{json, Value};
use std::collections::{BTreeSet, HashMap};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::Mutex;
use std::time::Instant;

#[derive(Clone)]
pub(crate) struct ActiveRequest {
    pub(crate) id: String,
    pub(crate) requested: String,
    pub(crate) channel: String,
    pub(crate) model: String,
    pub(crate) pool: String,
    pub(crate) required_tier: String,
    pub(crate) warm: bool,
    pub(crate) phase: &'static str,
    pub(crate) started: Instant,
    pub(crate) surplus_w: Option<f64>,
    pub(crate) rejected: Vec<String>,
}

#[derive(Default)]
pub(crate) struct ActiveRequests {
    next_key: AtomicU64,
    entries: Mutex<HashMap<u64, ActiveRequest>>,
}

impl ActiveRequests {
    pub(crate) fn insert(&self, req: ActiveRequest) -> u64 {
        let key = self.next_key.fetch_add(1, Ordering::Relaxed) + 1;
        self.entries.lock().unwrap().insert(key, req);
        key
    }

    pub(crate) fn set_phase(&self, key: u64, phase: &'static str) {
        if let Some(entry) = self.entries.lock().unwrap().get_mut(&key) {
            entry.phase = phase;
        }
    }

    pub(crate) fn remove(&self, key: u64) {
        self.entries.lock().unwrap().remove(&key);
    }

    pub(crate) fn snapshot(&self) -> Vec<Value> {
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

pub(crate) async fn healthz(req: HttpRequest, data: web::Data<AppState>) -> HttpResponse {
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

fn code_or_null(decision: &Decision) -> Value {
    if decision.allowed {
        Value::Null
    } else {
        Value::String(refusal_code(&decision.reason).to_string())
    }
}

pub(crate) async fn power_payload(state: &AppState, wanted: &str) -> Value {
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

pub(crate) async fn power(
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

pub(crate) async fn channel_inventory(data: &AppState) -> Value {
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

pub(crate) async fn channels(req: HttpRequest, data: web::Data<AppState>) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    attach_trace_header(
        send_json(&id, 200, channel_inventory(&data).await),
        trace.as_deref(),
    )
}

pub(crate) async fn network(req: HttpRequest, data: web::Data<AppState>) -> HttpResponse {
    let id = request_id(&req);
    let trace = request_trace_id(&req);
    attach_trace_header(
        send_json(&id, 200, data.config.network_profile.active()),
        trace.as_deref(),
    )
}

pub(crate) fn augment_models_list(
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
    let mut seen: BTreeSet<String> = list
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
                if let Some(accelerator) = channel.accelerator.as_deref().filter(|v| !v.is_empty())
                {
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
                let mut extra_routed: BTreeSet<String> = BTreeSet::new();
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
                    push_model(
                        format!("{}:{}", ch.name, model),
                        "fluxibri-channel",
                        Some(ch),
                    );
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

#[cfg(test)]
mod tests {
    use super::*;
    use crate::configure;
    use crate::test_support::{
        chat_policy_json, json_reply, proxy_config, state, state_with_static_fetcher, StubReply,
        StubServer,
    };
    use actix_web::App;
    use fluxibri_gate::warm_probe::WarmProbe;
    use std::sync::atomic::AtomicBool;
    use std::sync::Arc;
    use std::time::Duration;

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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
        let response = test::call_service(
            &app,
            test::TestRequest::get()
                .uri("/v1/models")
                .insert_header(("X-Request-ID", "models-1"))
                .to_request(),
        )
        .await;
        assert_eq!(response.status().as_u16(), 200);
        assert_eq!(
            response.headers().get("X-Fluxibri-Request").unwrap(),
            "models-1"
        );
        let body: Value = test::read_body_json(response).await;
        assert_eq!(body["data"][0]["id"], "tiny");
        let sent = stub.requests();
        assert_eq!(sent.len(), 1);
        assert_eq!(sent[0].method, "GET");
        assert_eq!(sent[0].path, "/v1/models");
    }

    #[actix_web::test]
    async fn healthz_channels_network_and_image_get_match_gate_shapes() {
        use actix_web::test;
        let stub = StubServer::start(|_| json_reply(200, json!({"ok": true})));
        let stub_url = stub.url();
        let cfg = proxy_config(&[], &(stub_url + "/v1"));
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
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
        assert_eq!(
            network.headers().get("X-Fluxibri-Request").unwrap(),
            "net-1"
        );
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(state(cfg))).configure(configure))
                .await;

        for uri in ["/v1/models", "/v1/models?verbose=1"] {
            let response =
                test::call_service(&app, test::TestRequest::get().uri(uri).to_request()).await;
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
        let rewritten_headers =
            json!([["Content-Type", "application/json"], ["X-Upstream", "ok"]]);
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
            (
                vec![0xff, 0xfe, 0x00],
                json!({"headers": unchanged_headers, "raw": [255, 254, 0]}),
            ),
            (
                b"not json".to_vec(),
                json!({"headers": unchanged_headers, "raw": b"not json".to_vec()}),
            ),
            (
                b"[]".to_vec(),
                json!({"headers": unchanged_headers, "json": []}),
            ),
            (
                br#"{"object":"list"}"#.to_vec(),
                json!({"headers": unchanged_headers, "json": {"object": "list"}}),
            ),
            (
                br#"{"object":"list","data":"bad"}"#.to_vec(),
                json!({"headers": unchanged_headers, "json": {"object": "list", "data": "bad"}}),
            ),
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
            assert_eq!(
                rust_val, *expected,
                "augment_models_list mismatch on case {idx}"
            );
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
        assert_eq!(
            by_name["gpu-text"],
            ("fluxibri-server", "fluxibri-server", false)
        );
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
        let app =
            test::init_service(App::new().app_data(web::Data::new(st)).configure(configure)).await;

        let resp = test::call_service(
            &app,
            test::TestRequest::get()
                .uri("/v1/models")
                .insert_header(("X-Request-ID", "cold-models"))
                .to_request(),
        )
        .await;
        assert_eq!(resp.status().as_u16(), 200);
        assert_eq!(
            resp.headers().get("X-Fluxibri-Request").unwrap(),
            "cold-models"
        );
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
}
