//! Dynamic scrollable list/card rebuilders for Fleet Priority, Channels, Benchmark Candidates,
//! and Local Mac Workers.

use objc2::MainThreadMarker;
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2_app_kit::*;
#[cfg(debug_assertions)]
use objc2_foundation::NSRect;
use serde_json::Value;
use std::collections::BTreeSet;

use crate::views::{
    CONTROL_HEIGHT, Canvas, ControlRow, NeonStyle, NeonSurface, button, description, label,
    link_color, rect, status_error_color, status_ok_color, string, tabular_digits, trailing_button,
};

use super::data::{
    LocalPack, candidate_routes_for_profile, channel_card_summary, fleet_member_summary,
    verified_packs_for_kind,
};
use super::ui::{add_surface_card, checkbox, clear_subviews, show_empty_doc};
use super::{
    CONTENT_W, FLEET_DOWN_BASE, FLEET_UP_BASE, KV_PRESETS, MAX_FLEET_MEMBERS, MAX_WORKERS,
    WORKER_ROLLBACK_BASE, WORKER_SWAP_BASE, WORKER_UNLOAD_BASE,
};

pub(super) struct ChannelRow {
    pub(super) name: String,
    pub(super) initial_thinking: Option<bool>,
    pub(super) thinking_box: Option<Retained<NSButton>>,
    #[cfg(debug_assertions)]
    pub(super) title_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    pub(super) meta_label: Option<Retained<NSTextField>>,
    #[cfg(debug_assertions)]
    pub(super) metrics_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    pub(super) origin_label: Retained<NSTextField>,
}

pub(super) struct FleetRowControls {
    pub(super) up_btn: Retained<NSButton>,
    pub(super) down_btn: Retained<NSButton>,
    #[cfg(debug_assertions)]
    pub(super) rank_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    pub(super) model_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    pub(super) meta_label: Retained<NSTextField>,
}

pub(super) struct CandidateCheckbox {
    pub(super) route: String,
    pub(super) button: Retained<NSButton>,
}

pub(super) struct WorkerCardControls {
    pub(super) service: String,
    pub(super) display_name: String,
    pub(super) port: u64,
    pub(super) active_pack: String,
    pub(super) active_alias: String,
    pub(super) installed: bool,
    pub(super) running: bool,
    pub(super) rollback_available: bool,
    pub(super) packs: Vec<LocalPack>,
    pub(super) pack_popup: Retained<NSPopUpButton>,
    pub(super) kv_popup: Retained<NSPopUpButton>,
    pub(super) update_routing: Retained<NSButton>,
    pub(super) unload_btn: Retained<NSButton>,
    pub(super) rollback_btn: Retained<NSButton>,
    pub(super) swap_btn: Retained<NSButton>,
    #[cfg(debug_assertions)]
    pub(super) card_frame: NSRect,
}

