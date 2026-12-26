use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send};
use objc2_app_kit::*;
use objc2_foundation::{NSPoint, NSRect, NSSize};
use serde_json::{Value, json};
use std::cell::Cell;
use std::path::PathBuf;
use std::time::Duration;

use crate::views::{
    CONTROL_HEIGHT, Canvas, ControlRow, GAP, INSET, NeonStyle, NeonSurface, button, description,
    label, rect, show_window, string, workspace_window,
};
use crate::{Incoming, post, session};

pub const REFRESH: isize = 41;
pub const COPY: isize = 42;
const WIDTH: f64 = 456.0;
const HEIGHT: f64 = 520.0;

/// Apply high-contrast ink-on-neon primary button styling when `active`, or
/// revert cleanly to standard system chrome when inactive/disabled.
pub(crate) fn apply_primary_neon_button(
    control: &NSButton,
    title: &str,
    bezel: crate::theme::Rgb,
    active: bool,
) {
    if active {
        control.setBezelColor(Some(&crate::views::themed(bezel, 1.0)));
        crate::views::set_ink_title(control, title);
    } else {
        crate::views::clear_neon_bezel(control, title);
    }
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = ()]
    pub(crate) struct RainbowBar;

    impl RainbowBar {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_bar(&self, _: NSRect) {
            let bounds = self.bounds();
            let radius = (bounds.size.height / 2.0).min(1.5);
            let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, radius, radius);
            if let Some(grad) = crate::views::spectrum_gradient(0.0, 1.0) {
                grad.drawInBezierPath_angle(&path, 0.0);
            }
        }
    }
);

impl RainbowBar {
    pub(crate) fn new(frame: NSRect, mtm: MainThreadMarker) -> Retained<Self> {
        unsafe { msg_send![super(Self::alloc(mtm).set_ivars(())), initWithFrame: frame] }
    }
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = Cell<f64>]
    struct SpectrumMeter;

    impl SpectrumMeter {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_meter(&self, _: NSRect) {
            use crate::theme::*;
            let bounds = self.bounds();
            let radius = (bounds.size.height / 2.0).max(2.0);
            let dark = crate::views::is_dark(self);
            let high_contrast =
                NSWorkspace::sharedWorkspace().accessibilityDisplayShouldIncreaseContrast();

            let track = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, radius, radius);
            let track_fill = if dark {
                crate::views::themed(INK, 0.80)
            } else {
                crate::views::themed(INK_2, 0.10)
            };
            track_fill.setFill();
            track.fill();

            let fraction = self.ivars().get().clamp(0.0, 1.0);
            if fraction > 0.0 {
                let fill_width = (bounds.size.width * fraction)
                    .max(bounds.size.height)
                    .min(bounds.size.width);
                let fill_rect = rect(0.0, 0.0, fill_width, bounds.size.height);
                let pill =
                    NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(fill_rect, radius, radius);
                NSGraphicsContext::saveGraphicsState_class();
                pill.addClip();
                if let Some(grad) = crate::views::gradient(&[
                    (CYAN, 1.0),
                    (LIME, 1.0),
                    (YELLOW, 1.0),
                    (ORANGE, 1.0),
                    (PINK, 1.0),
                ]) {
                    grad.drawInRect_angle(bounds, 0.0);
                }
                // Crisp top gloss highlight along the filled spectrum pill.
                NSColor::whiteColor()
                    .colorWithAlphaComponent(if dark { 0.30 } else { 0.45 })
                    .setFill();
                NSBezierPath::bezierPathWithRect(rect(0.0, 0.0, fill_rect.size.width, 1.5)).fill();
                NSGraphicsContext::restoreGraphicsState_class();
            }

            let border_color = if dark {
                crate::views::themed(CYAN, if high_contrast { 0.95 } else { 0.48 })
            } else {
                crate::views::themed(VIOLET, if high_contrast { 0.95 } else { 0.45 })
            };
            border_color.setStroke();
            track.setLineWidth(if high_contrast { 1.4 } else { 0.85 });
            track.stroke();
        }
    }
);

