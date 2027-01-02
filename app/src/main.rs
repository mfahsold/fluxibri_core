#![allow(non_snake_case)]
mod answer_sources;
mod command_palette;
mod dossier_settings;
mod latex;
#[cfg(debug_assertions)]
mod layout_check;
mod map;
mod markdown;
mod memory_inspector;
mod model3d;
mod models_settings;
mod network_settings;
mod openui;
mod system_overview;
mod workspace_panel;
mod photo;
mod photo_capture;
mod photo_terminal;
mod session;
mod theme;
mod views;

use block2::RcBlock;
use objc2::rc::{Retained, autoreleasepool};
use objc2::runtime::{AnyObject, ProtocolObject};
use objc2::{MainThreadMarker, MainThreadOnly, Message, define_class, msg_send, sel};
use objc2_app_kit::*;
use objc2_foundation::{NSNotification, NSObject, NSObjectProtocol, NSUserDefaults};
use serde_json::{Value, json};
use session::{SpeechVoice, Voice, VoiceEvent};
use std::cell::RefCell;
use std::collections::VecDeque;
use std::ffi::c_void;
use std::path::PathBuf;
use std::sync::Arc;
use std::time::{Duration, Instant};
use views::{
    ActivityCard, Attachment, CONTROL_HEIGHT, Canvas, ControlRow, GAP, INSET, MIN_HEIGHT,
    MIN_WIDTH, Notice, Timeline, WIDTH, button, button_width, description, label, rect,
    show_window, string, trailing_button,
};

thread_local! { static APP: RefCell<Option<App>> = const { RefCell::new(None) }; }

fn with_app<R>(use_app: impl FnOnce(&mut App) -> R) -> Option<R> {
    APP.with(|app| {
        app.try_borrow_mut()
            .ok()
            .and_then(|mut app| app.as_mut().map(use_app))
    })
}

pub fn can_drop() -> bool {
    with_app(|app| {
        if app.tab == Tab::Ask
            && let Some(booth) = &app.photo
        {
            booth.can_import()
        } else {
            app.can_attach()
        }
    })
    .unwrap_or(false)
}

pub fn drop_file(path: PathBuf) -> bool {
    with_app(|app| {
        if app.tab == Tab::Ask
            && let Some(booth) = &mut app.photo
        {
            let imported = booth.import(path);
            app.live.fit_inline(false);
            return imported;
        }
        app.request_attachment(path)
    })
    .unwrap_or(false)
}

pub fn set_dropzone_visible(visible: bool) {
    with_app(|app| app.set_dropzone_visible(visible, true));
}

pub fn close_palette() {
    with_app(|app| app.close_palette(true));
}

pub fn palette_query_changed() {
    with_app(|app| app.palette.on_query_changed());
}

pub fn palette_move(delta: isize) {
    with_app(|app| app.palette.move_selection(delta));
}

pub fn palette_hover(index: usize) {
    with_app(|app| app.palette.hover_index(index));
}

pub fn palette_confirm() {
    let tag = with_app(|app| app.palette.selected_tag()).flatten();
    if let Some(tag) = tag {
        palette_execute(tag);
    }
}

pub fn palette_execute(tag: isize) {
    with_app(|app| {
        app.close_palette(false);
        let target = app.delegate.clone();
        app.action(tag, &target);
    });
}

pub fn show_map(scene: Arc<map::Scene>) {
    with_app(|app| app.display_map(scene));
}

pub fn open_map(places: Vec<String>) {
    with_app(|app| app.open_map(places, None));
}

enum Incoming {
    DossierSettings(session::Result<Value>),
    DossierSaved(session::Result<Value>),
    ModelsState(session::Result<Value>),
    ModelsBenchmarkProgress(String),
    ModelsBenchmarkDone(session::Result<Value>),
    ModelsActionDone(session::Result<Value>),
    MemoryLoaded(session::Result<Value>),
    MemoryInspected(session::Result<Value>),
    MemoryMutated(String, session::Result<Value>),
    NetworkSettings(session::Result<Value>),
    NetworkMessage(session::Result<String>),
    SystemStatus(session::Result<Value>),
    WorkspaceOpened(Value),
    Status(session::Result<Value>),
    Progress(String),
    AskCancelDone(u64, session::Result<Value>),
    Reply(Request, session::Result<Value>),
    Voice(VoiceEvent),
    Attachment(PathBuf),
    Receipts(Vec<PathBuf>),
    Photo(u64, photo::PhotoEvent),
    Model3dDue(String, u64),
    Model3dStatus(String, u64, session::Result<Value>),
    Model3dPreview(String, session::Result<Vec<u8>>),
    Model3dSaved(session::Result<()>),
    Map(Option<String>, session::Result<Arc<map::Scene>>),
    MapPreview(Tab, u64, session::Result<Arc<map::Scene>>),
    ActivityTick(u64),
    ClearTransientFeedback(u64),
}

#[link(name = "System")]
unsafe extern "C" {
    static _dispatch_main_q: u8;
    fn dispatch_async_f(
        queue: *const c_void,
        context: *mut c_void,
        work: extern "C" fn(*mut c_void),
    );
    fn dispatch_time(when: u64, delta: i64) -> u64;
    fn dispatch_after_f(
        when: u64,
        queue: *const c_void,
        context: *mut c_void,
        work: extern "C" fn(*mut c_void),
    );
}

fn post(event: Incoming) {
    extern "C" fn receive(context: *mut c_void) {
        let event = unsafe { Box::from_raw(context.cast::<Incoming>()) };
        let terminate = with_app(|app| app.receive(*event)).unwrap_or(false);
        if terminate && let Some(mtm) = MainThreadMarker::new() {
            NSApplication::sharedApplication(mtm).replyToApplicationShouldTerminate(true);
        }
    }
    unsafe {
        dispatch_async_f(
            std::ptr::addr_of!(_dispatch_main_q).cast(),
            Box::into_raw(Box::new(event)).cast(),
            receive,
        );
    }
}

fn post_after(delay: Duration, event: Incoming) {
    extern "C" fn receive_delayed(context: *mut c_void) {
        let event = unsafe { Box::from_raw(context.cast::<Incoming>()) };
        let _ = with_app(|app| app.receive(*event));
    }
    let nanos = delay.as_nanos().min(i64::MAX as u128) as i64;
    unsafe {
        dispatch_after_f(
            dispatch_time(0, nanos),
            std::ptr::addr_of!(_dispatch_main_q).cast(),
            Box::into_raw(Box::new(event)).cast(),
            receive_delayed,
        );
    }
}

define_class!(
    #[unsafe(super(NSObject))]
    #[thread_kind = MainThreadOnly]
    struct Delegate;

    unsafe impl NSObjectProtocol for Delegate {}
    unsafe impl NSApplicationDelegate for Delegate {
        #[unsafe(method(applicationDidFinishLaunching:))]
        fn launched(&self, _: &NSNotification) {
            let mtm = self.mtm();
            let app = App::new(self, mtm, workspace_height(NSScreen::mainScreen(mtm).as_deref()));
            APP.with(|slot| *slot.borrow_mut() = Some(app));
        }

        #[unsafe(method(applicationShouldTerminate:))]
        fn should_terminate(&self, _: &NSApplication) -> NSApplicationTerminateReply {
            if with_app(|app| {
                let Some(voice) = &app.voice else { return false; };
                app.quitting = true;
                voice.stop();
                app.show_voice();
                true
            }).unwrap_or(false) { NSApplicationTerminateReply::TerminateLater }
            else { NSApplicationTerminateReply::TerminateNow }
        }

        #[unsafe(method(applicationWillTerminate:))]
        fn terminated(&self, _: &NSNotification) {
            APP.with(|slot| { slot.borrow_mut().take(); });
        }

        #[unsafe(method(applicationDidResignActive:))]
        fn resigned(&self, _: &NSNotification) {
            with_app(|app| {
                if let Some(booth) = &mut app.photo {
                    booth.stop_preview();
                    app.live.fit_inline(false);
                }
            });
        }
    }

    unsafe impl NSWindowDelegate for Delegate {
        #[unsafe(method(windowWillClose:))]
        fn window_closing(&self, _: &NSNotification) {
            with_app(|app| {
                app.pause_camera();
                app.activity.set_animating(false);
            });
        }

        #[unsafe(method(windowDidMiniaturize:))]
        fn window_minimized(&self, _: &NSNotification) {
            with_app(|app| {
                app.pause_camera();
                app.activity.set_animating(false);
            });
        }

        #[unsafe(method(windowDidDeminiaturize:))]
        fn window_deminiaturized(&self, _: &NSNotification) {
            with_app(|app| app.sync_activity_timer());
        }

        #[unsafe(method(windowDidChangeOcclusionState:))]
        fn window_occlusion_changed(&self, _: &NSNotification) {
            with_app(|app| app.sync_activity_timer());
        }

        #[unsafe(method(windowDidResize:))]
        fn window_resized(&self, _: &NSNotification) {
            with_app(|app| app.sync_window_size());
        }

        #[unsafe(method(windowDidChangeBackingProperties:))]
        fn window_backing_changed(&self, _: &NSNotification) {
            with_app(|app| app.redraw_for_backing_change());
        }
    }

    unsafe impl NSMenuDelegate for Delegate {
        #[unsafe(method(menuNeedsUpdate:))]
        fn menu_needs_update(&self, _: &NSMenu) {
            with_app(|app| app.refresh_inputs());
        }
    }

    unsafe impl NSControlTextEditingDelegate for Delegate {
        #[unsafe(method(controlTextDidBeginEditing:))]
        fn composer_began(&self, note: &NSNotification) {
            with_app(|app| app.on_text_focus(note, true));
        }

        #[unsafe(method(controlTextDidEndEditing:))]
        fn composer_ended(&self, note: &NSNotification) {
            with_app(|app| app.on_text_focus(note, false));
        }

        #[unsafe(method(controlTextDidChange:))]
        fn composer_changed(&self, note: &NSNotification) {
            with_app(|app| app.on_text_changed(note));
        }
    }

    unsafe impl NSTextFieldDelegate for Delegate {}

    impl Delegate {
        #[unsafe(method(toggle:))]
        fn toggle(&self, _: &AnyObject) { with_app(|app| app.toggle(self)); }

        #[unsafe(method(action:))]
        fn action(&self, control: &NSControl) { with_app(|app| app.action(control.tag(), self)); }

        #[unsafe(method(workspaceMenuAction:))]
        fn workspace_menu_action(&self, item: &NSMenuItem) {
            with_app(|app| app.action(item.tag(), self));
        }

        #[unsafe(method(paste:))]
        fn paste(&self, sender: &AnyObject) {
            if !with_app(|app| app.paste()).unwrap_or(false) {
                unsafe { NSApplication::sharedApplication(self.mtm()).sendAction_to_from(sel!(paste:), None, Some(sender)); }
            }
        }
    }
);

const SEND: isize = 1;
const ATTACH: isize = 2;
const REMOVE: isize = 3;
const COPY: isize = 4;
const VOICE: isize = 5;
const NAVIGATE: isize = 6;
const REFRESH: isize = 8;
const RECOVER: isize = 10;
const DIAGNOSTICS: isize = 11;
const QUIT: isize = 12;
const CANCEL: isize = 13;
const MIC_INPUT: isize = 14;
const CAPTURE: isize = 15;
const NEW_CHAT: isize = 16;
const GETTING_STARTED: isize = 17;
const ASK_SAVED_MEMORIES: isize = 18;
const MUTE_MIC: isize = 19;
const NETWORK_SETTINGS: isize = 20;
const DOSSIER_SETTINGS: isize = 24;
const SYSTEM_OVERVIEW: isize = 40;
const WORKSPACE_PANEL: isize = 45;
const MODELS_SETTINGS: isize = 50;
const MEMORY_INSPECTOR: isize = 90;
const STOP_ASK: isize = 70;
const CONTINUE_IN_ASK: isize = 71;
const DELETE_RECORD: isize = 72;
const STARTER_SOLAR: isize = 75;
const STARTER_OPENUI: isize = 76;
const STARTER_TASKS: isize = 77;
const STARTER_FILE: isize = 78;
const NOTES_MENU: isize = 79;
const TASK_FILTER: isize = 80;
const CONV_SEARCH_CLEAR: isize = 81;
const MAX_NOTE_ITEMS: usize = 64;
const NOTE_ITEM_BASE: isize = 800;
const MAX_LIST_ROWS: usize = 200;
const CONV_ROW_BASE: isize = 1000;
const TASK_ROW_BASE: isize = 2000;
const MIC_PREFERENCE: &str = "VoiceInput";
const APPEARANCE_PREFERENCE: &str = "fluxibri.appearance";
const RECEIPT_COMPOSER_HEIGHT: f64 = 44.0;
const ATTACHMENT_TRAY_HEIGHT: f64 = 44.0;
const COMPOSER_PAD_X: f64 = 8.0;
const WIDE_SPLIT_BREAKPOINT: f64 = 880.0;
const WIDE_SPLIT_LIST_WIDTH: f64 = 260.0;
const WIDE_SPLIT_GAP: f64 = 12.0;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum AppearanceMode {
    System = 0,
    Light = 1,
    Dark = 2,
}

impl AppearanceMode {
    fn from_pref(raw: &str) -> Self {
        match raw.trim().to_ascii_lowercase().as_str() {
            "light" => Self::Light,
            "dark" => Self::Dark,
            _ => Self::System,
        }
    }

    fn from_defaults() -> Self {
        NSUserDefaults::standardUserDefaults()
            .stringForKey(&string(APPEARANCE_PREFERENCE))
            .map(|value| Self::from_pref(&value.to_string()))
            .unwrap_or(Self::System)
    }

    fn pref_value(self) -> &'static str {
        match self {
            Self::System => "system",
            Self::Light => "light",
            Self::Dark => "dark",
        }
    }

    fn as_i32(self) -> i32 {
        self as i32
    }
}

#[derive(Clone, Copy)]
struct LayoutMetrics {
    titlebar_y: f64,
    energy_h: f64,
    workspace_y: f64,
    nav_h: f64,
    voice_top: f64,
    v_gap: f64,
    voice_active_h: f64,
    composer_pad: f64,
    bottom_inset: f64,
    activity_h: f64,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum EnergyTone {
    Available,
    Waiting,
    Development,
    Unavailable,
    Checking,
}

#[derive(Debug, PartialEq)]
struct PowerSummary {
    title: &'static str,
    readings: String,
    pv_w: Option<f64>,
    surplus_w: Option<f64>,
    battery_soc: Option<f64>,
    mode: Option<String>,
    simulated: bool,
    burst: Option<session::BurstState>,
    tone: EnergyTone,
}

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub(crate) struct ClusterSummary {
    pub(crate) online: u64,
    pub(crate) busy: u64,
    pub(crate) standby: u64,
    pub(crate) offline: u64,
    pub(crate) inflight: u64,
    pub(crate) total_slots: u64,
    pub(crate) active_channels: Vec<String>,
}

impl ClusterSummary {
    pub(crate) fn from_workspace_status(value: &Value) -> Option<Self> {
        let cluster = &value["system"]["cluster"];
        if cluster["ok"] != true {
            return None;
        }
        let totals = cluster.get("totals")?.as_object()?;
        let online = totals.get("online").and_then(Value::as_u64).unwrap_or(0);
        let busy = totals.get("busy").and_then(Value::as_u64).unwrap_or(0);
        let standby = totals.get("standby").and_then(Value::as_u64).unwrap_or(0);
        let offline = totals.get("offline").and_then(Value::as_u64).unwrap_or(0);
        let inflight = totals.get("inflight").and_then(Value::as_u64).unwrap_or(0);
        let total_slots = totals
            .get("total_slots")
            .and_then(Value::as_u64)
            .unwrap_or(0);
        let devices = totals.get("devices").and_then(Value::as_u64).unwrap_or(0);
        if devices == 0 && online == 0 && standby == 0 && offline == 0 && busy == 0 {
            return None;
        }
        let mut active_channels = Vec::new();
        if let Some(active) = cluster["active"].as_array() {
            for entry in active {
                let name = entry
                    .as_str()
                    .or_else(|| entry["channel"].as_str())
                    .map(str::trim)
                    .filter(|s| !s.is_empty());
                if let Some(name) = name
                    && !active_channels.iter().any(|existing| existing == name)
                {
                    active_channels.push(name.to_owned());
                }
            }
        }
        if active_channels.is_empty()
            && let Some(rows) = cluster["devices"].as_array()
        {
            for device in rows {
                if device["inflight"].as_u64().unwrap_or(0) > 0
                    && let Some(name) = device["name"]
                        .as_str()
                        .map(str::trim)
                        .filter(|s| !s.is_empty())
                    && !active_channels.iter().any(|existing| existing == name)
                {
                    active_channels.push(name.to_owned());
                }
            }
        }
        Some(Self {
            online,
            busy,
            standby,
            offline,
            inflight,
            total_slots,
            active_channels,
        })
    }

    pub(crate) fn from_activity(value: &Value) -> Option<Self> {
        if value["kind"] != "cluster" {
            return None;
        }
        let has_counts = [
            "online",
            "busy",
            "standby",
            "offline",
            "inflight",
            "total_slots",
        ]
        .iter()
        .any(|key| value[key].is_u64());
        if !has_counts {
            return None;
        }
        let online = value["online"].as_u64().unwrap_or(0);
        let busy = value["busy"].as_u64().unwrap_or(0);
        let standby = value["standby"].as_u64().unwrap_or(0);
        let offline = value["offline"].as_u64().unwrap_or(0);
        let inflight = value["inflight"].as_u64().unwrap_or(0);
        let total_slots = value["total_slots"].as_u64().unwrap_or(0);
        if online == 0 && busy == 0 && standby == 0 && offline == 0 && total_slots == 0 {
            return None;
        }
        let active_channels = value["active_channels"]
            .as_array()
            .map(|items| {
                items
                    .iter()
                    .filter_map(Value::as_str)
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                    .map(str::to_owned)
                    .collect()
            })
            .unwrap_or_default();
        Some(Self {
            online,
            busy,
            standby,
            offline,
            inflight,
            total_slots,
            active_channels,
        })
    }

    pub(crate) fn compact_label(&self) -> String {
        views::format_cluster_compact(
            self.online,
            self.busy,
            self.standby,
            self.offline,
            self.inflight,
        )
    }

    pub(crate) fn short_label(&self) -> String {
        views::format_cluster_short(
            self.online,
            self.busy,
            self.standby,
            self.offline,
            self.inflight,
        )
    }

