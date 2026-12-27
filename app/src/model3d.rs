//! The native client for a durable 3D task. File transfer and rendering stay off the UI thread.

use crate::session::{self, Result};
use crate::views::{
    CONTROL_HEIGHT, Canvas, GAP, NeonStyle, NeonSurface, Notice, TITLEBAR_INSET, button,
    description, label, rect, string, style_neon_window, symbol, trailing_button, workspace_window,
};
use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{AnyThread, MainThreadMarker};
use objc2_app_kit::*;
use objc2_foundation::{NSData, NSDataBase64DecodingOptions};
use serde_json::{Value, json};
use std::fs::{File, OpenOptions};
use std::io::{self, Read, Write};
use std::os::unix::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

pub const MODE: isize = 30;
pub const PREVIEW: isize = 31;
pub const EXPORT_MODEL: isize = 32;
pub const EXPORT_SOURCE: isize = 33;
pub const STOP: isize = 34;
pub const SHARE: isize = 35;

const MAX_ARTIFACT_BYTES: u64 = 4 * 1024 * 1024;
const MAX_REFERENCE_BYTES: u64 = 16 * 1024 * 1024;

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum Stage {
    Queued,
    WaitingPower,
    WaitingWorker,
    Generating,
    SourceReady,
    Rendering,
    Finished,
    Failed,
    Cancelled,
}

impl Stage {
    pub fn from_value(value: &Value) -> Result<Self> {
        match value.as_str() {
            Some("queued") => Ok(Self::Queued),
            Some("waiting_for_power") => Ok(Self::WaitingPower),
            Some("waiting_for_worker") => Ok(Self::WaitingWorker),
            Some("generating") => Ok(Self::Generating),
            Some("source_ready") => Ok(Self::SourceReady),
            Some("rendering") => Ok(Self::Rendering),
            Some("finished") => Ok(Self::Finished),
            Some("failed") => Ok(Self::Failed),
            Some("cancelled") => Ok(Self::Cancelled),
            _ => Err("The session service returned an unknown 3D task state.".into()),
        }
    }

    pub fn label(self) -> &'static str {
        match self {
            Self::Queued => "Queued",
            Self::WaitingPower => "Waiting for energy",
            Self::WaitingWorker => "Waiting for the 3D worker",
            Self::Generating => "Designing the part",
            Self::SourceReady => "Design source saved",
            Self::Rendering => "Preparing preview and GLB",
            Self::Finished => "3D model ready",
            Self::Failed => "3D task failed",
            Self::Cancelled => "3D task cancelled",
        }
    }
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum Artifact {
    Preview,
    Model,
    Source,
}

impl Artifact {
    pub const fn id(self) -> &'static str {
        match self {
            Self::Preview => "preview",
            Self::Model => "model",
            Self::Source => "source",
        }
    }

    pub const fn filename(self) -> &'static str {
        match self {
            Self::Preview => "preview.png",
            Self::Model => "model.glb",
            Self::Source => "source.py",
        }
    }
}

#[derive(Clone)]
pub struct Job {
    pub id: String,
    pub stage: Stage,
    pub prompt: String,
    pub error: String,
    pub shared: bool,
    retry_at: Option<u64>,
    state_since: Option<u64>,
    reference_attached: bool,
    artifacts: Vec<Artifact>,
}