impl SpectrumMeter {
    fn new(frame: NSRect, mtm: MainThreadMarker) -> Retained<Self> {
        unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(Cell::new(0.0))), initWithFrame: frame]
        }
    }

    fn set_fraction(&self, fraction: f64) {
        self.ivars().set(fraction.clamp(0.0, 1.0));
        self.setNeedsDisplay(true);
    }
}

#[derive(Debug, PartialEq)]
struct MeterReading {
    label: String,
    fraction: f64,
}

fn energy_meters(energy: &Value) -> Vec<MeterReading> {
    if energy["available"] != true || energy["development"] == true {
        return Vec::new();
    }
    let mut meters = Vec::new();
    if let Some(soc) = energy["battery_soc"]
        .as_f64()
        .filter(|value| value.is_finite())
    {
        meters.push(MeterReading {
            label: format!("Battery {:.0}%", soc.clamp(0.0, 100.0)),
            fraction: (soc / 100.0).clamp(0.0, 1.0),
        });
    }
    if let (Some(pv), Some(load)) = (
        energy["pv_w"].as_f64().filter(|v| v.is_finite() && *v >= 0.0),
        energy["load_w"].as_f64().filter(|v| v.is_finite() && *v >= 0.0),
    ) {
        let total = pv + load;
        if total > 0.0 {
            let share = (pv / total).clamp(0.0, 1.0);
            meters.push(MeterReading {
                label: format!("Solar share {:.0}%", share * 100.0),
                fraction: share,
            });
        }
    }
    if let Some(budget) = energy["budget_wh"]
        .as_f64()
        .filter(|value| value.is_finite() && *value > 0.0)
    {
        let used = energy["used_wh"]
            .as_f64()
            .filter(|value| value.is_finite() && *value >= 0.0)
            .unwrap_or(0.0);
        let ratio = (used / budget).clamp(0.0, 1.0);
        meters.push(MeterReading {
            label: format!("Budget {:.0}% ({used:.0}/{budget:.0} Wh)", ratio * 100.0),
            fraction: ratio,
        });
    }
    meters.truncate(2);
    meters
}

pub struct Window {
    pub window: Retained<NSWindow>,
    headline: Retained<NSTextField>,
    energy_card: Retained<NeonSurface>,
    energy_body: Retained<NSTextField>,
    meter_labels: [Retained<NSTextField>; 2],
    meter_bars: [Retained<SpectrumMeter>; 2],
    devices_body: Retained<NSTextView>,
    activity_body: Retained<NSTextField>,
    feedback_label: Retained<NSTextField>,
    refresh: Retained<NSButton>,
    copy: Retained<NSButton>,
    summary: String,
    busy: bool,
}

