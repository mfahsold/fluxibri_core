//! Native on-demand HTTP worker proxy: start a local model backend on first request.
//!
//! Drop-in Rust implementation of `workers/on_demand.py`. Keeps a ~1.5 MB
//! resident footprint while sleeping on every on-demand worker port across the
//! fleet, answers `/healthz` (and `/health` unless `--forward-health`) without
//! waking the backend, starts and reaps the backend process group under a lock,
//! supports `/_fluxibri/unload`, and streams HTTP/SSE responses without
//! buffering or logging private request paths/queries.

use serde_json::{json, Value};
use std::env;
use std::io::{self, Write};
use std::net::{Shutdown, SocketAddr, TcpListener, TcpStream, ToSocketAddrs};
use std::os::unix::io::AsRawFd;
use std::os::unix::process::CommandExt;
use std::process::{Child, Command, ExitCode, Stdio};
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::{Arc, Condvar, Mutex};
use std::thread;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

const DEFAULT_IDLE_SECONDS: f64 = 900.0;
const DEFAULT_START_TIMEOUT: f64 = 180.0;
const MAX_HEADER_BYTES: usize = 64 * 1024;
const MAX_UPSTREAM_HEADERS: usize = 256;
const MAX_BODY_BYTES: usize = 256 * 1024 * 1024;
const MAX_UNLOAD_BODY_BYTES: usize = 4 * 1024;
const MAX_INITIAL_BODY_ALLOC: usize = 64 * 1024;
const MAX_CONCURRENT_CONNS: usize = 64;

fn format_host_header(host: &str, port: u16) -> String {
    if host.contains(':') && !(host.starts_with('[') && host.ends_with(']')) {
        format!("[{host}]:{port}")
    } else {
        format!("{host}:{port}")
    }
}

static STOPPING: AtomicBool = AtomicBool::new(false);

extern "C" fn handle_signal(_sig: libc::c_int) {
    STOPPING.store(true, Ordering::SeqCst);
}

fn is_hop_header(lower: &str) -> bool {
    matches!(
        lower,
        "connection"
            | "keep-alive"
            | "proxy-authenticate"
            | "proxy-authorization"
            | "te"
            | "trailers"
            | "transfer-encoding"
            | "upgrade"
    )
}

fn format_utc_epoch(total_secs: u64) -> String {
    let days = (total_secs / 86_400) as i64 + 719_468;
    let rem = total_secs % 86_400;
    let hour = rem / 3_600;
    let min = (rem % 3_600) / 60;
    let sec = rem % 60;
    let era = if days >= 0 { days } else { days - 146_096 } / 146_097;
    let doe = (days - era * 146_097) as u64;
    let yoe = (doe - doe / 1_460 + doe / 36_524 - doe / 146_096) / 365;
    let mut year = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let day = doy - (153 * mp + 2) / 5 + 1;
    let month = if mp < 10 { mp + 3 } else { mp - 9 };
    if month <= 2 {
        year += 1;
    }
    format!("{year:04}-{month:02}-{day:02}T{hour:02}:{min:02}:{sec:02}Z")
}

fn utc_timestamp() -> String {
    let secs = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs())
        .unwrap_or(0);
    format_utc_epoch(secs)
}

fn write_log(message: &str, flush: bool) {
    let line = format!("{} on-demand {}\n", utc_timestamp(), message);
    let mut err = io::stderr().lock();
    let _ = err.write_all(line.as_bytes());
    if flush {
        let _ = err.flush();
    }
}

fn valid_correlation_token(value: &str) -> bool {
    !value.is_empty()
        && value.len() <= 64
        && value
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || matches!(b, b'.' | b'_' | b'-'))
}

fn correlation_id(headers: &[(String, String)]) -> Option<String> {
    for target in ["x-fluxibri-request", "x-request-id"] {
        let mut matches = headers
            .iter()
            .filter(|(name, _)| name.eq_ignore_ascii_case(target))
            .map(|(_, value)| value.as_str());
        if let Some(first) = matches.next() {
            if matches.next().is_none() && valid_correlation_token(first) {
                return Some(first.to_string());
            }
        }
    }
    None
}

fn format_request_log(method: &str, status: Option<u16>, headers: &[(String, String)]) -> String {
    let safe_method = if !method.is_empty()
        && method.len() <= 16
        && method.bytes().all(|b| b.is_ascii_uppercase())
    {
        method
    } else {
        "other"
    };
    let safe_status = match status {
        Some(code) if (100..=999).contains(&code) => code.to_string(),
        _ => "-".to_string(),
    };
    match correlation_id(headers) {
        Some(corr) => format!("request method={safe_method} status={safe_status} id={corr}"),
        None => format!("request method={safe_method} status={safe_status}"),
    }
}

#[derive(Clone, Debug, PartialEq, Eq)]
struct ReleasePeer {
    host: String,
    port: u16,
    path: String,
}

fn parse_release_url(raw: &str) -> Result<ReleasePeer, String> {
    let rest = raw
        .strip_prefix("http://")
        .ok_or_else(|| format!("--release-url requires http:// loopback URL: {raw}"))?;
    let (authority, path) = match rest.find('/') {
        Some(idx) => (&rest[..idx], &rest[idx..]),
        None => (rest, "/_fluxibri/unload"),
    };
    let (host, port_str) = if let Some(bracketed) = authority.strip_prefix('[') {
        let (h, rem) = bracketed
            .split_once(']')
            .ok_or_else(|| format!("invalid --release-url authority: {raw}"))?;
        let p = rem
            .strip_prefix(':')
            .ok_or_else(|| format!("--release-url requires explicit port: {raw}"))?;
        (h, p)
    } else {
        authority
            .rsplit_once(':')
            .ok_or_else(|| format!("--release-url requires explicit port: {raw}"))?
    };
    let lower = host.to_ascii_lowercase();
    if !matches!(lower.as_str(), "127.0.0.1" | "localhost" | "::1") {
        return Err(format!("--release-url must target loopback: {raw}"));
    }
    let port = port_str
        .parse::<u16>()
        .map_err(|_| format!("invalid --release-url port: {raw}"))?;
    if path.is_empty() || path.bytes().any(|b| b.is_ascii_control() || b == b' ') {
        return Err(format!("invalid --release-url path: {raw}"));
    }
    Ok(ReleasePeer {
        host: lower,
        port,
        path: path.to_string(),
    })
}

#[derive(Clone, Debug)]
struct Config {
    host: String,
    port: u16,
    backend_host: String,
    backend_port: u16,
    idle_seconds: f64,
    start_timeout: f64,
    ready_paths: Vec<String>,
    release_peers: Vec<ReleasePeer>,
    forward_health: bool,
    quiet: bool,
    command: Vec<String>,
}