impl Job {
    pub fn from_value(value: &Value) -> Result<Self> {
        let id = value["id"]
            .as_str()
            .filter(|id| {
                id.strip_prefix("m3-").is_some_and(|suffix| {
                    suffix.len() == 24
                        && suffix
                            .bytes()
                            .all(|byte| matches!(byte, b'0'..=b'9' | b'a'..=b'f'))
                })
            })
            .ok_or("The session service returned an invalid 3D task ID.")?;
        let error = value["error"]
            .as_str()
            .or_else(|| value["error"]["message"].as_str())
            .unwrap_or_default();
        let mut artifacts = Vec::new();
        for row in value["artifacts"].as_array().into_iter().flatten() {
            if let Some(item) = [Artifact::Preview, Artifact::Model, Artifact::Source]
                .into_iter()
                .find(|item| row["id"] == item.id())
            {
                artifacts.push(item);
            }
        }
        Ok(Self {
            id: id.into(),
            stage: Stage::from_value(&value["state"])?,
            prompt: value["prompt"].as_str().unwrap_or_default().into(),
            error: error.into(),
            shared: value["shared"] == true,
            retry_at: timestamp(&value["retry_at"]),
            state_since: timestamp(&value["state_since"]),
            reference_attached: value["reference_attached"] == true,
            artifacts,
        })
    }

    pub fn has(&self, artifact: Artifact) -> bool {
        self.artifacts.contains(&artifact)
    }

    pub fn can_cancel(&self) -> bool {
        !matches!(
            self.stage,
            Stage::Finished | Stage::Failed | Stage::Cancelled
        )
    }

    pub fn can_retry(&self) -> bool {
        matches!(self.stage, Stage::Failed | Stage::Cancelled)
    }

    pub fn should_poll(&self) -> bool {
        self.can_cancel() && !(self.stage == Stage::SourceReady && !self.error.is_empty())
    }

    fn title(&self) -> &'static str {
        if self.stage == Stage::Failed && self.has(Artifact::Source) {
            "3D export failed"
        } else {
            self.stage.label()
        }
    }

    fn progress_text(&self, now: u64, stale: bool) -> String {
        if stale {
            return "The status could not be refreshed. Showing the last known step.".into();
        }
        let source = self.has(Artifact::Source);
        let explanation = match self.stage {
            Stage::Queued if self.reference_attached => {
                "Request and image saved. Waiting for the scheduler to pick up the task."
            }
            Stage::Queued => "Request saved. Waiting for the scheduler to pick up the task.",
            Stage::WaitingPower if source => "Source saved. Export needs a new energy grant.",
            Stage::WaitingPower => "The design starts when the energy budget allows it.",
            Stage::WaitingWorker if source => {
                "Source saved. Export is waiting for a worker or gate."
            }
            Stage::WaitingWorker => "The scheduler will retry when the 3D worker is available.",
            Stage::Generating if self.reference_attached => {
                "Using your description and image. Preview and GLB come next."
            }
            Stage::Generating => {
                "The model is creating editable source. Preview and GLB come next."
            }
            Stage::SourceReady if self.error.is_empty() => {
                "Download the editable source while export is pending."
            }
            Stage::SourceReady => "The editable source is available to download.",
            Stage::Rendering => "Source saved. The renderer is building the preview and GLB.",
            Stage::Finished if self.has(Artifact::Preview) && self.has(Artifact::Model) => {
                "Open the preview or save the GLB to use it in another app."
            }
            Stage::Finished => "The task completed. Open the available files below.",
            Stage::Failed if source => "Source saved. Retry runs the export step again.",
            Stage::Failed
                if self.error.to_ascii_lowercase().contains("token limit")
                    || self
                        .error
                        .contains("complete program within its granted budget") =>
            {
                "No source was saved. Try fewer parts."
            }
            Stage::Failed => "No source was saved. Retry starts the design again.",
            Stage::Cancelled if source => {
                "Source saved. You can still download it or retry export."
            }
            Stage::Cancelled => "The design was stopped. You can retry it from this task.",
        };
        let is_waiting = matches!(self.stage, Stage::WaitingPower | Stage::WaitingWorker);
        let primary = if is_waiting && !self.error.is_empty() {
            &self.error
        } else {
            explanation
        };
        let mut lines = vec![primary.to_owned()];
        if !is_waiting && !self.error.is_empty() {
            if self.stage == Stage::Failed {
                lines[0].push(' ');
                lines[0].push_str(&self.error);
            } else {
                lines.push(self.error.clone());
            }
        }
        if let Some(at) = self.retry_at {
            let retry = local_clock(at).map_or_else(
                || {
                    if at > now {
                        format!("Next check in {}.", elapsed(at - now))
                    } else {
                        "The next status check is due.".into()
                    }
                },
                |time| {
                    if at > now {
                        format!("Next check at {time}.")
                    } else {
                        format!("Next check due since {time}.")
                    }
                },
            );
            // Keep the reason and the retry clock together when only one line fits.
            lines[0].push(' ');
            lines[0].push_str(&retry);
        } else if matches!(self.stage, Stage::Generating | Stage::Rendering)
            && let Some(since) = self.state_since.filter(|since| *since < now)
        {
            lines[0].push_str(&format!(" Time in this step: {}.", elapsed(now - since)));
        }
        lines.join("\n")
    }
}

