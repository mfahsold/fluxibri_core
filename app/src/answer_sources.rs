//! Native, click-to-open evidence and media accompanying a model answer.

use crate::views::{Canvas, GAP, description, label, rect, string, symbol, thumbnail_data};
use objc2::rc::Retained;
use objc2::{
    AnyThread, DefinedClass, MainThreadMarker, MainThreadOnly, define_class, msg_send, sel,
};
use objc2_app_kit::*;
use objc2_foundation::{NSData, NSDataBase64DecodingOptions, NSURL};
use serde_json::Value;

const MAX_SOURCES: usize = 3;
const MAX_IMAGE_BASE64: usize = 128 * 1024;
const TITLE_HEIGHT: f64 = 19.0;
const DETAIL_HEIGHT: f64 = 16.0;
const PREVIEW_WIDTH: f64 = 68.0;
const PREVIEW_HEIGHT: f64 = 39.0;
const MEDIA_WIDTH: f64 = 32.0;
const MEDIA_HEIGHT: f64 = 23.0;
const MEDIA_GAP: f64 = 4.0;

pub struct SourcePanel {
    pub view: Retained<Canvas>,
    pub height: f64,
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
        } else {
            button.setBordered(false);
            button.setContentTintColor(Some(&NSColor::linkColor()));
            button.setAlignment(NSTextAlignment::Left);
            button.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
            let font = NSFont::systemFontOfSize_weight(12.0, unsafe { NSFontWeightSemibold });
            button.setFont(Some(&font));
        }
        let destination = button.ivars().absoluteString().unwrap_or_default();
        button.setToolTip(Some(&string(&format!("{title}\n{destination}"))));
        button
    }
}

/// Interpret evidence URLs as explicit browser navigation only. The session
/// service owns public DNS validation. The view rejects local names, IP
/// literals, credentials and non-web schemes before creating any action.
fn browser_url(text: &str) -> Option<Retained<NSURL>> {
    if text.len() > 2_048 || text.chars().any(|ch| ch.is_whitespace() || ch.is_control()) {
        return None;
    }
    let url = NSURL::URLWithString(&string(text))?;
    let scheme = url.scheme()?.to_string().to_ascii_lowercase();
    let raw_host = url.host()?.to_string().to_ascii_lowercase();
    let host = raw_host.trim_end_matches('.');
    let top_level = host.rsplit_once('.')?.1;
    if !matches!(scheme.as_str(), "http" | "https")
        || !top_level.chars().any(char::is_alphabetic)
        || host.contains(':')
        || matches!(top_level, "localhost" | "local" | "internal" | "lan")
        || host.ends_with(".home.arpa")
        || url.user().is_some()
        || url.password().is_some()
    {
        return None;
    }
    Some(url)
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
        let separator = NSBox::new(mtm);
        separator.setBoxType(NSBoxType::Separator);
        separator.setFrame(rect(0.0, 0.0, width, 1.0));
        view.addSubview(&separator);
        let heading = label("Sources", 11.0, true, mtm);
        heading.setTextColor(Some(&NSColor::secondaryLabelColor()));
        heading.setFrame(rect(0.0, 6.0, width, DETAIL_HEIGHT));
        view.addSubview(&heading);
        let mut y = 24.0;
        for (number, source, url) in sources {
            let host = url.host()?.to_string();
            let title = title(source, &host);
            let image = source["image_url"].as_str().and_then(browser_url);
            let video = source["video_url"].as_str().and_then(browser_url);
            let preview = image
                .as_ref()
                .and_then(|_| preview_data(&source["image_data"]));
            let media = [image.is_some(), video.is_some()]
                .into_iter()
                .filter(|present| *present)
                .count();
            let actions_width =
                media as f64 * MEDIA_WIDTH + media.saturating_sub(1) as f64 * MEDIA_GAP;
            let rail = if preview.is_some() {
                PREVIEW_WIDTH
            } else {
                actions_width
            };
            let text_width = if rail > 0.0 {
                width - rail - GAP
            } else {
                width
            };
            let row_height = if preview.is_some() {
                PREVIEW_HEIGHT + MEDIA_GAP + MEDIA_HEIGHT
            } else {
                TITLE_HEIGHT + DETAIL_HEIGHT
            };
            if let Some(preview) = &preview {
                let thumb = NSImageView::new(mtm);
                thumb.setImage(Some(preview));
                thumb.setImageScaling(NSImageScaling::ScaleProportionallyUpOrDown);
                thumb.setFrame(rect(width - rail, y, PREVIEW_WIDTH, PREVIEW_HEIGHT));
                description(&thumb, &format!("Photo from {title}"));
                view.addSubview(&thumb);
            }
            let source_link = SourceButton::new(url, &format!("[{number}] {title}"), None, mtm);
            source_link.setFrame(rect(0.0, y, text_width, TITLE_HEIGHT));
            view.addSubview(&source_link);
            let action_y = if preview.is_some() {
                y + PREVIEW_HEIGHT + MEDIA_GAP
            } else {
                y + (row_height - MEDIA_HEIGHT) / 2.0
            };
            let mut action_x = width - actions_width;
            for (url, name, icon) in [
                (image, "Photo", "photo"),
                (video, "Video", "play.rectangle"),
            ] {
                if let Some(url) = url {
                    let button =
                        SourceButton::new(url, &format!("{name} · {title}"), Some(icon), mtm);
                    button.setFrame(rect(action_x, action_y, MEDIA_WIDTH, MEDIA_HEIGHT));
                    view.addSubview(&button);
                    action_x += MEDIA_WIDTH + MEDIA_GAP;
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
            detail.setFrame(rect(0.0, y + TITLE_HEIGHT, text_width, DETAIL_HEIGHT));
            view.addSubview(&detail);
            if preview.is_some() && !excerpt.is_empty() {
                let context = label(&excerpt, 11.0, false, mtm);
                context.setTextColor(Some(&NSColor::secondaryLabelColor()));
                context.setToolTip(Some(&string(&excerpt)));
                context.setFrame(rect(
                    0.0,
                    y + TITLE_HEIGHT + DETAIL_HEIGHT,
                    text_width,
                    DETAIL_HEIGHT,
                ));
                view.addSubview(&context);
            }
            y += row_height + GAP;
        }
        let height = y - GAP;
        view.setFrameSize(objc2_foundation::NSSize::new(width, height));
        Some(Self { view, height })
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