fn parse_args<I, S>(iter: I) -> Result<Config, String>
where
    I: IntoIterator<Item = S>,
    S: Into<String>,
{
    let mut host = "127.0.0.1".to_string();
    let mut port: Option<u16> = None;
    let mut backend_host = "127.0.0.1".to_string();
    let mut backend_port: Option<u16> = None;
    let mut idle_seconds = DEFAULT_IDLE_SECONDS;
    let mut start_timeout = DEFAULT_START_TIMEOUT;
    let mut ready_paths: Vec<String> = Vec::new();
    let mut release_peers: Vec<ReleasePeer> = Vec::new();
    let mut forward_health = false;
    let mut quiet = false;
    let mut command: Vec<String> = Vec::new();

    let args: Vec<String> = iter.into_iter().map(Into::into).collect();
    let mut idx = 0;
    while idx < args.len() {
        let arg = &args[idx];
        if arg == "--" {
            command.extend_from_slice(&args[idx + 1..]);
            break;
        }
        match arg.as_str() {
            "--host" => {
                idx += 1;
                host = args
                    .get(idx)
                    .cloned()
                    .ok_or_else(|| "--host requires a value".to_string())?;
            }
            "--port" => {
                idx += 1;
                let raw = args
                    .get(idx)
                    .ok_or_else(|| "--port requires an integer".to_string())?;
                port = Some(
                    raw.parse::<u16>()
                        .map_err(|_| format!("invalid --port: {raw}"))?,
                );
            }
            "--backend-host" => {
                idx += 1;
                backend_host = args
                    .get(idx)
                    .cloned()
                    .ok_or_else(|| "--backend-host requires a value".to_string())?;
            }
            "--backend-port" => {
                idx += 1;
                let raw = args
                    .get(idx)
                    .ok_or_else(|| "--backend-port requires an integer".to_string())?;
                backend_port = Some(
                    raw.parse::<u16>()
                        .map_err(|_| format!("invalid --backend-port: {raw}"))?,
                );
            }
            "--idle-seconds" => {
                idx += 1;
                let raw = args
                    .get(idx)
                    .ok_or_else(|| "--idle-seconds requires a number".to_string())?;
                idle_seconds = raw
                    .parse::<f64>()
                    .ok()
                    .filter(|v| v.is_finite() && *v > 0.0)
                    .ok_or_else(|| format!("invalid --idle-seconds: {raw}"))?;
            }
            "--start-timeout" => {
                idx += 1;
                let raw = args
                    .get(idx)
                    .ok_or_else(|| "--start-timeout requires a number".to_string())?;
                start_timeout = raw
                    .parse::<f64>()
                    .ok()
                    .filter(|v| v.is_finite() && *v > 0.0)
                    .ok_or_else(|| format!("invalid --start-timeout: {raw}"))?;
            }
            "--ready-path" => {
                idx += 1;
                let path = args
                    .get(idx)
                    .cloned()
                    .ok_or_else(|| "--ready-path requires a value".to_string())?;
                ready_paths.push(path);
            }
            "--release-url" => {
                idx += 1;
                let url = args
                    .get(idx)
                    .ok_or_else(|| "--release-url requires a URL".to_string())?;
                release_peers.push(parse_release_url(url)?);
            }
            "--forward-health" => forward_health = true,
            "--quiet" => quiet = true,
            other if other.starts_with('-') => {
                return Err(format!("unrecognized argument: {other}"));
            }
            _ => {
                command.extend_from_slice(&args[idx..]);
                break;
            }
        }
        idx += 1;
    }

    let port = port.ok_or_else(|| "--port is required".to_string())?;
    let backend_port = backend_port.ok_or_else(|| "--backend-port is required".to_string())?;
    if command.first().map(String::as_str) == Some("--") {
        command.remove(0);
    }
    if command.is_empty() {
        return Err("provide the backend command after --".to_string());
    }
    if ready_paths.is_empty() {
        ready_paths = vec![
            "/health".to_string(),
            "/healthz".to_string(),
            "/v1/models".to_string(),
        ];
    }
    Ok(Config {
        host,
        port,
        backend_host,
        backend_port,
        idle_seconds,
        start_timeout,
        ready_paths,
        release_peers,
        forward_health,
        quiet,
        command,
    })
}

struct BackendState {
    process: Option<Child>,
    active: usize,
    last_activity: Instant,
    closed: bool,
}

struct Backend {
    command: Vec<String>,
    host: String,
    port: u16,
    idle_seconds: f64,
    start_timeout: f64,
    ready_paths: Vec<String>,
    release_peers: Vec<ReleasePeer>,
    quiet: bool,
    state: Mutex<BackendState>,
    start_lock: Mutex<()>,
    stop_cv: Condvar,
}

impl Backend {
    fn new(config: &Config) -> Self {
        Backend {
            command: config.command.clone(),
            host: config.backend_host.clone(),
            port: config.backend_port,
            idle_seconds: config.idle_seconds,
            start_timeout: config.start_timeout,
            ready_paths: config.ready_paths.clone(),
            release_peers: config.release_peers.clone(),
            quiet: config.quiet,
            state: Mutex::new(BackendState {
                process: None,
                active: 0,
                last_activity: Instant::now(),
                closed: false,
            }),
            start_lock: Mutex::new(()),
            stop_cv: Condvar::new(),
        }
    }

    fn release_idle_peers(&self) {
        for peer in &self.release_peers {
            let Some(addr) = (peer.host.as_str(), peer.port)
                .to_socket_addrs()
                .ok()
                .and_then(|mut it| it.next())
            else {
                continue;
            };
            let Ok(mut stream) = TcpStream::connect_timeout(&addr, Duration::from_millis(500))
            else {
                continue;
            };
            let _ = stream.set_read_timeout(Some(Duration::from_secs(5)));
            let _ = stream.set_write_timeout(Some(Duration::from_secs(1)));
            let host_hdr = format_host_header(&peer.host, peer.port);
            let req = format!(
                "POST {} HTTP/1.1\r\nHost: {host_hdr}\r\nContent-Length: 0\r\nConnection: close\r\n\r\n",
                peer.path
            );
            if stream.write_all(req.as_bytes()).is_err() {
                continue;
            }
            let mut reader = ConnReader::new(stream);
            if let Ok(Some(line)) = reader.read_line(4096) {
                if let Some(code) = parse_status_code(&line) {
                    if !self.quiet && code != 409 {
                        write_log(
                            &format!("release_peer port={} status={code}", peer.port),
                            false,
                        );
                    }
                }
            }
        }
    }

