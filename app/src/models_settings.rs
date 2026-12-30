//! Native macOS Settings window for model routing, fleet benchmarking, and local Mac worker swaps.
//!
//! All routes, channels, local workers, and packs are populated dynamically from
//! `fluxibri-sessiond` (`models.inventory` and `models.benchmarks.history`).

use objc2::{MainThreadMarker, MainThreadOnly, Message};
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2_app_kit::*;
use objc2_foundation::{NSRect, NSSize};
use serde_json::{Map, Value, json};
use std::collections::{BTreeMap, BTreeSet};
use std::path::PathBuf;
use std::time::Duration;

use crate::system_overview::{add_window_title, apply_primary_neon_button};
use crate::views::{
    CONTROL_HEIGHT, Canvas, ControlRow, NeonStyle, NeonSurface, NeonTabBar, SpectrumMeter,
    TITLEBAR_INSET, button, description, label, link_color, rect, scroll_text_view, show_window,
    status_error_color, status_ok_color, string, style_neon_window, tabular_digits,
    trailing_button, window_origin, workspace_window,
};
use crate::{Incoming, post, session};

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

#[derive(Clone, Debug, PartialEq)]
struct CandidateRoute {
    route: String,
    channel: String,
    capability: String,
    draw_w: Option<f64>,
    warm: bool,
    metadata: session::ChannelMetadata,
}

#[derive(Clone, Debug, PartialEq)]
struct LocalPack {
    id: String,
    kind: String,
    path: String,
    size_gb: Option<f64>,
}

struct ChannelRow {
    name: String,
    initial_thinking: Option<bool>,
    thinking_box: Option<Retained<NSButton>>,
    #[cfg(debug_assertions)]
    title_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    meta_label: Option<Retained<NSTextField>>,
    #[cfg(debug_assertions)]
    metrics_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    origin_label: Retained<NSTextField>,
}

struct FleetRowControls {
    up_btn: Retained<NSButton>,
    down_btn: Retained<NSButton>,
    #[cfg(debug_assertions)]
    rank_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    model_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    meta_label: Retained<NSTextField>,
}

struct CandidateCheckbox {
    route: String,
    button: Retained<NSButton>,
}

struct WorkerCardControls {
    service: String,
    display_name: String,
    port: u64,
    active_pack: String,
    active_alias: String,
    installed: bool,
    running: bool,
    rollback_available: bool,
    packs: Vec<LocalPack>,
    pack_popup: Retained<NSPopUpButton>,
    kv_popup: Retained<NSPopUpButton>,
    update_routing: Retained<NSButton>,
    unload_btn: Retained<NSButton>,
    rollback_btn: Retained<NSButton>,
    swap_btn: Retained<NSButton>,
    #[cfg(debug_assertions)]
    card_frame: NSRect,
}

pub struct Window {
    pub window: Retained<NSWindow>,
    mtm: MainThreadMarker,
    target: Retained<AnyObject>,
    tabs: Retained<NeonTabBar>,
    tab_views: [Retained<Canvas>; 3],
    active_tab: usize,

    // Tab 0 — Routing & Fleet
    routing_banner: Retained<NeonSurface>,
    routing_status_title: Retained<NSTextField>,
    routing_status_detail: Retained<NSTextField>,
    routing_status_badge: Retained<NSTextField>,
    routing_pool_note: Retained<NSTextField>,
    tier_small: Retained<NSPopUpButton>,
    tier_large: Retained<NSPopUpButton>,
    tier_vision: Retained<NSPopUpButton>,
    pref_ask: Retained<NSPopUpButton>,
    pref_swarm: Retained<NSPopUpButton>,
    tier_voice_value: Retained<NSTextField>,
    fleet_scroll: Retained<NSScrollView>,
    fleet_doc: Retained<Canvas>,
    fleet_rows: Vec<FleetRowControls>,
    fleet_members: Vec<Value>,
    fleet_dirty: bool,
    channels_scroll: Retained<NSScrollView>,
    channels_doc: Retained<Canvas>,
    channel_rows: Vec<ChannelRow>,
    routing_refresh: Retained<NSButton>,
    routing_rollback: Retained<NSButton>,
    routing_save: Retained<NSButton>,
    routing_feedback: Retained<NSTextField>,

    // Tab 1 — Benchmarks & Compare
    bench_candidates_scroll: Retained<NSScrollView>,
    bench_candidates_doc: Retained<Canvas>,
    candidate_checks: Vec<CandidateCheckbox>,
    bench_profile: Retained<NSPopUpButton>,
    bench_compare_thinking: Retained<NSButton>,
    bench_run: Retained<NSButton>,
    bench_progress_card: Retained<NeonSurface>,
    bench_spinner: Retained<NSProgressIndicator>,
    bench_progress_title: Retained<NSTextField>,
    bench_progress_counter: Retained<NSTextField>,
    bench_progress_detail: Retained<NSTextField>,
    bench_meter: Retained<SpectrumMeter>,
    bench_table: Retained<NSTextView>,
    bench_refresh: Retained<NSButton>,
    bench_copy: Retained<NSButton>,
    bench_apply_pools: Retained<NSButton>,
    bench_feedback: Retained<NSTextField>,

    // Tab 2 — Local Workers (Mac)
    workers_scroll: Retained<NSScrollView>,
    workers_doc: Retained<Canvas>,
    worker_cards: Vec<WorkerCardControls>,
    workers_refresh: Retained<NSButton>,
    workers_feedback: Retained<NSTextField>,

    // State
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

        // ---------------- Tab 0: Routing & Fleet ----------------
        let routing_banner = NeonSurface::new(NeonStyle::Chrome, 16.0, mtm);
        routing_banner.setFrame(rect(0.0, 0.0, CONTENT_W, 56.0));
        routing_banner.enable_hover();
        routing_view.addSubview(&routing_banner);

        let routing_status_title = label("Loading fleet inventory…", 13.0, true, mtm);
        routing_status_title.setFrame(rect(16.0, 10.0, 464.0, 19.0));
        routing_view.addSubview(&routing_status_title);

        let routing_status_detail = label(
            "Querying Powergate routes, channels, and local worker status.",
            11.5,
            false,
            mtm,
        );
        routing_status_detail.setTextColor(Some(&NSColor::secondaryLabelColor()));
        routing_status_detail.setFrame(rect(16.0, 31.0, CONTENT_W - 32.0, 17.0));
        routing_view.addSubview(&routing_status_detail);

        let routing_status_badge = label("", 11.5, true, mtm);
        routing_status_badge.setAlignment(NSTextAlignment::Right);
        routing_status_badge.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tabular_digits(&routing_status_badge, 11.5);
        routing_status_badge.setFrame(rect(484.0, 10.0, 180.0, 19.0));
        routing_view.addSubview(&routing_status_badge);

        let tiers_y = 68.0;
        let tiers_h = 144.0;
        let tiers_card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        tiers_card.setFrame(rect(0.0, tiers_y, CONTENT_W, tiers_h));
        tiers_card.enable_hover();
        routing_view.addSubview(&tiers_card);

        let tiers_heading = label("Tier & Client Route Bindings", 12.0, true, mtm);
        tiers_heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tiers_heading.setFrame(rect(16.0, tiers_y + 10.0, 340.0, 17.0));
        routing_view.addSubview(&tiers_heading);

        let routing_pool_note = label("", 11.0, false, mtm);
        routing_pool_note.setAlignment(NSTextAlignment::Right);
        routing_pool_note.setTextColor(Some(&NSColor::secondaryLabelColor()));
        routing_pool_note.setFrame(rect(364.0, tiers_y + 10.0, 300.0, 17.0));
        routing_view.addSubview(&routing_pool_note);

        let tier_small = add_popup_row(
            &routing_view,
            16.0,
            tiers_y + 34.0,
            92.0,
            220.0,
            "Small tier",
            mtm,
        );
        let tier_large = add_popup_row(
            &routing_view,
            352.0,
            tiers_y + 34.0,
            92.0,
            220.0,
            "Large tier",
            mtm,
        );
        let tier_vision = add_popup_row(
            &routing_view,
            16.0,
            tiers_y + 68.0,
            92.0,
            220.0,
            "Vision tier",
            mtm,
        );
        let pref_ask = add_popup_row(
            &routing_view,
            352.0,
            tiers_y + 68.0,
            92.0,
            220.0,
            "Default Ask",
            mtm,
        );
        let pref_swarm = add_popup_row(
            &routing_view,
            16.0,
            tiers_y + 102.0,
            92.0,
            220.0,
            "Swarm route",
            mtm,
        );

        let voice_label = label("Voice tier", 12.0, true, mtm);
        voice_label.setFrame(rect(352.0, tiers_y + 107.0, 92.0, 17.0));
        routing_view.addSubview(&voice_label);
        let tier_voice_value = label("Managed by voice pipeline", 11.5, false, mtm);
        tier_voice_value.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tier_voice_value.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        tier_voice_value.setFrame(rect(448.0, tiers_y + 107.0, 216.0, 17.0));
        routing_view.addSubview(&tier_voice_value);

        let fleet_heading_y = tiers_y + tiers_h + 12.0;
        let fleet_heading = label("Fleet Alias Priority (fleet)", 12.0, true, mtm);
        fleet_heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        fleet_heading.setFrame(rect(0.0, fleet_heading_y, 320.0, 17.0));
        routing_view.addSubview(&fleet_heading);

        let fleet_legend = label("rank 0 = highest priority · ▲ / ▼ to reorder", 11.0, false, mtm);
        fleet_legend.setAlignment(NSTextAlignment::Right);
        fleet_legend.setTextColor(Some(&NSColor::secondaryLabelColor()));
        fleet_legend.setFrame(rect(328.0, fleet_heading_y, CONTENT_W - 328.0, 17.0));
        routing_view.addSubview(&fleet_legend);

        let fleet_card_y = fleet_heading_y + 20.0;
        let fleet_card_h = 136.0;
        let fleet_card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        fleet_card.setFrame(rect(0.0, fleet_card_y, CONTENT_W, fleet_card_h));
        fleet_card.enable_hover();
        routing_view.addSubview(&fleet_card);

        let (fleet_scroll, fleet_doc) = flipped_scroll_canvas(
            rect(10.0, fleet_card_y + 6.0, CONTENT_W - 20.0, fleet_card_h - 12.0),
            "Fleet alias priority order",
            mtm,
        );
        routing_view.addSubview(&fleet_scroll);

        let channels_heading_y = fleet_card_y + fleet_card_h + 12.0;
        let channels_heading = label("Fleet Channels & Thinking Mode", 12.0, true, mtm);
        channels_heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        channels_heading.setFrame(rect(0.0, channels_heading_y, 340.0, 17.0));
        routing_view.addSubview(&channels_heading);

        let channels_legend = label("● Warm  ○ Standby  ✕ Offline", 11.0, false, mtm);
        channels_legend.setAlignment(NSTextAlignment::Right);
        channels_legend.setTextColor(Some(&NSColor::secondaryLabelColor()));
        channels_legend.setFrame(rect(348.0, channels_heading_y, CONTENT_W - 348.0, 17.0));
        routing_view.addSubview(&channels_legend);

        let channels_card_y = channels_heading_y + 20.0;
        let channels_card_h = FOOTER_Y - channels_card_y - 12.0;
        let channels_card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        channels_card.setFrame(rect(0.0, channels_card_y, CONTENT_W, channels_card_h));
        channels_card.enable_hover();
        routing_view.addSubview(&channels_card);

        let (channels_scroll, channels_doc) = flipped_scroll_canvas(
            rect(10.0, channels_card_y + 8.0, CONTENT_W - 20.0, channels_card_h - 16.0),
            "Fleet channels",
            mtm,
        );
        routing_view.addSubview(&channels_scroll);

        let routing_refresh = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
        let routing_rollback = button(
            "Rollback Gate",
            Some("arrow.uturn.backward"),
            ROLLBACK_GATE,
            target,
            mtm,
        );
        let routing_save = button(
            "Save & Apply",
            Some("checkmark.circle.fill"),
            SAVE_APPLY,
            target,
            mtm,
        );
        let mut routing_actions = ControlRow::new(0.0, CONTENT_W, FOOTER_Y);
        routing_actions.leading(&routing_refresh);
        routing_actions.leading(&routing_rollback);
        routing_actions.trailing(&routing_save);
        let routing_rem = routing_actions.remaining();
        let routing_feedback = label("", 11.5, false, mtm);
        routing_feedback.setTextColor(Some(&NSColor::secondaryLabelColor()));
        routing_feedback.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        routing_feedback.setFrame(rect(
            routing_rem.origin.x + 2.0,
            FOOTER_Y + 6.0,
            (routing_rem.size.width - 4.0).max(0.0),
            16.0,
        ));
        routing_view.addSubview(&routing_refresh);
        routing_view.addSubview(&routing_rollback);
        routing_view.addSubview(&routing_feedback);
        routing_view.addSubview(&routing_save);

        // ---------------- Tab 1: Benchmarks & Compare ----------------
        let setup_h = 186.0;
        let setup_card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        setup_card.setFrame(rect(0.0, 0.0, CONTENT_W, setup_h));
        setup_card.enable_hover();
        bench_view.addSubview(&setup_card);

