use crate::answer_sources::SourcePanel;
use crate::map::{MapExcerpt, Scene, places_button};
use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{AnyObject, ProtocolObject};
use objc2::{
    AllocAnyThread, ClassType, DefinedClass, MainThreadMarker, MainThreadOnly, Message,
    define_class, msg_send, sel,
};
use objc2_app_kit::*;
use objc2_foundation::{
    NSArray, NSAttributedString, NSDictionary, NSMutableAttributedString, NSNumber, NSPoint,
    NSRange, NSRect, NSRectEdge, NSSize, NSString, NSURL,
};
use serde_json::Value;
use std::cell::{Cell, RefCell};
use std::fs;
use std::io::{self, Read};
use std::os::unix::ffi::OsStrExt;
use std::os::unix::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};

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
    use objc2::ClassType;
    use objc2::runtime::Bool;

    let handler = RcBlock::new(move |_: NSRect| -> Bool {
        let pt = |x: f64, y: f64| NSPoint::new(x, y);

        // Far solar-lit upper wing + lower scissored tail plume (two-tone template alpha depth)
        NSColor::blackColor().colorWithAlphaComponent(0.56).setFill();
        let far_wing = NSBezierPath::bezierPath();
        far_wing.moveToPoint(pt(9.3, 11.4));
        far_wing.curveToPoint_controlPoint1_controlPoint2(pt(4.8, 16.0), pt(8.3, 13.8), pt(6.7, 15.3));
        far_wing.curveToPoint_controlPoint1_controlPoint2(pt(8.1, 10.6), pt(5.2, 13.9), pt(6.4, 12.1));
        far_wing.closePath();
        far_wing.fill();

        let lower_tail = NSBezierPath::bezierPath();
        lower_tail.moveToPoint(pt(7.7, 6.3));
        lower_tail.curveToPoint_controlPoint1_controlPoint2(pt(5.0, 1.8), pt(6.6, 4.8), pt(5.7, 3.3));
        lower_tail.curveToPoint_controlPoint1_controlPoint2(pt(8.7, 5.4), pt(6.6, 2.7), pt(7.8, 4.0));
        lower_tail.closePath();
        lower_tail.fill();

        // Primary swept hero wing (curved cubic-Bezier prism blade)
        NSColor::blackColor().setFill();
        let hero_wing = NSBezierPath::bezierPath();
        hero_wing.moveToPoint(pt(9.6, 10.8));
        hero_wing.curveToPoint_controlPoint1_controlPoint2(pt(1.5, 13.8), pt(7.0, 12.7), pt(4.3, 13.7));
        hero_wing.curveToPoint_controlPoint1_controlPoint2(pt(7.6, 8.7), pt(2.6, 11.5), pt(4.8, 9.7));
        hero_wing.curveToPoint_controlPoint1_controlPoint2(pt(9.6, 10.8), pt(8.5, 9.2), pt(9.2, 9.9));
        hero_wing.closePath();
        hero_wing.fill();

        // Upper scissored tail plume
        let upper_tail = NSBezierPath::bezierPath();
        upper_tail.moveToPoint(pt(7.4, 6.9));
        upper_tail.curveToPoint_controlPoint1_controlPoint2(pt(3.1, 3.2), pt(5.8, 5.7), pt(4.3, 4.4));
        upper_tail.curveToPoint_controlPoint1_controlPoint2(pt(8.4, 5.7), pt(5.1, 3.7), pt(6.9, 4.5));
        upper_tail.closePath();
        upper_tail.fill();

        // Streamlined crown, continuous curved needle bill, and hovering chest
        let body = NSBezierPath::bezierPath();
        body.moveToPoint(pt(8.9, 11.5));
        body.curveToPoint_controlPoint1_controlPoint2(pt(11.5, 12.4), pt(9.3, 12.7), pt(10.6, 13.1));
        body.curveToPoint_controlPoint1_controlPoint2(pt(12.3, 12.4), pt(11.8, 12.2), pt(12.0, 12.2));
        body.curveToPoint_controlPoint1_controlPoint2(pt(14.1, 13.2), pt(12.9, 12.7), pt(13.5, 13.0));
        body.curveToPoint_controlPoint1_controlPoint2(pt(12.1, 11.5), pt(13.5, 12.7), pt(12.8, 12.1));
        body.curveToPoint_controlPoint1_controlPoint2(pt(11.1, 7.6), pt(12.4, 10.4), pt(12.1, 8.9));
        body.curveToPoint_controlPoint1_controlPoint2(pt(7.3, 5.3), pt(10.1, 6.3), pt(8.8, 5.5));
        body.curveToPoint_controlPoint1_controlPoint2(pt(7.2, 7.2), pt(7.0, 5.9), pt(7.0, 6.5));
        body.curveToPoint_controlPoint1_controlPoint2(pt(8.9, 11.5), pt(7.6, 8.7), pt(8.2, 10.3));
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
/// and the 3 pt top rainbow strip. Reserve `TITLEBAR_INSET` (28–30 pt) above window content.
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

/// Transparent bordered-free scrollable `NSTextView` shared across secondary settings/status windows.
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

    /// Root window canvas with the Neon Pop-Melt blended rainbow aura and top spectrum bar.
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
        if let Some(base) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string("arrow.down.doc.fill"),
            Some(&string("Drop file to attach")),
        ) {
            let config = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                24.0,
                unsafe { NSFontWeightSemibold },
                NSImageSymbolScale::Large,
            );
            let configured = base.imageWithSymbolConfiguration(&config).unwrap_or(base);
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
        let card_w = (bounds.size.width - 48.0).clamp(240.0, 404.0).min((bounds.size.width - 24.0).max(160.0));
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
    let white = Rgb(1.0, 1.0, 1.0);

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
        mix_rgb(PAPER, white, 0.96)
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
    let outer_a = if contrast { 0.90 } else if dark { 0.34 } else { 0.28 };
    if let Some(grad) = gradient(&[(CYAN, outer_a), (VIOLET, outer_a)]) {
        draw_gradient_ring(card, r, if contrast { 1.8 } else { 1.1 }, &grad, 18.0);
    }
    let dash_rect = rect(
        card.origin.x + 10.0,
        card.origin.y + 10.0,
        (card.size.width - 20.0).max(0.0),
        (card.size.height - 20.0).max(0.0),
    );
    let dash_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(dash_rect, 11.0, 11.0);
    let pattern: [f64; 2] = [7.0, 5.0];
    unsafe { dash_path.setLineDash_count_phase(pattern.as_ptr(), 2, 0.0) };
    dash_path.setLineCapStyle(NSLineCapStyle::Round);
    dash_path.setLineWidth(if contrast { 2.4 } else { 1.8 });
    let dash_color = if dark {
        themed(mix_rgb(CYAN, VIOLET, 0.35), if contrast { 0.98 } else { 0.84 })
    } else {
        themed(mix_rgb(VIOLET, CYAN, 0.28), if contrast { 0.95 } else { 0.78 })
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

pub(crate) fn draw_neon_backdrop(view: &NSView, bounds: NSRect) {
    use crate::theme::*;
    NSGraphicsContext::saveGraphicsState_class();
    let dark = is_dark(view);
    let flat = reduce_transparency() || increase_contrast();
    let w = bounds.size.width;
    let h = bounds.size.height;
    let white = Rgb(1.0, 1.0, 1.0);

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
        let top = mix_rgb(PAPER, white, 0.18);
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
        (white, if dark { 0.03 } else { 0.0 }),
        (CYAN, edge_alpha * 0.85),
        (VIOLET, edge_alpha),
        (CYAN, edge_alpha * 0.80),
        (white, if dark { 0.03 } else { 0.0 }),
    ]) {
        bar.drawInRect_angle(rect(0.0, 0.0, w, 1.5), 0.0);
    }
    if !flat {
        themed(white, if dark { 0.08 } else { 0.42 }).setFill();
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
        btn.setBordered(false);
        btn.setTitle(&string(""));
        btn.setTag(tag);
        description(&btn, a11y);
        attach_hover_tracking(&btn);
        unsafe {
            btn.setTarget(Some(target));
            btn.setAction(Some(sel!(action:)));
        }
        btn
    }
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

fn card_accent_rgb(accent: CardAccent, dark: bool) -> crate::theme::Rgb {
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

fn card_accent_fg(accent: CardAccent) -> Retained<NSColor> {
    use crate::theme::*;
    match accent {
        CardAccent::Solar => status_ok_color(),
        CardAccent::Accent => link_color(),
        CardAccent::Refusal => status_error_color(),
        CardAccent::Info => dynamic_color(mix_rgb(CYAN, INK, 0.42), mix_rgb(CYAN, PAPER, 0.28), 1.0),
        CardAccent::Waiting => {
            dynamic_color(mix_rgb(ORANGE, INK, 0.44), mix_rgb(YELLOW, PAPER, 0.30), 1.0)
        }
    }
}

pub(crate) struct StarterCardState {
    accent: CardAccent,
    hovered: Cell<bool>,
    icon_view: Retained<NSImageView>,
    title_label: Retained<NSTextField>,
    subtitle_label: Retained<NSTextField>,
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = StarterCardState]
    pub(crate) struct StarterCardButton;

    impl StarterCardButton {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            draw_starter_card(self);
        }

        #[unsafe(method(setFrameSize:))]
        fn set_frame_size(&self, size: NSSize) {
            let _: () = unsafe { msg_send![super(self), setFrameSize: size] };
            self.layout_children();
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            if !self.isEnabled() {
                return;
            }
            self.ivars().hovered.set(true);
            sync_starter_shadow(self, true);
            NSView::setNeedsDisplay(self, true);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            if self.ivars().hovered.replace(false) {
                sync_starter_shadow(self, false);
                NSView::setNeedsDisplay(self, true);
            }
        }

        #[unsafe(method(viewDidMoveToWindow))]
        fn moved_to_window(&self) {
            sync_starter_shadow(self, self.ivars().hovered.get());
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            sync_starter_shadow(self, self.ivars().hovered.get());
            NSView::setNeedsDisplay(self, true);
        }
    }
);

impl StarterCardButton {
    pub(crate) fn new(
        title: &str,
        subtitle: &str,
        symbol_name: &str,
        accent: CardAccent,
        tag: isize,
        target: &AnyObject,
        mtm: MainThreadMarker,
    ) -> Retained<Self> {
        let icon_view = NSImageView::new(mtm);
        icon_view.setImageScaling(NSImageScaling::ScaleProportionallyDown);
        if let Some(base) = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string(symbol_name),
            Some(&string(title)),
        ) {
            let cfg = NSImageSymbolConfiguration::configurationWithPointSize_weight_scale(
                14.0,
                unsafe { NSFontWeightSemibold },
                NSImageSymbolScale::Medium,
            );
            let configured = base.imageWithSymbolConfiguration(&cfg).unwrap_or(base);
            icon_view.setImage(Some(&configured));
        }
        icon_view.setContentTintColor(Some(&card_accent_fg(accent)));

        let title_label = label(title, 12.5, true, mtm);
        title_label.setTextColor(Some(&NSColor::labelColor()));
        title_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        title_label.setToolTip(Some(&string(title)));

        let subtitle_label = label(subtitle, 11.0, false, mtm);
        subtitle_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        subtitle_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        subtitle_label.setToolTip(Some(&string(subtitle)));

        let state = StarterCardState {
            accent,
            hovered: Cell::new(false),
            icon_view: icon_view.clone(),
            title_label: title_label.clone(),
            subtitle_label: subtitle_label.clone(),
        };
        let card: Retained<Self> = unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO]
        };
        card.setBordered(false);
        card.setTitle(&string(""));
        card.setTag(tag);
        card.setWantsLayer(true);
        card.addSubview(&icon_view);
        card.addSubview(&title_label);
        card.addSubview(&subtitle_label);
        description(&card, &format!("{title}. {subtitle}"));
        card.setToolTip(Some(&string(&format!("{title} — {subtitle}"))));
        attach_hover_tracking(&card);
        sync_starter_shadow(&card, false);
        unsafe {
            card.setTarget(Some(target));
            card.setAction(Some(sel!(action:)));
        }
        card
    }

    fn layout_children(&self) {
        let bounds = self.bounds();
        let w = bounds.size.width;
        let h = bounds.size.height;
        let state = self.ivars();
        let badge_size = 30.0;
        let badge_x = 12.0;
        let badge_y = ((h - badge_size) / 2.0).floor().max(8.0);
        state
            .icon_view
            .setFrame(rect(badge_x + 6.0, badge_y + 6.0, 18.0, 18.0));
        let text_x = badge_x + badge_size + 10.0;
        let text_w = (w - text_x - 12.0).max(40.0);
        let text_top = ((h - 36.0) / 2.0).floor().max(8.0);
        state.title_label.setFrame(rect(text_x, text_top, text_w, 18.0));
        state
            .subtitle_label
            .setFrame(rect(text_x, text_top + 19.0, text_w, 16.0));
    }
}

fn sync_starter_shadow(view: &StarterCardButton, hovered: bool) {
    use crate::theme::*;
    if reduce_transparency() || increase_contrast() {
        if view.shadow().is_some() {
            view.setShadow(None);
        }
        return;
    }
    let dark = is_dark(view);
    let lifted = hovered && !reduce_motion();
    let shadow = NSShadow::new();
    shadow.setShadowOffset(NSSize::new(0.0, if lifted { -3.0 } else { -2.0 }));
    shadow.setShadowBlurRadius(if lifted { 10.0 } else { 6.5 });
    shadow.setShadowColor(Some(&themed(
        INK,
        if dark {
            if lifted { 0.64 } else { 0.48 }
        } else if lifted {
            0.12
        } else {
            0.065
        },
    )));
    view.setShadow(Some(&shadow));
}

fn draw_starter_card(card: &StarterCardButton) {
    use crate::theme::*;
    let bounds = card.bounds();
    if bounds.size.width <= 8.0 || bounds.size.height <= 8.0 {
        return;
    }
    let state = card.ivars();
    let hovered = state.hovered.get();
    let pressed = card.isHighlighted();
    let dark = is_dark(card);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let accent = card_accent_rgb(state.accent, dark);
    let white = Rgb(1.0, 1.0, 1.0);

    NSGraphicsContext::saveGraphicsState_class();
    let card_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let r = 14.0_f64.min(card_rect.size.height / 2.0);
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    let base = if dark {
        let n = mix_rgb(INK_2, white, if pressed { 0.04 } else if hovered { 0.09 } else { 0.055 });
        mix_rgb(n, accent, if hovered { 0.10 } else { 0.04 })
    } else {
        let n = mix_rgb(PAPER, white, if pressed { 0.65 } else if hovered { 0.96 } else { 0.88 });
        mix_rgb(n, accent, if hovered { 0.06 } else { 0.02 })
    };
    themed(base, if flat { 0.99 } else { 0.96 }).setFill();
    path.fill();

    if !flat {
        if hovered
            && let Some(wash) = gradient(&[(accent, if dark { 0.14 } else { 0.08 }), (accent, 0.0)])
        {
            wash.drawInBezierPath_angle(&path, 90.0);
        }
        draw_gloss_lacquer(card_rect, r, 1.0, dark, if hovered { 0.04 } else { -0.01 });
    }

    // Soft tinted 30x30 icon well on the left.
    let badge_size = 30.0;
    let badge_y = ((bounds.size.height - badge_size) / 2.0).floor().max(8.0);
    let well_rect = rect(12.0, badge_y, badge_size, badge_size);
    let well_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(well_rect, 9.0, 9.0);
    let well_fill = if dark {
        mix_rgb(INK_2, accent, if hovered { 0.30 } else { 0.22 })
    } else {
        mix_rgb(PAPER, accent, if hovered { 0.18 } else { 0.12 })
    };
    themed(well_fill, 0.98).setFill();
    well_path.fill();
    well_path.setLineWidth(0.85);
    themed(accent, if dark { 0.42 } else { 0.30 }).setStroke();
    well_path.stroke();
    NSGraphicsContext::restoreGraphicsState_class();

    let bw = if contrast { 1.6 } else if hovered { 1.25 } else { 1.0 };
    path.setLineWidth(bw);
    let border = if contrast {
        themed(if dark { PAPER } else { INK }, 0.72)
    } else if hovered {
        themed(accent, if dark { 0.52 } else { 0.42 })
    } else if dark {
        themed(white, 0.14)
    } else {
        themed(mix_rgb(INK, PAPER, 0.45), 0.24)
    };
    border.setStroke();
    path.stroke();
    NSGraphicsContext::restoreGraphicsState_class();
}

/// Centered Studio Glossy empty state for Ask (`⌘N` / empty timeline) with 4 one-click starter cards.
pub(crate) struct AskWelcomeView {
    pub(crate) scroll: Retained<NSScrollView>,
    document: Retained<Canvas>,
    logo: Retained<NSImageView>,
    headline: Retained<NSTextField>,
    subtitle: Retained<NSTextField>,
    cards: [Retained<StarterCardButton>; 4],
    caption: Retained<NSTextField>,
}

impl AskWelcomeView {
    pub(crate) fn new(
        starter_tags: [isize; 4],
        target: &AnyObject,
        mtm: MainThreadMarker,
    ) -> Self {
        let scroll = NSScrollView::new(mtm);
        scroll.setDrawsBackground(false);
        scroll.setHasVerticalScroller(true);
        scroll.setAutohidesScrollers(true);
        scroll.setBorderType(NSBorderType::NoBorder);
        scroll.contentView().setDrawsBackground(false);
        description(&scroll, "Welcome to Fluxibri");

        let document = Canvas::new(rect(0.0, 0.0, CONTENT, 320.0), mtm);
        scroll.setDocumentView(Some(&document));

        let logo = NSImageView::new(mtm);
        logo.setImageScaling(NSImageScaling::ScaleProportionallyUpOrDown);
        if let Some(icon) = load_app_icon() {
            logo.setImage(Some(&icon));
        }
        document.addSubview(&logo);

        let headline = label("Fluxibri", 19.0, true, mtm);
        headline.setAlignment(NSTextAlignment::Center);
        headline.setTextColor(Some(&NSColor::labelColor()));
        document.addSubview(&headline);

        let subtitle = label(
            "Solar-powered local AI — private on your household hardware.",
            12.5,
            false,
            mtm,
        );
        subtitle.setAlignment(NSTextAlignment::Center);
        subtitle.setTextColor(Some(&NSColor::secondaryLabelColor()));
        subtitle.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        document.addSubview(&subtitle);

        let specs = [
            (
                "Solar & Fleet Status",
                "Live solar, surplus & local devices",
                "sun.max.fill",
                CardAccent::Solar,
                starter_tags[0],
            ),
            (
                "Compare with OpenUI",
                "Visual KPI, bar chart & table",
                "chart.bar.xaxis",
                CardAccent::Accent,
                starter_tags[1],
            ),
            (
                "Check Queued Tasks",
                "Pending & finished background runs",
                "checklist",
                CardAccent::Info,
                starter_tags[2],
            ),
            (
                "Analyze Local File",
                "Attach a PDF, image, or drop file",
                "doc.text.magnifyingglass",
                CardAccent::Waiting,
                starter_tags[3],
            ),
        ];
        let cards = specs.map(|(title, sub, sym, accent, tag)| {
            let card = StarterCardButton::new(title, sub, sym, accent, tag, target, mtm);
            document.addSubview(&card);
            card
        });

        let caption = label("⌘K Command Palette  ·  Drop files anywhere", 11.0, false, mtm);
        caption.setAlignment(NSTextAlignment::Center);
        caption.setTextColor(Some(&NSColor::secondaryLabelColor()));
        document.addSubview(&caption);

        Self {
            scroll,
            document,
            logo,
            headline,
            subtitle,
            cards,
            caption,
        }
    }

    pub(crate) fn set_hidden(&self, hidden: bool) {
        self.scroll.setHidden(hidden);
    }

