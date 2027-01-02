//! Floating Studio Glossy segmented tab bar (`NeonTabBar`) with keyboard navigation and sliding pill.

use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{
    AllocAnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send, sel,
};
use objc2_app_kit::*;
use objc2_foundation::{NSRect, NSSize};
use std::cell::RefCell;

use super::surface::{NeonStyle, NeonSurface};
use super::theme_paint::{
    PURE_WHITE, centered_attributed_title, draw_gradient_ring, dynamic_color, dynamic_color_alpha,
    gradient, increase_contrast, inset_rect, is_dark, mix_rgb, reduce_motion, reduce_transparency,
    stroke_horizontal_line, themed,
};
use super::{description, rect, string};

pub(crate) struct NeonTabBarState {
    buttons: Vec<Retained<NSButton>>,
    pill: Retained<NeonSurface>,
    selected: isize,
    hovered: Option<usize>,
    enabled: bool,
}

define_class!(
    #[unsafe(super(NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<NeonTabBarState>]
    pub(crate) struct NeonTabBar;

    impl NeonTabBar {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(acceptsFirstResponder))]
        fn accepts_first_responder(&self) -> bool { true }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let state = self.ivars().borrow();
            draw_neon_tab_track(self, &state);
        }

        #[unsafe(method(setFrameSize:))]
        fn set_frame_size(&self, size: NSSize) {
            let _: () = unsafe { msg_send![super(self), setFrameSize: size] };
            self.layout_segments(false);
        }

        #[unsafe(method(setEnabled:))]
        fn set_enabled_override(&self, enabled: bool) {
            let _: () = unsafe { msg_send![super(self), setEnabled: enabled] };
            {
                let mut state = self.ivars().borrow_mut();
                state.enabled = enabled;
                for button in &state.buttons {
                    button.setEnabled(enabled);
                }
            }
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(selectTab:))]
        fn select_tab(&self, sender: &NSControl) {
            if !self.isEnabled() {
                return;
            }
            let index = sender.tag();
            let changed = {
                let mut state = self.ivars().borrow_mut();
                if index >= 0 && (index as usize) < state.buttons.len() && state.selected != index {
                    state.selected = index;
                    true
                } else {
                    false
                }
            };
            if changed {
                self.layout_segments(true);
                self.sync_button_styles();
                unsafe {
                    self.sendAction_to(self.action(), self.target().as_deref());
                }
            }
        }

        #[unsafe(method(keyDown:))]
        fn key_down(&self, event: &NSEvent) {
            if !self.isEnabled() {
                let _: () = unsafe { msg_send![super(self), keyDown: event] };
                return;
            }
            let count = self.ivars().borrow().buttons.len() as isize;
            let current = self.ivars().borrow().selected;
            let next = match event.keyCode() {
                123 => (current - 1).rem_euclid(count), // Left arrow
                124 => (current + 1).rem_euclid(count), // Right arrow
                _ => {
                    let _: () = unsafe { msg_send![super(self), keyDown: event] };
                    return;
                }
            };
            if next != current {
                self.ivars().borrow_mut().selected = next;
                self.layout_segments(true);
                self.sync_button_styles();
                unsafe {
                    self.sendAction_to(self.action(), self.target().as_deref());
                }
            }
        }

        #[unsafe(method(mouseMoved:))]
        fn mouse_moved(&self, event: &NSEvent) {
            if reduce_motion() || !self.isEnabled() {
                return;
            }
            let point = self.convertPoint_fromView(event.locationInWindow(), None);
            let hovered = self.segment_index_at(point.x);
            let mut state = self.ivars().borrow_mut();
            if state.hovered != hovered {
                state.hovered = hovered;
                drop(state);
                NSView::setNeedsDisplay(self, true);
            }
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            let mut state = self.ivars().borrow_mut();
            if state.hovered.take().is_some() {
                drop(state);
                NSView::setNeedsDisplay(self, true);
            }
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.sync_button_styles();
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            NSView::setNeedsDisplay(self, true);
        }
    }
);

