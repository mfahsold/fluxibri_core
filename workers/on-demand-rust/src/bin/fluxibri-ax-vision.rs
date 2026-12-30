//! Bare-metal OpenAI-compatible vision worker for the Axera AX650 / AX8850 NPU HAT.
//!
//! Native Rust counterpart to `workers/pi-vision/npu_server.py`. Decodes inline
//! `data:` URL images from `/v1/chat/completions`, stages them in an isolated
//! per-request temporary directory, serializes NPU device access while
//! overlapping YOLOv5s detection and MobileNetV2 classification against
//! `/dev/axcl_host`, and returns an OpenAI `chat.completion` envelope without
//! loading a Python runtime.

use serde_json::{json, Value};
use std::env;
use std::fs;
use std::io::{self, Read, Write};
use std::net::{Shutdown, TcpListener, TcpStream};
use std::os::unix::process::CommandExt;
use std::path::{Path, PathBuf};
use std::process::{Command, ExitCode, Stdio};
use std::sync::atomic::{AtomicBool, AtomicU64, AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};

const MAX_REQUEST_BODY_BYTES: usize = 32 * 1024 * 1024;
const MAX_INITIAL_BODY_ALLOC: usize = 64 * 1024;
const MAX_HEADER_BYTES: usize = 64 * 1024;
const MAX_CONCURRENT_CONNS: usize = 32;
const REQUEST_IDLE_TIMEOUT_S: u64 = 5;
const SUBPROCESS_TIMEOUT_S: u64 = 90;

static STOPPING: AtomicBool = AtomicBool::new(false);
static TEMP_SEQ: AtomicU64 = AtomicU64::new(1);

extern "C" fn handle_signal(_sig: libc::c_int) {
    STOPPING.store(true, Ordering::SeqCst);
}

#[derive(Clone, Debug)]
struct Config {
    bind: String,
    port: u16,
    base_dir: PathBuf,
    lib_dir: String,
    axcl_cfg: String,
    model_id: String,
}

impl Config {
    fn detect_bin(&self) -> PathBuf {
        self.base_dir.join("cv_demo").join("axcl_sample_yolov5s")
    }

    fn detect_model(&self) -> PathBuf {
        self.base_dir.join("cv_demo").join("yolov5s.axmodel")
    }

    fn classify_bin(&self) -> PathBuf {
        self.base_dir
            .join("cv_demo")
            .join("axcl_sample_classification")
    }

    fn classify_model(&self) -> PathBuf {
        self.base_dir.join("cv_demo").join("mobilenetv2.axmodel")
    }
}

fn default_base_dir() -> PathBuf {
    if let Ok(raw) = env::var("NPU_BASE") {
        let trimmed = raw.trim();
        if !trimmed.is_empty() {
            return PathBuf::from(trimmed);
        }
    }
    let home = env::var("HOME").unwrap_or_else(|_| "/tmp".to_string());
    PathBuf::from(home).join("axcl_tests")
}

