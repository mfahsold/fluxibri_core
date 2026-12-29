//! Bare-metal loopback HTTP/1.1 server for `/energy` and `/healthz`.

use serde_json::{json, Value};
use std::io::{self, Read, Write};
use std::net::{SocketAddr, TcpListener};
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::Arc;
use std::thread;
use std::time::Duration;

use crate::cache::GridEnergyCache;

const MAX_REQUEST_HEADER_BYTES: usize = 16 * 1024;
const MAX_CONCURRENT_CONNS: usize = 32;

fn reason_phrase(status: u16) -> &'static str {
    match status {
        200 => "OK",
        400 => "Bad Request",
        404 => "Not Found",
        405 => "Method Not Allowed",
        503 => "Service Unavailable",
        _ => "Error",
    }
}

fn write_json_response<W: Write>(
    writer: &mut W,
    status: u16,
    payload: &Value,
    head_only: bool,
    extra_header: Option<&str>,
) -> io::Result<()> {
    let body = serde_json::to_vec(payload).unwrap_or_else(|_| b"{}".to_vec());
    let mut header = format!(
        "HTTP/1.1 {} {}\r\nContent-Type: application/json\r\nCache-Control: no-store\r\nContent-Length: {}\r\nConnection: close\r\n",
        status,
        reason_phrase(status),
        body.len()
    );
    if let Some(extra) = extra_header {
        header.push_str(extra);
        header.push_str("\r\n");
    }
    header.push_str("\r\n");
    writer.write_all(header.as_bytes())?;
    if !head_only {
        writer.write_all(&body)?;
    }
    writer.flush()
}

fn read_request_line<R: Read>(reader: &mut R) -> io::Result<Option<(String, String)>> {
    let mut buf = Vec::with_capacity(512);
    let mut tmp = [0u8; 512];
    loop {
        if buf.windows(4).any(|w| w == b"\r\n\r\n") || buf.windows(2).any(|w| w == b"\n\n") {
            break;
        }
        if buf.len() >= MAX_REQUEST_HEADER_BYTES {
            return Err(io::Error::new(
                io::ErrorKind::InvalidData,
                "request headers exceed limit",
            ));
        }
        match reader.read(&mut tmp) {
            Ok(0) => {
                if buf.is_empty() {
                    return Ok(None);
                }
                break;
            }
            Ok(n) => buf.extend_from_slice(&tmp[..n]),
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(e) => return Err(e),
        }
    }

    let first_line_end = buf
        .iter()
        .position(|&b| b == b'\n')
        .unwrap_or(buf.len());
    let first_line = &buf[..first_line_end];
    let first_line = first_line.strip_suffix(b"\r").unwrap_or(first_line);
    let line_str = std::str::from_utf8(first_line)
        .map_err(|_| io::Error::new(io::ErrorKind::InvalidData, "non-UTF8 request line"))?;
    let mut parts = line_str.split_whitespace();
    let method = parts
        .next()
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidData, "missing method"))?;
    let target = parts
        .next()
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidData, "missing target"))?;
    let version = parts
        .next()
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidData, "missing version"))?;
    if !version.starts_with("HTTP/1.") {
        return Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "unsupported HTTP version",
        ));
    }
    Ok(Some((method.to_string(), target.to_string())))
}

/// Extract clean path component (stripping query string and fragment).
fn normalize_request_path(target: &str) -> &str {
    let without_frag = target.split('#').next().unwrap_or(target);
    without_frag.split('?').next().unwrap_or(without_frag)
}

/// Handle one HTTP/1.1 connection over any `Read + Write` stream (usable with TCP or `UnixStream`).
pub fn handle_connection<S: Read + Write>(stream: &mut S, cache: &GridEnergyCache) {
    let parsed = match read_request_line(stream) {
        Ok(Some(req)) => req,
        Ok(None) => return,
        Err(_) => {
            let _ = write_json_response(stream, 400, &json!({"error": "bad_request"}), false, None);
            return;
        }
    };

    let (method, target) = parsed;
    let head_only = match method.as_str() {
        "GET" => false,
        "HEAD" => true,
        _ => {
            let _ = write_json_response(
                stream,
                405,
                &json!({"error": "method_not_allowed"}),
                false,
                Some("Allow: GET, HEAD"),
            );
            return;
        }
    };

    let path = normalize_request_path(&target);
    match path {
        "/healthz" => {
            let payload = cache
                .health(None)
                .unwrap_or_else(|_| json!({"ok": false, "has_fresh_snapshot": false}));
            let _ = write_json_response(stream, 200, &payload, head_only, None);
        }
        "/energy" => match cache.snapshot(None) {
            Ok((Some(snap), _errors)) => {
                let _ = write_json_response(stream, 200, &snap.to_json(), head_only, None);
            }
            _ => {
                let _ = write_json_response(
                    stream,
                    503,
                    &json!({"error": "stale_upstream"}),
                    head_only,
                    None,
                );
            }
        },
        _ => {
            let _ = write_json_response(
                stream,
                404,
                &json!({"error": "not_found"}),
                head_only,
                None,
            );
        }
    }
}

