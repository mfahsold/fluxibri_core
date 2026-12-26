//! Native, click-to-open evidence and media accompanying a model answer.

use crate::views::{
    Canvas, GAP, NeonStyle, NeonSurface, attach_hover_tracking, description, glide_alpha, label,
    rect, string, symbol, thumbnail_data,
};
use objc2::rc::Retained;
use objc2::{
    AnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send, sel,
};
use objc2_app_kit::*;
use objc2_foundation::{NSData, NSDataBase64DecodingOptions, NSURL};
use serde_json::Value;
use std::net::{IpAddr, Ipv4Addr, Ipv6Addr};

const MAX_SOURCES: usize = 3;
const MAX_IMAGE_BASE64: usize = 128 * 1024;
const TITLE_HEIGHT: f64 = 19.0;
const DETAIL_HEIGHT: f64 = 16.0;
const PREVIEW_WIDTH: f64 = 68.0;
const PREVIEW_HEIGHT: f64 = 39.0;
const MEDIA_WIDTH: f64 = 32.0;
const MEDIA_HEIGHT: f64 = 23.0;
const MEDIA_GAP: f64 = 4.0;

struct SourceRowViews {
    row_card: Retained<NeonSurface>,
    thumb: Option<(Retained<NeonSurface>, Retained<NSImageView>)>,
    source_link: Retained<SourceButton>,
    media_buttons: Vec<Retained<SourceButton>>,
    detail: Retained<NSTextField>,
    context: Option<Retained<NSTextField>>,
}

pub struct SourcePanel {
    pub view: Retained<Canvas>,
    pub height: f64,
    separator: Retained<crate::system_overview::RainbowBar>,
    heading: Retained<NSTextField>,
    rows: Vec<SourceRowViews>,
}

define_class!(
    #[unsafe(super(NSButton, NSControl, NSView, NSResponder, objc2_foundation::NSObject))]
    #[thread_kind = MainThreadOnly]
    #[ivars = Retained<NSURL>]
    struct SourceButton;

    impl SourceButton {
        #[unsafe(method(openSource:))]
        fn open_source(&self, _: &NSButton) {
            NSWorkspace::sharedWorkspace().openURL(self.ivars());
        }

        #[unsafe(method(mouseEntered:))]
        fn mouse_entered(&self, _: &objc2::runtime::AnyObject) {
            glide_alpha(self, 1.0);
        }

        #[unsafe(method(mouseExited:))]
        fn mouse_exited(&self, _: &objc2::runtime::AnyObject) {
            glide_alpha(self, 0.90);
        }
    }
);

impl SourceButton {
    fn new(
        url: Retained<NSURL>,
        title: &str,
        icon: Option<&str>,
        mtm: MainThreadMarker,
    ) -> Retained<Self> {
        let button: Retained<Self> = unsafe {
            msg_send![super(Self::alloc(mtm).set_ivars(url)), initWithFrame: rect(0.0, 0.0, 0.0, 0.0)]
        };
        unsafe {
            button.setTarget(Some(button.as_ref()));
            button.setAction(Some(sel!(openSource:)));
        }
        button.setTitle(&string(if icon.is_some() { "" } else { title }));
        description(&button, title);
        if let Some(icon) = icon {
            button.setBezelStyle(NSBezelStyle::Push);
            button.setControlSize(NSControlSize::Small);
            symbol(&button, icon);
            button.setContentTintColor(Some(&crate::views::link_color()));
        } else {
            button.setBordered(false);
            button.setContentTintColor(Some(&crate::views::link_color()));
            button.setAlignment(NSTextAlignment::Left);
            button.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            let font = NSFont::systemFontOfSize_weight(12.0, unsafe { NSFontWeightSemibold });
            button.setFont(Some(&font));
        }
        button.setAlphaValue(0.90);
        attach_hover_tracking(&button);
        let destination = button.ivars().absoluteString().unwrap_or_default();
        button.setToolTip(Some(&string(&format!("{title}\n{destination}"))));
        button
    }
}

