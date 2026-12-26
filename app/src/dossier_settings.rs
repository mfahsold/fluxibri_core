use objc2::MainThreadMarker;
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2_app_kit::*;
use objc2_foundation::{NSPoint, NSRect, NSSize};
use serde_json::{Value, json};
use std::path::PathBuf;
use std::time::Duration;

use crate::views::{
    CONTROL_HEIGHT, Canvas, ControlRow, GAP, INSET, NeonStyle, NeonSurface, TITLEBAR_INSET, button,
    description, label, rect, show_window, string, style_neon_window, workspace_window,
};
use crate::{Incoming, post, session};

pub const RESET: isize = 25;
pub const SAVE: isize = 26;
const WIDTH: f64 = 456.0;
const HEIGHT: f64 = 598.0;
const MARGIN: f64 = 18.0;

pub struct Window {
    pub window: Retained<NSWindow>,
    mode: Retained<NSPopUpButton>,
    workers: Retained<NSPopUpButton>,
    swarm_model: Retained<NSTextField>,
    max_words: Retained<NSTextField>,
    max_chars: Retained<NSTextField>,
    max_sections: Retained<NSTextField>,
    section_words: Retained<NSTextField>,
    words_per_page: Retained<NSTextField>,
    status_card: Retained<NeonSurface>,
    report: Retained<NSTextView>,
    controls: [Retained<NSButton>; 2],
    loaded: bool,
    busy: bool,
}

