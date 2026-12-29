//! Bounded HTTP/1.1 + HTTPS (rustls + ring + webpki-roots) JSON fetcher.
//!
//! Enforces:
//! - HTTP/HTTPS only, zero proxies, zero redirects (3xx fails closed)
//! - Bounded header reads (`<= 64 KiB`) and body reads (`<= 2 MiB`)
//! - Overall socket deadline (`<= 10 s`)
//! - Strict UTF-8 and RFC 8259 JSON parsing (rejects `NaN`/`Infinity`)
//! - URL credential and query redaction in all error messages

use rustls_pki_types::ServerName;
use serde_json::Value;
use std::io::{self, Read, Write};
use std::net::{TcpStream, ToSocketAddrs};
use std::sync::{Arc, OnceLock};
use std::time::{Duration, Instant};

use crate::parsers::check_finite_f64;
use crate::url_util::{parse_upstream_url, ParsedUrl};
use crate::{MAX_RESPONSE_BYTES, MAX_TIMEOUT_S};

const MAX_HEADER_BYTES: usize = 64 * 1024;
const MAX_CHUNK_LINE_BYTES: usize = 256;

/// Distinguishes transient transport/HTTP-status errors (grace within `max_age_s`)
/// from malformed/oversize/invalid-data errors (immediate fail-closed invalidation).
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum FetchError {
    Transport(String),
    Data(String),
}

impl std::fmt::Display for FetchError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            FetchError::Transport(m) | FetchError::Data(m) => f.write_str(m),
        }
    }
}

fn tls_client_config() -> Arc<rustls::ClientConfig> {
    static CONFIG: OnceLock<Arc<rustls::ClientConfig>> = OnceLock::new();
    CONFIG
        .get_or_init(|| {
            let root_store =
                rustls::RootCertStore::from_iter(webpki_roots::TLS_SERVER_ROOTS.iter().cloned());
            #[allow(deprecated)]
            let provider = Arc::new(rustls::crypto::ring::default_provider());
            let cfg = rustls::ClientConfig::builder_with_provider(provider)
                .with_safe_default_protocol_versions()
                .expect("valid default TLS protocol versions")
                .with_root_certificates(root_store)
                .with_no_client_auth();
            Arc::new(cfg)
        })
        .clone()
}

struct DeadlineTcpStream {
    inner: TcpStream,
    deadline: Instant,
}

impl DeadlineTcpStream {
    fn remaining(&self) -> io::Result<Duration> {
        let now = Instant::now();
        if now >= self.deadline {
            return Err(io::Error::new(
                io::ErrorKind::TimedOut,
                "upstream request timed out",
            ));
        }
        Ok(self.deadline.saturating_duration_since(now))
    }
}

impl Read for DeadlineTcpStream {
    fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
        let rem = self.remaining()?;
        let _ = self.inner.set_read_timeout(Some(rem));
        self.inner.read(buf)
    }
}

impl Write for DeadlineTcpStream {
    fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
        let rem = self.remaining()?;
        let _ = self.inner.set_write_timeout(Some(rem));
        self.inner.write(buf)
    }

    fn flush(&mut self) -> io::Result<()> {
        let rem = self.remaining()?;
        let _ = self.inner.set_write_timeout(Some(rem));
        self.inner.flush()
    }
}

fn check_deadline(deadline: Option<Instant>) -> Result<(), FetchError> {
    if let Some(dl) = deadline {
        if Instant::now() >= dl {
            return Err(FetchError::Transport("upstream request timed out".to_string()));
        }
    }
    Ok(())
}

fn read_chunk<R: Read>(
    reader: &mut R,
    buf: &mut [u8],
    deadline: Option<Instant>,
) -> Result<usize, FetchError> {
    loop {
        check_deadline(deadline)?;
        match reader.read(buf) {
            Ok(n) => return Ok(n),
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(e) => return Err(FetchError::Transport(format!("IOError: {}", e.kind()))),
        }
    }
}

fn write_all_checked<W: Write>(
    writer: &mut W,
    mut data: &[u8],
    deadline: Option<Instant>,
) -> Result<(), FetchError> {
    while !data.is_empty() {
        check_deadline(deadline)?;
        match writer.write(data) {
            Ok(0) => {
                return Err(FetchError::Transport(
                    "upstream closed connection while writing request".to_string(),
                ));
            }
            Ok(n) => data = &data[n..],
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(e) => return Err(FetchError::Transport(format!("IOError: {}", e.kind()))),
        }
    }
    writer
        .flush()
        .map_err(|e| FetchError::Transport(format!("IOError: {}", e.kind())))
}

