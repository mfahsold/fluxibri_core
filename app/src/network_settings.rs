use objc2::MainThreadMarker;
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2_app_kit::*;
use objc2_foundation::{NSPoint, NSRect, NSSize};
use serde_json::{Map, Value, json};
use std::path::PathBuf;
use std::time::Duration;

use crate::views::{
    CONTROL_HEIGHT, Canvas, ControlRow, GAP, INSET, NeonStyle, NeonSurface, TITLEBAR_INSET, button,
    description, label, rect, show_window, string, style_neon_window, workspace_window,
};
use crate::{Incoming, post, session};

pub const CHECK: isize = 21;
pub const SAVE: isize = 22;
pub const APPLY: isize = 23;
const WIDTH: f64 = 456.0;
const HEIGHT: f64 = 446.0;
const MARGIN: f64 = 18.0;

pub struct Window {
    pub window: Retained<NSWindow>,
    mode: Retained<NSPopUpButton>,
    editor: Retained<NSTextView>,
    status_card: Retained<NeonSurface>,
    report: Retained<NSTextView>,
    controls: [Retained<NSButton>; 3],
    loaded: bool,
    busy: bool,
}

impl Window {
    pub fn new(workspace: &NSWindow, target: &AnyObject, mtm: MainThreadMarker) -> Self {
        let window = workspace_window("Network Settings", WIDTH, HEIGHT, false, mtm);
        style_neon_window(&window);
        if let Some(screen) = workspace.screen() {
            let visible = screen.visibleFrame();
            let origin = window_origin(workspace.frame(), window.frame().size, visible);
            window.setFrameOrigin(origin);
        }
        let root = Canvas::new_backdrop(rect(0.0, 0.0, WIDTH, HEIGHT), mtm);
        let width = WIDTH - 2.0 * MARGIN;
        crate::system_overview::add_window_title(&root, "Network Settings", WIDTH, mtm);

        let mode_y = TITLEBAR_INSET + 8.0;
        let mode_card = NeonSurface::new(NeonStyle::UserBubble, 14.0, mtm);
        mode_card.setFrame(rect(MARGIN, mode_y, width, 46.0));
        mode_card.enable_hover();
        root.addSubview(&mode_card);
        let mode_label = label("Connection", 13.0, true, mtm);
        mode_label.setFrame(rect(MARGIN + 14.0, mode_y + 14.0, 120.0, 18.0));
        root.addSubview(&mode_label);
        let mode = NSPopUpButton::new(mtm);
        mode.setFrame(rect(WIDTH - MARGIN - 164.0, mode_y + 9.0, 150.0, CONTROL_HEIGHT));
        mode.addItemWithTitle(&string("LAN"));
        mode.addItemWithTitle(&string("Tailscale"));
        description(&mode, "Connection");
        root.addSubview(&mode);

        let hosts_y = mode_y + 60.0;
        let hosts = label("Tailscale worker addresses", 13.0, true, mtm);
        hosts.setTextColor(Some(&crate::views::link_color()));
        hosts.setFrame(rect(MARGIN, hosts_y, width, 18.0));
        root.addSubview(&hosts);
        let format = label("One LAN host = Tailscale IP per line.", 12.0, false, mtm);
        format.setTextColor(Some(&NSColor::secondaryLabelColor()));
        format.setFrame(rect(MARGIN, hosts_y + 20.0, width, 17.0));
        root.addSubview(&format);

        let editor_y = hosts_y + 44.0;
        let editor_card = NeonSurface::new(NeonStyle::AssistantBubble, 14.0, mtm);
        editor_card.setFrame(rect(MARGIN, editor_y, width, 114.0));
        editor_card.enable_hover();
        root.addSubview(&editor_card);
        let (input, editor) = text_box(rect(MARGIN + 8.0, editor_y + 6.0, width - 16.0, 102.0), true, mtm);
        description(&editor, "Tailscale worker addresses");
        root.addSubview(&input);

        let status_y = editor_y + 128.0;
        let status_label = label("Connection status", 13.0, true, mtm);
        status_label.setTextColor(Some(&crate::views::link_color()));
        status_label.setFrame(rect(MARGIN, status_y, width, 18.0));
        root.addSubview(&status_label);
        let status_card_y = status_y + 24.0;
        let status_card = NeonSurface::new(NeonStyle::Chrome, 14.0, mtm);
        status_card.setFrame(rect(MARGIN, status_card_y, width, 86.0));
        status_card.enable_hover();
        root.addSubview(&status_card);
        let (output, report) = text_box(rect(MARGIN + 8.0, status_card_y + 6.0, width - 16.0, 74.0), false, mtm);
        description(&report, "Connection status");
        root.addSubview(&output);

        let check = button("Check connection", None, CHECK, target, mtm);
        let save = button("Save", None, SAVE, target, mtm);
        let apply = button("Save and apply", None, APPLY, target, mtm);
        crate::system_overview::apply_primary_neon_button(
            &apply,
            "Save and apply",
            crate::theme::PINK,
            true,
        );
        let mut actions = ControlRow::new(MARGIN, WIDTH - MARGIN, HEIGHT - MARGIN - CONTROL_HEIGHT);
        actions.leading(&check);
        actions.trailing(&apply);
        actions.trailing(&save);
        for control in [&check, &save, &apply] {
            root.addSubview(control);
        }
        window.setContentView(Some(&root));
        window.setInitialFirstResponder(Some(&mode));
        let result = Self {
            window,
            mode,
            editor,
            status_card,
            report,
            controls: [check, save, apply],
            loaded: false,
            busy: false,
        };
        result.update_controls();
        result
    }