    fn process_alive(child: &mut Child) -> bool {
        matches!(child.try_wait(), Ok(None))
    }

    fn status_fields(&self) -> (bool, usize, f64, f64) {
        let mut state = self.state.lock().unwrap();
        let running = state
            .process
            .as_mut()
            .map(Self::process_alive)
            .unwrap_or(false);
        if !running {
            state.process = None;
        }
        let age = (state.last_activity.elapsed().as_secs_f64() * 10.0).round() / 10.0;
        (running, state.active, self.idle_seconds, age)
    }

    fn status_json(&self, status_label: &str) -> Value {
        let (running, active, idle, age) = self.status_fields();
        json!({
            "status": status_label,
            "on_demand": true,
            "backend_running": running,
            "active_requests": active,
            "idle_seconds": idle,
            "last_activity_age_s": age,
        })
    }

    fn resolve_backend(&self) -> Option<SocketAddr> {
        (self.host.as_str(), self.port)
            .to_socket_addrs()
            .ok()?
            .next()
    }

    fn probe_ready(&self) -> bool {
        let Some(addr) = self.resolve_backend() else {
            return false;
        };
        let timeout = Duration::from_secs(1);
        for path in &self.ready_paths {
            let Ok(mut stream) = TcpStream::connect_timeout(&addr, timeout) else {
                continue;
            };
            let _ = stream.set_read_timeout(Some(timeout));
            let _ = stream.set_write_timeout(Some(timeout));
            let host_hdr = format_host_header(&self.host, self.port);
            let req = format!(
                "GET {path} HTTP/1.1\r\nHost: {host_hdr}\r\nConnection: close\r\n\r\n"
            );
            if stream.write_all(req.as_bytes()).is_err() {
                continue;
            }
            let mut reader = ConnReader::new(stream);
            if let Ok(Some(line)) = reader.read_line(4096) {
                if let Some(code) = parse_status_code(&line) {
                    if (200..300).contains(&code) {
                        return true;
                    }
                }
            }
        }
        false
    }

    fn spawn_and_wait(&self) -> Result<(), String> {
        {
            let mut state = self.state.lock().unwrap();
            if let Some(child) = state.process.as_mut() {
                if Self::process_alive(child) {
                    return Ok(());
                }
            }
            state.process = None;
        }
        self.release_idle_peers();
        {
            let mut state = self.state.lock().unwrap();
            let mut cmd = Command::new(&self.command[0]);
            cmd.args(&self.command[1..]).stdin(Stdio::null());
            unsafe {
                cmd.pre_exec(|| {
                    if libc::setsid() == -1 {
                        return Err(io::Error::last_os_error());
                    }
                    Ok(())
                });
            }
            let child = cmd
                .spawn()
                .map_err(|err| format!("failed to spawn {}: {err}", self.command[0]))?;
            state.process = Some(child);
        }

        let deadline = Instant::now() + Duration::from_secs_f64(self.start_timeout);
        while Instant::now() < deadline {
            if STOPPING.load(Ordering::Relaxed) {
                self.stop_process(false);
                return Err("proxy is shutting down".to_string());
            }
            {
                let mut state = self.state.lock().unwrap();
                if let Some(child) = state.process.as_mut() {
                    if let Ok(Some(status)) = child.try_wait() {
                        state.process = None;
                        let code = status
                            .code()
                            .map(|c| c.to_string())
                            .unwrap_or_else(|| "signal".to_string());
                        return Err(format!("backend exited with status {code}"));
                    }
                }
            }
            if self.probe_ready() {
                return Ok(());
            }
            thread::sleep(Duration::from_millis(200));
        }
        self.stop_process(false);
        Err(format!(
            "backend did not become ready within {:.0} s",
            self.start_timeout
        ))
    }

    fn acquire(self: &Arc<Self>) -> Result<AcquireGuard, String> {
        {
            let mut state = self.state.lock().unwrap();
            state.active += 1;
            state.last_activity = Instant::now();
        }
        let guard = AcquireGuard {
            backend: Arc::clone(self),
        };
        let _start_guard = self.start_lock.lock().unwrap();
        self.spawn_and_wait()?;
        Ok(guard)
    }

    fn release(&self) {
        let mut state = self.state.lock().unwrap();
        state.active = state.active.saturating_sub(1);
        state.last_activity = Instant::now();
    }

    fn unload_if_idle(&self) -> bool {
        let _start_guard = self.start_lock.lock().unwrap();
        {
            let state = self.state.lock().unwrap();
            if state.active > 0 {
                return false;
            }
        }
        self.stop_process(false);
        true
    }

    fn stop_process(&self, only_if_idle: bool) {
        let mut child = {
            let mut state = self.state.lock().unwrap();
            if only_if_idle
                && (state.active > 0
                    || state.last_activity.elapsed().as_secs_f64() < self.idle_seconds)
            {
                return;
            }
            match state.process.take() {
                Some(child) => child,
                None => return,
            }
        };
        if !Self::process_alive(&mut child) {
            let _ = child.wait();
            return;
        }
        let pid = child.id() as libc::pid_t;
        unsafe {
            if libc::killpg(pid, libc::SIGTERM) != 0 {
                let _ = libc::kill(pid, libc::SIGTERM);
            }
        }
        if !wait_child(&mut child, Duration::from_secs(10)) {
            unsafe {
                if libc::killpg(pid, libc::SIGKILL) != 0 {
                    let _ = libc::kill(pid, libc::SIGKILL);
                }
            }
            let _ = wait_child(&mut child, Duration::from_secs(5));
        }
    }

    fn idle_loop(&self) {
        let interval = Duration::from_secs_f64((self.idle_seconds / 2.0).clamp(0.2, 5.0));
        loop {
            let idle = {
                let guard = self.state.lock().unwrap();
                if guard.closed || STOPPING.load(Ordering::Relaxed) {
                    return;
                }
                let (guard, _) = self.stop_cv.wait_timeout(guard, interval).unwrap();
                if guard.closed || STOPPING.load(Ordering::Relaxed) {
                    return;
                }
                guard.active == 0 && guard.last_activity.elapsed().as_secs_f64() >= self.idle_seconds
            };
            if idle {
                let _start_guard = self.start_lock.lock().unwrap();
                self.stop_process(true);
            }
        }
    }

    fn close(&self) {
        {
            let mut state = self.state.lock().unwrap();
            state.closed = true;
        }
        self.stop_cv.notify_all();
        let _start_guard = self.start_lock.lock().unwrap();
        self.stop_process(false);
    }
}

