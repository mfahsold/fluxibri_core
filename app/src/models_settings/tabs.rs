//! Static tab layout builders for `Routing & Fleet`, `Benchmarks & Compare`, and `Local Workers (Mac)`.

use objc2::MainThreadMarker;
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2_app_kit::*;
use objc2_foundation::NSSize;

use crate::views::{
    CONTROL_HEIGHT, Canvas, NeonStyle, NeonSurface, SpectrumMeter, button, description,
    flipped_scroll_canvas, label, rect, scroll_text_view, string, tabular_digits, trailing_button,
};

use super::ui::{add_popup_row, add_section_header, add_surface_card, build_tab_footer, checkbox};
use super::{
    APPLY_RANKING, BENCH_PROFILE, CONTENT_W, COPY_TABLE, FOOTER_Y, REFRESH, ROLLBACK_GATE,
    RUN_BENCHMARK, SAVE_APPLY,
};

pub(super) struct RoutingTabViews {
    pub(super) banner: Retained<NeonSurface>,
    pub(super) status_title: Retained<NSTextField>,
    pub(super) status_detail: Retained<NSTextField>,
    pub(super) status_badge: Retained<NSTextField>,
    pub(super) pool_note: Retained<NSTextField>,
    pub(super) tier_small: Retained<NSPopUpButton>,
    pub(super) tier_large: Retained<NSPopUpButton>,
    pub(super) tier_vision: Retained<NSPopUpButton>,
    pub(super) pref_ask: Retained<NSPopUpButton>,
    pub(super) pref_swarm: Retained<NSPopUpButton>,
    pub(super) tier_voice_value: Retained<NSTextField>,
    pub(super) fleet_scroll: Retained<NSScrollView>,
    pub(super) fleet_doc: Retained<Canvas>,
    pub(super) channels_scroll: Retained<NSScrollView>,
    pub(super) channels_doc: Retained<Canvas>,
    pub(super) refresh: Retained<NSButton>,
    pub(super) rollback: Retained<NSButton>,
    pub(super) save: Retained<NSButton>,
    pub(super) feedback: Retained<NSTextField>,
}

pub(super) struct BenchTabViews {
    pub(super) candidates_scroll: Retained<NSScrollView>,
    pub(super) candidates_doc: Retained<Canvas>,
    pub(super) profile: Retained<NSPopUpButton>,
    pub(super) compare_thinking: Retained<NSButton>,
    pub(super) run: Retained<NSButton>,
    pub(super) progress_card: Retained<NeonSurface>,
    pub(super) spinner: Retained<NSProgressIndicator>,
    pub(super) progress_title: Retained<NSTextField>,
    pub(super) progress_counter: Retained<NSTextField>,
    pub(super) progress_detail: Retained<NSTextField>,
    pub(super) meter: Retained<SpectrumMeter>,
    pub(super) table: Retained<NSTextView>,
    pub(super) refresh: Retained<NSButton>,
    pub(super) copy: Retained<NSButton>,
    pub(super) apply_pools: Retained<NSButton>,
    pub(super) feedback: Retained<NSTextField>,
}

pub(super) struct WorkersTabViews {
    pub(super) scroll: Retained<NSScrollView>,
    pub(super) doc: Retained<Canvas>,
    pub(super) refresh: Retained<NSButton>,
    pub(super) feedback: Retained<NSTextField>,
}

