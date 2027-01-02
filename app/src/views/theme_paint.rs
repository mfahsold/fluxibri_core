//! Design-token color utilities, Studio Glossy AppKit painting primitives, and motion helpers.

use block2::RcBlock;
use objc2::rc::Retained;
use objc2::{AllocAnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send};
use objc2_app_kit::*;
use objc2_foundation::{NSArray, NSAttributedString, NSMutableAttributedString, NSPoint, NSRange, NSRect, NSSize};
use std::cell::Cell;

use super::typography::add_attribute;
use super::{rect, string};

/// Pure white specular/highlight RGB used for glossy lacquer domes, glass rims, and white CTA labels.
pub(crate) const PURE_WHITE: crate::theme::Rgb = crate::theme::Rgb(1.0, 1.0, 1.0);

/// Theme colour from the shared tokens (`design/tokens.json`) at a given alpha.
pub fn themed(color: crate::theme::Rgb, alpha: f64) -> Retained<NSColor> {
    NSColor::colorWithSRGBRed_green_blue_alpha(color.0, color.1, color.2, alpha)
}

pub fn neon_pink() -> Retained<NSColor> {
    themed(crate::theme::PINK, 1.0)
}

pub fn neon_cyan() -> Retained<NSColor> {
    themed(crate::theme::CYAN, 1.0)
}

pub(crate) fn mix_rgb(a: crate::theme::Rgb, b: crate::theme::Rgb, t: f64) -> crate::theme::Rgb {
    let t = t.clamp(0.0, 1.0);
    crate::theme::Rgb(
        a.0 + (b.0 - a.0) * t,
        a.1 + (b.1 - a.1) * t,
        a.2 + (b.2 - a.2) * t,
    )
}

pub(crate) fn reduce_motion() -> bool {
    NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceMotion()
}

pub(crate) fn reduce_transparency() -> bool {
    NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceTransparency()
}

pub(crate) fn increase_contrast() -> bool {
    NSWorkspace::sharedWorkspace().accessibilityDisplayShouldIncreaseContrast()
}

pub(crate) fn is_dark(view: &NSView) -> bool {
    appearance_is_dark(&view.effectiveAppearance())
}

fn appearance_is_dark(appearance: &NSAppearance) -> bool {
    let names = NSArray::from_slice(&[
        unsafe { NSAppearanceNameAqua },
        unsafe { NSAppearanceNameDarkAqua },
    ]);
    appearance
        .bestMatchFromAppearancesWithNames(&names)
        .is_some_and(|matched| matched.isEqualToString(unsafe { NSAppearanceNameDarkAqua }))
}

/// Dynamic appearance-aware `NSColor` backed by Light and Dark `theme::Rgb` tokens.
pub(crate) fn dynamic_color(
    light: crate::theme::Rgb,
    dark: crate::theme::Rgb,
    alpha: f64,
) -> Retained<NSColor> {
    dynamic_color_alpha((light, alpha), (dark, alpha))
}

pub(crate) fn dynamic_color_alpha(
    light: (crate::theme::Rgb, f64),
    dark: (crate::theme::Rgb, f64),
) -> Retained<NSColor> {
    let provider = RcBlock::new(move |appearance: std::ptr::NonNull<NSAppearance>| {
        let (color, alpha) = if appearance_is_dark(unsafe { appearance.as_ref() }) {
            dark
        } else {
            light
        };
        unsafe { std::ptr::NonNull::new_unchecked(Retained::autorelease_ptr(themed(color, alpha))) }
    });
    unsafe { NSColor::colorWithName_dynamicProvider(None, &provider) }
}

/// Deep studio indigo on light (>= 6.8:1), luminous glacier cyan on dark (>= 7.3:1).
pub(crate) fn link_color() -> Retained<NSColor> {
    dynamic_color(
        mix_rgb(crate::theme::VIOLET, crate::theme::INK, 0.34),
        mix_rgb(crate::theme::CYAN, crate::theme::PAPER, 0.24),
        1.0,
    )
}

