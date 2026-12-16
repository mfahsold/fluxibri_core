use crate::photo::Camera;
use crate::session::Result;
use crate::views::string;
use objc2::MainThreadMarker;
use objc2::rc::autoreleasepool;
use objc2_app_kit::{
    NSAlert, NSAlertFirstButtonReturn, NSApplication, NSApplicationActivationOptions,
    NSApplicationActivationPolicy, NSWorkspace,
};
use std::io::{self, Read, Write};
use std::os::fd::AsRawFd;
use std::os::unix::fs::{FileTypeExt, MetadataExt};
use std::os::unix::net::UnixStream;
use std::path::Path;
use std::process::Command;
use std::sync::{Condvar, Mutex};
use std::time::{Duration, Instant};

const SOCKET_NAME: &str = "camera.sock";
const MAX_FRAME: usize = 2 + 64 * 36 * 4;
const MAX_CAPTURE: usize = 96 * 1024 * 1024;
const MAX_ERROR: usize = 4096;
const CAMERA_TIMEOUT: Duration = Duration::from_secs(90);
const SHUTTER_TIMEOUT: Duration = Duration::from_secs(20);
const WRITE_TIMEOUT: Duration = Duration::from_secs(5);
const TIMEOUT_MESSAGE: &str = "The camera did not return a picture before the capture timed out.";

#[derive(Debug, PartialEq, Eq)]
pub enum CaptureEvent {
    Frame(Vec<u8>),
    Captured(Vec<u8>),
    PermissionDenied(String),
    Failed(String),
    Cancelled,
}

fn valid_size(kind: u8, size: usize) -> bool {
    match kind {
        1 => (6..=MAX_FRAME).contains(&size),
        2 => (1..=MAX_CAPTURE).contains(&size),
        3 | 4 => (1..=MAX_ERROR).contains(&size),
        5 => size == 0,
        _ => false,
    }
}

fn frame_valid(frame: &[u8]) -> bool {
    let [width, height, ..] = frame else {
        return false;
    };
    (1..=64).contains(width)
        && (1..=36).contains(height)
        && frame.len() == 2 + usize::from(*width) * usize::from(*height) * 4
}

pub fn read_event(reader: &mut impl Read) -> io::Result<CaptureEvent> {
    let mut header = [0; 5];
    reader.read_exact(&mut header)?;
    let [kind, a, b, c, d] = header;
    let size = u32::from_be_bytes([a, b, c, d]) as usize;
    if !valid_size(kind, size) {
        return Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "Invalid camera packet.",
        ));
    }
    let mut payload = vec![0; size];
    reader.read_exact(&mut payload)?;
    match kind {
        1 if frame_valid(&payload) => Ok(CaptureEvent::Frame(payload)),
        2 => Ok(CaptureEvent::Captured(payload)),
        3 | 4 => {
            let message = std::str::from_utf8(&payload)
                .map_err(|error| io::Error::new(io::ErrorKind::InvalidData, error))?
                .chars()
                .map(|c| if c.is_control() { ' ' } else { c })
                .collect();
            Ok(if kind == 3 {
                CaptureEvent::PermissionDenied(message)
            } else {
                CaptureEvent::Failed(message)
            })
        }
        5 => Ok(CaptureEvent::Cancelled),
        _ => Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "Invalid camera frame.",
        )),
    }
}

fn write_event(writer: &mut impl Write, event: CaptureEvent) -> io::Result<()> {
    let (kind, payload): (u8, &[u8]) = match &event {
        CaptureEvent::Frame(data) => (1, data),
        CaptureEvent::Captured(data) => (2, data),
        CaptureEvent::PermissionDenied(message) => (3, message.as_bytes()),
        CaptureEvent::Failed(message) => (4, message.as_bytes()),
        CaptureEvent::Cancelled => (5, &[]),
    };
    if !valid_size(kind, payload.len()) {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "Invalid camera packet.",
        ));
    }
    let [a, b, c, d] = (payload.len() as u32).to_be_bytes();
    writer.write_all(&[kind, a, b, c, d])?;
    writer.write_all(payload)
}

fn private_socket(path: &Path) -> bool {
    let Some(parent) = path.parent() else {
        return false;
    };
    path.is_absolute()
        && path.file_name().is_some_and(|name| name == SOCKET_NAME)
        && parent
            .file_name()
            .and_then(|name| name.to_str())
            .is_some_and(|name| name.starts_with("fluxibri-photo."))
        && std::fs::symlink_metadata(parent).is_ok_and(|meta| {
            meta.is_dir()
                && meta.uid() == unsafe { libc::geteuid() }
                && meta.mode() & 0o777 == 0o700
        })
        && std::fs::symlink_metadata(path).is_ok_and(|meta| {
            meta.file_type().is_socket() && meta.uid() == unsafe { libc::geteuid() }
        })
}