impl Window {
    pub fn new(workspace: &NSWindow, target: &AnyObject, mtm: MainThreadMarker) -> Self {
        let window = workspace_window("System Overview", WIDTH, HEIGHT, false, mtm);
        if let Some(screen) = workspace.screen() {
            let visible = screen.visibleFrame();
            let origin = window_origin(workspace.frame(), window.frame().size, visible);
            window.setFrameOrigin(origin);
        }
        let root = Canvas::new_backdrop(rect(0.0, 0.0, WIDTH, HEIGHT), mtm);
        let width = WIDTH - 2.0 * INSET;

        let headline = label("Checking Fluxibri…", 15.0, true, mtm);
        headline.setFrame(rect(INSET, 12.0, width, 22.0));
        root.addSubview(&headline);

        let energy_heading = label("Energy & Solar", 12.0, true, mtm);
        energy_heading.setTextColor(Some(&crate::views::link_color()));
        energy_heading.setFrame(rect(INSET, 40.0, width, 16.0));
        root.addSubview(&energy_heading);

        let energy_card = NeonSurface::new(NeonStyle::Solar, 14.0, mtm);
        energy_card.setFrame(rect(INSET, 60.0, width, 134.0));
        energy_card.enable_hover();
        root.addSubview(&energy_card);

        let energy_body = label("Reading current solar and power availability…", 12.0, false, mtm);
        energy_body.setFrame(rect(INSET + 10.0, 68.0, width - 20.0, 72.0));
        energy_body.setLineBreakMode(NSLineBreakMode::ByWordWrapping);
        description(&energy_body, "Energy & Solar");
        root.addSubview(&energy_body);

        let meter_col_w = (width - 20.0 - GAP) / 2.0;
        let meter_labels = [
            label("", 11.0, true, mtm),
            label("", 11.0, true, mtm),
        ];
        let meter_bars = [
            SpectrumMeter::new(rect(INSET + 10.0, 168.0, meter_col_w, 8.0), mtm),
            SpectrumMeter::new(rect(INSET + 10.0 + meter_col_w + GAP, 168.0, meter_col_w, 8.0), mtm),
        ];
        for (idx, (mlabel, mbar)) in meter_labels.iter().zip(meter_bars.iter()).enumerate() {
            let x = INSET + 10.0 + idx as f64 * (meter_col_w + GAP);
            mlabel.setFrame(rect(x, 148.0, meter_col_w, 16.0));
            mlabel.setTextColor(Some(&NSColor::labelColor()));
            mlabel.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            mlabel.setHidden(true);
            mbar.setHidden(true);
            root.addSubview(mlabel);
            root.addSubview(mbar);
        }

        let devices_heading = label("Household Devices", 12.0, true, mtm);
        devices_heading.setTextColor(Some(&crate::views::link_color()));
        devices_heading.setFrame(rect(INSET, 204.0, width, 16.0));
        root.addSubview(&devices_heading);

        let devices_card = NeonSurface::new(NeonStyle::AssistantBubble, 14.0, mtm);
        devices_card.setFrame(rect(INSET, 224.0, width, 164.0));
        devices_card.enable_hover();
        root.addSubview(&devices_card);

        let (scroll, devices_body) =
            read_only_box(rect(INSET + 6.0, 228.0, width - 12.0, 156.0), mtm);
        devices_body.setString(&string("No device snapshot loaded yet."));
        description(&devices_body, "Household Devices");
        root.addSubview(&scroll);

        let activity_heading = label("Activity & Notes", 12.0, true, mtm);
        activity_heading.setTextColor(Some(&crate::views::link_color()));
        activity_heading.setFrame(rect(INSET, 398.0, width, 16.0));
        root.addSubview(&activity_heading);

        let activity_card = NeonSurface::new(NeonStyle::UserBubble, 14.0, mtm);
        activity_card.setFrame(rect(INSET, 418.0, width, 44.0));
        activity_card.enable_hover();
        root.addSubview(&activity_card);

        let activity_body = label("—", 11.5, false, mtm);
        activity_body.setFrame(rect(INSET + 10.0, 425.0, width - 20.0, 30.0));
        activity_body.setLineBreakMode(NSLineBreakMode::ByWordWrapping);
        activity_body.setTextColor(Some(&NSColor::secondaryLabelColor()));
        description(&activity_body, "Activity & Notes");
        root.addSubview(&activity_body);

        let refresh = button("Refresh", Some("arrow.clockwise"), REFRESH, target, mtm);
        apply_primary_neon_button(&refresh, "Refresh", crate::theme::CYAN, true);
        let copy = button("Copy summary", None, COPY, target, mtm);
        let mut actions = ControlRow::new(INSET, WIDTH - INSET, HEIGHT - INSET - CONTROL_HEIGHT);
        actions.leading(&refresh);
        actions.trailing(&copy);

        let feedback_left = refresh.frame().max().x + GAP;
        let feedback_width = (copy.frame().min().x - GAP - feedback_left).max(0.0);
        let feedback_label = label("", 11.0, false, mtm);
        feedback_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        feedback_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        feedback_label.setFrame(rect(feedback_left, HEIGHT - INSET - 22.0, feedback_width, 16.0));
        root.addSubview(&feedback_label);
        root.addSubview(&refresh);
        root.addSubview(&copy);

        window.setContentView(Some(&root));
        Self {
            window,
            headline,
            energy_card,
            energy_body,
            meter_labels,
            meter_bars,
            devices_body,
            activity_body,
            feedback_label,
            refresh,
            copy,
            summary: String::new(),
            busy: false,
        }
    }

    pub fn show(&self, mtm: MainThreadMarker) {
        show_window(&self.window, mtm);
    }