/// Calm emerald-teal status color meeting WCAG AA in both Light and Dark.
pub(crate) fn status_ok_color() -> Retained<NSColor> {
    dynamic_color(
        mix_rgb(crate::theme::LIME, crate::theme::INK, 0.38),
        mix_rgb(crate::theme::LIME, crate::theme::PAPER, 0.22),
        1.0,
    )
}

/// Refined coral-rose error/offline status color meeting WCAG AA in both Light and Dark.
pub(crate) fn status_error_color() -> Retained<NSColor> {
    dynamic_color(
        mix_rgb(crate::theme::PINK, crate::theme::INK, 0.30),
        mix_rgb(crate::theme::PINK, crate::theme::PAPER, 0.24),
        1.0,
    )
}

pub(crate) fn gradient(stops: &[(crate::theme::Rgb, f64)]) -> Option<Retained<NSGradient>> {
    let owned: Vec<Retained<NSColor>> = stops.iter().map(|&(c, a)| themed(c, a)).collect();
    let refs: Vec<&NSColor> = owned.iter().map(Retained::as_ref).collect();
    let array = NSArray::from_slice(&refs);
    NSGradient::initWithColors(NSGradient::alloc(), &array)
}

/// Refined cool pearlescent studio gradient (cyan -> studio indigo -> soft rose -> cyan).
pub(crate) fn pearlescent_gradient(phase: f64, alpha: f64) -> Option<Retained<NSGradient>> {
    use crate::theme::*;
    let p = phase.rem_euclid(1.0);
    let ring = [CYAN, VIOLET, PINK, CYAN];
    let sample = |t: f64| {
        let u = t.rem_euclid(1.0) * 3.0;
        let i = (u.floor() as usize).min(2);
        mix_rgb(ring[i], ring[i + 1], u - i as f64)
    };
    gradient(&[
        (sample(p), alpha),
        (sample(p + 0.33), alpha),
        (sample(p + 0.66), alpha),
        (sample(p), alpha),
    ])
}

#[allow(dead_code)]
pub(crate) fn spectrum_gradient(phase: f64, alpha: f64) -> Option<Retained<NSGradient>> {
    let stops = [
        (spectrum(phase), alpha),
        (spectrum(phase + 1.0 / 6.0), alpha),
        (spectrum(phase + 2.0 / 6.0), alpha),
        (spectrum(phase + 3.0 / 6.0), alpha),
        (spectrum(phase + 4.0 / 6.0), alpha),
        (spectrum(phase + 5.0 / 6.0), alpha),
        (spectrum(phase), alpha),
    ];
    gradient(&stops)
}

/// Rainbow stop at `phase` (wraps every 1.0): pink, orange, yellow, lime, cyan, violet, pink.
pub fn spectrum(phase: f64) -> crate::theme::Rgb {
    use crate::theme::*;
    const STOPS: [Rgb; 7] = [PINK, ORANGE, YELLOW, LIME, CYAN, VIOLET, PINK];
    let t = phase.rem_euclid(1.0) * 6.0;
    let i = (t.floor() as usize).min(5);
    let f = t - i as f64;
    let (a, b) = (STOPS[i], STOPS[i + 1]);
    Rgb(
        a.0 + (b.0 - a.0) * f,
        a.1 + (b.1 - a.1) * f,
        a.2 + (b.2 - a.2) * f,
    )
}

/// 0.0..=1.0 breathing value for neon borders; steady when Reduce Motion is on.
pub fn pulse(elapsed: std::time::Duration) -> f64 {
    if reduce_motion() {
        return 1.0;
    }
    let phase = elapsed.as_secs_f64() / crate::theme::PULSE_SECONDS * std::f64::consts::TAU;
    0.5 + 0.5 * phase.sin()
}

// ---------------- Shared AppKit painting & motion primitives ----------------

/// Inset a rectangle symmetrically on X and Y, clamping size to `>= 0`.
pub(super) fn inset_rect(bounds: NSRect, dx: f64, dy: f64) -> NSRect {
    rect(
        bounds.origin.x + dx,
        bounds.origin.y + dy,
        (bounds.size.width - 2.0 * dx).max(0.0),
        (bounds.size.height - 2.0 * dy).max(0.0),
    )
}