    pub(crate) fn set_enabled(&self, enabled: bool) {
        for card in &self.cards {
            card.setEnabled(enabled);
        }
    }

    pub(crate) fn layout(&self, frame: NSRect) {
        self.scroll.setFrame(frame);
        let avail_w = frame.size.width.max(200.0);
        let avail_h = frame.size.height.max(80.0);
        let grid_w = avail_w.min(600.0);
        let grid_x = ((avail_w - grid_w) / 2.0).floor().max(0.0);

        let two_col = avail_w >= 460.0;
        let card_gap = if two_col { 12.0 } else { 8.0 };
        let card_h = if two_col { 66.0 } else { 50.0 };
        let rows = if two_col { 2 } else { 4 };
        let grid_h = rows as f64 * card_h + (rows - 1) as f64 * card_gap;

        let logo_size = if two_col { 36.0 } else { 28.0 };
        let header_h = logo_size + 6.0 + 24.0 + 4.0 + 18.0;
        let header_gap = if two_col { 20.0 } else { 10.0 };
        let caption_gap = if two_col { 16.0 } else { 10.0 };
        let caption_h = 16.0;
        let block_h = header_h + header_gap + grid_h + caption_gap + caption_h;
        let top_pad = ((avail_h - block_h) / 2.0).floor().max(6.0);
        let doc_h = (top_pad + block_h + 8.0).max(avail_h);

        self.document.setFrame(rect(0.0, 0.0, avail_w, doc_h));
        let mut y = top_pad;
        self.logo.setFrame(rect(
            ((avail_w - logo_size) / 2.0).floor(),
            y,
            logo_size,
            logo_size,
        ));
        y += logo_size + 6.0;
        self.headline.setFrame(rect(grid_x, y, grid_w, 24.0));
        y += 28.0;
        self.subtitle.setFrame(rect(grid_x, y, grid_w, 18.0));
        y += 18.0 + header_gap;

        if two_col {
            let col_w = ((grid_w - card_gap) / 2.0).floor();
            for (idx, card) in self.cards.iter().enumerate() {
                let col = idx % 2;
                let row = idx / 2;
                let cx = grid_x + col as f64 * (col_w + card_gap);
                let actual_w = if col == 1 {
                    (grid_x + grid_w - cx).max(col_w)
                } else {
                    col_w
                };
                let cy = y + row as f64 * (card_h + card_gap);
                card.setFrame(rect(cx, cy, actual_w, card_h));
            }
        } else {
            for (idx, card) in self.cards.iter().enumerate() {
                let cy = y + idx as f64 * (card_h + card_gap);
                card.setFrame(rect(grid_x, cy, grid_w, card_h));
            }
        }
        y += grid_h + caption_gap;
        self.caption.setFrame(rect(grid_x, y, grid_w, caption_h));
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub(crate) fn check_layout(&self) -> crate::session::Result<()> {
        let doc = self.document.bounds();
        for (i, card) in self.cards.iter().enumerate() {
            let f = card.frame();
            if f.origin.x < -0.5 || f.max().x > doc.size.width + 0.5 || f.size.width < 120.0 {
                return Err(format!("Ask welcome starter card {i} overflowed bounds."));
            }
            for (j, other) in self.cards.iter().enumerate().skip(i + 1) {
                let o = other.frame();
                let overlap_x = f.min().x < o.max().x - 0.5 && o.min().x < f.max().x - 0.5;
                let overlap_y = f.min().y < o.max().y - 0.5 && o.min().y < f.max().y - 0.5;
                if overlap_x && overlap_y {
                    return Err(format!(
                        "Ask welcome starter cards {i} and {j} overlap."
                    ));
                }
            }
        }
        Ok(())
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub(crate) fn card_frames(&self) -> [NSRect; 4] {
        [
            self.cards[0].frame(),
            self.cards[1].frame(),
            self.cards[2].frame(),
            self.cards[3].frame(),
        ]
    }
}

pub(crate) struct ListRowState {
    selected: Cell<bool>,
    hovered: Cell<bool>,
    pill_accent: Option<CardAccent>,
    leading_badge: Option<Retained<NSTextField>>,
    pill_label: Option<Retained<NSTextField>>,
    title_label: Retained<NSTextField>,
    meta_label: Option<Retained<NSTextField>>,
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = ListRowState]
    pub(crate) struct ListRowButton;

    impl ListRowButton {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(drawRect:))]
        fn draw_rect(&self, _: NSRect) {
            draw_list_row(self);
        }

        #[unsafe(method(setFrameSize:))]
        fn set_frame_size(&self, size: NSSize) {
            let _: () = unsafe { msg_send![super(self), setFrameSize: size] };
            self.layout_children();
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            if self.isEnabled() {
                self.ivars().hovered.set(true);
                NSView::setNeedsDisplay(self, true);
            }
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            if self.ivars().hovered.replace(false) {
                NSView::setNeedsDisplay(self, true);
            }
        }

        #[unsafe(method(viewDidChangeEffectiveAppearance))]
        fn appearance_changed(&self) {
            NSView::setNeedsDisplay(self, true);
        }
    }
);

impl ListRowButton {
    /// Two-line selectable conversation list row (title + subtle meta line).
    pub(crate) fn new_conversation(
        title: &str,
        meta: &str,
        selected: bool,
        tag: isize,
        target: &AnyObject,
        mtm: MainThreadMarker,
    ) -> Retained<Self> {
        let title_label = label(title, 12.5, selected, mtm);
        if !selected {
            title_label.setFont(Some(&NSFont::systemFontOfSize_weight(12.5, unsafe {
                NSFontWeightMedium
            })));
        }
        title_label.setTextColor(Some(&NSColor::labelColor()));
        title_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        title_label.setToolTip(Some(&string(title)));

        let meta_label = (!meta.is_empty()).then(|| {
            let field = label(meta, 11.0, false, mtm);
            tabular_digits(&field, 11.0);
            field.setTextColor(Some(&NSColor::secondaryLabelColor()));
            field.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            field
        });

        let state = ListRowState {
            selected: Cell::new(selected),
            hovered: Cell::new(false),
            pill_accent: None,
            leading_badge: None,
            pill_label: None,
            title_label: title_label.clone(),
            meta_label: meta_label.clone(),
        };
        let row: Retained<Self> = unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO]
        };
        row.setBordered(false);
        row.setTitle(&string(""));
        row.setTag(tag);
        row.addSubview(&title_label);
        if let Some(m) = &meta_label {
            row.addSubview(m);
        }
        description(&row, title);
        row.setToolTip(Some(&string(title)));
        attach_hover_tracking(&row);
        unsafe {
            row.setTarget(Some(target));
            row.setAction(Some(sel!(action:)));
        }
        row
    }

    /// Single-line compact task row (`#id` · status pill · task title).
    pub(crate) fn new_task(
        badge: (&str, &str, CardAccent),
        title: &str,
        selected: bool,
        tag: isize,
        target: &AnyObject,
        mtm: MainThreadMarker,
    ) -> Retained<Self> {
        let (id_badge, status_text, status_accent) = badge;
        let leading_badge = label(id_badge, 11.0, true, mtm);
        tabular_digits(&leading_badge, 11.0);
        leading_badge.setTextColor(Some(&NSColor::secondaryLabelColor()));

        let pill_label = label(status_text, 10.5, true, mtm);
        pill_label.setAlignment(NSTextAlignment::Center);
        pill_label.setTextColor(Some(&card_accent_fg(status_accent)));

        let title_label = label(title, 12.0, selected, mtm);
        if !selected {
            title_label.setFont(Some(&NSFont::systemFontOfSize_weight(12.0, unsafe {
                NSFontWeightMedium
            })));
        }
        title_label.setTextColor(Some(&NSColor::labelColor()));
        title_label.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        title_label.setToolTip(Some(&string(title)));

        let state = ListRowState {
            selected: Cell::new(selected),
            hovered: Cell::new(false),
            pill_accent: Some(status_accent),
            leading_badge: Some(leading_badge.clone()),
            pill_label: Some(pill_label.clone()),
            title_label: title_label.clone(),
            meta_label: None,
        };
        let row: Retained<Self> = unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(state)), initWithFrame: NSRect::ZERO]
        };
        row.setBordered(false);
        row.setTitle(&string(""));
        row.setTag(tag);
        row.addSubview(&leading_badge);
        row.addSubview(&pill_label);
        row.addSubview(&title_label);
        description(&row, &format!("{id_badge} {status_text} {title}"));
        row.setToolTip(Some(&string(&format!("{id_badge} · {status_text} · {title}"))));
        attach_hover_tracking(&row);
        unsafe {
            row.setTarget(Some(target));
            row.setAction(Some(sel!(action:)));
        }
        row
    }

    fn layout_children(&self) {
        let bounds = self.bounds();
        let w = bounds.size.width;
        let h = bounds.size.height;
        let state = self.ivars();
        if let (Some(id_field), Some(pill_field)) = (&state.leading_badge, &state.pill_label) {
            let id_w = (id_field.intrinsicContentSize().width.ceil() + 4.0).clamp(32.0, 52.0);
            let pill_w = (pill_field.intrinsicContentSize().width.ceil() + 14.0).clamp(54.0, 96.0);
            let y_mid = ((h - 17.0) / 2.0).floor().max(4.0);
            id_field.setFrame(rect(10.0, y_mid + 0.5, id_w, 16.0));
            let pill_x = 10.0 + id_w + 6.0;
            let pill_h = 18.0;
            let pill_y = ((h - pill_h) / 2.0).floor().max(3.0);
            pill_field.setFrame(rect(pill_x, pill_y + 1.5, pill_w, 15.0));
            let title_x = pill_x + pill_w + 8.0;
            let title_w = (w - title_x - 10.0).max(40.0);
            state.title_label.setFrame(rect(title_x, y_mid, title_w, 17.0));
        } else if let Some(meta) = &state.meta_label {
            let text_w = (w - 20.0).max(40.0);
            let top = ((h - 33.0) / 2.0).floor().max(4.0);
            state.title_label.setFrame(rect(10.0, top, text_w, 17.0));
            meta.setFrame(rect(10.0, top + 17.0, text_w, 15.0));
        } else {
            let text_w = (w - 20.0).max(40.0);
            let y_mid = ((h - 18.0) / 2.0).floor().max(4.0);
            state.title_label.setFrame(rect(10.0, y_mid, text_w, 18.0));
        }
    }
}

fn draw_list_row(row: &ListRowButton) {
    use crate::theme::*;
    let bounds = row.bounds();
    if bounds.size.width <= 6.0 || bounds.size.height <= 6.0 {
        return;
    }
    let state = row.ivars();
    let selected = state.selected.get();
    let hovered = state.hovered.get();
    let dark = is_dark(row);
    let flat = reduce_transparency();
    let contrast = increase_contrast();
    let white = Rgb(1.0, 1.0, 1.0);

    NSGraphicsContext::saveGraphicsState_class();
    let card_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let r = 10.0_f64.min(card_rect.size.height / 2.0);
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);

    if selected {
        NSGraphicsContext::saveGraphicsState_class();
        path.addClip();
        let fill = if dark {
            mix_rgb(INK_2, VIOLET, 0.22)
        } else {
            mix_rgb(PAPER, VIOLET, 0.085)
        };
        themed(fill, if flat { 0.99 } else { 0.96 }).setFill();
        path.fill();
        if !flat {
            if let Some(tint) = gradient(&[
                (CYAN, if dark { 0.12 } else { 0.06 }),
                (VIOLET, if dark { 0.16 } else { 0.09 }),
            ]) {
                tint.drawInBezierPath_angle(&path, 16.0);
            }
            draw_gloss_lacquer(card_rect, r, 1.0, dark, 0.01);
        }
        NSGraphicsContext::restoreGraphicsState_class();

        let bw = if contrast { 1.6 } else { 1.15 };
        if let Some(grad) = gradient(&[
            (CYAN, if contrast { 0.92 } else if dark { 0.58 } else { 0.48 }),
            (VIOLET, if contrast { 0.92 } else if dark { 0.62 } else { 0.52 }),
        ]) {
            draw_gradient_ring(card_rect, r, bw, &grad, 16.0);
        }
    } else if hovered || row.isHighlighted() {
        let wash = if dark {
            themed(white, if row.isHighlighted() { 0.11 } else { 0.065 })
        } else {
            themed(INK, if row.isHighlighted() { 0.07 } else { 0.04 })
        };
        wash.setFill();
        path.fill();
    }

    // Draw compact tinted status pill backdrop for Task rows.
    if let (Some(accent), Some(pill_field)) = (state.pill_accent, &state.pill_label) {
        let pf = pill_field.frame();
        let pill_rect = rect(pf.origin.x, pf.origin.y - 1.5, pf.size.width, 18.0);
        let pr = pill_rect.size.height / 2.0;
        let pill_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(pill_rect, pr, pr);
        let rgb = card_accent_rgb(accent, dark);
        let fill = if dark {
            mix_rgb(INK_2, rgb, 0.24)
        } else {
            mix_rgb(PAPER, rgb, 0.13)
        };
        themed(fill, 0.96).setFill();
        pill_path.fill();
        pill_path.setLineWidth(if contrast { 1.2 } else { 0.85 });
        themed(rgb, if contrast { 0.72 } else if dark { 0.42 } else { 0.30 }).setStroke();
        pill_path.stroke();
    }
    NSGraphicsContext::restoreGraphicsState_class();
}