    pub fn load(&mut self, socket: PathBuf) {
        if self.busy {
            return;
        }
        self.busy = true;
        self.refresh.setEnabled(false);
        apply_primary_neon_button(&self.refresh, "Refresh", crate::theme::CYAN, false);
        self.feedback_label.setStringValue(&string("Refreshing…"));
        std::thread::spawn(move || {
            let value = session::call(
                &socket,
                "system.status",
                json!({}),
                Some(Duration::from_secs(5)),
            );
            post(Incoming::SystemStatus(value));
        });
    }

    pub fn action(&mut self, tag: isize, socket: PathBuf) {
        match tag {
            REFRESH => self.load(socket),
            COPY => {
                if self.summary.is_empty() {
                    self.feedback_label
                        .setStringValue(&string("Nothing to copy yet."));
                    return;
                }
                let board = NSPasteboard::generalPasteboard();
                board.clearContents();
                let copied = board
                    .setString_forType(&string(&self.summary), unsafe { NSPasteboardTypeString });
                self.feedback_label.setStringValue(&string(if copied {
                    "Copied to clipboard."
                } else {
                    "Clipboard unavailable."
                }));
            }
            _ => {}
        }
    }

    pub fn finish(&mut self, result: session::Result<Value>) {
        self.busy = false;
        self.refresh.setEnabled(true);
        apply_primary_neon_button(&self.refresh, "Refresh", crate::theme::CYAN, true);
        match result {
            Ok(snapshot) => {
                let view = render_overview(&snapshot);
                let energy = &snapshot["energy"];
                let style = if energy["available"] != true {
                    NeonStyle::Refusal
                } else if energy["development"] == true
                    || (energy["allowed"]["text"] == true && energy["allowed"]["voice"] == true)
                {
                    NeonStyle::Solar
                } else if energy["allowed"]["text"] == true {
                    NeonStyle::Waiting
                } else {
                    NeonStyle::Refusal
                };
                self.energy_card.set_style(style);
                self.headline.setStringValue(&string(&view.headline));
                self.energy_body.setStringValue(&string(&view.energy));
                self.update_meters(&energy_meters(energy));
                self.devices_body.setString(&string(&view.devices));
                self.activity_body.setStringValue(&string(&view.activity));
                self.summary = view.summary;
                self.copy.setEnabled(!self.summary.is_empty());
                self.feedback_label
                    .setStringValue(&string("Passive check · sleeping devices stay asleep"));
            }
            Err(error) => {
                self.energy_card.set_style(NeonStyle::Refusal);
                self.headline
                    .setStringValue(&string("System overview unavailable"));
                self.energy_body.setStringValue(&string(&error));
                self.update_meters(&[]);
                self.devices_body
                    .setString(&string("Could not read the current device status."));
                self.activity_body.setStringValue(&string("—"));
                self.summary.clear();
                self.copy.setEnabled(false);
                self.feedback_label.setStringValue(&string(""));
            }
        }
    }

    fn update_meters(&self, readings: &[MeterReading]) {
        for index in 0..2 {
            if let Some(reading) = readings.get(index) {
                self.meter_labels[index].setStringValue(&string(&reading.label));
                self.meter_labels[index].setHidden(false);
                self.meter_bars[index].set_fraction(reading.fraction);
                self.meter_bars[index].setHidden(false);
            } else {
                self.meter_labels[index].setHidden(true);
                self.meter_bars[index].setHidden(true);
            }
        }
    }

    #[cfg(debug_assertions)]
    #[allow(dead_code)]
    pub fn check_layout(&self) -> session::Result<()> {
        crate::layout_check::fit_button(&self.refresh)?;
        crate::layout_check::fit_button(&self.copy)?;
        let left = self.refresh.frame();
        let right = self.copy.frame();
        if left.max().x + GAP > right.origin.x || right.max().x > WIDTH - INSET {
            return Err("System overview buttons must fit cleanly on one row.".into());
        }
        Ok(())
    }
}

#[derive(Debug, PartialEq, Eq)]
struct OverviewText {
    headline: String,
    energy: String,
    devices: String,
    activity: String,
    summary: String,
}

fn render_overview(snapshot: &Value) -> OverviewText {
    let energy = &snapshot["energy"];
    let cluster = &snapshot["cluster"];
    let activity = &snapshot["activity"];

    let headline = format_headline(energy, cluster);
    let energy_text = format_energy(energy);
    let devices_text = format_devices(cluster);
    let activity_text = format_activity(activity, &snapshot["notes"]);
    let summary = format!(
        "{headline}\n\nEnergy & Solar\n{energy_text}\n\nHousehold Devices\n{devices_text}\n\nActivity & Notes\n{activity_text}"
    );
    OverviewText {
        headline,
        energy: energy_text,
        devices: devices_text,
        activity: activity_text,
        summary,
    }
}