struct AcquireGuard {
    backend: Arc<Backend>,
}

impl Drop for AcquireGuard {
    fn drop(&mut self) {
        self.backend.release();
    }
}

fn wait_child(child: &mut Child, timeout: Duration) -> bool {
    let deadline = Instant::now() + timeout;
    loop {
        if let Ok(Some(_)) = child.try_wait() {
            return true;
        }
        if Instant::now() >= deadline {
            return false;
        }
        thread::sleep(Duration::from_millis(40));
    }
}

fn parse_status_code(line: &str) -> Option<u16> {
    let trimmed = line.trim_end_matches(&['\r', '\n'][..]);
    let mut parts = trimmed.splitn(3, ' ');
    let version = parts.next()?;
    if !version.starts_with("HTTP/1.") {
        return None;
    }
    parts.next()?.parse::<u16>().ok()
}

struct ConnReader {
    stream: TcpStream,
    buf: Vec<u8>,
    pos: usize,
}

impl ConnReader {
    fn new(stream: TcpStream) -> Self {
        ConnReader {
            stream,
            buf: Vec::with_capacity(8192),
            pos: 0,
        }
    }

    fn fill(&mut self) -> io::Result<usize> {
        if self.pos >= self.buf.len() {
            self.buf.clear();
            self.pos = 0;
        } else if self.pos > 4096 {
            self.buf.drain(..self.pos);
            self.pos = 0;
        }
        let mut chunk = [0u8; 8192];
        let n = io::Read::read(&mut self.stream, &mut chunk)?;
        if n > 0 {
            self.buf.extend_from_slice(&chunk[..n]);
        }
        Ok(n)
    }

    fn read_line(&mut self, max_len: usize) -> io::Result<Option<String>> {
        let mut out = Vec::new();
        loop {
            if self.pos < self.buf.len() {
                let slice = &self.buf[self.pos..];
                if let Some(rel) = slice.iter().position(|&b| b == b'\n') {
                    let take = rel + 1;
                    if out.len() + take > max_len {
                        return Err(io::Error::new(
                            io::ErrorKind::InvalidData,
                            "HTTP line too long",
                        ));
                    }
                    out.extend_from_slice(&slice[..take]);
                    self.pos += take;
                    return Ok(Some(String::from_utf8_lossy(&out).into_owned()));
                }
                if out.len() + slice.len() > max_len {
                    return Err(io::Error::new(
                        io::ErrorKind::InvalidData,
                        "HTTP line too long",
                    ));
                }
                out.extend_from_slice(slice);
                self.pos = self.buf.len();
            }
            let n = self.fill()?;
            if n == 0 {
                if out.is_empty() {
                    return Ok(None);
                }
                return Ok(Some(String::from_utf8_lossy(&out).into_owned()));
            }
        }
    }

    fn read_exact_bytes(&mut self, mut len: usize) -> io::Result<Vec<u8>> {
        let mut out = Vec::with_capacity(len.min(MAX_INITIAL_BODY_ALLOC));
        while len > 0 {
            if self.pos < self.buf.len() {
                let avail = (self.buf.len() - self.pos).min(len);
                out.extend_from_slice(&self.buf[self.pos..self.pos + avail]);
                self.pos += avail;
                len -= avail;
                if len == 0 {
                    break;
                }
            }
            let n = self.fill()?;
            if n == 0 {
                return Err(io::Error::new(
                    io::ErrorKind::UnexpectedEof,
                    "IncompleteRead",
                ));
            }
        }
        Ok(out)
    }

    fn read_some(&mut self, out: &mut [u8]) -> io::Result<usize> {
        if self.pos < self.buf.len() {
            let avail = (self.buf.len() - self.pos).min(out.len());
            out[..avail].copy_from_slice(&self.buf[self.pos..self.pos + avail]);
            self.pos += avail;
            return Ok(avail);
        }
        io::Read::read(&mut self.stream, out)
    }
}

fn reason_phrase(status: u16) -> &'static str {
    match status {
        200 => "OK",
        201 => "Created",
        204 => "No Content",
        400 => "Bad Request",
        404 => "Not Found",
        405 => "Method Not Allowed",
        409 => "Conflict",
        429 => "Too Many Requests",
        500 => "Internal Server Error",
        501 => "Not Implemented",
        502 => "Bad Gateway",
        503 => "Service Unavailable",
        504 => "Gateway Timeout",
        505 => "HTTP Version Not Supported",
        _ => "OK",
    }
}

fn send_json_reply(
    stream: &mut TcpStream,
    method: &str,
    status: u16,
    payload: &Value,
    close_conn: bool,
) -> io::Result<()> {
    let body = serde_json::to_vec(payload).unwrap_or_else(|_| b"{}".to_vec());
    let conn_hdr = if close_conn {
        "Connection: close\r\n"
    } else {
        ""
    };
    let head = format!(
        "HTTP/1.1 {} {}\r\nContent-Type: application/json\r\nContent-Length: {}\r\n{}\r\n",
        status,
        reason_phrase(status),
        body.len(),
        conn_hdr
    );
    stream.write_all(head.as_bytes())?;
    if method != "HEAD" {
        stream.write_all(&body)?;
    }
    stream.flush()
}

fn send_protocol_error(stream: &mut TcpStream, status: u16, quiet: bool) {
    if !quiet {
        write_log(&format!("protocol_error status={status}"), false);
    }
    let reply = format!(
        "HTTP/1.1 {} {}\r\nContent-Length: 0\r\nConnection: close\r\n\r\n",
        status,
        reason_phrase(status)
    );
    let _ = stream.write_all(reply.as_bytes());
    let _ = stream.flush();
}

fn read_request_body(
    reader: &mut ConnReader,
    headers: &[(String, String)],
    max_bytes: usize,
) -> Result<Option<Vec<u8>>, String> {
    if headers
        .iter()
        .any(|(name, _)| name.eq_ignore_ascii_case("transfer-encoding"))
    {
        return Err("send one Content-Length without Transfer-Encoding".to_string());
    }
    let lengths: Vec<&str> = headers
        .iter()
        .filter(|(name, _)| name.eq_ignore_ascii_case("content-length"))
        .map(|(_, val)| val.trim())
        .collect();
    if lengths.len() > 1 {
        return Err("send one Content-Length without Transfer-Encoding".to_string());
    }
    let Some(raw_len) = lengths.first() else {
        return Ok(None);
    };
    let parsed = raw_len
        .parse::<i64>()
        .map_err(|_| "invalid Content-Length".to_string())?;
    if parsed < 0 || (parsed as usize) > max_bytes {
        return Err("invalid Content-Length".to_string());
    }
    let len = parsed as usize;
    if len == 0 {
        return Ok(None);
    }
    reader
        .read_exact_bytes(len)
        .map(Some)
        .map_err(|_| "incomplete request body".to_string())
}

