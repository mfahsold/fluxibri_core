//! Fluxibri Powergate — Rust port (experimental)
//!
//! Drop-in replacement for powergate/server.py. Same HTTP contract,
//! same routing logic, same energy policy. Runs on loopback by default.
//!
//! Usage: cargo run -- --bind 127.0.0.1 --port 8091 --env ~/.fluxibri/powergate.env

use actix_web::{web, App, HttpResponse, HttpServer, middleware};
use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::policy::{Policy, Signals};
use fluxibri_gate::circuits::Circuits;
use std::env;
use std::sync::Arc;

#[derive(Clone)]
struct AppState {
    config: GateConfig,
    policy: Policy,
    circuits: Arc<fluxibri_gate::circuits::Circuits>,
}

async fn healthz(data: web::Data<AppState>) -> HttpResponse {
    HttpResponse::Ok().json(serde_json::json!({
        "status": "ok",
        "mode": data.config.mode,
        "image": true,
    }))
}

async fn power(data: web::Data<AppState>) -> HttpResponse {
    let signals = Signals::default();
    let decision = data.policy.decide(&signals, "interactive");
    HttpResponse::Ok().json(serde_json::json!({
        "mode": data.config.mode,
        "source": "development",
        "signals": {
            "pv_w": signals.pv_w,
            "load_w": signals.load_w,
            "battery_soc": signals.battery_soc,
            "battery_charge_w": signals.battery_charge_w,
            "price_eur_kwh": signals.price_eur_kwh,
        },
        "decision": {
            "allowed": decision.allowed,
            "tier": decision.tier,
            "model": decision.model,
            "max_tokens": decision.max_tokens,
            "reason": decision.reason,
            "retry_after_s": decision.retry_after_s,
            "surplus_w": decision.surplus_w,
            "seconds": 0,
            "job_class": "interactive",
        },
        "trend": {
            "w_per_min": null,
            "samples": 0,
            "window_s": 0,
        },
    }))
}

async fn channels(data: web::Data<AppState>) -> HttpResponse {
    let chans: serde_json::Map<String, serde_json::Value> = data
        .config
        .channels
        .iter()
        .map(|(k, v)| {
            (
                k.clone(),
                serde_json::json!({
                    "base": v.base,
                    "capability": v.capability,
                    "draw_w": v.draw_w,
                    "models": v.models,
                    "circuit_open": data.circuits.wait_seconds(k, now_s()) > 0,
                }),
            )
        })
        .collect();
    HttpResponse::Ok().json(serde_json::json!({
        "channels": chans,
        "voice_busy": false,
    }))
}

async fn models() -> HttpResponse {
    HttpResponse::Ok().json(serde_json::json!({
        "models": [],
        "object": "list",
    }))
}

fn now_s() -> f64 {
    use std::time::{SystemTime, UNIX_EPOCH};
    match SystemTime::now().duration_since(UNIX_EPOCH) {
        Ok(d) => d.as_secs() as f64,
        Err(_) => 0.0,
    }
}

fn parse_args() -> std::io::Result<(Option<String>, Option<u16>)> {
    let args: Vec<String> = env::args().collect();
    let mut env_path = None;
    let mut port_override = None;
    let mut i = 1;
    while i < args.len() {
        if args[i] == "--env" && i + 1 < args.len() {
            env_path = Some(args[i + 1].clone());
            i += 2;
        } else if args[i] == "--port" && i + 1 < args.len() {
            port_override = Some(args[i + 1].parse::<u16>().unwrap());
            i += 2;
        } else if args[i] == "--bind" && i + 1 < args.len() {
            i += 2;
        } else {
            i += 1;
        }
    }
    Ok((env_path, port_override))
}

#[actix_web::main]
async fn main() -> std::io::Result<()> {
    // Load config from --env file (powergate.env style), env vars win.
    let (env_path, port_override) = parse_args()?;
    let mut config = {
        let mut cfg = GateConfig::default();
        if let Some(path) = &env_path {
            if let Ok(pairs) = config::load_env_file(path) {
                cfg = config::config_from_pairs(&pairs);
            }
        }
        config::merge_env(cfg)
    };
    if let Some(port) = port_override {
        config.port = port;
    }

    let policy = config.policy.clone();
    let circuits = Arc::new(Circuits::new(3, 30.0));

    let state = web::Data::new(AppState {
        config,
        policy,
        circuits,
    });

    let bind = state.config.bind.clone();
    let port = state.config.port;

    println!("Fluxibri Powergate (Rust) listening on {}:{}", bind, port);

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
