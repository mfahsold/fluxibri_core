use crate::session::{self, Result};
use crate::views::{
    CONTROL_HEIGHT, Canvas, ControlRow, GAP, INLINE_WIDTH, INSET, NeonStyle, NeonSurface, Notice,
    button, description, label, rect, string, thumbnail, trailing_button,
};
use crate::system_overview::RainbowBar;
use crate::{Delegate, Incoming, post};
use block2::RcBlock;
use objc2::rc::{Retained, autoreleasepool};
use objc2::{AnyThread, MainThreadMarker, MainThreadOnly, define_class, msg_send, sel};
use objc2_app_kit::*;
use objc2_foundation::{NSData, NSDataBase64DecodingOptions, NSDataBase64EncodingOptions, NSSize};
use serde_json::{Value, json};
use std::ffi::c_void;
use std::fs;
use std::os::unix::ffi::OsStrExt;
use std::path::{Path, PathBuf};
use std::ptr::NonNull;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::time::Duration;

const CAMERA: isize = 121;
const OPEN: isize = 122;
const SUBJECT: isize = 123;
const RENDER: isize = 124;
const SAVE: isize = 125;
const CUTOUT: isize = 126;
pub const CLOSE: isize = 127;
const ORIGINAL: isize = 128;
const FORMAT: isize = 129;
const COMMIT_STYLE: isize = 130;
const STOP_CAMERA: isize = 131;
const RENDER_EDGE: u64 = 1536;
const IMAGE_CONTROL_TIMEOUT: Duration = Duration::from_secs(8);
const IMAGE_LEGACY_TIMEOUT: Duration = Duration::from_secs(620);
const IMAGE_POLL_INTERVAL: Duration = Duration::from_secs(1);
const WIDTH: f64 = INLINE_WIDTH;
const HEADER_Y: f64 = 15.0;
const ROW_GAP: f64 = 10.0;
const SOURCE_Y: f64 = HEADER_Y + CONTROL_HEIGHT + ROW_GAP;
const CAPTION_Y: f64 = SOURCE_Y + CONTROL_HEIGHT + ROW_GAP;
const PREVIEW_Y: f64 = CAPTION_Y + CONTROL_HEIGHT + 2.0;
const PREVIEW_HEIGHT: f64 = 128.0;
const COMPOSER_Y: f64 = PREVIEW_Y + PREVIEW_HEIGHT + ROW_GAP;
const PORTRAIT_OPTIONS_Y: f64 = COMPOSER_Y + CONTROL_HEIGHT + GAP;
const PREVIEW_PADDING: f64 = 7.0;
const MAX_STATUS_HEIGHT: f64 = 112.0;
const PRINT_SEGMENT: isize = 0;
const PORTRAIT_SEGMENT: isize = 1;
static NEXT_ID: AtomicU64 = AtomicU64::new(1);

define_class!(
    #[unsafe(super(NSImageView))]
    #[thread_kind = MainThreadOnly]
    struct SourcePreview;

    impl SourcePreview {
        #[unsafe(method(mouseDown:))]
        fn choose_subject(&self, event: &NSEvent) {
            let Some(image) = self.image() else { return };
            let size = image.size();
            let bounds = self.bounds().size;
            if size.width <= 0.0 || size.height <= 0.0 { return; }
            let scale = (bounds.width / size.width).min(bounds.height / size.height);
            let width = size.width * scale;
            let height = size.height * scale;
            let click = self.convertPoint_fromView(event.locationInWindow(), None);
            let x = (click.x - (bounds.width - width) / 2.0) / width;
            let y = (click.y - (bounds.height - height) / 2.0) / height;
            if (0.0..=1.0).contains(&x) && (0.0..=1.0).contains(&y) {
                let top = if self.isFlipped() { y } else { 1.0 - y };
                crate::with_app(|app| {
                    if let Some(booth) = &mut app.photo { booth.select_at([x, top]); }
                });
            }
        }
    }
);

type Sink = unsafe extern "C" fn(u64, i32, *const u8, usize);
type CameraAction = unsafe extern "C" fn(NonNull<c_void>);

pub struct Camera {
    id: u64,
    handle: NonNull<c_void>,
    capture: CameraAction,
    close: CameraAction,
}

impl Camera {
    pub fn start(id: u64, sink: Sink, terminal: bool) -> Result<Self> {
        type Open = unsafe extern "C" fn(u64, Sink) -> NonNull<c_void>;
        let symbol = if terminal {
            c"fluxibri_photo_open_terminal"
        } else {
            c"fluxibri_photo_open"
        };
        unsafe {
            let open: Open = std::mem::transmute(session::native_symbol(symbol)?);
            let capture: CameraAction =
                std::mem::transmute(session::native_symbol(c"fluxibri_photo_capture")?);
            let close: CameraAction =
                std::mem::transmute(session::native_symbol(c"fluxibri_photo_close")?);
            Ok(Self {
                id,
                handle: open(id, sink),
                capture,
                close,
            })
        }
    }

    pub fn capture(&self) {
        unsafe { (self.capture)(self.handle) };
    }
}

impl Drop for Camera {
    fn drop(&mut self) {
        unsafe { (self.close)(self.handle) }
    }
}

unsafe extern "C" fn camera_event(id: u64, kind: i32, pointer: *const u8, size: usize) {
    let data = if size == 0 {
        Vec::new()
    } else {
        unsafe { std::slice::from_raw_parts(pointer, size).to_vec() }
    };
    post(Incoming::Photo(id, PhotoEvent::Camera(kind, data)));
}

pub fn process_bytes(job: Value) -> Result<Vec<u8>> {
    type Process = unsafe extern "C" fn(u64, *const u8, usize, Sink);
    unsafe extern "C" fn output(id: u64, kind: i32, pointer: *const u8, size: usize) {
        let bytes = unsafe { std::slice::from_raw_parts(pointer, size) };
        let slot = unsafe { &mut *(id as *mut Option<Result<Vec<u8>>>) };
        *slot = Some(if kind == 0 {
            Ok(bytes.to_vec())
        } else {
            Err(String::from_utf8_lossy(bytes).into_owned())
        });
    }
    let raw = serde_json::to_vec(&job).map_err(|error| error.to_string())?;
    let mut result = None;
    unsafe {
        let run: Process = std::mem::transmute(session::native_symbol(c"fluxibri_photo_process")?);
        run(
            std::ptr::addr_of_mut!(result) as u64,
            raw.as_ptr(),
            raw.len(),
            output,
        );
    }
    result.ok_or("Photo processing did not return a result.")?
}

pub fn process(job: Value) -> Result<Value> {
    serde_json::from_slice(&process_bytes(job)?).map_err(|error| error.to_string())
}

pub struct Workspace(PathBuf);

impl Workspace {
    pub fn new() -> Result<Self> {
        let base = std::env::temp_dir();
        let root = if base.as_os_str().as_bytes().len() > 48 && Path::new("/tmp").is_dir() {
            PathBuf::from("/tmp")
        } else {
            base
        };
        let path = root.join("fluxibri-photo.XXXXXX");
        let mut template = path.as_os_str().as_bytes().to_vec();
        template.push(0);
        let result = unsafe { libc::mkdtemp(template.as_mut_ptr().cast()) };
        if result.is_null() {
            return Err("Could not create private storage for the photo.".into());
        }
        template.pop();
        Ok(Self(PathBuf::from(std::ffi::OsStr::from_bytes(&template))))
    }