#[derive(Debug)]
enum StreamFault {
    IncompleteRead,
    Io(&'static str),
}

impl StreamFault {
    fn error_name(&self) -> &'static str {
        match self {
            StreamFault::IncompleteRead => "IncompleteRead",
            StreamFault::Io(name) => name,
        }
    }
}

fn forward_chunked_stream(
    upstream: &mut ConnReader,
    downstream: &mut TcpStream,
) -> Result<(), StreamFault> {
    let mut buf = [0u8; 8192];
    loop {
        let Some(size_line) = upstream
            .read_line(1024)
            .map_err(|_| StreamFault::Io("OSError"))?
        else {
            return Err(StreamFault::IncompleteRead);
        };
        let hex = size_line
            .trim_end_matches(&['\r', '\n'][..])
            .split(';')
            .next()
            .unwrap_or("")
            .trim();
        let chunk_size =
            usize::from_str_radix(hex, 16).map_err(|_| StreamFault::IncompleteRead)?;
        if chunk_size == 0 {
            // Drain optional trailers up to blank line.
            loop {
                match upstream.read_line(4096) {
                    Ok(Some(line)) if line == "\r\n" || line == "\n" => break,
                    Ok(Some(_)) => continue,
                    Ok(None) => return Err(StreamFault::IncompleteRead),
                    Err(_) => return Err(StreamFault::Io("OSError")),
                }
            }
            return Ok(());
        }
        let mut remaining = chunk_size;
        while remaining > 0 {
            let cap = remaining.min(buf.len());
            let n = upstream
                .read_some(&mut buf[..cap])
                .map_err(|_| StreamFault::Io("OSError"))?;
            if n == 0 {
                return Err(StreamFault::IncompleteRead);
            }
            downstream
                .write_all(&buf[..n])
                .and_then(|_| downstream.flush())
                .map_err(|_| StreamFault::Io("BrokenPipeError"))?;
            remaining -= n;
        }
        let crlf = upstream
            .read_exact_bytes(2)
            .map_err(|_| StreamFault::IncompleteRead)?;
        if crlf != b"\r\n" {
            return Err(StreamFault::IncompleteRead);
        }
    }
}

fn handle_client(stream: TcpStream, backend: Arc<Backend>, config: Arc<Config>) {
    let _ = stream.set_nodelay(true);
    let _ = stream.set_read_timeout(Some(Duration::from_secs(60)));
    let _ = stream.set_write_timeout(Some(Duration::from_secs(1800)));
    let mut write_stream = match stream.try_clone() {
        Ok(cloned) => cloned,
        Err(_) => return,
    };
    let mut reader = ConnReader::new(stream);

    loop {
        if STOPPING.load(Ordering::Relaxed) {
            break;
        }
        let first_line = match reader.read_line(8192) {
            Ok(Some(line)) => line,
            Ok(None) | Err(_) => break,
        };
        let trimmed = first_line.trim_end_matches(&['\r', '\n'][..]);
        if trimmed.is_empty() {
            continue;
        }
        let parts: Vec<&str> = trimmed.split_whitespace().collect();
        if parts.len() != 3 || !parts[2].starts_with("HTTP/") {
            send_protocol_error(&mut write_stream, 400, config.quiet);
            break;
        }
        let (method, raw_target, version) = (parts[0], parts[1], parts[2]);
        if version != "HTTP/1.1" && version != "HTTP/1.0" {
            send_protocol_error(&mut write_stream, 505, config.quiet);
            break;
        }

        let mut headers: Vec<(String, String)> = Vec::new();
        let mut header_bytes = first_line.len();
        let mut malformed_headers = false;
        loop {
            match reader.read_line(8192) {
                Ok(Some(line)) => {
                    header_bytes += line.len();
                    if header_bytes > MAX_HEADER_BYTES {
                        malformed_headers = true;
                        break;
                    }
                    let clean = line.trim_end_matches(&['\r', '\n'][..]);
                    if clean.is_empty() {
                        break;
                    }
                    if let Some((name, val)) = clean.split_once(':') {
                        if name.is_empty() || name.bytes().any(|b| b.is_ascii_whitespace()) {
                            malformed_headers = true;
                            break;
                        }
                        headers.push((name.to_string(), val.trim().to_string()));
                    } else {
                        malformed_headers = true;
                        break;
                    }
                }
                Ok(None) | Err(_) => {
                    malformed_headers = true;
                    break;
                }
            }
        }
        if malformed_headers {
            send_protocol_error(&mut write_stream, 400, config.quiet);
            break;
        }

        let client_wants_close = if version == "HTTP/1.0" {
            !headers.iter().any(|(k, v)| {
                k.eq_ignore_ascii_case("connection") && v.eq_ignore_ascii_case("keep-alive")
            })
        } else {
            headers.iter().any(|(k, v)| {
                k.eq_ignore_ascii_case("connection")
                    && v.split(',')
                        .any(|tok| tok.trim().eq_ignore_ascii_case("close"))
            })
        };

        let log_req = |status: u16| {
            if !config.quiet {
                write_log(&format_request_log(method, Some(status), &headers), false);
            }
        };

        if !matches!(
            method,
            "GET" | "POST" | "PUT" | "DELETE" | "PATCH" | "HEAD"
        ) {
            log_req(501);
            let _ = send_json_reply(
                &mut write_stream,
                method,
                501,
                &json!({"error": {"type": "request", "message": "unsupported HTTP method"}}),
                true,
            );
            break;
        }

        let path = raw_target.split('?').next().unwrap_or(raw_target);
        if path == "/_fluxibri/unload" {
            if method != "POST" {
                log_req(405);
                let _ = send_json_reply(
                    &mut write_stream,
                    method,
                    405,
                    &json!({"error": {"type": "request", "message": "use POST for /_fluxibri/unload"}}),
                    true,
                );
                break;
            }
            if let Err(err) = read_request_body(&mut reader, &headers, MAX_UNLOAD_BODY_BYTES) {
                log_req(400);
                let _ = send_json_reply(
                    &mut write_stream,
                    method,
                    400,
                    &json!({"error": {"type": "request_body", "message": err}}),
                    true,
                );
                break;
            }
            if backend.unload_if_idle() {
                log_req(200);
                if send_json_reply(
                    &mut write_stream,
                    method,
                    200,
                    &backend.status_json("unloaded"),
                    client_wants_close,
                )
                .is_err()
                    || client_wants_close
                {
                    break;
                }
            } else {
                log_req(409);
                if send_json_reply(
                    &mut write_stream,
                    method,
                    409,
                    &backend.status_json("busy"),
                    client_wants_close,
                )
                .is_err()
                    || client_wants_close
                {
                    break;
                }
            }
            continue;
        }

        let lightweight =
            path == "/healthz" || (path == "/health" && !config.forward_health);
        if (method == "GET" || method == "HEAD") && lightweight {
            log_req(200);
            if send_json_reply(
                &mut write_stream,
                method,
                200,
                &backend.status_json("ok"),
                client_wants_close,
            )
            .is_err()
                || client_wants_close
            {
                break;
            }
            continue;
        }

        let body = match read_request_body(&mut reader, &headers, MAX_BODY_BYTES) {
            Ok(body) => body,
            Err(err) => {
                log_req(400);
                let _ = send_json_reply(
                    &mut write_stream,
                    method,
                    400,
                    &json!({"error": {"type": "request_body", "message": err}}),
                    true,
                );
                break;
            }
        };

        let _acquire_guard = match backend.acquire() {
            Ok(guard) => guard,
            Err(err) => {
                log_req(502);
                let _ = send_json_reply(
                    &mut write_stream,
                    method,
                    502,
                    &json!({"error": {
                        "type": "upstream",
                        "message": format!("on-demand backend failed to start: {err}")
                    }}),
                    client_wants_close,
                );
                if client_wants_close {
                    break;
                }
                continue;
            }
        };

        let close_conn = proxy_to_backend(
            method,
            raw_target,
            &headers,
            body.as_deref(),
            &backend,
            &mut write_stream,
            client_wants_close,
            &log_req,
        );
        if close_conn {
            let _ = write_stream.shutdown(Shutdown::Both);
            break;
        }
    }
}

