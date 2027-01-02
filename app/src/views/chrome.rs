//! Window chrome, app/menu-bar emblems, root `Canvas`, scroll helpers, and `DropzoneOverlay`.

use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{AnyObject, ProtocolObject};
use objc2::{
    AllocAnyThread, ClassType, DefinedClass, MainThreadMarker, MainThreadOnly, Message,
    define_class, msg_send,
};
use objc2_app_kit::*;
use objc2_foundation::{NSArray, NSPoint, NSRect, NSSize};
use std::cell::{Cell, RefCell};
use std::path::Path;

use super::theme_paint::{
    PURE_WHITE, configured_symbol, draw_gloss_lacquer, draw_gradient_ring, draw_neon_backdrop,
    gradient, increase_contrast, inset_rect, is_dark, link_color, mix_rgb, reduce_motion,
    reduce_transparency, themed,
};
use super::typography::label;
use super::{GAP, INSET, MIN_HEIGHT, MIN_WIDTH, description, dropped_path, rect, string};

pub fn load_app_icon() -> Option<Retained<NSImage>> {
    let bundled = std::env::current_exe()
        .ok()
        .and_then(|exe| Some(exe.parent()?.parent()?.join("Resources/AppIcon.icns")))
        .filter(|p| p.is_file());
    let fallback = Path::new(env!("CARGO_MANIFEST_DIR")).join("Assets/AppIcon.icns");
    let icon_path = bundled.or_else(|| fallback.is_file().then_some(fallback))?;
    let path_str = icon_path.to_str()?;
    NSImage::initWithContentsOfFile(NSImage::alloc(), &string(path_str))
}