        let cand_heading = label("Candidate Routes", 12.0, true, mtm);
        cand_heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        cand_heading.setFrame(rect(16.0, 10.0, 260.0, 17.0));
        bench_view.addSubview(&cand_heading);

        let cand_hint = label("Select routes to measure side by side", 11.0, false, mtm);
        cand_hint.setAlignment(NSTextAlignment::Right);
        cand_hint.setTextColor(Some(&NSColor::secondaryLabelColor()));
        cand_hint.setFrame(rect(280.0, 10.0, CONTENT_W - 296.0, 17.0));
        bench_view.addSubview(&cand_hint);

        let (bench_candidates_scroll, bench_candidates_doc) = flipped_scroll_canvas(
            rect(14.0, 32.0, CONTENT_W - 28.0, 102.0),
            "Benchmark candidate routes",
            mtm,
        );
        bench_view.addSubview(&bench_candidates_scroll);

        let bench_ctrl_y = 144.0;
        let profile_label = label("Profile", 12.0, true, mtm);
        profile_label.setFrame(rect(16.0, bench_ctrl_y + 5.0, 48.0, 17.0));
        bench_view.addSubview(&profile_label);

        let bench_profile = NSPopUpButton::new(mtm);
        bench_profile.setFrame(rect(68.0, bench_ctrl_y, 124.0, CONTROL_HEIGHT));
        bench_profile.addItemWithTitle(&string("Quick"));
        bench_profile.addItemWithTitle(&string("Standard"));
        bench_profile.addItemWithTitle(&string("Vision"));
        bench_profile.setTag(BENCH_PROFILE);
        unsafe {
            bench_profile.setTarget(Some(target));
            bench_profile.setAction(Some(objc2::sel!(action:)));
        }
        description(&bench_profile, "Benchmark profile");
        bench_view.addSubview(&bench_profile);

        let bench_compare_thinking = checkbox("Compare thinking on/off", false, mtm);
        bench_compare_thinking.setFrame(rect(206.0, bench_ctrl_y + 4.0, 200.0, 20.0));
        description(&bench_compare_thinking, "Compare thinking on and off");
        bench_view.addSubview(&bench_compare_thinking);

        let bench_run = button("Run Benchmark", Some("play.fill"), RUN_BENCHMARK, target, mtm);
        trailing_button(&bench_run, CONTENT_W - 14.0, bench_ctrl_y);
        bench_view.addSubview(&bench_run);

        let progress_y = setup_h + 12.0;
        let progress_h = 64.0;
        let bench_progress_card = NeonSurface::new(NeonStyle::Chrome, 16.0, mtm);
        bench_progress_card.setFrame(rect(0.0, progress_y, CONTENT_W, progress_h));
        bench_progress_card.enable_hover();
        bench_view.addSubview(&bench_progress_card);

        let bench_spinner = NSProgressIndicator::new(mtm);
        bench_spinner.setStyle(NSProgressIndicatorStyle::Spinning);
        bench_spinner.setControlSize(NSControlSize::Small);
        bench_spinner.setIndeterminate(true);
        bench_spinner.setDisplayedWhenStopped(false);
        bench_spinner.setFrame(rect(14.0, progress_y + 11.0, 16.0, 16.0));
        bench_spinner.setHidden(true);
        bench_view.addSubview(&bench_spinner);

        let bench_progress_title = label("Benchmark ready", 12.5, true, mtm);
        bench_progress_title.setFrame(rect(16.0, progress_y + 10.0, 480.0, 18.0));
        bench_view.addSubview(&bench_progress_title);

        let bench_progress_counter = label("Idle", 11.5, true, mtm);
        bench_progress_counter.setAlignment(NSTextAlignment::Right);
        bench_progress_counter.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tabular_digits(&bench_progress_counter, 11.5);
        bench_progress_counter.setFrame(rect(504.0, progress_y + 10.0, 160.0, 18.0));
        bench_view.addSubview(&bench_progress_counter);

        let bench_progress_detail = label(
            "Select candidate routes above and click Run Benchmark to measure live throughput and quality.",
            11.5,
            false,
            mtm,
        );
        bench_progress_detail.setTextColor(Some(&NSColor::secondaryLabelColor()));
        bench_progress_detail.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        bench_progress_detail.setFrame(rect(16.0, progress_y + 30.0, CONTENT_W - 32.0, 16.0));
        bench_view.addSubview(&bench_progress_detail);

        let bench_meter = SpectrumMeter::new(
            rect(16.0, progress_y + 49.0, CONTENT_W - 32.0, 8.0),
            mtm,
        );
        bench_view.addSubview(&bench_meter);

        let table_heading_y = progress_y + progress_h + 12.0;
        let table_heading = label("Rankings & Side-by-Side Comparison", 12.0, true, mtm);
        table_heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        table_heading.setFrame(rect(0.0, table_heading_y, 280.0, 17.0));
        bench_view.addSubview(&table_heading);

        let table_legend = label(
            "EB% · LCB95 · tok/s · p50 · Wh/req · Pareto · P(win)",
            11.0,
            false,
            mtm,
        );
        table_legend.setAlignment(NSTextAlignment::Right);
        table_legend.setTextColor(Some(&NSColor::secondaryLabelColor()));
        table_legend.setFrame(rect(288.0, table_heading_y, CONTENT_W - 288.0, 17.0));
        bench_view.addSubview(&table_legend);

        let table_card_y = table_heading_y + 22.0;
        let table_card_h = FOOTER_Y - table_card_y - 14.0;
        let table_card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        table_card.setFrame(rect(0.0, table_card_y, CONTENT_W, table_card_h));
        table_card.enable_hover();
        bench_view.addSubview(&table_card);

        let (bench_table_scroll, bench_table) = scroll_text_view(
            rect(10.0, table_card_y + 8.0, CONTENT_W - 20.0, table_card_h - 16.0),
            false,
            true,
            mtm,
        );
        bench_table_scroll.setHasHorizontalScroller(true);
        bench_table.setHorizontallyResizable(true);
        if let Some(container) = unsafe { bench_table.textContainer() } {
            container.setWidthTracksTextView(false);
            container.setContainerSize(NSSize::new(1400.0, 1_000_000.0));
        }
        bench_table.setFont(Some(&NSFont::monospacedSystemFontOfSize_weight(
            10.5,
            unsafe { NSFontWeightRegular },
        )));
        bench_table.setString(&string(
            "No benchmark runs recorded yet.\nSelect candidate routes above and click Run Benchmark.",
        ));
        description(&bench_table, "Benchmark rankings and measurements");
        bench_view.addSubview(&bench_table_scroll);

        let bench_refresh = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
        let bench_copy = button("Copy Table", Some("doc.on.doc"), COPY_TABLE, target, mtm);
        let bench_apply_pools = button(
            "Apply Top Ranking to Pools",
            Some("arrow.up.right.circle"),
            APPLY_RANKING,
            target,
            mtm,
        );
        let mut bench_actions = ControlRow::new(0.0, CONTENT_W, FOOTER_Y);
        bench_actions.leading(&bench_refresh);
        bench_actions.leading(&bench_copy);
        bench_actions.trailing(&bench_apply_pools);
        let bench_rem = bench_actions.remaining();
        let bench_feedback = label("", 11.5, false, mtm);
        bench_feedback.setTextColor(Some(&NSColor::secondaryLabelColor()));
        bench_feedback.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        bench_feedback.setFrame(rect(
            bench_rem.origin.x + 2.0,
            FOOTER_Y + 6.0,
            (bench_rem.size.width - 4.0).max(0.0),
            16.0,
        ));
        bench_view.addSubview(&bench_refresh);
        bench_view.addSubview(&bench_copy);
        bench_view.addSubview(&bench_feedback);
        bench_view.addSubview(&bench_apply_pools);

        // ---------------- Tab 2: Local Workers (Mac) ----------------
        let caution_h = 56.0;
        let caution_card = NeonSurface::new(NeonStyle::Waiting, 16.0, mtm);
        caution_card.setFrame(rect(0.0, 0.0, CONTENT_W, caution_h));
        caution_card.enable_hover();
        workers_view.addSubview(&caution_card);

        let caution_title = label(
            "16 GB Unified Memory Caution — Local Mac Workers",
            12.5,
            true,
            mtm,
        );
        caution_title.setFrame(rect(16.0, 10.0, CONTENT_W - 32.0, 18.0));
        workers_view.addSubview(&caution_title);

        let caution_body = label(
            "Run one heavy local model at a time. Unload idle workers first; swaps verify readiness and roll back on failure.",
            11.5,
            false,
            mtm,
        );
        caution_body.setTextColor(Some(&NSColor::secondaryLabelColor()));
        caution_body.setFrame(rect(16.0, 30.0, CONTENT_W - 32.0, 17.0));
        workers_view.addSubview(&caution_body);

        let workers_scroll_y = caution_h + 12.0;
        let workers_scroll_h = FOOTER_Y - workers_scroll_y - 12.0;
        let (workers_scroll, workers_doc) = flipped_scroll_canvas(
            rect(0.0, workers_scroll_y, CONTENT_W, workers_scroll_h),
            "Local Mac workers",
            mtm,
        );
        workers_view.addSubview(&workers_scroll);

        let workers_refresh = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
        let mut workers_actions = ControlRow::new(0.0, CONTENT_W, FOOTER_Y);
        workers_actions.leading(&workers_refresh);
        let workers_rem = workers_actions.remaining();
        let workers_feedback = label(
            "Passive status · sleeping workers stay unloaded",
            11.5,
            false,
            mtm,
        );
        workers_feedback.setTextColor(Some(&NSColor::secondaryLabelColor()));
        workers_feedback.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        workers_feedback.setFrame(rect(
            workers_rem.origin.x + 2.0,
            FOOTER_Y + 6.0,
            (workers_rem.size.width - 4.0).max(0.0),
            16.0,
        ));
        workers_view.addSubview(&workers_refresh);
        workers_view.addSubview(&workers_feedback);

        window.setContentView(Some(&root));
        window.setInitialFirstResponder(Some(&tabs));

        let instance = Self {
            window,
            mtm,
            target: target.retain(),
            tabs,
            tab_views: [routing_view, bench_view, workers_view],
            active_tab: 0,
            routing_banner,
            routing_status_title,
            routing_status_detail,
            routing_status_badge,
            routing_pool_note,
            tier_small,
            tier_large,
            tier_vision,
            pref_ask,
            pref_swarm,
            tier_voice_value,
            fleet_scroll,
            fleet_doc,
            fleet_rows: Vec::new(),
            fleet_members: Vec::new(),
            fleet_dirty: false,
            channels_scroll,
            channels_doc,
            channel_rows: Vec::new(),
            routing_refresh,
            routing_rollback,
            routing_save,
            routing_feedback,
            bench_candidates_scroll,
            bench_candidates_doc,
            candidate_checks: Vec::new(),
            bench_profile,
            bench_compare_thinking,
            bench_run,
            bench_progress_card,
            bench_spinner,
            bench_progress_title,
            bench_progress_counter,
            bench_progress_detail,
            bench_meter,
            bench_table,
            bench_refresh,
            bench_copy,
            bench_apply_pools,
            bench_feedback,
            workers_scroll,
            workers_doc,
            worker_cards: Vec::new(),
            workers_refresh,
            workers_feedback,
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

    #[cfg(debug_assertions)]
    pub fn select_tab(&mut self, index: usize) {
        let clamped = index.min(2);
        self.active_tab = clamped;
        self.tabs.setSelectedSegment(clamped as isize);
        for (i, view) in self.tab_views.iter().enumerate() {
            view.setHidden(i != clamped);
        }
    }

    pub fn load(&mut self, socket: PathBuf) {
        if self.busy || self.benchmarking {
            return;
        }
        self.busy = true;
        self.set_feedback("Loading model inventory and benchmark history…");
        self.routing_banner.set_style(NeonStyle::Waiting);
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
                self.routing_banner.set_style(NeonStyle::Refusal);
                self.routing_status_title
                    .setStringValue(&string("Models & Benchmarks unavailable"));
                self.routing_status_detail.setStringValue(&string(&error));
                self.routing_status_badge.setStringValue(&string("Offline"));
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
            self.bench_meter.set_fraction(frac);
            self.bench_progress_counter
                .setStringValue(&string(&format!("{done} / {total}")));
            self.bench_progress_title.setStringValue(&string(&format!(
                "Running {} benchmark ({done}/{total})…",
                self.selected_profile()
            )));
        }
        if !detail.is_empty() {
            self.bench_progress_detail.setStringValue(&string(detail));
        }
    }

