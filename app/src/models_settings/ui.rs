//! Shared AppKit widget & layout helpers deduplicated across all Models & Benchmarks tabs.

use objc2::rc::Retained;
use objc2::{MainThreadMarker, MainThreadOnly};
use objc2_app_kit::*;
use objc2_foundation::NSRect;

use crate::views::{
    CONTROL_HEIGHT, ControlRow, NeonStyle, NeonSurface, description, label, rect, string,
};
#[cfg(debug_assertions)]
use crate::session;

use super::{CONTENT_W, FOOTER_Y};

/// Add a hover-enabled `NeonSurface` card at `frame` to `parent`.
pub(super) fn add_surface_card(
    parent: &NSView,
    style: NeonStyle,
    radius: f64,
    frame: NSRect,
    mtm: MainThreadMarker,
) -> Retained<NeonSurface> {
    let card = NeonSurface::new(style, radius, mtm);
    card.setFrame(frame);
    card.enable_hover();
    parent.addSubview(&card);
    card
}

/// Add a paired left-aligned section heading (`12 pt Semibold`) and right-aligned legend/note
/// (`11 pt Regular`), returning the right-aligned label for dynamic updates.
#[allow(clippy::too_many_arguments)]
pub(super) fn add_section_header(
    parent: &NSView,
    x: f64,
    y: f64,
    total_w: f64,
    left_w: f64,
    gap: f64,
    title: &str,
    right_text: &str,
    mtm: MainThreadMarker,
) -> Retained<NSTextField> {
    let heading = label(title, 12.0, true, mtm);
    heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
    heading.setFrame(rect(x, y, left_w, 17.0));
    parent.addSubview(&heading);

    let right_x = x + left_w + gap;
    let right_w = (total_w - left_w - gap).max(0.0);
    let right = label(right_text, 11.0, false, mtm);
    right.setAlignment(NSTextAlignment::Right);
    right.setTextColor(Some(&NSColor::secondaryLabelColor()));
    right.setFrame(rect(right_x, y, right_w, 17.0));
    parent.addSubview(&right);
    right
}

/// Place a standard `ControlRow` tab footer with leading buttons, an optional trailing CTA button,
/// and a truncating feedback label filling the remaining space.
pub(super) fn build_tab_footer(
    parent: &NSView,
    leading: &[&NSButton],
    trailing: Option<&NSButton>,
    initial_feedback: &str,
    mtm: MainThreadMarker,
) -> Retained<NSTextField> {
    let mut actions = ControlRow::new(0.0, CONTENT_W, FOOTER_Y);
    for btn in leading {
        actions.leading(btn);
        parent.addSubview(btn);
    }
    if let Some(btn) = trailing {
        actions.trailing(btn);
    }
    let rem = actions.remaining();
    let feedback = label(initial_feedback, 11.5, false, mtm);
    feedback.setTextColor(Some(&NSColor::secondaryLabelColor()));
    feedback.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
    feedback.setFrame(rect(
        rem.origin.x + 2.0,
        FOOTER_Y + 6.0,
        (rem.size.width - 4.0).max(0.0),
        16.0,
    ));
    parent.addSubview(&feedback);
    if let Some(btn) = trailing {
        parent.addSubview(btn);
    }
    feedback
}

/// Remove all subviews from a container before rebuilding dynamic rows.
pub(super) fn clear_subviews(container: &NSView) {
    for child in container.subviews().iter() {
        child.removeFromSuperview();
    }
}

/// Render a secondary empty-state message inside a scrollable document canvas.
pub(super) fn show_empty_doc(
    doc: &crate::views::Canvas,
    doc_w: f64,
    doc_h: f64,
    label_frame: NSRect,
    message: &str,
    font_size: f64,
    mtm: MainThreadMarker,
) {
    let empty = label(message, font_size, false, mtm);
    empty.setTextColor(Some(&NSColor::secondaryLabelColor()));
    empty.setFrame(label_frame);
    doc.addSubview(&empty);
    doc.setFrame(rect(0.0, 0.0, doc_w, doc_h));
}