pub fn menu_bar_icon(voice_active: bool) -> Retained<NSImage> {
    use objc2::runtime::Bool;

    let handler = RcBlock::new(move |_: NSRect| -> Bool {
        let pt = |x: f64, y: f64| NSPoint::new(x, y);

        // Far solar-lit upper wing + lower scissored tail plume (two-tone template alpha depth)
        NSColor::blackColor().colorWithAlphaComponent(0.56).setFill();
        let far_wing = NSBezierPath::bezierPath();
        far_wing.moveToPoint(pt(9.3, 11.4));
        far_wing.curveToPoint_controlPoint1_controlPoint2(
            pt(4.8, 16.0),
            pt(8.3, 13.8),
            pt(6.7, 15.3),
        );
        far_wing.curveToPoint_controlPoint1_controlPoint2(
            pt(8.1, 10.6),
            pt(5.2, 13.9),
            pt(6.4, 12.1),
        );
        far_wing.closePath();
        far_wing.fill();

        let lower_tail = NSBezierPath::bezierPath();
        lower_tail.moveToPoint(pt(7.7, 6.3));
        lower_tail.curveToPoint_controlPoint1_controlPoint2(
            pt(5.0, 1.8),
            pt(6.6, 4.8),
            pt(5.7, 3.3),
        );
        lower_tail.curveToPoint_controlPoint1_controlPoint2(
            pt(8.7, 5.4),
            pt(6.6, 2.7),
            pt(7.8, 4.0),
        );
        lower_tail.closePath();
        lower_tail.fill();

        // Primary swept hero wing (curved cubic-Bezier prism blade)
        NSColor::blackColor().setFill();
        let hero_wing = NSBezierPath::bezierPath();
        hero_wing.moveToPoint(pt(9.6, 10.8));
        hero_wing.curveToPoint_controlPoint1_controlPoint2(
            pt(1.5, 13.8),
            pt(7.0, 12.7),
            pt(4.3, 13.7),
        );
        hero_wing.curveToPoint_controlPoint1_controlPoint2(
            pt(7.6, 8.7),
            pt(2.6, 11.5),
            pt(4.8, 9.7),
        );
        hero_wing.curveToPoint_controlPoint1_controlPoint2(
            pt(9.6, 10.8),
            pt(8.5, 9.2),
            pt(9.2, 9.9),
        );
        hero_wing.closePath();
        hero_wing.fill();

        // Upper scissored tail plume
        let upper_tail = NSBezierPath::bezierPath();
        upper_tail.moveToPoint(pt(7.4, 6.9));
        upper_tail.curveToPoint_controlPoint1_controlPoint2(
            pt(3.1, 3.2),
            pt(5.8, 5.7),
            pt(4.3, 4.4),
        );
        upper_tail.curveToPoint_controlPoint1_controlPoint2(
            pt(8.4, 5.7),
            pt(5.1, 3.7),
            pt(6.9, 4.5),
        );
        upper_tail.closePath();
        upper_tail.fill();

        // Streamlined crown, continuous curved needle bill, and hovering chest
        let body = NSBezierPath::bezierPath();
        body.moveToPoint(pt(8.9, 11.5));
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(11.5, 12.4),
            pt(9.3, 12.7),
            pt(10.6, 13.1),
        );
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(12.3, 12.4),
            pt(11.8, 12.2),
            pt(12.0, 12.2),
        );
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(14.1, 13.2),
            pt(12.9, 12.7),
            pt(13.5, 13.0),
        );
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(12.1, 11.5),
            pt(13.5, 12.7),
            pt(12.8, 12.1),
        );
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(11.1, 7.6),
            pt(12.4, 10.4),
            pt(12.1, 8.9),
        );
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(7.3, 5.3),
            pt(10.1, 6.3),
            pt(8.8, 5.5),
        );
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(7.2, 7.2),
            pt(7.0, 5.9),
            pt(7.0, 6.5),
        );
        body.curveToPoint_controlPoint1_controlPoint2(
            pt(8.9, 11.5),
            pt(7.6, 8.7),
            pt(8.2, 10.3),
        );
        body.closePath();
        body.fill();

        if voice_active {
            NSColor::blackColor().colorWithAlphaComponent(0.88).setStroke();
            for radius in [2.1_f64, 3.6_f64] {
                let wave = NSBezierPath::bezierPath();
                wave.setLineWidth(1.05);
                wave.setLineCapStyle(NSLineCapStyle::Round);
                wave.appendBezierPathWithArcWithCenter_radius_startAngle_endAngle(
                    pt(13.1, 12.7),
                    radius,
                    -28.0,
                    62.0,
                );
                wave.stroke();
            }
        } else {
            // 4-point Solar Nectar Spark at (15.6, 14.6) — matching v2 master emblem
            let (sx, sy, sr, sw) = (15.6_f64, 14.6_f64, 1.85_f64, 0.55_f64);
            let spark = NSBezierPath::bezierPath();
            spark.moveToPoint(pt(sx, sy + sr));
            spark.lineToPoint(pt(sx + sw, sy + sw));
            spark.lineToPoint(pt(sx + sr, sy));
            spark.lineToPoint(pt(sx + sw, sy - sw));
            spark.lineToPoint(pt(sx, sy - sr));
            spark.lineToPoint(pt(sx - sw, sy - sw));
            spark.lineToPoint(pt(sx - sr, sy));
            spark.lineToPoint(pt(sx - sw, sy + sw));
            spark.closePath();
            spark.fill();
        }
        Bool::YES
    });

    let image: Retained<NSImage> = unsafe {
        msg_send![
            NSImage::class(),
            imageWithSize: NSSize::new(18.0, 18.0),
            flipped: false,
            drawingHandler: &*handler
        ]
    };
    image.setTemplate(true);
    image
}

pub fn workspace_window(
    title: &str,
    width: f64,
    height: f64,
    resizable: bool,
    mtm: MainThreadMarker,
) -> Retained<NSWindow> {
    let mut style = NSWindowStyleMask::Titled
        | NSWindowStyleMask::Closable
        | NSWindowStyleMask::Miniaturizable;
    if resizable {
        style |= NSWindowStyleMask::Resizable;
    }
    let window = unsafe {
        let window = NSWindow::initWithContentRect_styleMask_backing_defer(
            NSWindow::alloc(mtm),
            rect(0.0, 0.0, width, height),
            style,
            NSBackingStoreType::Buffered,
            false,
        );
        window.setReleasedWhenClosed(false);
        window
    };
    if resizable {
        window.setContentMinSize(NSSize::new(MIN_WIDTH, MIN_HEIGHT));
    }
    window.setTitle(&string(title));
    window.center();
    window
}