fn timestamp(value: &Value) -> Option<u64> {
    value
        .as_f64()
        .filter(|time| time.is_finite() && *time >= 1.0 && *time < i64::MAX as f64)
        .map(|time| time as u64)
}

fn elapsed(seconds: u64) -> String {
    if seconds < 60 {
        format!("{seconds}s")
    } else if seconds < 3600 {
        format!("{}m {}s", seconds / 60, seconds % 60)
    } else {
        format!("{}h {}m", seconds / 3600, seconds / 60 % 60)
    }
}

fn local_clock(timestamp: u64) -> Option<String> {
    let seconds = libc::time_t::try_from(timestamp).ok()?;
    let mut time = std::mem::MaybeUninit::<libc::tm>::uninit();
    // POSIX writes the caller-provided structure only on success.
    let result = unsafe { libc::localtime_r(&seconds, time.as_mut_ptr()) };
    if result.is_null() {
        return None;
    }
    let time = unsafe { time.assume_init() };
    Some(format!(
        "{:02}:{:02}:{:02}",
        time.tm_hour, time.tm_min, time.tm_sec
    ))
}

#[derive(PartialEq, Eq)]
pub struct Submission {
    id: String,
    prompt: String,
    image: Option<PathBuf>,
    session: Option<String>,
}

impl Submission {
    pub fn params(
        slot: &mut Option<Self>,
        prompt: &str,
        image: Option<&Path>,
        session: Option<&str>,
    ) -> Result<Value> {
        let submission = match slot {
            Some(saved)
                if saved.prompt == prompt
                    && saved.image.as_deref() == image
                    && saved.session.as_deref() == session =>
            {
                saved
            }
            _ => slot.insert(Self {
                id: request_id().map_err(|error| error.to_string())?,
                prompt: prompt.into(),
                image: image.map(Path::to_owned),
                session: session.map(str::to_owned),
            }),
        };
        let mut params = json!({"kind": "model3d", "prompt": prompt, "request_id": submission.id});
        if let Some(path) = image {
            params["image_path"] = json!(path);
        }
        if let Some(id) = session {
            params["session_id"] = json!(id);
        }
        Ok(params)
    }
}

fn request_id() -> io::Result<String> {
    let mut random = [0_u8; 16];
    File::open("/dev/urandom")?.read_exact(&mut random)?;
    Ok(random.iter().map(|byte| format!("{byte:02x}")).collect())
}

pub fn validate_reference(path: &Path) -> Result<()> {
    let message = || "Choose a PNG or JPEG up to 16 MB for a 3D design.".to_owned();
    let mut image = File::open(path).map_err(|error| error.to_string())?;
    let metadata = image.metadata().map_err(|error| error.to_string())?;
    if !metadata.is_file() || metadata.len() > MAX_REFERENCE_BYTES {
        return Err(message());
    }
    let mut signature = [0; 8];
    image.read_exact(&mut signature).map_err(|_| message())?;
    if signature != *b"\x89PNG\r\n\x1a\n" && !signature.starts_with(b"\xff\xd8\xff") {
        return Err(message());
    }
    Ok(())
}

