use crate::photo::{
    RenderMode, RenderStop, Workspace, process_bytes, render_dimensions, render_photo,
};
use crate::photo_capture::{CaptureEvent, check_peer, launch, read_event};
use crate::session::Result;
use objc2::rc::autoreleasepool;
use serde_json::{Value, json};
use std::ffi::OsString;
use std::fmt::Write as _;
use std::io::{self, IsTerminal, Read, Write};
use std::net::Shutdown;
use std::os::unix::net::{UnixListener, UnixStream};
use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::thread::JoinHandle;
use std::time::{Duration, Instant};

#[derive(Default)]
struct CameraFeed {
    frame: Option<Vec<u8>>,
    outcome: Option<CaptureEvent>,
}

static INTERRUPTED: AtomicBool = AtomicBool::new(false);

enum CaptureFailure {
    Permission(String),
    Other(String),
}

impl From<String> for CaptureFailure {
    fn from(message: String) -> Self {
        Self::Other(message)
    }
}

impl CaptureFailure {
    fn message(self) -> String {
        match self {
            Self::Permission(message) | Self::Other(message) => message,
        }
    }
}

struct RemoteCamera {
    socket: UnixStream,
    feed: Arc<Mutex<CameraFeed>>,
    stopped: Arc<AtomicBool>,
    reader: Option<JoinHandle<()>>,
}

struct CameraReader {
    socket: UnixStream,
    stopped: Arc<AtomicBool>,
}

impl Read for CameraReader {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        while !self.stopped.load(Ordering::Relaxed) {
            match self.socket.read(buf) {
                Err(error)
                    if matches!(
                        error.kind(),
                        io::ErrorKind::WouldBlock | io::ErrorKind::TimedOut
                    ) => {}
                result => return result,
            }
        }
        Ok(0)
    }
}

impl RemoteCamera {
    fn connect(socket: UnixStream) -> io::Result<Self> {
        socket.set_write_timeout(Some(Duration::from_secs(1)))?;
        // Darwin may leave a read on a cloned socket pending after shutdown.
        // Retry ordinary timeouts inside Read so partial packets stay intact.
        socket.set_read_timeout(Some(Duration::from_millis(100)))?;
        let stopped = Arc::new(AtomicBool::new(false));
        let mut connection = CameraReader {
            socket: socket.try_clone()?,
            stopped: Arc::clone(&stopped),
        };
        let feed = Arc::new(Mutex::new(CameraFeed::default()));
        let update = Arc::clone(&feed);
        let reader = std::thread::spawn(move || {
            loop {
                let event = read_event(&mut connection).unwrap_or_else(|_| {
                    CaptureEvent::Failed(
                        "The camera connection closed before a photo was ready.".into(),
                    )
                });
                let mut feed = update.lock().unwrap();
                match event {
                    CaptureEvent::Frame(frame) => feed.frame = Some(frame),
                    outcome => {
                        feed.outcome = Some(outcome);
                        return;
                    }
                }
            }
        });
        Ok(Self {
            socket,
            feed,
            stopped,
            reader: Some(reader),
        })
    }

    fn shutter(&mut self) -> io::Result<()> {
        self.socket.write_all(b"c")
    }
}

impl Drop for RemoteCamera {
    fn drop(&mut self) {
        self.stopped.store(true, Ordering::Relaxed);
        let _ = self.socket.shutdown(Shutdown::Both);
        if let Some(reader) = self.reader.take() {
            let _ = reader.join();
        }
    }
}

struct InterruptSignals {
    interrupt: libc::sighandler_t,
    terminate: libc::sighandler_t,
}

impl InterruptSignals {
    fn install() -> Self {
        extern "C" fn stop(_: i32) {
            INTERRUPTED.store(true, Ordering::Relaxed);
        }
        INTERRUPTED.store(false, Ordering::Relaxed);
        Self {
            interrupt: unsafe { libc::signal(libc::SIGINT, stop as *const () as _) },
            terminate: unsafe { libc::signal(libc::SIGTERM, stop as *const () as _) },
        }
    }
}