/// Seamless transparent neon titlebar so macOS traffic lights float directly over `NeonCanvas`
/// and the top specular hairline. Reserve `TITLEBAR_INSET` (28–30 pt) above window content.
pub(crate) fn style_neon_window(window: &NSWindow) {
    let style = window.styleMask() | NSWindowStyleMask::FullSizeContentView;
    window.setStyleMask(style);
    window.setTitlebarAppearsTransparent(true);
    window.setTitleVisibility(NSWindowTitleVisibility::Hidden);
    window.setMovableByWindowBackground(true);
}

pub fn show_window(window: &NSWindow, mtm: MainThreadMarker) {
    let app = NSApplication::sharedApplication(mtm);
    if !app.isActive() {
        #[allow(deprecated)]
        app.activateIgnoringOtherApps(true);
    }
    if window.isMiniaturized() {
        window.deminiaturize(None);
    }
    if let Some(sheet) = window.attachedSheet() {
        window.orderFront(None);
        sheet.makeKeyAndOrderFront(None);
    } else {
        window.makeKeyAndOrderFront(None);
    }
}

/// Place a secondary settings/status window beside the main workspace window,
/// clamping cleanly inside the visible screen bounds.
pub(crate) fn window_origin(workspace: NSRect, size: NSSize, screen: NSRect) -> NSPoint {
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

/// Transparent borderless scrollable `NSScrollView` paired with a flipped `Canvas` document view.
pub(crate) fn flipped_scroll_canvas(
    frame: NSRect,
    a11y: &str,
    mtm: MainThreadMarker,
) -> (Retained<NSScrollView>, Retained<Canvas>) {
    let scroll = NSScrollView::new(mtm);
    scroll.setFrame(frame);
    scroll.setHasVerticalScroller(true);
    scroll.setAutohidesScrollers(true);
    scroll.setBorderType(NSBorderType::NoBorder);
    scroll.setDrawsBackground(false);
    scroll.contentView().setDrawsBackground(false);
    description(&scroll, a11y);
    let doc = Canvas::new(rect(0.0, 0.0, frame.size.width, frame.size.height), mtm);
    scroll.setDocumentView(Some(&doc));
    (scroll, doc)
}

/// Transparent borderless scrollable `NSTextView` shared across secondary settings/status windows.
pub(crate) fn scroll_text_view(
    frame: NSRect,
    editable: bool,
    monospaced: bool,
    mtm: MainThreadMarker,
) -> (Retained<NSScrollView>, Retained<NSTextView>) {
    let scroll = NSScrollView::new(mtm);
    scroll.setFrame(frame);
    scroll.setHasVerticalScroller(true);
    scroll.setAutohidesScrollers(true);
    scroll.setBorderType(NSBorderType::NoBorder);
    scroll.setDrawsBackground(false);
    scroll.contentView().setDrawsBackground(false);
    let view = NSTextView::new(mtm);
    let size = scroll.contentSize();
    view.setFrame(rect(0.0, 0.0, size.width, size.height));
    view.setAutoresizingMask(NSAutoresizingMaskOptions::ViewWidthSizable);
    // The text view owns its text container and both stay on the main thread.
    if let Some(container) = unsafe { view.textContainer() } {
        container.setWidthTracksTextView(true);
    }
    let font = if monospaced {
        NSFont::monospacedSystemFontOfSize_weight(12.0, unsafe { NSFontWeightRegular })
    } else {
        NSFont::systemFontOfSize(12.0)
    };
    view.setFont(Some(&font));
    view.setTextColor(Some(&NSColor::labelColor()));
    view.setInsertionPointColor(Some(&link_color()));
    view.setTextContainerInset(NSSize::new(6.0, 4.0));
    view.setRichText(false);
    view.setEditable(editable);
    view.setSelectable(true);
    view.setVerticallyResizable(true);
    view.setDrawsBackground(false);
    scroll.setDocumentView(Some(&view));
    (scroll, view)
}

#[derive(Default)]
pub struct CanvasState {
    backdrop: bool,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<CanvasState>]
    pub struct Canvas;

    impl Canvas {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            let state = self.ivars().borrow();
            let bounds = self.bounds();
            if bounds.size.width <= 0.0 || bounds.size.height <= 0.0 {
                return;
            }
            if state.backdrop {
                draw_neon_backdrop(self, bounds);
            }
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(draggingEntered:))]
        fn drag_entered(&self, sender: &ProtocolObject<dyn NSDraggingInfo>) -> NSDragOperation {
            if crate::can_drop() && dropped_path(&sender.draggingPasteboard()).is_some() {
                crate::set_dropzone_visible(true);
                NSDragOperation::Copy
            } else {
                NSDragOperation::None
            }
        }

        #[unsafe(method(draggingExited:))]
        fn drag_exited(&self, _: Option<&ProtocolObject<dyn NSDraggingInfo>>) {
            crate::set_dropzone_visible(false);
        }

        #[unsafe(method(draggingEnded:))]
        fn drag_ended(&self, _: &ProtocolObject<dyn NSDraggingInfo>) {
            crate::set_dropzone_visible(false);
        }

        #[unsafe(method(performDragOperation:))]
        fn drop_file(&self, sender: &ProtocolObject<dyn NSDraggingInfo>) -> bool {
            crate::set_dropzone_visible(false);
            dropped_path(&sender.draggingPasteboard()).is_some_and(crate::drop_file)
        }
    }
);