fn parse_config<I, S>(iter: I) -> Result<Config, String>
where
    I: IntoIterator<Item = S>,
    S: Into<String>,
{
    let mut bind = env::var("NPU_BIND")
        .ok()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "0.0.0.0".to_string());
    let mut port = env::var("NPU_PORT")
        .ok()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "8082".to_string())
        .parse::<u16>()
        .map_err(|_| "invalid NPU_PORT".to_string())?;
    let mut base_dir = default_base_dir();
    let mut lib_dir = env::var("NPU_LIB")
        .ok()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "/usr/lib/axcl".to_string());
    let mut axcl_cfg = env::var("NPU_CFG")
        .ok()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "/usr/local/axcl/axcl.json".to_string());
    let mut model_id = env::var("NPU_MODEL_ID")
        .ok()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "ax-vision".to_string());

    let args: Vec<String> = iter.into_iter().map(Into::into).collect();
    let mut idx = 0;
    while idx < args.len() {
        match args[idx].as_str() {
            "--host" | "--bind" => {
                idx += 1;
                bind = args
                    .get(idx)
                    .cloned()
                    .ok_or_else(|| "--host requires an address".to_string())?;
            }
            "--port" => {
                idx += 1;
                let raw = args
                    .get(idx)
                    .ok_or_else(|| "--port requires a port number".to_string())?;
                port = raw
                    .parse::<u16>()
                    .map_err(|_| format!("invalid --port value: {raw}"))?;
            }
            "--base" => {
                idx += 1;
                let raw = args
                    .get(idx)
                    .ok_or_else(|| "--base requires a path".to_string())?;
                base_dir = PathBuf::from(raw);
            }
            "--lib" => {
                idx += 1;
                lib_dir = args
                    .get(idx)
                    .cloned()
                    .ok_or_else(|| "--lib requires a path".to_string())?;
            }
            "--cfg" => {
                idx += 1;
                axcl_cfg = args
                    .get(idx)
                    .cloned()
                    .ok_or_else(|| "--cfg requires a path".to_string())?;
            }
            "--model-id" => {
                idx += 1;
                model_id = args
                    .get(idx)
                    .cloned()
                    .ok_or_else(|| "--model-id requires a name".to_string())?;
            }
            other => return Err(format!("unknown argument: {other}")),
        }
        idx += 1;
    }

    if base_dir.is_relative() {
        if let Ok(cwd) = env::current_dir() {
            base_dir = cwd.join(base_dir);
        }
    }

    Ok(Config {
        bind,
        port,
        base_dir,
        lib_dir,
        axcl_cfg,
        model_id,
    })
}

fn decode_base64_strict(input: &str) -> Result<Vec<u8>, &'static str> {
    let bytes = input.as_bytes();
    if bytes.is_empty() || !bytes.len().is_multiple_of(4) {
        return Err("invalid base64 image data");
    }
    fn val(b: u8) -> Option<u8> {
        match b {
            b'A'..=b'Z' => Some(b - b'A'),
            b'a'..=b'z' => Some(b - b'a' + 26),
            b'0'..=b'9' => Some(b - b'0' + 52),
            b'+' => Some(62),
            b'/' => Some(63),
            _ => None,
        }
    }
    let mut out = Vec::with_capacity((bytes.len() / 4) * 3);
    let chunks = bytes.len() / 4;
    for (idx, chunk) in bytes.as_chunks::<4>().0.iter().enumerate() {
        let is_last = idx + 1 == chunks;
        let pad = if chunk[3] == b'=' {
            if !is_last {
                return Err("invalid base64 image data");
            }
            if chunk[2] == b'=' {
                2
            } else {
                1
            }
        } else {
            if chunk[2] == b'=' {
                return Err("invalid base64 image data");
            }
            0
        };
        if chunk[0] == b'=' || chunk[1] == b'=' {
            return Err("invalid base64 image data");
        }
        let a = val(chunk[0]).ok_or("invalid base64 image data")?;
        let b = val(chunk[1]).ok_or("invalid base64 image data")?;
        let c = if pad == 2 {
            0
        } else {
            val(chunk[2]).ok_or("invalid base64 image data")?
        };
        let d = if pad >= 1 {
            0
        } else {
            val(chunk[3]).ok_or("invalid base64 image data")?
        };

        out.push((a << 2) | (b >> 4));
        if pad < 2 {
            out.push((b << 4) | (c >> 2));
        }
        if pad == 0 {
            out.push((c << 6) | d);
        }
    }
    Ok(out)
}