    pub fn show(&self, mtm: MainThreadMarker) {
        show_window(&self.window, mtm);
    }

    pub fn load(&mut self, socket: PathBuf) {
        if self.loaded || self.busy {
            return;
        }
        self.begin("Reading saved settings…");
        std::thread::spawn(move || {
            let value = session::call(
                &socket,
                "network.settings",
                json!({}),
                Some(Duration::from_secs(5)),
            );
            post(Incoming::NetworkSettings(value));
        });
    }

    pub fn finish_load(&mut self, result: session::Result<Value>) {
        match result {
            Ok(value) => {
                self.mode.selectItemAtIndex(if value["mode"] == "tailscale" { 1 } else { 0 });
                let lines = value["hosts"].as_object().into_iter().flatten()
                    .filter_map(|(host, ip)| Some(format!("{host} = {}", ip.as_str()?)))
                    .collect::<Vec<_>>().join("\n");
                self.editor.setString(&string(&lines));
                self.loaded = true;
                self.finish(Ok("Check the saved connection, or edit and save your worker addresses.".into()));
            }
            Err(error) => self.finish(Err(format!(
                "{error}\nRun 'fluxibri network check' in Terminal for local connection diagnostics."
            ))),
        }
    }

    pub fn action(&mut self, tag: isize, socket: PathBuf) {
        if !self.loaded || self.busy {
            return;
        }
        let value = if tag == CHECK {
            None
        } else {
            let text = self.editor.string().to_string();
            let hosts = match mappings(&text) {
                Ok(hosts) => hosts,
                Err(error) => {
                    self.finish(Err(error.into()));
                    self.window.makeFirstResponder(Some(&self.editor));
                    return;
                }
            };
            let mode = if self.mode.indexOfSelectedItem() == 1 {
                "tailscale"
            } else {
                "lan"
            };
            Some(json!({"mode": mode, "hosts": hosts}))
        };
        self.begin(match tag {
            CHECK => "Checking saved settings…",
            APPLY => "Saving settings and switching the connection…",
            _ => "Saving settings…",
        });
        std::thread::spawn(move || {
            let timeout = Some(Duration::from_secs(30));
            let result = (|| {
                if let Some(value) = value {
                    session::call(&socket, "network.save", value, timeout)?;
                }
                let reply = match tag {
                    CHECK => session::call(&socket, "network.check", json!({}), timeout)?,
                    APPLY => session::call(&socket, "network.apply", json!({}), timeout)
                        .map_err(|error| format!("Settings saved. {error}"))?,
                    _ => {
                        return Ok(
                            "Settings saved. Use Save and apply to switch Powergate.".to_owned()
                        );
                    }
                };
                reply["message"]
                    .as_str()
                    .map(str::to_owned)
                    .ok_or_else(|| "No network status was returned.".to_owned())
            })();
            post(Incoming::NetworkMessage(result));
        });
    }

