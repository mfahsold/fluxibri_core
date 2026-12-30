//! Native layout regression checks, run on the AppKit main thread.

use crate::{App, Delegate, EnergyTone, Incoming, Request, Tab, VoicePhase, json, rect, session, string};
use objc2::rc::Retained;
use objc2::{ClassType, MainThreadMarker, MainThreadOnly, msg_send};
use objc2_app_kit::*;
use objc2_foundation::{NSData, NSDataBase64EncodingOptions, NSDictionary, NSPoint, NSSize};
use std::ffi::c_void;
use std::path::{Path, PathBuf};
use std::sync::Arc;
use std::time::{Duration, Instant};

#[link(name = "CoreFoundation", kind = "framework")]
unsafe extern "C" {
    static kCFRunLoopDefaultMode: *const c_void;
    fn CFRunLoopRunInMode(mode: *const c_void, seconds: f64, return_after_source: u8) -> i32;
}

unsafe extern "C" {
    fn dispatch_time(when: u64, delta: i64) -> u64;
    fn dispatch_after_f(
        when: u64,
        queue: *const c_void,
        context: *mut c_void,
        work: extern "C" fn(*mut c_void),
    );
}

pub fn fit_button(button: &NSButton) -> session::Result<()> {
    let actual = button.frame().size;
    let needed = button.fittingSize();
    if actual.width + 0.5 < needed.width || actual.height + 0.5 < needed.height {
        return Err(format!(
            "{} needs {needed:?}, has {actual:?}",
            button.title()
        ));
    }
    Ok(())
}

fn fit_label(label: &NSTextField) -> session::Result<()> {
    let actual = label.frame().size;
    let needed = label.intrinsicContentSize();
    if actual.width + 0.5 < needed.width || actual.height + 0.5 < needed.height {
        return Err(format!(
            "{} needs {needed:?}, has {actual:?}",
            label.stringValue()
        ));
    }
    Ok(())
}

fn snapshot(
    view: &NSView,
    folder: Option<&Path>,
    name: &str,
    dark: bool,
    mtm: MainThreadMarker,
) -> session::Result<()> {
    let Some(folder) = folder else {
        return Ok(());
    };
    let bounds = view.bounds();
    let owner = view.window().filter(|window| window.contentView().as_deref() == Some(view));
    let window = unsafe {
        NSWindow::initWithContentRect_styleMask_backing_defer(
            NSWindow::alloc(mtm),
            bounds,
            NSWindowStyleMask::Borderless,
            NSBackingStoreType::Buffered,
            false,
        )
    };
    let appearance = NSAppearance::appearanceNamed(unsafe {
        if dark {
            NSAppearanceNameDarkAqua
        } else {
            NSAppearanceNameAqua
        }
    });
    window.setAppearance(appearance.as_deref());
    // Sample the system appearance against a native opaque backing surface.
    let backdrop = NSBox::new(mtm);
    backdrop.setBoxType(NSBoxType::Custom);
    backdrop.setContentViewMargins(NSSize::new(0.0, 0.0));
    backdrop.setBorderWidth(0.0);
    backdrop.setFillColor(&NSColor::windowBackgroundColor());
    backdrop.setFrame(rect(0.0, 0.0, bounds.size.width, bounds.size.height));
    backdrop.setContentView(Some(view));
    window.setContentView(Some(&backdrop));
    backdrop.layoutSubtreeIfNeeded();
    let bitmap = backdrop
        .bitmapImageRepForCachingDisplayInRect(bounds)
        .ok_or("Could not capture the AppKit view.")?;
    backdrop.cacheDisplayInRect_toBitmapImageRep(bounds, &bitmap);
    backdrop.setContentView(None);
    if let Some(owner) = owner {
        owner.setContentView(Some(view));
        view.setFrame(bounds);
    }
    let png = unsafe {
        bitmap.representationUsingType_properties(NSBitmapImageFileType::PNG, &NSDictionary::new())
    }
    .ok_or("Could not encode the layout check.")?;
    std::fs::write(folder.join(name), unsafe { png.as_bytes_unchecked() })
        .map_err(|error| error.to_string())
}