    pub fn file(&self, name: &str) -> PathBuf {
        self.0.join(name)
    }

    pub fn import(&self, path: &Path) -> Result<()> {
        let metadata = fs::metadata(path).map_err(|error| error.to_string())?;
        if !metadata.is_file() || metadata.len() > 96 * 1024 * 1024 {
            return Err("Open a regular image file up to 96 MiB.".into());
        }
        fs::copy(path, self.file("capture")).map_err(|error| error.to_string())?;
        Ok(())
    }

    pub fn prepare(&self, subject: u64, point: Option<[f64; 2]>) -> Result<Value> {
        process(
            json!({"operation": "cutout", "input": self.file("capture"), "subject": subject,
            "point": point, "output": self.file("cutout.png"), "reference": self.file("reference.jpg")}),
        )
    }

    pub fn save(&self, name: &str, path: &Path) -> Result<()> {
        let source = self.file(name);
        let data = NSData::dataWithContentsOfFile(&string(&source.to_string_lossy()))
            .ok_or("The photo is unavailable.")?;
        let path = path.to_str().ok_or("Use a UTF-8 output filename.")?;
        if data.writeToFile_atomically(&string(path), true) {
            Ok(())
        } else {
            Err("The PNG could not be saved.".into())
        }
    }

    pub fn save_original(&self, path: &Path) -> Result<()> {
        process(
            json!({"operation": "original", "input": self.file("capture"),
                       "output": self.file("original.png")}),
        )?;
        self.save("original.png", path)
    }
}

impl Drop for Workspace {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.0);
    }
}

