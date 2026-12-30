//! Minimalist Studio Glossy native macOS Memory & Context Capsule inspector.
//!
//! Powered exclusively by `fluxibri-sessiond` RPCs (`memory.facts.list`,
//! `memory.facts.pin`, `memory.forget`, `memory.undo`, `memory.inspect`).
//! Zero hardcoded model or host names; all colors derive from `crate::theme`
//! and `crate::views`.

use objc2::rc::Retained;
use objc2::runtime::{AnyObject, ProtocolObject};
use objc2::{MainThreadMarker, MainThreadOnly, Message};
use objc2_app_kit::*;
use objc2_foundation::{NSNotification, NSSize};
use serde_json::{Value, json};
use std::path::PathBuf;
use std::time::Duration;

use crate::system_overview::add_window_title;
use crate::views::{
    CONTROL_HEIGHT, Canvas, ControlRow, GAP, NeonStyle, NeonSurface, NeonTabBar,
    SurfaceHitButton, TITLEBAR_INSET, button, description, label, link_color, rect,
    set_ghost_button, show_window, status_error_color, status_ok_color, string,
    style_neon_window, tabular_digits, window_origin, workspace_window,
};
use crate::{Delegate, Incoming, post, session};

pub const SCOPE_SWITCH: isize = 91;
pub const REFRESH: isize = 92;
pub const UNDO: isize = 93;
pub const SEARCH_CLEAR: isize = 94;
pub const COPY_REV: isize = 95;

const MAX_ROWS: usize = 200;
const ROW_SELECT_BASE: isize = 3000;
const ROW_PIN_BASE: isize = 3200;
const ROW_FORGET_BASE: isize = 3400;

const WIDTH: f64 = 640.0;
const HEIGHT: f64 = 620.0;
const MARGIN: f64 = 20.0;
const CONTENT_W: f64 = WIDTH - 2.0 * MARGIN;
const ROW_HEIGHT: f64 = 66.0;
const ROW_GAP: f64 = 8.0;

pub fn handles_action(tag: isize) -> bool {
    (SCOPE_SWITCH..=COPY_REV).contains(&tag)
        || (ROW_SELECT_BASE..ROW_SELECT_BASE + MAX_ROWS as isize).contains(&tag)
        || (ROW_PIN_BASE..ROW_PIN_BASE + MAX_ROWS as isize).contains(&tag)
        || (ROW_FORGET_BASE..ROW_FORGET_BASE + MAX_ROWS as isize).contains(&tag)
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum ScopeFilter {
    All,
    Household,
    Private,
}

impl ScopeFilter {
    fn from_segment(index: isize) -> Self {
        match index {
            1 => Self::Household,
            2 => Self::Private,
            _ => Self::All,
        }
    }

    fn list_args(self) -> (Option<&'static str>, bool) {
        match self {
            Self::All => (None, true),
            Self::Household => (Some("household"), false),
            Self::Private => (Some("private"), true),
        }
    }

    fn inspect_args(self) -> (&'static str, bool) {
        match self {
            Self::All => ("household", true),
            Self::Household => ("household", false),
            Self::Private => ("private", true),
        }
    }
}

#[derive(Clone, Debug, PartialEq)]
struct FactEntry {
    fact_id: String,
    scope: String,
    category: String,
    text: String,
    source_kind: String,
    trust: String,
    source_ref: String,
    pinned_carrier: bool,
}

impl FactEntry {
    fn from_value(value: &Value) -> Option<Self> {
        let fact_id = value["fact_id"].as_str()?.trim();
        let text = value["text"].as_str()?.trim();
        if fact_id.is_empty() || text.is_empty() {
            return None;
        }
        Some(Self {
            fact_id: fact_id.to_owned(),
            scope: value["scope"].as_str().unwrap_or("household").to_owned(),
            category: value["category"].as_str().unwrap_or("fact").to_owned(),
            text: text.to_owned(),
            source_kind: value["source_kind"]
                .as_str()
                .unwrap_or("observed")
                .to_owned(),
            trust: value["trust"].as_str().unwrap_or("unverified").to_owned(),
            source_ref: value["source_ref"].as_str().unwrap_or("").to_owned(),
            pinned_carrier: value["pinned_carrier"] == true,
        })
    }

    fn matches_query(&self, query: &str) -> bool {
        let needle = query.trim().to_lowercase();
        if needle.is_empty() {
            return true;
        }
        needle.split_whitespace().all(|token| {
            self.text.to_lowercase().contains(token)
                || self.scope.to_lowercase().contains(token)
                || self.category.to_lowercase().contains(token)
                || self.source_kind.to_lowercase().contains(token)
                || self.fact_id.to_lowercase().contains(token)
                || self.source_ref.to_lowercase().contains(token)
        })
    }
}

fn source_kind_label(kind: &str) -> &'static str {
    match kind {
        "user_correction" => "Correction",
        "user_explicit" => "Explicit",
        "observed" => "Observed",
        "inferred" => "Inferred",
        _ => "Saved",
    }
}