fn sync_surface_shadow(view: &NSView, state: &NeonSurfaceState) {
    use crate::theme::*;
    if reduce_transparency() || increase_contrast() {
        if view.shadow().is_some() {
            view.setShadow(None);
        }
        return;
    }
    let dark = is_dark(view);
    let lifted = (state.hovered || state.focused) && !reduce_motion();
    let shadow = NSShadow::new();
    match state.style {
        NeonStyle::QuietStrip => {
            if view.shadow().is_some() {
                view.setShadow(None);
            }
            return;
        }
        NeonStyle::TabPill | NeonStyle::NoticePill => {
            shadow.setShadowOffset(NSSize::new(0.0, -1.5));
            shadow.setShadowBlurRadius(if lifted { 7.5 } else { 5.0 });
            let color = if dark {
                themed(INK, if state.style == NeonStyle::TabPill { 0.68 } else { 0.44 })
            } else {
                themed(INK, if state.style == NeonStyle::TabPill { 0.11 } else { 0.065 })
            };
            shadow.setShadowColor(Some(&color));
        }
        _ => {
            shadow.setShadowOffset(NSSize::new(0.0, if lifted { -3.5 } else { -2.5 }));
            shadow.setShadowBlurRadius(if lifted { 12.0 } else { 8.0 });
            let color = if state.focused {
                themed(if dark { CYAN } else { VIOLET }, if dark { 0.28 } else { 0.18 })
            } else if dark {
                themed(INK, if lifted { 0.66 } else { 0.50 })
            } else {
                themed(INK, if lifted { 0.12 } else { 0.07 })
            };
            shadow.setShadowColor(Some(&color));
        }
    }
    view.setShadow(Some(&shadow));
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

    let white = Rgb(1.0, 1.0, 1.0);
    // Subtle studio curvature shading across the lower half so porcelain glass reads as 3D.
    if !dark
        && let Some(depth) = gradient(&[(INK, 0.0), (INK, 0.026)])
    {
        depth.drawInRect_angle(card_rect, 90.0);
    }

    // Curved upper glass lacquer dome across the top ~44% of the surface.
    let edge_y = y0 + (h * 0.44).clamp(10.0, 28.0);
    let sag = (h * 0.08).clamp(2.0, 5.5);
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

    let (top_a, mid_a) = if dark {
        ((0.11 + boost).min(0.24), (0.032 + boost * 0.30).min(0.10))
    } else {
        ((0.88 + boost * 0.25).min(0.96), (0.34 + boost * 0.18).min(0.52))
    };
    if let Some(dome_grad) = gradient(&[(white, top_a), (white, mid_a), (white, 0.0)]) {
        dome_grad.drawInBezierPath_angle(&dome, 90.0);
    }

    let inset_x = (radius * 0.55).max(7.0);
    if w > 2.0 * inset_x + 4.0 {
        // Crisp 1 pt inner top specular glass rim highlight.
        let top_rim = NSBezierPath::bezierPath();
        top_rim.moveToPoint(NSPoint::new(x0 + inset_x, y0 + bw + 0.5));
        top_rim.lineToPoint(NSPoint::new(x0 + w - inset_x, y0 + bw + 0.5));
        top_rim.setLineWidth(1.0);
        themed(white, if dark { (0.24 + boost).min(0.38) } else { 0.96 }).setStroke();
        top_rim.stroke();

        // Subtle 1 pt inner bottom bevel shadow for tactile 3D thickness.
        let bottom_bevel = NSBezierPath::bezierPath();
        bottom_bevel.moveToPoint(NSPoint::new(x0 + inset_x, y0 + h - bw - 0.55));
        bottom_bevel.lineToPoint(NSPoint::new(x0 + w - inset_x, y0 + h - bw - 0.55));
        bottom_bevel.setLineWidth(1.0);
        themed(INK, if dark { 0.50 } else { 0.085 }).setStroke();
        bottom_bevel.stroke();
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
        if dark { INK } else { mix_rgb(INK, PAPER, 0.45) },
        if dark { 0.54 } else { 0.14 },
    )
    .setFill();
    track_path.fill();
    if !flat {
        let top_shadow = NSBezierPath::bezierPath();
        top_shadow.moveToPoint(NSPoint::new(bounds.origin.x + r, bounds.origin.y + 0.6));
        top_shadow.lineToPoint(NSPoint::new(bounds.origin.x + w - r, bounds.origin.y + 0.6));
        top_shadow.setLineWidth(1.0);
        themed(INK, if dark { 0.52 } else { 0.16 }).setStroke();
        top_shadow.stroke();

        let bottom_lip = NSBezierPath::bezierPath();
        bottom_lip.moveToPoint(NSPoint::new(bounds.origin.x + r, bounds.origin.y + h - 0.5));
        bottom_lip.lineToPoint(NSPoint::new(bounds.origin.x + w - r, bounds.origin.y + h - 0.5));
        bottom_lip.setLineWidth(0.75);
        themed(Rgb(1.0, 1.0, 1.0), if dark { 0.14 } else { 0.78 }).setStroke();
        bottom_lip.stroke();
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
        if let Some(gloss) =
            gradient(&[(Rgb(1.0, 1.0, 1.0), 0.56), (Rgb(1.0, 1.0, 1.0), 0.0)])
        {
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
            let streak = NSBezierPath::bezierPath();
            streak.moveToPoint(NSPoint::new(fill_rect.origin.x + r, fill_rect.origin.y + 1.1));
            streak.lineToPoint(NSPoint::new(
                fill_rect.origin.x + fill_w - r,
                fill_rect.origin.y + 1.1,
            ));
            streak.setLineWidth(0.75);
            themed(Rgb(1.0, 1.0, 1.0), 0.72).setStroke();
            streak.stroke();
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
    let white = Rgb(1.0, 1.0, 1.0);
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
    let card_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
    let card_path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);

    // 1. Sleek porcelain (Light) / smoked obsidian (Dark) glass base + calm semantic tint.
    NSGraphicsContext::saveGraphicsState_class();
    card_path.addClip();
    let base_rgb = if dark {
        match state.style {
            NeonStyle::TabPill => mix_rgb(INK_2, white, 0.095),
            NeonStyle::UserBubble => mix_rgb(INK_2, glacier, 0.18),
            NeonStyle::AssistantBubble => mix_rgb(INK_2, PAPER, 0.052),
            NeonStyle::PaletteCard => mix_rgb(INK_2, PAPER, 0.042),
            NeonStyle::QuietStrip => mix_rgb(INK, INK_2, 0.72),
            NeonStyle::NoticePill => mix_rgb(INK_2, glacier, 0.09),
            _ => mix_rgb(INK_2, PAPER, 0.036),
        }
    } else {
        match state.style {
            NeonStyle::TabPill => white,
            NeonStyle::UserBubble => mix_rgb(PAPER, white, 0.88),
            NeonStyle::AssistantBubble => mix_rgb(PAPER, white, 0.94),
            NeonStyle::PaletteCard => mix_rgb(PAPER, white, 0.98),
            NeonStyle::QuietStrip => mix_rgb(PAPER, white, 0.56),
            NeonStyle::NoticePill => mix_rgb(PAPER, glacier, 0.048),
            _ => mix_rgb(PAPER, white, 0.90),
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
            (NeonStyle::UserBubble, true) => Some((
                vec![(VIOLET, 0.13 + boost), (CYAN, 0.075 + boost)],
                90.0,
            )),
            (NeonStyle::UserBubble, false) => Some((
                vec![(glacier, 0.088 + boost), (CYAN, 0.04 + boost)],
                90.0,
            )),
            // Resting porcelain / smoked obsidian glass cards stay pure & calm without loud washes.
            (NeonStyle::AssistantBubble | NeonStyle::Chrome | NeonStyle::PaletteCard, true) => {
                if boost > 0.0 && state.style != NeonStyle::PaletteCard {
                    Some((vec![(mix_rgb(CYAN, VIOLET, 0.5), boost * 1.15), (white, 0.0)], 90.0))
                } else {
                    None
                }
            }
            (NeonStyle::AssistantBubble | NeonStyle::Chrome | NeonStyle::PaletteCard, false) => {
                if state.focused && state.style != NeonStyle::PaletteCard {
                    Some((vec![(glacier, 0.035), (white, 0.0)], 90.0))
                } else {
                    None
                }
            }
            (NeonStyle::QuietStrip, _) => None,
            (NeonStyle::NoticePill, true) => Some((
                vec![(CYAN, 0.065), (VIOLET, 0.075)],
                12.0,
            )),
            (NeonStyle::NoticePill, false) => Some((
                vec![(VIOLET, 0.042), (CYAN, 0.028)],
                12.0,
            )),
            (NeonStyle::TabPill, true) => Some((
                vec![(CYAN, 0.08 + boost), (VIOLET, 0.09 + boost)],
                16.0,
            )),
            (NeonStyle::TabPill, false) => Some((
                vec![(glacier, 0.035 + boost), (white, 0.0)],
                90.0,
            )),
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
            (NeonStyle::Solar, true) => Some((
                vec![(LIME, 0.12 + boost), (CYAN, 0.065)],
                12.0,
            )),
            (NeonStyle::Solar, false) => Some((
                vec![(LIME, 0.07 + boost), (CYAN, 0.032), (white, 0.0)],
                12.0,
            )),
            (NeonStyle::Waiting, true) => Some((
                vec![(YELLOW, 0.12 + boost), (ORANGE, 0.075)],
                14.0,
            )),
            (NeonStyle::Waiting, false) => Some((
                vec![(YELLOW, 0.08 + boost), (ORANGE, 0.038), (white, 0.0)],
                14.0,
            )),
            (NeonStyle::Refusal, true) => Some((
                vec![(PINK, 0.13 + boost), (VIOLET, 0.055)],
                14.0,
            )),
            (NeonStyle::Refusal, false) => Some((
                vec![(PINK, 0.075 + boost), (ORANGE, 0.028), (white, 0.0)],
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

        // Magic UI-inspired luminous specular top-edge glint on focused composer or hovered cards.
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

    // 2. Crisp 2.5 pt ECharts-inspired rounded hairline micro-gauge along the bottom inner edge.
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
        let a = if contrast { 0.98 } else if dark { 0.86 } else { 0.80 };
        (gradient(&[(CYAN, a), (VIOLET, a), (CYAN, a * 0.92)]), 14.0)
    } else if state.hovered
        && !contrast
        && matches!(state.style, NeonStyle::AssistantBubble | NeonStyle::Chrome)
    {
        let a = if dark { 0.42 } else { 0.36 };
        (gradient(&[(CYAN, a * 0.9), (VIOLET, a), (CYAN, a * 0.85)]), 14.0)
    } else {
        match state.style {
            NeonStyle::QuietStrip => {
                if contrast {
                    let c = if dark { PAPER } else { INK };
                    (gradient(&[(c, 0.70), (c, 0.70)]), 90.0)
                } else if dark {
                    let a = if state.hovered { 0.18 } else { 0.11 };
                    (gradient(&[(white, a), (white, a * 0.65)]), 90.0)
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
                    (gradient(&[(white, top_a), (white, bot_a)]), 90.0)
                } else {
                    // Clean cool-slate studio glass hairline.
                    let top_a = (0.22 + hover_bump).min(0.44);
                    let bot_a = (0.34 + hover_bump).min(0.54);
                    (gradient(&[(slate_light, top_a), (slate_light, bot_a)]), 90.0)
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
                (gradient(&[(CYAN, a * 0.9), (VIOLET, a), (CYAN, a * 0.85)]), 14.0)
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
                let a = if contrast { 0.92 } else if dark { 0.54 + hover_bump } else { 0.46 + hover_bump };
                (gradient(&[(LIME, a.min(1.0)), (CYAN, (a * 0.84).min(1.0))]), 14.0)
            }
            NeonStyle::Waiting => {
                let a = if contrast { 0.92 } else if dark { 0.56 + hover_bump } else { 0.48 + hover_bump };
                (gradient(&[(YELLOW, a.min(1.0)), (ORANGE, (a * 0.86).min(1.0))]), 14.0)
            }
            NeonStyle::Refusal => {
                let a = if contrast { 0.92 } else if dark { 0.58 + hover_bump } else { 0.48 + hover_bump };
                (gradient(&[(PINK, a.min(1.0)), (ORANGE, (a * 0.80).min(1.0))]), 14.0)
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
        themed(Rgb(1.0, 1.0, 1.0), if dark { 0.16 } else { 0.14 }).setFill();
        tip.fill();
    }
}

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
        let natural: Vec<f64> = min_fit
            .iter()
            .map(|&w| (w + 12.0).max(36.0))
            .collect();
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
        let paragraph = NSMutableParagraphStyle::new();
        paragraph.setAlignment(NSTextAlignment::Center);
        for (i, button) in state.buttons.iter().enumerate() {
            let is_active = i as isize == state.selected;
            button.setState(if is_active {
                NSControlStateValueOn
            } else {
                NSControlStateValueOff
            });
            let title = button.title();
            let attributed = NSMutableAttributedString::from_nsstring(&title);
            let range = NSRange::new(0, attributed.length());
            let font = if is_active { &active_font } else { &idle_font };
            let color = if is_active { &active_color } else { &idle_color };
            add_attribute(&attributed, unsafe { NSFontAttributeName }, font.as_ref(), range);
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
    let track_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 0.5,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 1.0).max(0.0),
    );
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
        // Subtle inner top recess shadow + bottom specular edge.
        let top_recess = NSBezierPath::bezierPath();
        top_recess.moveToPoint(NSPoint::new(track_rect.origin.x + r, track_rect.origin.y + 1.0));
        top_recess.lineToPoint(NSPoint::new(
            track_rect.origin.x + track_rect.size.width - r,
            track_rect.origin.y + 1.0,
        ));
        top_recess.setLineWidth(1.25);
        themed(INK, if dark { 0.60 } else { 0.09 }).setStroke();
        top_recess.stroke();

        let bottom_lip = NSBezierPath::bezierPath();
        bottom_lip.moveToPoint(NSPoint::new(
            track_rect.origin.x + r,
            track_rect.origin.y + track_rect.size.height - 1.0,
        ));
        bottom_lip.lineToPoint(NSPoint::new(
            track_rect.origin.x + track_rect.size.width - r,
            track_rect.origin.y + track_rect.size.height - 1.0,
        ));
        bottom_lip.setLineWidth(1.0);
        themed(Rgb(1.0, 1.0, 1.0), if dark { 0.13 } else { 0.88 }).setStroke();
        bottom_lip.stroke();

        // Subtle hover highlight pill on inactive hovered segment.
        if let Some(idx) = state.hovered
            && idx as isize != state.selected
            && state.enabled
        {
            let rects = NeonTabBar::segment_rects_for(bounds, &state.buttons);
            if let Some(seg) = rects.get(idx).copied() {
                let sr = (seg.size.height / 2.0).min(13.0);
                let hp = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(seg, sr, sr);
                themed(
                    Rgb(1.0, 1.0, 1.0),
                    if dark { 0.07 } else { 0.50 },
                )
                .setFill();
                hp.fill();
            }
        }
    }
    NSGraphicsContext::restoreGraphicsState_class();

    // 2. Crisp neutral glass hairline rim around the recessed channel.
    let bw = if contrast { 1.6 } else { 1.0 };
    let rim_color = if dark {
        Rgb(1.0, 1.0, 1.0)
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
    let inner_rect = rect(
        bounds.origin.x + inset,
        bounds.origin.y + inset,
        (bounds.size.width - 2.0 * inset).max(0.0),
        (bounds.size.height - 2.0 * inset).max(0.0),
    );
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

pub fn label(text: &str, size: f64, bold: bool, mtm: MainThreadMarker) -> Retained<NSTextField> {
    let field = NSTextField::labelWithString(&string(text), mtm);
    let font = if bold {
        NSFont::systemFontOfSize_weight(size, unsafe { NSFontWeightSemibold })
    } else {
        NSFont::systemFontOfSize(size)
    };
    field.setFont(Some(&font));
    field.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
    field
}

pub fn tabular_digits(field: &NSTextField, size: f64) {
    field.setFont(Some(&NSFont::monospacedDigitSystemFontOfSize_weight(
        size,
        unsafe { NSFontWeightRegular },
    )));
}

pub(crate) fn wrapping_text(text: &str, size: f64, mtm: MainThreadMarker) -> Retained<NSTextField> {
    let field = NSTextField::wrappingLabelWithString(&string(text), mtm);
    field.setFont(Some(&NSFont::systemFontOfSize(size)));
    field.setSelectable(true);
    field.setMaximumNumberOfLines(0);
    field.setLineBreakMode(NSLineBreakMode::ByWordWrapping);
    field
}

fn line_height(field: &NSTextField) -> f64 {
    field
        .font()
        .map_or(16.0, |font| {
            font.ascender() - font.descender() + font.leading().max(0.0)
        })
        .ceil()
}

pub(crate) fn add_attribute(
    attributed: &NSMutableAttributedString,
    key: &objc2_foundation::NSAttributedStringKey,
    value: &AnyObject,
    range: NSRange,
) {
    if range.length == 0 {
        return;
    }
    unsafe { attributed.addAttribute_value_range(key, value, range) };
}

fn inline_font(style: &crate::markdown::InlineStyle, block: &crate::markdown::BlockKind, size: f64) -> Retained<NSFont> {
    let base_size = match block {
        crate::markdown::BlockKind::Heading(1) => 20.0,
        crate::markdown::BlockKind::Heading(2) => 18.0,
        crate::markdown::BlockKind::Heading(3) => 16.5,
        crate::markdown::BlockKind::Heading(4) => 15.0,
        crate::markdown::BlockKind::Heading(5) => 14.5,
        crate::markdown::BlockKind::Heading(_) => size,
        _ => size,
    };
    let weight = if style.bold || matches!(block, crate::markdown::BlockKind::Heading(_)) {
        unsafe { NSFontWeightSemibold }
    } else if style.math {
        unsafe { NSFontWeightMedium }
    } else {
        unsafe { NSFontWeightRegular }
    };
    if style.code {
        let code_size = if matches!(block, crate::markdown::BlockKind::Code) {
            size - 1.5
        } else {
            base_size - 1.0
        };
        return NSFont::monospacedSystemFontOfSize_weight(code_size, weight);
    }
    let font_size = if style.math { base_size + 0.5 } else { base_size };
    let base = NSFont::systemFontOfSize_weight(font_size, weight);
    if style.italic {
        let descriptor = base.fontDescriptor();
        let traits = descriptor.symbolicTraits() | NSFontDescriptorSymbolicTraits::TraitItalic;
        let italic = descriptor.fontDescriptorWithSymbolicTraits(traits);
        if let Some(converted) = NSFont::fontWithDescriptor_size(&italic, font_size) {
            return converted;
        }
    }
    base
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

fn style_color(style: &crate::markdown::InlineStyle, block: &crate::markdown::BlockKind) -> Retained<NSColor> {
    if style.link || style.accent {
        link_color()
    } else if style.secondary
        || matches!(
            block,
            crate::markdown::BlockKind::Quote | crate::markdown::BlockKind::Rule
        )
    {
        NSColor::secondaryLabelColor()
    } else {
        NSColor::labelColor()
    }
}

fn hanging_tab_stop(location: f64) -> Retained<NSTextTab> {
    let options: Retained<NSDictionary<NSTextTabOptionKey, AnyObject>> = NSDictionary::new();
    unsafe {
        NSTextTab::initWithTextAlignment_location_options(
            NSTextTab::alloc(),
            NSTextAlignment::Left,
            location,
            &options,
        )
    }
}

fn paragraph_style(
    kind: &crate::markdown::BlockKind,
    first: bool,
    last: bool,
    prev: Option<&crate::markdown::BlockKind>,
    next: Option<&crate::markdown::BlockKind>,
) -> Retained<NSMutableParagraphStyle> {
    let style = NSMutableParagraphStyle::new();
    style.setLineBreakMode(NSLineBreakMode::ByWordWrapping);
    style.setLineSpacing(3.0);
    let after = |space: f64| if last { 0.0 } else { space };
    match kind {
        crate::markdown::BlockKind::Paragraph => {
            style.setParagraphSpacing(after(8.0));
        }
        crate::markdown::BlockKind::Heading(_) => {
            style.setLineSpacing(1.5);
            style.setParagraphSpacing(after(5.0));
            style.setParagraphSpacingBefore(if first { 0.0 } else { 10.0 });
        }
        crate::markdown::BlockKind::List {
            depth,
            ordered,
            marker_chars,
        } => {
            let indent = 4.0 + *depth as f64 * 16.0;
            let marker_width = if *ordered {
                18.0 + (marker_chars.saturating_sub(3) as f64) * 8.0
            } else {
                16.0
            };
            let head_indent = indent + marker_width;
            style.setFirstLineHeadIndent(indent);
            style.setHeadIndent(head_indent);
            let tab = hanging_tab_stop(head_indent);
            style.setTabStops(Some(&NSArray::from_slice(&[tab.as_ref()])));
            style.setLineSpacing(2.5);
            let next_is_list = matches!(next, Some(crate::markdown::BlockKind::List { .. }));
            style.setParagraphSpacing(after(if next_is_list { 5.0 } else { 9.0 }));
        }
        crate::markdown::BlockKind::Quote => {
            let indent = 4.0;
            let head_indent = 18.0;
            style.setFirstLineHeadIndent(indent);
            style.setHeadIndent(head_indent);
            let tab = hanging_tab_stop(head_indent);
            style.setTabStops(Some(&NSArray::from_slice(&[tab.as_ref()])));
            style.setLineSpacing(2.5);
            let next_is_quote = matches!(next, Some(crate::markdown::BlockKind::Quote));
            style.setParagraphSpacing(after(if next_is_quote { 4.0 } else { 8.0 }));
        }
        crate::markdown::BlockKind::Code => {
            style.setFirstLineHeadIndent(6.0);
            style.setHeadIndent(6.0);
            style.setLineSpacing(1.5);
            let prev_is_code = matches!(prev, Some(crate::markdown::BlockKind::Code));
            let next_is_code = matches!(next, Some(crate::markdown::BlockKind::Code));
            style.setParagraphSpacingBefore(if first || prev_is_code { 0.0 } else { 4.0 });
            style.setParagraphSpacing(after(if next_is_code { 0.0 } else { 8.0 }));
        }
        crate::markdown::BlockKind::Rule => {
            style.setAlignment(NSTextAlignment::Center);
            style.setLineSpacing(0.0);
            style.setParagraphSpacing(after(8.0));
            style.setParagraphSpacingBefore(if first { 0.0 } else { 4.0 });
        }
        crate::markdown::BlockKind::Table => {
            style.setFirstLineHeadIndent(0.0);
            style.setHeadIndent(0.0);
            style.setLineSpacing(1.5);
            let next_is_table = matches!(next, Some(crate::markdown::BlockKind::Table));
            style.setParagraphSpacing(after(if next_is_table { 2.0 } else { 8.0 }));
        }
        crate::markdown::BlockKind::DisplayMath => {
            style.setAlignment(NSTextAlignment::Center);
            style.setParagraphSpacing(after(8.0));
            style.setParagraphSpacingBefore(if first { 0.0 } else { 4.0 });
        }
    }
    style
}

fn plain_attributed(text: &str, size: f64) -> Retained<NSAttributedString> {
    let attributed = NSMutableAttributedString::from_nsstring(&string(text));
    let length = attributed.length();
    if length == 0 {
        return attributed.into_super();
    }
    let all = NSRange::new(0, length);
    let font = NSFont::systemFontOfSize(size);
    let color = NSColor::labelColor();
    let style = NSMutableParagraphStyle::new();
    style.setLineBreakMode(NSLineBreakMode::ByWordWrapping);
    style.setLineSpacing(2.5);
    add_attribute(&attributed, unsafe { NSFontAttributeName }, font.as_ref(), all);
    add_attribute(
        &attributed,
        unsafe { NSForegroundColorAttributeName },
        color.as_ref(),
        all,
    );
    add_attribute(
        &attributed,
        unsafe { NSParagraphStyleAttributeName },
        style.as_ref(),
        all,
    );
    attributed.into_super()
}

fn rich_attributed(text: &str, size: f64) -> Retained<NSAttributedString> {
    let blocks = crate::markdown::parse(text);
    if blocks.is_empty() {
        return NSAttributedString::from_nsstring(&string(""));
    }
    let mut full = String::new();
    struct Piece {
        range: NSRange,
        style: crate::markdown::InlineStyle,
        block: crate::markdown::BlockKind,
    }
    struct Paragraph {
        range: NSRange,
        kind: crate::markdown::BlockKind,
        index: usize,
    }
    let mut pieces: Vec<Piece> = Vec::new();
    let mut paragraphs: Vec<Paragraph> = Vec::new();
    let total_blocks = blocks.len();
    for (index, block) in blocks.iter().enumerate() {
        let start = full.encode_utf16().count();
        for span in &block.spans {
            let location = full.encode_utf16().count();
            full.push_str(&span.text);
            let length = span.text.encode_utf16().count();
            if length > 0 {
                pieces.push(Piece {
                    range: NSRange::new(location, length),
                    style: span.style.clone(),
                    block: block.kind.clone(),
                });
            }
        }
        if index + 1 < total_blocks {
            full.push('\n');
        }
        let end = full.encode_utf16().count();
        if end > start {
            paragraphs.push(Paragraph {
                range: NSRange::new(start, end - start),
                kind: block.kind.clone(),
                index,
            });
        }
    }
    let attributed = NSMutableAttributedString::from_nsstring(&string(&full));
    let length = attributed.length();
    if length == 0 {
        return attributed.into_super();
    }
    let base_font = NSFont::systemFontOfSize(size);
    let base_color = NSColor::labelColor();
    let all = NSRange::new(0, length);
    add_attribute(
        &attributed,
        unsafe { NSFontAttributeName },
        base_font.as_ref(),
        all,
    );
    add_attribute(
        &attributed,
        unsafe { NSForegroundColorAttributeName },
        base_color.as_ref(),
        all,
    );
    for piece in &pieces {
        let font = inline_font(&piece.style, &piece.block, size);
        add_attribute(
            &attributed,
            unsafe { NSFontAttributeName },
            font.as_ref(),
            piece.range,
        );
        let color = style_color(&piece.style, &piece.block);
        add_attribute(
            &attributed,
            unsafe { NSForegroundColorAttributeName },
            color.as_ref(),
            piece.range,
        );
        if piece.style.code {
            let background = dynamic_color_alpha(
                (mix_rgb(crate::theme::INK, crate::theme::VIOLET, 0.35), 0.08),
                (mix_rgb(crate::theme::PAPER, crate::theme::CYAN, 0.35), 0.13),
            );
            add_attribute(
                &attributed,
                unsafe { NSBackgroundColorAttributeName },
                background.as_ref(),
                piece.range,
            );
        } else if piece.style.math {
            let background = dynamic_color_alpha(
                (crate::theme::VIOLET, 0.06),
                (crate::theme::VIOLET, 0.15),
            );
            add_attribute(
                &attributed,
                unsafe { NSBackgroundColorAttributeName },
                background.as_ref(),
                piece.range,
            );
        }
        if piece.style.link {
            let underline = NSNumber::numberWithUnsignedInteger(NSUnderlineStyle::Single.0 as usize);
            add_attribute(
                &attributed,
                unsafe { NSUnderlineStyleAttributeName },
                underline.as_ref(),
                piece.range,
            );
        }
        if piece.style.strike {
            let strike = NSNumber::numberWithUnsignedInteger(NSUnderlineStyle::Single.0 as usize);
            add_attribute(
                &attributed,
                unsafe { NSStrikethroughStyleAttributeName },
                strike.as_ref(),
                piece.range,
            );
        }
    }
    for paragraph in &paragraphs {
        let prev = paragraph
            .index
            .checked_sub(1)
            .and_then(|idx| blocks.get(idx))
            .map(|b| &b.kind);
        let next = blocks.get(paragraph.index + 1).map(|b| &b.kind);
        let style = paragraph_style(
            &paragraph.kind,
            paragraph.index == 0,
            paragraph.index + 1 == total_blocks,
            prev,
            next,
        );
        add_attribute(
            &attributed,
            unsafe { NSParagraphStyleAttributeName },
            style.as_ref(),
            paragraph.range,
        );
    }
    attributed.into_super()
}

/// Non-editable, selectable, transparent `NSTextView` using TextKit 1 (`NSLayoutManager` +
/// `NSTextContainer`) so multi-paragraph Markdown hanging indents and bounding heights are exact.
pub(crate) fn bubble_text_view(mtm: MainThreadMarker) -> Retained<NSTextView> {
    let view = NSTextView::new(mtm);
    view.setEditable(false);
    view.setSelectable(true);
    view.setDrawsBackground(false);
    view.setRichText(true);
    view.setImportsGraphics(false);
    view.setHorizontallyResizable(false);
    view.setVerticallyResizable(false);
    view.setFocusRingType(NSFocusRingType::None);
    view.setTextContainerInset(NSSize::new(0.0, 0.0));
    // Accessing `layoutManager()` initializes TextKit 1 consistently across macOS versions.
    let _ = unsafe { view.layoutManager() };
    if let Some(container) = unsafe { view.textContainer() } {
        container.setLineFragmentPadding(0.0);
        container.setWidthTracksTextView(false);
        container.setContainerSize(NSSize::new(CONTENT, 1_000_000.0));
    }
    view
}

pub(crate) fn set_bubble_text(view: &NSTextView, text: &str, rich: bool, size: f64) {
    let attributed = if rich {
        rich_attributed(text, size)
    } else {
        plain_attributed(text, size)
    };
    if let Some(storage) = unsafe { view.textStorage() } {
        storage.setAttributedString(&attributed);
    }
}

fn measure_text_view_natural_width(view: &NSTextView) -> f64 {
    let (Some(layout), Some(container)) =
        (unsafe { view.layoutManager() }, unsafe { view.textContainer() })
    else {
        return 120.0;
    };
    container.setContainerSize(NSSize::new(1_000_000.0, 1_000_000.0));
    layout.ensureLayoutForTextContainer(&container);
    layout.usedRectForTextContainer(&container).size.width.ceil()
}

pub(crate) fn measure_text_view_height(view: &NSTextView, width: f64) -> f64 {
    let width = width.max(20.0);
    let (Some(layout), Some(container)) =
        (unsafe { view.layoutManager() }, unsafe { view.textContainer() })
    else {
        return 20.0;
    };
    container.setContainerSize(NSSize::new(width, 1_000_000.0));
    layout.ensureLayoutForTextContainer(&container);
    layout
        .usedRectForTextContainer(&container)
        .size
        .height
        .ceil()
        .max(18.0)
}

pub fn wrapping_height(field: &NSTextField, width: f64) -> f64 {
    field.setPreferredMaxLayoutWidth(width);
    let line = line_height(field);
    let measured = field.cell().map_or(line, |cell| {
        cell.cellSizeForBounds(rect(0.0, 0.0, width, 1_000_000.0))
            .height
    });
    measured.max(line).ceil() + 3.0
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

/// Unified human-readable stage title for tool invocations across Ask and Voice.
pub fn tool_stage_label(tool: &str) -> String {
    match tool.trim() {
        "web_search" => "Searching the web".into(),
        "web_fetch" | "browser_open" => "Reading web source".into(),
        "document_read" => "Reading local document".into(),
        "memory_write" | "memory_save" => "Saving to memory".into(),
        "memory_search" | "work_recall" => "Checking saved memory".into(),
        name if name.starts_with("memory_") => "Checking saved memory".into(),
        "power_status" => "Checking solar power".into(),
        "system_status" => "Checking devices & energy".into(),
        "note_write" => "Saving household note".into(),
        "note_read" | "note_list" => "Reading household notes".into(),
        "current_time" => "Checking current time".into(),
        name if name.starts_with("workspace_") => "Updating workspace".into(),
        name if !name.is_empty() => format!("Running {name}"),
        _ => "Using a tool".into(),
    }
}

/// Compact cluster/fleet summary string formatted from Powergate channel counts.
pub fn format_cluster_compact(online: u64, busy: u64, standby: u64, offline: u64, inflight: u64) -> String {
    let active = inflight.max(busy);
    if active > 0 && online > 0 {
        format!("{active} active · {online} online")
    } else if active > 0 {
        format!("{active} active")
    } else if online > 0 && standby > 0 {
        format!("{online} online, {standby} standby")
    } else if online > 0 {
        format!("{online} online")
    } else if standby > 0 {
        format!("{standby} standby")
    } else if offline > 0 {
        format!("{offline} offline")
    } else {
        String::new()
    }
}

/// Shorter cluster/fleet tag for tight horizontal badges.
pub fn format_cluster_short(online: u64, busy: u64, standby: u64, offline: u64, inflight: u64) -> String {
    let active = inflight.max(busy);
    if active > 0 && online > 0 {
        format!("{active} active · {online} online")
    } else if active > 0 {
        format!("{active} active")
    } else if online > 0 {
        format!("{online} online")
    } else if standby > 0 {
        format!("{standby} standby")
    } else if offline > 0 {
        format!("{offline} offline")
    } else {
        String::new()
    }
}

/// Pure Voice pipeline renderer for `ActivityCard` (tested independently of AppKit).
#[derive(Default)]
struct VoicePipelineState {
    asr_mode: String,
    asr_backend: String,
    asr_model: String,
    asr_fallback: bool,
    asr_duration_ms: Option<u64>,
    route_phase: String,
    route_pool: String,
    tts_tier: String,
    tts_model: String,
    tts_fallback: bool,
    cluster_badge: String,
    cluster_short: String,
    grant_seconds: Option<u64>,
    grant_tts_tier: String,
}

impl VoicePipelineState {
    fn clear(&mut self) {
        self.asr_mode.clear();
        self.asr_backend.clear();
        self.asr_model.clear();
        self.asr_fallback = false;
        self.asr_duration_ms = None;
        self.route_phase.clear();
        self.route_pool.clear();
        self.tts_tier.clear();
        self.tts_model.clear();
        self.tts_fallback = false;
        self.cluster_badge.clear();
        self.cluster_short.clear();
        self.grant_seconds = None;
        self.grant_tts_tier.clear();
    }

    fn ear_label(&self, verbose: bool) -> String {
        let info = if !self.asr_model.is_empty() {
            if self.asr_fallback {
                format!("{} fallback", self.asr_model)
            } else if verbose && !self.asr_mode.is_empty() && self.asr_mode != self.asr_model {
                format!("{} · {}", self.asr_mode, self.asr_model)
            } else {
                self.asr_model.clone()
            }
        } else if !self.asr_backend.is_empty() {
            if self.asr_fallback {
                format!("{} fallback", self.asr_backend)
            } else {
                self.asr_backend.clone()
            }
        } else if !self.asr_mode.is_empty() {
            if self.asr_fallback {
                format!("{} fallback", self.asr_mode)
            } else {
                self.asr_mode.clone()
            }
        } else {
            String::new()
        };
        if info.is_empty() {
            "Ear".into()
        } else {
            format!("Ear ({info})")
        }
    }

    fn brain_label(
        &self,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        stage_code: &str,
        include_model: bool,
    ) -> String {
        let loc = match (
            !channel.is_empty() && channel != "default",
            include_model && !model.is_empty(),
        ) {
            (true, true) => format!("{channel} · {model}"),
            (false, true) => model.to_owned(),
            (true, false) => channel.to_owned(),
            (false, false) => String::new(),
        };
        let state = if self.route_phase == "waking" || stage_code == "waking" {
            "waking"
        } else if warm == Some(false) {
            "cold"
        } else if warm == Some(true) {
            "warm"
        } else {
            ""
        };
        match (!loc.is_empty(), !state.is_empty()) {
            (true, true) => format!("Brain ({loc}, {state})"),
            (true, false) => format!("Brain ({loc})"),
            (false, true) => format!("Brain ({state})"),
            (false, false) => "Brain".into(),
        }
    }

    fn mouth_label(&self, verbose: bool) -> String {
        let base = if verbose && !self.tts_model.is_empty() && !self.tts_tier.is_empty() {
            format!("{} · {}", self.tts_tier, self.tts_model)
        } else if !self.tts_model.is_empty() {
            self.tts_model.clone()
        } else if !self.tts_tier.is_empty() {
            self.tts_tier.clone()
        } else if !self.grant_tts_tier.is_empty() {
            self.grant_tts_tier.clone()
        } else {
            String::new()
        };
        let info = if self.tts_fallback && !base.is_empty() {
            format!("{base}, fallback")
        } else if self.tts_fallback {
            "fallback".into()
        } else {
            base
        };
        if info.is_empty() {
            "Mouth".into()
        } else {
            format!("Mouth ({info})")
        }
    }

    #[cfg(test)]
    fn render_pipeline(
        &self,
        stage_code: &str,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        finding: &str,
    ) -> String {
        self.render_pipeline_variant(
            stage_code,
            channel,
            model,
            warm,
            finding,
            PipelineDetail::Full,
        )
    }

    fn render_pipeline_variant(
        &self,
        stage_code: &str,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        finding: &str,
        detail: PipelineDetail,
    ) -> String {
        let ear_mark = if matches!(stage_code, "transcribing" | "asr_fallback") {
            "●"
        } else {
            "✓"
        };
        let brain_mark = match stage_code {
            "transcribing" | "asr_fallback" => "○",
            "tool" | "speaking" | "tts_fallback" => "✓",
            _ => "●",
        };
        let mouth_mark = if matches!(stage_code, "speaking" | "tts_fallback") {
            "●"
        } else {
            "○"
        };
        let (ear_text, brain_text, mouth_text) = match detail {
            PipelineDetail::Full => (
                self.ear_label(true),
                self.brain_label(channel, model, warm, stage_code, true),
                self.mouth_label(true),
            ),
            PipelineDetail::ConciseIo => (
                self.ear_label(false),
                self.brain_label(channel, model, warm, stage_code, true),
                self.mouth_label(false),
            ),
            PipelineDetail::ConciseBrain => (
                self.ear_label(false),
                self.brain_label(channel, model, warm, stage_code, false),
                self.mouth_label(false),
            ),
            PipelineDetail::Minimal => (
                "Ear".into(),
                self.brain_label("", "", warm, stage_code, false),
                "Mouth".into(),
            ),
        };
        let ear = format!("{ear_mark} {ear_text}");
        let brain = format!("{brain_mark} {brain_text}");
        let mouth = format!("{mouth_mark} {mouth_text}");
        if stage_code == "tool" {
            format!("{ear} › {brain} › ● Tool › {mouth}")
        } else if !finding.is_empty() {
            format!("{ear} › {brain} › ✓ Tool › {mouth}")
        } else {
            format!("{ear} › {brain} › {mouth}")
        }
    }

    fn pipeline_candidates(
        &self,
        stage_code: &str,
        channel: &str,
        model: &str,
        warm: Option<bool>,
        finding: &str,
    ) -> Vec<String> {
        let mut out = Vec::with_capacity(4);
        for detail in [
            PipelineDetail::Full,
            PipelineDetail::ConciseIo,
            PipelineDetail::ConciseBrain,
            PipelineDetail::Minimal,
        ] {
            let candidate =
                self.render_pipeline_variant(stage_code, channel, model, warm, finding, detail);
            if !out.contains(&candidate) {
                out.push(candidate);
            }
        }
        out
    }
}

#[derive(Clone, Copy)]
enum PipelineDetail {
    Full,
    ConciseIo,
    ConciseBrain,
    Minimal,
}

/// Pure observational `kind="budget"` turn telemetry (from `harness/turn_budget.py`
/// via `harness/ask.py`), formatted into width-adaptive single-line candidates.
#[derive(Clone, Debug, Default, PartialEq)]
pub(crate) struct TurnBudgetState {
    pub used_tokens: u64,
    pub context_window: u64,
    pub usage_pct: Option<f64>,
    pub round: u64,
    pub max_rounds: u64,
    pub pruned: u64,
    pub saved_tokens: u64,
    pub power_tier: String,
    pub power_tokens: u64,
    pub power_surplus_w: Option<f64>,
    pub meter: String,
}

impl TurnBudgetState {
    pub(crate) fn from_event(event: &Value) -> Option<Self> {
        let used_tokens = event["used_tokens"]
            .as_u64()
            .or_else(|| event["estimated_tokens"].as_u64())
            .unwrap_or(0);
        let context_window = event["context_window"].as_u64().unwrap_or(0);
        let usage_pct = event["context_pct"]
            .as_f64()
            .or_else(|| event["usage_pct"].as_f64())
            .filter(|v| v.is_finite() && *v >= 0.0)
            .or_else(|| {
                (context_window > 0)
                    .then(|| (used_tokens as f64 * 100.0) / context_window as f64)
            });
        let round = event["tool_round"]
            .as_u64()
            .or_else(|| event["round"].as_u64())
            .unwrap_or(0);
        let max_rounds = event["max_tool_rounds"]
            .as_u64()
            .or_else(|| event["max_rounds"].as_u64())
            .unwrap_or(0);
        let pruned = event["pruned_count"]
            .as_u64()
            .or_else(|| event["pruned_tool_outputs"].as_u64())
            .unwrap_or(0);
        let saved_tokens = event["saved_tokens"].as_u64().unwrap_or(0);
        let power_tier = event["power_tier"]
            .as_str()
            .map(str::trim)
            .filter(|s| !s.is_empty() && s.len() <= 24 && !s.chars().any(char::is_control))
            .unwrap_or_default()
            .to_owned();
        let power_tokens = event["power_tokens"]
            .as_u64()
            .or_else(|| event["power_max_tokens"].as_u64())
            .unwrap_or(0);
        let power_surplus_w = event["power_surplus_w"]
            .as_f64()
            .or_else(|| {
                event["power_surplus_w"]
                    .as_str()
                    .and_then(|v| v.parse::<f64>().ok())
            })
            .filter(|v| v.is_finite());
        let meter = event["meter"]
            .as_str()
            .map(str::trim)
            .filter(|s| !s.is_empty() && s.len() <= 240 && !s.chars().any(char::is_control))
            .unwrap_or_default()
            .to_owned();

        if used_tokens == 0
            && context_window == 0
            && round == 0
            && max_rounds == 0
            && pruned == 0
            && power_tier.is_empty()
            && power_tokens == 0
        {
            return None;
        }
        Some(Self {
            used_tokens,
            context_window,
            usage_pct,
            round,
            max_rounds,
            pruned,
            saved_tokens,
            power_tier,
            power_tokens,
            power_surplus_w,
            meter,
        })
    }

    fn format_used(tokens: u64) -> String {
        if tokens >= 1000 {
            let tenths = (tokens as f64 / 100.0).round() as u64;
            if tenths.is_multiple_of(10) {
                format!("{}k", tenths / 10)
            } else {
                format!("{:.1}k", tenths as f64 / 10.0)
            }
        } else {
            format!("{tokens}")
        }
    }

    fn format_window(tokens: u64) -> String {
        if tokens >= 1024 && tokens.is_multiple_of(1024) {
            format!("{}k", tokens / 1024)
        } else if tokens >= 1000 && tokens.is_multiple_of(1000) {
            format!("{}k", tokens / 1000)
        } else if tokens >= 1000 {
            format!("{:.1}k", tokens as f64 / 1000.0)
        } else {
            format!("{tokens}")
        }
    }

    fn ctx_segment(&self) -> Option<String> {
        if self.context_window > 0 {
            let used = Self::format_used(self.used_tokens);
            let win = Self::format_window(self.context_window);
            let pct = self
                .usage_pct
                .unwrap_or((self.used_tokens as f64 * 100.0) / self.context_window as f64)
                .round()
                .clamp(0.0, 999.0) as u64;
            Some(format!("ctx ~{used}/{win} ({pct}%)"))
        } else if self.used_tokens > 0 {
            Some(format!("ctx ~{}", Self::format_used(self.used_tokens)))
        } else {
            None
        }
    }

    fn round_segment(&self, short: bool) -> Option<String> {
        if self.max_rounds > 0 {
            Some(if short {
                format!("r{}/{}", self.round, self.max_rounds)
            } else {
                format!("round {}/{}", self.round, self.max_rounds)
            })
        } else if self.round > 0 {
            Some(if short {
                format!("r{}", self.round)
            } else {
                format!("round {}", self.round)
            })
        } else {
            None
        }
    }

    fn pruned_segment(&self, include_saved: bool) -> Option<String> {
        if self.pruned == 0 {
            return None;
        }
        if include_saved && self.saved_tokens > 0 {
            Some(format!(
                "pruned {} (-{})",
                self.pruned,
                Self::format_used(self.saved_tokens)
            ))
        } else {
            Some(format!("pruned {}", self.pruned))
        }
    }

    fn gate_segment(&self, include_tokens: bool) -> Option<String> {
        let mut bits = Vec::new();
        if !self.power_tier.is_empty() {
            bits.push(self.power_tier.clone());
        }
        if include_tokens && self.power_tokens > 0 {
            bits.push(format!("{} tok", self.power_tokens));
        }
        if bits.is_empty() {
            None
        } else {
            Some(format!("gate {}", bits.join(" · ")))
        }
    }

    pub(crate) fn candidates(&self) -> Vec<String> {
        let mut out = Vec::with_capacity(5);
        let mut push = |parts: Vec<Option<String>>| {
            let line = parts.into_iter().flatten().collect::<Vec<_>>().join(" · ");
            if !line.is_empty() && !out.contains(&line) {
                out.push(line);
            }
        };
        // 1. Rich (wide screens): ctx + round + pruned (with saved) + gate tier/tokens
        push(vec![
            self.ctx_segment(),
            self.round_segment(false),
            self.pruned_segment(true),
            self.gate_segment(true),
        ]);
        // 2. Standard: ctx + round + pruned + gate tier
        push(vec![
            self.ctx_segment(),
            self.round_segment(false),
            self.pruned_segment(false),
            self.gate_segment(false),
        ]);
        // 3. Core: ctx + round + pruned
        push(vec![
            self.ctx_segment(),
            self.round_segment(false),
            self.pruned_segment(false),
        ]);
        // 4. Narrow: ctx + compact round + pruned
        push(vec![
            self.ctx_segment(),
            self.round_segment(true),
            self.pruned_segment(false),
        ]);
        // 5. Minimal: ctx only (or first non-empty fallback)
        push(vec![self.ctx_segment()]);
        drop(push);
        if out.is_empty() {
            let fallback = [
                self.round_segment(false),
                self.pruned_segment(false),
                self.gate_segment(false),
            ]
            .into_iter()
            .flatten()
            .collect::<Vec<_>>()
            .join(" · ");
            if !fallback.is_empty() {
                out.push(fallback);
            }
        }
        out
    }

    pub(crate) fn tooltip(&self) -> String {
        if !self.meter.is_empty() {
            return self.meter.clone();
        }
        self.candidates().into_iter().next().unwrap_or_default()
    }
}

/// Live request telemetry card: shows where a request is running (channel + model),
/// current pipeline stage, elapsed time, intermediate tool/section findings, and
/// live observational `turn_budget` context/gate telemetry when present.
pub struct ActivityCard {
    pub(crate) surface: Retained<NeonSurface>,
    canvas: Retained<Canvas>,
    spinner: Retained<NSProgressIndicator>,
    pub headline: Retained<NSTextField>,
    pub badge: Retained<NSTextField>,
    pub detail: Retained<NSTextField>,
    pub budget: Retained<NSTextField>,
    active: bool,
    voice_mode: bool,
    pub has_structured: bool,
    pending_reveal: Cell<bool>,
    animating: Cell<bool>,
    started: Option<std::time::Instant>,
    stage_code: String,
    stage_label: String,
    model: String,
    channel: String,
    tier: String,
    warm: Option<bool>,
    surplus_w: Option<f64>,
    rejected: Vec<String>,
    finding: String,
    fallback_line: String,
    sections_done: Option<(u64, u64)>,
    budget_state: Option<TurnBudgetState>,
    voice: VoicePipelineState,
}

impl ActivityCard {
    pub fn new(mtm: MainThreadMarker) -> Self {
        let surface = NeonSurface::new(NeonStyle::Rainbow, 14.0, mtm);
        surface.enable_hover();
        surface.setHidden(true);
        description(&surface, "Active request progress");

        let canvas = Canvas::new(rect(0.0, 0.0, CONTENT, ACTIVITY_CARD_HEIGHT), mtm);
        surface.addSubview(&canvas);

        let spinner = NSProgressIndicator::new(mtm);
        spinner.setStyle(NSProgressIndicatorStyle::Spinning);
        spinner.setControlSize(NSControlSize::Small);
        spinner.setIndeterminate(true);
        spinner.setDisplayedWhenStopped(true);
        canvas.addSubview(&spinner);

        let headline = label("Working…", 12.0, true, mtm);
        headline.setTextColor(Some(&NSColor::labelColor()));
        canvas.addSubview(&headline);

        let badge = label("", 11.0, false, mtm);
        badge.setAlignment(NSTextAlignment::Right);
        badge.setTextColor(Some(&NSColor::secondaryLabelColor()));
        tabular_digits(&badge, 11.0);
        canvas.addSubview(&badge);

        let detail = label("", 11.0, false, mtm);
        detail.setTextColor(Some(&NSColor::secondaryLabelColor()));
        detail.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
        canvas.addSubview(&detail);

        let budget = label("", 10.5, false, mtm);
        budget.setTextColor(Some(&NSColor::secondaryLabelColor()));
        budget.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        tabular_digits(&budget, 10.5);
        budget.setHidden(true);
        description(&budget, "Turn context and gate budget");
        canvas.addSubview(&budget);

        Self {
            surface,
            canvas,
            spinner,
            headline,
            badge,
            detail,
            budget,
            active: false,
            voice_mode: false,
            has_structured: false,
            pending_reveal: Cell::new(false),
            animating: Cell::new(false),
            started: None,
            stage_code: "admitting".into(),
            stage_label: "Working…".into(),
            model: String::new(),
            channel: String::new(),
            tier: String::new(),
            warm: None,
            surplus_w: None,
            rejected: Vec::new(),
            finding: String::new(),
            fallback_line: String::new(),
            sections_done: None,
            budget_state: None,
            voice: VoicePipelineState::default(),
        }
    }

    pub fn is_active(&self) -> bool {
        self.active
    }

    pub fn desired_height(&self, base_height: f64) -> f64 {
        if self.budget_state.is_some() {
            base_height + 18.0
        } else {
            base_height
        }
    }

    pub fn start(&mut self, opening: &str, now: std::time::Instant) {
        self.active = true;
        self.voice_mode = false;
        self.has_structured = false;
        self.started = Some(now);
        self.stage_code = "admitting".into();
        self.stage_label = opening.trim().trim_end_matches('…').to_owned();
        if self.stage_label.is_empty() {
            self.stage_label = "Routing request".into();
        }
        self.model.clear();
        self.channel.clear();
        self.tier.clear();
        self.warm = None;
        self.surplus_w = None;
        self.rejected.clear();
        self.finding.clear();
        self.fallback_line.clear();
        self.sections_done = None;
        self.budget_state = None;
        self.budget.setStringValue(&string(""));
        self.budget.setHidden(true);
        self.voice.clear();
        self.surface.set_micro_gauge(None);
        self.surface.set_phase(0.0);
        self.surface.set_glow(0.8);
        self.surface.setHidden(false);
        self.pending_reveal.set(true);
        self.set_animating(self.is_exposed());
        self.refresh_labels(now);
    }

    pub fn start_voice(&mut self, opening: &str, now: std::time::Instant) {
        self.start(opening, now);
        self.voice_mode = true;
        self.has_structured = true;
        self.stage_code = "transcribing".into();
        let trimmed = opening.trim().trim_end_matches('…');
        self.stage_label = if trimmed.is_empty() {
            "Transcribing".into()
        } else {
            trimmed.to_owned()
        };
        self.refresh_labels(now);
    }

    pub fn set_cluster_badges(&mut self, compact: String, short: String, now: std::time::Instant) {
        self.voice.cluster_badge = compact;
        self.voice.cluster_short = short;
        if self.active {
            self.refresh_labels(now);
        }
    }

    pub fn stop(&mut self) {
        self.active = false;
        self.voice_mode = false;
        self.has_structured = false;
        self.started = None;
        self.budget_state = None;
        self.budget.setStringValue(&string(""));
        self.budget.setHidden(true);
        self.surface.set_micro_gauge(None);
        self.pending_reveal.set(false);
        self.set_animating(false);
        self.surface.setHidden(true);
    }

    fn is_exposed(&self) -> bool {
        self.surface.window().is_some_and(|window| {
            window.isVisible()
                && !window.isMiniaturized()
                && window
                    .occlusionState()
                    .contains(NSWindowOcclusionState::Visible)
        })
    }

    pub fn set_animating(&self, run: bool) {
        let should_run = run && self.active;
        if should_run && !self.animating.get() {
            unsafe { self.spinner.startAnimation(None) };
            self.animating.set(true);
        } else if !should_run && self.animating.get() {
            unsafe { self.spinner.stopAnimation(None) };
            self.animating.set(false);
        }
    }

    pub fn tick(&mut self, now: std::time::Instant) {
        if !self.active || !self.is_exposed() {
            self.set_animating(false);
            return;
        }
        self.set_animating(true);
        if let Some(started) = self.started
            && !reduce_motion()
        {
            let elapsed = now.saturating_duration_since(started);
            // Smooth rotating rainbow gradient border on the existing 200 ms tick.
            self.surface.set_phase(elapsed.as_secs_f64() / 5.0);
            self.surface.set_glow(pulse(elapsed));
        }
        self.refresh_labels(now);
    }

    pub fn set_plain_line(&mut self, line: &str, now: std::time::Instant) {
        if !self.active || self.has_structured {
            return;
        }
        let cleaned = line.lines().next_back().unwrap_or(line).trim();
        if !cleaned.is_empty() {
            self.fallback_line = cleaned.to_owned();
            self.refresh_labels(now);
        }
    }

    pub fn apply_event(&mut self, event: &Value, now: std::time::Instant) {
        if !self.active {
            return;
        }
        self.has_structured = true;
        match event["kind"].as_str().unwrap_or_default() {
            "cluster" => {
                let online = event["online"].as_u64().unwrap_or(0);
                let busy = event["busy"].as_u64().unwrap_or(0);
                let standby = event["standby"].as_u64().unwrap_or(0);
                let offline = event["offline"].as_u64().unwrap_or(0);
                let inflight = event["inflight"].as_u64().unwrap_or(0);
                self.voice.cluster_badge =
                    format_cluster_compact(online, busy, standby, offline, inflight);
                self.voice.cluster_short =
                    format_cluster_short(online, busy, standby, offline, inflight);
            }
            "asr" => {
                if let Some(mode) = event["mode"].as_str().map(str::trim).filter(|s| !s.is_empty()) {
                    self.voice.asr_mode = mode.to_owned();
                }
                if let Some(backend) = event["backend"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.asr_backend = backend.to_owned();
                }
                if let Some(model) = event["model"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.asr_model = model.to_owned();
                }
                if let Some(fallback) = event["fallback"].as_bool() {
                    self.voice.asr_fallback = fallback;
                }
                if let Some(ms) = event["duration_ms"].as_u64() {
                    self.voice.asr_duration_ms = Some(ms);
                }
                if matches!(self.stage_code.as_str(), "transcribing" | "asr_fallback")
                    && self.voice.asr_fallback
                {
                    self.stage_label = "Transcribing (fallback)".into();
                }
            }
            "tts" => {
                if let Some(tier) = event["tier"].as_str().map(str::trim).filter(|s| !s.is_empty()) {
                    self.voice.tts_tier = tier.to_owned();
                }
                if let Some(model) = event["model"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.tts_model = model.to_owned();
                }
                if let Some(fallback) = event["fallback"].as_bool() {
                    self.voice.tts_fallback = fallback;
                }
            }
            "grant" => {
                if let Some(seconds) = event["seconds"]
                    .as_u64()
                    .or_else(|| event["seconds_left"].as_u64())
                {
                    self.voice.grant_seconds = Some(seconds);
                }
                if let Some(tier) = event["tts_tier"]
                    .as_str()
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    self.voice.grant_tts_tier = tier.to_owned();
                }
            }
            "route" => {
                if let Some(m) = event["model"].as_str().filter(|s| !s.is_empty()) {
                    self.model = m.to_owned();
                }
                if let Some(c) = event["channel"].as_str().filter(|s| !s.is_empty()) {
                    self.channel = c.to_owned();
                }
                if let Some(p) = event["pool"].as_str().filter(|s| !s.is_empty()) {
                    self.voice.route_pool = p.to_owned();
                }
                if let Some(t) = event["tier"].as_str().filter(|s| !s.is_empty()) {
                    self.tier = t.to_owned();
                }
                if let Some(w) = event["warm"].as_bool() {
                    self.warm = Some(w);
                }
                if let Some(phase) = event["phase"].as_str() {
                    self.voice.route_phase = phase.trim().to_owned();
                }
                if let Some(s) = event["surplus_w"].as_f64().or_else(|| {
                    event["surplus_w"].as_str().and_then(|v| v.parse::<f64>().ok())
                }) {
                    self.surplus_w = Some(s);
                }
                if let Some(items) = event["rejected"].as_array() {
                    self.rejected = items
                        .iter()
                        .filter_map(Value::as_str)
                        .map(str::to_owned)
                        .collect();
                }
                let waking = self.voice.route_phase == "waking" || self.warm == Some(false);
                if self.voice.route_phase == "waking"
                    && matches!(
                        self.stage_code.as_str(),
                        "admitting" | "routing" | "thinking" | "waking"
                    )
                {
                    self.stage_code = "waking".into();
                    let target = if self.channel.is_empty() {
                        "worker"
                    } else {
                        &self.channel
                    };
                    self.stage_label = format!("Waking {target} (cold start)");
                } else if self.voice.route_phase == "generating"
                    && matches!(self.stage_code.as_str(), "admitting" | "routing" | "waking")
                {
                    self.stage_code = "thinking".into();
                    self.stage_label = if self.voice_mode {
                        "Thinking".into()
                    } else {
                        "Thinking on worker".into()
                    };
                } else if self.stage_code == "admitting"
                    || (self.voice_mode && self.stage_code == "thinking" && waking)
                {
                    if waking {
                        self.stage_code = "waking".into();
                        let target = if self.channel.is_empty() {
                            "worker"
                        } else {
                            &self.channel
                        };
                        self.stage_label = format!("Waking {target} (cold start)");
                    } else if self.stage_code == "admitting" {
                        self.stage_code = "thinking".into();
                        self.stage_label = "Thinking on worker".into();
                    }
                }
            }
            "stage" => {
                let stage = event["stage"].as_str().unwrap_or("thinking");
                self.stage_code = stage.to_owned();
                if stage == "asr_fallback" {
                    self.voice.asr_fallback = true;
                } else if stage == "tts_fallback" {
                    self.voice.tts_fallback = true;
                }
                if let (Some(done), Some(total)) =
                    (event["done"].as_u64(), event["total"].as_u64())
                {
                    self.sections_done = Some((done, total));
                }
                let tool = event["tool"].as_str().unwrap_or_default();
                let custom = event["label"]
                    .as_str()
                    .or_else(|| event["detail"].as_str())
                    .unwrap_or_default()
                    .trim();
                self.stage_label = if !custom.is_empty() {
                    custom.trim_end_matches('…').trim().to_owned()
                } else {
                    match (stage, tool) {
                        ("transcribing", _) => "Transcribing".into(),
                        ("asr_fallback", _) => "Transcribing (fallback)".into(),
                        ("speaking", _) => "Speaking".into(),
                        ("tts_fallback", _) => "Speaking (fallback)".into(),
                        ("admitting" | "routing", _) => "Routing via Powergate".into(),
                        ("waking", _) => {
                            let target = if self.channel.is_empty() {
                                "worker"
                            } else {
                                &self.channel
                            };
                            format!("Waking {target} (cold start)")
                        }
                        ("thinking", _) => "Thinking".into(),
                        ("tool", name) => tool_stage_label(name),
                        ("processing", _) => "Synthesizing findings".into(),
                        ("outline", _) => "Planning dossier outline".into(),
                        ("writing", _) => {
                            if let Some((done, total)) = self.sections_done {
                                format!(
                                    "Writing section {} of {total}",
                                    (done + 1).min(total.max(1))
                                )
                            } else {
                                "Writing answer".into()
                            }
                        }
                        ("streaming", _) => "Streaming answer".into(),
                        _ => "Working".into(),
                    }
                };
            }
            "finding" => {
                if let Some(text) = event["text"]
                    .as_str()
                    .or_else(|| event["finding"].as_str())
                    .or_else(|| event["summary"].as_str())
                    .filter(|s| !s.trim().is_empty())
                {
                    self.finding = text.trim().to_owned();
                }
            }
            "budget" => {
                if let Some(parsed) = TurnBudgetState::from_event(event) {
                    if self.tier.is_empty() && !parsed.power_tier.is_empty() {
                        self.tier.clone_from(&parsed.power_tier);
                    }
                    if self.surplus_w.is_none() && parsed.power_surplus_w.is_some() {
                        self.surplus_w = parsed.power_surplus_w;
                    }
                    let gauge = parsed
                        .usage_pct
                        .or_else(|| {
                            (parsed.context_window > 0).then(|| {
                                (parsed.used_tokens as f64 * 100.0) / parsed.context_window as f64
                            })
                        })
                        .map(|pct| {
                            let tone = if pct >= 85.0 {
                                MeterTone::BudgetHigh
                            } else if pct >= 65.0 {
                                MeterTone::BudgetWarn
                            } else {
                                MeterTone::Budget
                            };
                            ((pct / 100.0).clamp(0.04, 1.0), tone)
                        });
                    self.surface.set_micro_gauge(gauge);
                    self.budget_state = Some(parsed);
                }
            }
            "draft" if self.stage_code != "writing" => {
                self.stage_code = "streaming".into();
                self.stage_label = "Streaming answer".into();
            }
            _ => {}
        }
        self.refresh_labels(now);
    }

    pub fn draft_speaker(&self, base: &str) -> String {
        let mut parts = vec![base.to_owned()];
        if !self.model.is_empty() {
            parts.push(self.model.clone());
        }
        if !self.channel.is_empty() && self.channel != "default" {
            parts.push(self.channel.clone());
        }
        parts.push("Live".into());
        parts.join(" · ")
    }

    fn voice_badge_candidates(&self, secs: f64) -> Vec<String> {
        let location = match (!self.channel.is_empty() && self.channel != "default", !self.model.is_empty()) {
            (true, true) => format!("{} · {}", self.channel, self.model),
            (false, true) => self.model.clone(),
            (true, false) => self.channel.clone(),
            (false, false) => String::new(),
        };
        let mut candidates = Vec::with_capacity(4);
        if !location.is_empty() && !self.voice.cluster_short.is_empty() {
            candidates.push(format!("{location} · {} · {secs:.1}s", self.voice.cluster_short));
        }
        if !location.is_empty() {
            candidates.push(format!("{location} · {secs:.1}s"));
        }
        if !self.voice.cluster_badge.is_empty() {
            candidates.push(format!("{} · {secs:.1}s", self.voice.cluster_badge));
        }
        if !self.voice.cluster_short.is_empty()
            && self.voice.cluster_short != self.voice.cluster_badge
        {
            candidates.push(format!("{} · {secs:.1}s", self.voice.cluster_short));
        }
        candidates.push(format!("Voice · {secs:.1}s"));
        candidates
    }

    fn refresh_labels(&self, now: std::time::Instant) {
        let secs = self
            .started
            .map_or(0.0, |t| now.saturating_duration_since(t).as_secs_f64());
        let headline_ns = string(&self.stage_label);
        self.headline.setStringValue(&headline_ns);
        self.headline.setToolTip(Some(&headline_ns));

        let bounds = self.surface.frame();
        let avail_width = if bounds.size.width > 1.0 {
            bounds.size.width
        } else {
            CONTENT
        };
        let max_badge = (avail_width * 0.58).floor().max(96.0);
        let badge_text = if self.voice_mode {
            let candidates = self.voice_badge_candidates(secs);
            let mut chosen = candidates.last().cloned().unwrap_or_default();
            for candidate in &candidates {
                self.badge.setStringValue(&string(candidate));
                if self.badge.fittingSize().width.ceil() <= max_badge {
                    chosen = candidate.clone();
                    break;
                }
            }
            chosen
        } else {
            let has_ch = !self.channel.is_empty() && self.channel != "default";
            let has_m = !self.model.is_empty();
            let mut candidates = Vec::with_capacity(4);
            match (has_ch, has_m) {
                (true, true) => {
                    candidates.push(format!("{} · {} · {secs:.1}s", self.channel, self.model));
                    candidates.push(format!("{} · {secs:.1}s", self.model));
                    candidates.push(format!("{} · {secs:.1}s", self.channel));
                }
                (false, true) => candidates.push(format!("{} · {secs:.1}s", self.model)),
                (true, false) => candidates.push(format!("{} · {secs:.1}s", self.channel)),
                (false, false) => candidates.push(format!("Powergate · {secs:.1}s")),
            }
            candidates.push(format!("{secs:.1}s"));
            let mut chosen = candidates.last().cloned().unwrap_or_default();
            for candidate in &candidates {
                self.badge.setStringValue(&string(candidate));
                if self.badge.fittingSize().width.ceil() <= max_badge {
                    chosen = candidate.clone();
                    break;
                }
            }
            chosen
        };
        let badge_ns = string(&badge_text);
        self.badge.setStringValue(&badge_ns);
        let mut badge_tip_parts = vec![badge_text];
        if self.voice_mode {
            if !self.voice.cluster_badge.is_empty() {
                badge_tip_parts.push(format!("Fleet: {}", self.voice.cluster_badge));
            }
            if let Some(grant_s) = self.voice.grant_seconds.filter(|s| *s > 0) {
                let mins = (grant_s / 60).max(1);
                badge_tip_parts.push(format!("Voice grant: {mins} min"));
            }
        }
        self.badge.setToolTip(Some(&string(&badge_tip_parts.join("\n"))));

        let detail_max = (avail_width - 24.0).max(40.0);
        let (step_line, full_pipeline) = if self.voice_mode {
            let candidates = self.voice.pipeline_candidates(
                &self.stage_code,
                &self.channel,
                &self.model,
                self.warm,
                &self.finding,
            );
            let full = candidates.first().cloned().unwrap_or_default();
            let mut chosen = candidates.last().cloned().unwrap_or_default();
            for candidate in &candidates {
                self.detail.setStringValue(&string(candidate));
                if self.detail.fittingSize().width.ceil() <= detail_max {
                    chosen = candidate.clone();
                    break;
                }
            }
            (chosen, full)
        } else {
            let power_note = match self.surplus_w {
                Some(w) if w.abs() >= 1000.0 => format!(" ({:.1} kW)", w / 1000.0),
                Some(w) => format!(" ({:.0} W)", w),
                None => String::new(),
            };
            let warmth = match self.warm {
                Some(false) => "cold",
                Some(true) => "warm",
                None => "",
            };
            let line = if !self.finding.is_empty() {
                format!("✓ {}", self.finding)
            } else if !self.fallback_line.is_empty() {
                self.fallback_line.clone()
            } else {
                let worker_state = match (self.tier.is_empty(), warmth.is_empty()) {
                    (true, true) => String::new(),
                    (false, true) => format!(" ({})", self.tier),
                    (true, false) => format!(" ({warmth})"),
                    (false, false) => format!(" ({}, {warmth})", self.tier),
                };
                match self.stage_code.as_str() {
                    "admitting" | "routing" => {
                        format!("● Powergate{power_note}  ›  ○ Worker  ›  ○ Answer")
                    }
                    "waking" => {
                        let target = if self.channel.is_empty() {
                            "worker"
                        } else {
                            &self.channel
                        };
                        format!(
                            "✓ Powergate{power_note}  ›  ● Waking {target} (cold)  ›  ○ Answer"
                        )
                    }
                    "tool" => format!(
                        "✓ Powergate{power_note}  ›  ● Research{worker_state}  ›  ○ Answer"
                    ),
                    "streaming" | "writing" => {
                        format!("✓ Powergate{power_note}  ›  ✓ Worker{worker_state}  ›  ● Answer")
                    }
                    _ => format!("✓ Powergate{power_note}  ›  ● Worker{worker_state}  ›  ○ Answer"),
                }
            };
            (line.clone(), line)
        };
        let detail_ns = string(&step_line);
        self.detail.setStringValue(&detail_ns);
        let mut tip_lines = vec![full_pipeline];
        if self.voice_mode && !self.finding.is_empty() {
            tip_lines.push(format!("Finding: {}", self.finding));
        }
        if let Some(ms) = self.voice.asr_duration_ms.filter(|_| self.voice_mode) {
            tip_lines.push(format!("ASR: {ms} ms"));
        }
        if let Some(w) = self.surplus_w.filter(|_| self.voice_mode) {
            tip_lines.push(format!("Solar surplus: {w:+.0} W"));
        }
        if !self.rejected.is_empty() {
            tip_lines.push(format!("Skipped: {}", self.rejected.join(", ")));
        }
        self.detail.setToolTip(Some(&string(&tip_lines.join("\n"))));

        if let Some(budget_state) = &self.budget_state {
            let candidates = budget_state.candidates();
            let mut chosen = candidates.last().cloned().unwrap_or_default();
            for candidate in &candidates {
                self.budget.setStringValue(&string(candidate));
                if self.budget.fittingSize().width.ceil() <= detail_max {
                    chosen = candidate.clone();
                    break;
                }
            }
            let budget_ns = string(&chosen);
            self.budget.setStringValue(&budget_ns);
            self.budget.setToolTip(Some(&string(&budget_state.tooltip())));
            self.budget.setHidden(chosen.is_empty());
        } else {
            self.budget.setStringValue(&string(""));
            self.budget.setToolTip(None);
            self.budget.setHidden(true);
        }

        if bounds.size.width > 1.0 {
            let min_h = self.desired_height(ACTIVITY_CARD_HEIGHT);
            self.layout_inner(bounds.size.width, bounds.size.height.max(min_h));
        }
    }

    fn layout_inner(&self, width: f64, height: f64) {
        self.canvas.setFrame(rect(0.0, 0.0, width, height));
        let show_budget = self.budget_state.is_some() && !self.budget.isHidden();
        let top_pad = if show_budget {
            ((height - 56.0) / 2.0).clamp(6.0, 10.0).floor()
        } else {
            ((height - 40.0) / 2.0).clamp(6.0, 11.0).floor()
        };
        self.spinner.setFrame(rect(12.0, top_pad + 1.0, 16.0, 16.0));
        let max_badge = (width * 0.58).floor().max(96.0);
        let badge_w = self.badge.fittingSize().width.ceil().min(max_badge);
        let badge_x = (width - 12.0 - badge_w).max(36.0);
        self.badge.setFrame(rect(badge_x, top_pad + 1.0, badge_w, 16.0));
        let head_w = (badge_x - 34.0 - 8.0).max(40.0);
        self.headline.setFrame(rect(34.0, top_pad, head_w, 18.0));
        let line_w = (width - 24.0).max(40.0);
        self.detail.setFrame(rect(12.0, top_pad + 21.0, line_w, 16.0));
        if show_budget {
            self.budget.setFrame(rect(12.0, top_pad + 40.0, line_w, 15.0));
        }
    }

    pub fn place_with_height(&self, x: f64, y: f64, width: f64, height: f64) {
        if !self.active {
            return;
        }
        self.surface.setFrame(rect(x, y, width, height));
        self.refresh_labels(std::time::Instant::now());
        if self.pending_reveal.replace(false) {
            fade_and_slide(&self.surface, 6.0);
        }
    }
}

pub fn description(field: &NSView, title: &str) {
    // All accessibility labels are owned by the native view and follow its lifetime.
    unsafe {
        let _: () = msg_send![field, setAccessibilityLabel: &*string(title)];
    }
}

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
        if button.shadow().is_some() {
            button.setShadow(None);
        }
        return;
    }
    let dark = is_dark(button);
    let lifted = hovered && !reduce_motion();
    let shadow = NSShadow::new();
    if let Some(bezel) = button.bezelColor() {
        shadow.setShadowOffset(NSSize::new(0.0, if lifted { -3.0 } else { -2.0 }));
        shadow.setShadowBlurRadius(if lifted { 10.0 } else { 6.5 });
        let color = if dark {
            themed(INK, if lifted { 0.68 } else { 0.52 })
        } else {
            bezel.colorWithAlphaComponent(if lifted { 0.32 } else { 0.20 })
        };
        shadow.setShadowColor(Some(&color));
    } else {
        shadow.setShadowOffset(NSSize::new(0.0, if lifted { -2.0 } else { -1.25 }));
        shadow.setShadowBlurRadius(if lifted { 6.0 } else { 3.5 });
        let color = if dark {
            themed(INK, if lifted { 0.56 } else { 0.42 })
        } else {
            themed(INK, if lifted { 0.12 } else { 0.07 })
        };
        shadow.setShadowColor(Some(&color));
    }
    button.setShadow(Some(&shadow));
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
    let white = Rgb(1.0, 1.0, 1.0);

    let pill_rect = rect(
        bounds.origin.x + 1.0,
        bounds.origin.y + 2.5,
        (bounds.size.width - 2.0).max(0.0),
        (bounds.size.height - 5.0).max(0.0),
    );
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
            && let Some(tint) = gradient(&[(CYAN, if dark { 0.16 } else { 0.10 }), (VIOLET, if dark { 0.18 } else { 0.12 })])
        {
            tint.drawInBezierPath_angle(&path, 16.0);
        }
        NSGraphicsContext::restoreGraphicsState_class();
        let a = if contrast { 0.92 } else if dark { 0.68 } else { 0.56 };
        if let Some(grad) = gradient(&[(CYAN, a), (VIOLET, a)]) {
            draw_gradient_ring(pill_rect, r, if contrast { 1.6 } else { 1.15 }, &grad, 16.0);
        }
    } else if (hovered || pressed) && enabled {
        let wash = if dark {
            themed(white, if pressed { 0.14 } else { 0.085 })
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
    let pill_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 2.0,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 4.0).max(0.0),
    );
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
        let boost: f64 = if hovered { 0.08 } else { 0.0 };
        if let Some(sheen) = gradient(&[
            (Rgb(1.0, 1.0, 1.0), (0.34 + boost).min(0.46)),
            (Rgb(1.0, 1.0, 1.0), 0.08),
            (Rgb(1.0, 1.0, 1.0), 0.0),
        ]) {
            sheen.drawInBezierPath_angle(&dome, 90.0);
        }

        // Crisp 1 pt top specular rim + subtle bottom bevel shadow.
        let inset_x = (r * 0.65).max(5.0);
        if w > 2.0 * inset_x + 2.0 {
            let rim = NSBezierPath::bezierPath();
            rim.moveToPoint(NSPoint::new(x0 + inset_x, y0 + 1.0));
            rim.lineToPoint(NSPoint::new(x0 + w - inset_x, y0 + 1.0));
            rim.setLineWidth(1.0);
            themed(Rgb(1.0, 1.0, 1.0), 0.54).setStroke();
            rim.stroke();

            let bevel = NSBezierPath::bezierPath();
            bevel.moveToPoint(NSPoint::new(x0 + inset_x, y0 + h - 1.0));
            bevel.lineToPoint(NSPoint::new(x0 + w - inset_x, y0 + h - 1.0));
            bevel.setLineWidth(1.1);
            themed(INK, 0.30).setStroke();
            bevel.stroke();
        }
    }
    NSGraphicsContext::restoreGraphicsState_class();

    let border_alpha = if increase_contrast() { 0.90 } else if is_dark(button) { 0.24 } else { 0.20 };
    let border_rgb = if increase_contrast() || is_dark(button) {
        Rgb(1.0, 1.0, 1.0)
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
        if let Some(dark_aqua) = NSAppearance::appearanceNamed(unsafe { NSAppearanceNameDarkAqua }) {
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
    let white = Rgb(1.0, 1.0, 1.0);
    let slate_light = mix_rgb(INK, PAPER, 0.50);

    NSGraphicsContext::saveGraphicsState_class();
    let pill_rect = rect(
        bounds.origin.x + 0.5,
        bounds.origin.y + 2.0,
        (bounds.size.width - 1.0).max(0.0),
        (bounds.size.height - 4.0).max(0.0),
    );
    let r = (pill_rect.size.height / 2.0).min(11.0);
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(pill_rect, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    let base_rgb = if dark {
        if pressed {
            mix_rgb(INK, INK_2, 0.60)
        } else {
            mix_rgb(INK_2, white, if hovered { 0.075 } else { 0.045 })
        }
    } else if pressed {
        mix_rgb(PAPER, INK, 0.06)
    } else {
        mix_rgb(PAPER, white, if hovered { 0.96 } else { 0.90 })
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
        let a = if contrast { 0.92 } else if dark { 0.68 } else { 0.62 };
        gradient(&[(CYAN, a), (VIOLET, a)])
    } else if !enabled {
        let c = if dark { white } else { slate_light };
        gradient(&[(c, if dark { 0.10 } else { 0.16 }), (c, if dark { 0.08 } else { 0.18 })])
    } else if contrast {
        let c = if dark { PAPER } else { INK };
        gradient(&[(c, 0.85), (c, 0.85)])
    } else if dark {
        let top_a = if hovered { 0.30 } else { 0.19 };
        let bot_a = if hovered { 0.18 } else { 0.10 };
        gradient(&[(white, top_a), (white, bot_a)])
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
    let attributed = NSMutableAttributedString::from_nsstring(&string(title));
    let length = attributed.length();
    let range = NSRange::new(0, length);
    let white = themed(crate::theme::Rgb(1.0, 1.0, 1.0), 1.0);
    let font = button
        .font()
        .unwrap_or_else(|| NSFont::systemFontOfSize_weight(13.0, unsafe { NSFontWeightMedium }));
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
        white.as_ref(),
        range,
    );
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

const BUBBLE_REST_ALPHA: f64 = 0.62;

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
            let animator: Retained<AnyObject> = msg_send![view, animator];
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
            let animator: Retained<AnyObject> = msg_send![view, animator];
            let _: () = msg_send![&*animator, setAlphaValue: 1.0_f64];
            if dy.abs() > 0.01 {
                let _: () = msg_send![&*animator, setFrameOrigin: target];
            }
        },
    ));
}

const MAX_FILE: u64 = 64 * 1024 * 1024;
const IMAGES: &[&str] = &["png", "jpg", "jpeg", "tif", "tiff", "webp", "bmp"];
const DOCUMENTS: &[&str] = &[
    "pdf", "txt", "text", "md", "markdown", "rst", "org", "csv", "tsv", "json", "jsonl", "yaml",
    "yml", "toml", "ini", "cfg", "log", "html", "htm", "xml", "eml", "srt", "vtt", "docx", "xlsx",
    "pptx",
];

pub struct Attachment {
    pub path: PathBuf,
    pub name: String,
    pub preview: Option<Retained<NSImage>>,
    scratch: PathBuf,
}

impl Attachment {
    pub fn open(path: PathBuf, roots: &[PathBuf]) -> crate::session::Result<Self> {
        let name = path
            .file_name()
            .and_then(|name| name.to_str())
            .ok_or("Choose a supported image or document.")?;
        let source = fs::canonicalize(&path).map_err(|error| error.to_string())?;
        if !roots.iter().any(|root| source.starts_with(root)) {
            return Err("Choose a file from an approved folder. Open More → Diagnostics to see the folders.".into());
        }
        let metadata = source.metadata().map_err(|error| error.to_string())?;
        if !metadata.is_file() || metadata.len() == 0 {
            return Err("Choose a readable file.".into());
        }
        if metadata.len() > MAX_FILE {
            return Err("Choose a file up to 64 MB.".into());
        }
        let file = fs::File::open(&source).map_err(|error| error.to_string())?;
        Self::stage(name, file)
    }

    pub fn pasted_image(board: &NSPasteboard) -> Option<crate::session::Result<Self>> {
        for (kind, name) in [
            (unsafe { NSPasteboardTypePNG }, "Pasted image.png"),
            (unsafe { NSPasteboardTypeTIFF }, "Pasted image.tiff"),
        ] {
            if let Some(data) = board.dataForType(kind) {
                // AppKit supplies an immutable, retained NSData for the paste.
                return Some(Self::stage(name, unsafe { data.as_bytes_unchecked() }));
            }
        }
        None
    }

    fn stage(name: &str, source: impl Read) -> crate::session::Result<Self> {
        let suffix = Path::new(name)
            .extension()
            .and_then(|part| part.to_str())
            .unwrap_or_default()
            .to_ascii_lowercase();
        let image = IMAGES.contains(&suffix.as_str());
        if (!image && !DOCUMENTS.contains(&suffix.as_str())) || name.contains(['\n', '\r', '»']) {
            return Err("Choose a supported image or document.".into());
        }

        // Copy with the AppKit client's access to the selected file. The
        // LaunchAgent can read the private copy without access to Downloads.
        let mut template = *b"/tmp/fluxibri-attachment-XXXXXX\0";
        let folder = unsafe { libc::mkdtemp(template.as_mut_ptr().cast()) };
        if folder.is_null() {
            return Err(std::io::Error::last_os_error().to_string());
        }
        let bytes = unsafe { std::ffi::CStr::from_ptr(folder) }.to_bytes();
        let scratch = PathBuf::from(std::ffi::OsStr::from_bytes(bytes));
        let path = scratch.join(name);
        let mut attachment = Self {
            name: name.into(),
            path,
            scratch,
            preview: None,
        };
        let mut staged = fs::OpenOptions::new()
            .write(true)
            .create_new(true)
            .mode(0o600)
            .open(&attachment.path)
            .map_err(|error| error.to_string())?;
        let bytes = io::copy(&mut source.take(MAX_FILE + 1), &mut staged)
            .map_err(|error| error.to_string())?;
        if bytes == 0 {
            return Err("Choose a readable file.".into());
        }
        if bytes > MAX_FILE {
            return Err("Choose a file up to 64 MB.".into());
        }
        if image {
            attachment.preview =
                Some(thumbnail(&attachment.path).ok_or("Fluxibri could not preview this image.")?);
        }
        Ok(attachment)
    }
}

impl Drop for Attachment {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.scratch);
    }
}

// Decode a small preview and keep the staged file for the document reader.
pub fn thumbnail(path: &Path) -> Option<Retained<NSImage>> {
    let url = NSURL::fileURLWithPath(&string(path.to_str()?));
    image_io::from_url(&url)
}

pub fn thumbnail_data(data: &objc2_foundation::NSData) -> Option<Retained<NSImage>> {
    image_io::from_data(data)
}

mod image_io {
    use super::*;
    use objc2::AnyThread;
    use objc2_foundation::{NSData, NSDictionary, NSNumber};
    use std::ffi::c_void;
    type CF = *const c_void;
    #[repr(C)]
    struct CGImage {
        _opaque: [u8; 0],
    }
    // AppKit's initializer takes a CGImageRef, including in checked debug builds.
    unsafe impl objc2::RefEncode for CGImage {
        const ENCODING_REF: objc2::Encoding =
            objc2::Encoding::Pointer(&objc2::Encoding::Struct("CGImage", &[]));
    }
    #[link(name = "ImageIO", kind = "framework")]
    unsafe extern "C" {
        static kCGImageSourceCreateThumbnailFromImageAlways: &'static NSString;
        static kCGImageSourceCreateThumbnailWithTransform: &'static NSString;
        static kCGImageSourceThumbnailMaxPixelSize: &'static NSString;
        static kCGImagePropertyPixelWidth: &'static NSString;
        static kCGImagePropertyPixelHeight: &'static NSString;
        fn CGImageSourceCreateWithURL(url: &NSURL, options: CF) -> CF;
        fn CGImageSourceCreateWithData(data: &NSData, options: CF) -> CF;
        fn CGImageSourceCopyPropertiesAtIndex(source: CF, index: usize, options: CF) -> CF;
        fn CGImageSourceCreateThumbnailAtIndex(
            source: CF,
            index: usize,
            options: CF,
        ) -> *const CGImage;
    }
    #[link(name = "CoreFoundation", kind = "framework")]
    unsafe extern "C" {
        fn CFRelease(value: CF);
    }
    pub fn from_url(url: &NSURL) -> Option<Retained<NSImage>> {
        // ImageIO returns an owned source, released by decode.
        unsafe {
            decode(
                CGImageSourceCreateWithURL(url, std::ptr::null()),
                640,
                false,
            )
        }
    }

    pub fn from_data(data: &NSData) -> Option<Retained<NSImage>> {
        // NSData is toll-free bridged to the CFData accepted by ImageIO.
        unsafe {
            decode(
                CGImageSourceCreateWithData(data, std::ptr::null()),
                240,
                true,
            )
        }
    }

    unsafe fn decode(source: CF, pixels: u32, limit_dimensions: bool) -> Option<Retained<NSImage>> {
        if source.is_null() {
            return None;
        }
        unsafe {
            if limit_dimensions && !preview_dimensions_are_safe(source) {
                CFRelease(source);
                return None;
            }
            let yes = NSNumber::numberWithBool(true);
            let pixels = NSNumber::numberWithUnsignedInt(pixels);
            let options: Retained<NSDictionary<NSString, NSNumber>> = NSDictionary::from_slices(
                &[
                    kCGImageSourceCreateThumbnailFromImageAlways,
                    kCGImageSourceCreateThumbnailWithTransform,
                    kCGImageSourceThumbnailMaxPixelSize,
                ],
                &[&yes, &yes, &pixels],
            );
            let image = CGImageSourceCreateThumbnailAtIndex(
                source,
                0,
                (&*options as *const NSDictionary<NSString, NSNumber>).cast(),
            );
            CFRelease(source);
            if image.is_null() {
                return None;
            }
            let view =
                msg_send![NSImage::alloc(), initWithCGImage: image, size: NSSize::new(0.0, 0.0)];
            CFRelease(image.cast());
            view
        }
    }

    unsafe fn preview_dimensions_are_safe(source: CF) -> bool {
        unsafe {
            let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, std::ptr::null());
            // ImageIO provides NSNumber values for these two documented pixel properties.
            let Some(values) = properties
                .cast::<NSDictionary<NSString, NSNumber>>()
                .as_ref()
            else {
                return false;
            };
            let width = values.objectForKey(kCGImagePropertyPixelWidth);
            let height = values.objectForKey(kCGImagePropertyPixelHeight);
            CFRelease(properties);
            width.zip(height).is_some_and(|(width, height)| {
                let width = width.unsignedLongLongValue();
                let height = height.unsignedLongLongValue();
                width > 0 && height > 0 && width.saturating_mul(height) <= 8_000_000
            })
        }
    }
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum BubbleAction {
    Copy,
    Share,
}

struct BubbleActionState {
    kind: BubbleAction,
    text: String,
    picker: Option<Retained<NSSharingServicePicker>>,
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = RefCell<BubbleActionState>]
    struct BubbleActionButton;

    impl BubbleActionButton {
        #[unsafe(method(performBubbleAction:))]
        fn perform(&self, _: &AnyObject) {
            let (kind, text) = {
                let state = self.ivars().borrow();
                (state.kind, state.text.clone())
            };
            match kind {
                BubbleAction::Copy => {
                    let board = NSPasteboard::generalPasteboard();
                    board.clearContents();
                    let copied = board.setString_forType(
                        &string(&text),
                        unsafe { NSPasteboardTypeString },
                    );
                    if copied {
                        let check = NSImage::imageWithSystemSymbolName_accessibilityDescription(
                            &string("checkmark"),
                            Some(&string("Copied")),
                        );
                        self.setImage(check.as_deref());
                        self.setContentTintColor(Some(&status_ok_color()));
                        unsafe {
                            let _: () = msg_send![
                                self,
                                performSelector: sel!(restoreCopyIcon),
                                withObject: Option::<&AnyObject>::None,
                                afterDelay: 1.4_f64
                            ];
                        }
                    }
                    crate::with_app(|app| {
                        app.transient_feedback(if copied {
                            "Copied to clipboard."
                        } else {
                            "Clipboard unavailable."
                        });
                    });
                }
                BubbleAction::Share => {
                    if let Some(previous) = self.ivars().borrow_mut().picker.take() {
                        previous.close();
                    }
                    let value = string(&text);
                    let item: &AnyObject = value.as_ref();
                    let items = NSArray::from_slice(&[item]);
                    let picker = unsafe {
                        NSSharingServicePicker::initWithItems(NSSharingServicePicker::alloc(), &items)
                    };
                    picker.showRelativeToRect_ofView_preferredEdge(
                        self.bounds(),
                        self,
                        NSRectEdge::MaxY,
                    );
                    self.ivars().borrow_mut().picker = Some(picker);
                }
            }
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &AnyObject) {
            glide_alpha(self, 1.0);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &AnyObject) {
            glide_alpha(self, BUBBLE_REST_ALPHA);
        }

        #[unsafe(method(restoreCopyIcon))]
        fn restore_copy_icon(&self) {
            let icon = NSImage::imageWithSystemSymbolName_accessibilityDescription(
                &string("doc.on.doc"),
                Some(&string("Copy message")),
            );
            self.setImage(icon.as_deref());
            self.setContentTintColor(Some(&NSColor::secondaryLabelColor()));
        }
    }
);