fn image_from(body: &Value) -> Result<Option<Vec<u8>>, String> {
    let Some(obj) = body.as_object() else {
        return Err("body must be an object".to_string());
    };
    let messages_val = match obj.get("messages") {
        Some(v) => v,
        None => return Ok(None),
    };
    let Some(messages) = messages_val.as_array() else {
        return Err("messages must be a list".to_string());
    };

    for msg in messages.iter().rev() {
        let Some(msg_obj) = msg.as_object() else {
            return Err("messages must contain objects".to_string());
        };
        let Some(content) = msg_obj.get("content") else {
            continue;
        };
        if let Some(parts) = content.as_array() {
            for part in parts {
                let Some(part_obj) = part.as_object() else {
                    return Err("content parts must be objects".to_string());
                };
                if part_obj.get("type").and_then(Value::as_str) != Some("image_url") {
                    continue;
                }
                let url = match part_obj.get("image_url") {
                    None => "",
                    Some(Value::Object(map)) => match map.get("url") {
                        None => "",
                        Some(Value::String(s)) => s.as_str(),
                        Some(_) => return Err("image_url must contain a URL string".to_string()),
                    },
                    Some(_) => return Err("image_url must contain a URL string".to_string()),
                };
                if let Some(rest) = url.strip_prefix("data:") {
                    let Some((_, encoded)) = rest.split_once(',') else {
                        return Err("missing image data".to_string());
                    };
                    if encoded.is_empty() {
                        return Err("missing image data".to_string());
                    }
                    let decoded =
                        decode_base64_strict(encoded).map_err(|e| e.to_string())?;
                    return Ok(Some(decoded));
                }
            }
        }
    }
    Ok(None)
}

#[derive(Debug, PartialEq)]
struct Detection {
    label: String,
    confidence_pct: i64,
    bbox: [i64; 4],
}

#[derive(Debug, PartialEq)]
struct Tag {
    label: String,
    confidence: f64,
}

fn parse_detection_line(line: &str) -> Option<Detection> {
    // Matches: ^(\d+):\s+(\d+)%,\s*\[\s*(\d+),\s*(\d+),\s*(\d+),\s*(\d+)\],\s*(.+)$
    let s = line.trim();
    let (idx_part, rest) = s.split_once(':')?;
    if idx_part.is_empty() || !idx_part.bytes().all(|b| b.is_ascii_digit()) {
        return None;
    }
    let rest = rest.trim_start();
    let (pct_part, rest) = rest.split_once("%,")?;
    if pct_part.is_empty() || !pct_part.bytes().all(|b| b.is_ascii_digit()) {
        return None;
    }
    let confidence_pct = pct_part.parse::<i64>().ok()?;
    let rest = rest.trim_start().strip_prefix('[')?;
    let (coords_part, rest) = rest.split_once("],")?;
    let mut coords = [0i64; 4];
    let mut parts = coords_part.split(',');
    for slot in &mut coords {
        let token = parts.next()?.trim();
        if token.is_empty() || !token.bytes().all(|b| b.is_ascii_digit()) {
            return None;
        }
        *slot = token.parse::<i64>().ok()?;
    }
    if parts.next().is_some() {
        return None;
    }
    let label = rest.trim();
    if label.is_empty() {
        return None;
    }
    Some(Detection {
        label: label.to_string(),
        confidence_pct,
        bbox: coords,
    })
}

fn parse_classification_line(line: &str) -> Option<Tag> {
    // Matches: ^(\d+):\s+([\d.]+)%,\s+(.+)$
    let s = line.trim();
    let (idx_part, rest) = s.split_once(':')?;
    if idx_part.is_empty() || !idx_part.bytes().all(|b| b.is_ascii_digit()) {
        return None;
    }
    let rest = rest.trim_start();
    let (pct_part, rest) = rest.split_once("%,")?;
    if pct_part.is_empty()
        || !pct_part
            .bytes()
            .all(|b| b.is_ascii_digit() || b == b'.')
    {
        return None;
    }
    let pct = pct_part.parse::<f64>().ok()?;
    let label = rest.trim();
    if label.is_empty() {
        return None;
    }
    Some(Tag {
        label: label.to_string(),
        confidence: pct / 100.0,
    })
}