fn scope_label(scope: &str) -> String {
    match scope {
        "household" => "Household".into(),
        "private" => "Private".into(),
        other if other.starts_with("project:") => {
            format!("Project {}", &other["project:".len()..])
        }
        other => other.to_owned(),
    }
}

fn short_rev(rev: &str) -> &str {
    let trimmed = rev.trim();
    if trimmed.len() > 12 {
        &trimmed[..12]
    } else {
        trimmed
    }
}

fn format_summary_meta(rev: &str, health: &Value, visible_count: usize, total_count: usize) -> String {
    let live = health["facts_live"].as_u64().unwrap_or(total_count as u64);
    let pinned = health["facts_pinned"].as_u64().unwrap_or(0);
    let mode = match health["degraded_mode"].as_str().unwrap_or("fts5_only") {
        "hybrid_fts5_vec" => "Hybrid FTS5+Vec",
        _ => "Hybrid FTS5",
    };
    let rev_part = if rev.is_empty() {
        "rev —".to_owned()
    } else {
        format!("rev {}", short_rev(rev))
    };
    if visible_count != total_count {
        format!("{visible_count}/{total_count} shown · {live} live · {pinned} pinned · {mode} · {rev_part}")
    } else {
        format!("{live} live · {pinned} pinned · {mode} · {rev_part}")
    }
}

fn format_fact_meta(fact: &FactEntry) -> String {
    let mut parts = vec![
        scope_label(&fact.scope),
        source_kind_label(&fact.source_kind).to_owned(),
        fact.category.clone(),
    ];
    if fact.pinned_carrier {
        parts.push("Pinned".into());
    }
    parts.join(" · ")
}

fn format_inspect_detail(inspect: &Value) -> (String, String) {
    if let Some(fact) = inspect.get("fact").filter(|v| v.is_object()) {
        let fid = fact["fact_id"].as_str().unwrap_or("—");
        let sha_ok = inspect["quote_sha256_valid"] == true;
        let id_ok = inspect["fact_id_valid"] == true;
        let lineage_len = inspect["lineage"].as_array().map_or(1, Vec::len);
        let verification = if sha_ok && id_ok {
            "SHA-256 verified"
        } else {
            "Provenance check warning"
        };
        let title = format!("Provenance · {fid} · {verification}");
        let source_ref = fact["source_ref"].as_str().unwrap_or("");
        let quote = inspect["evidence_span"]["quote"]
            .as_str()
            .or_else(|| fact["text"].as_str())
            .unwrap_or("");
        let source_part = if source_ref.is_empty() {
            "direct".to_owned()
        } else {
            source_ref.to_owned()
        };
        let body = format!(
            "Source: {source_part} · Lineage: {lineage_len} record(s) · Trust: {}\nQuote: \"{quote}\"",
            fact["trust"].as_str().unwrap_or("unverified"),
        );
        return (title, body);
    }
    let health = &inspect["index_health"];
    if health.is_object() {
        let live = health["facts_live"].as_u64().unwrap_or(0);
        let retired = health["facts_retired"].as_u64().unwrap_or(0);
        let pinned = health["facts_pinned"].as_u64().unwrap_or(0);
        let events = health["events_total"].as_u64().unwrap_or(0);
        let snaps = health["snapshots_count"].as_u64().unwrap_or(0);
        let fts_ok = if health["fts_consistent"] == true {
            "FTS5 consistent"
        } else {
            "FTS5 check pending"
        };
        let title = format!("Capsule Health · {fts_ok}");
        let body = format!(
            "{live} live facts ({pinned} pinned in Carrier, {retired} retired) · {events} audit events · {snaps} dream snapshot(s).\nSelect any fact above to inspect its SHA-256 provenance and supersession lineage."
        );
        return (title, body);
    }
    (
        "Capsule Provenance".into(),
        "Select a fact above to inspect its SHA-256 evidence span and lineage.".into(),
    )
}

struct RowControls {
    #[cfg(debug_assertions)]
    pin_btn: Retained<NSButton>,
    #[cfg(debug_assertions)]
    forget_btn: Retained<NSButton>,
    #[cfg(debug_assertions)]
    text_label: Retained<NSTextField>,
    #[cfg(debug_assertions)]
    meta_label: Retained<NSTextField>,
}

pub struct Window {
    pub window: Retained<NSWindow>,
    mtm: MainThreadMarker,
    target: Retained<AnyObject>,

    // Summary header
    summary_card: Retained<NeonSurface>,
    summary_title: Retained<NSTextField>,
    summary_meta: Retained<NSTextField>,
    summary_badge: Retained<NSTextField>,

    // Toolbar
    scope_tabs: Retained<NeonTabBar>,
    search_surface: Retained<NeonSurface>,
    search_field: Retained<NSTextField>,
    search_clear: Retained<NSButton>,

    // Facts list
    facts_scroll: Retained<NSScrollView>,
    facts_doc: Retained<Canvas>,
    empty_label: Retained<NSTextField>,
    row_controls: Vec<RowControls>,