    pub(crate) fn tooltip_line(&self) -> String {
        let mut parts = Vec::new();
        let active = self.inflight.max(self.busy);
        if active > 0 {
            parts.push(format!("{active} active"));
        }
        parts.push(format!("{} online", self.online));
        if self.standby > 0 {
            parts.push(format!("{} standby", self.standby));
        }
        if self.offline > 0 {
            parts.push(format!("{} offline", self.offline));
        }
        if self.total_slots > 0 {
            parts.push(format!("{}/{} slots", self.inflight, self.total_slots));
        }
        if !self.active_channels.is_empty() {
            parts.push(format!("active: {}", self.active_channels.join(", ")));
        }
        format!("Fleet: {}", parts.join(" · "))
    }
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum Tab {
    Ask,
    Conversations,
    Tasks,
}

struct MapPreviewRequest {
    tab: Tab,
    revision: u64,
    places: Vec<String>,
}

enum Request {
    Ask,
    AskMemory,
    Attach(PathBuf),
    List(Option<String>, Option<&'static str>),
    History(String),
    Note,
    Task,
    Queue,
    DeleteConversation(String),
    DeleteTask { pending: bool },
    Recover { memory_only: bool },
    Diagnostics,
    Model3dCreate,
    Model3dUpdate(String, bool),
}

#[derive(Clone)]
struct LoadedConversation {
    id: String,
    history: Value,
    notes: Vec<Note>,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub(crate) struct ConversationEntry {
    pub(crate) id: String,
    pub(crate) title: String,
    pub(crate) updated_at: String,
    pub(crate) kind: String,
    pub(crate) turn_count: Option<usize>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum TaskFilter {
    All,
    Waiting,
    Done,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub(crate) struct TaskEntry {
    pub(crate) id: String,
    pub(crate) title: String,
    pub(crate) state: String,
    pub(crate) is_model3d: bool,
}

fn is_done_task_state(state: &str) -> bool {
    matches!(
        state.trim().to_ascii_lowercase().as_str(),
        "finished" | "done" | "completed" | "failed" | "cancelled" | "canceled" | "needs_review"
    )
}

pub(crate) fn filter_conversations(items: &[ConversationEntry], query: &str) -> Vec<usize> {
    let tokens: Vec<String> = query
        .split_whitespace()
        .map(str::to_ascii_lowercase)
        .filter(|t| !t.is_empty())
        .collect();
    if tokens.is_empty() {
        return (0..items.len()).collect();
    }
    items
        .iter()
        .enumerate()
        .filter_map(|(idx, item)| {
            let haystack = format!(
                "{} {} {}",
                item.title.to_ascii_lowercase(),
                item.id.to_ascii_lowercase(),
                item.kind.to_ascii_lowercase()
            );
            tokens
                .iter()
                .all(|tok| haystack.contains(tok.as_str()))
                .then_some(idx)
        })
        .collect()
}

pub(crate) fn filter_tasks(items: &[TaskEntry], filter: TaskFilter) -> Vec<usize> {
    items
        .iter()
        .enumerate()
        .filter_map(|(idx, item)| {
            let keep = match filter {
                TaskFilter::All => true,
                TaskFilter::Waiting => !is_done_task_state(&item.state),
                TaskFilter::Done => is_done_task_state(&item.state),
            };
            keep.then_some(idx)
        })
        .collect()
}

fn format_compact_timestamp(raw: &str) -> String {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return String::new();
    }
    // Format ISO-8601 strings like "2026-12-30T07:45:12Z" as "12-30 07:45" concisely.
    if let Some((date, rest)) = trimmed.split_once('T') {
        let short_date = date.get(5..10).unwrap_or(date);
        let short_time = rest.get(0..5).unwrap_or("");
        if !short_time.is_empty() {
            return format!("{short_date} {short_time}");
        }
        return short_date.to_owned();
    }
    trimmed.chars().take(16).collect()
}

fn conversation_meta_line(entry: &ConversationEntry) -> String {
    let mut parts = Vec::new();
    if let Some(turns) = entry.turn_count {
        parts.push(if turns == 1 {
            "1 turn".to_owned()
        } else {
            format!("{turns} turns")
        });
    }
    if entry.kind.eq_ignore_ascii_case("voice") {
        parts.push("Voice".to_owned());
    }
    let ts = format_compact_timestamp(&entry.updated_at);
    if !ts.is_empty() {
        parts.push(ts);
    }
    if parts.is_empty() {
        entry.id.clone()
    } else {
        parts.join(" · ")
    }
}

fn task_status_badge(entry: &TaskEntry) -> (String, &'static str, views::CardAccent) {
    if entry.is_model3d {
        let label = match entry.state.as_str() {
            "finished" => "Finished",
            "failed" => "Failed",
            "cancelled" => "Cancelled",
            _ => "Waiting",
        };
        let accent = match entry.state.as_str() {
            "finished" => views::CardAccent::Solar,
            "failed" | "cancelled" => views::CardAccent::Refusal,
            _ => views::CardAccent::Accent,
        };
        ("3D".to_owned(), label, accent)
    } else {
        let (label, accent) = match entry.state.as_str() {
            "finished" => ("Finished", views::CardAccent::Solar),
            "needs_review" => ("Needs review", views::CardAccent::Refusal),
            "failed" => ("Failed", views::CardAccent::Refusal),
            _ => ("Waiting", views::CardAccent::Waiting),
        };
        (format!("#{}", entry.id), label, accent)
    }
}

struct PendingAsk {
    original: String,
    draft: String,
    attachment: Option<Attachment>,
    memory_only: bool,
}

struct Recovery {
    params: Value,
    memory_only: bool,
}

#[derive(Clone)]
struct Note {
    session: String,
    file: String,
}

const PROGRESS_LINES: usize = 3;
const PROGRESS_LINE_CHARS: usize = 220;
const LIVE_EVENT_PREFIX: &str = "\x02fluxibri\t";

#[derive(Default)]
struct Progress {
    partial: String,
    lines: VecDeque<String>,
}

impl Progress {
    fn reset(&mut self) {
        self.partial.clear();
        self.lines.clear();
    }

    #[cfg(test)]
    fn push(&mut self, chunk: &str) -> Option<String> {
        self.push_events(chunk).1
    }

    fn push_events(&mut self, chunk: &str) -> (Vec<Value>, Option<String>) {
        let mut events = Vec::new();
        self.partial.push_str(chunk);
        while let Some(index) = self.partial.find('\n') {
            let raw = self.partial[..index].trim_end_matches('\r').to_owned();
            self.partial.drain(..=index);
            if let Some(json_body) = raw.strip_prefix(LIVE_EVENT_PREFIX) {
                if let Ok(event) = serde_json::from_str::<Value>(json_body) {
                    events.push(event);
                }
                continue;
            }
            let line = raw.trim();
            if !line.is_empty() {
                self.push_line(line.to_owned());
            }
        }
        let pending_telemetry = self.partial.starts_with('\x02')
            || LIVE_EVENT_PREFIX.starts_with(self.partial.as_str());
        let tail = if pending_telemetry {
            String::new()
        } else {
            truncate_progress(self.partial.trim())
        };
        if self.lines.is_empty() && tail.is_empty() {
            return (events, None);
        }
        // While a final line is still arriving, show it after the completed lines.
        let mut shown: Vec<String> = self.lines.iter().cloned().collect();
        if !tail.is_empty() {
            shown.push(tail);
        }
        let start = shown.len().saturating_sub(PROGRESS_LINES);
        (events, Some(shown[start..].join("\n")))
    }

    fn push_line(&mut self, line: String) {
        if self.lines.len() >= PROGRESS_LINES {
            self.lines.pop_front();
        }
        self.lines.push_back(truncate_progress(&line));
    }
}

fn truncate_progress(text: &str) -> String {
    if text.is_empty() || text.chars().count() <= PROGRESS_LINE_CHARS {
        return text.to_owned();
    }
    let mut shortened: String = text.chars().take(PROGRESS_LINE_CHARS - 1).collect();
    shortened.push('…');
    shortened
}

#[derive(Default)]
struct VoicePhase {
    local: String,
    stage: String,
    mic: f64,
    input: String,
    manual_enabled: bool,
    muted: bool,
    speech_voice: Option<SpeechVoice>,
    route: String,
    route_model: String,
    route_channel: String,
    finding: String,
    grant_seconds: Option<u64>,
    grant_tts_tier: String,
    turn_started: Option<Instant>,
    reply_appended: bool,
    server_done: bool,
}

impl VoicePhase {
    fn reset_turn(&mut self) {
        self.route.clear();
        self.route_model.clear();
        self.route_channel.clear();
        self.finding.clear();
        self.turn_started = Some(Instant::now());
        self.reply_appended = false;
        self.server_done = false;
    }

    fn turn_elapsed(&self) -> Option<Duration> {
        self.turn_started.map(|started| started.elapsed())
    }

    fn can_capture(&self) -> bool {
        self.manual_enabled
            && !self.muted
            && self.stage.is_empty()
            && matches!(
                self.local.as_str(),
                "ready" | "quiet" | "input_silent" | "capture" | "pause" | "recording"
            )
    }

    fn should_send(&self) -> bool {
        matches!(self.local.as_str(), "capture" | "pause" | "recording")
    }

    fn title(&self) -> std::borrow::Cow<'static, str> {
        use std::borrow::Cow;
        match (self.stage.as_str(), self.local.as_str()) {
            ("speaking" | "tts_fallback", _) | ("", "playback") => Cow::Borrowed("Speaking"),
            ("transcribing" | "asr_fallback", _) => Cow::Borrowed("Transcribing"),
            ("thinking", _) => Cow::Borrowed("Thinking"),
            ("waking", _) => Cow::Borrowed("Waking worker"),
            ("processing", _) => Cow::Borrowed("Preparing an answer"),
            ("writing", _) => Cow::Borrowed("Writing the note"),
            (stage, _) if stage.starts_with("tool:") => Cow::Owned(views::tool_stage_label(
                stage.strip_prefix("tool:").unwrap_or_default(),
            )),
            _ if self.muted => Cow::Borrowed("Microphone muted"),
            (_, "capture") => Cow::Borrowed("Hearing you"),
            (_, "recording") => Cow::Borrowed("Recording"),
            (_, "pause") => Cow::Borrowed("Waiting for a pause"),
            (_, "connecting") => Cow::Borrowed("Connecting…"),
            (_, "input_unavailable") => Cow::Borrowed("Mic unavailable"),
            (_, "input_silent") => Cow::Borrowed("No input signal"),
            (_, "permission") => Cow::Borrowed("Checking microphone access"),
            _ => Cow::Borrowed("Listening"),
        }
    }
}

struct App {
    mtm: MainThreadMarker,
    delegate: Retained<Delegate>,
    socket: PathBuf,
    status_item: Retained<NSStatusItem>,
    window: Retained<NSWindow>,
    dossier: Option<dossier_settings::Window>,
    models: Option<models_settings::Window>,
    memory_inspector: Option<memory_inspector::Window>,
    network: Option<network_settings::Window>,
    system: Option<system_overview::Window>,
    last_workspace_url: Option<String>,
    last_workspace_memo: Option<String>,
    root: Retained<Canvas>,
    width: f64,
    height: f64,
    window_title: Retained<NSTextField>,
    energy_bar: Retained<views::NeonSurface>,
    energy_logo: Retained<NSImageView>,
    energy_dot: Retained<NSBox>,
    energy: Retained<NSTextField>,
    energy_values: Retained<NSTextField>,
    energy_chevron: Retained<NSImageView>,
    energy_hit: Retained<views::SurfaceHitButton>,
    energy_title: String,
    energy_readings: String,
    energy_reason: Option<String>,
    energy_pv_w: Option<f64>,
    energy_surplus_w: Option<f64>,
    energy_battery_soc: Option<f64>,
    energy_mode: Option<String>,
    energy_simulated: bool,
    energy_burst: Option<session::BurstState>,
    energy_tone: EnergyTone,
    cluster_summary: Option<ClusterSummary>,
    menu_voice_active: std::cell::Cell<bool>,
    navigation: Retained<views::NeonTabBar>,
    new_chat: Retained<NSButton>,
    models_button: Retained<NSButton>,
    palette_button: Retained<NSButton>,
    more_surface: Retained<views::NeonSurface>,
    voice_card: Retained<views::NeonSurface>,
    voice_title: Retained<NSTextField>,
    voice_status: Retained<NSTextField>,
    voice_synthesis: Retained<NSTextField>,
    voice_meter: Retained<views::SpectrumMeter>,
    microphone: Retained<NSButton>,
    composer_voice: Retained<NSButton>,
    mute_mic: Retained<NSButton>,
    mic_picker: Retained<NSPopUpButton>,
    capture: Retained<NSButton>,
    chosen_mic: Option<String>,
    welcome: views::AskWelcomeView,
    empty: Retained<NSTextField>,
    composer_surface: Retained<views::NeonSurface>,
    input: Retained<NSTextField>,
    send: Retained<NSButton>,
    send_label: String,
    send_is_stop: bool,
    attach: Retained<NSButton>,
    notes_button: Retained<NSButton>,
    remove: Retained<NSButton>,
    cancel: Retained<NSButton>,
    preview: Retained<NSImageView>,
    attachment_surface: Retained<views::NeonSurface>,
    preview_title: Retained<NSTextField>,
    preview_kind: Retained<NSTextField>,
    activity: ActivityCard,
    notice: Notice,
    notice_text: String,
    feedback_epoch: u64,
    ask_epoch: u64,
    activity_tick_scheduled: bool,
    copy: Retained<NSButton>,
    more: Retained<NSPopUpButton>,
    memory_option: Retained<NSMenuItem>,
    appearance_mode: AppearanceMode,
    appearance_items: [Retained<NSMenuItem>; 3],
    dropzone: Retained<views::DropzoneOverlay>,
    palette: command_palette::CommandPalette,
    conv_search_surface: Retained<views::NeonSurface>,
    conv_search_icon: Retained<NSImageView>,
    conv_search: Retained<NSTextField>,
    conv_search_clear: Retained<NSButton>,
    task_filter: Retained<views::NeonTabBar>,
    records_list_surface: Retained<views::NeonSurface>,
    records_scroll: Retained<NSScrollView>,
    records_doc: Retained<Canvas>,
    records_empty_label: Retained<NSTextField>,
    record_row_buttons: Vec<Retained<views::ListRowButton>>,
    refresh: Retained<NSButton>,
    recover: Retained<NSButton>,
    continue_ask: Retained<NSButton>,
    delete_record: Retained<NSButton>,
    delete_record_symbol: &'static str,
    live: Timeline,
    archive: Timeline,
    tab: Tab,
    busy: bool,
    active_ask_request_id: Option<String>,
    ask_cancelling: bool,
    progress: Progress,
    polling_status: bool,
    quitting: bool,
    draft: Option<Attachment>,
    document: Option<Attachment>,
    pending: Option<PendingAsk>,
    memory_only: bool,
    clarification: Option<String>,
    conversation: Option<String>,
    ask_draft: String,
    task_draft: String,
    receipt_files: Vec<PathBuf>,
    ask_copy: String,
    copy_text: String,
    ask_notes: Vec<Note>,
    note_links: Vec<Note>,
    conversations_items: Vec<ConversationEntry>,
    conv_filter_query: String,
    filtered_conv_indices: Vec<usize>,
    task_items: Vec<TaskEntry>,
    task_filter_mode: TaskFilter,
    filtered_task_indices: Vec<usize>,
    selected_record_id: Option<String>,
    selected_conversation: Option<LoadedConversation>,
    pending_notice: Option<&'static str>,
    recovery: Option<Recovery>,
    voice: Option<Arc<Voice>>,
    phase: VoicePhase,
    idle_voice_detail: Option<&'static str>,
    pi_missing: bool,
    voice_route_missing: bool,
    persona: String,
    spoken_reply: String,
    photo: Option<photo::Booth>,
    model3d: model3d::Workspace,
    map_loading: bool,
    map_window: Option<Retained<NSWindow>>,
    maps_available: Option<bool>,
    map_preview_loading: bool,
    pending_map_preview: Option<MapPreviewRequest>,
}

impl App {
    fn new(target: &Delegate, mtm: MainThreadMarker, height: f64) -> Self {
        let native = NSApplication::sharedApplication(mtm);
        native.setActivationPolicy(NSApplicationActivationPolicy::Accessory);
        if let Some(icon) = views::load_app_icon() {
            unsafe { native.setApplicationIconImage(Some(&icon)) };
        }
        let menu = NSMenu::new(mtm);
        let edit = NSMenu::new(mtm);
        edit.setTitle(&string("Edit"));
        let windows = NSMenu::new(mtm);
        windows.setTitle(&string("Window"));
        unsafe {
            menu.addItem(&NSMenuItem::new(mtm));
            let holder =
                menu.addItemWithTitle_action_keyEquivalent(&string("Edit"), None, &string(""));
            holder.setSubmenu(Some(&edit));
            for (name, action, key) in [
                ("Cut", sel!(cut:), "x"),
                ("Copy", sel!(copy:), "c"),
                ("Paste", sel!(paste:), "v"),
                ("Select All", sel!(selectAll:), "a"),
            ] {
                let item = edit.addItemWithTitle_action_keyEquivalent(
                    &string(name),
                    Some(action),
                    &string(key),
                );
                if key == "v" {
                    item.setTarget(Some(target.as_ref()));
                }
            }
            edit.addItem(&NSMenuItem::separatorItem(mtm));
            let palette_item = edit.addItemWithTitle_action_keyEquivalent(
                &string("Command Palette…"),
                Some(sel!(workspaceMenuAction:)),
                &string("k"),
            );
            palette_item.setTag(command_palette::COMMAND_PALETTE);
            palette_item.setTarget(Some(target.as_ref()));
            let new_chat_item = edit.addItemWithTitle_action_keyEquivalent(
                &string("New Conversation"),
                Some(sel!(workspaceMenuAction:)),
                &string("n"),
            );
            new_chat_item.setTag(NEW_CHAT);
            new_chat_item.setTarget(Some(target.as_ref()));
            let stop_ask_item = edit.addItemWithTitle_action_keyEquivalent(
                &string("Stop Request"),
                Some(sel!(workspaceMenuAction:)),
                &string("."),
            );
            stop_ask_item.setTag(STOP_ASK);
            stop_ask_item.setTarget(Some(target.as_ref()));
            let copy_answer = edit.addItemWithTitle_action_keyEquivalent(
                &string("Copy Last Answer"),
                Some(sel!(workspaceMenuAction:)),
                &string("c"),
            );
            copy_answer.setKeyEquivalentModifierMask(
                NSEventModifierFlags::Command | NSEventModifierFlags::Shift,
            );
            copy_answer.setTag(COPY);
            copy_answer.setTarget(Some(target.as_ref()));
            let holder =
                menu.addItemWithTitle_action_keyEquivalent(&string("Window"), None, &string(""));
            holder.setSubmenu(Some(&windows));
            for (name, tag, key) in [
                ("Ask", command_palette::TAB_ASK, "1"),
                ("Conversations", command_palette::TAB_CONVERSATIONS, "2"),
                ("Tasks", command_palette::TAB_TASKS, "3"),
            ] {
                let item = windows.addItemWithTitle_action_keyEquivalent(
                    &string(name),
                    Some(sel!(workspaceMenuAction:)),
                    &string(key),
                );
                item.setTag(tag);
                item.setTarget(Some(target.as_ref()));
            }
            windows.addItem(&NSMenuItem::separatorItem(mtm));
            for (name, action, key) in [
                ("Close Window", sel!(performClose:), "w"),
                ("Minimize", sel!(performMiniaturize:), "m"),
            ] {
                windows.addItemWithTitle_action_keyEquivalent(
                    &string(name), Some(action), &string(key),
                );
            }
        }
        native.setMainMenu(Some(&menu));

        let root = Canvas::new_backdrop(rect(0.0, 0.0, WIDTH, height), mtm);
        root.enable_drop();
        let window = views::workspace_window("Fluxibri", WIDTH, height, true, mtm);
        views::style_neon_window(&window);
        window.setContentView(Some(&root));
        window.setDelegate(Some(ProtocolObject::from_ref(target)));
        let window_title = label("Fluxibri", 12.0, true, mtm);
        window_title.setAlignment(NSTextAlignment::Center);
        window_title.setTextColor(Some(&NSColor::secondaryLabelColor()));
        root.addSubview(&window_title);
        let status_item = NSStatusBar::systemStatusBar().statusItemWithLength(-1.0);
        if let Some(menu_button) = status_item.button(mtm) {
            let icon = views::menu_bar_icon(false);
            menu_button.setImage(Some(&icon));
            menu_button.setImagePosition(NSCellImagePosition::ImageLeading);
            menu_button.setTitle(&string("Fluxibri"));
            views::description(&menu_button, "Fluxibri");
            unsafe {
                menu_button.setTarget(Some(target.as_ref()));
                menu_button.setAction(Some(sel!(toggle:)));
            }
        }
        let energy_bar = views::NeonSurface::new(views::NeonStyle::Chrome, 14.0, mtm);
        energy_bar.enable_hover();
        root.addSubview(&energy_bar);
        let energy_logo = NSImageView::new(mtm);
        energy_logo.setImageScaling(NSImageScaling::ScaleProportionallyUpOrDown);
        if let Some(icon) = views::load_app_icon() {
            energy_logo.setImage(Some(&icon));
        }
        root.addSubview(&energy_logo);
        let energy_dot = NSBox::new(mtm);
        energy_dot.setBoxType(NSBoxType::Custom);
        energy_dot.setTitlePosition(NSTitlePosition::NoTitle);
        energy_dot.setContentViewMargins(objc2_foundation::NSSize::new(0.0, 0.0));
        energy_dot.setBorderWidth(0.75);
        energy_dot.setBorderColor(&NSColor::whiteColor().colorWithAlphaComponent(0.42));
        energy_dot.setCornerRadius(4.0);
        energy_dot.setFillColor(&views::themed(crate::theme::VIOLET, 1.0));
        root.addSubview(&energy_dot);
        let energy = label("Checking Fluxibri…", 12.0, true, mtm);
        energy.setAlignment(NSTextAlignment::Left);
        root.addSubview(&energy);
        let energy_values = label("", 11.0, false, mtm);
        energy_values.setAlignment(NSTextAlignment::Right);
        energy_values.setTextColor(Some(&NSColor::secondaryLabelColor()));
        views::tabular_digits(&energy_values, 11.0);
        root.addSubview(&energy_values);
        let energy_chevron = NSImageView::new(mtm);
        energy_chevron.setImageScaling(NSImageScaling::ScaleProportionallyDown);
        if let Some(chev) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string("chevron.right"),
            None,
        ) {
            let cfg = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                10.5,
                unsafe { NSFontWeightSemibold },
                NSImageSymbolScale::Small,
            );
            let styled = chev.imageWithSymbolConfiguration(&cfg).unwrap_or(chev);
            energy_chevron.setImage(Some(&styled));
        }
        energy_chevron.setContentTintColor(Some(&NSColor::secondaryLabelColor()));
        energy_chevron.setAlphaValue(0.65);
        root.addSubview(&energy_chevron);
        let energy_hit = views::SurfaceHitButton::new(
            &energy_bar,
            SYSTEM_OVERVIEW,
            target.as_ref(),
            "Open System Overview",
            mtm,
        );
        energy_hit.setToolTip(Some(&string("Open System Overview")));
        root.addSubview(&energy_hit);

        let navigation = views::NeonTabBar::new(
            &["Ask", "Conversations", "Tasks"],
            NAVIGATE,
            target.as_ref(),
            mtm,
        );
        description(&navigation, "Workspace");
        root.addSubview(&navigation);
        let new_chat = button(
            "",
            Some("square.and.pencil"),
            NEW_CHAT,
            target.as_ref(),
            mtm,
        );
        description(&new_chat, "New conversation");
        new_chat.setToolTip(Some(&string("New conversation (⌘N)")));
        root.addSubview(&new_chat);

        let models_button = button(
            "Models",
            Some("cpu"),
            MODELS_SETTINGS,
            target.as_ref(),
            mtm,
        );
        description(&models_button, "Open Models & Benchmarks");
        models_button.setToolTip(Some(&string("Open Models & Benchmarks")));
        root.addSubview(&models_button);

        let palette_button = button(
            "⌘K",
            None,
            command_palette::COMMAND_PALETTE,
            target.as_ref(),
            mtm,
        );
        palette_button.setFont(Some(&NSFont::monospacedDigitSystemFontOfSize_weight(
            11.5,
            unsafe { NSFontWeightMedium },
        )));
        description(&palette_button, "Command Palette");
        palette_button.setToolTip(Some(&string("Command Palette (⌘K)")));
        root.addSubview(&palette_button);

        let voice_card = views::NeonSurface::new(views::NeonStyle::Rainbow, 14.0, mtm);
        voice_card.setFrame(rect(INSET, 120.0, WIDTH - 2.0 * INSET, 88.0));
        voice_card.enable_hover();
        let voice_title = label("Voice", 13.0, true, mtm);
        root.addSubview(&voice_title);
        let voice_status = label("", 11.0, false, mtm);
        voice_status.setTextColor(Some(&NSColor::secondaryLabelColor()));
        voice_status.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        root.addSubview(&voice_status);
        let voice_synthesis = label("", 11.0, false, mtm);
        voice_synthesis.setTextColor(Some(&NSColor::secondaryLabelColor()));
        voice_synthesis.setHidden(true);
        root.addSubview(&voice_synthesis);
        let chosen_mic = NSUserDefaults::standardUserDefaults()
            .stringForKey(&string(MIC_PREFERENCE))
            .map(|name| name.to_string());
        let mic_picker = NSPopUpButton::new(mtm);
        mic_picker.setBordered(false);
        mic_picker.setControlSize(NSControlSize::Small);
        mic_picker.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        mic_picker.addItemWithTitle(&string("Default microphone"));
        if let Some(name) = &chosen_mic {
            mic_picker.addItemWithTitle(&string(name));
            mic_picker.selectItemAtIndex(1);
        }
        mic_picker.setTag(MIC_INPUT);
        description(&mic_picker, "Microphone input");
        mic_picker.setToolTip(Some(&string("Choose a microphone for Voice")));
        unsafe {
            mic_picker.setTarget(Some(target.as_ref()));
            mic_picker.setAction(Some(sel!(action:)));
        }
        if let Some(menu) = mic_picker.menu() {
            menu.setDelegate(Some(ProtocolObject::from_ref(target)));
        }
        root.addSubview(&mic_picker);
        let microphone = button("Stop voice", Some("stop.fill"), VOICE, target.as_ref(), mtm);
        root.addSubview(&microphone);
        let mute_mic = button(
            "Mute mic",
            Some("mic.slash"),
            MUTE_MIC,
            target.as_ref(),
            mtm,
        );
        mute_mic.setToolTip(Some(&string("Mute the microphone")));
        root.addSubview(&mute_mic);
        let voice_meter = views::SpectrumMeter::new(rect(0.0, 0.0, 120.0, 8.0), mtm);
        voice_meter.setHidden(true);
        description(&voice_meter, "Microphone input level");
        root.addSubview(&voice_meter);

        let live = Timeline::new(mtm);
        let archive = Timeline::new_archive(mtm);
        root.addSubview(&live.scroll);
        root.addSubview(&archive.scroll);
        let welcome = views::AskWelcomeView::new(
            [STARTER_SOLAR, STARTER_OPENUI, STARTER_TASKS, STARTER_FILE],
            target.as_ref(),
            mtm,
        );
        root.addSubview(&welcome.scroll);
        let empty = label("Ask a question or attach a file.", 14.0, false, mtm);
        empty.setAlignment(NSTextAlignment::Center);
        empty.setTextColor(Some(&NSColor::secondaryLabelColor()));
        root.addSubview(&empty);

        let composer_surface = views::NeonSurface::new(views::NeonStyle::Chrome, 16.0, mtm);
        composer_surface.enable_hover();
        root.addSubview(&composer_surface);

        let input = NSTextField::new(mtm);
        input.setEditable(true);
        input.setSelectable(true);
        input.setBezeled(false);
        input.setBordered(false);
        input.setDrawsBackground(false);
        input.setFocusRingType(NSFocusRingType::None);
        input.setFont(Some(&NSFont::systemFontOfSize(14.0)));
        input.setUsesSingleLineMode(false);
        input.setTag(SEND);
        description(&input, "Message");
        unsafe {
            input.setTarget(Some(target.as_ref()));
            input.setAction(Some(sel!(action:)));
            input.setDelegate(Some(ProtocolObject::from_ref(target)));
        }
        root.addSubview(&input);

        let attach = button("", Some("paperclip"), ATTACH, target.as_ref(), mtm);
        views::set_ghost_button(&attach, true);
        description(&attach, "Attach a local file");
        let composer_voice = button("Voice", Some("mic.fill"), VOICE, target.as_ref(), mtm);
        views::set_ghost_button(&composer_voice, true);
        description(&composer_voice, "Start voice session");
        composer_voice.setToolTip(Some(&string("Start voice session")));
        root.addSubview(&composer_voice);
        let notes_button = button("Notes", Some("doc.text"), NOTES_MENU, target.as_ref(), mtm);
        views::set_ghost_button(&notes_button, true);
        description(&notes_button, "Open saved note");
        notes_button.setToolTip(Some(&string("Open a saved note")));
        root.addSubview(&notes_button);
        attach.setToolTip(Some(&string("Attach a local file (⌘O)")));
        attach.setKeyEquivalent(&string("o"));
        attach.setKeyEquivalentModifierMask(NSEventModifierFlags::Command);
        let remove = button("", Some("xmark"), REMOVE, target.as_ref(), mtm);
        description(&remove, "Remove attachment");
        let send = button("Ask", Some("arrow.up"), SEND, target.as_ref(), mtm);
        let cancel = button("Cancel", Some("xmark"), CANCEL, target.as_ref(), mtm);
        cancel.setImagePosition(NSCellImagePosition::NoImage);
        let capture = button("Record", Some("mic"), CAPTURE, target.as_ref(), mtm);
        capture.setToolTip(Some(&string(
            "Start a manual turn when automatic listening misses speech.",
        )));
        root.addSubview(&capture);
        let copy = button(
            "Copy",
            Some("document.on.document"),
            COPY,
            target.as_ref(),
            mtm,
        );
        copy.setKeyEquivalent(&string("c"));
        copy.setKeyEquivalentModifierMask(
            NSEventModifierFlags::Command | NSEventModifierFlags::Shift,
        );
        let more_surface = views::NeonSurface::new(views::NeonStyle::Chrome, 14.0, mtm);
        more_surface.enable_hover();
        root.addSubview(&more_surface);
        let more = NSPopUpButton::initWithFrame_pullsDown(
            NSPopUpButton::alloc(mtm),
            rect(0.0, 0.0, 0.0, CONTROL_HEIGHT),
            true,
        );
        more.setBordered(false);
        more.addItemWithTitle(&string("More"));
        description(&more, "More actions");
        let memory_option = NSMenuItem::new(mtm);
        memory_option.setTitle(&string("Saved memories only"));
        memory_option.setToolTip(Some(&string(
            "Use saved memories for the next typed question. Read-only.",
        )));
        memory_option.setTag(ASK_SAVED_MEMORIES);
        let appearance_system = NSMenuItem::new(mtm);
        appearance_system.setTitle(&string("System"));
        appearance_system.setTag(command_palette::APPEARANCE_SYSTEM);
        let appearance_light = NSMenuItem::new(mtm);
        appearance_light.setTitle(&string("Light"));
        appearance_light.setTag(command_palette::APPEARANCE_LIGHT);
        let appearance_dark = NSMenuItem::new(mtm);
        appearance_dark.setTitle(&string("Dark"));
        appearance_dark.setTag(command_palette::APPEARANCE_DARK);
        if let Some(menu) = more.menu() {
            let settings = NSMenu::new(mtm);
            settings.setAutoenablesItems(false);
            let settings_item = NSMenuItem::new(mtm);
            settings_item.setTitle(&string("Settings"));
            let appearance_menu = NSMenu::new(mtm);
            appearance_menu.setAutoenablesItems(false);
            let appearance_item = NSMenuItem::new(mtm);
            appearance_item.setTitle(&string("Appearance"));
            unsafe {
                memory_option.setTarget(Some(target.as_ref()));
                memory_option.setAction(Some(sel!(workspaceMenuAction:)));
                settings.addItem(&memory_option);
                let dossier = NSMenuItem::new(mtm);
                dossier.setTitle(&string("Dossiers & Swarm…"));
                dossier.setTag(DOSSIER_SETTINGS);
                dossier.setTarget(Some(target.as_ref()));
                dossier.setAction(Some(sel!(workspaceMenuAction:)));
                settings.addItem(&dossier);
                let models = NSMenuItem::new(mtm);
                models.setTitle(&string("Models & Benchmarks…"));
                models.setTag(MODELS_SETTINGS);
                models.setTarget(Some(target.as_ref()));
                models.setAction(Some(sel!(workspaceMenuAction:)));
                settings.addItem(&models);
                let network = NSMenuItem::new(mtm);
                network.setTitle(&string("Network…"));
                network.setTag(NETWORK_SETTINGS);
                network.setTarget(Some(target.as_ref()));
                network.setAction(Some(sel!(workspaceMenuAction:)));
                settings.addItem(&network);
                settings_item.setSubmenu(Some(&settings));
                menu.addItem(&settings_item);

                for item in [&appearance_system, &appearance_light, &appearance_dark] {
                    item.setTarget(Some(target.as_ref()));
                    item.setAction(Some(sel!(workspaceMenuAction:)));
                    appearance_menu.addItem(item);
                }
                appearance_item.setSubmenu(Some(&appearance_menu));
                menu.addItem(&appearance_item);
            }
            for (title, tag) in [
                ("Command Palette…", command_palette::COMMAND_PALETTE),
                ("Memory & Context Capsule…", MEMORY_INSPECTOR),
                ("Getting started", GETTING_STARTED),
                ("Workspace (EdgeEver)…", WORKSPACE_PANEL),
                ("System overview…", SYSTEM_OVERVIEW),
                ("Diagnostics", DIAGNOSTICS),
                ("Quit Fluxibri", QUIT),
            ] {
                let item = NSMenuItem::new(mtm);
                item.setTitle(&string(title));
                item.setTag(tag);
                unsafe {
                    item.setTarget(Some(target.as_ref()));
                    item.setAction(Some(sel!(workspaceMenuAction:)));
                }
                menu.addItem(&item);
            }
        }
        let appearance_items = [appearance_system, appearance_light, appearance_dark];
        root.addSubview(&more);
        let refresh = button("", Some("arrow.clockwise"), REFRESH, target.as_ref(), mtm);
        description(&refresh, "Refresh");
        refresh.setToolTip(Some(&string("Refresh this list")));
        let recover = button("Resume work", None, RECOVER, target.as_ref(), mtm);
        let continue_ask = button(
            "Continue in Ask",
            Some("arrow.right"),
            CONTINUE_IN_ASK,
            target.as_ref(),
            mtm,
        );
        description(&continue_ask, "Continue conversation in Ask");
        continue_ask.setToolTip(Some(&string(
            "Load this conversation in Ask and continue",
        )));
        let delete_record = button("Delete", Some("trash"), DELETE_RECORD, target.as_ref(), mtm);
        description(&delete_record, "Delete");
        let attachment_surface = views::NeonSurface::new(views::NeonStyle::Chrome, 12.0, mtm);
        attachment_surface.enable_hover();
        root.addSubview(&attachment_surface);
        for view in [
            &attach,
            &remove,
            &send,
            &cancel,
            &copy,
            &refresh,
            &recover,
            &continue_ask,
            &delete_record,
        ] {
            root.addSubview(view);
        }

        let preview = NSImageView::new(mtm);
        preview.setImageScaling(NSImageScaling::ScaleProportionallyDown);
        root.addSubview(&preview);
        let preview_title = label("", 12.0, true, mtm);
        preview_title.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        root.addSubview(&preview_title);
        let preview_kind = label("", 11.0, false, mtm);
        preview_kind.setTextColor(Some(&NSColor::secondaryLabelColor()));
        preview_kind.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        root.addSubview(&preview_kind);
        let activity = ActivityCard::new(mtm);
        root.addSubview(&activity.surface);
        let notice = Notice::new_banner(mtm);
        if let Some(surface) = &notice.surface {
            root.addSubview(surface);
        }
        root.addSubview(&notice.scroll);

        let conv_search_surface = views::NeonSurface::new(views::NeonStyle::Chrome, 12.0, mtm);
        conv_search_surface.enable_hover();
        root.addSubview(&conv_search_surface);
        let conv_search_icon = NSImageView::new(mtm);
        conv_search_icon.setImageScaling(NSImageScaling::ScaleProportionallyDown);
        if let Some(glass) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string("magnifyingglass"),
            None,
        ) {
            let cfg = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                12.0,
                unsafe { NSFontWeightMedium },
                NSImageSymbolScale::Small,
            );
            let styled = glass.imageWithSymbolConfiguration(&cfg).unwrap_or(glass);
            conv_search_icon.setImage(Some(&styled));
        }
        conv_search_icon.setContentTintColor(Some(&NSColor::secondaryLabelColor()));
        root.addSubview(&conv_search_icon);
        let conv_search = NSTextField::new(mtm);
        conv_search.setEditable(true);
        conv_search.setSelectable(true);
        conv_search.setBezeled(false);
        conv_search.setBordered(false);
        conv_search.setDrawsBackground(false);
        conv_search.setFocusRingType(NSFocusRingType::None);
        conv_search.setFont(Some(&NSFont::systemFontOfSize(12.5)));
        conv_search.setUsesSingleLineMode(true);
        conv_search.setPlaceholderString(Some(&string("Filter conversations…")));
        description(&conv_search, "Filter conversations");
        unsafe {
            conv_search.setDelegate(Some(ProtocolObject::from_ref(target)));
        }
        root.addSubview(&conv_search);
        let conv_search_clear = button(
            "",
            Some("xmark.circle.fill"),
            CONV_SEARCH_CLEAR,
            target.as_ref(),
            mtm,
        );
        views::set_ghost_button(&conv_search_clear, true);
        description(&conv_search_clear, "Clear conversation filter");
        conv_search_clear.setToolTip(Some(&string("Clear filter")));
        root.addSubview(&conv_search_clear);

        let task_filter = views::NeonTabBar::new(
            &["All", "Waiting", "Done"],
            TASK_FILTER,
            target.as_ref(),
            mtm,
        );
        description(&task_filter, "Filter tasks by status");
        root.addSubview(&task_filter);

