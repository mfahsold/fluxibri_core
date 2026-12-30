//! Native macOS Command Palette (`⌘K`) overlay with live fuzzy filtering,
//! keyboard navigation (`↑`/`↓`/`Return`/`Esc`), and studio-glossy styling.

use crate::views::{
    Canvas, NeonStyle, NeonSurface, attach_hover_tracking, description, draw_gradient_ring,
    dynamic_color, gradient, increase_contrast, is_dark, label, link_color, mix_rgb, rect,
    reduce_motion, reduce_transparency, status_ok_color, string, tabular_digits, themed,
};
use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{AnyObject, ProtocolObject, Sel};
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send, sel};
use objc2_app_kit::*;
use objc2_foundation::{NSNotification, NSObject, NSObjectProtocol, NSPoint, NSRect, NSSize};
use std::cell::{Cell, RefCell};

pub const COMMAND_PALETTE: isize = 60;
pub const TAB_ASK: isize = 61;
pub const TAB_CONVERSATIONS: isize = 62;
pub const TAB_TASKS: isize = 63;
pub const OPEN_PHOTO_BOOTH: isize = 64;
pub const APPEARANCE_SYSTEM: isize = 65;
pub const APPEARANCE_LIGHT: isize = 66;
pub const APPEARANCE_DARK: isize = 67;

const HEADER_HEIGHT: f64 = 46.0;
const FOOTER_HEIGHT: f64 = 28.0;
const GROUP_HEIGHT: f64 = 24.0;
const ROW_HEIGHT: f64 = 34.0;
const ROW_INSET_X: f64 = 8.0;
const LIST_PAD_Y: f64 = 6.0;

