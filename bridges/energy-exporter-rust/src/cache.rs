//! Thread-safe, fail-closed TTL cache and hybrid multi-source orchestration.

use serde_json::{json, Map, Value};
use std::collections::{BTreeMap, BTreeSet};
use std::sync::{Arc, Mutex};
use std::time::{SystemTime, UNIX_EPOCH};

use crate::http_client::{fetch_json, FetchError};
use crate::parsers::{
    check_finite_f64, merge_readings, parse_awattar_with_expiry, parse_energy_charts, parse_evcc,
    parse_smard_price, parse_smard_renewable_share, round_ties_even_dp, EnergySnapshot, Reading,
};
use crate::url_util::{redact_url, validate_upstream_url};
use crate::{EVCC_FUTURE_SKEW_S, MAX_RESPONSE_BYTES, MAX_TIMEOUT_S};

pub type FetcherFn = Arc<dyn Fn(&str, f64) -> Result<Value, FetchError> + Send + Sync>;
pub type ClockFn = Arc<dyn Fn() -> f64 + Send + Sync>;

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub enum SourceKind {
    Evcc,
    EnergyCharts,
    SmardRenewable,
    Awattar,
    SmardPrice,
}

impl SourceKind {
    pub fn as_str(self) -> &'static str {
        match self {
            SourceKind::Evcc => "evcc",
            SourceKind::EnergyCharts => "energy-charts",
            SourceKind::SmardRenewable => "smard-renewable",
            SourceKind::Awattar => "awattar",
            SourceKind::SmardPrice => "smard-price",
        }
    }

    pub fn from_name(name: &str) -> Result<Self, String> {
        match name {
            "evcc" => Ok(SourceKind::Evcc),
            "energy-charts" => Ok(SourceKind::EnergyCharts),
            "smard-renewable" => Ok(SourceKind::SmardRenewable),
            "awattar" => Ok(SourceKind::Awattar),
            "smard-price" => Ok(SourceKind::SmardPrice),
            other => Err(format!("unknown source '{other}'")),
        }
    }
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct SourceSpec {
    pub kind: SourceKind,
    pub url: String,
    pub total_url: Option<String>,
}

impl SourceSpec {
    pub fn single(kind: SourceKind, url: impl Into<String>) -> Self {
        Self {
            kind,
            url: url.into(),
            total_url: None,
        }
    }

    pub fn smard_renewable(url: impl Into<String>, total_url: impl Into<String>) -> Self {
        Self {
            kind: SourceKind::SmardRenewable,
            url: url.into(),
            total_url: Some(total_url.into()),
        }
    }
}

#[derive(Clone, Debug, Default)]
struct SourceCacheEntry {
    reading: Option<Reading>,
    fetched_at: Option<f64>,
    valid_until: Option<f64>,
    last_ts: Option<i64>,
    last_error: String,
}

struct CacheState {
    last_emitted_ts: Option<i64>,
    entries: BTreeMap<SourceKind, SourceCacheEntry>,
}

pub struct GridEnergyCache {
    pub sources: Vec<SourceSpec>,
    pub cache_s: f64,
    pub max_age_s: f64,
    pub timeout_s: f64,
    pub default_load_w: f64,
    fetcher: FetcherFn,
    clock: ClockFn,
    fetch_lock: Mutex<()>,
    state: Mutex<CacheState>,
}

pub fn system_clock_s() -> f64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_secs_f64())
        .unwrap_or(0.0)
}

pub fn default_fetcher() -> FetcherFn {
    Arc::new(|url: &str, timeout_s: f64| fetch_json(url, timeout_s, MAX_RESPONSE_BYTES))
}

pub fn default_clock() -> ClockFn {
    Arc::new(system_clock_s)
}

fn parse_single_source(
    kind: SourceKind,
    payload: &Value,
    now_s: f64,
    max_age_s: f64,
) -> Result<(Reading, Option<f64>), String> {
    match kind {
        SourceKind::EnergyCharts => Ok((parse_energy_charts(payload, now_s, max_age_s)?, None)),
        SourceKind::Awattar => {
            let (r, end_s) = parse_awattar_with_expiry(payload, now_s, max_age_s)?;
            Ok((r, Some(end_s)))
        }
        SourceKind::Evcc => Ok((parse_evcc(payload, now_s, max_age_s)?, None)),
        SourceKind::SmardPrice => Ok((parse_smard_price(payload, now_s, max_age_s)?, None)),
        SourceKind::SmardRenewable => {
            Err("smard-renewable requires paired renewable and total payloads".to_string())
        }
    }
}