        let records_list_surface =
            views::NeonSurface::new(views::NeonStyle::AssistantBubble, 14.0, mtm);
        records_list_surface.enable_hover();
        root.addSubview(&records_list_surface);
        let records_scroll = NSScrollView::new(mtm);
        records_scroll.setDrawsBackground(false);
        records_scroll.setHasVerticalScroller(true);
        records_scroll.setAutohidesScrollers(true);
        records_scroll.setBorderType(NSBorderType::NoBorder);
        records_scroll.contentView().setDrawsBackground(false);
        description(&records_scroll, "Saved items list");
        let records_doc = Canvas::new(rect(0.0, 0.0, views::CONTENT, 64.0), mtm);
        records_scroll.setDocumentView(Some(&records_doc));
        root.addSubview(&records_scroll);
        let records_empty_label = label("", 12.0, false, mtm);
        records_empty_label.setAlignment(NSTextAlignment::Center);
        records_empty_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        records_empty_label.setHidden(true);
        root.addSubview(&records_empty_label);

        let socket = configured_socket();
        let model3d = model3d::Workspace::new(&root, target.as_ref(), mtm);
        views::set_ghost_button(&model3d.button, true);
        let dropzone = views::DropzoneOverlay::new(mtm);
        root.addSubview(&dropzone);
        let palette = command_palette::CommandPalette::new(mtm);
        root.addSubview(palette.view());
        let saved_appearance = AppearanceMode::from_defaults();
        let mut app = Self {
            mtm,
            delegate: target.retain(),
            socket,
            status_item,
            window,
            dossier: None,
            models: None,
            memory_inspector: None,
            network: None,
            system: None,
            last_workspace_url: None,
            last_workspace_memo: None,
            root,
            width: WIDTH,
            height,
            window_title,
            energy_bar,
            energy_logo,
            energy_dot,
            energy,
            energy_values,
            energy_chevron,
            energy_hit,
            energy_title: String::new(),
            energy_readings: String::new(),
            energy_reason: None,
            energy_pv_w: None,
            energy_surplus_w: None,
            energy_battery_soc: None,
            energy_mode: None,
            energy_simulated: false,
            energy_burst: None,
            energy_tone: EnergyTone::Checking,
            cluster_summary: None,
            menu_voice_active: std::cell::Cell::new(false),
            navigation,
            new_chat,
            models_button,
            palette_button,
            more_surface,
            voice_card,
            voice_title,
            voice_status,
            voice_synthesis,
            voice_meter,
            microphone,
            composer_voice,
            mute_mic,
            mic_picker,
            capture,
            chosen_mic,
            welcome,
            empty,
            composer_surface,
            input,
            send,
            send_label: "Ask".into(),
            send_is_stop: false,
            attach,
            notes_button,
            remove,
            cancel,
            preview,
            attachment_surface,
            preview_title,
            preview_kind,
            activity,
            notice,
            notice_text: String::new(),
            feedback_epoch: 0,
            ask_epoch: 0,
            activity_tick_scheduled: false,
            copy,
            more,
            memory_option,
            appearance_mode: saved_appearance,
            appearance_items,
            dropzone,
            palette,
            conv_search_surface,
            conv_search_icon,
            conv_search,
            conv_search_clear,
            task_filter,
            records_list_surface,
            records_scroll,
            records_doc,
            records_empty_label,
            record_row_buttons: Vec::new(),
            refresh,
            recover,
            continue_ask,
            delete_record,
            delete_record_symbol: "trash",
            live,
            archive,
            tab: Tab::Ask,
            busy: false,
            active_ask_request_id: None,
            ask_cancelling: false,
            progress: Progress::default(),
            polling_status: false,
            quitting: false,
            draft: None,
            document: None,
            pending: None,
            memory_only: false,
            clarification: None,
            conversation: None,
            ask_draft: String::new(),
            task_draft: String::new(),
            receipt_files: Vec::new(),
            ask_copy: String::new(),
            copy_text: String::new(),
            ask_notes: Vec::new(),
            note_links: Vec::new(),
            conversations_items: Vec::new(),
            conv_filter_query: String::new(),
            filtered_conv_indices: Vec::new(),
            task_items: Vec::new(),
            task_filter_mode: TaskFilter::All,
            filtered_task_indices: Vec::new(),
            selected_record_id: None,
            selected_conversation: None,
            pending_notice: None,
            recovery: None,
            voice: None,
            phase: VoicePhase::default(),
            idle_voice_detail: None,
            pi_missing: false,
            voice_route_missing: false,
            persona: "Fluxibri".into(),
            spoken_reply: String::new(),
            photo: None,
            model3d,
            map_loading: false,
            map_window: None,
            maps_available: None,
            map_preview_loading: false,
            pending_map_preview: None,
        };
        app.apply_appearance(saved_appearance, false);
        app.set_energy(
            "Checking Fluxibri…",
            "",
            None,
            None,
            None,
            EnergyTone::Checking,
        );
        app.layout();
        app
    }

    fn toggle(&mut self, target: &Delegate) {
        let native = NSApplication::sharedApplication(self.mtm);
        if native
            .currentEvent()
            .is_some_and(|event| event.modifierFlags().contains(NSEventModifierFlags::Option))
        {
            if self.photo.is_some() && self.tab == Tab::Ask && self.workspace_visible() {
                self.close_booth();
            } else {
                self.open_booth(target);
            }
            return;
        }
        if native.isActive() && self.window.isKeyWindow() && self.window.attachedSheet().is_none() {
            self.pause_camera();
            self.activity.set_animating(false);
            self.window.orderOut(None);
            return;
        }
        self.reveal();
        self.status();
        self.poll_model3d();
    }

    fn open_booth(&mut self, target: &Delegate) -> bool {
        if self.busy || self.voice.is_some() {
            return false;
        }
        if self.tab != Tab::Ask {
            self.navigation.setSelectedSegment(0);
            self.change_tab();
        }
        if self.photo.is_none() {
            match photo::Booth::new(target, self.mtm, self.socket.clone()) {
                Ok(mut booth) => {
                    if let Some(window) = self.root.window() {
                        window.makeFirstResponder(None);
                    }
                    booth.set_width(views::inline_width_for(self.content_width()));
                    self.live.set_inline(Some(booth.view()));
                    self.photo = Some(booth);
                }
                Err(error) => {
                    self.reveal();
                    self.feedback(&error);
                    return false;
                }
            }
        }
        self.feedback("");
        self.layout();
        if !self.workspace_visible() {
            self.reveal();
        }
        self.live.fit_inline(true);
        true
    }

    fn close_booth(&mut self) {
        if let Some(booth) = self.photo.take() {
            self.live.set_inline(None);
            booth.close();
            self.layout();
            self.focus();
        }
    }

    fn pause_camera(&mut self) {
        if let Some(booth) = &mut self.photo {
            booth.stop_preview();
            self.live.fit_inline(false);
        }
    }

    fn reveal(&mut self) {
        show_window(&self.window, self.mtm);
        self.focus();
        self.sync_activity_timer();
    }

    fn workspace_visible(&self) -> bool {
        self.window.isVisible() && !self.window.isMiniaturized()
    }

    fn window_is_exposed(&self) -> bool {
        self.workspace_visible()
            && self
                .window
                .occlusionState()
                .contains(NSWindowOcclusionState::Visible)
    }

    fn sync_activity_timer(&mut self) {
        if (self.busy || self.voice.is_some())
            && self.activity.is_active()
            && self.window_is_exposed()
        {
            self.activity.set_animating(true);
            if !self.activity_tick_scheduled {
                self.activity_tick_scheduled = true;
                self.activity.tick(Instant::now());
                post_after(
                    Duration::from_millis(200),
                    Incoming::ActivityTick(self.ask_epoch),
                );
            }
        } else {
            self.activity.set_animating(false);
        }
    }

    fn start_voice_activity(&mut self, opening: &str) {
        let now = Instant::now();
        self.activity.start_voice(opening, now);
        if let Some(cluster) = &self.cluster_summary {
            self.activity
                .set_cluster_badges(cluster.compact_label(), cluster.short_label(), now);
        }
        if let Some(secs) = self.phase.grant_seconds {
            self.activity.apply_event(
                &json!({
                    "kind": "grant",
                    "seconds": secs,
                    "tts_tier": self.phase.grant_tts_tier,
                }),
                now,
            );
        }
        if let Some(voice) = &self.phase.speech_voice {
            self.activity.apply_event(
                &json!({
                    "kind": "tts",
                    "tier": voice.tier(),
                    "model": voice.model,
                    "fallback": false,
                }),
                now,
            );
        }
        self.ask_epoch = self.ask_epoch.wrapping_add(1);
        self.activity_tick_scheduled = false;
        self.sync_activity_timer();
    }

    fn stop_voice_activity(&mut self) {
        self.ask_epoch = self.ask_epoch.wrapping_add(1);
        self.activity_tick_scheduled = false;
        self.activity.stop();
    }

    fn editor(&self) -> Option<&NSTextField> {
        (self.input.isEnabled() && !self.input.isHidden()).then_some(&self.input)
    }

    fn focus(&self) {
        if let Some(editor) = self.editor()
            && let Some(window) = self.root.window()
        {
            window.makeFirstResponder(Some(editor));
            self.set_composer_focused(true);
        }
    }

    fn is_conv_search_notification(&self, note: &NSNotification) -> bool {
        note.object().is_some_and(|obj| {
            std::ptr::eq(
                Retained::as_ptr(&obj).cast::<AnyObject>(),
                Retained::as_ptr(&self.conv_search).cast::<AnyObject>(),
            )
        })
    }

    fn on_text_focus(&self, note: &NSNotification, focused: bool) {
        if let Some(inspector) = &self.memory_inspector
            && inspector.is_search_notification(note)
        {
            inspector.set_search_focused(focused);
            return;
        }
        if self.is_conv_search_notification(note) {
            let active = focused && !self.conv_search.isHidden() && self.conv_search.isEnabled();
            self.conv_search_surface.set_focused(active);
        } else {
            self.set_composer_focused(focused);
        }
    }

    fn on_text_changed(&mut self, note: &NSNotification) {
        if let Some(inspector) = &mut self.memory_inspector
            && inspector.is_search_notification(note)
        {
            inspector.on_search_changed();
            return;
        }
        if self.is_conv_search_notification(note) {
            self.on_conv_search_changed();
        } else {
            self.update_send_state();
        }
    }

    pub(crate) fn on_conv_search_changed(&mut self) {
        let next = self
            .conv_search
            .currentEditor()
            .map_or_else(
                || self.conv_search.stringValue().to_string(),
                |editor| editor.string().to_string(),
            );
        if self.conv_filter_query != next {
            self.conv_filter_query = next;
            self.rebuild_records_list();
            self.layout();
        }
    }

    fn set_composer_focused(&self, focused: bool) {
        let active = focused && !self.input.isHidden() && self.input.isEnabled();
        self.composer_surface.set_focused(active);
        if active
            && let Some(editor) = self.input.currentEditor()
            && let Ok(text_view) = editor.downcast::<NSTextView>()
        {
            text_view.setInsertionPointColor(Some(&views::link_color()));
        }
    }

    fn redraw_for_backing_change(&mut self) {
        self.root.setNeedsDisplay(true);
        for child in self.root.subviews().iter() {
            child.setNeedsDisplay(true);
        }
        self.layout();
    }

    fn column(&self) -> (f64, f64) {
        views::column_frame(self.width)
    }

    fn content_width(&self) -> f64 {
        self.column().1
    }

    fn command_context(&self) -> command_palette::CommandContext {
        command_palette::CommandContext {
            voice_active: self.voice.is_some(),
            model3d_mode: self.model3d.mode,
            model3d_available: self.model3d.available,
            memory_only: self.memory_only,
            active_tab: match self.tab {
                Tab::Ask => 0,
                Tab::Conversations => 1,
                Tab::Tasks => 2,
            },
            appearance_mode: self.appearance_mode as u8,
        }
    }

    pub(crate) fn open_palette(&mut self, animate: bool) {
        let ctx = self.command_context();
        self.palette.open(&ctx, self.width, self.height, animate);
    }

    pub(crate) fn close_palette(&mut self, animate: bool) {
        if self.palette.is_open() {
            self.palette.close(animate);
            self.focus();
        }
    }

    fn toggle_palette(&mut self) {
        if self.palette.is_open() {
            self.close_palette(true);
        } else {
            self.open_palette(true);
        }
    }

    pub(crate) fn set_dropzone_visible(&self, visible: bool, animate: bool) {
        self.dropzone.setFrame(rect(0.0, 0.0, self.width, self.height));
        self.dropzone.set_visible(visible, animate);
    }

    pub(crate) fn apply_appearance(&mut self, mode: AppearanceMode, persist: bool) {
        self.appearance_mode = mode;
        if persist {
            let prefs = NSUserDefaults::standardUserDefaults();
            let key = string(APPEARANCE_PREFERENCE);
            let value = string(mode.pref_value());
            unsafe {
                prefs.setObject_forKey(Some(value.as_ref()), &key);
            }
        }
        let native = NSApplication::sharedApplication(self.mtm);
        let appearance = match mode {
            AppearanceMode::System => None,
            AppearanceMode::Light => {
                NSAppearance::appearanceNamed(unsafe { NSAppearanceNameAqua })
            }
            AppearanceMode::Dark => {
                NSAppearance::appearanceNamed(unsafe { NSAppearanceNameDarkAqua })
            }
        };
        native.setAppearance(appearance.as_deref());
        for (idx, item) in self.appearance_items.iter().enumerate() {
            item.setState(if idx == mode as usize {
                NSControlStateValueOn
            } else {
                NSControlStateValueOff
            });
        }
        // Sync open EdgeEver workspace window live when native library exposes the symbol.
        workspace_panel::set_appearance(mode.as_i32());
        for window in native.windows().iter() {
            if let Some(view) = window.contentView() {
                view.setNeedsDisplay(true);
            }
        }
        self.root.setNeedsDisplay(true);
        for child in self.root.subviews().iter() {
            child.setNeedsDisplay(true);
        }
    }

    fn metrics(&self) -> LayoutMetrics {
        let t = ((self.height - 350.0) / 90.0).clamp(0.0, 1.0);
        let lerp = |a: f64, b: f64| (a + (b - a) * t).round();
        let titlebar_y = lerp(28.0, 32.0);
        let energy_h = lerp(28.0, 36.0);
        let v_gap = lerp(6.0, 12.0);
        let workspace_y = titlebar_y + energy_h + v_gap;
        let nav_h = lerp(28.0, 34.0);
        let voice_top = workspace_y + nav_h + v_gap;
        LayoutMetrics {
            titlebar_y,
            energy_h,
            workspace_y,
            nav_h,
            voice_top,
            v_gap,
            voice_active_h: lerp(84.0, 92.0),
            composer_pad: lerp(3.0, 6.0),
            bottom_inset: lerp(16.0, 20.0),
            activity_h: lerp(50.0, 58.0),
        }
    }

    fn sync_window_size(&mut self) {
        let size = self
            .window
            .contentView()
            .map_or_else(|| self.root.frame().size, |view| view.frame().size);
        self.set_size(size.width, size.height);
    }

    pub(crate) fn set_size(&mut self, width: f64, height: f64) {
        let width = width.max(MIN_WIDTH);
        let height = height.max(MIN_HEIGHT);
        if (self.width - width).abs() < 0.5 && (self.height - height).abs() < 0.5 {
            return;
        }
        self.width = width;
        self.height = height;
        self.root.setFrame(rect(0.0, 0.0, width, height));
        self.root.setNeedsDisplay(true);
        self.relayout_energy();
        if !self.notice_text.is_empty() {
            let content = self.content_width();
            self.notice.set(&self.notice_text, content);
        }
        self.layout();
    }

    fn ask_in_flight(&self) -> bool {
        self.busy
            && self.voice.is_none()
            && (self.active_ask_request_id.is_some() || self.activity.is_active())
    }

    fn selected_task_entry(&self) -> Option<&TaskEntry> {
        let selected = self.selected_record_id.as_deref()?;
        self.task_items.iter().find(|item| item.id == selected)
    }

    fn has_active_records(&self) -> bool {
        match self.tab {
            Tab::Conversations => !self.conversations_items.is_empty(),
            Tab::Tasks => !self.task_items.is_empty(),
            Tab::Ask => false,
        }
    }

    fn list_card_height(&self, wide_split: bool, available: f64) -> f64 {
        if wide_split {
            return available.max(80.0);
        }
        let max_h = if self.tab == Tab::Conversations {
            150.0
        } else {
            124.0
        };
        let min_h = if self.tab == Tab::Conversations {
            54.0
        } else {
            46.0
        };
        let target = if self.tab == Tab::Conversations {
            let count = self.filtered_conv_indices.len().clamp(1, 3) as f64;
            count * 42.0 + (count - 1.0) * 4.0 + 14.0
        } else {
            let count = self.filtered_task_indices.len().clamp(1, 3) as f64;
            count * 34.0 + (count - 1.0) * 4.0 + 12.0
        };
        let cap_ratio = if self.tab == Tab::Conversations {
            0.52
        } else {
            0.46
        };
        let cap = (available * cap_ratio).max(min_h).min(max_h);
        target.clamp(min_h, cap)
    }