impl Drop for InterruptSignals {
    fn drop(&mut self) {
        unsafe {
            libc::signal(libc::SIGINT, self.interrupt);
            libc::signal(libc::SIGTERM, self.terminate);
        }
    }
}

struct CaptureScreen {
    terminal: libc::termios,
    _signals: InterruptSignals,
}

impl CaptureScreen {
    fn open() -> Result<Self> {
        if !interactive() || std::env::var("TERM").as_deref() == Ok("dumb") {
            return Err(
                "Camera capture needs an interactive terminal. Use --input for an existing photo."
                    .into(),
            );
        }
        let mut saved = std::mem::MaybeUninit::uninit();
        if unsafe { libc::tcgetattr(libc::STDIN_FILENO, saved.as_mut_ptr()) } != 0 {
            return Err(io::Error::last_os_error().to_string());
        }
        let terminal = unsafe { saved.assume_init() };
        let mut quiet = terminal;
        quiet.c_lflag &= !libc::ECHO;
        if unsafe { libc::tcsetattr(libc::STDIN_FILENO, libc::TCSANOW, &quiet) } != 0 {
            return Err(io::Error::last_os_error().to_string());
        }
        let screen = Self {
            terminal,
            _signals: InterruptSignals::install(),
        };
        print!("\x1b[?1049h");
        screen.draw(
            "Confirm the camera in Fluxibri on your Mac.\n[q + Enter] Cancel",
            None,
        )?;
        Ok(screen)
    }

    fn draw(&self, message: &str, frame: Option<&[u8]>) -> Result<()> {
        let image = frame.map(frame_text).transpose()?.unwrap_or_default();
        let mut output = io::stdout().lock();
        write!(output, "\x1b[H\x1b[JSay cheese!\n{message}\n\n{image}")
            .and_then(|_| output.flush())
            .map_err(|error| error.to_string())
    }
}

impl Drop for CaptureScreen {
    fn drop(&mut self) {
        unsafe {
            libc::tcsetattr(libc::STDIN_FILENO, libc::TCSANOW, &self.terminal);
        }
        let _ = write!(io::stdout(), "\x1b[0m\x1b[?1049l");
        let _ = io::stdout().flush();
    }
}

fn interactive() -> bool {
    io::stdin().is_terminal() && io::stdout().is_terminal()
}

fn input_ready() -> Result<bool> {
    let mut descriptor = libc::pollfd {
        fd: libc::STDIN_FILENO,
        events: libc::POLLIN,
        revents: 0,
    };
    let status = unsafe { libc::poll(&mut descriptor, 1, 75) };
    if status < 0 && !INTERRUPTED.load(Ordering::Relaxed) {
        return Err(io::Error::last_os_error().to_string());
    }
    Ok(status > 0)
}

fn wait_for_camera(listener: &UnixListener, deadline: Instant) -> Result<Option<UnixStream>> {
    loop {
        match listener.accept() {
            Ok((socket, _)) => {
                check_peer(&socket).map_err(|error| error.to_string())?;
                return Ok(Some(socket));
            }
            Err(error) if error.kind() == io::ErrorKind::WouldBlock => {}
            Err(error) => return Err(error.to_string()),
        }
        if INTERRUPTED.load(Ordering::Relaxed) {
            return Ok(None);
        }
        if Instant::now() >= deadline {
            return Err(
                "Fluxibri could not start the camera. You can open an existing photo.".into(),
            );
        }
        if input_ready()? && matches!(read_line("")?.as_deref(), None | Some("q")) {
            return Ok(None);
        }
    }
}