impl NeonTabBar {
    pub(crate) fn new(
        labels: &[&str],
        tag: isize,
        target: &AnyObject,
        mtm: MainThreadMarker,
    ) -> Retained<Self> {
        let pill = NeonSurface::new(NeonStyle::TabPill, 13.0, mtm);
        let state = RefCell::new(NeonTabBarState {
            buttons: Vec::with_capacity(labels.len()),
            pill: pill.clone(),
            selected: 0,
            hovered: None,
            enabled: true,
        });
        let bar: Retained<Self> =
            unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO] };
        bar.setTag(tag);
        unsafe {
            bar.setTarget(Some(target));
            bar.setAction(Some(sel!(action:)));
        }
        bar.addSubview(&pill);
        let mut buttons = Vec::with_capacity(labels.len());
        for (index, title) in labels.iter().enumerate() {
            let btn = NSButton::new(mtm);
            btn.setBordered(false);
            btn.setTitle(&string(title));
            btn.setTag(index as isize);
            description(&btn, title);
            unsafe {
                btn.setTarget(Some(bar.as_ref()));
                btn.setAction(Some(sel!(selectTab:)));
            }
            bar.addSubview(&btn);
            buttons.push(btn);
        }
        bar.ivars().borrow_mut().buttons = buttons;
        let area = unsafe {
            NSTrackingArea::initWithRect_options_owner_userInfo(
                NSTrackingArea::alloc(),
                NSRect::ZERO,
                NSTrackingAreaOptions::MouseEnteredAndExited
                    | NSTrackingAreaOptions::MouseMoved
                    | NSTrackingAreaOptions::ActiveInKeyWindow
                    | NSTrackingAreaOptions::InVisibleRect,
                Some(bar.as_ref()),
                None,
            )
        };
        bar.addTrackingArea(&area);
        bar.sync_button_styles();
        bar
    }

    #[allow(non_snake_case)]
    pub(crate) fn selectedSegment(&self) -> isize {
        self.ivars().borrow().selected
    }

    #[allow(non_snake_case)]
    pub(crate) fn setSelectedSegment(&self, index: isize) {
        let mut state = self.ivars().borrow_mut();
        if index >= 0 && (index as usize) < state.buttons.len() {
            state.selected = index;
            drop(state);
            self.layout_segments(false);
            self.sync_button_styles();
            NSView::setNeedsDisplay(self, true);
        }
    }

    fn segment_rects_for(bounds: NSRect, buttons: &[Retained<NSButton>]) -> Vec<NSRect> {
        let count = buttons.len();
        if count == 0 {
            return Vec::new();
        }
        let pad = 3.0;
        let inner_w = (bounds.size.width - 2.0 * pad).max(0.0);
        let inner_h = (bounds.size.height - 2.0 * pad).max(0.0);
        let min_fit: Vec<f64> = buttons
            .iter()
            .map(|b| b.fittingSize().width.ceil())
            .collect();
        let natural: Vec<f64> = min_fit.iter().map(|&w| (w + 12.0).max(36.0)).collect();
        let sum_nat: f64 = natural.iter().sum();
        let sum_min: f64 = min_fit.iter().sum();
        let widths: Vec<f64> = if sum_nat <= inner_w {
            let extra = (inner_w - sum_nat) / count as f64;
            natural.iter().map(|w| w + extra).collect()
        } else if sum_min <= inner_w {
            let extra = (inner_w - sum_min) / count as f64;
            min_fit.iter().map(|w| w + extra).collect()
        } else if sum_min > 0.0 {
            min_fit.iter().map(|w| inner_w * (w / sum_min)).collect()
        } else {
            vec![inner_w / count as f64; count]
        };
        let mut x = pad;
        let mut out = Vec::with_capacity(count);
        for (i, w) in widths.into_iter().enumerate() {
            let seg_w = if i + 1 == count {
                (pad + inner_w - x).max(0.0)
            } else {
                w
            };
            out.push(rect(x, pad, seg_w, inner_h));
            x += seg_w;
        }
        out
    }

    fn segment_index_at(&self, x: f64) -> Option<usize> {
        let state = self.ivars().borrow();
        let rects = Self::segment_rects_for(self.bounds(), &state.buttons);
        rects
            .iter()
            .position(|r| x >= r.origin.x && x <= r.origin.x + r.size.width)
    }

    #[cfg(debug_assertions)]
    pub(crate) fn check_tabs_fit(&self) -> crate::session::Result<()> {
        let state = self.ivars().borrow();
        for button in &state.buttons {
            let actual = button.frame().size;
            let needed = button.fittingSize();
            if actual.width + 0.5 < needed.width {
                return Err(format!(
                    "Tab {:?} needs {:.1} pt width, has {:.1} pt.",
                    button.title(),
                    needed.width,
                    actual.width
                ));
            }
        }
        Ok(())
    }

    fn layout_segments(&self, animate: bool) {
        let (selected, pill, buttons) = {
            let state = self.ivars().borrow();
            (
                state.selected as usize,
                state.pill.clone(),
                state.buttons.clone(),
            )
        };
        if buttons.is_empty() {
            return;
        }
        let rects = Self::segment_rects_for(self.bounds(), &buttons);
        for (button, frame) in buttons.iter().zip(rects.iter()) {
            button.setFrame(*frame);
        }
        let target_frame = rects[selected.min(rects.len() - 1)];
        let can_animate = animate
            && !reduce_motion()
            && self.window().is_some_and(|w| w.isVisible());
        if can_animate {
            NSAnimationContext::runAnimationGroup(&RcBlock::new(
                |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
                    context.as_ref().setDuration(crate::theme::FAST_SECONDS);
                    let animator: Retained<AnyObject> = msg_send![&*pill, animator];
                    let _: () = msg_send![&*animator, setFrame: target_frame];
                },
            ));
        } else {
            pill.setFrame(target_frame);
        }
        pill.setNeedsDisplay(true);
    }

    fn sync_button_styles(&self) {
        let state = self.ivars().borrow();
        let active_font = NSFont::systemFontOfSize_weight(13.0, unsafe { NSFontWeightSemibold });
        let idle_font = NSFont::systemFontOfSize_weight(13.0, unsafe { NSFontWeightMedium });
        let active_color = dynamic_color(crate::theme::INK, crate::theme::PAPER, 1.0);
        let idle_color = dynamic_color_alpha((crate::theme::INK, 0.74), (crate::theme::PAPER, 0.80));
        for (i, button) in state.buttons.iter().enumerate() {
            let is_active = i as isize == state.selected;
            button.setState(if is_active {
                NSControlStateValueOn
            } else {
                NSControlStateValueOff
            });
            let title = button.title().to_string();
            let font = if is_active { &active_font } else { &idle_font };
            let color = if is_active { &active_color } else { &idle_color };
            let attributed = centered_attributed_title(&title, font, color);
            button.setAttributedTitle(&attributed);
        }
    }
}