#[allow(dead_code)]
pub(crate) type NeonCanvas = Canvas;

impl Canvas {
    pub fn new(frame: NSRect, mtm: MainThreadMarker) -> Retained<Self> {
        let state = RefCell::new(CanvasState::default());
        unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: frame] }
    }

    /// Root window canvas with the Studio Glossy backdrop and top specular hairline.
    pub(crate) fn new_backdrop(frame: NSRect, mtm: MainThreadMarker) -> Retained<Self> {
        let state = RefCell::new(CanvasState { backdrop: true });
        unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: frame] }
    }

    #[allow(dead_code)]
    pub(crate) fn enable_neon_backdrop(&self) {
        self.ivars().borrow_mut().backdrop = true;
        self.setNeedsDisplay(true);
    }

    pub fn enable_drop(&self) {
        self.registerForDraggedTypes(&NSArray::from_slice(&[unsafe { NSPasteboardTypeFileURL }]));
    }
}

pub(crate) struct DropzoneOverlayState {
    visible: Cell<bool>,
    icon: Retained<NSImageView>,
    title: Retained<NSTextField>,
    subtitle: Retained<NSTextField>,
}

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = DropzoneOverlayState]
    pub(crate) struct DropzoneOverlay;

    impl DropzoneOverlay {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        // Pass pointer/drag hit testing through to the owning Canvas so NSDraggingDestination never flickers.
        #[unsafe(method(hitTest:))]
        fn hit_test(&self, _: NSPoint) -> *mut NSView {
            std::ptr::null_mut()
        }

        #[unsafe(method(setFrameSize:))]
        fn set_frame_size(&self, size: NSSize) {
            let _: () = unsafe { msg_send![super(self), setFrameSize: size] };
            self.layout_children();
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(viewDidChangeBackingProperties))]
        fn backing_changed(&self) {
            self.setNeedsDisplay(true);
        }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            draw_dropzone_overlay(self);
        }
    }
);