fn capture(workspace: &Workspace) -> std::result::Result<bool, CaptureFailure> {
    let screen = CaptureScreen::open()?;
    let exchange = Workspace::new()?;
    let path = exchange.file("camera.sock");
    let listener = UnixListener::bind(&path).map_err(|error| error.to_string())?;
    listener
        .set_nonblocking(true)
        .map_err(|error| error.to_string())?;
    launch(&path)?;
    let mut deadline = Instant::now() + Duration::from_secs(90);
    let Some(socket) = wait_for_camera(&listener, deadline)? else {
        return Ok(false);
    };
    let mut camera = RemoteCamera::connect(socket).map_err(|error| error.to_string())?;
    let mut ready = false;
    let mut taking = false;
    loop {
        if INTERRUPTED.load(Ordering::Relaxed) {
            return Ok(false);
        }
        let (frame, outcome) = {
            let mut feed = camera.feed.lock().unwrap();
            (feed.frame.take(), feed.outcome.take())
        };
        match outcome {
            Some(CaptureEvent::Captured(bytes)) => {
                std::fs::write(workspace.file("capture"), bytes)
                    .map_err(|error| error.to_string())?;
                return Ok(true);
            }
            Some(CaptureEvent::PermissionDenied(message)) => {
                return Err(CaptureFailure::Permission(message));
            }
            Some(CaptureEvent::Failed(message)) => return Err(CaptureFailure::Other(message)),
            Some(CaptureEvent::Cancelled) => return Ok(false),
            Some(CaptureEvent::Frame(_)) | None => {}
        }
        if let Some(frame) = frame.filter(|_| !taking) {
            ready = true;
            screen.draw("[Enter] Take photo   [q + Enter] Cancel", Some(&frame))?;
        }
        if Instant::now() >= deadline {
            return Err(CaptureFailure::Other(
                "The camera did not return a picture in time. You can open an existing photo."
                    .into(),
            ));
        }
        if input_ready()? {
            match read_line("")?.as_deref() {
                Some("") if ready && !taking => {
                    taking = true;
                    deadline = Instant::now() + Duration::from_secs(20);
                    screen.draw("Taking photo…", None)?;
                    camera.shutter().map_err(|error| error.to_string())?;
                }
                Some("q") | None => return Ok(false),
                _ => {}
            }
        }
    }
}

fn frame_text(frame: &[u8]) -> Result<String> {
    let mut size = std::mem::MaybeUninit::<libc::winsize>::zeroed();
    let tty = io::stdout().is_terminal() && std::env::var("TERM").as_deref() != Ok("dumb");
    let (columns, rows) = if tty
        && unsafe { libc::ioctl(libc::STDOUT_FILENO, libc::TIOCGWINSZ, size.as_mut_ptr()) } == 0
    {
        let size = unsafe { size.assume_init() };
        (
            usize::from(size.ws_col).saturating_sub(1).max(1),
            usize::from(size.ws_row).saturating_sub(5).max(1),
        )
    } else {
        (64, 18)
    };
    draw_pixels(
        frame,
        columns,
        rows,
        tty && std::env::var_os("NO_COLOR").is_none(),
    )
}

fn draw_pixels(frame: &[u8], columns: usize, rows: usize, color: bool) -> Result<String> {
    let Some((&width, rest)) = frame.split_first() else {
        return Err("Empty photo preview.".into());
    };
    let Some((&height, pixels)) = rest.split_first() else {
        return Err("Truncated photo preview.".into());
    };
    let (width, height) = (usize::from(width), usize::from(height));
    if width == 0 || height == 0 || pixels.len() != width * height * 4 {
        return Err("Invalid photo preview.".into());
    }
    let columns = columns.min(width).min(rows * 2 * width / height + 1);
    let lines = (height * columns).div_ceil(width * 2).min(rows);
    let pixel = |x: usize, y: usize| {
        let x = x * width / columns;
        let y = y * height / (lines * 2);
        let start = (y * width + x) * 4;
        &pixels[start..start + 3]
    };
    let mut text = String::new();
    for row in 0..lines {
        for column in 0..columns {
            let top = pixel(column, row * 2);
            let bottom = pixel(column, row * 2 + 1);
            if color {
                let _ = write!(
                    text,
                    "\x1b[38;2;{};{};{};48;2;{};{};{}m▀",
                    top[0], top[1], top[2], bottom[0], bottom[1], bottom[2]
                );
            } else {
                let luminance = |p: &[u8]| {
                    (usize::from(p[0]) * 3 + usize::from(p[1]) * 6 + usize::from(p[2])) / 10
                };
                let palette = b" .:-=+*#%@";
                let level = (luminance(top) + luminance(bottom)) * (palette.len() - 1) / 510;
                text.push(char::from(palette[level]));
            }
        }
        if color {
            text.push_str("\x1b[0m");
        }
        text.push('\n');
    }
    Ok(text)
}

