use crate::answer_sources::SourcePanel;
use crate::map::{MapExcerpt, Scene, places_button};
use block2::RcBlock;
use objc2::rc::Retained;
use objc2::runtime::{AnyClass, AnyObject, ProtocolObject};
use objc2::{AllocAnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, Message, define_class, msg_send, sel};
use objc2_app_kit::*;
use objc2_foundation::{
    NSArray, NSAttributedString, NSMutableAttributedString, NSNumber, NSPoint, NSRange, NSRect,
    NSRectEdge, NSSize, NSString, NSURL,
};
use serde_json::Value;
use std::cell::RefCell;
use std::fs;
use std::io::{self, Read};
use std::os::unix::ffi::OsStrExt;
use std::os::unix::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};

pub const WIDTH: f64 = 540.0;
pub const MIN_WIDTH: f64 = 456.0;
pub const MIN_HEIGHT: f64 = 320.0;
pub const INSET: f64 = 16.0;
pub const CONTENT: f64 = WIDTH - 2.0 * INSET;
pub const GAP: f64 = 8.0;
pub const CONTROL_HEIGHT: f64 = 28.0;
pub const ACTIVITY_CARD_HEIGHT: f64 = 50.0;
const INLINE_X: f64 = 3.0;
// Leave space for a legacy scrollbar and an outside margin.
pub(crate) const INLINE_WIDTH: f64 = CONTENT - 22.0;

