//! Glossy `NeonButton` controls, `ControlRow` layout helper, and expandable `Notice` banner.

use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{ClassType, DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send};
use objc2_app_kit::*;
use objc2_foundation::{NSPoint, NSRect, NSSize};
use std::cell::Cell;

use super::chrome::Canvas;
use super::surface::{NeonStyle, NeonSurface};
use super::theme_paint::{
    PURE_WHITE, attach_hover_tracking, centered_attributed_title, clear_shadow,
    draw_gloss_lacquer, draw_gradient_ring, fade_and_slide, glide_alpha, gradient,
    increase_contrast, inset_rect, is_dark, mix_rgb, reduce_motion, reduce_transparency,
    set_shadow, stroke_horizontal_line, themed, upper_dome_path,
};
use super::typography::{line_height, wrapping_height, wrapping_text};
use super::{CONTROL_HEIGHT, GAP, description, rect, string};

pub(crate) struct NeonButtonState {
    hovered: Cell<bool>,
    ghost: Cell<bool>,
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = NeonButtonState]
    struct NeonButton;

    impl NeonButton {
        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, dirty: NSRect) {
            let hovered = self.ivars().hovered.get();
            let ghost = self.ivars().ghost.get();
            if self.isEnabled() && self.bezelColor().is_some() {
                draw_neon_primary_button(self, hovered);
            } else if ghost {
                draw_neon_ghost_button(self, hovered);
            } else if self.isBordered() {
                draw_neon_secondary_button(self, hovered);
            } else {
                let _: () = unsafe { msg_send![super(self), drawRect: dirty] };
            }
        }

        #[unsafe(method(setEnabled:))]
        fn set_enabled_override(&self, enabled: bool) {
            let _: () = unsafe { msg_send![super(self), setEnabled: enabled] };
            if !enabled {
                self.ivars().hovered.set(false);
            }
            sync_button_shadow(self, self.ivars().hovered.get());
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(setBezelColor:))]
        fn set_bezel_color_override(&self, color: Option<&NSColor>) {
            let _: () = unsafe { msg_send![super(self), setBezelColor: color] };
            sync_button_shadow(self, self.ivars().hovered.get());
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(viewDidMoveToWindow))]
        fn moved_to_window(&self) {
            sync_button_shadow(self, self.ivars().hovered.get());
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            sync_button_shadow(self, self.ivars().hovered.get());
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            if !self.isEnabled() || reduce_motion() {
                return;
            }
            self.ivars().hovered.set(true);
            sync_button_shadow(self, true);
            NSView::setNeedsDisplay(self, true);
            glide_alpha(self, 1.0);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            if self.ivars().hovered.replace(false) {
                sync_button_shadow(self, false);
                NSView::setNeedsDisplay(self, true);
            }
            glide_alpha(self, 1.0);
        }

        #[unsafe(method(mouseDown:))]
        fn mouse_down(&self, event: &NSEvent) {
            if !self.isEnabled() || reduce_motion() {
                let _: () = unsafe { msg_send![super(self), mouseDown: event] };
                return;
            }
            let before = self.frame().origin;
            let pressed_y = before.y + 1.0;
            self.setFrameOrigin(NSPoint::new(before.x, pressed_y));
            self.setAlphaValue(0.88);
            self.setShadow(None);
            let _: () = unsafe { msg_send![super(self), mouseDown: event] };
            sync_button_shadow(self, self.ivars().hovered.get());
            NSView::setNeedsDisplay(self, true);
            let after = self.frame().origin;
            if (after.x - before.x).abs() < 0.25 && (after.y - pressed_y).abs() < 0.25 {
                NSAnimationContext::runAnimationGroup(&RcBlock::new(
                    |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
                        context.as_ref().setDuration(crate::theme::FAST_SECONDS);
                        let animator: Retained<AnyObject> = msg_send![self, animator];
                        let _: () = msg_send![&*animator, setFrameOrigin: before];
                        let _: () = msg_send![&*animator, setAlphaValue: 1.0_f64];
                    },
                ));
            } else {
                glide_alpha(self, 1.0);
            }
        }
    }
);

impl NeonButton {
    fn new(mtm: MainThreadMarker) -> Retained<Self> {
        let state = NeonButtonState {
            hovered: Cell::new(false),
            ghost: Cell::new(false),
        };
        let button: Retained<Self> =
            unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO] };
        button.setWantsLayer(true);
        attach_hover_tracking(&button);
        sync_button_shadow(&button, false);
        button
    }
}