fn preview(title: &str, path: &Path) -> Result<()> {
    let frame = process_bytes(json!({"operation": "preview", "input": path}))?;
    print!("\n{title}\n{}", frame_text(&frame)?);
    Ok(())
}

fn read_line(prompt: &str) -> Result<Option<String>> {
    print!("{prompt}");
    io::stdout().flush().map_err(|error| error.to_string())?;
    let mut value = String::new();
    let count = io::stdin()
        .read_line(&mut value)
        .map_err(|error| error.to_string())?;
    Ok((count > 0).then(|| value.trim().to_owned()))
}

fn user_path(value: &str) -> PathBuf {
    if let Some(relative) = value.strip_prefix("~/")
        && let Some(home) = std::env::var_os("HOME")
    {
        return PathBuf::from(home).join(relative);
    }
    PathBuf::from(value)
}

fn save(workspace: &Workspace, name: &str, path: &Path) -> Result<()> {
    workspace.save(name, path)?;
    println!("Saved {}", path.display());
    Ok(())
}

fn save_original(workspace: &Workspace, path: &Path) -> Result<()> {
    workspace.save_original(path)?;
    println!("Saved {}", path.display());
    Ok(())
}

fn render(
    workspace: &Workspace,
    socket: &Path,
    details: &Value,
    style: &str,
    mode: RenderMode,
) -> Result<()> {
    let width = details["width"].as_u64().unwrap_or(0);
    let height = details["height"].as_u64().unwrap_or(0);
    let result = {
        let _signals = InterruptSignals::install();
        render_photo(
            workspace,
            socket,
            style,
            render_dimensions(width, height),
            mode,
            |progress| println!("{}", progress.message),
            || {
                if INTERRUPTED.load(Ordering::Relaxed) {
                    RenderStop::Detach
                } else {
                    RenderStop::Continue
                }
            },
        )?
    };
    let title = match mode {
        RenderMode::Print => format!(
            "{} · T-shirt print · {} × {} px",
            result["slogan"].as_str().unwrap_or("Lixity"),
            result["width"],
            result["height"]
        ),
        RenderMode::Portrait(_) => {
            format!("Portrait · {} × {} px", result["width"], result["height"])
        }
    };
    let proof = match mode {
        RenderMode::Print => "print-preview.png",
        RenderMode::Portrait(_) => "result.png",
    };
    preview(&title, &workspace.file(proof))
}

fn show_subject(workspace: &Workspace, index: u64) -> Result<Value> {
    let details = workspace.prepare(index, None)?;
    let count = details["subjects"].as_u64().unwrap_or(0);
    if count > 0 {
        let number = details["selected"].as_u64().unwrap_or(0) + 1;
        preview(
            &format!("Cutout · subject {number} of {count}"),
            &workspace.file("cutout.png"),
        )?;
    }
    Ok(details)
}

fn optional_save(workspace: &Workspace, name: &str) -> Result<()> {
    if let Some(path) = read_line("Save PNG to (Enter skips): ")?.filter(|path| !path.is_empty()) {
        save(workspace, name, &user_path(&path))?;
    }
    Ok(())
}

fn camera_settings() -> Result<()> {
    let status = Command::new("/usr/bin/open")
        .arg("x-apple.systempreferences:com.apple.preference.security?Privacy_Camera")
        .status()
        .map_err(|error| error.to_string())?;
    if status.success() {
        Ok(())
    } else {
        Err("Open System Settings → Privacy & Security → Camera to review access.".into())
    }
}