pub fn inline_width_for(content_width: f64) -> f64 {
    (content_width - 22.0).max(160.0)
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

define_class!(
    #[unsafe(super(NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    pub struct Canvas;

    impl Canvas {
        #[unsafe(method(isFlipped))]
        fn flipped(&self) -> bool { true }

        #[unsafe(method(draggingEntered:))]
        fn drag_entered(&self, sender: &ProtocolObject<dyn NSDraggingInfo>) -> NSDragOperation {
            if crate::can_drop() && dropped_path(&sender.draggingPasteboard()).is_some() {
                NSDragOperation::Copy
            } else {
                NSDragOperation::None
            }
        }

        #[unsafe(method(performDragOperation:))]
        fn drop_file(&self, sender: &ProtocolObject<dyn NSDraggingInfo>) -> bool {
            dropped_path(&sender.draggingPasteboard()).is_some_and(crate::drop_file)
        }
    }
);

impl Canvas {
    pub fn new(frame: NSRect, mtm: MainThreadMarker) -> Retained<Self> {
        unsafe { msg_send![Self::alloc(mtm), initWithFrame: frame] }
    }

    pub fn enable_drop(&self) {
        self.registerForDraggedTypes(&NSArray::from_slice(&[unsafe { NSPasteboardTypeFileURL }]));
    }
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

fn wrapping_text(text: &str, size: f64, mtm: MainThreadMarker) -> Retained<NSTextField> {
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

pub fn set_rich_text(field: &NSTextField, text: &str, size: f64) {
    field.setAttributedStringValue(&rich_attributed(text, size));
}

fn add_attribute(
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

fn style_color(style: &crate::markdown::InlineStyle, block: &crate::markdown::BlockKind) -> Retained<NSColor> {
    if style.link {
        NSColor::linkColor()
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

fn paragraph_style(kind: &crate::markdown::BlockKind, first: bool) -> Retained<NSMutableParagraphStyle> {
    let style = NSMutableParagraphStyle::new();
    style.setLineBreakMode(NSLineBreakMode::ByWordWrapping);
    style.setLineSpacing(2.0);
    match kind {
        crate::markdown::BlockKind::Paragraph => {
            style.setParagraphSpacing(6.0);
        }
        crate::markdown::BlockKind::Heading(_) => {
            style.setLineSpacing(1.0);
            style.setParagraphSpacing(4.0);
            style.setParagraphSpacingBefore(if first { 0.0 } else { 7.0 });
        }
        crate::markdown::BlockKind::List {
            depth,
            marker_chars,
        } => {
            let indent = 5.0 + *depth as f64 * 14.0;
            style.setFirstLineHeadIndent(indent);
            style.setHeadIndent(indent + *marker_chars as f64 * 7.0);
            style.setLineSpacing(1.5);
            style.setParagraphSpacing(3.0);
        }
        crate::markdown::BlockKind::Quote => {
            style.setFirstLineHeadIndent(8.0);
            style.setHeadIndent(8.0);
            style.setParagraphSpacing(4.0);
        }
        crate::markdown::BlockKind::Code => {
            style.setFirstLineHeadIndent(4.0);
            style.setHeadIndent(4.0);
            style.setLineSpacing(0.5);
            style.setParagraphSpacing(0.0);
        }
        crate::markdown::BlockKind::Rule => {
            style.setAlignment(NSTextAlignment::Center);
            style.setLineSpacing(0.0);
            style.setParagraphSpacing(6.0);
            style.setParagraphSpacingBefore(if first { 0.0 } else { 2.0 });
        }
        crate::markdown::BlockKind::Table => {
            style.setFirstLineHeadIndent(0.0);
            style.setHeadIndent(0.0);
            style.setLineSpacing(0.5);
            style.setParagraphSpacing(0.0);
        }
        crate::markdown::BlockKind::DisplayMath => {
            style.setAlignment(NSTextAlignment::Center);
            style.setParagraphSpacing(6.0);
            style.setParagraphSpacingBefore(if first { 0.0 } else { 2.0 });
        }
    }
    style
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
        first: bool,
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
                first: index == 0,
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
            let background = NSColor::labelColor().colorWithAlphaComponent(0.08);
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
        let style = paragraph_style(&paragraph.kind, paragraph.first);
        add_attribute(
            &attributed,
            unsafe { NSParagraphStyleAttributeName },
            style.as_ref(),
            paragraph.range,
        );
    }
    attributed.into_super()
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

/// A separate line for feedback, expanding with wrapped text and scrolling
/// when a backend supplies more detail than fits in a compact window.
pub struct Notice {
    pub scroll: Retained<NSScrollView>,
    document: Retained<Canvas>,
    text: Retained<NSTextField>,
    height: f64,
}

impl Notice {
    pub fn new(mtm: MainThreadMarker) -> Self {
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
            scroll,
            document,
            text,
            height: 0.0,
        }
    }

    pub fn height(&self) -> f64 {
        self.height
    }

    pub fn set(&mut self, message: &str, width: f64) -> bool {
        self.set_visible(message, width, 3.0 * line_height(&self.text), true)
    }

    pub fn set_limited(&mut self, message: &str, width: f64, available: f64, reset: bool) {
        let line = line_height(&self.text);
        let visible = ((available - 3.0) / line).floor().max(1.0) * line;
        self.set_visible(message, width, visible, reset);
    }

    fn set_visible(&mut self, message: &str, width: f64, visible: f64, reset: bool) -> bool {
        let previous = self.height;
        let clip = self.scroll.contentView();
        let offset = clip.bounds().origin;
        let message = message.trim();
        let text = string(message);
        self.text.setStringValue(&text);
        self.text
            .setToolTip((!message.is_empty()).then_some(&*text));
        let measured = if message.is_empty() {
            0.0
        } else {
            wrapping_height(&self.text, width)
        };
        // Show complete initial lines and a native scroller for further detail.
        let overflow = measured > visible + 3.0;
        self.height = if overflow { visible } else { measured };
        self.scroll.setHasVerticalScroller(overflow);
        self.scroll.setHidden(self.height == 0.0);
        let origin = self.scroll.frame().origin;
        self.place(origin.x, origin.y, width);
        let bottom = (self.document.frame().size.height - clip.bounds().size.height).max(0.0);
        clip.scrollToPoint(if reset {
            NSPoint::new(0.0, 0.0)
        } else {
            NSPoint::new(offset.x, offset.y.min(bottom))
        });
        self.scroll.reflectScrolledClipView(&clip);
        previous != self.height
    }

    #[cfg(debug_assertions)]
    pub fn rendered(&self) -> String {
        self.text.stringValue().to_string()
    }

    pub fn place(&self, x: f64, y: f64, width: f64) {
        self.scroll.setFrame(rect(x, y, width, self.height));
        if self.height == 0.0 {
            return;
        }
        let width = self.scroll.contentSize().width.max(1.0);
        let height = wrapping_height(&self.text, width);
        self.document.setFrameSize(NSSize::new(width, height));
        self.text.setFrame(rect(0.0, 0.0, width, height));
    }
}

/// Live request telemetry card: shows where a request is running (channel + model),
/// current pipeline stage, elapsed time, and intermediate tool/section findings.
pub struct ActivityCard {
    pub surface: Retained<NSBox>,
    canvas: Retained<Canvas>,
    spinner: Retained<NSProgressIndicator>,
    pub headline: Retained<NSTextField>,
    pub badge: Retained<NSTextField>,
    pub detail: Retained<NSTextField>,
    active: bool,
    pub has_structured: bool,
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
}

impl ActivityCard {
    pub fn new(mtm: MainThreadMarker) -> Self {
        let surface = inset_surface(mtm);
        surface.setContentViewMargins(NSSize::new(0.0, 0.0));
        surface.setCornerRadius(12.0);
        surface.setBorderWidth(1.0);
        surface.setBorderColor(&crate::views::neon_pink().colorWithAlphaComponent(0.5));
        surface.setFillColor(&crate::views::neon_cyan().colorWithAlphaComponent(0.06));
        surface.setHidden(true);
        description(&surface, "Active request progress");

        let canvas = Canvas::new(rect(0.0, 0.0, CONTENT, ACTIVITY_CARD_HEIGHT), mtm);
        surface.setContentView(Some(&canvas));

        let spinner = NSProgressIndicator::new(mtm);
        spinner.setStyle(NSProgressIndicatorStyle::Spinning);
        spinner.setControlSize(NSControlSize::Small);
        spinner.setIndeterminate(true);
        spinner.setDisplayedWhenStopped(false);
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

        Self {
            surface,
            canvas,
            spinner,
            headline,
            badge,
            detail,
            active: false,
            has_structured: false,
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
        }
    }

    pub fn is_active(&self) -> bool {
        self.active
    }

    pub fn height(&self) -> f64 {
        if self.active {
            ACTIVITY_CARD_HEIGHT
        } else {
            0.0
        }
    }

    pub fn start(&mut self, opening: &str, now: std::time::Instant) {
        self.active = true;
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
        self.surface.setHidden(false);
        fade(&self.surface);
        unsafe { self.spinner.startAnimation(None) };
        self.refresh_labels(now);
    }

    pub fn stop(&mut self) {
        self.active = false;
        self.has_structured = false;
        self.started = None;
        unsafe { self.spinner.stopAnimation(None) };
        self.surface.setHidden(true);
    }

    pub fn tick(&mut self, now: std::time::Instant) {
        if self.active {
            if let Some(started) = self.started {
                let glow = pulse(now.saturating_duration_since(started));
                self.surface
                    .setBorderColor(&themed(crate::theme::PINK, 0.35 + 0.5 * glow));
                self.surface
                    .setFillColor(&themed(crate::theme::CYAN, 0.04 + 0.06 * glow));
            }
            self.refresh_labels(now);
        }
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
            "route" => {
                if let Some(m) = event["model"].as_str().filter(|s| !s.is_empty()) {
                    self.model = m.to_owned();
                }
                if let Some(c) = event["channel"].as_str().filter(|s| !s.is_empty()) {
                    self.channel = c.to_owned();
                }
                if let Some(t) = event["tier"].as_str().filter(|s| !s.is_empty()) {
                    self.tier = t.to_owned();
                }
                if let Some(w) = event["warm"].as_bool() {
                    self.warm = Some(w);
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
                if self.stage_code == "admitting" {
                    if self.warm == Some(false) {
                        self.stage_code = "waking".into();
                        let target = if self.channel.is_empty() { "worker" } else { &self.channel };
                        self.stage_label = format!("Waking {target} (cold start)");
                    } else {
                        self.stage_code = "thinking".into();
                        self.stage_label = "Thinking on worker".into();
                    }
                }
            }
            "stage" => {
                let stage = event["stage"].as_str().unwrap_or("thinking");
                self.stage_code = stage.to_owned();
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
                        ("admitting" | "routing", _) => "Routing via Powergate".into(),
                        ("waking", _) => {
                            let target = if self.channel.is_empty() { "worker" } else { &self.channel };
                            format!("Waking {target} (cold start)")
                        }
                        ("thinking", _) => "Thinking".into(),
                        ("tool", "web_search") => "Searching the web".into(),
                        ("tool", "web_fetch" | "browser_open") => "Reading web source".into(),
                        ("tool", "document_read") => "Reading local document".into(),
                        ("tool", "memory_search" | "work_recall") => "Checking saved memory".into(),
                        ("tool", "power_status") => "Reading solar & power telemetry".into(),
                        ("tool", "system_status") => "Checking devices & solar power".into(),
                        ("tool", "note_write") => "Saving household note".into(),
                        ("tool", name) if !name.is_empty() => format!("Running {name}"),
                        ("tool", _) => "Running tool".into(),
                        ("processing", _) => "Synthesizing findings".into(),
                        ("outline", _) => "Planning dossier outline".into(),
                        ("writing", _) => {
                            if let Some((done, total)) = self.sections_done {
                                format!("Writing section {} of {total}", (done + 1).min(total.max(1)))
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
                    .filter(|s| !s.trim().is_empty())
                {
                    self.finding = text.trim().to_owned();
                }
            }
            "draft" => {
                if self.stage_code != "writing" {
                    self.stage_code = "streaming".into();
                    self.stage_label = "Streaming answer".into();
                }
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

    fn refresh_labels(&self, now: std::time::Instant) {
        let secs = self
            .started
            .map_or(0.0, |t| now.saturating_duration_since(t).as_secs_f64());
        let location = match (!self.channel.is_empty() && self.channel != "default", !self.model.is_empty()) {
            (true, true) => format!("{} · {}", self.channel, self.model),
            (false, true) => self.model.clone(),
            (true, false) => self.channel.clone(),
            (false, false) => "Powergate".into(),
        };
        let badge_text = format!("{location} · {secs:.1}s");
        let headline_ns = string(&self.stage_label);
        let badge_ns = string(&badge_text);
        self.headline.setStringValue(&headline_ns);
        self.headline.setToolTip(Some(&headline_ns));
        self.badge.setStringValue(&badge_ns);
        self.badge.setToolTip(Some(&badge_ns));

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
        let step_line = if !self.finding.is_empty() {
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
                    let target = if self.channel.is_empty() { "worker" } else { &self.channel };
                    format!("✓ Powergate{power_note}  ›  ● Waking {target} (cold)  ›  ○ Answer")
                }
                "tool" => format!("✓ Powergate{power_note}  ›  ● Research{worker_state}  ›  ○ Answer"),
                "streaming" | "writing" => {
                    format!("✓ Powergate{power_note}  ›  ✓ Worker{worker_state}  ›  ● Answer")
                }
                _ => format!("✓ Powergate{power_note}  ›  ● Worker{worker_state}  ›  ○ Answer"),
            }
        };
        let detail_ns = string(&step_line);
        self.detail.setStringValue(&detail_ns);
        let tip = if self.rejected.is_empty() {
            step_line.clone()
        } else {
            format!("{step_line}\nSkipped: {}", self.rejected.join(", "))
        };
        self.detail.setToolTip(Some(&string(&tip)));
        let bounds = self.surface.frame();
        if bounds.size.width > 1.0 {
            self.layout_inner(bounds.size.width);
        }
    }

    fn layout_inner(&self, width: f64) {
        self.canvas
            .setFrame(rect(0.0, 0.0, width, ACTIVITY_CARD_HEIGHT));
        self.spinner.setFrame(rect(10.0, 7.0, 16.0, 16.0));
        let max_badge = (width * 0.58).floor().max(90.0);
        let badge_w = self.badge.fittingSize().width.ceil().min(max_badge);
        let badge_x = (width - 10.0 - badge_w).max(32.0);
        self.badge.setFrame(rect(badge_x, 7.0, badge_w, 16.0));
        let head_w = (badge_x - 32.0 - 6.0).max(40.0);
        self.headline.setFrame(rect(30.0, 6.0, head_w, 18.0));
        self.detail
            .setFrame(rect(10.0, 27.0, (width - 20.0).max(40.0), 16.0));
    }

    pub fn place(&self, x: f64, y: f64, width: f64) {
        if !self.active {
            return;
        }
        self.surface
            .setFrame(rect(x, y, width, ACTIVITY_CARD_HEIGHT));
        self.layout_inner(width);
    }
}

pub fn description(field: &NSView, title: &str) {
    // All accessibility labels are owned by the native view and follow its lifetime.
    unsafe {
        let _: () = msg_send![field, setAccessibilityLabel: &*string(title)];
    }
}

pub fn button(
    title: &str,
    icon: Option<&str>,
    tag: isize,
    target: &AnyObject,
    mtm: MainThreadMarker,
) -> Retained<NSButton> {
    let button = NSButton::new(mtm);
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

pub fn voice_material(frame: NSRect, mtm: MainThreadMarker) -> Retained<NSView> {
    let workspace = NSWorkspace::sharedWorkspace();
    if workspace.accessibilityDisplayShouldReduceTransparency() {
        let surface = inset_surface(mtm);
        surface.setFillColor(&NSColor::windowBackgroundColor());
        surface.setFrame(frame);
        return Retained::into_super(surface);
    }
    if let Some(class) = AnyClass::get(c"NSGlassEffectView") {
        // Resolve the class at runtime to preserve the macOS 13 deployment target.
        let glass: Retained<NSView> = unsafe { msg_send![class, new] };
        glass.setFrame(frame);
        unsafe {
            let _: () = msg_send![&*glass, setCornerRadius: 15.0_f64];
        }
        return glass;
    }
    let material = NSVisualEffectView::initWithFrame(NSVisualEffectView::alloc(mtm), frame);
    material.setMaterial(NSVisualEffectMaterial::HeaderView);
    material.setBlendingMode(NSVisualEffectBlendingMode::WithinWindow);
    Retained::into_super(material)
}

pub fn inset_surface(mtm: MainThreadMarker) -> Retained<NSBox> {
    let surface = NSBox::new(mtm);
    surface.setBoxType(NSBoxType::Custom);
    surface.setTitlePosition(NSTitlePosition::NoTitle);
    surface.setBorderWidth(0.5);
    surface.setBorderColor(&NSColor::separatorColor());
    surface.setFillColor(&NSColor::controlBackgroundColor());
    surface.setCornerRadius(10.0);
    surface
}

const BUBBLE_REST_ALPHA: f64 = 0.62;

/// Hover feedback: glide to `alpha`, or jump when Reduce Motion is on.
fn glide_alpha(view: &NSView, alpha: f64) {
    if NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceMotion() {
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

fn fade(view: &NSView) {
    if !view.window().is_some_and(|window| window.isVisible())
        || NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceMotion()
    {
        return;
    }
    view.setWantsLayer(true);
    view.setAlphaValue(0.0);
    NSAnimationContext::runAnimationGroup(&RcBlock::new(
        |context: std::ptr::NonNull<NSAnimationContext>| {
            // AppKit runs the changes block synchronously.
            unsafe {
                context.as_ref().setDuration(0.16);
                let animator: Retained<AnyObject> = msg_send![view, animator];
                let _: () = msg_send![&*animator, setAlphaValue: 1.0_f64];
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
                        self.setContentTintColor(Some(&crate::views::themed(crate::theme::LIME, 1.0)));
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

pub struct Timeline {
    pub scroll: Retained<NSScrollView>,
    document: Retained<Canvas>,
    bubbles: Vec<Bubble>,
    inline: Option<Retained<NSView>>,
    content_width: f64,
    has_draft: bool,
    bottom: f64,
    revision: u64,
}

struct Bubble {
    card: Retained<NSBox>,
    canvas: Retained<Canvas>,
    heading: Retained<NSTextField>,
    attachment_label: Option<Retained<NSTextField>>,
    body: Retained<NSTextField>,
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
            has_draft: false,
            bottom: 8.0,
            revision: 0,
        }
    }

    pub fn clear(&mut self) {
        for child in self.document.subviews().iter() {
            child.removeFromSuperview();
        }
        self.bubbles.clear();
        self.inline = None;
        self.has_draft = false;
        self.bottom = 8.0;
        self.revision = self.revision.wrapping_add(1);
        self.fit_inline(true);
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
        let follow = self.near_end();
        self.content_width = content_width;
        let inline_w = inline_width_for(content_width);
        let mut y = 8.0;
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
        let at_end = self.near_end();
        self.scroll.setFrame(frame);
        self.fit_inline(at_end);
    }

    fn near_end(&self) -> bool {
        self.content_bottom() - self.scroll.documentVisibleRect().max().y < 45.0
    }

    fn content_bottom(&self) -> f64 {
        self.bottom
            + self
                .inline
                .as_ref()
                .map_or(0.0, |view| view.frame().size.height + GAP)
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
            set_rich_text(&bubble.body, trimmed, 14.0);
            bubble.raw_text.clear();
            bubble.raw_text.push_str(trimmed);
            bubble.copy_text.clear();
            bubble.copy_text.push_str(trimmed);
            let y = bubble.y;
            self.bottom = bubble.relayout(y, inline_w);
            self.fit_inline(follow);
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
        self.bottom = self.bubbles.last().map_or(8.0, Bubble::next_y);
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
        let follow = user || is_draft || self.near_end();
        let heading = label(speaker, 11.0, true, mtm);
        let rich = !user;
        let body = wrapping_text("", 14.0, mtm);
        if rich {
            set_rich_text(&body, text, 14.0);
        } else {
            body.setStringValue(&string(text));
        }

        let inline_w = inline_width_for(self.content_width);
        let width = Bubble::measure_width(user, attachment.is_some(), &body, &heading, inline_w);
        let x = if user {
            INLINE_X + inline_w - width
        } else {
            INLINE_X
        };
        let y = self.bottom;
        let card = NSBox::new(mtm);
        card.setBoxType(NSBoxType::Custom);
        card.setContentViewMargins(NSSize::new(0.0, 0.0));
        card.setCornerRadius(14.0);
        if user {
            card.setBorderWidth(0.75);
            card.setBorderColor(&crate::views::neon_cyan().colorWithAlphaComponent(0.32));
            card.setFillColor(&crate::views::neon_cyan().colorWithAlphaComponent(0.14));
        } else if is_draft {
            card.setBorderWidth(1.0);
            card.setBorderColor(&crate::views::neon_cyan().colorWithAlphaComponent(0.45));
            card.setFillColor(&crate::views::neon_cyan().colorWithAlphaComponent(0.06));
        } else {
            card.setBorderWidth(0.75);
            card.setBorderColor(&NSColor::separatorColor());
            card.setFillColor(&NSColor::controlBackgroundColor());
        }

        let canvas = Canvas::new(rect(0.0, 0.0, width, 1.0), mtm);
        card.setContentView(Some(&canvas));
        let copy = BubbleActionButton::new(BubbleAction::Copy, text, mtm);
        let share = BubbleActionButton::new(BubbleAction::Share, text, mtm);
        copy.setHidden(is_draft);
        share.setHidden(is_draft);
        canvas.addSubview(&copy);
        canvas.addSubview(&share);
        heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        heading.setFrame(rect(11.0, 7.0, width - 22.0, 17.0));
        heading.setToolTip(Some(&string(speaker)));
        canvas.addSubview(&heading);
        let mut offset = 25.0;
        let mut attachment_label = None;
        if let Some(attachment) = attachment {
            if let Some(preview) = &attachment.preview {
                let image = NSImageView::new(mtm);
                image.setImage(Some(preview));
                image.setImageScaling(NSImageScaling::ScaleProportionallyDown);
                image.setFrame(rect(12.0, offset, 220.0, 110.0));
                description(&image, &attachment.name);
                canvas.addSubview(&image);
                offset += 114.0;
            }
            let name = label(&attachment.name, 11.0, false, mtm);
            name.setFrame(rect(12.0, offset, width - 24.0, 17.0));
            name.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
            name.setToolTip(Some(&string(&attachment.name)));
            name.setTextColor(Some(&NSColor::secondaryLabelColor()));
            canvas.addSubview(&name);
            attachment_label = Some(name);
            offset += 20.0;
        }
        canvas.addSubview(&body);
        let mut bubble = Bubble {
            card,
            canvas,
            heading,
            attachment_label,
            body,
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
        self.fit_inline(follow);
        if !is_draft {
            fade(&bubble.card);
        }
        self.bubbles.push(bubble);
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
        let bubble = &mut self.bubbles[idx];
        if bubble.rich {
            set_rich_text(&bubble.body, text, 14.0);
        } else {
            bubble.body.setStringValue(&string(text));
        }
        bubble.raw_text.clear();
        bubble.raw_text.push_str(text);
        bubble.copy_text.clear();
        bubble.copy_text.push_str(text);
        bubble.copy.set_copy_text(text);
        bubble.share.set_copy_text(text);
        self.bottom = bubble.relayout(y, inline_w);
        self.fit_inline(follow);
    }

    pub fn add_sources(&mut self, sources: &Value, mtm: MainThreadMarker) {
        let Some(bubble) = self.bubbles.last_mut() else {
            return;
        };
        let Some(panel) = SourcePanel::new(sources, bubble.width - 22.0, mtm) else {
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
        self.bubbles
            .last()
            .map(|bubble| bubble.body.attributedStringValue().string().to_string())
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
        let body = bubble.body.frame();
        let copy = bubble.copy.frame();
        let share = bubble.share.frame();
        if copy.min().x < 10.0
            || share.max().x > bubble.width - 10.5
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
        let map = BubbleMap::Excerpt(MapExcerpt::new(scene, bubble.width - 22.0, mtm));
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
        body: &NSTextField,
        heading: &NSTextField,
        inline_w: f64,
    ) -> f64 {
        if user {
            let limit = (inline_w - 36.0).max(82.0);
            if has_attachment {
                limit
            } else {
                let text_width = body.cell().map_or(limit, |cell| cell.cellSize().width);
                (text_width.max(heading.fittingSize().width) + 26.0)
                    .ceil()
                    .clamp(82.0, limit)
            }
        } else {
            inline_w
        }
    }

    fn next_y(&self) -> f64 {
        self.y + self.card.frame().size.height + 7.0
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
        self.heading
            .setFrame(rect(11.0, 7.0, (self.width - 22.0).max(40.0), 17.0));
        if let Some(name) = &self.attachment_label {
            let label_y = name.frame().origin.y;
            name.setFrame(rect(12.0, label_y, (self.width - 24.0).max(40.0), 17.0));
        }
        self.layout()
    }

    fn layout(&mut self) -> f64 {
        let width = (self.width - 22.0).max(40.0);
        let text_height = wrapping_height(&self.body, width);
        let mut content_bottom = if self.is_draft {
            self.offset + text_height + 2.0
        } else {
            let action_y = self.offset + text_height + 1.0;
            let share_x = self.width - 11.0 - BUBBLE_ACTION_WIDTH;
            let copy_x = share_x - BUBBLE_ACTION_GAP - BUBBLE_ACTION_WIDTH;
            self.copy
                .setFrame(rect(copy_x, action_y, BUBBLE_ACTION_WIDTH, BUBBLE_ACTION_HEIGHT));
            self.share
                .setFrame(rect(share_x, action_y, BUBBLE_ACTION_WIDTH, BUBBLE_ACTION_HEIGHT));
            action_y + BUBBLE_ACTION_HEIGHT
        };
        if let Some(panel) = &self.sources {
            panel
                .view
                .setFrame(rect(11.0, content_bottom + GAP, width, panel.height));
            content_bottom += GAP + panel.height;
        }
        match &self.map {
            Some(BubbleMap::Excerpt(map)) => {
                let height = map.view.frame().size.height;
                map.view
                    .setFrameOrigin(NSPoint::new(11.0, content_bottom + GAP));
                content_bottom += GAP + height;
            }
            Some(BubbleMap::Link(button)) => {
                button.setFrame(rect(
                    11.0,
                    content_bottom + GAP,
                    button_width(button),
                    CONTROL_HEIGHT,
                ));
                content_bottom += GAP + CONTROL_HEIGHT;
            }
            None => {}
        }
        let height = content_bottom + 8.0;
        self.card.setFrame(rect(self.x, self.y, self.width, height));
        self.canvas.setFrameSize(NSSize::new(self.width, height));
        self.body
            .setFrame(rect(11.0, self.offset, width, text_height));
        self.y + height + 7.0
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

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

/// 0.0..=1.0 breathing value for neon borders; steady when Reduce Motion is on.
pub fn pulse(elapsed: std::time::Duration) -> f64 {
    if NSWorkspace::sharedWorkspace().accessibilityDisplayShouldReduceMotion() {
        return 1.0;
    }
    let phase = elapsed.as_secs_f64() / crate::theme::PULSE_SECONDS * std::f64::consts::TAU;
    0.5 + 0.5 * phase.sin()
}