fn format_vision_lines(objects: &[Detection], tags: &[Tag]) -> String {
    let mut lines = Vec::with_capacity(2);
    if !objects.is_empty() {
        let items: Vec<String> = objects
            .iter()
            .map(|o| {
                format!(
                    "{} {}% at [{}, {}, {}, {}]",
                    o.label, o.confidence_pct, o.bbox[0], o.bbox[1], o.bbox[2], o.bbox[3]
                )
            })
            .collect();
        lines.push(format!("Detected: {}.", items.join(", ")));
    } else {
        lines.push("Detected: nothing above threshold.".to_string());
    }
    if !tags.is_empty() {
        let items: Vec<String> = tags
            .iter()
            .map(|t| format!("{} {:.1}%", t.label, t.confidence * 100.0))
            .collect();
        lines.push(format!("Scene guess: {}.", items.join(", ")));
    }
    lines.join("\n")
}

fn build_answer(model_id: &str, text: &str) -> Value {
    let approx = (text.chars().count() / 4).max(1);
    json!({
        "id": "npu-1",
        "object": "chat.completion",
        "created": 0,
        "model": model_id,
        "choices": [{
            "index": 0,
            "finish_reason": "stop",
            "message": {
                "role": "assistant",
                "content": text
            }
        }],
        "usage": {
            "prompt_tokens": 0,
            "completion_tokens": approx,
            "total_tokens": approx
        }
    })
}

struct TempDirGuard {
    path: PathBuf,
}

impl TempDirGuard {
    fn create() -> io::Result<Self> {
        let base = env::temp_dir();
        let pid = std::process::id();
        for _ in 0..64 {
            let seq = TEMP_SEQ.fetch_add(1, Ordering::Relaxed);
            let candidate = base.join(format!("fluxibri-vision-{pid}-{seq}"));
            match fs::create_dir(&candidate) {
                Ok(()) => return Ok(TempDirGuard { path: candidate }),
                Err(e) if e.kind() == io::ErrorKind::AlreadyExists => continue,
                Err(e) => return Err(e),
            }
        }
        Err(io::Error::new(
            io::ErrorKind::AlreadyExists,
            "could not allocate vision temp dir",
        ))
    }
}

impl Drop for TempDirGuard {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.path);
    }
}

fn run_npu_tool(program: &Path, args: &[String], lib_dir: &str, workdir: &Path) -> Result<String, String> {
    let mut cmd = Command::new(program);
    cmd.args(args)
        .current_dir(workdir)
        .env("LD_LIBRARY_PATH", lib_dir)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    unsafe {
        cmd.pre_exec(|| {
            libc::setpgid(0, 0);
            Ok(())
        });
    }
    let mut child = cmd
        .spawn()
        .map_err(|e| format!("{}: {e}", program.display()))?;
    let mut stdout_pipe = child.stdout.take();
    let mut stderr_pipe = child.stderr.take();
    let out_reader = thread::spawn(move || {
        let mut buf = Vec::new();
        if let Some(ref mut pipe) = stdout_pipe {
            let _ = pipe.read_to_end(&mut buf);
        }
        buf
    });
    let err_reader = thread::spawn(move || {
        let mut buf = Vec::new();
        if let Some(ref mut pipe) = stderr_pipe {
            let _ = pipe.read_to_end(&mut buf);
        }
        buf
    });

    let deadline = Instant::now() + Duration::from_secs(SUBPROCESS_TIMEOUT_S);
    let status = loop {
        match child.try_wait() {
            Ok(Some(status)) => break status,
            Ok(None) => {
                if Instant::now() >= deadline {
                    unsafe {
                        libc::kill(-(child.id() as libc::pid_t), libc::SIGKILL);
                    }
                    let _ = child.wait();
                    let _ = out_reader.join();
                    let _ = err_reader.join();
                    return Err(format!("{} timed out after {}s", program.display(), SUBPROCESS_TIMEOUT_S));
                }
                thread::sleep(Duration::from_millis(15));
            }
            Err(e) => {
                unsafe {
                    libc::kill(-(child.id() as libc::pid_t), libc::SIGKILL);
                }
                let _ = child.wait();
                let _ = out_reader.join();
                let _ = err_reader.join();
                return Err(format!("{}: {e}", program.display()));
            }
        }
    };

    let out_bytes = out_reader.join().unwrap_or_default();
    let err_bytes = err_reader.join().unwrap_or_default();
    if !status.success() {
        let stderr_text = String::from_utf8_lossy(&err_bytes);
        let detail = stderr_text.lines().next().unwrap_or("").trim();
        if detail.is_empty() {
            return Err(format!("{} exited with {}", program.display(), status));
        }
        return Err(format!("{} exited with {}: {detail}", program.display(), status));
    }
    Ok(String::from_utf8_lossy(&out_bytes).into_owned())
}