impl GridEnergyCache {
    pub fn new(
        sources: Vec<SourceSpec>,
        cache_s: f64,
        max_age_s: f64,
        timeout_s: f64,
        default_load_w: f64,
        fetcher: FetcherFn,
        clock: ClockFn,
    ) -> Result<Self, String> {
        if sources.is_empty() {
            return Err("at least one upstream source is required".to_string());
        }
        let cache_s = check_finite_f64(cache_s, "cache_s", Some(0.0), None)?;
        let max_age_s = check_finite_f64(max_age_s, "max_age_s", Some(0.001), None)?;
        if cache_s > max_age_s {
            return Err("cache_s must not exceed max_age_s".to_string());
        }
        let timeout_s = check_finite_f64(timeout_s, "timeout_s", Some(0.01), Some(MAX_TIMEOUT_S))?;
        let default_load_w = check_finite_f64(default_load_w, "default_load_w", Some(0.0), None)?;

        let mut validated = Vec::with_capacity(sources.len());
        let mut seen = BTreeSet::new();
        for spec in sources {
            let clean_url = validate_upstream_url(&spec.url)?;
            if !seen.insert(spec.kind) {
                return Err("duplicate source names are not allowed".to_string());
            }
            if spec.kind == SourceKind::SmardRenewable {
                let raw_total = spec
                    .total_url
                    .as_deref()
                    .filter(|s| !s.trim().is_empty())
                    .ok_or_else(|| "smard-renewable requires total_url".to_string())?;
                let clean_total = validate_upstream_url(raw_total)?;
                validated.push(SourceSpec {
                    kind: spec.kind,
                    url: clean_url,
                    total_url: Some(clean_total),
                });
            } else {
                if spec.total_url.as_deref().is_some_and(|s| !s.is_empty()) {
                    return Err("total_url is only valid for smard-renewable".to_string());
                }
                validated.push(SourceSpec {
                    kind: spec.kind,
                    url: clean_url,
                    total_url: None,
                });
            }
        }

        let mut entries = BTreeMap::new();
        for spec in &validated {
            entries.insert(spec.kind, SourceCacheEntry::default());
        }

        Ok(Self {
            sources: validated,
            cache_s,
            max_age_s,
            timeout_s,
            default_load_w,
            fetcher,
            clock,
            fetch_lock: Mutex::new(()),
            state: Mutex::new(CacheState {
                last_emitted_ts: None,
                entries,
            }),
        })
    }

    fn entry_usable(&self, entry: &SourceCacheEntry, now_s: f64) -> bool {
        let (Some(reading), Some(fetched_at)) = (&entry.reading, entry.fetched_at) else {
            return false;
        };
        if now_s - fetched_at > self.max_age_s {
            return false;
        }
        let ts = reading.ts as f64;
        if now_s - ts > self.max_age_s {
            return false;
        }
        if ts - now_s > EVCC_FUTURE_SKEW_S {
            return false;
        }
        if let Some(valid_until) = entry.valid_until {
            if now_s >= valid_until {
                return false;
            }
        }
        true
    }

    fn entry_fresh(&self, entry: &SourceCacheEntry, now_s: f64) -> bool {
        if !self.entry_usable(entry, now_s) {
            return false;
        }
        let fetched_at = entry.fetched_at.unwrap_or(0.0);
        let age = now_s - fetched_at;
        age >= 0.0 && age < self.cache_s
    }

    /// Return `(Some(snapshot), errors)` only if ALL configured sources are usable and monotonic.
    /// Otherwise fails closed with `(None, errors)` so callers emit HTTP 503 `stale_upstream`.
    pub fn snapshot(
        &self,
        now_s: Option<f64>,
    ) -> Result<(Option<EnergySnapshot>, BTreeMap<String, String>), String> {
        let raw_now = now_s.unwrap_or_else(|| (self.clock)());
        let now = check_finite_f64(raw_now, "now_s", Some(0.0), None)?;
        let mut errors: BTreeMap<String, String> = BTreeMap::new();
        let mut valid_readings: Vec<Reading> = Vec::with_capacity(self.sources.len());

        // Serialize upstream fetches across concurrent `/energy` callers while
        // keeping `self.state` unlocked during blocking network I/O so passive
        // `/healthz` probes never stall behind slow upstreams.
        let _fetch_guard = self
            .fetch_lock
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());

