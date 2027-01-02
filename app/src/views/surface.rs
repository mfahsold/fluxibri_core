//! Glossy glass card surfaces (`NeonSurface`), surface hit targets, micro-gauges, and accent tones.

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, Message, define_class, msg_send, sel};
use objc2_app_kit::*;
use objc2_foundation::NSRect;
use std::cell::RefCell;

use super::theme_paint::{
    PURE_WHITE, attach_hover_tracking, clear_shadow, draw_gloss_lacquer, draw_gradient_ring,
    dynamic_color, gradient, increase_contrast, inset_rect, is_dark, link_color, mix_rgb,
    pearlescent_gradient, reduce_motion, reduce_transparency, set_shadow, status_error_color,
    status_ok_color, themed,
};
use super::{description, rect, string};

/// Visual preset for minimalist 3D glossy `NeonSurface` cards.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum NeonStyle {
    /// Calm glacier-indigo studio glass for user chat bubbles.
    UserBubble,
    /// Sleek porcelain (Light) / smoked obsidian (Dark) glossy glass card with neutral rim.
    AssistantBubble,
    /// Refined iridescent studio glaze rotating gently with `phase` (active live tasks & voice).
    Rainbow,
    /// Calm emerald-teal glass glaze (solar ready / healthy active banner).
    Solar,
    /// Warm champagne-amber glass glaze (waiting / memory caution banner).
    Waiting,
    /// Refined coral-rose glass glaze (refusal / offline / error banner).
    Refusal,
    /// Neutral monochrome porcelain / smoked obsidian glass pill (composer, dropdowns, active chrome).
    Chrome,
    /// Whisper-light frosted glass strip for secondary idle chrome (e.g. slim idle voice bar).
    QuietStrip,
    /// Sleek cool-tinted glass pill (`12 pt` radius) for feedback notices.
    NoticePill,
    /// Opaque elevated studio-glass modal card (Command Palette) preventing background bleed-through.
    PaletteCard,
    /// Sculpted floating 3D active tab pill with bright lacquer dome and subtle accent edge.
    TabPill,
}

/// Semantic gradient tone for the `2.5 pt` bottom-edge telemetry micro-gauge.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum MeterTone {
    Solar,
    Waiting,
    Dev,
    Budget,
    BudgetWarn,
    BudgetHigh,
    Refusal,
}

/// Accent tone for Studio Glossy starter cards and status pills.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum CardAccent {
    Solar,
    Accent,
    Info,
    Waiting,
    Refusal,
}

pub(super) fn card_accent_rgb(accent: CardAccent, dark: bool) -> crate::theme::Rgb {
    use crate::theme::*;
    match (accent, dark) {
        (CardAccent::Solar, _) => LIME,
        (CardAccent::Accent, false) => VIOLET,
        (CardAccent::Accent, true) => mix_rgb(CYAN, VIOLET, 0.48),
        (CardAccent::Info, _) => CYAN,
        (CardAccent::Waiting, false) => mix_rgb(YELLOW, ORANGE, 0.35),
        (CardAccent::Waiting, true) => YELLOW,
        (CardAccent::Refusal, _) => PINK,
    }
}

pub(super) fn card_accent_fg(accent: CardAccent) -> Retained<NSColor> {
    use crate::theme::*;
    match accent {
        CardAccent::Solar => status_ok_color(),
        CardAccent::Accent => link_color(),
        CardAccent::Refusal => status_error_color(),
        CardAccent::Info => {
            dynamic_color(mix_rgb(CYAN, INK, 0.42), mix_rgb(CYAN, PAPER, 0.28), 1.0)
        }
        CardAccent::Waiting => {
            dynamic_color(mix_rgb(ORANGE, INK, 0.44), mix_rgb(YELLOW, PAPER, 0.30), 1.0)
        }
    }
}