/// Build the curved upper Studio Glossy dome clip/fill path shared across cards and primary pills.
pub(super) fn upper_dome_path(bounds: NSRect, edge_y: f64, sag: f64) -> Retained<NSBezierPath> {
    let x0 = bounds.origin.x;
    let y0 = bounds.origin.y;
    let w = bounds.size.width;
    let dome = NSBezierPath::bezierPath();
    dome.moveToPoint(NSPoint::new(x0, y0));
    dome.lineToPoint(NSPoint::new(x0 + w, y0));
    dome.lineToPoint(NSPoint::new(x0 + w, edge_y));
    dome.curveToPoint_controlPoint1_controlPoint2(
        NSPoint::new(x0, edge_y),
        NSPoint::new(x0 + w * 0.68, edge_y + sag),
        NSPoint::new(x0 + w * 0.32, edge_y + sag),
    );
    dome.closePath();
    dome
}

/// Stroke a single crisp horizontal specular hairline or bevel segment.
pub(super) fn stroke_horizontal_line(
    x_start: f64,
    x_end: f64,
    y: f64,
    line_width: f64,
    color: &NSColor,
) {
    let line = NSBezierPath::bezierPath();
    line.moveToPoint(NSPoint::new(x_start, y));
    line.lineToPoint(NSPoint::new(x_end, y));
    line.setLineWidth(line_width);
    color.setStroke();
    line.stroke();
}

/// Remove a view's `NSShadow` only if one is attached (avoids redundant layer invalidation).
pub(super) fn clear_shadow(view: &NSView) {
    if view.shadow().is_some() {
        view.setShadow(None);
    }
}

/// Attach a standard vertical drop shadow to a view.
pub(super) fn set_shadow(view: &NSView, offset_y: f64, blur: f64, color: &NSColor) {
    let shadow = NSShadow::new();
    shadow.setShadowOffset(NSSize::new(0.0, offset_y));
    shadow.setShadowBlurRadius(blur);
    shadow.setShadowColor(Some(color));
    view.setShadow(Some(&shadow));
}

/// Load and configure a system SF Symbol with an explicit point size, weight, and scale.
pub(super) fn configured_symbol(
    name: &str,
    a11y: &str,
    point_size: f64,
    weight: NSFontWeight,
    scale: NSImageSymbolScale,
) -> Option<Retained<NSImage>> {
    let base = NSImage::imageWithSystemSymbolName_accessibilityDescription(
        &string(name),
        Some(&string(a11y)),
    )?;
    let cfg =
        NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(point_size, weight, scale);
    Some(base.imageWithSymbolConfiguration(&cfg).unwrap_or(base))
}

/// Build a centered attributed button title with explicit font and foreground color.
pub(super) fn centered_attributed_title(
    title: &str,
    font: &NSFont,
    color: &NSColor,
) -> Retained<NSAttributedString> {
    let attributed = NSMutableAttributedString::from_nsstring(&string(title));
    let range = NSRange::new(0, attributed.length());
    let paragraph = NSMutableParagraphStyle::new();
    paragraph.setAlignment(NSTextAlignment::Center);
    add_attribute(
        &attributed,
        unsafe { NSFontAttributeName },
        font.as_ref(),
        range,
    );
    add_attribute(
        &attributed,
        unsafe { NSParagraphStyleAttributeName },
        paragraph.as_ref(),
        range,
    );
    add_attribute(
        &attributed,
        unsafe { NSForegroundColorAttributeName },
        color.as_ref(),
        range,
    );
    attributed.into_super()
}