fn run_inference(config: &Config, lock: &Mutex<()>, blob: &[u8]) -> Result<String, String> {
    let temp = TempDirGuard::create().map_err(|e| e.to_string())?;
    let image_path = temp.path.join("input.jpg");
    fs::write(&image_path, blob).map_err(|e| e.to_string())?;

    let _guard = lock
        .lock()
        .map_err(|_| "device reservation lock poisoned".to_string())?;

    let classify_bin = config.classify_bin();
    let classify_args = vec![
        format!("--model={}", config.classify_model().display()),
        format!("--image={}", image_path.display()),
        "-c".to_string(),
        config.axcl_cfg.clone(),
        "-t".to_string(),
        "3".to_string(),
    ];
    let classify_lib = config.lib_dir.clone();
    let classify_dir = temp.path.clone();

    let classify_handle = thread::spawn(move || {
        run_npu_tool(&classify_bin, &classify_args, &classify_lib, &classify_dir)
    });

    let detect_args = vec![
        format!("--model={}", config.detect_model().display()),
        format!("--image={}", image_path.display()),
        "-c".to_string(),
        config.axcl_cfg.clone(),
    ];
    let detect_res = run_npu_tool(
        &config.detect_bin(),
        &detect_args,
        &config.lib_dir,
        &temp.path,
    );
    let classify_res = classify_handle
        .join()
        .map_err(|_| "classification worker thread panicked".to_string())?;

    let detect_stdout = detect_res?;
    let classify_stdout = classify_res?;

    let objects: Vec<Detection> = detect_stdout
        .lines()
        .filter_map(parse_detection_line)
        .collect();
    let tags: Vec<Tag> = classify_stdout
        .lines()
        .filter_map(parse_classification_line)
        .collect();
    Ok(format_vision_lines(&objects, &tags))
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
        let n = self.stream.read(&mut chunk)?;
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
                        return Err(io::Error::new(io::ErrorKind::InvalidData, "line too long"));
                    }
                    out.extend_from_slice(&slice[..take]);
                    self.pos += take;
                    return Ok(Some(String::from_utf8_lossy(&out).into_owned()));
                }
                if out.len() + slice.len() > max_len {
                    return Err(io::Error::new(io::ErrorKind::InvalidData, "line too long"));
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
                return Err(io::Error::new(io::ErrorKind::UnexpectedEof, "incomplete body"));
            }
        }
        Ok(out)
    }
}

fn reason_phrase(status: u16) -> &'static str {
    match status {
        200 => "OK",
        400 => "Bad Request",
        404 => "Not Found",
        405 => "Method Not Allowed",
        413 => "Payload Too Large",
        500 => "Internal Server Error",
        503 => "Service Unavailable",
        505 => "HTTP Version Not Supported",
        _ => "OK",
    }
}

fn send_json(stream: &mut TcpStream, method: &str, status: u16, payload: &Value, close: bool) -> io::Result<()> {
    let body = serde_json::to_vec(payload).unwrap_or_else(|_| b"{}".to_vec());
    let conn = if close { "Connection: close\r\n" } else { "" };
    let head = format!(
        "HTTP/1.1 {} {}\r\nContent-Type: application/json\r\nContent-Length: {}\r\n{}\r\n",
        status,
        reason_phrase(status),
        body.len(),
        conn
    );
    stream.write_all(head.as_bytes())?;
    if method != "HEAD" {
        stream.write_all(&body)?;
    }
    stream.flush()
}