#[allow(clippy::too_many_arguments)]
fn proxy_to_backend<F>(
    method: &str,
    raw_target: &str,
    headers: &[(String, String)],
    body: Option<&[u8]>,
    backend: &Backend,
    downstream: &mut TcpStream,
    client_wants_close: bool,
    log_req: &F,
) -> bool
where
    F: Fn(u16),
{
    type UpstreamHead = (ConnReader, u16, String, Vec<(String, String)>);
    let connect_and_read_headers = || -> io::Result<UpstreamHead> {
        let addr = backend.resolve_backend().ok_or_else(|| {
            io::Error::new(io::ErrorKind::AddrNotAvailable, "invalid backend address")
        })?;
        let mut upstream = TcpStream::connect_timeout(&addr, Duration::from_secs(30))?;
        let _ = upstream.set_nodelay(true);
        let _ = upstream.set_read_timeout(Some(Duration::from_secs(1800)));
        let _ = upstream.set_write_timeout(Some(Duration::from_secs(1800)));

        let host_hdr = format_host_header(&backend.host, backend.port);
        let mut req_head = format!(
            "{method} {raw_target} HTTP/1.1\r\nHost: {host_hdr}\r\nConnection: close\r\n"
        );
        for (name, val) in headers {
            let lower = name.to_ascii_lowercase();
            if lower == "host" || lower == "content-length" || is_hop_header(&lower) {
                continue;
            }
            req_head.push_str(name);
            req_head.push_str(": ");
            req_head.push_str(val);
            req_head.push_str("\r\n");
        }
        if let Some(bytes) = body {
            req_head.push_str(&format!("Content-Length: {}\r\n", bytes.len()));
        }
        req_head.push_str("\r\n");
        upstream.write_all(req_head.as_bytes())?;
        if let Some(bytes) = body {
            upstream.write_all(bytes)?;
        }
        upstream.flush()?;

        let mut up_reader = ConnReader::new(upstream);
        let status_line = up_reader.read_line(8192)?.ok_or_else(|| {
            io::Error::new(io::ErrorKind::UnexpectedEof, "empty response from backend")
        })?;
        let clean_status = status_line.trim_end_matches(&['\r', '\n'][..]);
        let mut sp = clean_status.splitn(3, ' ');
        let ver = sp.next().unwrap_or("");
        if !ver.starts_with("HTTP/1.") {
            return Err(io::Error::new(
                io::ErrorKind::InvalidData,
                "invalid HTTP response from backend",
            ));
        }
        let code = sp
            .next()
            .and_then(|s| s.parse::<u16>().ok())
            .ok_or_else(|| {
                io::Error::new(io::ErrorKind::InvalidData, "invalid backend status code")
            })?;
        let reason = sp.next().unwrap_or(reason_phrase(code)).to_string();

        let mut up_headers = Vec::new();
        let mut up_header_bytes = status_line.len();
        loop {
            let line = up_reader.read_line(16384)?.ok_or_else(|| {
                io::Error::new(
                    io::ErrorKind::UnexpectedEof,
                    "truncated backend response headers",
                )
            })?;
            up_header_bytes += line.len();
            if up_header_bytes > MAX_HEADER_BYTES || up_headers.len() >= MAX_UPSTREAM_HEADERS {
                return Err(io::Error::new(
                    io::ErrorKind::InvalidData,
                    "backend response headers too large",
                ));
            }
            let clean = line.trim_end_matches(&['\r', '\n'][..]);
            if clean.is_empty() {
                break;
            }
            if let Some((k, v)) = clean.split_once(':') {
                up_headers.push((k.trim().to_string(), v.trim().to_string()));
            }
        }
        Ok((up_reader, code, reason, up_headers))
    };

    let (mut up_reader, status_code, reason, up_headers) = match connect_and_read_headers() {
        Ok(res) => res,
        Err(err) => {
            log_req(502);
            let _ = send_json_reply(
                downstream,
                method,
                502,
                &json!({"error": {
                    "type": "upstream",
                    "message": format!("on-demand backend connection failed: {err}")
                }}),
                client_wants_close,
            );
            return client_wants_close;
        }
    };

    log_req(status_code);
    let te_chunked = up_headers.iter().any(|(k, v)| {
        k.eq_ignore_ascii_case("transfer-encoding")
            && v.to_ascii_lowercase().contains("chunked")
    });
    let upstream_len: Option<u64> = if te_chunked {
        None
    } else {
        up_headers
            .iter()
            .find(|(k, _)| k.eq_ignore_ascii_case("content-length"))
            .and_then(|(_, v)| v.parse::<u64>().ok())
    };
    let close_downstream = client_wants_close || upstream_len.is_none();

    let mut resp_head = format!("HTTP/1.1 {status_code} {reason}\r\n");
    for (k, v) in &up_headers {
        let lower = k.to_ascii_lowercase();
        if is_hop_header(&lower) || lower == "content-length" {
            continue;
        }
        resp_head.push_str(k);
        resp_head.push_str(": ");
        resp_head.push_str(v);
        resp_head.push_str("\r\n");
    }
    if let Some(len) = upstream_len {
        resp_head.push_str(&format!("Content-Length: {len}\r\n"));
        if client_wants_close {
            resp_head.push_str("Connection: close\r\n");
        }
    } else {
        resp_head.push_str("Connection: close\r\n");
    }
    resp_head.push_str("\r\n");

    if downstream.write_all(resp_head.as_bytes()).is_err() || downstream.flush().is_err() {
        return true;
    }
    if method == "HEAD" {
        return close_downstream;
    }

    let stream_result: Result<(), StreamFault> = if te_chunked {
        forward_chunked_stream(&mut up_reader, downstream)
    } else if let Some(expected) = upstream_len {
        let mut remaining = expected;
        let mut buf = [0u8; 8192];
        let mut fault = None;
        while remaining > 0 {
            let cap = (remaining as usize).min(buf.len());
            match up_reader.read_some(&mut buf[..cap]) {
                Ok(0) => {
                    fault = Some(StreamFault::IncompleteRead);
                    break;
                }
                Ok(n) => {
                    if downstream
                        .write_all(&buf[..n])
                        .and_then(|_| downstream.flush())
                        .is_err()
                    {
                        fault = Some(StreamFault::Io("BrokenPipeError"));
                        break;
                    }
                    remaining -= n as u64;
                }
                Err(_) => {
                    fault = Some(StreamFault::Io("OSError"));
                    break;
                }
            }
        }
        match fault {
            Some(err) => Err(err),
            None => Ok(()),
        }
    } else {
        let mut buf = [0u8; 8192];
        let mut fault = None;
        loop {
            match up_reader.read_some(&mut buf) {
                Ok(0) => break,
                Ok(n) => {
                    if downstream
                        .write_all(&buf[..n])
                        .and_then(|_| downstream.flush())
                        .is_err()
                    {
                        fault = Some(StreamFault::Io("BrokenPipeError"));
                        break;
                    }
                }
                Err(_) => {
                    fault = Some(StreamFault::Io("OSError"));
                    break;
                }
            }
        }
        match fault {
            Some(err) => Err(err),
            None => Ok(()),
        }
    };

    if let Err(fault) = stream_result {
        let mut msg = format!("backend_response_interrupted error={}", fault.error_name());
        if let Some(corr) = correlation_id(headers) {
            msg.push_str(" id=");
            msg.push_str(&corr);
        }
        write_log(&msg, true);
        return true;
    }
    close_downstream
}