/// Smooth curved upper porcelain/obsidian glass dome + 1 pt top specular rim + subtle bottom bevel.
pub(crate) fn draw_gloss_lacquer(card_rect: NSRect, radius: f64, bw: f64, dark: bool, boost: f64) {
    use crate::theme::*;
    let x0 = card_rect.origin.x;
    let y0 = card_rect.origin.y;
    let w = card_rect.size.width;
    let h = card_rect.size.height;
    if w <= 8.0 || h <= 8.0 {
        return;
    }

    // Subtle studio curvature shading across the lower half so porcelain glass reads as 3D.
    if !dark
        && let Some(depth) = gradient(&[(INK, 0.0), (INK, 0.026)])
    {
        depth.drawInRect_angle(card_rect, 90.0);
    }

    // Curved upper glass lacquer dome across the top ~44% of the surface.
    let edge_y = y0 + (h * 0.44).clamp(10.0, 28.0);
    let sag = (h * 0.08).clamp(2.0, 5.5);
    let dome = upper_dome_path(card_rect, edge_y, sag);

    let (top_a, mid_a) = if dark {
        ((0.11 + boost).min(0.24), (0.032 + boost * 0.30).min(0.10))
    } else {
        (
            (0.88 + boost * 0.25).min(0.96),
            (0.34 + boost * 0.18).min(0.52),
        )
    };
    if let Some(dome_grad) = gradient(&[(PURE_WHITE, top_a), (PURE_WHITE, mid_a), (PURE_WHITE, 0.0)])
    {
        dome_grad.drawInBezierPath_angle(&dome, 90.0);
    }

    let inset_x = (radius * 0.55).max(7.0);
    if w > 2.0 * inset_x + 4.0 {
        // Crisp 1 pt inner top specular glass rim highlight.
        stroke_horizontal_line(
            x0 + inset_x,
            x0 + w - inset_x,
            y0 + bw + 0.5,
            1.0,
            &themed(PURE_WHITE, if dark { (0.24 + boost).min(0.38) } else { 0.96 }),
        );
        // Subtle 1 pt inner bottom bevel shadow for tactile 3D thickness.
        stroke_horizontal_line(
            x0 + inset_x,
            x0 + w - inset_x,
            y0 + h - bw - 0.55,
            1.0,
            &themed(INK, if dark { 0.50 } else { 0.085 }),
        );
    }
}

pub(crate) fn draw_gradient_ring(
    bounds: NSRect,
    radius: f64,
    border_width: f64,
    grad: &NSGradient,
    angle: f64,
) {
    if bounds.size.width <= 2.0 || bounds.size.height <= 2.0 || border_width <= 0.0 {
        return;
    }
    let inset = border_width
        .min(bounds.size.width / 2.0)
        .min(bounds.size.height / 2.0);
    let r_out = radius
        .min(bounds.size.width / 2.0)
        .min(bounds.size.height / 2.0);
    let inner_rect = inset_rect(bounds, inset, inset);
    let r_in = (r_out - inset).max(0.0);
    let ring = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, r_out, r_out);
    if inner_rect.size.width > 0.0 && inner_rect.size.height > 0.0 {
        let inner =
            NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(inner_rect, r_in, r_in);
        ring.appendBezierPath(&inner);
        ring.setWindingRule(NSWindingRule::EvenOdd);
    }
    grad.drawInBezierPath_angle(&ring, angle);
}

