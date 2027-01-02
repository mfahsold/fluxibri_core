//! Native macOS Settings window for model routing, fleet benchmarking, and local Mac worker swaps.
//!
//! All routes, channels, local workers, and packs are populated dynamically from
//! `fluxibri-sessiond` (`models.inventory` and `models.benchmarks.history`).
//!
//! Cohesive submodules:
//! - [`data`]: Pure JSON inventory/history extraction, fleet reordering, alias merging, and table formatting
//! - [`ui`]: Deduplicated AppKit settings cards, section headers, footers, popups, and dialogs
//! - [`tabs`]: Static builders for the 3 tabs (`Routing & Fleet`, `Benchmarks & Compare`, `Local Workers`)
//! - [`lists`]: Dynamic scrollable row/card rebuilders for fleet priority, channels, candidates, and workers

mod data;
mod lists;
mod tabs;
mod ui;

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{MainThreadMarker, Message};
use objc2_app_kit::*;
use objc2_foundation::NSSize;
use serde_json::{Map, Value, json};
use std::path::PathBuf;
use std::time::Duration;

use crate::system_overview::{add_window_title, apply_primary_neon_button};
use crate::views::{
    CONTROL_HEIGHT, Canvas, NeonStyle, NeonTabBar, TITLEBAR_INSET, description, link_color, rect,
    show_window, string, style_neon_window, window_origin, workspace_window,
};
use crate::{Incoming, post, session};

use data::{
    alias_names, build_save_apply_payload, channel_routes, channel_specs_by_route,
    derive_swap_alias, extract_action_message, extract_fleet_members,
    extract_latest_history_results, format_benchmark_table_with_specs, has_non_empty_object,
    merge_aliases_with_fleet, parse_progress_line, proposed_tier_picks, reorder_fleet_members,
};
use lists::{
    CandidateCheckbox, ChannelRow, FleetRowControls, WorkerCardControls, rebuild_candidates,
    rebuild_channels, rebuild_fleet_priority, rebuild_workers,
};
use tabs::{
    BenchTabViews, RoutingTabViews, WorkersTabViews, build_bench_tab, build_routing_tab,
    build_workers_tab,
};
#[cfg(debug_assertions)]
use ui::check_button_row;
use ui::{confirm_dialog, populate_popup, popup_title, select_or_add_popup_item};

pub const TAB_SWITCH: isize = 51;
pub const REFRESH: isize = 52;
pub const SAVE_APPLY: isize = 53;
pub const ROLLBACK_GATE: isize = 54;
pub const RUN_BENCHMARK: isize = 55;
pub const APPLY_RANKING: isize = 56;
pub const COPY_TABLE: isize = 57;
pub const BENCH_PROFILE: isize = 58;

const MAX_WORKERS: usize = 16;
const WORKER_UNLOAD_BASE: isize = 500;
const WORKER_SWAP_BASE: isize = 520;
const WORKER_ROLLBACK_BASE: isize = 540;
const MAX_FLEET_MEMBERS: usize = 32;
const FLEET_UP_BASE: isize = 560;
const FLEET_DOWN_BASE: isize = 600;

const WIDTH: f64 = 720.0;
const HEIGHT: f64 = 760.0;
const MARGIN: f64 = 20.0;
const CONTENT_W: f64 = WIDTH - 2.0 * MARGIN;
const TAB_Y: f64 = TITLEBAR_INSET + 6.0;
const TAB_H: f64 = 34.0;
const BODY_Y: f64 = TAB_Y + TAB_H + 12.0;
const BODY_H: f64 = HEIGHT - BODY_Y - 18.0;
const FOOTER_Y: f64 = BODY_H - CONTROL_HEIGHT;

const KV_PRESETS: &[&str] = &["Auto", "4096", "8192", "16384", "32768", "65536"];

pub fn handles_action(tag: isize) -> bool {
    (TAB_SWITCH..=BENCH_PROFILE).contains(&tag)
        || (WORKER_UNLOAD_BASE..WORKER_ROLLBACK_BASE + MAX_WORKERS as isize).contains(&tag)
        || (FLEET_UP_BASE..FLEET_UP_BASE + MAX_FLEET_MEMBERS as isize).contains(&tag)
        || (FLEET_DOWN_BASE..FLEET_DOWN_BASE + MAX_FLEET_MEMBERS as isize).contains(&tag)
}

pub struct Window {
    pub window: Retained<NSWindow>,
    mtm: MainThreadMarker,
    target: Retained<AnyObject>,
    tabs: Retained<NeonTabBar>,
    tab_views: [Retained<Canvas>; 3],
    active_tab: usize,

    routing: RoutingTabViews,
    bench: BenchTabViews,
    workers: WorkersTabViews,

    fleet_rows: Vec<FleetRowControls>,
    fleet_members: Vec<Value>,
    fleet_dirty: bool,
    channel_rows: Vec<ChannelRow>,
    candidate_checks: Vec<CandidateCheckbox>,
    worker_cards: Vec<WorkerCardControls>,

    inventory: Option<Value>,
    rankings: Value,
    latest_results: Value,
    latest_run_meta: String,
    proposed_aliases: Option<Value>,
    pending_aliases: Option<Value>,
    loaded: bool,
    busy: bool,
    benchmarking: bool,
}