/// Interpret evidence URLs as explicit browser navigation only. Keep these
/// checks aligned with `fluxibri/answer_sources.py:source_url` via the shared
/// fixture under `tests/parity/source_url_cases.json`.
fn browser_url(text: &str) -> Option<Retained<NSURL>> {
    if text.len() > 2_048 || text.chars().any(|ch| ch.is_whitespace() || ch.is_control()) {
        return None;
    }
    let url = NSURL::URLWithString(&string(text))?;
    let scheme = url.scheme()?.to_string().to_ascii_lowercase();
    if !matches!(scheme.as_str(), "http" | "https")
        || url.user().is_some()
        || url.password().is_some()
        || url.port().is_some_and(|port| port.intValue() == 0)
    {
        return None;
    }
    let raw_host = url.host()?.to_string().to_ascii_lowercase();
    let host = raw_host
        .trim_end_matches('.')
        .trim_start_matches('[')
        .trim_end_matches(']');
    if host.is_empty() {
        return None;
    }
    if let Ok(address) = host.parse::<IpAddr>() {
        if !is_global_ip(address) {
            return None;
        }
    } else {
        if host.contains(':') || host.contains('\\') {
            return None;
        }
        let parts: Vec<&str> = host.split('.').collect();
        if parts.len() < 2
            || host.ends_with(".localhost")
            || host.ends_with(".local")
            || host.ends_with(".internal")
            || host.ends_with(".lan")
            || host.ends_with(".home.arpa")
        {
            return None;
        }
        let top = *parts.last()?;
        if top.chars().all(|ch| ch.is_ascii_digit())
            || (top.starts_with("0x")
                && top[2..].chars().all(|ch| ch.is_ascii_hexdigit()))
        {
            return None;
        }
        if parts.iter().any(|part| {
            part.is_empty()
                || part
                    .chars()
                    .any(|ch| !(ch.is_alphanumeric() || ch == '-'))
        }) {
            return None;
        }
    }
    Some(url)
}

fn is_global_ip(address: IpAddr) -> bool {
    match address {
        IpAddr::V4(ip) => is_global_v4(ip),
        IpAddr::V6(ip) => is_global_v6(ip),
    }
}

fn is_global_v4(ip: Ipv4Addr) -> bool {
    let octets = ip.octets();
    if ip.is_unspecified()
        || ip.is_loopback()
        || ip.is_private()
        || ip.is_link_local()
        || ip.is_broadcast()
        || ip.is_documentation()
        || ip.is_multicast()
    {
        return false;
    }
    // Shared address space, reserved, benchmarking and relay ranges that are
    // not globally routable unicast (the same rejection Python's ipaddress
    // marks as non-global).
    !(octets[0] == 0
        || (octets[0] == 100 && (octets[1] & 0xc0) == 64)
        || (octets[0] == 192 && octets[1] == 0 && octets[2] == 0)
        || (octets[0] == 192 && octets[1] == 0 && octets[2] == 0
            && octets[3] >= 170 && octets[3] <= 171)
        || (octets[0] == 198 && (octets[1] == 18 || octets[1] == 19))
        || (octets[0] == 192 && octets[1] == 88 && octets[2] == 99)
        || octets[0] >= 240)
}

fn is_global_v6(ip: Ipv6Addr) -> bool {
    if let Some(mapped) = ip.to_ipv4_mapped() {
        return is_global_v4(mapped);
    }
    let segments = ip.segments();
    if ip.is_unspecified()
        || ip.is_loopback()
        || ip.is_multicast()
        || (segments[0] & 0xfe00) == 0xfc00
        || (segments[0] & 0xffc0) == 0xfe80
        || (segments[0] == 0x2001 && (segments[1] & 0xfe00) == 0)
        || (segments[0] == 0x2001 && segments[1] == 0x0db8)
        || (segments[0] == 0x2001 && segments[1] == 0x0010)
        || (segments[0] == 0x0100
            && segments[1] == 0
            && segments[2] == 0
            && segments[3] == 0)
        || (segments[0] == 0x0064
            && segments[1] == 0xff9b
            && segments[2] == 0
            && segments[3] == 0
            && segments[4] == 0
            && segments[5] == 0)
    {
        return false;
    }
    true
}

fn display_text(s: &str, limit: usize) -> String {
    s.split_whitespace()
        .collect::<Vec<_>>()
        .join(" ")
        .chars()
        .filter(|ch| {
            !ch.is_control() && !matches!(ch, '\u{202a}'..='\u{202e}' | '\u{2066}'..='\u{2069}')
        })
        .take(limit)
        .collect()
}

fn sources(value: &Value) -> impl Iterator<Item = (usize, &Value, Retained<NSURL>)> {
    value
        .as_array()
        .into_iter()
        .flatten()
        .take(MAX_SOURCES)
        .enumerate()
        .filter_map(|(index, source)| {
            Some((index + 1, source, browser_url(source["url"].as_str()?)?))
        })
}

pub fn copy_text(answer: &str, value: &Value) -> String {
    let mut lines = sources(value).peekable();
    if lines.peek().is_none() {
        return answer.to_owned();
    }
    let mut output = format!("{answer}\n\nSources");
    for (number, source, url) in lines {
        let host = url.host().map_or_else(String::new, |host| host.to_string());
        let title = title(source, &host);
        output.push_str(&format!(
            "\n[{number}] {title} — {}",
            url.absoluteString().unwrap_or_default()
        ));
    }
    output
}