    fn layout(&mut self) {
        let m = self.metrics();
        let ask = self.tab == Tab::Ask;
        let conversations = self.tab == Tab::Conversations;
        let tasks = self.tab == Tab::Tasks;
        let photo = ask && self.photo.is_some();
        let active_voice = self.voice.is_some() && ask;
        let show_voice = active_voice && !photo;
        let voice_height = self.voice_card_height();
        let editor = tasks || (ask && !active_voice && !photo);
        let free = !self.busy && self.voice.is_none();
        let attachment = self
            .draft
            .as_ref()
            .filter(|_| ask && !active_voice && !photo);
        let receipts = tasks && self.receipt_files.len() == 2;
        let clarifying = ask && self.clarification.is_some();
        let memory = ask && self.memory_only;
        let design = ask && self.model3d.mode && !clarifying;
        let model3d_button =
            editor && ask && !clarifying && !memory && (self.model3d.available || design);
        let show_composer_voice = editor && ask && !clarifying && !memory;
        let (left, content) = self.column();
        let right = left + content;
        let wide_split = conversations && self.width >= WIDE_SPLIT_BREAKPOINT;
        self.relayout_energy();
        self.window_title.setFrame(rect(
            ((self.width - 140.0) / 2.0).floor().max(84.0),
            ((m.titlebar_y - 17.0) / 2.0).floor().max(6.0),
            140.0,
            17.0,
        ));

        let has_selected_record = self.selected_record().is_some();
        let selected_task = self.selected_task_entry().cloned();
        let show_conv_actions = conversations && self.has_active_records() && has_selected_record;
        let show_task_delete = tasks
            && has_selected_record
            && self.model3d.task.is_none()
            && selected_task.as_ref().is_none_or(|meta| !meta.is_model3d);
        let show_notes = !self.note_links.is_empty();
        let show_ask_notes = ask && show_notes && editor && !clarifying && !memory;
        let show_conv_notes = conversations && show_notes;
        let show_recovery = conversations && self.recovery.is_some();
        let show_copy = !ask && !self.copy_text.is_empty();
        // Zero orphan gray footer bar in Ask! Footer only appears for Conversations/Tasks actions.
        let show_footer = !ask && (show_copy || show_conv_actions || show_conv_notes);
        let footer = self.height - m.bottom_inset - CONTROL_HEIGHT;
        let notice_bottom = if show_footer {
            footer - m.v_gap
        } else {
            self.height - m.bottom_inset
        };
        let composer_height = if receipts {
            RECEIPT_COMPOSER_HEIGHT
        } else {
            CONTROL_HEIGHT
        };
        let composer_pad = if editor && !receipts { m.composer_pad } else { 0.0 };
        let tray_height = if attachment.is_some() {
            ATTACHMENT_TRAY_HEIGHT + m.v_gap
        } else {
            0.0
        };
        let activity_height = if ask && self.activity.is_active() {
            self.activity.desired_height(m.activity_h)
        } else {
            0.0
        };
        let picker_y = m.voice_top;
        let list_y = picker_y + CONTROL_HEIGHT + m.v_gap;
        let card_y = if photo || (ask && !show_voice) {
            m.voice_top
        } else if show_voice {
            m.voice_top + voice_height + m.v_gap
        } else {
            list_y
        };

        // Clamp long notices cleanly at compact/minimum window heights so the timeline stays readable
        // and the notice scrolls cleanly without clipping a line mid-glyph.
        if !self.notice_text.is_empty() {
            let min_timeline = if self.height <= MIN_HEIGHT + 2.0 {
                64.0
            } else {
                84.0
            };
            let composer_block = if editor {
                composer_height + 2.0 * composer_pad + m.v_gap
            } else {
                0.0
            };
            let activity_block = if activity_height > 0.0 {
                activity_height + m.v_gap
            } else {
                0.0
            };
            let pad = self.notice.vertical_padding();
            let available = (notice_bottom
                - card_y
                - min_timeline
                - composer_block
                - tray_height
                - activity_block
                - m.v_gap)
                .clamp(
                    self.notice.line_advance() + pad + 3.0,
                    3.0 * self.notice.line_advance() + pad + 3.0,
                );
            self.notice
                .set_limited(&self.notice_text, content, available, false);
        }

        let notice_top = notice_bottom - self.notice.height();
        let composer_gap = if self.notice.height() > 0.0 { m.v_gap } else { 0.0 };
        let composer = notice_top - composer_gap - composer_pad - composer_height;
        let composer_top = composer - composer_pad;
        let activity_top = if editor {
            composer_top - tray_height - if activity_height > 0.0 { activity_height + m.v_gap } else { 0.0 }
        } else {
            notice_top - composer_gap - activity_height
        };
        let bottom = if activity_height > 0.0 {
            activity_top - m.v_gap
        } else if editor {
            composer_top - tray_height - m.v_gap
        } else {
            notice_top
        };

        // Top controls & interactive list card for Conversations / Tasks.
        self.conv_search_surface.setHidden(!conversations);
        self.conv_search_icon.setHidden(!conversations);
        self.conv_search.setHidden(!conversations);
        self.conv_search.setEnabled(free && conversations);
        let has_query = !self.conv_filter_query.is_empty();
        self.conv_search_clear
            .setHidden(!conversations || !has_query);
        self.conv_search_clear.setEnabled(free && has_query);
        self.task_filter.setHidden(!tasks);
        self.task_filter.setEnabled(free && tasks);
        self.records_list_surface.setHidden(ask);
        self.records_scroll.setHidden(ask);
        self.refresh.setHidden(ask);
        self.refresh.setEnabled(free);

        let mut archive_x = left;
        let mut archive_w = content;
        let mut archive_top = card_y;

        if conversations {
            let search_right = if wide_split {
                left + WIDE_SPLIT_LIST_WIDTH
            } else {
                right
            };
            let mut row = ControlRow::new(left, search_right, picker_y);
            row.trailing(&self.refresh);
            let slot = row.remaining();
            let search_frame = rect(
                slot.origin.x,
                picker_y,
                slot.size.width.max(100.0),
                CONTROL_HEIGHT,
            );
            self.conv_search_surface.setFrame(search_frame);
            self.conv_search_icon.setFrame(rect(
                search_frame.origin.x + 9.0,
                search_frame.origin.y + 7.0,
                14.0,
                14.0,
            ));
            let clear_w = if has_query { 24.0 } else { 0.0 };
            if has_query {
                self.conv_search_clear.setFrame(rect(
                    search_frame.max().x - clear_w - 2.0,
                    search_frame.origin.y + 2.0,
                    clear_w,
                    CONTROL_HEIGHT - 4.0,
                ));
            }
            self.conv_search.setFrame(rect(
                search_frame.origin.x + 28.0,
                search_frame.origin.y + 5.0,
                (search_frame.size.width - 34.0 - clear_w).max(40.0),
                18.0,
            ));

            let list_avail = (bottom - list_y).max(60.0);
            let list_h = self.list_card_height(wide_split, list_avail);
            let list_w = if wide_split {
                WIDE_SPLIT_LIST_WIDTH
            } else {
                content
            };
            let list_frame = rect(left, list_y, list_w, list_h);
            self.records_list_surface.setFrame(list_frame);
            let inner_list = rect(
                list_frame.origin.x + 6.0,
                list_frame.origin.y + 6.0,
                (list_frame.size.width - 12.0).max(60.0),
                (list_frame.size.height - 12.0).max(32.0),
            );
            self.records_scroll.setFrame(inner_list);
            self.layout_record_rows(inner_list.size.width);

            if wide_split {
                archive_x = left + WIDE_SPLIT_LIST_WIDTH + WIDE_SPLIT_GAP;
                archive_w = (content - WIDE_SPLIT_LIST_WIDTH - WIDE_SPLIT_GAP).max(200.0);
                archive_top = if show_recovery {
                    picker_y + CONTROL_HEIGHT + m.v_gap
                } else {
                    picker_y
                };
            } else {
                archive_x = left;
                archive_w = content;
                archive_top = list_frame.max().y + m.v_gap;
                if show_recovery {
                    archive_top += CONTROL_HEIGHT + m.v_gap;
                }
            }
        } else if tasks {
            let mut picker_row = ControlRow::new(left, right, picker_y);
            picker_row.trailing(&self.refresh);
            if show_task_delete {
                let pending = selected_task
                    .as_ref()
                    .is_some_and(|meta| meta.state == "pending");
                let (title, sym, hint) = if pending {
                    ("Cancel", "xmark", "Cancel queued task")
                } else {
                    ("Remove", "trash", "Remove task from list")
                };
                if self.delete_record_symbol != sym {
                    views::symbol(&self.delete_record, sym);
                    self.delete_record_symbol = sym;
                }
                views::clear_neon_bezel(&self.delete_record, title);
                description(&self.delete_record, hint);
                self.delete_record.setToolTip(Some(&string(hint)));
                self.delete_record.setHidden(false);
                self.delete_record.setEnabled(free);
                picker_row.trailing(&self.delete_record);
            }
            let filter_slot = picker_row.remaining();
            let filter_w = filter_slot.size.width.clamp(168.0, 220.0);
            self.task_filter
                .setFrame(rect(filter_slot.origin.x, picker_y, filter_w, CONTROL_HEIGHT));

            let list_avail = (bottom - list_y).max(52.0);
            let list_h = self.list_card_height(false, list_avail);
            let list_frame = rect(left, list_y, content, list_h);
            self.records_list_surface.setFrame(list_frame);
            let inner_list = rect(
                list_frame.origin.x + 6.0,
                list_frame.origin.y + 6.0,
                (list_frame.size.width - 12.0).max(60.0),
                (list_frame.size.height - 12.0).max(28.0),
            );
            self.records_scroll.setFrame(inner_list);
            self.layout_record_rows(inner_list.size.width);

            archive_x = left;
            archive_w = content;
            archive_top = list_frame.max().y + m.v_gap;
        }

        let show_empty_list_msg = !ask && self.record_row_buttons.is_empty();
        self.records_empty_label.setHidden(!show_empty_list_msg);
        if show_empty_list_msg {
            let sf = self.records_scroll.frame();
            self.records_empty_label.setFrame(rect(
                sf.origin.x + 8.0,
                sf.origin.y + ((sf.size.height - 18.0) / 2.0).floor().max(4.0),
                (sf.size.width - 16.0).max(40.0),
                18.0,
            ));
        }

        let job = match self.model3d_tab().filter(|_| !photo) {
            Some(Tab::Ask) => self.model3d.ask.as_ref(),
            Some(Tab::Tasks) => self.model3d.task.as_ref(),
            _ => None,
        };
        let stale = job.is_some_and(|job| self.model3d.poll_unavailable.as_ref() == Some(&job.id));
        let min_chat = if self.height <= 360.0 { 52.0 } else { 72.0 };
        let detail_room = bottom - archive_top - CONTROL_HEIGHT - GAP - min_chat;
        let model3d_h = self
            .model3d
            .card
            .place_at(job, left, archive_top, free, content, detail_room, stale);
        let top = archive_top + model3d_h;
        self.activity.surface.setHidden(activity_height == 0.0);
        if activity_height > 0.0 {
            self.activity
                .place_with_height(left, activity_top, content, activity_height);
        }
        self.notice.place(left, notice_top, content);
        let voice_material_attached = self.voice_card.isDescendantOf(&self.root);
        if show_voice && !voice_material_attached {
            self.root.addSubview_positioned_relativeTo(
                &self.voice_card,
                NSWindowOrderingMode::Below,
                Some(&self.voice_title),
            );
        } else if !show_voice && voice_material_attached {
            self.voice_card.removeFromSuperview();
        }
        self.microphone.setHidden(!show_voice);
        if let Some(booth) = &mut self.photo {
            booth.set_width(views::inline_width_for(content));
        }
        let live_viewport = rect(left, top, content, (bottom - top).max(0.0));
        let archive_viewport = rect(archive_x, top, archive_w, (bottom - top).max(0.0));
        let show_welcome = ask
            && !photo
            && !active_voice
            && self.live.is_empty()
            && !design
            && !memory
            && !self.pi_missing;
        let show_empty_label = ask && self.live.is_empty() && !show_welcome;
        self.live.scroll.setHidden(!ask || show_welcome);
        self.archive.scroll.setHidden(ask);
        self.live.resize(live_viewport);
        self.archive.resize(archive_viewport);
        self.welcome.set_hidden(!show_welcome);
        self.welcome.set_enabled(free);
        if show_welcome {
            self.welcome.layout(live_viewport);
        }
        self.empty.setHidden(!show_empty_label);
        self.empty
            .setFrame(rect(left, (top + bottom) / 2.0 - 12.0, content, 24.0));

        self.recover.setHidden(!show_recovery);
        self.recover.setEnabled(free);
        if show_recovery {
            let recover_y = if wide_split {
                picker_y
            } else {
                self.records_list_surface.frame().max().y + m.v_gap
            };
            let recover_right = if wide_split {
                archive_x + archive_w
            } else {
                right
            };
            trailing_button(&self.recover, recover_right, recover_y);
        }

        // Top navigation bar: [ Ask | Conversations | Tasks ]  [ 📝 ]  [ ⚙ Models ]  [ ⌘K ]  [ More ▾ ]
        self.navigation.setEnabled(free);
        if let Some(item) = self.more.itemAtIndex(0) {
            let (title, hint) = if memory {
                ("Memory only", "More actions · Saved memories only")
            } else {
                ("More", "More actions")
            };
            item.setTitle(&string(title));
            description(&self.more, hint);
        }
        let compact_nav = content < 500.0;
        let nav_gap = if content < 470.0 && memory {
            4.0
        } else if compact_nav {
            6.0
        } else {
            GAP
        };
        let wanted_models_title = if compact_nav || (content < 540.0 && memory) {
            ""
        } else {
            "Models"
        };
        if self.models_button.title().to_string() != wanted_models_title {
            self.models_button.setTitle(&string(wanted_models_title));
            self.models_button.setImagePosition(if wanted_models_title.is_empty() {
                NSCellImagePosition::ImageOnly
            } else {
                NSCellImagePosition::ImageLeading
            });
        }
        let more_w = (self.more.fittingSize().width.ceil() + if compact_nav { 14.0 } else { 18.0 }).max(72.0);
        let more_x = right - more_w;
        let more_frame = rect(more_x, m.workspace_y, more_w, m.nav_h);
        self.more_surface.setFrame(more_frame);
        self.more.setFrame(more_frame);
        let mut nav_right = more_x - nav_gap;
        let palette_w = button_width(&self.palette_button).clamp(36.0, 46.0);
        let palette_x = nav_right - palette_w;
        self.palette_button
            .setFrame(rect(palette_x, m.workspace_y, palette_w, m.nav_h));
        self.palette_button.setEnabled(true);
        nav_right = palette_x - nav_gap;

        let models_w = button_width(&self.models_button).max(32.0);
        let models_x = nav_right - models_w;
        self.models_button
            .setFrame(rect(models_x, m.workspace_y, models_w, m.nav_h));
        self.models_button.setEnabled(true);
        nav_right = models_x - nav_gap;

        self.new_chat.setHidden(!ask);
        if ask {
            let new_w = button_width(&self.new_chat).max(32.0);
            let new_x = nav_right - new_w;
            self.new_chat
                .setFrame(rect(new_x, m.workspace_y, new_w, m.nav_h));
            nav_right = new_x - nav_gap;
        }
        self.navigation.setFrame(rect(
            left,
            m.workspace_y,
            (nav_right - left).max(120.0),
            m.nav_h,
        ));
        self.new_chat
            .setEnabled(free && ask && !self.live.is_empty());

        // Composer bar
        self.composer_surface.setHidden(!editor || receipts);
        if editor && !receipts {
            self.composer_surface.setFrame(rect(
                left,
                composer_top,
                content,
                composer_height + 2.0 * composer_pad,
            ));
        } else {
            self.composer_surface.set_focused(false);
        }
        self.input.setHidden(!editor || receipts);
        self.input.setEnabled(free && !receipts);
        description(
            &self.input,
            if memory {
                "Question for saved memories"
            } else {
                "Message"
            },
        );
        let composer_tip = (!memory && !clarifying && !design && ask)
            .then(|| string("A little surprise: try /cheese."));
        self.input.setToolTip(composer_tip.as_deref());
        self.input.setPlaceholderString(Some(&string(if clarifying {
            "Type your clarification"
        } else if memory {
            "From saved memories only"
        } else if design {
            "Describe a 3D part"
        } else if receipts {
            "Compare two receipts"
        } else if tasks {
            "Describe a background task"
        } else {
            "Message Fluxibri"
        })));
        let stop_ask = ask && self.ask_in_flight();
        let next_send = if stop_ask {
            if self.ask_cancelling {
                "Stopping…"
            } else {
                "Stop"
            }
        } else if tasks || design {
            "Queue"
        } else if clarifying {
            "Continue"
        } else {
            "Ask"
        };
        if self.send_label != next_send {
            self.send_label.clear();
            self.send_label.push_str(next_send);
        }
        if self.send_is_stop != stop_ask {
            views::symbol(&self.send, if stop_ask { "stop.fill" } else { "arrow.up" });
            self.send_is_stop = stop_ask;
        }
        description(
            &self.send,
            if stop_ask { "Stop Ask" } else { &self.send_label },
        );
        self.send.setToolTip(Some(&string(if stop_ask {
            "Stop current Ask request (⌘.)"
        } else if tasks || design {
            "Queue task"
        } else {
            "Send question"
        })));
        self.send.setHidden(!editor);
        self.update_send_state();
        let composer_inset = if receipts { GAP + 2.0 } else { COMPOSER_PAD_X };
        let mut compose = ControlRow::new(
            left + composer_inset,
            right - composer_inset,
            composer + (composer_height - CONTROL_HEIGHT) / 2.0,
        );
        if editor {
            compose.trailing(&self.send);
        }
        self.cancel.setHidden(!editor || (!clarifying && !memory));
        self.cancel.setEnabled(free);
        if clarifying && editor {
            views::set_ghost_button(&self.cancel, false);
            self.cancel.setTitle(&string("Cancel"));
            self.cancel.setImagePosition(NSCellImagePosition::NoImage);
            description(&self.cancel, "Cancel clarification");
            self.cancel.setToolTip(None);
            compose.trailing(&self.cancel);
        } else if memory && editor {
            views::set_ghost_button(&self.cancel, true);
            self.cancel.setTitle(&string(""));
            self.cancel.setImagePosition(NSCellImagePosition::ImageOnly);
            description(&self.cancel, "Return to Ask");
            self.cancel.setToolTip(Some(&string("Return to Ask and keep the draft")));
            compose.leading(&self.cancel);
        }
        self.attach.setHidden(!editor || clarifying || memory);
        self.attach.setEnabled(free && !clarifying && !memory);
        let attachment_hint = if receipts {
            "Replace the two receipts"
        } else if tasks {
            "Choose two receipts"
        } else {
            "Attach a local file"
        };
        description(&self.attach, attachment_hint);
        self.attach.setToolTip(Some(&string(attachment_hint)));
        if !self.attach.isHidden() {
            compose.leading(&self.attach);
        }

        // Compact Voice microphone button integrated right inside the Ask composer bar.
        self.composer_voice.setHidden(!show_composer_voice);
        self.composer_voice.setEnabled(free && show_composer_voice);
        if show_composer_voice {
            let voice_title = if content >= 480.0 { "Voice" } else { "" };
            if self.composer_voice.title().to_string() != voice_title {
                self.composer_voice.setTitle(&string(voice_title));
                self.composer_voice.setImagePosition(if voice_title.is_empty() {
                    NSCellImagePosition::ImageOnly
                } else {
                    NSCellImagePosition::ImageLeading
                });
            }
            let voice_tip = if let Some(detail) = self.idle_voice_detail {
                format!("Start voice ({detail})")
            } else {
                "Start voice session".to_owned()
            };
            self.composer_voice.setToolTip(Some(&string(&voice_tip)));
            compose.leading(&self.composer_voice);
        }

        let mode = &self.model3d.button;
        mode.setHidden(!model3d_button);
        mode.setEnabled(free);
        mode.setState(if design {
            NSControlStateValueOn
        } else {
            NSControlStateValueOff
        });
        let mode_hint = if design {
            "Return to Ask"
        } else {
            "Describe a 3D design"
        };
        description(mode, mode_hint);
        mode.setToolTip(Some(&string(mode_hint)));
        if model3d_button {
            compose.leading(mode);
        }

        // Compact Studio Glossy Notes pill integrated beside composer actions in Ask (only when notes exist!).
        if show_ask_notes {
            views::set_ghost_button(&self.notes_button, true);
            let title = if content >= 520.0 { "Notes" } else { "" };
            if self.notes_button.title().to_string() != title {
                self.notes_button.setTitle(&string(title));
                self.notes_button.setImagePosition(if title.is_empty() {
                    NSCellImagePosition::ImageOnly
                } else {
                    NSCellImagePosition::ImageLeading
                });
            }
            self.notes_button.setHidden(false);
            self.notes_button.setEnabled(free);
            compose.leading(&self.notes_button);
        } else if !show_conv_notes {
            self.notes_button.setHidden(true);
        }

        if !receipts {
            compose.field(&self.input);
        }

        let show_attachment = attachment.is_some();
        self.attachment_surface
            .setHidden(!show_attachment && !receipts);
        self.preview.setHidden(!show_attachment);
        self.preview_title.setHidden(!show_attachment && !receipts);
        self.preview_kind.setHidden(!show_attachment && !receipts);
        self.remove.setHidden(!show_attachment && !receipts);
        self.remove.setEnabled(free);
        if let Some(attachment) = attachment {
            let generic;
            let image = if let Some(image) = &attachment.preview {
                Some(&**image)
            } else {
                generic = NSImage::imageWithSystemSymbolName_accessibilityDescription(
                    &string("doc"),
                    None,
                );
                generic.as_deref()
            };
            self.preview.setImage(image);
            description(&self.preview, &attachment.name);
            let name = string(&attachment.name);
            self.preview_title.setStringValue(&name);
            self.preview_title.setToolTip(Some(&name));
            self.preview_kind
                .setStringValue(&string(if attachment.preview.is_some() {
                    "Local image"
                } else {
                    "Local document"
                }));
            self.preview_kind
                .setFont(Some(&NSFont::systemFontOfSize(11.0)));
            self.preview_kind
                .setTextColor(Some(&NSColor::secondaryLabelColor()));
            self.preview_kind.setToolTip(None);
            let tray_y = composer_top - tray_height;
            self.attachment_surface
                .setFrame(rect(left, tray_y, content, ATTACHMENT_TRAY_HEIGHT));
            let remove_at = trailing_button(&self.remove, right - GAP, tray_y + 8.0);
            let text_x = left + 59.0;
            let text_width = remove_at - GAP - text_x;
            self.preview
                .setFrame(rect(left + GAP + 2.0, tray_y + 7.0, 40.0, 30.0));
            self.preview_title
                .setFrame(rect(text_x, tray_y + 6.0, text_width, 17.0));
            self.preview_kind
                .setFrame(rect(text_x, tray_y + 23.0, text_width, 15.0));
        } else if receipts {
            self.attachment_surface
                .setFrame(rect(left, composer, content, composer_height));
            self.preview_kind
                .setFont(self.preview_title.font().as_deref());
            self.preview_kind.setTextColor(Some(&NSColor::labelColor()));
            compose.trailing(&self.remove);
            let available = compose.remaining();
            for (index, label) in [&self.preview_title, &self.preview_kind].iter().enumerate() {
                let name = self.receipt_files[index].file_name().map_or_else(
                    || self.receipt_files[index].to_string_lossy(),
                    |name| name.to_string_lossy(),
                );
                let name = string(&name);
                label.setStringValue(&name);
                label.setToolTip(Some(&name));
                label.setFrame(rect(
                    available.origin.x,
                    composer + 6.0 + index as f64 * 16.0,
                    available.size.width,
                    16.0,
                ));
            }
        } else {
            self.preview.setImage(None);
        }
        self.empty.setStringValue(&string(if active_voice {
            "Speak to Fluxibri."
        } else if design {
            "Describe a part and optionally attach a reference image."
        } else if self.pi_missing {
            "Ask needs Pi. See More → Diagnostics."
        } else if memory {
            "Ask about a saved fact or past conversation."
        } else {
            "Try asking for three dinner ideas."
        }));

        self.memory_option.setState(if self.memory_only {
            NSControlStateValueOn
        } else {
            NSControlStateValueOff
        });
        self.memory_option.setEnabled(free);
        let mut actions = ControlRow::new(left, right, footer);
        self.continue_ask.setHidden(!show_conv_actions);
        if show_conv_actions {
            let can_continue = free && self.selected_conversation.is_some();
            self.continue_ask.setEnabled(can_continue);
            if can_continue {
                self.continue_ask
                    .setBezelColor(Some(&views::themed(crate::theme::VIOLET, 1.0)));
                views::set_primary_title(&self.continue_ask, "Continue in Ask");
            } else {
                views::clear_neon_bezel(&self.continue_ask, "Continue in Ask");
            }
            actions.trailing(&self.continue_ask);

            if self.delete_record_symbol != "trash" {
                views::symbol(&self.delete_record, "trash");
                self.delete_record_symbol = "trash";
            }
            views::clear_neon_bezel(&self.delete_record, "Delete");
            description(&self.delete_record, "Delete selected conversation");
            self.delete_record
                .setToolTip(Some(&string("Delete selected conversation")));
            self.delete_record.setHidden(false);
            self.delete_record.setEnabled(free);
            actions.leading(&self.delete_record);
        } else if !show_task_delete {
            self.delete_record.setHidden(true);
        }
        if show_conv_notes {
            views::set_ghost_button(&self.notes_button, false);
            if self.notes_button.title().to_string() != "Notes" {
                self.notes_button.setTitle(&string("Notes"));
                self.notes_button
                    .setImagePosition(NSCellImagePosition::ImageLeading);
            }
            self.notes_button.setHidden(false);
            self.notes_button.setEnabled(free);
            actions.leading(&self.notes_button);
        }
        self.copy.setHidden(!show_copy);
        if show_copy {
            actions.trailing(&self.copy);
        }
        self.copy.setEnabled(show_copy);
        self.show_voice();
        self.dropzone.setFrame(rect(0.0, 0.0, self.width, self.height));
        self.palette.layout(self.width, self.height);
    }

    fn update_send_state(&self) {
        if self.tab == Tab::Ask && self.ask_in_flight() {
            let enabled = !self.send.isHidden() && !self.ask_cancelling;
            self.send.setEnabled(enabled);
            if enabled {
                self.send.setBezelColor(Some(&views::neon_pink()));
                views::set_primary_title(&self.send, &self.send_label);
            } else {
                views::clear_neon_bezel(&self.send, &self.send_label);
            }
            return;
        }
        let accepts_attachment = self.tab == Tab::Ask
            && self.clarification.is_none()
            && !self.memory_only
            && !self.model3d.mode
            && self.draft.is_some();
        let has_receipts = self.tab == Tab::Tasks && self.receipt_files.len() == 2;
        let has_text = || {
            let text = self
                .input
                .currentEditor()
                .map_or_else(|| self.input.stringValue(), |editor| editor.string());
            !text.to_string().trim().is_empty()
        };
        let enabled = !self.send.isHidden()
            && !self.busy
            && self.voice.is_none()
            && (has_receipts || accepts_attachment || has_text());
        self.send.setEnabled(enabled);
        if enabled {
            self.send
                .setBezelColor(Some(&views::themed(crate::theme::VIOLET, 1.0)));
            views::set_primary_title(&self.send, &self.send_label);
        } else {
            views::clear_neon_bezel(&self.send, &self.send_label);
        }
    }

    fn voice_card_height(&self) -> f64 {
        if self.voice.is_some() {
            self.metrics().voice_active_h
        } else {
            0.0
        }
    }

    fn show_voice(&self) {
        let active = self.voice.is_some();
        let visible = active && self.tab == Tab::Ask && self.photo.is_none();
        let stopping = self.voice.as_ref().is_some_and(|voice| voice.is_stopping());
        let show_mute = active && !self.phase.input.is_empty();
        let stage_text = if stopping {
            std::borrow::Cow::Borrowed("Stopping…")
        } else {
            self.phase.title()
        };
        let stage = stage_text.as_ref();
        let live_voice_detail;
        let detail = if active && self.phase.muted && stage != "Microphone muted" {
            "Microphone muted"
        } else if active
            && !self.phase.stage.is_empty()
            && (!self.phase.route.is_empty() || !self.phase.finding.is_empty())
        {
            live_voice_detail = match (
                !self.phase.route.is_empty(),
                !self.phase.finding.is_empty(),
            ) {
                (true, true) => format!("{} · {}", self.phase.route, self.phase.finding),
                (true, false) => self.phase.route.clone(),
                (false, true) => self.phase.finding.clone(),
                (false, false) => String::new(),
            };
            live_voice_detail.as_str()
        } else {
            ""
        };
        self.voice_title.setHidden(!visible);
        if visible {
            self.voice_title.setStringValue(&string(stage));
        }
        let hint = if !self.phase.muted
            && matches!(
                self.phase.local.as_str(),
                "input_silent" | "input_unavailable"
            ) {
            "Check the selected microphone in System Settings → Sound → Input."
        } else {
            stage
        };
        self.voice_title.setToolTip(Some(&string(hint)));
        self.voice_synthesis
            .setHidden(!visible || stopping || self.phase.speech_voice.is_none());
        self.mic_picker.setHidden(!visible);
        self.mic_picker.setEnabled(visible && !stopping);
        if visible && !self.phase.input.is_empty() {
            let current_title = self
                .mic_picker
                .selectedItem()
                .map(|i| i.title().to_string())
                .unwrap_or_default();
            if current_title == "Default microphone" && self.chosen_mic.is_none() {
                self.mic_picker
                    .setToolTip(Some(&string(&format!("Active input: {}", self.phase.input))));
            }
        }
        self.voice_meter
            .setHidden(!visible || self.phase.muted);
        self.voice_meter.set_fraction(if stopping || self.phase.muted {
            0.0
        } else {
            self.phase.mic
        });
        let show_status_in_meter_slot = visible && (self.phase.muted || (!detail.is_empty() && self.phase.speech_voice.is_none()));
        self.voice_status.setHidden(!show_status_in_meter_slot || detail.is_empty());
        self.voice_status.setStringValue(&string(detail));
        self.voice_status.setToolTip(Some(&string(detail)));
        let button_title = "Stop voice";
        if self.microphone.title().to_string() != button_title {
            views::symbol(&self.microphone, "stop.fill");
        }
        if active && !stopping {
            self.microphone.setBezelColor(Some(&views::neon_pink()));
            views::set_primary_title(&self.microphone, button_title);
        } else {
            views::clear_neon_bezel(&self.microphone, button_title);
        }
        self.voice_card.set_style(views::NeonStyle::Rainbow);
        let m = self.metrics();
        let voice_top = m.voice_top;
        let (left, content) = self.column();
        let height = self.voice_card_height();
        if visible {
            self.voice_card
                .setFrame(rect(left, voice_top, content, height));
        }
        let voice_left = left + 12.0;
        let voice_right = left + content - 10.0;
        let action_width = button_width(&self.microphone).max(114.0);
        let button_left = voice_right - action_width;
        let stage_width = (button_left - GAP - voice_left).max(80.0);
        let pad_top = 8.0;
        let row1_y = voice_top + pad_top;
        self.microphone
            .setFrame(rect(button_left, row1_y, action_width, CONTROL_HEIGHT));
        self.mute_mic.setHidden(!visible || !show_mute);
        self.mute_mic.setEnabled(visible && show_mute && !stopping);
        let (mute_title, mute_icon, mute_hint) = if self.phase.muted {
            ("Unmute mic", "mic", "Unmute the microphone")
        } else {
            ("Mute mic", "mic.slash", "Mute the microphone")
        };
        if self.mute_mic.title().to_string() != mute_title {
            self.mute_mic.setTitle(&string(mute_title));
            views::symbol(&self.mute_mic, mute_icon);
            self.mute_mic.setToolTip(Some(&string(mute_hint)));
        }
        let mute_width = button_width(&self.mute_mic).max(100.0);
        let mute_left = button_left - GAP - mute_width;
        self.mute_mic
            .setFrame(rect(mute_left, row1_y, mute_width, CONTROL_HEIGHT));
        let title_width = if show_mute {
            (mute_left - GAP - voice_left).max(60.0)
        } else {
            stage_width
        };
        self.voice_title
            .setFrame(rect(voice_left, row1_y + 4.0, title_width, 20.0));

        // Row 2: Compact live microphone picker left + Record/Send turn button right (when enabled).
        let row2_y = row1_y + CONTROL_HEIGHT + 4.0;
        let show_capture = visible && !self.phase.muted && self.phase.manual_enabled;
        self.capture.setHidden(!show_capture);
        self.capture
            .setEnabled(visible && !stopping && self.phase.can_capture());
        let sending = self.phase.should_send();
        let cap_title = if sending { "Send turn" } else { "Record" };
        if self.capture.title().to_string() != cap_title {
            self.capture.setTitle(&string(cap_title));
            views::symbol(&self.capture, if sending { "arrow.up" } else { "mic" });
            self.capture.setToolTip(Some(&string(if sending {
                "Send the current recording for transcription."
            } else {
                "Start a manual turn when automatic listening misses speech."
            })));
        }
        self.capture
            .setFrame(rect(button_left, row2_y, action_width, CONTROL_HEIGHT));
        let picker_right = if show_capture {
            button_left - GAP
        } else {
            voice_right
        };
        self.mic_picker.setFrame(rect(
            voice_left - 3.0,
            row2_y + 2.0,
            (picker_right - (voice_left - 3.0)).max(80.0),
            24.0,
        ));

        // Row 3: Studio Glossy spectrum level meter + speech tier badge / muted detail.
        let row3_y = (voice_top + height - 20.0).max(row2_y + 26.0);
        let synthesis_width = if self.phase.speech_voice.is_some() && !stopping {
            self.voice_synthesis.fittingSize().width.ceil() + GAP
        } else {
            0.0
        };
        let row3_right = if show_capture {
            button_left - GAP
        } else {
            voice_right
        };
        let row3_span = (row3_right - voice_left).max(60.0);
        if self.phase.muted {
            self.voice_status
                .setFrame(rect(voice_left, row3_y - 2.0, row3_span, 17.0));
        } else {
            let meter_width = (row3_span - synthesis_width).clamp(64.0, 220.0);
            self.voice_meter
                .setFrame(rect(voice_left, row3_y + 3.0, meter_width, 8.0));
            let trailing_left = voice_left + meter_width + GAP;
            let trailing_w = (row3_right - trailing_left).max(0.0);
            self.voice_synthesis
                .setFrame(rect(trailing_left, row3_y - 2.0, trailing_w, 17.0));
            self.voice_status
                .setFrame(rect(trailing_left, row3_y - 2.0, trailing_w, 17.0));
        }
        self.microphone.setEnabled(visible && !stopping);
        if self.menu_voice_active.get() != active {
            self.menu_voice_active.set(active);
            if let Some(button) = self.status_item.button(self.mtm) {
                let icon = views::menu_bar_icon(active);
                button.setImage(Some(&icon));
                button.setImagePosition(NSCellImagePosition::ImageLeading);
                button.setTitle(&string("Fluxibri"));
            }
        }
    }