impl BubbleActionButton {
    fn new(kind: BubbleAction, text: &str, mtm: MainThreadMarker) -> Retained<Self> {
        let state = RefCell::new(BubbleActionState {
            kind,
            text: text.to_owned(),
            picker: None,
        });
        let button: Retained<Self> = unsafe {
            msg_send![
                super(Self::alloc(mtm).set_ivars(state)),
                initWithFrame: rect(0.0, 0.0, BUBBLE_ACTION_WIDTH, BUBBLE_ACTION_HEIGHT)
            ]
        };
        button.setBordered(false);
        button.setTitle(&string(""));
        button.setImagePosition(NSCellImagePosition::ImageOnly);
        let (symbol, label, hint) = match kind {
            BubbleAction::Copy => ("doc.on.doc", "Copy message", "Copy"),
            BubbleAction::Share => ("square.and.arrow.up", "Share message", "Share…"),
        };
        let image = NSImage::imageWithSystemSymbolName_accessibilityDescription(
            &string(symbol),
            Some(&string(label)),
        );
        button.setImage(image.as_deref());
        button.setContentTintColor(Some(&NSColor::secondaryLabelColor()));
        button.setToolTip(Some(&string(hint)));
        description(&button, label);
        button.setAlphaValue(BUBBLE_REST_ALPHA);
        let area = unsafe {
            NSTrackingArea::initWithRect_options_owner_userInfo(
                NSTrackingArea::alloc(),
                NSRect::ZERO,
                NSTrackingAreaOptions::MouseEnteredAndExited
                    | NSTrackingAreaOptions::ActiveInKeyWindow
                    | NSTrackingAreaOptions::InVisibleRect,
                Some(button.as_ref()),
                None,
            )
        };
        button.addTrackingArea(&area);
        unsafe {
            button.setTarget(Some(button.as_ref()));
            button.setAction(Some(sel!(performBubbleAction:)));
        }
        button
    }