fn title(source: &Value, host: &str) -> String {
    let title = display_text(source["title"].as_str().unwrap_or_default(), 140);
    if title.is_empty() {
        host.to_owned()
    } else {
        title
    }
}

fn preview_data(value: &Value) -> Option<Retained<NSImage>> {
    let data = value.as_str()?;
    if data.is_empty() || data.len() > MAX_IMAGE_BASE64 {
        return None;
    }
    let data = NSData::initWithBase64EncodedString_options(
        NSData::alloc(),
        &string(data),
        NSDataBase64DecodingOptions::empty(),
    )?;
    // Restrict response images to bounded raster formats. ImageIO then reads
    // only the first frame and checks dimensions before making a thumbnail.
    let bytes = unsafe { data.as_bytes_unchecked() };
    if !bytes.starts_with(b"\xff\xd8\xff")
        && !bytes.starts_with(b"\x89PNG\r\n\x1a\n")
        && !(bytes.starts_with(b"RIFF") && bytes.get(8..12) == Some(b"WEBP"))
    {
        return None;
    }
    thumbnail_data(&data)
}

impl SourcePanel {
    pub fn new(value: &Value, width: f64, mtm: MainThreadMarker) -> Option<Self> {
        let mut sources = sources(value).peekable();
        sources.peek()?;
        let view = Canvas::new(rect(0.0, 0.0, width, 0.0), mtm);
        let separator =
            crate::system_overview::RainbowBar::new(rect(0.0, 0.0, width, 2.0), mtm);
        view.addSubview(&separator);
        let heading = label("Sources", 11.0, true, mtm);
        heading.setTextColor(Some(&crate::views::link_color()));
        view.addSubview(&heading);
        let mut rows = Vec::new();
        for (slot, (number, source, url)) in sources.enumerate() {
            let host = url.host()?.to_string();
            let title = title(source, &host);
            let image = source["image_url"].as_str().and_then(browser_url);
            let video = source["video_url"].as_str().and_then(browser_url);
            let preview = image
                .as_ref()
                .and_then(|_| preview_data(&source["image_data"]));
            const CARD_STYLES: [NeonStyle; 3] = [
                NeonStyle::UserBubble,
                NeonStyle::AssistantBubble,
                NeonStyle::Solar,
            ];
            let style = CARD_STYLES[slot % CARD_STYLES.len()];
            let row_card = NeonSurface::new(style, 12.0, mtm);
            row_card.enable_hover();
            view.addSubview(&row_card);

            let thumb = preview.as_ref().map(|preview| {
                let thumb_well = NeonSurface::new(NeonStyle::Chrome, 8.0, mtm);
                view.addSubview(&thumb_well);
                let thumb_view = NSImageView::new(mtm);
                thumb_view.setImage(Some(preview));
                thumb_view.setImageScaling(NSImageScaling::ScaleProportionallyUpOrDown);
                description(&thumb_view, &format!("Photo from {title}"));
                view.addSubview(&thumb_view);
                (thumb_well, thumb_view)
            });

            let source_link = SourceButton::new(url, &format!("[{number}] {title}"), None, mtm);
            view.addSubview(&source_link);

            let mut media_buttons = Vec::new();
            for (url, name, icon) in [
                (image, "Photo", "photo"),
                (video, "Video", "play.rectangle"),
            ] {
                if let Some(url) = url {
                    let button =
                        SourceButton::new(url, &format!("{name} · {title}"), Some(icon), mtm);
                    view.addSubview(&button);
                    media_buttons.push(button);
                }
            }
            let excerpt = display_text(source["excerpt"].as_str().unwrap_or_default(), 180);
            let line = if excerpt.is_empty() || preview.is_some() {
                host
            } else {
                format!("{host} · {excerpt}")
            };
            let detail = label(&line, 11.0, false, mtm);
            detail.setTextColor(Some(&NSColor::secondaryLabelColor()));
            detail.setToolTip(Some(&string(&line)));
            view.addSubview(&detail);
            let context = if preview.is_some() && !excerpt.is_empty() {
                let ctx = label(&excerpt, 11.0, false, mtm);
                ctx.setTextColor(Some(&NSColor::secondaryLabelColor()));
                ctx.setToolTip(Some(&string(&excerpt)));
                view.addSubview(&ctx);
                Some(ctx)
            } else {
                None
            };
            rows.push(SourceRowViews {
                row_card,
                thumb,
                source_link,
                media_buttons,
                detail,
                context,
            });
        }
        let mut panel = Self {
            view,
            height: 0.0,
            separator,
            heading,
            rows,
        };
        panel.relayout(width);
        Some(panel)
    }