pub(crate) fn draw_neon_backdrop(view: &NSView, bounds: NSRect) {
    use crate::theme::*;
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let flat = reduce_transparency() || increase_contrast();
    let w = bounds.size.width;
    let h = bounds.size.height;

    if flat {
        themed(if dark { INK } else { PAPER }, 1.0).setFill();
        NSBezierPath::bezierPathWithRect(bounds).fill();
    } else if dark {
        // Deep obsidian studio canvas so elevated smoked-glass cards read with crisp separation.
        let bottom = mix_rgb(INK, INK_2, 0.45);
        if let Some(base) = gradient(&[(INK, 1.0), (bottom, 1.0)]) {
            base.drawInRect_angle(bounds, 90.0);
        } else {
            themed(INK, 1.0).setFill();
            NSBezierPath::bezierPathWithRect(bounds).fill();
        }
        // Subtle cool studio top ambient bloom (<= 6.5%).
        let sheen = mix_rgb(CYAN, VIOLET, 0.50);
        draw_radial_field(sheen, 0.062, NSPoint::new(w * 0.50, 0.0), w.max(h) * 0.56);
    } else {
        // Clean pearl-alabaster studio canvas so elevated porcelain cards lift cleanly.
        let top = mix_rgb(PAPER, PURE_WHITE, 0.18);
        let bottom = mix_rgb(PAPER, INK, 0.042);
        if let Some(base) = gradient(&[(top, 1.0), (bottom, 1.0)]) {
            base.drawInRect_angle(bounds, 90.0);
        } else {
            themed(PAPER, 1.0).setFill();
            NSBezierPath::bezierPathWithRect(bounds).fill();
        }
        // Single ultra-subtle cool top ambient light bloom (<= 3.8%).
        let sheen = mix_rgb(CYAN, VIOLET, 0.45);
        draw_radial_field(sheen, 0.036, NSPoint::new(w * 0.50, 0.0), w.max(h) * 0.60);
    }

    // Ultra-delicate pearlescent glass specular hairline along the top window edge.
    let edge_alpha = if dark { 0.30 } else { 0.26 };
    if let Some(bar) = gradient(&[
        (PURE_WHITE, if dark { 0.03 } else { 0.0 }),
        (CYAN, edge_alpha * 0.85),
        (VIOLET, edge_alpha),
        (CYAN, edge_alpha * 0.80),
        (PURE_WHITE, if dark { 0.03 } else { 0.0 }),
    ]) {
        bar.drawInRect_angle(rect(0.0, 0.0, w, 1.5), 0.0);
    }
    if !flat {
        themed(PURE_WHITE, if dark { 0.08 } else { 0.42 }).setFill();
        NSBezierPath::bezierPathWithRect(rect(0.0, 1.5, w, 0.5)).fill();
    }
    NSGraphicsContext::restoreGraphicsState_class();
}

fn draw_radial_field(color: crate::theme::Rgb, alpha: f64, center: NSPoint, radius: f64) {
    if radius <= 1.0 {
        return;
    }
    if let Some(grad) = gradient(&[(color, alpha), (color, alpha * 0.45), (color, 0.0)]) {
        grad.drawFromCenter_radius_toCenter_radius_options(
            center,
            0.0,
            center,
            radius,
            NSGradientDrawingOptions::empty(),
        );
    }
}

/// Glossy 3D cylindrical glass meter (recessed neutral track, refined cyan->indigo->rose fill, specular streak).
pub(crate) fn draw_3d_spectrum_bar(bounds: NSRect, fraction: f64, dark: bool) {
    use crate::theme::*;
    let w = bounds.size.width;
    let h = bounds.size.height;
    if w <= 8.0 || h <= 2.0 {
        return;
    }
    let flat = reduce_transparency();
    let r = h / 2.0;
    let track_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(bounds, r, r);

    // 1. Recessed neutral 3D glass channel track.
    NSGraphicsContext::saveGraphicsState_class();
    track_path.addClip();
    themed(
        if dark {
            INK
        } else {
            mix_rgb(INK, PAPER, 0.45)
        },
        if dark { 0.54 } else { 0.14 },
    )
    .setFill();
    track_path.fill();
    if !flat {
        stroke_horizontal_line(
            bounds.origin.x + r,
            bounds.origin.x + w - r,
            bounds.origin.y + 0.6,
            1.0,
            &themed(INK, if dark { 0.52 } else { 0.16 }),
        );
        stroke_horizontal_line(
            bounds.origin.x + r,
            bounds.origin.x + w - r,
            bounds.origin.y + h - 0.5,
            0.75,
            &themed(PURE_WHITE, if dark { 0.14 } else { 0.78 }),
        );
    }
    NSGraphicsContext::restoreGraphicsState_class();

    let share = fraction.clamp(0.0, 1.0);
    if share <= 0.0 {
        return;
    }

    // 2. Refined 3D cylindrical studio glass cylinder (cool cyan -> studio indigo -> soft rose).
    let fill_w = (w * share).clamp(h.max(8.0), w);
    let fill_rect = rect(bounds.origin.x, bounds.origin.y, fill_w, h);
    let fill_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(fill_rect, r, r);
    NSGraphicsContext::saveGraphicsState_class();
    fill_path.addClip();
    if let Some(meter_grad) = gradient(&[(CYAN, 1.0), (VIOLET, 1.0), (PINK, 0.96)]) {
        meter_grad.drawInRect_angle(bounds, 0.0);
    }
    if !flat {
        // Curved cylindrical top specular glass reflection.
        let gloss_h = (h * 0.50).max(2.0);
        if let Some(gloss) = gradient(&[(PURE_WHITE, 0.56), (PURE_WHITE, 0.0)]) {
            gloss.drawInRect_angle(
                rect(fill_rect.origin.x, fill_rect.origin.y, fill_w, gloss_h),
                90.0,
            );
        }
        // Subtle cylindrical bottom curvature shade.
        let shade_h = (h * 0.34).max(1.5);
        if let Some(shade) = gradient(&[(INK, 0.0), (INK, 0.26)]) {
            shade.drawInRect_angle(
                rect(
                    fill_rect.origin.x,
                    fill_rect.origin.y + h - shade_h,
                    fill_w,
                    shade_h,
                ),
                90.0,
            );
        }
        // Crisp 0.75 pt specular filament streak along the upper ridge.
        if fill_w > h + 4.0 {
            stroke_horizontal_line(
                fill_rect.origin.x + r,
                fill_rect.origin.x + fill_w - r,
                fill_rect.origin.y + 1.1,
                0.75,
                &themed(PURE_WHITE, 0.72),
            );
        }
    }
    NSGraphicsContext::restoreGraphicsState_class();
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = Cell<f64>]
    pub(crate) struct SpectrumMeter;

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
            draw_3d_spectrum_bar(self.bounds(), self.ivars().get(), is_dark(self));
        }
    }
);