#[derive(Clone, Debug, Default)]
pub struct CommandContext {
    pub voice_active: bool,
    pub model3d_mode: bool,
    pub model3d_available: bool,
    pub memory_only: bool,
    pub active_tab: usize,
    pub appearance_mode: u8,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct CommandItem {
    pub tag: isize,
    pub group: &'static str,
    pub title: String,
    pub keywords: &'static str,
    pub symbol: &'static str,
    pub shortcut: Option<&'static str>,
    pub active: bool,
    pub enabled: bool,
}

pub fn build_commands(ctx: &CommandContext) -> Vec<CommandItem> {
    let mut items = vec![
        CommandItem {
            tag: crate::NEW_CHAT,
            group: "Actions",
            title: "New conversation".into(),
            keywords: "new chat reset clear ask conversation",
            symbol: "square.and.pencil",
            shortcut: Some("⌘N"),
            active: false,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: crate::VOICE,
            group: "Actions",
            title: if ctx.voice_active {
                "Stop Voice".into()
            } else {
                "Start Voice".into()
            },
            keywords: "voice speak microphone talk audio listen stop start",
            symbol: if ctx.voice_active {
                "stop.fill"
            } else {
                "mic.fill"
            },
            shortcut: None,
            active: ctx.voice_active,
            enabled: true,
        },
        CommandItem {
            tag: crate::ATTACH,
            group: "Actions",
            title: "Attach File…".into(),
            keywords: "attach file upload document pdf image photo",
            symbol: "paperclip",
            shortcut: Some("⌘O"),
            active: false,
            enabled: !ctx.voice_active && !ctx.memory_only,
        },
        CommandItem {
            tag: crate::model3d::MODE,
            group: "Actions",
            title: "Toggle 3D Mode".into(),
            keywords: "3d model cad design stl glb part toggle",
            symbol: "cube",
            shortcut: None,
            active: ctx.model3d_mode,
            enabled: !ctx.voice_active && !ctx.memory_only && (ctx.model3d_available || ctx.model3d_mode),
        },
        CommandItem {
            tag: crate::ASK_SAVED_MEMORIES,
            group: "Actions",
            title: "Toggle Memory-only".into(),
            keywords: "memory saved memories only recall read-only toggle",
            symbol: "memorychip",
            shortcut: None,
            active: ctx.memory_only,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: OPEN_PHOTO_BOOTH,
            group: "Actions",
            title: "Photo Booth".into(),
            keywords: "photo booth camera cheese selfie portrait",
            symbol: "camera.fill",
            shortcut: Some("/cheese"),
            active: false,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: TAB_ASK,
            group: "Navigate",
            title: "Switch to Ask".into(),
            keywords: "tab ask chat prompt message home",
            symbol: "bubble.left.and.bubble.right",
            shortcut: Some("⌘1"),
            active: ctx.active_tab == 0,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: TAB_CONVERSATIONS,
            group: "Navigate",
            title: "Switch to Conversations".into(),
            keywords: "tab conversations history archive past chats",
            symbol: "clock.arrow.circlepath",
            shortcut: Some("⌘2"),
            active: ctx.active_tab == 1,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: TAB_TASKS,
            group: "Navigate",
            title: "Switch to Tasks".into(),
            keywords: "tab tasks queue receipts background solar scheduler",
            symbol: "checklist",
            shortcut: Some("⌘3"),
            active: ctx.active_tab == 2,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: crate::WORKSPACE_PANEL,
            group: "Navigate",
            title: "Open EdgeEver Workspace".into(),
            keywords: "edgeever workspace notes memos panel open",
            symbol: "square.grid.2x2",
            shortcut: None,
            active: false,
            enabled: true,
        },
        CommandItem {
            tag: crate::MEMORY_INSPECTOR,
            group: "Settings & Tools",
            title: "Memory & Context Capsule…".into(),
            keywords: "memory context capsule facts pin forget undo inspector provenance",
            symbol: "memorychip",
            shortcut: None,
            active: false,
            enabled: true,
        },
        CommandItem {
            tag: crate::MODELS_SETTINGS,
            group: "Settings & Tools",
            title: "Models & Benchmarks…".into(),
            keywords: "models benchmarks routing fleet workers local packs",
            symbol: "cpu",
            shortcut: None,
            active: false,
            enabled: true,
        },
        CommandItem {
            tag: crate::SYSTEM_OVERVIEW,
            group: "Settings & Tools",
            title: "System Overview…".into(),
            keywords: "system overview solar energy powergate devices status telemetry",
            symbol: "waveform.path.ecg",
            shortcut: None,
            active: false,
            enabled: true,
        },
        CommandItem {
            tag: crate::NETWORK_SETTINGS,
            group: "Settings & Tools",
            title: "Network Settings…".into(),
            keywords: "network tailscale hosts remote connection settings",
            symbol: "network",
            shortcut: None,
            active: false,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: crate::DOSSIER_SETTINGS,
            group: "Settings & Tools",
            title: "Dossiers & Swarm…".into(),
            keywords: "dossier dossiers swarm parallel workers report settings",
            symbol: "doc.text.magnifyingglass",
            shortcut: None,
            active: false,
            enabled: !ctx.voice_active,
        },
        CommandItem {
            tag: APPEARANCE_SYSTEM,
            group: "Appearance",
            title: "Theme: System".into(),
            keywords: "theme appearance system auto macos default",
            symbol: "circle.lefthalf.filled",
            shortcut: None,
            active: ctx.appearance_mode == 0,
            enabled: true,
        },
        CommandItem {
            tag: APPEARANCE_LIGHT,
            group: "Appearance",
            title: "Theme: Light".into(),
            keywords: "theme appearance light porcelain bright day aqua",
            symbol: "sun.max.fill",
            shortcut: None,
            active: ctx.appearance_mode == 1,
            enabled: true,
        },
        CommandItem {
            tag: APPEARANCE_DARK,
            group: "Appearance",
            title: "Theme: Dark".into(),
            keywords: "theme appearance dark obsidian night darkaqua",
            symbol: "moon.stars.fill",
            shortcut: None,
            active: ctx.appearance_mode == 2,
            enabled: true,
        },
    ];
    // Preserve clean order even when 3D isn't available yet by keeping it discoverable if enabled or active.
    items.retain(|item| item.tag != crate::model3d::MODE || ctx.model3d_available || ctx.model3d_mode);
    items
}

/// Score a single token against a candidate string using prefix, word-boundary, and tight in-word subsequence matching.
fn score_token(token: &str, text: &str) -> Option<i32> {
    if token.is_empty() {
        return Some(0);
    }
    let hay = text.to_lowercase();
    if hay == token {
        return Some(120);
    }
    if hay.starts_with(token) {
        return Some(96);
    }
    if let Some(pos) = hay.find(token) {
        let boundary = pos == 0
            || hay[..pos]
                .chars()
                .next_back()
                .is_some_and(|ch| !ch.is_alphanumeric());
        return Some(if boundary { 78 } else { 58 } - (pos.min(30) as i32));
    }
    // Tight ordered fuzzy subsequence match within a single word (avoids spurious cross-keyword hits).
    hay.split(|ch: char| !ch.is_alphanumeric())
        .filter(|word| word.len() >= token.len())
        .filter_map(|word| {
            let mut score = 16i32;
            let mut prev_match: Option<usize> = None;
            let mut iter = word.char_indices();
            for needle_ch in token.chars() {
                let (idx, _) = iter.find(|&(_, ch)| ch == needle_ch)?;
                if let Some(prev) = prev_match {
                    if idx == prev + 1 {
                        score += 8;
                    } else {
                        score -= ((idx - prev).min(4)) as i32;
                    }
                } else if idx == 0 {
                    score += 12;
                }
                prev_match = Some(idx);
            }
            Some(score.max(1))
        })
        .max()
}

pub fn fuzzy_score(query: &str, item: &CommandItem) -> Option<i32> {
    let trimmed = query.trim().to_lowercase();
    if trimmed.is_empty() {
        return Some(0);
    }
    let mut total = 0i32;
    for token in trimmed.split_whitespace() {
        let best = score_token(token, &item.title)
            .map(|s| s + 24)
            .into_iter()
            .chain(score_token(token, item.group).map(|s| s + 6))
            .chain(score_token(token, item.keywords))
            .max()?;
        total += best;
    }
    if item.enabled {
        total += 4;
    }
    Some(total)
}

pub fn filter_commands(items: &[CommandItem], query: &str) -> Vec<usize> {
    if query.trim().is_empty() {
        return (0..items.len()).collect();
    }
    let mut scored: Vec<(usize, i32)> = items
        .iter()
        .enumerate()
        .filter_map(|(idx, item)| fuzzy_score(query, item).map(|score| (idx, score)))
        .collect();
    scored.sort_by(|a, b| b.1.cmp(&a.1).then_with(|| a.0.cmp(&b.0)));
    scored.into_iter().map(|(idx, _)| idx).collect()
}

struct PaletteScrimState {
    card_rect: Cell<NSRect>,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = PaletteScrimState]
    struct PaletteScrim;

