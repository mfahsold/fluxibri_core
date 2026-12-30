//! Plant snapshot sampler with freshness and trend history.
//!
//! Plant exporter telemetry sampler. Fetches the configured
//! exporter, caches the reading for `ENERGY_TTL`, and marks old, invalid or
//! non-monotonic samples stale so the gate fails closed.

use crate::forecast::{estimate, Trend, TREND_RETENTION_S};
use crate::policy::{surplus_w, Policy, Signals};
use crate::telemetry::{sample_timestamp, signals_from};
use serde_json::Value;
use std::collections::VecDeque;
use std::future::Future;
use std::pin::Pin;
use std::sync::OnceLock;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};
use tokio::sync::Mutex;

#[derive(Clone, Debug)]
pub struct PowerReading {
    pub signals: Signals,
    pub age: Option<f64>,
    pub error: String,
    pub stale: bool,
    pub source: String,
}

impl PowerReading {
    /// Development bypass: enough sun for any allowed request, no exporter.
    pub fn development() -> Self {
        PowerReading {
            signals: Signals {
                pv_w: 10_000.0,
                load_w: 0.0,
                ..Signals::default()
            },
            age: Some(0.0),
            error: String::new(),
            stale: false,
            source: "development".into(),
        }
    }
}

pub type FetchFuture<'a> = Pin<Box<dyn Future<Output = Result<Vec<u8>, String>> + Send + 'a>>;

/// HTTP transport seam so tests can feed exporter payloads deterministically.
pub trait Fetcher: Send + Sync {
    fn fetch<'a>(&'a self, url: &'a str, timeout_s: f64) -> FetchFuture<'a>;
}

/// Maximum telemetry response body size read from the energy exporter.
pub const MAX_TELEMETRY_BODY_BYTES: usize = 256 * 1024;

#[derive(Clone)]
pub struct HttpFetcher {
    client: reqwest::Client,
}

impl Default for HttpFetcher {
    fn default() -> Self {
        Self::new()
    }
}

fn redact_url_for_error(raw: &str) -> String {
    let Ok(mut parsed) = reqwest::Url::parse(raw) else {
        return "<invalid-url>".into();
    };
    let _ = parsed.set_username("");
    let _ = parsed.set_password(None);
    parsed.set_query(None);
    parsed.set_fragment(None);
    parsed.to_string()
}

fn format_fetch_error(error: reqwest::Error, redacted_url: &str) -> String {
    format!("{} ({redacted_url})", error.without_url())
}

impl HttpFetcher {
    pub fn new() -> Self {
        let client = reqwest::Client::builder()
            .no_proxy()
            .redirect(reqwest::redirect::Policy::none())
            .build()
            .unwrap_or_else(|_| reqwest::Client::new());
        HttpFetcher { client }
    }
}

impl Fetcher for HttpFetcher {
    fn fetch<'a>(&'a self, url: &'a str, timeout_s: f64) -> FetchFuture<'a> {
        Box::pin(async move {
            let redacted = redact_url_for_error(url);
            let timeout = Duration::from_secs_f64(timeout_s.max(0.001));
            let mut response = self
                .client
                .get(url)
                .timeout(timeout)
                .send()
                .await
                .map_err(|error| format_fetch_error(error, &redacted))?;
            let status = response.status();
            if status.is_redirection() {
                return Err(format!("exporter returned redirect {status} ({redacted})"));
            }
            if !status.is_success() {
                return Err(format!("exporter returned HTTP {status} ({redacted})"));
            }
            let mut out = Vec::new();
            loop {
                match response.chunk().await {
                    Ok(Some(chunk)) => {
                        if out.len().saturating_add(chunk.len()) > MAX_TELEMETRY_BODY_BYTES {
                            return Err(format!(
                                "exporter response exceeds {} KiB ({redacted})",
                                MAX_TELEMETRY_BODY_BYTES / 1024
                            ));
                        }
                        out.extend_from_slice(&chunk);
                    }
                    Ok(None) => return Ok(out),
                    Err(error) => return Err(format_fetch_error(error, &redacted)),
                }
            }
        })
    }
}