struct PrefixedReader<'a, R: Read> {
    prefix: Vec<u8>,
    pos: usize,
    inner: &'a mut R,
    deadline: Option<Instant>,
}

impl<'a, R: Read> PrefixedReader<'a, R> {
    fn new(prefix: Vec<u8>, inner: &'a mut R, deadline: Option<Instant>) -> Self {
        Self {
            prefix,
            pos: 0,
            inner,
            deadline,
        }
    }

    fn read_some(&mut self, buf: &mut [u8]) -> Result<usize, FetchError> {
        if self.pos < self.prefix.len() {
            let avail = self.prefix.len() - self.pos;
            let n = avail.min(buf.len());
            buf[..n].copy_from_slice(&self.prefix[self.pos..self.pos + n]);
            self.pos += n;
            return Ok(n);
        }
        read_chunk(self.inner, buf, self.deadline)
    }

    fn read_exact_bytes(&mut self, mut remaining: usize) -> Result<Vec<u8>, FetchError> {
        let mut out = Vec::with_capacity(remaining.min(64 * 1024));
        let mut tmp = [0u8; 8192];
        while remaining > 0 {
            let want = remaining.min(tmp.len());
            let n = self.read_some(&mut tmp[..want])?;
            if n == 0 {
                return Err(FetchError::Transport(
                    "unexpected EOF reading upstream body".to_string(),
                ));
            }
            out.extend_from_slice(&tmp[..n]);
            remaining -= n;
        }
        Ok(out)
    }

    fn read_line_crlf(&mut self, max_len: usize) -> Result<Vec<u8>, FetchError> {
        let mut line = Vec::new();
        let mut byte = [0u8; 1];
        while line.len() <= max_len {
            let n = self.read_some(&mut byte)?;
            if n == 0 {
                return Err(FetchError::Transport(
                    "unexpected EOF reading chunked encoding".to_string(),
                ));
            }
            line.push(byte[0]);
            if line.ends_with(b"\r\n") {
                line.truncate(line.len() - 2);
                return Ok(line);
            }
        }
        Err(FetchError::Data(
            "upstream chunked line exceeds limit".to_string(),
        ))
    }

    fn read_chunked(&mut self, max_bytes: usize) -> Result<Vec<u8>, FetchError> {
        let mut body = Vec::new();
        loop {
            let size_line = self.read_line_crlf(MAX_CHUNK_LINE_BYTES)?;
            let size_str = std::str::from_utf8(&size_line)
                .map_err(|_| FetchError::Data("invalid chunk size line".to_string()))?;
            let hex_part = size_str.split(';').next().unwrap_or("").trim();
            if hex_part.is_empty() {
                return Err(FetchError::Data("empty chunk size".to_string()));
            }
            let chunk_len = usize::from_str_radix(hex_part, 16)
                .map_err(|_| FetchError::Data("invalid hex chunk size".to_string()))?;
            if chunk_len == 0 {
                // Consume optional trailers until empty CRLF line (bounded).
                let mut trailer_bytes = 0usize;
                loop {
                    let trailer = self.read_line_crlf(MAX_HEADER_BYTES)?;
                    if trailer.is_empty() {
                        break;
                    }
                    trailer_bytes = trailer_bytes.saturating_add(trailer.len() + 2);
                    if trailer_bytes > MAX_HEADER_BYTES {
                        return Err(FetchError::Data("chunked trailers exceed limit".to_string()));
                    }
                }
                return Ok(body);
            }
            if body.len().saturating_add(chunk_len) > max_bytes {
                return Err(FetchError::Data(format!(
                    "upstream response exceeds {max_bytes} bytes"
                )));
            }
            let chunk = self.read_exact_bytes(chunk_len)?;
            body.extend_from_slice(&chunk);
            let crlf = self.read_exact_bytes(2)?;
            if crlf != b"\r\n" {
                return Err(FetchError::Data("missing CRLF after chunk".to_string()));
            }
        }
    }