impl SpectrumMeter {
    pub(crate) fn new(frame: NSRect, mtm: MainThreadMarker) -> Retained<Self> {
        unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(Cell::new(0.0))), initWithFrame: frame]
        }
    }

    pub(crate) fn set_fraction(&self, fraction: f64) {
        self.ivars().set(fraction.clamp(0.0, 1.0));
        self.setNeedsDisplay(true);
    }
}

/// Attach a hover `NSTrackingArea` covering the view's visible rect.
pub(crate) fn attach_hover_tracking(view: &NSView) {
    let area = unsafe {
        NSTrackingArea::initWithRect_options_owner_userInfo(
            NSTrackingArea::alloc(),
            NSRect::ZERO,
            NSTrackingAreaOptions::MouseEnteredAndExited
                | NSTrackingAreaOptions::ActiveInKeyWindow
                | NSTrackingAreaOptions::InVisibleRect,
            Some(view),
            None,
        )
    };
    view.addTrackingArea(&area);
}

/// Hover feedback: glide to `alpha`, or jump when Reduce Motion is on.
pub(crate) fn glide_alpha(view: &NSView, alpha: f64) {
    if reduce_motion() {
        view.setAlphaValue(alpha);
        return;
    }
    NSAnimationContext::runAnimationGroup(&RcBlock::new(
        |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
            context.as_ref().setDuration(crate::theme::FAST_SECONDS);
            let animator: Retained<objc2::runtime::AnyObject> = msg_send![view, animator];
            let _: () = msg_send![&*animator, setAlphaValue: alpha];
        },
    ));
}

/// Soft slide-up + fade-in for appearing cards/bubbles/notices; instant when hidden or Reduce Motion is on.
pub(crate) fn fade_and_slide(view: &NSView, dy: f64) {
    if !view.window().is_some_and(|window| window.isVisible()) || reduce_motion() {
        return;
    }
    let target = view.frame().origin;
    view.setWantsLayer(true);
    view.setAlphaValue(0.0);
    if dy.abs() > 0.01 {
        view.setFrameOrigin(NSPoint::new(target.x, target.y + dy));
    }
    NSAnimationContext::runAnimationGroup(&RcBlock::new(
        |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
            context.as_ref().setDuration(crate::theme::FADE_SECONDS);
            let animator: Retained<objc2::runtime::AnyObject> = msg_send![view, animator];
            let _: () = msg_send![&*animator, setAlphaValue: 1.0_f64];
            if dy.abs() > 0.01 {
                let _: () = msg_send![&*animator, setFrameOrigin: target];
            }
        },
    ));
}

