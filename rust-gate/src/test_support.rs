//! Shared HTTP stub server, deterministic sampler fetcher, and config builders
//! for binary unit tests.

use crate::inventory::ActiveRequests;
use crate::AppState;
use fluxibri_gate::circuits::Circuits;
use fluxibri_gate::config::{self, GateConfig};
use fluxibri_gate::fleet::LatencyTracker;
use fluxibri_gate::meter::{ChannelLedger, EnergyMeter};
use fluxibri_gate::reservations::Reservations;
use fluxibri_gate::sampler::Sampler;
use fluxibri_gate::warm_probe::WarmProbe;
use serde_json::{json, Value};
use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::Duration;

pub(crate) fn state(config: GateConfig) -> AppState {
    let sampler = Arc::new(Sampler::with_fetcher(
        config.energy_endpoint.clone(),
        config.energy_timeout,
        config.energy_ttl,
        config.energy_stale_max,
        config.policy.clone(),
        Box::new(fluxibri_gate::sampler::HttpFetcher::new()),
    ));
    let client = reqwest::Client::builder()
        .no_proxy()
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .unwrap_or_else(|_| reqwest::Client::new());
    AppState {
        config,
        circuits: Arc::new(Circuits::new(3, 30.0)),
        sampler,
        energy: Arc::new(EnergyMeter::default()),
        reservations: Arc::new(Reservations::new()),
        ledger: Arc::new(ChannelLedger::default()),
        latencies: Arc::new(LatencyTracker::default()),
        wanted: Arc::new(Mutex::new(HashMap::new())),
        active: Arc::new(ActiveRequests::default()),
        client,
        warm_probe: Arc::new(WarmProbe::new()),
        production: false,
    }
}

#[derive(Clone, Debug)]
pub(crate) struct Captured {
    pub(crate) method: String,
    pub(crate) path: String,
    pub(crate) headers: HashMap<String, String>,
    pub(crate) body: Vec<u8>,
}

pub(crate) struct StubReply {
    pub(crate) status: u16,
    pub(crate) headers: Vec<(String, String)>,
    pub(crate) body: Vec<u8>,
}

pub(crate) struct StubServer {
    base: String,
    requests: Arc<Mutex<Vec<Captured>>>,
    stop: Arc<AtomicBool>,
    handle: Option<thread::JoinHandle<()>>,
}

impl StubServer {
    pub(crate) fn start<F>(handler: F) -> Self
    where
        F: Fn(&Captured) -> StubReply + Send + Sync + 'static,
    {
        use std::net::TcpListener;

        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        listener.set_nonblocking(true).unwrap();
        let address = listener.local_addr().unwrap();
        let requests = Arc::new(Mutex::new(Vec::new()));
        let stop = Arc::new(AtomicBool::new(false));
        let handler = Arc::new(handler);
        let thread_requests = requests.clone();
        let thread_stop = stop.clone();
        let handle = thread::spawn(move || {
            while !thread_stop.load(Ordering::Relaxed) {
                match listener.accept() {
                    Ok((stream, _)) => {
                        let handler = handler.clone();
                        let requests = thread_requests.clone();
                        thread::spawn(move || {
                            handle_stub_connection(stream, handler, requests);
                        });
                    }
                    Err(error) if error.kind() == std::io::ErrorKind::WouldBlock => {
                        thread::sleep(Duration::from_millis(5));
                    }
                    Err(_) => break,
                }
            }
        });
        StubServer {
            base: format!("http://127.0.0.1:{}", address.port()),
            requests,
            stop,
            handle: Some(handle),
        }
    }

    pub(crate) fn url(&self) -> String {
        self.base.clone()
    }

    pub(crate) fn requests(&self) -> Vec<Captured> {
        self.requests.lock().unwrap().clone()
    }
}

impl Drop for StubServer {
    fn drop(&mut self) {
        self.stop.store(true, Ordering::Relaxed);
        if let Some(handle) = self.handle.take() {
            let _ = handle.join();
        }
    }
}