fn handle_client(stream: TcpStream, config: Arc<Config>, lock: Arc<Mutex<()>>) {
    let _ = stream.set_nodelay(true);
    let _ = stream.set_read_timeout(Some(Duration::from_secs(REQUEST_IDLE_TIMEOUT_S)));
    let _ = stream.set_write_timeout(Some(Duration::from_secs(SUBPROCESS_TIMEOUT_S + 5)));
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
            let _ = send_json(
                &mut write_stream,
                "GET",
                400,
                &json!({"error": {"message": "bad request"}}),
                true,
            );
            break;
        }
        let (method, raw_target, version) = (parts[0], parts[1], parts[2]);
        if version != "HTTP/1.1" && version != "HTTP/1.0" {
            let _ = send_json(
                &mut write_stream,
                method,
                505,
                &json!({"error": {"message": "unsupported HTTP version"}}),
                true,
            );
            break;
        }

        let mut headers: Vec<(String, String)> = Vec::new();
        let mut header_bytes = first_line.len();
        let mut malformed = false;
        loop {
            match reader.read_line(8192) {
                Ok(Some(line)) => {
                    header_bytes += line.len();
                    if header_bytes > MAX_HEADER_BYTES {
                        malformed = true;
                        break;
                    }
                    let clean = line.trim_end_matches(&['\r', '\n'][..]);
                    if clean.is_empty() {
                        break;
                    }
                    if let Some((name, val)) = clean.split_once(':') {
                        if name.is_empty() || name.bytes().any(|b| b.is_ascii_whitespace()) {
                            malformed = true;
                            break;
                        }
                        headers.push((name.to_string(), val.trim().to_string()));
                    } else {
                        malformed = true;
                        break;
                    }
                }
                Ok(None) | Err(_) => {
                    malformed = true;
                    break;
                }
            }
        }
        if malformed {
            let _ = send_json(
                &mut write_stream,
                method,
                400,
                &json!({"error": {"message": "bad headers"}}),
                true,
            );
            break;
        }

        let close_conn = if version == "HTTP/1.0" {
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

        let path_only = raw_target.split('?').next().unwrap_or(raw_target);
        let clean_path = path_only.trim_end_matches('/');

        if method == "GET" || method == "HEAD" {
            let (status, body) = match clean_path {
                "/v1/models" | "/models" => (
                    200,
                    json!({
                        "object": "list",
                        "data": [{
                            "id": config.model_id,
                            "object": "model",
                            "owned_by": "ax650-npu"
                        }]
                    }),
                ),
                "/health" | "/healthz" => (
                    200,
                    json!({
                        "status": "ok",
                        "device": "/dev/axcl_host"
                    }),
                ),
                _ => (404, json!({"error": {"message": "not found"}})),
            };
            if send_json(&mut write_stream, method, status, &body, close_conn).is_err()
                || close_conn
            {
                break;
            }
            continue;
        }

        if method != "POST" {
            let _ = send_json(
                &mut write_stream,
                method,
                405,
                &json!({"error": {"message": "method not allowed"}}),
                true,
            );
            break;
        }

        if clean_path != "/v1/chat/completions" {
            let _ = send_json(
                &mut write_stream,
                method,
                404,
                &json!({"error": {"message": "not found"}}),
                true,
            );
            break;
        }

        if headers
            .iter()
            .any(|(k, _)| k.eq_ignore_ascii_case("transfer-encoding"))
        {
            let _ = send_json(
                &mut write_stream,
                method,
                400,
                &json!({"error": {"message": "invalid json"}}),
                true,
            );
            break;
        }
        let lengths: Vec<&str> = headers
            .iter()
            .filter(|(k, _)| k.eq_ignore_ascii_case("content-length"))
            .map(|(_, v)| v.trim())
            .collect();
        if lengths.len() != 1 {
            let _ = send_json(
                &mut write_stream,
                method,
                400,
                &json!({"error": {"message": "invalid json"}}),
                true,
            );
            break;
        }
        let content_len = match lengths[0].parse::<i64>() {
            Ok(n) if n > 0 => n as usize,
            _ => {
                let _ = send_json(
                    &mut write_stream,
                    method,
                    400,
                    &json!({"error": {"message": "invalid json"}}),
                    true,
                );
                break;
            }
        };

        // Reject oversized payloads BEFORE reading the body onto the heap.
        if content_len > MAX_REQUEST_BODY_BYTES {
            let _ = send_json(
                &mut write_stream,
                method,
                413,
                &json!({"error": {"message": "vision request is too large"}}),
                true,
            );
            let _ = write_stream.shutdown(Shutdown::Both);
            break;
        }

        let raw = match reader.read_exact_bytes(content_len) {
            Ok(bytes) => bytes,
            Err(_) => {
                let _ = send_json(
                    &mut write_stream,
                    method,
                    400,
                    &json!({"error": {"message": "invalid json"}}),
                    true,
                );
                break;
            }
        };

        let body: Value = match serde_json::from_slice::<Value>(&raw) {
            Ok(v) if v.is_object() => v,
            _ => {
                let _ = send_json(
                    &mut write_stream,
                    method,
                    400,
                    &json!({"error": {"message": "invalid json"}}),
                    close_conn,
                );
                if close_conn {
                    break;
                }
                continue;
            }
        };

        let blob = match image_from(&body) {
            Ok(blob) => blob,
            Err(msg) => {
                let _ = send_json(
                    &mut write_stream,
                    method,
                    400,
                    &json!({"error": {"message": msg}}),
                    close_conn,
                );
                if close_conn {
                    break;
                }
                continue;
            }
        };

        let Some(image_bytes) = blob else {
            let reply = build_answer(
                &config.model_id,
                "This channel analyses images. Send content parts with an image_url (data URL).",
            );
            if send_json(&mut write_stream, method, 200, &reply, close_conn).is_err()
                || close_conn
            {
                break;
            }
            continue;
        };

        match run_inference(&config, &lock, &image_bytes) {
            Ok(summary) => {
                let reply = build_answer(&config.model_id, &summary);
                if send_json(&mut write_stream, method, 200, &reply, close_conn).is_err()
                    || close_conn
                {
                    break;
                }
            }
            Err(err) => {
                let _ = send_json(
                    &mut write_stream,
                    method,
                    500,
                    &json!({"error": {"message": format!("npu run failed: {err}")}}),
                    close_conn,
                );
                if close_conn {
                    break;
                }
            }
        }
    }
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