pub struct Card {
    pub(crate) surface: Retained<NeonSurface>,
    pub title: Retained<NSTextField>,
    pub details: Notice,
    pub(crate) actions: [Retained<NSButton>; 5],
    shown: Option<(String, Stage)>,
}

impl Card {
    pub fn new(root: &NSView, target: &AnyObject, mtm: MainThreadMarker) -> Self {
        let surface = NeonSurface::new(NeonStyle::AssistantBubble, 14.0, mtm);
        surface.enable_hover();
        surface.setHidden(true);
        root.addSubview(&surface);

        let title = label("", 12.0, true, mtm);
        title.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        root.addSubview(&title);
        let details = Notice::new(mtm);
        description(&details.scroll, "3D task progress");
        root.addSubview(&details.scroll);
        let actions = [
            (PREVIEW, "eye", "Preview 3D model"),
            (EXPORT_MODEL, "arrow.down.to.line", "Save GLB…"),
            (EXPORT_SOURCE, "curlybraces", "Save Sand3D source…"),
            (
                SHARE,
                "person.crop.circle.badge.plus",
                "Share with local MCP clients",
            ),
            (STOP, "xmark", "Cancel 3D task"),
        ]
        .map(|(tag, icon, name)| {
            let title = match tag {
                PREVIEW => "Preview",
                EXPORT_MODEL => "Save GLB",
                _ => "",
            };
            let control = button(title, Some(icon), tag, target, mtm);
            if matches!(tag, EXPORT_MODEL | EXPORT_SOURCE | SHARE) {
                control.setContentTintColor(Some(&crate::views::link_color()));
            }
            describe_button(&control, name);
            root.addSubview(&control);
            control
        });
        Self {
            surface,
            title,
            details,
            actions,
            shown: None,
        }
    }

    #[cfg(any(test, debug_assertions))]
    pub fn place(
        &mut self,
        job: Option<&Job>,
        y: f64,
        enabled: bool,
        width: f64,
        detail_room: f64,
        stale: bool,
    ) -> f64 {
        self.place_at(job, crate::views::INSET, y, enabled, width, detail_room, stale)
    }