#[cfg(test)]
mod tests {
    use super::*;

    fn linearize_srgb(channel: f64) -> f64 {
        if channel <= 0.04045 {
            channel / 12.92
        } else {
            ((channel + 0.055) / 1.055).powf(2.4)
        }
    }

    fn relative_luminance(c: crate::theme::Rgb) -> f64 {
        0.2126 * linearize_srgb(c.0)
            + 0.7152 * linearize_srgb(c.1)
            + 0.0722 * linearize_srgb(c.2)
    }

    fn contrast_ratio(a: crate::theme::Rgb, b: crate::theme::Rgb) -> f64 {
        let la = relative_luminance(a);
        let lb = relative_luminance(b);
        let (hi, lo) = if la >= lb { (la, lb) } else { (lb, la) };
        (hi + 0.05) / (lo + 0.05)
    }

    fn composite_over(
        fg: crate::theme::Rgb,
        alpha: f64,
        bg: crate::theme::Rgb,
    ) -> crate::theme::Rgb {
        let a = alpha.clamp(0.0, 1.0);
        crate::theme::Rgb(
            fg.0 * a + bg.0 * (1.0 - a),
            fg.1 * a + bg.1 * (1.0 - a),
            fg.2 * a + bg.2 * (1.0 - a),
        )
    }