impl Window {
    pub fn new(workspace: &NSWindow, target: &AnyObject, mtm: MainThreadMarker) -> Self {
        let window = workspace_window("Dossiers & Swarm", WIDTH, HEIGHT, false, mtm);
        style_neon_window(&window);
        if let Some(screen) = workspace.screen() {
            let visible = screen.visibleFrame();
            let origin = window_origin(workspace.frame(), window.frame().size, visible);
            window.setFrameOrigin(origin);
        }
        let root = Canvas::new_backdrop(rect(0.0, 0.0, WIDTH, HEIGHT), mtm);
        let width = WIDTH - 2.0 * MARGIN;
        crate::system_overview::add_window_title(&root, "Dossiers & Swarm", WIDTH, mtm);

        let top = TITLEBAR_INSET + 6.0;
        let intro = NSTextField::wrappingLabelWithString(
            &string(
                "Configure dossier length limits and Fleet swarm parallelism. You can also ask Fluxibri to adjust these in chat.",
            ),
            mtm,
        );
        intro.setFont(Some(&NSFont::systemFontOfSize(12.0)));
        intro.setTextColor(Some(&NSColor::secondaryLabelColor()));
        intro.setFrame(rect(MARGIN, top, width, 36.0));
        root.addSubview(&intro);

        let swarm_y = top + 46.0;
        let swarm_card = NeonSurface::new(NeonStyle::UserBubble, 16.0, mtm);
        swarm_card.setFrame(rect(MARGIN, swarm_y, width, 92.0));
        swarm_card.enable_hover();
        root.addSubview(&swarm_card);

        let mode_label = label("Execution mode", 12.5, true, mtm);
        mode_label.setFrame(rect(MARGIN + 12.0, swarm_y + 16.0, 124.0, 18.0));
        root.addSubview(&mode_label);
        let mode = NSPopUpButton::new(mtm);
        mode.setFrame(rect(160.0, swarm_y + 11.0, WIDTH - MARGIN - 12.0 - 160.0, CONTROL_HEIGHT));
        mode.addItemWithTitle(&string("Auto (Swarm for large dossiers)"));
        mode.addItemWithTitle(&string("Swarm (always parallel)"));
        mode.addItemWithTitle(&string("Sequential (single worker)"));
        description(&mode, "Execution mode");
        root.addSubview(&mode);

        let workers_label = label("Swarm workers", 12.5, true, mtm);
        workers_label.setFrame(rect(MARGIN + 12.0, swarm_y + 56.0, 124.0, 18.0));
        root.addSubview(&workers_label);
        let workers = NSPopUpButton::new(mtm);
        workers.setFrame(rect(160.0, swarm_y + 51.0, 128.0, CONTROL_HEIGHT));
        workers.addItemWithTitle(&string("Auto (live fleet)"));
        for count in 1..=16 {
            workers.addItemWithTitle(&string(&count.to_string()));
        }
        description(&workers, "Swarm workers");
        root.addSubview(&workers);

        let route_label = label("Route", 12.5, true, mtm);
        route_label.setFrame(rect(294.0, swarm_y + 56.0, 42.0, 18.0));
        root.addSubview(&route_label);
        let swarm_model = text_input(rect(340.0, swarm_y + 52.0, WIDTH - MARGIN - 12.0 - 340.0, 24.0), "swarm", mtm);
        description(&swarm_model, "Swarm route");
        root.addSubview(&swarm_model);

        let limits_y = swarm_y + 106.0;
        let limits_card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        limits_card.setFrame(rect(MARGIN, limits_y, width, 208.0));
        limits_card.enable_hover();
        root.addSubview(&limits_card);

        let max_words = add_number_row(
            &root,
            limits_y + 14.0,
            "Max words",
            "500 - 200,000",
            mtm,
        );
        let max_chars = add_number_row(
            &root,
            limits_y + 52.0,
            "Max characters",
            "2,500 - 1,200,000",
            mtm,
        );
        let max_sections = add_number_row(
            &root,
            limits_y + 90.0,
            "Max sections",
            "4 - 256 sections",
            mtm,
        );
        let section_words = add_number_row(
            &root,
            limits_y + 128.0,
            "Words per section",
            "0 = auto, or 100 - 1,000",
            mtm,
        );
        let words_per_page = add_number_row(
            &root,
            limits_y + 166.0,
            "Words per page",
            "150 - 800 (page prompts)",
            mtm,
        );

        let status_y = limits_y + 222.0;
        let status_label = label("Active profile", 13.0, true, mtm);
        status_label.setTextColor(Some(&crate::views::link_color()));
        status_label.setFrame(rect(MARGIN, status_y, width, 18.0));
        root.addSubview(&status_label);
        let status_card_y = status_y + 24.0;
        let status_card = NeonSurface::new(NeonStyle::Solar, 16.0, mtm);
        status_card.setFrame(rect(MARGIN, status_card_y, width, 98.0));
        status_card.enable_hover();
        root.addSubview(&status_card);
        let (output, report) = report_box(rect(MARGIN + 8.0, status_card_y + 6.0, width - 16.0, 86.0), mtm);
        description(&report, "Active dossier profile");
        root.addSubview(&output);

        let reset = button("Reset defaults", None, RESET, target, mtm);
        let save = button("Save", None, SAVE, target, mtm);
        crate::system_overview::apply_primary_neon_button(&save, "Save", crate::theme::PINK, true);
        let mut actions = ControlRow::new(MARGIN, WIDTH - MARGIN, HEIGHT - MARGIN - CONTROL_HEIGHT);
        actions.leading(&reset);
        actions.trailing(&save);
        for control in [&reset, &save] {
            root.addSubview(control);
        }

        window.setContentView(Some(&root));
        window.setInitialFirstResponder(Some(&mode));
        let result = Self {
            window,
            mode,
            workers,
            swarm_model,
            max_words,
            max_chars,
            max_sections,
            section_words,
            words_per_page,
            status_card,
            report,
            controls: [reset, save],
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
        if self.busy {
            return;
        }
        self.begin("Reading dossier and swarm settings\u{2026}");
        std::thread::spawn(move || {
            let value = session::call(
                &socket,
                "dossier.settings",
                json!({}),
                Some(Duration::from_secs(5)),
            );
            post(Incoming::DossierSettings(value));
        });
    }

    pub fn finish_load(&mut self, result: session::Result<Value>) {
        match result {
            Ok(value) => {
                self.apply_values(&value);
                self.loaded = true;
                let summary = value["summary"]
                    .as_str()
                    .unwrap_or("Dossier and swarm settings loaded.");
                self.finish(Ok(summary.to_owned()));
            }
            Err(error) => self.finish(Err(format!(
                "{error}\nMake sure Fluxibri sessiond is running to edit dossier settings."
            ))),
        }
    }

    pub fn finish_save(&mut self, result: session::Result<Value>) {
        match result {
            Ok(value) => {
                self.apply_values(&value);
                self.loaded = true;
                let summary = value["summary"].as_str().unwrap_or("Settings saved.");
                self.finish(Ok(format!("Saved and reloaded.\n{summary}")));
            }
            Err(error) => self.finish(Err(error)),
        }
    }

    pub fn action(&mut self, tag: isize, socket: PathBuf) {
        if !self.loaded || self.busy {
            return;
        }
        let payload = if tag == RESET {
            json!({"reset": true})
        } else {
            match self.collect_payload() {
                Ok(value) => value,
                Err(error) => {
                    self.finish(Err(error));
                    return;
                }
            }
        };
        self.begin(if tag == RESET {
            "Restoring default dossier settings\u{2026}"
        } else {
            "Saving dossier and swarm settings\u{2026}"
        });
        std::thread::spawn(move || {
            let value = session::call(
                &socket,
                "dossier.save",
                payload,
                Some(Duration::from_secs(10)),
            );
            post(Incoming::DossierSaved(value));
        });
    }

    fn apply_values(&self, value: &Value) {
        let mode_index = match value["mode"].as_str().unwrap_or("auto") {
            "swarm" => 1,
            "sequential" => 2,
            _ => 0,
        };
        self.mode.selectItemAtIndex(mode_index);
        let workers = value["parallel_workers"].as_i64().unwrap_or(0).clamp(0, 16);
        self.workers.selectItemAtIndex(workers as isize);
        self.swarm_model
            .setStringValue(&string(value["swarm_model"].as_str().unwrap_or("swarm")));
        set_u64(&self.max_words, value["max_words"].as_u64().unwrap_or(50_000));
        set_u64(&self.max_chars, value["max_chars"].as_u64().unwrap_or(300_000));
        set_u64(&self.max_sections, value["max_sections"].as_u64().unwrap_or(64));
        set_u64(&self.section_words, value["section_words"].as_u64().unwrap_or(0));
        set_u64(&self.words_per_page, value["words_per_page"].as_u64().unwrap_or(350));
    }

    fn collect_payload(&self) -> Result<Value, String> {
        let mode = match self.mode.indexOfSelectedItem() {
            1 => "swarm",
            2 => "sequential",
            _ => "auto",
        };
        let workers = self.workers.indexOfSelectedItem().clamp(0, 16);
        let route = self.swarm_model.stringValue().to_string();
        let route = route.trim();
        if route.is_empty() {
            return Err("Enter a swarm route or model name (for example: swarm or fleet).".into());
        }
        let max_words = parse_range(&self.max_words, "Max words", 500, 200_000)?;
        let max_chars = parse_range(&self.max_chars, "Max characters", 2_500, 1_200_000)?;
        let max_sections = parse_range(&self.max_sections, "Max sections", 4, 256)?;
        let section_words = parse_section_words(&self.section_words)?;
        let words_per_page = parse_range(&self.words_per_page, "Words per page", 150, 800)?;
        Ok(json!({
            "mode": mode,
            "parallel_workers": workers,
            "swarm_model": route,
            "max_words": max_words,
            "max_chars": max_chars,
            "max_sections": max_sections,
            "section_words": section_words,
            "words_per_page": words_per_page,
        }))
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
        self.workers.setEnabled(enabled);
        for field in [
            &self.swarm_model,
            &self.max_words,
            &self.max_chars,
            &self.max_sections,
            &self.section_words,
            &self.words_per_page,
        ] {
            field.setEnabled(enabled);
        }
        for control in &self.controls {
            control.setEnabled(enabled);
        }
        crate::system_overview::apply_primary_neon_button(
            &self.controls[1],
            "Save",
            crate::theme::PINK,
            enabled,
        );
    }

    #[cfg(debug_assertions)]
    pub fn check_layout(&self) -> session::Result<()> {
        let mut controls = [&self.controls[0], &self.controls[1]];
        controls.sort_by(|left, right| left.frame().origin.x.total_cmp(&right.frame().origin.x));
        let mut right = 0.0;
        for control in controls {
            crate::layout_check::fit_button(control)?;
            let frame = control.frame();
            if frame.origin.x < right + GAP || frame.max().x > WIDTH - INSET {
                return Err("Dossier settings actions must fit on one row with space between them.".into());
            }
            right = frame.max().x;
        }
        Ok(())
    }
}

fn add_number_row(
    root: &NSView,
    y: f64,
    title: &str,
    hint: &str,
    mtm: MainThreadMarker,
) -> Retained<NSTextField> {
    let title_label = label(title, 12.5, true, mtm);
    title_label.setFrame(rect(MARGIN + 12.0, y + 4.0, 126.0, 18.0));
    root.addSubview(&title_label);
    let field = text_input(rect(160.0, y, 84.0, 24.0), "", mtm);
    description(&field, title);
    root.addSubview(&field);
    let hint_label = label(hint, 11.5, false, mtm);
    hint_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
    hint_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
    hint_label.setFrame(rect(252.0, y + 4.0, WIDTH - MARGIN - 12.0 - 252.0, 17.0));
    root.addSubview(&hint_label);
    field
}

fn text_input(frame: NSRect, placeholder: &str, mtm: MainThreadMarker) -> Retained<NSTextField> {
    let field = NSTextField::new(mtm);
    field.setFrame(frame);
    field.setBezeled(true);
    field.setBezelStyle(NSTextFieldBezelStyle::RoundedBezel);
    field.setFont(Some(&NSFont::monospacedDigitSystemFontOfSize_weight(
        13.0,
        unsafe { NSFontWeightRegular },
    )));
    field.setUsesSingleLineMode(true);
    if !placeholder.is_empty() {
        field.setPlaceholderString(Some(&string(placeholder)));
    }
    field
}

fn set_u64(field: &NSTextField, value: u64) {
    field.setStringValue(&string(&value.to_string()));
}

fn parse_uint(field: &NSTextField, name: &str) -> Result<u64, String> {
    let raw = field.stringValue().to_string();
    let cleaned: String = raw
        .trim()
        .chars()
        .filter(|ch| !matches!(ch, ',' | '.' | '_' | ' '))
        .collect();
    cleaned
        .parse::<u64>()
        .map_err(|_| format!("{name} must be a whole number."))
}

fn parse_range(field: &NSTextField, name: &str, min: u64, max: u64) -> Result<u64, String> {
    let value = parse_uint(field, name)?;
    if value < min || value > max {
        return Err(format!("{name} must be between {min} and {max}."));
    }
    Ok(value)
}

fn parse_section_words(field: &NSTextField) -> Result<u64, String> {
    let value = parse_uint(field, "Words per section")?;
    if value != 0 && !(100..=1000).contains(&value) {
        return Err("Words per section must be 0 (auto) or between 100 and 1000.".into());
    }
    Ok(value)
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

fn report_box(frame: NSRect, mtm: MainThreadMarker) -> (Retained<NSScrollView>, Retained<NSTextView>) {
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
    if let Some(container) = unsafe { editor.textContainer() } {
        container.setWidthTracksTextView(true);
    }
    editor.setFont(Some(&NSFont::systemFontOfSize(12.0)));
    editor.setTextContainerInset(NSSize::new(4.0, 4.0));
    editor.setRichText(false);
    editor.setEditable(false);
    editor.setVerticallyResizable(true);
    editor.setDrawsBackground(false);
    scroll.setDocumentView(Some(&editor));
    (scroll, editor)
}