    fn set_copy_text(&self, text: &str) {
        let mut state = self.ivars().borrow_mut();
        state.text.clear();
        state.text.push_str(text);
    }

    #[cfg(debug_assertions)]
    fn copy_text(&self) -> String {
        self.ivars().borrow().text.clone()
    }
}

const BUBBLE_ACTION_WIDTH: f64 = 24.0;
const BUBBLE_ACTION_HEIGHT: f64 = 20.0;
const BUBBLE_ACTION_GAP: f64 = 2.0;
const BUBBLE_PAD_X: f64 = 16.0;
const BUBBLE_PAD_TOP: f64 = 11.0;
const BUBBLE_PAD_BOTTOM: f64 = 10.0;
const BUBBLE_GAP: f64 = 14.0;
pub(crate) const TIMELINE_TOP_PAD: f64 = 14.0;
const TIMELINE_BOTTOM_PAD: f64 = 14.0;

pub struct Timeline {
    pub scroll: Retained<NSScrollView>,
    document: Retained<Canvas>,
    bubbles: Vec<Bubble>,
    inline: Option<Retained<NSView>>,
    content_width: f64,
    auto_follow: bool,
    has_draft: bool,
    bottom: f64,
    revision: u64,
    mtm: MainThreadMarker,
}

struct Bubble {
    card: Retained<NeonSurface>,
    canvas: Retained<Canvas>,
    heading: Retained<NSTextField>,
    attachment_label: Option<Retained<NSTextField>>,
    body: Retained<NSTextView>,
    rich_body: Option<crate::openui::RichBody>,
    user: bool,
    has_attachment: bool,
    is_draft: bool,
    x: f64,
    y: f64,
    width: f64,
    offset: f64,
    rich: bool,
    raw_text: String,
    copy_text: String,
    copy: Retained<BubbleActionButton>,
    share: Retained<BubbleActionButton>,
    sources: Option<SourcePanel>,
    map: Option<BubbleMap>,
}