/// Shared setup for borderless custom-drawn action buttons (`SurfaceHitButton`, `StarterCardButton`,
/// `ListRowButton`).
pub(super) fn configure_custom_action_button(
    btn: &NSButton,
    tag: isize,
    target: &AnyObject,
    a11y: &str,
    tooltip: Option<&str>,
) {
    btn.setBordered(false);
    btn.setTitle(&string(""));
    btn.setTag(tag);
    description(btn, a11y);
    if let Some(tip) = tooltip {
        btn.setToolTip(Some(&string(tip)));
    }
    attach_hover_tracking(btn);
    unsafe {
        btn.setTarget(Some(target));
        btn.setAction(Some(sel!(action:)));
    }
}

pub(crate) struct NeonSurfaceState {
    style: NeonStyle,
    radius: f64,
    phase: f64,
    glow: f64,
    focused: bool,
    hovered: bool,
    border_width: f64,
    meter: Option<(f64, MeterTone)>,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<NeonSurfaceState>]
    pub(crate) struct NeonSurface;

    impl NeonSurface {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let state = self.ivars().borrow();
            draw_neon_surface(self, &state);
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            if reduce_motion() {
                return;
            }
            {
                let mut state = self.ivars().borrow_mut();
                state.hovered = true;
                sync_surface_shadow(self, &state);
            }
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            let changed = {
                let mut state = self.ivars().borrow_mut();
                if state.hovered {
                    state.hovered = false;
                    sync_surface_shadow(self, &state);
                    true
                } else {
                    false
                }
            };
            if changed {
                self.setNeedsDisplay(true);
            }
        }

        #[unsafe(method(viewDidMoveToWindow))]
        fn moved_to_window(&self) {
            let state = self.ivars().borrow();
            sync_surface_shadow(self, &state);
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            {
                let state = self.ivars().borrow();
                sync_surface_shadow(self, &state);
            }
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }
    }
);

impl NeonSurface {
    pub(crate) fn new(style: NeonStyle, radius: f64, mtm: MainThreadMarker) -> Retained<Self> {
        let state = RefCell::new(NeonSurfaceState {
            style,
            radius,
            phase: 0.0,
            glow: 0.55,
            focused: false,
            hovered: false,
            border_width: 1.0,
            meter: None,
        });
        let view: Retained<Self> =
            unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO] };
        view.setWantsLayer(true);
        {
            let state = view.ivars().borrow();
            sync_surface_shadow(&view, &state);
        }
        view
    }

    pub(crate) fn set_style(&self, style: NeonStyle) {
        let changed = {
            let mut state = self.ivars().borrow_mut();
            if state.style != style {
                state.style = style;
                sync_surface_shadow(self, &state);
                true
            } else {
                false
            }
        };
        if changed {
            self.setNeedsDisplay(true);
        }
    }

    pub(crate) fn set_phase(&self, phase: f64) {
        let mut state = self.ivars().borrow_mut();
        state.phase = phase.rem_euclid(1.0);
        drop(state);
        self.setNeedsDisplay(true);
    }

    pub(crate) fn set_glow(&self, glow: f64) {
        let mut state = self.ivars().borrow_mut();
        state.glow = glow.clamp(0.0, 1.0);
        drop(state);
        self.setNeedsDisplay(true);
    }

    pub(crate) fn set_focused(&self, focused: bool) {
        let changed = {
            let mut state = self.ivars().borrow_mut();
            if state.focused != focused {
                state.focused = focused;
                sync_surface_shadow(self, &state);
                true
            } else {
                false
            }
        };
        if changed {
            self.setNeedsDisplay(true);
        }
    }

    #[allow(dead_code)]
    pub(crate) fn set_border_width(&self, width: f64) {
        let mut state = self.ivars().borrow_mut();
        state.border_width = width.max(0.5);
        drop(state);
        self.setNeedsDisplay(true);
    }

    /// Optional 0.0..=1.0 `2.5 pt` semantic telemetry micro-gauge along the bottom inner edge.
    pub(crate) fn set_micro_gauge(&self, gauge: Option<(f64, MeterTone)>) {
        let gauge = gauge
            .map(|(v, tone)| (v.clamp(0.0, 1.0), tone))
            .filter(|(v, _)| *v > 0.0);
        let mut state = self.ivars().borrow_mut();
        if state.meter != gauge {
            state.meter = gauge;
            drop(state);
            self.setNeedsDisplay(true);
        }
    }

    #[allow(dead_code)]
    pub(crate) fn set_meter(&self, share: Option<f64>) {
        self.set_micro_gauge(share.map(|v| (v, MeterTone::Solar)));
    }

    pub(crate) fn enable_hover(&self) {
        attach_hover_tracking(self);
    }

    pub(crate) fn set_hovered(&self, hovered: bool) {
        if hovered && reduce_motion() {
            return;
        }
        let changed = {
            let mut state = self.ivars().borrow_mut();
            if state.hovered != hovered {
                state.hovered = hovered;
                sync_surface_shadow(self, &state);
                true
            } else {
                false
            }
        };
        if changed {
            self.setNeedsDisplay(true);
        }
    }
}