    pub fn finish_benchmark_done(&mut self, result: session::Result<Value>) {
        self.benchmarking = false;
        self.set_bench_spinner(false);
        match result {
            Ok(value) => {
                self.bench_progress_card.set_style(NeonStyle::Solar);
                self.bench_meter.set_fraction(1.0);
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
                self.bench_progress_title
                    .setStringValue(&string(&format!("Benchmark complete · {profile}")));
                self.bench_progress_counter
                    .setStringValue(&string(&format!("{count} result(s)")));
                self.bench_progress_detail.setStringValue(&string(&summary));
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
                self.bench_feedback.setStringValue(&string(&summary));
            }
            Err(error) => {
                self.bench_progress_card.set_style(NeonStyle::Refusal);
                self.bench_progress_title
                    .setStringValue(&string("Benchmark failed"));
                self.bench_progress_counter.setStringValue(&string("Error"));
                self.bench_progress_detail.setStringValue(&string(&error));
                self.bench_feedback.setStringValue(&string(&error));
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
                if rolled_back || !ok {
                    self.routing_banner.set_style(NeonStyle::Refusal);
                } else {
                    self.routing_banner.set_style(NeonStyle::Solar);
                }
                self.set_feedback(&message);
            }
            Err(error) => {
                self.routing_banner.set_style(NeonStyle::Refusal);
                self.set_feedback(&error);
            }
        }
        self.update_controls();
    }

    pub fn action(&mut self, tag: isize, socket: PathBuf) {
        if tag == TAB_SWITCH {
            let next = (self.tabs.selectedSegment().clamp(0, 2)) as usize;
            self.active_tab = next;
            for (idx, view) in self.tab_views.iter().enumerate() {
                view.setHidden(idx != next);
            }
            return;
        }
        if tag == COPY_TABLE {
            let text = self.bench_table.string().to_string();
            if text.trim().is_empty() {
                self.bench_feedback
                    .setStringValue(&string("Nothing to copy yet."));
                return;
            }
            let board = NSPasteboard::generalPasteboard();
            board.clearContents();
            let copied = board.setString_forType(&string(&text), unsafe { NSPasteboardTypeString });
            self.bench_feedback.setStringValue(&string(if copied {
                "Copied comparison table to clipboard."
            } else {
                "Clipboard unavailable."
            }));
            return;
        }
        if tag == BENCH_PROFILE {
            if let Some(inv) = self.inventory.clone() {
                self.rebuild_candidates(&inv);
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
                let idx = (t - FLEET_UP_BASE) as usize;
                self.move_fleet_row(idx, -1);
            }
            t if (FLEET_DOWN_BASE..FLEET_DOWN_BASE + MAX_FLEET_MEMBERS as isize).contains(&t) => {
                let idx = (t - FLEET_DOWN_BASE) as usize;
                self.move_fleet_row(idx, 1);
            }
            t if (WORKER_UNLOAD_BASE..WORKER_UNLOAD_BASE + MAX_WORKERS as isize).contains(&t) => {
                let idx = (t - WORKER_UNLOAD_BASE) as usize;
                self.submit_worker_unload(idx, socket);
            }
            t if (WORKER_SWAP_BASE..WORKER_SWAP_BASE + MAX_WORKERS as isize).contains(&t) => {
                let idx = (t - WORKER_SWAP_BASE) as usize;
                self.submit_worker_swap(idx, socket);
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
        self.routing_banner.set_style(style);
        self.routing_status_title.setStringValue(&string(&title));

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
        self.routing_status_detail.setStringValue(&string(&detail));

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
        self.routing_status_badge.setStringValue(&string(&badge));

        // Populate tier & client preference pickers dynamically from inventory.
        let text_routes = channel_routes(&inventory, Some("text"));
        let vision_routes = channel_routes(&inventory, Some("vision"));
        let all_llm_routes = channel_routes(&inventory, None);
        let aliases = alias_names(&inventory);

        let tiers = &inventory["tiers"];
        let prefs = &inventory["client_prefs"];
        populate_popup(
            &self.tier_small,
            &text_routes,
            tiers["small"].as_str().unwrap_or(""),
        );
        populate_popup(
            &self.tier_large,
            &text_routes,
            tiers["large"].as_str().unwrap_or(""),
        );
        let vision_options = if vision_routes.is_empty() {
            &all_llm_routes
        } else {
            &vision_routes
        };
        populate_popup(
            &self.tier_vision,
            vision_options,
            tiers["vision"].as_str().unwrap_or(""),
        );

        let mut ask_options = aliases.clone();
        for route in &text_routes {
            if !ask_options.contains(route) {
                ask_options.push(route.clone());
            }
        }
        populate_popup(
            &self.pref_ask,
            &ask_options,
            prefs["runtime_model"].as_str().unwrap_or(""),
        );
        populate_popup(
            &self.pref_swarm,
            &ask_options,
            prefs["dossier_swarm_model"].as_str().unwrap_or(""),
        );

        let voice_tier = tiers["voice"].as_str().unwrap_or("").trim();
        let voice_text = if voice_tier.is_empty() {
            "Managed by voice pipeline".to_owned()
        } else {
            format!("{voice_tier} (managed)")
        };
        self.tier_voice_value.setStringValue(&string(&voice_text));
        self.tier_voice_value
            .setToolTip(Some(&string(&voice_text)));

        self.fleet_members = extract_fleet_members(&inventory);
        self.fleet_dirty = false;
        self.update_pool_note();
        self.rebuild_fleet_priority();
        self.rebuild_channels(&inventory);
        self.rebuild_candidates(&inventory);
        self.rebuild_workers(&inventory);
        self.inventory = Some(inventory);
    }

    pub(crate) fn move_fleet_row(&mut self, idx: usize, delta: isize) {
        if reorder_fleet_members(&mut self.fleet_members, idx, delta) {
            self.fleet_dirty = true;
            self.update_pool_note();
            self.rebuild_fleet_priority();
            self.update_controls();
            self.routing_feedback.setStringValue(&string(
                "Fleet order updated — click Save & Apply to commit to Powergate.",
            ));
        }
    }

    fn rebuild_fleet_priority(&mut self) {
        for child in self.fleet_doc.subviews().iter() {
            child.removeFromSuperview();
        }
        self.fleet_rows.clear();

        let doc_w = (self.fleet_scroll.contentSize().width - 4.0).max(620.0);
        if self.fleet_members.is_empty() {
            let empty = label(
                "No fleet alias priority members configured in Powergate.",
                11.5,
                false,
                self.mtm,
            );
            empty.setTextColor(Some(&NSColor::secondaryLabelColor()));
            empty.setFrame(rect(12.0, 14.0, doc_w - 24.0, 18.0));
            self.fleet_doc.addSubview(&empty);
            self.fleet_doc.setFrame(rect(0.0, 0.0, doc_w, 44.0));
            return;
        }

        let row_h = 36.0;
        let gap = 4.0;
        let mut y = 2.0;
        let total = self.fleet_members.len().min(MAX_FLEET_MEMBERS);
        for (idx, member) in self.fleet_members.iter().take(total).enumerate() {
            let (rank_text, model_text, meta_text) = fleet_member_summary(member, idx);
            let card = NeonSurface::new(NeonStyle::Chrome, 10.0, self.mtm);
            card.setFrame(rect(2.0, y, doc_w - 4.0, row_h));
            card.enable_hover();
            self.fleet_doc.addSubview(&card);

            let rank_label = label(&rank_text, 11.0, true, self.mtm);
            tabular_digits(&rank_label, 11.0);
            let rank_color = if idx == 0 {
                link_color()
            } else {
                NSColor::secondaryLabelColor()
            };
            rank_label.setTextColor(Some(&rank_color));
            rank_label.setFrame(rect(12.0, y + 10.0, 52.0, 16.0));
            self.fleet_doc.addSubview(&rank_label);

            let up_btn = button(
                "▲",
                None,
                FLEET_UP_BASE + idx as isize,
                &self.target,
                self.mtm,
            );
            let down_btn = button(
                "▼",
                None,
                FLEET_DOWN_BASE + idx as isize,
                &self.target,
                self.mtm,
            );
            up_btn.setFont(Some(&NSFont::systemFontOfSize_weight(10.5, unsafe {
                NSFontWeightSemibold
            })));
            down_btn.setFont(Some(&NSFont::systemFontOfSize_weight(10.5, unsafe {
                NSFontWeightSemibold
            })));
            description(&up_btn, &format!("Move {model_text} up in fleet priority"));
            description(
                &down_btn,
                &format!("Move {model_text} down in fleet priority"),
            );
            up_btn.setToolTip(Some(&string("Move higher priority (lower rank)")));
            down_btn.setToolTip(Some(&string("Move lower priority (higher rank)")));

            let down_x = trailing_button(&down_btn, doc_w - 8.0, y + 4.0);
            let up_x = trailing_button(&up_btn, down_x - 4.0, y + 4.0);

            let meta_w = 152.0;
            let meta_x = (up_x - 8.0 - meta_w).max(200.0);
            let meta_label = label(&meta_text, 11.0, false, self.mtm);
            meta_label.setAlignment(NSTextAlignment::Right);
            meta_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
            meta_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            meta_label.setFrame(rect(meta_x, y + 10.0, meta_w, 16.0));
            if !meta_text.is_empty() {
                meta_label.setToolTip(Some(&string(&meta_text)));
            }
            self.fleet_doc.addSubview(&meta_label);

            let model_x = 68.0;
            let model_w = (meta_x - 8.0 - model_x).max(80.0);
            let model_label = label(&model_text, 12.0, true, self.mtm);
            model_label.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
            model_label.setFrame(rect(model_x, y + 9.0, model_w, 18.0));
            model_label.setToolTip(Some(&string(&model_text)));
            self.fleet_doc.addSubview(&model_label);

            self.fleet_doc.addSubview(&up_btn);
            self.fleet_doc.addSubview(&down_btn);

            self.fleet_rows.push(FleetRowControls {
                up_btn,
                down_btn,
                #[cfg(debug_assertions)]
                rank_label,
                #[cfg(debug_assertions)]
                model_label,
                #[cfg(debug_assertions)]
                meta_label,
            });
            y += row_h + gap;
        }
        let doc_h = y.max(self.fleet_scroll.contentSize().height);
        self.fleet_doc.setFrame(rect(0.0, 0.0, doc_w, doc_h));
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
                self.bench_progress_counter
                    .setStringValue(&string(&format!("Run {run_id}")));
            }
        }
        if has_non_empty_object(&history["proposed_aliases"]) {
            self.proposed_aliases = Some(history["proposed_aliases"].clone());
        }
        if let Some(summary) = history["summary"].as_str().filter(|s| !s.is_empty()) {
            self.bench_progress_detail.setStringValue(&string(summary));
            self.bench_feedback.setStringValue(&string(summary));
        }
        self.render_bench_table();
    }

    fn rebuild_channels(&mut self, inventory: &Value) {
        for child in self.channels_doc.subviews().iter() {
            child.removeFromSuperview();
        }
        self.channel_rows.clear();

        let channels = inventory["channels"]
            .as_array()
            .map(Vec::as_slice)
            .unwrap_or(&[]);
        let doc_w = (self.channels_scroll.contentSize().width - 4.0).max(620.0);
        if channels.is_empty() {
            let empty = label(
                "No channels reported by Powergate. Click Refresh to check again.",
                12.0,
                false,
                self.mtm,
            );
            empty.setTextColor(Some(&NSColor::secondaryLabelColor()));
            empty.setFrame(rect(12.0, 14.0, doc_w - 24.0, 20.0));
            self.channels_doc.addSubview(&empty);
            self.channels_doc.setFrame(rect(0.0, 0.0, doc_w, 48.0));
            return;
        }

        let gap = 6.0;
        let mut y = 2.0;
        for ch in channels {
            let name = ch["name"].as_str().unwrap_or("channel").to_owned();
            let capability = ch["capability"].as_str().unwrap_or("");
            let (title_line, meta_badge, metrics_line, origin_badge) = channel_card_summary(ch);
            let has_meta = meta_badge.is_some();
            let card_h = if has_meta { 68.0 } else { 56.0 };
            let card_style = if ch["circuit_open"] == true {
                NeonStyle::Refusal
            } else {
                NeonStyle::Chrome
            };
            let card = NeonSurface::new(card_style, 12.0, self.mtm);
            card.setFrame(rect(2.0, y, doc_w - 4.0, card_h));
            card.enable_hover();
            self.channels_doc.addSubview(&card);

            let title_y = if has_meta { y + 7.0 } else { y + 8.0 };
            let title = label(&title_line, 12.5, true, self.mtm);
            title.setFrame(rect(14.0, title_y, doc_w - 158.0, 18.0));
            title.setToolTip(Some(&string(&title_line)));
            self.channels_doc.addSubview(&title);

            let supports_thinking =
                ch["enable_thinking"].is_boolean() || matches!(capability, "text" | "vision");
            let (initial_thinking, thinking_box) = if supports_thinking {
                let checked = ch["enable_thinking"] == true;
                let box_ctrl = checkbox("Enable thinking", checked, self.mtm);
                box_ctrl.setFrame(rect(doc_w - 130.0, title_y - 1.0, 116.0, 20.0));
                description(&box_ctrl, &format!("Enable thinking on {name}"));
                self.channels_doc.addSubview(&box_ctrl);
                (Some(checked), Some(box_ctrl))
            } else {
                let cap_note = label("Non-reasoning", 11.0, false, self.mtm);
                cap_note.setAlignment(NSTextAlignment::Right);
                cap_note.setTextColor(Some(&NSColor::secondaryLabelColor()));
                cap_note.setFrame(rect(doc_w - 146.0, title_y + 1.0, 130.0, 16.0));
                self.channels_doc.addSubview(&cap_note);
                (None, None)
            };

            #[cfg_attr(not(debug_assertions), allow(unused_variables))]
            let meta_label = if let Some(badge_text) = meta_badge {
                let field = label(&badge_text, 11.0, false, self.mtm);
                field.setFont(Some(&NSFont::systemFontOfSize_weight(11.0, unsafe {
                    NSFontWeightMedium
                })));
                field.setTextColor(Some(&link_color()));
                field.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
                field.setFrame(rect(14.0, y + 27.0, doc_w - 196.0, 16.0));
                field.setToolTip(Some(&string(&badge_text)));
                self.channels_doc.addSubview(&field);
                Some(field)
            } else {
                None
            };

            let metrics = label(&metrics_line, 11.0, false, self.mtm);
            metrics.setTextColor(Some(&NSColor::secondaryLabelColor()));
            metrics.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
            tabular_digits(&metrics, 11.0);
            if has_meta {
                metrics.setFrame(rect(14.0, y + 45.0, doc_w - 28.0, 15.0));
            } else {
                metrics.setFrame(rect(14.0, y + 30.0, doc_w - 196.0, 16.0));
            }
            metrics.setToolTip(Some(&string(&metrics_line)));
            self.channels_doc.addSubview(&metrics);

            let origin_y = if has_meta { y + 27.0 } else { y + 30.0 };
            let origin = label(origin_badge, 11.0, true, self.mtm);
            origin.setAlignment(NSTextAlignment::Right);
            let origin_color = if ch["circuit_open"] == true {
                status_error_color()
            } else if ch["local_worker_service"].as_str().is_some_and(|s| !s.is_empty()) {
                link_color()
            } else {
                NSColor::secondaryLabelColor()
            };
            origin.setTextColor(Some(&origin_color));
            origin.setFrame(rect(doc_w - 174.0, origin_y, 158.0, 16.0));
            if let Some(hint) = ch["remote_deploy_hint"]
                .as_str()
                .filter(|s| !s.trim().is_empty())
            {
                origin.setToolTip(Some(&string(hint)));
            }
            self.channels_doc.addSubview(&origin);

            self.channel_rows.push(ChannelRow {
                name,
                initial_thinking,
                thinking_box,
                #[cfg(debug_assertions)]
                title_label: title,
                #[cfg(debug_assertions)]
                meta_label,
                #[cfg(debug_assertions)]
                metrics_label: metrics,
                #[cfg(debug_assertions)]
                origin_label: origin,
            });
            y += card_h + gap;
        }
        let doc_h = y.max(self.channels_scroll.contentSize().height);
        self.channels_doc.setFrame(rect(0.0, 0.0, doc_w, doc_h));
    }

