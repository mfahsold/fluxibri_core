//! Read-only warm-state probes for on-demand workers.
//!
//! A probe is a plain HTTP GET to the channel origin's `/healthz`. It never
//! starts, stops or wakes a backend. Answers are cached briefly so repeated
//! decisions do not stampede a sleeping node.

use reqwest::Client;
use serde_json::Value;
use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant};

/// Per-request probe timeout, mirroring the Python WarmProbe default.
pub const WARM_PROBE_TIMEOUT: Duration = Duration::from_millis(500);
/// Answer cache TTL, mirroring the Python WarmProbe default.
pub const WARM_PROBE_CACHE_S: Duration = Duration::from_secs(1);
/// Maximum `/healthz` body bytes read by a warm probe, mirroring `powergate/server.py`.
pub const MAX_WARM_PROBE_BODY_BYTES: usize = 4096;

pub struct WarmProbe {
    client: Client,
    timeout: Duration,
    cache_s: Duration,
    cache: Mutex<HashMap<String, (Instant, bool)>>,
}

impl Default for WarmProbe {
    fn default() -> Self {
        Self::new()
    }
}

impl WarmProbe {
    pub fn new() -> Self {
        Self::with_timing(WARM_PROBE_TIMEOUT, WARM_PROBE_CACHE_S)
    }

    pub fn with_timing(timeout: Duration, cache_s: Duration) -> Self {
        WarmProbe {
            client: Client::builder()
                .no_proxy()
                .redirect(reqwest::redirect::Policy::none())
                .build()
                .unwrap_or_else(|_| Client::new()),
            timeout,
            cache_s,
            cache: Mutex::new(HashMap::new()),
        }
    }

    /// Channel-aware warm state: a non-on-demand channel is always warm.
    pub async fn channel_running(&self, base: &str, on_demand: bool) -> bool {
        if !on_demand {
            return true;
        }
        self.running(base).await
    }

    /// Probe the channel origin's `/healthz` and cache the answer.
    pub async fn running(&self, base: &str) -> bool {
        if let Some(cached) = self.cached(base) {
            return cached;
        }
        let running = self.probe(base).await;
        self.remember(base, running);
        running
    }

    fn cached(&self, base: &str) -> Option<bool> {
        let cache = self.cache.lock().ok()?;
        let now = Instant::now();
        let entry = cache.get(base)?;
        if now.duration_since(entry.0) < self.cache_s {
            return Some(entry.1);
        }
        None
    }

    fn remember(&self, base: &str, running: bool) {
        if let Ok(mut cache) = self.cache.lock() {
            cache.insert(base.to_string(), (Instant::now(), running));
        }
    }

    async fn probe(&self, base: &str) -> bool {
        let Ok(mut url) = reqwest::Url::parse(base) else {
            return false;
        };
        url.set_path("/healthz");
        let Ok(mut response) = self.client.get(url).timeout(self.timeout).send().await else {
            return false;
        };
        if !response.status().is_success() {
            return false;
        }
        let mut raw = Vec::new();
        loop {
            match response.chunk().await {
                Ok(Some(chunk)) => {
                    let remaining = (MAX_WARM_PROBE_BODY_BYTES + 1).saturating_sub(raw.len());
                    let take = chunk.len().min(remaining);
                    raw.extend_from_slice(&chunk[..take]);
                    if raw.len() > MAX_WARM_PROBE_BODY_BYTES || take < chunk.len() {
                        return false;
                    }
                }
                Ok(None) => break,
                Err(_) => return false,
            }
        }
        match serde_json::from_slice::<Value>(&raw) {
            Ok(Value::Object(object)) => object
                .get("backend_running")
                .and_then(Value::as_bool)
                .unwrap_or(false),
            _ => false,
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::{Read, Write};
    use std::net::TcpListener;
    use std::sync::atomic::{AtomicUsize, Ordering};
    use std::sync::Arc;

    fn stub_healthz(responses: Vec<&'static str>) -> (String, Arc<AtomicUsize>) {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let port = listener.local_addr().unwrap().port();
        let hits = Arc::new(AtomicUsize::new(0));
        let hits_clone = Arc::clone(&hits);
        std::thread::spawn(move || {
            for reply in responses {
                let Ok((mut stream, _)) = listener.accept() else {
                    break;
                };
                hits_clone.fetch_add(1, Ordering::SeqCst);
                let mut buf = [0u8; 1024];
                let _ = stream.read(&mut buf);
                let _ = stream.write_all(reply.as_bytes());
                let _ = stream.flush();
            }
        });
        (format!("http://127.0.0.1:{port}/v1"), hits)
    }

    #[tokio::test]
    async fn resident_channel_is_warm_without_network_probe() {
        let probe = WarmProbe::new();
        assert!(probe.channel_running("http://127.0.0.1:9/v1", false).await);
    }

    #[tokio::test]
    async fn caches_warm_reply_and_fails_closed_on_bad_healthz() {
        let (base, hits) = stub_healthz(vec![
            "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 24\r\n\r\n{\"backend_running\":true}",
            "HTTP/1.1 503 Service Unavailable\r\nContent-Length: 2\r\n\r\n{}",
        ]);
        let probe = WarmProbe::with_timing(Duration::from_millis(250), Duration::from_millis(60));
        assert!(probe.channel_running(&base, true).await);
        assert!(probe.channel_running(&base, true).await);
        assert_eq!(hits.load(Ordering::SeqCst), 1);

        tokio::time::sleep(Duration::from_millis(80)).await;
        assert!(!probe.channel_running(&base, true).await);
        assert_eq!(hits.load(Ordering::SeqCst), 2);
    }

    #[tokio::test]
    async fn unreachable_or_malformed_url_fails_closed() {
        let probe = WarmProbe::with_timing(Duration::from_millis(80), Duration::from_millis(10));
        assert!(!probe.channel_running("http://127.0.0.1:9/v1", true).await);
        assert!(!probe.channel_running("not a url", true).await);
    }

    #[tokio::test]
    async fn redirect_and_oversized_healthz_fail_closed() {
        let (redirect_base, redirect_hits) = stub_healthz(vec![
            "HTTP/1.1 302 Found\r\nLocation: http://127.0.0.1:9/other\r\nContent-Length: 0\r\n\r\n",
        ]);
        let probe = WarmProbe::with_timing(Duration::from_millis(250), Duration::from_millis(10));
        assert!(!probe.channel_running(&redirect_base, true).await);
        assert_eq!(redirect_hits.load(Ordering::SeqCst), 1);

        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let port = listener.local_addr().unwrap().port();
        std::thread::spawn(move || {
            if let Ok((mut stream, _)) = listener.accept() {
                let mut buf = [0u8; 1024];
                let _ = stream.read(&mut buf);
                let padding = " ".repeat(MAX_WARM_PROBE_BODY_BYTES + 128);
                let body = format!("{{\"backend_running\":true,{}\"pad\":\"x\"}}", padding);
                let header = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n",
                    body.len()
                );
                let _ = stream.write_all(header.as_bytes());
                let _ = stream.write_all(body.as_bytes());
                let _ = stream.flush();
            }
        });
        assert!(!probe
            .channel_running(&format!("http://127.0.0.1:{port}/v1"), true)
            .await);
    }
}