pub fn mono_now() -> f64 {
    static START: OnceLock<Instant> = OnceLock::new();
    START.get_or_init(Instant::now).elapsed().as_secs_f64()
}

pub fn wall_now() -> f64 {
    match SystemTime::now().duration_since(UNIX_EPOCH) {
        Ok(duration) => duration.as_secs_f64(),
        Err(_) => 0.0,
    }
}

struct SamplerState {
    signals: Signals,
    checked_at: Option<f64>,
    sample_at: Option<f64>,
    source_timestamp: Option<f64>,
    source: String,
    last_error: String,
    invalid_sample: bool,
    samples: VecDeque<(f64, f64)>,
}

impl Default for SamplerState {
    fn default() -> Self {
        SamplerState {
            signals: Signals::default(),
            checked_at: None,
            sample_at: None,
            source_timestamp: None,
            source: "unknown".into(),
            last_error: String::new(),
            invalid_sample: false,
            samples: VecDeque::with_capacity(512),
        }
    }
}

impl SamplerState {
    fn apply_body(
        &mut self,
        body: &[u8],
        now: f64,
        wall: f64,
        policy: &Policy,
        ttl: f64,
        stale_max: f64,
    ) {
        type ParsedSample = (Signals, Option<f64>, f64, bool, String, f64);
        let parsed = (|| -> Result<ParsedSample, String> {
            let payload: Value = serde_json::from_slice(body).map_err(|error| error.to_string())?;
            let signals = signals_from(&payload)?;
            let source_time = sample_timestamp(&payload)?;
            let mut source_age = match source_time {
                Some(stamp) => wall - stamp,
                None => 0.0,
            };
            let repeated_source = source_time.is_some() && source_time == self.source_timestamp;
            if let (Some(stamp), Some(previous)) = (source_time, self.source_timestamp) {
                if stamp < previous {
                    return Err("exporter timestamp moved backwards".into());
                }
                if repeated_source {
                    source_age = source_age.max(now - self.sample_at.unwrap_or(now));
                }
            }
            if source_age < -ttl {
                return Err("exporter timestamp is in the future".into());
            }
            if source_age > stale_max {
                return Err("exporter sample is older than ENERGY_STALE_MAX".into());
            }
            let surplus = surplus_w(&signals, policy);
            if !surplus.is_finite() {
                return Err("sample and policy do not yield a finite surplus".into());
            }
            let object = payload.as_object();
            let simulated = object
                .and_then(|map| map.get("source"))
                .and_then(Value::as_str)
                == Some("simulated")
                || object.is_some_and(|map| map.contains_key("sim_clock_s"));
            let source = if simulated { "simulated" } else { "exporter" }.to_string();
            let sample_at = now - source_age.max(0.0);
            Ok((
                signals,
                source_time,
                sample_at,
                repeated_source,
                source,
                surplus,
            ))
        })();
        match parsed {
            Ok((signals, source_time, sample_at, repeated, source, surplus)) => {
                self.signals = signals;
                self.source = source;
                self.source_timestamp = source_time;
                self.sample_at = Some(sample_at);
                self.invalid_sample = false;
                self.last_error.clear();
                let should_record = !repeated
                    && self
                        .samples
                        .back()
                        .is_none_or(|(stamp, _)| sample_at > *stamp);
                if should_record {
                    self.record(sample_at, surplus);
                }
            }
            Err(error) => {
                self.invalid_sample = true;
                self.last_error = error;
            }
        }
    }

    fn record(&mut self, when: f64, surplus: f64) {
        let cutoff = when - TREND_RETENTION_S;
        while self.samples.len() >= 512 {
            self.samples.pop_front();
        }
        self.samples.push_back((when, surplus));
        while self
            .samples
            .front()
            .is_some_and(|(stamp, _)| *stamp < cutoff)
        {
            self.samples.pop_front();
        }
    }

    fn reading(&self, now: f64, stale_max: f64) -> PowerReading {
        let age = self.sample_at.map(|stamp| now - stamp);
        let stale = self.invalid_sample || age.is_none_or(|value| value > stale_max);
        let mut error = self.last_error.clone();
        if stale && error.is_empty() {
            error = "exporter sample is older than ENERGY_STALE_MAX".into();
        }
        PowerReading {
            signals: self.signals.clone(),
            age,
            error,
            stale,
            source: self.source.clone(),
        }
    }
}

