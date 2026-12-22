//! Fluxibri Powergate — Rust port (experimental)
//!
//! Drop-in replacement for powergate/server.py. Same HTTP contract,
//! same routing logic, same energy policy. Runs on loopback by default.
//!
//! Usage: cargo run -- --bind 127.0.0.1 --port 8091 --env ~/.fluxibri/powergate.env

mod circuits;
mod config;
mod fleet;
mod policy;
mod routing;

use actix_web::{web, App, HttpResponse, HttpServer, middleware};
use config::GateConfig;
use policy::{Policy, Signals};
use std::env;
use std::sync::{Arc, Mutex};

#[derive(Clone)]
struct AppState {
    config: GateConfig,
    policy: Policy,
    circuits: Arc<circuits::Circuits>,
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

#[actix_web::main]
async fn main() -> std::io::Result<()> {
    let bind = env::var("POWERGATE_BIND").unwrap_or_else(|_| "127.0.0.1".to_string());
    let port: u16 = env::var("POWERGATE_PORT")
        .unwrap_or_else(|_| "8091".to_string())
        .parse()
        .unwrap_or(8091);

    let config = GateConfig::default();
    let policy = Policy::default();
    let circuits = Arc::new(circuits::Circuits::new(3, 30.0));

    let state = web::Data::new(AppState {
        config,
        policy,
        circuits,
    });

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
    .bind((bind.as_str(), port))?
    .run()
    .await
}