pub fn run(output: Option<&Path>) -> session::Result<()> {
    if let Some(folder) = output {
        std::fs::create_dir_all(folder).map_err(|error| error.to_string())?;
    }
    let mtm = MainThreadMarker::new().ok_or("Run layout checks on the main thread.")?;
    let delegate: Retained<Delegate> = unsafe { msg_send![Delegate::alloc(mtm), init] };
    let mut app = App::new(&delegate, mtm, crate::workspace_height(None));
    let mut network = crate::network_settings::Window::new(&app.window, delegate.as_ref(), mtm);
    network.finish_load(Ok(json!({"mode": "tailscale", "hosts": {
        "worker.local": "100.100.10.20",
    }})));
    network.finish(Ok("Tailscale is connected.\nOne worker is reachable.".into()));
    network.check_layout()?;
    let network_view = network.window.contentView().ok_or("Network Settings has no content view.")?;
    snapshot(&network_view, output, "network.png", false, mtm)?;
    snapshot(&network_view, output, "network-dark.png", true, mtm)?;
    let mut dossier = crate::dossier_settings::Window::new(&app.window, delegate.as_ref(), mtm);
    dossier.finish_load(Ok(json!({
        "mode": "auto",
        "max_words": 50000,
        "max_chars": 300000,
        "max_sections": 64,
        "section_words": 0,
        "words_per_page": 350,
        "parallel_workers": 3,
        "swarm_model": "fleet",
        "summary": "Up to 50,000 words (~142 pages) / 300,000 chars, 64 sections (auto), mode auto (3 workers via fleet).",
    })));
    dossier.check_layout()?;
    let dossier_view = dossier.window.contentView().ok_or("Dossiers & Swarm has no content view.")?;
    snapshot(&dossier_view, output, "dossier.png", false, mtm)?;
    snapshot(&dossier_view, output, "dossier-dark.png", true, mtm)?;
    let mut system = crate::system_overview::Window::new(&app.window, delegate.as_ref(), mtm);
    system.finish(Ok(json!({
        "version": 1,
        "health": "ok",
        "energy": {
            "available": true,
            "development": false,
            "simulated": false,
            "pv_w": 1840.0,
            "load_w": 420.0,
            "surplus_w": 1420.0,
            "battery_soc": 78.0,
            "allowed": { "text": true, "voice": true, "vision": true },
            "voice_busy": false,
            "used_wh": 24.5,
            "budget_wh": 200.0
        },
        "cluster": {
            "ok": true,
            "devices": [
                {
                    "name": "local-gpu",
                    "capability": "text",
                    "state": "ready",
                    "models": ["default"],
                    "inflight": 0,
                    "max_inflight": 2,
                    "draw_w": 12.0
                },
                {
                    "name": "image",
                    "capability": "image",
                    "state": "standby",
                    "models": ["default"],
                    "inflight": 0
                }
            ],
            "totals": { "devices": 2, "ready": 1, "standby": 1, "online": 1, "offline": 0 },
            "swarm": { "nodes": 4, "online_nodes": 3 }
        },
        "activity": {
            "queue": { "pending": 1, "finished": 8 },
            "active_conversations": 1
        },
        "notes": ["on_demand_devices"]
    })));
    system.check_layout()?;
    let system_view = system.window.contentView().ok_or("System Overview has no content view.")?;
    snapshot(&system_view, output, "system-overview.png", false, mtm)?;
    snapshot(&system_view, output, "system-overview-dark.png", true, mtm)?;

    let mut memory = crate::memory_inspector::Window::new(&app.window, &delegate, mtm);
    memory.finish_load(Ok(json!({
        "list": {
            "capsule_rev": "a1b2c3d4e5f60718293a4b5c6d7e8f9011223344556677889900aabbccddeeff",
            "total": 3,
            "facts": [
                {
                    "fact_id": "f_1122334455667788",
                    "scope": "household",
                    "category": "preference",
                    "text": "Keep daily replies concise and skip introductory filler.",
                    "source_kind": "user_explicit",
                    "trust": "user",
                    "source_ref": "ask",
                    "pinned_carrier": true
                },
                {
                    "fact_id": "f_2233445566778899",
                    "scope": "household",
                    "category": "correction",
                    "text": "Electricity tariff updated to 31 cents per kWh.",
                    "source_kind": "user_correction",
                    "trust": "user",
                    "source_ref": "voice",
                    "pinned_carrier": false
                },
                {
                    "fact_id": "f_3344556677889900",
                    "scope": "private",
                    "category": "profile",
                    "text": "Personal calendar notes remain restricted to private scope.",
                    "source_kind": "user_explicit",
                    "trust": "user",
                    "source_ref": "ask",
                    "pinned_carrier": true
                }
            ]
        },
        "inspect": {
            "capsule_rev": "a1b2c3d4e5f60718293a4b5c6d7e8f9011223344556677889900aabbccddeeff",
            "index_health": {
                "facts_live": 3,
                "facts_retired": 1,
                "facts_pinned": 2,
                "events_total": 5,
                "snapshots_count": 2,
                "degraded_mode": "fts5_only",
                "fts_consistent": true
            }
        }
    })));
    memory.finish_inspect(Ok(json!({
        "fact": {
            "fact_id": "f_1122334455667788",
            "text": "Keep daily replies concise and skip introductory filler.",
            "source_ref": "ask",
            "trust": "user"
        },
        "evidence_span": {
            "quote": "Remember: Keep daily replies concise and skip introductory filler."
        },
        "quote_sha256_valid": true,
        "fact_id_valid": true,
        "lineage": [{}]
    })));
    memory.check_layout()?;
    let memory_view = memory
        .window
        .contentView()
        .ok_or("Memory Inspector has no content view.")?;
    snapshot(&memory_view, output, "memory-inspector.png", false, mtm)?;
    snapshot(&memory_view, output, "memory-inspector-dark.png", true, mtm)?;

    let mut models = crate::models_settings::Window::new(&app.window, delegate.as_ref(), mtm);
    models.finish_load(Ok(json!({
        "inventory": {
            "gate_reachable": true,
            "gate_mode": "on",
            "power_source": "solar",
            "busy": false,
            "busy_reason": "",
            "tiers": {
                "small": "edge-a:small-4b",
                "large": "gpu-box:large-12b",
                "vision": "local-mlx:vision-12b",
                "voice": "voice:chain"
            },
            "client_prefs": {
                "runtime_model": "agent",
                "dossier_swarm_model": "swarm"
            },
            "channels": [
                {
                    "name": "edge-a",
                    "capability": "text",
                    "energy_class": "low",
                    "host_group": "edge",
                    "family": "family-a",
                    "accelerator": "npu",
                    "size_class": "small",
                    "base": "http://127.0.0.1:8080",
                    "models": ["small-4b"],
                    "routes": ["edge-a:small-4b"],
                    "draw_w": 11.0,
                    "context_window": 16384,
                    "max_inflight": 2,
                    "inflight": 0,
                    "on_demand": false,
                    "text_only": true,
                    "backend_running": true,
                    "energy": "solar",
                    "circuit_open": false,
                    "latency_ms": 210.0,
                    "enable_thinking": false,
                    "local_worker_service": null,
                    "remote_deploy_hint": "scripts/deploy.py --host edge-a"
                },
                {
                    "name": "gpu-box",
                    "capability": "text",
                    "energy_class": "high",
                    "host_group": "gpu",
                    "family": "family-a",
                    "accelerator": "gpu",
                    "size_class": "medium",
                    "base": "http://127.0.0.1:8088",
                    "models": ["large-12b"],
                    "routes": ["gpu-box:large-12b"],
                    "draw_w": 75.0,
                    "context_window": 16384,
                    "max_inflight": 2,
                    "inflight": 1,
                    "on_demand": true,
                    "text_only": true,
                    "backend_running": true,
                    "energy": "solar",
                    "circuit_open": false,
                    "latency_ms": 340.0,
                    "enable_thinking": true,
                    "local_worker_service": null,
                    "remote_deploy_hint": "scripts/deploy.py --host gpu-box"
                },
                {
                    "name": "local-mlx",
                    "capability": "vision",
                    "energy_class": "medium",
                    "host_group": "workstation",
                    "family": "family-b",
                    "accelerator": "apple",
                    "size_class": "large",
                    "base": "http://127.0.0.1:8090",
                    "models": ["vision-12b"],
                    "routes": ["local-mlx:vision-12b"],
                    "draw_w": 18.0,
                    "context_window": 8192,
                    "max_inflight": 1,
                    "inflight": 0,
                    "on_demand": true,
                    "text_only": false,
                    "backend_running": false,
                    "energy": "solar",
                    "circuit_open": false,
                    "latency_ms": 480.0,
                    "enable_thinking": false,
                    "local_worker_service": "vision",
                    "remote_deploy_hint": null
                },
                {
                    "name": "local-gguf",
                    "capability": "text",
                    "energy_class": "low",
                    "host_group": "workstation",
                    "family": "family-a",
                    "accelerator": "apple",
                    "size_class": "medium",
                    "base": "http://127.0.0.1:8095",
                    "models": ["compact-9b"],
                    "routes": ["local-gguf:compact-9b"],
                    "draw_w": 14.0,
                    "context_window": 16384,
                    "max_inflight": 2,
                    "inflight": 0,
                    "on_demand": true,
                    "text_only": true,
                    "backend_running": false,
                    "energy": "solar",
                    "circuit_open": false,
                    "latency_ms": 290.0,
                    "enable_thinking": false,
                    "local_worker_service": "code",
                    "remote_deploy_hint": null
                }
            ],
            "aliases": {
                "agent": [{"model": "gpu-box:large-12b", "floor": "large", "quality_rank": 0, "role": "primary", "text_only": true}],
                "fleet": [
                    {"model": "gpu-box:large-12b", "floor": "large", "quality_rank": 0, "role": "primary", "text_only": true},
                    {"model": "local-gguf:compact-9b", "floor": "small", "quality_rank": 1, "role": "local", "text_only": true},
                    {"model": "edge-a:small-4b", "floor": "small", "quality_rank": 2, "role": "balanced", "text_only": true}
                ],
                "swarm": [{"model": "local-gguf:compact-9b", "floor": "small", "quality_rank": 0, "role": "parallel", "text_only": true}]
            },
            "local_workers": [
                {
                    "service": "vision",
                    "label": "com.fluxibri.vision",
                    "display_name": "Unified Vision & MLX",
                    "port": 8090,
                    "kind": "mlx",
                    "active_pack": "vision-pack-12b-4bit",
                    "active_alias": "vision-12b",
                    "max_kv_size": 32768,
                    "installed": true,
                    "running": true,
                    "rollback_available": true
                },
                {
                    "service": "code",
                    "label": "com.fluxibri.code",
                    "display_name": "Local GGUF Worker",
                    "port": 8095,
                    "kind": "gguf",
                    "active_pack": "compact-9b-q4.gguf",
                    "active_alias": "compact-9b",
                    "max_kv_size": 16384,
                    "installed": true,
                    "running": false,
                    "rollback_available": true
                },
                {
                    "service": "pilot",
                    "label": "com.fluxibri.pilot",
                    "display_name": "Local MLX Text Pilot",
                    "port": 8099,
                    "kind": "mlx",
                    "active_pack": "text-pack-8b-4bit",
                    "active_alias": "text-pilot-8b",
                    "max_kv_size": 16384,
                    "installed": true,
                    "running": false,
                    "rollback_available": false
                }
            ],
            "local_packs": [
                {"id": "vision-pack-12b-4bit", "kind": "mlx", "path": "/models/vision-12b", "size_gb": 7.4, "verified_weights": true},
                {"id": "text-pack-8b-4bit", "kind": "mlx", "path": "/models/text-8b", "size_gb": 4.9, "verified_weights": true},
                {"id": "compact-9b-q4.gguf", "kind": "gguf", "path": "/models/compact-9b.gguf", "size_gb": 5.6, "verified_weights": true},
                {"id": "fast-4b-q4.gguf", "kind": "gguf", "path": "/models/fast-4b.gguf", "size_gb": 2.7, "verified_weights": true}
            ],
            "rollback_available": {"gate": true, "vision": true, "code": true, "pilot": false},
            "summary": "Powergate on (solar) · 4 channels (2 warm) · 3 local Mac workers · 4 verified local packs."
        },
        "history": {
            "runs": [
                {
                    "run_id": "b_20261227_01",
                    "profile": "standard",
                    "results": [
                        {
                            "route": "gpu-box:large-12b",
                            "channel": "gpu-box",
                            "served_model": "large-12b",
                            "thinking_mode": "off",
                            "passed": 6,
                            "total": 6,
                            "pass_rate": 1.0,
                            "cold_start_ms": 0.0,
                            "ttft_ms_p50": 165.0,
                            "lat_p50_ms": 1140.0,
                            "lat_p95_ms": 1520.0,
                            "decode_tok_s": 58.4,
                            "draw_w": 75.0,
                            "energy_wh_per_req": 0.024,
                            "http_errors": 0,
                            "power_mode": "on",
                            "power_source": "solar",
                            "status": "ok",
                            "error": ""
                        },
                        {
                            "route": "edge-a:small-4b",
                            "channel": "edge-a",
                            "served_model": "small-4b",
                            "thinking_mode": "off",
                            "passed": 5,
                            "total": 6,
                            "pass_rate": 0.833,
                            "cold_start_ms": 0.0,
                            "ttft_ms_p50": 110.0,
                            "lat_p50_ms": 790.0,
                            "lat_p95_ms": 1020.0,
                            "decode_tok_s": 39.2,
                            "draw_w": 11.0,
                            "energy_wh_per_req": 0.002,
                            "http_errors": 0,
                            "power_mode": "on",
                            "power_source": "solar",
                            "status": "ok",
                            "error": ""
                        },
                        {
                            "route": "local-gguf:compact-9b",
                            "channel": "local-gguf",
                            "served_model": "compact-9b",
                            "thinking_mode": "on",
                            "passed": 5,
                            "total": 6,
                            "pass_rate": 0.833,
                            "cold_start_ms": 1820.0,
                            "ttft_ms_p50": 310.0,
                            "lat_p50_ms": 1680.0,
                            "lat_p95_ms": 2210.0,
                            "decode_tok_s": 34.1,
                            "draw_w": 14.0,
                            "energy_wh_per_req": 0.007,
                            "http_errors": 0,
                            "power_mode": "on",
                            "power_source": "solar",
                            "status": "ok",
                            "error": ""
                        }
                    ]
                }
            ],
            "rankings": {
                "swarm": [
                    {
                        "route": "gpu-box:large-12b",
                        "pass_rate": 1.0,
                        "eb_score": 0.912,
                        "lcb95": 0.824,
                        "decode_tok_s": 58.4,
                        "lat_p50_ms": 1140.0,
                        "wh_per_req": 0.024,
                        "pareto": true,
                        "win_prob": 0.62
                    },
                    {
                        "route": "edge-a:small-4b",
                        "pass_rate": 0.833,
                        "eb_score": 0.805,
                        "lcb95": 0.691,
                        "decode_tok_s": 39.2,
                        "lat_p50_ms": 790.0,
                        "wh_per_req": 0.002,
                        "pareto": true,
                        "win_prob": 0.24
                    },
                    {
                        "route": "local-gguf:compact-9b",
                        "pass_rate": 0.833,
                        "eb_score": 0.788,
                        "lcb95": 0.672,
                        "decode_tok_s": 34.1,
                        "lat_p50_ms": 1680.0,
                        "wh_per_req": 0.007,
                        "pareto": false,
                        "win_prob": 0.14
                    }
                ]
            },
            "proposed_aliases": {
                "swarm": [{"model": "gpu-box:large-12b", "floor": "large", "quality_rank": 1}],
                "solar_eco": [{"model": "edge-a:small-4b", "floor": "small", "quality_rank": 1}],
                "fast_chat": [{"model": "edge-a:small-4b", "floor": "small", "quality_rank": 1}]
            },
            "summary": "3 routes ranked from run b_20261227_01 · 2 Pareto-optimal candidates."
        }
    })));
    models.check_layout()?;
    let models_view = models
        .window
        .contentView()
        .ok_or("Models & Benchmarks has no content view.")?;
    models.select_tab(0);
    snapshot(&models_view, output, "models-routing.png", false, mtm)?;
    snapshot(&models_view, output, "models-routing-dark.png", true, mtm)?;
    // Verify live fleet priority rank reordering via ▲ / ▼ buttons.
    models.move_fleet_row(1, -1);
    models.check_layout()?;
    models.move_fleet_row(0, 1);
    models.select_tab(1);
    snapshot(&models_view, output, "models-benchmarks.png", false, mtm)?;
    snapshot(&models_view, output, "models-benchmarks-dark.png", true, mtm)?;
    models.select_tab(2);
    snapshot(&models_view, output, "models-local-workers.png", false, mtm)?;
    snapshot(&models_view, output, "models-local-workers-dark.png", true, mtm)?;

    // Verify Studio Glossy Ask empty state (4 responsive starter cards, unified titlebar clearance,
    // clickable Power header pill -> System Overview, Models quick pill in nav, collapsed idle voice).
    app.mic_picker.removeAllItems();
    app.mic_picker
        .addItemWithTitle(&string("Default microphone"));
    app.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 1950.0, "battery_soc": 82.0},
            "decision": {"allowed": true, "surplus_w": 1240.0},
            "burst": {"allowed": true, "min_surplus_w": 500.0},
            "voice": {"allowed": true}
        },
        "system": {
            "cluster": {
                "ok": true,
                "totals": {
                    "devices": 5,
                    "online": 4,
                    "busy": 0,
                    "standby": 1,
                    "offline": 0,
                    "inflight": 0,
                    "total_slots": 8
                }
            }
        }
    }))));
    app.layout();
    if app.energy_bar.frame().origin.y < 28.0 - 0.5 {
        return Err("Top energy pill must clear macOS traffic lights (>= 28 pt).".into());
    }
    if app.energy_hit.frame() != app.energy_bar.frame()
        || app.energy_hit.tag() != crate::SYSTEM_OVERVIEW
    {
        return Err("Top energy pill must be directly clickable to open System Overview.".into());
    }
    if app.models_button.tag() != crate::MODELS_SETTINGS || app.models_button.isHidden() {
        return Err("Models quick pill must sit in the top navigation row.".into());
    }
    if app.voice_card.isDescendantOf(&app.root) || !app.microphone.isHidden() {
        return Err("Idle voice strip must stay collapsed when Voice is inactive.".into());
    }
    if app.welcome.scroll.isHidden() || !app.empty.isHidden() {
        return Err("Empty Ask timeline must show the Studio Glossy welcome surface.".into());
    }
    app.welcome.check_layout()?;
    let empty_cards = app.welcome.card_frames();
    if (empty_cards[0].origin.y - empty_cards[1].origin.y).abs() > 0.5 {
        return Err("Ask welcome starter cards must render in a 2x2 grid at standard width.".into());
    }
    fit_button(&app.models_button)?;
    fit_button(&app.palette_button)?;
    fit_button(&app.composer_voice)?;
    snapshot(&app.root, output, "ask-empty.png", false, mtm)?;
    snapshot(&app.root, output, "ask-empty-dark.png", true, mtm)?;
    app.set_size(crate::MIN_WIDTH, 560.0);
    app.welcome.check_layout()?;
    let narrow_cards = app.welcome.card_frames();
    if narrow_cards[1].origin.y <= narrow_cards[0].max().y - 0.5 {
        return Err("Ask welcome starter cards must wrap cleanly to 1 column at 456 pt width.".into());
    }
    snapshot(&app.root, output, "ask-empty-narrow.png", false, mtm)?;
    app.set_size(crate::WIDTH, crate::workspace_height(None));

    app.set_energy(
        "Waiting for power",
        "1430 W solar · +880 W surplus",
        Some("The household is using the available budget."),
        Some(1430.0),
        Some(880.0),
        EnergyTone::Waiting,
    );
    app.live.append("You", "Does it wait?", true, None, mtm);
    let short = app
        .live
        .last_card_frame()
        .ok_or("The short question is missing.")?;
    app.live.append(
        "You",
        "What did the installer say about when a queued task starts?",
        true,
        None,
        mtm,
    );
    let long = app
        .live
        .last_card_frame()
        .ok_or("The long question is missing.")?;
    if short.size.width + 70.0 >= long.size.width || (short.max().x - long.max().x).abs() > 0.5 {
        return Err(
            "Question cards should grow with text and align to the same right edge.".into(),
        );
    }
    app.live.append("Fluxibri", "The scheduler starts the task when enough power and a local worker are available.\n\nYou can open the finished result later, even while the system is waiting for power.", false, None, mtm);
    app.set_notes(vec![crate::Note {
        session: "test".into(),
        file: "Solar demo notes.md".into(),
    }]);
    app.copy_text = "A saved answer.".into();
    app.feedback("Choose a file inside one of Fluxibri's local document folders. Open Diagnostics to check which folders are available.");
    app.layout();
    fit_button(&app.models_button)?;
    fit_button(&app.palette_button)?;
    fit_button(&app.composer_voice)?;
    fit_button(&app.notes_button)?;
    fit_label(&app.energy)?;
    fit_label(&app.energy_values)?;
    if app.models_button.frame().min().x < app.new_chat.frame().max().x + crate::GAP - 0.5
        || app.palette_button.frame().min().x < app.models_button.frame().max().x + crate::GAP - 0.5
        || app.more.frame().min().x < app.palette_button.frame().max().x + crate::GAP - 0.5
        || (app.palette_button.frame().origin.y - app.navigation.frame().origin.y).abs() > 0.5
    {
        return Err("The top Models and ⌘K buttons must align cleanly between New chat and More.".into());
    }
    if let Some(surface) = &app.notice.surface {
        let sf = surface.frame();
        let sc = app.notice.scroll.frame();
        if surface.isHidden()
            || sc.min().x < sf.min().x
            || sc.max().x > sf.max().x + 0.5
            || sc.min().y < sf.min().y
            || sc.max().y > sf.max().y + 0.5
        {
            return Err("Notice glass pill surface must wrap the notice scroll view cleanly.".into());
        }
    } else {
        return Err("Main workspace Notice must use the glass pill banner.".into());
    }
    if app.voice_card.isDescendantOf(&app.root)
        || !app.voice_title.isHidden()
        || !app.mic_picker.isHidden()
        || app.composer_voice.isHidden()
        || app.notes_button.isHidden()
    {
        return Err(
            "Idle Ask must collapse the voice strip and keep Voice + Notes cleanly inside the composer.".into(),
        );
    }
    if app.send.isEnabled() {
        return Err("An empty composer should keep its primary action disabled.".into());
    }
    let editor = app.input.frame();
    let attach = app.attach.frame();
    let cvoice = app.composer_voice.frame();
    let notes_btn = app.notes_button.frame();
    let send = app.send.frame();
    if (editor.mid().y - send.mid().y).abs() > 0.5
        || send.origin.y != attach.origin.y
        || cvoice.origin.y != attach.origin.y
        || notes_btn.origin.y != attach.origin.y
        || attach.max().x >= cvoice.min().x
        || cvoice.max().x >= notes_btn.min().x
        || notes_btn.max().x >= editor.min().x
        || editor.max().x >= send.min().x
    {
        return Err("The composer and its buttons (Attach, Voice, Notes, Input, Ask) must share one row without overlap.".into());
    }
    snapshot(&app.root, output, "ask.png", false, mtm)?;
    snapshot(&app.root, output, "ask-dark.png", true, mtm)?;
    app.set_size(crate::MIN_WIDTH, 540.0);
    fit_button(&app.models_button)?;
    fit_button(&app.palette_button)?;
    fit_button(&app.composer_voice)?;
    fit_button(&app.notes_button)?;
    app.navigation.check_tabs_fit()?;
    snapshot(&app.root, output, "ask-narrow.png", false, mtm)?;
    app.set_size(crate::WIDTH, crate::workspace_height(None));

    app.idle_voice_detail = Some("Microphone in use");
    app.layout();
    if !app
        .composer_voice
        .toolTip()
        .is_some_and(|tip| tip.to_string().contains("Microphone in use"))
    {
        return Err("The idle composer Voice button tooltip must surface voice availability.".into());
    }
    app.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": false},
        "power": {"reachable": true, "source": "simulated", "decision": {"allowed": true}}
    }))));
    fit_label(&app.energy)?;
    app.toggle_voice();
    if app.voice.is_some() {
        return Err("Voice setup must be reported before requesting the microphone.".into());
    }
    app.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {"reachable": true, "decision": {"allowed": true}, "voice": {"allowed": true}}
    }))));
    app.feedback("");

    let preview = Path::new(env!("CARGO_MANIFEST_DIR")).join("../docs/assets/social-card.png");
    let preview_root = preview.canonicalize().map_err(|error| error.to_string())?;
    app.handle_reply(
        Request::Attach(preview.clone()),
        json!({"document_roots": []}),
    );
    if app.draft.is_some() {
        return Err("The app attached a file without an approved document folder.".into());
    }
    app.handle_reply(
        Request::Attach(preview.clone()),
        json!({"document_roots": [preview_root.parent()]}),
    );
    app.layout();
    let image = app.preview.frame();
    let timeline = app.live.scroll.frame();
    if app.preview.isHidden()
        || !app.send.isEnabled()
        || image.origin.y < timeline.origin.y + timeline.size.height
        || image.origin.y + image.size.height > app.input.frame().origin.y
    {
        return Err("An attached image preview must fit between the timeline and composer.".into());
    }
    snapshot(&app.root, output, "ask-attachment.png", false, mtm)?;
    app.draft = None;

    app.voice = Some(Arc::new(session::Voice::new()));
    app.phase.local = "permission".into();
    app.layout();
    fit_label(&app.voice_title)?;
    if !app.mute_mic.isHidden() {
        return Err("The microphone button must wait until the input is open.".into());
    }
    app.phase = VoicePhase {
        local: "ready".into(),
        input: "External USB studio microphone and multi-channel audio interface".into(),
        mic: 0.6,
        manual_enabled: true,
        ..VoicePhase::default()
    };
    app.layout();
    fit_button(&app.microphone)?;
    fit_button(&app.mute_mic)?;
    fit_button(&app.capture)?;
    fit_label(&app.voice_title)?;
    let stop = app.microphone.frame();
    let mute = app.mute_mic.frame();
    let capture = app.capture.frame();
    let meter = app.voice_meter.frame();
    if !app.voice_card.isDescendantOf(&app.root)
        || app.mic_picker.isHidden()
        || app.mute_mic.isHidden()
        || !app.mute_mic.isEnabled()
        || mute.origin.y != stop.origin.y
        || mute.max().x >= stop.origin.x
        || app.voice_title.frame().max().x >= mute.origin.x
        || app.capture.isHidden()
        || !app.voice_synthesis.isHidden()
        || !app.input.isHidden()
        || !app.attach.isHidden()
        || !app.composer_voice.isHidden()
        || capture.origin.x != stop.origin.x
        || app.mic_picker.frame().max().x >= capture.origin.x
        || meter.origin.x != app.voice_title.frame().origin.x
        || meter.max().x >= capture.origin.x
        || app.voice_card.frame().max().y > app.live.scroll.frame().origin.y + 0.5
    {
        return Err("Expanded active Voice strip must align mic picker, spectrum meter, and controls above the timeline.".into());
    }
    app.phase.muted = true;
    app.layout();
    fit_label(&app.voice_title)?;
    fit_button(&app.mute_mic)?;
    if !app.voice_meter.isHidden()
        || !app.capture.isHidden()
        || app.capture.isEnabled()
        || app.voice_title.stringValue().to_string() != "Microphone muted"
        || app.mute_mic.title().to_string() != "Unmute mic"
    {
        return Err("Muting must show its state and disable microphone capture.".into());
    }
    app.phase.stage = "processing".into();
    app.layout();
    fit_label(&app.voice_title)?;
    app.phase.stage = "speaking".into();
    app.layout();
    if app.voice_title.stringValue().to_string() != "Speaking"
        || app.voice_status.stringValue().to_string() != "Microphone muted"
    {
        return Err("Muting must leave reply progress visible.".into());
    }
    app.phase.muted = false;
    app.phase.stage.clear();
    app.layout();
    for (tier, model, label) in [
        ("economy", "voice-eco", "Economy voice"),
        ("quality", "voice-hd", "Quality voice"),
    ] {
        let selection = session::SpeechVoice::from_status(&json!({
            "tts_voice": {"tier": tier, "model": model}
        }))
        .ok_or("The client must read the worker selected for speech.")?;
        app.voice_event(crate::VoiceEvent::SpeechVoice(selection));
        let synthesis = app.voice_synthesis.frame();
        if app.voice_synthesis.isHidden()
            || app.voice_synthesis.stringValue().to_string() != label
            || synthesis.origin.x < app.voice_meter.frame().max().x
            || synthesis.max().x > capture.origin.x
        {
            return Err("The speech tier must fit alongside the microphone spectrum meter.".into());
        }
        fit_label(&app.voice_synthesis)?;
    }
    app.copy_text.clear();
    app.layout();
    app.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 2180.0, "battery_soc": 82.0},
            "decision": {"allowed": true, "surplus_w": 1540.0},
            "burst": {"allowed": true, "min_surplus_w": 500.0},
            "voice": {"allowed": true}
        },
        "system": {
            "cluster": {
                "ok": true,
                "totals": {
                    "devices": 6,
                    "online": 4,
                    "busy": 0,
                    "standby": 2,
                    "offline": 0,
                    "inflight": 0,
                    "total_slots": 8
                }
            }
        }
    }))));
    fit_label(&app.energy)?;
    fit_label(&app.energy_values)?;
    if !app.energy_values.stringValue().to_string().contains("4 online") {
        return Err("The top energy bar must include the compact fleet summary when system status is reported.".into());
    }
    app.voice_event(crate::VoiceEvent::Stage("transcribing".into()));
    app.voice_event(crate::VoiceEvent::Activity(json!({
        "kind": "cluster",
        "online": 4,
        "busy": 1,
        "standby": 2,
        "offline": 0,
        "inflight": 1,
        "total_slots": 8,
        "active_channels": ["gpu-box"]
    })));
    app.voice_event(crate::VoiceEvent::Activity(json!({
        "kind": "grant",
        "seconds": 420,
        "tts_tier": "quality"
    })));
    app.voice_event(crate::VoiceEvent::Activity(json!({
        "kind": "asr",
        "mode": "local",
        "backend": "mlx",
        "model": "asr-local",
        "fallback": false,
        "duration_ms": 180
    })));
    app.voice_event(crate::VoiceEvent::Transcript(
        "How much solar surplus do we have right now?".into(),
    ));
    app.voice_event(crate::VoiceEvent::Activity(json!({
        "kind": "route",
        "channel": "gpu-box",
        "model": "large-12b",
        "pool": "burst",
        "tier": "large",
        "warm": true,
        "surplus_w": 1540.0,
        "phase": "generating",
        "rejected": [],
        "tokens": null
    })));
    app.voice_event(crate::VoiceEvent::Stage("tool:system_status".into()));
    app.voice_event(crate::VoiceEvent::Activity(json!({
        "kind": "finding",
        "tool": "system_status",
        "text": "4 workers online · +1540 W surplus",
        "finding": "4 workers online · +1540 W surplus"
    })));
    app.voice_event(crate::VoiceEvent::Activity(json!({
        "kind": "tts",
        "tier": "quality",
        "model": "voice-hd",
        "fallback": false
    })));
    app.voice_event(crate::VoiceEvent::Local("playback".into()));
    app.voice_event(crate::VoiceEvent::Reply(
        "Solar surplus is currently 1540 watts with four workers online.".into(),
    ));
    app.voice_event(crate::VoiceEvent::Stage("done".into()));
    if !app.copy.isHidden()
        || app.copy_text != "Solar surplus is currently 1540 watts with four workers online."
    {
        return Err("Voice replies in Ask must use inline message actions without a duplicate bottom Copy bar.".into());
    }
    if app.activity.surface.isHidden() || !app.activity.is_active() {
        return Err("The Voice ActivityCard must stay visible through local TTS playback after server done.".into());
    }
    let voice_act = app.activity.surface.frame();
    let voice_tl = app.live.scroll.frame();
    if voice_act.origin.y < voice_tl.max().y
        || voice_act.max().y > app.height - crate::INSET + 0.5
        || !app.activity.detail.stringValue().to_string().contains("Ear (")
        || !app.activity.detail.stringValue().to_string().contains("Brain (gpu-box · large-12b, warm)")
        || !app.activity.detail.stringValue().to_string().contains("Mouth (")
        || !app.energy_values.stringValue().to_string().contains("1 active · 4 online")
    {
        return Err("Active Voice telemetry card must render the Ear › Brain › Mouth pipeline cleanly below the timeline.".into());
    }
    fit_label(&app.energy)?;
    fit_label(&app.energy_values)?;
    fit_label(&app.activity.headline)?;
    fit_label(&app.activity.badge)?;
    fit_label(&app.activity.detail)?;
    if !app
        .live
        .last_speaker()
        .is_some_and(|speaker| speaker.contains("large-12b") && speaker.contains("gpu-box"))
    {
        return Err("Voice reply bubble must show route provenance in its speaker label.".into());
    }
    app.live
        .check_last_actions("Solar surplus is currently 1540 watts with four workers online.")?;
    snapshot(&app.root, output, "voice.png", false, mtm)?;
    snapshot(&app.root, output, "voice-dark.png", true, mtm)?;

    // Check narrow (456 pt) and wide (1440 pt) widths with active Voice ActivityCard + top energy/fleet bar.
    app.set_size(crate::MIN_WIDTH, 420.0);
    fit_label(&app.energy)?;
    fit_label(&app.energy_values)?;
    fit_label(&app.activity.headline)?;
    fit_label(&app.activity.badge)?;
    fit_label(&app.activity.detail)?;
    snapshot(&app.root, output, "voice-narrow.png", false, mtm)?;
    app.set_size(1440.0, 760.0);
    fit_label(&app.energy)?;
    fit_label(&app.energy_values)?;
    fit_label(&app.activity.headline)?;
    fit_label(&app.activity.badge)?;
    fit_label(&app.activity.detail)?;
    if !app.energy_values.stringValue().to_string().contains("Burst ready") {
        return Err("Wide top energy/fleet bar must surface Burst ready when power.burst.allowed is true.".into());
    }
    snapshot(&app.root, output, "voice-wide.png", false, mtm)?;
    app.set_size(crate::WIDTH, crate::workspace_height(None));

    // Playback completion clears ActivityCard; next turn resets stale route cleanly.
    app.voice_event(crate::VoiceEvent::Local("quiet".into()));
    if !app.activity.surface.isHidden() || app.activity.is_active() {
        return Err("Finishing local playback after server done must hide the Voice ActivityCard.".into());
    }
    app.voice_event(crate::VoiceEvent::Stage("transcribing".into()));
    if !app.activity.is_active() || !app.phase.route.is_empty() {
        return Err("Starting Turn 2 must clear Turn 1's stale route and reactivate ActivityCard.".into());
    }
    app.voice_event(crate::VoiceEvent::Finished(None));
    if !app.activity.surface.isHidden() || app.activity.is_active() {
        return Err("Ending Voice must stop and hide ActivityCard.".into());
    }

    let mut app = App::new(&delegate, mtm, 340.0);
    app.clarification = Some("Which place?".into());
    app.feedback(&"Check the selected microphone and the local audio service. ".repeat(9));
    app.layout();
    fit_button(&app.send)?;
    fit_button(&app.cancel)?;
    if !app.attach.isHidden()
        || !app.notice.scroll.hasVerticalScroller()
        || app.live.scroll.frame().size.height < 80.0
    {
        return Err("Long feedback must scroll and leave room for the conversation.".into());
    }
    let clip = app.notice.scroll.contentView();
    clip.scrollToPoint(objc2_foundation::NSPoint::new(0.0, 48.0));
    if clip.bounds().origin.y < 48.0 {
        return Err("The notice could not scroll to the remaining text.".into());
    }
    clip.scrollToPoint(objc2_foundation::NSPoint::new(0.0, 0.0));
    snapshot(&app.root, output, "compact.png", false, mtm)?;
    let mut app = App::new(&delegate, mtm, 320.0);
    app.set_size(crate::MIN_WIDTH, crate::MIN_HEIGHT);
    app.clarification = Some("Which place?".into());
    app.live
        .append("Fluxibri", "Which place?", false, None, mtm);
    app.feedback(&"Check the selected microphone and the local audio service. ".repeat(9));
    app.layout();
    if app.live.scroll.frame().size.height < 60.0 {
        return Err("The conversation must remain readable at the minimum workspace height.".into());
    }
    if !app.notice.scroll.hasVerticalScroller()
        || app.notice.scroll.frame().max().y > crate::MIN_HEIGHT - crate::INSET + 0.5
        || app.notice.scroll.frame().origin.y < app.input.frame().max().y
    {
        return Err("Long notice at 456x320 must clamp cleanly inside bounds and scroll.".into());
    }
    snapshot(&app.root, output, "minimum.png", false, mtm)?;

    let mut scoped = App::new(&delegate, mtm, 320.0);
    let has_scoped_setting = scoped.more.menu().is_some_and(|menu| {
        menu.itemWithTag(crate::ASK_SAVED_MEMORIES).is_none()
            && menu
                .itemWithTitle(&string("Settings"))
                .and_then(|item| item.submenu())
                .and_then(|settings| settings.itemWithTag(crate::ASK_SAVED_MEMORIES))
                .is_some()
    });
    if !has_scoped_setting || !scoped.cancel.isHidden() {
        return Err("The memory option must live in Settings and leave ordinary Ask clear.".into());
    }
    let draft = "Wann wird die Papiertonne geleert?";
    let standard_editor_width = scoped.input.frame().size.width;
    let conversation_height = scoped.live.scroll.frame().size.height;
    let menu_title = |app: &App| app.more.itemAtIndex(0).map(|item| item.title().to_string());
    scoped.set_energy(
        "Solar available",
        "",
        None,
        None,
        None,
        EnergyTone::Available,
    );
    scoped
        .input
        .setStringValue(&string(draft));
    scoped.action(crate::ASK_SAVED_MEMORIES, &delegate);
    fit_button(&scoped.send)?;
    fit_button(&scoped.cancel)?;
    scoped.navigation.check_tabs_fit()?;
    scoped.set_size(crate::MIN_WIDTH, crate::MIN_HEIGHT);
    scoped.navigation.check_tabs_fit()?;
    scoped.set_size(crate::WIDTH, 320.0);
    if !scoped.memory_only
        || scoped.memory_option.state() != crate::NSControlStateValueOn
        || menu_title(&scoped).as_deref() != Some("Memory only")
        || scoped.send.title().to_string() != "Ask"
        || !scoped.attach.isHidden()
        || !scoped.model3d.button.isHidden()
        || scoped.cancel.isHidden()
        || scoped.cancel.frame().max().x >= scoped.input.frame().min().x
        || scoped.input.frame().max().x >= scoped.send.frame().min().x
        || scoped.input.frame().size.width < standard_editor_width - 4.0
        || scoped.live.scroll.frame().size.height != conversation_height
    {
        return Err("The memory composer must show its scope without adding a row.".into());
    }
    snapshot(&scoped.root, output, "saved-memories.png", false, mtm)?;
    scoped.action(crate::CANCEL, &delegate);
    if scoped.memory_only
        || scoped.memory_option.state() != crate::NSControlStateValueOff
        || menu_title(&scoped).as_deref() != Some("More")
        || !scoped.cancel.isHidden()
        || scoped.attach.isHidden()
        || scoped.input.stringValue().to_string() != draft
    {
        return Err("Closing the memory scope must keep the typed draft in Ask.".into());
    }
    scoped.action(crate::ASK_SAVED_MEMORIES, &delegate);
    scoped.busy = true;
    scoped.layout();
    if scoped.memory_option.isEnabled() || scoped.cancel.isEnabled() {
        return Err("The scope cannot change while the memory question is in progress.".into());
    }
    scoped.busy = false;
    let pending = || crate::PendingAsk {
        original: draft.into(),
        draft: draft.into(),
        attachment: None,
        memory_only: true,
    };
    scoped.input.setStringValue(&string(""));
    scoped.pending = Some(pending());
    scoped.handle_reply(
        Request::AskMemory,
        json!({"exit_code":1, "receipt": {"error": "Try again later."}}),
    );
    if !scoped.memory_only || scoped.input.stringValue().to_string() != pending().draft {
        return Err("A failed memory question must keep its draft and scope.".into());
    }
    scoped.pending = Some(pending());
    scoped.handle_reply(
        Request::AskMemory,
        json!({"exit_code":0, "receipt": {"answer": "Dienstag [M1]."}}),
    );
    scoped.layout();
    if scoped.memory_only
        || scoped.memory_option.state() != crate::NSControlStateValueOff
        || menu_title(&scoped).as_deref() != Some("More")
        || !scoped.cancel.isHidden()
        || scoped.send.title().to_string() != "Ask"
        || scoped.ask_copy != "Dienstag [M1]."
    {
        return Err("A finished memory question must return to Ask with a copyable answer.".into());
    }
    let session_id = "s_0123456789ab";
    scoped.tab = Tab::Conversations;
    let pending = json!({"user": "Wann wird die Papiertonne geleert?", "memory_only": true});
    let mut failed = pending.clone();
    failed["failure"] = json!({"message": "Try later", "retryable": true});
    for mut history in [json!({"unanswered": pending}), json!({"turns": [failed]})] {
        history["work_checkpoint"] =
            json!({"id": format!("{session_id}/older"), "stage": "researched"});
        history["work_status_text"] =
            "Work progress: researched\nDossier zum aktuellen Stand".into();
        scoped.history(&history, session_id.into());
        scoped.layout();
        let recovery = scoped
            .recovery
            .as_ref()
            .ok_or("The saved memory question has no retry action.")?;
        if crate::ask_method(recovery.memory_only) != "session.ask_memory"
            || recovery.params["session_id"] != session_id
            || recovery.params["question"] != "Wann wird die Papiertonne geleert?"
            || scoped.recover.title().to_string() != "Retry memory"
        {
            return Err("Reopening a saved draft lost its memory scope.".into());
        }
        fit_button(&scoped.recover)?;
    }

    let preview_bytes = std::fs::read(&preview).map_err(|error| error.to_string())?;
    let image = NSData::with_bytes(&preview_bytes)
        .base64EncodedStringWithOptions(NSDataBase64EncodingOptions::empty())
        .to_string();
    let sources = json!([
        {"url":"https://www.hamburg.de/tourismus/weihnachten-hamburg/",
         "title":"Historic Christmas Market at Rathausmarkt",
         "excerpt":"Traditional stalls in front of Hamburg City Hall.",
         "image_url":"https://www.hamburg.de/example-photo.png", "image_data":image,
         "video_url":"https://www.ardmediathek.de/video/example"},
        {"url":"https://www.hamburg-tourism.de/places/jungfernstieg/",
         "title":"Christmas by the Binnenalster at Jungfernstieg",
         "excerpt":"White pavilions alongside the illuminated waterfront."},
        {"url":"file:///private/etc/hosts", "title":"Unsafe source"}
    ]);
    let answer = "Start at the Rathausmarkt [1] and walk to the Jungfernstieg [2].";
    let mut app = App::new(&delegate, mtm, 320.0);
    app.handle_reply(
        Request::Ask,
        json!({"exit_code":0, "receipt": {
            "answer": answer,
            "sources": sources,
            "map_places": ["Rathausmarkt Hamburg", "Jungfernstieg Hamburg"],
        }}),
    );
    app.layout();
    app.live.check_sources(1, 4)?;
    snapshot(&app.root, output, "sources-without-map.png", false, mtm)?;
    let revision = app
        .live
        .last_revision()
        .ok_or("The answer has no bubble.")?;
    app.receive(Incoming::MapPreview(
        Tab::Ask,
        revision,
        Err("No map coverage for this source.".into()),
    ));
    if app.live.check_map().is_ok() {
        return Err("An unavailable map appeared in the answer.".into());
    }
    app.receive(Incoming::MapPreview(
        Tab::Ask,
        revision,
        Ok(crate::map::fixture()?),
    ));
    app.live.check_map()?;
    let expected_copy = crate::answer_sources::copy_text(answer, &sources);
    app.live.check_last_actions(&expected_copy)?;
    if !app.copy_text.contains("[2] Christmas by the Binnenalster")
        || app.copy_text.contains("file://")
    {
        return Err("Copy must preserve the safe URLs behind the answer's citations.".into());
    }
    snapshot(&app.root, output, "answer-sources.png", false, mtm)?;
    app.set_size(crate::MIN_WIDTH, 440.0);
    app.live.check_sources(1, 4)?;
    app.live.check_map()?;
    snapshot(&app.root, output, "answer-sources-min.png", false, mtm)?;
    app.set_size(crate::WIDTH, 320.0);
    app.live
        .append("You", "A different question.", true, None, mtm);
    app.live.check_last_actions("A different question.")?;
    app.receive(Incoming::MapPreview(
        Tab::Ask,
        revision,
        Ok(crate::map::fixture()?),
    ));
    if app.live.check_map().is_ok() {
        return Err("A delayed map was attached to a different turn.".into());
    }

    let mut recorded_sources = sources.clone();
    if let Some(first) = recorded_sources[0].as_object_mut() {
        first.remove("image_data");
    }
    let mut app = App::new(&delegate, mtm, 408.0);
    app.tab = Tab::Conversations;
    app.navigation.setSelectedSegment(1);
    app.handle_reply(
        Request::History("example".into()),
        json!({"turns":[{
            "user":"Which Christmas markets should I visit in Hamburg?",
            "assistant":"Start at the Rathausmarkt [1] and walk to the Jungfernstieg [2].",
            "sources":recorded_sources,
            "map_places": ["Rathausmarkt Hamburg", "Jungfernstieg Hamburg"],
        }]}),
    );
    app.layout();
    app.archive.check_sources(0, 4)?;
    let revision = app
        .archive
        .last_revision()
        .ok_or("The saved answer has no bubble.")?;
    app.receive(Incoming::MapPreview(
        Tab::Conversations,
        revision,
        Ok(crate::map::fixture()?),
    ));
    app.archive.check_map()?;
    app.archive.check_last_actions(&expected_copy)?;
    snapshot(&app.root, output, "saved-answer-sources.png", true, mtm)?;

    let mut live_update = App::new(&delegate, mtm, 360.0);
    live_update
        .live
        .append("Fluxibri", "First streamed fragment", false, None, mtm);
    live_update
        .live
        .update_last("Final streamed answer");
    live_update.live.check_last_actions("Final streamed answer")?;

    let mut rich = App::new(&delegate, mtm, 544.0);
    rich.busy = true;
    rich.progress.reset();
    rich.feedback("Working…");
    rich.receive(Incoming::Progress(
        "Fluxibri is thinking …\nDossier progress: 2/4 sections saved · 900 words · writing\n".into(),
    ));
    let notice = rich.notice.rendered();
    if notice.contains("Working…")
        || !notice.contains("Dossier progress: 2/4 sections saved")
        || !notice.contains("Fluxibri is thinking …")
    {
        return Err("Ask progress must replace Working… with the reported status lines.".into());
    }
    let rich_answer = "### Dossier: Nuclear fusion\n\nThe energy follows from $E = mc^2$.\n\n\
        1. **Which topic** should the dossier cover?\n\
        2. How many words?\n\n\
        * **Energy source:** $E = mc^2$ and $\\frac{E}{m} = c^2$.\n\n\
        $$\\sum_{i=1}^{n} x_i^2$$\n\n\
        `code` and a [Link](https://example.com)";
    rich.busy = false;
    rich.progress.reset();
    rich.feedback("");
    rich.handle_reply(
        Request::Ask,
        json!({"exit_code":0, "receipt": {"answer": rich_answer}}),
    );
    rich.layout();
    rich.live.check_last_actions(rich_answer)?;
    let rendered = rich
        .live
        .last_rendered_text()
        .ok_or("The rendered rich answer is missing.")?;
    for absent in ["**", "$E", "$\\frac", "### ", "`code`"] {
        if rendered.contains(absent) {
            return Err(format!("Markdown/LaTeX syntax {absent:?} remained visible."));
        }
    }
    for present in ["mc²", "E/m = c²", "∑ᵢ₌₁ⁿ xᵢ²", "code", "Link"] {
        if !rendered.contains(present) {
            return Err(format!("Rendered answer lost {present:?}: {rendered}"));
        }
    }
    snapshot(&rich.root, output, "rich-answer.png", true, mtm)?;

    // Verify live ActivityCard telemetry (including live turn_budget meter), intermediate tool findings,
    // streaming draft bubble, energy/burst/fleet bar, provenance stamp on completion, and responsive widths.
    let mut telemetry = App::new(&delegate, mtm, 580.0);
    telemetry.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 2180.0, "battery_soc": 84.0},
            "decision": {"allowed": true, "surplus_w": 1540.0},
            "burst": {"allowed": true, "min_surplus_w": 500.0},
            "voice": {"allowed": true}
        },
        "system": {
            "cluster": {
                "ok": true,
                "totals": {
                    "devices": 6,
                    "online": 4,
                    "busy": 1,
                    "standby": 2,
                    "offline": 0,
                    "inflight": 1,
                    "total_slots": 8
                }
            }
        }
    }))));
    telemetry
        .live
        .append("You", "Compare our current solar surplus with Hamburg weather today.", true, None, mtm);
    telemetry.busy = true;
    telemetry.activity.start("Routing via Powergate", Instant::now());
    telemetry.layout();
    let sample_progress = concat!(
        "\x02fluxibri\t{\"kind\":\"route\",\"channel\":\"gpu-box\",\"model\":\"large-12b\",\"tier\":\"large\",\"warm\":true,\"surplus_w\":1540.0}\n",
        "\x02fluxibri\t{\"kind\":\"stage\",\"stage\":\"tool\",\"tool\":\"web_search\"}\n",
        "\x02fluxibri\t{\"kind\":\"finding\",\"text\":\"Web search: 3 source(s) read (hamburg.de, dwd.de)\"}\n",
        "\x02fluxibri\t{\"kind\":\"budget\",\"used_tokens\":3240,\"context_window\":16384,\"context_pct\":19.8,\"tool_round\":2,\"max_tool_rounds\":6,\"pruned_count\":1,\"saved_tokens\":820,\"power_tier\":\"large\",\"power_tokens\":1024,\"power_surplus_w\":1540.0,\"meter\":\"[turn-budget] ctx=3240/16384 (20%) | round=2/6 | gate=large/1024tok/+1540W | pruned=1 (-820tok)\"}\n",
        "\x02fluxibri\t{\"kind\":\"draft\",\"text\":\"### Solar & Weather Check\\n\\nCurrent household surplus is **+1,540 W** while Hamburg reports scattered clouds.\"}\n",
    );
    telemetry.receive(Incoming::Progress(sample_progress.into()));
    telemetry.layout();
    let check_ask_telemetry_fits = |app: &App, ctx_label: &str| -> session::Result<()> {
        fit_label(&app.energy)?;
        fit_label(&app.energy_values)?;
        fit_label(&app.activity.headline)?;
        fit_label(&app.activity.badge)?;
        fit_label(&app.activity.detail)?;
        fit_label(&app.activity.budget)?;
        fit_button(&app.send)?;
        let act_frame = app.activity.surface.frame();
        let tl_frame = app.live.scroll.frame();
        let comp_frame = app.input.frame();
        let send_frame = app.send.frame();
        let detail_frame = app.activity.detail.frame();
        let budget_frame = app.activity.budget.frame();
        if app.activity.surface.isHidden()
            || app.activity.budget.isHidden()
            || !app.live.has_draft()
            || app.send.title().to_string() != "Stop"
            || !app.send.isEnabled()
            || comp_frame.max().x > send_frame.min().x + 0.5
            || act_frame.origin.y < tl_frame.max().y - 0.5
            || act_frame.max().y > comp_frame.origin.y + 0.5
            || detail_frame.max().y > budget_frame.origin.y + 0.5
            || budget_frame.max().y > act_frame.size.height + 0.5
            || !app.activity.budget.stringValue().to_string().contains("ctx ~3.2k/16k (20%)")
        {
            return Err(format!(
                "Active Ask telemetry, Stop button & turn_budget card failed layout check at {ctx_label}."
            ));
        }
        Ok(())
    };
    check_ask_telemetry_fits(&telemetry, "standard (580 pt)")?;
    if !telemetry
        .activity
        .badge
        .stringValue()
        .to_string()
        .contains("gpu-box · large-12b")
        || !telemetry
            .activity
            .detail
            .stringValue()
            .to_string()
            .contains("Web search: 3 source(s) read")
    {
        return Err("Active request telemetry card must render route badge and tool finding.".into());
    }
    snapshot(&telemetry.root, output, "ask-progress.png", false, mtm)?;
    snapshot(&telemetry.root, output, "ask-progress-dark.png", true, mtm)?;

    // Narrow (456 pt) with active Ask + live budget meter + solar/burst/fleet bar.
    telemetry.set_size(crate::MIN_WIDTH, 480.0);
    check_ask_telemetry_fits(&telemetry, "narrow (456 pt)")?;
    snapshot(&telemetry.root, output, "ask-progress-narrow.png", false, mtm)?;
    snapshot(&telemetry.root, output, "ask-progress-narrow-dark.png", true, mtm)?;

    // Wide (1440 pt) with active Ask + live budget meter + full Burst ready + fleet bar.
    telemetry.set_size(1440.0, 820.0);
    check_ask_telemetry_fits(&telemetry, "wide (1440 pt)")?;
    if !telemetry
        .energy_values
        .stringValue()
        .to_string()
        .contains("Burst ready")
    {
        return Err("Wide Ask energy bar must show Burst ready when admitted.".into());
    }
    snapshot(&telemetry.root, output, "ask-progress-wide-active.png", false, mtm)?;
    snapshot(
        &telemetry.root,
        output,
        "ask-progress-wide-active-dark.png",
        true,
        mtm,
    )?;

    // Return to standard width; verify Stopping… transition + cancelled reply restores draft cleanly.
    telemetry.set_size(crate::WIDTH, 580.0);
    telemetry.ask_cancelling = true;
    telemetry.layout();
    fit_button(&telemetry.send)?;
    if telemetry.send.title().to_string() != "Stopping…" || telemetry.send.isEnabled() {
        return Err("Ask Stop button must disable and read 'Stopping…' while cancellation is in flight.".into());
    }
    telemetry.ask_cancelling = false;
    telemetry.pending = Some(crate::PendingAsk {
        original: "Draft to keep on stop".into(),
        draft: "Draft to keep on stop".into(),
        attachment: None,
        memory_only: false,
    });
    telemetry.receive(Incoming::Reply(
        Request::Ask,
        Ok(json!({
            "exit_code": 130,
            "cancelled": true,
            "receipt": {"cancelled": true, "error": "Request cancelled.", "error_type": "cancelled"}
        })),
    ));
    if telemetry.busy
        || telemetry.send.title().to_string() != "Ask"
        || telemetry.input.stringValue().to_string() != "Draft to keep on stop"
    {
        return Err("Cancelling an Ask request must unlock the UI, restore the draft, and revert CTA to Ask.".into());
    }
    telemetry.input.setStringValue(&string(""));
    telemetry.feedback("");
    telemetry.busy = true;
    telemetry.activity.start("Routing via Powergate", Instant::now());
    telemetry.layout();
    telemetry.receive(Incoming::Reply(
        Request::Ask,
        Ok(json!({
            "exit_code": 0,
            "receipt": {
                "answer": "### Solar & Weather Check\n\nCurrent household surplus is **+1,540 W** while Hamburg reports scattered clouds.",
                "served_model": "large-12b",
                "served_channel": "gpu-box",
                "served_tier": "large",
                "elapsed_ms": 2400
            }
        })),
    ));
    if !telemetry.activity.surface.isHidden()
        || !telemetry.activity.budget.isHidden()
        || telemetry.live.has_draft()
        || telemetry.live.last_speaker().as_deref()
            != Some("Fluxibri · large-12b · gpu-box · 2.4s")
    {
        return Err("Completing an Ask turn must hide the activity card, reset budget, clear the draft, and stamp provenance.".into());
    }
    telemetry.activity.start("Routing via Powergate", Instant::now());
    if !telemetry.activity.budget.isHidden() {
        return Err("Starting a new Ask turn must reset prior turn_budget state cleanly.".into());
    }
    telemetry.activity.stop();
    telemetry.layout();

    // Check Dev override energy bar cue + fleet summary at narrow and standard widths.
    telemetry.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {"reachable": true, "mode": "off"},
        "system": {
            "cluster": {
                "ok": true,
                "totals": {"devices": 6, "online": 4, "busy": 0, "standby": 2, "offline": 0, "inflight": 0, "total_slots": 8}
            }
        }
    }))));
    fit_label(&telemetry.energy)?;
    fit_label(&telemetry.energy_values)?;
    if telemetry.energy.stringValue().to_string() != "Dev override"
        || !telemetry.energy_values.stringValue().to_string().contains("4 online")
    {
        return Err("Dev override energy bar must show clear Dev override cue alongside fleet counts.".into());
    }
    telemetry.set_size(crate::MIN_WIDTH, 420.0);
    fit_label(&telemetry.energy)?;
    fit_label(&telemetry.energy_values)?;
    telemetry.set_size(crate::WIDTH, 580.0);
    telemetry.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 2180.0, "battery_soc": 84.0},
            "decision": {"allowed": true, "surplus_w": 1540.0},
            "burst": {"allowed": true, "min_surplus_w": 500.0},
            "voice": {"allowed": true}
        },
        "system": {
            "cluster": {
                "ok": true,
                "totals": {"devices": 6, "online": 4, "busy": 0, "standby": 2, "offline": 0, "inflight": 0, "total_slots": 8}
            }
        }
    }))));
    telemetry.set_size(680.0, 540.0);
    let (mid_left, mid_w) = crate::views::column_frame(680.0);
    if (telemetry.live.scroll.frame().size.width - mid_w).abs() > 0.5
        || (telemetry.live.scroll.frame().origin.x - mid_left).abs() > 0.5
    {
        return Err("Resizing the workspace window must reflow the conversation timeline width.".into());
    }
    snapshot(&telemetry.root, output, "ask-mid.png", false, mtm)?;
    snapshot(&telemetry.root, output, "ask-wide.png", false, mtm)?;
    telemetry.set_size(456.0, 360.0);
    let (min_left, min_w) = crate::views::column_frame(456.0);
    if (telemetry.live.scroll.frame().size.width - min_w).abs() > 0.5
        || (telemetry.live.scroll.frame().origin.x - min_left).abs() > 0.5
    {
        return Err("Shrinking the workspace window to minimum width must reflow cleanly.".into());
    }
    snapshot(&telemetry.root, output, "ask-min-dark.png", true, mtm)?;
    telemetry.set_size(1440.0, 900.0);
    let (expected_left, expected_w) = crate::views::column_frame(1440.0);
    let full_scroll = telemetry.live.scroll.frame();
    if (expected_w - crate::views::MAX_CONTENT_WIDTH).abs() > 0.5
        || (full_scroll.size.width - expected_w).abs() > 0.5
        || (full_scroll.origin.x - expected_left).abs() > 1.0
    {
        return Err("Full-screen workspace must cap the content column at MAX_CONTENT_WIDTH and center it.".into());
    }
    let last_bubble = telemetry
        .live
        .last_card_frame()
        .ok_or("Full-screen timeline lost its assistant bubble.")?;
    if last_bubble.size.width > crate::views::inline_width_for(expected_w) * 0.93 + 1.0 {
        return Err("Assistant bubble must respect its responsive maximum width cap on wide screens.".into());
    }
    snapshot(&telemetry.root, output, "ask-full.png", false, mtm)?;
    snapshot(&telemetry.root, output, "ask-full-dark.png", true, mtm)?;

    let map = crate::map::check_layout(mtm)?;
    snapshot(&map, output, "map-native.png", false, mtm)?;
    let excerpt = crate::map::MapExcerpt::new(crate::map::fixture()?, 312.0, mtm);
    snapshot(&excerpt.view, output, "map-excerpt.png", true, mtm)?;

    let mut app = App::new(&delegate, mtm, 408.0);
    app.tab = Tab::Conversations;
    app.navigation.setSelectedSegment(1);
    app.handle_reply(
        Request::Diagnostics,
        json!({"version":"0.0.2","power":{"reachable":true,"mode":"off"}}),
    );
    app.layout();
    if !app.new_chat.isHidden()
        || app.more.frame().origin.x - app.navigation.frame().max().x < crate::GAP
        || app.more.frame().origin.y != app.navigation.frame().origin.y
        || app.voice_card.isDescendantOf(&app.root)
    {
        return Err("The workspace switcher and More must share a row outside Ask.".into());
    }
    snapshot(&app.root, output, "conversations.png", true, mtm)?;

    // Verify Conversations searchable list, zero top-bubble clipping, 2-column split on wide (>= 880 pt),
    // and footer actions ("Delete" + "Copy" + "Continue in Ask") at 580/456/1440 pt in Light + Dark.
    let mut conv = App::new(&delegate, mtm, 620.0);
    conv.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 1950.0, "battery_soc": 81.0},
            "decision": {"allowed": true, "surplus_w": 1240.0},
            "burst": {"allowed": true, "min_surplus_w": 500.0},
            "voice": {"allowed": true}
        }
    }))));
    conv.tab = Tab::Conversations;
    conv.navigation.setSelectedSegment(1);
    conv.conversations_items = vec![
        crate::ConversationEntry {
            id: "s_0123456789ab".into(),
            title: "Plan weekend solar charging schedule for EV and heat pump".into(),
            updated_at: "2026-12-30T07:45:00Z".into(),
            kind: "text".into(),
            turn_count: Some(2),
        },
        crate::ConversationEntry {
            id: "s_fedcba987654".into(),
            title: "Compare insulation quotes for the attic".into(),
            updated_at: "2026-12-29T18:20:00Z".into(),
            kind: "text".into(),
            turn_count: Some(4),
        },
        crate::ConversationEntry {
            id: "s_112233445566".into(),
            title: "Morning voice check on surplus forecast".into(),
            updated_at: "2026-12-29T09:10:00Z".into(),
            kind: "voice".into(),
            turn_count: Some(1),
        },
    ];
    conv.selected_record_id = Some("s_0123456789ab".into());
    conv.rebuild_records_list();
    conv.history(
        &json!({
            "turns": [
                {
                    "user": "Plan weekend solar charging schedule for EV and heat pump.",
                    "assistant": "### Weekend Solar Plan\n\n- **Saturday 11:00–15:00:** Peak forecast surplus (+2.4 kW) — prioritize EV charge to 80%.\n- **Sunday 12:00–14:30:** Run domestic hot-water boost while inverter headroom exceeds 1.2 kW."
                }
            ]
        }),
        "s_0123456789ab".into(),
    );
    conv.layout();
    let check_conv_actions = |app: &App, wide: bool, ctx_label: &str| -> session::Result<()> {
        fit_button(&app.delete_record)?;
        fit_button(&app.copy)?;
        fit_button(&app.continue_ask)?;
        fit_button(&app.refresh)?;
        let del = app.delete_record.frame();
        let copy = app.copy.frame();
        let cont = app.continue_ask.frame();
        let list = app.records_list_surface.frame();
        let arch = app.archive.scroll.frame();
        let first_card = app
            .archive
            .first_card_frame()
            .ok_or("Conversations transcript is missing its first bubble.")?;
        if first_card.origin.y < 12.0 - 0.5 || app.archive.scroll_origin_y() > 0.5 {
            return Err(format!(
                "Conversations top bubble must start cleanly unclipped at {ctx_label} (y={:.1}, scroll={:.1}).",
                first_card.origin.y,
                app.archive.scroll_origin_y()
            ));
        }
        if wide {
            if list.max().x + 8.0 > arch.min().x + 0.5
                || (list.origin.y - app.conv_search_surface.frame().max().y) < 4.0
            {
                return Err(format!(
                    "Wide Conversations must render a clean 2-column split at {ctx_label}."
                ));
            }
        } else if list.max().y > arch.min().y + 0.5 {
            return Err(format!(
                "Conversations list card overlaps transcript at {ctx_label}."
            ));
        }
        if app.conv_search.isHidden()
            || app.records_list_surface.isHidden()
            || app.record_row_buttons.len() != 3
            || app.delete_record.isHidden()
            || !app.delete_record.isEnabled()
            || app.continue_ask.isHidden()
            || !app.continue_ask.isEnabled()
            || app.copy.isHidden()
            || app.delete_record.title().to_string() != "Delete"
            || app.continue_ask.title().to_string() != "Continue in Ask"
            || (del.origin.y - cont.origin.y).abs() > 0.5
            || (copy.origin.y - cont.origin.y).abs() > 0.5
            || del.max().x + crate::GAP > copy.min().x + 0.5
            || copy.max().x + crate::GAP > cont.min().x + 0.5
            || arch.max().y > del.min().y + 0.5
        {
            return Err(format!(
                "Conversations interactive list and footer actions failed check at {ctx_label}."
            ));
        }
        Ok(())
    };
    check_conv_actions(&conv, false, "standard (580 pt)")?;
    snapshot(&conv.root, output, "conversations-actions.png", false, mtm)?;
    snapshot(&conv.root, output, "conversations-actions-dark.png", true, mtm)?;
    conv.set_size(crate::MIN_WIDTH, 520.0);
    check_conv_actions(&conv, false, "narrow (456 pt)")?;
    snapshot(&conv.root, output, "conversations-actions-narrow.png", false, mtm)?;
    snapshot(
        &conv.root,
        output,
        "conversations-actions-narrow-dark.png",
        true,
        mtm,
    )?;
    conv.set_size(1120.0, 680.0);
    check_conv_actions(&conv, true, "wide split (1120 pt)")?;
    snapshot(&conv.root, output, "conversations-wide.png", false, mtm)?;
    snapshot(&conv.root, output, "conversations-wide-dark.png", true, mtm)?;
    // Verify live search filtering narrows the selectable list cleanly.
    conv.conv_search.setStringValue(&string("attic"));
    conv.on_conv_search_changed();
    if conv.record_row_buttons.len() != 1 || conv.conv_search_clear.isHidden() {
        return Err("Conversations search filter did not narrow the visible rows.".into());
    }
    conv.action(crate::CONV_SEARCH_CLEAR, &delegate);
    if conv.record_row_buttons.len() != 3 || !conv.conv_search_clear.isHidden() {
        return Err("Clearing conversation search filter did not restore all rows.".into());
    }
    conv.selected_record_id = Some("s_0123456789ab".into());
    conv.set_size(crate::WIDTH, 620.0);
    conv.action(crate::CONTINUE_IN_ASK, &delegate);
    if conv.tab != Tab::Ask
        || conv.navigation.selectedSegment() != 0
        || conv.conversation.as_deref() != Some("s_0123456789ab")
        || conv.live.is_empty()
        || !conv.continue_ask.isHidden()
        || !conv.delete_record.isHidden()
    {
        return Err(
            "Continue in Ask must load the selected conversation ID & turns into Ask and switch tabs."
                .into(),
        );
    }

    // Verify Tasks status filter pills (All · Waiting · Done), selectable task list card,
    // and Cancel/Remove actions at 580/456/1440 pt in Light + Dark.
    let mut tasks_app = App::new(&delegate, mtm, 560.0);
    tasks_app.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 1680.0, "battery_soc": 76.0},
            "decision": {"allowed": true, "surplus_w": 920.0},
            "voice": {"allowed": true}
        }
    }))));
    tasks_app.tab = Tab::Tasks;
    tasks_app.navigation.setSelectedSegment(2);
    tasks_app.task_items = vec![
        crate::TaskEntry {
            id: "012".into(),
            title: "Draft weekly pantry shopping list".into(),
            state: "pending".into(),
            is_model3d: false,
        },
        crate::TaskEntry {
            id: "011".into(),
            title: "Summarize electricity bill for Q4".into(),
            state: "finished".into(),
            is_model3d: false,
        },
        crate::TaskEntry {
            id: "010".into(),
            title: "Compare heating & grid receipts".into(),
            state: "needs_review".into(),
            is_model3d: false,
        },
    ];
    tasks_app.selected_record_id = Some("012".into());
    tasks_app.rebuild_records_list();
    tasks_app.handle_reply(
        Request::Task,
        json!({
            "id": "012",
            "prompt": "Draft a weekly pantry shopping list from saved household notes.",
            "state": "pending",
            "scheduler": {"message": "Waiting for solar surplus to run queued task."}
        }),
    );
    tasks_app.layout();
    let check_task_actions = |app: &App, expected_title: &str, ctx_label: &str| -> session::Result<()> {
        fit_button(&app.delete_record)?;
        fit_button(&app.refresh)?;
        fit_button(&app.send)?;
        app.task_filter.check_tabs_fit()?;
        let filter = app.task_filter.frame();
        let del = app.delete_record.frame();
        let ref_btn = app.refresh.frame();
        let list = app.records_list_surface.frame();
        let arch = app.archive.scroll.frame();
        if app.task_filter.isHidden()
            || app.records_list_surface.isHidden()
            || app.delete_record.isHidden()
            || !app.delete_record.isEnabled()
            || app.delete_record.title().to_string() != expected_title
            || !app.continue_ask.isHidden()
            || (filter.origin.y - del.origin.y).abs() > 0.5
            || (del.origin.y - ref_btn.origin.y).abs() > 0.5
            || filter.max().x + crate::GAP > del.min().x + 0.5
            || del.max().x + crate::GAP > ref_btn.min().x + 0.5
            || list.max().y > arch.min().y + 0.5
        {
            return Err(format!(
                "Tasks filter pills, list card & action ({expected_title}) failed check at {ctx_label}."
            ));
        }
        Ok(())
    };
    check_task_actions(&tasks_app, "Cancel", "queued standard (580 pt)")?;
    snapshot(&tasks_app.root, output, "tasks-queued.png", false, mtm)?;
    snapshot(&tasks_app.root, output, "tasks-queued-dark.png", true, mtm)?;
    tasks_app.set_size(crate::MIN_WIDTH, 500.0);
    check_task_actions(&tasks_app, "Cancel", "queued narrow (456 pt)")?;
    snapshot(&tasks_app.root, output, "tasks-queued-narrow.png", false, mtm)?;
    snapshot(
        &tasks_app.root,
        output,
        "tasks-queued-narrow-dark.png",
        true,
        mtm,
    )?;
    tasks_app.set_size(1440.0, 820.0);
    check_task_actions(&tasks_app, "Cancel", "queued wide (1440 pt)")?;

    // Verify status filter pills narrow the task list accurately.
    tasks_app.task_filter.setSelectedSegment(1);
    tasks_app.action(crate::TASK_FILTER, &delegate);
    if tasks_app.record_row_buttons.len() != 1 {
        return Err("Tasks 'Waiting' filter pill must show only pending tasks.".into());
    }
    tasks_app.task_filter.setSelectedSegment(2);
    tasks_app.action(crate::TASK_FILTER, &delegate);
    if tasks_app.record_row_buttons.len() != 2 {
        return Err("Tasks 'Done' filter pill must show finished/needs_review tasks.".into());
    }
    tasks_app.task_filter.setSelectedSegment(0);
    tasks_app.action(crate::TASK_FILTER, &delegate);

    tasks_app.set_size(crate::WIDTH, 560.0);
    tasks_app.selected_record_id = Some("011".into());
    tasks_app.rebuild_records_list();
    tasks_app.feedback("");
    tasks_app.handle_reply(
        Request::Task,
        json!({
            "id": "011",
            "prompt": "Summarize electricity bill for Q4.",
            "state": "finished",
            "answer": "### Q4 Electricity Summary\n\nTotal grid import dropped **18%** compared to Q3 thanks to midday solar shifting.",
            "scheduler": {"message": "Idle."}
        }),
    );
    tasks_app.layout();
    check_task_actions(&tasks_app, "Remove", "finished standard (580 pt)")?;
    fit_button(&tasks_app.copy)?;
    snapshot(&tasks_app.root, output, "tasks-finished.png", false, mtm)?;
    snapshot(&tasks_app.root, output, "tasks-finished-dark.png", true, mtm)?;
    tasks_app.set_size(crate::MIN_WIDTH, 500.0);
    check_task_actions(&tasks_app, "Remove", "finished narrow (456 pt)")?;
    fit_button(&tasks_app.copy)?;
    snapshot(&tasks_app.root, output, "tasks-finished-narrow.png", false, mtm)?;
    snapshot(
        &tasks_app.root,
        output,
        "tasks-finished-narrow-dark.png",
        true,
        mtm,
    )?;
    app.tab = Tab::Ask;
    app.navigation.setSelectedSegment(0);
    app.live.clear();
    app.live
        .append("You", "Keep this chat open.", true, None, mtm);
    if !app.open_booth(&delegate) {
        return Err("The inline Photo Booth did not open.".into());
    }
    let booth = app
        .photo
        .as_mut()
        .ok_or("The inline Photo Booth is missing.")?;
    let booth_view = booth.check_layout(&preview)?;
    if !booth_view.isDescendantOf(&app.live.scroll)
        || !app.input.isHidden()
        || !app.microphone.isHidden()
        || app.navigation.isHidden()
    {
        return Err(
            "Photo Booth must stay in the Ask timeline with its workspace switcher.".into(),
        );
    }
    app.live.fit_inline(true);
    snapshot(&app.root, output, "photo.png", true, mtm)?;
    app.set_size(crate::MIN_WIDTH, 480.0);
    app.live.fit_inline(true);
    let booth_frame = booth_view.frame();
    if booth_frame.size.width > app.live.scroll.frame().size.width + 0.5 {
        return Err("Inline Photo Booth must reflow inside the 456 pt minimum workspace width.".into());
    }
    for control in booth_view.subviews().iter().filter(|view| !view.isHidden()) {
        let frame = control.frame();
        if frame.min().x < -0.5 || frame.max().x > booth_frame.size.width + 0.5 {
            return Err("A Photo Booth control overflowed at 456 pt minimum workspace width.".into());
        }
    }
    snapshot(&app.root, output, "photo-min.png", true, mtm)?;
    app.set_size(crate::WIDTH, 408.0);
    app.close_booth();
    if app.live.is_empty() || app.input.isHidden() || booth_view.isDescendantOf(&app.live.scroll) {
        return Err("Closing Photo Booth must restore the same Ask conversation.".into());
    }

    let mut app = App::new(&delegate, mtm, 420.0);
    app.tab = Tab::Tasks;
    app.navigation.setSelectedSegment(2);
    app.task_items = vec![crate::TaskEntry {
        id: "031".into(),
        title: "Compare receipts".into(),
        state: "pending".into(),
        is_model3d: false,
    }];
    app.selected_record_id = Some("031".into());
    app.rebuild_records_list();
    app.handle_reply(
        Request::Task,
        json!({
            "id": "031",
            "kind": "receipts",
            "prompt": "Compare receipts · Heating.pdf · Electricity.pdf",
            "state": "pending",
            "detail": "1 of 2 receipts checked",
            "scheduler": {"message": "Waiting for solar power."}
        }),
    );
    app.receipt_files = vec![
        PathBuf::from("/tmp/Invoice with a long title for the first selected receipt.pdf"),
        PathBuf::from("/tmp/Second receipt from the energy provider for December.png"),
    ];
    app.layout();
    if app.attach.isHidden()
        || app.preview_title.isHidden()
        || app.remove.isHidden()
        || !app.input.isHidden()
        || app.send.isHidden()
        || !app.send.isEnabled()
        || app.archive.scroll.frame().max().y > app.preview_title.frame().min().y
        || app.preview_title.frame().max().y > app.preview_kind.frame().min().y
        || app.preview_kind.frame().max().y > app.attachment_surface.frame().max().y
        || app.attach.frame().max().x >= app.preview_title.frame().min().x
        || app.preview_title.frame().max().x >= app.remove.frame().min().x
        || app.remove.frame().max().x >= app.send.frame().min().x
        || app.archive.scroll.frame().size.height < 95.0
        || app.preview_title.toolTip().is_none()
        || app.preview_kind.toolTip().is_none()
    {
        return Err(
            "The receipt composer must use the existing attachment tray and queue button.".into(),
        );
    }
    fit_button(&app.send)?;
    fit_button(&app.attach)?;
    fit_button(&app.remove)?;
    snapshot(&app.root, output, "receipts.png", true, mtm)?;

    let mut app = App::new(&delegate, mtm, 340.0);
    app.model3d.available = true;
    app.model3d.mode = true;
    app.model3d.ask = Some(crate::model3d::Job::from_value(&json!({
        "id": "m3-123456789012345678901234",
        "state": "finished",
        "artifacts": [{"id": "source"}, {"id": "preview"}, {"id": "model"}],
        "shared": true,
    }))?);
    app.live.append(
        "You · 3D design",
        "A compact tray with two compartments.",
        true,
        None,
        mtm,
    );
    app.live
        .append("3D task", "m3-123456789012345678901234", false, None, mtm);
    app.layout();
    fit_button(&app.model3d.button)?;
    fit_button(&app.send)?;
    fit_label(&app.model3d.card.title)?;
    for action in &app.model3d.card.actions {
        if !action.isHidden() {
            fit_button(action)?;
        }
    }
    if app.live.scroll.frame().size.height < 80.0 || app.input.frame().size.width < 120.0 {
        return Err("The 3D controls crowd the compact conversation or composer.".into());
    }
    snapshot(&app.root, output, "model3d.png", true, mtm)?;

    app.model3d.mode = false;
    app.model3d.ask = Some(crate::model3d::Job::from_value(&json!({
        "id": "m3-123456789012345678901234",
        "state": "waiting_for_worker",
        "error": "The 3D worker is occupied.",
        "retry_at": 2_000_000_000,
    }))?);
    app.feedback("The conversation can continue while the task waits.");
    app.layout();
    let panel = app.model3d.card.details.scroll.frame();
    let viewport = app.live.scroll.frame();
    if app.model3d.card.details.scroll.isHidden()
        || panel.size.height < 15.0
        || panel.origin.y + panel.size.height > viewport.origin.y
        || viewport.origin.y + viewport.size.height > app.input.frame().origin.y
        || app.notice.height() == 0.0
    {
        return Err(
            "The 3D status must stay visible and separate from the conversation and notices."
                .into(),
        );
    }
    fit_label(&app.model3d.card.title)?;
    snapshot(&app.root, output, "model3d-waiting.png", false, mtm)?;

    app.feedback("");
    app.model3d.ask = Some(crate::model3d::Job::from_value(&json!({
        "id": "m3-123456789012345678901234",
        "state": "failed",
        "error": "The 3D model did not return a complete program within its granted budget.",
    }))?);
    app.layout();
    if app.model3d.card.details.scroll.hasVerticalScroller() {
        return Err("The common token-budget failure must fit without scrolling.".into());
    }
    snapshot(&app.root, output, "model3d-failed.png", false, mtm)?;

    // Verify that narrow cards stack the row of actions rather than clipping the stage title.
    let narrow = crate::views::Canvas::new(rect(0.0, 0.0, 340.0, 150.0), mtm);
    let mut card = crate::model3d::Card::new(&narrow, delegate.as_ref(), mtm);
    let job = crate::model3d::Job::from_value(&json!({
        "id": "m3-123456789012345678901234",
        "state": "finished",
        "artifacts": [{"id": "model"}, {"id": "preview"}, {"id": "source"}],
    }))?;
    let narrow_width = narrow.bounds().size.width - 2.0 * crate::INSET;
    let reserved = card.place(Some(&job), 0.0, true, narrow_width, 70.0, false);
    fit_label(&card.title)?;
    for action in card.actions.iter().filter(|action| !action.isHidden()) {
        fit_button(action)?;
        let frame = action.frame();
        if frame.origin.y + frame.size.height > reserved
            || frame.max().x > crate::INSET + narrow_width
        {
            return Err("3D actions must fit in the reserved narrow card area.".into());
        }
    }
    // Verify rich bulleted Markdown Ask bubble (tight bottom padding, zero dead void, crisp hanging indents,
    // top border unclipped), plus Command Palette (⌘K), Dropzone overlay, and Appearance switcher.
    let mut elevated = App::new(&delegate, mtm, 640.0);
    elevated.model3d.available = true;
    elevated.receive(Incoming::Status(Ok(json!({
        "model3d": true,
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 2240.0, "battery_soc": 86.0},
            "decision": {"allowed": true, "surplus_w": 1610.0},
            "burst": {"allowed": true, "min_surplus_w": 500.0},
            "voice": {"allowed": true}
        },
        "system": {
            "cluster": {
                "ok": true,
                "totals": {
                    "devices": 6,
                    "online": 4,
                    "busy": 0,
                    "standby": 2,
                    "offline": 0,
                    "inflight": 0,
                    "total_slots": 8
                }
            }
        }
    }))));
    elevated.live.append(
        "You",
        "Summarize how Fluxibri handles solar power, local routing, and offline voice.",
        true,
        None,
        mtm,
    );
    let bullet_reply = "### Household Solar Architecture\n\n\
        Fluxibri coordinates every local request against live photovoltaic surplus before dispatching to hardware:\n\n\
        - **Single admission authority:** Powergate evaluates solar generation, household load, and battery state before granting inference capacity so uncertain telemetry always fails closed.\n\
        - **Dynamic local routing:** Active workers register hardware capabilities and context windows automatically without hardcoding model names or falling back to cloud APIs.\n\
        - **Composable voice pipeline:** Speech recognition, language reasoning, and speech synthesis stay separate and cancel cleanly on barge-in without interrupting durable note writes.\n\n\
        1. **Metered surplus check:** Verifies real-time watts and burst headroom before admitting heavy tasks.\n\
        2. **Graceful queueing:** Holds non-urgent background tasks until solar surplus returns.\n\n\
        > Everything remains private on your local network unless you explicitly invoke web research.";
    elevated.handle_reply(
        Request::Ask,
        json!({
            "exit_code": 0,
            "receipt": {
                "answer": bullet_reply,
                "served_model": "large-12b",
                "served_channel": "gpu-box",
                "elapsed_ms": 1800
            }
        }),
    );
    elevated.input.setStringValue(&string("Check battery trend for tonight"));
    elevated.layout();
    let bullet_rendered = elevated
        .live
        .last_rendered_text()
        .ok_or("Bulleted Markdown bubble produced no rendered text.")?;
    for required in ["•\t", "1.\t", "2.\t", "▍\t"] {
        if !bullet_rendered.contains(required) {
            return Err(format!(
                "Bulleted Markdown bubble lost hanging-indent tab marker {required:?}."
            ));
        }
    }
    for raw_syntax in ["**", "### "] {
        if bullet_rendered.contains(raw_syntax) {
            return Err(format!("Raw Markdown syntax {raw_syntax:?} leaked into bubble."));
        }
    }
    let first_card = elevated
        .live
        .first_card_frame()
        .ok_or("First bubble missing in bulleted timeline.")?;
    if (first_card.origin.y - crate::views::TIMELINE_TOP_PAD).abs() > 0.5 {
        return Err("First bubble must start at TIMELINE_TOP_PAD (14 pt) so its top rim is never clipped.".into());
    }
    let last_card = elevated
        .live
        .last_card_frame()
        .ok_or("Bulleted assistant bubble missing.")?;
    let body_frame = elevated
        .live
        .last_body_frame()
        .ok_or("Bulleted assistant body missing.")?;
    let actions_bottom = elevated
        .live
        .last_actions_bottom()
        .ok_or("Bulleted assistant actions missing.")?;
    elevated.live.check_last_actions(bullet_reply)?;
    let bottom_margin = last_card.size.height - actions_bottom;
    let body_to_actions = actions_bottom - 20.0 - body_frame.max().y;
    if !(8.0..=14.0).contains(&bottom_margin) || !(4.0..=10.0).contains(&body_to_actions) {
        return Err(format!(
            "Assistant bubble bottom spacing drifted (body_to_actions={body_to_actions:.1}, bottom_margin={bottom_margin:.1})."
        ));
    }
    if body_frame.size.height > 440.0 {
        return Err(format!(
            "Bulleted assistant bubble height looks overestimated ({:.1} pt).",
            body_frame.size.height
        ));
    }
    snapshot(&elevated.root, output, "ask-bullets.png", false, mtm)?;
    snapshot(&elevated.root, output, "ask-bullets-dark.png", true, mtm)?;

    elevated.set_size(crate::MIN_WIDTH, 520.0);
    fit_button(&elevated.palette_button)?;
    elevated.navigation.check_tabs_fit()?;
    snapshot(&elevated.root, output, "ask-bullets-narrow.png", false, mtm)?;
    elevated.set_size(1440.0, 900.0);
    fit_button(&elevated.palette_button)?;
    snapshot(&elevated.root, output, "ask-bullets-wide-dark.png", true, mtm)?;
    elevated.set_size(crate::WIDTH, 640.0);

    // Command Palette (⌘K) overlay geometry, fuzzy filtering, and Light + Dark snapshots.
    elevated.open_palette(false);
    if !elevated.palette.is_open() || elevated.palette.view().isHidden() {
        return Err("Command Palette did not open.".into());
    }
    let pal_card = elevated.palette.card_frame();
    if pal_card.origin.x < 8.0
        || pal_card.max().x > elevated.width - 8.0
        || pal_card.origin.y < 16.0
        || pal_card.max().y > elevated.height - 12.0
    {
        return Err("Command Palette card overflowed the standard window bounds.".into());
    }
    snapshot(&elevated.root, output, "command-palette.png", false, mtm)?;
    snapshot(&elevated.root, output, "command-palette-dark.png", true, mtm)?;

    elevated.palette.set_query("dark");
    let hits = elevated.palette.filtered_titles();
    if hits.first().map(String::as_str) != Some("Theme: Dark") {
        return Err(format!("Command Palette fuzzy query 'dark' returned {hits:?}."));
    }
    elevated.set_size(crate::MIN_WIDTH, 480.0);
    let narrow_pal = elevated.palette.card_frame();
    if narrow_pal.origin.x < 8.0
        || narrow_pal.max().x > crate::MIN_WIDTH - 8.0
        || narrow_pal.max().y > 480.0 - 8.0
    {
        return Err("Command Palette card overflowed the narrow 456 pt window bounds.".into());
    }
    snapshot(&elevated.root, output, "command-palette-narrow.png", true, mtm)?;
    elevated.set_size(crate::WIDTH, 640.0);
    elevated.close_palette(false);
    if elevated.palette.is_open() || !elevated.palette.view().isHidden() {
        return Err("Closing Command Palette must hide the overlay cleanly.".into());
    }

    // Drag-and-Drop Dropzone overlay in Light + Dark.
    elevated.set_dropzone_visible(true, false);
    if !elevated.dropzone.is_visible() || elevated.dropzone.isHidden() {
        return Err("Dropzone overlay did not become visible.".into());
    }
    snapshot(&elevated.root, output, "dropzone.png", false, mtm)?;
    snapshot(&elevated.root, output, "dropzone-dark.png", true, mtm)?;
    elevated.set_dropzone_visible(false, false);
    if elevated.dropzone.is_visible() || !elevated.dropzone.isHidden() {
        return Err("Hiding Dropzone overlay must clear visibility cleanly.".into());
    }

    // Dynamic Theme Switcher checkmarks (non-persisting so user defaults stay untouched).
    for (mode, expected_idx) in [
        (crate::AppearanceMode::Light, 1usize),
        (crate::AppearanceMode::Dark, 2usize),
        (crate::AppearanceMode::System, 0usize),
    ] {
        elevated.apply_appearance(mode, false);
        for (idx, item) in elevated.appearance_items.iter().enumerate() {
            let expected = if idx == expected_idx {
                NSControlStateValueOn
            } else {
                NSControlStateValueOff
            };
            if item.state() != expected {
                return Err("Appearance submenu checkmarks did not track the active theme.".into());
            }
        }
    }

    // Native AppKit Studio Glossy OpenUI-Lang widgets: streaming progression, mixed Markdown +
    // OpenUI rendering across all 8 primitives, fail-closed fallback, and Light/Dark/Narrow views.
    let mut openui_app = App::new(&delegate, mtm, 1160.0);
    openui_app.receive(Incoming::Status(Ok(json!({
        "setup": {"pi_runner_available": true},
        "power": {
            "reachable": true,
            "mode": "on",
            "source": "exporter",
            "signals": {"pv_w": 2240.0, "battery_soc": 86.0},
            "decision": {"allowed": true, "surplus_w": 1610.0},
            "burst": {"allowed": true, "min_surplus_w": 500.0},
            "voice": {"allowed": true}
        },
        "system": {
            "cluster": {
                "ok": true,
                "totals": {
                    "devices": 5,
                    "online": 4,
                    "busy": 0,
                    "standby": 1,
                    "offline": 0,
                    "inflight": 0,
                    "total_slots": 8
                }
            }
        }
    }))));
    openui_app.live.append(
        "You",
        "Show live solar surplus and active worker throughput.",
        true,
        None,
        mtm,
    );

    // 1. Progressive streaming draft renders partial OpenUI block cleanly.
    let streaming_draft = "Live telemetry:\n\n```openui\nroot = Stack([stats, chart])\nstats = MetricRow([\n  Metric(\"Solar Surplus\", \"+1.610 W\", \"+18%\", \"ok\"),\n  Metric(\"Active Fleet\", \"4 / 5\", \"150 tok/s\", \"accent\")\n])\nchart = BarChart(\"Throughput\", [\n  Bar(\"gpu-box\", 150";
    openui_app.live.set_draft("Fluxibri", streaming_draft, mtm);
    if openui_app.live.last_openui_widget_count() != 1 {
        return Err("Streaming OpenUI draft did not render completed MetricRow progressively.".into());
    }
    openui_app.live.check_last_openui_layout()?;

    // 2. Completed mixed Markdown + OpenUI answer covering all 8 primitives.
    let openui_reply = "Solar generation covers full local burst capacity right now:\n\n```openui\nroot = Stack([stats, card, badges, tips])\nstats = MetricRow([\n  Metric(\"Solar Surplus\", \"+1.610 W\", \"+18%\", \"ok\"),\n  Metric(\"Active Fleet\", \"4 / 5\", \"150 tok/s\", \"accent\"),\n  Metric(\"Daily Budget\", \"24.5 Wh\", \"12% used\", \"info\")\n])\ncard = Card(\"Worker Telemetry\", [chart, tbl, note], \"Measured on active local fleet\")\nchart = BarChart(\"Decode Throughput\", [\n  Bar(\"gpu-box\", 150, 180, \"tok/s\", \"ok\"),\n  Bar(\"local-mlx\", 58.4, 180, \"tok/s\", \"accent\"),\n  Bar(\"edge-a\", 16, 180, \"tok/s\", \"info\")\n])\ntbl = Table([\"Worker\", \"Role\", \"Draw\", \"Latency\"], [[\"gpu-box\", \"Burst GPU\", \"180 W\", \"165 ms\"], [\"local-mlx\", \"Vision MLX\", \"18 W\", \"310 ms\"], [\"edge-a\", \"Edge NPU\", \"15 W\", \"210 ms\"]])\nnote = Callout(\"Admission Ready\", \"High solar surplus permits full burst routing with zero cloud fallback.\", \"ok\")\nbadges = BadgeRow([Badge(\"Solar Live\", \"ok\"), Badge(\"Burst Ready\", \"accent\"), Badge(\"Local Only\", \"info\"), Badge(\"16 GB Ceiling\", \"warn\")])\ntips = List([\"Route long synthesis prompts while midday surplus holds.\", \"Queue overnight batch jobs so Powergate waits for sunrise.\"])\n```\n\nAll readings come directly from the local Powergate exporter.";
    openui_app.handle_reply(
        Request::Ask,
        json!({
            "exit_code": 0,
            "receipt": {
                "answer": openui_reply,
                "served_model": "large-12b",
                "served_channel": "gpu-box",
                "elapsed_ms": 940
            }
        }),
    );
    openui_app.layout();
    if openui_app.live.last_openui_widget_count() != 1 {
        return Err("Completed OpenUI assistant bubble did not render native widgets.".into());
    }
    openui_app.live.check_last_openui_layout()?;
    openui_app.live.check_last_actions(openui_reply)?;
    let openui_md = openui_app
        .live
        .last_rendered_text()
        .ok_or("OpenUI mixed bubble missing surrounding Markdown text.")?;
    if !openui_md.contains("Solar generation covers full local burst capacity")
        || !openui_md.contains("local Powergate exporter")
    {
        return Err("OpenUI mixed bubble lost surrounding Markdown prose.".into());
    }
    snapshot(&openui_app.root, output, "openui.png", false, mtm)?;
    snapshot(&openui_app.root, output, "openui-dark.png", true, mtm)?;

    // 3. Narrow 456 pt viewport: MetricRow wraps cleanly to 2-up with zero overflow/clipping.
    openui_app.set_size(crate::MIN_WIDTH, 1340.0);
    openui_app.live.check_last_openui_layout()?;
    openui_app.live.check_last_actions(openui_reply)?;
    snapshot(&openui_app.root, output, "openui-narrow.png", false, mtm)?;
    openui_app.set_size(crate::WIDTH, 1160.0);

    // 4. Malformed OpenUI block fails closed back to Markdown with zero widgets and zero crash.
    let malformed = "Fallback check:\n\n```openui\nroot = BrokenWidget(\"nope\"\n```";
    openui_app
        .live
        .append("Fluxibri", malformed, false, None, mtm);
    if openui_app.live.last_openui_widget_count() != 0 {
        return Err("Malformed OpenUI block must fail closed to Markdown.".into());
    }
    openui_app.live.check_last_actions(malformed)?;

    println!(
        "AppKit layout checks passed for Ask, bulleted Markdown, OpenUI native widgets, Command Palette (⌘K), Dropzone, Theme Switcher, saved memories, Voice, answer sources, clarification, inline Photo Booth, receipts, 3D maps, 3D design, Network Settings, and Models & Benchmarks."
    );
    Ok(())
}