fn booth(workspace: &Workspace, socket: &Path) -> Result<()> {
    if !interactive() {
        return Err(
            "Use an interactive terminal or run fluxibri photo --help for file options.".into(),
        );
    }
    println!("\nPhoto Booth · Say cheese. Sunglasses optional.");
    let mut permission_failed = false;
    loop {
        let prompt = if permission_failed {
            "[c] Retry camera   [s] Camera settings\n[Enter/o] Open photo   [q] Back: "
        } else {
            "[Enter] Open camera   [o] Open photo   [q] Back: "
        };
        let Some(choice) = read_line(prompt)? else {
            return Ok(());
        };
        let choice = match choice.as_str() {
            "" if permission_failed => "o",
            "" => "c",
            choice => choice,
        };
        match choice {
            "c" => match capture(workspace) {
                Ok(true) => permission_failed = false,
                Ok(false) => continue,
                Err(error) => {
                    if matches!(error, CaptureFailure::Permission(_)) {
                        permission_failed = true;
                    }
                    eprintln!("{}", error.message());
                    continue;
                }
            },
            "s" if permission_failed => {
                if let Err(error) = camera_settings() {
                    eprintln!("{error}");
                }
                continue;
            }
            "o" => {
                let Some(path) = read_line("Photo path: ")?.filter(|path| !path.is_empty()) else {
                    continue;
                };
                if let Err(error) = workspace.import(&user_path(&path)) {
                    eprintln!("{error}");
                    continue;
                }
            }
            "q" => return Ok(()),
            _ => continue,
        }
        if let Err(error) = preview("Original", &workspace.file("capture")) {
            eprintln!("{error}");
            continue;
        }
        let mut details = show_subject(workspace, 0)
            .inspect_err(|error| eprintln!("{error}"))
            .ok();
        loop {
            let prompt = if details.is_some() {
                "[Enter] T-shirt print   [p] Portrait   [n] Next subject   [c] Save cutout   [s] Save original   [r] Change photo   [q] Back: "
            } else {
                "[s] Save original   [r] Change photo   [q] Back: "
            };
            let result = match read_line(prompt)?.as_deref() {
                None | Some("q") => return Ok(()),
                Some("r") => break,
                Some("s") => {
                    if let Some(path) =
                        read_line("Save original PNG to: ")?.filter(|path| !path.is_empty())
                    {
                        save_original(workspace, &user_path(&path))
                    } else {
                        Ok(())
                    }
                }
                Some("c") if details.is_some() => optional_save(workspace, "cutout.png"),
                Some("n") if details.is_some() => {
                    let index = details
                        .as_ref()
                        .and_then(|d| d["selected"].as_u64())
                        .unwrap_or(0);
                    show_subject(workspace, index + 1).map(|selection| {
                        details = Some(selection);
                    })
                }
                Some("") if details.is_some() => {
                    let Some(style) = read_line("Optional print idea (Enter uses the photo): ")?
                    else {
                        return Ok(());
                    };
                    render(
                        workspace,
                        socket,
                        details.as_ref().unwrap(),
                        &style,
                        RenderMode::Print,
                    )
                    .and_then(|()| optional_save(workspace, "result.png"))
                }
                Some("p") if details.is_some() => {
                    let Some(style) = read_line("Style idea: ")?.filter(|style| !style.is_empty())
                    else {
                        continue;
                    };
                    let restyle =
                        read_line("Style the subject too? [y/N] ")?.as_deref() == Some("y");
                    render(
                        workspace,
                        socket,
                        details.as_ref().unwrap(),
                        &style,
                        RenderMode::Portrait(restyle),
                    )
                    .and_then(|()| optional_save(workspace, "result.png"))
                }
                _ => continue,
            };
            if let Err(error) = result {
                eprintln!("{error}");
            }
        }
    }
}

