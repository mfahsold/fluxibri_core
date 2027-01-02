//! Conversation `Timeline`, chat `Bubble` layout, OpenUI/citation/map embedding, and inline Copy/Share buttons.

use crate::answer_sources::SourcePanel;
use crate::map::{MapExcerpt, Scene, places_button};
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{
    AllocAnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, Message, define_class,
    msg_send, sel,
};
use objc2_app_kit::*;
use objc2_foundation::{NSArray, NSPoint, NSRect, NSRectEdge, NSSize};
use serde_json::Value;
use std::cell::RefCell;

use super::attachments::Attachment;
use super::chrome::Canvas;
use super::controls::button_width;
use super::surface::{NeonStyle, NeonSurface};
use super::theme_paint::{attach_hover_tracking, fade_and_slide, glide_alpha, status_ok_color};
use super::typography::{
    bubble_text_view, label, measure_text_view_height, measure_text_view_natural_width,
    set_bubble_text,
};
use super::{CONTENT, CONTROL_HEIGHT, INLINE_X, description, inline_width_for, rect, string};

const BUBBLE_REST_ALPHA: f64 = 0.62;
const BUBBLE_ACTION_WIDTH: f64 = 24.0;
const BUBBLE_ACTION_HEIGHT: f64 = 20.0;
const BUBBLE_ACTION_GAP: f64 = 2.0;
const BUBBLE_PAD_X: f64 = 16.0;
const BUBBLE_PAD_TOP: f64 = 11.0;
const BUBBLE_PAD_BOTTOM: f64 = 10.0;
const BUBBLE_GAP: f64 = 14.0;
pub(crate) const TIMELINE_TOP_PAD: f64 = 14.0;
const TIMELINE_BOTTOM_PAD: f64 = 14.0;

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
                        NSSharingServicePicker::initWithItems(
                            NSSharingServicePicker::alloc(),
                            &items,
                        )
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
        attach_hover_tracking(&button);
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
        heading.setFrame(rect(
            BUBBLE_PAD_X,
            BUBBLE_PAD_TOP,
            width - 2.0 * BUBBLE_PAD_X,
            17.0,
        ));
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
            return Err(
                "Message Copy and Share buttons must sit below the text inside the bubble.".into(),
            );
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
        let map = BubbleMap::Excerpt(MapExcerpt::new(
            scene,
            bubble.width - 2.0 * BUBBLE_PAD_X,
            mtm,
        ));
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
            self.copy.setFrame(rect(
                copy_x,
                action_y,
                BUBBLE_ACTION_WIDTH,
                BUBBLE_ACTION_HEIGHT,
            ));
            self.share.setFrame(rect(
                share_x,
                action_y,
                BUBBLE_ACTION_WIDTH,
                BUBBLE_ACTION_HEIGHT,
            ));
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