pub fn bind_listener(host: &str, port: u16) -> io::Result<(TcpListener, SocketAddr)> {
    let listener = TcpListener::bind((host, port))?;
    let addr = listener.local_addr()?;
    Ok((listener, addr))
}

struct ActiveGuard(Arc<AtomicUsize>);

impl Drop for ActiveGuard {
    fn drop(&mut self) {
        self.0.fetch_sub(1, Ordering::SeqCst);
    }
}

/// Serve incoming connections until `stop` becomes `true`.
pub fn serve_loop(
    listener: TcpListener,
    cache: Arc<GridEnergyCache>,
    stop: Arc<AtomicBool>,
) -> io::Result<()> {
    listener.set_nonblocking(true)?;
    let active = Arc::new(AtomicUsize::new(0));
    let conn_timeout = Duration::from_secs_f64((cache.timeout_s + 5.0).max(5.0));

    while !stop.load(Ordering::Relaxed) {
        match listener.accept() {
            Ok((mut stream, _peer)) => {
                let _ = stream.set_nonblocking(false);
                let _ = stream.set_read_timeout(Some(Duration::from_secs(5)));
                let _ = stream.set_write_timeout(Some(conn_timeout));

                let prev = active.fetch_add(1, Ordering::SeqCst);
                if prev >= MAX_CONCURRENT_CONNS {
                    active.fetch_sub(1, Ordering::SeqCst);
                    let _ = write_json_response(
                        &mut stream,
                        503,
                        &json!({"error": "stale_upstream"}),
                        false,
                        None,
                    );
                    continue;
                }

                let cache_clone = cache.clone();
                let guard = ActiveGuard(active.clone());
                let _ = thread::Builder::new()
                    .name("energy-http".to_string())
                    .spawn(move || {
                        let _guard = guard;
                        handle_connection(&mut stream, &cache_clone);
                    });
            }
            Err(e) if e.kind() == io::ErrorKind::WouldBlock => {
                thread::sleep(Duration::from_millis(25));
            }
            Err(e) if e.kind() == io::ErrorKind::Interrupted => continue,
            Err(e) => return Err(e),
        }
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::cache::{FetcherFn, SourceKind, SourceSpec};
    use crate::http_client::FetchError;
    use std::collections::BTreeMap;
    use std::os::unix::net::UnixStream;
    use std::sync::Mutex;

    const NOW: f64 = 1_767_000_000.0;

    fn dispatch(
        cache: &GridEnergyCache,
        method: &str,
        path: &str,
    ) -> (u16, BTreeMap<String, String>, Option<Value>) {
        let (mut server_sock, mut client_sock) = UnixStream::pair().unwrap();
        let req = format!("{method} {path} HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n");
        client_sock.write_all(req.as_bytes()).unwrap();
        handle_connection(&mut server_sock, cache);
        drop(server_sock);

        let mut raw = Vec::new();
        client_sock.read_to_end(&mut raw).unwrap();
        let sep = raw.windows(4).position(|w| w == b"\r\n\r\n").unwrap();
        let head = std::str::from_utf8(&raw[..sep]).unwrap();
        let body_bytes = &raw[sep + 4..];

        let mut lines = head.split("\r\n");
        let status_line = lines.next().unwrap();
        let status: u16 = status_line.split_whitespace().nth(1).unwrap().parse().unwrap();
        let mut headers = BTreeMap::new();
        for line in lines {
            if let Some((k, v)) = line.split_once(':') {
                headers.insert(k.trim().to_ascii_lowercase(), v.trim().to_string());
            }
        }
        let body = if body_bytes.is_empty() {
            None
        } else {
            Some(serde_json::from_slice(body_bytes).unwrap())
        };
        (status, headers, body)
    }

    #[test]
    fn wire_http_energy_healthz_head_404_405_and_503_evcc_protection() {
        let now = Arc::new(Mutex::new(NOW));
        let evcc_bad = Arc::new(AtomicBool::new(false));

        let evcc_bad_f = evcc_bad.clone();
        let fetcher: FetcherFn = Arc::new(move |url, _| {
            if url.ends_with("/evcc") {
                if evcc_bad_f.load(Ordering::SeqCst) {
                    return Err(FetchError::Data("JSONDecodeError".into()));
                }
                return Ok(json!({
                    "pvPower": 0.0,
                    "homePower": 120.0,
                    "batterySoc": 0.0,
                    "batteryPower": 0.0,
                    "tariffGrid": 0.18,
                    "tariffCo2": 95.0
                }));
            }
            if url.ends_with("/ec") {
                return Ok(json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [79.0, 82.4]}));
            }
            Ok(json!({
                "data": [{
                    "start_timestamp": ((NOW - 600.0) * 1000.0) as i64,
                    "end_timestamp": ((NOW + 3000.0) * 1000.0) as i64,
                    "marketprice": -12.0,
                    "unit": "Eur/MWh"
                }]
            }))
        });

        let now_clk = now.clone();
        let cache = GridEnergyCache::new(
            vec![
                SourceSpec::single(SourceKind::Evcc, "http://127.0.0.1:9999/evcc"),
                SourceSpec::single(SourceKind::EnergyCharts, "http://127.0.0.1:9999/ec"),
                SourceSpec::single(SourceKind::Awattar, "http://127.0.0.1:9999/aw"),
            ],
            60.0,
            900.0,
            2.0,
            120.0,
            fetcher,
            Arc::new(move || *now_clk.lock().unwrap()),
        )
        .unwrap();

        // Passive /healthz starts cold.
        let (st, hdrs, body) = dispatch(&cache, "GET", "/healthz");
        assert_eq!(st, 200);
        assert_eq!(hdrs["cache-control"], "no-store");
        assert_eq!(body.as_ref().unwrap()["ok"], true);
        assert_eq!(body.as_ref().unwrap()["has_fresh_snapshot"], false);

        // GET /energy returns merged v2 snapshot.
        let (st, hdrs, body) = dispatch(&cache, "GET", "/energy?ignored=1");
        assert_eq!(st, 200);
        assert_eq!(hdrs["content-type"], "application/json");
        assert_eq!(
            body.unwrap(),
            json!({
                "pv_w": 0.0,
                "load_w": 120.0,
                "battery_soc": 0.0,
                "battery_charge_w": 0.0,
                "grid_renewable_pct": 82.4,
                "grid_co2_g_kwh": 95.0,
                "surplus_price_eur_kwh": -0.012,
                "price_eur_kwh": 0.18,
                "ts": NOW as i64
            })
        );

        // HEAD /energy has non-zero Content-Length and empty body.
        let (st, hdrs, body) = dispatch(&cache, "HEAD", "/energy");
        assert_eq!(st, 200);
        assert!(hdrs["content-length"].parse::<usize>().unwrap() > 0);
        assert!(body.is_none());

        // /healthz now reports fresh snapshot.
        let (st, _, body) = dispatch(&cache, "GET", "/healthz");
        assert_eq!(st, 200);
        assert_eq!(body.as_ref().unwrap()["has_fresh_snapshot"], true);
        assert_eq!(body.as_ref().unwrap()["snapshot_age_s"], 0.0);

        // 404 and 405.
        let (st, _, body) = dispatch(&cache, "GET", "/missing");
        assert_eq!(st, 404);
        assert_eq!(body.unwrap(), json!({"error": "not_found"}));

        let (st, hdrs, body) = dispatch(&cache, "POST", "/energy");
        assert_eq!(st, 405);
        assert_eq!(hdrs["allow"], "GET, HEAD");
        assert_eq!(body.unwrap(), json!({"error": "method_not_allowed"}));

        // evcc corrupts -> HTTP 503 stale_upstream (never omits grid_co2_g_kwh).
        evcc_bad.store(true, Ordering::SeqCst);
        *now.lock().unwrap() = NOW + 61.0;
        let (st, _, body) = dispatch(&cache, "GET", "/energy");
        assert_eq!(st, 503);
        assert_eq!(body.unwrap(), json!({"error": "stale_upstream"}));

        let (st, _, health) = dispatch(&cache, "GET", "/healthz");
        assert_eq!(st, 200);
        assert_eq!(health.as_ref().unwrap()["has_fresh_snapshot"], false);
        assert_eq!(health.as_ref().unwrap()["source_states"]["evcc"], "error");
    }

    #[test]
    fn ephemeral_loopback_tcp_if_permitted_by_sandbox() {
        let listener = match bind_listener("127.0.0.1", 0) {
            Ok((l, _)) => l,
            Err(e) if e.kind() == io::ErrorKind::PermissionDenied => return,
            Err(e) => panic!("unexpected bind error: {e}"),
        };
        let addr = listener.local_addr().unwrap();
        let cache = Arc::new(
            GridEnergyCache::new(
                vec![SourceSpec::single(
                    SourceKind::EnergyCharts,
                    "http://127.0.0.1:9999/ec",
                )],
                300.0,
                900.0,
                2.0,
                120.0,
                Arc::new(|_, _| Ok(json!({"unix_seconds": [NOW], "ren_share": [82.4]}))),
                Arc::new(|| NOW),
            )
            .unwrap(),
        );
        let stop = Arc::new(AtomicBool::new(false));
        let stop_srv = stop.clone();
        let cache_srv = cache.clone();
        let handle = thread::spawn(move || {
            let _ = serve_loop(listener, cache_srv, stop_srv);
        });

        match std::net::TcpStream::connect_timeout(&addr, Duration::from_secs(2)) {
            Ok(mut client) => {
                client
                    .write_all(b"GET /energy HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n")
                    .unwrap();
                let mut raw = Vec::new();
                client.read_to_end(&mut raw).unwrap();
                let text = String::from_utf8_lossy(&raw);
                assert!(text.starts_with("HTTP/1.1 200 OK\r\n"));
                assert!(text.contains("\"grid_renewable_pct\":82.4"));
            }
            Err(e) if e.kind() == io::ErrorKind::PermissionDenied => {}
            Err(e) => panic!("unexpected connect error: {e}"),
        }

        stop.store(true, Ordering::SeqCst);
        let _ = handle.join();
    }
}