pub fn typing(booth: bool) -> ! {
    struct Check {
        _delegate: Retained<Delegate>,
        booth: bool,
    }

    fn after_launch(context: *mut c_void, run: extern "C" fn(*mut c_void)) {
        unsafe {
            dispatch_after_f(
                dispatch_time(0, 400_000_000),
                std::ptr::addr_of!(crate::_dispatch_main_q).cast(),
                context,
                run,
            );
        }
    }

    extern "C" fn show(context: *mut c_void) {
        let check = unsafe { &*context.cast::<Check>() };
        let ask = crate::with_app(|app| {
            if check.booth {
                app.input.setStringValue(&string("/cheese"));
                app.update_send_state();
                app.reveal();
                Some(app.send.clone())
            } else {
                app.reveal();
                None
            }
        });
        if let Some(Some(ask)) = ask {
            // Use the native Ask button and its real target/action dispatch.
            // Check retains the delegate (the button's target) until the test ends.
            unsafe { ask.performClick(None) };
        }
        after_launch(context, check_typing);
    }

    extern "C" fn check_typing(context: *mut c_void) {
        let check = unsafe { Box::from_raw(context.cast::<Check>()) };
        let result = if check.booth {
            crate::with_app(|app| {
                app.photo
                    .as_mut()
                    .ok_or("Ask did not open Photo Booth for /cheese.")?
                    .check_typing(&app.live)?;
                app.close_booth();
                if !app.window.isVisible() || !app.input.stringValue().is_empty() {
                    return Err("Closing Photo Booth must return to the Ask composer.".into());
                }
                app.window.close();
                Ok(())
            })
            .unwrap_or_else(|| Err("The typing test did not start Fluxibri.".into()))
        } else if let Some(input) = crate::with_app(|app| app.input.clone()) {
            type_in(&input, "Ask").and_then(|_| {
                crate::with_app(|app| {
                    if !app.send.isEnabled() {
                        return Err("Typing should enable the primary action.".into());
                    }
                    check_windows(app, &check._delegate)
                })
                .unwrap_or_else(|| Err("The typing test did not start Fluxibri.".into()))
            })
        } else {
            Err("The typing test did not start Fluxibri.".into())
        };
        match result {
            Ok(()) => {
                println!("AppKit received a typed character and kept the editor active.");
                if !check.booth {
                    println!("AppKit window focus, movement, close, reopen, and draft retention passed.");
                }
                std::process::exit(0);
            }
            Err(error) => {
                eprintln!("{error}");
                std::process::exit(1);
            }
        }
    }

    let mtm = MainThreadMarker::new().expect("Run the typing check on the main thread.");
    let native = NSApplication::sharedApplication(mtm);
    let delegate: Retained<Delegate> = unsafe { msg_send![Delegate::alloc(mtm), init] };
    native.setDelegate(Some(objc2::runtime::ProtocolObject::from_ref(&*delegate)));
    let context = Box::into_raw(Box::new(Check {
        _delegate: delegate,
        booth,
    }))
    .cast();
    after_launch(context, show);
    native.run();
    std::process::exit(1);
}