    fn action(&mut self, tag: isize, target: &Delegate) {
        if tag == command_palette::COMMAND_PALETTE {
            self.toggle_palette();
            return;
        }
        if tag == command_palette::APPEARANCE_SYSTEM {
            self.apply_appearance(AppearanceMode::System, true);
            return;
        }
        if tag == command_palette::APPEARANCE_LIGHT {
            self.apply_appearance(AppearanceMode::Light, true);
            return;
        }
        if tag == command_palette::APPEARANCE_DARK {
            self.apply_appearance(AppearanceMode::Dark, true);
            return;
        }
        if tag == photo::CLOSE {
            self.close_booth();
            return;
        }
        if self.tab == Tab::Ask
            && photo::Booth::handles_action(tag)
            && let Some(booth) = &mut self.photo
        {
            booth.action(tag);
            self.live.fit_inline(false);
            return;
        }
        if tag == VOICE {
            self.toggle_voice();
            return;
        }
        if tag == MUTE_MIC {
            let muted = !self.phase.muted;
            if self
                .voice
                .as_ref()
                .is_some_and(|voice| voice.set_muted(muted))
            {
                self.phase.muted = muted;
                self.phase.mic = 0.0;
                self.show_voice();
            }
            return;
        }
        if tag == CAPTURE {
            if self.phase.can_capture()
                && let Some(voice) = &self.voice
            {
                self.capture.setEnabled(false);
                voice.toggle_capture();
            }
            return;
        }
        if tag == QUIT {
            workspace_panel::close();
            // Termination may call the delegate synchronously.
            let app = NSApplication::sharedApplication(self.mtm);
            unsafe {
                let _: () = msg_send![&*app, performSelector: sel!(terminate:),
                    withObject: Option::<&AnyObject>::None, afterDelay: 0.0_f64];
            }
            return;
        }
        if tag == COPY {
            let source = if self.tab == Tab::Ask && !self.ask_copy.is_empty() {
                self.ask_copy.clone()
            } else {
                self.copy_text.clone()
            };
            if !source.is_empty() {
                let board = NSPasteboard::generalPasteboard();
                board.clearContents();
                let copied = board
                    .setString_forType(&string(&source), unsafe { NSPasteboardTypeString });
                self.transient_feedback(if copied {
                    "Copied to clipboard."
                } else {
                    "Clipboard unavailable."
                });
            }
            return;
        }
        if tag == WORKSPACE_PANEL {
            let socket = self.socket.clone();
            let note_url = self.last_workspace_url.clone().unwrap_or_default();
            let note_memo = self.last_workspace_memo.clone().unwrap_or_default();
            self.feedback("Checking EdgeEver workspace…");
            std::thread::spawn(move || {
                let mut status = workspace_panel::check_status(&socket);
                if !note_url.is_empty() {
                    status["note_url"] = json!(note_url);
                }
                if !note_memo.is_empty() {
                    status["note_memo"] = json!(note_memo);
                }
                post(Incoming::WorkspaceOpened(status));
            });
            return;
        }
        if tag == SYSTEM_OVERVIEW {
            let system = self.system.get_or_insert_with(|| {
                system_overview::Window::new(&self.window, target.as_ref(), self.mtm)
            });
            system.show(self.mtm);
            system.load(self.socket.clone());
            return;
        }
        if tag == system_overview::REFRESH || tag == system_overview::COPY {
            if let Some(system) = &mut self.system {
                system.action(tag, self.socket.clone());
            }
            return;
        }
        if tag == MODELS_SETTINGS {
            let models = self.models.get_or_insert_with(|| {
                models_settings::Window::new(&self.window, target.as_ref(), self.mtm)
            });
            models.show(self.mtm);
            models.load(self.socket.clone());
            return;
        }
        if models_settings::handles_action(tag) {
            if let Some(models) = &mut self.models {
                models.action(tag, self.socket.clone());
            }
            return;
        }
        if tag == MEMORY_INSPECTOR {
            let inspector = self.memory_inspector.get_or_insert_with(|| {
                memory_inspector::Window::new(&self.window, target, self.mtm)
            });
            inspector.show(self.mtm);
            inspector.load(self.socket.clone());
            return;
        }
        if memory_inspector::handles_action(tag) {
            if let Some(inspector) = &mut self.memory_inspector {
                inspector.action(tag, self.socket.clone());
            }
            return;
        }
        if tag == STOP_ASK || (tag == SEND && self.tab == Tab::Ask && self.ask_in_flight()) {
            self.cancel_ask();
            return;
        }
        if self.busy || self.voice.is_some() {
            return;
        }
        match tag {
            SEND => self.send(target),
            CONTINUE_IN_ASK if self.tab == Tab::Conversations => {
                self.continue_conversation_in_ask();
            }
            DELETE_RECORD if self.tab == Tab::Conversations => {
                self.delete_selected_conversation();
            }
            DELETE_RECORD if self.tab == Tab::Tasks => {
                self.delete_selected_task();
            }
            NEW_CHAT => {
                if self.tab != Tab::Ask {
                    self.navigation.setSelectedSegment(0);
                    self.change_tab();
                }
                self.reset_ask_conversation();
            }
            command_palette::TAB_ASK => {
                if self.tab != Tab::Ask {
                    self.navigation.setSelectedSegment(0);
                    self.change_tab();
                }
            }
            command_palette::TAB_CONVERSATIONS => {
                if self.tab != Tab::Conversations {
                    self.navigation.setSelectedSegment(1);
                    self.change_tab();
                }
            }
            command_palette::TAB_TASKS => {
                if self.tab != Tab::Tasks {
                    self.navigation.setSelectedSegment(2);
                    self.change_tab();
                }
            }
            command_palette::OPEN_PHOTO_BOOTH => {
                self.open_booth(target);
            }
            ATTACH if self.can_attach() || self.tab == Tab::Tasks => self.choose(),
            REMOVE => {
                if self.tab == Tab::Tasks {
                    self.receipt_files.clear();
                } else {
                    self.draft = None;
                }
                self.feedback("");
                self.layout();
                self.focus();
            }
            CANCEL if self.tab == Tab::Ask && self.memory_only => self.toggle_memory_ask(),
            CANCEL if self.tab == Tab::Ask && self.clarification.is_some() => {
                self.clarification = None;
                self.input.setStringValue(&string(""));
                self.layout();
                self.focus();
            }
            NAVIGATE => self.change_tab(),
            MIC_INPUT => self.choose_input(),
            REFRESH => self.load_records(self.selected_record()),
            NOTES_MENU => self.open_notes_menu(),
            t if (NOTE_ITEM_BASE..NOTE_ITEM_BASE + MAX_NOTE_ITEMS as isize).contains(&t) => {
                self.open_note_at((t - NOTE_ITEM_BASE) as usize);
            }
            STARTER_SOLAR if self.tab == Tab::Ask => {
                self.input.setStringValue(&string(
                    "Check current solar generation, surplus, and active local fleet devices.",
                ));
                self.send(target);
            }
            STARTER_OPENUI if self.tab == Tab::Ask => {
                self.input.setStringValue(&string(
                    "Compare our active Fluxibri fleet devices, models, and energy efficiency using a structured OpenUI summary with KPI metrics, a bar chart, and a table.",
                ));
                self.send(target);
            }
            STARTER_TASKS => {
                self.navigation.setSelectedSegment(2);
                self.change_tab();
            }
            STARTER_FILE if self.can_attach() => self.choose(),
            TASK_FILTER if self.tab == Tab::Tasks => {
                self.task_filter_mode = match self.task_filter.selectedSegment() {
                    1 => TaskFilter::Waiting,
                    2 => TaskFilter::Done,
                    _ => TaskFilter::All,
                };
                self.rebuild_records_list();
                self.layout();
            }
            CONV_SEARCH_CLEAR if self.tab == Tab::Conversations => {
                self.conv_search.setStringValue(&string(""));
                self.conv_filter_query.clear();
                self.rebuild_records_list();
                self.layout();
            }
            t if (CONV_ROW_BASE..CONV_ROW_BASE + MAX_LIST_ROWS as isize).contains(&t)
                && self.tab == Tab::Conversations =>
            {
                let row_idx = (t - CONV_ROW_BASE) as usize;
                if let Some(&item_idx) = self.filtered_conv_indices.get(row_idx)
                    && let Some(entry) = self.conversations_items.get(item_idx)
                {
                    self.selected_record_id = Some(entry.id.clone());
                    self.rebuild_records_list();
                    self.open_record();
                }
            }
            t if (TASK_ROW_BASE..TASK_ROW_BASE + MAX_LIST_ROWS as isize).contains(&t)
                && self.tab == Tab::Tasks =>
            {
                let row_idx = (t - TASK_ROW_BASE) as usize;
                if let Some(&item_idx) = self.filtered_task_indices.get(row_idx)
                    && let Some(entry) = self.task_items.get(item_idx)
                {
                    self.selected_record_id = Some(entry.id.clone());
                    self.rebuild_records_list();
                    self.open_record();
                }
            }
            model3d::MODE if !self.memory_only => {
                self.model3d.mode = !self.model3d.mode;
                self.feedback("");
                self.layout();
                self.focus();
                self.poll_model3d();
            }
            model3d::PREVIEW => self.preview_model3d(),
            model3d::EXPORT_MODEL => self.export_model3d(model3d::Artifact::Model),
            model3d::EXPORT_SOURCE => self.export_model3d(model3d::Artifact::Source),
            model3d::STOP | model3d::SHARE => self.change_model3d(tag),
            RECOVER => {
                if let Some(recovery) = &self.recovery {
                    let memory_only = recovery.memory_only;
                    self.rpc(Request::Recover { memory_only }, ask_method(memory_only),
                             recovery.params.clone(), "Resuming…");
                }
            }
            GETTING_STARTED => self.feedback(
                "Type a question in Ask. Start voice is available once speech is set up. Conversations keeps your replies. Use Diagnostics for setup help.",
            ),
            ASK_SAVED_MEMORIES => self.toggle_memory_ask(),
            DOSSIER_SETTINGS => {
                let dossier = self.dossier.get_or_insert_with(|| {
                    dossier_settings::Window::new(&self.window, target.as_ref(), self.mtm)
                });
                dossier.show(self.mtm);
                dossier.load(self.socket.clone());
            }
            dossier_settings::RESET | dossier_settings::SAVE => {
                if let Some(dossier) = &mut self.dossier {
                    dossier.action(tag, self.socket.clone());
                }
            }
            NETWORK_SETTINGS => {
                let network = self.network.get_or_insert_with(|| {
                    network_settings::Window::new(&self.window, target.as_ref(), self.mtm)
                });
                network.show(self.mtm);
                network.load(self.socket.clone());
            }
            network_settings::CHECK | network_settings::SAVE | network_settings::APPLY => {
                if let Some(network) = &mut self.network {
                    network.action(tag, self.socket.clone());
                }
            }
            DIAGNOSTICS => self.rpc(
                Request::Diagnostics,
                "diagnostics.run",
                json!({"include_document_roots": true}),
                "Checking Fluxibri…",
            ),
            _ => {}
        }
    }

    fn feedback(&mut self, text: &str) {
        self.feedback_epoch = self.feedback_epoch.wrapping_add(1);
        self.notice_text.clear();
        self.notice_text.push_str(text.trim());
        let content = self.content_width();
        if self.notice.set(text, content) {
            self.layout();
        }
    }

    pub(crate) fn transient_feedback(&mut self, text: &str) {
        self.feedback(text);
        if !text.trim().is_empty() {
            let epoch = self.feedback_epoch;
            post_after(
                Duration::from_millis(1800),
                Incoming::ClearTransientFeedback(epoch),
            );
        }
    }

    fn energy_micro_gauge(&self) -> Option<(f64, views::MeterTone)> {
        if self.energy_tone == EnergyTone::Development {
            return Some((1.0, views::MeterTone::Dev));
        }
        let tone = match self.energy_tone {
            EnergyTone::Available => views::MeterTone::Solar,
            EnergyTone::Waiting => views::MeterTone::Waiting,
            EnergyTone::Unavailable => views::MeterTone::Refusal,
            EnergyTone::Development => views::MeterTone::Dev,
            EnergyTone::Checking => return None,
        };
        if let (Some(solar), Some(surplus)) = (self.energy_pv_w, self.energy_surplus_w)
            && solar.is_finite()
            && surplus.is_finite()
            && solar > 0.0
        {
            return Some(((surplus / solar).clamp(0.05, 1.0), tone));
        }
        if let Some(soc) = self.energy_battery_soc
            && soc.is_finite()
            && soc > 0.0
        {
            return Some(((soc / 100.0).clamp(0.05, 1.0), tone));
        }
        None
    }

    fn energy_has_meter(&self) -> bool {
        self.energy_micro_gauge().is_some()
    }

    fn energy_burst_ready(&self) -> bool {
        self.energy_mode.as_deref() != Some("off")
            && self.energy_burst.is_some_and(|burst| burst.allowed)
    }

    fn relayout_energy(&self) {
        let m = self.metrics();
        let (left, content) = self.column();
        let right = left + content;
        let bar_y = m.titlebar_y;
        let bar_h = m.energy_h;
        let centered_y = bar_y + ((bar_h - 18.0) / 2.0).floor().max(3.0);
        let row_y = if self.energy_has_meter() {
            (centered_y - 1.0).max(bar_y + 3.0)
        } else {
            centered_y
        };
        self.energy_bar.setFrame(rect(left, bar_y, content, bar_h));
        self.energy_hit.setFrame(rect(left, bar_y, content, bar_h));
        self.energy_logo
            .setFrame(rect(left + 11.0, row_y + 0.5, 17.0, 17.0));
        self.energy_dot
            .setFrame(rect(left + 33.0, row_y + 5.0, 8.0, 8.0));
        self.energy_chevron
            .setFrame(rect(right - 20.0, row_y + 3.0, 10.0, 12.0));
        let inner_left = left + 47.0;
        let inner_right = right - 24.0;
        let inner_span = (inner_right - inner_left).max(0.0);
        let title_needed = self
            .energy
            .intrinsicContentSize()
            .width
            .max(self.energy.fittingSize().width)
            .ceil()
            + 4.0;
        let max_values = (inner_span - title_needed - GAP).max(0.0);
        let candidates = energy_value_candidates_full(
            &self.energy_readings,
            self.energy_pv_w,
            self.energy_surplus_w,
            self.energy_burst_ready(),
            self.cluster_summary.as_ref(),
        );
        let mut chosen = String::new();
        for candidate in &candidates {
            self.energy_values.setStringValue(&string(candidate));
            if self.energy_values.fittingSize().width.ceil() + GAP <= max_values {
                chosen = candidate.clone();
                break;
            }
        }
        if chosen.is_empty()
            && max_values >= 36.0
            && let Some(last) = candidates.last()
        {
            chosen = last.clone();
            self.energy_values.setStringValue(&string(&chosen));
        } else if chosen.is_empty() {
            self.energy_values.setStringValue(&string(""));
        }
        let detail = !chosen.is_empty();
        self.energy_values.setHidden(!detail);
        let values_width = if detail {
            (self.energy_values.fittingSize().width.ceil() + GAP).min(max_values.max(0.0))
        } else {
            0.0
        };
        let title_width = if detail {
            (inner_span - values_width - GAP).max(title_needed.min(inner_span))
        } else {
            inner_span
        };
        self.energy
            .setFrame(rect(inner_left, row_y, title_width, 18.0));
        self.energy_values.setFrame(rect(
            inner_right - values_width,
            row_y + 0.5,
            values_width,
            17.0,
        ));
    }

    fn refresh_energy_tooltip(&self) {
        let mut lines = vec!["Open System Overview".to_owned()];
        if !self.energy_title.is_empty() {
            lines.push(self.energy_title.clone());
        }
        if !self.energy_readings.is_empty() {
            lines.push(self.energy_readings.clone());
        }
        if let Some(mode) = &self.energy_mode {
            let mode_line = match (mode.as_str(), self.energy_simulated) {
                ("off", _) => "Policy: dev override (energy limits off)",
                ("on", true) => "Policy: simulated solar admission",
                ("on", false) => "Policy: metered solar admission",
                _ => "",
            };
            if !mode_line.is_empty() {
                lines.push(mode_line.to_owned());
            }
        }
        if self.energy_mode.as_deref() != Some("off")
            && let Some(burst) = self.energy_burst
        {
            let line = match (burst.allowed, burst.min_surplus_w) {
                (true, Some(min_w)) => format!("Burst: ready (≥ {min_w:.0} W surplus)"),
                (true, None) => "Burst: ready".to_owned(),
                (false, Some(min_w)) => format!("Burst: standby (needs {min_w:.0} W surplus)"),
                (false, None) => "Burst: standby".to_owned(),
            };
            lines.push(line);
        }
        if let Some(soc) = self.energy_battery_soc {
            lines.push(format!("Battery: {:.0}%", soc.clamp(0.0, 100.0)));
        }
        if let Some(cluster) = &self.cluster_summary {
            lines.push(cluster.tooltip_line());
        }
        if let Some(reason) = &self.energy_reason {
            lines.push(reason.clone());
        }
        let tooltip = string(&lines.join("\n"));
        self.energy_bar.setToolTip(Some(&tooltip));
        self.energy_hit.setToolTip(Some(&tooltip));
        self.energy.setToolTip(Some(&tooltip));
        self.energy_values.setToolTip(Some(&tooltip));
    }

    pub(crate) fn set_cluster_summary(&mut self, summary: Option<ClusterSummary>) {
        if self.cluster_summary == summary {
            return;
        }
        self.cluster_summary = summary;
        self.relayout_energy();
        self.refresh_energy_tooltip();
        if let Some(cluster) = &self.cluster_summary
            && self.activity.is_active()
        {
            self.activity.set_cluster_badges(
                cluster.compact_label(),
                cluster.short_label(),
                Instant::now(),
            );
        }
    }

    /// Crisp `2.5 pt` bottom-edge micro-gauge driven directly from structured telemetry.
    fn update_energy_meter(&self) {
        self.energy_bar.set_micro_gauge(self.energy_micro_gauge());
    }

    fn apply_energy_theme(&self, tone: EnergyTone) {
        let (dot, style) = match tone {
            EnergyTone::Available => (views::themed(crate::theme::LIME, 1.0), views::NeonStyle::Solar),
            EnergyTone::Waiting => (
                views::themed(crate::theme::YELLOW, 1.0),
                views::NeonStyle::Waiting,
            ),
            EnergyTone::Development => (views::neon_cyan(), views::NeonStyle::Chrome),
            EnergyTone::Unavailable => (views::neon_pink(), views::NeonStyle::Refusal),
            EnergyTone::Checking => (
                views::themed(crate::theme::VIOLET, 0.85),
                views::NeonStyle::Chrome,
            ),
        };
        self.energy_dot.setFillColor(&dot);
        self.energy_bar.set_style(style);
    }

    pub(crate) fn set_energy(
        &mut self,
        title: &str,
        values: &str,
        reason: Option<&str>,
        pv_w: Option<f64>,
        surplus_w: Option<f64>,
        tone: EnergyTone,
    ) {
        self.energy_title = title.to_owned();
        self.energy_readings = values.to_owned();
        self.energy_reason = reason.map(str::to_owned);
        self.energy_pv_w = pv_w;
        self.energy_surplus_w = surplus_w;
        self.energy_battery_soc = None;
        self.energy_mode = None;
        self.energy_simulated = false;
        self.energy_burst = None;
        self.energy_tone = tone;
        self.energy.setStringValue(&string(title));
        self.apply_energy_theme(tone);
        self.update_energy_meter();
        self.relayout_energy();
        self.refresh_energy_tooltip();
    }

    fn apply_power_summary(&mut self, summary: PowerSummary, reason: Option<&str>) {
        self.energy_title = summary.title.to_owned();
        self.energy_readings = summary.readings;
        self.energy_reason = reason.map(str::to_owned);
        self.energy_pv_w = summary.pv_w;
        self.energy_surplus_w = summary.surplus_w;
        self.energy_battery_soc = summary.battery_soc;
        self.energy_mode = summary.mode;
        self.energy_simulated = summary.simulated;
        self.energy_burst = summary.burst;
        self.energy_tone = summary.tone;
        self.energy.setStringValue(&string(summary.title));
        self.apply_energy_theme(summary.tone);
        self.update_energy_meter();
        self.relayout_energy();
        self.refresh_energy_tooltip();
    }

    fn can_attach(&self) -> bool {
        self.tab == Tab::Ask
            && !self.busy
            && !self.memory_only
            && self.voice.is_none()
            && self.clarification.is_none()
            && self.photo.is_none()
    }

    fn request_attachment(&mut self, path: PathBuf) -> bool {
        if !self.can_attach() {
            return false;
        }
        self.rpc(
            Request::Attach(path),
            "config.effective",
            json!({"include_document_roots": true}),
            "Checking document access…",
        );
        true
    }

    fn choose(&self) {
        let receipts = self.tab == Tab::Tasks;
        let panel = NSOpenPanel::openPanel(self.mtm);
        panel.setTitle(Some(&string(if receipts {
            "Choose two receipts"
        } else if self.model3d.mode {
            "Attach a reference image"
        } else {
            "Attach a local file"
        })));
        panel.setPrompt(Some(&string("Attach")));
        panel.setCanChooseDirectories(false);
        panel.setAllowsMultipleSelection(receipts);
        // The panel owns its completion until it closes.
        let result_panel = panel.clone();
        let callback = RcBlock::new(move |response: NSModalResponse| {
            if response != NSModalResponseOK {
                return;
            }
            if receipts {
                post(Incoming::Receipts(
                    result_panel
                        .URLs()
                        .iter()
                        .filter_map(|url| url.path().map(|path| PathBuf::from(path.to_string())))
                        .collect(),
                ));
            } else if let Some(path) = result_panel.URL().and_then(|url| url.path()) {
                post(Incoming::Attachment(PathBuf::from(path.to_string())));
            }
        });
        panel.beginSheetModalForWindow_completionHandler(&self.window, &callback);
    }

    fn paste(&mut self) -> bool {
        if !self.window.isKeyWindow() || self.input.currentEditor().is_none() {
            return false;
        }
        let board = NSPasteboard::generalPasteboard();
        // Handle file drops first
        if let Some(path) = views::dropped_path(&board) {
            if self.can_attach() {
                return self.request_attachment(path);
            }
            return false;
        }
        // Handle pasted images
        if self.can_attach()
            && let Some(result) = Attachment::pasted_image(&board)
        {
            self.attachment(result);
            return true;
        }
        // For text paste: let the standard Cocoa mechanism handle it.
        // Return false so the paste: action falls through to the default
        // NSTextField paste, which handles multi-line text correctly now
        // that single-line mode is disabled.
        false
    }

    fn attachment(&mut self, result: session::Result<Attachment>) -> bool {
        match result {
            Ok(attachment) => {
                if self.model3d.mode
                    && let Err(error) = model3d::validate_reference(&attachment.path)
                {
                    self.feedback(&error);
                    return false;
                }
                self.draft = Some(attachment);
                self.feedback("");
                self.layout();
                self.focus();
                true
            }
            Err(error) => {
                self.feedback(&error);
                false
            }
        }
    }

    fn toggle_memory_ask(&mut self) {
        if !self.memory_only
            && (self.draft.is_some()
                || self.clarification.is_some()
                || self.model3d.mode
                || self.photo.is_some())
        {
            self.feedback("Finish the open draft before using saved memories.");
            return;
        }
        self.memory_only = !self.memory_only;
        if self.tab == Tab::Ask {
            self.notice_text.clear();
            self.notice.set("", self.content_width());
            self.layout();
            self.focus();
        } else if self.memory_only {
            self.navigation.setSelectedSegment(0);
            self.change_tab();
        } else {
            self.layout();
        }
    }

    fn send(&mut self, target: &Delegate) {
        let draft = self.input.stringValue().to_string().trim().to_owned();
        // Warn about very large pastes that may exceed the worker's context window.
        if draft.len() > 12000 {
            self.feedback("The text is very long and may exceed the worker's context window. Consider using a smaller excerpt or attaching it as a file.");
        }
        let memory = self.tab == Tab::Ask && self.memory_only;
        if self.tab == Tab::Ask && (memory || self.clarification.is_some()) && draft.is_empty() {
            return;
        }
        if self.tab == Tab::Ask
            && !memory
            && self.clarification.is_none()
            && let Some(request) = map::command(&draft)
        {
            match map::command_places(request) {
                Ok(places) => self.open_map(places, Some(draft)),
                Err(error) => self.feedback(&error),
            }
        } else if self.tab == Tab::Ask && !memory && wants_photo_booth(&draft) {
            if self.open_booth(target) {
                self.input.setStringValue(&string(""));
            }
        } else if self.tab == Tab::Ask
            && !memory
            && self.model3d.mode
            && self.clarification.is_none()
        {
            self.submit_model3d(draft);
        } else if self.tab == Tab::Tasks && !self.receipt_files.is_empty() {
            self.rpc(
                Request::Queue,
                "task.create",
                json!({"kind": "receipts", "paths": self.receipt_files}),
                "Reading receipts…",
            );
        } else if self.tab == Tab::Tasks && !draft.is_empty() {
            self.rpc(
                Request::Queue,
                "task.create",
                json!({"prompt": draft}),
                "Queuing…",
            );
        } else if self.tab == Tab::Ask
            && self.draft.is_none()
            && self.clarification.is_none()
            && matches!(draft.as_str(), "/clear" | "/new" | "/reset")
        {
            self.reset_ask_conversation();
        } else if self.tab == Tab::Ask && (!draft.is_empty() || self.draft.is_some()) {
            let attachment = self.draft.take();
            let prompt = if !draft.is_empty() {
                draft.as_str()
            } else if attachment
                .as_ref()
                .is_some_and(|file| file.preview.is_some())
            {
                "Read the text in this image."
            } else {
                "Summarize this document."
            };
            let original = self.clarification.clone().unwrap_or_else(|| {
                attachment
                    .as_ref()
                    .map(|file| format!("{prompt}\n\n«{}»", file.path.display()))
                    .unwrap_or_else(|| prompt.to_owned())
            });
            let mut params = json!({"question": original, "progress": true});
            if self.clarification.is_some() {
                params["clarification_reply"] = json!(prompt);
            }
            if let Some(id) = &self.conversation {
                params["session_id"] = json!(id);
            }
            let title = if memory { "You · Memory only" } else { "You" };
            self.live
                .append(title, prompt, true, attachment.as_ref(), self.mtm);
            self.pending = Some(PendingAsk {
                original,
                draft,
                attachment,
                memory_only: memory,
            });
            self.input.setStringValue(&string(""));
            let (request, progress) = if memory {
                (Request::AskMemory, "Checking saved memories…")
            } else {
                (Request::Ask, "Working…")
            };
            self.rpc(request, ask_method(memory), params, progress);
        }
    }

    fn cancel_ask(&mut self) {
        if !self.ask_in_flight() || self.ask_cancelling {
            return;
        }
        self.ask_cancelling = true;
        if self.activity.is_active() {
            self.activity
                .set_plain_line("Stopping request…", Instant::now());
        } else {
            self.feedback("Stopping request…");
        }
        self.layout();
        let socket = self.socket.clone();
        let session_id = self.conversation.clone();
        let request_id = self.active_ask_request_id.clone();
        let epoch = self.ask_epoch;
        std::thread::spawn(move || {
            let result =
                session::cancel_ask(&socket, session_id.as_deref(), request_id.as_deref());
            post(Incoming::AskCancelDone(epoch, result));
        });
    }

    fn continue_conversation_in_ask(&mut self) {
        let Some(loaded) = self.selected_conversation.clone() else {
            return;
        };
        self.close_booth();
        self.conversation = Some(loaded.id);
        self.document = None;
        self.draft = None;
        self.clarification = None;
        self.memory_only = false;
        self.model3d.mode = false;
        self.model3d.ask = None;
        self.model3d.submission = None;
        self.model3d.poll_unavailable = None;
        self.live.clear();
        let (full_copy, last_assistant, map_places) =
            populate_conversation_timeline(&mut self.live, &loaded.history, self.mtm);
        self.ask_copy = if !last_assistant.is_empty() {
            last_assistant
        } else {
            full_copy
        };
        self.ask_notes = loaded.notes;
        self.tab = Tab::Ask;
        self.navigation.setSelectedSegment(0);
        self.recovery = None;
        self.input.setStringValue(&string(&self.ask_draft));
        self.copy_text.clone_from(&self.ask_copy);
        self.set_notes(self.ask_notes.clone());
        if let Some(places) = map_places {
            self.preview_map(Tab::Ask, &places);
        }
        self.transient_feedback("Continued conversation in Ask.");
        self.layout();
        self.focus();
        self.poll_model3d();
    }

    fn delete_selected_conversation(&mut self) {
        let Some(id) = self.selected_record() else {
            return;
        };
        self.rpc(
            Request::DeleteConversation(id.clone()),
            "conversations.delete",
            json!({"session_id": id}),
            "Deleting conversation…",
        );
    }

    fn delete_selected_task(&mut self) {
        let Some(id) = self.selected_record() else {
            return;
        };
        let meta = self.selected_task_entry().cloned();
        if meta.as_ref().is_some_and(|task| task.is_model3d) || self.model3d.task.is_some() {
            return;
        }
        let pending = meta.as_ref().is_some_and(|task| task.state == "pending");
        self.rpc(
            Request::DeleteTask { pending },
            "tasks.delete",
            json!({"id": id}),
            if pending {
                "Cancelling task…"
            } else {
                "Removing task…"
            },
        );
    }

    fn reset_ask_conversation(&mut self) {
        self.close_booth();
        self.conversation = None;
        self.document = None;
        self.draft = None;
        self.clarification = None;
        self.memory_only = false;
        self.live.clear();
        self.input.setStringValue(&string(""));
        self.ask_copy.clear();
        self.copy_text.clear();
        self.ask_notes.clear();
        self.model3d.mode = false;
        self.model3d.ask = None;
        self.model3d.submission = None;
        self.model3d.poll_unavailable = None;
        self.set_notes(Vec::new());
        self.feedback("");
        self.layout();
        self.focus();
    }

    fn change_tab(&mut self) {
        if self.tab == Tab::Ask {
            self.ask_draft = self.input.stringValue().to_string();
            if let Some(booth) = &mut self.photo {
                booth.stop_preview();
                self.live.fit_inline(false);
            }
        }
        if self.tab == Tab::Tasks {
            self.task_draft = self.input.stringValue().to_string();
        }
        self.tab = match self.navigation.selectedSegment() {
            1 => Tab::Conversations,
            2 => Tab::Tasks,
            _ => Tab::Ask,
        };
        self.copy_text.clear();
        self.recovery = None;
        self.feedback("");
        if self.tab == Tab::Ask {
            self.input.setStringValue(&string(&self.ask_draft));
            self.copy_text.clone_from(&self.ask_copy);
            self.set_notes(self.ask_notes.clone());
            self.layout();
            self.focus();
            self.poll_model3d();
        } else {
            self.input.setStringValue(&string(&self.task_draft));
            self.archive.clear();
            self.set_notes(Vec::new());
            self.conversations_items.clear();
            self.filtered_conv_indices.clear();
            self.conv_filter_query.clear();
            self.conv_search.setStringValue(&string(""));
            self.task_items.clear();
            self.filtered_task_indices.clear();
            self.task_filter_mode = TaskFilter::All;
            self.task_filter.setSelectedSegment(0);
            self.selected_record_id = None;
            self.selected_conversation = None;
            self.pending_notice = None;
            self.rebuild_records_list();
            self.load_records(None);
        }
    }

    fn load_records(&mut self, selected: Option<String>) {
        self.load_records_with_notice(selected, None);
    }

    fn load_records_with_notice(
        &mut self,
        selected: Option<String>,
        notice: Option<&'static str>,
    ) {
        let endpoint = if self.tab == Tab::Tasks {
            "task.list"
        } else {
            "session.recent"
        };
        self.rpc(
            Request::List(selected, notice),
            endpoint,
            json!({}),
            "Loading…",
        );
    }

    fn selected_record(&self) -> Option<String> {
        self.selected_record_id.clone()
    }

    fn open_record(&mut self) {
        let Some(id) = self.selected_record() else {
            return;
        };
        self.recovery = None;
        self.selected_conversation = None;
        self.set_notes(Vec::new());
        if self.tab == Tab::Tasks {
            self.model3d.task = None;
            self.rpc(
                Request::Task,
                "task.get",
                json!({"id": id}),
                "Loading task…",
            );
        } else if self.tab == Tab::Conversations {
            self.rpc(
                Request::History(id.clone()),
                "session.history",
                json!({"session_id": id}),
                "Loading conversation…",
            );
        }
    }

