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

mod cli;
mod context_check;
mod forward;
mod http_util;
mod inventory;
mod upstream;
mod voice_api;

#[cfg(test)]
mod test_support;

use actix_web::{middleware, web, App, HttpServer};
use fluxibri_gate::circuits::Circuits;
use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::fleet::LatencyTracker;
use fluxibri_gate::meter::{ChannelLedger, EnergyMeter};
use fluxibri_gate::proxy;
use fluxibri_gate::reservations::Reservations;
use fluxibri_gate::sampler::Sampler;
use fluxibri_gate::warm_probe::WarmProbe;
use inventory::ActiveRequests;
use std::collections::HashMap;
use std::env;
use std::sync::{Arc, Mutex};

pub(crate) struct AppState {
    pub(crate) config: GateConfig,
    pub(crate) circuits: Arc<Circuits>,
    pub(crate) sampler: Arc<Sampler>,
    pub(crate) energy: Arc<EnergyMeter>,
    pub(crate) reservations: Arc<Reservations>,
    pub(crate) ledger: Arc<ChannelLedger>,
    pub(crate) latencies: Arc<LatencyTracker>,
    pub(crate) wanted: Arc<Mutex<HashMap<String, u64>>>,
    pub(crate) active: Arc<ActiveRequests>,
    pub(crate) client: reqwest::Client,
    pub(crate) warm_probe: Arc<WarmProbe>,
    pub(crate) production: bool,
}

pub(crate) fn configure(cfg: &mut web::ServiceConfig) {
    cfg.app_data(web::PayloadConfig::new(proxy::MAX_REQUEST_BODY_BYTES))
        .route("/healthz", web::get().to(inventory::healthz))
        .route("/power", web::get().to(inventory::power))
        .route("/channels", web::get().to(inventory::channels))
        .route("/network", web::get().to(inventory::network))
        .route("/v1/session", web::post().to(voice_api::session_start))
        .route(
            "/v1/session/renew",
            web::post().to(voice_api::session_renew),
        )
        .route("/v1/session/end", web::post().to(voice_api::session_end))
        .route(
            "/v1/session/{grant_id}",
            web::get().to(voice_api::session_status),
        )
        .default_service(web::to(forward::proxy_fallback));
}

async fn serve(args: cli::Args) -> std::io::Result<()> {
    // Load config from --env file (powergate.env style), env vars win.
    let (pairs, env_file_path) = cli::load_config_pairs(&args, None).map_err(cli::invalid)?;
    let has_explicit_port = args.port.is_some()
        || pairs.iter().any(|(key, _)| key == "POWERGATE_PORT");
    let network_override = args.network_path.as_deref().map(std::path::Path::new);
    let mut config =
        config::config_from_pairs_with_options(&pairs, env_file_path.as_deref(), network_override)
            .map_err(cli::invalid)?;
    if let Some(port) = args.port {
        config.port = port;
    } else if args.experimental && !has_explicit_port {
        config.port = 18091;
    }
    if let Some(bind) = args.bind {
        config.bind = bind;
    }
    cli::validate_isolation(&config, args.production)?;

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
    let args = match cli::parse_args(env::args().skip(1)) {
        Ok(args) => args,
        Err(err) => {
            eprintln!("fluxibri-gate: {err}");
            return std::process::ExitCode::from(2);
        }
    };
    if args.check {
        let (code, stdout_text, stderr_text) = cli::run_check(&args, None);
        if !stdout_text.is_empty() {
            print!("{stdout_text}");
        }
        if !stderr_text.is_empty() {
            eprint!("{stderr_text}");
        }
        return std::process::ExitCode::from(code as u8);
    }
    if args.eval_policy {
        return std::process::ExitCode::from(cli::run_eval_policy() as u8);
    }
    if args.eval_fleet {
        return std::process::ExitCode::from(cli::run_eval_fleet() as u8);
    }
    match actix_web::rt::System::new().block_on(serve(args)) {
        Ok(()) => std::process::ExitCode::SUCCESS,
        Err(err) => {
            eprintln!("fluxibri-gate: {err}");
            std::process::ExitCode::FAILURE
        }
    }
}