/// Toggle quiet borderless/ghost rendering for inline composer icon controls (`📎`, `3D`)
/// so they sit cleanly inside the unified glossy composer capsule without stacked borders.
pub(crate) fn set_ghost_button(button: &NSButton, ghost: bool) {
    use objc2_foundation::NSObjectProtocol;
    if button.isKindOfClass(NeonButton::class()) {
        let neon = unsafe { &*(button as *const NSButton as *const NeonButton) };
        if neon.ivars().ghost.replace(ghost) != ghost {
            sync_button_shadow(button, neon.ivars().hovered.get());
            NSView::setNeedsDisplay(button, true);
        }
    }
}

fn button_is_ghost(button: &NSButton) -> bool {
    use objc2_foundation::NSObjectProtocol;
    if button.isKindOfClass(NeonButton::class()) {
        let neon = unsafe { &*(button as *const NSButton as *const NeonButton) };
        neon.ivars().ghost.get()
    } else {
        false
    }
}

fn sync_button_shadow(button: &NSButton, hovered: bool) {
    use crate::theme::*;
    let ghost = button_is_ghost(button);
    let active_toggle = button.state() == NSControlStateValueOn;
    if !button.isEnabled()
        || !button.isBordered()
        || (ghost && !active_toggle)
        || reduce_transparency()
        || increase_contrast()
    {
        clear_shadow(button);
        return;
    }
    let dark = is_dark(button);
    let lifted = hovered && !reduce_motion();
    if let Some(bezel) = button.bezelColor() {
        let color = if dark {
            themed(INK, if lifted { 0.68 } else { 0.52 })
        } else {
            bezel.colorWithAlphaComponent(if lifted { 0.32 } else { 0.20 })
        };
        set_shadow(
            button,
            if lifted { -3.0 } else { -2.0 },
            if lifted { 10.0 } else { 6.5 },
            &color,
        );
    } else {
        let color = themed(
            INK,
            if dark {
                if lifted { 0.56 } else { 0.42 }
            } else if lifted {
                0.12
            } else {
                0.07
            },
        );
        set_shadow(
            button,
            if lifted { -2.0 } else { -1.25 },
            if lifted { 6.0 } else { 3.5 },
            &color,
        );
    }
}