    pub fn place_at(
        &mut self,
        job: Option<&Job>,
        x: f64,
        y: f64,
        enabled: bool,
        width: f64,
        detail_room: f64,
        stale: bool,
    ) -> f64 {
        self.surface.setHidden(job.is_none());
        self.title.setHidden(job.is_none());
        for action in &self.actions {
            action.setHidden(true);
        }
        if let Some(job) = job {
            let style = match job.stage {
                Stage::Finished => NeonStyle::Solar,
                Stage::Generating | Stage::Rendering | Stage::SourceReady => NeonStyle::Rainbow,
                Stage::Queued | Stage::WaitingPower | Stage::WaitingWorker => NeonStyle::Waiting,
                Stage::Failed | Stage::Cancelled => NeonStyle::Refusal,
            };
            self.surface.set_style(style);

            let pad_x = 12.0;
            let pad_y = if detail_room < 68.0 { 4.0 } else { 8.0 };
            let inner_x = x + pad_x;
            let inner_width = (width - 2.0 * pad_x).max(0.0);
            let content_y = y + pad_y;

            let [preview, model, source, share, stop] = &self.actions;
            let running = job.can_cancel() && !job.can_retry();
            let retry = job.can_retry();
            symbol(stop, if retry { "arrow.clockwise" } else { "xmark" });
            describe_button(
                stop,
                if retry {
                    if job.has(Artifact::Source) {
                        "Retry GLB export"
                    } else {
                        "Retry 3D generation"
                    }
                } else {
                    "Cancel 3D task"
                },
            );
            symbol(
                share,
                if job.shared {
                    "person.crop.circle.badge.checkmark"
                } else {
                    "person.crop.circle.badge.plus"
                },
            );
            describe_button(
                share,
                if job.shared {
                    "Stop sharing with local MCP clients"
                } else {
                    "Share with local MCP clients"
                },
            );
            crate::system_overview::apply_primary_neon_button(
                preview,
                "Preview",
                crate::theme::CYAN,
                enabled && job.has(Artifact::Preview),
            );
            let mut right = inner_x + inner_width;
            for (control, visible) in [
                (stop, running || retry),
                (share, true),
                (source, job.has(Artifact::Source)),
                (model, job.has(Artifact::Model)),
                (preview, job.has(Artifact::Preview)),
            ] {
                if visible {
                    control.setHidden(false);
                    control.setEnabled(enabled);
                    right = trailing_button(control, right, content_y) - GAP;
                }
            }
            self.title.setStringValue(&string(job.title()));
            let now = SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap_or_default()
                .as_secs();
            let detail = job.progress_text(now, stale);
            let summary = format!("{} · {}\n{detail}", job.title(), job.id);
            self.title.setToolTip(Some(&string(&summary)));
            description(&self.title, &summary);
            let title_width = self.title.fittingSize().width;
            let stacked = title_width > right - inner_x;
            self.title.setFrame(rect(
                inner_x,
                content_y + 6.0,
                if stacked {
                    inner_width
                } else {
                    (right - inner_x).max(0.0)
                },
                18.0,
            ));
            let reset = !self
                .shown
                .as_ref()
                .is_some_and(|(id, stage)| id == &job.id && *stage == job.stage);
            if reset {
                self.shown = Some((job.id.clone(), job.stage));
            }
            let extra = if stacked { CONTROL_HEIGHT } else { 0.0 };
            self.details.set_limited(
                &detail,
                inner_width,
                (detail_room - extra - 2.0 * pad_y).max(20.0).min(48.0),
                reset,
            );
            self.details
                .place(inner_x, content_y + CONTROL_HEIGHT, inner_width);
            if stacked {
                for action in &self.actions {
                    if !action.isHidden() {
                        let frame = action.frame();
                        action.setFrame(rect(
                            frame.origin.x,
                            content_y + CONTROL_HEIGHT + self.details.height(),
                            frame.size.width,
                            frame.size.height,
                        ));
                    }
                }
            }
            let card_height = CONTROL_HEIGHT + self.details.height() + extra + 2.0 * pad_y;
            self.surface.setFrame(rect(x, y, width, card_height));
            card_height + GAP
        } else {
            if self.shown.take().is_some() {
                self.details.set("", width);
            }
            0.0
        }
    }
}

fn describe_button(control: &NSButton, name: &str) {
    description(control, name);
    control.setToolTip(Some(&string(name)));
}

pub struct Workspace {
    pub available: bool,
    pub mode: bool,
    pub submission: Option<Submission>,
    pub ask: Option<Job>,
    pub task: Option<Job>,
    pub polling: Option<(String, u64)>,
    pub poll_epoch: u64,
    pub poll_unavailable: Option<String>,
    pub card: Card,
    pub button: Retained<NSButton>,
    pub window: Option<Retained<NSWindow>>,
}

impl Workspace {
    pub fn new(root: &NSView, target: &AnyObject, mtm: MainThreadMarker) -> Self {
        let button = button("3D", Some("cube"), MODE, target, mtm);
        button.setButtonType(NSButtonType::PushOnPushOff);
        button.setContentTintColor(Some(&crate::views::link_color()));
        describe_button(&button, "Describe a 3D design");
        root.addSubview(&button);
        Self {
            available: false,
            mode: false,
            submission: None,
            ask: None,
            task: None,
            polling: None,
            poll_epoch: 0,
            poll_unavailable: None,
            card: Card::new(root, target, mtm),
            button,
            window: None,
        }
    }
}