    pub(crate) fn relayout(&mut self, width: f64) {
        let width = width.max(120.0);
        self.separator.setFrame(rect(0.0, 0.0, width, 2.0));
        self.heading.setFrame(rect(0.0, 9.0, width, DETAIL_HEIGHT));
        let mut y = 30.0;
        let card_pad = 9.0;
        let row_gap = 10.0;
        let inner_width = (width - 2.0 * card_pad).max(0.0);
        for row in &self.rows {
            let media = row.media_buttons.len();
            let actions_width =
                media as f64 * MEDIA_WIDTH + media.saturating_sub(1) as f64 * MEDIA_GAP;
            let has_preview = row.thumb.is_some();
            let rail = if has_preview {
                PREVIEW_WIDTH
            } else {
                actions_width
            };
            let text_width = if rail > 0.0 {
                (inner_width - rail - GAP).max(0.0)
            } else {
                inner_width
            };
            let row_height = if has_preview {
                PREVIEW_HEIGHT + MEDIA_GAP + MEDIA_HEIGHT
            } else {
                TITLE_HEIGHT + DETAIL_HEIGHT + 2.0
            };
            let card_height = row_height + 2.0 * card_pad;
            row.row_card.setFrame(rect(0.0, y, width, card_height));

            let content_y = y + card_pad;
            let right_edge = width - card_pad;
            if let Some((thumb_well, thumb_view)) = &row.thumb {
                let thumb_frame =
                    rect(right_edge - rail, content_y, PREVIEW_WIDTH, PREVIEW_HEIGHT);
                thumb_well.setFrame(thumb_frame);
                thumb_view.setFrame(rect(
                    thumb_frame.origin.x + 2.0,
                    thumb_frame.origin.y + 2.0,
                    (PREVIEW_WIDTH - 4.0).max(0.0),
                    (PREVIEW_HEIGHT - 4.0).max(0.0),
                ));
            }
            row.source_link
                .setFrame(rect(card_pad, content_y, text_width, TITLE_HEIGHT));
            let action_y = if has_preview {
                content_y + PREVIEW_HEIGHT + MEDIA_GAP
            } else {
                content_y + (row_height - MEDIA_HEIGHT) / 2.0
            };
            let mut action_x = right_edge - actions_width;
            for button in &row.media_buttons {
                button.setFrame(rect(action_x, action_y, MEDIA_WIDTH, MEDIA_HEIGHT));
                action_x += MEDIA_WIDTH + MEDIA_GAP;
            }
            row.detail.setFrame(rect(
                card_pad,
                content_y + TITLE_HEIGHT + 1.0,
                text_width,
                DETAIL_HEIGHT,
            ));
            if let Some(context) = &row.context {
                context.setFrame(rect(
                    card_pad,
                    content_y + TITLE_HEIGHT + DETAIL_HEIGHT + 2.0,
                    text_width,
                    DETAIL_HEIGHT,
                ));
            }
            y += card_height + row_gap;
        }
        self.height = (y - row_gap).max(0.0);
        self.view
            .setFrameSize(objc2_foundation::NSSize::new(width, self.height));
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn arbitrary_or_local_urls_never_become_browser_actions() {
        for unsafe_url in [
            "javascript:alert(1)",
            "file:///private/etc/hosts",
            "https://someone@example.com/",
            "https://localhost./",
            "http://printer.local/",
            "http://127.0.0.1/",
            "http://[::1]/",
            "http://router.home.arpa/",
            "https://www.example.com/ with spaces",
        ] {
            assert!(browser_url(unsafe_url).is_none(), "{unsafe_url}");
        }
        assert!(browser_url("https://www.hamburg.de/tourismus/").is_some());
    }

    #[test]
    fn browser_url_matches_the_shared_source_url_fixture() {
        let fixture: Value =
            serde_json::from_str(include_str!("../../tests/parity/source_url_cases.json"))
                .expect("valid source URL fixture");
        for case in fixture.as_array().expect("fixture array") {
            let url = case["url"].as_str().expect("fixture URL");
            assert_eq!(
                browser_url(url).is_some(),
                case["allowed"].as_bool().expect("fixture expectation"),
                "source URL policy differs for {url}"
            );
        }
    }

    #[test]
    fn copied_evidence_keeps_the_number_of_each_original_card() {
        let value = json!([
            {"url":"file:///private/etc/hosts", "title":"Invalid"},
            {"url":"https://www.hamburg.de/tourismus/", "title":"  Hamburg\nTourism "},
        ]);
        let copy = copy_text("See [2].", &value);
        assert_eq!(
            copy,
            "See [2].\n\nSources\n[2] Hamburg Tourism — https://www.hamburg.de/tourismus/"
        );
        assert_eq!(copy_text("No source", &Value::Null), "No source");
    }
}