    fn begin(&mut self, message: &str) {
        self.busy = true;
        self.status_card.set_style(NeonStyle::Waiting);
        self.report.setString(&string(message));
        self.update_controls();
    }

    pub fn finish(&mut self, result: session::Result<String>) {
        self.busy = false;
        self.status_card.set_style(if result.is_ok() {
            NeonStyle::Solar
        } else {
            NeonStyle::Refusal
        });
        self.report
            .setString(&string(&result.unwrap_or_else(|error| error)));
        self.update_controls();
    }

    fn update_controls(&self) {
        let enabled = self.loaded && !self.busy;
        self.mode.setEnabled(enabled);
        self.editor.setEditable(enabled);
        for control in &self.controls {
            control.setEnabled(enabled);
        }
        crate::system_overview::apply_primary_neon_button(
            &self.controls[2],
            "Save and apply",
            crate::theme::PINK,
            enabled,
        );
    }

    #[cfg(debug_assertions)]
    pub fn check_layout(&self) -> session::Result<()> {
        let mut controls = [&self.controls[0], &self.controls[1], &self.controls[2]];
        controls.sort_by(|left, right| left.frame().origin.x.total_cmp(&right.frame().origin.x));
        let mut right = 0.0;
        for control in controls {
            crate::layout_check::fit_button(control)?;
            let frame = control.frame();
            if frame.origin.x < right + GAP || frame.max().x > WIDTH - INSET {
                return Err("Network actions must fit on one row with space between them.".into());
            }
            right = frame.max().x;
        }
        Ok(())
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

fn mappings(text: &str) -> Result<Map<String, Value>, &'static str> {
    let mut hosts = Map::new();
    for line in text.lines().map(str::trim).filter(|line| !line.is_empty()) {
        let (host, peer) = line
            .split_once('=')
            .ok_or("Enter each mapping as LAN host = Tailscale IP.")?;
        let (host, peer) = (host.trim(), peer.trim());
        if host.is_empty()
            || peer.is_empty()
            || hosts.insert(host.to_owned(), json!(peer)).is_some()
        {
            return Err("Give each LAN host one Tailscale IP address.");
        }
    }
    Ok(hosts)
}

fn text_box(
    frame: NSRect,
    editable: bool,
    mtm: MainThreadMarker,
) -> (Retained<NSScrollView>, Retained<NSTextView>) {
    let scroll = NSScrollView::new(mtm);
    scroll.setFrame(frame);
    scroll.setHasVerticalScroller(true);
    scroll.setAutohidesScrollers(true);
    scroll.setBorderType(NSBorderType::NoBorder);
    scroll.setDrawsBackground(false);
    let editor = NSTextView::new(mtm);
    let size = scroll.contentSize();
    editor.setFrame(rect(0.0, 0.0, size.width, size.height));
    editor.setAutoresizingMask(NSAutoresizingMaskOptions::ViewWidthSizable);
    // The text view owns its text container and both stay on the main thread.
    if let Some(container) = unsafe { editor.textContainer() } {
        container.setWidthTracksTextView(true);
    }
    let font = if editable {
        NSFont::monospacedSystemFontOfSize_weight(12.0, unsafe { NSFontWeightRegular })
    } else {
        NSFont::systemFontOfSize(12.0)
    };
    editor.setFont(Some(&font));
    editor.setTextColor(Some(&NSColor::labelColor()));
    editor.setInsertionPointColor(Some(&crate::views::link_color()));
    editor.setDrawsBackground(false);
    editor.setTextContainerInset(NSSize::new(6.0, 4.0));
    editor.setRichText(false);
    editor.setEditable(editable);
    editor.setVerticallyResizable(true);
    if !editable {
        editor.setDrawsBackground(false);
        scroll.setDrawsBackground(false);
    }
    scroll.setDocumentView(Some(&editor));
    (scroll, editor)
}