    impl PaletteScrim {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            use crate::theme::*;
            let bounds = self.bounds();
            if bounds.size.width <= 0.0 || bounds.size.height <= 0.0 {
                return;
            }
            NSGraphicsContext::saveGraphicsState_class();
            let dark = is_dark(self);
            let flat = reduce_transparency();
            let alpha = if flat {
                if dark { 0.88 } else { 0.78 }
            } else if dark {
                0.56
            } else {
                0.24
            };
            themed(if dark { INK } else { mix_rgb(INK, PAPER, 0.20) }, alpha).setFill();
            NSBezierPath::bezierPathWithRect(bounds).fill();
            NSGraphicsContext::restoreGraphicsState_class();
        }

        #[unsafe(method(mouseDown:))]
        fn mouse_down(&self, event: &NSEvent) {
            let point = self.convertPoint_fromView(event.locationInWindow(), None);
            let card = self.ivars().card_rect.get();
            let inside = point.x >= card.origin.x
                && point.x <= card.origin.x + card.size.width
                && point.y >= card.origin.y
                && point.y <= card.origin.y + card.size.height;
            if !inside {
                crate::close_palette();
            }
        }

        #[unsafe(method(keyDown:))]
        fn key_down(&self, event: &NSEvent) {
            match event.keyCode() {
                53 => crate::close_palette(), // Esc
                126 => crate::palette_move(-1), // Up
                125 => crate::palette_move(1),  // Down
                36 | 76 => crate::palette_confirm(), // Return / Enter
                _ => {
                    let _: () = unsafe { msg_send![super(self), keyDown: event] };
                }
            }
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }
    }
);

impl PaletteScrim {
    fn new(mtm: MainThreadMarker) -> Retained<Self> {
        let state = PaletteScrimState {
            card_rect: Cell::new(NSRect::ZERO),
        };
        let view: Retained<Self> =
            unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO] };
        view.setWantsLayer(true);
        view.setHidden(true);
        view.setAlphaValue(0.0);
        view
    }

    fn set_card_rect(&self, frame: NSRect) {
        self.ivars().card_rect.set(frame);
    }
}

struct PaletteRowState {
    filtered_index: usize,
    tag: isize,
    selected: Cell<bool>,
    hovered: Cell<bool>,
    enabled: bool,
    shortcut: Option<String>,
    title_label: Retained<NSTextField>,
    icon_view: Retained<NSImageView>,
    active_badge: Option<Retained<NSImageView>>,
    shortcut_label: Option<Retained<NSTextField>>,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = PaletteRowState]
    struct PaletteRow;

    impl PaletteRow {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            draw_palette_row(self);
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            self.ivars().hovered.set(true);
            crate::palette_hover(self.ivars().filtered_index);
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            self.ivars().hovered.set(false);
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(mouseDown:))]
        fn mouse_down(&self, _: &NSEvent) {
            if self.ivars().enabled {
                crate::palette_execute(self.ivars().tag);
            }
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.sync_colors();
            self.setNeedsDisplay(true);
        }
    }
);