    fn open_notes_menu(&mut self) {
        if self.note_links.is_empty() {
            return;
        }
        if self.note_links.len() == 1 {
            self.open_note_at(0);
            return;
        }
        let menu = NSMenu::new(self.mtm);
        for (idx, note) in self.note_links.iter().take(MAX_NOTE_ITEMS).enumerate() {
            let item = NSMenuItem::new(self.mtm);
            item.setTitle(&string(&note.file));
            item.setTag(NOTE_ITEM_BASE + idx as isize);
            unsafe {
                item.setTarget(Some(self.delegate.as_ref()));
                item.setAction(Some(sel!(workspaceMenuAction:)));
            }
            menu.addItem(&item);
        }
        let bounds = self.notes_button.bounds();
        menu.popUpMenuPositioningItem_atLocation_inView(
            None,
            objc2_foundation::NSPoint::new(0.0, bounds.size.height + 2.0),
            Some(&self.notes_button),
        );
    }

    fn open_note_at(&mut self, index: usize) {
        if let Some(note) = self.note_links.get(index).cloned() {
            self.rpc(
                Request::Note,
                "session.note",
                json!({"session_id": note.session, "file": note.file}),
                "Loading note…",
            );
        }
    }

    fn set_notes(&mut self, links: Vec<Note>) {
        let count = links.len();
        let tip = if count == 1 {
            format!("Open note: {}", links[0].file)
        } else if count > 1 {
            format!("Open one of {count} saved notes")
        } else {
            "Open a saved note".to_owned()
        };
        self.notes_button.setToolTip(Some(&string(&tip)));
        self.note_links = links;
    }

    pub(crate) fn rebuild_records_list(&mut self) {
        for child in self.records_doc.subviews().iter() {
            child.removeFromSuperview();
        }
        self.record_row_buttons.clear();

        if self.tab == Tab::Conversations {
            self.filtered_conv_indices =
                filter_conversations(&self.conversations_items, &self.conv_filter_query);
            let selected_visible = self.selected_record_id.as_deref().is_some_and(|sel| {
                self.filtered_conv_indices
                    .iter()
                    .any(|&idx| self.conversations_items[idx].id == sel)
            });
            if !selected_visible {
                self.selected_record_id = self
                    .filtered_conv_indices
                    .first()
                    .map(|&idx| self.conversations_items[idx].id.clone());
            }
            for (row_idx, &item_idx) in self
                .filtered_conv_indices
                .iter()
                .take(MAX_LIST_ROWS)
                .enumerate()
            {
                let entry = &self.conversations_items[item_idx];
                let selected = self.selected_record_id.as_deref() == Some(entry.id.as_str());
                let meta = conversation_meta_line(entry);
                let btn = views::ListRowButton::new_conversation(
                    &entry.title,
                    &meta,
                    selected,
                    CONV_ROW_BASE + row_idx as isize,
                    self.delegate.as_ref(),
                    self.mtm,
                );
                self.records_doc.addSubview(&btn);
                self.record_row_buttons.push(btn);
            }
            self.records_empty_label.setStringValue(&string(
                if self.conversations_items.is_empty() {
                    "No saved conversations."
                } else {
                    "No matching conversations."
                },
            ));
        } else if self.tab == Tab::Tasks {
            self.filtered_task_indices = filter_tasks(&self.task_items, self.task_filter_mode);
            let selected_visible = self.selected_record_id.as_deref().is_some_and(|sel| {
                self.filtered_task_indices
                    .iter()
                    .any(|&idx| self.task_items[idx].id == sel)
            });
            if !selected_visible {
                self.selected_record_id = self
                    .filtered_task_indices
                    .first()
                    .map(|&idx| self.task_items[idx].id.clone());
            }
            for (row_idx, &item_idx) in self
                .filtered_task_indices
                .iter()
                .take(MAX_LIST_ROWS)
                .enumerate()
            {
                let entry = &self.task_items[item_idx];
                let selected = self.selected_record_id.as_deref() == Some(entry.id.as_str());
                let (id_badge, status_text, accent) = task_status_badge(entry);
                let btn = views::ListRowButton::new_task(
                    (&id_badge, status_text, accent),
                    &entry.title,
                    selected,
                    TASK_ROW_BASE + row_idx as isize,
                    self.delegate.as_ref(),
                    self.mtm,
                );
                self.records_doc.addSubview(&btn);
                self.record_row_buttons.push(btn);
            }
            self.records_empty_label.setStringValue(&string(
                if self.task_items.is_empty() {
                    "No queued or finished tasks."
                } else {
                    match self.task_filter_mode {
                        TaskFilter::Waiting => "No waiting tasks.",
                        TaskFilter::Done => "No finished tasks.",
                        TaskFilter::All => "No tasks.",
                    }
                },
            ));
        }
        let w = self.records_scroll.contentSize().width.max(120.0);
        self.layout_record_rows(w);
    }

    fn layout_record_rows(&self, width: f64) {
        let row_w = (width - 2.0).max(80.0);
        let row_h = if self.tab == Tab::Conversations {
            42.0
        } else {
            34.0
        };
        let gap = 4.0;
        let mut y = 0.0;
        for row in &self.record_row_buttons {
            row.setFrame(rect(1.0, y, row_w, row_h));
            y += row_h + gap;
        }
        let min_h = self.records_scroll.contentSize().height.max(24.0);
        self.records_doc
            .setFrame(rect(0.0, 0.0, width, y.max(min_h)));
    }

    fn rpc(&mut self, request: Request, method: &'static str, mut params: Value, opening: &str) {
        self.busy = true;
        self.progress.reset();
        self.ask_cancelling = false;
        if matches!(method, "session.ask" | "session.ask_memory") {
            self.feedback("");
            self.activity.start(opening, Instant::now());
            self.ask_epoch = self.ask_epoch.wrapping_add(1);
            let req_id = format!("ask_{}_{}", std::process::id(), self.ask_epoch);
            if let Some(map) = params.as_object_mut() {
                map.insert("request_id".into(), json!(req_id));
            }
            self.active_ask_request_id = Some(req_id);
            self.activity_tick_scheduled = false;
            self.sync_activity_timer();
        } else {
            self.active_ask_request_id = None;
            self.activity.stop();
            self.activity_tick_scheduled = false;
            self.feedback(opening);
        }
        self.layout();
        let socket = self.socket.clone();
        std::thread::spawn(move || {
            let read_timeout = if matches!(method, "session.ask" | "session.ask_memory") {
                None
            } else if method == "config.effective" {
                Some(Duration::from_secs(5))
            } else if method == "task.create" && params["kind"] == "receipts" {
                // Two local conversions can take up to the document tool's OCR deadline each.
                Some(Duration::from_secs(390))
            } else {
                Some(Duration::from_secs(30))
            };
            let result = if matches!(method, "session.ask" | "session.ask_memory") {
                session::call_with_progress(&socket, method, params, read_timeout, &mut |chunk| {
                    post(Incoming::Progress(chunk.to_owned()));
                })
            } else {
                session::call(&socket, method, params, read_timeout)
            };
            post(Incoming::Reply(request, result));
        });
    }

    fn open_map(&mut self, places: Vec<String>, command: Option<String>) {
        if self.map_loading {
            return;
        }
        self.map_loading = true;
        self.feedback("Opening 3D map…");
        let socket = self.socket.clone();
        std::thread::spawn(move || {
            let result = map::request(&socket, places);
            post(Incoming::Map(command, result));
        });
    }

    fn display_map(&mut self, scene: Arc<map::Scene>) {
        let window = map::window(scene, self.mtm);
        if let Some(previous) = self.map_window.replace(window.clone()) {
            previous.close();
        }
        window.makeKeyAndOrderFront(None);
    }

    fn map_timeline(&mut self, tab: Tab) -> &mut Timeline {
        match tab {
            Tab::Ask => &mut self.live,
            _ => &mut self.archive,
        }
    }

    fn preview_map(&mut self, tab: Tab, places: &Value) {
        if self.maps_available != Some(false)
            && let Some(places) = map::answer_places(places)
            && let Some(revision) = self.map_timeline(tab).last_revision()
        {
            self.map_timeline(tab).remove_map_link();
            self.pending_map_preview = Some(MapPreviewRequest {
                tab,
                revision,
                places,
            });
            self.load_map_preview();
        }
    }

    fn load_map_preview(&mut self) {
        if self.map_preview_loading || self.maps_available != Some(true) {
            return;
        }
        if let Some(MapPreviewRequest {
            tab,
            revision,
            places,
        }) = self.pending_map_preview.take()
            && self.map_timeline(tab).last_revision() == Some(revision)
        {
            self.map_preview_loading = true;
            let socket = self.socket.clone();
            std::thread::spawn(move || {
                post(Incoming::MapPreview(
                    tab,
                    revision,
                    map::request(&socket, places),
                ));
            });
        }
    }

    fn status(&mut self) {
        if self.polling_status {
            return;
        }
        self.polling_status = true;
        let socket = self.socket.clone();
        std::thread::spawn(move || post(Incoming::Status(session::workspace_status(&socket))));
    }

    fn model3d_tab(&self) -> Option<Tab> {
        match self.tab {
            Tab::Ask if self.voice.is_none() && self.clarification.is_none() => Some(Tab::Ask),
            Tab::Tasks => Some(Tab::Tasks),
            _ => None,
        }
    }

    fn visible_model3d(&self) -> Option<&model3d::Job> {
        match self.model3d_tab() {
            Some(Tab::Ask) => self.model3d.ask.as_ref(),
            Some(Tab::Tasks) => self.model3d.task.as_ref(),
            _ => None,
        }
    }

    fn submit_model3d(&mut self, draft: String) {
        if !self.model3d.available {
            self.feedback("3D designs are unavailable on this installation.");
            return;
        }
        if draft.is_empty() {
            self.feedback("Describe the part you want to make.");
            return;
        }
        if let Some(file) = &self.draft
            && let Err(error) = model3d::validate_reference(&file.path)
        {
            self.feedback(&error);
            return;
        }
        let params = model3d::Submission::params(
            &mut self.model3d.submission,
            &draft,
            self.draft.as_ref().map(|file| file.path.as_path()),
            self.conversation.as_deref(),
        );
        match params {
            Ok(params) => {
                self.pending = Some(PendingAsk {
                    original: draft.clone(),
                    draft,
                    attachment: self.draft.take(),
                    memory_only: false,
                });
                self.input.setStringValue(&string(""));
                self.rpc(
                    Request::Model3dCreate,
                    "task.create",
                    params,
                    "Queuing 3D design…",
                );
            }
            Err(error) => self.feedback(&error),
        }
    }

    fn poll_model3d(&mut self) {
        let Some(job) = self.visible_model3d().filter(|job| job.should_poll()) else {
            return;
        };
        if !self.workspace_visible()
            || self
                .model3d
                .polling
                .as_ref()
                .is_some_and(|(id, _)| id == &job.id)
        {
            return;
        }
        let id = job.id.clone();
        self.model3d.poll_epoch = self.model3d.poll_epoch.wrapping_add(1);
        let epoch = self.model3d.poll_epoch;
        self.model3d.polling = Some((id.clone(), epoch));
        std::thread::spawn(move || {
            std::thread::sleep(Duration::from_secs(2));
            post(Incoming::Model3dDue(id, epoch));
        });
    }

    fn fetch_model3d(&mut self, id: String, epoch: u64) {
        if !self
            .model3d
            .polling
            .as_ref()
            .is_some_and(|(current, generation)| current == &id && *generation == epoch)
        {
            return;
        }
        if !self.workspace_visible()
            || self.visible_model3d().map(|job| job.id.as_str()) != Some(&id)
        {
            self.model3d.polling = None;
            return;
        }
        let socket = self.socket.clone();
        std::thread::spawn(move || {
            let result = session::call(
                &socket,
                "task.get",
                json!({"id": id}),
                Some(Duration::from_secs(5)),
            );
            post(Incoming::Model3dStatus(id, epoch, result));
        });
    }

    fn replace_model3d(&mut self, id: &str, value: &Value) -> session::Result<()> {
        let job = model3d::Job::from_value(value)?;
        if job.id != id {
            return Err("The session service returned a different 3D task.".into());
        }
        for selected in [&mut self.model3d.ask, &mut self.model3d.task] {
            if selected.as_ref().is_some_and(|previous| previous.id == id) {
                *selected = Some(job.clone());
            }
        }
        if self.model3d.poll_unavailable.as_deref() == Some(id) {
            self.model3d.poll_unavailable = None;
        }
        Ok(())
    }

    fn change_model3d(&mut self, tag: isize) {
        let Some(job) = self.visible_model3d() else {
            return;
        };
        let id = job.id.clone();
        let (endpoint, params, progress) = if tag == model3d::SHARE {
            (
                "task.share",
                json!({"id": id, "shared": !job.shared}),
                "Updating sharing…",
            )
        } else if job.can_retry() {
            ("task.retry", json!({"id": id}), "Retrying 3D task…")
        } else if job.can_cancel() {
            ("task.cancel", json!({"id": id}), "Cancelling 3D task…")
        } else {
            return;
        };
        self.model3d.polling = None;
        self.rpc(
            Request::Model3dUpdate(id, tag == model3d::SHARE),
            endpoint,
            params,
            progress,
        );
    }

    fn preview_model3d(&self) {
        let Some(job) = self
            .visible_model3d()
            .filter(|job| job.has(model3d::Artifact::Preview))
        else {
            return;
        };
        let id = job.id.clone();
        let socket = self.socket.clone();
        std::thread::spawn(move || {
            let result = model3d::preview(&socket, &id);
            post(Incoming::Model3dPreview(id, result));
        });
    }

    fn export_model3d(&self, artifact: model3d::Artifact) {
        let Some(job) = self.visible_model3d().filter(|job| job.has(artifact)) else {
            return;
        };
        let panel = NSSavePanel::savePanel(self.mtm);
        panel.setNameFieldStringValue(&string(artifact.filename()));
        let owner = panel.clone();
        let id = job.id.clone();
        let socket = self.socket.clone();
        panel.beginSheetModalForWindow_completionHandler(&self.window, &RcBlock::new(move |response: NSModalResponse| {
            if response == NSModalResponseOK
                && let Some(path) = owner.URL().and_then(|url| url.path())
            {
                let path = PathBuf::from(path.to_string());
                let socket = socket.clone();
                let id = id.clone();
                std::thread::spawn(move || {
                    let result = model3d::export(&socket, &id, artifact, &path);
                    post(Incoming::Model3dSaved(result));
                });
            }
        }));
    }

    fn receive(&mut self, event: Incoming) -> bool {
        match event {
            Incoming::DossierSettings(result) => {
                if let Some(dossier) = &mut self.dossier {
                    dossier.finish_load(result);
                }
            }
            Incoming::DossierSaved(result) => {
                if let Some(dossier) = &mut self.dossier {
                    dossier.finish_save(result);
                }
            }
            Incoming::ModelsState(result) => {
                if let Some(models) = &mut self.models {
                    models.finish_load(result);
                }
            }
            Incoming::ModelsBenchmarkProgress(line) => {
                if let Some(models) = &mut self.models {
                    models.finish_benchmark_progress(line);
                }
            }
            Incoming::ModelsBenchmarkDone(result) => {
                if let Some(models) = &mut self.models {
                    models.finish_benchmark_done(result);
                }
            }
            Incoming::ModelsActionDone(result) => {
                if let Some(models) = &mut self.models {
                    models.finish_action(result);
                }
            }
            Incoming::MemoryLoaded(result) => {
                if let Some(inspector) = &mut self.memory_inspector {
                    inspector.finish_load(result);
                }
            }
            Incoming::MemoryInspected(result) => {
                if let Some(inspector) = &mut self.memory_inspector {
                    inspector.finish_inspect(result);
                }
            }
            Incoming::MemoryMutated(action_label, result) => {
                let socket = self.socket.clone();
                if let Some(inspector) = &mut self.memory_inspector {
                    inspector.finish_mutation(action_label, result, socket);
                }
            }
            Incoming::NetworkSettings(result) => {
                if let Some(network) = &mut self.network {
                    network.finish_load(result);
                }
            }
            Incoming::NetworkMessage(result) => {
                if let Some(network) = &mut self.network {
                    network.finish(result);
                }
            }
            Incoming::SystemStatus(result) => {
                if let Some(system) = &mut self.system {
                    system.finish(result);
                }
            }
            Incoming::WorkspaceOpened(info) => {
                let configured = info["configured"] == true;
                let reachable = info["reachable"] == true;
                let note_url = info["note_url"].as_str().unwrap_or("").trim();
                let base_url = info["url"].as_str().unwrap_or("").trim();
                let target_url = if !note_url.is_empty() { note_url } else { base_url };
                let memo_id = info["note_memo"].as_str().unwrap_or("").trim();
                let label = if reachable {
                    "Live · Connected"
                } else if configured {
                    "Offline · Unreachable"
                } else {
                    "Not configured · Setup guide"
                };
                workspace_panel::open(&self.socket, target_url, memo_id, label, reachable);
                self.feedback(if reachable {
                    "EdgeEver workspace opened."
                } else if configured {
                    "EdgeEver is configured but unreachable."
                } else {
                    "EdgeEver is not configured yet (see setup guide in Workspace window)."
                });
            }
            Incoming::Status(result) => {
                self.polling_status = false;
                let previous_height = self.voice_card_height();
                let previous_pi_missing = self.pi_missing;
                match result {
                    Ok(value) => {
                        let available = value["model3d"] == true;
                        self.maps_available = Some(value["maps"] == true);
                        if self.model3d.available != available {
                            self.model3d.available = available;
                            self.layout();
                        }
                        let summary = power_summary(&value);
                        let reason = value["power"]["decision"]["reason"]
                            .as_str()
                            .filter(|reason| !reason.is_empty());
                        if value.get("system").is_some() {
                            self.cluster_summary = ClusterSummary::from_workspace_status(&value);
                        }
                        self.apply_power_summary(summary, reason);
                        if let Some(name) = value["persona_name"]
                            .as_str()
                            .filter(|name| !name.is_empty())
                        {
                            self.persona = name.to_owned();
                        }
                        self.pi_missing = value["setup"]["pi_runner_available"] == false;
                        self.voice_route_missing = voice_route_missing(&value);
                        self.idle_voice_detail = voice_status(&value);
                    }
                    Err(_) => {
                        self.maps_available = None;
                        self.pi_missing = false;
                        self.voice_route_missing = false;
                        self.cluster_summary = None;
                        self.set_energy(
                            "Session service unavailable",
                            "",
                            None,
                            None,
                            None,
                            EnergyTone::Unavailable,
                        );
                        self.idle_voice_detail = Some("Session service unavailable");
                    }
                }
                self.load_map_preview();
                if self.voice_card_height() != previous_height
                    || self.pi_missing != previous_pi_missing
                {
                    self.layout();
                } else {
                    self.show_voice();
                }
            }
            Incoming::Progress(chunk) => {
                if self.busy {
                    let (events, plain_text) = self.progress.push_events(&chunk);
                    let now = Instant::now();
                    let base_act_h = self.metrics().activity_h;
                    let prev_act_h = if self.activity.is_active() {
                        self.activity.desired_height(base_act_h)
                    } else {
                        0.0
                    };
                    if !events.is_empty() && !self.activity.is_active() {
                        self.activity.start("Working", now);
                        self.feedback("");
                        self.layout();
                    }
                    let base = if self
                        .pending
                        .as_ref()
                        .is_some_and(|draft| draft.memory_only)
                    {
                        "Saved memories"
                    } else {
                        "Fluxibri"
                    };
                    for event in &events {
                        self.activity.apply_event(event, now);
                        if event["kind"] == "draft_reset" && self.tab == Tab::Ask {
                            self.live.clear_draft();
                        } else if event["kind"] == "draft"
                            && self.tab == Tab::Ask
                            && let Some(draft) = event["text"].as_str()
                        {
                            let speaker = self.activity.draft_speaker(base);
                            self.live.set_draft(&speaker, draft, self.mtm);
                            self.empty.setHidden(true);
                        }
                    }
                    let next_act_h = if self.activity.is_active() {
                        self.activity.desired_height(base_act_h)
                    } else {
                        0.0
                    };
                    if (next_act_h - prev_act_h).abs() > 0.5 {
                        self.layout();
                    }
                    if self.activity.is_active() {
                        if let Some(text) = &plain_text {
                            self.activity.set_plain_line(text, now);
                        }
                    } else if let Some(text) = plain_text {
                        self.notice_text.clone_from(&text);
                        let content = self.content_width();
                        if self.notice.set(&text, content) {
                            self.layout();
                        }
                    }
                }
            }
            Incoming::ActivityTick(epoch) => {
                if self.ask_epoch == epoch {
                    self.activity_tick_scheduled = false;
                    if (self.busy || self.voice.is_some()) && self.activity.is_active() {
                        self.sync_activity_timer();
                    }
                }
            }
            Incoming::ClearTransientFeedback(epoch) => {
                if self.feedback_epoch == epoch {
                    self.feedback("");
                }
            }
            Incoming::AskCancelDone(epoch, result) => {
                if self.ask_epoch == epoch
                    && self.busy
                    && let Err(error) = result
                {
                    self.ask_cancelling = false;
                    self.feedback(&format!("Could not stop request: {error}"));
                    self.layout();
                }
            }
            Incoming::Reply(request, result) => {
                self.busy = false;
                self.active_ask_request_id = None;
                self.ask_cancelling = false;
                self.ask_epoch = self.ask_epoch.wrapping_add(1);
                self.activity_tick_scheduled = false;
                self.activity.stop();
                self.live.clear_draft();
                self.progress.reset();
                self.feedback("");
                match result {
                    Ok(value) => self.handle_reply(request, value),
                    Err(error) => {
                        if matches!(
                            request,
                            Request::Ask | Request::AskMemory | Request::Model3dCreate
                        ) {
                            self.restore_draft();
                        }
                        if matches!(request, Request::Attach(_)) {
                            self.feedback("Could not check the document folders. Open More → Diagnostics and try again.");
                        } else if matches!(request, Request::Diagnostics) {
                            self.feedback("Open Terminal and run 'fluxibri doctor' to check the services. Run 'fluxibri service start' to start the session service.");
                        } else if matches!(
                            request,
                            Request::AskMemory | Request::Recover { memory_only: true }
                        ) {
                            self.present(
                                "Saved memories",
                                &format!("The memory question could not be completed.\n{error}"),
                                false,
                            );
                        } else {
                            self.present(
                                "Fluxibri",
                                &format!("Fluxibri could not complete the request.\n{error}"),
                                false,
                            );
                        }
                    }
                }
                self.layout();
                self.focus();
                if self.tab == Tab::Ask {
                    self.status();
                }
                self.poll_model3d();
            }
            Incoming::Voice(event) => return self.voice_event(event),
            Incoming::Attachment(path) => {
                if self.request_attachment(path) && !self.workspace_visible() {
                    self.reveal();
                }
            }
            Incoming::Receipts(paths) if self.tab == Tab::Tasks && !self.busy => {
                if paths.len() == 2 {
                    self.receipt_files = paths;
                    self.feedback("");
                } else {
                    self.feedback("Select exactly two receipt files.");
                }
                self.layout();
            }
            Incoming::Receipts(_) => {}
            Incoming::Photo(id, event) => {
                if let Some(booth) = &mut self.photo {
                    booth.receive(id, event);
                    self.live.fit_inline(false);
                }
            }
            Incoming::Model3dDue(id, epoch) => self.fetch_model3d(id, epoch),
            Incoming::Model3dStatus(id, epoch, result) => {
                if self
                    .model3d
                    .polling
                    .as_ref()
                    .is_some_and(|(current, generation)| current == &id && *generation == epoch)
                {
                    self.model3d.polling = None;
                    if result
                        .and_then(|value| self.replace_model3d(&id, &value))
                        .is_err()
                    {
                        self.model3d.poll_unavailable = Some(id);
                    }
                    self.layout();
                    self.poll_model3d();
                }
            }
            Incoming::Model3dPreview(id, result) => {
                if self.visible_model3d().map(|job| job.id.as_str()) == Some(&id) {
                    match result.and_then(|bytes| model3d::preview_window(&bytes, self.mtm)) {
                        Ok(window) => {
                            if let Some(previous) = self.model3d.window.replace(window.clone()) {
                                previous.close();
                            }
                            window.makeKeyAndOrderFront(None);
                        }
                        Err(error) => self.feedback(&error),
                    }
                }
            }
            Incoming::Model3dSaved(result) => match result {
                Ok(()) => self.feedback("Saved 3D artifact."),
                Err(error) => self.feedback(&error),
            },
            Incoming::Map(command, result) => {
                self.map_loading = false;
                match result {
                    Ok(scene) => {
                        if let Some(command) = command {
                            if self.tab == Tab::Ask
                                && command == self.input.stringValue().to_string()
                            {
                                self.input.setStringValue(&string(""));
                            }
                            self.live.append("You", &command, true, None, self.mtm);
                            self.live
                                .append("Fluxibri", "Local 3D map", false, None, self.mtm);
                            if let Some(revision) = self.live.last_revision() {
                                self.live.add_map(revision, scene, self.mtm);
                                self.live.fit_inline(true);
                            }
                        } else {
                            self.display_map(scene);
                        }
                        self.feedback("");
                    }
                    Err(error) => self.feedback(&error),
                }
            }
            Incoming::MapPreview(tab, revision, result) => {
                self.map_preview_loading = false;
                let mtm = self.mtm;
                if let Ok(scene) = result {
                    self.map_timeline(tab).add_map(revision, scene, mtm);
                }
                self.load_map_preview();
            }
        }
        false
    }