pub(crate) struct SurfaceHitState {
    surface: Retained<NeonSurface>,
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = SurfaceHitState]
    pub(crate) struct SurfaceHitButton;

    impl SurfaceHitButton {
        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {}

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            if self.isEnabled() {
                self.ivars().surface.set_hovered(true);
            }
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            self.ivars().surface.set_hovered(false);
        }
    }
);

impl SurfaceHitButton {
    pub(crate) fn new(
        surface: &NeonSurface,
        tag: isize,
        target: &AnyObject,
        a11y: &str,
        mtm: MainThreadMarker,
    ) -> Retained<Self> {
        let state = SurfaceHitState {
            surface: surface.retain(),
        };
        let btn: Retained<Self> = unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO]
        };
        configure_custom_action_button(&btn, tag, target, a11y, None);
        btn
    }
}

fn sync_surface_shadow(view: &NSView, state: &NeonSurfaceState) {
    use crate::theme::*;
    if reduce_transparency() || increase_contrast() || state.style == NeonStyle::QuietStrip {
        clear_shadow(view);
        return;
    }
    let dark = is_dark(view);
    let lifted = (state.hovered || state.focused) && !reduce_motion();
    match state.style {
        NeonStyle::TabPill | NeonStyle::NoticePill => {
            let color = themed(
                INK,
                if dark {
                    if state.style == NeonStyle::TabPill { 0.68 } else { 0.44 }
                } else if state.style == NeonStyle::TabPill {
                    0.11
                } else {
                    0.065
                },
            );
            set_shadow(view, -1.5, if lifted { 7.5 } else { 5.0 }, &color);
        }
        _ => {
            let color = if state.focused {
                themed(if dark { CYAN } else { VIOLET }, if dark { 0.28 } else { 0.18 })
            } else if dark {
                themed(INK, if lifted { 0.66 } else { 0.50 })
            } else {
                themed(INK, if lifted { 0.12 } else { 0.07 })
            };
            set_shadow(
                view,
                if lifted { -3.5 } else { -2.5 },
                if lifted { 12.0 } else { 8.0 },
                &color,
            );
        }
    }
}