pub struct Sampler {
    endpoint: String,
    timeout: f64,
    ttl: f64,
    stale_max: f64,
    policy: Policy,
    fetcher: Box<dyn Fetcher>,
    state: Mutex<SamplerState>,
}

impl Sampler {
    pub fn new(endpoint: String, timeout: f64, ttl: f64, stale_max: f64, policy: Policy) -> Self {
        Self::with_fetcher(
            endpoint,
            timeout,
            ttl,
            stale_max,
            policy,
            Box::new(HttpFetcher::new()),
        )
    }

    pub fn with_fetcher(
        endpoint: String,
        timeout: f64,
        ttl: f64,
        stale_max: f64,
        policy: Policy,
        fetcher: Box<dyn Fetcher>,
    ) -> Self {
        Sampler {
            endpoint,
            timeout,
            ttl,
            stale_max,
            policy,
            fetcher,
            state: Mutex::new(SamplerState::default()),
        }
    }

    pub async fn snapshot(&self) -> PowerReading {
        let mut state = self.state.lock().await;
        let now = mono_now();
        let due = state
            .checked_at
            .is_none_or(|checked| now - checked >= self.ttl);
        if due {
            let fetched = self.fetcher.fetch(&self.endpoint, self.timeout).await;
            let after = mono_now();
            match fetched {
                Ok(body) => state.apply_body(
                    &body,
                    after,
                    wall_now(),
                    &self.policy,
                    self.ttl,
                    self.stale_max,
                ),
                Err(error) => state.last_error = error,
            }
            state.checked_at = Some(after);
        }
        state.reading(mono_now(), self.stale_max)
    }