    fn handle_reply(&mut self, request: Request, value: Value) {
        match request {
            Request::Ask | Request::AskMemory => self.finish_ask(&value),
            Request::Attach(path) => {
                self.attachment(Attachment::open(path, &document_roots(&value)));
            }
            Request::List(selected, notice) => {
                self.pending_notice = notice;
                self.fill_records(&value, selected);
                if !self.has_active_records()
                    && let Some(msg) = self.pending_notice.take()
                {
                    self.transient_feedback(msg);
                }
            }
            Request::History(id) => {
                self.history(&value, id);
                if let Some(msg) = self.pending_notice.take() {
                    self.transient_feedback(msg);
                }
            }
            Request::DeleteConversation(id) => {
                if self.conversation.as_deref() == Some(id.as_str()) {
                    self.conversation = None;
                }
                self.selected_conversation = None;
                self.recovery = None;
                self.archive.clear();
                self.copy_text.clear();
                self.set_notes(Vec::new());
                let msg = if value["deleted"] == true {
                    "Conversation deleted."
                } else {
                    "Conversation already removed."
                };
                self.load_records_with_notice(None, Some(msg));
            }
            Request::DeleteTask { pending } => {
                self.archive.clear();
                self.copy_text.clear();
                self.model3d.task = None;
                let msg = if value["deleted"] == true {
                    if pending {
                        "Task cancelled."
                    } else {
                        "Task removed."
                    }
                } else {
                    "Task already removed."
                };
                self.load_records_with_notice(None, Some(msg));
            }
            Request::Task if value["kind"] == "model3d" => match model3d::Job::from_value(&value) {
                Ok(job) => {
                    self.archive.clear();
                    self.archive
                        .append("3D design", &job.prompt, true, None, self.mtm);
                    self.archive
                        .append("Task ID", &job.id, false, None, self.mtm);
                    self.copy_text.clone_from(&job.id);
                    if self.model3d.poll_unavailable.as_ref() == Some(&job.id) {
                        self.model3d.poll_unavailable = None;
                    }
                    self.model3d.task = Some(job);
                }
                Err(error) => self.feedback(&error),
            },
            Request::Task => {
                let receipt = value["kind"] == "receipts";
                let receipt_title;
                let title = if receipt {
                    receipt_title = format!("Compare receipts · #{}", text(&value["id"]));
                    &receipt_title
                } else {
                    "Task"
                };
                if let Some(answer) = value["answer"].as_str().filter(|answer| !answer.is_empty()) {
                    self.present(title, answer, true);
                } else {
                    let prompt = text(&value["prompt"]);
                    let prompt = prompt.strip_prefix("Compare receipts · ").unwrap_or(prompt);
                    let body = if let Some(detail) = value["detail"].as_str() {
                        format!("{prompt}\n{detail}")
                    } else {
                        prompt.to_owned()
                    };
                    self.present(title, &body, false);
                }
                if value["state"] == "pending" {
                    self.task_status(&value);
                } else if let Some(msg) = self.pending_notice.take() {
                    self.transient_feedback(msg);
                }
                if value["state"] == "pending" {
                    self.pending_notice = None;
                }
            }
            Request::Queue => {
                if value["kind"] == "receipts" {
                    self.receipt_files.clear();
                } else {
                    self.input.setStringValue(&string(""));
                }
                self.load_records(value["id"].as_str().map(str::to_owned));
            }
            Request::Note => {
                self.present("Note", text(&value["text"]), true);
                if value["truncated"] == true {
                    self.feedback("Only the visible preview is loaded.");
                }
            }
            Request::Recover { memory_only } => {
                if is_ask_cancelled(&value) {
                    self.transient_feedback("Request stopped.");
                    return;
                }
                let answer = answer_text(&value);
                let links = receipt_notes(&value);
                if !links.is_empty() {
                    self.set_notes(links);
                }
                let copy = !memory_only
                    || value["receipt"]["answer"].is_string()
                    || value["receipt"]["partial_answer"].is_string();
                self.present(
                    if memory_only {
                        "Saved memories"
                    } else {
                        "Fluxibri"
                    },
                    answer,
                    copy,
                );
                if value["exit_code"] == 0 {
                    self.recovery = None;
                }
            }
            Request::Diagnostics => {
                let version = value["version"].as_str().unwrap_or("unknown");
                let count = rows(&value["sessions"]).len();
                let summary = power_summary(&value);
                let power = if summary.readings.is_empty() {
                    summary.title.to_owned()
                } else {
                    format!("{} · {}", summary.title, summary.readings)
                };
                let setup = if value["setup"]["pi_runner_available"] == false {
                    "\nInstall Pi to use Ask and Voice. In Terminal, run 'fluxibri doctor' after setup."
                } else if voice_route_missing(&value) {
                    "\nVoice needs setup. Text is available when the energy policy can admit it."
                } else {
                    ""
                };
                let vision = vision_status(&value)
                    .map(|status| format!("\n{status}"))
                    .unwrap_or_default();
                let desktop = if value["desktop"]["installed"] == true {
                    let status = if value["desktop"]["doctor"]["status"] == "ok" {
                        "ready"
                    } else {
                        "needs attention"
                    };
                    format!("\nDesktop control: DeskDive {status}")
                } else {
                    "\nDesktop control: DeskDive not installed".to_string()
                };
                let mut output = format!(
                    "Session service {version} · Connected\n{power}{vision}{desktop}{setup}\nSaved sessions: {count}"
                );
                let roots = document_roots(&value);
                if !roots.is_empty() {
                    output.push_str("\n\nDocument folders");
                    for root in roots {
                        output.push_str(&format!("\n• {}", root.display()));
                    }
                }
                self.present("Diagnostics", &output, true);
            }
            Request::Model3dCreate => match model3d::Job::from_value(&value) {
                Ok(job) => {
                    if let Some(pending) = self.pending.take() {
                        self.live.append(
                            "You · 3D design",
                            &pending.draft,
                            true,
                            pending.attachment.as_ref(),
                            self.mtm,
                        );
                    }
                    self.live.append("3D task", &job.id, false, None, self.mtm);
                    self.copy_text.clone_from(&job.id);
                    self.ask_copy.clone_from(&job.id);
                    self.model3d.submission = None;
                    self.model3d.poll_unavailable = None;
                    self.model3d.ask = Some(job);
                }
                Err(error) => {
                    self.restore_draft();
                    self.feedback(&error);
                }
            },
            Request::Model3dUpdate(id, sharing) => match self.replace_model3d(&id, &value) {
                Ok(()) if sharing => self.feedback(if value["shared"] == true {
                    "Shared with local MCP clients."
                } else {
                    "MCP sharing removed."
                }),
                Ok(()) => {}
                Err(error) => self.feedback(&error),
            },
        }
    }

    fn finish_ask(&mut self, value: &Value) {
        let receipt = &value["receipt"];
        if is_ask_cancelled(value) {
            self.restore_draft();
            self.transient_feedback("Request stopped.");
            return;
        }
        let pending = self.pending.take();
        let memory = pending.as_ref().is_some_and(|draft| draft.memory_only);
        self.clarification = pending
            .as_ref()
            .filter(|_| !memory && receipt["clarification"].is_object())
            .map(|draft| draft.original.clone());
        if value["exit_code"] == 0 {
            self.memory_only = false;
            if let Some(id) = receipt["session_id"].as_str() {
                self.conversation = Some(id.to_owned());
            }
            if receipt["document_context"] == true
                && let Some(attachment) = pending.and_then(|draft| draft.attachment)
            {
                self.document = Some(attachment);
            }
        } else {
            self.pending = pending;
            self.restore_draft();
        }

        let notes = receipt_notes(value);
        let names = notes
            .iter()
            .map(|note| note.file.as_str())
            .collect::<Vec<_>>()
            .join("\n");
        let answer = if receipt["answer"].is_null()
            && receipt["partial_answer"].is_null()
            && !names.is_empty()
        {
            names.as_str()
        } else {
            answer_text(value)
        };
        let copy = receipt["answer"].is_string() || receipt["partial_answer"].is_string();
        let speaker = format_answer_speaker(
            if memory { "Saved memories" } else { "Fluxibri" },
            receipt,
        );
        self.present(&speaker, answer, copy);
        if self.tab == Tab::Ask {
            self.live.add_sources(&receipt["sources"], self.mtm);
            self.preview_map(Tab::Ask, &receipt["map_places"]);
            if copy {
                self.copy_text = answer_sources::copy_text(answer, &receipt["sources"]);
                self.ask_copy.clone_from(&self.copy_text);
            }
        }
        if let Some(ws) = receipt.get("workspace_note").filter(|v| v.is_object()) {
            let ws_url = ws["url"].as_str().unwrap_or("").trim();
            let ws_memo = ws["memo_id"].as_str().unwrap_or("").trim();
            if !ws_url.is_empty() {
                self.last_workspace_url = Some(ws_url.to_owned());
                self.last_workspace_memo = (!ws_memo.is_empty()).then(|| ws_memo.to_owned());
                self.feedback("Workspace note exported — open via More → Workspace (EdgeEver)…");
            }
        }
        self.ask_notes = notes.clone();
        self.set_notes(notes);
        if copy && let Some(error) = receipt["error"].as_str() {
            self.feedback(error);
        } else if receipt["partial_answer"].is_string() {
            self.feedback("The model reached its length limit.");
        }
    }

    fn restore_draft(&mut self) {
        if let Some(pending) = self.pending.take() {
            self.input.setStringValue(&string(&pending.draft));
            self.draft = pending.attachment;
            self.memory_only = pending.memory_only;
        }
    }

    fn present(&mut self, speaker: &str, body: &str, copy: bool) {
        if self.tab == Tab::Ask {
            self.live.append(speaker, body, false, None, self.mtm);
        } else {
            self.archive.clear();
            self.archive.append(speaker, body, false, None, self.mtm);
        }
        if copy {
            self.copy_text = body.to_owned();
            if self.tab == Tab::Ask {
                self.ask_copy.clone_from(&self.copy_text);
            }
        } else if self.tab != Tab::Ask {
            self.copy_text.clear();
        }
    }

    fn task_status(&mut self, value: &Value) {
        if let Some(message) = value["scheduler"]["message"].as_str() {
            self.feedback(message);
        }
    }

    fn fill_records(&mut self, value: &Value, selected: Option<String>) {
        let tasks = self.tab == Tab::Tasks;
        self.conversations_items.clear();
        self.task_items.clear();
        self.selected_conversation = None;
        if tasks {
            let items: Vec<_> = rows(&value["pending"])
                .iter()
                .chain(rows(&value["finished"]))
                .chain(rows(&value["model3d"]))
                .collect();
            for item in items {
                let Some(id) = item["id"].as_str() else {
                    continue;
                };
                let title = text(&item["prompt"])
                    .split_whitespace()
                    .collect::<Vec<_>>()
                    .join(" ");
                let title: String = title.chars().take(96).collect();
                let is_model3d = item["kind"] == "model3d";
                let state = item["state"].as_str().unwrap_or("pending").to_owned();
                self.task_items.push(TaskEntry {
                    id: id.to_owned(),
                    title: if title.is_empty() {
                        format!("Task #{id}")
                    } else {
                        title
                    },
                    state,
                    is_model3d,
                });
            }
            self.selected_record_id = selected
                .filter(|id| self.task_items.iter().any(|t| &t.id == id))
                .or_else(|| self.task_items.first().map(|t| t.id.clone()));
            self.rebuild_records_list();
            if self.task_items.is_empty() {
                self.model3d.task = None;
                self.present("Tasks", "No queued or finished tasks.", false);
                self.task_status(value);
            } else {
                self.open_record();
            }
        } else {
            for item in rows(&value["sessions"]) {
                let Some(id) = item["id"].as_str() else {
                    continue;
                };
                let title = text(&item["title"])
                    .split_whitespace()
                    .collect::<Vec<_>>()
                    .join(" ");
                let title: String = title.chars().take(96).collect();
                let turn_count = item["turn_count"]
                    .as_u64()
                    .or_else(|| item["turns"].as_u64())
                    .map(|n| n as usize);
                self.conversations_items.push(ConversationEntry {
                    id: id.to_owned(),
                    title: if title.is_empty() {
                        "Conversation".into()
                    } else {
                        title
                    },
                    updated_at: item["updated_at"].as_str().unwrap_or("").to_owned(),
                    kind: item["kind"].as_str().unwrap_or("text").to_owned(),
                    turn_count,
                });
            }
            self.selected_record_id = selected
                .filter(|id| self.conversations_items.iter().any(|c| &c.id == id))
                .or_else(|| self.conversations_items.first().map(|c| c.id.clone()));
            self.rebuild_records_list();
            if self.conversations_items.is_empty() {
                self.present("Conversations", "No saved conversations.", false);
            } else {
                self.open_record();
            }
        }
    }

    fn history(&mut self, value: &Value, id: String) {
        let mut notes = Vec::new();
        for row in rows(&value["notes"]) {
            if let Some(file) = row["file"].as_str()
                && !notes.iter().any(|note: &Note| note.file == file)
            {
                notes.push(Note {
                    session: id.clone(),
                    file: file.into(),
                });
            }
        }
        self.selected_conversation = Some(LoadedConversation {
            id: id.clone(),
            history: value.clone(),
            notes: notes.clone(),
        });
        self.set_notes(notes);
        let turns = rows(&value["turns"]);
        let work = &value["work_checkpoint"];
        let unanswered = &value["unanswered"];
        self.recovery = work["id"]
            .as_str()
            .filter(|_| work["stage"] != "saved")
            .map(|work_id| Recovery {
                params: json!({"resume": work_id, "progress": true}),
                memory_only: false,
            });
        let scoped_pending = (unanswered["memory_only"] == true).then_some(unanswered);
        let failed = unanswered.is_null().then(|| retryable(turns)).flatten();
        let retry = scoped_pending
            .or(failed.filter(|turn| turn["memory_only"] == true || self.recovery.is_none()));
        if let Some(turn) = retry
            && let Some(question) = turn["user"]
                .as_str()
                .filter(|question| !question.is_empty())
        {
            let memory_only = turn["memory_only"] == true;
            let mut params = json!({"question": question, "progress": true});
            if memory_only {
                params["session_id"] = json!(id);
            }
            self.recovery = Some(Recovery {
                params,
                memory_only,
            });
            self.recover.setTitle(&string(if memory_only {
                "Retry memory"
            } else {
                "Try again"
            }));
        } else if self.recovery.is_some() {
            self.recover.setTitle(&string("Resume work"));
        }

        self.archive.clear();
        let (full_copy, _, map_candidate) =
            populate_conversation_timeline(&mut self.archive, value, self.mtm);
        if self.archive.is_empty() {
            self.archive.append(
                "Conversation",
                "This conversation has no recorded turns.",
                false,
                None,
                self.mtm,
            );
        }
        self.archive.scroll_to_top();
        let loaded_turns = turns.len();
        if let Some(entry) = self.conversations_items.iter_mut().find(|c| c.id == id)
            && entry.turn_count != Some(loaded_turns)
            && loaded_turns > 0
        {
            entry.turn_count = Some(loaded_turns);
            self.rebuild_records_list();
        }
        self.copy_text = full_copy;
        if let Some(places) = map_candidate {
            self.preview_map(Tab::Conversations, &places);
        }
    }

    fn refresh_inputs(&mut self) {
        let inputs = match session::audio_inputs() {
            Ok(devices) => devices,
            Err(error) => {
                self.feedback(&error);
                return;
            }
        };
        self.mic_picker.removeAllItems();
        self.mic_picker
            .addItemWithTitle(&string("Default microphone"));
        let mut selected = 0;
        for (index, name) in inputs.iter().enumerate() {
            self.mic_picker.addItemWithTitle(&string(name));
            if self.chosen_mic.as_ref() == Some(name) {
                selected = index + 1;
            }
        }
        if selected == 0
            && let Some(name) = &self.chosen_mic
        {
            self.mic_picker.addItemWithTitle(&string(name));
            selected = inputs.len() + 1;
        }
        self.mic_picker.selectItemAtIndex(selected as isize);
    }

    fn choose_input(&mut self) {
        let key = string(MIC_PREFERENCE);
        let prefs = NSUserDefaults::standardUserDefaults();
        if self.mic_picker.indexOfSelectedItem() > 0
            && let Some(item) = self.mic_picker.selectedItem()
        {
            let name = item.title();
            self.chosen_mic = Some(name.to_string());
            unsafe {
                prefs.setObject_forKey(Some(name.as_ref()), &key);
            }
        } else {
            self.chosen_mic = None;
            prefs.removeObjectForKey(&key);
        }
    }

    fn toggle_voice(&mut self) {
        if let Some(voice) = &self.voice {
            voice.stop();
            self.stop_voice_activity();
            self.layout();
            return;
        }
        if self.busy || self.tab != Tab::Ask {
            return;
        }
        if self.pi_missing || self.voice_route_missing {
            self.feedback("Voice needs setup. Choose More → Diagnostics for details.");
            return;
        }
        let voice = Arc::new(Voice::new());
        self.voice = Some(Arc::clone(&voice));
        self.stop_voice_activity();
        self.phase = VoicePhase {
            local: "permission".into(),
            ..VoicePhase::default()
        };
        self.spoken_reply.clear();
        self.feedback("");
        self.layout();
        let socket = self.socket.clone();
        let input = self.chosen_mic.clone();
        let context = self.conversation.clone();
        std::thread::spawn(move || {
            voice.run(&socket, input.as_deref(), context.as_deref(), &|event| {
                post(Incoming::Voice(event))
            })
        });
    }

    fn apply_voice_synthesis(&mut self, voice: SpeechVoice) {
        let label = voice.label();
        let tip = if voice.model.is_empty() {
            label.to_owned()
        } else {
            format!("Speech model · {}", voice.model)
        };
        let acc = if voice.model.is_empty() {
            label.to_owned()
        } else {
            format!("{label}, {}", voice.model)
        };
        self.voice_synthesis.setStringValue(&string(label));
        self.voice_synthesis.setToolTip(Some(&string(&tip)));
        description(&self.voice_synthesis, &acc);
        self.phase.speech_voice = Some(voice);
    }

    fn voice_event(&mut self, event: VoiceEvent) -> bool {
        if let VoiceEvent::Finished(error) = event {
            self.voice = None;
            self.phase = VoicePhase::default();
            self.stop_voice_activity();
            self.idle_voice_detail = error.as_ref().map(|_| "Voice unavailable");
            if let Some(error) = error {
                self.present("Voice", &error, false);
            }
            self.layout();
            self.status();
            self.focus();
            return self.quitting;
        }
        if self.voice.as_ref().is_none_or(|voice| voice.is_stopping()) {
            return false;
        }
        let was_activity = self.activity.is_active();
        let base_act_h = self.metrics().activity_h;
        let prev_act_h = if was_activity {
            self.activity.desired_height(base_act_h)
        } else {
            0.0
        };
        match event {
            VoiceEvent::Local(local) => {
                self.phase.local = local;
                if self.phase.local == "playback" {
                    if self.activity.is_active() {
                        self.activity.apply_event(
                            &json!({"kind": "stage", "stage": "speaking"}),
                            Instant::now(),
                        );
                    }
                } else if self.phase.server_done && self.activity.is_active() {
                    self.stop_voice_activity();
                }
            }
            VoiceEvent::Input(input) => self.phase.input = input,
            VoiceEvent::ManualCapture(enabled) => self.phase.manual_enabled = enabled,
            VoiceEvent::Stage(stage) => {
                if stage == "done" {
                    self.phase.server_done = true;
                    self.phase.stage.clear();
                    if self.phase.reply_appended {
                        let speaker = format_voice_speaker(
                            &self.persona,
                            &self.phase.route_model,
                            &self.phase.route_channel,
                            self.phase.turn_elapsed(),
                        );
                        self.live.update_last_speaker(&speaker);
                    }
                    if self.phase.local == "playback" {
                        if self.activity.is_active() {
                            self.activity.apply_event(
                                &json!({"kind": "stage", "stage": "speaking"}),
                                Instant::now(),
                            );
                        }
                    } else if self.activity.is_active() {
                        self.stop_voice_activity();
                    }
                } else if stage == "transcribing" {
                    let needs_reset = !self.activity.is_active()
                        || self.phase.stage != "transcribing"
                        || self.phase.server_done;
                    self.phase.stage = stage;
                    if needs_reset {
                        self.phase.reset_turn();
                        self.spoken_reply.clear();
                        self.start_voice_activity("Transcribing");
                    }
                } else {
                    self.phase.stage = stage.clone();
                    if !self.activity.is_active() {
                        let title = self.phase.title().into_owned();
                        self.start_voice_activity(&title);
                    }
                    let event = if let Some(tool) = stage.strip_prefix("tool:") {
                        json!({"kind": "stage", "stage": "tool", "tool": tool})
                    } else {
                        json!({"kind": "stage", "stage": stage})
                    };
                    self.activity.apply_event(&event, Instant::now());
                }
            }
            VoiceEvent::Level(level) => {
                self.phase.mic = if self.phase.muted { 0.0 } else { level };
                self.voice_meter.set_fraction(self.phase.mic);
                let clamped = self.phase.mic.clamp(0.0, 1.0);
                if !views::reduce_motion()
                    && self.window.isVisible()
                    && self
                        .window
                        .occlusionState()
                        .contains(NSWindowOcclusionState::Visible)
                {
                    self.voice_card.set_glow(0.45 + 0.55 * clamped);
                    self.voice_card.set_phase(0.55 - 0.45 * clamped);
                }
                return false;
            }
            VoiceEvent::Conversation(id) => self.conversation = Some(id),
            VoiceEvent::Transcript(text) => {
                if self.phase.server_done || self.phase.turn_started.is_none() {
                    self.phase.reset_turn();
                }
                self.spoken_reply.clear();
                self.phase.finding.clear();
                self.phase.reply_appended = false;
                self.phase.stage = "thinking".into();
                if !self.activity.is_active() {
                    self.start_voice_activity("Thinking");
                }
                self.activity.apply_event(
                    &json!({"kind": "stage", "stage": "thinking"}),
                    Instant::now(),
                );
                self.live.append("You", &text, true, None, self.mtm);
                self.empty.setHidden(true);
            }
            VoiceEvent::Reply(chunk) => {
                let first = self.spoken_reply.is_empty();
                self.spoken_reply.push_str(&chunk);
                if first {
                    let speaker = format_voice_speaker(
                        &self.persona,
                        &self.phase.route_model,
                        &self.phase.route_channel,
                        self.phase.turn_elapsed(),
                    );
                    self.live
                        .append(&speaker, &self.spoken_reply, false, None, self.mtm);
                    self.phase.reply_appended = true;
                } else {
                    self.live.update_last(&self.spoken_reply);
                }
                self.phase.stage = "speaking".into();
                if self.activity.is_active() {
                    self.activity.apply_event(
                        &json!({"kind": "stage", "stage": "speaking"}),
                        Instant::now(),
                    );
                }
                self.copy_text.clone_from(&self.spoken_reply);
                self.ask_copy.clone_from(&self.copy_text);
                self.empty.setHidden(true);
            }
            VoiceEvent::Activity(value) => {
                let now = Instant::now();
                let kind = value["kind"].as_str().unwrap_or_default();
                match kind {
                    "cluster" => {
                        if let Some(summary) = ClusterSummary::from_activity(&value) {
                            self.set_cluster_summary(Some(summary));
                        }
                        if self.activity.is_active() {
                            self.activity.apply_event(&value, now);
                        }
                    }
                    "grant" => {
                        if let Some(secs) = value["seconds"]
                            .as_u64()
                            .or_else(|| value["seconds_left"].as_u64())
                        {
                            self.phase.grant_seconds = Some(secs);
                        }
                        if let Some(tier) = value["tts_tier"]
                            .as_str()
                            .map(str::trim)
                            .filter(|s| !s.is_empty())
                        {
                            self.phase.grant_tts_tier = tier.to_owned();
                        }
                        if self.activity.is_active() {
                            self.activity.apply_event(&value, now);
                        }
                    }
                    "asr" => {
                        if !self.activity.is_active() {
                            self.start_voice_activity("Transcribing");
                        }
                        self.activity.apply_event(&value, now);
                    }
                    "route" => {
                        let model = value["model"].as_str().unwrap_or_default().trim();
                        let channel = value["channel"].as_str().unwrap_or_default().trim();
                        if !model.is_empty() {
                            self.phase.route_model = model.to_owned();
                        }
                        if !channel.is_empty() {
                            self.phase.route_channel = channel.to_owned();
                        }
                        if !self.phase.route_model.is_empty()
                            || !self.phase.route_channel.is_empty()
                        {
                            self.phase.route = format_route_label(
                                &self.phase.route_channel,
                                &self.phase.route_model,
                            );
                            if self.phase.reply_appended {
                                let speaker = format_voice_speaker(
                                    &self.persona,
                                    &self.phase.route_model,
                                    &self.phase.route_channel,
                                    self.phase.turn_elapsed(),
                                );
                                self.live.update_last_speaker(&speaker);
                            }
                        }
                        if self.activity.is_active() {
                            self.activity.apply_event(&value, now);
                        }
                    }
                    "tts" => {
                        if let Some(voice) = SpeechVoice::from_tts_activity(&value) {
                            let update = self.phase.speech_voice.as_ref().is_none_or(|current| {
                                current.tier() != voice.tier()
                                    || (!voice.model.is_empty() && current.model != voice.model)
                            });
                            if update {
                                self.apply_voice_synthesis(voice);
                            }
                        }
                        if self.activity.is_active() {
                            self.activity.apply_event(&value, now);
                        }
                    }
                    "stage" => {
                        if let Some(stage) = value["stage"]
                            .as_str()
                            .map(str::trim)
                            .filter(|s| !s.is_empty())
                            && stage != "done"
                        {
                            self.phase.stage = stage.to_owned();
                        }
                        if self.activity.is_active() {
                            self.activity.apply_event(&value, now);
                        }
                    }
                    "finding" => {
                        if let Some(finding) = value["text"]
                            .as_str()
                            .or_else(|| value["finding"].as_str())
                            .or_else(|| value["summary"].as_str())
                            .map(str::trim)
                            .filter(|s| !s.is_empty())
                        {
                            self.phase.finding = finding.to_owned();
                        }
                        if self.activity.is_active() {
                            self.activity.apply_event(&value, now);
                        }
                    }
                    "budget" => {
                        if self.activity.is_active() {
                            self.activity.apply_event(&value, now);
                        }
                    }
                    _ => {
                        let model = value["model"].as_str().unwrap_or_default().trim();
                        let channel = value["channel"].as_str().unwrap_or_default().trim();
                        if !model.is_empty() {
                            self.phase.route_model = model.to_owned();
                        }
                        if !channel.is_empty() {
                            self.phase.route_channel = channel.to_owned();
                        }
                        if !model.is_empty() || !channel.is_empty() {
                            self.phase.route = format_route_label(
                                &self.phase.route_channel,
                                &self.phase.route_model,
                            );
                        }
                        if let Some(finding) = value["finding"]
                            .as_str()
                            .or_else(|| value["text"].as_str())
                            .or_else(|| value["summary"].as_str())
                            .map(str::trim)
                            .filter(|s| !s.is_empty())
                        {
                            self.phase.finding = finding.to_owned();
                        } else if let (Some(done), Some(total)) = (
                            value["sections_done"].as_u64(),
                            value["sections_total"].as_u64(),
                        ) {
                            self.phase.finding = format!("{done}/{total} sections saved");
                            if self.activity.is_active() {
                                self.activity.apply_event(
                                    &json!({
                                        "kind": "stage",
                                        "stage": "writing",
                                        "done": done,
                                        "total": total,
                                    }),
                                    now,
                                );
                            }
                        }
                    }
                }
            }
            VoiceEvent::SpeechVoice(voice) => {
                let changed = self.phase.speech_voice.as_ref() != Some(&voice);
                if self.activity.is_active() {
                    self.activity.apply_event(
                        &json!({
                            "kind": "tts",
                            "tier": voice.tier(),
                            "model": voice.model,
                            "fallback": false,
                        }),
                        Instant::now(),
                    );
                }
                if !changed {
                    if was_activity != self.activity.is_active() {
                        self.layout();
                    }
                    return false;
                }
                self.apply_voice_synthesis(voice);
            }
            VoiceEvent::Sources(value) => {
                if !self.spoken_reply.is_empty() {
                    let sources = &value["sources"];
                    self.live.add_sources(sources, self.mtm);
                    self.preview_map(Tab::Ask, &value["map_places"]);
                    self.copy_text = answer_sources::copy_text(&self.spoken_reply, sources);
                    self.ask_copy.clone_from(&self.copy_text);
                }
            }
            VoiceEvent::Notice(message) => {
                self.feedback(&message);
            }
            VoiceEvent::Finished(_) => unreachable!(),
        }
        let next_act_h = if self.activity.is_active() {
            self.activity.desired_height(base_act_h)
        } else {
            0.0
        };
        if was_activity != self.activity.is_active() || (next_act_h - prev_act_h).abs() > 0.5 {
            self.layout();
        } else {
            self.show_voice();
        }
        false
    }
}

fn workspace_height(screen: Option<&NSScreen>) -> f64 {
    screen.map_or(620.0, |screen| {
        (screen.visibleFrame().size.height - 40.0).clamp(320.0, 680.0)
    })
}

fn format_route_label(channel: &str, model: &str) -> String {
    match (!channel.is_empty() && channel != "default", !model.is_empty()) {
        (true, true) => format!("{channel} · {model}"),
        (false, true) => model.to_owned(),
        (true, false) => channel.to_owned(),
        (false, false) => String::new(),
    }
}

fn format_voice_speaker(
    base: &str,
    model: &str,
    channel: &str,
    elapsed: Option<Duration>,
) -> String {
    let mut parts = vec![base.to_owned()];
    if !model.is_empty() {
        parts.push(model.to_owned());
    }
    if !channel.is_empty() && channel != "default" {
        parts.push(channel.to_owned());
    }
    if let Some(dur) = elapsed.filter(|d| d.as_millis() >= 100) {
        parts.push(format!("{:.1}s", dur.as_secs_f64()));
    }
    parts.join(" · ")
}

fn compact_solar_readings(readings: &str, pv_w: Option<f64>, surplus_w: Option<f64>) -> String {
    match (pv_w, surplus_w) {
        (Some(solar), Some(surplus)) if solar.is_finite() && surplus.is_finite() => {
            let s = if solar >= 1000.0 {
                format!("{:.1} kW", solar / 1000.0)
            } else {
                format!("{solar:.0} W")
            };
            let p = if surplus.abs() >= 1000.0 {
                format!("{:+.1} kW", surplus / 1000.0)
            } else {
                format!("{surplus:+.0} W")
            };
            format!("{s} · {p}")
        }
        _ => readings.to_owned(),
    }
}

fn compact_surplus_only(surplus_w: Option<f64>) -> String {
    match surplus_w {
        Some(surplus) if surplus.is_finite() => {
            if surplus.abs() >= 1000.0 {
                format!("{:+.1} kW", surplus / 1000.0)
            } else {
                format!("{surplus:+.0} W")
            }
        }
        _ => String::new(),
    }
}

#[cfg(test)]
fn energy_value_candidates(
    readings: &str,
    pv_w: Option<f64>,
    surplus_w: Option<f64>,
    cluster: Option<&ClusterSummary>,
) -> Vec<String> {
    energy_value_candidates_full(readings, pv_w, surplus_w, false, cluster)
}