impl Window {
    pub fn new(workspace: &NSWindow, target: &AnyObject, mtm: MainThreadMarker) -> Self {
        let window = workspace_window("Models & Benchmarks", WIDTH, HEIGHT, true, mtm);
        style_neon_window(&window);
        window.setContentMinSize(NSSize::new(680.0, 620.0));
        if let Some(screen) = workspace.screen() {
            let visible = screen.visibleFrame();
            let origin = window_origin(workspace.frame(), window.frame().size, visible);
            window.setFrameOrigin(origin);
        }

        let root = Canvas::new_backdrop(rect(0.0, 0.0, WIDTH, HEIGHT), mtm);
        root.setAutoresizingMask(
            NSAutoresizingMaskOptions::ViewWidthSizable
                | NSAutoresizingMaskOptions::ViewHeightSizable,
        );
        add_window_title(&root, "Models & Benchmarks", WIDTH, mtm);

        let tabs = NeonTabBar::new(
            &[
                "Routing & Fleet",
                "Benchmarks & Compare",
                "Local Workers (Mac)",
            ],
            TAB_SWITCH,
            target,
            mtm,
        );
        tabs.setFrame(rect(MARGIN, TAB_Y, CONTENT_W, TAB_H));
        tabs.setAutoresizingMask(NSAutoresizingMaskOptions::ViewWidthSizable);
        description(&tabs, "Models & Benchmarks sections");
        root.addSubview(&tabs);

        let tab_frame = rect(MARGIN, BODY_Y, CONTENT_W, BODY_H);
        let routing_view = Canvas::new(tab_frame, mtm);
        let bench_view = Canvas::new(tab_frame, mtm);
        let workers_view = Canvas::new(tab_frame, mtm);
        for (idx, view) in [&routing_view, &bench_view, &workers_view]
            .into_iter()
            .enumerate()
        {
            view.setAutoresizingMask(
                NSAutoresizingMaskOptions::ViewWidthSizable
                    | NSAutoresizingMaskOptions::ViewHeightSizable,
            );
            view.setHidden(idx != 0);
            root.addSubview(view);
        }

        let routing = build_routing_tab(&routing_view, target, mtm);
        let bench = build_bench_tab(&bench_view, target, mtm);
        let workers = build_workers_tab(&workers_view, target, mtm);

        window.setContentView(Some(&root));
        window.setInitialFirstResponder(Some(&tabs));

        let instance = Self {
            window,
            mtm,
            target: target.retain(),
            tabs,
            tab_views: [routing_view, bench_view, workers_view],
            active_tab: 0,
            routing,
            bench,
            workers,
            fleet_rows: Vec::new(),
            fleet_members: Vec::new(),
            fleet_dirty: false,
            channel_rows: Vec::new(),
            candidate_checks: Vec::new(),
            worker_cards: Vec::new(),
            inventory: None,
            rankings: Value::Null,
            latest_results: Value::Null,
            latest_run_meta: String::new(),
            proposed_aliases: None,
            pending_aliases: None,
            loaded: false,
            busy: false,
            benchmarking: false,
        };
        instance.update_controls();
        instance
    }

    pub fn show(&self, mtm: MainThreadMarker) {
        show_window(&self.window, mtm);
    }

    fn switch_to_tab(&mut self, index: usize, sync_bar: bool) {
        let clamped = index.min(2);
        self.active_tab = clamped;
        if sync_bar {
            self.tabs.setSelectedSegment(clamped as isize);
        }
        for (i, view) in self.tab_views.iter().enumerate() {
            view.setHidden(i != clamped);
        }
    }

    #[cfg(debug_assertions)]
    pub fn select_tab(&mut self, index: usize) {
        self.switch_to_tab(index, true);
    }

    pub fn load(&mut self, socket: PathBuf) {
        if self.busy || self.benchmarking {
            return;
        }
        self.busy = true;
        self.set_feedback("Loading model inventory and benchmark history…");
        self.routing.banner.set_style(NeonStyle::Waiting);
        self.update_controls();
        std::thread::spawn(move || {
            let result = (|| -> session::Result<Value> {
                let inventory = session::call(
                    &socket,
                    "models.inventory",
                    json!({}),
                    Some(Duration::from_secs(8)),
                )?;
                let history = session::call(
                    &socket,
                    "models.benchmarks.history",
                    json!({"limit": 50}),
                    Some(Duration::from_secs(8)),
                )
                .ok();
                Ok(json!({
                    "inventory": inventory,
                    "history": history,
                }))
            })();
            post(Incoming::ModelsState(result));
        });
    }

    pub fn finish_load(&mut self, result: session::Result<Value>) {
        self.busy = false;
        match result {
            Ok(payload) => {
                let (inventory, history) = if payload.get("inventory").is_some_and(Value::is_object)
                {
                    (
                        payload["inventory"].clone(),
                        payload.get("history").filter(|v| v.is_object()).cloned(),
                    )
                } else {
                    (payload, None)
                };
                self.loaded = true;
                self.apply_inventory(inventory);
                if let Some(history) = history {
                    self.apply_history(&history);
                }
                self.set_feedback("Inventory ready · passive check");
            }
            Err(error) => {
                self.routing.banner.set_style(NeonStyle::Refusal);
                self.routing
                    .status_title
                    .setStringValue(&string("Models & Benchmarks unavailable"));
                self.routing.status_detail.setStringValue(&string(&error));
                self.routing.status_badge.setStringValue(&string("Offline"));
                self.set_feedback(&error);
            }
        }
        self.update_controls();
    }