pub(super) fn add_popup_row(
    parent: &NSView,
    x: f64,
    y: f64,
    label_w: f64,
    popup_w: f64,
    title: &str,
    mtm: MainThreadMarker,
) -> Retained<NSPopUpButton> {
    let field = label(title, 12.0, true, mtm);
    field.setFrame(rect(x, y + 5.0, label_w, 17.0));
    parent.addSubview(&field);

    let popup = NSPopUpButton::new(mtm);
    popup.setFrame(rect(x + label_w + 4.0, y, popup_w, CONTROL_HEIGHT));
    popup.setLineBreakMode(NSLineBreakMode::ByTruncatingMiddle);
    description(&popup, title);
    parent.addSubview(&popup);
    popup
}

pub(super) fn checkbox(title: &str, checked: bool, mtm: MainThreadMarker) -> Retained<NSButton> {
    let btn = NSButton::new(mtm);
    btn.setButtonType(NSButtonType::Switch);
    btn.setTitle(&string(title));
    btn.setFont(Some(&NSFont::systemFontOfSize(11.5)));
    btn.setState(if checked {
        NSControlStateValueOn
    } else {
        NSControlStateValueOff
    });
    btn
}

pub(super) fn populate_popup(popup: &NSPopUpButton, options: &[String], current: &str) {
    popup.removeAllItems();
    let mut items = options.to_vec();
    let trimmed = current.trim();
    if !trimmed.is_empty() && !items.iter().any(|s| s == trimmed) {
        items.insert(0, trimmed.to_owned());
    }
    if items.is_empty() {
        popup.addItemWithTitle(&string("—"));
        return;
    }
    let mut selected = 0_isize;
    for (idx, value) in items.iter().enumerate() {
        let menu_item = NSMenuItem::new(popup.mtm());
        menu_item.setTitle(&string(value));
        if let Some(menu) = popup.menu() {
            menu.addItem(&menu_item);
        }
        if value == trimmed {
            selected = idx as isize;
        }
    }
    popup.selectItemAtIndex(selected);
}

pub(super) fn select_or_add_popup_item(popup: &NSPopUpButton, target: &str) {
    let count = popup.numberOfItems();
    for idx in 0..count {
        if let Some(item) = popup.itemAtIndex(idx)
            && item.title().to_string() == target
        {
            popup.selectItemAtIndex(idx);
            return;
        }
    }
    let menu_item = NSMenuItem::new(popup.mtm());
    menu_item.setTitle(&string(target));
    if let Some(menu) = popup.menu() {
        menu.addItem(&menu_item);
    }
    popup.selectItemAtIndex(count);
}

pub(super) fn popup_title(popup: &NSPopUpButton) -> String {
    popup
        .selectedItem()
        .map(|item| item.title().to_string())
        .filter(|s| s != "—")
        .unwrap_or_default()
}

pub(super) fn confirm_dialog(
    title: &str,
    body: &str,
    confirm_label: &str,
    mtm: MainThreadMarker,
) -> bool {
    let alert = NSAlert::new(mtm);
    alert.setAlertStyle(NSAlertStyle::Warning);
    alert.setMessageText(&string(title));
    alert.setInformativeText(&string(body));
    let confirm_btn = alert.addButtonWithTitle(&string(confirm_label));
    confirm_btn.setKeyEquivalent(&string(""));
    let cancel_btn = alert.addButtonWithTitle(&string("Cancel"));
    cancel_btn.setKeyEquivalent(&string("\u{1b}"));
    alert.runModal() == NSAlertFirstButtonReturn
}

#[cfg(debug_assertions)]
pub(super) fn check_button_row(
    controls: &[&Retained<NSButton>],
    max_width: f64,
    message: &str,
) -> session::Result<()> {
    let mut sorted: Vec<&Retained<NSButton>> = controls.to_vec();
    sorted.sort_by(|a, b| a.frame().origin.x.total_cmp(&b.frame().origin.x));
    let mut right = -crate::views::GAP;
    for control in sorted {
        crate::layout_check::fit_button(control)?;
        let frame = control.frame();
        if frame.origin.x < right + crate::views::GAP - 0.5 || frame.max().x > max_width + 0.5 {
            return Err(message.into());
        }
        right = frame.max().x;
    }
    Ok(())
}