fn handle_stub_connection<F>(
    mut stream: std::net::TcpStream,
    handler: Arc<F>,
    requests: Arc<Mutex<Vec<Captured>>>,
) where
    F: Fn(&Captured) -> StubReply + Send + Sync + 'static,
{
    use std::io::{Read, Write};

    // On Unix an accepted socket inherits O_NONBLOCK from the listener;
    // reset it so the stub handler waits for the request deterministically.
    let _ = stream.set_nonblocking(false);
    let _ = stream.set_read_timeout(Some(Duration::from_secs(5)));
    let mut raw = Vec::new();
    let mut buffer = [0u8; 4096];
    let header_end = loop {
        match stream.read(&mut buffer) {
            Ok(0) => return,
            Ok(count) => {
                raw.extend_from_slice(&buffer[..count]);
                if let Some(position) = raw.windows(4).position(|window| window == b"\r\n\r\n") {
                    break position + 4;
                }
            }
            Err(_) => return,
        }
    };
    let head = String::from_utf8_lossy(&raw[..header_end]).to_string();
    let mut lines = head.split("\r\n");
    let request_line = match lines.next() {
        Some(line) => line,
        None => return,
    };
    let mut parts = request_line.split_whitespace();
    let method = parts.next().unwrap_or("").to_string();
    let path = parts.next().unwrap_or("").to_string();
    let mut headers = HashMap::new();
    let mut content_length = 0usize;
    for line in lines {
        if let Some((key, value)) = line.split_once(':') {
            let key = key.trim().to_ascii_lowercase();
            let value = value.trim().to_string();
            if key == "content-length" {
                content_length = value.parse().unwrap_or(0);
            }
            headers.insert(key, value);
        }
    }
    let body_start = header_end;
    while raw.len() < body_start + content_length {
        match stream.read(&mut buffer) {
            Ok(0) => break,
            Ok(count) => raw.extend_from_slice(&buffer[..count]),
            Err(_) => break,
        }
    }
    let body = if raw.len() >= body_start + content_length {
        raw[body_start..body_start + content_length].to_vec()
    } else {
        raw[body_start..].to_vec()
    };
    let captured = Captured {
        method,
        path,
        headers,
        body,
    };
    requests.lock().unwrap().push(captured.clone());
    let reply = handler(&captured);
    let reason = match reply.status {
        200 => "OK",
        400 => "Bad Request",
        429 => "Too Many Requests",
        500 => "Internal Server Error",
        502 => "Bad Gateway",
        503 => "Service Unavailable",
        _ => "OK",
    };
    let mut head = format!(
        "HTTP/1.1 {} {}\r\nContent-Length: {}\r\nConnection: close\r\n",
        reply.status,
        reason,
        reply.body.len()
    );
    for (key, value) in &reply.headers {
        head.push_str(&format!("{}: {}\r\n", key, value));
    }
    head.push_str("\r\n");
    let _ = stream.write_all(head.as_bytes());
    let _ = stream.write_all(&reply.body);
    let _ = stream.flush();
}

pub(crate) fn json_reply(status: u16, body: Value) -> StubReply {
    StubReply {
        status,
        headers: vec![("Content-Type".into(), "application/json".into())],
        body: serde_json::to_vec(&body).unwrap(),
    }
}

pub(crate) fn proxy_config(extra: &[(&str, &str)], channel_base: &str) -> GateConfig {
    let channels = json!({
        "text": {
            "base": channel_base,
            "capability": "text",
            "draw_w": 20,
            "max_inflight": 1,
            "models": ["tiny"],
        }
    });
    let mut pairs = vec![
        ("POWERGATE_MODE".to_string(), "off".to_string()),
        ("CHANNELS_JSON".to_string(), channels.to_string()),
        ("MODEL_SMALL".to_string(), "text:tiny".to_string()),
        ("MODEL_LARGE".to_string(), "text:tiny".to_string()),
    ];
    for (key, value) in extra {
        pairs.push((key.to_string(), value.to_string()));
    }
    config::config_from_pairs(&pairs).unwrap()
}

pub(crate) fn chat_policy_json() -> String {
    json!({
        "reserve_w": 0.0,
        "small_threshold_w": 100.0,
        "large_threshold_w": 400.0,
        "batch_threshold_w": 900.0,
        "small_max_tokens": 256,
        "large_max_tokens": 512,
        "batch_max_tokens": 1024,
    })
    .to_string()
}

struct StaticFetcher {
    payload: Arc<Mutex<Result<Vec<u8>, String>>>,
    calls: Arc<AtomicUsize>,
}

impl fluxibri_gate::sampler::Fetcher for StaticFetcher {
    fn fetch<'a>(
        &'a self,
        _url: &'a str,
        _timeout_s: f64,
    ) -> fluxibri_gate::sampler::FetchFuture<'a> {
        self.calls.fetch_add(1, Ordering::SeqCst);
        let reply = self.payload.lock().unwrap().clone();
        Box::pin(async move { reply })
    }
}

pub(crate) fn state_with_static_fetcher(
    config: GateConfig,
    payload: Arc<Mutex<Result<Vec<u8>, String>>>,
) -> (AppState, Arc<AtomicUsize>) {
    let calls = Arc::new(AtomicUsize::new(0));
    let mut st = state(config.clone());
    st.sampler = Arc::new(Sampler::with_fetcher(
        config.energy_endpoint,
        config.energy_timeout,
        config.energy_ttl,
        config.energy_stale_max,
        config.policy,
        Box::new(StaticFetcher {
            payload,
            calls: calls.clone(),
        }),
    ));
    (st, calls)
}