fn check_windows(app: &mut App, delegate: &Delegate) -> session::Result<()> {
    let network = crate::network_settings::Window::new(&app.window, delegate.as_ref(), app.mtm);
    let document = NSWindowStyleMask::Titled | NSWindowStyleMask::Closable | NSWindowStyleMask::Miniaturizable;
    if ![&app.window, &network.window].into_iter().all(|window| {
        window.level() == 0 && window.styleMask().contains(document) && window.parentWindow().is_none()
    }) {
        return Err("Ask and Network Settings must be independent standard windows.".into());
    }
    let draft = app.input.stringValue();
    network.show(app.mtm);
    if !network.window.isKeyWindow() || !app.window.isVisible() {
        return Err("Network Settings must come forward independently of Ask.".into());
    }
    app.reveal();
    if !app.window.isKeyWindow() || !network.window.isVisible() {
        return Err("Ask must come forward independently of Network Settings.".into());
    }
    let original = app.window.frame().origin;
    app.window.setFrameOrigin(NSPoint::new(original.x + 12.0, original.y - 12.0));
    let moved = app.window.frame().origin;
    if moved == original {
        return Err("The Ask window could not be moved.".into());
    }
    app.window.performClose(None);
    if app.window.isVisible() || !network.window.isVisible() {
        return Err("Closing Ask must leave Network Settings visible.".into());
    }
    app.reveal();
    if app.window.frame().origin != moved || app.input.stringValue() != draft {
        return Err("Reopening Ask must keep its position and draft.".into());
    }
    network.show(app.mtm);
    let close = key_event(&network.window, "w", NSEventModifierFlags::Command, 13)?;
    let handled = NSApplication::sharedApplication(app.mtm)
        .mainMenu()
        .is_some_and(|menu| menu.performKeyEquivalent(&close));
    if !handled {
        return Err("The Window menu did not handle Command-W.".into());
    }
    if network.window.isVisible() || !app.window.isVisible() {
        return Err("Closing Network Settings must leave Ask visible.".into());
    }
    app.window.performClose(None);
    Ok(())
}