enum BubbleMap {
    Excerpt(MapExcerpt),
    Link(Retained<NSButton>),
}

impl BubbleMap {
    fn view(&self) -> &NSView {
        match self {
            Self::Excerpt(excerpt) => &excerpt.view,
            Self::Link(button) => button,
        }
    }
}

impl Timeline {
    pub fn new(mtm: MainThreadMarker) -> Self {
        Self::new_with_follow(true, mtm)
    }

    pub fn new_archive(mtm: MainThreadMarker) -> Self {
        Self::new_with_follow(false, mtm)
    }

    fn new_with_follow(auto_follow: bool, mtm: MainThreadMarker) -> Self {
        let scroll = NSScrollView::new(mtm);
        scroll.setDrawsBackground(false);
        scroll.setHasVerticalScroller(true);
        scroll.contentView().setDrawsBackground(false);
        description(&scroll, "Conversation");
        let document = Canvas::new(rect(0.0, 0.0, CONTENT, 0.0), mtm);
        scroll.setDocumentView(Some(&document));
        Self {
            scroll,
            document,
            bubbles: Vec::new(),
            inline: None,
            content_width: CONTENT,
            auto_follow,
            has_draft: false,
            bottom: TIMELINE_TOP_PAD,
            revision: 0,
            mtm,
        }
    }

