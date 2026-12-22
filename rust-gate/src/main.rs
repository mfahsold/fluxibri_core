//! Fluxibri Powergate — Rust port (experimental)
//!
//! Reads the real plant exporter with freshness checks, reports the policy
//! decision and holds voice session grants. It does not proxy inference yet.
//! Not a replacement for the production gate.
//!
//! Usage: cargo run -- --experimental --bind 127.0.0.1 --port 18091

use actix_web::{middleware, web, App, HttpRequest, HttpResponse, HttpServer};
use fluxibri_gate::circuits::Circuits;
use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::meter::{seconds_to_midnight, EnergyMeter};
use fluxibri_gate::policy::{refusal_code, surplus_w, Decision};
use fluxibri_gate::reservations::Reservations;
use fluxibri_gate::sampler::{PowerReading, Sampler};
use serde_json::{json, Value};
use std::collections::HashMap;
use std::env;
use std::sync::Arc;

const VOICE_POWER_BUSY: &str = "not enough surplus for voice alongside active model requests";
const VOICE_IMAGE_BUSY: &str = "a local image render is in progress";

struct AppState {
    config: GateConfig,
    circuits: Arc<Circuits>,
    sampler: Arc<Sampler>,
    energy: Arc<EnergyMeter>,
    reservations: Arc<Reservations>,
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

async fn healthz(data: web::Data<AppState>) -> HttpResponse {
    HttpResponse::Ok().json(json!({
        "status": "experimental",
        "mode": data.config.mode,
        "image": data.config.channel_for_capability("image").is_some(),
        "production_ready": false,
    }))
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
    let mut payload = json!({
        "mode": config.mode,
        "source": reading.source,
        "production_ready": false,
        "signals": signals,
        "decision": decision,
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
    let wanted = query
        .get("class")
        .map(String::as_str)
        .unwrap_or("interactive");
    if wanted != "interactive" && wanted != "background" {
        return send_json(
            &id,
            400,
            json!({
                "error": {
                    "type": "job_class",
                    "message": "class must be interactive or background",
                }
            }),
        );
    }
    send_json(&id, 200, power_payload(&data, wanted).await)
}

fn expired_session(id: &str, _grant_id: &str) -> HttpResponse {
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
    let id = request_id(&req);
    let payload = parse_body(&body);
    let object = payload.as_ref().and_then(Value::as_object);
    let capability = match object.and_then(|map| map.get("capability")) {
        None => "voice".to_string(),
        Some(Value::String(value)) => value.clone(),
        Some(value) => value.to_string(),
    };
    if capability != "voice" {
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
        return response_with(
            &id,
            HttpResponse::build(actix_web::http::StatusCode::SERVICE_UNAVAILABLE),
            json!({"error": {"type": "session", "message": "no voice channel configured"}}),
            &[("Retry-After", "3600".to_string())],
        );
    };
    if config.voice_model.is_empty() {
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
    let payload = parse_body(&body);
    let grant_id = payload_string(&payload, "grant_id");
    let released = data.reservations.end_voice(&grant_id);
    send_json(&id, 200, json!({"ok": true, "released": released}))
}

async fn session_status(
    req: HttpRequest,
    data: web::Data<AppState>,
    grant_id: web::Path<String>,
) -> HttpResponse {
    let id = request_id(&req);
    let Some(grant) = data.reservations.voice_grant(&grant_id) else {
        return send_json(
            &id,
            410,
            json!({
                "error": {
                    "type": "grant",
                    "message": "no such grant or expired",
                }
            }),
        );
    };
    send_json(
        &id,
        200,
        json!({
            "alive": true,
            "capability": "voice",
            "model": grant.model,
            "seconds_left": grant.seconds_left(),
            "tts_tier": grant.tts_tier,
        }),
    )
}

async fn channels(data: web::Data<AppState>) -> HttpResponse {
    let chans: serde_json::Map<String, Value> = data
        .config
        .channels
        .iter()
        .map(|(k, v)| {
            (
                k.clone(),
                json!({
                    "base": v.base,
                    "capability": v.capability,
                    "draw_w": v.draw_w,
                    "models": v.models,
                    "circuit_open": data.circuits.wait_seconds(k, now_s()) > 0,
                }),
            )
        })
        .collect();
    let (_, voice_busy) = data.reservations.snapshot();
    HttpResponse::Ok().json(json!({
        "channels": chans,
        "voice_busy": voice_busy,
    }))
}

async fn models() -> HttpResponse {
    HttpResponse::Ok().json(json!({
        "models": [],
        "object": "list",
    }))
}

fn now_s() -> f64 {
    use std::time::{SystemTime, UNIX_EPOCH};
    match SystemTime::now().duration_since(UNIX_EPOCH) {
        Ok(d) => d.as_secs_f64(),
        Err(_) => 0.0,
    }
}

#[derive(Debug, Default)]
struct Args {
    experimental: bool,
    env_path: Option<String>,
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
            "--env" => {
                result.env_path = Some(
                    args.next()
                        .filter(|v| !v.starts_with("--") && !v.is_empty())
                        .ok_or_else(|| invalid("--env requires a path"))?,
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
    if !result.experimental {
        return Err(invalid(
            "Rust gate is incomplete; pass --experimental for isolated testing only",
        ));
    }
    Ok(result)
}

fn validate_isolation(config: &GateConfig) -> std::io::Result<()> {
    if config.port == 8091 {
        return Err(invalid(
            "experimental scaffold cannot use the production port 8091",
        ));
    }
    let loopback = config.bind == "localhost"
        || config
            .bind
            .parse::<std::net::IpAddr>()
            .map(|ip| ip.is_loopback())
            .unwrap_or(false);
    if !loopback {
        return Err(invalid(
            "experimental scaffold requires a loopback --bind address",
        ));
    }
    Ok(())
}

fn configure(cfg: &mut web::ServiceConfig) {
    cfg.route("/healthz", web::get().to(healthz))
        .route("/power", web::get().to(power))
        .route("/channels", web::get().to(channels))
        .route("/v1/models", web::get().to(models))
        .route("/v1/session", web::post().to(session_start))
        .route("/v1/session/renew", web::post().to(session_renew))
        .route("/v1/session/end", web::post().to(session_end))
        .route("/v1/session/{grant_id}", web::get().to(session_status));
}

#[actix_web::main]
async fn main() -> std::io::Result<()> {
    // Load config from --env file (powergate.env style), env vars win.
    let args = parse_args(env::args().skip(1))?;
    let mut config = {
        let mut pairs = if let Some(path) = &args.env_path {
            config::load_env_file(path)
                .map_err(|e| invalid(format!("cannot read --env file: {e}")))?
        } else {
            Vec::new()
        };
        pairs.extend(config::env_pairs().map_err(invalid)?);
        config::config_from_pairs(&pairs).map_err(invalid)?
    };
    if let Some(port) = args.port {
        config.port = port;
    }
    if let Some(bind) = args.bind {
        config.bind = bind;
    }
    // This scaffold is not a gate. Never take the standard production port
    // or expose the development-only diagnostic responses on the network.
    validate_isolation(&config)?;

    let circuits = Arc::new(Circuits::new(3, 30.0));
    let sampler = Arc::new(Sampler::new(
        config.energy_endpoint.clone(),
        config.energy_timeout,
        config.energy_ttl,
        config.energy_stale_max,
        config.policy.clone(),
    ));
    let state = web::Data::new(AppState {
        config,
        circuits,
        sampler,
        energy: Arc::new(EnergyMeter::default()),
        reservations: Arc::new(Reservations::new()),
    });

    let bind = state.config.bind.clone();
    let port = state.config.port;

    eprintln!(
        "EXPERIMENTAL ONLY: real energy admission and voice session grants are wired, but inference proxying and model-slot reservations are missing. Not production-ready."
    );
    println!(
        "Experimental Rust gate scaffold listening on {}:{}",
        bind, port
    );

    HttpServer::new(move || {
        App::new()
            .app_data(state.clone())
            .wrap(middleware::Logger::default())
            .configure(configure)
    })
    .bind((bind, port))?
    .run()
    .await
}

#[cfg(test)]
mod tests {
    use super::*;
    use fluxibri_gate::telemetry::signals_from;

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
        AppState {
            config,
            circuits: Arc::new(Circuits::new(3, 30.0)),
            sampler,
            energy: Arc::new(EnergyMeter::default()),
            reservations: Arc::new(Reservations::new()),
        }
    }

    #[test]
    fn startup_requires_an_explicit_experimental_flag() {
        assert!(args(&[]).is_err());
        assert!(args(&["--experimental"]).is_ok());
    }

    #[test]
    fn validates_cli_and_honours_bind_and_port() {
        let parsed = args(&["--experimental", "--bind", "127.0.0.2", "--port", "8123"]).unwrap();
        assert_eq!(parsed.bind.as_deref(), Some("127.0.0.2"));
        assert_eq!(parsed.port, Some(8123));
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
    fn explicit_missing_env_file_is_an_error() {
        let parsed = args(&["--experimental", "--env", "/nonexistent/fluxibri-env"]).unwrap();
        assert!(config::load_env_file(parsed.env_path.as_deref().unwrap()).is_err());
    }

    #[test]
    fn refuses_production_port_and_non_loopback_bind() {
        let mut cfg = GateConfig::default();
        assert!(validate_isolation(&cfg).is_ok());
        cfg.port = 8091;
        assert!(validate_isolation(&cfg).is_err());
        cfg.port = 18091;
        cfg.bind = "0.0.0.0".into();
        assert!(validate_isolation(&cfg).is_err());
        cfg.bind = "127.0.0.2".into();
        assert!(validate_isolation(&cfg).is_ok());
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
}