fn draw_neon_surface(view: &NSView, state: &NeonSurfaceState) {
    use crate::theme::*;
    let bounds = view.bounds();
    if bounds.size.width <= 2.0 || bounds.size.height <= 2.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();

    let dark = is_dark(view);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let slate_light = mix_rgb(INK, PAPER, 0.52);
    let glacier = mix_rgb(VIOLET, CYAN, 0.40);
    let r = state
        .radius
        .min(bounds.size.width / 2.0)
        .min(bounds.size.height / 2.0);
    let bw = if contrast {
        1.8
    } else if state.focused {
        1.75
    } else if matches!(state.style, NeonStyle::TabPill | NeonStyle::Rainbow) {
        1.2
    } else {
        state.border_width
    };
    let card_rect = inset_rect(bounds, 0.5, 0.5);
    let card_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);

    // 1. Sleek porcelain (Light) / smoked obsidian (Dark) glass base + calm semantic tint.
    NSGraphicsContext::saveGraphicsState_class();
    card_path.addClip();
    let base_rgb = if dark {
        match state.style {
            NeonStyle::TabPill => mix_rgb(INK_2, PURE_WHITE, 0.095),
            NeonStyle::UserBubble => mix_rgb(INK_2, glacier, 0.18),
            NeonStyle::AssistantBubble => mix_rgb(INK_2, PAPER, 0.052),
            NeonStyle::PaletteCard => mix_rgb(INK_2, PAPER, 0.042),
            NeonStyle::QuietStrip => mix_rgb(INK, INK_2, 0.72),
            NeonStyle::NoticePill => mix_rgb(INK_2, glacier, 0.09),
            _ => mix_rgb(INK_2, PAPER, 0.036),
        }
    } else {
        match state.style {
            NeonStyle::TabPill => PURE_WHITE,
            NeonStyle::UserBubble => mix_rgb(PAPER, PURE_WHITE, 0.88),
            NeonStyle::AssistantBubble => mix_rgb(PAPER, PURE_WHITE, 0.94),
            NeonStyle::PaletteCard => mix_rgb(PAPER, PURE_WHITE, 0.98),
            NeonStyle::QuietStrip => mix_rgb(PAPER, PURE_WHITE, 0.56),
            NeonStyle::NoticePill => mix_rgb(PAPER, glacier, 0.048),
            _ => mix_rgb(PAPER, PURE_WHITE, 0.90),
        }
    };
    let base_alpha = if flat {
        0.995
    } else if dark {
        match state.style {
            NeonStyle::PaletteCard => 0.995,
            NeonStyle::TabPill => 0.98,
            NeonStyle::QuietStrip => 0.76,
            NeonStyle::AssistantBubble | NeonStyle::UserBubble => 0.95,
            _ => 0.93,
        }
    } else {
        match state.style {
            NeonStyle::PaletteCard => 0.995,
            NeonStyle::TabPill => 0.99,
            NeonStyle::QuietStrip => 0.78,
            NeonStyle::AssistantBubble => 0.98,
            _ => 0.96,
        }
    };
    themed(base_rgb, base_alpha).setFill();
    card_path.fill();

    if !flat {
        let boost = if state.hovered { 0.025 } else { 0.0 } + if state.focused { 0.03 } else { 0.0 };
        let p = state.phase;
        let tint: Option<(Vec<(Rgb, f64)>, f64)> = match (state.style, dark) {
            (NeonStyle::UserBubble, true) => {
                Some((vec![(VIOLET, 0.13 + boost), (CYAN, 0.075 + boost)], 90.0))
            }
            (NeonStyle::UserBubble, false) => {
                Some((vec![(glacier, 0.088 + boost), (CYAN, 0.04 + boost)], 90.0))
            }
            // Resting porcelain / smoked obsidian glass cards stay pure & calm without loud washes.
            (NeonStyle::AssistantBubble | NeonStyle::Chrome | NeonStyle::PaletteCard, true) => {
                if boost > 0.0 && state.style != NeonStyle::PaletteCard {
                    Some((
                        vec![(mix_rgb(CYAN, VIOLET, 0.5), boost * 1.15), (PURE_WHITE, 0.0)],
                        90.0,
                    ))
                } else {
                    None
                }
            }
            (NeonStyle::AssistantBubble | NeonStyle::Chrome | NeonStyle::PaletteCard, false) => {
                if state.focused && state.style != NeonStyle::PaletteCard {
                    Some((vec![(glacier, 0.035), (PURE_WHITE, 0.0)], 90.0))
                } else {
                    None
                }
            }
            (NeonStyle::QuietStrip, _) => None,
            (NeonStyle::NoticePill, true) => Some((vec![(CYAN, 0.065), (VIOLET, 0.075)], 12.0)),
            (NeonStyle::NoticePill, false) => Some((vec![(VIOLET, 0.042), (CYAN, 0.028)], 12.0)),
            (NeonStyle::TabPill, true) => {
                Some((vec![(CYAN, 0.08 + boost), (VIOLET, 0.09 + boost)], 16.0))
            }
            (NeonStyle::TabPill, false) => {
                Some((vec![(glacier, 0.035 + boost), (PURE_WHITE, 0.0)], 90.0))
            }
            (NeonStyle::Rainbow, true) => Some((
                vec![
                    (CYAN, 0.09 + 0.03 * state.glow + boost),
                    (VIOLET, 0.10 + 0.03 * state.glow),
                    (PINK, 0.065 + 0.02 * state.glow),
                ],
                20.0 + p * 360.0,
            )),
            (NeonStyle::Rainbow, false) => Some((
                vec![
                    (CYAN, 0.05 + 0.02 * state.glow + boost),
                    (VIOLET, 0.055 + 0.02 * state.glow),
                    (PINK, 0.038 + 0.015 * state.glow),
                ],
                20.0 + p * 360.0,
            )),
            (NeonStyle::Solar, true) => Some((vec![(LIME, 0.12 + boost), (CYAN, 0.065)], 12.0)),
            (NeonStyle::Solar, false) => Some((
                vec![(LIME, 0.07 + boost), (CYAN, 0.032), (PURE_WHITE, 0.0)],
                12.0,
            )),
            (NeonStyle::Waiting, true) => {
                Some((vec![(YELLOW, 0.12 + boost), (ORANGE, 0.075)], 14.0))
            }
            (NeonStyle::Waiting, false) => Some((
                vec![(YELLOW, 0.08 + boost), (ORANGE, 0.038), (PURE_WHITE, 0.0)],
                14.0,
            )),
            (NeonStyle::Refusal, true) => Some((vec![(PINK, 0.13 + boost), (VIOLET, 0.055)], 14.0)),
            (NeonStyle::Refusal, false) => Some((
                vec![(PINK, 0.075 + boost), (ORANGE, 0.028), (PURE_WHITE, 0.0)],
                14.0,
            )),
        };
        if let Some((stops, angle)) = tint
            && let Some(fill_grad) = gradient(&stops)
        {
            fill_grad.drawInBezierPath_angle(&card_path, angle);
        }

        // Tactile 3D curved porcelain/obsidian glass upper dome + top specular rim + bottom bevel.
        let gloss_boost = match state.style {
            NeonStyle::QuietStrip => -0.05,
            NeonStyle::TabPill => 0.06 + if state.hovered { 0.03 } else { 0.0 },
            _ => {
                (if state.hovered { 0.045 } else { 0.0 })
                    + if state.focused { 0.04 } else { 0.0 }
            }
        };
        draw_gloss_lacquer(card_rect, r, bw, dark, gloss_boost);

        // Luminous specular top-edge glint on focused composer or hovered cards.
        if (state.focused || (state.hovered && state.style != NeonStyle::QuietStrip))
            && card_rect.size.width > 2.0 * r + 16.0
        {
            let glint_x = card_rect.origin.x + r.max(10.0);
            let glint_w = (card_rect.size.width - 2.0 * r.max(10.0)).max(0.0);
            let glint_h = if state.focused { 1.5 } else { 1.0 };
            let glint_a = if state.focused {
                if dark { 0.72 } else { 0.56 }
            } else if dark {
                0.38
            } else {
                0.28
            };
            if let Some(glint) = gradient(&[
                (CYAN, 0.0),
                (CYAN, glint_a * 0.85),
                (VIOLET, glint_a),
                (CYAN, glint_a * 0.85),
                (CYAN, 0.0),
            ]) {
                glint.drawInRect_angle(
                    rect(glint_x, card_rect.origin.y + bw, glint_w, glint_h),
                    0.0,
                );
            }
        }
    }

    // 2. Crisp 2.5 pt rounded hairline micro-gauge along the bottom inner edge.
    if let Some((share, tone)) = state.meter {
        let inset_x = r.max(10.0);
        let track_x = card_rect.origin.x + inset_x;
        let track_w = (card_rect.size.width - 2.0 * inset_x).max(0.0);
        let track_h = 2.5;
        let track_y = card_rect.origin.y + card_rect.size.height - track_h - 1.5;
        if track_w > 8.0 && track_y > card_rect.origin.y {
            draw_micro_gauge(rect(track_x, track_y, track_w, track_h), share, tone, dark);
        }
    }
    NSGraphicsContext::restoreGraphicsState_class();

    // 3. Crisp glass hairline border (neutral on resting cards, subtle semantic/accent on high-signal).
    let hover_bump: f64 = if state.hovered { 0.12 } else { 0.0 };
    let p = state.phase;
    let (border_grad, angle) = if state.focused {
        let a = if contrast {
            0.98
        } else if dark {
            0.86
        } else {
            0.80
        };
        (gradient(&[(CYAN, a), (VIOLET, a), (CYAN, a * 0.92)]), 14.0)
    } else if state.hovered
        && !contrast
        && matches!(state.style, NeonStyle::AssistantBubble | NeonStyle::Chrome)
    {
        let a = if dark { 0.42 } else { 0.36 };
        (
            gradient(&[(CYAN, a * 0.9), (VIOLET, a), (CYAN, a * 0.85)]),
            14.0,
        )
    } else {
        match state.style {
            NeonStyle::QuietStrip => {
                if contrast {
                    let c = if dark { PAPER } else { INK };
                    (gradient(&[(c, 0.70), (c, 0.70)]), 90.0)
                } else if dark {
                    let a = if state.hovered { 0.18 } else { 0.11 };
                    (gradient(&[(PURE_WHITE, a), (PURE_WHITE, a * 0.65)]), 90.0)
                } else {
                    let a = if state.hovered { 0.24 } else { 0.15 };
                    (gradient(&[(slate_light, a), (slate_light, a * 1.15)]), 90.0)
                }
            }
            NeonStyle::NoticePill => {
                if contrast {
                    let c = if dark { PAPER } else { INK };
                    (gradient(&[(c, 0.82), (c, 0.82)]), 90.0)
                } else if dark {
                    (gradient(&[(CYAN, 0.28), (VIOLET, 0.26)]), 12.0)
                } else {
                    (gradient(&[(VIOLET, 0.24), (CYAN, 0.22)]), 12.0)
                }
            }
            NeonStyle::AssistantBubble | NeonStyle::Chrome | NeonStyle::PaletteCard => {
                if contrast {
                    let c = if dark { PAPER } else { INK };
                    (gradient(&[(c, 0.80), (c, 0.80)]), 90.0)
                } else if dark {
                    // Crisp top-lit frosted smoked-glass bevel hairline.
                    let top_a = (0.24 + hover_bump).min(0.46);
                    let bot_a = (0.11 + hover_bump * 0.5).min(0.28);
                    (gradient(&[(PURE_WHITE, top_a), (PURE_WHITE, bot_a)]), 90.0)
                } else {
                    // Clean cool-slate studio glass hairline.
                    let top_a = (0.22 + hover_bump).min(0.44);
                    let bot_a = (0.34 + hover_bump).min(0.54);
                    (
                        gradient(&[(slate_light, top_a), (slate_light, bot_a)]),
                        90.0,
                    )
                }
            }
            NeonStyle::UserBubble => {
                let a = if contrast {
                    0.90
                } else if dark {
                    (0.48 + hover_bump).min(0.68)
                } else {
                    (0.36 + hover_bump).min(0.56)
                };
                (gradient(&[(glacier, a), (VIOLET, a * 0.88)]), 90.0)
            }
            NeonStyle::TabPill => {
                let a = if contrast {
                    0.94
                } else if dark {
                    (0.52 + hover_bump).min(0.74)
                } else {
                    (0.42 + hover_bump).min(0.62)
                };
                (
                    gradient(&[(CYAN, a * 0.9), (VIOLET, a), (CYAN, a * 0.85)]),
                    14.0,
                )
            }
            NeonStyle::Rainbow => {
                let a = if contrast {
                    0.95
                } else if dark {
                    (0.60 + 0.16 * state.glow + hover_bump).min(0.86)
                } else {
                    (0.48 + 0.14 * state.glow + hover_bump).min(0.74)
                };
                (pearlescent_gradient(p, a), 18.0 + p * 360.0)
            }
            NeonStyle::Solar => {
                let a = if contrast {
                    0.92
                } else if dark {
                    0.54 + hover_bump
                } else {
                    0.46 + hover_bump
                };
                (
                    gradient(&[(LIME, a.min(1.0)), (CYAN, (a * 0.84).min(1.0))]),
                    14.0,
                )
            }
            NeonStyle::Waiting => {
                let a = if contrast {
                    0.92
                } else if dark {
                    0.56 + hover_bump
                } else {
                    0.48 + hover_bump
                };
                (
                    gradient(&[(YELLOW, a.min(1.0)), (ORANGE, (a * 0.86).min(1.0))]),
                    14.0,
                )
            }
            NeonStyle::Refusal => {
                let a = if contrast {
                    0.92
                } else if dark {
                    0.58 + hover_bump
                } else {
                    0.48 + hover_bump
                };
                (
                    gradient(&[(PINK, a.min(1.0)), (ORANGE, (a * 0.80).min(1.0))]),
                    14.0,
                )
            }
        }
    };
    if state.focused
        && !flat
        && let Some(halo) = gradient(&[(CYAN, 0.20), (VIOLET, 0.22)])
    {
        draw_gradient_ring(bounds, r + 0.5, bw + 2.0, &halo, 14.0);
    }
    if let Some(grad) = border_grad {
        draw_gradient_ring(card_rect, r, bw, &grad, angle);
    }

    NSGraphicsContext::restoreGraphicsState_class();
}