fn draw_neon_tab_track(bar: &NeonTabBar, state: &NeonTabBarState) {
    use crate::theme::*;
    let bounds = bar.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(bar);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let track_rect = inset_rect(bounds, 0.5, 0.5);
    let r = (track_rect.size.height / 2.0).min(16.0);
    let track_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(track_rect, r, r);

    // 1. Recessed glossy neutral pill channel.
    NSGraphicsContext::saveGraphicsState_class();
    track_path.addClip();
    let fill = if dark {
        themed(mix_rgb(INK, INK_2, 0.30), if flat { 0.96 } else { 0.82 })
    } else {
        themed(mix_rgb(PAPER, INK, 0.055), if flat { 0.96 } else { 0.88 })
    };
    fill.setFill();
    track_path.fill();

    if !flat {
        stroke_horizontal_line(
            track_rect.origin.x + r,
            track_rect.origin.x + track_rect.size.width - r,
            track_rect.origin.y + 1.0,
            1.25,
            &themed(INK, if dark { 0.60 } else { 0.09 }),
        );
        stroke_horizontal_line(
            track_rect.origin.x + r,
            track_rect.origin.x + track_rect.size.width - r,
            track_rect.origin.y + track_rect.size.height - 1.0,
            1.0,
            &themed(PURE_WHITE, if dark { 0.13 } else { 0.88 }),
        );

        // Subtle hover highlight pill on inactive hovered segment.
        if let Some(idx) = state.hovered
            && idx as isize != state.selected
            && state.enabled
        {
            let rects = NeonTabBar::segment_rects_for(bounds, &state.buttons);
            if let Some(seg) = rects.get(idx).copied() {
                let sr = (seg.size.height / 2.0).min(13.0);
                let hp = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(seg, sr, sr);
                themed(PURE_WHITE, if dark { 0.07 } else { 0.50 }).setFill();
                hp.fill();
            }
        }
    }
    NSGraphicsContext::restoreGraphicsState_class();

    // 2. Crisp neutral glass hairline rim around the recessed channel.
    let bw = if contrast { 1.6 } else { 1.0 };
    let rim_color = if dark {
        PURE_WHITE
    } else {
        mix_rgb(INK, PAPER, 0.52)
    };
    let border_alpha = if contrast {
        0.78
    } else if dark {
        0.13
    } else {
        0.22
    };
    if let Some(grad) = gradient(&[(rim_color, border_alpha), (rim_color, border_alpha * 0.85)]) {
        draw_gradient_ring(track_rect, r, bw, &grad, 90.0);
    }
    NSGraphicsContext::restoreGraphicsState_class();
}