impl PaletteRow {
    fn new(
        filtered_index: usize,
        item: &CommandItem,
        selected: bool,
        width: f64,
        y: f64,
        mtm: MainThreadMarker,
    ) -> Retained<Self> {
        let icon_view = NSImageView::new(mtm);
        icon_view.setImageScaling(NSImageScaling::ScaleProportionallyDown);
        if let Some(base) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string(item.symbol),
            Some(&string(&item.title)),
        ) {
            let config = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                13.0,
                unsafe { NSFontWeightMedium },
                NSImageSymbolScale::Medium,
            );
            let configured = base.imageWithSymbolConfiguration(&config).unwrap_or(base);
            icon_view.setImage(Some(&configured));
        }

        let title_label = label(&item.title, 13.0, selected, mtm);
        title_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);

        let active_badge = item.active.then(|| {
            let badge = NSImageView::new(mtm);
            badge.setImageScaling(NSImageScaling::ScaleProportionallyDown);
            if let Some(check) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
                &string("checkmark.circle.fill"),
                Some(&string("Active")),
            ) {
                badge.setImage(Some(&check));
            }
            badge.setContentTintColor(Some(&status_ok_color()));
            badge
        });

        let shortcut_label = item.shortcut.map(|hint| {
            let lbl = label(hint, 11.0, false, mtm);
            lbl.setAlignment(NSTextAlignment::Center);
            lbl.setTextColor(Some(&NSColor::secondaryLabelColor()));
            tabular_digits(&lbl, 11.0);
            lbl
        });

        let state = PaletteRowState {
            filtered_index,
            tag: item.tag,
            selected: Cell::new(selected),
            hovered: Cell::new(false),
            enabled: item.enabled,
            shortcut: item.shortcut.map(str::to_owned),
            title_label: title_label.clone(),
            icon_view: icon_view.clone(),
            active_badge: active_badge.clone(),
            shortcut_label: shortcut_label.clone(),
        };
        let row: Retained<Self> = unsafe {
            msg_send![
                super(Self::alloc(mtm).set_ivars(state)),
                initWithFrame: rect(ROW_INSET_X, y, width, ROW_HEIGHT)
            ]
        };
        row.addSubview(&icon_view);
        row.addSubview(&title_label);
        if let Some(badge) = &active_badge {
            row.addSubview(badge);
        }
        if let Some(lbl) = &shortcut_label {
            row.addSubview(lbl);
        }
        description(&row, &item.title);
        attach_hover_tracking(&row);
        row.layout_parts(width);
        row.sync_colors();
        row
    }

    fn layout_parts(&self, width: f64) {
        let state = self.ivars();
        state.icon_view.setFrame(rect(10.0, 9.0, 16.0, 16.0));
        let mut right = width - 10.0;
        if let Some(lbl) = &state.shortcut_label {
            let pill_w = (lbl.fittingSize().width.ceil() + 12.0).max(26.0);
            let pill_x = right - pill_w;
            lbl.setFrame(rect(pill_x, 8.0, pill_w, 17.0));
            right = pill_x - 8.0;
        }
        if let Some(badge) = &state.active_badge {
            let badge_x = right - 15.0;
            badge.setFrame(rect(badge_x, 9.5, 15.0, 15.0));
            right = badge_x - 8.0;
        }
        let title_x = 34.0;
        let title_w = (right - title_x).max(40.0);
        state.title_label.setFrame(rect(title_x, 8.0, title_w, 18.0));
    }

    fn set_selected(&self, selected: bool) {
        if self.ivars().selected.replace(selected) != selected {
            let weight = if selected {
                unsafe { NSFontWeightSemibold }
            } else {
                unsafe { NSFontWeightRegular }
            };
            self.ivars()
                .title_label
                .setFont(Some(&NSFont::systemFontOfSize_weight(13.0, weight)));
            self.sync_colors();
            self.setNeedsDisplay(true);
        }
    }

    fn sync_colors(&self) {
        let state = self.ivars();
        let selected = state.selected.get();
        let enabled = state.enabled;
        if !enabled {
            state
                .title_label
                .setTextColor(Some(&NSColor::tertiaryLabelColor()));
            state
                .icon_view
                .setContentTintColor(Some(&NSColor::tertiaryLabelColor()));
        } else if selected {
            state.title_label.setTextColor(Some(&NSColor::labelColor()));
            state.icon_view.setContentTintColor(Some(&link_color()));
        } else {
            state.title_label.setTextColor(Some(&NSColor::labelColor()));
            state
                .icon_view
                .setContentTintColor(Some(&NSColor::secondaryLabelColor()));
        }
    }
}

fn draw_palette_row(row: &PaletteRow) {
    use crate::theme::*;
    let bounds = row.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    let state = row.ivars();
    let selected = state.selected.get();
    let hovered = state.hovered.get();
    let dark = is_dark(row);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let r = 10.0;

    NSGraphicsContext::saveGraphicsState_class();
    if selected {
        let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, r, r);
        NSGraphicsContext::saveGraphicsState_class();
        path.addClip();
        let fill = if dark {
            themed(mix_rgb(INK_2, VIOLET, 0.24), if flat { 0.98 } else { 0.86 })
        } else {
            themed(mix_rgb(PAPER, VIOLET, 0.11), if flat { 0.98 } else { 0.94 })
        };
        fill.setFill();
        path.fill();
        if !flat
            && let Some(wash) = gradient(&[
                (CYAN, if dark { 0.12 } else { 0.06 }),
                (VIOLET, if dark { 0.16 } else { 0.09 }),
            ])
        {
            wash.drawInBezierPath_angle(&path, 12.0);
        }
        NSGraphicsContext::restoreGraphicsState_class();
        let border_a = if contrast {
            0.94
        } else if dark {
            0.54
        } else {
            0.44
        };
        if let Some(grad) = gradient(&[(CYAN, border_a), (VIOLET, border_a)]) {
            draw_gradient_ring(bounds, r, if contrast { 1.6 } else { 1.0 }, &grad, 12.0);
        }
    } else if hovered && state.enabled {
        let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, r, r);
        themed(
            if dark { Rgb(1.0, 1.0, 1.0) } else { INK },
            if dark { 0.06 } else { 0.045 },
        )
        .setFill();
        path.fill();
    }

    // Keycap badge backdrop for shortcut hints.
    if state.shortcut.is_some()
        && let Some(lbl) = &state.shortcut_label
    {
        let f = lbl.frame();
        let cap = rect(f.origin.x, f.origin.y - 1.5, f.size.width, f.size.height + 3.0);
        let cap_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(cap, 6.0, 6.0);
        themed(
            if dark { INK } else { mix_rgb(PAPER, INK, 0.04) },
            if dark { 0.52 } else { 0.85 },
        )
        .setFill();
        cap_path.fill();
        cap_path.setLineWidth(if contrast { 1.2 } else { 0.8 });
        themed(
            if dark { Rgb(1.0, 1.0, 1.0) } else { INK },
            if contrast { 0.60 } else if dark { 0.16 } else { 0.14 },
        )
        .setStroke();
        cap_path.stroke();
    }
    NSGraphicsContext::restoreGraphicsState_class();
}