pub fn run(request: OsString) -> Result<()> {
    let request = request.to_str().ok_or("Invalid Photo Booth arguments.")?;
    let args: Value = serde_json::from_str(request).map_err(|error| error.to_string())?;
    let workspace = Workspace::new()?;
    let path = |key: &str| args[key].as_str().map(Path::new);
    let socket = path("socket").ok_or("The session socket path is missing.")?;
    if let Some(file) = path("preview") {
        workspace.import(file)?;
        return preview("Original", &workspace.file("capture"));
    }
    if let Some(file) = path("capture") {
        if capture(&workspace).map_err(CaptureFailure::message)? {
            preview("Original", &workspace.file("capture"))?;
            save_original(&workspace, file)?;
        }
        return Ok(());
    }
    if args["interactive"] == true {
        return booth(&workspace, socket);
    }
    if let Some(file) = path("input") {
        workspace.import(file)?;
    } else if !capture(&workspace).map_err(CaptureFailure::message)? {
        return Ok(());
    }
    preview("Original", &workspace.file("capture"))?;
    let index = args["subject"].as_u64().unwrap_or(1).saturating_sub(1);
    autoreleasepool(|_| -> Result<()> {
        let details = show_subject(&workspace, index)?;
        if details["subjects"]
            .as_u64()
            .is_some_and(|count| index >= count)
        {
            return Err(format!(
                "Choose a subject from 1 to {}.",
                details["subjects"]
            ));
        }
        if let Some(cutout) = path("cutout") {
            save(&workspace, "cutout.png", cutout)?;
        }
        if let Some(file) = path("output") {
            let mode = if args["shirt"] == true {
                RenderMode::Print
            } else {
                RenderMode::Portrait(args["style_subject"] == true)
            };
            render(
                &workspace,
                socket,
                &details,
                args["style"].as_str().unwrap_or(""),
                mode,
            )?;
            save(&workspace, "result.png", file)?;
        }
        Ok(())
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::mpsc;

    #[test]
    fn preview_pairs_rows_and_respects_the_terminal_budget() {
        let mut rgba = vec![2, 2];
        rgba.extend_from_slice(&[255, 255, 255, 255, 0, 0, 0, 255]);
        rgba.extend_from_slice(&[255, 255, 255, 255, 0, 0, 0, 255]);
        assert_eq!(draw_pixels(&rgba, 2, 1, false).unwrap(), "@ \n");
        assert_eq!(draw_pixels(&rgba, 1, 1, false).unwrap(), "@\n");
        assert!(draw_pixels(&rgba[..5], 2, 1, false).is_err());
    }

    #[test]
    fn terminal_sends_one_shutter_command_and_closes_during_a_partial_frame() {
        let (terminal, mut helper) = UnixStream::pair().unwrap();
        helper
            .set_read_timeout(Some(Duration::from_secs(1)))
            .unwrap();
        let mut camera = RemoteCamera::connect(terminal).unwrap();
        camera.shutter().unwrap();
        let mut command = [0];
        helper.read_exact(&mut command).unwrap();
        assert_eq!(&command, b"c");

        let frame = [1, 1, 255, 0, 0, 255];
        helper.write_all(&[1, 0, 0]).unwrap();
        std::thread::sleep(Duration::from_millis(250));
        assert!(camera.feed.lock().unwrap().outcome.is_none());
        helper.write_all(&[0, 6]).unwrap();
        helper.write_all(&frame).unwrap();
        let deadline = Instant::now() + Duration::from_secs(1);
        while camera.feed.lock().unwrap().frame.is_none() && Instant::now() < deadline {
            std::thread::sleep(Duration::from_millis(10));
        }
        assert_eq!(
            camera.feed.lock().unwrap().frame.as_deref(),
            Some(&frame[..])
        );

        helper.write_all(&[1, 0, 0, 0, 6, 1]).unwrap();
        std::thread::sleep(Duration::from_millis(150));
        let (done, cancelled) = mpsc::channel();
        let closing = std::thread::spawn(move || {
            drop(camera);
            let _ = done.send(());
        });
        cancelled.recv_timeout(Duration::from_secs(2)).unwrap();
        closing.join().unwrap();
        assert_eq!(helper.read(&mut command).unwrap(), 0);
    }
}