    pub fn finish_benchmark_progress(&mut self, line: String) {
        if !self.benchmarking {
            return;
        }
        let (counts, detail) = parse_progress_line(&line);
        if let Some((done, total)) = counts {
            let frac = if total > 0 {
                (done as f64 / total as f64).clamp(0.0, 1.0)
            } else {
                0.0
            };
            self.bench.meter.set_fraction(frac);
            self.bench
                .progress_counter
                .setStringValue(&string(&format!("{done} / {total}")));
            self.bench.progress_title.setStringValue(&string(&format!(
                "Running {} benchmark ({done}/{total})…",
                self.selected_profile()
            )));
        }
        if !detail.is_empty() {
            self.bench.progress_detail.setStringValue(&string(detail));
        }
    }

    pub fn finish_benchmark_done(&mut self, result: session::Result<Value>) {
        self.benchmarking = false;
        self.set_bench_spinner(false);
        match result {
            Ok(value) => {
                self.bench.progress_card.set_style(NeonStyle::Solar);
                self.bench.meter.set_fraction(1.0);
                let run_id = value["run_id"].as_str().unwrap_or("");
                let profile = value["profile"]
                    .as_str()
                    .unwrap_or_else(|| self.selected_profile());
                let count = value["results"].as_array().map_or(0, Vec::len);
                let summary = value["summary"]
                    .as_str()
                    .filter(|s| !s.is_empty())
                    .map(str::to_owned)
                    .unwrap_or_else(|| {
                        if run_id.is_empty() {
                            format!("Completed {profile} benchmark across {count} trial(s).")
                        } else {
                            format!("Run {run_id} completed ({profile}, {count} trial(s)).")
                        }
                    });
                self.bench
                    .progress_title
                    .setStringValue(&string(&format!("Benchmark complete · {profile}")));
                self.bench
                    .progress_counter
                    .setStringValue(&string(&format!("{count} result(s)")));
                self.bench.progress_detail.setStringValue(&string(&summary));
                self.latest_run_meta = if run_id.is_empty() {
                    profile.to_owned()
                } else {
                    format!("run {run_id} · {profile}")
                };
                if value["rankings"].is_object() {
                    self.rankings = value["rankings"].clone();
                }
                if value["results"].is_array() {
                    self.latest_results = value["results"].clone();
                }
                if has_non_empty_object(&value["proposed_aliases"]) {
                    self.proposed_aliases = Some(value["proposed_aliases"].clone());
                }
                self.render_bench_table();
                self.bench.feedback.setStringValue(&string(&summary));
            }
            Err(error) => {
                self.bench.progress_card.set_style(NeonStyle::Refusal);
                self.bench
                    .progress_title
                    .setStringValue(&string("Benchmark failed"));
                self.bench.progress_counter.setStringValue(&string("Error"));
                self.bench.progress_detail.setStringValue(&string(&error));
                self.bench.feedback.setStringValue(&string(&error));
            }
        }
        self.update_controls();
    }

    pub fn finish_action(&mut self, result: session::Result<Value>) {
        self.busy = false;
        match result {
            Ok(value) => {
                let ok = value["ok"] != false;
                let rolled_back = value["rolled_back"] == true;
                let message = extract_action_message(&value);
                if value.get("inventory").is_some_and(Value::is_object) {
                    self.pending_aliases = None;
                    self.fleet_dirty = false;
                    self.apply_inventory(value["inventory"].clone());
                }
                self.routing.banner.set_style(if rolled_back || !ok {
                    NeonStyle::Refusal
                } else {
                    NeonStyle::Solar
                });
                self.set_feedback(&message);
            }
            Err(error) => {
                self.routing.banner.set_style(NeonStyle::Refusal);
                self.set_feedback(&error);
            }
        }
        self.update_controls();
    }