pub fn export(socket: &Path, id: &str, artifact: Artifact, target: &Path) -> Result<()> {
    let directory = target
        .parent()
        .ok_or("Choose a folder for the 3D export.")?;
    let temporary = directory.join(format!(
        ".fluxibri-{}",
        request_id().map_err(|error| error.to_string())?
    ));
    let mut file = OpenOptions::new()
        .write(true)
        .create_new(true)
        .mode(0o600)
        .open(&temporary)
        .map_err(|error| error.to_string())?;
    let result = transfer(socket, id, artifact, MAX_ARTIFACT_BYTES, &mut file)
        .and_then(|_| file.sync_all().map_err(|error| error.to_string()))
        .and_then(|_| std::fs::rename(&temporary, target).map_err(|error| error.to_string()));
    if result.is_err() {
        let _ = std::fs::remove_file(temporary);
    }
    result
}

pub fn preview(socket: &Path, id: &str) -> Result<Vec<u8>> {
    let mut bytes = Vec::new();
    transfer(
        socket,
        id,
        Artifact::Preview,
        MAX_ARTIFACT_BYTES,
        &mut bytes,
    )?;
    Ok(bytes)
}

fn transfer(
    socket: &Path,
    id: &str,
    artifact: Artifact,
    max: u64,
    mut output: impl Write,
) -> Result<()> {
    let mut offset = 0;
    let mut size = None;
    loop {
        let (length, next, total) = objc2::rc::autoreleasepool(|_| -> Result<_> {
            let frame = session::call(
                socket,
                "task.artifact",
                json!({"id": id, "artifact": artifact.id(), "offset": offset}),
                Some(Duration::from_secs(8)),
            )?;
            let total = frame["size"]
                .as_u64()
                .filter(|value| *value > 0 && *value <= max)
                .ok_or("The 3D artifact exceeds the file limit.")?;
            if size.is_some_and(|prior| total != prior) {
                return Err("The 3D artifact changed during transfer.".into());
            }
            let encoded = frame["data"]
                .as_str()
                .ok_or("The 3D artifact response is incomplete.")?;
            let bytes = NSData::initWithBase64EncodedString_options(
                NSData::alloc(),
                &string(encoded),
                NSDataBase64DecodingOptions::empty(),
            )
            .ok_or("The 3D artifact response contains invalid data.")?;
            let bytes = unsafe { bytes.as_bytes_unchecked() };
            let length = bytes.len() as u64;
            if length == 0 || offset + length > total {
                return Err("The 3D artifact response contains an invalid chunk.".into());
            }
            let next = match &frame["next_offset"] {
                Value::Null if offset + length == total => None,
                value if value.as_u64() == Some(offset + length) && offset + length < total => {
                    value.as_u64()
                }
                _ => return Err("The 3D artifact response contains an invalid offset.".into()),
            };
            output.write_all(bytes).map_err(|error| error.to_string())?;
            Ok((length, next, total))
        })?;
        let Some(next) = next else {
            return Ok(());
        };
        debug_assert_eq!(next, offset + length);
        size = Some(total);
        offset = next;
    }
}

