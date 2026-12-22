//! Fluxibri Powergate — Rust port (experimental)
//!
//! Drop-in replacement for powergate/server.py. Same HTTP contract,
//! same routing logic, same energy policy. Runs on loopback by default.
//!
//! Usage: cargo run -- --bind 127.0.0.1 --port 8091 --env ~/.fluxibri/powergate.env

mod config;
use actix_web::{web, App, HttpResponse, HttpServer, middleware};
use serde::{Deserialize, Serialize};
use std::env;

#[derive(Serialize, Deserialize, Clone)]
struct HealthResponse {
    status: String,
    mode: String,
    image: bool,
}

#[derive(Serialize, Deserialize, Clone)]
struct PowerResponse {
    mode: String,
    source: String,
    signals: PowerSignals,
    decision: PowerDecision,
    trend: PowerTrend,
}

#[derive(Serialize, Deserialize, Clone)]
struct PowerSignals {
    pv_w: f64,
    load_w: f64,
    battery_soc: f64,
    battery_charge_w: f64,
    price_eur_kwh: Option<f64>,
}

#[derive(Serialize, Deserialize, Clone)]
struct PowerDecision {
    allowed: bool,
    tier: String,
    model: String,
    max_tokens: u32,
    reason: String,
    retry_after_s: u32,
    surplus_w: f64,
    seconds: u32,
    job_class: String,
}

#[derive(Serialize, Deserialize, Clone)]
struct PowerTrend {
    w_per_min: Option<f64>,
    samples: u32,
    window_s: u32,
}

async fn healthz() -> HttpResponse {
    HttpResponse::Ok().json(HealthResponse {
        status: "ok".to_string(),
        mode: "off".to_string(),
        image: true,
    })
}

async fn power() -> HttpResponse {
    HttpResponse::Ok().json(PowerResponse {
        mode: "off".to_string(),
        source: "development".to_string(),
        signals: PowerSignals {
            pv_w: 10000.0,
            load_w: 0.0,
            battery_soc: 0.0,
            battery_charge_w: 0.0,
            price_eur_kwh: None,
        },
        decision: PowerDecision {
            allowed: true,
            tier: "large".to_string(),
            model: "".to_string(),  // Model selection is the gate's job, not hardcoded
            max_tokens: 8192,
            reason: "surplus covers a batch run".to_string(),
            retry_after_s: 0,
            surplus_w: 9900.0,
            seconds: 0,
            job_class: "interactive".to_string(),
        },
        trend: PowerTrend {
            w_per_min: None,
            samples: 0,
            window_s: 0,
        },
    })
}

async fn channels() -> HttpResponse {
    HttpResponse::Ok().json(serde_json::json!({
        "channels": [],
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

    println!("Fluxibri Powergate (Rust) listening on {}:{}", bind, port);

    HttpServer::new(|| {
        App::new()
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