pub(super) fn build_routing_tab(
    routing_view: &Canvas,
    target: &AnyObject,
    mtm: MainThreadMarker,
) -> RoutingTabViews {
    let banner = add_surface_card(
        routing_view,
        NeonStyle::Chrome,
        16.0,
        rect(0.0, 0.0, CONTENT_W, 56.0),
        mtm,
    );

    let status_title = label("Loading fleet inventory…", 13.0, true, mtm);
    status_title.setFrame(rect(16.0, 10.0, 464.0, 19.0));
    routing_view.addSubview(&status_title);

    let status_detail = label(
        "Querying Powergate routes, channels, and local worker status.",
        11.5,
        false,
        mtm,
    );
    status_detail.setTextColor(Some(&NSColor::secondaryLabelColor()));
    status_detail.setFrame(rect(16.0, 31.0, CONTENT_W - 32.0, 17.0));
    routing_view.addSubview(&status_detail);

    let status_badge = label("", 11.5, true, mtm);
    status_badge.setAlignment(NSTextAlignment::Right);
    status_badge.setTextColor(Some(&NSColor::secondaryLabelColor()));
    tabular_digits(&status_badge, 11.5);
    status_badge.setFrame(rect(484.0, 10.0, 180.0, 19.0));
    routing_view.addSubview(&status_badge);

    let tiers_y = 68.0;
    let tiers_h = 144.0;
    let _tiers_card = add_surface_card(
        routing_view,
        NeonStyle::AssistantBubble,
        16.0,
        rect(0.0, tiers_y, CONTENT_W, tiers_h),
        mtm,
    );
    let pool_note = add_section_header(
        routing_view,
        16.0,
        tiers_y + 10.0,
        CONTENT_W - 32.0,
        340.0,
        8.0,
        "Tier & Client Route Bindings",
        "",
        mtm,
    );

    let tier_small = add_popup_row(routing_view, 16.0, tiers_y + 34.0, 92.0, 220.0, "Small tier", mtm);
    let tier_large = add_popup_row(routing_view, 352.0, tiers_y + 34.0, 92.0, 220.0, "Large tier", mtm);
    let tier_vision = add_popup_row(routing_view, 16.0, tiers_y + 68.0, 92.0, 220.0, "Vision tier", mtm);
    let pref_ask = add_popup_row(routing_view, 352.0, tiers_y + 68.0, 92.0, 220.0, "Default Ask", mtm);
    let pref_swarm = add_popup_row(routing_view, 16.0, tiers_y + 102.0, 92.0, 220.0, "Swarm route", mtm);

    let voice_label = label("Voice tier", 12.0, true, mtm);
    voice_label.setFrame(rect(352.0, tiers_y + 107.0, 92.0, 17.0));
    routing_view.addSubview(&voice_label);
    let tier_voice_value = label("Managed by voice pipeline", 11.5, false, mtm);
    tier_voice_value.setTextColor(Some(&NSColor::secondaryLabelColor()));
    tier_voice_value.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
    tier_voice_value.setFrame(rect(448.0, tiers_y + 107.0, 216.0, 17.0));
    routing_view.addSubview(&tier_voice_value);

    let fleet_heading_y = tiers_y + tiers_h + 12.0;
    let _fleet_legend = add_section_header(
        routing_view,
        0.0,
        fleet_heading_y,
        CONTENT_W,
        320.0,
        8.0,
        "Fleet Alias Priority (fleet)",
        "rank 0 = highest priority · ▲ / ▼ to reorder",
        mtm,
    );

    let fleet_card_y = fleet_heading_y + 20.0;
    let fleet_card_h = 136.0;
    let _fleet_card = add_surface_card(
        routing_view,
        NeonStyle::AssistantBubble,
        16.0,
        rect(0.0, fleet_card_y, CONTENT_W, fleet_card_h),
        mtm,
    );
    let (fleet_scroll, fleet_doc) = flipped_scroll_canvas(
        rect(10.0, fleet_card_y + 6.0, CONTENT_W - 20.0, fleet_card_h - 12.0),
        "Fleet alias priority order",
        mtm,
    );
    routing_view.addSubview(&fleet_scroll);

    let channels_heading_y = fleet_card_y + fleet_card_h + 12.0;
    let _channels_legend = add_section_header(
        routing_view,
        0.0,
        channels_heading_y,
        CONTENT_W,
        340.0,
        8.0,
        "Fleet Channels & Thinking Mode",
        "● Warm  ○ Standby  ✕ Offline",
        mtm,
    );

    let channels_card_y = channels_heading_y + 20.0;
    let channels_card_h = FOOTER_Y - channels_card_y - 12.0;
    let _channels_card = add_surface_card(
        routing_view,
        NeonStyle::AssistantBubble,
        16.0,
        rect(0.0, channels_card_y, CONTENT_W, channels_card_h),
        mtm,
    );
    let (channels_scroll, channels_doc) = flipped_scroll_canvas(
        rect(
            10.0,
            channels_card_y + 8.0,
            CONTENT_W - 20.0,
            channels_card_h - 16.0,
        ),
        "Fleet channels",
        mtm,
    );
    routing_view.addSubview(&channels_scroll);

    let refresh = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
    let rollback = button(
        "Rollback Gate",
        Some("arrow.uturn.backward"),
        ROLLBACK_GATE,
        target,
        mtm,
    );
    let save = button(
        "Save & Apply",
        Some("checkmark.circle.fill"),
        SAVE_APPLY,
        target,
        mtm,
    );
    let feedback = build_tab_footer(routing_view, &[&refresh, &rollback], Some(&save), "", mtm);

    RoutingTabViews {
        banner,
        status_title,
        status_detail,
        status_badge,
        pool_note,
        tier_small,
        tier_large,
        tier_vision,
        pref_ask,
        pref_swarm,
        tier_voice_value,
        fleet_scroll,
        fleet_doc,
        channels_scroll,
        channels_doc,
        refresh,
        rollback,
        save,
        feedback,
    }
}