impl DropzoneOverlay {
    pub(crate) fn new(mtm: MainThreadMarker) -> Retained<Self> {
        let icon = NSImageView::new(mtm);
        icon.setImageScaling(NSImageScaling::ScaleProportionallyUpOrDown);
        if let Some(configured) = configured_symbol(
            "arrow.down.doc.fill",
            "Drop file to attach",
            24.0,
            unsafe { NSFontWeightSemibold },
            NSImageSymbolScale::Large,
        ) {
            icon.setImage(Some(&configured));
        }
        icon.setContentTintColor(Some(&link_color()));

        let title = label("Drop file to attach to Ask", 15.0, true, mtm);
        title.setAlignment(NSTextAlignment::Center);
        title.setTextColor(Some(&NSColor::labelColor()));

        let subtitle = label(
            "Images, PDFs, or text documents from approved folders",
            12.0,
            false,
            mtm,
        );
        subtitle.setAlignment(NSTextAlignment::Center);
        subtitle.setTextColor(Some(&NSColor::secondaryLabelColor()));
        subtitle.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);

        let state = DropzoneOverlayState {
            visible: Cell::new(false),
            icon: icon.clone(),
            title: title.clone(),
            subtitle: subtitle.clone(),
        };
        let view: Retained<Self> =
            unsafe { msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO] };
        view.setWantsLayer(true);
        view.setHidden(true);
        view.setAlphaValue(0.0);
        description(&view, "Drop file to attach to Ask");
        view.addSubview(&icon);
        view.addSubview(&title);
        view.addSubview(&subtitle);
        view
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub(crate) fn is_visible(&self) -> bool {
        self.ivars().visible.get()
    }

    pub(crate) fn card_rect_in(bounds: NSRect) -> NSRect {
        let card_w = (bounds.size.width - 48.0)
            .clamp(240.0, 404.0)
            .min((bounds.size.width - 24.0).max(160.0));
        let card_h = 172.0_f64.min((bounds.size.height - 40.0).max(120.0));
        let x = ((bounds.size.width - card_w) / 2.0).floor().max(12.0);
        let y = ((bounds.size.height - card_h) / 2.0).floor().max(12.0);
        rect(x, y, card_w, card_h)
    }

    fn layout_children(&self) {
        let bounds = self.bounds();
        let card = Self::card_rect_in(bounds);
        let state = self.ivars();
        let cx = card.origin.x + card.size.width / 2.0;
        let inner_w = (card.size.width - 44.0).max(120.0);
        let content_top = card.origin.y + ((card.size.height - 102.0) / 2.0).max(16.0);
        state
            .icon
            .setFrame(rect((cx - 18.0).floor(), content_top + 6.0, 36.0, 36.0));
        state.title.setFrame(rect(
            card.origin.x + 22.0,
            content_top + 56.0,
            inner_w,
            22.0,
        ));
        state.subtitle.setFrame(rect(
            card.origin.x + 22.0,
            content_top + 80.0,
            inner_w,
            18.0,
        ));
    }

    pub(crate) fn set_visible(&self, visible: bool, animate: bool) {
        let prev = self.ivars().visible.replace(visible);
        if prev == visible && self.isHidden() == !visible {
            return;
        }
        let can_animate = animate
            && !reduce_motion()
            && self.window().is_some_and(|w| w.isVisible());
        if visible {
            self.layout_children();
            self.setHidden(false);
            self.setNeedsDisplay(true);
            if can_animate {
                NSAnimationContext::runAnimationGroup(&RcBlock::new(
                    |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
                        context.as_ref().setDuration(crate::theme::FAST_SECONDS);
                        let animator: Retained<AnyObject> = msg_send![self, animator];
                        let _: () = msg_send![&*animator, setAlphaValue: 1.0_f64];
                    },
                ));
            } else {
                self.setAlphaValue(1.0);
            }
        } else if can_animate {
            let anim_overlay = self.retain();
            let done_overlay = self.retain();
            NSAnimationContext::runAnimationGroup_completionHandler(
                &RcBlock::new(move |context: std::ptr::NonNull<NSAnimationContext>| unsafe {
                    context.as_ref().setDuration(crate::theme::FAST_SECONDS);
                    let animator: Retained<AnyObject> = msg_send![&*anim_overlay, animator];
                    let _: () = msg_send![&*animator, setAlphaValue: 0.0_f64];
                }),
                Some(&RcBlock::new(move || {
                    if !done_overlay.ivars().visible.get() {
                        done_overlay.setHidden(true);
                    }
                })),
            );
        } else {
            self.setAlphaValue(0.0);
            self.setHidden(true);
        }
    }
}