    fn rebuild_candidates(&mut self, inventory: &Value) {
        let prev_checked: BTreeSet<String> = self
            .candidate_checks
            .iter()
            .filter(|c| c.button.state() == NSControlStateValueOn)
            .map(|c| c.route.clone())
            .collect();
        let had_previous = !self.candidate_checks.is_empty();

        for child in self.bench_candidates_doc.subviews().iter() {
            child.removeFromSuperview();
        }
        self.candidate_checks.clear();

        let profile = self.selected_profile();
        let candidates = candidate_routes_for_profile(inventory, profile);
        let doc_w = (self.bench_candidates_scroll.contentSize().width - 4.0).max(620.0);

        if candidates.is_empty() {
            let empty = label(
                "No candidate routes available for this profile.",
                11.5,
                false,
                self.mtm,
            );
            empty.setTextColor(Some(&NSColor::secondaryLabelColor()));
            empty.setFrame(rect(4.0, 8.0, doc_w - 8.0, 18.0));
            self.bench_candidates_doc.addSubview(&empty);
            self.bench_candidates_doc.setFrame(rect(0.0, 0.0, doc_w, 36.0));
            return;
        }

        let col_gap = 12.0;
        let col_w = ((doc_w - col_gap) / 2.0).floor();
        let any_meta = candidates.iter().any(|c| c.metadata.badge_line().is_some());
        let row_h = if any_meta { 38.0 } else { 24.0 };
        let row_gap = if any_meta { 6.0 } else { 4.0 };
        for (idx, cand) in candidates.iter().enumerate() {
            let col = idx % 2;
            let row = idx / 2;
            let x = col as f64 * (col_w + col_gap);
            let y = 2.0 + row as f64 * (row_h + row_gap);

            let dot = if cand.warm { "●" } else { "○" };
            let watts = cand
                .draw_w
                .map(|w| format!(" · {w:.0} W"))
                .unwrap_or_default();
            let title = format!("{dot} {}{watts}", cand.route);
            let checked = if had_previous {
                prev_checked.contains(&cand.route)
            } else {
                true
            };
            let btn = checkbox(&title, checked, self.mtm);
            btn.setFrame(rect(x, y, col_w, if any_meta { 20.0 } else { row_h }));
            let meta_line = cand.metadata.badge_line();
            let tip = if let Some(ref meta) = meta_line {
                format!(
                    "{} ({meta} · channel: {}, capability: {})",
                    cand.route, cand.channel, cand.capability
                )
            } else {
                format!(
                    "{} (channel: {}, capability: {})",
                    cand.route, cand.channel, cand.capability
                )
            };
            btn.setToolTip(Some(&string(&tip)));
            description(&btn, &cand.route);
            self.bench_candidates_doc.addSubview(&btn);

            if let Some(meta) = meta_line {
                let sub = label(&meta, 10.5, false, self.mtm);
                sub.setTextColor(Some(&NSColor::secondaryLabelColor()));
                sub.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
                sub.setFrame(rect(x + 18.0, y + 20.0, (col_w - 20.0).max(40.0), 15.0));
                sub.setToolTip(Some(&string(&meta)));
                self.bench_candidates_doc.addSubview(&sub);
            }

            self.candidate_checks.push(CandidateCheckbox {
                route: cand.route.clone(),
                button: btn,
            });
        }

        let rows = candidates.len().div_ceil(2);
        let total_h = (rows as f64 * (row_h + row_gap) + 4.0)
            .max(self.bench_candidates_scroll.contentSize().height);
        self.bench_candidates_doc
            .setFrame(rect(0.0, 0.0, doc_w, total_h));
    }

    fn rebuild_workers(&mut self, inventory: &Value) {
        for child in self.workers_doc.subviews().iter() {
            child.removeFromSuperview();
        }
        self.worker_cards.clear();

        let workers = inventory["local_workers"]
            .as_array()
            .map(Vec::as_slice)
            .unwrap_or(&[]);
        let card_w = if workers.len() <= 3 {
            CONTENT_W
        } else {
            CONTENT_W - 14.0
        };
        if workers.is_empty() {
            let card = NeonSurface::new(NeonStyle::Chrome, 16.0, self.mtm);
            card.setFrame(rect(0.0, 0.0, card_w, 72.0));
            self.workers_doc.addSubview(&card);
            let empty = label(
                "No local Mac workers reported on this host.",
                12.5,
                false,
                self.mtm,
            );
            empty.setTextColor(Some(&NSColor::secondaryLabelColor()));
            empty.setFrame(rect(16.0, 26.0, card_w - 32.0, 20.0));
            self.workers_doc.addSubview(&empty);
            self.workers_doc.setFrame(rect(0.0, 0.0, CONTENT_W, 88.0));
            return;
        }

        let card_h = 140.0;
        let gap = 12.0;
        let mut y = 0.0;
        let rollback_map = &inventory["rollback_available"];

        for (idx, worker) in workers.iter().take(MAX_WORKERS).enumerate() {
            let service = worker["service"].as_str().unwrap_or("").to_owned();
            let display_name = worker["display_name"]
                .as_str()
                .filter(|s| !s.is_empty())
                .or_else(|| worker["label"].as_str().filter(|s| !s.is_empty()))
                .unwrap_or(&service)
                .to_owned();
            let port = worker["port"].as_u64().unwrap_or(0);
            let kind = worker["kind"].as_str().unwrap_or("local");
            let active_pack = worker["active_pack"].as_str().unwrap_or("—").to_owned();
            let active_alias = worker["active_alias"].as_str().unwrap_or("—").to_owned();
            let max_kv = worker["max_kv_size"].as_u64();
            let installed = worker["installed"] == true;
            let running = worker["running"] == true;
            let rollback_available = worker["rollback_available"] == true
                || rollback_map[&service] == true;

            let style = if !installed {
                NeonStyle::Refusal
            } else {
                NeonStyle::AssistantBubble
            };
            let card_frame = rect(0.0, y, card_w, card_h);
            let card = NeonSurface::new(style, 16.0, self.mtm);
            card.setFrame(card_frame);
            card.enable_hover();
            self.workers_doc.addSubview(&card);

            let header_text = if port > 0 {
                format!("{display_name}  ·  :{port}  ·  {kind}")
            } else {
                format!("{display_name}  ·  {kind}")
            };
            let header = label(&header_text, 13.0, true, self.mtm);
            header.setFrame(rect(16.0, y + 12.0, card_w - 196.0, 19.0));
            self.workers_doc.addSubview(&header);

            let (badge_text, badge_color) = if !installed {
                ("✕ Not installed", status_error_color())
            } else if running {
                ("● Running (Warm)", status_ok_color())
            } else {
                ("○ Standby (Sleeping)", NSColor::secondaryLabelColor())
            };
            let badge = label(badge_text, 11.5, true, self.mtm);
            badge.setAlignment(NSTextAlignment::Right);
            badge.setTextColor(Some(&badge_color));
            badge.setFrame(rect(card_w - 176.0, y + 12.0, 160.0, 18.0));
            self.workers_doc.addSubview(&badge);

            let kv_label = max_kv
                .filter(|v| *v > 0)
                .map(|v| format!("{v}"))
                .unwrap_or_else(|| "auto".into());
            let active_line =
                format!("Active pack: {active_pack}  ·  Alias: {active_alias}  ·  KV: {kv_label}");
            let active = label(&active_line, 11.5, false, self.mtm);
            active.setTextColor(Some(&NSColor::secondaryLabelColor()));
            active.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
            tabular_digits(&active, 11.5);
            active.setFrame(rect(16.0, y + 35.0, card_w - 32.0, 16.0));
            active.setToolTip(Some(&string(&active_line)));
            self.workers_doc.addSubview(&active);

            let pack_lbl = label("Pack", 12.0, true, self.mtm);
            pack_lbl.setFrame(rect(16.0, y + 64.0, 38.0, 17.0));
            self.workers_doc.addSubview(&pack_lbl);

            let packs = verified_packs_for_kind(inventory, kind);
            let pack_popup = NSPopUpButton::new(self.mtm);
            pack_popup.setFrame(rect(58.0, y + 59.0, 412.0, CONTROL_HEIGHT));
            if packs.is_empty() {
                pack_popup.addItemWithTitle(&string("No verified local packs found"));
            } else {
                let mut selected_idx = 0_isize;
                for (p_idx, pack) in packs.iter().enumerate() {
                    let size = pack
                        .size_gb
                        .map(|gb| format!(" ({gb:.1} GB)"))
                        .unwrap_or_default();
                    let item = NSMenuItem::new(self.mtm);
                    item.setTitle(&string(&format!("{}{size}", pack.id)));
                    if let Some(menu) = pack_popup.menu() {
                        menu.addItem(&item);
                    }
                    if pack.id == active_pack {
                        selected_idx = p_idx as isize;
                    }
                }
                pack_popup.selectItemAtIndex(selected_idx);
            }
            description(&pack_popup, &format!("Verified local pack for {display_name}"));
            self.workers_doc.addSubview(&pack_popup);

            let kv_lbl = label("KV", 12.0, true, self.mtm);
            kv_lbl.setFrame(rect(482.0, y + 64.0, 24.0, 17.0));
            self.workers_doc.addSubview(&kv_lbl);

            let kv_popup = NSPopUpButton::new(self.mtm);
            kv_popup.setFrame(rect(508.0, y + 59.0, card_w - 524.0, CONTROL_HEIGHT));
            let mut kv_values: Vec<String> = KV_PRESETS.iter().map(|s| (*s).to_owned()).collect();
            if let Some(current_kv) = max_kv.filter(|v| *v > 0) {
                let s = current_kv.to_string();
                if !kv_values.contains(&s) {
                    kv_values.push(s);
                }
            }
            let mut selected_kv = 0_isize;
            for (k_idx, item_str) in kv_values.iter().enumerate() {
                kv_popup.addItemWithTitle(&string(item_str));
                if max_kv.is_some_and(|v| v.to_string() == *item_str) {
                    selected_kv = k_idx as isize;
                }
            }
            kv_popup.selectItemAtIndex(selected_kv);
            description(&kv_popup, &format!("KV window for {display_name}"));
            self.workers_doc.addSubview(&kv_popup);

            let row_y = y + 98.0;
            let unload_btn = button(
                "Unload if Idle",
                Some("stop.circle"),
                WORKER_UNLOAD_BASE + idx as isize,
                &self.target,
                self.mtm,
            );
            let rollback_btn = button(
                "Rollback Pack",
                Some("arrow.uturn.backward"),
                WORKER_ROLLBACK_BASE + idx as isize,
                &self.target,
                self.mtm,
            );
            let swap_btn = button(
                "Swap Pack…",
                Some("arrow.triangle.2.circlepath"),
                WORKER_SWAP_BASE + idx as isize,
                &self.target,
                self.mtm,
            );

            let mut row = ControlRow::new(16.0, card_w - 16.0, row_y);
            row.leading(&unload_btn);
            row.leading(&rollback_btn);
            row.trailing(&swap_btn);
            let rem = row.remaining();
            let update_routing = checkbox("Update gate routing", true, self.mtm);
            update_routing.setFrame(rect(
                rem.origin.x + 6.0,
                row_y + 4.0,
                (rem.size.width - 10.0).max(120.0),
                20.0,
            ));
            description(
                &update_routing,
                &format!("Update Powergate routing after swapping {display_name}"),
            );

            self.workers_doc.addSubview(&unload_btn);
            self.workers_doc.addSubview(&rollback_btn);
            self.workers_doc.addSubview(&update_routing);
            self.workers_doc.addSubview(&swap_btn);

            self.worker_cards.push(WorkerCardControls {
                service,
                display_name,
                port,
                active_pack,
                active_alias,
                installed,
                running,
                rollback_available,
                packs,
                pack_popup,
                kv_popup,
                update_routing,
                unload_btn,
                rollback_btn,
                swap_btn,
                #[cfg(debug_assertions)]
                card_frame,
            });
            y += card_h + gap;
        }
        let doc_h = y.max(self.workers_scroll.contentSize().height);
        self.workers_doc.setFrame(rect(0.0, 0.0, CONTENT_W, doc_h));
    }