fn wait_readable(fd: libc::c_int, timeout_ms: libc::c_int) -> bool {
    let mut pfd = libc::pollfd {
        fd,
        events: libc::POLLIN,
        revents: 0,
    };
    let rc = unsafe { libc::poll(&mut pfd, 1, timeout_ms) };
    rc > 0 && (pfd.revents & libc::POLLIN) != 0
}

struct ActiveConnGuard(Arc<AtomicUsize>);

impl ActiveConnGuard {
    fn try_acquire(counter: &Arc<AtomicUsize>, limit: usize) -> Option<Self> {
        let prev = counter.fetch_add(1, Ordering::SeqCst);
        if prev >= limit {
            counter.fetch_sub(1, Ordering::SeqCst);
            return None;
        }
        Some(ActiveConnGuard(Arc::clone(counter)))
    }
}

impl Drop for ActiveConnGuard {
    fn drop(&mut self) {
        self.0.fetch_sub(1, Ordering::SeqCst);
    }
}

fn send_capacity_503(stream: &mut TcpStream) {
    let _ = stream.set_write_timeout(Some(Duration::from_secs(2)));
    let _ = send_json_reply(
        stream,
        "GET",
        503,
        &json!({"error": {"type": "capacity", "message": "too many concurrent connections"}}),
        true,
    );
    let _ = stream.shutdown(Shutdown::Both);
}

fn run(config: Config) -> Result<(), String> {
    let listener = TcpListener::bind((config.host.as_str(), config.port))
        .map_err(|err| format!("failed to bind {}:{}: {err}", config.host, config.port))?;
    listener
        .set_nonblocking(true)
        .map_err(|err| format!("failed to configure listener: {err}"))?;

    unsafe {
        libc::signal(
            libc::SIGTERM,
            handle_signal as *const () as libc::sighandler_t,
        );
        libc::signal(
            libc::SIGINT,
            handle_signal as *const () as libc::sighandler_t,
        );
        libc::signal(libc::SIGPIPE, libc::SIG_IGN);
    }

    let config = Arc::new(config);
    let backend = Arc::new(Backend::new(&config));
    let idle_backend = Arc::clone(&backend);
    let monitor = thread::Builder::new()
        .name("on-demand-idle".to_string())
        .spawn(move || idle_backend.idle_loop())
        .map_err(|err| format!("failed to spawn idle monitor: {err}"))?;

    let active_conns = Arc::new(AtomicUsize::new(0));
    let raw_fd = listener.as_raw_fd();
    while !STOPPING.load(Ordering::Relaxed) {
        if !wait_readable(raw_fd, 250) {
            continue;
        }
        loop {
            match listener.accept() {
                Ok((mut stream, _addr)) => {
                    let _ = stream.set_nonblocking(false);
                    let Some(conn_guard) =
                        ActiveConnGuard::try_acquire(&active_conns, MAX_CONCURRENT_CONNS)
                    else {
                        send_capacity_503(&mut stream);
                        continue;
                    };
                    let backend_ref = Arc::clone(&backend);
                    let config_ref = Arc::clone(&config);
                    if thread::Builder::new()
                        .name("on-demand-http".to_string())
                        .spawn(move || {
                            let _guard = conn_guard;
                            handle_client(stream, backend_ref, config_ref);
                        })
                        .is_err()
                        && !config.quiet
                    {
                        write_log("spawn_error status=503", false);
                    }
                }
                Err(err) if err.kind() == io::ErrorKind::WouldBlock => break,
                Err(err) => {
                    if !config.quiet {
                        write_log(&format!("accept_error err={err}"), false);
                    }
                    thread::sleep(Duration::from_millis(50));
                    break;
                }
            }
        }
    }

    backend.close();
    let _ = monitor.join();
    Ok(())
}

