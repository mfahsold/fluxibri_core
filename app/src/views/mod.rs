//! Native macOS AppKit UI kit for `Fluxibri.app` (Minimalist Studio Glossy design standard).
//!
//! Cohesive submodules:
//! - [`theme_paint`]: Single-source token colors, gradients, glossy primitives, and motion helpers
//! - [`surface`]: `NeonSurface`, `SurfaceHitButton`, micro-gauges, and accent tones
//! - [`chrome`]: Window chrome, emblems, root `Canvas`, scroll containers, and `DropzoneOverlay`
//! - [`tab_bar`]: Floating Studio Glossy `NeonTabBar`
//! - [`controls`]: `NeonButton`, `ControlRow`, and expandable `Notice` banner
//! - [`typography`]: Labels, tabular numerals, Markdown `NSAttributedString`, and TextKit measurement
//! - [`welcome`]: `AskWelcomeView`, `StarterCardButton`, and `ListRowButton`
//! - [`telemetry`]: Pure Voice pipeline renderer, `TurnBudgetState`, cluster & tool stage formatters
//! - [`activity`]: Live request progress `ActivityCard`
//! - [`attachments`]: Private attachment staging and bounded ImageIO thumbnail decoding
//! - [`chat`]: Conversation `Timeline`, chat bubbles, OpenUI/citation/map embedding, and inline actions

mod activity;
mod attachments;
mod chat;
mod chrome;
mod controls;
mod surface;
mod tab_bar;
mod telemetry;
mod theme_paint;
mod typography;
mod welcome;

use objc2::msg_send;
use objc2::rc::Retained;
use objc2_app_kit::{NSPasteboard, NSPasteboardTypeFileURL, NSView};
use objc2_foundation::{NSPoint, NSRect, NSSize, NSString, NSURL};
use std::path::PathBuf;

pub const WIDTH: f64 = 580.0;
pub const MIN_WIDTH: f64 = 456.0;
pub const MIN_HEIGHT: f64 = 320.0;
pub const MAX_CONTENT_WIDTH: f64 = 820.0;
pub const TITLEBAR_INSET: f64 = 30.0;
pub const INSET: f64 = 16.0;
pub const CONTENT: f64 = WIDTH - 2.0 * INSET;
pub const GAP: f64 = 8.0;
pub const CONTROL_HEIGHT: f64 = 28.0;
pub const ACTIVITY_CARD_HEIGHT: f64 = 54.0;
const INLINE_X: f64 = 4.0;
// Leave space for a legacy scrollbar and an outside margin.
pub(crate) const INLINE_WIDTH: f64 = CONTENT - 24.0;

pub fn inline_width_for(content_width: f64) -> f64 {
    (content_width - 24.0).max(160.0)
}

/// Adaptive outer margin: 16 pt at 456 pt min width, expanding smoothly to 20 pt at >= 540 pt.
pub fn adaptive_inset(window_width: f64) -> f64 {
    let t = ((window_width - MIN_WIDTH) / (540.0 - MIN_WIDTH)).clamp(0.0, 1.0);
    (16.0 + 4.0 * t).round()
}

/// Responsive centered column `(left_x, content_width)` capped at `MAX_CONTENT_WIDTH`.
pub fn column_frame(window_width: f64) -> (f64, f64) {
    let inset = adaptive_inset(window_width);
    let available = (window_width - 2.0 * inset).max(180.0);
    let content = available.min(MAX_CONTENT_WIDTH);
    let left = ((window_width - content) / 2.0).floor().max(inset);
    (left, content)
}

pub fn string(text: &str) -> Retained<NSString> {
    NSString::from_str(text)
}

pub fn rect(x: f64, y: f64, w: f64, h: f64) -> NSRect {
    NSRect::new(NSPoint::new(x, y), NSSize::new(w, h))
}

pub fn dropped_path(board: &NSPasteboard) -> Option<PathBuf> {
    let items = board.pasteboardItems()?;
    if items.count() != 1 {
        return None;
    }
    let raw = items
        .objectAtIndex(0)
        .stringForType(unsafe { NSPasteboardTypeFileURL })?;
    let url = NSURL::URLWithString(&raw)?;
    if !url.isFileURL() {
        return None;
    }
    Some(PathBuf::from(url.path()?.to_string()))
}

pub fn description(field: &NSView, title: &str) {
    // All accessibility labels are owned by the native view and follow its lifetime.
    unsafe {
        let _: () = msg_send![field, setAccessibilityLabel: &*string(title)];
    }
}

pub use activity::ActivityCard;
pub use attachments::{Attachment, thumbnail, thumbnail_data};
pub use chat::Timeline;
#[allow(unused_imports)]
pub(crate) use chat::TIMELINE_TOP_PAD;

pub use chrome::{Canvas, load_app_icon, menu_bar_icon, show_window, workspace_window};
#[allow(unused_imports)]
pub use chrome::CanvasState;
#[allow(unused_imports)]
pub(crate) use chrome::{
    DropzoneOverlay, DropzoneOverlayState, NeonCanvas, flipped_scroll_canvas, scroll_text_view,
    style_neon_window, window_origin,
};

pub use controls::{
    ControlRow, Notice, button, button_width, clear_neon_bezel, set_primary_title, symbol,
    trailing_button,
};
#[allow(unused_imports)]
pub(crate) use controls::{NeonButtonState, set_ghost_button};

#[allow(unused_imports)]
pub(crate) use surface::{
    CardAccent, MeterTone, NeonStyle, NeonSurface, NeonSurfaceState, SurfaceHitButton,
    SurfaceHitState,
};

#[allow(unused_imports)]
pub(crate) use tab_bar::{NeonTabBar, NeonTabBarState};

pub use telemetry::{format_cluster_compact, format_cluster_short, tool_stage_label};
#[allow(unused_imports)]
pub(crate) use telemetry::TurnBudgetState;

pub use theme_paint::{neon_cyan, neon_pink, themed};
#[allow(unused_imports)]
pub use theme_paint::{pulse, spectrum};
#[allow(unused_imports)]
pub(crate) use theme_paint::{
    SpectrumMeter, attach_hover_tracking, draw_3d_spectrum_bar, draw_gloss_lacquer,
    draw_gradient_ring, draw_neon_backdrop, dynamic_color, dynamic_color_alpha, fade_and_slide,
    glide_alpha, gradient, increase_contrast, is_dark, link_color, mix_rgb, pearlescent_gradient,
    reduce_motion, reduce_transparency, spectrum_gradient, status_error_color, status_ok_color,
};

pub use typography::{label, tabular_digits, wrapping_height};
#[allow(unused_imports)]
pub(crate) use typography::{
    add_attribute, bubble_text_view, measure_text_view_height, set_bubble_text, wrapping_text,
};

#[allow(unused_imports)]
pub(crate) use welcome::{
    AskWelcomeView, ListRowButton, ListRowState, StarterCardButton, StarterCardState,
};