    #[test]
    fn theme_text_pairs_meet_wcag_aa_contrast() {
        use crate::theme::*;
        let white = PURE_WHITE;
        let dark_card = mix_rgb(INK_2, PAPER, 0.052);
        let light_card = mix_rgb(PAPER, white, 0.94);
        let glacier = mix_rgb(VIOLET, CYAN, 0.40);
        let dark_notice = composite_over(VIOLET, 0.075, mix_rgb(INK_2, glacier, 0.09));
        let light_notice = composite_over(VIOLET, 0.042, mix_rgb(PAPER, glacier, 0.048));
        let dark_quiet = mix_rgb(INK, INK_2, 0.72);
        let light_quiet = mix_rgb(PAPER, white, 0.56);

        // Primary studio-glossy CTA pills (sapphire-indigo/cerulean & coral-rose stop, rest & pressed).
        let indigo_a = mix_rgb(VIOLET, INK, 0.36);
        let indigo_b = mix_rgb(CYAN, INK, 0.42);
        let rose_a = mix_rgb(PINK, INK, 0.28);
        let rose_b = mix_rgb(mix_rgb(PINK, ORANGE, 0.28), INK, 0.32);
        for stop in [
            indigo_a,
            mix_rgb(indigo_a, indigo_b, 0.45),
            indigo_b,
            mix_rgb(indigo_a, INK, 0.14),
            mix_rgb(indigo_b, INK, 0.14),
            rose_a,
            mix_rgb(rose_a, rose_b, 0.45),
            rose_b,
            mix_rgb(rose_a, INK, 0.14),
            mix_rgb(rose_b, INK, 0.14),
        ] {
            assert!(
                contrast_ratio(white, stop) >= 4.5,
                "white label on primary studio-glossy button gradient must meet WCAG AA"
            );
        }

        // Calm emerald copy/ready checkmark & coral-rose error status badges.
        let light_ok = mix_rgb(LIME, INK, 0.38);
        let dark_ok = mix_rgb(LIME, PAPER, 0.22);
        let light_err = mix_rgb(PINK, INK, 0.30);
        let dark_err = mix_rgb(PINK, PAPER, 0.24);
        let light_user_bg = composite_over(glacier, 0.088, mix_rgb(PAPER, white, 0.88));
        let dark_user_bg = composite_over(VIOLET, 0.13, mix_rgb(INK_2, glacier, 0.18));
        assert!(
            contrast_ratio(light_ok, light_user_bg) >= 4.5,
            "light status-ok checkmark on light bubble must meet WCAG AA"
        );
        assert!(
            contrast_ratio(dark_ok, dark_user_bg) >= 4.5,
            "dark status-ok checkmark on dark bubble must meet WCAG AA"
        );
        assert!(
            contrast_ratio(light_err, light_card) >= 4.5,
            "light error badge on light card must meet WCAG AA"
        );
        assert!(
            contrast_ratio(dark_err, dark_card) >= 4.5,
            "dark error badge on dark card must meet WCAG AA"
        );

        // Notice pill & quiet voice strip contrast in Light and Dark.
        assert!(
            contrast_ratio(INK, light_notice) >= 4.5,
            "ink text on light notice pill must meet WCAG AA"
        );
        assert!(
            contrast_ratio(PAPER, dark_notice) >= 4.5,
            "paper text on dark notice pill must meet WCAG AA"
        );
        assert!(
            contrast_ratio(INK, light_quiet) >= 4.5,
            "ink text on light quiet strip must meet WCAG AA"
        );
        assert!(
            contrast_ratio(PAPER, dark_quiet) >= 4.5,
            "paper text on dark quiet strip must meet WCAG AA"
        );

        // Link color on light & dark cards.
        let light_link = mix_rgb(VIOLET, INK, 0.34);
        let dark_link = mix_rgb(CYAN, PAPER, 0.24);
        assert!(
            contrast_ratio(light_link, PAPER) >= 4.5,
            "light link on paper must meet WCAG AA"
        );
        assert!(
            contrast_ratio(light_link, light_card) >= 4.5,
            "light link on porcelain card must meet WCAG AA"
        );
        assert!(
            contrast_ratio(dark_link, INK) >= 4.5,
            "dark link on ink must meet WCAG AA"
        );
        assert!(
            contrast_ratio(dark_link, dark_card) >= 4.5,
            "dark link on smoked obsidian card must meet WCAG AA"
        );

        // Body text on calm light/dark studio canvas & user/assistant cards.
        let light_canvas_tint = composite_over(mix_rgb(CYAN, VIOLET, 0.45), 0.04, PAPER);
        assert!(
            contrast_ratio(INK, light_canvas_tint) >= 4.5,
            "ink text on studio light canvas must meet WCAG AA"
        );
        assert!(
            contrast_ratio(INK, light_user_bg) >= 4.5,
            "ink text on light glacier user bubble must meet WCAG AA"
        );
        assert!(
            contrast_ratio(PAPER, dark_user_bg) >= 4.5,
            "paper text on dark obsidian user bubble must meet WCAG AA"
        );
        assert!(
            contrast_ratio(PAPER, dark_card) >= 4.5,
            "paper text on dark obsidian assistant bubble must meet WCAG AA"
        );

        // Inline code pills in Light and Dark.
        let light_code = composite_over(mix_rgb(INK, VIOLET, 0.35), 0.08, light_card);
        let dark_code = composite_over(mix_rgb(PAPER, CYAN, 0.35), 0.13, dark_card);
        assert!(
            contrast_ratio(INK, light_code) >= 4.5,
            "ink text on light inline code pill must meet WCAG AA"
        );
        assert!(
            contrast_ratio(PAPER, dark_code) >= 4.5,
            "paper text on dark inline code pill must meet WCAG AA"
        );

        // NeonTabBar inactive & active labels on recessed track in Light & Dark.
        let light_track = mix_rgb(PAPER, INK, 0.055);
        let dark_track = mix_rgb(INK, INK_2, 0.30);
        let light_tab_idle = composite_over(INK, 0.74, light_track);
        let dark_tab_idle = composite_over(PAPER, 0.80, dark_track);
        assert!(
            contrast_ratio(light_tab_idle, light_track) >= 4.5,
            "light inactive tab label on recessed track must meet WCAG AA"
        );
        assert!(
            contrast_ratio(dark_tab_idle, dark_track) >= 4.5,
            "dark inactive tab label on recessed track must meet WCAG AA"
        );
    }
}