pub fn check_peer(stream: &UnixStream) -> io::Result<()> {
    let (mut uid, mut gid) = (0, 0);
    if unsafe { libc::getpeereid(stream.as_raw_fd(), &mut uid, &mut gid) } != 0 {
        return Err(io::Error::last_os_error());
    }
    if uid != unsafe { libc::geteuid() } {
        return Err(io::Error::new(
            io::ErrorKind::PermissionDenied,
            "Camera peer belongs to another user.",
        ));
    }
    Ok(())
}

pub fn launch(path: &Path) -> Result<()> {
    if !private_socket(path) {
        return Err("The terminal camera socket is unavailable.".into());
    }
    let executable = std::env::current_exe().map_err(|error| error.to_string())?;
    let bundle = executable
        .ancestors()
        .nth(3)
        .filter(|path| path.extension().is_some_and(|extension| extension == "app"))
        .ok_or("Camera capture requires the Fluxibri macOS app.")?;
    // A shell-spawned binary inherits its host app's camera attribution.
    // Launch Services gives the one-shot helper Fluxibri's own app identity.
    let output = Command::new("/usr/bin/open")
        .args(["-g", "-n", "-a"])
        .arg(bundle)
        .args(["--args", "--photo-capture-helper"])
        .arg(path)
        .output()
        .map_err(|error| format!("Could not launch the Fluxibri camera helper: {error}"))?;
    if !output.status.success() {
        return Err("macOS could not open the Fluxibri camera helper.".into());
    }
    Ok(())
}

struct Feed {
    frame: Option<Vec<u8>>,
    result: Option<CaptureEvent>,
    live: bool,
    shutter: bool,
    taking: bool,
}

static FEED: Mutex<Feed> = Mutex::new(Feed {
    frame: None,
    result: None,
    live: false,
    shutter: false,
    taking: false,
});
static WAKE: Condvar = Condvar::new();

fn error_text(data: &[u8]) -> String {
    std::str::from_utf8(data)
        .ok()
        .filter(|text| !text.is_empty() && text.len() <= MAX_ERROR)
        .unwrap_or("The camera could not finish this request.")
        .to_owned()
}

unsafe extern "C" fn camera_event(_: u64, event: i32, pointer: *const u8, size: usize) {
    let limit = match event {
        1 => MAX_FRAME,
        2 => MAX_CAPTURE,
        -3..=-1 => MAX_ERROR,
        _ => return,
    };
    let mut feed = FEED.lock().unwrap();
    if size == 0 || size > limit || pointer.is_null() {
        feed.result = Some(CaptureEvent::Failed(
            "The camera returned an invalid packet.".into(),
        ));
    } else {
        // The native callback owns these bytes until it returns.
        let data = unsafe { std::slice::from_raw_parts(pointer, size) };
        match event {
            1 if !feed.taking && frame_valid(data) => feed.frame = Some(data.to_vec()),
            2 if feed.taking => feed.result = Some(CaptureEvent::Captured(data.to_vec())),
            -3 | -2 => feed.result = Some(CaptureEvent::PermissionDenied(error_text(data))),
            -1 => feed.result = Some(CaptureEvent::Failed(error_text(data))),
            _ => {}
        }
    }
    WAKE.notify_one();
}

fn confirmed(mtm: MainThreadMarker) -> bool {
    let workspace = NSWorkspace::sharedWorkspace();
    let previous = workspace.frontmostApplication();
    let app = NSApplication::sharedApplication(mtm);
    app.setActivationPolicy(NSApplicationActivationPolicy::Accessory);
    #[allow(deprecated)]
    app.activateIgnoringOtherApps(true);
    let alert = NSAlert::new(mtm);
    alert.setMessageText(&string("Open the camera for Terminal Photo Booth?"));
    alert.setInformativeText(&string(
        "The terminal will show a live preview. Press Enter there to take one photo.",
    ));
    let proceed = alert.addButtonWithTitle(&string("Continue"));
    proceed.setKeyEquivalent(&string(""));
    let cancel = alert.addButtonWithTitle(&string("Cancel"));
    cancel.setKeyEquivalent(&string("\u{1b}"));
    let allowed = alert.runModal() == NSAlertFirstButtonReturn;
    if let Some(previous) = previous {
        previous.activateWithOptions(NSApplicationActivationOptions::empty());
    }
    allowed
}

fn read_commands(mut stream: UnixStream) {
    loop {
        let mut command = [0];
        if stream.read_exact(&mut command).is_err() || command != [b'c'] {
            // This process exists only for this terminal connection. Exit even
            // if AppKit or the system permission alert is in a modal loop.
            std::process::exit(0);
        }
        let mut feed = FEED.lock().unwrap();
        if feed.live && !feed.taking {
            feed.shutter = true;
            WAKE.notify_one();
        }
    }
}