/// Crisp `2.5 pt` rounded hairline telemetry micro-gauge along a card's bottom inner edge.
fn draw_micro_gauge(bounds: NSRect, fraction: f64, tone: MeterTone, dark: bool) {
    use crate::theme::*;
    let w = bounds.size.width;
    let h = bounds.size.height;
    if w <= 6.0 || h <= 1.0 {
        return;
    }
    let r = h / 2.0;
    let track = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, r, r);
    themed(
        if dark { PAPER } else { INK },
        if dark { 0.11 } else { 0.085 },
    )
    .setFill();
    track.fill();

    let share = fraction.clamp(0.0, 1.0);
    if share <= 0.0 {
        return;
    }
    let fill_w = (w * share).clamp(h.max(6.0), w);
    let fill_rect = rect(bounds.origin.x, bounds.origin.y, fill_w, h);
    let fill_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(fill_rect, r, r);
    let (a, b) = match tone {
        MeterTone::Solar => (LIME, CYAN),
        MeterTone::Waiting => (YELLOW, ORANGE),
        MeterTone::Dev => (CYAN, VIOLET),
        MeterTone::Budget => (CYAN, VIOLET),
        MeterTone::BudgetWarn => (YELLOW, ORANGE),
        MeterTone::BudgetHigh => (PINK, ORANGE),
        MeterTone::Refusal => (PINK, VIOLET),
    };
    let alpha = if dark { 0.94 } else { 0.88 };
    if let Some(grad) = gradient(&[(a, alpha), (b, alpha)]) {
        grad.drawInBezierPath_angle(&fill_path, 0.0);
    }
    if !reduce_transparency() && fill_w > 12.0 {
        let tip_w = (fill_w * 0.08).clamp(3.0, 10.0);
        let tip = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(
            rect(fill_rect.origin.x + fill_w - tip_w, fill_rect.origin.y, tip_w, h),
            r,
            r,
        );
        themed(PURE_WHITE, if dark { 0.16 } else { 0.14 }).setFill();
        tip.fill();
    }
}