        for spec in &self.sources {
            let needs_fetch = {
                let guard = self
                    .state
                    .lock()
                    .unwrap_or_else(|poisoned| poisoned.into_inner());
                let entry = guard.entries.get(&spec.kind).expect("source entry");
                !self.entry_fresh(entry, now)
            };

            if needs_fetch {
                let mut redacted_target = redact_url(&spec.url);
                let fetch_result: Result<(Reading, Option<f64>), FetchError> =
                    if spec.kind == SourceKind::SmardRenewable {
                        let total_url = spec.total_url.as_deref().unwrap_or("");
                        match (self.fetcher)(&spec.url, self.timeout_s) {
                            Err(e) => Err(e),
                            Ok(ren_raw) => {
                                redacted_target = redact_url(total_url);
                                match (self.fetcher)(total_url, self.timeout_s) {
                                    Err(e) => Err(e),
                                    Ok(total_raw) => {
                                        redacted_target = format!(
                                            "{}, {}",
                                            redact_url(&spec.url),
                                            redact_url(total_url)
                                        );
                                        parse_smard_renewable_share(
                                            &ren_raw,
                                            &total_raw,
                                            now,
                                            self.max_age_s,
                                        )
                                        .map(|r| (r, None))
                                        .map_err(FetchError::Data)
                                    }
                                }
                            }
                        }
                    } else {
                        match (self.fetcher)(&spec.url, self.timeout_s) {
                            Err(e) => Err(e),
                            Ok(raw) => parse_single_source(spec.kind, &raw, now, self.max_age_s)
                                .map_err(FetchError::Data),
                        }
                    };

                let mut guard = self
                    .state
                    .lock()
                    .unwrap_or_else(|poisoned| poisoned.into_inner());
                let entry = guard.entries.get_mut(&spec.kind).expect("source entry");
                let checked = fetch_result.and_then(|(reading, valid_until)| {
                    if let Some(prev_ts) = entry.last_ts {
                        if reading.ts < prev_ts {
                            return Err(FetchError::Data(format!(
                                "{}: timestamp moved backwards ({} < {})",
                                spec.kind.as_str(),
                                reading.ts,
                                prev_ts
                            )));
                        }
                    }
                    Ok((reading, valid_until))
                });

                match checked {
                    Ok((reading, valid_until)) => {
                        entry.last_ts = Some(reading.ts);
                        entry.reading = Some(reading);
                        entry.fetched_at = Some(now);
                        entry.valid_until = valid_until;
                        entry.last_error.clear();
                    }
                    Err(FetchError::Data(msg)) => {
                        // Malformed, non-finite, stale, or backwards payloads fail closed immediately.
                        entry.reading = None;
                        entry.fetched_at = None;
                        entry.valid_until = None;
                        entry.last_error = format!("{msg} ({redacted_target})");
                    }
                    Err(FetchError::Transport(msg)) => {
                        // Transient transport errors retain prior snapshot only within max_age_s.
                        entry.last_error = format!("{msg} ({redacted_target})");
                        if !self.entry_usable(entry, now) {
                            entry.reading = None;
                            entry.fetched_at = None;
                            entry.valid_until = None;
                        }
                    }
                }
            }

            let guard = self
                .state
                .lock()
                .unwrap_or_else(|poisoned| poisoned.into_inner());
            let entry = guard.entries.get(&spec.kind).expect("source entry");
            if !entry.last_error.is_empty() {
                errors.insert(spec.kind.as_str().to_string(), entry.last_error.clone());
            }
            if self.entry_usable(entry, now) {
                if let Some(reading) = &entry.reading {
                    valid_readings.push(reading.clone());
                }
            }
        }

        if valid_readings.len() != self.sources.len() {
            return Ok((None, errors));
        }