fn format_headline(energy: &Value, cluster: &Value) -> String {
    let power_part = if energy["available"] != true {
        "Energy unavailable"
    } else if energy["development"] == true {
        "Development mode"
    } else if energy["allowed"]["text"] == true && energy["allowed"]["voice"] == true {
        "☀ Full solar power"
    } else if energy["allowed"]["text"] == true {
        "⛅ Ready for tasks"
    } else {
        "☾ Resting for power"
    };
    if cluster["ok"] != true {
        return format!("{power_part} · Device list unavailable");
    }
    let totals = &cluster["totals"];
    let online = totals["online"].as_u64().unwrap_or(0);
    let sleeping = totals["standby"].as_u64().unwrap_or(0);
    let offline = totals["offline"].as_u64().unwrap_or(0);
    let mut bits = vec![format!("{online} active")];
    if sleeping > 0 {
        bits.push(format!("{sleeping} sleeping"));
    }
    if offline > 0 {
        bits.push(format!("{offline} unavailable"));
    }
    format!("{power_part} · {}", bits.join(", "))
}

fn format_energy(energy: &Value) -> String {
    if energy["available"] != true {
        return "Powergate did not return a current energy reading.".into();
    }
    if energy["development"] == true {
        return "Energy limits are turned off (development mode).\nText, voice, and vision run without waiting for solar surplus.".into();
    }
    let mut lines = Vec::new();
    let pv = energy["pv_w"].as_f64();
    let load = energy["load_w"].as_f64();
    let surplus = energy["surplus_w"].as_f64();
    let mut power_parts = Vec::new();
    if let Some(value) = pv {
        power_parts.push(format!("Solar {value:.0} W"));
    }
    if let Some(value) = load {
        power_parts.push(format!("Home {value:.0} W"));
    }
    if let Some(value) = surplus {
        power_parts.push(format!("Surplus {value:+.0} W"));
    }
    if let Some(soc) = energy["battery_soc"].as_f64() {
        power_parts.push(format!("Battery {soc:.0}%"));
    }
    if energy["simulated"] == true {
        power_parts.push("Simulated".into());
    }
    if !power_parts.is_empty() {
        lines.push(power_parts.join(" · "));
    }
    let verdicts = [
        ("Text", &energy["allowed"]["text"], false),
        ("Voice", &energy["allowed"]["voice"], energy["voice_busy"] == true),
        ("Vision", &energy["allowed"]["vision"], false),
    ];
    let verdict_line = verdicts
        .iter()
        .map(|(name, value, busy)| {
            let state = if *busy {
                "busy"
            } else if value.as_bool() == Some(true) {
                "ready"
            } else if value.as_bool() == Some(false) {
                "waiting"
            } else {
                "unknown"
            };
            format!("{name}: {state}")
        })
        .collect::<Vec<_>>()
        .join(" · ");
    lines.push(verdict_line);

    if let Some(budget) = energy["budget_wh"].as_f64().filter(|b| *b > 0.0) {
        let used = energy["used_wh"].as_f64().unwrap_or(0.0);
        lines.push(format!("Energy budget today: {used:.1} / {budget:.1} Wh"));
    }
    lines.join("\n")
}

fn capability_label(capability: &str) -> &str {
    match capability {
        "text" => "Chat & writing",
        "voice" => "Speech",
        "vision" => "Photos & screens",
        "image" => "Images",
        "model3d" => "3D",
        "" => "General",
        other => other,
    }
}

fn state_badge(state: &str) -> (&'static str, &'static str) {
    match state {
        "ready" => ("●", "Ready"),
        "busy" => ("●", "Busy"),
        "standby" => ("○", "Sleeping (saves power)"),
        "warming" => ("◐", "Starting…"),
        "offline" => ("✕", "Unavailable"),
        _ => ("?", "Unknown"),
    }
}