pub(super) fn rebuild_fleet_priority(
    fleet_scroll: &NSScrollView,
    fleet_doc: &Canvas,
    fleet_members: &[Value],
    fleet_rows: &mut Vec<FleetRowControls>,
    target: &AnyObject,
    mtm: MainThreadMarker,
) {
    clear_subviews(fleet_doc);
    fleet_rows.clear();

    let doc_w = (fleet_scroll.contentSize().width - 4.0).max(620.0);
    if fleet_members.is_empty() {
        show_empty_doc(
            fleet_doc,
            doc_w,
            44.0,
            rect(12.0, 14.0, doc_w - 24.0, 18.0),
            "No fleet alias priority members configured in Powergate.",
            11.5,
            mtm,
        );
        return;
    }

    let row_h = 36.0;
    let gap = 4.0;
    let mut y = 2.0;
    let total = fleet_members.len().min(MAX_FLEET_MEMBERS);
    let arrow_font = NSFont::systemFontOfSize_weight(10.5, unsafe { NSFontWeightSemibold });
    for (idx, member) in fleet_members.iter().take(total).enumerate() {
        let (rank_text, model_text, meta_text) = fleet_member_summary(member, idx);
        let _card = add_surface_card(
            fleet_doc,
            NeonStyle::Chrome,
            10.0,
            rect(2.0, y, doc_w - 4.0, row_h),
            mtm,
        );

        let rank_label = label(&rank_text, 11.0, true, mtm);
        tabular_digits(&rank_label, 11.0);
        let rank_color = if idx == 0 {
            link_color()
        } else {
            NSColor::secondaryLabelColor()
        };
        rank_label.setTextColor(Some(&rank_color));
        rank_label.setFrame(rect(12.0, y + 10.0, 52.0, 16.0));
        fleet_doc.addSubview(&rank_label);

        let up_btn = button("▲", None, FLEET_UP_BASE + idx as isize, target, mtm);
        let down_btn = button("▼", None, FLEET_DOWN_BASE + idx as isize, target, mtm);
        up_btn.setFont(Some(&arrow_font));
        down_btn.setFont(Some(&arrow_font));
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
        let meta_label = label(&meta_text, 11.0, false, mtm);
        meta_label.setAlignment(NSTextAlignment::Right);
        meta_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        meta_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        meta_label.setFrame(rect(meta_x, y + 10.0, meta_w, 16.0));
        if !meta_text.is_empty() {
            meta_label.setToolTip(Some(&string(&meta_text)));
        }
        fleet_doc.addSubview(&meta_label);

        let model_x = 68.0;
        let model_w = (meta_x - 8.0 - model_x).max(80.0);
        let model_label = label(&model_text, 12.0, true, mtm);
        model_label.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        model_label.setFrame(rect(model_x, y + 9.0, model_w, 18.0));
        model_label.setToolTip(Some(&string(&model_text)));
        fleet_doc.addSubview(&model_label);

        fleet_doc.addSubview(&up_btn);
        fleet_doc.addSubview(&down_btn);

        fleet_rows.push(FleetRowControls {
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
    let doc_h = y.max(fleet_scroll.contentSize().height);
    fleet_doc.setFrame(rect(0.0, 0.0, doc_w, doc_h));
}

pub(super) fn rebuild_channels(
    channels_scroll: &NSScrollView,
    channels_doc: &Canvas,
    inventory: &Value,
    channel_rows: &mut Vec<ChannelRow>,
    mtm: MainThreadMarker,
) {
    clear_subviews(channels_doc);
    channel_rows.clear();

    let channels = inventory["channels"]
        .as_array()
        .map(Vec::as_slice)
        .unwrap_or(&[]);
    let doc_w = (channels_scroll.contentSize().width - 4.0).max(620.0);
    if channels.is_empty() {
        show_empty_doc(
            channels_doc,
            doc_w,
            48.0,
            rect(12.0, 14.0, doc_w - 24.0, 20.0),
            "No channels reported by Powergate. Click Refresh to check again.",
            12.0,
            mtm,
        );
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
        let _card = add_surface_card(
            channels_doc,
            card_style,
            12.0,
            rect(2.0, y, doc_w - 4.0, card_h),
            mtm,
        );

        let title_y = if has_meta { y + 7.0 } else { y + 8.0 };
        let title = label(&title_line, 12.5, true, mtm);
        title.setFrame(rect(14.0, title_y, doc_w - 158.0, 18.0));
        title.setToolTip(Some(&string(&title_line)));
        channels_doc.addSubview(&title);

        let supports_thinking =
            ch["enable_thinking"].is_boolean() || matches!(capability, "text" | "vision");
        let (initial_thinking, thinking_box) = if supports_thinking {
            let checked = ch["enable_thinking"] == true;
            let box_ctrl = checkbox("Enable thinking", checked, mtm);
            box_ctrl.setFrame(rect(doc_w - 130.0, title_y - 1.0, 116.0, 20.0));
            description(&box_ctrl, &format!("Enable thinking on {name}"));
            channels_doc.addSubview(&box_ctrl);
            (Some(checked), Some(box_ctrl))
        } else {
            let cap_note = label("Non-reasoning", 11.0, false, mtm);
            cap_note.setAlignment(NSTextAlignment::Right);
            cap_note.setTextColor(Some(&NSColor::secondaryLabelColor()));
            cap_note.setFrame(rect(doc_w - 146.0, title_y + 1.0, 130.0, 16.0));
            channels_doc.addSubview(&cap_note);
            (None, None)
        };

        #[cfg_attr(not(debug_assertions), allow(unused_variables))]
        let meta_label = if let Some(badge_text) = meta_badge {
            let field = label(&badge_text, 11.0, false, mtm);
            field.setFont(Some(&NSFont::systemFontOfSize_weight(11.0, unsafe {
                NSFontWeightMedium
            })));
            field.setTextColor(Some(&link_color()));
            field.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            field.setFrame(rect(14.0, y + 27.0, doc_w - 196.0, 16.0));
            field.setToolTip(Some(&string(&badge_text)));
            channels_doc.addSubview(&field);
            Some(field)
        } else {
            None
        };

        let metrics = label(&metrics_line, 11.0, false, mtm);
        metrics.setTextColor(Some(&NSColor::secondaryLabelColor()));
        metrics.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        tabular_digits(&metrics, 11.0);
        if has_meta {
            metrics.setFrame(rect(14.0, y + 45.0, doc_w - 28.0, 15.0));
        } else {
            metrics.setFrame(rect(14.0, y + 30.0, doc_w - 196.0, 16.0));
        }
        metrics.setToolTip(Some(&string(&metrics_line)));
        channels_doc.addSubview(&metrics);

        let origin_y = if has_meta { y + 27.0 } else { y + 30.0 };
        let origin = label(origin_badge, 11.0, true, mtm);
        origin.setAlignment(NSTextAlignment::Right);
        let origin_color = if ch["circuit_open"] == true {
            status_error_color()
        } else if ch["local_worker_service"]
            .as_str()
            .is_some_and(|s| !s.is_empty())
        {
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
        channels_doc.addSubview(&origin);

        channel_rows.push(ChannelRow {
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
    let doc_h = y.max(channels_scroll.contentSize().height);
    channels_doc.setFrame(rect(0.0, 0.0, doc_w, doc_h));
}

pub(super) fn rebuild_candidates(
    candidates_scroll: &NSScrollView,
    candidates_doc: &Canvas,
    inventory: &Value,
    profile: &str,
    candidate_checks: &mut Vec<CandidateCheckbox>,
    mtm: MainThreadMarker,
) {
    let prev_checked: BTreeSet<String> = candidate_checks
        .iter()
        .filter(|c| c.button.state() == NSControlStateValueOn)
        .map(|c| c.route.clone())
        .collect();
    let had_previous = !candidate_checks.is_empty();

    clear_subviews(candidates_doc);
    candidate_checks.clear();

    let candidates = candidate_routes_for_profile(inventory, profile);
    let doc_w = (candidates_scroll.contentSize().width - 4.0).max(620.0);

    if candidates.is_empty() {
        show_empty_doc(
            candidates_doc,
            doc_w,
            36.0,
            rect(4.0, 8.0, doc_w - 8.0, 18.0),
            "No candidate routes available for this profile.",
            11.5,
            mtm,
        );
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
        let btn = checkbox(&title, checked, mtm);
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
        candidates_doc.addSubview(&btn);

        if let Some(meta) = meta_line {
            let sub = label(&meta, 10.5, false, mtm);
            sub.setTextColor(Some(&NSColor::secondaryLabelColor()));
            sub.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            sub.setFrame(rect(x + 18.0, y + 20.0, (col_w - 20.0).max(40.0), 15.0));
            sub.setToolTip(Some(&string(&meta)));
            candidates_doc.addSubview(&sub);
        }

        candidate_checks.push(CandidateCheckbox {
            route: cand.route.clone(),
            button: btn,
        });
    }

    let rows = candidates.len().div_ceil(2);
    let total_h =
        (rows as f64 * (row_h + row_gap) + 4.0).max(candidates_scroll.contentSize().height);
    candidates_doc.setFrame(rect(0.0, 0.0, doc_w, total_h));
}

pub(super) fn rebuild_workers(
    workers_scroll: &NSScrollView,
    workers_doc: &Canvas,
    inventory: &Value,
    worker_cards: &mut Vec<WorkerCardControls>,
    target: &AnyObject,
    mtm: MainThreadMarker,
) {
    clear_subviews(workers_doc);
    worker_cards.clear();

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
        let card = NeonSurface::new(NeonStyle::Chrome, 16.0, mtm);
        card.setFrame(rect(0.0, 0.0, card_w, 72.0));
        workers_doc.addSubview(&card);
        show_empty_doc(
            workers_doc,
            CONTENT_W,
            88.0,
            rect(16.0, 26.0, card_w - 32.0, 20.0),
            "No local Mac workers reported on this host.",
            12.5,
            mtm,
        );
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
        let rollback_available =
            worker["rollback_available"] == true || rollback_map[&service] == true;

        let style = if !installed {
            NeonStyle::Refusal
        } else {
            NeonStyle::AssistantBubble
        };
        let card_frame = rect(0.0, y, card_w, card_h);
        let _card = add_surface_card(workers_doc, style, 16.0, card_frame, mtm);

        let header_text = if port > 0 {
            format!("{display_name}  ·  :{port}  ·  {kind}")
        } else {
            format!("{display_name}  ·  {kind}")
        };
        let header = label(&header_text, 13.0, true, mtm);
        header.setFrame(rect(16.0, y + 12.0, card_w - 196.0, 19.0));
        workers_doc.addSubview(&header);

        let (badge_text, badge_color) = if !installed {
            ("✕ Not installed", status_error_color())
        } else if running {
            ("● Running (Warm)", status_ok_color())
        } else {
            ("○ Standby (Sleeping)", NSColor::secondaryLabelColor())
        };
        let badge = label(badge_text, 11.5, true, mtm);
        badge.setAlignment(NSTextAlignment::Right);
        badge.setTextColor(Some(&badge_color));
        badge.setFrame(rect(card_w - 176.0, y + 12.0, 160.0, 18.0));
        workers_doc.addSubview(&badge);

        let kv_label = max_kv
            .filter(|v| *v > 0)
            .map(|v| format!("{v}"))
            .unwrap_or_else(|| "auto".into());
        let active_line =
            format!("Active pack: {active_pack}  ·  Alias: {active_alias}  ·  KV: {kv_label}");
        let active = label(&active_line, 11.5, false, mtm);
        active.setTextColor(Some(&NSColor::secondaryLabelColor()));
        active.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        tabular_digits(&active, 11.5);
        active.setFrame(rect(16.0, y + 35.0, card_w - 32.0, 16.0));
        active.setToolTip(Some(&string(&active_line)));
        workers_doc.addSubview(&active);

        let pack_lbl = label("Pack", 12.0, true, mtm);
        pack_lbl.setFrame(rect(16.0, y + 64.0, 38.0, 17.0));
        workers_doc.addSubview(&pack_lbl);

        let packs = verified_packs_for_kind(inventory, kind);
        let pack_popup = NSPopUpButton::new(mtm);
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
                let item = NSMenuItem::new(mtm);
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
        description(
            &pack_popup,
            &format!("Verified local pack for {display_name}"),
        );
        workers_doc.addSubview(&pack_popup);

        let kv_lbl = label("KV", 12.0, true, mtm);
        kv_lbl.setFrame(rect(482.0, y + 64.0, 24.0, 17.0));
        workers_doc.addSubview(&kv_lbl);

        let kv_popup = NSPopUpButton::new(mtm);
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
        workers_doc.addSubview(&kv_popup);

        let row_y = y + 98.0;
        let unload_btn = button(
            "Unload if Idle",
            Some("stop.circle"),
            WORKER_UNLOAD_BASE + idx as isize,
            target,
            mtm,
        );
        let rollback_btn = button(
            "Rollback Pack",
            Some("arrow.uturn.backward"),
            WORKER_ROLLBACK_BASE + idx as isize,
            target,
            mtm,
        );
        let swap_btn = button(
            "Swap Pack…",
            Some("arrow.triangle.2.circlepath"),
            WORKER_SWAP_BASE + idx as isize,
            target,
            mtm,
        );

        let mut row = ControlRow::new(16.0, card_w - 16.0, row_y);
        row.leading(&unload_btn);
        row.leading(&rollback_btn);
        row.trailing(&swap_btn);
        let rem = row.remaining();
        let update_routing = checkbox("Update gate routing", true, mtm);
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

        workers_doc.addSubview(&unload_btn);
        workers_doc.addSubview(&rollback_btn);
        workers_doc.addSubview(&update_routing);
        workers_doc.addSubview(&swap_btn);

        worker_cards.push(WorkerCardControls {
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
    let doc_h = y.max(workers_scroll.contentSize().height);
    workers_doc.setFrame(rect(0.0, 0.0, CONTENT_W, doc_h));
}