pub(crate) fn type_in(field: &NSTextField, name: &str) -> session::Result<()> {
    let window = field
        .window()
        .ok_or_else(|| format!("{name} has no window."))?;
    if !window.isKeyWindow() {
        return Err(format!(
            "{name} does not accept keyboard events because its window is not key."
        ));
    }
    let event = key_event(&window, "x", NSEventModifierFlags::empty(), 7)?;
    let editor = field
        .currentEditor()
        .ok_or_else(|| format!("{name} has no active text editor."))?;
    let before = editor.string().length();
    window.sendEvent(&event);
    if editor.string().length() != before + 1 {
        return Err(format!("{name} did not receive the typed character."));
    }
    Ok(())
}

fn key_event(
    window: &NSWindow,
    characters: &str,
    modifiers: NSEventModifierFlags,
    key_code: u16,
) -> session::Result<Retained<NSEvent>> {
    let key = string(characters);
    let event: Option<Retained<NSEvent>> = unsafe {
        msg_send![NSEvent::class(), keyEventWithType: NSEventType::KeyDown,
            location: NSPoint::new(0.0, 0.0), modifierFlags: modifiers,
            timestamp: 0.0_f64, windowNumber: window.windowNumber(),
            context: std::ptr::null::<objc2::runtime::AnyObject>(),
            characters: &*key, charactersIgnoringModifiers: &*key, isARepeat: false, keyCode: key_code]
    };
    event.ok_or_else(|| "AppKit could not create the typing test event.".into())
}

