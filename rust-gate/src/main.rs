//! Fluxibri Powergate — Rust port (experimental)
//!
//! Reads the real plant exporter with freshness checks and reports the
//! policy decision, but it does not proxy inference or hold reservations yet.
//! Not a replacement for the production gate.
//!
//! Usage: cargo run -- --experimental --bind 127.0.0.1 --port 18091

use actix_web::{middleware, web, App, HttpResponse, HttpServer};
use fluxibri_gate::circuits::Circuits;
use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::meter::{seconds_to_midnight, EnergyMeter};
use fluxibri_gate::policy::{refusal_code, surplus_w, Decision};
use fluxibri_gate::sampler::{PowerReading, Sampler};
use serde_json::{json, Value};
use std::collections::HashMap;
use std::env;
use std::sync::Arc;

const VOICE_POWER_BUSY: &str = "not enough surplus for voice alongside active model requests";

struct AppState {
    config: GateConfig,
    circuits: Arc<Circuits>,
    sampler: Arc<Sampler>,
    energy: Arc<EnergyMeter>,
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
    let age_s = reading.age.map(|age| (age * 10.0).round() / 10.0);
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
    if config.channel_for_capability("voice").is_some() && !config.voice_model.is_empty() {
        let mut voice = policy.decide_voice(signals, &config.voice_model);
        let busy = false;
        let fits = policy.voice_draw_w <= surplus_w(signals, policy);
        let image_busy = false;
        voice = policy.with_signal_freshness(&voice, stale);
        if voice.allowed && (image_busy || !fits) {
            voice.allowed = false;
            voice.seconds = 0;
            if !fits {
                voice.reason = VOICE_POWER_BUSY.to_string();
            }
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
    data: web::Data<AppState>,
    query: web::Query<HashMap<String, String>>,
) -> HttpResponse {
    let wanted = query
        .get("class")
        .map(String::as_str)
        .unwrap_or("interactive");
    if wanted != "interactive" && wanted != "background" {
        return HttpResponse::BadRequest().json(json!({
            "error": {
                "type": "job_class",
                "message": "class must be interactive or background",
            }
        }));
    }
    HttpResponse::Ok().json(power_payload(&data, wanted).await)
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
    HttpResponse::Ok().json(json!({
        "channels": chans,
        "voice_busy": false,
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
    });

    let bind = state.config.bind.clone();
    let port = state.config.port;

    eprintln!(
        "EXPERIMENTAL ONLY: real energy admission is wired, but inference proxying and reservations are missing. Not production-ready."
    );
    println!(
        "Experimental Rust gate scaffold listening on {}:{}",
        bind, port
    );

    HttpServer::new(move || {
        App::new()
            .app_data(state.clone())
            .wrap(middleware::Logger::default())
            .route("/healthz", web::get().to(healthz))
            .route("/power", web::get().to(power))
            .route("/channels", web::get().to(channels))
            .route("/v1/models", web::get().to(models))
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
}