fn draw_dropzone_overlay(view: &DropzoneOverlay) {
    use crate::theme::*;
    let bounds = view.bounds();
    if bounds.size.width <= 4.0 || bounds.size.height <= 4.0 {
        return;
    }
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let flat = reduce_transparency();
    let contrast = increase_contrast();

    // 1. Frosted studio scrim over the window.
    let scrim = if dark {
        themed(INK, if flat { 0.94 } else { 0.62 })
    } else {
        themed(PAPER, if flat { 0.94 } else { 0.78 })
    };
    scrim.setFill();
    NSBezierPath::bezierPathWithRect(bounds).fill();

    // 2. Centered glossy drop card with opaque frosted fill so background text never bleeds through.
    let card = DropzoneOverlay::card_rect_in(bounds);
    let r = 18.0;
    let card_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    card_path.addClip();
    let base = if dark {
        mix_rgb(INK_2, PAPER, 0.055)
    } else {
        mix_rgb(PAPER, PURE_WHITE, 0.96)
    };
    themed(base, 0.995).setFill();
    card_path.fill();
    if !flat {
        if let Some(tint) = gradient(&[
            (CYAN, if dark { 0.10 } else { 0.055 }),
            (VIOLET, if dark { 0.12 } else { 0.065 }),
        ]) {
            tint.drawInBezierPath_angle(&card_path, 24.0);
        }
        draw_gloss_lacquer(card, r, 1.5, dark, 0.05);
    }
    NSGraphicsContext::restoreGraphicsState_class();

    // 3. Outer subtle rim + inner crisp dashed VIOLET/CYAN dropzone border.
    let outer_a = if contrast {
        0.90
    } else if dark {
        0.34
    } else {
        0.28
    };
    if let Some(grad) = gradient(&[(CYAN, outer_a), (VIOLET, outer_a)]) {
        draw_gradient_ring(card, r, if contrast { 1.8 } else { 1.1 }, &grad, 18.0);
    }
    let dash_rect = inset_rect(card, 10.0, 10.0);
    let dash_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(dash_rect, 11.0, 11.0);
    let pattern: [f64; 2] = [7.0, 5.0];
    unsafe { dash_path.setLineDash_count_phase(pattern.as_ptr(), 2, 0.0) };
    dash_path.setLineCapStyle(NSLineCapStyle::Round);
    dash_path.setLineWidth(if contrast { 2.4 } else { 1.8 });
    let dash_color = if dark {
        themed(
            mix_rgb(CYAN, VIOLET, 0.35),
            if contrast { 0.98 } else { 0.84 },
        )
    } else {
        themed(
            mix_rgb(VIOLET, CYAN, 0.28),
            if contrast { 0.95 } else { 0.78 },
        )
    };
    dash_color.setStroke();
    dash_path.stroke();

    // 4. Glowing circular badge behind the SF Symbol icon.
    let cx = card.origin.x + card.size.width / 2.0;
    let content_top = card.origin.y + ((card.size.height - 102.0) / 2.0).max(16.0);
    let badge_rect = rect((cx - 26.0).floor(), content_top - 2.0, 52.0, 52.0);
    let badge_path = NSBezierPath::bezierPathWithOvalInRect(badge_rect);
    let badge_fill = if dark {
        themed(mix_rgb(CYAN, VIOLET, 0.45), 0.16)
    } else {
        themed(mix_rgb(VIOLET, CYAN, 0.40), 0.11)
    };
    badge_fill.setFill();
    badge_path.fill();
    badge_path.setLineWidth(1.0);
    themed(
        if dark { CYAN } else { VIOLET },
        if contrast { 0.85 } else { 0.38 },
    )
    .setStroke();
    badge_path.stroke();

    NSGraphicsContext::restoreGraphicsState_class();
}