pub fn preview_window(bytes: &[u8], mtm: MainThreadMarker) -> Result<Retained<NSWindow>> {
    let data = unsafe { NSData::dataWithBytes_length(bytes.as_ptr().cast(), bytes.len()) };
    let image = NSImage::initWithData(NSImage::alloc(), &data)
        .ok_or("The 3D preview could not be opened.")?;
    let frame = rect(0.0, 0.0, 520.0, 448.0);
    let window = workspace_window("3D model preview", frame.size.width, frame.size.height, true, mtm);
    style_neon_window(&window);
    window.setMinSize(objc2_foundation::NSSize::new(360.0, 320.0));
    let root = Canvas::new_backdrop(frame, mtm);
    crate::system_overview::add_window_title(&root, "3D model preview", frame.size.width, mtm);
    let margin = 20.0;
    let well_y = TITLEBAR_INSET + 10.0;
    let well_h = frame.size.height - well_y - margin;
    let well = NeonSurface::new(NeonStyle::Rainbow, 16.0, mtm);
    well.enable_hover();
    well.setFrame(rect(margin, well_y, frame.size.width - 2.0 * margin, well_h));
    well.setAutoresizingMask(
        NSAutoresizingMaskOptions::ViewWidthSizable | NSAutoresizingMaskOptions::ViewHeightSizable,
    );
    root.addSubview(&well);
    let preview = NSImageView::new(mtm);
    preview.setFrame(rect(
        margin + 8.0,
        well_y + 8.0,
        frame.size.width - 2.0 * (margin + 8.0),
        well_h - 16.0,
    ));
    preview.setAutoresizingMask(
        NSAutoresizingMaskOptions::ViewWidthSizable | NSAutoresizingMaskOptions::ViewHeightSizable,
    );
    preview.setImage(Some(&image));
    preview.setImageScaling(NSImageScaling::ScaleProportionallyUpOrDown);
    description(&preview, "Rendered 3D model preview");
    root.addSubview(&preview);
    window.setContentView(Some(&root));
    Ok(window)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn retry_reuses_the_submission_id_until_the_draft_changes() {
        let mut slot = None;
        let first = Submission::params(&mut slot, "Small box", None, None).unwrap();
        let retry = Submission::params(&mut slot, "Small box", None, None).unwrap();
        let changed = Submission::params(&mut slot, "Large box", None, None).unwrap();
        assert_eq!(first["request_id"], retry["request_id"]);
        assert_ne!(first["request_id"], changed["request_id"]);
    }

    #[test]
    fn failed_exports_keep_the_confirmed_source() {
        let job = Job::from_value(&json!({"id": "m3-123456789012345678901234", "state": "failed", "artifacts": [{"id": "source"}]})).unwrap();
        assert!(job.can_retry());
        assert!(!job.should_poll());
        assert!(job.has(Artifact::Source));
        assert!(!job.has(Artifact::Model));
        assert_eq!(job.title(), "3D export failed");
        assert!(
            job.progress_text(100, false)
                .contains("Retry runs the export step")
        );
    }

    #[test]
    fn progress_uses_saved_reference_and_a_real_stage_timestamp() {
        let job = Job::from_value(
            &json!({"id": "m3-123456789012345678901234", "state": "generating",
                                         "reference_attached": true, "state_since": 100}),
        )
        .unwrap();
        let progress = job.progress_text(175, false);
        assert!(progress.contains("your description and image"));
        assert!(progress.contains("Preview and GLB come next"));
        assert!(progress.contains("Time in this step: 1m 15s"));
        assert_eq!(
            job.progress_text(175, true),
            "The status could not be refreshed. Showing the last known step."
        );
    }

    #[test]
    fn waiting_exposes_the_server_reason_and_the_next_check() {
        let job = Job::from_value(
            &json!({"id": "m3-123456789012345678901234", "state": "waiting_for_worker",
                                         "retry_at": 200, "error": "The 3D worker is occupied."}),
        )
        .unwrap();
        let progress = job.progress_text(150, false);
        assert!(progress.starts_with("The 3D worker is occupied."));
        assert!(progress.contains("Next check at"));
        assert!(job.progress_text(210, false).contains("Next check due"));
    }

    #[test]
    fn generation_failure_explains_that_no_source_was_saved() {
        let job = Job::from_value(
            &json!({"id": "m3-123456789012345678901234", "state": "failed",
                                         "error": "The model reached its token limit."}),
        )
        .unwrap();
        let progress = job.progress_text(150, false);
        assert!(progress.contains("No source was saved. Try fewer parts."));
        assert!(progress.contains(&job.error));
        assert!(!progress.contains("Retry runs the export"));
    }
}
