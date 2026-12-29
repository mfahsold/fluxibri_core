//! `fluxibri-energy-exporter`: bare-metal `/energy` v2 renewable-grid exporter binary.

use fluxibri_energy_exporter::cache::{default_clock, default_fetcher, GridEnergyCache};
use fluxibri_energy_exporter::cli::{parse_args, CliAction};
use fluxibri_energy_exporter::server::{bind_listener, serve_loop};
use serde_json::json;
use std::env;
use std::process::ExitCode;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Arc;

static STOPPING: AtomicBool = AtomicBool::new(false);

extern "C" fn handle_signal(_sig: libc::c_int) {
    STOPPING.store(true, Ordering::SeqCst);
}

fn install_signal_handlers() {
    unsafe {
        libc::signal(libc::SIGINT, handle_signal as *const () as libc::sighandler_t);
        libc::signal(libc::SIGTERM, handle_signal as *const () as libc::sighandler_t);
    }
}

fn main() -> ExitCode {
    let args: Vec<String> = env::args().skip(1).collect();
    let cfg = match parse_args(args) {
        Ok(CliAction::Help(text)) => {
            print!("{text}");
            return ExitCode::SUCCESS;
        }
        Ok(CliAction::Run(cfg)) => cfg,
        Err(err) => {
            eprintln!("configuration error: {err}");
            return ExitCode::from(2);
        }
    };

    let cache = match GridEnergyCache::new(
        cfg.sources,
        cfg.cache_s,
        cfg.max_age_s,
        cfg.timeout_s,
        cfg.default_load_w,
        default_fetcher(),
        default_clock(),
    ) {
        Ok(c) => Arc::new(c),
        Err(err) => {
            eprintln!("configuration error: {err}");
            return ExitCode::from(2);
        }
    };

    if cfg.once {
        return match cache.snapshot(None) {
            Ok((Some(snap), _)) => {
                println!("{}", snap.to_json());
                ExitCode::SUCCESS
            }
            Ok((None, errors)) => {
                eprintln!(
                    "{}",
                    json!({"error": "stale_upstream", "sources_failed": errors.len()})
                );
                ExitCode::from(1)
            }
            Err(_) => {
                eprintln!("{}", json!({"error": "stale_upstream", "sources_failed": 1}));
                ExitCode::from(1)
            }
        };
    }

    let (listener, addr) = match bind_listener(&cfg.host, cfg.port) {
        Ok(pair) => pair,
        Err(err) => {
            eprintln!("bind error: {err}");
            return ExitCode::from(1);
        }
    };

    install_signal_handlers();
    let host_display = if cfg.host.contains(':') {
        format!("[{}]", cfg.host)
    } else {
        cfg.host.clone()
    };
    println!(
        "grid energy exporter listening on http://{}:{}/energy",
        host_display,
        addr.port()
    );

    let stop = Arc::new(AtomicBool::new(false));
    let stop_flag = stop.clone();
    // Bridge POSIX signal flag into serve_loop's Arc<AtomicBool> cleanly.
    let watcher = std::thread::spawn(move || {
        while !stop_flag.load(Ordering::Relaxed) {
            if STOPPING.load(Ordering::Relaxed) {
                stop_flag.store(true, Ordering::SeqCst);
                break;
            }
            std::thread::sleep(std::time::Duration::from_millis(25));
        }
    });

    let res = serve_loop(listener, cache, stop.clone());
    stop.store(true, Ordering::SeqCst);
    let _ = watcher.join();

    if let Err(err) = res {
        eprintln!("server error: {err}");
        return ExitCode::from(1);
    }
    ExitCode::SUCCESS
}