fn format_devices(cluster: &Value) -> String {
    if cluster["ok"] != true {
        return "The device list could not be read from Powergate.".into();
    }
    let Some(devices) = cluster["devices"].as_array() else {
        return "No devices reported.".into();
    };
    if devices.is_empty() {
        return "No devices configured.".into();
    }
    let mut lines = Vec::new();
    for device in devices {
        let name = device["name"].as_str().unwrap_or("device");
        let capability = capability_label(device["capability"].as_str().unwrap_or(""));
        let (dot, state_text) = state_badge(device["state"].as_str().unwrap_or("unknown"));
        let mut details = vec![format!("{capability}"), state_text.to_owned()];
        if let Some(model) = device["models"]
            .as_array()
            .and_then(|models| models.first())
            .and_then(Value::as_str)
            .filter(|m| !m.is_empty())
        {
            details.push(model.to_owned());
        }
        let inflight = device["inflight"].as_u64().unwrap_or(0);
        if let Some(max_slots) = device["max_inflight"].as_u64().filter(|m| *m > 0) {
            if inflight > 0 {
                details.push(format!("{inflight}/{max_slots} busy"));
            } else if max_slots > 1 {
                details.push(format!("{max_slots} slots"));
            }
        } else if inflight > 0 {
            details.push(format!("{inflight} running"));
        }
        if let Some(watts) = device["draw_w"].as_f64().filter(|w| *w >= 0.0) {
            details.push(format!("{watts:.0} W"));
        }
        lines.push(format!("{dot} {name} — {}", details.join(" · ")));
    }
    if let Some(swarm) = cluster["swarm"].as_object() {
        let online = swarm
            .get("online_nodes")
            .and_then(Value::as_u64)
            .unwrap_or(0);
        let nodes = swarm.get("nodes").and_then(Value::as_u64).unwrap_or(0);
        if nodes > 0 {
            lines.push(String::new());
            lines.push(format!("Parallel pool: {online}/{nodes} nodes online"));
        }
    }
    lines.join("\n")
}

fn format_activity(activity: &Value, notes: &Value) -> String {
    let mut parts = Vec::new();
    if let Some(queue) = activity["queue"].as_object() {
        let pending = queue.get("pending").and_then(Value::as_u64).unwrap_or(0);
        let finished = queue.get("finished").and_then(Value::as_u64).unwrap_or(0);
        parts.push(format!("Tasks: {pending} waiting, {finished} done"));
    }
    if let Some(count) = activity["active_conversations"].as_u64() {
        let word = if count == 1 {
            "conversation"
        } else {
            "conversations"
        };
        parts.push(format!("{count} open {word}"));
    }
    if let Some(list) = notes.as_array() {
        for note in list.iter().filter_map(Value::as_str) {
            let text = match note {
                "simulated_power" => "Using simulated power readings",
                "development_mode" => "Energy limits bypassed",
                "energy_unavailable" => "Solar readings unavailable",
                "cluster_unavailable" => "Device list unavailable",
                _ => continue,
            };
            parts.push(text.into());
        }
    }
    if parts.is_empty() {
        "No active tasks reported.".into()
    } else {
        parts.join(" · ")
    }
}

fn window_origin(workspace: NSRect, size: NSSize, screen: NSRect) -> NSPoint {
    let right = workspace.max().x + GAP;
    let left = workspace.origin.x - size.width - GAP;
    let x = if right + size.width <= screen.max().x {
        right
    } else if left >= screen.origin.x {
        left
    } else {
        workspace.origin.x + INSET * 2.0
    };
    let y = workspace.max().y - size.height;
    NSPoint::new(
        x.clamp(
            screen.origin.x,
            (screen.max().x - size.width).max(screen.origin.x),
        ),
        y.clamp(
            screen.origin.y,
            (screen.max().y - size.height).max(screen.origin.y),
        ),
    )
}

