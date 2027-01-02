//! Studio Glossy empty-state welcome view (`AskWelcomeView`), `StarterCardButton`, and `ListRowButton`.

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send};
use objc2_app_kit::*;
use objc2_foundation::{NSRect, NSSize};
use std::cell::Cell;

use super::chrome::{Canvas, flipped_scroll_canvas, load_app_icon};
use super::surface::{CardAccent, card_accent_fg, card_accent_rgb, configure_custom_action_button};
use super::theme_paint::{
    PURE_WHITE, clear_shadow, configured_symbol, draw_gloss_lacquer, draw_gradient_ring, gradient,
    increase_contrast, inset_rect, is_dark, mix_rgb, reduce_motion, reduce_transparency,
    set_shadow, themed,
};
use super::typography::{label, tabular_digits};
use super::{CONTENT, rect, string};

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
        if let Some(configured) = configured_symbol(
            symbol_name,
            title,
            14.0,
            unsafe { NSFontWeightSemibold },
            NSImageSymbolScale::Medium,
        ) {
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
        card.setWantsLayer(true);
        card.addSubview(&icon_view);
        card.addSubview(&title_label);
        card.addSubview(&subtitle_label);
        let a11y = format!("{title}. {subtitle}");
        let tip = format!("{title} — {subtitle}");
        configure_custom_action_button(&card, tag, target, &a11y, Some(&tip));
        sync_starter_shadow(&card, false);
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
        clear_shadow(view);
        return;
    }
    let dark = is_dark(view);
    let lifted = hovered && !reduce_motion();
    let color = themed(
        INK,
        if dark {
            if lifted { 0.64 } else { 0.48 }
        } else if lifted {
            0.12
        } else {
            0.065
        },
    );
    set_shadow(
        view,
        if lifted { -3.0 } else { -2.0 },
        if lifted { 10.0 } else { 6.5 },
        &color,
    );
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

    NSGraphicsContext::saveGraphicsState_class();
    let card_rect = inset_rect(bounds, 0.5, 0.5);
    let r = 14.0_f64.min(card_rect.size.height / 2.0);
    let path = NSBezierPath::bezierPathWithRoundedRect_xRadius_yRadius(card_rect, r, r);

    NSGraphicsContext::saveGraphicsState_class();
    path.addClip();
    let base = if dark {
        let n = mix_rgb(
            INK_2,
            PURE_WHITE,
            if pressed {
                0.04
            } else if hovered {
                0.09
            } else {
                0.055
            },
        );
        mix_rgb(n, accent, if hovered { 0.10 } else { 0.04 })
    } else {
        let n = mix_rgb(
            PAPER,
            PURE_WHITE,
            if pressed {
                0.65
            } else if hovered {
                0.96
            } else {
                0.88
            },
        );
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

    let bw = if contrast {
        1.6
    } else if hovered {
        1.25
    } else {
        1.0
    };
    path.setLineWidth(bw);
    let border = if contrast {
        themed(if dark { PAPER } else { INK }, 0.72)
    } else if hovered {
        themed(accent, if dark { 0.52 } else { 0.42 })
    } else if dark {
        themed(PURE_WHITE, 0.14)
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
        let (scroll, document) = flipped_scroll_canvas(
            rect(0.0, 0.0, CONTENT, 320.0),
            "Welcome to Fluxibri",
            mtm,
        );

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
                    return Err(format!("Ask welcome starter cards {i} and {j} overlap."));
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
        row.addSubview(&title_label);
        if let Some(m) = &meta_label {
            row.addSubview(m);
        }
        configure_custom_action_button(&row, tag, target, title, Some(title));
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
        row.addSubview(&leading_badge);
        row.addSubview(&pill_label);
        row.addSubview(&title_label);
        let a11y = format!("{id_badge} {status_text} {title}");
        let tip = format!("{id_badge} · {status_text} · {title}");
        configure_custom_action_button(&row, tag, target, &a11y, Some(&tip));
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

    NSGraphicsContext::saveGraphicsState_class();
    let card_rect = inset_rect(bounds, 0.5, 0.5);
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
            (
                CYAN,
                if contrast {
                    0.92
                } else if dark {
                    0.58
                } else {
                    0.48
                },
            ),
            (
                VIOLET,
                if contrast {
                    0.92
                } else if dark {
                    0.62
                } else {
                    0.52
                },
            ),
        ]) {
            draw_gradient_ring(card_rect, r, bw, &grad, 16.0);
        }
    } else if hovered || row.isHighlighted() {
        let wash = if dark {
            themed(PURE_WHITE, if row.isHighlighted() { 0.11 } else { 0.065 })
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
        themed(
            rgb,
            if contrast {
                0.72
            } else if dark {
                0.42
            } else {
                0.30
            },
        )
        .setStroke();
        pill_path.stroke();
    }
    NSGraphicsContext::restoreGraphicsState_class();
}