define_class!(
    #[unsafe(super(NSView, NSResponder, NSObject))]
    #[thread_kind = MainThreadOnly]
    struct PaletteDivider;

    impl PaletteDivider {
        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            use crate::theme::*;
            let dark = is_dark(self);
            themed(
                if dark { Rgb(1.0, 1.0, 1.0) } else { INK },
                if increase_contrast() {
                    0.40
                } else if dark {
                    0.12
                } else {
                    0.10
                },
            )
            .setFill();
            NSBezierPath::bezierPathWithRect(self.bounds()).fill();
        }
    }
);

impl PaletteDivider {
    fn new(mtm: MainThreadMarker) -> Retained<Self> {
        unsafe { msg_send![Self::alloc(mtm), initWithFrame: NSRect::ZERO] }
    }
}

define_class!(
    #[unsafe(super(NSObject))]
    #[thread_kind = MainThreadOnly]
    struct PaletteDelegate;

    unsafe impl NSObjectProtocol for PaletteDelegate {}

    unsafe impl NSControlTextEditingDelegate for PaletteDelegate {
        #[unsafe(method(controlTextDidChange:))]
        fn search_changed(&self, _: &NSNotification) {
            crate::palette_query_changed();
        }

        #[unsafe(method(control:textView:doCommandBySelector:))]
        fn handle_command(
            &self,
            _: &NSControl,
            _: &NSTextView,
            command_selector: Sel,
        ) -> bool {
            if command_selector == sel!(moveUp:) {
                crate::palette_move(-1);
                true
            } else if command_selector == sel!(moveDown:) {
                crate::palette_move(1);
                true
            } else if command_selector == sel!(insertNewline:) {
                crate::palette_confirm();
                true
            } else if command_selector == sel!(cancelOperation:) {
                crate::close_palette();
                true
            } else {
                false
            }
        }
    }

    unsafe impl NSTextFieldDelegate for PaletteDelegate {}
);

impl PaletteDelegate {
    fn new(mtm: MainThreadMarker) -> Retained<Self> {
        unsafe { msg_send![Self::alloc(mtm), init] }
    }
}

define_class!(
    #[unsafe(super(NSView, NSResponder, NSObject))]
    #[thread_kind = MainThreadOnly]
    struct PaletteKeycap;

    impl PaletteKeycap {
        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            use crate::theme::*;
            let bounds = self.bounds();
            let dark = is_dark(self);
            let contrast = increase_contrast();
            let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(
                rect(
                    bounds.origin.x + 0.5,
                    bounds.origin.y + 0.5,
                    (bounds.size.width - 1.0).max(0.0),
                    (bounds.size.height - 1.0).max(0.0),
                ),
                6.0,
                6.0,
            );
            themed(
                if dark { INK } else { mix_rgb(PAPER, INK, 0.04) },
                if dark { 0.52 } else { 0.88 },
            )
            .setFill();
            path.fill();
            path.setLineWidth(if contrast { 1.2 } else { 0.8 });
            themed(
                if dark { Rgb(1.0, 1.0, 1.0) } else { INK },
                if contrast { 0.60 } else if dark { 0.16 } else { 0.14 },
            )
            .setStroke();
            path.stroke();
        }
    }
);

impl PaletteKeycap {
    fn new(mtm: MainThreadMarker) -> Retained<Self> {
        unsafe { msg_send![Self::alloc(mtm), initWithFrame: NSRect::ZERO] }
    }
}

pub struct CommandPalette {
    scrim: Retained<PaletteScrim>,
    card: Retained<NeonSurface>,
    search_icon: Retained<NSImageView>,
    pub(crate) search: Retained<NSTextField>,
    esc_cap: Retained<PaletteKeycap>,
    esc_hint: Retained<NSTextField>,
    top_divider: Retained<PaletteDivider>,
    scroll: Retained<NSScrollView>,
    document: Retained<Canvas>,
    empty_label: Retained<NSTextField>,
    bottom_divider: Retained<PaletteDivider>,
    footer_hint: Retained<NSTextField>,
    footer_count: Retained<NSTextField>,
    _delegate: Retained<PaletteDelegate>,
    open: bool,
    items: Vec<CommandItem>,
    filtered: Vec<usize>,
    rows: Vec<Retained<PaletteRow>>,
    selected: usize,
    window_size: RefCell<NSSize>,
    mtm: MainThreadMarker,
}