fn main() -> ExitCode {
    let config = match parse_config(env::args().skip(1)) {
        Ok(cfg) => Arc::new(cfg),
        Err(err) => {
            eprintln!("fluxibri-ax-vision: {err}");
            return ExitCode::from(2);
        }
    };

    unsafe {
        libc::signal(libc::SIGINT, handle_signal as *const () as libc::sighandler_t);
        libc::signal(libc::SIGTERM, handle_signal as *const () as libc::sighandler_t);
        libc::signal(libc::SIGPIPE, libc::SIG_IGN);
    }

    let listener = match TcpListener::bind((config.bind.as_str(), config.port)) {
        Ok(sock) => sock,
        Err(err) => {
            eprintln!(
                "fluxibri-ax-vision: bind {}:{}: {err}",
                config.bind, config.port
            );
            return ExitCode::from(1);
        }
    };
    let _ = listener.set_nonblocking(true);
    let lock = Arc::new(Mutex::new(()));
    let active_conns = Arc::new(AtomicUsize::new(0));

    while !STOPPING.load(Ordering::Relaxed) {
        match listener.accept() {
            Ok((mut stream, _)) => {
                let _ = stream.set_nonblocking(false);
                let Some(conn_guard) =
                    ActiveConnGuard::try_acquire(&active_conns, MAX_CONCURRENT_CONNS)
                else {
                    let _ = stream.set_write_timeout(Some(Duration::from_secs(2)));
                    let _ = send_json(
                        &mut stream,
                        "GET",
                        503,
                        &json!({"error": {"message": "too many concurrent connections"}}),
                        true,
                    );
                    let _ = stream.shutdown(Shutdown::Both);
                    continue;
                };
                let cfg = Arc::clone(&config);
                let dev_lock = Arc::clone(&lock);
                let _ = thread::Builder::new()
                    .name("ax-vision-http".to_string())
                    .spawn(move || {
                        let _guard = conn_guard;
                        handle_client(stream, cfg, dev_lock);
                    });
            }
            Err(ref e) if e.kind() == io::ErrorKind::WouldBlock => {
                thread::sleep(Duration::from_millis(25));
            }
            Err(_) => {
                thread::sleep(Duration::from_millis(50));
            }
        }
    }
    ExitCode::SUCCESS
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn base64_decodes_valid_and_rejects_corrupt_input() {
        assert_eq!(decode_base64_strict("Zm9v").unwrap(), b"foo");
        assert_eq!(decode_base64_strict("Zm8=").unwrap(), b"fo");
        assert_eq!(decode_base64_strict("Zg==").unwrap(), b"f");
        assert!(decode_base64_strict("").is_err());
        assert!(decode_base64_strict("Zm9").is_err());
        assert!(decode_base64_strict("Zm$=").is_err());
        assert!(decode_base64_strict("Z=9v").is_err());
    }

    #[test]
    fn parses_axcl_detector_and_classifier_output() {
        let det = parse_detection_line("0:  87%, [  12,  34, 210, 415], bicycle").unwrap();
        assert_eq!(
            det,
            Detection {
                label: "bicycle".to_string(),
                confidence_pct: 87,
                bbox: [12, 34, 210, 415],
            }
        );
        let tag = parse_classification_line("1: 64.5%, mountain bike").unwrap();
        assert_eq!(tag.label, "mountain bike");
        assert!((tag.confidence - 0.645).abs() < 1e-9);

        let formatted = format_vision_lines(&[det], &[tag]);
        assert_eq!(
            formatted,
            "Detected: bicycle 87% at [12, 34, 210, 415].\nScene guess: mountain bike 64.5%."
        );
    }

    #[test]
    fn post_rejects_unknown_routes_with_404() {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap();
        let cfg = Arc::new(Config {
            bind: "127.0.0.1".into(),
            port: addr.port(),
            base_dir: PathBuf::from("/nonexistent"),
            lib_dir: String::new(),
            axcl_cfg: String::new(),
            model_id: "ax-vision".into(),
        });
        let lock = Arc::new(Mutex::new(()));
        let server = thread::spawn(move || {
            let (stream, _) = listener.accept().unwrap();
            handle_client(stream, cfg, lock);
        });
        let mut client = TcpStream::connect(addr).unwrap();
        client
            .write_all(
                b"POST /v1/other HTTP/1.1\r\nHost: 127.0.0.1\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}",
            )
            .unwrap();
        let mut resp = String::new();
        client.read_to_string(&mut resp).unwrap();
        server.join().unwrap();
        assert!(resp.starts_with("HTTP/1.1 404 Not Found\r\n"), "{resp}");
    }

    #[test]
    fn extracts_latest_data_url_or_reports_schema_errors() {
        let ok = json!({
            "messages": [
                {"role": "user", "content": [{"type": "image_url", "image_url": {"url": "data:image/jpeg;base64,Zm9v"}}]},
                {"role": "user", "content": [{"type": "image_url", "image_url": {"url": "data:image/jpeg;base64,YmFy"}}]}
            ]
        });
        assert_eq!(image_from(&ok).unwrap().unwrap(), b"bar");

        let empty = json!({"messages": [{"role": "user", "content": "hello"}]});
        assert_eq!(image_from(&empty).unwrap(), None);

        let bad_url = json!({"messages": [{"role": "user", "content": [{"type": "image_url", "image_url": "not-an-object"}]}]});
        assert_eq!(
            image_from(&bad_url).unwrap_err(),
            "image_url must contain a URL string"
        );
    }
}