/// Quiet borderless ghost control inside the composer capsule: clean at rest, frosted glass pill
/// on hover, and luminous `VIOLET`/`CYAN` studio pill when toggled active (e.g. `3D` mode).
fn draw_neon_ghost_button(button: &NSButton, hovered: bool) {
    use crate::theme::*;
    let bounds = button.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    let enabled = button.isEnabled();
    let active_toggle = button.state() == NSControlStateValueOn;
    let pressed = button.isHighlighted();
    let dark = is_dark(button);
    let flat = reduce_transparency();
    let contrast = increase_contrast();

    let pill_rect = inset_rect(bounds, 1.0, 2.5);
    let r = (pill_rect.size.height / 2.0).min(11.0);
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(pill_rect, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    if active_toggle && enabled {
        NSGraphicsContext::saveGraphicsState_class();
        path.addClip();
        let fill = if dark {
            themed(mix_rgb(INK_2, VIOLET, 0.24), if flat { 0.98 } else { 0.88 })
        } else {
            themed(mix_rgb(PAPER, VIOLET, 0.12), if flat { 0.98 } else { 0.92 })
        };
        fill.setFill();
        path.fill();
        if !flat
            && let Some(tint) = gradient(&[
                (CYAN, if dark { 0.16 } else { 0.10 }),
                (VIOLET, if dark { 0.18 } else { 0.12 }),
            ])
        {
            tint.drawInBezierPath_angle(&path, 16.0);
        }
        NSGraphicsContext::restoreGraphicsState_class();
        let a = if contrast {
            0.92
        } else if dark {
            0.68
        } else {
            0.56
        };
        if let Some(grad) = gradient(&[(CYAN, a), (VIOLET, a)]) {
            draw_gradient_ring(pill_rect, r, if contrast { 1.6 } else { 1.15 }, &grad, 16.0);
        }
    } else if (hovered || pressed) && enabled {
        let wash = if dark {
            themed(PURE_WHITE, if pressed { 0.14 } else { 0.085 })
        } else {
            themed(INK, if pressed { 0.10 } else { 0.055 })
        };
        wash.setFill();
        path.fill();
        if contrast {
            path.setLineWidth(1.2);
            themed(if dark { PAPER } else { INK }, 0.72).setStroke();
            path.stroke();
        }
    } else if contrast && enabled {
        path.setLineWidth(1.1);
        themed(if dark { PAPER } else { INK }, 0.45).setStroke();
        path.stroke();
    }
    NSGraphicsContext::restoreGraphicsState_class();

    if let Some(cell) = button.cell() {
        cell.drawInteriorWithFrame_inView(bounds, button);
    }
}

/// Cohesive 3D studio-glossy primary capsule (deep sapphire-indigo/cerulean, or refined coral-rose
/// for active-voice stop) with crisp pure-white label & SF Symbol (>= 6.5:1 AA/AAA in Light & Dark).
fn draw_neon_primary_button(button: &NSButton, hovered: bool) {
    use crate::theme::*;
    let bounds = button.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let pill_rect = inset_rect(bounds, 0.5, 2.0);
    let r = (pill_rect.size.height / 2.0).min(12.0);
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(pill_rect, r, r);

    let pressed = button.isHighlighted();
    let rose = button
        .bezelColor()
        .is_some_and(|c| c.redComponent() > 0.72 && c.blueComponent() < 0.65);
    let cool = button
        .bezelColor()
        .is_some_and(|c| c.blueComponent() > 0.60 && c.redComponent() < 0.30);
    let (a, b) = if rose {
        (
            mix_rgb(PINK, INK, 0.28),
            mix_rgb(mix_rgb(PINK, ORANGE, 0.28), INK, 0.32),
        )
    } else if cool {
        (mix_rgb(CYAN, INK, 0.42), mix_rgb(VIOLET, INK, 0.36))
    } else {
        (mix_rgb(VIOLET, INK, 0.36), mix_rgb(CYAN, INK, 0.42))
    };
    let start = if pressed { mix_rgb(a, INK, 0.14) } else { a };
    let end = if pressed { mix_rgb(b, INK, 0.14) } else { b };
    let mid = mix_rgb(start, end, 0.45);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    if let Some(fill) = gradient(&[(start, 1.0), (mid, 1.0), (end, 1.0)]) {
        fill.drawInBezierPath_angle(&path, 16.0);
    }

    if !reduce_transparency() {
        // Curved upper studio-glass dome across the top half of the capsule.
        let x0 = pill_rect.origin.x;
        let y0 = pill_rect.origin.y;
        let w = pill_rect.size.width;
        let h = pill_rect.size.height;
        let edge_y = y0 + h * 0.48;
        let sag = (h * 0.11).clamp(1.8, 3.6);
        let dome = upper_dome_path(pill_rect, edge_y, sag);
        let boost: f64 = if hovered { 0.08 } else { 0.0 };
        if let Some(sheen) = gradient(&[
            (PURE_WHITE, (0.34 + boost).min(0.46)),
            (PURE_WHITE, 0.08),
            (PURE_WHITE, 0.0),
        ]) {
            sheen.drawInBezierPath_angle(&dome, 90.0);
        }

        // Crisp 1 pt top specular rim + subtle bottom bevel shadow.
        let inset_x = (r * 0.65).max(5.0);
        if w > 2.0 * inset_x + 2.0 {
            stroke_horizontal_line(
                x0 + inset_x,
                x0 + w - inset_x,
                y0 + 1.0,
                1.0,
                &themed(PURE_WHITE, 0.54),
            );
            stroke_horizontal_line(
                x0 + inset_x,
                x0 + w - inset_x,
                y0 + h - 1.0,
                1.1,
                &themed(INK, 0.30),
            );
        }
    }
    NSGraphicsContext::restoreGraphicsState_class();

    let border_alpha = if increase_contrast() {
        0.90
    } else if is_dark(button) {
        0.24
    } else {
        0.20
    };
    let border_rgb = if increase_contrast() || is_dark(button) {
        PURE_WHITE
    } else {
        INK
    };
    path.setLineWidth(if increase_contrast() { 1.5 } else { 0.85 });
    themed(border_rgb, border_alpha).setStroke();
    path.stroke();
    NSGraphicsContext::restoreGraphicsState_class();

    // Render title and template SF Symbol under DarkAqua appearance so labels/icons draw crisp white.
    if let Some(cell) = button.cell() {
        let draw_interior = || {
            cell.drawInteriorWithFrame_inView(bounds, button);
        };
        if let Some(dark_aqua) = NSAppearance::appearanceNamed(unsafe { NSAppearanceNameDarkAqua })
        {
            let block = block2::StackBlock::new(draw_interior);
            dark_aqua.performAsCurrentDrawingAppearance(&block);
        } else {
            draw_interior();
        }
    }
}

/// Sleek monochrome porcelain (Light) / smoked obsidian (Dark) glossy 3D pill for secondary actions.
fn draw_neon_secondary_button(button: &NSButton, hovered: bool) {
    use crate::theme::*;
    let bounds = button.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    let enabled = button.isEnabled();
    let active_toggle = button.state() == NSControlStateValueOn;
    let pressed = button.isHighlighted();
    let dark = is_dark(button);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let slate_light = mix_rgb(INK, PAPER, 0.50);

    NSGraphicsContext::saveGraphicsState_class();
    let pill_rect = inset_rect(bounds, 0.5, 2.0);
    let r = (pill_rect.size.height / 2.0).min(11.0);
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(pill_rect, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    let base_rgb = if dark {
        if pressed {
            mix_rgb(INK, INK_2, 0.60)
        } else {
            mix_rgb(INK_2, PURE_WHITE, if hovered { 0.075 } else { 0.045 })
        }
    } else if pressed {
        mix_rgb(PAPER, INK, 0.06)
    } else {
        mix_rgb(PAPER, PURE_WHITE, if hovered { 0.96 } else { 0.90 })
    };
    let base_alpha = if !enabled {
        if dark { 0.42 } else { 0.54 }
    } else if flat {
        0.99
    } else if dark {
        0.90
    } else {
        0.95
    };
    themed(base_rgb, base_alpha).setFill();
    path.fill();

    if enabled && !flat {
        if active_toggle {
            let tint_a = if dark { 0.16 } else { 0.10 };
            if let Some(tint) = gradient(&[(CYAN, tint_a), (VIOLET, tint_a)]) {
                tint.drawInBezierPath_angle(&path, 16.0);
            }
        }
        draw_gloss_lacquer(
            pill_rect,
            r,
            1.0,
            dark,
            if hovered { 0.05 } else { 0.015 },
        );
    }
    NSGraphicsContext::restoreGraphicsState_class();

    let bw = if contrast {
        1.6
    } else if active_toggle {
        1.35
    } else {
        1.0
    };
    let border_grad = if active_toggle && enabled {
        let a = if contrast {
            0.92
        } else if dark {
            0.68
        } else {
            0.62
        };
        gradient(&[(CYAN, a), (VIOLET, a)])
    } else if !enabled {
        let c = if dark { PURE_WHITE } else { slate_light };
        gradient(&[
            (c, if dark { 0.10 } else { 0.16 }),
            (c, if dark { 0.08 } else { 0.18 }),
        ])
    } else if contrast {
        let c = if dark { PAPER } else { INK };
        gradient(&[(c, 0.85), (c, 0.85)])
    } else if dark {
        let top_a = if hovered { 0.30 } else { 0.19 };
        let bot_a = if hovered { 0.18 } else { 0.10 };
        gradient(&[(PURE_WHITE, top_a), (PURE_WHITE, bot_a)])
    } else {
        let top_a = if hovered { 0.34 } else { 0.24 };
        let bot_a = if hovered { 0.44 } else { 0.34 };
        gradient(&[(slate_light, top_a), (slate_light, bot_a)])
    };
    if let Some(grad) = border_grad {
        draw_gradient_ring(pill_rect, r, bw, &grad, 90.0);
    }
    NSGraphicsContext::restoreGraphicsState_class();

    if let Some(cell) = button.cell() {
        cell.drawInteriorWithFrame_inView(bounds, button);
    }
}

pub fn button(
    title: &str,
    icon: Option<&str>,
    tag: isize,
    target: &AnyObject,
    mtm: MainThreadMarker,
) -> Retained<NSButton> {
    let button: Retained<NSButton> = Retained::into_super(NeonButton::new(mtm));
    button.setButtonType(NSButtonType::MomentaryPushIn);
    button.setTitle(&string(title));
    button.setBezelStyle(NSBezelStyle::Push);
    button.setTag(tag);
    unsafe {
        button.setTarget(Some(target));
        button.setAction(Some(objc2::sel!(action:)));
    }
    if let Some(icon) = icon {
        symbol(&button, icon);
    }
    button
}

/// High-contrast crisp white label + icon on a rich studio-glossy primary pill (>= 6.5:1 AA/AAA).
pub fn set_primary_title(button: &NSButton, title: &str) {
    button.setTitle(&string(title));
    let white = themed(PURE_WHITE, 1.0);
    let font = button
        .font()
        .unwrap_or_else(|| NSFont::systemFontOfSize_weight(13.0, unsafe { NSFontWeightMedium }));
    let attributed = centered_attributed_title(title, &font, &white);
    button.setAttributedTitle(&attributed);
    button.setContentTintColor(Some(&white));
    button.setAppearance(
        NSAppearance::appearanceNamed(unsafe { NSAppearanceNameDarkAqua }).as_deref(),
    );
}

/// Restore standard native button chrome (e.g. when a primary neon button becomes disabled).
pub fn clear_neon_bezel(button: &NSButton, title: &str) {
    button.setShadow(None);
    button.setAppearance(None);
    button.setBezelColor(None);
    button.setContentTintColor(None);
    button.setTitle(&string(title));
}

pub fn symbol(button: &NSButton, name: &str) {
    let image = NSImage::imageWithSystemSymbolName_accessibilityDescription(&string(name), None);
    button.setImage(image.as_deref());
    button.setImagePosition(NSCellImagePosition::ImageLeading);
}

pub fn button_width(button: &NSButton) -> f64 {
    button.fittingSize().width.ceil().max(32.0)
}

pub fn trailing_button(button: &NSButton, right: f64, y: f64) -> f64 {
    let width = button_width(button);
    let left = right - width;
    button.setFrame(rect(left, y, width, CONTROL_HEIGHT));
    left
}

pub struct ControlRow {
    left: f64,
    right: f64,
    y: f64,
}

impl ControlRow {
    pub fn new(left: f64, right: f64, y: f64) -> Self {
        Self { left, right, y }
    }

    pub fn leading(&mut self, button: &NSButton) {
        let width = button_width(button);
        button.setFrame(rect(self.left, self.y, width, CONTROL_HEIGHT));
        self.left += width + GAP;
    }

    pub fn trailing(&mut self, button: &NSButton) {
        self.trailing_with_min_width(button, 0.0);
    }

    pub fn trailing_with_min_width(&mut self, button: &NSButton, minimum: f64) {
        let width = button_width(button).max(minimum);
        let left = self.right - width;
        button.setFrame(rect(left, self.y, width, CONTROL_HEIGHT));
        self.right = left - GAP;
    }

    pub fn field(&self, field: &NSTextField) {
        let row = self.remaining();
        let height = field
            .fittingSize()
            .height
            .ceil()
            .clamp(1.0, row.size.height);
        field.setFrame(rect(
            row.origin.x,
            row.origin.y + ((row.size.height - height) / 2.0).floor(),
            row.size.width,
            height,
        ));
    }

    pub fn remaining(&self) -> NSRect {
        rect(
            self.left,
            self.y,
            (self.right - self.left).max(0.0),
            CONTROL_HEIGHT,
        )
    }
}

const NOTICE_PILL_PAD_X: f64 = 12.0;
const NOTICE_PILL_PAD_Y: f64 = 4.0;

/// A separate line for feedback, expanding with wrapped text and scrolling
/// when a backend supplies more detail than fits in a compact window.
pub struct Notice {
    pub(crate) surface: Option<Retained<NeonSurface>>,
    pub scroll: Retained<NSScrollView>,
    document: Retained<Canvas>,
    text: Retained<NSTextField>,
    height: f64,
    pending_reveal: Cell<bool>,
}

impl Notice {
    pub fn new(mtm: MainThreadMarker) -> Self {
        Self::build(false, mtm)
    }

    /// Top-level feedback banner wrapped in a sleek subtle tinted glass pill (`12 pt` radius).
    pub fn new_banner(mtm: MainThreadMarker) -> Self {
        Self::build(true, mtm)
    }

    fn build(pill: bool, mtm: MainThreadMarker) -> Self {
        let surface = pill.then(|| {
            let s = NeonSurface::new(NeonStyle::NoticePill, 12.0, mtm);
            s.setHidden(true);
            s
        });
        let scroll = NSScrollView::new(mtm);
        scroll.setDrawsBackground(false);
        scroll.contentView().setDrawsBackground(false);
        scroll.setScrollerStyle(NSScrollerStyle::Legacy);
        scroll.setAutohidesScrollers(false);
        scroll.setHidden(true);
        description(&scroll, "Status details");
        let document = Canvas::new(rect(0.0, 0.0, 1.0, 1.0), mtm);
        let text = wrapping_text("", 12.0, mtm);
        text.setTextColor(Some(&NSColor::secondaryLabelColor()));
        document.addSubview(&text);
        scroll.setDocumentView(Some(&document));
        Self {
            surface,
            scroll,
            document,
            text,
            height: 0.0,
            pending_reveal: Cell::new(false),
        }
    }

    fn padding(&self) -> (f64, f64) {
        if self.surface.is_some() {
            (NOTICE_PILL_PAD_X, NOTICE_PILL_PAD_Y)
        } else {
            (0.0, 0.0)
        }
    }

    pub fn height(&self) -> f64 {
        self.height
    }

    pub fn line_advance(&self) -> f64 {
        line_height(&self.text)
    }

    pub fn vertical_padding(&self) -> f64 {
        2.0 * self.padding().1
    }

    pub fn set(&mut self, message: &str, width: f64) -> bool {
        self.set_visible(message, width, 3.0 * self.line_advance(), true)
    }

    pub fn set_limited(&mut self, message: &str, width: f64, available: f64, reset: bool) {
        let line = self.line_advance();
        let inner_available = (available - self.vertical_padding()).max(line + 3.0);
        let lines = ((inner_available - 3.0) / line).floor().max(1.0);
        self.set_visible(message, width, lines * line, reset);
    }

    fn set_visible(&mut self, message: &str, width: f64, visible: f64, reset: bool) -> bool {
        let previous = self.height;
        let (pad_x, pad_y) = self.padding();
        let inner_w = (width - 2.0 * pad_x).max(40.0);
        let clip = self.scroll.contentView();
        let offset = clip.bounds().origin;
        let message = message.trim();
        let text = string(message);
        self.text.setStringValue(&text);
        self.text
            .setToolTip((!message.is_empty()).then_some(&*text));
        let measured = if message.is_empty() {
            0.0
        } else if self.surface.is_some() {
            (wrapping_height(&self.text, inner_w) - 2.0).max(self.line_advance())
        } else {
            wrapping_height(&self.text, inner_w)
        };
        // Show complete initial lines and a native scroller for further detail.
        let overflow = measured > visible + 3.5;
        let inner_h = if overflow { visible } else { measured };
        self.height = if inner_h == 0.0 {
            0.0
        } else {
            inner_h + 2.0 * pad_y
        };
        self.scroll.setHasVerticalScroller(overflow);
        let hidden = self.height == 0.0;
        self.scroll.setHidden(hidden);
        if let Some(surface) = &self.surface {
            surface.setHidden(hidden);
        }
        let origin = self
            .surface
            .as_ref()
            .map_or_else(|| self.scroll.frame().origin, |s| s.frame().origin);
        self.place(origin.x, origin.y, width);
        let bottom = (self.document.frame().size.height - clip.bounds().size.height).max(0.0);
        clip.scrollToPoint(if reset {
            NSPoint::new(0.0, 0.0)
        } else {
            NSPoint::new(offset.x, offset.y.min(bottom))
        });
        self.scroll.reflectScrolledClipView(&clip);
        if self.height == 0.0 {
            self.pending_reveal.set(false);
        } else if previous == 0.0 {
            // Defer slide-in until `place()` sets the final frame origin.
            self.pending_reveal.set(true);
        }
        previous != self.height
    }

    #[cfg(debug_assertions)]
    pub fn rendered(&self) -> String {
        self.text.stringValue().to_string()
    }

    pub fn place(&self, x: f64, y: f64, width: f64) {
        let (pad_x, pad_y) = self.padding();
        if let Some(surface) = &self.surface {
            surface.setFrame(rect(x, y, width, self.height));
        }
        let inner_w = (width - 2.0 * pad_x).max(1.0);
        let inner_h = (self.height - 2.0 * pad_y).max(0.0);
        self.scroll
            .setFrame(rect(x + pad_x, y + pad_y, inner_w, inner_h));
        if self.height == 0.0 {
            return;
        }
        let content_w = self.scroll.contentSize().width.max(1.0);
        let content_h = wrapping_height(&self.text, content_w);
        self.document.setFrameSize(NSSize::new(content_w, content_h));
        self.text.setFrame(rect(0.0, 0.0, content_w, content_h));
        if self.pending_reveal.replace(false) {
            if let Some(surface) = &self.surface {
                fade_and_slide(surface, 5.0);
            }
            fade_and_slide(&self.scroll, 5.0);
        }
    }
}