    fn read_to_eof_bounded(&mut self, max_bytes: usize) -> Result<Vec<u8>, FetchError> {
        let mut body = Vec::new();
        let mut tmp = [0u8; 8192];
        loop {
            let n = self.read_some(&mut tmp)?;
            if n == 0 {
                return Ok(body);
            }
            if body.len().saturating_add(n) > max_bytes {
                return Err(FetchError::Data(format!(
                    "upstream response exceeds {max_bytes} bytes"
                )));
            }
            body.extend_from_slice(&tmp[..n]);
        }
    }
}

fn find_header_end(buf: &[u8]) -> Option<usize> {
    buf.windows(4).position(|w| w == b"\r\n\r\n")
}

/// Perform one bounded HTTP/1.1 GET JSON exchange over any `Read + Write` transport.
pub fn exchange_http_json<S: Read + Write>(
    stream: &mut S,
    parsed: &ParsedUrl,
    max_bytes: usize,
    deadline: Option<Instant>,
) -> Result<Value, FetchError> {
    if max_bytes == 0 || max_bytes > MAX_RESPONSE_BYTES {
        return Err(FetchError::Data(format!(
            "max_bytes must be between 1 and {MAX_RESPONSE_BYTES}"
        )));
    }
    let redacted = parsed.redacted();
    let request = format!(
        "GET {} HTTP/1.1\r\nHost: {}\r\nAccept: application/json\r\nAccept-Encoding: identity\r\nUser-Agent: fluxibri-grid-exporter/2\r\nConnection: close\r\n\r\n",
        parsed.request_target(),
        parsed.host_header()
    );
    write_all_checked(stream, request.as_bytes(), deadline)?;

    // Read response headers (bounded to MAX_HEADER_BYTES).
    let mut header_buf = Vec::with_capacity(4096);
    let mut tmp = [0u8; 4096];
    let header_end = loop {
        if let Some(pos) = find_header_end(&header_buf) {
            if pos > MAX_HEADER_BYTES {
                return Err(FetchError::Data(
                    "upstream response headers exceed limit".to_string(),
                ));
            }
            break pos;
        }
        if header_buf.len() >= MAX_HEADER_BYTES {
            return Err(FetchError::Data(
                "upstream response headers exceed limit".to_string(),
            ));
        }
        let n = read_chunk(stream, &mut tmp, deadline)?;
        if n == 0 {
            return Err(FetchError::Transport(format!(
                "upstream closed connection before headers ({redacted})"
            )));
        }
        header_buf.extend_from_slice(&tmp[..n]);
    };

    let header_bytes = &header_buf[..header_end];
    let leftover = header_buf[header_end + 4..].to_vec();
    let header_str = std::str::from_utf8(header_bytes)
        .map_err(|_| FetchError::Data("upstream response headers are not valid UTF-8".to_string()))?;

    let mut lines = header_str.split("\r\n");
    let status_line = lines
        .next()
        .ok_or_else(|| FetchError::Transport(format!("empty HTTP response ({redacted})")))?;
    let mut status_parts = status_line.split_whitespace();
    let http_ver = status_parts.next().unwrap_or("");
    if !http_ver.starts_with("HTTP/1.") {
        return Err(FetchError::Transport(format!(
            "unsupported HTTP response version ({redacted})"
        )));
    }
    let status: u16 = status_parts
        .next()
        .and_then(|code| code.parse().ok())
        .ok_or_else(|| FetchError::Transport(format!("malformed HTTP status ({redacted})")))?;

    if (300..=399).contains(&status) {
        return Err(FetchError::Transport(format!(
            "HTTPError {status}: redirects are disabled ({redacted})"
        )));
    }
    if status != 200 {
        return Err(FetchError::Transport(format!(
            "HTTPError {status}: unexpected upstream HTTP status ({redacted})"
        )));
    }

    let mut content_length: Option<usize> = None;
    let mut is_chunked = false;
    for line in lines {
        let Some((name, raw_val)) = line.split_once(':') else {
            continue;
        };
        let key = name.trim();
        let val = raw_val.trim();
        if key.eq_ignore_ascii_case("content-encoding") {
            if !val.is_empty() && !val.eq_ignore_ascii_case("identity") {
                return Err(FetchError::Data(format!(
                    "unsupported Content-Encoding '{val}'"
                )));
            }
        } else if key.eq_ignore_ascii_case("transfer-encoding") {
            if val
                .split(',')
                .any(|tok| tok.trim().eq_ignore_ascii_case("chunked"))
            {
                is_chunked = true;
            }
        } else if key.eq_ignore_ascii_case("content-length") {
            let parsed_len = val
                .parse::<usize>()
                .map_err(|_| FetchError::Data("invalid Content-Length header".to_string()))?;
            if let Some(prev) = content_length {
                if prev != parsed_len {
                    return Err(FetchError::Data(
                        "conflicting Content-Length headers".to_string(),
                    ));
                }
            }
            content_length = Some(parsed_len);
        }
    }

    let mut reader = PrefixedReader::new(leftover, stream, deadline);
    let body = if is_chunked {
        reader.read_chunked(max_bytes)?
    } else if let Some(len) = content_length {
        if len > max_bytes {
            return Err(FetchError::Data(format!(
                "upstream response exceeds {max_bytes} bytes"
            )));
        }
        reader.read_exact_bytes(len)?
    } else {
        reader.read_to_eof_bounded(max_bytes)?
    };

    let text = std::str::from_utf8(&body)
        .map_err(|_| FetchError::Data("upstream response is not valid UTF-8".to_string()))?;
    serde_json::from_str::<Value>(text)
        .map_err(|e| FetchError::Data(format!("JSONDecodeError: {e}")))
}