pub enum PhotoEvent {
    Camera(i32, Vec<u8>),
    Picked(Option<PathBuf>),
    Prepared(Result<Value>),
    Progress(RenderProgress),
    Rendered(Result<Value>),
    Saved(Option<Result<()>>),
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum RenderStop {
    Continue,
    Cancel,
    Detach,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct RenderProgress {
    pub message: String,
    can_cancel: bool,
}

impl RenderProgress {
    fn new(message: impl Into<String>, can_cancel: bool) -> Self {
        Self {
            message: message.into(),
            can_cancel,
        }
    }
}

#[derive(Default)]
struct BoothRender {
    cancel: AtomicBool,
    closed: AtomicBool,
}

pub struct Booth {
    id: u64,
    mtm: MainThreadMarker,
    width: f64,
    root: Retained<Canvas>,
    card: Retained<NeonSurface>,
    rainbow: Retained<RainbowBar>,
    title: Retained<NSTextField>,
    close: Retained<NSButton>,
    socket: PathBuf,
    workspace: Arc<Workspace>,
    camera: Option<Camera>,
    camera_ready: bool,
    busy: bool,
    active_render: Option<Arc<BoothRender>>,
    can_cancel_render: bool,
    source: Retained<SourcePreview>,
    result: Retained<NSImageView>,
    source_well: Retained<NeonSurface>,
    result_well: Retained<NeonSurface>,
    source_label: Retained<NSTextField>,
    result_label: Retained<NSTextField>,
    style: Retained<NSTextField>,
    notice: Notice,
    last_feedback: String,
    camera_width: f64,
    camera_button: Retained<NSButton>,
    stop_camera: Retained<NSButton>,
    open: Retained<NSButton>,
    subject_button: Retained<NSButton>,
    render: Retained<NSButton>,
    save_menu: Retained<NSPopUpButton>,
    save: Retained<NSMenuItem>,
    original: Retained<NSMenuItem>,
    cutout: Retained<NSMenuItem>,
    style_subject: Retained<NSButton>,
    format: Retained<NSSegmentedControl>,
    selected: u64,
    details: Option<Value>,
    has_result: bool,
    print_result: bool,
}

impl Booth {
    pub fn new(target: &Delegate, mtm: MainThreadMarker, socket: PathBuf) -> Result<Self> {
        let width = WIDTH;
        let root = Canvas::new(
            rect(0.0, 0.0, width, SOURCE_Y + CONTROL_HEIGHT + INSET),
            mtm,
        );
        root.enable_drop();
        let card = NeonSurface::new(NeonStyle::AssistantBubble, 16.0, mtm);
        card.enable_hover();
        root.addSubview(&card);
        let rainbow = RainbowBar::new(rect(16.0, 1.5, (width - 32.0).max(0.0), 2.0), mtm);
        root.addSubview(&rainbow);

        let add_button = |text, icon, tag| {
            let item = button(text, icon, tag, target.as_ref(), mtm);
            root.addSubview(&item);
            item
        };
        let close = add_button("", Some("xmark"), CLOSE);
        description(&close, "Close Photo Booth");
        close.setToolTip(Some(&string("Close Photo Booth")));
        close.setKeyEquivalent(&string("\u{1b}"));
        close.setKeyEquivalentModifierMask(NSEventModifierFlags::empty());

        let format = NSSegmentedControl::new(mtm);
        format.setSegmentCount(2);
        format.setLabel_forSegment(&string("T-shirt print"), PRINT_SEGMENT);
        format.setLabel_forSegment(&string("Portrait"), PORTRAIT_SEGMENT);
        format.setTrackingMode(NSSegmentSwitchTracking::SelectOne);
        format.setSelectedSegment(PRINT_SEGMENT);
        format.setTag(FORMAT);
        unsafe {
            format.setTarget(Some(target.as_ref()));
            format.setAction(Some(sel!(action:)));
        }
        description(&format, "Output format");
        root.addSubview(&format);
        let title = label("Photo Booth", 16.0, true, mtm);
        title.setLineBreakMode(NSLineBreakMode::ByTruncatingTail);
        root.addSubview(&title);

        // Reserve room for the capture label before updating the camera state.
        let camera_button = add_button("Take photo", Some("camera"), CAMERA);
        let camera_width = crate::views::button_width(&camera_button);
        let stop_camera = add_button("Stop camera", None, STOP_CAMERA);
        let open = add_button("Open photo…", Some("folder"), OPEN);
        let subject_button = add_button("", Some("chevron.right"), SUBJECT);
        subject_button.setControlSize(NSControlSize::Small);
        subject_button.setImagePosition(NSCellImagePosition::ImageTrailing);
        subject_button.setToolTip(Some(&string("Select the next detected subject")));

        let save_menu = NSPopUpButton::initWithFrame_pullsDown(
            NSPopUpButton::alloc(mtm),
            rect(width - INSET - 86.0, SOURCE_Y, 86.0, CONTROL_HEIGHT),
            true,
        );
        save_menu.addItemWithTitle(&string("Save"));
        description(&save_menu, "Save Photo Booth images");
        let menu = save_menu.menu().ok_or("Could not create the Save menu.")?;
        menu.setAutoenablesItems(false);
        let add_export = |title, tag| {
            let item = NSMenuItem::new(mtm);
            item.setTitle(&string(title));
            item.setTag(tag);
            unsafe {
                item.setTarget(Some(target.as_ref()));
                item.setAction(Some(sel!(workspaceMenuAction:)));
            }
            menu.addItem(&item);
            item
        };
        let save = add_export("Print PNG…", SAVE);
        let original = add_export("Original photo…", ORIGINAL);
        let cutout = add_export("Transparent cutout…", CUTOUT);
        root.addSubview(&save_menu);

        let source: Retained<SourcePreview> = unsafe { msg_send![SourcePreview::alloc(mtm), init] };
        let result = NSImageView::new(mtm);
        let [source_well, result_well] = [
            (
                &**source,
                "Original photo. Click a subject to select it.",
                NeonStyle::Chrome,
            ),
            (&*result, "Cutout or generated design", NeonStyle::Chrome),
        ]
        .map(|(image, name, style)| {
            let well = NeonSurface::new(style, 12.0, mtm);
            well.enable_hover();
            root.addSubview(&well);
            image.setImageScaling(NSImageScaling::ScaleProportionallyUpOrDown);
            description(image, name);
            root.addSubview(image);
            well
        });
        let source_label = label("Original", 12.0, true, mtm);
        source_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        root.addSubview(&source_label);
        let result_label = label("Cutout", 12.0, true, mtm);
        result_label.setTextColor(Some(&NSColor::secondaryLabelColor()));
        root.addSubview(&result_label);
        let style = NSTextField::new(mtm);
        style.setBezeled(true);
        style.setBezelStyle(NSTextFieldBezelStyle::RoundedBezel);
        style.setFont(Some(&NSFont::systemFontOfSize(13.0)));
        style.setUsesSingleLineMode(true);
        style.setTag(COMMIT_STYLE);
        if let Some(cell) = style.cell() {
            cell.setSendsActionOnEndEditing(false);
        }
        unsafe {
            style.setTarget(Some(target.as_ref()));
            style.setAction(Some(sel!(action:)));
        }
        description(&style, "Design idea");
        root.addSubview(&style);
        let render = add_button("Generating…", None, RENDER);
        let style_subject = add_button("Style subject too", None, 0);
        style_subject.setButtonType(NSButtonType::Switch);
        let notice = Notice::new(mtm);
        root.addSubview(&notice.scroll);
        let mut booth = Self {
            id: NEXT_ID.fetch_add(1, Ordering::Relaxed),
            mtm,
            width,
            root,
            card,
            rainbow,
            title,
            close,
            socket,
            workspace: Arc::new(Workspace::new()?),
            camera: None,
            camera_ready: false,
            busy: false,
            active_render: None,
            can_cancel_render: false,
            source,
            result,
            source_well,
            result_well,
            source_label,
            result_label,
            style,
            notice,
            last_feedback: String::new(),
            camera_width,
            camera_button,
            stop_camera,
            open,
            subject_button,
            render,
            save_menu,
            save,
            original,
            cutout,
            style_subject,
            format,
            selected: 0,
            details: None,
            has_result: false,
            print_result: false,
        };
        booth.place_rows();
        booth.feedback("You can also drop a photo here.");
        booth.controls();
        Ok(booth)
    }

    pub(crate) fn set_width(&mut self, width: f64) {
        let width = width.max(360.0);
        if (self.width - width).abs() < 0.5 {
            return;
        }
        self.width = width;
        self.place_rows();
        self.place_previews();
        let message = self.last_feedback.clone();
        self.notice
            .set_limited(&message, self.width - 2.0 * INSET, MAX_STATUS_HEIGHT, false);
        self.layout();
    }

    fn place_rows(&self) {
        let right = self.width - INSET;
        self.rainbow
            .setFrame(rect(16.0, 1.5, (self.width - 32.0).max(0.0), 2.0));
        let close_x = trailing_button(&self.close, right, HEADER_Y);
        let format_width = self.format.fittingSize().width.ceil().max(168.0);
        let format_x = close_x - GAP - format_width;
        self.format
            .setFrame(rect(format_x, HEADER_Y, format_width, CONTROL_HEIGHT));
        self.title.setFrame(rect(
            INSET,
            HEADER_Y + 2.0,
            (format_x - GAP - INSET).max(0.0),
            CONTROL_HEIGHT - 2.0,
        ));

        let mut source_row = ControlRow::new(INSET, right, SOURCE_Y);
        source_row.leading(&self.open);
        let camera_x = self.open.frame().max().x + GAP;
        self.camera_button
            .setFrame(rect(camera_x, SOURCE_Y, self.camera_width, CONTROL_HEIGHT));
        source_row.trailing(&self.stop_camera);
        let save_width = self.save_menu.fittingSize().width.ceil().clamp(72.0, 86.0);
        self.save_menu
            .setFrame(rect(right - save_width, SOURCE_Y, save_width, CONTROL_HEIGHT));

        let mut composer = ControlRow::new(INSET, right, COMPOSER_Y);
        composer.trailing_with_min_width(&self.render, 100.0);
        composer.field(&self.style);

        let mut portrait_options = ControlRow::new(INSET, right, PORTRAIT_OPTIONS_Y);
        portrait_options.leading(&self.style_subject);
    }

    #[cfg(debug_assertions)]
    pub(crate) fn check_layout(&mut self, preview: &Path) -> Result<Retained<Canvas>> {
        if self.format.selectedSegment() != PRINT_SEGMENT
            || !self.format.isHidden()
            || !self.source_well.isHidden()
            || !self.style.isHidden()
            || !self.save_menu.isHidden()
            || !self.original.isHidden()
            || !self.save.isHidden()
            || !self.stop_camera.isHidden()
        {
            return Err("Photo Booth must open with just the photo sources.".into());
        }
        for control in [
            &self.camera_button,
            &self.stop_camera,
            &self.open,
            &self.style_subject,
            &self.render,
        ] {
            crate::layout_check::fit_button(control)?;
        }
        if self.format.fittingSize().width.ceil() > self.format.frame().size.width
            || self.format.fittingSize().height > self.format.frame().size.height
        {
            return Err("Photo Booth format labels do not fit.".into());
        }
        for (row, left, right) in [
            (
                "photo and camera",
                self.open.frame(),
                self.camera_button.frame(),
            ),
            (
                "camera and stop",
                self.camera_button.frame(),
                self.stop_camera.frame(),
            ),
            (
                "camera and save",
                self.camera_button.frame(),
                self.save_menu.frame(),
            ),
            ("design idea", self.style.frame(), self.render.frame()),
        ] {
            if left.max().x + GAP > right.origin.x {
                return Err(format!("Photo Booth {row} controls overlap."));
            }
        }
        let image = thumbnail(preview).ok_or("The layout preview image is missing.")?;
        self.source.setImage(Some(&image));
        self.feedback("");
        self.controls();
        if self.source_well.frame().size.width != self.width - 2.0 * INSET
            || !self.result_well.isHidden()
            || self.save_menu.isHidden()
            || self.original.isHidden()
            || !self.cutout.isHidden()
            || !self.save.isHidden()
        {
            return Err(
                "A single photo must fill the preview and expose its available export.".into(),
            );
        }
        self.result.setImage(Some(&image));
        self.details = Some(json!({"subjects": 2, "selected": 0}));
        self.controls();
        if self.source.frame().size != self.result.frame().size
            || self.source.frame().origin.y != self.result.frame().origin.y
            || self.source.frame().origin.x - PREVIEW_PADDING != self.source_label.frame().origin.x
            || self.result.frame().origin.x - PREVIEW_PADDING != self.result_label.frame().origin.x
            || self.source_label.frame().max().x + GAP > self.subject_button.frame().origin.x
            || self.subject_button.title().to_string() != "1 / 2"
            || self.cutout.isHidden()
        {
            return Err("Photo Booth previews are not aligned with their captions.".into());
        }
        crate::layout_check::fit_button(&self.subject_button)?;
        let print_height = self.root.bounds().size.height;
        self.has_result = true;
        self.print_result = true;
        self.controls();
        if self.save.isHidden()
            || !self.save.isEnabled()
            || self.save.title().to_string() != "Print PNG…"
            || self.root.bounds().size.height != print_height
        {
            return Err("The finished print must add an export without enlarging the card.".into());
        }
        self.has_result = false;
        self.print_result = false;
        let progress = queued_progress(
            "backdrop",
            &json!({
                "state": "waiting_for_worker",
                "reason": "The local image worker is finishing another Photo Booth render. Your original and cutout are ready to save once this render has finished.",
                "retry_at": 1_798_000_000.0
            }),
        )?;
        self.format.setSelectedSegment(PORTRAIT_SEGMENT);
        self.controls();
        if self.style_subject.isHidden()
            || !self.render.isEnabled()
            || self.subject_button.isHidden()
            || self.root.bounds().size.height != print_height + CONTROL_HEIGHT + GAP
        {
            return Err("Photo Booth portrait controls are unavailable.".into());
        }
        self.format.setSelectedSegment(PRINT_SEGMENT);
        self.busy = true;
        self.can_cancel_render = progress.can_cancel;
        let render = Arc::new(BoothRender::default());
        self.active_render = Some(Arc::clone(&render));
        self.feedback(&progress.message);
        self.controls();
        if self.save_menu.isEnabled() || !self.render.isEnabled() {
            return Err(
                "A waiting Photo Booth render must keep its cancel action available.".into(),
            );
        }
        self.action(COMMIT_STYLE);
        if render.cancel.load(Ordering::Relaxed) || !self.can_cancel_render {
            return Err("Return in Photo Booth cancelled the waiting render.".into());
        }
        crate::layout_check::fit_button(&self.render)?;
        if self.notice.height() < 30.0
            || self.notice.scroll.hasVerticalScroller()
            || self.notice.scroll.frame().max().y > self.root.bounds().size.height
        {
            return Err("Photo Booth feedback does not fit the conversation card.".into());
        }
        for control in self.root.subviews().iter().filter(|view| !view.isHidden()) {
            let frame = control.frame();
            if frame.min().x < 0.0
                || frame.max().x > self.width
                || frame.min().y < 0.0
                || frame.max().y > self.root.bounds().size.height
            {
                return Err("Photo Booth has a control outside the conversation card.".into());
            }
        }
        Ok(self.root.clone())
    }

    pub(crate) fn view(&self) -> &NSView {
        &self.root
    }

    #[cfg(debug_assertions)]
    pub(crate) fn check_typing(&mut self, timeline: &crate::views::Timeline) -> Result<()> {
        let preview = NSImage::initWithSize(NSImage::alloc(), NSSize::new(1.0, 1.0));
        self.source.setImage(Some(&preview));
        self.details = Some(json!({"subjects": 1, "selected": 0}));
        self.controls();
        timeline.fit_inline(true);
        let window = self.root.window().ok_or("Photo Booth has no window.")?;
        if !window.makeFirstResponder(Some(&self.style)) {
            return Err("Photo Booth could not focus its style field.".into());
        }
        crate::layout_check::type_in(&self.style, "Photo Booth")
    }

    pub fn close(self) {
        if let Some(render) = &self.active_render {
            render.closed.store(true, Ordering::Relaxed);
        }
    }

    pub fn can_import(&self) -> bool {
        !self.busy
    }

    pub fn import(&mut self, path: PathBuf) -> bool {
        if !self.can_import() {
            return false;
        }
        self.selected = 0;
        self.prepare(Some(path), None);
        self.controls();
        true
    }

    pub fn stop_preview(&mut self) {
        if !self.camera_ready {
            return;
        }
        self.close_camera();
    }

    fn close_camera(&mut self) {
        if self.camera.take().is_some() {
            self.camera_ready = false;
            self.source
                .setImage(thumbnail(&self.workspace.file("capture")).as_deref());
            self.feedback("Camera closed.");
            self.controls();
        }
    }

    fn feedback(&mut self, message: &str) {
        // The entire card already scrolls in the conversation. Show ordinary
        // progress detail together and reserve nested scrolling for long errors.
        self.last_feedback = message.to_owned();
        self.notice
            .set_limited(message, self.width - 2.0 * INSET, MAX_STATUS_HEIGHT, true);
        self.layout();
    }

    fn layout(&self) {
        let visible_bottom = if !self.style_subject.isHidden() {
            PORTRAIT_OPTIONS_Y + CONTROL_HEIGHT
        } else if !self.style.isHidden() {
            COMPOSER_Y + CONTROL_HEIGHT
        } else if !self.source_well.isHidden() {
            PREVIEW_Y + PREVIEW_HEIGHT
        } else {
            SOURCE_Y + CONTROL_HEIGHT
        };
        let notice_y = visible_bottom + if self.notice.height() > 0.0 { GAP } else { 0.0 };
        self.notice.place(INSET, notice_y, self.width - 2.0 * INSET);
        let height = notice_y + self.notice.height() + INSET;
        self.root.setFrameSize(NSSize::new(self.width, height));
        self.card.setFrame(rect(0.0, 0.0, self.width, height));
    }

    fn place_previews(&self) {
        let full_width = self.width - 2.0 * INSET;
        let width = if self.result_well.isHidden() {
            full_width
        } else {
            (full_width - INSET) / 2.0
        };
        let place = |well: &NeonSurface, image: &NSImageView, x| {
            well.setFrame(rect(x, PREVIEW_Y, width, PREVIEW_HEIGHT));
            image.setFrame(rect(
                x + PREVIEW_PADDING,
                PREVIEW_Y + PREVIEW_PADDING,
                width - 2.0 * PREVIEW_PADDING,
                PREVIEW_HEIGHT - 2.0 * PREVIEW_PADDING,
            ));
        };
        place(&self.source_well, &self.source, INSET);
        let source_right = INSET + width;
        let label_right = if self.subject_button.isHidden() {
            source_right
        } else {
            trailing_button(&self.subject_button, source_right, CAPTION_Y) - GAP
        };
        self.source_label
            .setFrame(rect(INSET, CAPTION_Y + 5.0, (label_right - INSET).max(0.0), 18.0));
        if !self.result_well.isHidden() {
            let x = self.width - INSET - width;
            place(&self.result_well, &self.result, x);
            self.result_label
                .setFrame(rect(x, CAPTION_Y + 5.0, width, 18.0));
        }
    }

    fn ready_to_render(&self) -> bool {
        !self.busy && self.camera.is_none() && self.details.is_some()
    }

    fn controls(&self) {
        let print = self.format.selectedSegment() == PRINT_SEGMENT;
        let camera = self.camera.is_some();
        let original = self.source.image().is_some();
        let preview = camera || original;
        let design = !camera && self.details.is_some();
        let result = !camera && self.result.image().is_some();
        self.source_well.setHidden(!preview);
        self.source.setHidden(!preview);
        self.source_label.setHidden(!preview);
        self.result_well.setHidden(!result);
        self.result.setHidden(!result);
        self.result_label.setHidden(!result);
        self.format.setHidden(!design);
        self.format.setEnabled(!self.busy);
        self.style_subject.setHidden(!design || print);
        self.style_subject.setEnabled(!self.busy);
        self.style.setHidden(!design);
        self.style.setPlaceholderString(Some(&string(if print {
            "Print idea (optional)"
        } else {
            "Describe a style"
        })));
        self.style.setToolTip(Some(&string(if print {
            "For example, a two-colour retro club shirt."
        } else {
            "For example, a vintage travel poster."
        })));
        let subjects = self
            .details
            .as_ref()
            .and_then(|details| details["subjects"].as_u64())
            .unwrap_or(0);
        self.source_label
            .setStringValue(&string(if camera { "Live camera" } else { "Original" }));
        description(
            &self.source,
            if camera {
                "Live camera"
            } else if subjects > 1 {
                "Original photo. Click a subject to select it."
            } else {
                "Original photo"
            },
        );
        let result_title = if self.has_result && self.print_result {
            "Print proof"
        } else if self.has_result {
            "Portrait"
        } else {
            "Cutout"
        };
        self.result_label.setStringValue(&string(result_title));
        description(&self.result, result_title);
        let camera_title = if camera { "Take photo" } else { "Camera" };
        let camera_active = camera && self.camera_ready && !self.busy;
        self.camera_button
            .setEnabled(!self.busy && (self.camera.is_none() || self.camera_ready));
        crate::system_overview::apply_primary_neon_button(
            &self.camera_button,
            camera_title,
            crate::theme::CYAN,
            camera_active,
        );
        self.stop_camera.setHidden(!camera);
        self.stop_camera.setEnabled(!self.busy);
        self.open.setEnabled(!self.busy);
        let ready = self.ready_to_render();
        self.subject_button.setHidden(!design || subjects <= 1);
        self.subject_button.setEnabled(ready);
        if subjects > 1 {
            self.subject_button
                .setTitle(&string(&format!("{} / {subjects}", self.selected + 1)));
            description(
                &self.subject_button,
                &format!(
                    "Next subject. Current subject {} of {subjects}",
                    self.selected + 1
                ),
            );
        }
        let render_title = if self.can_cancel_render {
            "Cancel"
        } else if self.active_render.is_some() {
            "Generating…"
        } else if self.has_result && self.print_result == print {
            "Try again"
        } else {
            "Generate"
        };
        let render_active = !self.can_cancel_render && ready;
        self.render.setEnabled(ready || self.can_cancel_render);
        crate::system_overview::apply_primary_neon_button(
            &self.render,
            render_title,
            crate::theme::VIOLET,
            render_active,
        );
        self.render.setHidden(!design);
        self.save_menu.setHidden(camera || !original);
        self.save_menu.setEnabled(!self.busy && !camera && original);
        self.cutout.setEnabled(ready);
        self.cutout.setHidden(!design);
        self.original.setEnabled(!self.busy && !camera && original);
        self.original.setHidden(camera || !original);
        self.save.setTitle(&string(if self.print_result {
            "Print PNG…"
        } else {
            "Portrait PNG…"
        }));
        self.save
            .setEnabled(!self.busy && !camera && self.has_result);
        self.save.setHidden(camera || !self.has_result);
        self.place_previews();
        self.layout();
    }

    pub(crate) fn handles_action(tag: isize) -> bool {
        matches!(
            tag,
            CAMERA
                | STOP_CAMERA
                | OPEN
                | SUBJECT
                | RENDER
                | COMMIT_STYLE
                | SAVE
                | CUTOUT
                | ORIGINAL
                | FORMAT
        )
    }

    pub fn action(&mut self, tag: isize) {
        if tag == RENDER
            && self.can_cancel_render
            && let Some(render) = &self.active_render
        {
            render.cancel.store(true, Ordering::Relaxed);
            self.can_cancel_render = false;
            self.feedback("Cancelling the waiting render…");
            self.controls();
            return;
        }
        if self.busy || !Self::handles_action(tag) {
            return;
        }
        match tag {
            CAMERA => {
                if let Some(camera) = &self.camera {
                    self.camera_ready = false;
                    camera.capture();
                    self.feedback("Taking photo…");
                } else {
                    let id = NEXT_ID.fetch_add(1, Ordering::Relaxed);
                    match Camera::start(id, camera_event, false) {
                        Ok(camera) => {
                            self.camera = Some(camera);
                            self.feedback("Opening camera…");
                        }
                        Err(error) => self.feedback(&error),
                    }
                }
            }
            STOP_CAMERA => self.close_camera(),
            OPEN => self.choose(),
            SUBJECT if self.subject_button.isEnabled() && !self.subject_button.isHidden() => {
                self.selected += 1;
                self.prepare(None, None);
            }
            RENDER | COMMIT_STYLE => self.generate(),
            SAVE if self.has_result => {
                let name = if self.print_result {
                    "Lixity T-shirt print.png"
                } else {
                    "Fluxibri portrait.png"
                };
                self.export("result.png", name);
            }
            CUTOUT if self.details.is_some() => self.export("cutout.png", "Fluxibri cutout.png"),
            ORIGINAL if self.original.isEnabled() => {
                self.export("original.png", "Fluxibri photo.png")
            }
            _ => {}
        }
        self.controls();
    }

    fn choose(&mut self) {
        let Some(window) = self.view().window() else { return };
        self.close_camera();
        let panel = NSOpenPanel::openPanel(self.mtm);
        panel.setTitle(Some(&string("Open a photo")));
        panel.setCanChooseDirectories(false);
        panel.setAllowsMultipleSelection(false);
        let owner = panel.clone();
        let id = self.id;
        self.busy = true;
        panel.beginSheetModalForWindow_completionHandler(&window, &RcBlock::new(move |response: NSModalResponse| {
            let path = if response == NSModalResponseOK {
                owner
                    .URL()
                    .and_then(|url| url.path())
                    .map(|path| PathBuf::from(path.to_string()))
            } else {
                None
            };
            post(Incoming::Photo(id, PhotoEvent::Picked(path)));
        }));
    }

    fn export(&mut self, source: &'static str, filename: &str) {
        let Some(window) = self.view().window() else { return };
        let panel = NSSavePanel::savePanel(self.mtm);
        panel.setNameFieldStringValue(&string(filename));
        let owner = panel.clone();
        let workspace = Arc::clone(&self.workspace);
        let id = self.id;
        self.busy = true;
        panel.beginSheetModalForWindow_completionHandler(&window, &RcBlock::new(move |response: NSModalResponse| {
            if response == NSModalResponseOK
                && let Some(path) = owner.URL().and_then(|url| url.path())
            {
                let path = PathBuf::from(path.to_string());
                let workspace = Arc::clone(&workspace);
                std::thread::spawn(move || {
                    let result = autoreleasepool(|_| {
                        if source == "original.png" {
                            workspace.save_original(&path)
                        } else {
                            workspace.save(source, &path)
                        }
                    });
                    post(Incoming::Photo(id, PhotoEvent::Saved(Some(result))));
                });
            } else {
                post(Incoming::Photo(id, PhotoEvent::Saved(None)));
            }
        }));
    }

    fn select_at(&mut self, point: [f64; 2]) {
        if self.camera.is_none() && !self.busy && self.details.is_some() {
            self.prepare(None, Some(point));
            self.controls();
        }
    }

    fn prepare(&mut self, path: Option<PathBuf>, point: Option<[f64; 2]>) {
        self.camera = None;
        self.camera_ready = false;
        self.details = None;
        if path.is_some() {
            self.source.setImage(None);
        }
        self.result.setImage(None);
        self.has_result = false;
        self.render.setTitle(&string("Generate"));
        self.busy = true;
        self.feedback("Separating the subject…");
        let selected = self.selected;
        let workspace = Arc::clone(&self.workspace);
        let id = self.id;
        std::thread::spawn(move || {
            let result = (|| {
                if let Some(path) = path {
                    // A failed import must not redisplay a previous shot as its preview.
                    let _ = fs::remove_file(workspace.file("capture"));
                    workspace.import(&path)?;
                }
                workspace.prepare(selected, point)
            })();
            post(Incoming::Photo(id, PhotoEvent::Prepared(result)));
        });
    }

    fn generate(&mut self) {
        if !self.ready_to_render() {
            return;
        }
        let Some(details) = self.details.as_ref() else {
            return;
        };
        let style = self.style.stringValue().to_string();
        let mode = if self.format.selectedSegment() == PRINT_SEGMENT {
            RenderMode::Print
        } else {
            RenderMode::Portrait(self.style_subject.state() == NSControlStateValueOn)
        };
        if matches!(mode, RenderMode::Portrait(_)) && style.trim().is_empty() {
            self.feedback("Describe the style you want to use.");
            return;
        }
        let dimensions = render_dimensions(
            details["width"].as_u64().unwrap_or(0),
            details["height"].as_u64().unwrap_or(0),
        );
        let workspace = Arc::clone(&self.workspace);
        let socket = self.socket.clone();
        let id = self.id;
        let render = Arc::new(BoothRender::default());
        self.active_render = Some(Arc::clone(&render));
        self.busy = true;
        self.feedback("Requesting a local render…");
        std::thread::spawn(move || {
            let result = autoreleasepool(|_| {
                render_photo(
                    &workspace,
                    &socket,
                    &style,
                    dimensions,
                    mode,
                    |progress| post(Incoming::Photo(id, PhotoEvent::Progress(progress.clone()))),
                    || {
                        if render.closed.load(Ordering::Relaxed) {
                            RenderStop::Detach
                        } else if render.cancel.swap(false, Ordering::Relaxed) {
                            RenderStop::Cancel
                        } else {
                            RenderStop::Continue
                        }
                    },
                )
            });
            post(Incoming::Photo(id, PhotoEvent::Rendered(result)));
        });
    }

    pub fn receive(&mut self, id: u64, event: PhotoEvent) {
        let expected = match &event {
            PhotoEvent::Camera(..) => self.camera.as_ref().map(|camera| camera.id),
            _ => Some(self.id),
        };
        if expected != Some(id) {
            return;
        }
        match event {
            PhotoEvent::Camera(1, bytes) => {
                let data =
                    unsafe { NSData::dataWithBytes_length(bytes.as_ptr().cast(), bytes.len()) };
                let image = NSImage::initWithData(NSImage::alloc(), &data);
                self.source.setImage(image.as_deref());
                if !self.camera_ready {
                    self.camera_ready = image.is_some();
                    self.feedback("");
                    self.controls();
                }
                return;
            }
            PhotoEvent::Camera(2, bytes) => {
                self.camera = None;
                self.camera_ready = false;
                self.selected = 0;
                match fs::write(self.workspace.file("capture"), bytes) {
                    Ok(()) => self.prepare(None, None),
                    Err(error) => self.feedback(&error.to_string()),
                }
            }
            PhotoEvent::Camera(-3..=-1, bytes) => {
                self.camera = None;
                self.camera_ready = false;
                self.feedback(&String::from_utf8_lossy(&bytes));
            }
            PhotoEvent::Camera(_, _) => {}
            PhotoEvent::Picked(path) => {
                self.busy = false;
                if let Some(path) = path {
                    self.import(path);
                    return;
                }
            }
            PhotoEvent::Prepared(result) => {
                self.busy = false;
                self.source
                    .setImage(thumbnail(&self.workspace.file("capture")).as_deref());
                match result {
                    Ok(details) => {
                        self.result
                            .setImage(thumbnail(&self.workspace.file("cutout.png")).as_deref());
                        self.selected = details["selected"].as_u64().unwrap_or(0);
                        self.details = Some(details);
                        self.feedback("");
                    }
                    Err(error) => self.feedback(&error),
                }
            }
            PhotoEvent::Progress(progress) => {
                self.can_cancel_render = progress.can_cancel;
                self.feedback(&progress.message);
            }
            PhotoEvent::Rendered(result) => {
                self.busy = false;
                self.active_render = None;
                self.can_cancel_render = false;
                match result {
                    Ok(size) => {
                        self.has_result = true;
                        self.print_result = size["dpi"].is_number();
                        let proof = if self.print_result {
                            "print-preview.png"
                        } else {
                            "result.png"
                        };
                        self.result
                            .setImage(thumbnail(&self.workspace.file(proof)).as_deref());
                        let message = if self.print_result {
                            format!(
                                "{} · {} × {} px · 300 dpi",
                                size["slogan"].as_str().unwrap_or("Print ready"),
                                size["width"],
                                size["height"]
                            )
                        } else {
                            format!(
                                "{} × {} px · PNG ready to save",
                                size["width"], size["height"]
                            )
                        };
                        self.feedback(&message);
                    }
                    Err(error) => self.feedback(&error),
                }
            }
            PhotoEvent::Saved(saved) => {
                self.busy = false;
                match saved {
                    Some(Ok(())) => self.feedback("PNG saved."),
                    Some(Err(error)) => self.feedback(&error),
                    None => {}
                }
            }
        }
        self.controls();
    }
}

pub fn render_dimensions(width: u64, height: u64) -> (u64, u64) {
    let edge = width.max(height).max(1);
    let side = |length: u64| (length * RENDER_EDGE / edge / 16 * 16).max(256);
    (side(width), side(height))
}

fn queued_progress(part: &str, status: &Value) -> Result<RenderProgress> {
    let (mut message, can_cancel) = match status["state"].as_str() {
        Some("queued") => (
            status["position"].as_u64().map_or_else(
                || format!("The {part} is queued."),
                |position| format!("The {part} is queued · position {position}."),
            ),
            true,
        ),
        Some("waiting_for_power") => (format!("The {part} is waiting for power."), true),
        Some("waiting_for_worker") => (format!("The {part} is waiting for an image worker."), true),
        Some("rendering") => (
            format!("Rendering the {part} on the local image worker…"),
            false,
        ),
        _ => return Err("The session service returned an unknown image status.".into()),
    };
    if let Some(reason) = status["reason"]
        .as_str()
        .filter(|reason| !reason.is_empty())
    {
        message.push('\n');
        message.push_str(reason);
    }
    if let Some(at) = status["retry_at"].as_f64().and_then(retry_clock) {
        message.push_str(&format!("\nNext check at {at}."));
    }
    Ok(RenderProgress::new(message, can_cancel))
}

fn retry_clock(epoch: f64) -> Option<String> {
    let seconds = epoch as libc::time_t;
    let mut time = std::mem::MaybeUninit::<libc::tm>::uninit();
    // POSIX writes the caller-provided structure only on success.
    if unsafe { libc::localtime_r(&seconds, time.as_mut_ptr()) }.is_null() {
        return None;
    }
    let time = unsafe { time.assume_init() };
    Some(format!(
        "{:02}:{:02}:{:02}",
        time.tm_hour, time.tm_min, time.tm_sec
    ))
}

fn wait_for_image(
    mut call: impl FnMut(&str, Value, Duration) -> std::result::Result<Value, fluxibri_control::Error>,
    operation: &str,
    request: Value,
    mut progress: impl FnMut(&RenderProgress),
    stop: &impl Fn() -> RenderStop,
    mut pause: impl FnMut(),
) -> Result<Value> {
    use fluxibri_control::Error;
    const CANCELLED: &str = "The waiting render was cancelled.";
    const DETACHED: &str =
        "Stopped waiting for Photo Booth. A render already on the worker can finish.";
    let part = if operation == "edit" {
        "subject"
    } else {
        "backdrop"
    };
    if stop() != RenderStop::Continue {
        return Err("Photo Booth was closed before submitting the render.".into());
    }
    let params = json!({"operation": operation, "request": request});
    let mut status = match call("image.submit", params.clone(), IMAGE_CONTROL_TIMEOUT) {
        Ok(status) => status,
        Err(error) if error.is_method_missing() => {
            if stop() != RenderStop::Continue {
                return Err("Photo Booth was closed before submitting the render.".into());
            }
            progress(&RenderProgress::new(
                format!("Rendering the {part} on the local image worker…"),
                false,
            ));
            let result = call("image.render", params, IMAGE_LEGACY_TIMEOUT);
            if stop() == RenderStop::Detach {
                return Err(DETACHED.into());
            }
            return result.map_err(|error| {
                if error.is_method_missing() {
                    "Photo Booth needs the current Fluxibri session service. Run fluxibri service restart, then retry.".into()
                } else {
                    error.to_string()
                }
            });
        }
        Err(Error::Wire(error)) => {
            return Err(format!(
                "The session service could not confirm submission. The image request may already be queued. {error}"
            ));
        }
        Err(error) => return Err(error.to_string()),
    };
    let id = status["id"]
        .as_str()
        .ok_or("The session service returned no image request ID.")?
        .to_owned();
    let mut last = None;
    let mut disconnected = false;
    let mut report = |item: RenderProgress| {
        if last.as_ref() != Some(&item) {
            progress(&item);
            last = Some(item);
        }
    };
    loop {
        let stopping = stop();
        if stopping != RenderStop::Continue {
            let waiting = matches!(
                status["state"].as_str(),
                Some("queued" | "waiting_for_power" | "waiting_for_worker")
            );
            if waiting {
                match call("image.cancel", json!({"id": id}), IMAGE_CONTROL_TIMEOUT) {
                    Ok(cancelled) if cancelled["state"] == "cancelled" => {
                        return Err(CANCELLED.into());
                    }
                    Err(Error::Request { code, .. }) if code == "image_busy" => {
                        status["state"] = json!("rendering");
                        status["reason"] = Value::Null;
                        status["retry_at"] = Value::Null;
                    }
                    _ if stopping == RenderStop::Cancel => {
                        disconnected = true;
                        report(RenderProgress::new(
                            "Could not confirm cancellation. Checking the image request…",
                            false,
                        ));
                    }
                    _ => {}
                }
            }
            if stopping == RenderStop::Detach {
                return Err(DETACHED.into());
            }
        }
        let result = match status["state"].as_str() {
            Some("finished" | "failed") => true,
            Some("cancelled") => return Err(CANCELLED.into()),
            _ => {
                if !disconnected {
                    report(queued_progress(part, &status)?);
                }
                false
            }
        };
        if disconnected || !result {
            pause();
        }
        let method = if result {
            "image.result"
        } else {
            "image.status"
        };
        match call(method, json!({"id": id}), IMAGE_CONTROL_TIMEOUT) {
            Ok(response) if result => {
                return if stop() == RenderStop::Detach {
                    Err(DETACHED.into())
                } else {
                    Ok(response)
                };
            }
            Ok(next) => {
                disconnected = false;
                status = next;
            }
            Err(Error::Wire(_)) => {
                disconnected = true;
                report(RenderProgress::new(
                    format!("Reconnecting to the session service · image request {id}"),
                    false,
                ));
            }
            Err(error) => return Err(error.to_string()),
        }
    }
}

#[derive(Clone, Copy)]
pub enum RenderMode {
    Print,
    Portrait(bool),
}

fn photo_reference(path: &Path) -> Result<String> {
    let data = NSData::dataWithContentsOfFile(&string(&path.to_string_lossy()))
        .ok_or("The photo reference is unavailable.")?;
    Ok(data
        .base64EncodedStringWithOptions(NSDataBase64EncodingOptions::empty())
        .to_string())
}

pub fn render_photo(
    workspace: &Workspace,
    socket: &Path,
    style: &str,
    dimensions: (u64, u64),
    mode: RenderMode,
    mut progress: impl FnMut(&RenderProgress),
    stop: impl Fn() -> RenderStop,
) -> Result<Value> {
    let style = style.trim();
    if matches!(mode, RenderMode::Print) && style.chars().count() > 600 {
        return Err("Keep the optional print idea within 600 characters.".into());
    }
    if style.chars().count() > 1400 || (style.is_empty() && matches!(mode, RenderMode::Portrait(_)))
    {
        return Err("Describe the style in up to 1400 characters.".into());
    }
    let print = if matches!(mode, RenderMode::Print) {
        let scene = workspace.file("reference.jpg");
        progress(&RenderProgress::new(
            "Reading the photo and designing the print…",
            false,
        ));
        let brief = fluxibri_control::call(
            socket,
            "image.design",
            json!({"image": photo_reference(&scene)?, "style":style}),
            Some(Duration::from_secs(145)),
        )
        .map_err(|error| error.to_string())?;
        if stop() == RenderStop::Detach {
            return Err("Photo Booth closed before the artwork was requested.".into());
        }
        progress(&RenderProgress::new(
            format!(
                "Print idea · {}",
                brief["slogan"]
                    .as_str()
                    .ok_or("The print plan has no slogan.")?
            ),
            false,
        ));
        Some(brief)
    } else {
        None
    };
    let (width, height) = if print.is_some() {
        (RENDER_EDGE * 3 / 4, RENDER_EDGE)
    } else {
        dimensions
    };
    let mut render = |operation, prompt, reference| -> Result<()> {
        let mut request = json!({"prompt": prompt, "width": width, "height": height});
        if let Some(image) = reference {
            request["image"] = Value::String(image);
        }
        let response = wait_for_image(
            |method, params, timeout| fluxibri_control::call(socket, method, params, Some(timeout)),
            operation,
            request,
            &mut progress,
            &stop,
            || std::thread::sleep(IMAGE_POLL_INTERVAL),
        )?;
        if response["status"] != 200 {
            return Err(response["payload"]["error"]["message"]
                .as_str()
                .unwrap_or("The image worker is unavailable.")
                .into());
        }
        let encoded = response["payload"]["data"][0]["b64_json"]
            .as_str()
            .ok_or("The image worker returned no picture.")?;
        let data = NSData::initWithBase64EncodedString_options(
            NSData::alloc(),
            &string(encoded),
            NSDataBase64DecodingOptions::empty(),
        )
        .ok_or("The image worker returned an invalid picture.")?;
        if !data.writeToFile_atomically(
            &string(&workspace.file("render.png").to_string_lossy()),
            true,
        ) {
            return Err("The render could not be staged for export.".into());
        }
        Ok(())
    };
    if let Some(brief) = print {
        let art = brief["artwork_prompt"]
            .as_str()
            .ok_or("The print plan has no artwork prompt.")?;
        render(
            "edit",
            format!(
                "{art} One centered illustration on a flat uniform backdrop, motif fully inside the frame."
            ),
            Some(photo_reference(&workspace.file("reference.jpg"))?),
        )?;
        if stop() == RenderStop::Detach {
            return Err("Photo Booth closed before the print was composed.".into());
        }
        progress(&RenderProgress::new(
            "Separating the artwork and setting the type…",
            false,
        ));
        let artwork = workspace.file("print-artwork.png");
        process(
            json!({"operation":"cutout", "input":workspace.file("render.png"), "output":artwork}),
        )?;
        let logo = workspace.file("lixity-mark.png");
        fs::write(&logo, include_bytes!("../Assets/lixity-print-mark.png"))
            .map_err(|error| error.to_string())?;
        let mut result = process(json!({
            "operation":"shirt_print", "input":artwork, "output":workspace.file("result.png"),
            "preview":workspace.file("print-preview.png"),
            "logo":logo, "slogan":brief["slogan"], "layout":brief["layout"], "ink":brief["ink"],
        }))?;
        result["slogan"] = brief["slogan"].clone();
        return Ok(result);
    }
    let mut subject = workspace.file("cutout.png");
    if matches!(mode, RenderMode::Portrait(true)) {
        render(
            "edit",
            format!(
                "Restyle the subject in this image as {style}. Keep the same subject, pose and silhouette on a plain grey background."
            ),
            Some(photo_reference(&workspace.file("reference.jpg"))?),
        )?;
        subject = workspace.file("styled.png");
        process(
            json!({"operation": "cutout", "input": workspace.file("render.png"), "output": subject}),
        )?;
    }
    render(
        "generate",
        format!(
            "A full-frame backdrop for a portrait, in this style: {style}. Keep the center open for the subject. Background only, without people."
        ),
        None,
    )?;
    if stop() == RenderStop::Detach {
        return Err("Photo Booth closed before the PNG was composed.".into());
    }
    progress(&RenderProgress::new(
        "Composing the high-resolution PNG…",
        false,
    ));
    process(
        json!({"operation": "composite", "input": subject, "background": workspace.file("render.png"),
                   "output": workspace.file("result.png")}),
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::{cell::Cell, collections::VecDeque, io};

    fn request_error(code: &str) -> fluxibri_control::Error {
        fluxibri_control::Error::Request {
            code: code.into(),
            message: code.into(),
        }
    }

    fn deadline_error() -> fluxibri_control::Error {
        io::Error::from(io::ErrorKind::TimedOut).into()
    }

    #[test]
    fn render_size_preserves_orientation_and_aligns_to_sixteen() {
        assert_eq!(render_dimensions(1920, 1080), (1536, 864));
        assert_eq!(render_dimensions(1080, 1920), (864, 1536));
    }

    #[test]
    fn queued_render_reports_each_stage_and_retries_only_the_timed_out_result_read() {
        let result = json!({"status": 200, "payload": {"data": []}});
        let mut calls = VecDeque::from([
            (
                "image.submit",
                Ok(json!({"id": "i-test", "state": "queued", "position": 2})),
            ),
            (
                "image.status",
                Ok(
                    json!({"state": "waiting_for_power", "reason": "Solar surplus is low.", "retry_at": 1_798_000_000.25}),
                ),
            ),
            (
                "image.status",
                Ok(json!({"state": "waiting_for_worker", "reason": "The worker is occupied."})),
            ),
            ("image.status", Ok(json!({"state": "rendering"}))),
            ("image.status", Ok(json!({"state": "finished"}))),
            ("image.result", Err(deadline_error())),
            ("image.result", Ok(result.clone())),
        ]);
        let mut seen = Vec::new();
        let reply = wait_for_image(
            |method, params, timeout| {
                let (expected, response) = calls.pop_front().unwrap();
                assert_eq!(method, expected);
                assert_eq!(timeout, IMAGE_CONTROL_TIMEOUT);
                if method == "image.submit" {
                    assert_eq!(
                        params,
                        json!({"operation": "generate", "request": {"width": 1536}})
                    );
                } else {
                    assert_eq!(params, json!({"id": "i-test"}));
                }
                response
            },
            "generate",
            json!({"width": 1536}),
            |progress| seen.push(progress.clone()),
            &|| RenderStop::Continue,
            || {},
        )
        .unwrap();
        assert_eq!(reply, result);
        assert!(calls.is_empty());
        assert_eq!(seen.len(), 5);
        assert!(seen[0].can_cancel && seen[0].message.contains("position 2"));
        assert!(
            seen[1]
                .message
                .contains("Solar surplus is low.\nNext check at ")
        );
        assert!(seen[2].message.contains("The worker is occupied."));
        assert!(!seen[3].can_cancel && seen[3].message.contains("Rendering the backdrop"));
        assert!(
            seen[4]
                .message
                .contains("Reconnecting to the session service")
        );
    }

    #[test]
    fn a_missing_method_falls_back_but_an_unconfirmed_submission_never_replays() {
        for missing in [true, false] {
            let mut methods = Vec::new();
            let response = wait_for_image(
                |method, _params, timeout| {
                    methods.push(method.to_owned());
                    match method {
                        "image.submit" if missing => Err(request_error("method_not_found")),
                        "image.submit" => Err(deadline_error()),
                        "image.render" => {
                            assert_eq!(timeout, IMAGE_LEGACY_TIMEOUT);
                            Ok(json!({"status": 200}))
                        }
                        _ => panic!("unexpected image method {method}"),
                    }
                },
                "edit",
                json!({}),
                |_| {},
                &|| RenderStop::Continue,
                || {},
            );
            if missing {
                assert_eq!(methods, ["image.submit", "image.render"]);
                assert_eq!(response.unwrap()["status"], 200);
            } else {
                assert_eq!(methods, ["image.submit"]);
                assert!(response.unwrap_err().contains("may already be queued"));
            }
        }
    }

    #[test]
    fn cancellation_racing_admission_preserves_the_active_render() {
        let cancel = Cell::new(false);
        let pending = json!({"id": "i-test", "state": "queued"});
        let mut calls = VecDeque::from([
            ("image.submit", Ok(pending.clone())),
            ("image.status", Ok(pending)),
            ("image.cancel", Err(request_error("image_busy"))),
            ("image.status", Ok(json!({"state": "finished"}))),
            ("image.result", Ok(json!({"status": 200}))),
        ]);
        let reply = wait_for_image(
            |method, _, _| {
                let (expected, response) = calls.pop_front().unwrap();
                assert_eq!(method, expected);
                response
            },
            "edit",
            json!({}),
            |progress| cancel.set(progress.can_cancel),
            &|| {
                if cancel.replace(false) {
                    RenderStop::Cancel
                } else {
                    RenderStop::Continue
                }
            },
            || {},
        )
        .unwrap();
        assert_eq!(reply["status"], 200);
        assert!(calls.is_empty());
    }

    #[test]
    fn closing_a_queued_render_requests_cancellation_from_the_service() {
        let closed = Cell::new(false);
        let pending = json!({"id": "i-test", "state": "waiting_for_worker"});
        let mut calls = VecDeque::from([
            ("image.submit", Ok(pending.clone())),
            ("image.status", Ok(pending)),
            ("image.cancel", Ok(json!({"state": "cancelled"}))),
        ]);
        let error = wait_for_image(
            |method, _, _| {
                let (expected, response) = calls.pop_front().unwrap();
                assert_eq!(method, expected);
                response
            },
            "generate",
            json!({}),
            |_| closed.set(true),
            &|| {
                if closed.get() {
                    RenderStop::Detach
                } else {
                    RenderStop::Continue
                }
            },
            || {},
        )
        .unwrap_err();
        assert_eq!(error, "The waiting render was cancelled.");
        assert!(calls.is_empty());
    }
}