fn energy_value_candidates_full(
    readings: &str,
    pv_w: Option<f64>,
    surplus_w: Option<f64>,
    burst_ready: bool,
    cluster: Option<&ClusterSummary>,
) -> Vec<String> {
    let mut out = Vec::new();
    let full_cluster = cluster.map(ClusterSummary::compact_label).unwrap_or_default();
    let short_cluster = cluster.map(ClusterSummary::short_label).unwrap_or_default();
    let short_solar = compact_solar_readings(readings, pv_w, surplus_w);
    let surplus_only = compact_surplus_only(surplus_w);
    let mut push_unique = |candidate: String| {
        if !candidate.is_empty() && !out.contains(&candidate) {
            out.push(candidate);
        }
    };
    match (!readings.is_empty(), !full_cluster.is_empty()) {
        (true, true) => {
            if burst_ready {
                push_unique(format!("{readings} · Burst ready · {full_cluster}"));
                if !short_cluster.is_empty() && short_cluster != full_cluster {
                    push_unique(format!("{readings} · Burst ready · {short_cluster}"));
                }
                if !short_solar.is_empty() && short_solar != readings {
                    push_unique(format!("{short_solar} · Burst ready · {full_cluster}"));
                    push_unique(format!("{short_solar} · Burst · {short_cluster}"));
                }
            }
            push_unique(format!("{readings} · {full_cluster}"));
            if !short_cluster.is_empty() && short_cluster != full_cluster {
                push_unique(format!("{readings} · {short_cluster}"));
            }
            if !short_solar.is_empty() && short_solar != readings {
                push_unique(format!("{short_solar} · {full_cluster}"));
                if !short_cluster.is_empty() && short_cluster != full_cluster {
                    push_unique(format!("{short_solar} · {short_cluster}"));
                }
            }
            if !surplus_only.is_empty() {
                push_unique(format!("{surplus_only} · {short_cluster}"));
            }
            if burst_ready && !short_solar.is_empty() {
                push_unique(format!("{short_solar} · Burst ready"));
                push_unique(format!("{short_solar} · Burst"));
            }
            if readings == "Energy limits off" {
                push_unique(full_cluster.clone());
                if !short_cluster.is_empty() {
                    push_unique(short_cluster.clone());
                }
            }
            push_unique(readings.to_owned());
            if !short_solar.is_empty() {
                push_unique(short_solar);
            }
            if !surplus_only.is_empty() {
                push_unique(surplus_only);
            }
            if !short_cluster.is_empty() {
                push_unique(short_cluster);
            }
        }
        (true, false) => {
            if burst_ready {
                push_unique(format!("{readings} · Burst ready"));
                if !short_solar.is_empty() && short_solar != readings {
                    push_unique(format!("{short_solar} · Burst ready"));
                    push_unique(format!("{short_solar} · Burst"));
                }
            }
            push_unique(readings.to_owned());
            if !short_solar.is_empty() && short_solar != readings {
                push_unique(short_solar);
            }
            if !surplus_only.is_empty() {
                push_unique(surplus_only);
            }
        }
        (false, true) => {
            if burst_ready {
                push_unique(format!("Burst ready · {full_cluster}"));
                if !short_cluster.is_empty() {
                    push_unique(format!("Burst · {short_cluster}"));
                }
            }
            push_unique(full_cluster);
            if !short_cluster.is_empty() {
                push_unique(short_cluster);
            }
        }
        (false, false) => {
            if burst_ready {
                push_unique("Burst ready".to_owned());
            }
        }
    }
    out
}

fn format_answer_speaker(base: &str, receipt: &Value) -> String {
    let Some(model) = receipt["served_model"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
    else {
        return base.to_owned();
    };
    let mut parts = vec![base.to_owned(), model.to_owned()];
    if let Some(channel) = receipt["served_channel"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty() && *s != "default")
    {
        parts.push(channel.to_owned());
    }
    if let Some(ms) = receipt["elapsed_ms"].as_u64().filter(|ms| *ms > 0) {
        parts.push(format!("{:.1}s", ms as f64 / 1000.0));
    }
    parts.join(" · ")
}

fn populate_conversation_timeline(
    timeline: &mut Timeline,
    value: &Value,
    mtm: MainThreadMarker,
) -> (String, String, Option<Value>) {
    let turns = rows(&value["turns"]);
    let unanswered = &value["unanswered"];
    let mut copy = Vec::new();
    let mut last_assistant = String::new();
    let mut map_candidate = None;
    for turn in turns {
        let memory = turn["memory_only"] == true;
        for (speaker, item, user, sources) in [
            (
                if memory { "You · Memory only" } else { "You" },
                &turn["user"],
                true,
                None,
            ),
            (
                if memory { "Saved memories" } else { "Fluxibri" },
                &turn["assistant"],
                false,
                Some(&turn["sources"]),
            ),
            ("Turn failed", &turn["failure"]["message"], false, None),
        ] {
            if let Some(line) = item.as_str().filter(|line| !line.is_empty()) {
                timeline.append(speaker, line, user, None, mtm);
                map_candidate = sources.map(|_| turn["map_places"].clone());
                if let Some(sources) = sources {
                    timeline.add_sources(sources, mtm);
                    timeline.add_map_link(&turn["map_places"], mtm);
                    let answer = answer_sources::copy_text(line, sources);
                    last_assistant = answer.clone();
                    copy.push(format!("{speaker}: {answer}"));
                } else {
                    copy.push(format!("{speaker}: {line}"));
                }
            }
        }
    }
    if let Some(question) = unanswered["user"].as_str() {
        map_candidate = None;
        let label = if unanswered["memory_only"] == true {
            "Pending memory question"
        } else {
            "Pending question"
        };
        timeline.append(label, question, false, None, mtm);
        copy.push(format!("{label}: {question}"));
    }
    if let Some(status) = value["work_status_text"]
        .as_str()
        .filter(|text| !text.is_empty())
    {
        map_candidate = None;
        timeline.append("Work status", status, false, None, mtm);
    }
    (copy.join("\n\n"), last_assistant, map_candidate)
}

fn is_ask_cancelled(value: &Value) -> bool {
    value["cancelled"] == true
        || value["receipt"]["cancelled"] == true
        || value["receipt"]["error_type"] == "cancelled"
}

fn configured_socket() -> PathBuf {
    session::default_socket()
}

fn document_roots(value: &Value) -> Vec<PathBuf> {
    if let Some(roots) = value["document_roots"].as_array() {
        return roots
            .iter()
            .filter_map(Value::as_str)
            .map(PathBuf::from)
            .filter(|root| root.is_absolute() && root.parent().is_some())
            .collect();
    }
    // Older session services return an effective profile without document folders.
    [
        PathBuf::from(std::env::var_os("HOME").unwrap_or_default()),
        PathBuf::from("/tmp"),
        PathBuf::from("/Volumes"),
        std::env::temp_dir(),
    ]
    .iter()
    .filter_map(|root| std::fs::canonicalize(root).ok())
    .filter(|root| root.parent().is_some())
    .collect()
}

fn power_summary(value: &Value) -> PowerSummary {
    let power = &value["power"];
    let mode = power["mode"]
        .as_str()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_owned);
    if power["reachable"] != true {
        return PowerSummary {
            title: "Powergate unavailable",
            readings: String::new(),
            pv_w: None,
            surplus_w: None,
            battery_soc: None,
            mode,
            simulated: false,
            burst: None,
            tone: EnergyTone::Unavailable,
        };
    }
    if mode.as_deref() == Some("off") {
        return PowerSummary {
            title: "Dev override",
            readings: "Energy limits off".into(),
            pv_w: None,
            surplus_w: None,
            battery_soc: None,
            mode,
            simulated: false,
            burst: None,
            tone: EnergyTone::Development,
        };
    }
    if !text(&power["error"]).is_empty() {
        return PowerSummary {
            title: "Power reading unavailable",
            readings: String::new(),
            pv_w: None,
            surplus_w: None,
            battery_soc: None,
            mode,
            simulated: false,
            burst: None,
            tone: EnergyTone::Unavailable,
        };
    }
    let allowed = power["decision"]["allowed"] == true;
    let simulated = power["source"] == "simulated";
    let status = match (allowed, simulated) {
        (true, true) => "Power available · Simulation",
        (false, true) => "Waiting · Simulation",
        (true, false) => "Power available",
        (false, false) => "Waiting for power",
    };
    let pv_w = power["signals"]["pv_w"]
        .as_f64()
        .filter(|v| v.is_finite());
    let surplus_w = power["decision"]["surplus_w"]
        .as_f64()
        .filter(|v| v.is_finite());
    let battery_soc = power["signals"]["battery_soc"]
        .as_f64()
        .filter(|v| v.is_finite());
    let burst = session::BurstState::from_power(power);
    let readings = match (pv_w, surplus_w) {
        (Some(solar), Some(surplus)) => {
            format!("{solar:.0} W solar · {surplus:+.0} W surplus")
        }
        _ if mode.as_deref() == Some("on") && !simulated => "Metered".into(),
        _ => String::new(),
    };
    PowerSummary {
        title: status,
        readings,
        pv_w,
        surplus_w,
        battery_soc,
        mode,
        simulated,
        burst,
        tone: if allowed {
            EnergyTone::Available
        } else {
            EnergyTone::Waiting
        },
    }
}

fn voice_route_missing(value: &Value) -> bool {
    value["power"]["reachable"] == true && !value["power"]["voice"]["allowed"].is_boolean()
}

fn vision_status(value: &Value) -> Option<&'static str> {
    let vision = &value["power"]["vision"];
    if !vision["allowed"].is_boolean() {
        return None;
    }
    Some(if vision["allowed"] == true {
        "Vision ready"
    } else {
        "Vision waiting for power"
    })
}

fn voice_status(value: &Value) -> Option<&'static str> {
    let power = &value["power"];
    let voice = &power["voice"];
    let detail = if value["setup"]["pi_runner_available"] == false {
        "Ask and Voice need Pi"
    } else if power["reachable"] != true {
        "Powergate unavailable"
    } else if voice_route_missing(value) {
        "Voice needs setup"
    } else if !text(&power["error"]).is_empty() {
        "Energy reading unavailable"
    } else if voice["image_busy"] == true {
        "Waiting for image render"
    } else if voice["busy"] == true {
        "Microphone in use"
    } else if voice["allowed"] == true {
        return None;
    } else {
        "Waiting for power"
    };
    Some(detail)
}

fn rows(value: &Value) -> &[Value] {
    value.as_array().map(Vec::as_slice).unwrap_or_default()
}
fn text(value: &Value) -> &str {
    value.as_str().unwrap_or_default()
}

fn answer_text(value: &Value) -> &str {
    let receipt = &value["receipt"];
    [
        &receipt["clarification"]["prompt"],
        &receipt["answer"],
        &receipt["partial_answer"],
        &receipt["error"],
        &value["output"],
    ]
    .into_iter()
    .find_map(|value| value.as_str().filter(|text| !text.is_empty()))
    .unwrap_or("Fluxibri returned no answer.")
}

fn receipt_notes(value: &Value) -> Vec<Note> {
    let receipt = &value["receipt"];
    let Some(id) = receipt["session_id"].as_str() else {
        return Vec::new();
    };
    rows(&receipt["notes"])
        .iter()
        .filter_map(|file| {
            file.as_str().map(|file| Note {
                session: id.into(),
                file: file.into(),
            })
        })
        .collect()
}

fn ask_method(memory_only: bool) -> &'static str {
    if memory_only {
        "session.ask_memory"
    } else {
        "session.ask"
    }
}

fn retryable(turns: &[Value]) -> Option<&Value> {
    let mut answered = std::collections::HashSet::new();
    for turn in turns.iter().rev() {
        let Some(question) = turn["user"]
            .as_str()
            .filter(|question| !question.is_empty())
        else {
            continue;
        };
        let identity = (question, turn["memory_only"] == true);
        if turn["assistant"]
            .as_str()
            .is_some_and(|answer| !answer.is_empty())
        {
            answered.insert(identity);
        } else if turn["failure"]["retryable"] == true
            && turn["work_id"].is_null()
            && !answered.contains(&identity)
        {
            return Some(turn);
        }
    }
    None
}

fn wants_photo_booth(text: &str) -> bool {
    text.eq_ignore_ascii_case("/cheese") || text == "📸"
}

fn main() {
    let mut args = std::env::args_os().skip(1);
    let command = args.next();
    #[cfg(debug_assertions)]
    if command
        .as_deref()
        .is_some_and(|arg| arg == "--check-typing")
    {
        autoreleasepool(|_| layout_check::typing(args.next().is_some_and(|arg| arg == "photo")));
    }
    #[cfg(debug_assertions)]
    if command
        .as_deref()
        .is_some_and(|arg| arg == "--check-layout")
    {
        let output = args.next().map(PathBuf::from);
        if let Err(error) = autoreleasepool(|_| layout_check::run(output.as_deref())) {
            eprintln!("{error}");
            std::process::exit(1);
        }
        return;
    }
    #[cfg(debug_assertions)]
    if command
        .as_deref()
        .is_some_and(|arg| arg == "--check-3d-submit")
    {
        let Some(socket) = args.next().map(PathBuf::from) else {
            eprintln!("Usage: Fluxibri --check-3d-submit SOCKET [PROMPT] [IMAGE]");
            std::process::exit(2);
        };
        let prompt = args.next().map(|value| value.to_string_lossy().into_owned()).unwrap_or_else(||
            "A single rectangular solid. Exact dimensions 40 x 30 x 20 millimeters. One closed box with no extra parts.".into());
        let image = args.next().map(PathBuf::from);
        match autoreleasepool(|_| layout_check::submit_model3d(&socket, &prompt, image.as_deref()))
        {
            Ok(id) => println!("{id}"),
            Err(error) => {
                eprintln!("{error}");
                std::process::exit(1);
            }
        }
        return;
    }
    if command
        .as_deref()
        .is_some_and(|arg| arg == "--photo-capture-helper")
    {
        let Some(socket) = args.next().map(PathBuf::from) else {
            std::process::exit(2);
        };
        let result = autoreleasepool(|_| photo_capture::run(&socket));
        if let Err(error) = result {
            eprintln!("{error}");
            std::process::exit(1);
        }
        return;
    }
    if command
        .as_deref()
        .is_some_and(|arg| arg == "--photo-terminal")
    {
        let request = args.next().unwrap_or_default();
        let result = autoreleasepool(|_| photo_terminal::run(request));
        if let Err(error) = result {
            eprintln!("{error}");
            std::process::exit(1);
        }
        return;
    }
    if command.as_deref().is_some_and(|arg| arg == "--map") {
        let names = args
            .map(|arg| arg.to_string_lossy().into_owned())
            .collect::<Vec<_>>();
        let socket = configured_socket();
        let result = autoreleasepool(|_| {
            let mtm = MainThreadMarker::new().expect("AppKit starts on the main thread");
            map::standalone(&socket, &names, mtm)
        });
        if let Err(error) = result {
            eprintln!("{error}");
            std::process::exit(1);
        }
        return;
    }
    autoreleasepool(|_| {
        let mtm = MainThreadMarker::new().expect("AppKit starts on the main thread");
        let native = NSApplication::sharedApplication(mtm);
        let delegate: Retained<Delegate> = unsafe { msg_send![Delegate::alloc(mtm), init] };
        native.setDelegate(Some(ProtocolObject::from_ref(&*delegate)));
        native.run();
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_low_simulated_reading_still_shows_that_power_is_waiting() {
        let value = json!({
            "power": {"reachable": true, "mode": "on", "source": "simulated",
                      "signals": {"pv_w": 920.0},
                      "decision": {"allowed": false, "surplus_w": 140.0}}
        });
        let summary = power_summary(&value);
        assert_eq!(summary.title, "Waiting · Simulation");
        assert_eq!(summary.tone, EnergyTone::Waiting);
        assert_eq!(summary.pv_w, Some(920.0));
        assert_eq!(summary.surplus_w, Some(140.0));
    }

    #[test]
    fn setup_and_power_have_separate_messages() {
        let mut value = json!({
            "setup": {"pi_runner_available": false},
            "power": {"reachable": true, "error": "", "decision": {"allowed": true}}
        });
        let summary = power_summary(&value);
        assert_eq!(summary.title, "Power available");
        assert_eq!(summary.tone, EnergyTone::Available);
        assert_eq!(voice_status(&value), Some("Ask and Voice need Pi"));
        value["setup"]["pi_runner_available"] = json!(true);
        assert!(voice_route_missing(&value));
        assert_eq!(voice_status(&value), Some("Voice needs setup"));
        value["power"]["voice"] = json!({"allowed": false});
        assert!(!voice_route_missing(&value));
        assert_eq!(voice_status(&value), Some("Waiting for power"));
    }

    #[test]
    fn power_summary_reports_structured_tones_for_dev_and_unavailable_states() {
        let dev = power_summary(&json!({"power": {"reachable": true, "mode": "off"}}));
        assert_eq!(dev.title, "Dev override");
        assert_eq!(dev.readings, "Energy limits off");
        assert_eq!(dev.tone, EnergyTone::Development);
        assert_eq!(dev.pv_w, None);
        assert_eq!(dev.surplus_w, None);
        assert_eq!(dev.burst, None);

        let metered = power_summary(&json!({
            "power": {
                "reachable": true,
                "mode": "on",
                "source": "exporter",
                "signals": {"pv_w": 2180.0, "battery_soc": 82.0},
                "decision": {"allowed": true, "surplus_w": 1540.0},
                "burst": {"allowed": true, "min_surplus_w": 500.0}
            }
        }));
        assert_eq!(metered.title, "Power available");
        assert_eq!(metered.tone, EnergyTone::Available);
        assert_eq!(metered.battery_soc, Some(82.0));
        assert!(metered.burst.is_some_and(|b| b.allowed));

        let metered_no_watts = power_summary(&json!({
            "power": {
                "reachable": true,
                "mode": "on",
                "source": "exporter",
                "decision": {"allowed": true}
            }
        }));
        assert_eq!(metered_no_watts.readings, "Metered");

        let offline = power_summary(&json!({"power": {"reachable": false}}));
        assert_eq!(offline.tone, EnergyTone::Unavailable);
    }

    #[test]
    fn photo_booth_opens_only_for_a_deliberate_chat_command() {
        assert!(wants_photo_booth("/cheese"));
        assert!(wants_photo_booth("/CHEESE"));
        assert!(wants_photo_booth("📸"));
        assert!(!wants_photo_booth("What does /cheese do?"));
    }

    #[test]
    fn cancelled_ask_replies_are_detected_from_top_level_or_receipt() {
        assert!(is_ask_cancelled(&json!({"exit_code": 130, "cancelled": true})));
        assert!(is_ask_cancelled(&json!({"exit_code": 130, "receipt": {"cancelled": true}})));
        assert!(is_ask_cancelled(&json!({"exit_code": 130, "receipt": {"error_type": "cancelled"}})));
        assert!(!is_ask_cancelled(&json!({"exit_code": 0, "receipt": {"answer": "Done"}})));
        assert!(!is_ask_cancelled(&json!({"exit_code": 1, "receipt": {"error_type": "timeout"}})));
    }

    #[test]
    fn voice_keeps_showing_playback_after_server_finishes() {
        let mut phase = VoicePhase {
            local: "capture".into(),
            ..VoicePhase::default()
        };
        assert_eq!(phase.title(), "Hearing you");
        phase.local = "pause".into();
        assert_eq!(phase.title(), "Waiting for a pause");
        phase.stage = "transcribing".into();
        assert_eq!(phase.title(), "Transcribing");
        phase.stage = "asr_fallback".into();
        assert_eq!(phase.title(), "Transcribing");
        phase.stage = "tool:web_search".into();
        assert_eq!(phase.title(), "Searching the web");
        phase.stage = "tool:power_status".into();
        assert_eq!(phase.title(), "Checking solar power");
        phase.stage = "tool:system_status".into();
        assert_eq!(phase.title(), "Checking devices & energy");
        phase.stage = "tool:memory_search".into();
        assert_eq!(phase.title(), "Checking saved memory");
        phase.stage = "tool:workspace_note".into();
        assert_eq!(phase.title(), "Updating workspace");
        phase.stage = "tts_fallback".into();
        assert_eq!(phase.title(), "Speaking");
        phase.local = "playback".into();
        assert_eq!(phase.title(), "Speaking");
        phase.stage.clear();
        assert_eq!(phase.title(), "Speaking");
        phase.local = "quiet".into();
        assert_eq!(phase.title(), "Listening");
    }

    #[test]
    fn cluster_summary_parses_workspace_status_and_activity_events() {
        let ws = json!({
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
                        "total_slots": 10
                    },
                    "active": [{"channel": "gpu-box", "model": "large-12b"}]
                }
            }
        });
        let summary = ClusterSummary::from_workspace_status(&ws).unwrap();
        assert_eq!(summary.compact_label(), "1 active · 4 online");
        assert_eq!(summary.active_channels, vec!["gpu-box"]);
        assert!(summary.tooltip_line().contains("1/10 slots"));

        let fail_closed = json!({"system": {"cluster": {"ok": false, "totals": {"online": 2}}}});
        assert!(ClusterSummary::from_workspace_status(&fail_closed).is_none());

        let act = json!({
            "kind": "cluster",
            "online": 4,
            "busy": 0,
            "standby": 2,
            "offline": 0,
            "inflight": 0,
            "total_slots": 8,
            "active_channels": []
        });
        let live = ClusterSummary::from_activity(&act).unwrap();
        assert_eq!(live.compact_label(), "4 online, 2 standby");
        assert_eq!(live.short_label(), "4 online");

        let candidates = energy_value_candidates(
            "1840 W solar · +1220 W surplus",
            Some(1840.0),
            Some(1220.0),
            Some(&live),
        );
        assert_eq!(
            candidates[0],
            "1840 W solar · +1220 W surplus · 4 online, 2 standby"
        );
        assert!(candidates.contains(&"1.8 kW · +1.2 kW · 4 online".to_owned()));

        let burst_cands = energy_value_candidates_full(
            "2180 W solar · +1540 W surplus",
            Some(2180.0),
            Some(1540.0),
            true,
            Some(&live),
        );
        assert_eq!(
            burst_cands[0],
            "2180 W solar · +1540 W surplus · Burst ready · 4 online, 2 standby"
        );
        assert!(burst_cands.contains(&"2.2 kW · +1.5 kW · Burst · 4 online".to_owned()));
        assert!(burst_cands.contains(&"+1.5 kW · 4 online".to_owned()));

        let dev_cands = energy_value_candidates_full(
            "Energy limits off",
            None,
            None,
            false,
            Some(&live),
        );
        assert_eq!(dev_cands[0], "Energy limits off · 4 online, 2 standby");
        assert!(dev_cands.contains(&"4 online".to_owned()));
    }

    #[test]
    fn voice_speaker_provenance_matches_ask_format() {
        assert_eq!(
            format_voice_speaker(
                "Fluxibri",
                "large-12b",
                "gpu-box",
                Some(Duration::from_millis(2400))
            ),
            "Fluxibri · large-12b · gpu-box · 2.4s"
        );
        assert_eq!(
            format_voice_speaker("Fluxibri", "small-4b", "default", None),
            "Fluxibri · small-4b"
        );
        assert_eq!(format_voice_speaker("Fluxibri", "", "", None), "Fluxibri");
    }

    #[test]
    fn progress_collects_split_lines_and_shows_the_latest_three() {
        let mut progress = Progress::default();
        assert_eq!(progress.push("Fluxibri is think"), Some("Fluxibri is think".into()));
        assert_eq!(
            progress.push("ing …\nDossier progress: 1/4 sections saved\n"),
            Some("Fluxibri is thinking …\nDossier progress: 1/4 sections saved".into())
        );
        let shown = progress
            .push("[done] 1. Intro\n[open] 2. Physics\n[planned] 3. Fuel\n")
            .unwrap();
        assert_eq!(shown, "[done] 1. Intro\n[open] 2. Physics\n[planned] 3. Fuel");
        assert_eq!(
            progress.push("Model: text\n"),
            Some("[open] 2. Physics\n[planned] 3. Fuel\nModel: text".into())
        );
        assert!(!progress.push("\n").unwrap().contains("Fluxibri is thinking"));
    }

    #[test]
    fn progress_limits_very_long_lines() {
        let line = "x".repeat(400);
        let mut progress = Progress::default();
        let shown = progress.push(&format!("{line}\n")).unwrap();
        assert_eq!(shown.chars().count(), 220);
        assert!(shown.ends_with('…'));
    }

    #[test]
    fn progress_separates_split_telemetry_frames_from_plain_lines() {
        let mut progress = Progress::default();
        let (events, text) = progress.push_events("\x02fluxi");
        assert!(events.is_empty());
        assert_eq!(text, None);
        let (events, text) = progress.push_events(
            "bri\t{\"kind\":\"route\",\"channel\":\"t14s-cpu\",\"model\":\"qwen4-35b-a3b\"}\nSearching…\n",
        );
        assert_eq!(events.len(), 1);
        assert_eq!(events[0]["channel"], "t14s-cpu");
        assert_eq!(text.as_deref(), Some("Searching…"));
    }

    #[test]
    fn retry_skips_answered_questions_and_resumable_work() {
        let turns = json!([
            {"user": "unfinished", "failure": {"retryable": true}},
            {"user": "answered", "failure": {"retryable": true}},
            {"user": "answered", "assistant": "answer"},
            {"user": "work", "failure": {"retryable": true}, "work_id": "w"}
        ]);
        assert_eq!(
            retryable(rows(&turns)).map(|turn| text(&turn["user"])),
            Some("unfinished")
        );
    }

    #[test]
    fn filters_conversations_by_multi_token_case_insensitive_query() {
        let items = vec![
            ConversationEntry {
                id: "s_111111111111".into(),
                title: "Plan weekend solar charging schedule for EV".into(),
                updated_at: "2026-12-30T07:40:00Z".into(),
                kind: "text".into(),
                turn_count: Some(3),
            },
            ConversationEntry {
                id: "s_222222222222".into(),
                title: "Compare insulation quotes for the attic".into(),
                updated_at: "2026-12-29T18:15:00Z".into(),
                kind: "voice".into(),
                turn_count: Some(1),
            },
            ConversationEntry {
                id: "s_333333333333".into(),
                title: "Check solar battery state".into(),
                updated_at: "2026-12-28T10:00:00Z".into(),
                kind: "text".into(),
                turn_count: None,
            },
        ];

        assert_eq!(filter_conversations(&items, ""), vec![0, 1, 2]);
        assert_eq!(filter_conversations(&items, "solar"), vec![0, 2]);
        assert_eq!(filter_conversations(&items, "SOLAR ev"), vec![0]);
        assert_eq!(filter_conversations(&items, "voice attic"), vec![1]);
        assert_eq!(filter_conversations(&items, "s_333333"), vec![2]);
        assert!(filter_conversations(&items, "nonexistent").is_empty());

        assert_eq!(conversation_meta_line(&items[0]), "3 turns · 12-30 07:40");
        assert_eq!(conversation_meta_line(&items[1]), "1 turn · Voice · 12-29 18:15");
    }

    #[test]
    fn filters_tasks_by_all_waiting_and_done_status_pills() {
        let tasks = vec![
            TaskEntry {
                id: "012".into(),
                title: "Draft weekly pantry shopping list".into(),
                state: "pending".into(),
                is_model3d: false,
            },
            TaskEntry {
                id: "011".into(),
                title: "Summarize electricity bill for Q4".into(),
                state: "finished".into(),
                is_model3d: false,
            },
            TaskEntry {
                id: "010".into(),
                title: "Compare heating receipts".into(),
                state: "needs_review".into(),
                is_model3d: false,
            },
            TaskEntry {
                id: "m3-abc".into(),
                title: "Cable organizer tray".into(),
                state: "running".into(),
                is_model3d: true,
            },
        ];

        assert_eq!(filter_tasks(&tasks, TaskFilter::All), vec![0, 1, 2, 3]);
        assert_eq!(filter_tasks(&tasks, TaskFilter::Waiting), vec![0, 3]);
        assert_eq!(filter_tasks(&tasks, TaskFilter::Done), vec![1, 2]);

        let (id0, status0, _) = task_status_badge(&tasks[0]);
        assert_eq!((id0.as_str(), status0), ("#012", "Waiting"));
        let (id1, status1, _) = task_status_badge(&tasks[1]);
        assert_eq!((id1.as_str(), status1), ("#011", "Finished"));
        let (id3, status3, _) = task_status_badge(&tasks[3]);
        assert_eq!((id3.as_str(), status3), ("3D", "Waiting"));
    }
}