fn read_only_box(
    frame: NSRect,
    mtm: MainThreadMarker,
) -> (Retained<NSScrollView>, Retained<NSTextView>) {
    let scroll = NSScrollView::new(mtm);
    scroll.setFrame(frame);
    scroll.setHasVerticalScroller(true);
    scroll.setAutohidesScrollers(true);
    scroll.setBorderType(NSBorderType::NoBorder);
    let view = NSTextView::new(mtm);
    let size = scroll.contentSize();
    view.setFrame(rect(0.0, 0.0, size.width, size.height));
    view.setAutoresizingMask(NSAutoresizingMaskOptions::ViewWidthSizable);
    if let Some(container) = unsafe { view.textContainer() } {
        container.setWidthTracksTextView(true);
    }
    let font = NSFont::systemFontOfSize(12.0);
    view.setFont(Some(&font));
    view.setTextContainerInset(NSSize::new(6.0, 4.0));
    view.setRichText(false);
    view.setEditable(false);
    view.setSelectable(true);
    view.setVerticallyResizable(true);
    view.setDrawsBackground(false);
    scroll.setDrawsBackground(false);
    scroll.setDocumentView(Some(&view));
    (scroll, view)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn renders_plain_language_overview_without_raw_addresses() {
        let snapshot = json!({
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
                "used_wh": 12.4,
                "budget_wh": 200.0
            },
            "cluster": {
                "ok": true,
                "devices": [
                    {
                        "name": "rocm",
                        "host": "10.0.0.99",
                        "port": 8088,
                        "capability": "text",
                        "state": "ready",
                        "models": ["gemma-4-12b"],
                        "inflight": 0,
                        "max_inflight": 2,
                        "draw_w": 8.0
                    },
                    {
                        "name": "image",
                        "host": "127.0.0.1",
                        "port": 8094,
                        "capability": "image",
                        "state": "standby",
                        "models": ["flux2-klein-4b"],
                        "inflight": 0
                    }
                ],
                "totals": { "devices": 2, "ready": 1, "standby": 1, "online": 1, "offline": 0 },
                "swarm": { "nodes": 5, "online_nodes": 4 }
            },
            "activity": {
                "queue": { "pending": 1, "finished": 12 },
                "active_conversations": 1
            },
            "notes": ["on_demand_devices"]
        });

        let view = render_overview(&snapshot);
        assert_eq!(view.headline, "☀ Full solar power · 1 active, 1 sleeping");
        assert!(view.energy.contains("Solar 1840 W · Home 420 W · Surplus +1420 W · Battery 78%"));
        assert!(view.energy.contains("Text: ready · Voice: ready · Vision: ready"));
        assert!(view.devices.contains("● rocm — Chat & writing · Ready · gemma-4-12b · 2 slots · 8 W"));
        assert!(view.devices.contains("○ image — Images · Sleeping (saves power) · flux2-klein-4b"));
        assert!(view.devices.contains("Parallel pool: 4/5 nodes online"));
        assert!(view.activity.contains("Tasks: 1 waiting, 12 done · 1 open conversation"));
        assert!(!view.summary.contains("10.0.0.99"));
        assert!(!view.summary.contains("8088"));
        assert!(!view.summary.contains("8094"));
    }

    #[test]
    fn renders_unavailable_and_development_states() {
        let dev = json!({
            "energy": { "available": true, "development": true },
            "cluster": { "ok": false, "devices": [] },
            "activity": {},
            "notes": ["development_mode", "cluster_unavailable"]
        });
        let view = render_overview(&dev);
        assert_eq!(view.headline, "Development mode · Device list unavailable");
        assert!(view.energy.contains("Energy limits are turned off"));
        assert!(view.activity.contains("Energy limits bypassed"));
        assert!(view.activity.contains("Device list unavailable"));
        assert!(energy_meters(&dev["energy"]).is_empty());
    }

    #[test]
    fn computes_bounded_spectrum_meters_from_real_energy_telemetry() {
        let reading = json!({
            "available": true,
            "development": false,
            "pv_w": 1800.0,
            "load_w": 600.0,
            "battery_soc": 78.0,
            "used_wh": 50.0,
            "budget_wh": 200.0
        });
        let meters = energy_meters(&reading);
        assert_eq!(meters.len(), 2);
        assert_eq!(meters[0].label, "Battery 78%");
        assert!((meters[0].fraction - 0.78).abs() < 1e-6);
        assert_eq!(meters[1].label, "Solar share 75%");
        assert!((meters[1].fraction - 0.75).abs() < 1e-6);

        let unavailable = json!({"available": false, "battery_soc": 50.0});
        assert!(energy_meters(&unavailable).is_empty());
    }
}