fn main() -> ExitCode {
    let config = match parse_args(env::args().skip(1)) {
        Ok(cfg) => cfg,
        Err(err) => {
            eprintln!("fluxibri-on-demand: {err}");
            return ExitCode::from(2);
        }
    };
    if let Err(err) = run(config) {
        eprintln!("fluxibri-on-demand: {err}");
        return ExitCode::FAILURE;
    }
    ExitCode::SUCCESS
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn cli_parses_defaults_repeated_ready_paths_and_command() {
        let cfg = parse_args([
            "--port",
            "8098",
            "--backend-port",
            "18098",
            "--idle-seconds",
            "900",
            "--start-timeout",
            "60",
            "--ready-path",
            "/missing",
            "--ready-path",
            "/ready",
            "--forward-health",
            "--quiet",
            "--",
            "llama-server",
            "--port",
            "18098",
        ])
        .unwrap();
        assert_eq!(cfg.host, "127.0.0.1");
        assert_eq!(cfg.port, 8098);
        assert_eq!(cfg.backend_port, 18098);
        assert_eq!(cfg.ready_paths, vec!["/missing", "/ready"]);
        assert!(cfg.forward_health);
        assert!(cfg.quiet);
        assert_eq!(cfg.command, vec!["llama-server", "--port", "18098"]);

        assert!(parse_args(["--port", "8098", "--backend-port", "18098"]).is_err());
    }

    #[test]
    fn request_log_redacts_target_and_validates_correlation_headers() {
        assert_eq!(
            format_request_log("GET", Some(200), &[]),
            "request method=GET status=200"
        );
        let valid = vec![
            ("X-Request-ID".to_string(), "private bad!".to_string()),
            ("X-Fluxibri-Request".to_string(), "r_example.1-a".to_string()),
        ];
        assert_eq!(
            format_request_log("POST", Some(503), &valid),
            "request method=POST status=503 id=r_example.1-a"
        );
        let invalid = vec![("X-Fluxibri-Request".to_string(), "secret?value".to_string())];
        assert_eq!(
            format_request_log("GET", Some(503), &invalid),
            "request method=GET status=503"
        );
        let dup = vec![
            ("X-Request-ID".to_string(), "id1".to_string()),
            ("X-Request-ID".to_string(), "id2".to_string()),
        ];
        assert_eq!(
            format_request_log("g3t", None, &dup),
            "request method=other status=-"
        );
    }

    #[test]
    fn chunked_decoder_forwards_chunks_and_detects_truncation() {
        let up_listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let up_addr = up_listener.local_addr().unwrap();
        thread::spawn(move || {
            let (mut s, _) = up_listener.accept().unwrap();
            let _ = s.write_all(b"4\r\ndata\r\n7;ext=1\r\n: one\n\n\r\n0\r\n\r\n");
        });
        let up_client = TcpStream::connect(up_addr).unwrap();
        let mut up_reader = ConnReader::new(up_client);

        let down_listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let down_addr = down_listener.local_addr().unwrap();
        let collector = thread::spawn(move || {
            let (mut s, _) = down_listener.accept().unwrap();
            let mut out = Vec::new();
            io::Read::read_to_end(&mut s, &mut out).unwrap();
            out
        });
        {
            let mut down_client = TcpStream::connect(down_addr).unwrap();
            forward_chunked_stream(&mut up_reader, &mut down_client).unwrap();
        }
        assert_eq!(collector.join().unwrap(), b"data: one\n\n");
    }

    #[test]
    fn release_url_validates_loopback_and_notifies_peer_before_spawn() {
        assert!(parse_release_url("https://127.0.0.1:8090/_fluxibri/unload").is_err());
        assert!(parse_release_url("http://192.0.2.10:8090/_fluxibri/unload").is_err());
        let peer = parse_release_url("http://127.0.0.1:8090/_fluxibri/unload").unwrap();
        assert_eq!(peer.host, "127.0.0.1");
        assert_eq!(peer.port, 8090);
        assert_eq!(peer.path, "/_fluxibri/unload");

        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let peer_port = listener.local_addr().unwrap().port();
        let seen = Arc::new(AtomicBool::new(false));
        let seen_ref = Arc::clone(&seen);
        let handle = thread::spawn(move || {
            let (mut s, _) = listener.accept().unwrap();
            let mut reader = ConnReader::new(s.try_clone().unwrap());
            let first = reader.read_line(1024).unwrap().unwrap();
            if first.starts_with("POST /_fluxibri/unload ") {
                seen_ref.store(true, Ordering::SeqCst);
            }
            let _ = s.write_all(b"HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}");
        });
        let cfg = parse_args([
            "--port",
            "8094",
            "--backend-port",
            "18094",
            "--release-url",
            &format!("http://127.0.0.1:{peer_port}/_fluxibri/unload"),
            "--quiet",
            "--",
            "true",
        ])
        .unwrap();
        let backend = Backend::new(&cfg);
        backend.release_idle_peers();
        handle.join().unwrap();
        assert!(seen.load(Ordering::SeqCst));
    }

    #[test]
    fn host_header_brackets_ipv6_unload_caps_body_and_conn_guard_bounds_threads() {
        assert_eq!(format_host_header("127.0.0.1", 8090), "127.0.0.1:8090");
        assert_eq!(format_host_header("::1", 8090), "[::1]:8090");
        assert_eq!(format_host_header("[::1]", 8090), "[::1]:8090");

        // Unload rejects > 4 KiB Content-Length before reading the body.
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap();
        let server_handle = thread::spawn(move || {
            let (stream, _) = listener.accept().unwrap();
            let mut reader = ConnReader::new(stream);
            let headers = vec![(
                "Content-Length".to_string(),
                (MAX_UNLOAD_BODY_BYTES + 1).to_string(),
            )];
            read_request_body(&mut reader, &headers, MAX_UNLOAD_BODY_BYTES)
        });
        let _client = TcpStream::connect(addr).unwrap();
        assert!(server_handle.join().unwrap().is_err());

        // Atomic connection guard enforces saturation limit and releases on drop.
        let counter = Arc::new(AtomicUsize::new(0));
        let g1 = ActiveConnGuard::try_acquire(&counter, 2).unwrap();
        let g2 = ActiveConnGuard::try_acquire(&counter, 2).unwrap();
        assert!(ActiveConnGuard::try_acquire(&counter, 2).is_none());
        assert_eq!(counter.load(Ordering::SeqCst), 2);
        drop(g1);
        assert!(ActiveConnGuard::try_acquire(&counter, 2).is_some());
        drop(g2);
        assert_eq!(counter.load(Ordering::SeqCst), 0);
    }
}