    pub fn scroll_to_top(&self) {
        let clip = self.scroll.contentView();
        clip.scrollToPoint(NSPoint::new(0.0, 0.0));
        self.scroll.reflectScrolledClipView(&clip);
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub fn scroll_origin_y(&self) -> f64 {
        self.scroll.contentView().bounds().origin.y
    }

    pub fn clear(&mut self) {
        for child in self.document.subviews().iter() {
            child.removeFromSuperview();
        }
        self.bubbles.clear();
        self.inline = None;
        self.has_draft = false;
        self.bottom = TIMELINE_TOP_PAD;
        self.revision = self.revision.wrapping_add(1);
        self.fit_inline(self.auto_follow);
        if !self.auto_follow {
            self.scroll_to_top();
        }
    }

    pub fn is_empty(&self) -> bool {
        self.bubbles.is_empty() && self.inline.is_none()
    }

    #[allow(dead_code)]
    pub fn has_draft(&self) -> bool {
        self.has_draft
    }

    pub fn set_content_width(&mut self, content_width: f64) {
        let content_width = content_width.max(180.0);
        if (self.content_width - content_width).abs() < 0.5 {
            return;
        }
        let follow = self.auto_follow && self.near_end();
        self.content_width = content_width;
        let inline_w = inline_width_for(content_width);
        let mut y = TIMELINE_TOP_PAD;
        for bubble in &mut self.bubbles {
            y = bubble.relayout(y, inline_w);
        }
        self.bottom = y;
        self.fit_inline(follow);
    }

    pub fn resize(&mut self, frame: NSRect) {
        self.set_content_width(frame.size.width);
        if self.scroll.frame() == frame {
            return;
        }
        let at_end = self.auto_follow && self.near_end();
        self.scroll.setFrame(frame);
        self.fit_inline(at_end);
    }

    fn near_end(&self) -> bool {
        self.content_bottom() - self.scroll.documentVisibleRect().max().y < 45.0
    }

    fn content_bottom(&self) -> f64 {
        if let Some(view) = &self.inline {
            self.bottom + view.frame().size.height + TIMELINE_BOTTOM_PAD
        } else if let Some(last) = self.bubbles.last() {
            last.y + last.card.frame().size.height + TIMELINE_BOTTOM_PAD
        } else {
            TIMELINE_TOP_PAD
        }
    }

    pub(crate) fn set_inline(&mut self, view: Option<&NSView>) {
        let follow = view.is_some() || self.near_end();
        if let Some(previous) = self.inline.take() {
            previous.removeFromSuperview();
        }
        if let Some(view) = view {
            self.document.addSubview(view);
            self.inline = Some(view.retain());
        }
        self.fit_inline(follow);
    }

    pub(crate) fn fit_inline(&self, follow: bool) {
        if let Some(view) = &self.inline {
            view.setFrameOrigin(NSPoint::new(INLINE_X, self.bottom));
        }
        let clip = self.scroll.contentView();
        self.document.setFrameSize(NSSize::new(
            self.content_width,
            self.content_bottom().max(clip.bounds().size.height),
        ));
        let y = (self.document.bounds().size.height - clip.bounds().size.height).max(0.0);
        if follow || clip.bounds().origin.y > y {
            clip.scrollToPoint(NSPoint::new(0.0, y));
            self.scroll.reflectScrolledClipView(&clip);
        }
    }

    pub fn set_draft(&mut self, speaker: &str, text: &str, mtm: MainThreadMarker) {
        let trimmed = text.trim();
        if trimmed.is_empty() {
            return;
        }
        if !self.has_draft {
            self.append_inner(speaker, trimmed, false, None, true, mtm);
            self.has_draft = true;
            return;
        }
        let follow = self.near_end();
        let inline_w = inline_width_for(self.content_width);
        if let Some(bubble) = self.bubbles.last_mut() {
            let speaker_ns = string(speaker);
            bubble.heading.setStringValue(&speaker_ns);
            bubble.heading.setToolTip(Some(&speaker_ns));
            let changed = bubble.set_content(trimmed, true, mtm);
            bubble.raw_text.clear();
            bubble.raw_text.push_str(trimmed);
            bubble.copy_text.clear();
            bubble.copy_text.push_str(trimmed);
            if changed {
                let y = bubble.y;
                self.bottom = bubble.relayout(y, inline_w);
                self.fit_inline(follow);
            }
        }
    }

    pub fn clear_draft(&mut self) {
        if !self.has_draft {
            return;
        }
        self.has_draft = false;
        if let Some(draft) = self.bubbles.pop() {
            draft.card.removeFromSuperview();
        }
        self.bottom = self.bubbles.last().map_or(TIMELINE_TOP_PAD, Bubble::next_y);
        self.fit_inline(false);
    }

    pub fn append(
        &mut self,
        speaker: &str,
        text: &str,
        user: bool,
        attachment: Option<&Attachment>,
        mtm: MainThreadMarker,
    ) {
        if self.has_draft {
            self.clear_draft();
        }
        self.append_inner(speaker, text, user, attachment, false, mtm);
    }

    fn append_inner(
        &mut self,
        speaker: &str,
        text: &str,
        user: bool,
        attachment: Option<&Attachment>,
        is_draft: bool,
        mtm: MainThreadMarker,
    ) {
        let follow = self.auto_follow && (user || is_draft || self.near_end());
        let heading = label(speaker, 11.0, true, mtm);
        let rich = !user;
        let body = bubble_text_view(mtm);
        let mut rich_body = None;
        if rich {
            let segments = crate::openui::parse_message_segments(text, is_draft);
            if segments
                .iter()
                .any(|seg| matches!(seg, crate::openui::MessageSegment::OpenUI(_)))
            {
                rich_body = Some(crate::openui::RichBody::new(segments, mtm));
            } else {
                set_bubble_text(&body, text, true, 14.0);
            }
        } else {
            set_bubble_text(&body, text, false, 14.0);
        }

        let inline_w = inline_width_for(self.content_width);
        let width = Bubble::measure_width(user, attachment.is_some(), &body, &heading, inline_w);
        let x = if user {
            INLINE_X + inline_w - width
        } else {
            INLINE_X
        };
        let y = self.bottom;
        let card = if user {
            let surface = NeonSurface::new(NeonStyle::UserBubble, 18.0, mtm);
            surface.set_phase(y / 1400.0);
            surface.enable_hover();
            surface
        } else if is_draft {
            let surface = NeonSurface::new(NeonStyle::Rainbow, 18.0, mtm);
            surface.set_phase(0.45);
            surface.set_glow(0.8);
            surface
        } else {
            let surface = NeonSurface::new(NeonStyle::AssistantBubble, 18.0, mtm);
            surface.set_phase(y / 1600.0);
            surface.enable_hover();
            surface
        };

        let canvas = Canvas::new(rect(0.0, 0.0, width, 1.0), mtm);
        card.addSubview(&canvas);
        let copy = BubbleActionButton::new(BubbleAction::Copy, text, mtm);
        let share = BubbleActionButton::new(BubbleAction::Share, text, mtm);
        copy.setHidden(is_draft);
        share.setHidden(is_draft);
        canvas.addSubview(&copy);
        canvas.addSubview(&share);
        heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        heading.setFrame(rect(BUBBLE_PAD_X, BUBBLE_PAD_TOP, width - 2.0 * BUBBLE_PAD_X, 17.0));
        heading.setToolTip(Some(&string(speaker)));
        canvas.addSubview(&heading);
        let mut offset = BUBBLE_PAD_TOP + 21.0;
        let mut attachment_label = None;
        if let Some(attachment) = attachment {
            if let Some(preview) = &attachment.preview {
                let image = NSImageView::new(mtm);
                image.setImage(Some(preview));
                image.setImageScaling(NSImageScaling::ScaleProportionallyDown);
                image.setFrame(rect(BUBBLE_PAD_X, offset, 220.0, 110.0));
                description(&image, &attachment.name);
                canvas.addSubview(&image);
                offset += 116.0;
            }
            let name = label(&attachment.name, 11.0, false, mtm);
            name.setFrame(rect(BUBBLE_PAD_X, offset, width - 2.0 * BUBBLE_PAD_X, 17.0));
            name.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
            name.setToolTip(Some(&string(&attachment.name)));
            name.setTextColor(Some(&NSColor::secondaryLabelColor()));
            canvas.addSubview(&name);
            attachment_label = Some(name);
            offset += 22.0;
        }
        canvas.addSubview(&body);
        if let Some(ref rb) = rich_body {
            body.setHidden(true);
            canvas.addSubview(&rb.view);
        }
        let mut bubble = Bubble {
            card,
            canvas,
            heading,
            attachment_label,
            body,
            rich_body,
            user,
            has_attachment: attachment.is_some(),
            is_draft,
            x,
            y,
            width,
            offset,
            rich,
            raw_text: text.to_owned(),
            copy_text: text.to_owned(),
            copy,
            share,
            sources: None,
            map: None,
        };
        self.document.addSubview(&bubble.card);
        self.bottom = bubble.layout();
        if !is_draft {
            fade_and_slide(&bubble.card, 8.0);
        }
        self.bubbles.push(bubble);
        self.fit_inline(follow);
        self.revision = self.revision.wrapping_add(1);
    }

    pub fn update_last(&mut self, text: &str) {
        let follow = self.near_end();
        let start_index = self.bubbles.len().checked_sub(1);
        let Some(idx) = start_index else {
            return;
        };
        let inline_w = inline_width_for(self.content_width);
        let y = self.bubbles[idx].y;
        let mtm = self.mtm;
        let bubble = &mut self.bubbles[idx];
        let changed = bubble.set_content(text, true, mtm);
        bubble.raw_text.clear();
        bubble.raw_text.push_str(text);
        bubble.copy_text.clear();
        bubble.copy_text.push_str(text);
        bubble.copy.set_copy_text(text);
        bubble.share.set_copy_text(text);
        if changed {
            self.bottom = bubble.relayout(y, inline_w);
            self.fit_inline(follow);
        }
    }

    pub fn update_last_speaker(&mut self, speaker: &str) {
        if let Some(bubble) = self.bubbles.last_mut()
            && !bubble.user
        {
            let speaker_ns = string(speaker);
            bubble.heading.setStringValue(&speaker_ns);
            bubble.heading.setToolTip(Some(&speaker_ns));
        }
    }

    pub fn add_sources(&mut self, sources: &Value, mtm: MainThreadMarker) {
        let Some(bubble) = self.bubbles.last_mut() else {
            return;
        };
        let Some(panel) = SourcePanel::new(sources, bubble.width - 2.0 * BUBBLE_PAD_X, mtm) else {
            return;
        };
        if let Some(previous) = bubble.sources.take() {
            previous.view.removeFromSuperview();
        }
        bubble.canvas.addSubview(&panel.view);
        bubble.sources = Some(panel);
        let copy = crate::answer_sources::copy_text(&bubble.raw_text, sources);
        bubble.copy_text = copy.clone();
        bubble.copy.set_copy_text(&copy);
        bubble.share.set_copy_text(&copy);
        self.bottom = bubble.layout();
        // Keep the text in view as its evidence arrives. The reader can scroll to the cards.
        self.fit_inline(false);
    }

    pub fn last_revision(&self) -> Option<u64> {
        (!self.bubbles.is_empty()).then_some(self.revision)
    }

    #[cfg(debug_assertions)]
    pub fn last_speaker(&self) -> Option<String> {
        self.bubbles
            .last()
            .map(|bubble| bubble.heading.stringValue().to_string())
    }

    #[cfg(debug_assertions)]
    pub fn last_rendered_text(&self) -> Option<String> {
        self.bubbles.last().map(|bubble| {
            if let Some(rich) = &bubble.rich_body {
                rich.combined_markdown_text()
            } else {
                bubble.body.string().to_string()
            }
        })
    }

    #[cfg(debug_assertions)]
    pub fn last_body_frame(&self) -> Option<NSRect> {
        self.bubbles.last().map(Bubble::body_frame)
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub fn last_openui_widget_count(&self) -> usize {
        self.bubbles
            .last()
            .and_then(|bubble| bubble.rich_body.as_ref())
            .map_or(0, crate::openui::RichBody::widget_count)
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    pub fn check_last_openui_layout(&self) -> crate::session::Result<()> {
        let bubble = self
            .bubbles
            .last()
            .ok_or("No bubble present for OpenUI layout check.")?;
        let rich = bubble
            .rich_body
            .as_ref()
            .ok_or("Expected native OpenUI widgets in last bubble.")?;
        rich.check_bounds()
    }

    #[cfg(debug_assertions)]
    pub fn last_actions_bottom(&self) -> Option<f64> {
        self.bubbles
            .last()
            .map(|bubble| bubble.share.frame().max().y)
    }

    #[cfg(debug_assertions)]
    pub fn first_card_frame(&self) -> Option<NSRect> {
        self.bubbles.first().map(|bubble| bubble.card.frame())
    }

    #[cfg(debug_assertions)]
    pub fn check_last_actions(&self, expected_copy: &str) -> crate::session::Result<()> {
        let bubble = self
            .bubbles
            .last()
            .ok_or("The conversation has no bubble with message actions.")?;
        if bubble.copy_text != expected_copy
            || bubble.copy.copy_text() != expected_copy
            || bubble.share.copy_text() != expected_copy
        {
            return Err(format!(
                "Message actions should copy the bubble's own text, expected {expected_copy:?}."
            ));
        }
        let body = bubble.body_frame();
        let copy = bubble.copy.frame();
        let share = bubble.share.frame();
        if copy.min().x < BUBBLE_PAD_X - 1.0
            || share.max().x > bubble.width - BUBBLE_PAD_X + 0.5
            || copy.min().y < body.max().y
            || copy.max().x + BUBBLE_ACTION_GAP > share.min().x + 0.5
            || share.max().y > bubble.card.frame().size.height
        {
            return Err("Message Copy and Share buttons must sit below the text inside the bubble.".into());
        }
        for (name, button) in [("Copy", &bubble.copy), ("Share", &bubble.share)] {
            let control: &AnyObject = button.as_ref();
            if button.isHidden()
                || !button.isEnabled()
                || button.image().is_none()
                || button.toolTip().is_none()
                || button.action() != Some(sel!(performBubbleAction:))
                || button
                    .target()
                    .as_deref()
                    .is_none_or(|target| !std::ptr::eq(target, control))
            {
                return Err(format!(
                    "The {name} action must be an active native message button with icon and tooltip."
                ));
            }
        }
        if bubble
            .sources
            .as_ref()
            .is_some_and(|sources| share.max().y > sources.view.frame().min().y)
        {
            return Err("Message actions must stay above the source panel.".into());
        }
        Ok(())
    }

    pub fn add_map_link(&mut self, places: &Value, mtm: MainThreadMarker) {
        if let Some(action) = places_button(places, mtm) {
            self.attach_map(BubbleMap::Link(action));
        }
    }

    pub fn remove_map_link(&mut self) {
        if let Some(bubble) = self.bubbles.last_mut()
            && let Some(BubbleMap::Link(button)) = &bubble.map
        {
            button.removeFromSuperview();
            bubble.map = None;
            self.bottom = bubble.layout();
            self.fit_inline(false);
        }
    }

    pub fn add_map(&mut self, revision: u64, scene: std::sync::Arc<Scene>, mtm: MainThreadMarker) {
        if self.revision != revision {
            return;
        }
        let Some(bubble) = self.bubbles.last_mut() else {
            return;
        };
        let map = BubbleMap::Excerpt(MapExcerpt::new(scene, bubble.width - 2.0 * BUBBLE_PAD_X, mtm));
        self.attach_map(map);
    }

    fn attach_map(&mut self, map: BubbleMap) {
        let Some(bubble) = self.bubbles.last_mut() else {
            return;
        };
        if let Some(previous) = bubble.map.take() {
            previous.view().removeFromSuperview();
        }
        bubble.canvas.addSubview(map.view());
        bubble.map = Some(map);
        self.bottom = bubble.layout();
        self.fit_inline(false);
    }

    #[cfg(debug_assertions)]
    pub fn last_card_frame(&self) -> Option<NSRect> {
        self.bubbles.last().map(|bubble| bubble.card.frame())
    }

    #[cfg(debug_assertions)]
    pub fn check_map(&self) -> crate::session::Result<()> {
        let Some(bubble) = self.bubbles.last() else {
            return Err("The conversation has no answer.".into());
        };
        let Some(BubbleMap::Excerpt(map)) = &bubble.map else {
            return Err("The answer with canonical places has no map excerpt.".into());
        };
        if bubble
            .sources
            .as_ref()
            .is_some_and(|sources| sources.view.frame().max().y > map.view.frame().min().y)
        {
            return Err("Cited sources should appear before the map excerpt.".into());
        }
        map.check()
    }

    #[cfg(debug_assertions)]
    pub fn check_sources(&self, images: usize, actions: usize) -> crate::session::Result<()> {
        use objc2::ClassType;
        use objc2_foundation::NSObjectProtocol;
        let panel = self
            .bubbles
            .last()
            .and_then(|bubble| bubble.sources.as_ref())
            .ok_or("The answer has no source panel.")?;
        let mut image_count = 0;
        let mut action_count = 0;
        for child in panel.view.subviews().iter() {
            let frame = child.frame();
            if frame.min().x < 0.0
                || frame.max().x > panel.view.bounds().size.width + 0.5
                || frame.min().y < 0.0
                || frame.max().y > panel.height + 0.5
            {
                return Err("A source control is outside the visible panel bounds.".into());
            }
            image_count += usize::from(child.isKindOfClass(NSImageView::class()));
            if let Ok(button) = child.downcast::<NSButton>() {
                let control: &AnyObject = button.as_ref();
                if !button.isEnabled()
                    || button.action() != Some(objc2::sel!(openSource:))
                    || button
                        .target()
                        .as_deref()
                        .is_none_or(|target| !std::ptr::eq(target, control))
                {
                    return Err("A source action has no active native button target.".into());
                }
                action_count += 1;
            }
        }
        if (image_count, action_count) != (images, actions) {
            return Err(format!(
                "Expected {images} source previews and {actions} actions, got {image_count} previews and {action_count} actions."
            ));
        }
        Ok(())
    }
}

impl Bubble {
    fn measure_width(
        user: bool,
        has_attachment: bool,
        body: &NSTextView,
        heading: &NSTextField,
        inline_w: f64,
    ) -> f64 {
        if user {
            // Cap user bubbles at ~72% of column width for readable chat rhythm on wide screens.
            let limit = (inline_w * 0.72)
                .floor()
                .min(inline_w - 36.0)
                .max(160.0)
                .min(inline_w);
            if has_attachment {
                limit
            } else {
                let text_width = measure_text_view_natural_width(body);
                (text_width.max(heading.fittingSize().width) + 2.0 * BUBBLE_PAD_X + 6.0)
                    .ceil()
                    .clamp(92.0, limit)
            }
        } else {
            // Cap assistant bubbles at ~92% of column width.
            (inline_w * 0.92).floor().max(220.0).min(inline_w)
        }
    }

    fn next_y(&self) -> f64 {
        self.y + self.card.frame().size.height + BUBBLE_GAP
    }

    fn relayout(&mut self, y: f64, inline_w: f64) -> f64 {
        self.y = y;
        self.width = Self::measure_width(
            self.user,
            self.has_attachment,
            &self.body,
            &self.heading,
            inline_w,
        );
        self.x = if self.user {
            INLINE_X + inline_w - self.width
        } else {
            INLINE_X
        };
        self.heading.setFrame(rect(
            BUBBLE_PAD_X,
            BUBBLE_PAD_TOP,
            (self.width - 2.0 * BUBBLE_PAD_X).max(40.0),
            17.0,
        ));
        if let Some(name) = &self.attachment_label {
            let label_y = name.frame().origin.y;
            name.setFrame(rect(
                BUBBLE_PAD_X,
                label_y,
                (self.width - 2.0 * BUBBLE_PAD_X).max(40.0),
                17.0,
            ));
        }
        self.layout()
    }

    #[cfg_attr(not(debug_assertions), allow(dead_code))]
    fn body_frame(&self) -> NSRect {
        if let Some(rich) = &self.rich_body {
            rich.view.frame()
        } else {
            self.body.frame()
        }
    }

    fn set_content(&mut self, text: &str, allow_streaming: bool, mtm: MainThreadMarker) -> bool {
        if !self.rich {
            if self.raw_text == text {
                return false;
            }
            set_bubble_text(&self.body, text, false, 14.0);
            return true;
        }
        let segments = crate::openui::parse_message_segments(text, allow_streaming);
        let has_openui = segments
            .iter()
            .any(|seg| matches!(seg, crate::openui::MessageSegment::OpenUI(_)));
        if has_openui {
            self.body.setHidden(true);
            if let Some(existing) = &mut self.rich_body {
                existing.update(segments, mtm)
            } else {
                let rb = crate::openui::RichBody::new(segments, mtm);
                self.canvas.addSubview(&rb.view);
                self.rich_body = Some(rb);
                true
            }
        } else {
            let had_rich = self.rich_body.take().is_some_and(|old| {
                old.view.removeFromSuperview();
                true
            });
            self.body.setHidden(false);
            if !had_rich && self.raw_text == text {
                return false;
            }
            set_bubble_text(&self.body, text, true, 14.0);
            true
        }
    }

    fn layout(&mut self) -> f64 {
        let width = (self.width - 2.0 * BUBBLE_PAD_X).max(40.0);
        let text_height = if let Some(rich) = &mut self.rich_body {
            self.body.setHidden(true);
            let h = rich.relayout(width);
            rich.view.setFrame(rect(BUBBLE_PAD_X, self.offset, width, h));
            h
        } else {
            self.body.setHidden(false);
            let h = measure_text_view_height(&self.body, width);
            self.body
                .setFrame(rect(BUBBLE_PAD_X, self.offset, width, h));
            h
        };
        let mut content_bottom = if self.is_draft {
            self.offset + text_height + 2.0
        } else {
            let action_y = self.offset + text_height + 6.0;
            let share_x = self.width - BUBBLE_PAD_X - BUBBLE_ACTION_WIDTH;
            let copy_x = share_x - BUBBLE_ACTION_GAP - BUBBLE_ACTION_WIDTH;
            self.copy
                .setFrame(rect(copy_x, action_y, BUBBLE_ACTION_WIDTH, BUBBLE_ACTION_HEIGHT));
            self.share
                .setFrame(rect(share_x, action_y, BUBBLE_ACTION_WIDTH, BUBBLE_ACTION_HEIGHT));
            action_y + BUBBLE_ACTION_HEIGHT
        };
        if let Some(panel) = &mut self.sources {
            panel.relayout(width);
            panel
                .view
                .setFrame(rect(BUBBLE_PAD_X, content_bottom + 10.0, width, panel.height));
            content_bottom += 10.0 + panel.height;
        }
        match &self.map {
            Some(BubbleMap::Excerpt(map)) => {
                map.set_width(width);
                let height = map.view.frame().size.height;
                map.view
                    .setFrameOrigin(NSPoint::new(BUBBLE_PAD_X, content_bottom + 10.0));
                content_bottom += 10.0 + height;
            }
            Some(BubbleMap::Link(button)) => {
                button.setFrame(rect(
                    BUBBLE_PAD_X,
                    content_bottom + 10.0,
                    button_width(button),
                    CONTROL_HEIGHT,
                ));
                content_bottom += 10.0 + CONTROL_HEIGHT;
            }
            None => {}
        }
        let height = content_bottom + BUBBLE_PAD_BOTTOM;
        self.card.setFrame(rect(self.x, self.y, self.width, height));
        self.canvas.setFrameSize(NSSize::new(self.width, height));
        self.y + height + BUBBLE_GAP
    }
}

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
    Rgb(a.0 + (b.0 - a.0) * f, a.1 + (b.1 - a.1) * f, a.2 + (b.2 - a.2) * f)
}

/// 0.0..=1.0 breathing value for neon borders; steady when Reduce Motion is on.
pub fn pulse(elapsed: std::time::Duration) -> f64 {
    if reduce_motion() {
        return 1.0;
    }
    let phase = elapsed.as_secs_f64() / crate::theme::PULSE_SECONDS * std::f64::consts::TAU;
    0.5 + 0.5 * phase.sin()
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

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
    fn attachments_copy_from_allowed_roots_into_private_storage() {
        let original = Attachment::stage("receipt.txt", &b"EUR 42"[..]).unwrap();
        let path = original.path.canonicalize().unwrap();
        assert!(Attachment::open(path.clone(), &[]).is_err());
        let root = path.parent().unwrap().to_path_buf();
        let copy = Attachment::open(path.clone(), &[root]).unwrap();
        assert_ne!(copy.path.canonicalize().unwrap(), path);
        assert_eq!(fs::read(&copy.path).unwrap(), b"EUR 42");
        assert_eq!(
            copy.path.metadata().unwrap().permissions().mode() & 0o777,
            0o600
        );
        let staged = copy.path.clone();
        drop(copy);
        assert!(!staged.exists());
        assert!(path.exists());
    }

    #[test]
    fn voice_pipeline_renders_stages_fallbacks_and_cluster_compact_labels() {
        assert_eq!(format_cluster_compact(4, 0, 2, 0, 0), "4 online, 2 standby");
        assert_eq!(format_cluster_compact(4, 1, 2, 0, 1), "1 active · 4 online");
        assert_eq!(format_cluster_compact(0, 0, 3, 0, 0), "3 standby");
        assert_eq!(format_cluster_compact(0, 0, 0, 2, 0), "2 offline");
        assert_eq!(format_cluster_compact(0, 0, 0, 0, 0), "");

        assert_eq!(tool_stage_label("web_search"), "Searching the web");
        assert_eq!(tool_stage_label("system_status"), "Checking devices & energy");
        assert_eq!(tool_stage_label("power_status"), "Checking solar power");
        assert_eq!(tool_stage_label("memory_search"), "Checking saved memory");
        assert_eq!(tool_stage_label("workspace_export"), "Updating workspace");
        assert_eq!(tool_stage_label("custom_tool"), "Running custom_tool");
        assert_eq!(tool_stage_label(""), "Using a tool");

        let mut vp = VoicePipelineState::default();
        assert_eq!(
            vp.render_pipeline("transcribing", "", "", None, ""),
            "● Ear › ○ Brain › ○ Mouth"
        );
        vp.asr_mode = "remote".into();
        vp.asr_fallback = true;
        assert_eq!(
            vp.render_pipeline("asr_fallback", "", "", None, ""),
            "● Ear (remote fallback) › ○ Brain › ○ Mouth"
        );
        vp.asr_fallback = false;
        vp.asr_mode = "local".into();
        vp.asr_model = "asr-pack".into();
        vp.route_phase = "waking".into();
        assert_eq!(
            vp.render_pipeline("waking", "gpu-box", "large-12b", Some(false), ""),
            "✓ Ear (local · asr-pack) › ● Brain (gpu-box · large-12b, waking) › ○ Mouth"
        );
        vp.route_phase = "generating".into();
        assert_eq!(
            vp.render_pipeline("tool", "gpu-box", "large-12b", Some(true), ""),
            "✓ Ear (local · asr-pack) › ✓ Brain (gpu-box · large-12b, warm) › ● Tool › ○ Mouth"
        );
        vp.tts_tier = "quality".into();
        vp.tts_model = "voice-hd".into();
        vp.tts_fallback = true;
        assert_eq!(
            vp.render_pipeline("tts_fallback", "gpu-box", "large-12b", Some(true), ""),
            "✓ Ear (local · asr-pack) › ✓ Brain (gpu-box · large-12b, warm) › ● Mouth (quality · voice-hd, fallback)"
        );
        assert_eq!(
            vp.render_pipeline("speaking", "gpu-box", "large-12b", Some(true), "4 workers online"),
            "✓ Ear (local · asr-pack) › ✓ Brain (gpu-box · large-12b, warm) › ✓ Tool › ● Mouth (quality · voice-hd, fallback)"
        );
    }

    #[test]
    fn turn_budget_parses_live_and_alias_payloads_and_builds_responsive_candidates() {
        let live = TurnBudgetState::from_event(&serde_json::json!({
            "kind": "budget",
            "used_tokens": 3240,
            "context_window": 16384,
            "context_pct": 19.8,
            "tool_round": 2,
            "max_tool_rounds": 6,
            "pruned_count": 1,
            "saved_tokens": 820,
            "power_tier": "large",
            "power_tokens": 1024,
            "power_surplus_w": 1540.0,
            "meter": "[turn-budget] ctx=3240/16384 (20%) | round=2/6 | gate=large/1024tok/+1540W | pruned=1 (-820tok)"
        }))
        .unwrap();
        let candidates = live.candidates();
        assert_eq!(
            candidates[0],
            "ctx ~3.2k/16k (20%) · round 2/6 · pruned 1 (-820) · gate large · 1024 tok"
        );
        assert!(candidates.contains(&"ctx ~3.2k/16k (20%) · round 2/6 · pruned 1".to_owned()));
        assert!(candidates.contains(&"ctx ~3.2k/16k (20%) · r2/6 · pruned 1".to_owned()));
        assert_eq!(candidates.last().map(String::as_str), Some("ctx ~3.2k/16k (20%)"));
        assert!(live.tooltip().starts_with("[turn-budget] ctx=3240/16384"));

        let alias = TurnBudgetState::from_event(&serde_json::json!({
            "kind": "budget",
            "estimated_tokens": 2048,
            "context_window": 8192,
            "usage_pct": 25.0,
            "round": 1,
            "max_rounds": 3,
            "pruned_tool_outputs": 0,
            "power_tier": "small",
            "power_max_tokens": 512
        }))
        .unwrap();
        let alias_cands = alias.candidates();
        assert!(alias_cands.contains(&"ctx ~2k/8k (25%) · round 1/3".to_owned()));
        assert!(!alias_cands[0].contains("pruned"));

        assert!(TurnBudgetState::from_event(&serde_json::json!({"kind": "budget"})).is_none());
    }

    #[test]
    fn theme_text_pairs_meet_wcag_aa_contrast() {
        use crate::theme::*;
        let white = Rgb(1.0, 1.0, 1.0);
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