fn camera_session(stream: &mut UnixStream) -> io::Result<()> {
    let camera = match Camera::start(1, camera_event, true) {
        Ok(camera) => camera,
        Err(message) => {
            return write_event(stream, CaptureEvent::Failed(error_text(message.as_bytes())));
        }
    };
    let mut deadline = Instant::now() + CAMERA_TIMEOUT;
    loop {
        let delay = deadline.saturating_duration_since(Instant::now());
        let (mut feed, _) = WAKE
            .wait_timeout_while(FEED.lock().unwrap(), delay, |feed| {
                feed.frame.is_none() && feed.result.is_none() && !feed.shutter
            })
            .unwrap();
        if let Some(result) = feed.result.take() {
            drop(feed);
            return write_event(stream, result);
        }
        if feed.shutter {
            feed.shutter = false;
            feed.frame = None;
            feed.taking = true;
            drop(feed);
            deadline = Instant::now() + SHUTTER_TIMEOUT;
            camera.capture();
        } else if let Some(frame) = feed.frame.take() {
            feed.live = true;
            drop(feed);
            write_event(stream, CaptureEvent::Frame(frame))?;
        } else {
            return write_event(stream, CaptureEvent::Failed(TIMEOUT_MESSAGE.into()));
        }
        if Instant::now() >= deadline {
            return write_event(stream, CaptureEvent::Failed(TIMEOUT_MESSAGE.into()));
        }
    }
}

pub fn run(path: &Path) -> Result<()> {
    if !private_socket(path) {
        return Err("The terminal camera socket is unavailable.".into());
    }
    let mut stream = UnixStream::connect(path).map_err(|error| error.to_string())?;
    check_peer(&stream).map_err(|error| error.to_string())?;
    stream
        .set_write_timeout(Some(WRITE_TIMEOUT))
        .map_err(|error| error.to_string())?;
    let reader = stream.try_clone().map_err(|error| error.to_string())?;
    std::thread::Builder::new()
        .name("terminal-camera-commands".into())
        .spawn(move || read_commands(reader))
        .map_err(|error| error.to_string())?;
    let mtm =
        MainThreadMarker::new().ok_or("Camera confirmation requires the macOS main thread.")?;
    if !confirmed(mtm) {
        return write_event(&mut stream, CaptureEvent::Cancelled)
            .map_err(|error| error.to_string());
    }
    // Keep AppKit's main loop available to macOS while it presents camera
    // consent. A socket failure terminates the stream without a second packet.
    std::thread::Builder::new()
        .name("terminal-camera-session".into())
        .spawn(move || {
            let result = autoreleasepool(|_| camera_session(&mut stream));
            std::process::exit(i32::from(result.is_err()));
        })
        .map_err(|error| error.to_string())?;
    NSApplication::sharedApplication(mtm).run();
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::fs::PermissionsExt;

    #[test]
    fn camera_packets_round_trip() {
        let events = [
            CaptureEvent::Frame(vec![1, 1, 1, 2, 3, 255]),
            CaptureEvent::Captured(vec![1, 2, 3]),
            CaptureEvent::PermissionDenied("Camera access is denied.".into()),
            CaptureEvent::Failed("The camera is unavailable.".into()),
            CaptureEvent::Cancelled,
        ];
        for event in events {
            let mut wire = Vec::new();
            let expected = format!("{event:?}");
            write_event(&mut wire, event).unwrap();
            assert_eq!(
                format!("{:?}", read_event(&mut wire.as_slice()).unwrap()),
                expected
            );
        }
    }

    #[test]
    fn invalid_camera_packets_fail_before_allocating_or_rendering() {
        for packet in [
            vec![1, 255, 255, 255, 255],
            vec![2, 255, 255, 255, 255],
            vec![7, 0, 0, 0, 0],
            vec![1, 0, 0, 0, 6, 2, 2, 1, 2, 3, 255],
        ] {
            assert_eq!(
                read_event(&mut packet.as_slice()).unwrap_err().kind(),
                io::ErrorKind::InvalidData
            );
        }
    }

    #[test]
    fn same_user_can_connect_to_the_camera_protocol() {
        let (left, right) = UnixStream::pair().unwrap();
        check_peer(&left).unwrap();
        check_peer(&right).unwrap();
    }

    #[test]
    fn camera_launch_requires_a_private_workspace_socket() {
        let workspace = crate::photo::Workspace::new().unwrap();
        let path = workspace.file(SOCKET_NAME);
        let _listener = std::os::unix::net::UnixListener::bind(&path).unwrap();
        assert!(private_socket(&path));
        let other = crate::photo::Workspace::new().unwrap();
        let link = other.file(SOCKET_NAME);
        std::os::unix::fs::symlink(&path, &link).unwrap();
        assert!(!private_socket(&link));
        std::fs::set_permissions(
            path.parent().unwrap(),
            std::fs::Permissions::from_mode(0o755),
        )
        .unwrap();
        assert!(!private_socket(&path));
    }
}