    fn selected_profile(&self) -> &'static str {
        match self.bench_profile.indexOfSelectedItem() {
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
        self.bench_table.setString(&string(&rendered));
    }

    fn apply_top_ranking_to_routing(&mut self) {
        let Some(proposed) = self.proposed_aliases.clone() else {
            self.bench_feedback
                .setStringValue(&string("No proposed pool rankings available yet."));
            return;
        };
        let (small_pick, large_pick, vision_pick) =
            proposed_tier_picks(&proposed, &self.rankings);
        if let Some(model) = small_pick {
            select_or_add_popup_item(&self.tier_small, &model);
        }
        if let Some(model) = large_pick {
            select_or_add_popup_item(&self.tier_large, &model);
        }
        if let Some(model) = vision_pick {
            select_or_add_popup_item(&self.tier_vision, &model);
        }
        self.pending_aliases = Some(proposed);
        self.update_pool_note();
        self.active_tab = 0;
        self.tabs.setSelectedSegment(0);
        for (idx, view) in self.tab_views.iter().enumerate() {
            view.setHidden(idx != 0);
        }
        self.routing_feedback.setStringValue(&string(
            "Proposed pool rankings loaded — review and click Save & Apply to commit.",
        ));
        self.update_controls();
    }

    fn update_pool_note(&self) {
        if self.fleet_dirty {
            self.routing_pool_note
                .setStringValue(&string("Fleet order staged — click Save & Apply"));
            self.routing_pool_note.setTextColor(Some(&link_color()));
        } else if self.pending_aliases.is_some() {
            self.routing_pool_note
                .setStringValue(&string("Benchmark pools staged — click Save & Apply"));
            self.routing_pool_note.setTextColor(Some(&link_color()));
        } else {
            self.routing_pool_note.setStringValue(&string(""));
            self.routing_pool_note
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
            "small": popup_title(&self.tier_small),
            "large": popup_title(&self.tier_large),
            "vision": popup_title(&self.tier_vision),
            "voice": inventory["tiers"]["voice"].as_str().unwrap_or(""),
        });
        let client_prefs = json!({
            "runtime_model": popup_title(&self.pref_ask),
            "dossier_swarm_model": popup_title(&self.pref_swarm),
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
        self.routing_banner.set_style(NeonStyle::Waiting);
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
            self.bench_feedback
                .setStringValue(&string("Select at least one candidate route to benchmark."));
            return;
        }
        let profile = self.selected_profile().to_owned();
        let compare_thinking = self.bench_compare_thinking.state() == NSControlStateValueOn;
        let payload = json!({
            "routes": routes,
            "profile": profile,
            "compare_thinking": compare_thinking,
        });

        self.benchmarking = true;
        self.bench_progress_card.set_style(NeonStyle::Rainbow);
        self.bench_meter.set_fraction(0.0);
        self.set_bench_spinner(true);
        self.bench_progress_title
            .setStringValue(&string(&format!("Running {profile} benchmark…")));
        self.bench_progress_counter
            .setStringValue(&string(&format!("0 / {}", routes.len())));
        self.bench_progress_detail
            .setStringValue(&string("Waiting for Powergate admission and first worker trial…"));
        self.bench_feedback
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
            self.workers_feedback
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
            self.workers_feedback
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
        if let Some(kv) = max_kv_size {
            payload["max_kv_size"] = json!(kv);
        } else {
            payload["max_kv_size"] = Value::Null;
        }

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
        self.routing_banner.set_style(NeonStyle::Waiting);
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
        self.bench_spinner.setHidden(!running);
        let title_x = if running { 36.0 } else { 16.0 };
        let frame = self.bench_progress_title.frame();
        self.bench_progress_title.setFrame(rect(
            title_x,
            frame.origin.y,
            500.0 - title_x,
            frame.size.height,
        ));
        unsafe {
            if running {
                self.bench_spinner.startAnimation(None);
            } else {
                self.bench_spinner.stopAnimation(None);
            }
        }
    }