/// Submit using the actual AppKit composer, then tear down the frontend as soon as the task is acknowledged.
pub fn submit_model3d(
    socket: &Path,
    prompt: &str,
    image: Option<&Path>,
) -> session::Result<String> {
    let status = session::workspace_status(socket)?;
    if status["model3d"] != true {
        return Err("The supplied session service does not advertise 3D design.".into());
    }
    let mtm = MainThreadMarker::new().ok_or("Run the AppKit submission on the main thread.")?;
    let delegate: Retained<Delegate> = unsafe { msg_send![Delegate::alloc(mtm), init] };
    let mut app = App::new(&delegate, mtm, 494.0);
    app.socket = socket.to_owned();
    app.model3d.available = true;
    app.action(crate::model3d::MODE, &delegate);
    if let Some(path) = image {
        let access = session::call(
            socket,
            "config.effective",
            json!({"include_document_roots": true}),
            Some(Duration::from_secs(5)),
        )?;
        let attachment =
            crate::views::Attachment::open(path.to_owned(), &crate::document_roots(&access))?;
        crate::model3d::validate_reference(&attachment.path)?;
        app.attachment(Ok(attachment));
    }
    app.input.setStringValue(&string(prompt));
    app.send(&delegate);
    if !app.busy {
        return Err("The native composer did not submit the 3D task.".into());
    }
    crate::APP.with(|slot| *slot.borrow_mut() = Some(app));
    let end = Instant::now() + Duration::from_secs(31);
    while Instant::now() < end && crate::with_app(|app| app.busy).unwrap_or(false) {
        // The real completion uses the app's main dispatch queue.
        unsafe { CFRunLoopRunInMode(kCFRunLoopDefaultMode, 0.1, 0) };
    }
    let app = crate::APP
        .with(|slot| slot.borrow_mut().take())
        .ok_or("The native app closed before confirmation.")?;
    app.model3d
        .ask
        .map(|job| job.id)
        .ok_or_else(|| "The native app received no confirmed 3D task ID.".into())
}