    pub async fn forecast(&self, threshold: Option<f64>) -> (Trend, Option<f64>, Option<f64>) {
        let state = self.state.lock().await;
        let points: Vec<(f64, f64)> = state.samples.iter().copied().collect();
        drop(state);
        estimate(&points, mono_now(), threshold)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;
    use std::sync::atomic::{AtomicUsize, Ordering};
    use std::sync::Arc;

    fn body(payload: Value) -> Vec<u8> {
        serde_json::to_vec(&payload).unwrap()
    }

    #[test]
    fn no_sample_is_stale_with_an_explicit_error() {
        let state = SamplerState::default();
        let reading = state.reading(10.0, 30.0);
        assert!(reading.stale);
        assert_eq!(reading.age, None);
        assert_eq!(reading.source, "unknown");
        assert_eq!(
            reading.error,
            "exporter sample is older than ENERGY_STALE_MAX"
        );
    }

    #[test]
    fn valid_sample_records_history_and_detects_simulated_source() {
        let mut state = SamplerState::default();
        let wall = 1_700_000_000.0;
        let payload = json!({
            "pv_w": 800, "load_w": 200, "battery_soc": 75,
            "ts": wall, "sim_clock_s": 12.0
        });
        state.apply_body(&body(payload), 5.0, wall, &Policy::default(), 10.0, 30.0);
        let reading = state.reading(8.0, 30.0);
        assert!(!reading.stale);
        assert_eq!(reading.source, "simulated");
        assert_eq!(reading.age, Some(3.0));
        assert_eq!(reading.signals.pv_w, 800.0);
        assert_eq!(state.samples.len(), 1);
    }

    #[test]
    fn repeated_source_timestamp_does_not_duplicate_trend_points() {
        let mut state = SamplerState::default();
        let wall = 1_700_000_000.0;
        let payload = body(json!({"pv_w": 500, "ts": wall}));
        let policy = Policy::default();
        state.apply_body(&payload, 1.0, wall, &policy, 10.0, 30.0);
        state.apply_body(&payload, 5.0, wall, &policy, 10.0, 30.0);
        assert_eq!(state.samples.len(), 1);
        // The repeated reading's age counts from the first observation.
        let reading = state.reading(20.0, 30.0);
        assert_eq!(reading.age, Some(19.0));
    }

    #[test]
    fn rejects_old_future_backwards_and_invalid_samples() {
        let mut state = SamplerState::default();
        let wall = 1_700_000_000.0;
        let policy = Policy::default();
        state.apply_body(
            &body(json!({"pv_w": 500, "ts": wall})),
            1.0,
            wall,
            &policy,
            10.0,
            30.0,
        );
        assert!(!state.reading(1.0, 30.0).stale);

        // An old sample is invalid, retaining old signals for diagnostics.
        state.apply_body(
            &body(json!({"pv_w": 900, "ts": wall})),
            2.0,
            wall + 31.0,
            &policy,
            10.0,
            30.0,
        );
        let reading = state.reading(2.0, 30.0);
        assert!(reading.stale);
        assert_eq!(
            reading.error,
            "exporter sample is older than ENERGY_STALE_MAX"
        );
        assert_eq!(reading.signals.pv_w, 500.0);
        assert!(state.invalid_sample);

        // Recover with a fresh sample, then reject a backwards timestamp.
        state.apply_body(
            &body(json!({"pv_w": 600, "ts": wall + 31.0})),
            3.0,
            wall + 31.0,
            &policy,
            10.0,
            30.0,
        );
        state.apply_body(
            &body(json!({"pv_w": 700, "ts": wall + 26.0})),
            4.0,
            wall + 31.0,
            &policy,
            10.0,
            30.0,
        );
        assert_eq!(state.last_error, "exporter timestamp moved backwards");
        assert!(state.reading(4.0, 30.0).stale);

        // Future timestamps beyond ENERGY_TTL are rejected too.
        state.apply_body(
            &body(json!({"pv_w": 700, "ts": wall + 51.0})),
            5.0,
            wall + 31.0,
            &policy,
            10.0,
            30.0,
        );
        assert_eq!(state.last_error, "exporter timestamp is in the future");

        // Malformed payloads are invalid samples, not fallbacks to defaults.
        state.apply_body(b"{not-json", 6.0, wall + 31.0, &policy, 10.0, 30.0);
        assert!(state.reading(6.0, 30.0).stale);
        state.apply_body(
            &body(json!({"load_w": 10})),
            7.0,
            wall + 31.0,
            &policy,
            10.0,
            30.0,
        );
        assert!(state.last_error.contains("no PV field"));
    }

    struct FakeFetcher {
        bodies: std::sync::Mutex<VecDeque<Result<Vec<u8>, String>>>,
        calls: Arc<AtomicUsize>,
    }

    impl Fetcher for FakeFetcher {
        fn fetch<'a>(&'a self, _url: &'a str, _timeout_s: f64) -> FetchFuture<'a> {
            self.calls.fetch_add(1, Ordering::SeqCst);
            let next = self
                .bodies
                .lock()
                .unwrap()
                .pop_front()
                .unwrap_or_else(|| Err("no queued response".into()));
            Box::pin(async move { next })
        }
    }

    #[test]
    fn ttl_caches_bursts_and_transport_errors_keep_the_last_sample() {
        let calls = Arc::new(AtomicUsize::new(0));
        let wall = wall_now();
        let fetcher = FakeFetcher {
            bodies: std::sync::Mutex::new(VecDeque::from(vec![
                Ok(body(json!({"pv_w": 600, "ts": wall}))),
                Err("connection refused".into()),
            ])),
            calls: calls.clone(),
        };
        let sampler = Sampler::with_fetcher(
            "http://127.0.0.1:1/energy".into(),
            3.0,
            60.0,
            30.0,
            Policy::default(),
            Box::new(fetcher),
        );
        let runtime = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()
            .unwrap();
        runtime.block_on(async {
            let first = sampler.snapshot().await;
            let second = sampler.snapshot().await;
            assert!(!first.stale);
            assert_eq!(first.signals.pv_w, 600.0);
            assert_eq!(first.source, "exporter");
            assert!(!second.stale);
            assert_eq!(calls.load(Ordering::SeqCst), 1);
        });
    }

    #[test]
    fn transport_error_without_a_sample_fails_closed() {
        let calls = Arc::new(AtomicUsize::new(0));
        let fetcher = FakeFetcher {
            bodies: std::sync::Mutex::new(VecDeque::from(vec![Err("connection refused".into())])),
            calls: calls.clone(),
        };
        let sampler = Sampler::with_fetcher(
            "http://127.0.0.1:1/energy".into(),
            3.0,
            0.0,
            30.0,
            Policy::default(),
            Box::new(fetcher),
        );
        let runtime = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()
            .unwrap();
        runtime.block_on(async {
            let reading = sampler.snapshot().await;
            assert!(reading.stale);
            assert_eq!(reading.error, "connection refused");
        });
    }

    #[test]
    fn forecast_projects_from_recorded_samples() {
        let mut state = SamplerState::default();
        let wall = 1_700_000_000.0;
        let policy = Policy::default();
        for (offset, pv) in [(0.0, 320.0), (60.0, 380.0), (120.0, 440.0)] {
            state.apply_body(
                &body(json!({"pv_w": pv, "ts": wall + offset})),
                offset,
                wall + offset,
                &policy,
                10.0,
                30.0,
            );
            // Make the recorded sample time match the monotonic offset.
            if let Some(last) = state.samples.back_mut() {
                last.0 = offset;
            }
        }
        let points: Vec<(f64, f64)> = state.samples.iter().copied().collect();
        let (trend, start, len) = estimate(&points, 180.0, Some(350.0));
        assert_eq!(trend.samples, 3);
        assert_eq!(trend.w_per_min, Some(60.0));
        assert_eq!(start, Some(70.0));
        assert_eq!(len, None);
    }

    #[test]
    fn http_fetcher_rejects_redirects_oversized_bodies_and_redacts_urls() {
        use std::io::{Read, Write};
        use std::net::TcpListener;

        let runtime = tokio::runtime::Builder::new_current_thread()
            .enable_all()
            .build()
            .unwrap();
        let fetcher = HttpFetcher::new();

        // 1. Redirect is rejected and URL credentials/query are redacted.
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let port = listener.local_addr().unwrap().port();
        std::thread::spawn(move || {
            if let Ok((mut stream, _)) = listener.accept() {
                let mut buf = [0u8; 1024];
                let _ = stream.read(&mut buf);
                let _ = stream.write_all(
                    b"HTTP/1.1 302 Found\r\nLocation: http://127.0.0.1:9/other\r\nContent-Length: 0\r\n\r\n",
                );
            }
        });
        let secret_url = format!("http://user:supersecret@127.0.0.1:{port}/energy?token=topsecret");
        let err = runtime.block_on(fetcher.fetch(&secret_url, 2.0)).unwrap_err();
        assert!(err.contains("redirect"), "{err}");
        assert!(!err.contains("supersecret"), "{err}");
        assert!(!err.contains("topsecret"), "{err}");
        assert!(!err.contains("user:"), "{err}");

        // 2. Oversized body (> 256 KiB) is rejected while reading chunks.
        let big_listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let big_port = big_listener.local_addr().unwrap().port();
        std::thread::spawn(move || {
            if let Ok((mut stream, _)) = big_listener.accept() {
                let mut buf = [0u8; 1024];
                let _ = stream.read(&mut buf);
                let body = vec![b'a'; MAX_TELEMETRY_BODY_BYTES + 1024];
                let head = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n",
                    body.len()
                );
                let _ = stream.write_all(head.as_bytes());
                let _ = stream.write_all(&body);
            }
        });
        let big_url = format!("http://127.0.0.1:{big_port}/energy?api_key=leakme");
        let err = runtime.block_on(fetcher.fetch(&big_url, 2.0)).unwrap_err();
        assert!(err.contains("exceeds"), "{err}");
        assert!(!err.contains("leakme"), "{err}");

        // 3. Transport errors also redact credentials/query strings.
        let dead_listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let dead_port = dead_listener.local_addr().unwrap().port();
        drop(dead_listener);
        let dead_url = format!("http://op:pw123@127.0.0.1:{dead_port}/energy?secret=xyz");
        let err = runtime.block_on(fetcher.fetch(&dead_url, 1.0)).unwrap_err();
        assert!(!err.contains("pw123"), "{err}");
        assert!(!err.contains("secret=xyz"), "{err}");
    }
}
