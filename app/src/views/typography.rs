//! Typography helpers, Markdown-to-`NSAttributedString` rendering, and TextKit measurement.

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{AllocAnyThread, MainThreadMarker};
use objc2_app_kit::*;
use objc2_foundation::{
    NSArray, NSAttributedString, NSDictionary, NSMutableAttributedString, NSNumber, NSRange, NSSize,
};

use super::theme_paint::{dynamic_color_alpha, link_color, mix_rgb};
use super::{CONTENT, rect, string};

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

pub(super) fn line_height(field: &NSTextField) -> f64 {
    field
        .font()
        .map_or(16.0, |font| {
            font.ascender() - font.descender() + font.leading().max(0.0)
        })
        .ceil()
}

/// Choose the first width-adaptive candidate label that fits within `max_width`,
/// falling back to the most compact (last) candidate.
pub(super) fn pick_fitting_candidate(
    field: &NSTextField,
    candidates: &[String],
    max_width: f64,
) -> String {
    let mut chosen = candidates.last().cloned().unwrap_or_default();
    for candidate in candidates {
        field.setStringValue(&string(candidate));
        if field.fittingSize().width.ceil() <= max_width {
            chosen = candidate.clone();
            break;
        }
    }
    chosen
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

fn inline_font(
    style: &crate::markdown::InlineStyle,
    block: &crate::markdown::BlockKind,
    size: f64,
) -> Retained<NSFont> {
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

fn style_color(
    style: &crate::markdown::InlineStyle,
    block: &crate::markdown::BlockKind,
) -> Retained<NSColor> {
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
    add_attribute(
        &attributed,
        unsafe { NSFontAttributeName },
        font.as_ref(),
        all,
    );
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
                (
                    mix_rgb(crate::theme::PAPER, crate::theme::CYAN, 0.35),
                    0.13,
                ),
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
            let underline =
                NSNumber::numberWithUnsignedInteger(NSUnderlineStyle::Single.0 as usize);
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

pub(super) fn measure_text_view_natural_width(view: &NSTextView) -> f64 {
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