    pub fn action(&mut self, tag: isize, socket: PathBuf) {
        if tag == TAB_SWITCH {
            let next = self.tabs.selectedSegment().clamp(0, 2) as usize;
            self.switch_to_tab(next, false);
            return;
        }
        if tag == COPY_TABLE {
            let text = self.bench.table.string().to_string();
            if text.trim().is_empty() {
                self.bench
                    .feedback
                    .setStringValue(&string("Nothing to copy yet."));
                return;
            }
            let board = NSPasteboard::generalPasteboard();
            board.clearContents();
            let copied =
                board.setString_forType(&string(&text), unsafe { NSPasteboardTypeString });
            self.bench.feedback.setStringValue(&string(if copied {
                "Copied comparison table to clipboard."
            } else {
                "Clipboard unavailable."
            }));
            return;
        }
        if tag == BENCH_PROFILE {
            if let Some(inv) = self.inventory.clone() {
                let profile = self.selected_profile();
                rebuild_candidates(
                    &self.bench.candidates_scroll,
                    &self.bench.candidates_doc,
                    &inv,
                    profile,
                    &mut self.candidate_checks,
                    self.mtm,
                );
            }
            self.render_bench_table();
            self.update_controls();
            return;
        }
        if tag == APPLY_RANKING {
            self.apply_top_ranking_to_routing();
            return;
        }
        if tag == REFRESH {
            self.load(socket);
            return;
        }
        if !self.loaded || self.busy || self.benchmarking {
            return;
        }
        match tag {
            SAVE_APPLY => self.submit_save_apply(socket),
            ROLLBACK_GATE => self.submit_rollback("gate", "Powergate routing", socket),
            RUN_BENCHMARK => self.submit_benchmark(socket),
            t if (FLEET_UP_BASE..FLEET_UP_BASE + MAX_FLEET_MEMBERS as isize).contains(&t) => {
                self.move_fleet_row((t - FLEET_UP_BASE) as usize, -1);
            }
            t if (FLEET_DOWN_BASE..FLEET_DOWN_BASE + MAX_FLEET_MEMBERS as isize).contains(&t) => {
                self.move_fleet_row((t - FLEET_DOWN_BASE) as usize, 1);
            }
            t if (WORKER_UNLOAD_BASE..WORKER_UNLOAD_BASE + MAX_WORKERS as isize).contains(&t) => {
                self.submit_worker_unload((t - WORKER_UNLOAD_BASE) as usize, socket);
            }
            t if (WORKER_SWAP_BASE..WORKER_SWAP_BASE + MAX_WORKERS as isize).contains(&t) => {
                self.submit_worker_swap((t - WORKER_SWAP_BASE) as usize, socket);
            }
            t if (WORKER_ROLLBACK_BASE..WORKER_ROLLBACK_BASE + MAX_WORKERS as isize)
                .contains(&t) =>
            {
                let idx = (t - WORKER_ROLLBACK_BASE) as usize;
                if let Some(worker) = self.worker_cards.get(idx) {
                    let service = worker.service.clone();
                    let label = worker.display_name.clone();
                    self.submit_rollback(&service, &label, socket);
                }
            }
            _ => {}
        }
    }

    fn apply_inventory(&mut self, inventory: Value) {
        let gate_ok = inventory["gate_reachable"] == true;
        let busy = inventory["busy"] == true;
        let mode = inventory["gate_mode"].as_str().unwrap_or("unknown");
        let power = inventory["power_source"].as_str().unwrap_or("unknown");
        let busy_reason = inventory["busy_reason"].as_str().unwrap_or("").trim();

        let (style, title) = if !gate_ok {
            (NeonStyle::Refusal, "Powergate unreachable".to_owned())
        } else if busy {
            (
                NeonStyle::Waiting,
                format!("Powergate busy · Mode: {mode} · Power: {power}"),
            )
        } else {
            (
                NeonStyle::Solar,
                format!("Powergate ready · Mode: {mode} · Power: {power}"),
            )
        };
        self.routing.banner.set_style(style);
        self.routing.status_title.setStringValue(&string(&title));

        let detail = if busy && !busy_reason.is_empty() {
            format!("Changes locked while busy: {busy_reason}")
        } else if let Some(summary) = inventory["summary"].as_str().filter(|s| !s.is_empty()) {
            summary.to_owned()
        } else if !gate_ok {
            "Start Powergate or check your local configuration before applying routing changes."
                .to_owned()
        } else {
            "Changes validate before apply and roll back automatically if Powergate fails readiness."
                .to_owned()
        };
        self.routing.status_detail.setStringValue(&string(&detail));

        let channels = inventory["channels"]
            .as_array()
            .map(Vec::as_slice)
            .unwrap_or(&[]);
        let warm = channels
            .iter()
            .filter(|c| c["backend_running"] == true)
            .count();
        let total = channels.len();
        let badge = if busy {
            "Busy · Mutating actions paused".to_owned()
        } else if gate_ok {
            format!("{total} channels · {warm} warm")
        } else {
            "Gate offline".to_owned()
        };
        self.routing.status_badge.setStringValue(&string(&badge));

        let text_routes = channel_routes(&inventory, Some("text"));
        let vision_routes = channel_routes(&inventory, Some("vision"));
        let all_llm_routes = channel_routes(&inventory, None);
        let aliases = alias_names(&inventory);

        let tiers = &inventory["tiers"];
        let prefs = &inventory["client_prefs"];
        populate_popup(
            &self.routing.tier_small,
            &text_routes,
            tiers["small"].as_str().unwrap_or(""),
        );
        populate_popup(
            &self.routing.tier_large,
            &text_routes,
            tiers["large"].as_str().unwrap_or(""),
        );
        let vision_options = if vision_routes.is_empty() {
            &all_llm_routes
        } else {
            &vision_routes
        };
        populate_popup(
            &self.routing.tier_vision,
            vision_options,
            tiers["vision"].as_str().unwrap_or(""),
        );

        let mut ask_options = aliases;
        for route in &text_routes {
            if !ask_options.contains(route) {
                ask_options.push(route.clone());
            }
        }
        populate_popup(
            &self.routing.pref_ask,
            &ask_options,
            prefs["runtime_model"].as_str().unwrap_or(""),
        );
        populate_popup(
            &self.routing.pref_swarm,
            &ask_options,
            prefs["dossier_swarm_model"].as_str().unwrap_or(""),
        );

        let voice_tier = tiers["voice"].as_str().unwrap_or("").trim();
        let voice_text = if voice_tier.is_empty() {
            "Managed by voice pipeline".to_owned()
        } else {
            format!("{voice_tier} (managed)")
        };
        self.routing
            .tier_voice_value
            .setStringValue(&string(&voice_text));
        self.routing
            .tier_voice_value
            .setToolTip(Some(&string(&voice_text)));

        self.fleet_members = extract_fleet_members(&inventory);
        self.fleet_dirty = false;
        self.update_pool_note();
        rebuild_fleet_priority(
            &self.routing.fleet_scroll,
            &self.routing.fleet_doc,
            &self.fleet_members,
            &mut self.fleet_rows,
            &self.target,
            self.mtm,
        );
        rebuild_channels(
            &self.routing.channels_scroll,
            &self.routing.channels_doc,
            &inventory,
            &mut self.channel_rows,
            self.mtm,
        );
        let profile = self.selected_profile();
        rebuild_candidates(
            &self.bench.candidates_scroll,
            &self.bench.candidates_doc,
            &inventory,
            profile,
            &mut self.candidate_checks,
            self.mtm,
        );
        rebuild_workers(
            &self.workers.scroll,
            &self.workers.doc,
            &inventory,
            &mut self.worker_cards,
            &self.target,
            self.mtm,
        );
        self.inventory = Some(inventory);
    }