impl CommandPalette {
    pub fn new(mtm: MainThreadMarker) -> Self {
        let delegate = PaletteDelegate::new(mtm);
        let scrim = PaletteScrim::new(mtm);
        let card = NeonSurface::new(NeonStyle::PaletteCard, 16.0, mtm);
        card.set_focused(true);
        description(&card, "Command Palette");
        scrim.addSubview(&card);

        let search_icon = NSImageView::new(mtm);
        search_icon.setImageScaling(NSImageScaling::ScaleProportionallyDown);
        if let Some(base) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string("magnifyingglass"),
            Some(&string("Search commands")),
        ) {
            let config = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                14.0,
                unsafe { NSFontWeightMedium },
                NSImageSymbolScale::Medium,
            );
            let configured = base.imageWithSymbolConfiguration(&config).unwrap_or(base);
            search_icon.setImage(Some(&configured));
        }
        search_icon.setContentTintColor(Some(&link_color()));
        card.addSubview(&search_icon);

        let search = NSTextField::new(mtm);
        search.setEditable(true);
        search.setSelectable(true);
        search.setBezeled(false);
        search.setBordered(false);
        search.setDrawsBackground(false);
        search.setFocusRingType(NSFocusRingType::None);
        search.setFont(Some(&NSFont::systemFontOfSize(14.0)));
        search.setPlaceholderString(Some(&string("Type a command or search…")));
        description(&search, "Filter commands");
        unsafe {
            search.setDelegate(Some(ProtocolObject::from_ref(&*delegate)));
        }
        card.addSubview(&search);

        let esc_cap = PaletteKeycap::new(mtm);
        card.addSubview(&esc_cap);
        let esc_hint = label("esc", 10.5, false, mtm);
        esc_hint.setAlignment(NSTextAlignment::Center);
        esc_hint.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tabular_digits(&esc_hint, 10.5);
        card.addSubview(&esc_hint);

        let top_divider = PaletteDivider::new(mtm);
        card.addSubview(&top_divider);

        let scroll = NSScrollView::new(mtm);
        scroll.setDrawsBackground(false);
        scroll.contentView().setDrawsBackground(false);
        scroll.setHasVerticalScroller(true);
        scroll.setAutohidesScrollers(true);
        scroll.setBorderType(NSBorderType::NoBorder);
        description(&scroll, "Command results");
        let document = Canvas::new(rect(0.0, 0.0, 320.0, 1.0), mtm);
        scroll.setDocumentView(Some(&document));
        card.addSubview(&scroll);

        let empty_label = label("No matching commands", 13.0, false, mtm);
        empty_label.setAlignment(NSTextAlignment::Center);
        empty_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        empty_label.setHidden(true);
        card.addSubview(&empty_label);

        let bottom_divider = PaletteDivider::new(mtm);
        card.addSubview(&bottom_divider);

        let footer_hint = label("↑↓ Navigate  ·  ↵ Run  ·  esc Close", 11.0, false, mtm);
        footer_hint.setTextColor(Some(&NSColor::secondaryLabelColor()));
        card.addSubview(&footer_hint);

        let footer_count = label("", 11.0, false, mtm);
        footer_count.setAlignment(NSTextAlignment::Right);
        footer_count.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tabular_digits(&footer_count, 11.0);
        card.addSubview(&footer_count);

        Self {
            scrim,
            card,
            search_icon,
            search,
            esc_cap,
            esc_hint,
            top_divider,
            scroll,
            document,
            empty_label,
            bottom_divider,
            footer_hint,
            footer_count,
            _delegate: delegate,
            open: false,
            items: Vec::new(),
            filtered: Vec::new(),
            rows: Vec::new(),
            selected: 0,
            window_size: RefCell::new(NSSize::new(crate::WIDTH, 580.0)),
            mtm,
        }
    }

    pub fn is_open(&self) -> bool {
        self.open
    }

    pub fn view(&self) -> &NSView {
        &self.scrim
    }

    #[cfg(debug_assertions)]
    pub fn card_frame(&self) -> NSRect {
        self.card.frame()
    }

    #[cfg(debug_assertions)]
    pub fn filtered_titles(&self) -> Vec<String> {
        self.filtered
            .iter()
            .filter_map(|&idx| self.items.get(idx).map(|item| item.title.clone()))
            .collect()
    }

    pub fn open(&mut self, ctx: &CommandContext, window_w: f64, window_h: f64, animate: bool) {
        self.items = build_commands(ctx);
        self.search.setStringValue(&string(""));
        self.selected = 0;
        self.open = true;
        *self.window_size.borrow_mut() = NSSize::new(window_w, window_h);
        self.rebuild_results("");
        self.layout(window_w, window_h);
        self.scrim.setHidden(false);
        let can_animate = animate
            && !reduce_motion()
            && self.scrim.window().is_some_and(|w| w.isVisible());
        if can_animate {
            self.scrim.setAlphaValue(0.0);
            let target_origin = self.card.frame().origin;
            self.card
                .setFrameOrigin(NSPoint::new(target_origin.x, target_origin.y + 8.0));
            let scrim = self.scrim.clone();
            let card = self.card.clone();
            NSAnimationContext::runAnimationGroup(&RcBlock::new(
                move |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
                    context.as_ref().setDuration(crate::theme::FAST_SECONDS);
                    let s_anim: Retained<AnyObject> = msg_send![&*scrim, animator];
                    let c_anim: Retained<AnyObject> = msg_send![&*card, animator];
                    let _: () = msg_send![&*s_anim, setAlphaValue: 1.0_f64];
                    let _: () = msg_send![&*c_anim, setFrameOrigin: target_origin];
                },
            ));
        } else {
            self.scrim.setAlphaValue(1.0);
        }
        if let Some(window) = self.scrim.window() {
            window.makeFirstResponder(Some(&self.search));
            if let Some(editor) = self.search.currentEditor()
                && let Ok(text_view) = editor.downcast::<NSTextView>()
            {
                text_view.setInsertionPointColor(Some(&link_color()));
            }
        }
    }

    pub fn close(&mut self, animate: bool) {
        if !self.open {
            return;
        }
        self.open = false;
        let can_animate = animate
            && !reduce_motion()
            && self.scrim.window().is_some_and(|w| w.isVisible());
        if can_animate {
            let scrim = self.scrim.clone();
            NSAnimationContext::runAnimationGroup_completionHandler(
                &RcBlock::new(move |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
                    context.as_ref().setDuration(crate::theme::FAST_SECONDS);
                    let s_anim: Retained<AnyObject> = msg_send![&*scrim, animator];
                    let _: () = msg_send![&*s_anim, setAlphaValue: 0.0_f64];
                }),
                Some(&RcBlock::new(move || {
                    crate::with_app(|app| {
                        if !app.palette.is_open() {
                            app.palette.scrim.setHidden(true);
                        }
                    });
                })),
            );
        } else {
            self.scrim.setAlphaValue(0.0);
            self.scrim.setHidden(true);
        }
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub fn set_query(&mut self, query: &str) {
        self.search.setStringValue(&string(query));
        self.on_query_changed();
    }

    pub fn on_query_changed(&mut self) {
        if !self.open {
            return;
        }
        let query = self
            .search
            .currentEditor()
            .map_or_else(|| self.search.stringValue(), |editor| editor.string())
            .to_string();
        self.selected = 0;
        self.rebuild_results(&query);
        let size = *self.window_size.borrow();
        self.layout(size.width, size.height);
    }

    pub fn move_selection(&mut self, delta: isize) {
        if !self.open || self.rows.is_empty() {
            return;
        }
        let count = self.rows.len() as isize;
        let prev = self.selected;
        let next = (prev as isize + delta).rem_euclid(count) as usize;
        if next != prev {
            self.selected = next;
            self.rows[prev].set_selected(false);
            self.rows[next].set_selected(true);
            let frame = self.rows[next].frame();
            self.document.scrollRectToVisible(rect(
                frame.origin.x,
                (frame.origin.y - 6.0).max(0.0),
                frame.size.width,
                frame.size.height + 12.0,
            ));
        }
    }

    pub fn hover_index(&mut self, index: usize) {
        if !self.open || index >= self.rows.len() || index == self.selected {
            return;
        }
        let prev = self.selected;
        self.selected = index;
        if let Some(old) = self.rows.get(prev) {
            old.set_selected(false);
        }
        self.rows[index].set_selected(true);
    }

    pub fn selected_tag(&self) -> Option<isize> {
        let &item_idx = self.filtered.get(self.selected)?;
        let item = self.items.get(item_idx)?;
        item.enabled.then_some(item.tag)
    }

    pub fn layout(&mut self, window_w: f64, window_h: f64) {
        *self.window_size.borrow_mut() = NSSize::new(window_w, window_h);
        self.scrim.setFrame(rect(0.0, 0.0, window_w, window_h));
        if !self.open {
            return;
        }
        let card_w = (window_w - 32.0)
            .clamp(320.0, 468.0)
            .min((window_w - 20.0).max(220.0));
        let doc_h = self.document.frame().size.height.max(52.0);
        let max_card_h = (window_h - 40.0).clamp(168.0, 418.0);
        let list_h = (max_card_h - HEADER_HEIGHT - FOOTER_HEIGHT - 2.0).max(52.0);
        let actual_list_h = doc_h.min(list_h);
        let card_h = (HEADER_HEIGHT + 1.0 + actual_list_h + 1.0 + FOOTER_HEIGHT).min(max_card_h);
        let card_x = ((window_w - card_w) / 2.0).floor().max(10.0);
        let card_y = ((window_h - card_h) * 0.30).floor().clamp(24.0, 80.0);
        let card_frame = rect(card_x, card_y, card_w, card_h);
        self.card.setFrame(card_frame);
        self.scrim.set_card_rect(card_frame);

        self.search_icon.setFrame(rect(16.0, 15.0, 16.0, 16.0));
        self.esc_cap.setFrame(rect(card_w - 44.0, 13.0, 30.0, 20.0));
        self.esc_hint.setFrame(rect(card_w - 44.0, 15.5, 30.0, 15.0));
        self.search
            .setFrame(rect(40.0, 12.0, (card_w - 94.0).max(80.0), 22.0));
        self.top_divider
            .setFrame(rect(0.0, HEADER_HEIGHT, card_w, 1.0));

        let visible_list_h = (card_h - HEADER_HEIGHT - FOOTER_HEIGHT - 2.0).max(40.0);
        let scroll_frame = rect(0.0, HEADER_HEIGHT + 1.0, card_w, visible_list_h);
        self.scroll.setFrame(scroll_frame);
        let row_w = (self.scroll.contentSize().width - 2.0 * ROW_INSET_X).max(120.0);
        for row in &self.rows {
            let f = row.frame();
            row.setFrame(rect(ROW_INSET_X, f.origin.y, row_w, ROW_HEIGHT));
            row.layout_parts(row_w);
        }
        self.document.setFrameSize(NSSize::new(
            self.scroll.contentSize().width.max(card_w),
            self.document.frame().size.height.max(visible_list_h),
        ));
        self.empty_label.setFrame(rect(
            16.0,
            HEADER_HEIGHT + 1.0 + (visible_list_h - 20.0) / 2.0,
            card_w - 32.0,
            20.0,
        ));

        let footer_y = card_h - FOOTER_HEIGHT;
        self.bottom_divider
            .setFrame(rect(0.0, footer_y - 1.0, card_w, 1.0));
        let count_w = (self.footer_count.fittingSize().width.ceil() + 8.0).min(110.0);
        self.footer_count
            .setFrame(rect(card_w - 14.0 - count_w, footer_y + 6.0, count_w, 16.0));
        self.footer_hint.setFrame(rect(
            14.0,
            footer_y + 6.0,
            (card_w - 28.0 - count_w - 8.0).max(60.0),
            16.0,
        ));
    }

    fn rebuild_results(&mut self, query: &str) {
        for child in self.document.subviews().iter() {
            child.removeFromSuperview();
        }
        self.rows.clear();
        self.filtered = filter_commands(&self.items, query);
        if self.selected >= self.filtered.len() {
            self.selected = 0;
        }
        let doc_w = self.scroll.contentSize().width.max(320.0);
        let row_w = (doc_w - 2.0 * ROW_INSET_X).max(160.0);
        let show_groups = query.trim().is_empty();
        let mut y = LIST_PAD_Y;
        let mut last_group: Option<&str> = None;

        for (filtered_idx, &item_idx) in self.filtered.iter().enumerate() {
            let item = &self.items[item_idx];
            if show_groups && last_group != Some(item.group) {
                if last_group.is_some() {
                    y += 4.0;
                }
                let heading = label(&item.group.to_uppercase(), 10.5, true, self.mtm);
                heading.setTextColor(Some(&dynamic_color(
                    mix_rgb(crate::theme::INK, crate::theme::PAPER, 0.44),
                    mix_rgb(crate::theme::PAPER, crate::theme::INK, 0.44),
                    1.0,
                )));
                heading.setFrame(rect(16.0, y + 4.0, row_w - 12.0, 15.0));
                self.document.addSubview(&heading);
                y += GROUP_HEIGHT;
                last_group = Some(item.group);
            }
            let row = PaletteRow::new(
                filtered_idx,
                item,
                filtered_idx == self.selected,
                row_w,
                y,
                self.mtm,
            );
            self.document.addSubview(&row);
            self.rows.push(row);
            y += ROW_HEIGHT + 2.0;
        }

        let empty = self.filtered.is_empty();
        self.empty_label.setHidden(!empty);
        let doc_h = if empty { 64.0 } else { y + LIST_PAD_Y };
        self.document.setFrame(rect(0.0, 0.0, doc_w, doc_h));
        let clip = self.scroll.contentView();
        clip.scrollToPoint(NSPoint::new(0.0, 0.0));
        self.scroll.reflectScrolledClipView(&clip);

        let count_text = if query.trim().is_empty() {
            format!("{} commands", self.filtered.len())
        } else if self.filtered.len() == 1 {
            "1 match".into()
        } else {
            format!("{} matches", self.filtered.len())
        };
        self.footer_count.setStringValue(&string(&count_text));
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn command_catalog_includes_core_actions_and_fuzzy_matches_cleanly() {
        let ctx = CommandContext {
            voice_active: false,
            model3d_mode: false,
            model3d_available: true,
            memory_only: false,
            active_tab: 0,
            appearance_mode: 0,
        };
        let items = build_commands(&ctx);
        assert!(items.len() >= 15);
        assert_eq!(filter_commands(&items, "").len(), items.len());

        let dark_hits = filter_commands(&items, "dark");
        assert_eq!(dark_hits.len(), 1);
        assert_eq!(items[dark_hits[0]].title, "Theme: Dark");

        let edge_hits = filter_commands(&items, "edge");
        assert!(!edge_hits.is_empty());
        assert_eq!(items[edge_hits[0]].title, "Open EdgeEver Workspace");

        let fuzzy_hits = filter_commands(&items, "mod ben");
        assert!(!fuzzy_hits.is_empty());
        assert_eq!(items[fuzzy_hits[0]].title, "Models & Benchmarks…");

        let voice_hits = filter_commands(&items, "voice");
        assert_eq!(items[voice_hits[0]].title, "Start Voice");

        let active_voice_items = build_commands(&CommandContext {
            voice_active: true,
            ..ctx
        });
        let stop_hits = filter_commands(&active_voice_items, "voice");
        assert_eq!(active_voice_items[stop_hits[0]].title, "Stop Voice");

        assert!(filter_commands(&items, "zzzz-no-such-command").is_empty());
    }
}