/// Fetch a bounded JSON payload from an `http://` or `https://` URL without following redirects.
pub fn fetch_json(url: &str, timeout_s: f64, max_bytes: usize) -> Result<Value, FetchError> {
    let parsed = parse_upstream_url(url).map_err(FetchError::Data)?;
    let timeout = check_finite_f64(timeout_s, "timeout_s", Some(0.01), Some(MAX_TIMEOUT_S))
        .map_err(FetchError::Data)?;
    if max_bytes == 0 || max_bytes > MAX_RESPONSE_BYTES {
        return Err(FetchError::Data(format!(
            "max_bytes must be between 1 and {MAX_RESPONSE_BYTES}"
        )));
    }
    let port = parsed.effective_port();
    if port == 0 {
        return Err(FetchError::Data("upstream URL port must be non-zero".to_string()));
    }

    let redacted = parsed.redacted();
    let deadline = Instant::now() + Duration::from_secs_f64(timeout);
    let addrs: Vec<_> = (parsed.host.as_str(), port)
        .to_socket_addrs()
        .map_err(|e| FetchError::Transport(format!("URLError: {} ({redacted})", e.kind())))?
        .collect();
    if addrs.is_empty() {
        return Err(FetchError::Transport(format!(
            "URLError: host resolved to no addresses ({redacted})"
        )));
    }

    let mut last_err: Option<io::Error> = None;
    let mut connected: Option<TcpStream> = None;
    for addr in addrs {
        let now = Instant::now();
        if now >= deadline {
            return Err(FetchError::Transport(format!(
                "TimeoutError ({redacted})"
            )));
        }
        let rem = deadline.saturating_duration_since(now);
        match TcpStream::connect_timeout(&addr, rem) {
            Ok(s) => {
                connected = Some(s);
                break;
            }
            Err(e) => last_err = Some(e),
        }
    }
    let tcp = connected.ok_or_else(|| {
        let kind = last_err
            .map(|e| format!("{:?}", e.kind()))
            .unwrap_or_else(|| "ConnectFailed".to_string());
        FetchError::Transport(format!("URLError: {kind} ({redacted})"))
    })?;

    let rem = deadline.saturating_duration_since(Instant::now());
    if rem.is_zero() {
        return Err(FetchError::Transport(format!("TimeoutError ({redacted})")));
    }
    let _ = tcp.set_read_timeout(Some(rem));
    let _ = tcp.set_write_timeout(Some(rem));
    let mut deadline_stream = DeadlineTcpStream {
        inner: tcp,
        deadline,
    };

    if parsed.scheme == "https" {
        let server_name = ServerName::try_from(parsed.host.clone()).map_err(|_| {
            FetchError::Data(format!("invalid TLS server name ({redacted})"))
        })?;
        let conn = rustls::ClientConnection::new(tls_client_config(), server_name)
            .map_err(|e| FetchError::Transport(format!("TLSError: {e} ({redacted})")))?;
        let mut tls_stream = rustls::StreamOwned::new(conn, deadline_stream);
        exchange_http_json(&mut tls_stream, &parsed, max_bytes, Some(deadline))
    } else {
        exchange_http_json(&mut deadline_stream, &parsed, max_bytes, Some(deadline))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::os::unix::net::UnixStream;
    use std::thread;

    fn run_wire_test(url: &str, raw_response: Vec<u8>) -> Result<Value, FetchError> {
        let parsed = parse_upstream_url(url).unwrap();
        let (mut client, mut server) = UnixStream::pair().unwrap();
        let handle = thread::spawn(move || {
            let mut req_buf = [0u8; 4096];
            let _ = server.read(&mut req_buf);
            let _ = server.write_all(&raw_response);
            let _ = server.flush();
        });
        let res = exchange_http_json(
            &mut client,
            &parsed,
            MAX_RESPONSE_BYTES,
            Some(Instant::now() + Duration::from_secs(5)),
        );
        drop(client);
        let _ = handle.join();
        res
    }

    #[test]
    fn parses_content_length_chunked_and_eof_json_responses() {
        let body = b"{\"unix_seconds\":[1767000000],\"ren_share\":[82.4]}";
        let cl_resp = format!(
            "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n",
            body.len()
        );
        let mut raw = cl_resp.into_bytes();
        raw.extend_from_slice(body);
        let v = run_wire_test("http://127.0.0.1:9999/energy-charts", raw).unwrap();
        assert_eq!(v["ren_share"][0], 82.4);

        // Chunked transfer encoding.
        let chunked = b"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n10\r\n{\"pvPower\": 500,\r\n12\r\n\"homePower\": 120}\n\r\n0\r\n\r\n".to_vec();
        let vc = run_wire_test("http://127.0.0.1:7070/api/state", chunked).unwrap();
        assert_eq!(vc["pvPower"], 500);
        assert_eq!(vc["homePower"], 120);

        // EOF-delimited body (no Content-Length).
        let eof_resp = b"HTTP/1.0 200 OK\r\n\r\n{\"ok\":true}".to_vec();
        let ve = run_wire_test("http://127.0.0.1:9999/x", eof_resp).unwrap();
        assert_eq!(ve["ok"], true);
    }

    #[test]
    fn rejects_redirects_oversize_nan_bad_utf8_and_redacts_secrets() {
        // 302 redirect rejected without leaking credentials or query string.
        let redir = b"HTTP/1.1 302 Found\r\nLocation: /other\r\nContent-Length: 0\r\n\r\n".to_vec();
        let err = run_wire_test(
            "http://user:secret@127.0.0.1:9999/redirect?api_key=leak",
            redir,
        )
        .unwrap_err();
        assert!(matches!(err, FetchError::Transport(_)));
        let msg = err.to_string();
        assert!(msg.contains("302"));
        assert!(!msg.contains("secret"));
        assert!(!msg.contains("leak"));

        // 404 rejected without leaking secrets.
        let not_found = b"HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n".to_vec();
        let err_404 = run_wire_test(
            "http://user:secret@127.0.0.1:9999/missing?token=topsecret",
            not_found,
        )
        .unwrap_err();
        assert!(matches!(err_404, FetchError::Transport(_)));
        assert!(!err_404.to_string().contains("secret"));
        assert!(!err_404.to_string().contains("topsecret"));

        // Oversize > 2 MiB rejected immediately as Data error.
        let oversize = format!(
            "HTTP/1.1 200 OK\r\nContent-Length: {}\r\n\r\n{{}}",
            MAX_RESPONSE_BYTES + 64
        )
        .into_bytes();
        let err_big = run_wire_test("http://127.0.0.1:9999/oversize", oversize).unwrap_err();
        assert!(matches!(err_big, FetchError::Data(_)));

        // Non-finite NaN JSON rejected as Data error.
        let nan_body = b"{\"unix_seconds\":[1767000000],\"ren_share\":[NaN]}";
        let mut nan_resp = format!(
            "HTTP/1.1 200 OK\r\nContent-Length: {}\r\n\r\n",
            nan_body.len()
        )
        .into_bytes();
        nan_resp.extend_from_slice(nan_body);
        let err_nan = run_wire_test("http://127.0.0.1:9999/nan", nan_resp).unwrap_err();
        assert!(matches!(err_nan, FetchError::Data(_)));

        // Bad UTF-8 rejected as Data error.
        let mut utf8_resp = b"HTTP/1.1 200 OK\r\nContent-Length: 3\r\n\r\n".to_vec();
        utf8_resp.extend_from_slice(&[0xff, 0xfe, 0xfd]);
        let err_utf8 = run_wire_test("http://127.0.0.1:9999/bad-utf8", utf8_resp).unwrap_err();
        assert!(matches!(err_utf8, FetchError::Data(_)));
    }
}