    pub(crate) fn move_fleet_row(&mut self, idx: usize, delta: isize) {
        if reorder_fleet_members(&mut self.fleet_members, idx, delta) {
            self.fleet_dirty = true;
            self.update_pool_note();
            rebuild_fleet_priority(
                &self.routing.fleet_scroll,
                &self.routing.fleet_doc,
                &self.fleet_members,
                &mut self.fleet_rows,
                &self.target,
                self.mtm,
            );
            self.update_controls();
            self.routing.feedback.setStringValue(&string(
                "Fleet order updated — click Save & Apply to commit to Powergate.",
            ));
        }
    }

    fn apply_history(&mut self, history: &Value) {
        if history["rankings"].is_object() {
            self.rankings = history["rankings"].clone();
        }
        if let Some(runs) = history["runs"].as_array() {
            let (results, run_id, meta) = extract_latest_history_results(runs);
            if results.is_array() {
                self.latest_results = results;
            }
            if !meta.is_empty() {
                self.latest_run_meta = meta;
            }
            if !run_id.is_empty() {
                self.bench
                    .progress_counter
                    .setStringValue(&string(&format!("Run {run_id}")));
            }
        }
        if has_non_empty_object(&history["proposed_aliases"]) {
            self.proposed_aliases = Some(history["proposed_aliases"].clone());
        }
        if let Some(summary) = history["summary"].as_str().filter(|s| !s.is_empty()) {
            self.bench.progress_detail.setStringValue(&string(summary));
            self.bench.feedback.setStringValue(&string(summary));
        }
        self.render_bench_table();
    }