    // Provenance / health strip
    detail_title: Retained<NSTextField>,
    detail_body: Retained<NSTextField>,

    // Footer
    refresh_btn: Retained<NSButton>,
    undo_btn: Retained<NSButton>,
    copy_rev_btn: Retained<NSButton>,
    feedback_label: Retained<NSTextField>,

    // State
    scope_filter: ScopeFilter,
    search_query: String,
    capsule_rev: String,
    index_health: Value,
    facts: Vec<FactEntry>,
    filtered_indices: Vec<usize>,
    selected_fact_id: Option<String>,
    busy: bool,
}

impl Window {
    pub fn new(workspace: &NSWindow, delegate: &Delegate, mtm: MainThreadMarker) -> Self {
        let target: &AnyObject = delegate.as_ref();
        let window = workspace_window("Memory & Context Capsule", WIDTH, HEIGHT, false, mtm);
        style_neon_window(&window);
        if let Some(screen) = workspace.screen() {
            let visible = screen.visibleFrame();
            let origin = window_origin(workspace.frame(), window.frame().size, visible);
            window.setFrameOrigin(origin);
        }

        let root = Canvas::new_backdrop(rect(0.0, 0.0, WIDTH, HEIGHT), mtm);
        add_window_title(&root, "Memory & Context Capsule", WIDTH, mtm);

        // 1. Capsule Summary Card
        let top = TITLEBAR_INSET + 6.0;
        let summary_h = 64.0;
        let summary_card = NeonSurface::new(NeonStyle::Solar, 16.0, mtm);
        summary_card.setFrame(rect(MARGIN, top, CONTENT_W, summary_h));
        summary_card.enable_hover();
        root.addSubview(&summary_card);

        let summary_title = label("Shared Context Capsule", 14.0, true, mtm);
        summary_title.setFrame(rect(MARGIN + 14.0, top + 11.0, CONTENT_W - 140.0, 20.0));
        summary_title.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        root.addSubview(&summary_title);

        let summary_meta = label("Connecting to session service…", 11.0, false, mtm);
        summary_meta.setFrame(rect(MARGIN + 14.0, top + 34.0, CONTENT_W - 140.0, 18.0));
        summary_meta.setTextColor(Some(&NSColor::secondaryLabelColor()));
        summary_meta.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        tabular_digits(&summary_meta, 11.0);
        description(&summary_meta, "Context Capsule summary");
        root.addSubview(&summary_meta);

        let summary_badge = label("Loading…", 11.5, true, mtm);
        summary_badge.setAlignment(NSTextAlignment::Right);
        summary_badge.setFrame(rect(MARGIN + CONTENT_W - 118.0, top + 22.0, 104.0, 18.0));
        summary_badge.setTextColor(Some(&NSColor::secondaryLabelColor()));
        summary_badge.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        tabular_digits(&summary_badge, 11.5);
        root.addSubview(&summary_badge);

        // 2. Scope Filter + Search Toolbar
        let toolbar_y = top + summary_h + 12.0;
        let toolbar_h = 30.0;
        let scope_w = 260.0;
        let scope_tabs = NeonTabBar::new(
            &["All", "Household", "Private"],
            SCOPE_SWITCH,
            target,
            mtm,
        );
        scope_tabs.setFrame(rect(MARGIN, toolbar_y, scope_w, toolbar_h));
        root.addSubview(&scope_tabs);

        let search_x = MARGIN + scope_w + GAP;
        let search_w = CONTENT_W - scope_w - GAP;
        let search_surface = NeonSurface::new(NeonStyle::Chrome, 12.0, mtm);
        search_surface.setFrame(rect(search_x, toolbar_y, search_w, toolbar_h));
        search_surface.enable_hover();
        root.addSubview(&search_surface);

        let search_icon = NSImageView::new(mtm);
        search_icon.setImageScaling(NSImageScaling::ScaleProportionallyDown);
        if let Some(icon) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string("magnifyingglass"),
            Some(&string("Filter facts")),
        ) {
            let cfg = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                12.0,
                unsafe { NSFontWeightMedium },
                NSImageSymbolScale::Small,
            );
            let styled = icon.imageWithSymbolConfiguration(&cfg).unwrap_or(icon);
            search_icon.setImage(Some(&styled));
        }
        search_icon.setContentTintColor(Some(&NSColor::secondaryLabelColor()));
        search_icon.setFrame(rect(search_x + 10.0, toolbar_y + 8.0, 14.0, 14.0));
        root.addSubview(&search_icon);

        let search_clear = button("", Some("xmark.circle.fill"), SEARCH_CLEAR, target, mtm);
        set_ghost_button(&search_clear, true);
        search_clear.setFrame(rect(search_x + search_w - 26.0, toolbar_y + 3.0, 24.0, 24.0));
        search_clear.setHidden(true);
        description(&search_clear, "Clear search filter");
        search_clear.setToolTip(Some(&string("Clear filter")));
        root.addSubview(&search_clear);

        let search_field = NSTextField::new(mtm);
        search_field.setEditable(true);
        search_field.setSelectable(true);
        search_field.setBezeled(false);
        search_field.setBordered(false);
        search_field.setDrawsBackground(false);
        search_field.setFocusRingType(NSFocusRingType::None);
        search_field.setFont(Some(&NSFont::systemFontOfSize(12.5)));
        search_field.setUsesSingleLineMode(true);
        search_field.setPlaceholderString(Some(&string("Filter facts by text, scope, or ID…")));
        search_field.setFrame(rect(search_x + 30.0, toolbar_y + 6.0, search_w - 60.0, 18.0));
        description(&search_field, "Filter stored facts");
        unsafe {
            search_field.setDelegate(Some(ProtocolObject::from_ref(delegate)));
        }
        root.addSubview(&search_field);

        // 3. Scrollable Facts List Card
        let list_y = toolbar_y + toolbar_h + 12.0;
        let list_h = 310.0;
        let list_card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        list_card.setFrame(rect(MARGIN, list_y, CONTENT_W, list_h));
        root.addSubview(&list_card);

        let scroll_frame = rect(MARGIN + 8.0, list_y + 8.0, CONTENT_W - 16.0, list_h - 16.0);
        let facts_scroll = NSScrollView::initWithFrame(NSScrollView::alloc(mtm), scroll_frame);
        facts_scroll.setDrawsBackground(false);
        facts_scroll.setBorderType(NSBorderType::NoBorder);
        facts_scroll.setHasVerticalScroller(true);
        facts_scroll.setHasHorizontalScroller(false);
        facts_scroll.setAutohidesScrollers(true);
        let facts_doc = Canvas::new(
            rect(0.0, 0.0, scroll_frame.size.width, scroll_frame.size.height),
            mtm,
        );
        facts_scroll.setDocumentView(Some(&facts_doc));
        description(&facts_scroll, "Stored memory facts");
        root.addSubview(&facts_scroll);

        let empty_label = label("No saved facts in this view.", 12.5, false, mtm);
        empty_label.setAlignment(NSTextAlignment::Center);
        empty_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        empty_label.setFrame(rect(MARGIN + 24.0, list_y + list_h / 2.0 - 10.0, CONTENT_W - 48.0, 20.0));
        root.addSubview(&empty_label);

        // 4. Provenance & Index Health Strip
        let detail_y = list_y + list_h + 12.0;
        let detail_h = 80.0;
        let detail_card = NeonSurface::new(NeonStyle::Chrome, 14.0, mtm);
        detail_card.setFrame(rect(MARGIN, detail_y, CONTENT_W, detail_h));
        detail_card.enable_hover();
        root.addSubview(&detail_card);

        let detail_title = label("Capsule Provenance", 12.0, true, mtm);
        detail_title.setFrame(rect(MARGIN + 14.0, detail_y + 10.0, CONTENT_W - 28.0, 18.0));
        detail_title.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        root.addSubview(&detail_title);

        let detail_body = label(
            "Select a fact above to inspect its SHA-256 evidence span and supersession lineage.",
            11.0,
            false,
            mtm,
        );
        detail_body.setFrame(rect(MARGIN + 14.0, detail_y + 31.0, CONTENT_W - 28.0, 38.0));
        detail_body.setTextColor(Some(&NSColor::secondaryLabelColor()));
        detail_body.setLineBreakMode(NSLineBreakMode::ByWordWrapping);
        tabular_digits(&detail_body, 11.0);
        description(&detail_body, "Fact provenance and capsule health");
        root.addSubview(&detail_body);

        // 5. Footer ControlRow
        let footer_y = HEIGHT - MARGIN - CONTROL_HEIGHT;
        let refresh_btn = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
        let undo_btn = button("Undo", Some("arrow.uturn.backward"), UNDO, target, mtm);
        undo_btn.setToolTip(Some(&string("Undo the latest reversible memory change")));
        let copy_rev_btn = button("Copy rev", Some("doc.on.doc"), COPY_REV, target, mtm);
        copy_rev_btn.setToolTip(Some(&string("Copy full capsule revision SHA-256")));
        let mut footer = ControlRow::new(MARGIN, WIDTH - MARGIN, footer_y);
        footer.leading(&refresh_btn);
        footer.leading(&undo_btn);
        footer.trailing(&copy_rev_btn);

        let feedback_left = undo_btn.frame().max().x + GAP;
        let feedback_w = (copy_rev_btn.frame().min().x - GAP - feedback_left).max(0.0);
        let feedback_label = label("", 11.0, false, mtm);
        feedback_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        feedback_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        feedback_label.setFrame(rect(feedback_left, footer_y + 6.0, feedback_w, 16.0));
        root.addSubview(&feedback_label);
        root.addSubview(&refresh_btn);
        root.addSubview(&undo_btn);
        root.addSubview(&copy_rev_btn);

        window.setContentView(Some(&root));
        let retained_target: Retained<AnyObject> = target.retain();
        Self {
            window,
            mtm,
            target: retained_target,
            summary_card,
            summary_title,
            summary_meta,
            summary_badge,
            scope_tabs,
            search_surface,
            search_field,
            search_clear,
            facts_scroll,
            facts_doc,
            empty_label,
            row_controls: Vec::new(),
            detail_title,
            detail_body,
            refresh_btn,
            undo_btn,
            copy_rev_btn,
            feedback_label,
            scope_filter: ScopeFilter::All,
            search_query: String::new(),
            capsule_rev: String::new(),
            index_health: Value::Null,
            facts: Vec::new(),
            filtered_indices: Vec::new(),
            selected_fact_id: None,
            busy: false,
        }
    }

    pub fn show(&self, mtm: MainThreadMarker) {
        show_window(&self.window, mtm);
    }

    pub fn is_search_notification(&self, note: &NSNotification) -> bool {
        note.object().is_some_and(|obj| {
            std::ptr::eq(
                Retained::as_ptr(&obj).cast::<AnyObject>(),
                Retained::as_ptr(&self.search_field).cast::<AnyObject>(),
            )
        })
    }

    pub fn set_search_focused(&self, focused: bool) {
        self.search_surface.set_focused(focused);
    }

    pub fn on_search_changed(&mut self) {
        let next = self
            .search_field
            .currentEditor()
            .map_or_else(
                || self.search_field.stringValue().to_string(),
                |editor| editor.string().to_string(),
            );
        if self.search_query != next {
            self.search_query = next;
            self.search_clear.setHidden(self.search_query.is_empty());
            self.rebuild_rows();
            self.refresh_summary_meta();
        }
    }

    pub fn load(&mut self, socket: PathBuf) {
        if self.busy {
            return;
        }
        self.set_busy(true, "Loading memory capsule…");
        let (list_scope, list_private) = self.scope_filter.list_args();
        let (inspect_scope, inspect_private) = self.scope_filter.inspect_args();
        std::thread::spawn(move || {
            let timeout = Some(Duration::from_secs(5));
            let res = fluxibri_control::memory_facts_list(
                &socket,
                list_scope,
                list_private,
                false,
                MAX_ROWS,
                timeout,
            )
            .map(|list_val| {
                let inspect_val = fluxibri_control::memory_inspect(
                    &socket,
                    None,
                    inspect_scope,
                    inspect_private,
                    timeout,
                )
                .unwrap_or(Value::Null);
                json!({ "list": list_val, "inspect": inspect_val })
            })
            .map_err(|error| error.to_string());
            post(Incoming::MemoryLoaded(res));
        });
    }

    pub fn action(&mut self, tag: isize, socket: PathBuf) {
        if tag == SCOPE_SWITCH {
            self.scope_filter = ScopeFilter::from_segment(self.scope_tabs.selectedSegment());
            self.selected_fact_id = None;
            self.load(socket);
            return;
        }
        if tag == SEARCH_CLEAR {
            self.search_field.setStringValue(&string(""));
            self.search_query.clear();
            self.search_clear.setHidden(true);
            self.rebuild_rows();
            self.refresh_summary_meta();
            return;
        }
        if tag == REFRESH {
            self.load(socket);
            return;
        }
        if tag == COPY_REV {
            if self.capsule_rev.is_empty() {
                self.feedback_label.setStringValue(&string("No capsule revision yet."));
                return;
            }
            let board = NSPasteboard::generalPasteboard();
            board.clearContents();
            let copied = board.setString_forType(&string(&self.capsule_rev), unsafe {
                NSPasteboardTypeString
            });
            self.feedback_label.setStringValue(&string(if copied {
                "Copied capsule revision."
            } else {
                "Clipboard unavailable."
            }));
            return;
        }
        if self.busy {
            return;
        }
        if tag == UNDO {
            self.set_busy(true, "Undoing latest change…");
            std::thread::spawn(move || {
                let res = fluxibri_control::memory_undo(
                    &socket,
                    None,
                    Some(Duration::from_secs(5)),
                )
                .map_err(|error| error.to_string());
                post(Incoming::MemoryMutated("Undid last change".into(), res));
            });
            return;
        }
        if (ROW_SELECT_BASE..ROW_SELECT_BASE + MAX_ROWS as isize).contains(&tag) {
            let row_idx = (tag - ROW_SELECT_BASE) as usize;
            if let Some(&fact_idx) = self.filtered_indices.get(row_idx)
                && let Some(entry) = self.facts.get(fact_idx)
            {
                let fid = entry.fact_id.clone();
                self.selected_fact_id = Some(fid.clone());
                self.rebuild_rows();
                let (inspect_scope, inspect_private) = self.scope_filter.inspect_args();
                self.feedback_label.setStringValue(&string("Inspecting provenance…"));
                std::thread::spawn(move || {
                    let res = fluxibri_control::memory_inspect(
                        &socket,
                        Some(&fid),
                        inspect_scope,
                        inspect_private,
                        Some(Duration::from_secs(5)),
                    )
                    .map_err(|error| error.to_string());
                    post(Incoming::MemoryInspected(res));
                });
            }
            return;
        }
        if (ROW_PIN_BASE..ROW_PIN_BASE + MAX_ROWS as isize).contains(&tag) {
            let row_idx = (tag - ROW_PIN_BASE) as usize;
            if let Some(&fact_idx) = self.filtered_indices.get(row_idx)
                && let Some(entry) = self.facts.get(fact_idx)
            {
                let fid = entry.fact_id.clone();
                let next_pin = !entry.pinned_carrier;
                let action_label = if next_pin { "Pinned fact" } else { "Unpinned fact" };
                self.set_busy(true, if next_pin { "Pinning fact…" } else { "Unpinning fact…" });
                std::thread::spawn(move || {
                    let res = fluxibri_control::memory_facts_pin(
                        &socket,
                        &fid,
                        next_pin,
                        Some(Duration::from_secs(5)),
                    )
                    .map_err(|error| error.to_string());
                    post(Incoming::MemoryMutated(action_label.into(), res));
                });
            }
            return;
        }
        if (ROW_FORGET_BASE..ROW_FORGET_BASE + MAX_ROWS as isize).contains(&tag) {
            let row_idx = (tag - ROW_FORGET_BASE) as usize;
            if let Some(&fact_idx) = self.filtered_indices.get(row_idx)
                && let Some(entry) = self.facts.get(fact_idx)
            {
                let fid = entry.fact_id.clone();
                self.set_busy(true, "Forgetting fact…");
                std::thread::spawn(move || {
                    let res = fluxibri_control::memory_forget(
                        &socket,
                        &fid,
                        "inspector",
                        false,
                        Some(Duration::from_secs(5)),
                    )
                    .map_err(|error| error.to_string());
                    post(Incoming::MemoryMutated("Forgot fact (undoable)".into(), res));
                });
            }
        }
    }

    pub fn finish_load(&mut self, result: session::Result<Value>) {
        self.set_busy(false, "");
        match result {
            Ok(bundle) => {
                let list = &bundle["list"];
                let inspect = &bundle["inspect"];
                self.capsule_rev = list["capsule_rev"]
                    .as_str()
                    .or_else(|| inspect["capsule_rev"].as_str())
                    .unwrap_or("")
                    .to_owned();
                self.index_health = inspect["index_health"].clone();
                self.facts = list["facts"]
                    .as_array()
                    .map(|arr| arr.iter().filter_map(FactEntry::from_value).collect())
                    .unwrap_or_default();
                if let Some(sel) = &self.selected_fact_id
                    && !self.facts.iter().any(|f| &f.fact_id == sel)
                {
                    self.selected_fact_id = None;
                }
                self.summary_card.set_style(NeonStyle::Solar);
                self.summary_title.setStringValue(&string("Shared Context Capsule"));
                self.summary_badge.setStringValue(&string("Verified"));
                self.summary_badge.setTextColor(Some(&status_ok_color()));
                self.copy_rev_btn.setEnabled(!self.capsule_rev.is_empty());
                self.undo_btn.setEnabled(
                    self.index_health["events_total"].as_u64().unwrap_or(1) > 0,
                );
                self.rebuild_rows();
                self.refresh_summary_meta();
                if self.selected_fact_id.is_none() {
                    let (title, body) = format_inspect_detail(inspect);
                    self.detail_title.setStringValue(&string(&title));
                    self.detail_body.setStringValue(&string(&body));
                    self.detail_body.setToolTip(Some(&string(&body)));
                }
                self.feedback_label
                    .setStringValue(&string("Synced with session service"));
            }
            Err(error) => {
                self.summary_card.set_style(NeonStyle::Refusal);
                self.summary_title
                    .setStringValue(&string("Memory inspector unavailable"));
                self.summary_meta.setStringValue(&string(&error));
                self.summary_badge.setStringValue(&string("Offline"));
                self.summary_badge.setTextColor(Some(&status_error_color()));
                self.facts.clear();
                self.filtered_indices.clear();
                self.rebuild_rows();
                self.copy_rev_btn.setEnabled(false);
                self.undo_btn.setEnabled(false);
                self.feedback_label.setStringValue(&string(""));
            }
        }
    }

    pub fn finish_inspect(&mut self, result: session::Result<Value>) {
        match result {
            Ok(inspect) => {
                let (title, body) = format_inspect_detail(&inspect);
                self.detail_title.setStringValue(&string(&title));
                self.detail_body.setStringValue(&string(&body));
                self.detail_body.setToolTip(Some(&string(&body)));
                self.feedback_label
                    .setStringValue(&string("Provenance verified"));
            }
            Err(error) => {
                self.detail_title.setStringValue(&string("Inspection failed"));
                self.detail_body.setStringValue(&string(&error));
                self.feedback_label.setStringValue(&string(""));
            }
        }
    }

    pub fn finish_mutation(&mut self, action_label: String, result: session::Result<Value>, socket: PathBuf) {
        self.set_busy(false, "");
        match result {
            Ok(payload) => {
                if let Some(rev) = payload["capsule_rev"].as_str() {
                    self.capsule_rev = rev.to_owned();
                    self.feedback_label.setStringValue(&string(&format!(
                        "{action_label} · rev {}",
                        short_rev(rev)
                    )));
                } else {
                    self.feedback_label.setStringValue(&string(&action_label));
                }
                self.load(socket);
            }
            Err(error) => {
                self.feedback_label.setStringValue(&string(&error));
            }
        }
    }

    fn set_busy(&mut self, busy: bool, status: &str) {
        self.busy = busy;
        self.refresh_btn.setEnabled(!busy);
        self.undo_btn.setEnabled(!busy);
        if !status.is_empty() {
            self.feedback_label.setStringValue(&string(status));
        }
    }

    fn refresh_summary_meta(&self) {
        let meta = format_summary_meta(
            &self.capsule_rev,
            &self.index_health,
            self.filtered_indices.len(),
            self.facts.len(),
        );
        self.summary_meta.setStringValue(&string(&meta));
        if !self.capsule_rev.is_empty() {
            self.summary_meta
                .setToolTip(Some(&string(&format!("capsule_rev: {}", self.capsule_rev))));
        }
    }

    fn rebuild_rows(&mut self) {
        let existing = self.facts_doc.subviews();
        for view in existing.iter() {
            view.removeFromSuperview();
        }
        self.row_controls.clear();

        self.filtered_indices = self
            .facts
            .iter()
            .enumerate()
            .filter(|(_, entry)| entry.matches_query(&self.search_query))
            .map(|(idx, _)| idx)
            .take(MAX_ROWS)
            .collect();

        let viewport = self.facts_scroll.contentSize();
        let row_w = (viewport.width - 4.0).max(200.0);
        if self.filtered_indices.is_empty() {
            self.empty_label.setStringValue(&string(if self.facts.is_empty() {
                "No saved facts in this view."
            } else {
                "No facts match the current filter."
            }));
            self.empty_label.setHidden(false);
            self.facts_doc
                .setFrame(rect(0.0, 0.0, viewport.width, viewport.height));
            return;
        }
        self.empty_label.setHidden(true);

        let total_h = (self.filtered_indices.len() as f64) * (ROW_HEIGHT + ROW_GAP) - ROW_GAP + 4.0;
        let doc_h = total_h.max(viewport.height);
        self.facts_doc.setFrame(rect(0.0, 0.0, viewport.width, doc_h));

        let target: &AnyObject = &self.target;
        for (row_idx, &fact_idx) in self.filtered_indices.iter().enumerate() {
            let entry = &self.facts[fact_idx];
            let selected = self
                .selected_fact_id
                .as_deref()
                .is_some_and(|sel| sel == entry.fact_id);
            let y = 2.0 + row_idx as f64 * (ROW_HEIGHT + ROW_GAP);

            let card = NeonSurface::new(
                if selected {
                    NeonStyle::TabPill
                } else {
                    NeonStyle::Chrome
                },
                12.0,
                self.mtm,
            );
            card.setFrame(rect(2.0, y, row_w, ROW_HEIGHT));
            card.enable_hover();
            if selected {
                card.set_focused(true);
            }
            self.facts_doc.addSubview(&card);

            // Trailing row actions: Pin/Unpin + Forget
            let forget_btn = button(
                "Forget",
                None,
                ROW_FORGET_BASE + row_idx as isize,
                target,
                self.mtm,
            );
            forget_btn.setToolTip(Some(&string("Soft-forget this fact (can be undone)")));
            let pin_title = if entry.pinned_carrier { "Unpin" } else { "Pin" };
            let pin_btn = button(
                pin_title,
                Some(if entry.pinned_carrier { "pin.slash" } else { "pin" }),
                ROW_PIN_BASE + row_idx as isize,
                target,
                self.mtm,
            );
            pin_btn.setToolTip(Some(&string(if entry.pinned_carrier {
                "Remove from sealed Context Capsule Carrier"
            } else {
                "Pin inside sealed Context Capsule Carrier"
            })));

            let btn_y = y + (ROW_HEIGHT - CONTROL_HEIGHT) / 2.0;
            let mut row_actions = ControlRow::new(14.0, 2.0 + row_w - 12.0, btn_y);
            row_actions.trailing(&forget_btn);
            row_actions.trailing(&pin_btn);

            let text_left = 16.0;
            let text_right = pin_btn.frame().min().x - 12.0;
            let text_w = (text_right - text_left).max(120.0);

            // Full-left click area selects the fact to inspect provenance.
            let hit = SurfaceHitButton::new(
                &card,
                ROW_SELECT_BASE + row_idx as isize,
                target,
                &format!("Inspect fact {}", entry.fact_id),
                self.mtm,
            );
            hit.setFrame(rect(2.0, y, (text_right - 2.0).max(80.0), ROW_HEIGHT));
            self.facts_doc.addSubview(&hit);

            let text_label = label(&entry.text, 12.5, true, self.mtm);
            text_label.setFrame(rect(text_left, y + 11.0, text_w, 19.0));
            text_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            text_label.setToolTip(Some(&string(&entry.text)));
            self.facts_doc.addSubview(&text_label);

            let meta_text = format_fact_meta(entry);
            let meta_label = label(&meta_text, 11.0, false, self.mtm);
            meta_label.setFrame(rect(text_left, y + 36.0, text_w, 17.0));
            let meta_color = if entry.pinned_carrier {
                link_color()
            } else {
                NSColor::secondaryLabelColor()
            };
            meta_label.setTextColor(Some(&meta_color));
            meta_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            tabular_digits(&meta_label, 11.0);
            meta_label.setToolTip(Some(&string(&format!(
                "{} · {}",
                entry.fact_id, meta_text
            ))));
            self.facts_doc.addSubview(&meta_label);

            self.facts_doc.addSubview(&pin_btn);
            self.facts_doc.addSubview(&forget_btn);

            self.row_controls.push(RowControls {
                #[cfg(debug_assertions)]
                pin_btn,
                #[cfg(debug_assertions)]
                forget_btn,
                #[cfg(debug_assertions)]
                text_label,
                #[cfg(debug_assertions)]
                meta_label,
            });
        }
        let _ = NSSize::new(viewport.width, doc_h);
    }

    #[cfg(debug_assertions)]
    #[allow(dead_code)]
    pub fn check_layout(&self) -> session::Result<()> {
        crate::layout_check::fit_button(&self.refresh_btn)?;
        crate::layout_check::fit_button(&self.undo_btn)?;
        crate::layout_check::fit_button(&self.copy_rev_btn)?;
        self.scope_tabs.check_tabs_fit()?;
        let refresh = self.refresh_btn.frame();
        let undo = self.undo_btn.frame();
        let copy = self.copy_rev_btn.frame();
        if refresh.max().x + GAP > undo.origin.x + 0.5
            || undo.max().x + GAP > copy.origin.x + 0.5
            || copy.max().x > WIDTH - crate::views::INSET
        {
            return Err("Memory Inspector footer buttons must align on one row without overlap.".into());
        }
        for row in &self.row_controls {
            crate::layout_check::fit_button(&row.pin_btn)?;
            crate::layout_check::fit_button(&row.forget_btn)?;
            if row.pin_btn.frame().max().x + GAP > row.forget_btn.frame().origin.x + 0.5 {
                return Err("Memory Inspector row actions overlap.".into());
            }
            if row.text_label.frame().max().x > row.pin_btn.frame().origin.x - 4.0
                || row.meta_label.frame().max().x > row.pin_btn.frame().origin.x - 4.0
            {
                return Err("Memory Inspector row text collides with action buttons.".into());
            }
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn fact_filtering_and_metadata_formatting_work_without_hardcoded_names() {
        let entry = FactEntry::from_value(&json!({
            "fact_id": "f_0123456789abcdef",
            "scope": "household",
            "category": "preference",
            "text": "Prefer concise German replies without filler.",
            "source_kind": "user_explicit",
            "trust": "user",
            "source_ref": "ask",
            "pinned_carrier": true
        }))
        .unwrap();
        assert!(entry.matches_query("concise"));
        assert!(entry.matches_query("household preference"));
        assert!(entry.matches_query("f_0123"));
        assert!(!entry.matches_query("private"));
        assert_eq!(
            format_fact_meta(&entry),
            "Household · Explicit · preference · Pinned"
        );
    }

    #[test]
    fn inspect_detail_reports_provenance_and_health() {
        let (title, body) = format_inspect_detail(&json!({
            "fact": {
                "fact_id": "f_aabbccddeeff0011",
                "text": "Electricity tariff is 31 cents per kWh.",
                "source_ref": "voice",
                "trust": "user"
            },
            "evidence_span": {
                "quote": "Remember: Electricity tariff is 31 cents per kWh."
            },
            "quote_sha256_valid": true,
            "fact_id_valid": true,
            "lineage": [{}, {}]
        }));
        assert!(title.contains("f_aabbccddeeff0011"));
        assert!(title.contains("SHA-256 verified"));
        assert!(body.contains("Lineage: 2 record(s)"));
        assert!(body.contains("Source: voice"));
    }

    #[test]
    fn scope_filter_maps_segments_to_fail_closed_rpc_params() {
        assert_eq!(ScopeFilter::from_segment(0).list_args(), (None, true));
        assert_eq!(
            ScopeFilter::from_segment(1).list_args(),
            (Some("household"), false)
        );
        assert_eq!(
            ScopeFilter::from_segment(2).list_args(),
            (Some("private"), true)
        );
    }
}