        let merged = merge_readings(&valid_readings, self.default_load_w)?;
        let mut guard = self
            .state
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());
        if let Some(prev_emitted) = guard.last_emitted_ts {
            if merged.ts < prev_emitted {
                errors.insert(
                    "_clock".to_string(),
                    format!(
                        "merged timestamp moved backwards ({} < {})",
                        merged.ts, prev_emitted
                    ),
                );
                return Ok((None, errors));
            }
        }
        guard.last_emitted_ts = Some(merged.ts);
        Ok((Some(merged), errors))
    }

    /// Passive readiness view without triggering any upstream HTTP fetches.
    pub fn health(&self, now_s: Option<f64>) -> Result<Value, String> {
        let raw_now = now_s.unwrap_or_else(|| (self.clock)());
        let now = check_finite_f64(raw_now, "now_s", Some(0.0), None)?;
        let guard = self
            .state
            .lock()
            .unwrap_or_else(|poisoned| poisoned.into_inner());

        let mut usable_ages: Vec<f64> = Vec::new();
        let mut source_states = Map::new();
        let mut source_names: Vec<Value> = Vec::with_capacity(self.sources.len());

        for spec in &self.sources {
            let name = spec.kind.as_str();
            source_names.push(Value::String(name.to_string()));
            let entry = guard.entries.get(&spec.kind).expect("source entry");
            if self.entry_usable(entry, now) {
                let ts = entry.reading.as_ref().map(|r| r.ts as f64).unwrap_or(now);
                usable_ages.push((now - ts).max(0.0));
                let state_str = if self.entry_fresh(entry, now) {
                    "fresh"
                } else {
                    "cached"
                };
                source_states.insert(name.to_string(), Value::String(state_str.to_string()));
            } else if !entry.last_error.is_empty() {
                source_states.insert(name.to_string(), Value::String("error".to_string()));
            } else {
                source_states.insert(name.to_string(), Value::String("cold".to_string()));
            }
        }

        let all_usable = usable_ages.len() == self.sources.len();
        let snapshot_age_s = if all_usable {
            let min_age = usable_ages
                .into_iter()
                .fold(f64::INFINITY, f64::min);
            json!(round_ties_even_dp(min_age, 1))
        } else {
            Value::Null
        };

        Ok(json!({
            "ok": true,
            "sources": source_names,
            "source_states": source_states,
            "has_fresh_snapshot": all_usable,
            "snapshot_age_s": snapshot_age_s
        }))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};

    const NOW: f64 = 1_767_000_000.0;

    #[test]
    fn ttl_hit_grace_within_max_age_and_fail_closed_past_max_age() {
        let now = Arc::new(Mutex::new(NOW));
        let calls = Arc::new(AtomicUsize::new(0));
        let fail = Arc::new(AtomicBool::new(false));

        let now_c = now.clone();
        let calls_c = calls.clone();
        let fail_c = fail.clone();
        let fetcher: FetcherFn = Arc::new(move |_url, _timeout| {
            calls_c.fetch_add(1, Ordering::SeqCst);
            if fail_c.load(Ordering::SeqCst) {
                return Err(FetchError::Transport("URLError: unreachable".to_string()));
            }
            let t = *now_c.lock().unwrap();
            Ok(json!({"unix_seconds": [t], "ren_share": [82.4]}))
        });

        let now_clk = now.clone();
        let cache = GridEnergyCache::new(
            vec![SourceSpec::single(
                SourceKind::EnergyCharts,
                "http://127.0.0.1:9999/ren_share_forecast",
            )],
            300.0,
            900.0,
            5.0,
            120.0,
            fetcher,
            Arc::new(move || *now_clk.lock().unwrap()),
        )
        .unwrap();

        let (snap1, err1) = cache.snapshot(None).unwrap();
        assert!(snap1.is_some());
        assert!(err1.is_empty());
        assert_eq!(calls.load(Ordering::SeqCst), 1);

        // Within cache_s -> served without refetch.
        *now.lock().unwrap() = NOW + 120.0;
        let (snap2, _) = cache.snapshot(None).unwrap();
        assert_eq!(snap2, snap1);
        assert_eq!(calls.load(Ordering::SeqCst), 1);

        // Past cache_s with transient transport error -> grace within max_age_s.
        fail.store(true, Ordering::SeqCst);
        *now.lock().unwrap() = NOW + 400.0;
        let (snap3, err3) = cache.snapshot(None).unwrap();
        assert_eq!(snap3, snap1);
        assert!(err3.contains_key("energy-charts"));
        assert_eq!(calls.load(Ordering::SeqCst), 2);

        // Past max_age_s -> fail closed.
        *now.lock().unwrap() = NOW + 901.0;
        let (snap4, err4) = cache.snapshot(None).unwrap();
        assert!(snap4.is_none());
        assert!(err4.contains_key("energy-charts"));
    }

    #[test]
    fn hybrid_partial_evcc_failure_never_bypasses_co2_veto() {
        let now = Arc::new(Mutex::new(NOW));
        let evcc_mode = Arc::new(Mutex::new("ok".to_string()));

        let now_f = now.clone();
        let mode_f = evcc_mode.clone();
        let fetcher: FetcherFn = Arc::new(move |url, _timeout| {
            let t = *now_f.lock().unwrap();
            if url.ends_with("/evcc") {
                match mode_f.lock().unwrap().as_str() {
                    "net_error" => return Err(FetchError::Transport("evcc unreachable".into())),
                    "bad_json" => return Err(FetchError::Data("JSONDecodeError".into())),
                    "bad_value" => return Ok(json!({"pvPower": -5.0, "homePower": 120.0})),
                    _ => {
                        return Ok(json!({
                            "pvPower": 0.0,
                            "homePower": 120.0,
                            "tariffCo2": 300.0
                        }));
                    }
                }
            }
            if url.ends_with("/ec") {
                return Ok(json!({"unix_seconds": [t - 300.0, t], "ren_share": [80.0, 85.0]}));
            }
            Ok(json!({
                "data": [{
                    "start_timestamp": ((NOW - 600.0) * 1000.0) as i64,
                    "end_timestamp": ((NOW + 7200.0) * 1000.0) as i64,
                    "marketprice": -20.0,
                    "unit": "Eur/MWh"
                }]
            }))
        });

        let sources = vec![
            SourceSpec::single(SourceKind::Evcc, "http://127.0.0.1:9999/evcc"),
            SourceSpec::single(SourceKind::EnergyCharts, "http://127.0.0.1:9999/ec"),
            SourceSpec::single(SourceKind::Awattar, "http://127.0.0.1:9999/aw"),
        ];

        // Cold start with evcc down must fail closed.
        *evcc_mode.lock().unwrap() = "net_error".into();
        let now_clk = now.clone();
        let cold = GridEnergyCache::new(
            sources.clone(),
            300.0,
            900.0,
            5.0,
            120.0,
            fetcher.clone(),
            Arc::new(move || *now_clk.lock().unwrap()),
        )
        .unwrap();
        let (cold_snap, cold_err) = cold.snapshot(None).unwrap();
        assert!(cold_snap.is_none());
        assert!(cold_err.contains_key("evcc"));
        assert_eq!(cold.health(None).unwrap()["has_fresh_snapshot"], false);

        // Warm hybrid includes grid_co2_g_kwh = 300.0.
        *evcc_mode.lock().unwrap() = "ok".into();
        let now_clk2 = now.clone();
        let cache = GridEnergyCache::new(
            sources,
            300.0,
            900.0,
            5.0,
            120.0,
            fetcher,
            Arc::new(move || *now_clk2.lock().unwrap()),
        )
        .unwrap();
        let (snap1, _) = cache.snapshot(None).unwrap();
        assert_eq!(snap1.as_ref().unwrap().grid_co2_g_kwh, Some(300.0));

        // Transient net error within max_age_s keeps evcc CO2 veto intact.
        *evcc_mode.lock().unwrap() = "net_error".into();
        *now.lock().unwrap() = NOW + 400.0;
        let (snap_grace, _) = cache.snapshot(None).unwrap();
        assert_eq!(snap_grace.as_ref().unwrap().grid_co2_g_kwh, Some(300.0));

        // Past max_age_s -> fail closed, NEVER serve ec+aw without evcc CO2.
        *now.lock().unwrap() = NOW + 901.0;
        let (snap_stale, _) = cache.snapshot(None).unwrap();
        assert!(snap_stale.is_none());

        // Recover, then malformed evcc JSON fails closed immediately.
        *evcc_mode.lock().unwrap() = "ok".into();
        *now.lock().unwrap() = NOW + 910.0;
        assert_eq!(
            cache.snapshot(None).unwrap().0.unwrap().grid_co2_g_kwh,
            Some(300.0)
        );
        *evcc_mode.lock().unwrap() = "bad_json".into();
        *now.lock().unwrap() = NOW + 1220.0;
        assert!(cache.snapshot(None).unwrap().0.is_none());

        // Invalid evcc value fails closed immediately.
        *evcc_mode.lock().unwrap() = "bad_value".into();
        *now.lock().unwrap() = NOW + 1225.0;
        assert!(cache.snapshot(None).unwrap().0.is_none());
    }

    #[test]
    fn enforces_monotonic_ts_and_awattar_interval_expiry() {
        // Monotonic ts check on energy-charts rollback.
        let now = Arc::new(Mutex::new(NOW));
        let payload = Arc::new(Mutex::new(
            json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [78.0, 82.4]}),
        ));
        let p_f = payload.clone();
        let now_clk = now.clone();
        let cache = GridEnergyCache::new(
            vec![SourceSpec::single(
                SourceKind::EnergyCharts,
                "http://127.0.0.1:9999/ec",
            )],
            60.0,
            900.0,
            5.0,
            120.0,
            Arc::new(move |_, _| Ok(p_f.lock().unwrap().clone())),
            Arc::new(move || *now_clk.lock().unwrap()),
        )
        .unwrap();

        assert_eq!(cache.snapshot(None).unwrap().0.unwrap().ts, NOW as i64);

        // Upstream nulls latest slot -> ts would jump backwards to NOW-300 -> fail closed!
        *now.lock().unwrap() = NOW + 61.0;
        *payload.lock().unwrap() =
            json!({"unix_seconds": [NOW - 300.0, NOW], "ren_share": [78.0, null]});
        let (snap_back, err_back) = cache.snapshot(None).unwrap();
        assert!(snap_back.is_none());
        assert!(err_back["energy-charts"].contains("backwards"));

        // Recovers cleanly when newer slot arrives.
        *now.lock().unwrap() = NOW + 122.0;
        *payload.lock().unwrap() =
            json!({"unix_seconds": [NOW, NOW + 120.0], "ren_share": [80.0, 84.0]});
        let (snap_ok, err_ok) = cache.snapshot(None).unwrap();
        assert!(err_ok.is_empty());
        assert_eq!(snap_ok.unwrap().ts, (NOW + 120.0) as i64);

        // aWATTar cache expires at interval end even before cache_s.
        let aw_now = Arc::new(Mutex::new(NOW));
        let aw_calls = Arc::new(AtomicUsize::new(0));
        let aw_calls_f = aw_calls.clone();
        let aw_now_clk = aw_now.clone();
        let aw_cache = GridEnergyCache::new(
            vec![SourceSpec::single(
                SourceKind::Awattar,
                "http://127.0.0.1:9999/aw",
            )],
            300.0,
            900.0,
            5.0,
            120.0,
            Arc::new(move |_, _| {
                if aw_calls_f.fetch_add(1, Ordering::SeqCst) == 0 {
                    Ok(json!({
                        "data": [{
                            "start_timestamp": ((NOW - 3500.0) * 1000.0) as i64,
                            "end_timestamp": ((NOW + 100.0) * 1000.0) as i64,
                            "marketprice": -15.0
                        }]
                    }))
                } else {
                    Err(FetchError::Transport("down".into()))
                }
            }),
            Arc::new(move || *aw_now_clk.lock().unwrap()),
        )
        .unwrap();
        assert_eq!(
            aw_cache.snapshot(None).unwrap().0.unwrap().surplus_price_eur_kwh,
            Some(-0.015)
        );
        *aw_now.lock().unwrap() = NOW + 105.0;
        assert!(aw_cache.snapshot(None).unwrap().0.is_none());
        assert_eq!(aw_calls.load(Ordering::SeqCst), 2);
    }

    #[test]
    fn smard_cache_redacts_secrets_and_fails_closed_on_zero_total() {
        let now = Arc::new(Mutex::new(NOW));
        let total_val = Arc::new(Mutex::new(Some(4000.0)));
        let total_fail = Arc::new(AtomicBool::new(true));

        let tv_f = total_val.clone();
        let tf_f = total_fail.clone();
        let fetcher: FetcherFn = Arc::new(move |url, _| {
            if url.contains("/smard-ren") {
                return Ok(json!({
                    "series": [
                        [((NOW - 900.0) * 1000.0) as i64, 3200.0],
                        [(NOW * 1000.0) as i64, null]
                    ]
                }));
            }
            if url.contains("/smard-total") {
                if tf_f.load(Ordering::SeqCst) {
                    return Err(FetchError::Transport("smard total down".into()));
                }
                let tv = tv_f.lock().unwrap().unwrap();
                return Ok(json!({
                    "series": [
                        [((NOW - 900.0) * 1000.0) as i64, tv],
                        [(NOW * 1000.0) as i64, null]
                    ]
                }));
            }
            Ok(json!({
                "series": [
                    [((NOW - 900.0) * 1000.0) as i64, -25.0],
                    [(NOW * 1000.0) as i64, null]
                ]
            }))
        });

        let sources = vec![
            SourceSpec::smard_renewable(
                "http://user:secret@127.0.0.1:9999/smard-ren?token=rensecret",
                "http://user:secret@127.0.0.1:9999/smard-total?token=totsecret",
            ),
            SourceSpec::single(SourceKind::SmardPrice, "http://127.0.0.1:9999/smard-price"),
        ];

        let now_clk = now.clone();
        let cache = GridEnergyCache::new(
            sources,
            60.0,
            900.0,
            5.0,
            120.0,
            fetcher,
            Arc::new(move || *now_clk.lock().unwrap()),
        )
        .unwrap();

        let (cold_snap, cold_err) = cache.snapshot(None).unwrap();
        assert!(cold_snap.is_none());
        assert!(!cold_err["smard-renewable"].contains("secret"));
        assert!(!cold_err["smard-renewable"].contains("totsecret"));

        total_fail.store(false, Ordering::SeqCst);
        let (snap1, err1) = cache.snapshot(None).unwrap();
        assert!(err1.is_empty());
        let s1 = snap1.unwrap();
        assert_eq!(s1.grid_renewable_pct, Some(80.0));
        assert_eq!(s1.surplus_price_eur_kwh, Some(-0.025));

        *now.lock().unwrap() = NOW + 61.0;
        *total_val.lock().unwrap() = Some(0.0);
        let (snap2, err2) = cache.snapshot(None).unwrap();
        assert!(snap2.is_none());
        assert!(!err2["smard-renewable"].contains("rensecret"));
        assert!(!err2["smard-renewable"].contains("totsecret"));
    }

    #[test]
    fn health_does_not_block_while_snapshot_fetches_upstream() {
        use std::sync::{Barrier, Condvar};

        let entered = Arc::new(Barrier::new(2));
        let release = Arc::new((Mutex::new(false), Condvar::new()));
        let entered_c = Arc::clone(&entered);
        let release_c = Arc::clone(&release);

        let fetcher: FetcherFn = Arc::new(move |_url, _timeout| {
            entered_c.wait();
            let (lock, cvar) = &*release_c;
            let mut ready = lock.lock().unwrap();
            while !*ready {
                ready = cvar.wait(ready).unwrap();
            }
            Ok(json!({
                "unix_seconds": [1735560000i64],
                "ren_share": [82.0],
            }))
        });

        let cache = Arc::new(
            GridEnergyCache::new(
                vec![SourceSpec::single(
                    SourceKind::EnergyCharts,
                    "http://127.0.0.1:9999/ec",
                )],
                60.0,
                900.0,
                5.0,
                120.0,
                fetcher,
                Arc::new(|| 1735560005.0),
            )
            .unwrap(),
        );

        let cache_bg = Arc::clone(&cache);
        let handle = std::thread::spawn(move || cache_bg.snapshot(None));
        // Wait until the background thread is blocked inside the upstream fetcher.
        entered.wait();
        // Passive health() must succeed immediately while fetcher is blocked.
        let health = cache.health(None).unwrap();
        assert_eq!(health["ok"], json!(true));
        assert_eq!(health["has_fresh_snapshot"], json!(false));

        // Release the blocked fetcher and confirm snapshot finishes cleanly.
        {
            let (lock, cvar) = &*release;
            *lock.lock().unwrap() = true;
            cvar.notify_all();
        }
        let (snap, errs) = handle.join().unwrap().unwrap();
        assert!(errs.is_empty());
        assert_eq!(snap.unwrap().grid_renewable_pct, Some(82.0));
    }
}