    fn selected_profile(&self) -> &'static str {
        match self.bench.profile.indexOfSelectedItem() {
            1 => "standard",
            2 => "vision",
            _ => "quick",
        }
    }

    fn selected_candidate_routes(&self) -> Vec<String> {
        self.candidate_checks
            .iter()
            .filter(|c| c.button.state() == NSControlStateValueOn)
            .map(|c| c.route.clone())
            .collect()
    }

    fn render_bench_table(&self) {
        let profile = self.selected_profile();
        let route_specs = channel_specs_by_route(self.inventory.as_ref());
        let rendered = format_benchmark_table_with_specs(
            &self.rankings,
            &self.latest_results,
            profile,
            &self.latest_run_meta,
            &route_specs,
        );
        self.bench.table.setString(&string(&rendered));
    }

    fn apply_top_ranking_to_routing(&mut self) {
        let Some(proposed) = self.proposed_aliases.clone() else {
            self.bench
                .feedback
                .setStringValue(&string("No proposed pool rankings available yet."));
            return;
        };
        let (small_pick, large_pick, vision_pick) =
            proposed_tier_picks(&proposed, &self.rankings);
        if let Some(model) = small_pick {
            select_or_add_popup_item(&self.routing.tier_small, &model);
        }
        if let Some(model) = large_pick {
            select_or_add_popup_item(&self.routing.tier_large, &model);
        }
        if let Some(model) = vision_pick {
            select_or_add_popup_item(&self.routing.tier_vision, &model);
        }
        self.pending_aliases = Some(proposed);
        self.update_pool_note();
        self.switch_to_tab(0, true);
        self.routing.feedback.setStringValue(&string(
            "Proposed pool rankings loaded — review and click Save & Apply to commit.",
        ));
        self.update_controls();
    }

    fn update_pool_note(&self) {
        if self.fleet_dirty {
            self.routing
                .pool_note
                .setStringValue(&string("Fleet order staged — click Save & Apply"));
            self.routing.pool_note.setTextColor(Some(&link_color()));
        } else if self.pending_aliases.is_some() {
            self.routing
                .pool_note
                .setStringValue(&string("Benchmark pools staged — click Save & Apply"));
            self.routing.pool_note.setTextColor(Some(&link_color()));
        } else {
            self.routing.pool_note.setStringValue(&string(""));
            self.routing
                .pool_note
                .setTextColor(Some(&NSColor::secondaryLabelColor()));
        }
    }

    fn submit_save_apply(&mut self, socket: PathBuf) {
        let Some(inventory) = &self.inventory else {
            return;
        };
        if inventory["busy"] == true {
            self.set_feedback("Cannot apply routing while Powergate reports active work.");
            return;
        }
        let tiers = json!({
            "small": popup_title(&self.routing.tier_small),
            "large": popup_title(&self.routing.tier_large),
            "vision": popup_title(&self.routing.tier_vision),
            "voice": inventory["tiers"]["voice"].as_str().unwrap_or(""),
        });
        let client_prefs = json!({
            "runtime_model": popup_title(&self.routing.pref_ask),
            "dossier_swarm_model": popup_title(&self.routing.pref_swarm),
        });
        let mut channel_updates = Map::new();
        for row in &self.channel_rows {
            if let Some(box_ctrl) = &row.thinking_box {
                let checked = box_ctrl.state() == NSControlStateValueOn;
                if row.initial_thinking != Some(checked) {
                    channel_updates
                        .insert(row.name.clone(), json!({"enable_thinking": checked}));
                }
            }
        }
        let aliases = if self.pending_aliases.is_some() || self.fleet_dirty {
            merge_aliases_with_fleet(
                &inventory["aliases"],
                self.pending_aliases.as_ref(),
                self.fleet_dirty.then_some(self.fleet_members.as_slice()),
            )
        } else {
            Value::Null
        };
        let payload = build_save_apply_payload(
            tiers,
            aliases,
            Value::Object(channel_updates),
            client_prefs,
        );

        self.busy = true;
        self.routing.banner.set_style(NeonStyle::Waiting);
        self.set_feedback("Validating and applying routing to Powergate…");
        self.update_controls();
        std::thread::spawn(move || {
            let result = session::call(
                &socket,
                "models.routing.save_apply",
                payload,
                Some(Duration::from_secs(30)),
            );
            post(Incoming::ModelsActionDone(result));
        });
    }

    fn submit_benchmark(&mut self, socket: PathBuf) {
        let routes = self.selected_candidate_routes();
        if routes.is_empty() {
            self.bench
                .feedback
                .setStringValue(&string("Select at least one candidate route to benchmark."));
            return;
        }
        let profile = self.selected_profile().to_owned();
        let compare_thinking = self.bench.compare_thinking.state() == NSControlStateValueOn;
        let payload = json!({
            "routes": routes,
            "profile": profile,
            "compare_thinking": compare_thinking,
        });

        self.benchmarking = true;
        self.bench.progress_card.set_style(NeonStyle::Rainbow);
        self.bench.meter.set_fraction(0.0);
        self.set_bench_spinner(true);
        self.bench
            .progress_title
            .setStringValue(&string(&format!("Running {profile} benchmark…")));
        self.bench
            .progress_counter
            .setStringValue(&string(&format!("0 / {}", routes.len())));
        self.bench
            .progress_detail
            .setStringValue(&string("Waiting for Powergate admission and first worker trial…"));
        self.bench
            .feedback
            .setStringValue(&string("Benchmark in progress…"));
        self.update_controls();

        std::thread::spawn(move || {
            let result = session::call_with_progress(
                &socket,
                "models.benchmark",
                payload,
                None,
                &mut |line| {
                    post(Incoming::ModelsBenchmarkProgress(line.to_owned()));
                },
            );
            post(Incoming::ModelsBenchmarkDone(result));
        });
    }

    fn submit_worker_unload(&mut self, idx: usize, socket: PathBuf) {
        let Some(worker) = self.worker_cards.get(idx) else {
            return;
        };
        let service = worker.service.clone();
        let name = worker.display_name.clone();
        self.busy = true;
        self.set_feedback(&format!("Requesting idle unload for {name}…"));
        self.update_controls();
        std::thread::spawn(move || {
            let result = session::call(
                &socket,
                "models.local.unload",
                json!({"service": service}),
                Some(Duration::from_secs(20)),
            );
            post(Incoming::ModelsActionDone(result));
        });
    }

    fn submit_worker_swap(&mut self, idx: usize, socket: PathBuf) {
        let Some(worker) = self.worker_cards.get(idx) else {
            return;
        };
        let pack_idx = worker.pack_popup.indexOfSelectedItem();
        if pack_idx < 0 || (pack_idx as usize) >= worker.packs.len() {
            self.workers
                .feedback
                .setStringValue(&string("No verified local pack selected."));
            return;
        }
        let pack = worker.packs[pack_idx as usize].clone();
        let kv_text = popup_title(&worker.kv_popup);
        let max_kv_size: Option<u64> = kv_text.parse::<u64>().ok().filter(|v| *v > 0);
        let update_gate_routing = worker.update_routing.state() == NSControlStateValueOn;
        let alias = derive_swap_alias(&pack.id, &worker.active_pack, &worker.active_alias);
        let size_note = pack
            .size_gb
            .map(|gb| format!(" ({gb:.1} GB)"))
            .unwrap_or_default();
        let kv_note = max_kv_size
            .map(|v| v.to_string())
            .unwrap_or_else(|| "Auto".into());
        let port_note = if worker.port > 0 {
            format!(" (:{})", worker.port)
        } else {
            String::new()
        };

        let confirmed = confirm_dialog(
            "Swap local worker pack?",
            &format!(
                "Drain and restart {}{port_note} with:\n\n\
                 • Pack: {}{size_note}\n\
                 • Alias: {alias}\n\
                 • KV window: {kv_note}\n\
                 • Update gate routing: {}\n\n\
                 Local workers share 16 GB unified memory. If the worker fails readiness checks, Fluxibri rolls back automatically.",
                worker.display_name,
                pack.id,
                if update_gate_routing { "Yes" } else { "No" },
            ),
            "Swap Pack",
            self.mtm,
        );
        if !confirmed {
            self.workers
                .feedback
                .setStringValue(&string("Pack swap cancelled."));
            return;
        }

        let service = worker.service.clone();
        let display_name = worker.display_name.clone();
        let mut payload = json!({
            "service": service,
            "pack_id": pack.id,
            "alias": alias,
            "update_gate_routing": update_gate_routing,
            "confirm": true,
        });
        payload["max_kv_size"] = max_kv_size.map_or(Value::Null, |kv| json!(kv));

        self.busy = true;
        self.set_feedback(&format!(
            "Draining and swapping {display_name} to {}…",
            pack.id
        ));
        self.update_controls();
        std::thread::spawn(move || {
            let result = session::call(
                &socket,
                "models.local.swap",
                payload,
                Some(Duration::from_secs(90)),
            );
            post(Incoming::ModelsActionDone(result));
        });
    }

    fn submit_rollback(&mut self, target_id: &str, label: &str, socket: PathBuf) {
        let confirmed = confirm_dialog(
            &format!("Roll back {label}?"),
            &format!(
                "Restore the previous saved backup for {label} and verify service readiness."
            ),
            "Roll Back",
            self.mtm,
        );
        if !confirmed {
            self.set_feedback("Rollback cancelled.");
            return;
        }
        let target_owned = target_id.to_owned();
        self.busy = true;
        self.routing.banner.set_style(NeonStyle::Waiting);
        self.set_feedback(&format!("Rolling back {label}…"));
        self.update_controls();
        std::thread::spawn(move || {
            let result = session::call(
                &socket,
                "models.rollback",
                json!({"target": target_owned, "confirm": true}),
                Some(Duration::from_secs(60)),
            );
            post(Incoming::ModelsActionDone(result));
        });
    }

    fn set_bench_spinner(&self, running: bool) {
        self.bench.spinner.setHidden(!running);
        let title_x = if running { 36.0 } else { 16.0 };
        let frame = self.bench.progress_title.frame();
        self.bench.progress_title.setFrame(rect(
            title_x,
            frame.origin.y,
            500.0 - title_x,
            frame.size.height,
        ));
        unsafe {
            if running {
                self.bench.spinner.startAnimation(None);
            } else {
                self.bench.spinner.stopAnimation(None);
            }
        }
    }

    fn set_feedback(&self, message: &str) {
        let text = string(message);
        for field in [
            &self.routing.feedback,
            &self.bench.feedback,
            &self.workers.feedback,
        ] {
            field.setStringValue(&text);
            field.setToolTip((!message.is_empty()).then_some(&*text));
        }
    }

    fn update_controls(&self) {
        let inv_busy = self
            .inventory
            .as_ref()
            .is_some_and(|inv| inv["busy"] == true);
        let gate_ok = self
            .inventory
            .as_ref()
            .is_some_and(|inv| inv["gate_reachable"] == true);
        let rollback_gate = self
            .inventory
            .as_ref()
            .is_some_and(|inv| inv["rollback_available"]["gate"] == true);

        let idle = !self.busy && !self.benchmarking;
        let can_mutate = self.loaded && idle && !inv_busy;

        self.routing.refresh.setEnabled(idle);
        self.bench.refresh.setEnabled(idle);
        self.workers.refresh.setEnabled(idle);

        for popup in [
            &self.routing.tier_small,
            &self.routing.tier_large,
            &self.routing.tier_vision,
            &self.routing.pref_ask,
            &self.routing.pref_swarm,
        ] {
            popup.setEnabled(can_mutate);
        }
        for row in &self.channel_rows {
            if let Some(box_ctrl) = &row.thinking_box {
                box_ctrl.setEnabled(can_mutate);
            }
        }
        let fleet_len = self.fleet_rows.len();
        for (idx, row) in self.fleet_rows.iter().enumerate() {
            row.up_btn.setEnabled(can_mutate && idx > 0);
            row.down_btn
                .setEnabled(can_mutate && idx + 1 < fleet_len);
        }
        let can_save = can_mutate && gate_ok;
        self.routing.save.setEnabled(can_save);
        apply_primary_neon_button(&self.routing.save, "Save & Apply", crate::theme::VIOLET, can_save);

        let can_rb_gate = can_mutate && rollback_gate;
        self.routing.rollback.setEnabled(can_rb_gate);
        self.routing.rollback.setToolTip(Some(&string(if rollback_gate {
            "Restore the previous Powergate configuration backup."
        } else {
            "No Powergate rollback backup is available yet."
        })));

        // Benchmark tab controls
        let has_candidates = !self.candidate_checks.is_empty();
        self.bench.profile.setEnabled(self.loaded && idle);
        self.bench.compare_thinking.setEnabled(self.loaded && idle);
        for cand in &self.candidate_checks {
            cand.button.setEnabled(self.loaded && idle);
        }
        let can_run_bench = can_mutate && gate_ok && has_candidates;
        self.bench.run.setEnabled(can_run_bench);
        apply_primary_neon_button(
            &self.bench.run,
            "Run Benchmark",
            crate::theme::VIOLET,
            can_run_bench,
        );

        let has_proposed = self.proposed_aliases.is_some();
        let can_apply_pools = self.loaded && idle && has_proposed;
        self.bench.apply_pools.setEnabled(can_apply_pools);
        apply_primary_neon_button(
            &self.bench.apply_pools,
            "Apply Top Ranking to Pools",
            crate::theme::CYAN,
            can_apply_pools,
        );
        self.bench
            .copy
            .setEnabled(!self.bench.table.string().is_empty());

        // Local workers controls
        for worker in &self.worker_cards {
            let has_packs = !worker.packs.is_empty();
            let can_unload = can_mutate && worker.installed && worker.running;
            let can_swap = can_mutate && worker.installed && has_packs;
            let can_rb = can_mutate && worker.installed && worker.rollback_available;
            worker
                .pack_popup
                .setEnabled(can_mutate && worker.installed && has_packs);
            worker.kv_popup.setEnabled(can_mutate && worker.installed);
            worker.update_routing.setEnabled(can_swap);
            worker.unload_btn.setEnabled(can_unload);
            worker.rollback_btn.setEnabled(can_rb);
            worker.swap_btn.setEnabled(can_swap);
            apply_primary_neon_button(
                &worker.swap_btn,
                "Swap Pack…",
                crate::theme::VIOLET,
                can_swap,
            );
        }
    }

    #[cfg(debug_assertions)]
    pub fn check_layout(&self) -> session::Result<()> {
        self.tabs.check_tabs_fit()?;

        for (idx, row) in self.fleet_rows.iter().enumerate() {
            crate::layout_check::fit_button(&row.up_btn)?;
            crate::layout_check::fit_button(&row.down_btn)?;
            let rank = row.rank_label.frame();
            let model = row.model_label.frame();
            let meta = row.meta_label.frame();
            let up = row.up_btn.frame();
            let down = row.down_btn.frame();
            if rank.max().x > model.min().x + 0.5
                || model.max().x > meta.min().x + 0.5
                || meta.max().x > up.min().x + 0.5
                || up.max().x > down.min().x + 0.5
            {
                return Err(format!(
                    "Fleet priority row {idx} controls overlap horizontally."
                ));
            }
        }

        for row in &self.channel_rows {
            let title_frame = row.title_label.frame();
            if let Some(box_ctrl) = &row.thinking_box {
                let box_frame = box_ctrl.frame();
                if title_frame.max().x > box_frame.origin.x + 0.5 {
                    return Err(format!(
                        "Channel {} title overlaps its thinking checkbox.",
                        row.name
                    ));
                }
            }
            let origin_frame = row.origin_label.frame();
            if let Some(meta) = &row.meta_label {
                let meta_frame = meta.frame();
                let metrics_frame = row.metrics_label.frame();
                if meta_frame.max().x > origin_frame.origin.x + 0.5
                    || title_frame.max().y > meta_frame.origin.y + 0.5
                    || meta_frame.max().y > metrics_frame.origin.y + 0.5
                {
                    return Err(format!(
                        "Channel {} declarative metadata row overlaps neighboring labels.",
                        row.name
                    ));
                }
            }
        }

        check_button_row(
            &[
                &self.routing.refresh,
                &self.routing.rollback,
                &self.routing.save,
            ],
            CONTENT_W,
            "Routing & Fleet footer actions must fit cleanly on one row without overlap.",
        )?;

        crate::layout_check::fit_button(&self.bench.run)?;
        let run_frame = self.bench.run.frame();
        let compare_frame = self.bench.compare_thinking.frame();
        if compare_frame.max().x + crate::views::GAP > run_frame.origin.x
            || run_frame.max().x > CONTENT_W
        {
            return Err("Benchmark controls must fit cleanly inside the setup card.".into());
        }
        check_button_row(
            &[
                &self.bench.refresh,
                &self.bench.copy,
                &self.bench.apply_pools,
            ],
            CONTENT_W,
            "Benchmark footer actions must fit cleanly on one row without overlap.",
        )?;

        crate::layout_check::fit_button(&self.workers.refresh)?;
        for worker in &self.worker_cards {
            check_button_row(
                &[&worker.unload_btn, &worker.rollback_btn, &worker.swap_btn],
                worker.card_frame.size.width,
                "Local worker card buttons must fit cleanly on one row without overlap.",
            )?;
            let upd = worker.update_routing.frame();
            if upd.origin.x < worker.rollback_btn.frame().max().x
                || upd.max().x > worker.swap_btn.frame().origin.x
            {
                return Err(
                    "Local worker 'Update gate routing' checkbox overlaps neighboring buttons."
                        .into(),
                );
            }
        }
        Ok(())
    }
}