pub(super) fn build_bench_tab(
    bench_view: &Canvas,
    target: &AnyObject,
    mtm: MainThreadMarker,
) -> BenchTabViews {
    let setup_h = 186.0;
    let _setup_card = add_surface_card(
        bench_view,
        NeonStyle::AssistantBubble,
        16.0,
        rect(0.0, 0.0, CONTENT_W, setup_h),
        mtm,
    );
    let _cand_hint = add_section_header(
        bench_view,
        16.0,
        10.0,
        CONTENT_W - 32.0,
        260.0,
        4.0,
        "Candidate Routes",
        "Select routes to measure side by side",
        mtm,
    );

    let (candidates_scroll, candidates_doc) = flipped_scroll_canvas(
        rect(14.0, 32.0, CONTENT_W - 28.0, 102.0),
        "Benchmark candidate routes",
        mtm,
    );
    bench_view.addSubview(&candidates_scroll);

    let bench_ctrl_y = 144.0;
    let profile_label = label("Profile", 12.0, true, mtm);
    profile_label.setFrame(rect(16.0, bench_ctrl_y + 5.0, 48.0, 17.0));
    bench_view.addSubview(&profile_label);

    let profile = NSPopUpButton::new(mtm);
    profile.setFrame(rect(68.0, bench_ctrl_y, 124.0, CONTROL_HEIGHT));
    profile.addItemWithTitle(&string("Quick"));
    profile.addItemWithTitle(&string("Standard"));
    profile.addItemWithTitle(&string("Vision"));
    profile.setTag(BENCH_PROFILE);
    unsafe {
        profile.setTarget(Some(target));
        profile.setAction(Some(objc2::sel!(action:)));
    }
    description(&profile, "Benchmark profile");
    bench_view.addSubview(&profile);

    let compare_thinking = checkbox("Compare thinking on/off", false, mtm);
    compare_thinking.setFrame(rect(206.0, bench_ctrl_y + 4.0, 200.0, 20.0));
    description(&compare_thinking, "Compare thinking on and off");
    bench_view.addSubview(&compare_thinking);

    let run = button("Run Benchmark", Some("play.fill"), RUN_BENCHMARK, target, mtm);
    trailing_button(&run, CONTENT_W - 14.0, bench_ctrl_y);
    bench_view.addSubview(&run);

    let progress_y = setup_h + 12.0;
    let progress_h = 64.0;
    let progress_card = add_surface_card(
        bench_view,
        NeonStyle::Chrome,
        16.0,
        rect(0.0, progress_y, CONTENT_W, progress_h),
        mtm,
    );

    let spinner = NSProgressIndicator::new(mtm);
    spinner.setStyle(NSProgressIndicatorStyle::Spinning);
    spinner.setControlSize(NSControlSize::Small);
    spinner.setIndeterminate(true);
    spinner.setDisplayedWhenStopped(false);
    spinner.setFrame(rect(14.0, progress_y + 11.0, 16.0, 16.0));
    spinner.setHidden(true);
    bench_view.addSubview(&spinner);

    let progress_title = label("Benchmark ready", 12.5, true, mtm);
    progress_title.setFrame(rect(16.0, progress_y + 10.0, 480.0, 18.0));
    bench_view.addSubview(&progress_title);

    let progress_counter = label("Idle", 11.5, true, mtm);
    progress_counter.setAlignment(NSTextAlignment::Right);
    progress_counter.setTextColor(Some(&NSColor::secondaryLabelColor()));
    tabular_digits(&progress_counter, 11.5);
    progress_counter.setFrame(rect(504.0, progress_y + 10.0, 160.0, 18.0));
    bench_view.addSubview(&progress_counter);

    let progress_detail = label(
        "Select candidate routes above and click Run Benchmark to measure live throughput and quality.",
        11.5,
        false,
        mtm,
    );
    progress_detail.setTextColor(Some(&NSColor::secondaryLabelColor()));
    progress_detail.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
    progress_detail.setFrame(rect(16.0, progress_y + 30.0, CONTENT_W - 32.0, 16.0));
    bench_view.addSubview(&progress_detail);

    let meter = SpectrumMeter::new(rect(16.0, progress_y + 49.0, CONTENT_W - 32.0, 8.0), mtm);
    bench_view.addSubview(&meter);

    let table_heading_y = progress_y + progress_h + 12.0;
    let _table_legend = add_section_header(
        bench_view,
        0.0,
        table_heading_y,
        CONTENT_W,
        280.0,
        8.0,
        "Rankings & Side-by-Side Comparison",
        "EB% · LCB95 · tok/s · p50 · Wh/req · Pareto · P(win)",
        mtm,
    );

    let table_card_y = table_heading_y + 22.0;
    let table_card_h = FOOTER_Y - table_card_y - 14.0;
    let _table_card = add_surface_card(
        bench_view,
        NeonStyle::AssistantBubble,
        16.0,
        rect(0.0, table_card_y, CONTENT_W, table_card_h),
        mtm,
    );

    let (table_scroll, table) = scroll_text_view(
        rect(10.0, table_card_y + 8.0, CONTENT_W - 20.0, table_card_h - 16.0),
        false,
        true,
        mtm,
    );
    table_scroll.setHasHorizontalScroller(true);
    table.setHorizontallyResizable(true);
    if let Some(container) = unsafe { table.textContainer() } {
        container.setWidthTracksTextView(false);
        container.setContainerSize(NSSize::new(1400.0, 1_000_000.0));
    }
    table.setFont(Some(&NSFont::monospacedSystemFontOfSize_weight(
        10.5,
        unsafe { NSFontWeightRegular },
    )));
    table.setString(&string(
        "No benchmark runs recorded yet.\nSelect candidate routes above and click Run Benchmark.",
    ));
    description(&table, "Benchmark rankings and measurements");
    bench_view.addSubview(&table_scroll);

    let refresh = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
    let copy = button("Copy Table", Some("doc.on.doc"), COPY_TABLE, target, mtm);
    let apply_pools = button(
        "Apply Top Ranking to Pools",
        Some("arrow.up.right.circle"),
        APPLY_RANKING,
        target,
        mtm,
    );
    let feedback = build_tab_footer(bench_view, &[&refresh, &copy], Some(&apply_pools), "", mtm);

    BenchTabViews {
        candidates_scroll,
        candidates_doc,
        profile,
        compare_thinking,
        run,
        progress_card,
        spinner,
        progress_title,
        progress_counter,
        progress_detail,
        meter,
        table,
        refresh,
        copy,
        apply_pools,
        feedback,
    }
}

pub(super) fn build_workers_tab(
    workers_view: &Canvas,
    target: &AnyObject,
    mtm: MainThreadMarker,
) -> WorkersTabViews {
    let caution_h = 56.0;
    let _caution_card = add_surface_card(
        workers_view,
        NeonStyle::Waiting,
        16.0,
        rect(0.0, 0.0, CONTENT_W, caution_h),
        mtm,
    );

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
    let (scroll, doc) = flipped_scroll_canvas(
        rect(0.0, workers_scroll_y, CONTENT_W, workers_scroll_h),
        "Local Mac workers",
        mtm,
    );
    workers_view.addSubview(&scroll);

    let refresh = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
    let feedback = build_tab_footer(
        workers_view,
        &[&refresh],
        None,
        "Passive status · sleeping workers stay unloaded",
        mtm,
    );

    WorkersTabViews {
        scroll,
        doc,
        refresh,
        feedback,
    }
}