    fn set_feedback(&self, message: &str) {
        let text = string(message);
        for field in [
            &self.routing_feedback,
            &self.bench_feedback,
            &self.workers_feedback,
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

        self.routing_refresh.setEnabled(idle);
        self.bench_refresh.setEnabled(idle);
        self.workers_refresh.setEnabled(idle);

        for popup in [
            &self.tier_small,
            &self.tier_large,
            &self.tier_vision,
            &self.pref_ask,
            &self.pref_swarm,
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
        self.routing_save.setEnabled(can_save);
        apply_primary_neon_button(&self.routing_save, "Save & Apply", crate::theme::VIOLET, can_save);

        let can_rb_gate = can_mutate && rollback_gate;
        self.routing_rollback.setEnabled(can_rb_gate);
        self.routing_rollback.setToolTip(Some(&string(if rollback_gate {
            "Restore the previous Powergate configuration backup."
        } else {
            "No Powergate rollback backup is available yet."
        })));

        // Benchmark tab controls
        let has_candidates = !self.candidate_checks.is_empty();
        self.bench_profile.setEnabled(self.loaded && idle);
        self.bench_compare_thinking.setEnabled(self.loaded && idle);
        for cand in &self.candidate_checks {
            cand.button.setEnabled(self.loaded && idle);
        }
        let can_run_bench = can_mutate && gate_ok && has_candidates;
        self.bench_run.setEnabled(can_run_bench);
        apply_primary_neon_button(
            &self.bench_run,
            "Run Benchmark",
            crate::theme::VIOLET,
            can_run_bench,
        );

        let has_proposed = self.proposed_aliases.is_some();
        let can_apply_pools = self.loaded && idle && has_proposed;
        self.bench_apply_pools.setEnabled(can_apply_pools);
        apply_primary_neon_button(
            &self.bench_apply_pools,
            "Apply Top Ranking to Pools",
            crate::theme::CYAN,
            can_apply_pools,
        );
        self.bench_copy.setEnabled(!self.bench_table.string().is_empty());

        // Local workers controls
        for worker in &self.worker_cards {
            let has_packs = !worker.packs.is_empty();
            let can_unload = can_mutate && worker.installed && worker.running;
            let can_swap = can_mutate && worker.installed && has_packs;
            let can_rb = can_mutate && worker.installed && worker.rollback_available;
            worker.pack_popup.setEnabled(can_mutate && worker.installed && has_packs);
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

        // Tab 0 footer buttons
        check_button_row(
            &[
                &self.routing_refresh,
                &self.routing_rollback,
                &self.routing_save,
            ],
            CONTENT_W,
            "Routing & Fleet footer actions must fit cleanly on one row without overlap.",
        )?;

        // Tab 1 controls & footer
        crate::layout_check::fit_button(&self.bench_run)?;
        let run_frame = self.bench_run.frame();
        let compare_frame = self.bench_compare_thinking.frame();
        if compare_frame.max().x + crate::views::GAP > run_frame.origin.x
            || run_frame.max().x > CONTENT_W
        {
            return Err("Benchmark controls must fit cleanly inside the setup card.".into());
        }
        check_button_row(
            &[&self.bench_refresh, &self.bench_copy, &self.bench_apply_pools],
            CONTENT_W,
            "Benchmark footer actions must fit cleanly on one row without overlap.",
        )?;

        // Tab 2 footer & worker cards
        crate::layout_check::fit_button(&self.workers_refresh)?;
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

#[cfg(debug_assertions)]
fn check_button_row(
    controls: &[&Retained<NSButton>],
    max_width: f64,
    message: &str,
) -> session::Result<()> {
    let mut sorted: Vec<&Retained<NSButton>> = controls.to_vec();
    sorted.sort_by(|a, b| a.frame().origin.x.total_cmp(&b.frame().origin.x));
    let mut right = -crate::views::GAP;
    for control in sorted {
        crate::layout_check::fit_button(control)?;
        let frame = control.frame();
        if frame.origin.x < right + crate::views::GAP - 0.5 || frame.max().x > max_width + 0.5 {
            return Err(message.into());
        }
        right = frame.max().x;
    }
    Ok(())
}

fn add_popup_row(
    parent: &NSView,
    x: f64,
    y: f64,
    label_w: f64,
    popup_w: f64,
    title: &str,
    mtm: MainThreadMarker,
) -> Retained<NSPopUpButton> {
    let field = label(title, 12.0, true, mtm);
    field.setFrame(rect(x, y + 5.0, label_w, 17.0));
    parent.addSubview(&field);

    let popup = NSPopUpButton::new(mtm);
    popup.setFrame(rect(x + label_w + 4.0, y, popup_w, CONTROL_HEIGHT));
    popup.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
    description(&popup, title);
    parent.addSubview(&popup);
    popup
}

fn checkbox(title: &str, checked: bool, mtm: MainThreadMarker) -> Retained<NSButton> {
    let btn = NSButton::new(mtm);
    btn.setButtonType(NSButtonType::Switch);
    btn.setTitle(&string(title));
    btn.setFont(Some(&NSFont::systemFontOfSize(11.5)));
    btn.setState(if checked {
        NSControlStateValueOn
    } else {
        NSControlStateValueOff
    });
    btn
}

fn flipped_scroll_canvas(
    frame: NSRect,
    a11y: &str,
    mtm: MainThreadMarker,
) -> (Retained<NSScrollView>, Retained<Canvas>) {
    let scroll = NSScrollView::new(mtm);
    scroll.setFrame(frame);
    scroll.setHasVerticalScroller(true);
    scroll.setAutohidesScrollers(true);
    scroll.setBorderType(NSBorderType::NoBorder);
    scroll.setDrawsBackground(false);
    scroll.contentView().setDrawsBackground(false);
    description(&scroll, a11y);
    let doc = Canvas::new(rect(0.0, 0.0, frame.size.width, frame.size.height), mtm);
    scroll.setDocumentView(Some(&doc));
    (scroll, doc)
}

fn populate_popup(popup: &NSPopUpButton, options: &[String], current: &str) {
    popup.removeAllItems();
    let mut items = options.to_vec();
    let trimmed = current.trim();
    if !trimmed.is_empty() && !items.iter().any(|s| s == trimmed) {
        items.insert(0, trimmed.to_owned());
    }
    if items.is_empty() {
        popup.addItemWithTitle(&string("—"));
        return;
    }
    let mut selected = 0_isize;
    for (idx, value) in items.iter().enumerate() {
        let menu_item = NSMenuItem::new(popup.mtm());
        menu_item.setTitle(&string(value));
        if let Some(menu) = popup.menu() {
            menu.addItem(&menu_item);
        }
        if value == trimmed {
            selected = idx as isize;
        }
    }
    popup.selectItemAtIndex(selected);
}

fn select_or_add_popup_item(popup: &NSPopUpButton, target: &str) {
    let count = popup.numberOfItems();
    for idx in 0..count {
        if let Some(item) = popup.itemAtIndex(idx)
            && item.title().to_string() == target
        {
            popup.selectItemAtIndex(idx);
            return;
        }
    }
    let menu_item = NSMenuItem::new(popup.mtm());
    menu_item.setTitle(&string(target));
    if let Some(menu) = popup.menu() {
        menu.addItem(&menu_item);
    }
    popup.selectItemAtIndex(count);
}

fn popup_title(popup: &NSPopUpButton) -> String {
    popup
        .selectedItem()
        .map(|item| item.title().to_string())
        .filter(|s| s != "—")
        .unwrap_or_default()
}

fn confirm_dialog(
    title: &str,
    body: &str,
    confirm_label: &str,
    mtm: MainThreadMarker,
) -> bool {
    let alert = NSAlert::new(mtm);
    alert.setAlertStyle(NSAlertStyle::Warning);
    alert.setMessageText(&string(title));
    alert.setInformativeText(&string(body));
    let confirm_btn = alert.addButtonWithTitle(&string(confirm_label));
    confirm_btn.setKeyEquivalent(&string(""));
    let cancel_btn = alert.addButtonWithTitle(&string("Cancel"));
    cancel_btn.setKeyEquivalent(&string("\u{1b}"));
    alert.runModal() == NSAlertFirstButtonReturn
}

// ---------------- Pure data parsing & formatting helpers ----------------

fn parse_progress_line(line: &str) -> (Option<(u64, u64)>, &str) {
    let trimmed = line.trim();
    if let Some(rest) = trimmed.strip_prefix('[')
        && let Some((counts, tail)) = rest.split_once(']')
        && let Some((done_str, total_str)) = counts.split_once('/')
        && let (Ok(done), Ok(total)) = (done_str.trim().parse::<u64>(), total_str.trim().parse::<u64>())
    {
        return (Some((done, total)), tail.trim());
    }
    (None, trimmed)
}

fn channel_routes(inventory: &Value, capability_filter: Option<&str>) -> Vec<String> {
    let mut routes = Vec::new();
    let Some(channels) = inventory["channels"].as_array() else {
        return routes;
    };
    for ch in channels {
        let cap = ch["capability"].as_str().unwrap_or("");
        let matches = match capability_filter {
            Some(wanted) => cap == wanted,
            None => matches!(cap, "text" | "vision"),
        };
        if !matches {
            continue;
        }
        let ch_name = ch["name"].as_str().unwrap_or("");
        if let Some(list) = ch["routes"].as_array().filter(|a| !a.is_empty()) {
            for item in list.iter().filter_map(Value::as_str) {
                let r = item.trim();
                if !r.is_empty() && !routes.iter().any(|existing| existing == r) {
                    routes.push(r.to_owned());
                }
            }
        } else if let Some(models) = ch["models"].as_array() {
            for model in models.iter().filter_map(Value::as_str) {
                let r = if ch_name.is_empty() || model.contains(':') {
                    model.trim().to_owned()
                } else {
                    format!("{ch_name}:{}", model.trim())
                };
                if !r.is_empty() && !routes.iter().any(|existing| existing == &r) {
                    routes.push(r);
                }
            }
        }
    }
    routes
}

fn alias_names(inventory: &Value) -> Vec<String> {
    let mut names: Vec<String> = inventory["aliases"]
        .as_object()
        .map(|obj| obj.keys().cloned().collect())
        .unwrap_or_default();
    names.sort();
    names
}

fn candidate_routes_for_profile(inventory: &Value, profile: &str) -> Vec<CandidateRoute> {
    let mut out = Vec::new();
    let Some(channels) = inventory["channels"].as_array() else {
        return out;
    };
    let collect = |filter_cap: Option<&str>, out: &mut Vec<CandidateRoute>| {
        for ch in channels {
            let cap = ch["capability"].as_str().unwrap_or("");
            let keep = match filter_cap {
                Some(wanted) => cap == wanted,
                None => matches!(cap, "text" | "vision"),
            };
            if !keep {
                continue;
            }
            let ch_name = ch["name"].as_str().unwrap_or("").to_owned();
            let metadata = session::ChannelMetadata::from_value(ch);
            let draw_w = metadata.draw_w;
            let warm = metadata.backend_running == Some(true);
            let mut ch_routes: Vec<String> = ch["routes"]
                .as_array()
                .map(|arr| {
                    arr.iter()
                        .filter_map(Value::as_str)
                        .map(|s| s.trim().to_owned())
                        .filter(|s| !s.is_empty())
                        .collect()
                })
                .unwrap_or_default();
            if ch_routes.is_empty()
                && let Some(models) = ch["models"].as_array()
            {
                for m in models.iter().filter_map(Value::as_str) {
                    let r = if ch_name.is_empty() || m.contains(':') {
                        m.trim().to_owned()
                    } else {
                        format!("{ch_name}:{}", m.trim())
                    };
                    if !r.is_empty() {
                        ch_routes.push(r);
                    }
                }
            }
            for route in ch_routes {
                if !out.iter().any(|existing: &CandidateRoute| existing.route == route) {
                    out.push(CandidateRoute {
                        route,
                        channel: ch_name.clone(),
                        capability: cap.to_owned(),
                        draw_w,
                        warm,
                        metadata: metadata.clone(),
                    });
                }
            }
        }
    };

    let preferred_cap = if profile == "vision" { "vision" } else { "text" };
    collect(Some(preferred_cap), &mut out);
    if out.is_empty() {
        collect(None, &mut out);
    }
    out
}

fn verified_packs_for_kind(inventory: &Value, kind: &str) -> Vec<LocalPack> {
    let mut packs = Vec::new();
    let Some(list) = inventory["local_packs"].as_array() else {
        return packs;
    };
    for pack in list {
        if pack["verified_weights"] != true {
            continue;
        }
        let pack_kind = pack["kind"].as_str().unwrap_or("");
        if !kind.is_empty() && !pack_kind.eq_ignore_ascii_case(kind) {
            continue;
        }
        let Some(id) = pack["id"].as_str().map(str::trim).filter(|s| !s.is_empty()) else {
            continue;
        };
        packs.push(LocalPack {
            id: id.to_owned(),
            kind: pack_kind.to_owned(),
            path: pack["path"].as_str().unwrap_or("").to_owned(),
            size_gb: pack["size_gb"].as_f64().filter(|v| v.is_finite() && *v >= 0.0),
        });
    }
    packs
}

fn channel_card_summary(channel: &Value) -> (String, Option<String>, String, &'static str) {
    let name = channel["name"].as_str().unwrap_or("channel");
    let capability = channel["capability"].as_str().unwrap_or("general");
    let energy_class = channel["energy_class"].as_str().unwrap_or("");
    let circuit_open = channel["circuit_open"] == true;
    let meta = session::ChannelMetadata::from_value(channel);
    let running = meta.backend_running == Some(true);
    let on_demand = meta.on_demand;

    let (dot, state_text) = if circuit_open {
        ("✕", "Circuit open")
    } else if running {
        ("●", "Warm")
    } else if on_demand {
        ("○", "Standby")
    } else {
        ("✕", "Offline")
    };

    let mut head_parts = vec![format!("{dot} {name}"), capability.to_owned()];
    if !energy_class.is_empty() {
        head_parts.push(energy_class.to_owned());
    }
    head_parts.push(state_text.to_owned());
    let title_line = head_parts.join(" · ");

    let meta_badge = meta.badge_line();

    let mut metrics = Vec::new();
    if let Some(route) = channel["routes"]
        .as_array()
        .and_then(|arr| arr.first())
        .and_then(Value::as_str)
        .filter(|s| !s.is_empty())
    {
        metrics.push(route.to_owned());
    } else if let Some(model) = channel["models"]
        .as_array()
        .and_then(|arr| arr.first())
        .and_then(Value::as_str)
        .filter(|s| !s.is_empty())
    {
        metrics.push(model.to_owned());
    }
    if let Some(draw_w) = meta.draw_w {
        metrics.push(format!("{draw_w:.0} W"));
    }
    // Keep `ctx 32k` in metrics only when declarative metadata didn't already surface it.
    if meta_badge.is_none()
        && let Some(ctx) = meta.context_window
    {
        if ctx >= 1024 && ctx.is_multiple_of(1024) {
            metrics.push(format!("ctx {}k", ctx / 1024));
        } else {
            metrics.push(format!("ctx {ctx}"));
        }
    }
    let inflight = channel["inflight"].as_u64().unwrap_or(0);
    if let Some(max_slots) = channel["max_inflight"].as_u64().filter(|m| *m > 0) {
        metrics.push(format!("{inflight}/{max_slots} slots"));
    }
    if let Some(lat) = channel["latency_ms"]
        .as_f64()
        .filter(|v| v.is_finite() && *v > 0.0)
    {
        metrics.push(format_ms(lat));
    }
    let metrics_line = if metrics.is_empty() {
        "No live metrics reported.".to_owned()
    } else {
        metrics.join(" · ")
    };

    let origin_badge = if circuit_open {
        "Circuit open"
    } else if channel["local_worker_service"]
        .as_str()
        .is_some_and(|s| !s.trim().is_empty())
    {
        "Local Mac worker"
    } else if channel["remote_deploy_hint"]
        .as_str()
        .is_some_and(|s| !s.trim().is_empty())
    {
        "Remote — deploy via CLI"
    } else {
        "Fleet worker"
    };

    (title_line, meta_badge, metrics_line, origin_badge)
}

#[cfg(test)]
fn channel_status_summary(channel: &Value) -> (String, String, &'static str) {
    let (title, _meta, metrics, origin) = channel_card_summary(channel);
    (title, metrics, origin)
}

fn channel_specs_by_route(inventory: Option<&Value>) -> BTreeMap<String, String> {
    let mut specs = BTreeMap::new();
    let Some(channels) = inventory.and_then(|inv| inv["channels"].as_array()) else {
        return specs;
    };
    for ch in channels {
        let Some(spec) = session::ChannelMetadata::from_value(ch).badge_line() else {
            continue;
        };
        let ch_name = ch["name"].as_str().unwrap_or("").trim();
        if !ch_name.is_empty() {
            specs.entry(ch_name.to_owned()).or_insert_with(|| spec.clone());
        }
        if let Some(routes) = ch["routes"].as_array() {
            for r in routes.iter().filter_map(Value::as_str).map(str::trim) {
                if !r.is_empty() {
                    specs.insert(r.to_owned(), spec.clone());
                }
            }
        }
        if let Some(models) = ch["models"].as_array() {
            for m in models.iter().filter_map(Value::as_str).map(str::trim) {
                if !m.is_empty() {
                    let route = if ch_name.is_empty() || m.contains(':') {
                        m.to_owned()
                    } else {
                        format!("{ch_name}:{m}")
                    };
                    specs.entry(route).or_insert_with(|| spec.clone());
                }
            }
        }
    }
    specs
}

fn derive_swap_alias(pack_id: &str, active_pack: &str, active_alias: &str) -> String {
    if pack_id == active_pack && !active_alias.trim().is_empty() && active_alias != "—" {
        return active_alias.trim().to_owned();
    }
    let tail = pack_id.rsplit('/').next().unwrap_or(pack_id).trim();
    let stem = tail
        .strip_suffix(".gguf")
        .or_else(|| tail.strip_suffix(".GGUF"))
        .unwrap_or(tail);
    let slug: String = stem
        .chars()
        .map(|ch| {
            if ch.is_ascii_alphanumeric() || matches!(ch, '-' | '_' | '.') {
                ch.to_ascii_lowercase()
            } else {
                '-'
            }
        })
        .collect();
    let cleaned = slug.trim_matches('-');
    if cleaned.is_empty() {
        "local-model".to_owned()
    } else {
        cleaned.to_owned()
    }
}

fn extract_fleet_members(inventory: &Value) -> Vec<Value> {
    let Some(list) = inventory["aliases"]["fleet"].as_array() else {
        return Vec::new();
    };
    let mut indexed: Vec<(i64, usize, Value)> = list
        .iter()
        .enumerate()
        .filter(|(_, item)| {
            item.is_object()
                && item["model"]
                    .as_str()
                    .is_some_and(|m| !m.trim().is_empty())
        })
        .map(|(idx, item)| {
            let rank = item["quality_rank"].as_i64().unwrap_or(idx as i64);
            (rank, idx, item.clone())
        })
        .collect();
    indexed.sort_by_key(|(rank, idx, _)| (*rank, *idx));
    indexed
        .into_iter()
        .enumerate()
        .map(|(rank, (_, _, mut item))| {
            if let Some(obj) = item.as_object_mut() {
                obj.insert("quality_rank".into(), json!(rank as i64));
            }
            item
        })
        .collect()
}

fn reorder_fleet_members(members: &mut [Value], idx: usize, delta: isize) -> bool {
    if idx >= members.len() || delta == 0 {
        return false;
    }
    let target = idx as isize + delta;
    if target < 0 || (target as usize) >= members.len() {
        return false;
    }
    members.swap(idx, target as usize);
    for (rank, entry) in members.iter_mut().enumerate() {
        if let Some(obj) = entry.as_object_mut() {
            obj.insert("quality_rank".into(), json!(rank as i64));
        }
    }
    true
}

fn fleet_member_summary(member: &Value, rank: usize) -> (String, String, String) {
    let rank_label = format!("rank {rank}");
    let model = member["model"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or("—")
        .to_owned();
    let mut meta = Vec::new();
    if let Some(floor) = member["floor"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
    {
        meta.push(floor.to_owned());
    }
    if let Some(role) = member["role"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
    {
        meta.push(role.to_owned());
    }
    if member["text_only"] == true {
        meta.push("text-only".to_owned());
    }
    (rank_label, model, meta.join(" · "))
}

fn merge_aliases(current: &Value, proposed: Option<&Value>) -> Value {
    let mut merged = current.as_object().cloned().unwrap_or_default();
    if let Some(prop_obj) = proposed.and_then(Value::as_object) {
        for (k, v) in prop_obj {
            merged.insert(k.clone(), v.clone());
        }
    }
    Value::Object(merged)
}

fn merge_aliases_with_fleet(
    current: &Value,
    proposed: Option<&Value>,
    fleet_override: Option<&[Value]>,
) -> Value {
    let mut merged = merge_aliases(current, proposed);
    if let Some(fleet) = fleet_override
        && let Some(obj) = merged.as_object_mut()
    {
        obj.insert("fleet".into(), Value::Array(fleet.to_vec()));
    }
    merged
}

fn build_save_apply_payload(
    tiers: Value,
    aliases: Value,
    channel_updates: Value,
    client_prefs: Value,
) -> Value {
    json!({
        "tiers": tiers,
        "aliases": aliases,
        "channel_updates": channel_updates,
        "client_prefs": client_prefs,
        "apply": true,
    })
}

fn has_non_empty_object(value: &Value) -> bool {
    value.as_object().is_some_and(|obj| !obj.is_empty())
}

fn extract_latest_history_results(runs: &[Value]) -> (Value, String, String) {
    if runs.is_empty() {
        return (Value::Null, String::new(), String::new());
    }
    if let Some(first) = runs.first()
        && first["results"].is_array()
    {
        let run_id = first["run_id"].as_str().unwrap_or("").to_owned();
        let profile = first["profile"].as_str().unwrap_or("");
        let meta = [run_id.as_str(), profile]
            .into_iter()
            .filter(|s| !s.is_empty())
            .collect::<Vec<_>>()
            .join(" · ");
        return (first["results"].clone(), run_id, meta);
    }
    let Some(latest) = runs.last() else {
        return (Value::Null, String::new(), String::new());
    };
    let run_id = latest["run_id"].as_str().unwrap_or("").to_owned();
    let profile = latest["profile"].as_str().unwrap_or("");
    let rows: Vec<Value> = if !run_id.is_empty() {
        runs.iter()
            .filter(|row| row["run_id"].as_str() == Some(run_id.as_str()))
            .cloned()
            .collect()
    } else {
        runs.iter().rev().take(12).cloned().collect()
    };
    let meta = [run_id.as_str(), profile]
        .into_iter()
        .filter(|s| !s.is_empty())
        .collect::<Vec<_>>()
        .join(" · ");
    (Value::Array(rows), run_id, meta)
}

fn proposed_tier_picks(
    proposed: &Value,
    rankings: &Value,
) -> (Option<String>, Option<String>, Option<String>) {
    let first_alias_model = |key: &str| -> Option<String> {
        proposed[key]
            .as_array()
            .and_then(|arr| arr.first())
            .and_then(|entry| entry["model"].as_str())
            .map(str::trim)
            .filter(|s| !s.is_empty())
            .map(str::to_owned)
    };
    let small = first_alias_model("solar_eco").or_else(|| first_alias_model("fast_chat"));
    let large = first_alias_model("swarm").or_else(|| first_alias_model("knowledge"));
    let vision = rankings["vision"]
        .as_array()
        .and_then(|arr| arr.first())
        .and_then(|entry| entry["route"].as_str())
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_owned);
    (small, large, vision)
}

fn extract_action_message(value: &Value) -> String {
    let mut parts = Vec::new();
    for key in ["detail", "warning", "status"] {
        if let Some(text) = value[key].as_str().map(str::trim).filter(|s| !s.is_empty())
            && !parts.iter().any(|existing: &String| existing == text)
        {
            parts.push(text.to_owned());
        }
    }
    if value["rolled_back"] == true {
        parts.push("Rolled back automatically.".into());
    }
    if parts.is_empty() {
        if value["applied"] == true {
            "Saved and applied to Powergate.".into()
        } else if value["swapped"] == true {
            "Local worker swapped and verified.".into()
        } else if value["unloaded"] == true {
            "Local worker unloaded.".into()
        } else if let Some(target) = value["restored"]
            .as_str()
            .map(str::trim)
            .filter(|s| !s.is_empty())
        {
            format!("Restored {target} backup and verified.")
        } else if value["restored"] == true {
            "Backup restored and verified.".into()
        } else if value["ok"] == true {
            "Action completed.".into()
        } else {
            "Action did not complete.".into()
        }
    } else {
        parts.join(" · ")
    }
}

fn truncate_col(text: &str, max_chars: usize) -> String {
    let count = text.chars().count();
    if count <= max_chars {
        return text.to_owned();
    }
    if max_chars <= 1 {
        return "…".to_owned();
    }
    let mut s: String = text.chars().take(max_chars - 1).collect();
    s.push('…');
    s
}

fn format_pct(value: &Value) -> String {
    let Some(num) = value.as_f64().filter(|v| v.is_finite()) else {
        return "—".to_owned();
    };
    let pct = if (0.0..=1.0).contains(&num) {
        num * 100.0
    } else {
        num
    };
    format!("{pct:.0}%")
}

fn format_pct_1(value: &Value) -> String {
    let Some(num) = value.as_f64().filter(|v| v.is_finite()) else {
        return "—".to_owned();
    };
    let pct = if (0.0..=1.0).contains(&num) {
        num * 100.0
    } else {
        num
    };
    format!("{pct:.1}%")
}

fn format_ms(ms: f64) -> String {
    if !ms.is_finite() || ms < 0.0 {
        "—".to_owned()
    } else if ms >= 1000.0 {
        format!("{:.2}s", ms / 1000.0)
    } else {
        format!("{ms:.0}ms")
    }
}

fn format_ms_val(value: &Value) -> String {
    value
        .as_f64()
        .filter(|v| v.is_finite() && *v >= 0.0)
        .map(format_ms)
        .unwrap_or_else(|| "—".to_owned())
}

fn format_f64(value: &Value, decimals: usize) -> String {
    value
        .as_f64()
        .filter(|v| v.is_finite())
        .map(|v| format!("{v:.decimals$}"))
        .unwrap_or_else(|| "—".to_owned())
}

#[cfg(test)]
fn format_benchmark_table(
    rankings: &Value,
    results: &Value,
    active_profile: &str,
    run_meta: &str,
) -> String {
    format_benchmark_table_with_specs(
        rankings,
        results,
        active_profile,
        run_meta,
        &BTreeMap::new(),
    )
}

fn lookup_route_spec<'a>(
    route: &str,
    channel: Option<&str>,
    specs: &'a BTreeMap<String, String>,
) -> Option<&'a str> {
    specs
        .get(route)
        .or_else(|| channel.and_then(|ch| specs.get(ch)))
        .or_else(|| route.split(':').next().and_then(|ch| specs.get(ch)))
        .map(String::as_str)
}

fn format_benchmark_table_with_specs(
    rankings: &Value,
    results: &Value,
    active_profile: &str,
    run_meta: &str,
    route_specs: &BTreeMap<String, String>,
) -> String {
    let mut sections = Vec::new();
    let mut showed_spec_column = false;

    if let Some(rank_map) = rankings.as_object()
        && !rank_map.is_empty()
    {
        let mut keys: Vec<&String> = rank_map.keys().collect();
        keys.sort();
        if let Some(pos) = keys
            .iter()
            .position(|k| k.as_str() == active_profile)
            .or_else(|| keys.iter().position(|k| k.as_str() == "swarm"))
        {
            let primary = keys.remove(pos);
            keys.insert(0, primary);
        }
        for profile_name in keys {
            let Some(rows) = rank_map[profile_name].as_array() else {
                continue;
            };
            if rows.is_empty() {
                continue;
            }
            let has_specs = rows.iter().any(|row| {
                row["route"]
                    .as_str()
                    .and_then(|r| lookup_route_spec(r, None, route_specs))
                    .is_some()
            });
            if has_specs {
                showed_spec_column = true;
            }
            let mut lines = Vec::new();
            lines.push(format!("Rankings · {profile_name}"));
            if has_specs {
                lines.push(format!(
                    "{:<21} {:<27} {:>4} {:>5} {:>5} {:>5} {:>5} {:>6} {:^3} {:>6}",
                    "Route", "Profile", "Pass", "EB%", "LCB95", "tok/s", "p50", "Wh/req", "Par", "P(win)"
                ));
                lines.push("─".repeat(96));
            } else {
                lines.push(format!(
                    "{:<26} {:>6} {:>6} {:>6} {:>6} {:>7} {:>7}  {:^3}  {:>6}",
                    "Route", "Pass", "EB%", "LCB95", "tok/s", "p50", "Wh/req", "Par", "P(win)"
                ));
                lines.push("─".repeat(83));
            }
            for row in rows {
                let raw_route = row["route"].as_str().unwrap_or("—");
                let pass = format_pct(&row["pass_rate"]);
                let eb = format_pct_1(&row["eb_score"]);
                let lcb = format_pct_1(&row["lcb95"]);
                let tps = format_f64(&row["decode_tok_s"], 1);
                let p50 = format_ms_val(&row["lat_p50_ms"]);
                let wh = format_f64(&row["wh_per_req"], 3);
                let pareto = if row["pareto"] == true { "★" } else { "·" };
                let pwin = format_pct(&row["win_prob"]);
                if has_specs {
                    let route = truncate_col(raw_route, 21);
                    let spec = truncate_col(
                        lookup_route_spec(raw_route, None, route_specs).unwrap_or("—"),
                        27,
                    );
                    lines.push(format!(
                        "{route:<21} {spec:<27} {pass:>4} {eb:>5} {lcb:>5} {tps:>5} {p50:>5} {wh:>6} {pareto:^3} {pwin:>6}"
                    ));
                } else {
                    let route = truncate_col(raw_route, 26);
                    lines.push(format!(
                        "{route:<26} {pass:>6} {eb:>6} {lcb:>6} {tps:>6} {p50:>7} {wh:>7}  {pareto:^3}  {pwin:>6}"
                    ));
                }
            }
            sections.push(lines.join("\n"));
        }
    }

    if let Some(trials) = results.as_array()
        && !trials.is_empty()
    {
        let has_trial_specs = !showed_spec_column
            && trials.iter().any(|trial| {
                trial["route"]
                    .as_str()
                    .and_then(|r| lookup_route_spec(r, trial["channel"].as_str(), route_specs))
                    .is_some()
            });
        let mut lines = Vec::new();
        let heading = if run_meta.is_empty() {
            "Latest Trial Measurements".to_owned()
        } else {
            format!("Latest Trial Measurements ({run_meta})")
        };
        lines.push(heading);
        if has_trial_specs {
            lines.push(format!(
                "{:<22} {:<28} {:>5} {:>5} {:>6} {:>6} {:>6} {:>5} {:>4} {:>6} {}",
                "Route", "Profile", "Think", "Pass", "Cold", "TTFT", "p50", "tok/s", "W", "Wh/req", "Status"
            ));
            lines.push("─".repeat(109));
        } else {
            lines.push(format!(
                "{:<24} {:>5} {:>5} {:>7} {:>7} {:>7} {:>6} {:>4} {:>7} {}",
                "Route", "Think", "Pass", "Cold", "TTFT", "p50", "tok/s", "W", "Wh/req", "Status"
            ));
            lines.push("─".repeat(86));
        }
        for trial in trials {
            let raw_route = trial["route"].as_str().unwrap_or("—");
            let think = match trial["thinking_mode"].as_str() {
                Some(s) if !s.is_empty() => truncate_col(s, 5),
                _ => match trial["thinking_mode"].as_bool() {
                    Some(true) => "on".into(),
                    Some(false) => "off".into(),
                    None => "—".into(),
                },
            };
            let pass = match (trial["passed"].as_u64(), trial["total"].as_u64()) {
                (Some(p), Some(t)) if t > 0 => format!("{p}/{t}"),
                _ => format_pct(&trial["pass_rate"]),
            };
            let cold = format_ms_val(&trial["cold_start_ms"]);
            let ttft = format_ms_val(&trial["ttft_ms_p50"]);
            let p50 = format_ms_val(&trial["lat_p50_ms"]);
            let tps = format_f64(&trial["decode_tok_s"], 1);
            let draw = format_f64(&trial["draw_w"], 0);
            let wh = format_f64(&trial["energy_wh_per_req"], 3);
            let status = trial["status"]
                .as_str()
                .filter(|s| !s.is_empty())
                .unwrap_or_else(|| {
                    if trial["error"].as_str().is_some_and(|e| !e.is_empty()) {
                        "error"
                    } else {
                        "ok"
                    }
                });
            if has_trial_specs {
                let route = truncate_col(raw_route, 22);
                let spec = truncate_col(
                    lookup_route_spec(raw_route, trial["channel"].as_str(), route_specs)
                        .unwrap_or("—"),
                    28,
                );
                lines.push(format!(
                    "{route:<22} {spec:<28} {think:>5} {pass:>5} {cold:>6} {ttft:>6} {p50:>6} {tps:>5} {draw:>4} {wh:>6} {status}"
                ));
            } else {
                let route = truncate_col(raw_route, 24);
                lines.push(format!(
                    "{route:<24} {think:>5} {pass:>5} {cold:>7} {ttft:>7} {p50:>7} {tps:>6} {draw:>4} {wh:>7} {status}"
                ));
            }
        }
        sections.push(lines.join("\n"));
    }

    if sections.is_empty() {
        "No benchmark runs recorded yet.\nSelect candidate routes above and click Run Benchmark."
            .to_owned()
    } else {
        sections.join("\n\n")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_streamed_benchmark_progress_lines() {
        assert_eq!(
            parse_progress_line("[2/6] Running quick on local:model"),
            (Some((2, 6)), "Running quick on local:model")
        );
        assert_eq!(parse_progress_line("[3/3]"), (Some((3, 3)), ""));
        assert_eq!(
            parse_progress_line("Computing Empirical-Bayes rankings"),
            (None, "Computing Empirical-Bayes rankings")
        );
    }

    #[test]
    fn extracts_routes_aliases_and_verified_packs_dynamically() {
        let inv = json!({
            "channels": [
                {
                    "name": "edge-a",
                    "capability": "text",
                    "draw_w": 18.0,
                    "backend_running": true,
                    "routes": ["edge-a:model-small", "edge-a:model-fast"]
                },
                {
                    "name": "local-v",
                    "capability": "vision",
                    "draw_w": 22.0,
                    "backend_running": false,
                    "models": ["vision-pack"]
                }
            ],
            "aliases": {
                "fleet": [{"model": "edge-a:model-small"}],
                "agent": [{"model": "edge-a:model-small"}]
            },
            "local_packs": [
                {"id": "pack-verified", "kind": "mlx", "path": "/tmp/a", "size_gb": 7.2, "verified_weights": true},
                {"id": "pack-stub", "kind": "mlx", "path": "/tmp/b", "size_gb": 0.0, "verified_weights": false},
                {"id": "pack-gguf", "kind": "gguf", "path": "/tmp/c", "size_gb": 5.4, "verified_weights": true}
            ]
        });

        assert_eq!(
            channel_routes(&inv, Some("text")),
            vec!["edge-a:model-small", "edge-a:model-fast"]
        );
        assert_eq!(
            channel_routes(&inv, Some("vision")),
            vec!["local-v:vision-pack"]
        );
        assert_eq!(alias_names(&inv), vec!["agent", "fleet"]);

        let mlx_packs = verified_packs_for_kind(&inv, "mlx");
        assert_eq!(mlx_packs.len(), 1);
        assert_eq!(mlx_packs[0].id, "pack-verified");

        let vision_cands = candidate_routes_for_profile(&inv, "vision");
        assert_eq!(vision_cands.len(), 1);
        assert_eq!(vision_cands[0].route, "local-v:vision-pack");
    }

    #[test]
    fn formats_rankings_and_trial_results_cleanly() {
        let rankings = json!({
            "standard": [
                {
                    "route": "local-mlx:model-a",
                    "pass_rate": 1.0,
                    "eb_score": 0.884,
                    "lcb95": 0.792,
                    "decode_tok_s": 42.5,
                    "lat_p50_ms": 1180.0,
                    "wh_per_req": 0.014,
                    "pareto": true,
                    "win_prob": 0.64
                }
            ]
        });
        let results = json!([
            {
                "route": "local-mlx:model-a",
                "thinking_mode": "off",
                "passed": 6,
                "total": 6,
                "cold_start_ms": 0.0,
                "ttft_ms_p50": 180.0,
                "lat_p50_ms": 1180.0,
                "decode_tok_s": 42.5,
                "draw_w": 18.0,
                "energy_wh_per_req": 0.014,
                "status": "ok"
            }
        ]);
        let table = format_benchmark_table(&rankings, &results, "standard", "run b_01 · standard");
        assert!(table.contains("Rankings · standard"));
        assert!(table.contains("local-mlx:model-a"));
        assert!(table.contains("88.4%"));
        assert!(table.contains("79.2%"));
        assert!(table.contains("1.18s"));
        assert!(table.contains("★"));
        assert!(table.contains("64%"));
        assert!(table.contains("6/6"));
        assert!(table.contains("180ms"));
    }

    #[test]
    fn derives_swap_alias_and_merges_aliases() {
        assert_eq!(
            derive_swap_alias("org/New-Pack-Q4.gguf", "old-pack", "old-alias"),
            "new-pack-q4"
        );
        assert_eq!(
            derive_swap_alias("same-pack", "same-pack", "custom-alias"),
            "custom-alias"
        );
        let merged = merge_aliases(
            &json!({"solar_eco": [{"model": "a"}], "fast_chat": [{"model": "b"}]}),
            Some(&json!({"swarm": [{"model": "c"}], "solar_eco": [{"model": "d"}]})),
        );
        assert_eq!(merged["swarm"][0]["model"], "c");
        assert_eq!(merged["solar_eco"][0]["model"], "d");
        assert_eq!(merged["fast_chat"][0]["model"], "b");
    }

    #[test]
    fn proposed_tier_picks_uses_valid_pool_alias_keys_and_vision_ranking() {
        let proposed = json!({
            "solar_eco": [{"model": "edge-a:small-4b", "quality_rank": 1}],
            "fast_chat": [{"model": "edge-a:fast-2b", "quality_rank": 1}],
            "swarm": [{"model": "gpu-box:large-12b", "quality_rank": 1}]
        });
        let (small, large, vision) = proposed_tier_picks(&proposed, &json!({}));
        assert_eq!(small.as_deref(), Some("edge-a:small-4b"));
        assert_eq!(large.as_deref(), Some("gpu-box:large-12b"));
        assert_eq!(vision, None);

        let fallback = json!({
            "fast_chat": [{"model": "edge-a:fast-2b"}],
            "knowledge": [{"model": "gpu-box:large-12b"}]
        });
        let rankings = json!({"vision": [{"route": "local-mlx:vision-12b"}]});
        let (small, large, vision) = proposed_tier_picks(&fallback, &rankings);
        assert_eq!(small.as_deref(), Some("edge-a:fast-2b"));
        assert_eq!(large.as_deref(), Some("gpu-box:large-12b"));
        assert_eq!(vision.as_deref(), Some("local-mlx:vision-12b"));
    }

    #[test]
    fn action_message_handles_string_and_boolean_restored_and_table_floats_swarm() {
        assert_eq!(
            extract_action_message(&json!({"ok": true, "restored": "gate"})),
            "Restored gate backup and verified."
        );
        assert_eq!(
            extract_action_message(&json!({"ok": true, "restored": true})),
            "Backup restored and verified."
        );
        let rankings = json!({
            "code": [{"route": "a:m1", "pass_rate": 0.9}],
            "swarm": [{"route": "b:m2", "pass_rate": 1.0}]
        });
        let rendered = format_benchmark_table(&rankings, &Value::Null, "quick", "");
        let swarm_pos = rendered.find("Rankings · swarm").unwrap();
        let code_pos = rendered.find("Rankings · code").unwrap();
        assert!(swarm_pos < code_pos);
    }

    #[test]
    fn channel_summary_distinguishes_local_remote_and_circuit_states() {
        let (head, metrics, badge) = channel_status_summary(&json!({
            "name": "worker-x",
            "capability": "text",
            "energy_class": "medium",
            "routes": ["worker-x:model-1"],
            "draw_w": 24.0,
            "context_window": 32768,
            "inflight": 1,
            "max_inflight": 2,
            "latency_ms": 420.0,
            "backend_running": true,
            "remote_deploy_hint": "scripts/deploy.py --host worker-x"
        }));
        assert!(head.contains("● worker-x · text · medium · Warm"));
        assert!(metrics.contains("worker-x:model-1 · 24 W · ctx 32k · 1/2 slots · 420ms"));
        assert_eq!(badge, "Remote — deploy via CLI");

        let (_, _, local_badge) = channel_status_summary(&json!({
            "name": "local-w",
            "capability": "vision",
            "on_demand": true,
            "local_worker_service": "vision"
        }));
        assert_eq!(local_badge, "Local Mac worker");
    }

    #[test]
    fn channel_card_surfaces_declarative_metadata_and_benchmark_profiles() {
        let ch = json!({
            "name": "gpu-box",
            "capability": "text",
            "energy_class": "high",
            "routes": ["gpu-box:medium-9b"],
            "family": "family-a",
            "accelerator": "gpu",
            "size_class": "medium",
            "context_window": 16384,
            "draw_w": 75.0,
            "inflight": 0,
            "max_inflight": 2,
            "backend_running": true
        });
        let (head, meta, metrics, _origin) = channel_card_summary(&ch);
        assert!(head.contains("● gpu-box · text · high · Warm"));
        assert_eq!(meta.as_deref(), Some("family-a · gpu · medium · 16K"));
        assert!(metrics.contains("gpu-box:medium-9b · 75 W · 0/2 slots"));
        assert!(!metrics.contains("ctx 16k"));

        let inv = json!({"channels": [ch]});
        let specs = channel_specs_by_route(Some(&inv));
        let rankings = json!({
            "swarm": [{
                "route": "gpu-box:medium-9b",
                "pass_rate": 1.0,
                "eb_score": 0.91,
                "lcb95": 0.82,
                "decode_tok_s": 54.0,
                "lat_p50_ms": 1100.0,
                "wh_per_req": 0.02,
                "pareto": true,
                "win_prob": 0.65
            }]
        });
        let table =
            format_benchmark_table_with_specs(&rankings, &Value::Null, "swarm", "", &specs);
        assert!(table.contains("Profile"));
        assert!(table.contains("family-a · gpu · medium · …"));
    }

    #[test]
    fn extracts_latest_history_from_both_flat_jsonl_and_nested_runs() {
        let flat = vec![
            json!({"run_id": "b_old", "profile": "quick", "route": "a:m1", "passed": 2, "total": 2}),
            json!({"run_id": "b_new", "profile": "standard", "route": "a:m1", "passed": 5, "total": 6}),
            json!({"run_id": "b_new", "profile": "standard", "route": "b:m2", "passed": 6, "total": 6}),
        ];
        let (rows, run_id, meta) = extract_latest_history_results(&flat);
        assert_eq!(run_id, "b_new");
        assert_eq!(meta, "b_new · standard");
        assert_eq!(rows.as_array().unwrap().len(), 2);

        let nested = vec![json!({
            "run_id": "b_nested",
            "profile": "vision",
            "results": [{"route": "v:m", "passed": 1, "total": 1}]
        })];
        let (rows, run_id, meta) = extract_latest_history_results(&nested);
        assert_eq!(run_id, "b_nested");
        assert_eq!(meta, "b_nested · vision");
        assert_eq!(rows.as_array().unwrap().len(), 1);
    }

    #[test]
    fn extracts_reorders_and_merges_fleet_priority_ranks() {
        let inv = json!({
            "aliases": {
                "agent": [{"model": "gpu-box:large-12b", "quality_rank": 0}],
                "fleet": [
                    {"model": "edge-a:small-4b", "floor": "small", "role": "balanced", "quality_rank": 2},
                    {"model": "gpu-box:large-12b", "floor": "large", "role": "primary", "quality_rank": 0},
                    {"model": "local-gguf:compact-9b", "floor": "small", "role": "local", "quality_rank": 1, "text_only": true}
                ]
            }
        });
        let mut members = extract_fleet_members(&inv);
        assert_eq!(members.len(), 3);
        assert_eq!(members[0]["model"], "gpu-box:large-12b");
        assert_eq!(members[0]["quality_rank"], 0);
        assert_eq!(members[1]["model"], "local-gguf:compact-9b");
        assert_eq!(members[1]["quality_rank"], 1);
        assert_eq!(members[2]["model"], "edge-a:small-4b");
        assert_eq!(members[2]["quality_rank"], 2);

        // Boundary moves are no-ops.
        assert!(!reorder_fleet_members(&mut members, 0, -1));
        assert!(!reorder_fleet_members(&mut members, 2, 1));

        // Promote rank 2 -> rank 1 -> rank 0 and confirm normalized ranks.
        assert!(reorder_fleet_members(&mut members, 2, -1));
        assert!(reorder_fleet_members(&mut members, 1, -1));
        assert_eq!(members[0]["model"], "edge-a:small-4b");
        assert_eq!(members[0]["quality_rank"], 0);
        assert_eq!(members[1]["model"], "gpu-box:large-12b");
        assert_eq!(members[1]["quality_rank"], 1);
        assert_eq!(members[2]["model"], "local-gguf:compact-9b");
        assert_eq!(members[2]["quality_rank"], 2);

        let (rank_lbl, model_lbl, meta_lbl) = fleet_member_summary(&members[2], 2);
        assert_eq!(rank_lbl, "rank 2");
        assert_eq!(model_lbl, "local-gguf:compact-9b");
        assert_eq!(meta_lbl, "small · local · text-only");

        let merged = merge_aliases_with_fleet(&inv["aliases"], None, Some(&members));
        assert_eq!(merged["agent"][0]["model"], "gpu-box:large-12b");
        assert_eq!(merged["fleet"][0]["model"], "edge-a:small-4b");
        assert_eq!(merged["fleet"][0]["quality_rank"], 0);
    }
}
